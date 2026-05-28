package gateway_test

import (
	"context"
	"errors"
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
