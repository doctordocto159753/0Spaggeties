package endpoint

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	coreendpoint "falafel/internal/endpoint"
)

var ErrUnavailable = errors.New("telebridge endpoint: unavailable")

type Provider interface {
	Pick(ctx context.Context, purpose string) (Endpoint, error)
	Report(ctx context.Context, endpoint Endpoint, result DialResult)
}

type HealthAwareProvider struct {
	mu       sync.Mutex
	entries  []entry
	next     int
	cooldown time.Duration
	pool     *coreendpoint.Pool
}

type entry struct {
	ep            Endpoint
	cooldownUntil time.Time
}

func NewHealthAwareProvider(endpoints []Endpoint, cooldown time.Duration) (*HealthAwareProvider, error) {
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	entries := make([]entry, 0, len(endpoints))
	for _, ep := range endpoints {
		entries = append(entries, entry{ep: ep})
	}
	if len(entries) == 0 {
		return nil, ErrUnavailable
	}
	coreEndpoints := make([]coreendpoint.Endpoint, 0, len(entries))
	for _, ent := range entries {
		coreEndpoints = append(coreEndpoints, coreendpoint.Endpoint{Name: ent.ep.Name, Weight: ent.ep.Weight})
	}
	corePool, err := coreendpoint.NewPool(coreEndpoints, coreendpoint.RotationConfig{
		Strategy:                 "health_aware",
		Cooldown:                 cooldown,
		FailureThreshold:         1,
		SuccessRecoveryThreshold: 1,
		RotateOnSession:          true,
		StickySession:            true,
	})
	if err != nil {
		return nil, err
	}
	return &HealthAwareProvider{
		entries:  entries,
		cooldown: cooldown,
		pool:     corePool,
	}, nil
}

func (p *HealthAwareProvider) Pick(ctx context.Context, _ string) (Endpoint, error) {
	if p.pool != nil {
		coreEP, err := p.pool.Pick(ctx, "")
		if err != nil {
			return Endpoint{}, ErrUnavailable
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, ent := range p.entries {
			if ent.ep.Name == coreEP.Name {
				return ent.ep, nil
			}
		}
		return Endpoint{}, ErrUnavailable
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.entries) == 0 {
		return Endpoint{}, ErrUnavailable
	}
	select {
	case <-ctx.Done():
		return Endpoint{}, ctx.Err()
	default:
	}
	now := time.Now()
	start := p.next % len(p.entries)
	for i := 0; i < len(p.entries); i++ {
		idx := (start + i) % len(p.entries)
		ent := p.entries[idx]
		if !ent.cooldownUntil.IsZero() && now.Before(ent.cooldownUntil) {
			continue
		}
		p.next = idx + 1
		return ent.ep, nil
	}
	return Endpoint{}, ErrUnavailable
}

func (p *HealthAwareProvider) Report(_ context.Context, endpoint Endpoint, result DialResult) {
	if p.pool != nil {
		p.pool.Report(endpoint.Name, classify(result.Err))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.entries {
		if p.entries[i].ep.Name != endpoint.Name {
			continue
		}
		if result.Err == nil {
			p.entries[i].cooldownUntil = time.Time{}
		} else {
			p.entries[i].cooldownUntil = time.Now().Add(p.cooldown)
		}
		return
	}
}

func (p *HealthAwareProvider) State(name string) coreendpoint.State {
	if p.pool == nil {
		return coreendpoint.StateUnknown
	}
	return p.pool.State(name)
}

func classify(err error) coreendpoint.Result {
	if err == nil {
		return coreendpoint.Result{Kind: coreendpoint.ResultSuccess}
	}
	if authOrPolicy, ok := err.(interface{ AuthOrPolicyFailure() bool }); ok && authOrPolicy.AuthOrPolicyFailure() {
		return coreendpoint.Result{Kind: coreendpoint.ResultAuthFailure, Err: err}
	}
	if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
		return coreendpoint.Result{Kind: coreendpoint.ResultNetworkTimeout, Err: err}
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "tls") || strings.Contains(lower, "certificate") || strings.Contains(lower, "x509") {
		return coreendpoint.Result{Kind: coreendpoint.ResultTLSFailure, Err: err}
	}
	if strings.Contains(lower, "policy") || strings.Contains(lower, "forbidden") {
		return coreendpoint.Result{Kind: coreendpoint.ResultPolicyDenied, Err: err}
	}
	return coreendpoint.Result{Kind: coreendpoint.ResultNetworkTimeout, Err: err}
}
