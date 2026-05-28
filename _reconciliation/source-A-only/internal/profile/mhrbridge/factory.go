package mhrbridge

import (
	"context"
	"fmt"

	"falafel/internal/config"
	coremhr "falafel/internal/mhrbridge"
	"falafel/internal/profile"
	"falafel/internal/secrets"
)

type Factory struct{}

func (Factory) Name() config.ProfileName { return config.ProfileMHRBridge }

func (Factory) Build(_ context.Context, deps profile.BuildDeps) (profile.Runtime, error) {
	cfg := deps.Config.Profiles.MHRBridge
	mode := config.NormalizeMHRMode(cfg.Base.Mode)

	var authKey secrets.Secret
	if cfg.Base.GAS.Enabled {
		loaded, err := secrets.LoadRequiredEnv(cfg.Base.GAS.AuthKeyEnv)
		if err != nil {
			return nil, fmt.Errorf("mhr auth key: %w", err)
		}
		authKey = loaded
	}

	var workerSecret secrets.Secret
	if cfg.Base.Worker.Enabled {
		loaded, err := secrets.LoadRequiredEnv(cfg.Base.Worker.SecretEnv)
		if err != nil {
			return nil, fmt.Errorf("mhr worker secret: %w", err)
		}
		workerSecret = loaded
	}

	var envelopeSecret secrets.Secret
	if cfg.Advanced.Enabled && cfg.Advanced.Crypto.EnvelopeSecretEnv != "" {
		loaded, err := secrets.LoadRequiredEnv(cfg.Advanced.Crypto.EnvelopeSecretEnv)
		if err != nil {
			return nil, fmt.Errorf("mhr envelope secret: %w", err)
		}
		envelopeSecret = loaded
	}

	opts := coremhr.BuildOptions(cfg, deps.Logger, authKey, workerSecret, envelopeSecret)
	opts.Mode = coremhr.Mode(mode)
	dialer, err := coremhr.NewDialer(opts)
	if err != nil {
		return nil, err
	}
	return &Runtime{
		cfg:    cfg,
		dialer: dialer,
	}, nil
}
