//go:build !unix && !windows

package transport_test

import (
	"net"
	"testing"
)

func newLocalTCPListener(tb testing.TB) net.Listener {
	tb.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatalf("listen: %v", err)
	}
	return ln
}
