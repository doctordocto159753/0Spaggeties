package carrier

import (
	"context"
	"io"

	"falafel/internal/telebridge/endpoint"
)

type FallbackCarrier struct {
	Primary             Carrier
	Fallback            Carrier
	FallbackEndpoint    endpoint.Endpoint
	FallbackProvider    endpoint.Provider
	MaxFallbackAttempts int
}

func (c *FallbackCarrier) Name() string { return c.Primary.Name() + "+fallback" }

func (c *FallbackCarrier) Open(ctx context.Context, ep endpoint.Endpoint, spec StreamSpec) (io.ReadWriteCloser, error) {
	stream, err := c.Primary.Open(ctx, ep, spec)
	if err == nil {
		return stream, nil
	}
	if status, ok := err.(HTTPStatusError); ok && status.AuthOrPolicyFailure() {
		return nil, err
	}
	if c.Fallback == nil || c.FallbackEndpoint.URL == "" {
		if c.FallbackProvider == nil {
			return nil, err
		}
	}
	if c.FallbackProvider == nil {
		return c.Fallback.Open(ctx, c.FallbackEndpoint, spec)
	}
	attempts := c.MaxFallbackAttempts
	if attempts <= 0 {
		attempts = 3
	}
	var lastErr error = err
	for i := 0; i < attempts; i++ {
		fallbackEP, pickErr := c.FallbackProvider.Pick(ctx, "stream")
		if pickErr != nil {
			return nil, lastErr
		}
		stream, openErr := c.Fallback.Open(ctx, fallbackEP, spec)
		c.FallbackProvider.Report(ctx, fallbackEP, endpoint.DialResult{Err: openErr})
		if openErr == nil {
			return stream, nil
		}
		lastErr = openErr
		if status, ok := openErr.(HTTPStatusError); ok && status.AuthOrPolicyFailure() {
			return nil, openErr
		}
	}
	return nil, lastErr
}

func (c *FallbackCarrier) Health(ctx context.Context, ep endpoint.Endpoint) Health {
	return c.Primary.Health(ctx, ep)
}
