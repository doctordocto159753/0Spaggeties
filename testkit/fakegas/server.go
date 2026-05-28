package fakegas

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Mode string

const (
	ModeOK        Mode = "ok"
	ModeAuthFail  Mode = "auth_fail"
	ModeBadMode   Mode = "bad_mode"
	ModeBadTarget Mode = "bad_target"
	ModeQuota     Mode = "quota"
	ModeHTTP429   Mode = "http_429"
)

type Server struct {
	srv                *httptest.Server
	mode               atomic.Value
	callCount          atomic.Uint64
	authKey            string
	secret             string
	ttl                time.Duration
	legacyMaxBody      int
	legacyMaxResponse  int
	legacyResponseBody string
}

func New() *Server {
	s := &Server{
		authKey:            "gas-auth",
		secret:             "ticket-secret",
		ttl:                30 * time.Second,
		legacyMaxBody:      262144,
		legacyMaxResponse:  1048576,
		legacyResponseBody: "legacy-ok",
	}
	s.mode.Store(ModeOK)
	s.srv = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

func (s *Server) URL() string   { return s.srv.URL }
func (s *Server) Close()        { s.srv.Close() }
func (s *Server) Calls() uint64 { return s.callCount.Load() }

func (s *Server) SetMode(mode Mode) {
	s.mode.Store(mode)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	s.callCount.Add(1)
	w.Header().Set("Content-Type", "application/json")
	current := s.mode.Load().(Mode)
	var req struct {
		AuthKey          string         `json:"auth_key"`
		TargetHost       string         `json:"target_host"`
		TargetPort       int            `json:"target_port"`
		Mode             string         `json:"mode"`
		PreferredCarrier string         `json:"preferred_carrier"`
		Request          *LegacyRequest `json:"request"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
	switch current {
	case ModeAuthFail:
		writeError(w, http.StatusForbidden)
		return
	case ModeHTTP429:
		writeError(w, http.StatusTooManyRequests)
		return
	case ModeQuota:
		writeError(w, http.StatusTooManyRequests)
		return
	case ModeBadMode:
		req.Mode = "raw_tcp_via_gas"
	case ModeBadTarget:
		req.TargetHost = "127.0.0.1"
	}
	if req.AuthKey != s.authKey {
		writeError(w, http.StatusForbidden)
		return
	}
	switch req.Mode {
	case "bootstrap_worker":
		s.handleBootstrap(w, req.TargetHost, req.TargetPort)
	case "legacy_gas_json":
		s.handleLegacy(w, req.Request)
	case "raw_tcp_bootstrap":
		s.handleRawTCPBootstrap(w, req.TargetHost, req.TargetPort, req.PreferredCarrier)
	default:
		writeError(w, http.StatusBadRequest)
	}
}

type LegacyRequest struct {
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers"`
	BodyBase64 string            `json:"body_base64"`
	TimeoutMS  int               `json:"timeout_ms"`
}

func (s *Server) handleBootstrap(w http.ResponseWriter, host string, port int) {
	if !validTarget(host, port) {
		writeError(w, http.StatusForbidden)
		return
	}
	ticket := s.ticket(host, port, "bootstrap_worker", nil)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ticket":     ticket,
		"expires_in": int(s.ttl.Seconds()),
	})
}

func (s *Server) handleRawTCPBootstrap(w http.ResponseWriter, host string, port int, carrier string) {
	carrier = strings.TrimSpace(carrier)
	if carrier == "" {
		carrier = "telebridge"
	}
	if !validTarget(host, port) || (carrier != "telebridge" && carrier != "worker_stream") {
		writeError(w, http.StatusForbidden)
		return
	}
	ticket := s.ticket(host, port, "raw_tcp_bootstrap", map[string]any{"carrier": carrier})
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ticket":     ticket,
		"carrier":    carrier,
		"expires_in": int(s.ttl.Seconds()),
		"note":       "raw_tcp_is_not_carried_by_apps_script",
	})
}

func (s *Server) handleLegacy(w http.ResponseWriter, req *LegacyRequest) {
	if req == nil {
		writeError(w, http.StatusBadRequest)
		return
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodHead:
	default:
		writeError(w, http.StatusForbidden)
		return
	}
	if !validLegacyURL(req.URL) {
		writeError(w, http.StatusForbidden)
		return
	}
	if req.BodyBase64 != "" {
		body, err := base64.RawURLEncoding.DecodeString(req.BodyBase64)
		if err != nil {
			body, err = base64.StdEncoding.DecodeString(req.BodyBase64)
		}
		if err != nil || len(body) > s.legacyMaxBody {
			writeError(w, http.StatusRequestEntityTooLarge)
			return
		}
	}
	responseBody := []byte(s.legacyResponseBody)
	truncated := false
	if len(responseBody) > s.legacyMaxResponse {
		responseBody = responseBody[:s.legacyMaxResponse]
		truncated = true
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      http.StatusOK,
		"headers":     map[string]string{"content-type": "text/plain"},
		"body_base64": base64.RawURLEncoding.EncodeToString(responseBody),
		"truncated":   truncated,
	})
}

func writeError(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": "forbidden"})
}

func validTarget(host string, port int) bool {
	host = strings.TrimSpace(host)
	if host == "" || port <= 0 || port > 65535 {
		return false
	}
	if port != 80 && port != 443 {
		return false
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified())
	}
	if strings.ContainsAny(host, " /@?#:") {
		return false
	}
	return true
}

func (s *Server) ticket(host string, port int, mode string, extra map[string]any) string {
	now := time.Now().Unix()
	payload := map[string]any{
		"audience":    "mhr-worker",
		"expires_at":  now + int64(s.ttl.Seconds()),
		"issued_at":   now,
		"mode":        mode,
		"nonce":       strconv.FormatInt(now, 10),
		"target_host": host,
		"target_port": port,
	}
	for k, v := range extra {
		payload[k] = v
	}
	payloadBytes, _ := json.Marshal(payload)
	mac := hmac.New(sha256.New, []byte(s.secret))
	_, _ = mac.Write(payloadBytes)
	return base64.RawURLEncoding.EncodeToString(payloadBytes) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func validLegacyURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		addr, ok := netip.AddrFromSlice(ip)
		if !ok {
			return false
		}
		return !(addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified())
	}
	return !strings.ContainsAny(host, " /@?#:")
}
