package postchiha

import (
	"context"
	"sync"

	"falafel/internal/config"
	corepostchiha "falafel/internal/postchiha"
	"falafel/internal/profile"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

type Runtime struct {
	cfg          config.PostchiProfile
	dialer       *corepostchiha.Dialer
	pool         *worker.Pool
	workerCount  int
	healthyCount int
	edgeCount    int
	directEdge   bool
	stop         func()

	mu      sync.RWMutex
	started bool
	closed  bool
	lastErr error
}

func (r *Runtime) Name() string { return string(config.ProfilePostchi) }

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
	stop := r.stop
	r.mu.Unlock()
	if stop != nil {
		stop()
	}
	return nil
}

func (r *Runtime) Dialer() transport.StreamDialer {
	return r.dialer
}

func (r *Runtime) Health(context.Context) profile.Health {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return profile.Health{
			State:          profile.HealthClosed,
			WorkerCount:    r.workerCount,
			HealthyWorkers: r.healthyCount,
			EdgeCount:      r.edgeCount,
		}
	}
	if r.lastErr != nil {
		return profile.Health{
			State:          profile.HealthDegraded,
			LastError:      "postchiha runtime degraded",
			WorkerCount:    r.workerCount,
			HealthyWorkers: r.healthyCount,
			EdgeCount:      r.edgeCount,
		}
	}
	return profile.Health{
		State:          profile.HealthReady,
		WorkerCount:    r.workerCount,
		HealthyWorkers: r.healthyCount,
		EdgeCount:      r.edgeCount,
		Detail:         healthDetail(r.directEdge),
	}
}

func healthDetail(direct bool) string {
	if direct {
		return "direct_edge_enabled"
	}
	return "direct_edge_disabled"
}
