package app

import "errors"

var (
	ErrConfigInvalid = errors.New("app: config invalid")
	ErrProfileBuild  = errors.New("app: profile build failed")
	ErrProfileStart  = errors.New("app: profile start failed")
	ErrGatewayStart  = errors.New("app: gateway start failed")
	ErrRuntimeState  = errors.New("app: invalid runtime state")
)
