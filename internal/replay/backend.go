package replay

import (
	"context"
	"time"
)

type Backend interface {
	SeenOrStore(ctx context.Context, namespace string, nonceID string, expiresAt time.Time) (bool, error)
}

func NewBackend(cfg Config, production bool) (Backend, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(production); err != nil {
		return nil, err
	}
	switch cfg.Backend {
	case "memory":
		return NewMemoryBackend(cfg), nil
	case "redis":
		return NewRedisBackend(cfg), nil
	case "noop_dev_only":
		return NoopDevBackend{}, nil
	default:
		return nil, ErrInvalidConfig
	}
}
