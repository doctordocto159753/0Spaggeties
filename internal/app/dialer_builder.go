package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"falafel/internal/cdnfinalizer"
	"falafel/internal/config"
	"falafel/internal/ech"
	"falafel/internal/logging"
	"falafel/internal/mhrbridge"
	"falafel/internal/national"
	"falafel/internal/postchiha"
	"falafel/internal/privacycore"
	"falafel/internal/reality"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/worker"
)

func DefaultDialerFactory(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error) {
	switch profile {
	case config.ProfileNational:
		return buildNational(ctx, cfg.Profiles.National, logger)
	case config.ProfileReality:
		return buildReality(cfg.Profiles.Reality, logger)
	case config.ProfilePostchi:
		return buildPostchiha(ctx, cfg.Profiles.Postchi, logger)
	case config.ProfileMHRBridge:
		return buildMHRBridge(cfg.Profiles.MHRBridge, logger)
	case config.ProfileCDNFinalizer:
		return buildCDNFinalizer(cfg.Profiles.CDNFinalizer, cfg.PrivacyCore, cfg.ECH, logger)
	}
	return nil, nil, fmt.Errorf("unhandled profile %q", profile)
}

func StreamBufferKiB(cfg *config.AppConfig, profile config.ProfileName) int {
	switch profile {
	case config.ProfileNational:
		return cfg.Profiles.National.Advanced.Transport.StreamCopyBufferKiB
	case config.ProfileReality:
		return cfg.Profiles.Reality.Advanced.Stream.CopyBufferKiB
	case config.ProfilePostchi:
		return cfg.Profiles.Postchi.Advanced.Stream.CopyBufferKiB
	case config.ProfileMHRBridge:
		return cfg.Profiles.MHRBridge.Advanced.Transport.StreamCopyBufferKiB
	case config.ProfileCDNFinalizer:
		return cfg.Profiles.CDNFinalizer.Advanced.Stream.CopyBufferKiB
	}
	return config.DefaultStreamCopyBufferKiB
}

