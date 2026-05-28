package telebridge

import "errors"

var (
	ErrNoEndpointAvailable = errors.New("telebridge: no endpoint available")
	ErrSessionLimit        = errors.New("telebridge: session limit reached")
	ErrSessionOpenTimeout  = errors.New("telebridge: session open timeout")
	ErrPolicyDenied        = errors.New("telebridge: policy denied")
	ErrAuthFailed          = errors.New("telebridge: auth failed")
	ErrReplayRejected      = errors.New("telebridge: replay rejected")
	ErrCarrierOpenFailed   = errors.New("telebridge: carrier open failed")
	ErrTeleBridgeDisabled  = errors.New("telebridge: client role listener disabled")
	ErrClosed              = errors.New("telebridge: service closed")
)
