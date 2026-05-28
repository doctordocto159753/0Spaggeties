package ech

import "errors"

var (
	ErrInvalidConfig = errors.New("ech: invalid config")
	ErrUnavailable   = errors.New("ech: unavailable")
	ErrRejected      = errors.New("ech: rejected")
	ErrStaleConfig   = errors.New("ech: stale config")
)
