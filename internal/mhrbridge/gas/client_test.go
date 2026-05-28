package gas_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"falafel/internal/mhrbridge/gas"
	"falafel/internal/transport"
	"falafel/testkit/fakegas"
)

func TestBootstrapTicketFrontedHostAndPathSeparation(t *testing.T) {
	var gotHost, gotPath string
	var gotPayload map[string]any

	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		gotPath = r.URL.Path
		defer r.Body.Close()
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		_ = json.NewEncoder(w).Encode(map[string]any{"ticket": "ticket-xyz"})
	}))
	defer tlsSrv.Close()

	host, rawPort, err := net.SplitHostPort(strings.TrimPrefix(tlsSrv.URL, "https://"))
	if err != nil {
		t.Fatalf("split host/port: %v", err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatalf("atoi port: %v", err)
	}

	pool, err := gas.NewScriptPool([]string{"script-id-1"}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	gasHost := "script.google.com:" + strconv.Itoa(port)
	client, err := gas.NewClient(nil, pool, gasHost, host, "www.google.com", "auth-k", false, 5*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	ticket, err := client.BootstrapTicket(t.Context(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("bootstrap ticket: %v", err)
	}
	if ticket != "ticket-xyz" {
		t.Fatalf("expected ticket-xyz, got %q", ticket)
	}
	if gotHost != gasHost {
		t.Fatalf("expected request host %q, got %q", gasHost, gotHost)
	}
	if gotPath != "/macros/s/script-id-1/exec" {
		t.Fatalf("unexpected path %q", gotPath)
	}
	if gotPayload["auth_key"] != "auth-k" {
		t.Fatalf("expected auth_key payload")
	}
	if gotPayload["target_host"] != "example.com" || int(gotPayload["target_port"].(float64)) != 443 {
		t.Fatalf("unexpected payload target: %+v", gotPayload)
	}
}

func TestBootstrapTicketAbsoluteScriptURLBypassesFronting(t *testing.T) {
	var gotPath string
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
		_ = json.NewEncoder(w).Encode(map[string]any{"ticket": "ok"})
	}))
	defer tlsSrv.Close()
	pool, err := gas.NewScriptPool([]string{tlsSrv.URL + "/exec"}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	client, err := gas.NewClient(tlsSrv.Client(), pool, "script.google.com", "", "", "auth-k", false, 5*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if _, err := client.BootstrapTicket(t.Context(), transport.Target{Host: "example.com", Port: 443}); err != nil {
		t.Fatalf("bootstrap ticket: %v", err)
	}
	if gotPath != "/exec" {
		t.Fatalf("expected absolute URL path /exec, got %q", gotPath)
	}
}

func TestBootstrapTicketAcceptsProductionStyleResponse(t *testing.T) {
	fake := fakegas.New()
	defer fake.Close()
	pool, err := gas.NewScriptPool([]string{fake.URL()}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	client, err := gas.NewClient(nil, pool, "", "", "", "gas-auth", true, 5*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	ticket, err := client.BootstrapTicket(t.Context(), transport.Target{Host: "example.com", Port: 443})
	if err != nil {
		t.Fatalf("bootstrap ticket: %v", err)
	}
	if parts := strings.Split(ticket, "."); len(parts) != 2 {
		t.Fatalf("expected signed production-style ticket, got %q", ticket)
	}
}

func TestLegacyGASJSONAcceptsProductionStyleResponse(t *testing.T) {
	fake := fakegas.New()
	defer fake.Close()
	pool, err := gas.NewScriptPool([]string{fake.URL()}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	client, err := gas.NewClient(nil, pool, "", "", "", "gas-auth", true, 5*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	resp, err := client.LegacyGASJSON(t.Context(), gas.LegacyRequest{
		Method: "GET",
		URL:    "https://example.com/path",
	})
	if err != nil {
		t.Fatalf("legacy gas json: %v", err)
	}
	body, err := base64.RawURLEncoding.DecodeString(resp.BodyBase64)
	if err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if resp.Status != 200 || string(body) != "legacy-ok" || resp.Truncated {
		t.Fatalf("unexpected legacy response: %#v body=%q", resp, body)
	}
}

func TestLegacyGASJSONRejectsPrivateAndUnsupportedScheme(t *testing.T) {
	fake := fakegas.New()
	defer fake.Close()
	pool, err := gas.NewScriptPool([]string{fake.URL()}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	client, err := gas.NewClient(nil, pool, "", "", "", "gas-auth", true, 5*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if _, err := client.LegacyGASJSON(t.Context(), gas.LegacyRequest{Method: "GET", URL: "https://127.0.0.1/"}); err == nil {
		t.Fatal("expected private target to be rejected")
	}
	if _, err := client.LegacyGASJSON(t.Context(), gas.LegacyRequest{Method: "GET", URL: "file:///etc/passwd"}); err == nil {
		t.Fatal("expected unsupported scheme to be rejected")
	}
}

func TestRawTCPBootstrapReturnsDelegationTicketOnly(t *testing.T) {
	fake := fakegas.New()
	defer fake.Close()
	pool, err := gas.NewScriptPool([]string{fake.URL()}, 10*time.Minute, 30*time.Second)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	client, err := gas.NewClient(nil, pool, "", "", "", "gas-auth", true, 5*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	resp, err := client.RawTCPBootstrap(t.Context(), transport.Target{Host: "example.com", Port: 443}, "telebridge")
	if err != nil {
		t.Fatalf("raw tcp bootstrap: %v", err)
	}
	if resp.Carrier != "telebridge" || resp.Note != "raw_tcp_is_not_carried_by_apps_script" {
		t.Fatalf("unexpected raw tcp bootstrap response: %#v", resp)
	}
	if parts := strings.Split(resp.Ticket, "."); len(parts) != 2 {
		t.Fatalf("expected signed ticket, got %q", resp.Ticket)
	}
}
