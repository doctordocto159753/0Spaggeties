package replay

import (
	"context"
	"time"
)

type RedisBackend struct {
	cfg Config
}

func NewRedisBackend(cfg Config) *RedisBackend {
	cfg.ApplyDefaults()
	return &RedisBackend{cfg: cfg}
}

func (r *RedisBackend) SeenOrStore(_ context.Context, _, _ string, _ time.Time) (bool, error) {
	if r.cfg.FailClosed {
		return false, ErrBackendUnavailable
	}
	return false, nil
}
