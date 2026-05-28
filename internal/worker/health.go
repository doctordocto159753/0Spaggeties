package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HealthProbe is the surface used by the loop to evaluate one Worker.
// Implementations must be context-aware and side-effect free aside from
// the network call they implement.
type HealthProbe interface {
	Probe(ctx context.Context, target string) (latency time.Duration, err error)
}

// HTTPHealthProbe issues a GET request and treats 2xx as healthy. When
// ExpectBody is set, the probe additionally requires the response body to
// contain the expected token (case-insensitive trim-equal). The default
// expectation is the literal "ok", matching the documented worker
// health-check contract.
type HTTPHealthProbe struct {
	Client     *http.Client
	ExpectBody string
	// MaxBody bounds how many bytes the probe will read while verifying
	// ExpectBody. Servers that flood the health endpoint should be
	// classified as unhealthy rather than letting them consume memory.
	MaxBody int64
}

// NewHTTPHealthProbe constructs a probe with a sensible timeout default,
// an "ok" body expectation, and a 1 KiB body cap. Callers may override
// the client to plug in a profile-specific transport, or zero out
// ExpectBody if the operator's health endpoint returns no body.
func NewHTTPHealthProbe(timeout time.Duration) *HTTPHealthProbe {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &HTTPHealthProbe{
		Client:     &http.Client{Timeout: timeout},
		ExpectBody: "ok",
		MaxBody:    1024,
	}
}

// Probe implements HealthProbe.
func (p *HTTPHealthProbe) Probe(ctx context.Context, target string) (time.Duration, error) {
	if target == "" {
		return 0, errors.New("empty health URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Connection", "close")
	start := time.Now()
	resp, err := p.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, &healthStatusError{status: resp.StatusCode}
	}
	if p.ExpectBody != "" {
		maxBody := p.MaxBody
		if maxBody <= 0 {
			maxBody = 1024
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
		if err != nil {
			return 0, fmt.Errorf("read health body: %w", err)
		}
		got := strings.TrimSpace(strings.ToLower(string(body)))
		want := strings.TrimSpace(strings.ToLower(p.ExpectBody))
		if got != want {
			return 0, fmt.Errorf("unexpected health body")
		}
	}
	return time.Since(start), nil
}

type healthStatusError struct{ status int }

func (e *healthStatusError) Error() string {
	return http.StatusText(e.status)
}

// Status returns the HTTP status that caused the failure.
func (e *healthStatusError) Status() int { return e.status }
