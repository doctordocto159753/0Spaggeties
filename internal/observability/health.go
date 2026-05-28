package observability

import (
	"context"
	"time"
)

type HealthState string

const (
	HealthUnknown  HealthState = "unknown"
	HealthStarting HealthState = "starting"
	HealthReady    HealthState = "ready"
	HealthDegraded HealthState = "degraded"
	HealthFailed   HealthState = "failed"
	HealthClosed   HealthState = "closed"
)

type Health struct {
	State     HealthState       `json:"state"`
	Component string            `json:"component"`
	Detail    string            `json:"detail,omitempty"`
	LastError string            `json:"last_error,omitempty"`
	UpdatedAt time.Time         `json:"updated_at"`
	Fields    map[string]string `json:"fields,omitempty"`
}

type HealthReporter interface {
	Health(ctx context.Context) Health
}

func AggregateRuntimeHealth(runtimeState HealthState, required []Health, optional []Health) Health {
	out := Health{
		State:     runtimeState,
		Component: "runtime",
		UpdatedAt: time.Now().UTC(),
	}
	if runtimeState == HealthFailed || runtimeState == HealthClosed || runtimeState == HealthStarting {
		return out
	}
	out.State = HealthReady
	for _, h := range required {
		switch h.State {
		case HealthFailed:
			out.State = HealthFailed
			out.Detail = h.Component
			return out
		case HealthDegraded, HealthUnknown:
			out.State = HealthDegraded
			out.Detail = h.Component
		}
	}
	_ = optional
	return out
}
