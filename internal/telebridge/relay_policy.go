package telebridge

import (
	"context"
	"fmt"

	sharedpolicy "falafel/internal/policy"
)

type RelayPolicy struct {
	engine *sharedpolicy.Engine
}

func NewRelayPolicy(cfg PolicyConfig) (*RelayPolicy, error) {
	engine, err := sharedpolicy.New(sharedpolicy.Config{
		AllowPorts:          cfg.AllowPorts,
		AllowDomains:        cfg.AllowDomains,
		AllowDomainSuffixes: cfg.AllowDomains,
		AllowCIDRs:          cfg.AllowCIDRs,
		DenyPrivateRanges:   cfg.DenyPrivateRange,
		DenyLoopback:        cfg.DenyLoopback,
		DenyLinkLocal:       cfg.DenyLinkLocal,
		DenyMulticast:       cfg.DenyMulticast,
		ResolveDomains:      true,
	})
	if err != nil {
		return nil, err
	}
	return &RelayPolicy{engine: engine}, nil
}

func (p *RelayPolicy) Check(host string, port int) error {
	if p.engine == nil {
		return fmt.Errorf("%w: policy not configured", ErrPolicyDenied)
	}
	if err := p.engine.Check(context.Background(), sharedpolicy.Target{
		Host:    host,
		Port:    port,
		Profile: "telebridge",
		Purpose: "telebridge_stream",
	}); err != nil {
		return fmt.Errorf("%w: %v", ErrPolicyDenied, err)
	}
	return nil
}
