package gui

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"falafel/internal/config"
	"falafel/internal/redact"
	"gopkg.in/yaml.v3"
)

//go:embed web/*
var webFS embed.FS

type WebServer struct {
	controller *Controller
	configPath string
	token      string

	mu  sync.RWMutex
	cfg config.AppConfig
}

type WebServerOptions struct {
	Controller *Controller
	ConfigPath string
	Token      string
}

func NewWebServer(opts WebServerOptions) (*WebServer, error) {
	if opts.Controller == nil {
		return nil, fmt.Errorf("gui web server requires controller")
	}
	token := strings.TrimSpace(opts.Token)
	if token == "" {
		generated, err := randomToken()
		if err != nil {
			return nil, err
		}
		token = generated
	}
	path := strings.TrimSpace(opts.ConfigPath)
	if path == "" {
		path = DefaultConfigPath()
	}
	s := &WebServer{controller: opts.Controller, configPath: path, token: token}
	if cfg, err := opts.Controller.LoadConfig(path); err == nil && cfg != nil {
		s.cfg = *cfg
	} else {
		s.cfg = defaultGUIConfig()
		_ = s.cfg.ApplyDefaults()
	}
	return s, nil
}

func (s *WebServer) Token() string { return s.token }

func (s *WebServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/app.js", s.handleStatic("web/app.js", "application/javascript"))
	mux.HandleFunc("/styles.css", s.handleStatic("web/styles.css", "text/css"))
	mux.HandleFunc("/api/status", s.requireToken(s.handleStatus))
	mux.HandleFunc("/api/config", s.requireToken(s.handleConfig))
	mux.HandleFunc("/api/validate", s.requireToken(s.handleValidate))
	mux.HandleFunc("/api/start", s.requireToken(s.handleStart))
	mux.HandleFunc("/api/stop", s.requireToken(s.handleStop))
	mux.HandleFunc("/api/restart", s.requireToken(s.handleRestart))
	mux.HandleFunc("/api/events", s.requireToken(s.handleEvents))
	mux.HandleFunc("/api/profiles", s.requireToken(s.handleProfiles))
	mux.HandleFunc("/api/threat-posture", s.requireToken(s.handleThreatPosture))
	mux.HandleFunc("/api/diagnostics/run", s.requireToken(s.handleDiagnosticRun))
	return mux
}

func (s *WebServer) ListenAndServe(addr string) (*http.Server, net.Listener, error) {
	if strings.TrimSpace(addr) == "" {
		addr = "127.0.0.1:0"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, nil, err
	}
	if host != "127.0.0.1" && host != "localhost" {
		return nil, nil, fmt.Errorf("gui must bind to localhost, got %s", host)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	srv := &http.Server{Handler: s.Handler()}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			_ = ln.Close()
		}
	}()
	return srv, ln, nil
}

func (s *WebServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "missing ui", http.StatusInternalServerError)
		return
	}
	html := strings.ReplaceAll(string(data), "__UI_TOKEN__", s.token)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, html)
}

func (s *WebServer) handleStatic(path, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := webFS.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(data)
	}
}

func (s *WebServer) requireToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !constantTimeEqual(r.Header.Get("X-0Spaggeties-UI-Token"), s.token) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *WebServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Status())
}

func (s *WebServer) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.RLock()
		cfg := s.cfg
		s.mu.RUnlock()
		cfgMap, _ := configToMap(cfg)
		cfgMap = sanitizeConfigForFrontend(cfgMap).(map[string]any)
		writeJSON(w, http.StatusOK, map[string]any{"path": s.configPath, "config": cfgMap})
	case http.MethodPost:
		var req struct {
			Config map[string]any `json:"config"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		cfg, err := mapToConfig(req.Config)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if result := s.controller.ValidateConfig(cfg); !result.OK {
			writeJSON(w, http.StatusBadRequest, map[string]any{"validation": result})
			return
		}
		if err := s.controller.SaveConfig(s.configPath, cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		s.mu.Lock()
		s.cfg = cfg
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": s.configPath})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *WebServer) handleValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	cfg, err := s.configFromRequestOrCurrent(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.controller.ValidateConfig(cfg))
}

func (s *WebServer) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.checkStartAllowed(w) {
		return
	}
	if err := s.controller.Start(s.configPath); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": sanitizeString(err.Error())})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *WebServer) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := s.controller.Stop(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": sanitizeString(err.Error())})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *WebServer) handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.checkStartAllowed(w) {
		return
	}
	_ = s.controller.Stop()
	if err := s.controller.Start(s.configPath); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": sanitizeString(err.Error())})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *WebServer) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": s.controller.RecentEvents()})
}

func (s *WebServer) handleProfiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": s.controller.ProfileDescriptors()})
}

func (s *WebServer) handleThreatPosture(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, BuildThreatPosture(cfg))
}

func (s *WebServer) handleDiagnosticRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	res, err := s.controller.RunDiagnostic(req.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": sanitizeString(err.Error())})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *WebServer) configFromRequestOrCurrent(r *http.Request) (config.AppConfig, error) {
	var req struct {
		Config map[string]any `json:"config"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return config.AppConfig{}, err
	}
	if req.Config == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.cfg, nil
	}
	return mapToConfig(req.Config)
}

