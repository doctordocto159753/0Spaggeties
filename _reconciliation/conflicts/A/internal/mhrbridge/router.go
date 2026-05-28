package mhrbridge

import (
	"context"
	"fmt"

	"falafel/internal/transport"
)

type Path string

const (
	PathDirectGoogle      Path = "direct_google"
	PathLegacyGAS         Path = "legacy_gas"
	PathBootstrapWorker   Path = "bootstrap_worker"
	PathDirectWorker      Path = "direct_worker"
	PathUnsupportedOpaque Path = "unsupported_opaque"
)

type RouteDecision struct {
	Path         Path
	Reason       string
	Target       transport.Target
	IsOpaque     bool
	RequiresMITM bool
	EndpointHint string
}

type Router struct {
	mode       Mode
	classifier *Classifier
	policy     HostPolicy
}

func NewRouter(mode Mode, classifier *Classifier, policy HostPolicy) *Router {
	return &Router{
		mode:       mode,
		classifier: classifier,
		policy:     policy,
	}
}

func (r *Router) Route(_ context.Context, target transport.Target) (RouteDecision, error) {
	if target.Host == "" || target.Port < 1 || target.Port > 65535 {
		return RouteDecision{}, fmt.Errorf("%w: invalid target", ErrNoMHRRoute)
	}
	if r.policy.DenyLoopback && IsPrivateOrLoopbackHost(target.Host) {
		return RouteDecision{}, fmt.Errorf("%w: target denied by policy", ErrNoMHRRoute)
	}
	if r.policy.DenyPrivateIP && IsPrivateOrLoopbackHost(target.Host) {
		return RouteDecision{}, fmt.Errorf("%w: target denied by policy", ErrNoMHRRoute)
	}
	isOpaque := r.classifier.IsOpaqueLikely(target)
	switch r.mode {
	case ModeDirectGoogle:
		if r.classifier.IsGoogleOwned(target.Host) || r.classifier.IsConfiguredDirect(target.Host) {
			return RouteDecision{Path: PathDirectGoogle, Reason: "direct host", Target: target}, nil
		}
		return RouteDecision{}, fmt.Errorf("%w: direct_google host not allowed", ErrDirectHostDenied)
	case ModeLegacyGASJSON:
		if isOpaque {
			return RouteDecision{Path: PathUnsupportedOpaque, Reason: "legacy gas cannot carry opaque stream", Target: target, IsOpaque: true}, nil
		}
		return RouteDecision{Path: PathLegacyGAS, Reason: "legacy gas mode", Target: target}, nil
	case ModeBootstrapWorker:
		return RouteDecision{Path: PathBootstrapWorker, Reason: "bootstrap worker mode", Target: target, IsOpaque: isOpaque}, nil
	case ModeDirectWorker:
		return RouteDecision{Path: PathDirectWorker, Reason: "direct worker mode", Target: target, IsOpaque: isOpaque}, nil
	default:
		return RouteDecision{}, fmt.Errorf("%w: unsupported mode %q", ErrNoMHRRoute, r.mode)
	}
}
