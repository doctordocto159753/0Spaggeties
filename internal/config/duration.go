package config

import (
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DurationOrInf represents either a finite duration or the literal value
// "unbounded" used by the postchiha edge capability matrix. A zero Value
// with Unbounded=true means "no bound"; a zero Value with Unbounded=false
// means the field was not set.
type DurationOrInf struct {
	Value     time.Duration
	Unbounded bool
}

// UnmarshalYAML accepts either "unbounded" (case-insensitive) or any Go
// duration literal such as "20s", "5m", or "0".
func (d *DurationOrInf) UnmarshalYAML(value *yaml.Node) error {
	if value == nil {
		return nil
	}
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("expected scalar for max_stream_duration, got %v", value.Kind)
	}
	raw := strings.TrimSpace(value.Value)
	if raw == "" {
		return nil
	}
	if strings.EqualFold(raw, "unbounded") || strings.EqualFold(raw, "infinite") {
		d.Unbounded = true
		d.Value = 0
		return nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("invalid max_stream_duration %q: %w", raw, err)
	}
	d.Value = parsed
	d.Unbounded = false
	return nil
}

// IsSet reports whether the field carries an explicit value.
func (d DurationOrInf) IsSet() bool {
	return d.Unbounded || d.Value > 0
}

// EffectiveBound returns (bound, true) for finite limits and (0, false)
// when unbounded. Unset values are treated as zero/false; callers can
// detect those via IsSet beforehand.
func (d DurationOrInf) EffectiveBound() (time.Duration, bool) {
	if d.Unbounded {
		return 0, false
	}
	return d.Value, d.Value > 0
}
