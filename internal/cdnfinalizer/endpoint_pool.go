package cdnfinalizer

import (
	"context"
	"sync"
	"time"
)

type endpointState struct {
	ep            Endpoint
	cooldownUntil time.Time
}

type EndpointPool struct {
	mu       sync.Mutex
	states   []endpointState
	next     int
	cooldown time.Duration
}

func NewEndpointPool(endpoints []Endpoint, cooldown time.Duration) (*EndpointPool, error) {
	states := make([]endpointState, 0, len(endpoints))
	for _, endpoint := range endpoints {
		if !endpoint.Enabled {
			continue
		}
		states = append(states, endpointState{ep: endpoint})
	}
	if len(states) == 0 {
		return nil, ErrNoEndpointAvailable
	}
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	return &EndpointPool{states: states, cooldown: cooldown}, nil
}

func (p *EndpointPool) Pick(ctx context.Context) (Endpoint, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.states) == 0 {
		return Endpoint{}, ErrNoEndpointAvailable
	}
	select {
	case <-ctx.Done():
		return Endpoint{}, ctx.Err()
	default:
	}
	now := time.Now()
	start := p.next % len(p.states)
	for i := 0; i < len(p.states); i++ {
		idx := (start + i) % len(p.states)
		state := p.states[idx]
		if !state.cooldownUntil.IsZero() && now.Before(state.cooldownUntil) {
			continue
		}
		p.next = idx + 1
		return state.ep, nil
	}
	return Endpoint{}, ErrEndpointUnhealthy
}

func (p *EndpointPool) Report(endpoint Endpoint, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.states {
		if p.states[i].ep.Name != endpoint.Name {
			continue
		}
		if err == nil {
			p.states[i].cooldownUntil = time.Time{}
			return
		}
		p.states[i].cooldownUntil = time.Now().Add(p.cooldown)
		return
	}
}

func (p *EndpointPool) Snapshot() (total int, available int, cooldown int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	total = len(p.states)
	now := time.Now()
	for i := range p.states {
		if !p.states[i].cooldownUntil.IsZero() && now.Before(p.states[i].cooldownUntil) {
			cooldown++
			continue
		}
		available++
	}
	return
}
