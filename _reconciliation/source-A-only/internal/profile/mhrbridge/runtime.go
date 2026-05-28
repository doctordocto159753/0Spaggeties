package mhrbridge

import (
	"context"
	"sync"

	"falafel/internal/config"
	"falafel/internal/mhrbridge"
	"falafel/internal/profile"
	"falafel/internal/transport"
)

type Runtime struct {
	cfg    config.MHRBridgeProfile
	dialer *mhrbridge.Dialer

	mu      sync.RWMutex
	started bool
	closed  bool
}

func (r *Runtime) Name() string { return string(config.ProfileMHRBridge) }

func (r *Runtime) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return profile.ErrClosed
	}
	if r.dialer != nil {
		if err := r.dialer.Start(ctx); err != nil {
			return err
		}
	}
	r.started = true
	return nil
}

func (r *Runtime) Stop(context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	d := r.dialer
	r.mu.Unlock()
	if d != nil {
		return d.Close()
	}
	return nil
}

func (r *Runtime) Dialer() transport.StreamDialer { return r.dialer }

func (r *Runtime) Health(context.Context) profile.Health {
	r.mu.RLock()
	closed := r.closed
	started := r.started
	dialer := r.dialer
	r.mu.RUnlock()
	if closed {
		return profile.Health{State: profile.HealthClosed, Mode: "closed"}
	}
	if !started {
		return profile.Health{State: profile.HealthStarting, Mode: string(config.NormalizeMHRMode(r.cfg.Base.Mode))}
	}
	if dialer == nil {
		return profile.Health{State: profile.HealthFailed, LastError: "dialer not initialized"}
	}
	s := dialer.SnapshotHealth()
	return profile.Health{
		State:          profile.HealthReady,
		Mode:           string(config.NormalizeMHRMode(r.cfg.Base.Mode)),
		WorkerCount:    intFromMap(s, "worker_count"),
		HealthyWorkers: intFromMap(s, "worker_count"),
		Detail:         "mhr_bridge ready",
	}
}

func intFromMap(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	value, ok := m[key]
	if !ok {
		return 0
	}
	switch t := value.(type) {
	case int:
		return t
	default:
		return 0
	}
}
