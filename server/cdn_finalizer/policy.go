package cdnfinalizer

import (
	"context"
	"fmt"

	sharedpolicy "falafel/internal/policy"
)

type DestinationPolicy struct {
	engine *sharedpolicy.Engine
}

func NewDestinationPolicy(cfg PolicyConfig) *DestinationPolicy {
	engine, _ := sharedpolicy.New(sharedpolicy.Config{
		AllowPorts:        cfg.AllowPorts,
		DenyPrivateRanges: cfg.DenyPrivateRanges,
		DenyLoopback:      cfg.DenyLoopback,
		DenyLinkLocal:     cfg.DenyLinkLocal,
		DenyMulticast:     cfg.DenyMulticast,
		ResolveDomains:    true,
	})
	return &DestinationPolicy{engine: engine}
}

func (p *DestinationPolicy) Check(host string, port int) error {
	if p.engine == nil {
		return fmt.Errorf("policy not configured")
	}
	return p.engine.Check(context.Background(), sharedpolicy.Target{
		Host:    host,
		Port:    port,
		Profile: "cdn_finalizer",
		Purpose: "cdn_finalizer_stream",
	})
}
