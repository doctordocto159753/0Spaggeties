package endpoint

import "time"

type RotationConfig struct {
	Enabled                  bool          `yaml:"enabled"`
	Strategy                 string        `yaml:"strategy"`
	Cooldown                 time.Duration `yaml:"cooldown"`
	FailureThreshold         int           `yaml:"failure_threshold"`
	SuccessRecoveryThreshold int           `yaml:"success_recovery_threshold"`
	MaxParallelProbe         int           `yaml:"max_parallel_probe"`
	RotateOnSession          bool          `yaml:"rotate_on_session"`
	StickySession            bool          `yaml:"sticky_session"`
	PrivacyCostWeight        float64       `yaml:"privacy_cost_weight"`
}

func DefaultRotationConfig() RotationConfig {
	return RotationConfig{
		Enabled:                  true,
		Strategy:                 "health_aware",
		Cooldown:                 30 * time.Second,
		FailureThreshold:         3,
		SuccessRecoveryThreshold: 2,
		MaxParallelProbe:         8,
		RotateOnSession:          true,
		StickySession:            true,
		PrivacyCostWeight:        0.3,
	}
}

func (c *RotationConfig) ApplyDefaults() {
	def := DefaultRotationConfig()
	if c.Strategy == "" {
		c.Strategy = def.Strategy
	}
	if c.Cooldown == 0 {
		c.Cooldown = def.Cooldown
	}
	if c.FailureThreshold == 0 {
		c.FailureThreshold = def.FailureThreshold
	}
	if c.SuccessRecoveryThreshold == 0 {
		c.SuccessRecoveryThreshold = def.SuccessRecoveryThreshold
	}
	if c.MaxParallelProbe == 0 {
		c.MaxParallelProbe = def.MaxParallelProbe
	}
	if c.PrivacyCostWeight == 0 {
		c.PrivacyCostWeight = def.PrivacyCostWeight
	}
}
