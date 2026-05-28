package mhrbridge

import (
	"context"
	"fmt"
	"io"
	"sync"

	"falafel/internal/mhrbridge/gas"
	mhrworker "falafel/internal/mhrbridge/worker"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

type Dialer struct {
	router       *Router
	gasClient    *gas.Client
	workerClient *mhrworker.Client
	opts         Options

	mu      sync.RWMutex
	started bool
	closed  bool
}

func NewDialer(opts Options) (*Dialer, error) {
	classifier := NewClassifier(opts.Policy.DirectHosts)
	router := NewRouter(opts.Mode, classifier, opts.Policy)

	var gasClient *gas.Client
	if opts.GAS.Enabled {
		pool, err := gas.NewScriptPool(opts.GAS.ScriptIDs)
		if err != nil {
			return nil, err
		}
		gasClient = gas.NewClient(gas.ClientOptions{
			Pool:           pool,
			GASHost:        opts.GAS.GASHost,
			RequestTimeout: opts.GAS.RequestTimeout,
		})
	}

	var workerClient *mhrworker.Client
	if opts.Worker.Enabled {
		endpoints := make([]mhrworker.Endpoint, 0, len(opts.Worker.Endpoints))
		for _, endpoint := range opts.Worker.Endpoints {
			endpoints = append(endpoints, mhrworker.Endpoint{
				Name:         endpoint.Name,
				Weight:       endpoint.Weight,
				HealthURL:    endpoint.HealthURL,
				StreamURL:    endpoint.StreamURL,
				BootstrapURL: endpoint.BootstrapURL,
				LegacyURL:    endpoint.LegacyURL,
				Identity:     endpoint.Identity,
			})
		}
		transportTune := worker.HTTPTune{
			ForceHTTP2:            true,
			DisableCompression:    false,
			IdleTimeout:           opts.Timeout,
			ResponseHeaderTimeout: 0,
		}
		client, err := mhrworker.NewClient(endpoints, opts.Worker.Strategy, transportTune)
		if err != nil {
			return nil, err
		}
		workerClient = client
	}

	return &Dialer{
		router:       router,
		gasClient:    gasClient,
		workerClient: workerClient,
		opts:         opts,
	}, nil
}

func (d *Dialer) Start(context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrNoMHRRoute
	}
	d.started = true
	return nil
}

func (d *Dialer) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return nil
}

func (d *Dialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	d.mu.RLock()
	closed := d.closed
	d.mu.RUnlock()
	if closed {
		return nil, ErrNoMHRRoute
	}
	decision, err := d.router.Route(ctx, target)
	if err != nil {
		return nil, err
	}
	switch decision.Path {
	case PathDirectGoogle:
		return nil, fmt.Errorf("%w: direct_google stream path not implemented yet", ErrNoMHRRoute)
	case PathLegacyGAS:
		return nil, fmt.Errorf("%w: legacy_gas_json does not provide raw stream path", ErrOpaqueStreamRequiresTeleBridge)
	case PathBootstrapWorker:
		if d.gasClient == nil || d.workerClient == nil {
			return nil, ErrGASUnavailable
		}
		ticket, err := d.gasClient.BootstrapTicket(ctx, gas.BootstrapRequest{
			AuthKey:    d.opts.GAS.AuthKey.Reveal(),
			TargetHost: target.Host,
			TargetPort: target.Port,
			Mode:       string(d.opts.Mode),
		})
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrGASUnavailable, err)
		}
		return d.workerClient.DialViaBootstrap(ctx, target, ticket)
	case PathDirectWorker:
		if d.workerClient == nil {
			return nil, ErrWorkerUnavailable
		}
		return d.workerClient.DialDirect(ctx, target)
	case PathUnsupportedOpaque:
		return nil, ErrOpaqueStreamRequiresTeleBridge
	default:
		return nil, ErrNoMHRRoute
	}
}

func (d *Dialer) SnapshotHealth() map[string]any {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return map[string]any{
		"mode":           string(d.opts.Mode),
		"started":        d.started,
		"closed":         d.closed,
		"gas_enabled":    d.opts.GAS.Enabled,
		"worker_enabled": d.opts.Worker.Enabled,
		"script_count":   len(d.opts.GAS.ScriptIDs),
		"worker_count":   len(d.opts.Worker.Endpoints),
		"sni_pool_size":  len(d.opts.Direct.SNIHosts),
	}
}
