package privacycore

import (
	"falafel/internal/privacycore/adaptive"
	"fmt"
	"strings"
	"time"
)

const WireVersion = "pc_v1"

type Config struct {
	Enabled            bool             `yaml:"enabled"`
	Required           bool             `yaml:"required"`
	Mode               string           `yaml:"mode"`
	TrafficProfile     string           `yaml:"traffic_profile"`
	TrafficProfileMode string           `yaml:"traffic_profile_mode"`
	WireVersion        string           `yaml:"wire_version"`
	Encryption         EncryptionConfig `yaml:"encryption"`
	Replay             ReplayConfig     `yaml:"replay"`
	Timing             TimingConfig     `yaml:"timing"`
	Padding            PaddingConfig    `yaml:"padding"`
	Cover              CoverConfig      `yaml:"cover"`
	AdaptiveShaping    adaptive.Config  `yaml:"adaptive_shaping"`
}

type EncryptionConfig struct {
	Algorithm          string        `yaml:"algorithm"`
	KeyID              string        `yaml:"key_id"`
	KeyEnv             string        `yaml:"key_env"`
	RekeyAfterBytes    uint64        `yaml:"rekey_after_bytes"`
	RekeyAfterFrames   uint64        `yaml:"rekey_after_frames"`
	RekeyAfterDuration time.Duration `yaml:"rekey_after_duration"`
}

type ReplayConfig struct {
	Enabled        bool          `yaml:"enabled"`
	Window         time.Duration `yaml:"window"`
	MaxEntries     int           `yaml:"max_entries"`
	SequenceWindow uint64        `yaml:"sequence_window"`
}

type TimingConfig struct {
	Enabled             bool          `yaml:"enabled"`
	MinDelay            time.Duration `yaml:"min_delay"`
	MaxDelay            time.Duration `yaml:"max_delay"`
	Distribution        string        `yaml:"distribution"`
	CoalesceWindow      time.Duration `yaml:"coalesce_window"`
	MaxQueueBytes       int64         `yaml:"max_queue_bytes"`
	BypassControlFrames *bool         `yaml:"bypass_control_frames"`
}

type PaddingConfig struct {
	Enabled          bool    `yaml:"enabled"`
	Strategy         string  `yaml:"strategy"`
	MinPad           int     `yaml:"min_pad"`
	MaxPad           int     `yaml:"max_pad"`
	BlockSize        int     `yaml:"block_size"`
	MaxOverheadRatio float64 `yaml:"max_overhead_ratio"`
}

type CoverConfig struct {
	Enabled                  bool          `yaml:"enabled"`
	Probability              float64       `yaml:"probability"`
	MinInterval              time.Duration `yaml:"min_interval"`
	MaxInterval              time.Duration `yaml:"max_interval"`
	MaxCoverFrameSize        int           `yaml:"max_cover_frame_size"`
	StopWhenIdleFor          time.Duration `yaml:"stop_when_idle_for"`
	AllowCoverWithoutPadding bool          `yaml:"allow_cover_without_padding"`
}

func DefaultConfig() Config {
	return Config{
		Mode:               "conservative",
		TrafficProfile:     "low_latency",
		TrafficProfileMode: "preset_with_overrides",
		WireVersion:        WireVersion,
		Encryption: EncryptionConfig{
			Algorithm:          "aes_256_gcm",
			KeyID:              "k1",
			KeyEnv:             "OSPAGGETIES_PRIVACY_KEY",
			RekeyAfterBytes:    67108864,
			RekeyAfterFrames:   1048576,
			RekeyAfterDuration: 10 * time.Minute,
		},
		Replay: ReplayConfig{
			Enabled:        true,
			Window:         2 * time.Minute,
			MaxEntries:     100000,
			SequenceWindow: 4096,
		},
		Timing: TimingConfig{
			MinDelay:            30 * time.Millisecond,
			MaxDelay:            70 * time.Millisecond,
			Distribution:        "uniform",
			CoalesceWindow:      10 * time.Millisecond,
			MaxQueueBytes:       1048576,
			BypassControlFrames: boolPtr(true),
		},
		Padding: PaddingConfig{
			Strategy:         "bounded_random",
			MinPad:           0,
			MaxPad:           512,
			MaxOverheadRatio: 0.15,
		},
		Cover: CoverConfig{
			Probability:       0.02,
			MinInterval:       500 * time.Millisecond,
			MaxInterval:       2500 * time.Millisecond,
			MaxCoverFrameSize: 256,
			StopWhenIdleFor:   30 * time.Second,
		},
		AdaptiveShaping: adaptive.DefaultConfig(),
	}
}

