package gateway

import (
	"context"
	"errors"
	"sync"
)

type Service interface {
	Name() string
	Addr() string
	Serve(ctx context.Context) error
}

type Manager struct {
	services []Service
}

func NewManager(services ...Service) *Manager {
	return &Manager{services: services}
}

func (m *Manager) Serve(ctx context.Context) error {
	if len(m.services) == 0 {
		return errors.New("gateway manager requires at least one service")
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, len(m.services))
	var wg sync.WaitGroup
	for _, svc := range m.services {
		svc := svc
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.Serve(runCtx); err != nil {
				if runCtx.Err() != nil || errors.Is(err, context.Canceled) {
					return
				}
				select {
				case errCh <- err:
				default:
				}
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	var firstErr error
	for {
		select {
		case err := <-errCh:
			if err != nil && firstErr == nil {
				firstErr = err
				cancel()
			}
		case <-ctx.Done():
			cancel()
		case <-done:
			if firstErr != nil {
				return firstErr
			}
			return nil
		}
	}
}

type ConnectService struct {
	addr string
	gw   *Gateway
}

func NewConnectService(opts Options) (*ConnectService, error) {
	gw, err := New(opts)
	if err != nil {
		return nil, err
	}
	return &ConnectService{addr: opts.Addr, gw: gw}, nil
}

func (s *ConnectService) Name() string                    { return "http_connect" }
func (s *ConnectService) Addr() string                    { return s.addr }
func (s *ConnectService) Serve(ctx context.Context) error { return s.gw.Serve(ctx) }