func buildNational(ctx context.Context, cfg config.NationalProfile, logger *logging.Logger) (transport.StreamDialer, func(), error) {
	secret, err := secrets.LoadRequiredEnv(cfg.Base.SecretEnv)
	if err != nil {
		return nil, nil, err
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
		return nil, nil, err
	}
	loopCtx, loopCancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	if cfg.Advanced.Enabled && hc.Enabled {
		probe := worker.NewHTTPHealthProbe(hc.Timeout)
		loop := &worker.HealthLoop{
			Pool:     pool,
			Probe:    probe,
			Interval: hc.Interval,
			Logger:   logger.WithFields(map[string]any{"component": "national_health"}),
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
		return nil, nil, err
	}
	closer := func() {
		loopCancel()
		wg.Wait()
	}
	return dialer, closer, nil
}

func buildReality(cfg config.RealityProfile, logger *logging.Logger) (transport.StreamDialer, func(), error) {
	uuid, err := secrets.LoadRequiredEnv(cfg.Base.UUIDEnv)
	if err != nil {
		return nil, nil, err
	}
	pubKey, err := secrets.LoadRequiredEnv(cfg.Base.PublicKeyEnv)
	if err != nil {
		return nil, nil, err
	}
	shortID, err := secrets.LoadRequiredEnv(cfg.Base.ShortIDEnv)
	if err != nil {
		return nil, nil, err
	}
	dialer, err := reality.New(cfg, uuid, pubKey, shortID)
	if err != nil {
		return nil, nil, err
	}
	logger.Info("reality dialer constructed (engine starts on first dial)", map[string]any{
		"mode": dialer.Mode(),
	})
	return dialer, func() { _ = dialer.Close() }, nil
}

func buildPostchiha(ctx context.Context, cfg config.PostchiProfile, logger *logging.Logger) (transport.StreamDialer, func(), error) {
	outer, err := secrets.LoadRequiredEnv(cfg.Base.PostchiSecretEnv)
	if err != nil {
		return nil, nil, err
	}
	required := config.DefaultPostchiFinalizerNeeded
	if cfg.Base.FinalizerRequired != nil {
		required = *cfg.Base.FinalizerRequired
	}
	var inner secrets.Secret
	if required {
		inner, err = secrets.LoadRequiredEnv(cfg.Base.EffectiveFinalizerSecretEnv())
		if err != nil {
			return nil, nil, err
		}
	} else {
		if !cfg.Advanced.Enabled || !cfg.Advanced.DirectEdge.Enabled {
			return nil, nil, errors.New("postchiha requires finalizer unless advanced.direct_edge.enabled is true")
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
		return nil, nil, err
	}
	loopCtx, loopCancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	if cfg.Advanced.Enabled && hc.Enabled {
		probe := worker.NewHTTPHealthProbe(hc.Timeout)
		loop := &worker.HealthLoop{
			Pool:     pool,
			Probe:    probe,
			Interval: hc.Interval,
			Logger:   logger.WithFields(map[string]any{"component": "postchi_health"}),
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
	dialer, err := postchiha.New(postchiha.Options{
		PostchiPool: pool,
		Edges:       postchiha.EdgesFromConfig(cfg.Base.EdgeWorkers),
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
		return nil, nil, err
	}
	closer := func() {
		loopCancel()
		wg.Wait()
	}
	return dialer, closer, nil
}

func buildMHRBridge(cfg config.MHRBridgeProfile, logger *logging.Logger) (transport.StreamDialer, func(), error) {
	var (
		authKey      secrets.Secret
		workerSecret secrets.Secret
		envelope     secrets.Secret
		err          error
	)
	mode := cfg.Mode()
	if mode == config.MHRModeLegacyGASJSON || mode == config.MHRModeBootstrapWorker {
		authKey, err = secrets.LoadRequiredEnv(cfg.Base.AuthKeyEnv)
		if err != nil {
			return nil, nil, err
		}
	}
	if mode == config.MHRModeDirectWorker || mode == config.MHRModeBootstrapWorker {
		workerSecret, err = secrets.LoadRequiredEnv(cfg.Base.WorkerSecretEnv)
		if err != nil {
			return nil, nil, err
		}
	}
	if strings.TrimSpace(cfg.Base.EnvelopeSecretEnv) != "" {
		envelope, err = secrets.LoadRequiredEnv(cfg.Base.EnvelopeSecretEnv)
		if err != nil {
			return nil, nil, err
		}
	}
	opts, err := mhrbridge.BuildOptions(cfg, logger.WithFields(map[string]any{"component": "mhr_bridge"}), authKey, workerSecret, envelope)
	if err != nil {
		return nil, nil, err
	}
	dialer, err := mhrbridge.NewDialer(opts)
	if err != nil {
		return nil, nil, err
	}
	if err := dialer.Start(context.Background()); err != nil {
		return nil, nil, err
	}
	return dialer, func() { _ = dialer.Close() }, nil
}

func buildCDNFinalizer(cfg config.CDNFinalizerProfile, privacyCfg privacycore.Config, echCfg ech.Config, logger *logging.Logger) (transport.StreamDialer, func(), error) {
	secret, err := secrets.LoadRequiredEnv(cfg.Base.SecretEnv)
	if err != nil {
		return nil, nil, err
	}
	var privacySecret secrets.Secret
	if privacyCfg.Enabled {
		privacySecret, err = secrets.LoadRequiredEnv(privacyCfg.Encryption.KeyEnv)
		if err != nil {
			return nil, nil, err
		}
	}
	opts, err := cdnfinalizer.BuildOptions(cfg, secret, privacySecret, privacyCfg, echCfg, logger.WithFields(map[string]any{"component": "cdn_finalizer"}))
	if err != nil {
		return nil, nil, err
	}
	dialer, err := cdnfinalizer.NewDialer(opts)
	if err != nil {
		return nil, nil, err
	}
	if err := dialer.Start(context.Background()); err != nil {
		return nil, nil, err
	}
	return dialer, func() { _ = dialer.Close() }, nil
}
