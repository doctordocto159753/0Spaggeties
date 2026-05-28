package mhrbridge

import (
	"context"
	"fmt"

	"falafel/internal/config"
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
}

type Router struct {
	mode       config.MHRBridgeMode
	classifier *Classifier
}

func NewRouter(mode config.MHRBridgeMode, classifier *Classifier) *Router {
	return &Router{
		mode:       mode,
		classifier: classifier,
	}
}

func (r *Router) Route(_ context.Context, target transport.Target) (RouteDecision, error) {
	if r.classifier == nil {
		return RouteDecision{}, fmt.Errorf("%w: classifier is nil", ErrNoMHRRoute)
	}
	if err := r.classifier.ValidateTarget(target); err != nil {
		return RouteDecision{}, err
	}
	opaque := r.classifier.IsOpaqueLikely(target)
	if r.classifier.IsDirectHost(target) {
		return RouteDecision{
			Path:         PathDirectGoogle,
			Reason:       "host policy direct",
			Target:       target,
			IsOpaque:     opaque,
			RequiresMITM: false,
		}, nil
	}
	switch r.mode {
	case config.MHRModeLegacyGASJSON:
		if opaque {
			return RouteDecision{Path: PathUnsupportedOpaque, Reason: "legacy gas does not carry opaque streams", Target: target, IsOpaque: true}, nil
		}
		return RouteDecision{
			Path:         PathLegacyGAS,
			Reason:       "legacy gas mode",
			Target:       target,
			IsOpaque:     false,
			RequiresMITM: target.Port == 443,
		}, nil
	case config.MHRModeDirectGoogle:
		return RouteDecision{Path: PathDirectGoogle, Reason: "mode direct_google", Target: target, IsOpaque: opaque}, nil
	case config.MHRModeBootstrapWorker:
		return RouteDecision{Path: PathBootstrapWorker, Reason: "mode bootstrap_worker", Target: target, IsOpaque: opaque}, nil
	case config.MHRModeDirectWorker:
		return RouteDecision{Path: PathDirectWorker, Reason: "mode direct_worker", Target: target, IsOpaque: opaque}, nil
	default:
		return RouteDecision{}, fmt.Errorf("%w: unsupported mode %q", ErrNoMHRRoute, r.mode)
	}
}
