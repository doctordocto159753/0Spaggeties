package postchiha_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"falafel/internal/config"
	"falafel/internal/postchiha"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

func postchiHTTPSpec(t *testing.T, name, rawURL string) worker.Spec {
	t.Helper()
	pw := config.PostchiWorkerConfig{Name: name, URL: rawURL}
	ep, err := config.NormalizePostchiWorkerEndpoint(&pw, true, true)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return worker.Spec{Name: name, Endpoint: ep}
}

func primaryEdgeCaps() postchiha.EdgeCapabilities {
	return postchiha.EdgeCapabilities{
		Name:               "cf-primary",
		Role:               "primary",
		SupportsLongStream: true,
		AllowStateful:      true,
		Enabled:            true,
		Weight:             100,
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDialer_WritesEnvelopeAndEdgeRouteHeader(t *testing.T) {
	var seenChain string
	var seenEdgeRoute string
	var seenEnvelope postchiha.OuterEnvelope
	var sawHost string
	var sawURL string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seenChain = r.Header.Get("Falafel-Chain")
		seenEdgeRoute = r.Header.Get("Falafel-Edge-Route")
		if r.Header.Get("Falafel-Finalizer") != "" {
			return nil, errors.New("forbidden Falafel-Finalizer header present")
		}
		sawHost = r.Host
		if sawHost == "" && r.URL != nil {
			sawHost = r.URL.Host
		}
		if r.URL != nil {
			sawURL = r.URL.String()
		}
		var header [4]byte
		if _, err := io.ReadFull(r.Body, header[:]); err != nil {
			return nil, err
		}
		n := binary.BigEndian.Uint32(header[:])
		body := make([]byte, n)
		if _, err := io.ReadFull(r.Body, body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &seenEnvelope); err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("")),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})

	pool, err := worker.NewPool([]worker.Spec{
		postchiHTTPSpec(t, "national-primary", "http://worker-a/stream"),
	}, worker.Options{
		Strategy:          worker.StrategyFailover,
		FailureThreshold:  2,
		RecoveryThreshold: 1,
	})
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}

	dialer, err := postchiha.New(postchiha.Options{
		PostchiPool: pool,
		Edges:       []postchiha.EdgeCapabilities{primaryEdgeCaps()},
		OuterSecret: secrets.FromValue("OUTER", "outer-secret-test"),
		InnerSecret: secrets.FromValue("INNER", "inner-secret-test"),
		EdgeRouteID: "opaque-edge-route",
		Envelope: config.PostchiEnvelopeConfig{
			OuterTTL: 30 * time.Second,
			InnerTTL: 30 * time.Second,
		},
		Retry: config.NationalPreRetry{
			MaxAttempts:       1,
			PerAttemptTimeout: 2 * time.Second,
		},
		HTTPClient: &http.Client{Transport: rt},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream, err := dialer.DialStream(ctx, transport.Target{Host: "secret.example", Port: 443})
	if err != nil {
		t.Fatalf("DialStream: %v", err)
	}
	_ = stream.Close()

	if seenChain != "cf-primary" {
		t.Fatalf("expected chain=edge name, got %q", seenChain)
	}
	if seenEdgeRoute != "opaque-edge-route" {
		t.Fatalf("expected Falafel-Edge-Route header, got %q", seenEdgeRoute)
	}
	if strings.Contains(strings.ToLower(sawURL), strings.ToLower("secret.example")) {
		t.Fatalf("final target leaked into outbound URL path/query: %q", sawURL)
	}
	if sawHost != "worker-a" {
		t.Fatalf("expected Host / :authority worker-a, got %q", sawHost)
	}

	if seenEnvelope.EdgeRouteID != "opaque-edge-route" {
		t.Fatalf("expected envelope edge_route_id, got %q", seenEnvelope.EdgeRouteID)
	}
	if seenEnvelope.EdgeHint != "cf-primary" {
		t.Fatalf("expected envelope edge hint from selected edge, got %q", seenEnvelope.EdgeHint)
	}
	if seenEnvelope.ChainID == "" || seenEnvelope.TrackingID == "" {
		t.Fatalf("expected envelope IDs to be populated: %+v", seenEnvelope)
	}
}

func TestDialer_PreStreamRetryMovesToNextWorker(t *testing.T) {
	var firstHits int32
	var secondHits int32

	drainEnvelope := func(r *http.Request) error {
		var header [4]byte
		if _, err := io.ReadFull(r.Body, header[:]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(header[:])
		if n == 0 {
			return io.ErrUnexpectedEOF
		}
		_, err := io.CopyN(io.Discard, r.Body, int64(n))
		return err
	}
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := drainEnvelope(r); err != nil {
			return nil, err
		}
		switch {
		case bytes.Contains([]byte(r.URL.Host), []byte("worker-a")):
			atomic.AddInt32(&firstHits, 1)
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		default:
			atomic.AddInt32(&secondHits, 1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}
	})

	pool, err := worker.NewPool([]worker.Spec{
		postchiHTTPSpec(t, "w1", "http://worker-a/stream"),
		postchiHTTPSpec(t, "w2", "http://worker-b/stream"),
	}, worker.Options{
		Strategy:          worker.StrategyRoundRobin,
		FailureThreshold:  2,
		RecoveryThreshold: 1,
	})
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}

	dialer, err := postchiha.New(postchiha.Options{
		PostchiPool: pool,
		Edges:       []postchiha.EdgeCapabilities{primaryEdgeCaps()},
		OuterSecret: secrets.FromValue("OUTER", "outer-secret-test"),
		InnerSecret: secrets.FromValue("INNER", "inner-secret-test"),
		EdgeRouteID: "opaque-edge-route",
		Envelope: config.PostchiEnvelopeConfig{
			OuterTTL: 30 * time.Second,
			InnerTTL: 30 * time.Second,
		},
		Retry: config.NationalPreRetry{
			MaxAttempts:       2,
			PerAttemptTimeout: 2 * time.Second,
		},
		HTTPClient: &http.Client{Transport: rt},
	})
	if err != nil {
		t.Fatalf("new dialer: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := dialer.DialStream(ctx, transport.Target{Host: "secret.example", Port: 443})
	if err != nil {
		t.Fatalf("DialStream: %v", err)
	}
	_ = stream.Close()

	if atomic.LoadInt32(&firstHits) == 0 {
		t.Fatal("expected first worker to be attempted")
	}
	if atomic.LoadInt32(&secondHits) == 0 {
		t.Fatal("expected second worker to be attempted after first failed")
	}
}
