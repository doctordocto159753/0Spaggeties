package probedefense

import (
	"math/rand/v2"
	"net"
	"net/http"
	"sync"
	"time"
)

type Config struct {
	Enabled                 *bool              `yaml:"enabled"`
	GenericUnauthorized     *bool              `yaml:"generic_unauthorized"`
	GenericNotFound         *bool              `yaml:"generic_not_found"`
	UniformFailureDelay     UniformDelayConfig `yaml:"uniform_failure_delay"`
	InvalidRequestRateLimit RateLimitConfig    `yaml:"invalid_request_rate_limit"`
}

type UniformDelayConfig struct {
	Enabled *bool         `yaml:"enabled"`
	Min     time.Duration `yaml:"min"`
	Max     time.Duration `yaml:"max"`
}

type RateLimitConfig struct {
	Enabled      *bool `yaml:"enabled"`
	MaxPerMinute int   `yaml:"max_per_minute"`
}

func DefaultConfig() Config {
	return Config{
		Enabled:             boolPtr(true),
		GenericUnauthorized: boolPtr(true),
		GenericNotFound:     boolPtr(true),
		UniformFailureDelay: UniformDelayConfig{
			Enabled: boolPtr(true),
			Min:     20 * time.Millisecond,
			Max:     80 * time.Millisecond,
		},
		InvalidRequestRateLimit: RateLimitConfig{
			Enabled:      boolPtr(true),
			MaxPerMinute: 60,
		},
	}
}

func (c *Config) ApplyDefaults() {
	def := DefaultConfig()
	if c.Enabled == nil {
		c.Enabled = def.Enabled
	}
	if c.UniformFailureDelay.Min == 0 {
		c.UniformFailureDelay.Min = def.UniformFailureDelay.Min
	}
	if c.UniformFailureDelay.Max == 0 {
		c.UniformFailureDelay.Max = def.UniformFailureDelay.Max
	}
	if c.InvalidRequestRateLimit.MaxPerMinute == 0 {
		c.InvalidRequestRateLimit.MaxPerMinute = def.InvalidRequestRateLimit.MaxPerMinute
	}
	if c.GenericUnauthorized == nil {
		c.GenericUnauthorized = def.GenericUnauthorized
	}
	if c.GenericNotFound == nil {
		c.GenericNotFound = def.GenericNotFound
	}
	if c.UniformFailureDelay.Enabled == nil {
		c.UniformFailureDelay.Enabled = def.UniformFailureDelay.Enabled
	}
	if c.InvalidRequestRateLimit.Enabled == nil {
		c.InvalidRequestRateLimit.Enabled = def.InvalidRequestRateLimit.Enabled
	}
}

type Limiter struct {
	cfg      Config
	mu       sync.Mutex
	bySource map[string]*bucket
}

type bucket struct {
	windowStart time.Time
	count       int
}

func NewLimiter(cfg Config) *Limiter {
	cfg.ApplyDefaults()
	return &Limiter{cfg: cfg, bySource: map[string]*bucket{}}
}

func (l *Limiter) Allow(remoteAddr string, now time.Time) bool {
	if !l.cfg.EffectiveEnabled() || !l.cfg.InvalidRequestRateLimit.EffectiveEnabled() {
		return true
	}
	source := remoteAddr
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		source = host
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.bySource[source]
	if b == nil || now.Sub(b.windowStart) >= time.Minute {
		l.bySource[source] = &bucket{windowStart: now, count: 1}
		return true
	}
	b.count++
	return b.count <= l.cfg.InvalidRequestRateLimit.MaxPerMinute
}

func (l *Limiter) Reject(w http.ResponseWriter, r *http.Request, status int) {
	cfg := l.cfg
	if cfg.EffectiveEnabled() && cfg.UniformFailureDelay.EffectiveEnabled() {
		delay := cfg.UniformFailureDelay.Min
		if cfg.UniformFailureDelay.Max > cfg.UniformFailureDelay.Min {
			delay += time.Duration(rand.Int64N(int64(cfg.UniformFailureDelay.Max-cfg.UniformFailureDelay.Min) + 1))
		}
		timer := time.NewTimer(delay)
		select {
		case <-r.Context().Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	if cfg.EffectiveEnabled() {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if !l.Allow(r.RemoteAddr, time.Now()) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("not found\n"))
			return
		}
		if cfg.EffectiveGenericUnauthorized() || cfg.EffectiveGenericNotFound() {
			if status == http.StatusUnauthorized || status == http.StatusForbidden {
				status = http.StatusForbidden
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte("not found\n"))
			return
		}
	}
	http.Error(w, http.StatusText(status), status)
}

func (c Config) EffectiveEnabled() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

func (c Config) EffectiveGenericUnauthorized() bool {
	if c.GenericUnauthorized == nil {
		return true
	}
	return *c.GenericUnauthorized
}

func (c Config) EffectiveGenericNotFound() bool {
	if c.GenericNotFound == nil {
		return true
	}
	return *c.GenericNotFound
}

func (c UniformDelayConfig) EffectiveEnabled() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

func (c RateLimitConfig) EffectiveEnabled() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

func boolPtr(v bool) *bool { return &v }
