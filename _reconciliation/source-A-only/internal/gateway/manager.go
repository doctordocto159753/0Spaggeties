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
	errCh := make(chan error, len(m.services))
	var wg sync.WaitGroup
	for _, svc := range m.services {
		svc := svc
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.Serve(ctx); err != nil && ctx.Err() == nil {
				errCh <- err
			}
		}()
	}
	select {
	case <-ctx.Done():
		wg.Wait()
		return nil
	case err := <-errCh:
		return err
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
