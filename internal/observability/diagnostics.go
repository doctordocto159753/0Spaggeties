package observability

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrDiagnosticExists   = errors.New("observability: diagnostic already exists")
	ErrDiagnosticNotFound = errors.New("observability: diagnostic not found")
)

type Diagnostic interface {
	Name() string
	Description() string
	Run(ctx context.Context) DiagnosticResult
}

type DiagnosticResult struct {
	Name       string            `json:"name"`
	Status     string            `json:"status"`
	Duration   time.Duration     `json:"duration"`
	Message    string            `json:"message"`
	Fields     map[string]string `json:"fields,omitempty"`
	ErrorClass string            `json:"error_class,omitempty"`
}

type Registry struct {
	mu    sync.RWMutex
	items map[string]Diagnostic
}

func NewRegistry() *Registry {
	return &Registry{items: make(map[string]Diagnostic)}
}

func (r *Registry) Register(d Diagnostic) error {
	if d == nil || d.Name() == "" {
		return fmt.Errorf("invalid diagnostic")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[d.Name()]; ok {
		return ErrDiagnosticExists
	}
	r.items[d.Name()] = d
	return nil
}

func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.items))
	for name := range r.items {
		out = append(out, name)
	}
	return out
}

func (r *Registry) Run(ctx context.Context, name string) (DiagnosticResult, error) {
	r.mu.RLock()
	d, ok := r.items[name]
	r.mu.RUnlock()
	if !ok {
		return DiagnosticResult{}, ErrDiagnosticNotFound
	}
	started := time.Now()
	res := d.Run(ctx)
	if res.Name == "" {
		res.Name = name
	}
	if res.Duration <= 0 {
		res.Duration = time.Since(started)
	}
	if len(res.Fields) > 0 {
		cloned := make(map[string]string, len(res.Fields))
		for k, v := range res.Fields {
			cloned[k] = v
		}
		res.Fields = cloned
	}
	return res, nil
}
