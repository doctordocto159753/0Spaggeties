package carrier_test

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"falafel/internal/telebridge/carrier"
	"falafel/internal/transport"
)

func TestDuplexPumpCopiesBothWays(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()

	pump := carrier.DuplexPump{
		BufferPool: transport.NewBufferPool(32 * 1024),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan carrier.PumpResult, 1)
	go func() {
		done <- pump.Run(ctx, left, right)
	}()

	_, _ = left.Write([]byte("abc"))
	buf := make([]byte, 3)
	_, _ = io.ReadFull(right, buf)
	if string(buf) != "abc" {
		t.Fatalf("expected abc, got %q", buf)
	}
	_, _ = right.Write([]byte("xyz"))
	buf2 := make([]byte, 3)
	_, _ = io.ReadFull(left, buf2)
	if string(buf2) != "xyz" {
		t.Fatalf("expected xyz, got %q", buf2)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("duplex pump did not exit on cancel")
	}
}
