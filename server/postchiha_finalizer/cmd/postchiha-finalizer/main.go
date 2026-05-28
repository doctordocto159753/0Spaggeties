package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"falafel/internal/postchiha"
)

const maxEnvelopeBytes = 1024 * 1024

type config struct {
	ListenAddr      string
	OuterSecret     []byte
	InnerSecret     []byte
	ReplayCacheSize int
	ClockSkew       time.Duration
	OuterTTL        time.Duration
	InnerTTL        time.Duration
	Policy          postchiha.Policy
	DialTimeout     time.Duration
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	cacheOuter := postchiha.NewReplayCache(cfg.ReplayCacheSize)
	cacheInner := postchiha.NewReplayCache(cfg.ReplayCacheSize)
	verifier, err := postchiha.NewVerifier(cfg.OuterSecret, cacheOuter, cfg.ClockSkew)
	if err != nil {
		log.Fatalf("outer verifier: %v", err)
	}
	opener, err := postchiha.NewOpener(cfg.InnerSecret, cacheInner, cfg.ClockSkew)
	if err != nil {
		log.Fatalf("inner opener: %v", err)
	}
	h := &server{cfg: cfg, verifier: verifier, opener: opener}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", h.health)
	mux.HandleFunc("/stream", h.stream)
	s := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("postchiha finalizer listening on %s", cfg.ListenAddr)
	if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

type server struct {
	cfg      config
	verifier *postchiha.Verifier
	opener   *postchiha.Opener
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("ok"))
}

func (s *server) stream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	env, err := readEnvelopeFrame(r.Body)
	if err != nil {
		genericReject(w)
		return
	}
	if err := s.verifier.VerifyOuter(env); err != nil {
		genericReject(w)
		return
	}
	inner, err := s.opener.Open(env, s.cfg.InnerTTL)
	if err != nil {
		genericReject(w)
		return
	}
	if inner.Network != "" && inner.Network != "tcp" {
		genericReject(w)
		return
	}
	ctx := r.Context()
	if max := s.cfg.Policy.MaxSessionDuration; max > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, max)
		defer cancel()
	}
	if err := s.cfg.Policy.Authorize(ctx, postchiha.DefaultResolver(), inner.TargetHost, inner.TargetPort); err != nil {
		genericReject(w)
		return
	}
	dialer := net.Dialer{Timeout: s.cfg.DialTimeout, KeepAlive: 30 * time.Second}
	target, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(inner.TargetHost, strconv.Itoa(inner.TargetPort)))
	if err != nil {
		genericReject(w)
		return
	}
	defer target.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if rc := http.NewResponseController(w); rc != nil {
		_ = rc.Flush()
	}

	errCh := make(chan error, 2)
	go func() {
		_, err := io.Copy(target, r.Body)
		if tcp, ok := target.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
		errCh <- err
	}()
	go func() {
		buf := make([]byte, 64*1024)
		_, err := copyFlush(w, target, buf)
		errCh <- err
	}()

	select {
	case <-ctx.Done():
		_ = target.Close()
	case <-errCh:
		_ = target.Close()
	}
}

func genericReject(w http.ResponseWriter) {
	http.Error(w, "not found", http.StatusNotFound)
}

func readEnvelopeFrame(r io.Reader) (*postchiha.OuterEnvelope, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := int(hdr[0])<<24 | int(hdr[1])<<16 | int(hdr[2])<<8 | int(hdr[3])
	if n <= 0 || n > maxEnvelopeBytes {
		return nil, fmt.Errorf("bad envelope length")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	var env postchiha.OuterEnvelope
	if err := json.Unmarshal(b, &env); err != nil {
		return nil, err
	}
	return &env, nil
}

func copyFlush(w http.ResponseWriter, r io.Reader, buf []byte) (int64, error) {
	var written int64
	rc := http.NewResponseController(w)
	for {
		nr, er := r.Read(buf)
		if nr > 0 {
			nw, ew := w.Write(buf[:nr])
			written += int64(nw)
			if rc != nil {
				_ = rc.Flush()
			}
			if ew != nil {
				return written, ew
			}
			if nw != nr {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				er = nil
			}
			return written, er
		}
	}
}

func loadConfig() (config, error) {
	outer := firstEnv("POSTCHI_OUTER_SECRET", "FALAFEL_POSTCHI_SECRET")
	inner := firstEnv("POSTCHI_INNER_SECRET", "FALAFEL_FINALIZER_SECRET")
	if outer == "" || inner == "" {
		return config{}, fmt.Errorf("POSTCHI_OUTER_SECRET/FALAFEL_POSTCHI_SECRET and POSTCHI_INNER_SECRET/FALAFEL_FINALIZER_SECRET are required")
	}
	p := postchiha.DefaultPolicy()
	p.AllowedPorts = parsePorts(getEnv("FINALIZER_ALLOWED_PORTS", "80,443"))
	if hosts := strings.TrimSpace(os.Getenv("FINALIZER_ALLOWED_HOSTS")); hosts != "" {
		for _, h := range strings.Split(hosts, ",") {
			if x := strings.TrimSpace(h); x != "" {
				p.AllowedHosts = append(p.AllowedHosts, x)
			}
		}
	}
	p.MaxSessionDuration = parseDuration("FINALIZER_MAX_SESSION_DURATION", 0)
	return config{
		ListenAddr:      getEnv("FINALIZER_LISTEN_ADDR", ":8080"),
		OuterSecret:     []byte(outer),
		InnerSecret:     []byte(inner),
		ReplayCacheSize: parseInt("FINALIZER_REPLAY_CACHE_SIZE", 10000),
		ClockSkew:       parseDuration("FINALIZER_ALLOWED_CLOCK_SKEW", 10*time.Second),
		OuterTTL:        parseDuration("FINALIZER_OUTER_TTL", 30*time.Second),
		InnerTTL:        parseDuration("FINALIZER_INNER_TTL", 30*time.Second),
		Policy:          p,
		DialTimeout:     parseDuration("FINALIZER_DIAL_TIMEOUT", 10*time.Second),
	}, nil
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}
func getEnv(k string, d string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return d
}
func parseInt(k string, d int) int {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}
func parseDuration(k string, d time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		if x, err := time.ParseDuration(v); err == nil {
			return x
		}
	}
	return d
}
func parsePorts(raw string) []int {
	var out []int
	for _, s := range strings.Split(raw, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err == nil && n > 0 && n <= 65535 {
			out = append(out, n)
		}
	}
	return out
}
