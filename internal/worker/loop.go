package worker

import (
	"context"
	"sync"
	"time"
)

// HealthLoop drives a HealthProbe against every Worker in a Pool and
// translates probe results into Report* calls. It is the only piece of
// the worker package that runs in the background; the Pool itself stays
// stateless about time and side effects.
type HealthLoop struct {
	Pool     *Pool
	Probe    HealthProbe
	Interval time.Duration
	// Logger is optional; when set, transitions are logged at info level
	// without leaking endpoint URLs or env values.
	Logger Logger
}

// Logger captures the minimal logging surface the loop uses. The logging
// package satisfies this implicitly via duck typing in callers.
type Logger interface {
	Info(msg string, kv map[string]any)
	Warn(msg string, kv map[string]any)
}

// Run blocks until ctx is cancelled. It returns when the context is done.
func (h *HealthLoop) Run(ctx context.Context) {
	if h.Pool == nil || h.Probe == nil {
		return
	}
	if h.Interval <= 0 {
		h.Interval = 30 * time.Second
	}
	t := time.NewTicker(h.Interval)
	defer t.Stop()
	h.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.tick(ctx)
		}
	}
}

func (h *HealthLoop) tick(ctx context.Context) {
	snap := h.Pool.Snapshot()
	var wg sync.WaitGroup
	for _, s := range snap {
		spec, found := h.Pool.lookup(s.Name)
		if !found {
			continue
		}
		target := spec.HealthURL
		if target == "" {
			continue
		}
		wg.Add(1)
		sel := Selection{Spec: spec}
		go func(sel Selection, target string) {
			defer wg.Done()
			latency, err := h.Probe.Probe(ctx, target)
			if err != nil {
				h.Pool.ReportFailure(sel)
				if h.Logger != nil {
					h.Logger.Warn("worker health probe failed", map[string]any{
						"worker": sel.Spec.Name,
						"error":  err.Error(),
					})
				}
				return
			}
			h.Pool.ReportSuccess(sel, latency)
		}(sel, target)
	}
	wg.Wait()
}

// lookup returns the spec for a given Worker name plus a found flag.
// It is the only state-querying helper used by the loop and lives on the
// pool so the loop never holds the pool's lock.
func (p *Pool) lookup(name string) (Spec, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, e := range p.entries {
		if e.spec.Name == name {
			return e.spec, true
		}
	}
	return Spec{}, false
}
