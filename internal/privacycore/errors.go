package privacycore

import "errors"

var (
	ErrInvalidConfig      = errors.New("privacycore: invalid config")
	ErrUnsupportedVersion = errors.New("privacycore: unsupported wire version")
	ErrUnsupportedFrame   = errors.New("privacycore: unsupported frame type")
	ErrAuthFailed         = errors.New("privacycore: authentication failed")
	ErrReplay             = errors.New("privacycore: replay rejected")
	ErrExpired            = errors.New("privacycore: frame expired")
	ErrFuture             = errors.New("privacycore: frame issued too far in the future")
	ErrWrongKeyID         = errors.New("privacycore: wrong key id")
	ErrWrongSession       = errors.New("privacycore: wrong session id")
	ErrWrongContext       = errors.New("privacycore: wrong profile or purpose")
	ErrClosed             = errors.New("privacycore: stream closed")
	ErrProtocol           = errors.New("privacycore: protocol error")
	ErrQueueFull          = errors.New("privacycore: scheduler queue full")
	ErrOverheadExceeded   = errors.New("privacycore: padding overhead exceeded")
)
