package profile_test

import (
	"context"
	"io"
	"sync/atomic"
	"testing"

	"falafel/internal/profile"
	"falafel/internal/transport"
)

type fakeDialer struct{}

func (fakeDialer) DialStream(context.Context, transport.Target) (io.ReadWriteCloser, error) {
	return nil, nil
}

func TestDialerAdapterReturnsOriginalDialer(t *testing.T) {
	d := fakeDialer{}
	rt := profile.NewDialerRuntime("x", d, nil, nil)
	if rt.Dialer() != d {
		t.Fatal("expected same dialer value")
	}
}

func TestDialerAdapterStopCallsCloserOnce(t *testing.T) {
	var calls atomic.Int32
	rt := profile.NewDialerRuntime("x", fakeDialer{}, func() { calls.Add(1) }, nil)
	_ = rt.Stop(context.Background())
	_ = rt.Stop(context.Background())
	if calls.Load() != 1 {
		t.Fatalf("closer called %d times", calls.Load())
	}
}
