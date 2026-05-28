package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"fmt"
	"time"
)

type RouteMeta struct {
	Version   int    `json:"v"`
	Purpose   string `json:"pur"`
	Audience  string `json:"aud"`
	SessionID string `json:"sid"`
	ClientID  string `json:"cid,omitempty"`

	TargetHost string `json:"th,omitempty"`
	TargetPort int    `json:"tp,omitempty"`

	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	NonceID   string `json:"nonce"`
	KeyID     string `json:"kid"`

	Profile string `json:"profile"`
	Mode    string `json:"mode,omitempty"`
}

type ReplayCache interface {
	SeenOrStore(ctx context.Context, namespace string, nonceID string, expiresAt time.Time) (seen bool, err error)
}

type RouteCodec interface {
	SealRoute(meta RouteMeta) (string, error)
	OpenRoute(token string) (RouteMeta, error)
	OpenRouteWithReplay(ctx context.Context, token string) (RouteMeta, error)
	KeyID() string
	TokenTTL() time.Duration
}

type CodecConfig struct {
	Profile     string
	Purpose     string
	Audience    string
	TokenTTL    time.Duration
	ClockSkew   time.Duration
	MaxTokenTTL time.Duration
	Replay      ReplayCache
}

type routeCodec struct {
	keyring *Keyring
	cfg     CodecConfig
}

func NewRouteCodec(keyring *Keyring, cfg CodecConfig) (RouteCodec, error) {
	if keyring == nil {
		return nil, fmt.Errorf("auth codec keyring is required")
	}
	if cfg.Profile == "" || cfg.Purpose == "" || cfg.Audience == "" {
		return nil, fmt.Errorf("auth codec profile, purpose, audience are required")
	}
	if cfg.TokenTTL <= 0 {
		return nil, fmt.Errorf("auth codec token ttl must be > 0")
	}
	if cfg.MaxTokenTTL <= 0 {
		cfg.MaxTokenTTL = cfg.TokenTTL
	}
	return &routeCodec{keyring: keyring, cfg: cfg}, nil
}

func (c *routeCodec) KeyID() string           { return c.keyring.ActiveKeyID() }
func (c *routeCodec) TokenTTL() time.Duration { return c.cfg.TokenTTL }

func (c *routeCodec) SealRoute(meta RouteMeta) (string, error) {
	now := time.Now()
	key, err := c.keyring.ActiveSealKey(now)
	if err != nil {
		return "", err
	}
	if meta.Version == 0 {
		meta.Version = 1
	}
	meta.Profile = c.cfg.Profile
	meta.Purpose = c.cfg.Purpose
	meta.Audience = c.cfg.Audience
	if meta.KeyID == "" {
		meta.KeyID = key.ID
	}
	if meta.SessionID == "" {
		meta.SessionID = NewSessionID()
	}
	if meta.NonceID == "" {
		meta.NonceID = NewNonceID()
	}
	if meta.IssuedAt == 0 {
		meta.IssuedAt = now.Unix()
	}
	if meta.ExpiresAt == 0 {
		meta.ExpiresAt = now.Add(c.cfg.TokenTTL).Unix()
	}
	if err := c.validateMeta(meta, now); err != nil {
		return "", err
	}

	derivedKey, err := DeriveAEADKey(key.Material, c.cfg.Profile, c.cfg.Purpose, key.ID)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce, err := NewNonce(gcm.NonceSize())
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	aad := associatedData(c.cfg.Profile, c.cfg.Purpose, c.cfg.Audience, key.ID)
	ct := gcm.Seal(nil, nonce, plain, aad)
	return encodeToken(tokenHeader{
		Version: tokenVersion,
		Alg:     algAES256GCM,
		KeyID:   key.ID,
		Nonce:   nonce,
	}, ct)
}

func (c *routeCodec) OpenRoute(token string) (RouteMeta, error) {
	return c.openRoute(context.Background(), token, false)
}

func (c *routeCodec) OpenRouteWithReplay(ctx context.Context, token string) (RouteMeta, error) {
	return c.openRoute(ctx, token, true)
}

func (c *routeCodec) openRoute(ctx context.Context, token string, checkReplay bool) (RouteMeta, error) {
	header, ciphertext, err := decodeToken(token)
	if err != nil {
		return RouteMeta{}, err
	}
	now := time.Now()
	key, err := c.keyring.OpenKey(header.KeyID, now)
	if err != nil {
		return RouteMeta{}, err
	}
	derivedKey, err := DeriveAEADKey(key.Material, c.cfg.Profile, c.cfg.Purpose, key.ID)
	if err != nil {
		return RouteMeta{}, err
	}
	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return RouteMeta{}, ErrDecryptFailed
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return RouteMeta{}, ErrDecryptFailed
	}
	aad := associatedData(c.cfg.Profile, c.cfg.Purpose, c.cfg.Audience, key.ID)
	plain, err := gcm.Open(nil, header.Nonce, ciphertext, aad)
	if err != nil {
		return RouteMeta{}, ErrDecryptFailed
	}
	var meta RouteMeta
	if err := json.Unmarshal(plain, &meta); err != nil {
		return RouteMeta{}, ErrTokenMalformed
	}
	if meta.Profile != c.cfg.Profile {
		return RouteMeta{}, ErrWrongProfile
	}
	if meta.Purpose != c.cfg.Purpose {
		return RouteMeta{}, ErrWrongPurpose
	}
	if meta.Audience != c.cfg.Audience {
		return RouteMeta{}, ErrWrongAudience
	}
	if meta.KeyID != key.ID {
		return RouteMeta{}, ErrUnknownKey
	}
	if err := c.validateMeta(meta, now); err != nil {
		return RouteMeta{}, err
	}
	if checkReplay && c.cfg.Replay != nil {
		ns := namespace(meta)
		seen, err := c.cfg.Replay.SeenOrStore(ctx, ns, meta.NonceID, time.Unix(meta.ExpiresAt, 0))
		if err != nil {
			return RouteMeta{}, err
		}
		if seen {
			return RouteMeta{}, ErrTokenReplay
		}
	}
	return meta, nil
}

func (c *routeCodec) validateMeta(meta RouteMeta, now time.Time) error {
	if meta.ExpiresAt <= meta.IssuedAt {
		return ErrTokenExpired
	}
	issued := time.Unix(meta.IssuedAt, 0)
	exp := time.Unix(meta.ExpiresAt, 0)
	if issued.After(now.Add(c.cfg.ClockSkew)) {
		return ErrTokenNotYetValid
	}
	if now.After(exp.Add(c.cfg.ClockSkew)) {
		return ErrTokenExpired
	}
	if exp.Sub(issued) > c.cfg.MaxTokenTTL {
		return ErrTokenTTLExceeded
	}
	return nil
}

func namespace(meta RouteMeta) string {
	return fmt.Sprintf("%s/%s/%s/%s", meta.Profile, meta.Purpose, meta.Audience, meta.KeyID)
}

func associatedData(profile, purpose, audience, keyID string) []byte {
	return []byte(fmt.Sprintf("falafel-auth-v1|profile=%s|purpose=%s|audience=%s|key_id=%s", profile, purpose, audience, keyID))
}