func configToMap(cfg config.AppConfig) (map[string]any, error) {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func mapToConfig(m map[string]any) (config.AppConfig, error) {
	if m == nil {
		return config.AppConfig{}, fmt.Errorf("config is required")
	}
	data, err := yaml.Marshal(m)
	if err != nil {
		return config.AppConfig{}, err
	}
	var cfg config.AppConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return config.AppConfig{}, err
	}
	if err := cfg.ApplyDefaults(); err != nil {
		return config.AppConfig{}, err
	}
	return cfg, nil
}

func defaultGUIConfig() config.AppConfig {
	enabled := true
	disabled := false
	return config.AppConfig{
		ActiveProfile: "cdn_finalizer",
		Base: config.BaseConfig{
			ListenHost:        "127.0.0.1",
			ListenPort:        10808,
			HTTPConnect:       config.HTTPConnect{Enabled: &enabled, Host: "127.0.0.1", Port: 10808},
			SOCKS5:            config.SOCKS5{Enabled: &disabled, Host: "127.0.0.1", Port: 10809, AuthMode: "none"},
			PublicBindAllowed: false,
			LogLevel:          "info",
			LogFormat:         "text",
		},
	}
}

func hasBlockingThreat(posture ThreatPosture) bool {
	for _, warning := range posture.Warnings {
		if warning.Severity == ThreatBlocking {
			return true
		}
	}
	return false
}

func (s *WebServer) checkStartAllowed(w http.ResponseWriter) bool {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	if result := s.controller.ValidateConfig(cfg); !result.OK {
		writeJSON(w, http.StatusBadRequest, map[string]any{"validation": result})
		return false
	}
	posture := BuildThreatPosture(cfg)
	if hasBlockingThreat(posture) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"posture": posture})
		return false
	}
	return true
}

func decodeJSON(r *http.Request, out any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(out)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func randomToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func constantTimeEqual(got, want string) bool {
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func sanitizeConfigForFrontend(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, raw := range v {
			out[key] = sanitizeConfigValue(key, raw)
		}
		return out
	case []any:
		out := make([]any, 0, len(v))
		for _, item := range v {
			out = append(out, sanitizeConfigForFrontend(item))
		}
		return out
	default:
		return value
	}
}

func sanitizeConfigValue(field string, value any) any {
	switch v := value.(type) {
	case map[string]any, []any:
		return sanitizeConfigForFrontend(v)
	case string:
		return sanitizeConfigString(field, v)
	default:
		return v
	}
}

var envVarNameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

func sanitizeConfigString(field, value string) string {
	key := strings.ToLower(strings.TrimSpace(field))
	if key == "" || value == "" {
		return value
	}
	if isEnvReferenceField(key) {
		if envVarNameRe.MatchString(strings.TrimSpace(value)) {
			return value
		}
		return "[REDACTED]"
	}
	switch {
	case strings.Contains(key, "ech_config"), strings.Contains(key, "config_list"):
		return "[REDACTED]"
	case key == "token" || strings.HasSuffix(key, "_token") || strings.Contains(key, "route_token"):
		return "[REDACTED]"
	case key == "secret" || strings.HasSuffix(key, "_secret") || strings.Contains(key, "private_key") || strings.Contains(key, "ca_key"):
		return "[REDACTED]"
	case strings.Contains(key, "password") || strings.Contains(key, "auth_key"):
		return "[REDACTED]"
	case key == "target_host" || key == "target" || strings.Contains(key, "target_domain"):
		return redact.TargetHost(value)
	case key == "target_port":
		return "[REDACTED]"
	default:
		return value
	}
}

func isEnvReferenceField(key string) bool {
	return key == "env" || strings.HasSuffix(key, "_env") || strings.Contains(key, "key_env")
}
