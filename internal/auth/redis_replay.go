package auth

import (
	"context"
	"errors"
	"time"
)

var ErrRedisReplayNotImplemented = errors.New("auth: redis replay cache not implemented")

type RedisReplayCache struct{}

func NewRedisReplayCache() *RedisReplayCache { return &RedisReplayCache{} }

func (r *RedisReplayCache) SeenOrStore(_ context.Context, _ string, _ string, _ time.Time) (bool, error) {
	return false, ErrRedisReplayNotImplemented
}
