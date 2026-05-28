// Package transport carries the profile-neutral dialer contract.
//
// The interface intentionally hides every per-profile detail so callers (the
// gateway and any future inbound) only depend on the Go-standard
// io.ReadWriteCloser. Decisions about endpoints, secrets, and load balancing
// live in the profile-specific dialer constructors, not here.
package transport

import (
	"context"
	"io"
)

// Target identifies the destination requested by an inbound client.
type Target struct {
	Host string
	Port int
}

// StreamDialer is the only abstraction the gateway depends on. It must:
//
//   - Block until the upstream stream is established, OR fail before any
//     bytes are forwarded. Once Dial returns a stream, the caller assumes
//     full-duplex semantics and never retries.
//   - Honor context cancellation for pre-stream timeouts. After the stream
//     is established the context only governs cancellation, never replay.
//   - Return a valid io.ReadWriteCloser whose Close releases all attached
//     resources (sockets, buffers, goroutines, replay slots).
type StreamDialer interface {
	DialStream(ctx context.Context, target Target) (io.ReadWriteCloser, error)
}

// StreamDialerFunc adapts an ordinary function so it satisfies StreamDialer.
type StreamDialerFunc func(ctx context.Context, target Target) (io.ReadWriteCloser, error)

func (f StreamDialerFunc) DialStream(ctx context.Context, target Target) (io.ReadWriteCloser, error) {
	return f(ctx, target)
}

// HalfCloser describes a connection that supports independent EOF on each
// direction. The pump helpers detect it via type assertion so they can
// half-close instead of tearing down the whole socket prematurely.
type HalfCloser interface {
	CloseWrite() error
}
