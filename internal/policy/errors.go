package policy

import "errors"

var (
	ErrTargetMalformed      = errors.New("policy: target malformed")
	ErrPortDenied           = errors.New("policy: port denied")
	ErrDomainDenied         = errors.New("policy: domain denied")
	ErrCIDRDenied           = errors.New("policy: cidr denied")
	ErrPrivateRangeDenied   = errors.New("policy: private range denied")
	ErrLoopbackDenied       = errors.New("policy: loopback denied")
	ErrLinkLocalDenied      = errors.New("policy: link-local denied")
	ErrMulticastDenied      = errors.New("policy: multicast denied")
	ErrResolutionPolicyFail = errors.New("policy: resolution failed")
)
