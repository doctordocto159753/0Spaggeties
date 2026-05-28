package auth

import "time"

const (
	KeyUsageSeal = "seal"
	KeyUsageOpen = "open"
)

type Key struct {
	ID        string
	Material  []byte
	NotBefore time.Time
	NotAfter  time.Time
	Usage     []string
}

type KeyConfig struct {
	ID        string    `yaml:"id" json:"id"`
	Env       string    `yaml:"env" json:"env,omitempty"`
	Usage     []string  `yaml:"usage" json:"usage,omitempty"`
	NotBefore time.Time `yaml:"not_before" json:"not_before,omitempty"`
	NotAfter  time.Time `yaml:"not_after" json:"not_after,omitempty"`
}

func (k Key) Allows(usage string) bool {
	if len(k.Usage) == 0 {
		return false
	}
	for _, u := range k.Usage {
		if u == usage {
			return true
		}
	}
	return false
}

func (k Key) ValidAt(now time.Time) bool {
	if !k.NotBefore.IsZero() && now.Before(k.NotBefore) {
		return false
	}
	if !k.NotAfter.IsZero() && now.After(k.NotAfter) {
		return false
	}
	return true
}
