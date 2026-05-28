package reality

import (
	"context"
	"fmt"

	"falafel/internal/config"
	"falafel/internal/profile"
	corereality "falafel/internal/reality"
	"falafel/internal/secrets"
)

type Factory struct{}

func (Factory) Name() config.ProfileName { return config.ProfileReality }

func (Factory) Build(_ context.Context, deps profile.BuildDeps) (profile.Runtime, error) {
	cfg := deps.Config.Profiles.Reality
	uuid, err := secrets.LoadRequiredEnv(cfg.Base.UUIDEnv)
	if err != nil {
		return nil, fmt.Errorf("reality uuid: %w", err)
	}
	publicKey, err := secrets.LoadRequiredEnv(cfg.Base.PublicKeyEnv)
	if err != nil {
		return nil, fmt.Errorf("reality public key: %w", err)
	}
	shortID, err := secrets.LoadRequiredEnv(cfg.Base.ShortIDEnv)
	if err != nil {
		return nil, fmt.Errorf("reality short id: %w", err)
	}
	dialer, err := corereality.New(cfg, uuid, publicKey, shortID)
	if err != nil {
		return nil, err
	}
	deps.Logger.Info("reality dialer constructed (engine starts on first dial)", map[string]any{
		"mode": dialer.Mode(),
	})
	return &Runtime{cfg: cfg, dialer: dialer}, nil
}
