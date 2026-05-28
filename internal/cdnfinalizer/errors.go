package cdnfinalizer

import "errors"

var (
	ErrNoEndpointAvailable  = errors.New("cdn_finalizer: no endpoint available")
	ErrEndpointUnhealthy    = errors.New("cdn_finalizer: endpoint unhealthy")
	ErrAuthSealFailed       = errors.New("cdn_finalizer: route seal failed")
	ErrPolicyDenied         = errors.New("cdn_finalizer: policy denied")
	ErrStreamRejected       = errors.New("cdn_finalizer: stream rejected")
	ErrFinalizerUnavailable = errors.New("cdn_finalizer: finalizer unavailable")
	ErrClosed               = errors.New("cdn_finalizer: dialer is closed")
)
