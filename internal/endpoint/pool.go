package endpoint

import (
	"context"
	"errors"
	"sync"
	"time"
)

type State string

const (
	StateUnknown   State = "unknown"
	StateHealthy   State = "healthy"
	StateDegraded  State = "degraded"
	StateCooldown  State = "cooldown"
	StateUnhealthy State = "unhealthy"
	StateRetired   State = "retired"
)

var ErrNoEndpoint = errors.New("endpoint: no endpoint available")

type Endpoint struct {
	Name   string
	Weight int
}

type Pool struct {
	mu     sync.Mutex
	cfg    RotationConfig
	items  []item
	next   int
	sticky map[string]int
}

type item struct {
	Endpoint
	state     State
	failures  int
	successes int
	cooldown  time.Time
}

func NewPool(endpoints []Endpoint, cfg RotationConfig) (*Pool, error) {
	cfg.ApplyDefaults()
	if len(endpoints) == 0 {
		return nil, ErrNoEndpoint
	}
	items := make([]item, 0, len(endpoints))
	for _, ep := range endpoints {
		items = append(items, item{Endpoint: ep, state: StateUnknown})
	}
	return &Pool{cfg: cfg, items: items, sticky: make(map[string]int)}, nil
}

func (p *Pool) Pick(ctx context.Context, sessionID string) (Endpoint, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-ctx.Done():
		return Endpoint{}, ctx.Err()
	default:
	}
	if p.cfg.StickySession && sessionID != "" {
		if idx, ok := p.sticky[sessionID]; ok && idx >= 0 && idx < len(p.items) {
			return p.items[idx].Endpoint, nil
		}
	}
	now := time.Now()
	start := p.next % len(p.items)
	for i := 0; i < len(p.items); i++ {
		idx := (start + i) % len(p.items)
		it := p.items[idx]
		if it.state == StateRetired || it.state == StateUnhealthy {
			continue
		}
		if it.state == StateCooldown && now.Before(it.cooldown) {
			continue
		}
		p.next = idx + 1
		if p.cfg.StickySession && sessionID != "" {
			p.sticky[sessionID] = idx
		}
		return it.Endpoint, nil
	}
	return Endpoint{}, ErrNoEndpoint
}

func (p *Pool) Report(name string, result Result) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.items {
		if p.items[i].Name != name {
			continue
		}
		applyResult(&p.items[i], p.cfg, result)
		return
	}
}

func (p *Pool) State(name string) State {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, it := range p.items {
		if it.Name == name {
			return it.state
		}
	}
	return StateUnknown
}
