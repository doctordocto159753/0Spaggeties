package dnsstrategy

import "errors"

var (
	ErrInvalidConfig         = errors.New("invalid dns strategy config")
	ErrLocalTargetResolution = errors.New("local target DNS resolution is blocked")
	ErrNoResolver            = errors.New("resolver not found")
	ErrExpectIPMismatch      = errors.New("resolved IP did not match expect_ips")
	ErrPolicyRejected        = errors.New("DNS post-resolve policy rejected address")
	ErrPrivateAddress        = errors.New("private address rejected")
)
