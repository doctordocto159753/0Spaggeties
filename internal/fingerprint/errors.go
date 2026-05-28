package fingerprint

import "errors"

var (
	ErrInvalidConfig      = errors.New("fingerprint: invalid configuration")
	ErrUnsupportedProfile = errors.New("fingerprint: unsupported profile")
	ErrUTLSUnavailable    = errors.New("fingerprint: chrome_like requires uTLS support to be explicitly wired")
)
