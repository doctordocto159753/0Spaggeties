package postchiha

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"falafel/internal/config"
	corepostchiha "falafel/internal/postchiha"
	"falafel/internal/profile"
	"falafel/internal/secrets"
	"falafel/internal/worker"
)

type Factory struct{}

func (Factory) Name() config.ProfileName { return config.ProfilePostchi }

func (Factory) Build(ctx context.Context, deps profile.BuildDeps) (profile.Runtime, error) {
	cfg := deps.Config.Profiles.Postchi
	outer, err := secrets.LoadRequiredEnv(cfg.Base.PostchiSecretEnv)
	if err != nil {
		return nil, fmt.Errorf("postchiha outer secret: %w", err)
	}
	required := config.DefaultPostchiFinalizerNeeded
	if cfg.Base.FinalizerRequired != nil {
		required = *cfg.Base.FinalizerRequired
	}
	var inner secrets.Secret
	if required {
		inner, err = secrets.LoadRequiredEnv(cfg.Base.EffectiveFinalizerSecretEnv())
		if err != nil {
			return nil, fmt.Errorf("postchiha inner secret: %w", err)
		}
	} else {
		if !cfg.Advanced.Enabled || !cfg.Advanced.DirectEdge.Enabled {
			return nil, errors.New("postchiha requires finalizer unless advanced.direct_edge.enabled is true")
		}
		inner = outer
	}
	specs := make([]worker.Spec, 0, len(cfg.Base.PostchiWorkers))
	for _, w := range cfg.Base.PostchiWorkers {
		if !config.WorkerEffectiveEnabled(w.Enabled) {
			continue
		}
		specs = append(specs, worker.Spec{
			Name:      w.Name,
			Endpoint:  w.ResolvedEndpoint,
			HealthURL: w.HealthURL,
		})
	}
	hc := cfg.Advanced.HealthCheck
	pool, err := worker.NewPool(specs, worker.Options{
		Strategy:          worker.Strategy(cfg.Advanced.PostchiBalancing.Strategy),
		FailureThreshold:  hc.FailureThreshold,
		RecoveryThreshold: hc.RecoveryThreshold,
	})
	if err != nil {
		return nil, err
	}
	loopCtx, loopCancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	if cfg.Advanced.Enabled && hc.Enabled {
		probe := worker.NewHTTPHealthProbe(hc.Timeout)
		loop := &worker.HealthLoop{
			Pool:     pool,
			Probe:    probe,
			Interval: hc.Interval,
			Logger:   deps.Logger.WithFields(map[string]any{"component": "postchi_health"}),
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			loop.Run(loopCtx)
		}()
	}
	stream := cfg.Advanced.Stream
	tune := worker.HTTPTune{
		ForceHTTP2:            true,
		DisableCompression:    false,
		IdleTimeout:           stream.IdleTimeout,
		ResponseHeaderTimeout: 0,
	}
	if tune.IdleTimeout <= 0 {
		tune.IdleTimeout = 90 * time.Second
	}
	dialer, err := corepostchiha.New(corepostchiha.Options{
		PostchiPool: pool,
		Edges:       corepostchiha.EdgesFromConfig(cfg.Base.EdgeWorkers),
		OuterSecret: outer,
		InnerSecret: inner,
		EdgeRouteID: strings.TrimSpace(cfg.Base.EdgeRouteID),
		EdgeHint:    strings.TrimSpace(cfg.Base.EdgeHint),
		Envelope:    cfg.Advanced.Envelope,
		Retry:       cfg.Advanced.Retry,
		DirectEdge:  cfg.Advanced.Enabled && cfg.Advanced.DirectEdge.Enabled,
		HTTPTune:    tune,
	})
	if err != nil {
		loopCancel()
		wg.Wait()
		return nil, err
	}
	stop := func() {
		loopCancel()
		wg.Wait()
	}
	return &Runtime{
		cfg:          cfg,
		dialer:       dialer,
		pool:         pool,
		workerCount:  len(specs),
		healthyCount: len(specs),
		edgeCount:    len(cfg.Base.EdgeWorkers),
		directEdge:   cfg.Advanced.Enabled && cfg.Advanced.DirectEdge.Enabled,
		stop:         stop,
	}, nil
}
