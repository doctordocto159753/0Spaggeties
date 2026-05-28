package mhrbridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	sharedauth "falafel/internal/auth"
	"falafel/internal/config"
	"falafel/internal/mhrbridge/gas"
	mhrworker "falafel/internal/mhrbridge/worker"
	"falafel/internal/transport"
	coreworker "falafel/internal/worker"
)

type Dialer struct {
	opts         Options
	router       *Router
	gasClient    *gas.Client
	workerClient *mhrworker.Client

	mu     sync.RWMutex
	closed bool
}

type HealthSnapshot struct {
	Mode                string
	GASEnabled          bool
	ScriptCount         int
	ScriptActive        int
	ScriptCooldown      int
	WorkerEnabled       bool
	WorkerEndpointCount int
	DenyPrivateIP       bool
	DenyLoopback        bool
	LastSafeErrorClass  string
}

func NewDialer(opts Options) (*Dialer, error) {
	classifier := NewClassifier(opts.DirectHosts, opts.DenyPrivateIP, opts.DenyLoopback)
	d := &Dialer{
		opts:   opts,
		router: NewRouter(opts.Mode, classifier),
	}
	if opts.Mode == config.MHRModeLegacyGASJSON || opts.Mode == config.MHRModeBootstrapWorker {
		pool, err := gas.NewScriptPool(opts.ScriptIDs, opts.ScriptCooldown429, opts.ScriptCooldownTimeout)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrScriptPoolExhausted, err)
		}
		client, err := gas.NewClient(&http.Client{}, pool, opts.GASHost, opts.GoogleIP, opts.FrontDomain, opts.AuthKey.Reveal(), opts.VerifySSL, opts.RequestTimeout)
		if err != nil {
			return nil, err
		}
		d.gasClient = client
	}
	if opts.Mode == config.MHRModeDirectWorker || opts.Mode == config.MHRModeBootstrapWorker {
		pool, err := coreworker.NewPool(opts.WorkerSpecs, coreworker.Options{
			Strategy:          opts.WorkerStrategy,
			FailureThreshold:  2,
			RecoveryThreshold: 1,
		})
		if err != nil {
			return nil, err
		}
		routeSecret := opts.WorkerSecret.Bytes()
		if !opts.EnvelopeSecret.IsZero() {
			routeSecret = opts.EnvelopeSecret.Bytes()
		}
		keyring, err := sharedauth.NewSingleKeyring("k1", routeSecret)
		if err != nil {
			return nil, err
		}
		routeCodec, err := sharedauth.NewRouteCodec(keyring, sharedauth.CodecConfig{
			Profile:     "mhr_bridge",
			Purpose:     "mhr_worker_stream",
			Audience:    "mhr-worker",
			TokenTTL:    30 * time.Second,
			MaxTokenTTL: 30 * time.Second,
			ClockSkew:   10 * time.Second,
		})
		if err != nil {
			return nil, err
		}
		wc, err := mhrworker.NewClient(pool, opts.WorkerSecret.Reveal(), opts.WorkerTune, routeCodec, opts.LegacyTargetHeaders)
		if err != nil {
			return nil, err
		}
		d.workerClient = wc
	}
	return d, nil
}

func (d *Dialer) Start(context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrClosed
	}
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
		return nil, ErrClosed
	}
	decision, err := d.router.Route(ctx, target)
	if err != nil {
		return nil, err
	}
	switch decision.Path {
	case PathDirectWorker:
		if d.workerClient == nil {
			return nil, ErrWorkerUnavailable
		}
		stream, err := d.workerClient.DialDirect(ctx, target)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrWorkerUnavailable, err)
		}
		return stream, nil
	case PathBootstrapWorker:
		if d.gasClient == nil {
			return nil, ErrGASUnavailable
		}
		if d.workerClient == nil {
			return nil, ErrWorkerUnavailable
		}
		ticket, err := d.gasClient.BootstrapTicket(ctx, target)
		if err != nil {
			if errors.Is(err, gas.ErrScriptPoolExhausted) {
				return nil, fmt.Errorf("%w: %v", ErrScriptPoolExhausted, err)
			}
			return nil, fmt.Errorf("%w: %v", ErrGASUnavailable, err)
		}
		stream, err := d.workerClient.DialViaBootstrap(ctx, target, ticket)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrWorkerUnavailable, err)
		}
		return stream, nil
	case PathLegacyGAS:
		return nil, ErrOpaqueStreamRequiresTeleBridge
	case PathDirectGoogle:
		if !d.router.classifier.IsDirectHost(target) {
			return nil, ErrDirectHostDenied
		}
		return nil, fmt.Errorf("%w: direct_google stream path is not implemented yet", ErrNoMHRRoute)
	case PathUnsupportedOpaque:
		if d.opts.OpaqueStreamStrategy == "telebridge" && d.opts.OpaqueDialer != nil {
			stream, err := d.opts.OpaqueDialer.DialStream(ctx, target)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrOpaqueStreamRequiresTeleBridge, err)
			}
			return stream, nil
		}
		return nil, ErrOpaqueStreamRequiresTeleBridge
	default:
		return nil, ErrNoMHRRoute
	}
}

func (d *Dialer) SnapshotHealth() HealthSnapshot {
	snap := HealthSnapshot{
		Mode:                string(d.opts.Mode),
		WorkerEnabled:       d.workerClient != nil,
		WorkerEndpointCount: len(d.opts.WorkerSpecs),
		DenyPrivateIP:       d.opts.DenyPrivateIP,
		DenyLoopback:        d.opts.DenyLoopback,
	}
	if d.gasClient != nil {
		total, active, cooldown := d.gasClient.SnapshotPool()
		snap.GASEnabled = true
		snap.ScriptCount = total
		snap.ScriptActive = active
		snap.ScriptCooldown = cooldown
	}
	return snap
}
