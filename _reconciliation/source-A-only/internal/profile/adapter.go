package profile

import (
	"context"
	"sync"

	"falafel/internal/transport"
)

type DialerRuntime struct {
	name     string
	dialer   transport.StreamDialer
	closer   func()
	health   func(context.Context) Health
	stopOnce sync.Once
}

func NewDialerRuntime(name string, dialer transport.StreamDialer, closer func(), health func(context.Context) Health) *DialerRuntime {
	if health == nil {
		health = func(context.Context) Health {
			return Health{State: HealthHealthy}
		}
	}
	return &DialerRuntime{name: name, dialer: dialer, closer: closer, health: health}
}

func (r *DialerRuntime) Name() string                      { return r.name }
func (r *DialerRuntime) Start(context.Context) error       { return nil }
func (r *DialerRuntime) Dialer() transport.StreamDialer    { return r.dialer }
func (r *DialerRuntime) Health(ctx context.Context) Health { return r.health(ctx) }
func (r *DialerRuntime) Stop(context.Context) error {
	r.stopOnce.Do(func() {
		if r.closer != nil {
			r.closer()
		}
	})
	return nil
}
