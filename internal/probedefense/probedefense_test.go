package probedefense

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterTriggersAfterThreshold(t *testing.T) {
	cfg := DefaultConfig()
	cfg.InvalidRequestRateLimit.MaxPerMinute = 1
	limiter := NewLimiter(cfg)
	now := time.Now()
	if !limiter.Allow("192.0.2.1:1234", now) {
		t.Fatal("first request should pass")
	}
	if limiter.Allow("192.0.2.1:1235", now.Add(time.Second)) {
		t.Fatal("second request should be rate limited")
	}
}

func TestRejectIsGenericAndNoVersion(t *testing.T) {
	cfg := DefaultConfig()
	disabled := false
	cfg.UniformFailureDelay.Enabled = &disabled
	limiter := NewLimiter(cfg)
	req := httptest.NewRequest(http.MethodPost, "/stream", nil)
	rr := httptest.NewRecorder()
	limiter.Reject(rr, req, http.StatusForbidden)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rr.Code)
	}
	if rr.Body.String() != "not found\n" {
		t.Fatalf("body = %q", rr.Body.String())
	}
	if rr.Body.String() == "0Spaggeties" || rr.Body.String() == "pc_v1" {
		t.Fatal("generic failure leaked protocol details")
	}
}

func TestExplicitDisabledProbeDefenseStaysDisabled(t *testing.T) {
	disabled := false
	cfg := Config{Enabled: &disabled}
	limiter := NewLimiter(cfg)
	if !limiter.Allow("192.0.2.10:1234", time.Now()) {
		t.Fatal("disabled probe defense must not rate limit")
	}
	req := httptest.NewRequest(http.MethodPost, "/stream", nil)
	rr := httptest.NewRecorder()
	limiter.Reject(rr, req, http.StatusUnauthorized)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("disabled probe defense should preserve status, got %d", rr.Code)
	}
}
