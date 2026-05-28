package fingerprint

type Warning struct {
	Code     string
	Message  string
	Severity string
}

func ValidateWithTraffic(cfg Config, trafficProfile string, production bool) ([]Warning, error) {
	cfg.ApplyDefaults()
	warnings := make([]Warning, 0)
	if err := cfg.Validate(production); err != nil {
		return warnings, err
	}
	if cfg.Profile == ProfileChromeLike {
		warnings = append(warnings, Warning{Code: "chrome_like_best_effort", Severity: "medium", Message: "chrome_like is best-effort and not indistinguishable"})
	}
	switch trafficProfile {
	case "bulk":
		if cfg.Profile == ProfileChromeLike {
			warnings = append(warnings, Warning{Code: "fingerprint_traffic_mismatch", Severity: "medium", Message: "chrome_like plus bulk shaping can be inconsistent"})
		}
	case "low_latency":
		warnings = append(warnings, Warning{Code: "low_latency_minimal_shaping", Severity: "info", Message: "low_latency preserves interactivity and uses minimal shaping"})
	}
	if cfg.Strict && len(warnings) > 0 {
		return warnings, ErrInvalidConfig
	}
	return warnings, nil
}
