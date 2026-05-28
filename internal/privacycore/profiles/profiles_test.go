package profiles

import (
	"io"
	"testing"
	"time"

	"falafel/internal/privacycore"
)

func baseConfig() privacycore.Config {
	cfg := privacycore.DefaultConfig()
	cfg.Enabled = true
	cfg.Encryption.KeyEnv = "OSPAGGETIES_PRIVACY_KEY"
	return cfg
}

func TestProfilesProduceValidConfig(t *testing.T) {
	for _, name := range Supported() {
		if name == Custom {
			continue
		}
		cfg, err := Apply(baseConfig(), name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.TrafficProfile != name {
			t.Fatalf("profile mismatch: got %q want %q", cfg.TrafficProfile, name)
		}
	}
}

func TestLowLatencyDoesNotAddDefaultJitter(t *testing.T) {
	cfg, err := LowLatencyConfig(baseConfig())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timing.Enabled {
		t.Fatal("low_latency must not add per-frame 30-70ms jitter")
	}
}

func TestBrowsingPadsWithinOverheadLimit(t *testing.T) {
	cfg, err := BrowsingConfig(baseConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Padding.Enabled || cfg.Padding.MaxOverheadRatio > 0.15 {
		t.Fatalf("unexpected browsing padding: %#v", cfg.Padding)
	}
}

func TestBulkAvoidsPerFrameJitter(t *testing.T) {
	cfg, err := BulkConfig(baseConfig())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timing.Enabled || cfg.Padding.BlockSize == 0 {
		t.Fatalf("unexpected bulk config: %#v %#v", cfg.Timing, cfg.Padding)
	}
}

func TestAIChatDeliversStreamingData(t *testing.T) {
	cfg, err := AIChatConfig(baseConfig())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Timing.MinDelay = time.Millisecond
	cfg.Timing.MaxDelay = time.Millisecond
	opts := privacycore.StreamOptions{KeyID: "k1", SessionID: "profile-ai", Profile: "telebridge", Purpose: "stream", Replay: cfg.Replay, Config: cfg}
	client, server, err := privacycore.NewTestStreamPair([]byte("01234567890123456789012345678901"), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	defer server.Close()
	go func() { _, _ = client.Write([]byte("token")) }()
	buf := make([]byte, 5)
	if _, err := io.ReadFull(server, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "token" {
		t.Fatalf("unexpected payload %q", string(buf))
	}
}

func TestCustomInvalidConfigRejected(t *testing.T) {
	cfg := baseConfig()
	cfg.TrafficProfile = Custom
	cfg.TrafficProfileMode = "custom"
	cfg.Padding.MinPad = 10
	cfg.Padding.MaxPad = 1
	cfg.ApplyDefaults()
	if err := cfg.Validate(true); err == nil {
		t.Fatal("expected invalid custom config rejection")
	}
}

func TestCustomRequiresExplicitValidShaping(t *testing.T) {
	cfg := baseConfig()
	cfg.TrafficProfile = Custom
	cfg.TrafficProfileMode = "custom"
	cfg.Padding.Enabled = true
	cfg.Padding.MaxPad = 32
	cfg.ApplyDefaults()
	if err := cfg.Validate(true); err != nil {
		t.Fatalf("expected valid explicit custom shaping: %v", err)
	}
}
