package adaptive

import (
	"fmt"
	"time"
)

type Config struct {
	Enabled                 bool          `yaml:"enabled"`
	MinUpdateInterval       time.Duration `yaml:"min_update_interval"`
	MaxJitter               time.Duration `yaml:"max_jitter"`
	MaxPaddingOverhead      float64       `yaml:"max_padding_overhead"`
	ReduceCoverOnCongestion bool          `yaml:"reduce_cover_on_congestion"`
	PreserveLowLatency      bool          `yaml:"preserve_low_latency"`
	MaxCoverProbability     float64       `yaml:"max_cover_probability"`
}

func DefaultConfig() Config {
	return Config{
		MinUpdateInterval:       5 * time.Second,
		MaxJitter:               100 * time.Millisecond,
		MaxPaddingOverhead:      0.20,
		ReduceCoverOnCongestion: true,
		PreserveLowLatency:      true,
		MaxCoverProbability:     0.05,
	}
}

func (c *Config) ApplyDefaults() {
	def := DefaultConfig()
	if c.MinUpdateInterval == 0 {
		c.MinUpdateInterval = def.MinUpdateInterval
	}
	if c.MaxJitter == 0 {
		c.MaxJitter = def.MaxJitter
	}
	if c.MaxPaddingOverhead == 0 {
		c.MaxPaddingOverhead = def.MaxPaddingOverhead
	}
	if c.MaxCoverProbability == 0 {
		c.MaxCoverProbability = def.MaxCoverProbability
	}
	if !c.Enabled {
		c.ReduceCoverOnCongestion = def.ReduceCoverOnCongestion
		c.PreserveLowLatency = def.PreserveLowLatency
	}
}

func (c Config) Validate() error {
	c.ApplyDefaults()
	if c.MinUpdateInterval <= 0 {
		return fmt.Errorf("%w: min_update_interval must be > 0", ErrInvalidConfig)
	}
	if c.MaxJitter < 0 || c.MaxJitter > time.Second {
		return fmt.Errorf("%w: max_jitter out of bounds", ErrInvalidConfig)
	}
	if c.MaxPaddingOverhead < 0 || c.MaxPaddingOverhead > 1 {
		return fmt.Errorf("%w: max_padding_overhead must be between 0 and 1", ErrInvalidConfig)
	}
	if c.MaxCoverProbability < 0 || c.MaxCoverProbability > 1 {
		return fmt.Errorf("%w: max_cover_probability must be between 0 and 1", ErrInvalidConfig)
	}
	return nil
}
