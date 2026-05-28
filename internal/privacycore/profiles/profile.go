package profiles

import "falafel/internal/privacycore"

const (
	LowLatency   = "low_latency"
	Browsing     = "browsing"
	TelegramLike = "telegram_like"
	Bulk         = "bulk"
	AIChat       = "ai_chat"
	Custom       = "custom"
)

func Supported() []string {
	return []string{LowLatency, Browsing, TelegramLike, Bulk, AIChat, Custom}
}

func Apply(cfg privacycore.Config, name string) (privacycore.Config, error) {
	cfg.TrafficProfile = name
	cfg.TrafficProfileMode = "preset"
	cfg.ApplyDefaults()
	if err := cfg.Validate(true); err != nil {
		return privacycore.Config{}, err
	}
	return cfg, nil
}