func (c *Config) ApplyDefaults() {
	def := DefaultConfig()
	if c.Mode == "" {
		c.Mode = def.Mode
	}
	if c.TrafficProfile == "" {
		c.TrafficProfile = def.TrafficProfile
	}
	if c.TrafficProfileMode == "" {
		c.TrafficProfileMode = def.TrafficProfileMode
	}
	if c.WireVersion == "" {
		c.WireVersion = def.WireVersion
	}
	if c.Encryption.Algorithm == "" {
		c.Encryption.Algorithm = def.Encryption.Algorithm
	}
	if c.Encryption.KeyID == "" {
		c.Encryption.KeyID = def.Encryption.KeyID
	}
	if c.Encryption.KeyEnv == "" {
		c.Encryption.KeyEnv = def.Encryption.KeyEnv
	}
	if c.Encryption.RekeyAfterBytes == 0 {
		c.Encryption.RekeyAfterBytes = def.Encryption.RekeyAfterBytes
	}
	if c.Encryption.RekeyAfterFrames == 0 {
		c.Encryption.RekeyAfterFrames = def.Encryption.RekeyAfterFrames
	}
	if c.Encryption.RekeyAfterDuration == 0 {
		c.Encryption.RekeyAfterDuration = def.Encryption.RekeyAfterDuration
	}
	if c.Replay.Window == 0 {
		c.Replay.Window = def.Replay.Window
	}
	if c.Replay.MaxEntries == 0 {
		c.Replay.MaxEntries = def.Replay.MaxEntries
	}
	if c.Replay.SequenceWindow == 0 {
		c.Replay.SequenceWindow = def.Replay.SequenceWindow
	}
	if c.Timing.MinDelay == 0 {
		c.Timing.MinDelay = def.Timing.MinDelay
	}
	if c.Timing.MaxDelay == 0 {
		c.Timing.MaxDelay = def.Timing.MaxDelay
	}
	if c.Timing.Distribution == "" {
		c.Timing.Distribution = def.Timing.Distribution
	}
	if c.Timing.CoalesceWindow == 0 {
		c.Timing.CoalesceWindow = def.Timing.CoalesceWindow
	}
	if c.Timing.MaxQueueBytes == 0 {
		c.Timing.MaxQueueBytes = def.Timing.MaxQueueBytes
	}
	if c.Timing.BypassControlFrames == nil {
		c.Timing.BypassControlFrames = def.Timing.BypassControlFrames
	}
	if c.Padding.Strategy == "" {
		c.Padding.Strategy = def.Padding.Strategy
	}
	if c.Padding.MaxPad == 0 {
		c.Padding.MaxPad = def.Padding.MaxPad
	}
	if c.Padding.MaxOverheadRatio == 0 {
		c.Padding.MaxOverheadRatio = def.Padding.MaxOverheadRatio
	}
	if c.Cover.Probability == 0 {
		c.Cover.Probability = def.Cover.Probability
	}
	if c.Cover.MinInterval == 0 {
		c.Cover.MinInterval = def.Cover.MinInterval
	}
	if c.Cover.MaxInterval == 0 {
		c.Cover.MaxInterval = def.Cover.MaxInterval
	}
	if c.Cover.MaxCoverFrameSize == 0 {
		c.Cover.MaxCoverFrameSize = def.Cover.MaxCoverFrameSize
	}
	if c.Cover.StopWhenIdleFor == 0 {
		c.Cover.StopWhenIdleFor = def.Cover.StopWhenIdleFor
	}
	c.AdaptiveShaping.ApplyDefaults()
	if c.Enabled {
		c.ApplyTrafficProfileDefaults()
	}
}

