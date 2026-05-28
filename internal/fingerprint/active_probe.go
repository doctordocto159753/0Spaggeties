package fingerprint

func ActiveProbeSignatureSafe(cfg Config) bool {
	cfg.ApplyDefaults()
	return cfg.ActiveProbeResponse.GenericUnauthorized &&
		cfg.ActiveProbeResponse.UniformFailureDelay &&
		cfg.ActiveProbeResponse.HideVersionBeforeAuth
}
