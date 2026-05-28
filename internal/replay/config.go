package replay

import (
	"fmt"
	"time"
)

type Config struct {
	Backend    string        `yaml:"backend"`
	Namespace  string        `yaml:"namespace"`
	FailClosed bool          `yaml:"fail_closed"`
	TTL        time.Duration `yaml:"ttl"`
	Redis      RedisConfig   `yaml:"redis"`
	DevMode    bool          `yaml:"dev_mode"`
}

type RedisConfig struct {
	Addr        string `yaml:"addr"`
	DB          int    `yaml:"db"`
	KeyPrefix   string `yaml:"key_prefix"`
	UsernameEnv string `yaml:"username_env"`
	PasswordEnv string `yaml:"password_env"`
	TLS         bool   `yaml:"tls"`
}

func DefaultConfig() Config {
	return Config{
		Backend:    "memory",
		Namespace:  "0spaggeties",
		FailClosed: true,
		TTL:        2 * time.Minute,
		Redis: RedisConfig{
			KeyPrefix: "0s:replay:",
		},
	}
}

func (c *Config) ApplyDefaults() {
	def := DefaultConfig()
	if c.Backend == "" {
		c.Backend = def.Backend
	}
	if c.Namespace == "" {
		c.Namespace = def.Namespace
	}
	if c.TTL == 0 {
		c.TTL = def.TTL
	}
	if c.Redis.KeyPrefix == "" {
		c.Redis.KeyPrefix = def.Redis.KeyPrefix
	}
}

func (c Config) Validate(production bool) error {
	c.ApplyDefaults()
	switch c.Backend {
	case "memory", "redis":
	case "noop_dev_only":
		if production && !c.DevMode {
			return fmt.Errorf("%w: noop_dev_only is rejected in production", ErrInvalidConfig)
		}
	default:
		return fmt.Errorf("%w: unsupported backend %q", ErrInvalidConfig, c.Backend)
	}
	if c.Namespace == "" {
		return fmt.Errorf("%w: namespace is required", ErrInvalidConfig)
	}
	if c.TTL <= 0 {
		return fmt.Errorf("%w: ttl must be > 0", ErrInvalidConfig)
	}
	if c.Backend == "redis" && c.Redis.Addr == "" {
		return fmt.Errorf("%w: redis.addr is required for redis backend", ErrInvalidConfig)
	}
	return nil
}
