package auth

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type Keyring struct {
	activeKeyID string
	keys        map[string]Key
}

func NewKeyringFromEnv(activeKeyID, legacyKeyID, legacyKeyEnv string, keys []KeyConfig) (*Keyring, []byte, error) {
	if len(keys) == 0 {
		secret := os.Getenv(strings.TrimSpace(legacyKeyEnv))
		if secret == "" {
			return nil, nil, fmt.Errorf("required environment variable %q is not set", strings.TrimSpace(legacyKeyEnv))
		}
		keyring, err := NewSingleKeyring(legacyKeyID, []byte(secret))
		return keyring, []byte(secret), err
	}
	if strings.TrimSpace(activeKeyID) == "" {
		activeKeyID = legacyKeyID
	}
	material := make([]Key, 0, len(keys))
	var activeSecret []byte
	for _, cfg := range keys {
		if strings.TrimSpace(cfg.ID) == "" {
			return nil, nil, fmt.Errorf("auth key id is required")
		}
		secret := os.Getenv(strings.TrimSpace(cfg.Env))
		if secret == "" {
			return nil, nil, fmt.Errorf("required environment variable %q is not set", strings.TrimSpace(cfg.Env))
		}
		usage := cfg.Usage
		if len(usage) == 0 {
			usage = []string{KeyUsageSeal, KeyUsageOpen}
		}
		key := Key{
			ID:        strings.TrimSpace(cfg.ID),
			Material:  []byte(secret),
			Usage:     append([]string(nil), usage...),
			NotBefore: cfg.NotBefore,
			NotAfter:  cfg.NotAfter,
		}
		if key.ID == activeKeyID {
			activeSecret = []byte(secret)
		}
		material = append(material, key)
	}
	keyring, err := NewKeyring(activeKeyID, material)
	if err != nil {
		return nil, nil, err
	}
	return keyring, activeSecret, nil
}

func NewKeyring(activeKeyID string, keys []Key) (*Keyring, error) {
	if activeKeyID == "" {
		return nil, fmt.Errorf("auth keyring active key id is required")
	}
	keyMap := make(map[string]Key, len(keys))
	for _, key := range keys {
		if key.ID == "" {
			return nil, fmt.Errorf("auth keyring key id is required")
		}
		if len(key.Material) == 0 {
			return nil, fmt.Errorf("auth keyring key %q material is empty", key.ID)
		}
		keyMap[key.ID] = key
	}
	if _, ok := keyMap[activeKeyID]; !ok {
		return nil, fmt.Errorf("auth keyring active key %q not found", activeKeyID)
	}
	return &Keyring{
		activeKeyID: activeKeyID,
		keys:        keyMap,
	}, nil
}

func NewSingleKeyring(keyID string, material []byte) (*Keyring, error) {
	return NewKeyring(keyID, []Key{
		{
			ID:       keyID,
			Material: append([]byte(nil), material...),
			Usage:    []string{KeyUsageSeal, KeyUsageOpen},
		},
	})
}

func (k *Keyring) ActiveKeyID() string { return k.activeKeyID }

func (k *Keyring) ActiveSealKey(now time.Time) (Key, error) {
	key, ok := k.keys[k.activeKeyID]
	if !ok {
		return Key{}, ErrUnknownKey
	}
	if !key.ValidAt(now) {
		return Key{}, ErrUnknownKey
	}
	if !key.Allows(KeyUsageSeal) {
		return Key{}, ErrKeyUsageForbidden
	}
	return key, nil
}

func (k *Keyring) OpenKey(keyID string, now time.Time) (Key, error) {
	key, ok := k.keys[keyID]
	if !ok {
		return Key{}, ErrUnknownKey
	}
	if !key.ValidAt(now) {
		return Key{}, ErrUnknownKey
	}
	if !key.Allows(KeyUsageOpen) {
		return Key{}, ErrKeyUsageForbidden
	}
	return key, nil
}
