package profile

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"falafel/internal/config"
	"falafel/internal/logging"
)

type BuildDeps struct {
	Config *config.AppConfig
	Logger *logging.Logger
}

type Factory interface {
	Name() config.ProfileName
	Build(ctx context.Context, deps BuildDeps) (Runtime, error)
}

type Registry struct {
	mu        sync.RWMutex
	factories map[config.ProfileName]Factory
}

func NewRegistry() *Registry {
	return &Registry{factories: map[config.ProfileName]Factory{}}
}

func (r *Registry) Register(f Factory) error {
	if f == nil {
		return errors.New("profile factory is nil")
	}
	name := f.Name()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.factories[name]; exists {
		return fmt.Errorf("duplicate profile factory for %q", name)
	}
	r.factories[name] = f
	return nil
}

func (r *Registry) Build(ctx context.Context, name config.ProfileName, deps BuildDeps) (Runtime, error) {
	r.mu.RLock()
	f, ok := r.factories[name]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown profile factory %q", name)
	}
	return f.Build(ctx, deps)
}
