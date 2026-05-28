package xray_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"falafel/internal/xray"
)

func validOpts() xray.RealityOptions {
	return xray.RealityOptions{
		Server:      "reality.example.com",
		Port:        443,
		UUID:        "00000000-0000-0000-0000-000000000000",
		PublicKey:   "the-server-public-key",
		ShortID:     "abcd",
		SNI:         "www.example.com",
		Flow:        "xtls-rprx-vision",
		Fingerprint: "chrome",
		Network:     "tcp",
		Security:    "reality",
		Encryption:  "none",
		StubInboundPort: 38447,
	}
}

func TestBuildRealityClient_ProducesValidJSON(t *testing.T) {
	conf, err := xray.BuildRealityClientConfig(validOpts())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(conf, &raw); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
	outbounds, ok := raw["outbounds"].([]any)
	if !ok || len(outbounds) != 1 {
		t.Fatalf("expected exactly one outbound")
	}
	out := outbounds[0].(map[string]any)
	if out["protocol"].(string) != "vless" {
		t.Fatalf("expected vless outbound")
	}
	ss := out["streamSettings"].(map[string]any)
	if ss["security"].(string) != "reality" {
		t.Fatalf("expected reality security")
	}
	rs := ss["realitySettings"].(map[string]any)
	if _, hasPassword := rs["password"]; hasPassword {
		t.Fatal("client realitySettings must not use legacy \"password\" for public key; use \"publicKey\" per Xray schema")
	}
	pk, ok := rs["publicKey"].(string)
	if !ok || pk != "the-server-public-key" {
		t.Fatalf("expected realitySettings.publicKey to match RealityOptions.PublicKey, got %#v", rs["publicKey"])
	}
}

func TestBuildRealityClient_ContainsNoForbiddenKeys(t *testing.T) {
	conf, err := xray.BuildRealityClientConfig(validOpts())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	body := strings.ToLower(string(conf))
	for _, banned := range []string{"tester", "scanner", "cidrs", "best_ip", "bestip"} {
		if strings.Contains(body, banned) {
			t.Fatalf("forbidden field %q leaked into config", banned)
		}
	}
}

func TestBuildRealityClient_RejectsEmptyFields(t *testing.T) {
	opts := validOpts()
	opts.UUID = ""
	if _, err := xray.BuildRealityClientConfig(opts); err == nil {
		t.Fatal("expected empty UUID rejection")
	}
}

func TestBuildRealityClient_StubInboundOnLoopbackMatchesOptions(t *testing.T) {
	conf, err := xray.BuildRealityClientConfig(validOpts())
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(conf, &raw); err != nil {
		t.Fatal(err)
	}
	inbounds, ok := raw["inbounds"].([]any)
	if !ok || len(inbounds) < 1 {
		t.Fatal("expected stub inbound")
	}
	stub, ok := inbounds[0].(map[string]any)
	if !ok || stub["listen"].(string) != "127.0.0.1" {
		t.Fatalf("stub listen: %#v", stub["listen"])
	}
	want := float64(validOpts().StubInboundPort)
	if got := stub["port"]; got != want {
		t.Fatalf("stub port: want %v got %v", want, got)
	}
}

func TestBuildRealityClient_RejectsInvalidStubInboundPort(t *testing.T) {
	opts := validOpts()
	opts.StubInboundPort = 0
	if _, err := xray.BuildRealityClientConfig(opts); err == nil {
		t.Fatal("expected StubInboundPort=0 rejection")
	}
	opts.StubInboundPort = 66000
	if _, err := xray.BuildRealityClientConfig(opts); err == nil {
		t.Fatal("expected invalid stub port rejection")
	}
}

