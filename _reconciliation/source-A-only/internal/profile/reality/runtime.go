package reality

import (
	"context"
	"sync"

	"falafel/internal/config"
	"falafel/internal/profile"
	corereality "falafel/internal/reality"
	"falafel/internal/transport"
)

type Runtime struct {
	cfg    config.RealityProfile
	dialer *corereality.Dialer

	mu      sync.RWMutex
	started bool
	closed  bool
	lastErr error
}

func (r *Runtime) Name() string { return string(config.ProfileReality) }

func (r *Runtime) Start(context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return profile.ErrClosed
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
	d := r.dialer
	r.mu.RUnlock()
	if closed {
		return profile.Health{State: profile.HealthClosed, Mode: "closed"}
	}
	if d == nil {
		return profile.Health{State: profile.HealthFailed, LastError: "dialer not initialized"}
	}
	mode := d.Mode()
	switch mode {
	case "closed":
		return profile.Health{State: profile.HealthClosed, Mode: mode}
	case "uninitialised":
		if started {
			return profile.Health{State: profile.HealthReady, Detail: "xray lazy start pending", Mode: mode}
		}
		return profile.Health{State: profile.HealthStarting, Mode: mode}
	default:
		return profile.Health{State: profile.HealthReady, Detail: mode, Mode: mode}
	}
}
