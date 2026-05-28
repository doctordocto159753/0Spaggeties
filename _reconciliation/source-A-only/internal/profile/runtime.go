package profile

import (
	"context"

	"falafel/internal/transport"
)

type Runtime interface {
	Name() string
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Dialer() transport.StreamDialer
	Health(ctx context.Context) Health
}