func TestBuildRealityClient_Canonicalizes32BytePublicKeysForXray(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	opts := validOpts()
	opts.PublicKey = base64.StdEncoding.EncodeToString(raw)

	conf, err := xray.BuildRealityClientConfig(opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(conf, &root); err != nil {
		t.Fatal(err)
	}
	out := root["outbounds"].([]any)[0].(map[string]any)
	rs := out["streamSettings"].(map[string]any)["realitySettings"].(map[string]any)
	want := base64.RawURLEncoding.EncodeToString(raw)
	got, _ := rs["publicKey"].(string)
	if got != want {
		t.Fatalf("expected REALITY publicKey canonicalized as RawURL UTF-8, want %q got %q", want, got)
	}
}

// TestBuildRealityClient_RealitySettingsJSONShape unmarshals built JSON and
// asserts Xray client REALITY shape: publicKey must be present; legacy
// realitySettings.password must be absent (schema / interoperability).
func TestBuildRealityClient_RealitySettingsJSONShape(t *testing.T) {
	opts := validOpts()
	conf, err := xray.BuildRealityClientConfig(opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(conf, &root); err != nil {
		t.Fatalf("unmarshal root: %v", err)
	}
	outs, ok := root["outbounds"].([]any)
	if !ok || len(outs) != 1 {
		t.Fatalf("expected one outbound, got %#v", root["outbounds"])
	}
	out, ok := outs[0].(map[string]any)
	if !ok {
		t.Fatalf("outbound not object")
	}
	if out["protocol"].(string) != "vless" {
		t.Fatalf("expected protocol vless, got %v", out["protocol"])
	}
	ss, ok := out["streamSettings"].(map[string]any)
	if !ok {
		t.Fatalf("streamSettings missing or not object")
	}
	if ss["network"].(string) != "tcp" {
		t.Fatalf("expected streamSettings.network tcp, got %v", ss["network"])
	}
	if ss["security"].(string) != "reality" {
		t.Fatalf("expected streamSettings.security reality, got %v", ss["security"])
	}
	rs, ok := ss["realitySettings"].(map[string]any)
	if !ok {
		t.Fatalf("realitySettings missing or not object")
	}
	if _, bad := rs["password"]; bad {
		t.Fatal("realitySettings.password must be absent in client config")
	}
	if got, _ := rs["serverName"].(string); got != opts.SNI {
		t.Fatalf("realitySettings.serverName: want %q got %q", opts.SNI, got)
	}
	if got, _ := rs["publicKey"].(string); got != opts.PublicKey {
		t.Fatalf("realitySettings.publicKey: want %q got %q", opts.PublicKey, got)
	}
	if got, _ := rs["shortId"].(string); got != opts.ShortID {
		t.Fatalf("realitySettings.shortId: want %q got %q", opts.ShortID, got)
	}
	if got, _ := rs["fingerprint"].(string); got != opts.Fingerprint {
		t.Fatalf("realitySettings.fingerprint: want %q got %q", opts.Fingerprint, got)
	}
}

func TestBuildRealityClient_IPDialAddressDoesNotBecomeServerName(t *testing.T) {
	opts := validOpts()
	opts.Server = "198.51.100.42"
	opts.Port = 8443
	opts.SNI = "www.reality-front.example"
	conf, err := xray.BuildRealityClientConfig(opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(conf, &root); err != nil {
		t.Fatal(err)
	}
	out := root["outbounds"].([]any)[0].(map[string]any)
	rs := out["streamSettings"].(map[string]any)["realitySettings"].(map[string]any)
	if got, _ := rs["serverName"].(string); got != opts.SNI {
		t.Fatalf("serverName: want %q got %q", opts.SNI, got)
	}
	settings := out["settings"].(map[string]any)
	v0 := settings["vnext"].([]any)[0].(map[string]any)
	if got, _ := v0["address"].(string); got != "198.51.100.42" {
		t.Fatalf("vnext.address: %v", v0["address"])
	}
	if got, _ := v0["port"].(float64); int(got) != 8443 {
		t.Fatalf("vnext.port: %v", v0["port"])
	}
}

func TestBuildRealityBalancer_ProducesBalancerRoute(t *testing.T) {
	endpoints := []xray.RealityEndpoint{
		{Name: "primary", Server: "reality-a.example", Port: 443},
		{Name: "backup", Server: "reality-b.example", Port: 443},
	}
	conf, err := xray.BuildRealityBalancerConfig(validOpts(), endpoints)
	if err != nil {
		t.Fatalf("build balancer: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(conf, &raw); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	routing, ok := raw["routing"].(map[string]any)
	if !ok {
		t.Fatalf("expected routing block")
	}
	balancers := routing["balancers"].([]any)
	if len(balancers) != 1 {
		t.Fatalf("expected one balancer")
	}
	// Each REALITY outbound must use publicKey, not legacy password.
	outs := raw["outbounds"].([]any)
	for i, o := range outs {
		out := o.(map[string]any)
		ss := out["streamSettings"].(map[string]any)
		rs := ss["realitySettings"].(map[string]any)
		if _, bad := rs["password"]; bad {
			t.Fatalf("outbound[%d]: realitySettings.password must be absent", i)
		}
		if _, ok := rs["publicKey"].(string); !ok {
			t.Fatalf("outbound[%d]: realitySettings.publicKey required", i)
		}
	}
}

func TestBuildRealityBalancer_RequiresEndpoints(t *testing.T) {
	if _, err := xray.BuildRealityBalancerConfig(validOpts(), nil); err == nil {
		t.Fatal("expected empty endpoints to be rejected")
	}
}
