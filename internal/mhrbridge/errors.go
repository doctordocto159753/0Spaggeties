package mhrbridge

import "errors"

var (
	ErrNoMHRRoute                     = errors.New("mhr_bridge: no route for target")
	ErrGASUnavailable                 = errors.New("mhr_bridge: gas unavailable")
	ErrScriptPoolExhausted            = errors.New("mhr_bridge: script pool exhausted")
	ErrOpaqueStreamRequiresTeleBridge = errors.New("mhr_bridge: opaque stream requires telebridge or upstream socks5")
	ErrWorkerUnavailable              = errors.New("mhr_bridge: worker unavailable")
	ErrDirectHostDenied               = errors.New("mhr_bridge: direct host denied")
	ErrSNIPoolEmpty                   = errors.New("mhr_bridge: sni pool is empty")
	ErrClosed                         = errors.New("mhr_bridge: dialer is closed")
)
