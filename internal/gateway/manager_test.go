package gateway_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"falafel/internal/gateway"
)

type fakeService struct {
	name string
	addr string
	err  error
	hit  atomic.Int32
}

func (s *fakeService) Name() string { return s.name }
func (s *fakeService) Addr() string { return s.addr }
func (s *fakeService) Serve(ctx context.Context) error {
	s.hit.Add(1)
	if s.err != nil {
		return s.err
	}
	<-ctx.Done()
	return nil
}

func TestManagerServeRunsAllServices(t *testing.T) {
	s1 := &fakeService{name: "a", addr: "1"}
	s2 := &fakeService{name: "b", addr: "2"}
	m := gateway.NewManager(s1, s2)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- m.Serve(ctx) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serve returned err: %v", err)
	}
	if s1.hit.Load() == 0 || s2.hit.Load() == 0 {
		t.Fatal("expected both services to run")
	}
}

func TestManagerServeReturnsServiceError(t *testing.T) {
	s1 := &fakeService{name: "a", addr: "1", err: errors.New("boom")}
	m := gateway.NewManager(s1)
	err := m.Serve(context.Background())
	if err == nil {
		t.Fatal("expected service error")
	}
}

type blockingService struct {
	name     string
	addr     string
	started  chan struct{}
	canceled chan struct{}
}

func (s *blockingService) Name() string { return s.name }
func (s *blockingService) Addr() string { return s.addr }
func (s *blockingService) Serve(ctx context.Context) error {
	select {
	case <-s.started:
	default:
		close(s.started)
	}
	<-ctx.Done()
	select {
	case <-s.canceled:
	default:
		close(s.canceled)
	}
	return nil
}

type immediateFailService struct {
	name string
	addr string
	err  error
}

func (s *immediateFailService) Name() string { return s.name }
func (s *immediateFailService) Addr() string { return s.addr }
func (s *immediateFailService) Serve(context.Context) error {
	if s.err != nil {
		return s.err
	}
	return fmt.Errorf("failure")
}

func TestManagerServeCancelsOtherServicesOnFirstError(t *testing.T) {
	boom := errors.New("boom")
	blocker := &blockingService{
		name:     "blocker",
		addr:     "127.0.0.1:1",
		started:  make(chan struct{}),
		canceled: make(chan struct{}),
	}
	failer := &immediateFailService{name: "failing", addr: "127.0.0.1:2", err: boom}
	m := gateway.NewManager(blocker, failer)
	err := m.Serve(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	select {
	case <-blocker.started:
	case <-time.After(2 * time.Second):
		t.Fatal("blocking service did not start")
	}
	select {
	case <-blocker.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("blocking service was not canceled/drained after first error")
	}
}