func (c Config) Validate(remoteCapable bool) error {
	if c.WireVersion != WireVersion {
		return fmt.Errorf("%w: wire_version must be %s", ErrInvalidConfig, WireVersion)
	}
	if strings.TrimSpace(c.Encryption.Algorithm) != "aes_256_gcm" {
		return fmt.Errorf("%w: only aes_256_gcm is supported", ErrInvalidConfig)
	}
	switch c.TrafficProfile {
	case "", "low_latency", "browsing", "telegram_like", "bulk", "ai_chat", "custom":
	default:
		return fmt.Errorf("%w: unsupported traffic_profile %q", ErrInvalidConfig, c.TrafficProfile)
	}
	switch c.TrafficProfileMode {
	case "", "preset", "preset_with_overrides", "custom":
	default:
		return fmt.Errorf("%w: unsupported traffic_profile_mode %q", ErrInvalidConfig, c.TrafficProfileMode)
	}
	if c.TrafficProfile == "custom" && c.TrafficProfileMode != "custom" {
		return fmt.Errorf("%w: traffic_profile=custom requires traffic_profile_mode=custom", ErrInvalidConfig)
	}
	if c.TrafficProfile == "custom" && !c.Padding.Enabled && !c.Timing.Enabled && !c.Cover.Enabled {
		return fmt.Errorf("%w: custom traffic profile requires explicit shaping fields", ErrInvalidConfig)
	}
	if c.Enabled {
		if strings.TrimSpace(c.Encryption.KeyEnv) == "" {
			return fmt.Errorf("%w: encryption.key_env is required when enabled", ErrInvalidConfig)
		}
		if !remoteCapable {
			return fmt.Errorf("%w: enabled=true requires remote capability", ErrInvalidConfig)
		}
	}
	if c.Required && !c.Enabled {
		return fmt.Errorf("%w: required=true requires enabled=true", ErrInvalidConfig)
	}
	if c.Timing.MinDelay > c.Timing.MaxDelay {
		return fmt.Errorf("%w: timing.min_delay must be <= max_delay", ErrInvalidConfig)
	}
	if c.Timing.MaxQueueBytes <= 0 {
		return fmt.Errorf("%w: timing.max_queue_bytes must be > 0", ErrInvalidConfig)
	}
	if c.Padding.MinPad < 0 || c.Padding.MaxPad < c.Padding.MinPad {
		return fmt.Errorf("%w: padding bounds are invalid", ErrInvalidConfig)
	}
	if c.Padding.MaxOverheadRatio < 0 || c.Padding.MaxOverheadRatio > 1 {
		return fmt.Errorf("%w: padding.max_overhead_ratio must be between 0 and 1", ErrInvalidConfig)
	}
	if c.Cover.Enabled && !c.Padding.Enabled && !c.Cover.AllowCoverWithoutPadding {
		return fmt.Errorf("%w: cover requires padding or allow_cover_without_padding", ErrInvalidConfig)
	}
	if c.Cover.Probability < 0 || c.Cover.Probability > 1 {
		return fmt.Errorf("%w: cover.probability must be between 0 and 1", ErrInvalidConfig)
	}
	if err := c.AdaptiveShaping.Validate(); err != nil {
		return err
	}
	return nil
}

func (c TimingConfig) EffectiveBypassControlFrames() bool {
	if c.BypassControlFrames == nil {
		return true
	}
	return *c.BypassControlFrames
}

func boolPtr(v bool) *bool { return &v }

func (c *Config) ApplyTrafficProfileDefaults() {
	strict := c.TrafficProfileMode == "preset"
	switch c.TrafficProfile {
	case "browsing":
		if strict {
			c.Padding.Enabled = true
			c.Timing.Enabled = true
		}
		c.Padding.MinPad = 0
		c.Padding.MaxPad = 256
		c.Padding.MaxOverheadRatio = minPositive(c.Padding.MaxOverheadRatio, 0.12)
		c.Timing.MinDelay = 5 * time.Millisecond
		c.Timing.MaxDelay = 20 * time.Millisecond
	case "telegram_like":
		if strict {
			c.Padding.Enabled = true
			c.Timing.Enabled = false
		}
		c.Padding.MaxPad = 96
		c.Padding.MaxOverheadRatio = minPositive(c.Padding.MaxOverheadRatio, 0.08)
		c.Cover.Probability = minPositive(c.Cover.Probability, 0.01)
	case "bulk":
		if strict {
			c.Padding.Enabled = true
			c.Timing.Enabled = false
		}
		c.Padding.BlockSize = 1024
		c.Padding.MaxPad = 1024
		c.Padding.MaxOverheadRatio = minPositive(c.Padding.MaxOverheadRatio, 0.05)
	case "ai_chat":
		if strict {
			c.Padding.Enabled = true
			c.Timing.Enabled = true
		}
		c.Padding.MaxPad = 160
		c.Padding.MaxOverheadRatio = minPositive(c.Padding.MaxOverheadRatio, 0.10)
		c.Timing.MinDelay = 5 * time.Millisecond
		c.Timing.MaxDelay = 15 * time.Millisecond
	case "custom":
	default:
		return
	}
}

func minPositive(current, limit float64) float64 {
	if current <= 0 || current > limit {
		return limit
	}
	return current
}
