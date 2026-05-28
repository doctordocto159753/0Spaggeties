package profile

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"falafel/internal/config"
	"falafel/internal/national"
	"falafel/internal/secrets"
	"falafel/internal/worker"
)

var ErrNotImplemented = errors.New("profile not implemented")

type staticFactory struct {
	name  config.ProfileName
	build func(context.Context, BuildDeps) (Runtime, error)
}

func (f staticFactory) Name() config.ProfileName { return f.name }
func (f staticFactory) Build(ctx context.Context, deps BuildDeps) (Runtime, error) {
	return f.build(ctx, deps)
}

func NationalFactory() Factory {
	return staticFactory{name: config.ProfileNational, build: buildNationalRuntime}
}

func NotImplementedFactory(name config.ProfileName) Factory {
	return staticFactory{name: name, build: buildNotImplemented(name)}
}

func buildNotImplemented(name config.ProfileName) func(context.Context, BuildDeps) (Runtime, error) {
	return func(context.Context, BuildDeps) (Runtime, error) {
		return nil, fmt.Errorf("%w: %s", ErrNotImplemented, name)
	}
}

func buildNationalRuntime(ctx context.Context, deps BuildDeps) (Runtime, error) {
	cfg := deps.Config.Profiles.National
	secret, err := secrets.LoadRequiredEnv(cfg.Base.SecretEnv)
	if err != nil {
		return nil, err
	}
	specs := make([]worker.Spec, 0, len(cfg.Base.Workers))
	for _, w := range cfg.Base.Workers {
		if !config.WorkerEffectiveEnabled(w.Enabled) {
			continue
		}
		specs = append(specs, worker.Spec{
			Name:      w.Name,
			Endpoint:  w.ResolvedEndpoint,
			HealthURL: w.HealthURL,
			Weight:    w.Weight,
		})
	}
	hc := cfg.Advanced.LoadBalancing.HealthCheck
	pool, err := worker.NewPool(specs, worker.Options{
		Strategy:          worker.Strategy(cfg.Advanced.LoadBalancing.Strategy),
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
			Logger:   deps.Logger.WithFields(map[string]any{"component": "national_health"}),
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			loop.Run(loopCtx)
		}()
	}
	dialer, err := national.New(national.Options{
		Pool:         pool,
		Secret:       secret,
		Transport:    cfg.Advanced.Transport,
		Retry:        cfg.Advanced.LoadBalancing.Retry,
		TokenVersion: 1,
	})
	if err != nil {
		loopCancel()
		wg.Wait()
		return nil, err
	}
	closer := func() {
		loopCancel()
		wg.Wait()
	}
	return NewDialerRuntime(string(config.ProfileNational), dialer, closer, nil), nil
}
