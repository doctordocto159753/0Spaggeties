package postchiha_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"falafel/internal/postchiha"
)

const testEdgeRoute = "opaque-route-handle"

func newPair(t *testing.T) (*postchiha.Sealer, *postchiha.Verifier, *postchiha.Opener) {
	t.Helper()
	outerSecret := []byte("outer-key-test")
	innerSecret := []byte("inner-key-test")
	sealer, err := postchiha.NewSealer(outerSecret, innerSecret)
	if err != nil {
		t.Fatalf("NewSealer: %v", err)
	}
	outerCache := postchiha.NewReplayCache(1024)
	innerCache := postchiha.NewReplayCache(1024)
	verifier, err := postchiha.NewVerifier(outerSecret, outerCache, 5*time.Second)
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	opener, err := postchiha.NewOpener(innerSecret, innerCache, 5*time.Second)
	if err != nil {
		t.Fatalf("NewOpener: %v", err)
	}
	return sealer, verifier, opener
}

func TestEnvelope_RoundTrip(t *testing.T) {
	sealer, verifier, opener := newPair(t)
	env, err := sealer.Seal("chain-1", "cf-primary", testEdgeRoute, "secret.example", 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if env.Inner == nil || len(env.Inner) == 0 {
		t.Fatal("inner ciphertext should be non-empty")
	}
	if got, want := env.ChainID, "chain-1"; got != want {
		t.Fatalf("chain mismatch: %q vs %q", got, want)
	}
	if got, want := env.EdgeRouteID, testEdgeRoute; got != want {
		t.Fatalf("edge_route_id mismatch: %q vs %q", got, want)
	}
	if err := verifier.VerifyOuter(env); err != nil {
		t.Fatalf("verify: %v", err)
	}
	inner, err := opener.Open(env, 30*time.Second)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if inner.TargetHost != "secret.example" || inner.TargetPort != 443 {
		t.Fatalf("inner mismatch: %+v", inner)
	}
}

func TestEnvelope_OuterHidesTarget(t *testing.T) {
	sealer, _, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "cf-primary", testEdgeRoute, "secret.example", 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	// The outer-visible fields (ChainID, TraceID, TrackingID, EdgeHint, EdgeRouteID)
	// must not contain the target.
	for _, v := range []string{env.ChainID, env.TraceID, env.TrackingID, env.EdgeHint, env.EdgeRouteID} {
		if v == "secret.example" {
			t.Fatalf("outer-visible field leaked target")
		}
	}
}

func TestEnvelope_RejectsTamperedOuter(t *testing.T) {
	sealer, verifier, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "host", 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	env.ChainID = "chain-2"
	if err := verifier.VerifyOuter(env); !errors.Is(err, postchiha.ErrEnvelope) {
		t.Fatalf("expected ErrEnvelope on tamper, got %v", err)
	}
}

func TestEnvelope_RejectsReplay(t *testing.T) {
	sealer, verifier, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "host", 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if err := verifier.VerifyOuter(env); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	if err := verifier.VerifyOuter(env); !errors.Is(err, postchiha.ErrEnvelope) {
		t.Fatalf("expected replay rejection, got %v", err)
	}
}

func TestEnvelope_RejectsExpired(t *testing.T) {
	sealer, verifier, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "host", 443, "tcp", time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	verifier.SetClock(func() time.Time { return time.Now().Add(2 * time.Minute) })
	if err := verifier.VerifyOuter(env); !errors.Is(err, postchiha.ErrEnvelope) {
		t.Fatalf("expected expiry rejection, got %v", err)
	}
}

func TestEnvelope_RejectsFutureTimestamp(t *testing.T) {
	sealer, verifier, _ := newPair(t)
	sealer.SetClock(func() time.Time { return time.Now().Add(time.Hour) })
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "host", 443, "tcp", time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if err := verifier.VerifyOuter(env); !errors.Is(err, postchiha.ErrEnvelope) {
		t.Fatalf("expected future timestamp rejection, got %v", err)
	}
}

func TestEnvelope_WrongOuterKey(t *testing.T) {
	sealer, _, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "host", 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	otherCache := postchiha.NewReplayCache(1024)
	verifier, err := postchiha.NewVerifier([]byte("different-key"), otherCache, 5*time.Second)
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	if err := verifier.VerifyOuter(env); !errors.Is(err, postchiha.ErrEnvelope) {
		t.Fatalf("expected wrong-key rejection, got %v", err)
	}
}

func TestEnvelope_MarshaledOuterJSONHasNoFinalizerLocatorLeak(t *testing.T) {
	sealer, _, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "evil-finalizer.attacker.example", 8443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal outer: %v", err)
	}
	lc := strings.ToLower(string(raw))
	if strings.Contains(lc, `"finalizer"`) || strings.Contains(lc, "falafel-finalizer") {
		t.Fatalf("outer JSON must not mention finalizer keys or header names; got substring in %s", lc)
	}
	if !strings.Contains(lc, `"edge_route_id"`) {
		t.Fatalf("expected outer to bind opaque edge_route_id, got missing key in JSON")
	}
}

func TestEnvelope_MarshaledOuterJSONOmitsCleartextTestNetTargetIP(t *testing.T) {
	sealer, _, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "203.0.113.10", 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "203.0.113.10") {
		t.Fatalf("outer JSON must not carry inner target IP in cleartext; got %s", raw)
	}
}

func TestEnvelope_MarshaledOuterJSONOmitsCleartextInnerHostnameWhereVerifiable(t *testing.T) {
	sealer, _, _ := newPair(t)
	host := "finalizer.example.com"
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, host, 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := strings.ToLower(string(raw))
	if strings.Contains(s, strings.ToLower(host)) {
		t.Fatalf("outer JSON unexpectedly contained inner hostname substring")
	}
}

func TestEnvelope_RejectsBlankEdgeRouteID(t *testing.T) {
	sealer, _, _ := newPair(t)
	if _, err := sealer.Seal("chain-1", "edge", "   ", "host", 443, "tcp", 30*time.Second, 30*time.Second); err == nil {
		t.Fatal("expected empty edgeRouteID rejection")
	}
}

func TestEnvelope_InnerOnlyOpenableByFinalizer(t *testing.T) {
	sealer, _, _ := newPair(t)
	env, err := sealer.Seal("chain-1", "edge", testEdgeRoute, "host", 443, "tcp", 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	// Wrong inner key — must reject.
	cache := postchiha.NewReplayCache(1024)
	wrong, err := postchiha.NewOpener([]byte("nope"), cache, 5*time.Second)
	if err != nil {
		t.Fatalf("NewOpener: %v", err)
	}
	if _, err := wrong.Open(env, 30*time.Second); !errors.Is(err, postchiha.ErrEnvelope) {
		t.Fatalf("expected wrong-key inner rejection, got %v", err)
	}
}

func TestReplayCache_BoundedSize(t *testing.T) {
	c := postchiha.NewReplayCache(2)
	now := time.Now()
	exp := now.Add(time.Hour)
	if !c.Add("a", exp) {
		t.Fatal("expected fresh insert")
	}
	if !c.Add("b", exp) {
		t.Fatal("expected fresh insert")
	}
	if c.Add("a", exp) {
		t.Fatal("expected replay on a")
	}
	// Adding c evicts the oldest entry, freeing a.
	if !c.Add("c", exp) {
		t.Fatal("expected fresh insert for c")
	}
}
