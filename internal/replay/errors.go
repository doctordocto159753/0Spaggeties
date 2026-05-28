package replay

import "errors"

var (
	ErrInvalidConfig      = errors.New("replay: invalid config")
	ErrBackendUnavailable = errors.New("replay: backend unavailable")
)
