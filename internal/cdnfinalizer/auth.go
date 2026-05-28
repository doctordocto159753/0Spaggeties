package cdnfinalizer

import (
	"context"
	"errors"
	"fmt"
	"time"

	sharedauth "falafel/internal/auth"
)

var (
	ErrTokenMalformed = sharedauth.ErrTokenMalformed
	ErrTokenInvalid   = sharedauth.ErrDecryptFailed
	ErrTokenExpired   = sharedauth.ErrTokenExpired
	ErrTokenFuture    = sharedauth.ErrTokenNotYetValid
	ErrKeyIDMismatch  = sharedauth.ErrUnknownKey
)

type RouteMeta struct {
	Version     int    `json:"v"`
	SessionID   string `json:"sid"`
	TargetHost  string `json:"th"`
	TargetPort  int    `json:"tp"`
	ClientID    string `json:"cid,omitempty"`
	FinalizerID string `json:"fid,omitempty"`
	IssuedAt    int64  `json:"iat"`
	ExpiresAt   int64  `json:"exp"`
	NonceID     string `json:"nonce"`
}

type AuthCodec struct {
	keyID     string
	tokenTTL  time.Duration
	clockSkew time.Duration
	finalizer string
	codec     sharedauth.RouteCodec
}

func NewAuthCodec(keyID string, secret []byte, ttl, skew time.Duration, finalizerID string) (*AuthCodec, error) {
	return NewAuthCodecWithReplay(keyID, secret, ttl, skew, finalizerID, nil)
}

func NewAuthCodecWithReplay(keyID string, secret []byte, ttl, skew time.Duration, finalizerID string, replay sharedauth.ReplayCache) (*AuthCodec, error) {
	if finalizerID == "" {
		return nil, fmt.Errorf("finalizer id required")
	}
	keyring, err := sharedauth.NewSingleKeyring(keyID, secret)
	if err != nil {
		return nil, err
	}
	codec, err := sharedauth.NewRouteCodec(keyring, sharedauth.CodecConfig{
		Profile:     "cdn_finalizer",
		Purpose:     "cdn_finalizer_stream",
		Audience:    finalizerID,
		TokenTTL:    ttl,
		MaxTokenTTL: ttl,
		ClockSkew:   skew,
		Replay:      replay,
	})
	if err != nil {
		return nil, err
	}
	return &AuthCodec{
		keyID:     keyID,
		tokenTTL:  ttl,
		clockSkew: skew,
		finalizer: finalizerID,
		codec:     codec,
	}, nil
}

func NewAuthCodecWithKeyring(keyring *sharedauth.Keyring, ttl, skew time.Duration, finalizerID string, replay sharedauth.ReplayCache) (*AuthCodec, error) {
	if finalizerID == "" {
		return nil, fmt.Errorf("finalizer id required")
	}
	codec, err := sharedauth.NewRouteCodec(keyring, sharedauth.CodecConfig{
		Profile:     "cdn_finalizer",
		Purpose:     "cdn_finalizer_stream",
		Audience:    finalizerID,
		TokenTTL:    ttl,
		MaxTokenTTL: ttl,
		ClockSkew:   skew,
		Replay:      replay,
	})
	if err != nil {
		return nil, err
	}
	return &AuthCodec{
		keyID:     keyring.ActiveKeyID(),
		tokenTTL:  ttl,
		clockSkew: skew,
		finalizer: finalizerID,
		codec:     codec,
	}, nil
}

func (c *AuthCodec) TokenTTL() time.Duration { return c.tokenTTL }
func (c *AuthCodec) KeyID() string           { return c.keyID }

func (c *AuthCodec) Seal(meta RouteMeta) (string, error) {
	return c.codec.SealRoute(sharedauth.RouteMeta{
		Version:    meta.Version,
		SessionID:  meta.SessionID,
		ClientID:   meta.ClientID,
		TargetHost: meta.TargetHost,
		TargetPort: meta.TargetPort,
		IssuedAt:   meta.IssuedAt,
		ExpiresAt:  meta.ExpiresAt,
		NonceID:    meta.NonceID,
		KeyID:      c.keyID,
		Profile:    "cdn_finalizer",
		Purpose:    "cdn_finalizer_stream",
		Audience:   c.finalizer,
	})
}

func (c *AuthCodec) Open(token string) (RouteMeta, error) {
	meta, err := c.codec.OpenRoute(token)
	if err != nil {
		if errors.Is(err, sharedauth.ErrUnknownKey) {
			return RouteMeta{}, ErrKeyIDMismatch
		}
		return RouteMeta{}, err
	}
	return toRouteMeta(meta), nil
}

func (c *AuthCodec) OpenWithReplay(ctx context.Context, token string) (RouteMeta, error) {
	meta, err := c.codec.OpenRouteWithReplay(ctx, token)
	if err != nil {
		if errors.Is(err, sharedauth.ErrUnknownKey) {
			return RouteMeta{}, ErrKeyIDMismatch
		}
		return RouteMeta{}, err
	}
	return toRouteMeta(meta), nil
}

func toRouteMeta(meta sharedauth.RouteMeta) RouteMeta {
	return RouteMeta{
		Version:     meta.Version,
		SessionID:   meta.SessionID,
		TargetHost:  meta.TargetHost,
		TargetPort:  meta.TargetPort,
		ClientID:    meta.ClientID,
		FinalizerID: meta.Audience,
		IssuedAt:    meta.IssuedAt,
		ExpiresAt:   meta.ExpiresAt,
		NonceID:     meta.NonceID,
	}
}
