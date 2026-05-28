package carrier

import (
	"context"
	"io"
	"time"

	"falafel/internal/telebridge/endpoint"
)

type StreamSpec struct {
	SessionID   string
	TargetHost  string
	TargetPort  int
	ClientID    string
	Ingress     string
	RouteToken  string
	KeyID       string
	PrivacyCore bool
}

type Health struct {
	OK      bool
	Latency time.Duration
	Detail  string
}

type Carrier interface {
	Name() string
	Open(ctx context.Context, ep endpoint.Endpoint, spec StreamSpec) (io.ReadWriteCloser, error)
	Health(ctx context.Context, ep endpoint.Endpoint) Health
}
