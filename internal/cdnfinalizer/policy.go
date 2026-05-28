package cdnfinalizer

import (
	"context"
	"fmt"

	sharedpolicy "falafel/internal/policy"
	"falafel/internal/transport"
)

type ClientPolicy struct {
	engine *sharedpolicy.Engine
}

func NewClientPolicy(allowedPorts []int, denyPrivateIP, denyLoopback, denyLinkLocal bool) *ClientPolicy {
	engine, _ := sharedpolicy.New(sharedpolicy.Config{
		AllowPorts:        allowedPorts,
		DenyPrivateRanges: denyPrivateIP,
		DenyLoopback:      denyLoopback,
		DenyLinkLocal:     denyLinkLocal,
		DenyMulticast:     true,
		ResolveDomains:    false,
	})
	return &ClientPolicy{engine: engine}
}

func (p *ClientPolicy) CheckTarget(target transport.Target) error {
	if p.engine == nil {
		return fmt.Errorf("%w: policy not configured", ErrPolicyDenied)
	}
	err := p.engine.Check(context.Background(), sharedpolicy.Target{
		Host:    target.Host,
		Port:    target.Port,
		Profile: "cdn_finalizer",
		Purpose: "cdn_finalizer_stream",
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPolicyDenied, err)
	}
	return nil
}
