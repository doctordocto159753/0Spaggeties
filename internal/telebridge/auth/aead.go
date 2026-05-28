package auth

import (
	"context"
	"errors"
	"time"

	sharedauth "falafel/internal/auth"
)

var (
	ErrMalformed  = sharedauth.ErrTokenMalformed
	ErrInvalid    = sharedauth.ErrDecryptFailed
	ErrExpired    = sharedauth.ErrTokenExpired
	ErrFuture     = sharedauth.ErrTokenNotYetValid
	ErrUnknownKey = sharedauth.ErrUnknownKey
	ErrWrongKey   = sharedauth.ErrUnknownKey
	ErrReplay     = sharedauth.ErrTokenReplay
)

type Codec interface {
	SealRoute(meta RouteMeta) (string, error)
	OpenRoute(token string) (RouteMeta, error)
	OpenRouteWithReplay(ctx context.Context, token string) (RouteMeta, error)
	KeyID() string
	TokenTTL() time.Duration
}

type AEADCodec struct {
	inner sharedauth.RouteCodec
}

func NewAEADCodec(keyID string, secret []byte, tokenTTL, clockSkew time.Duration) (*AEADCodec, error) {
	keyring, err := sharedauth.NewSingleKeyring(keyID, secret)
	if err != nil {
		return nil, err
	}
	inner, err := sharedauth.NewRouteCodec(keyring, sharedauth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    "relay-001",
		TokenTTL:    tokenTTL,
		MaxTokenTTL: tokenTTL,
		ClockSkew:   clockSkew,
	})
	if err != nil {
		return nil, err
	}
	return &AEADCodec{inner: inner}, nil
}

func NewAEADCodecWithKeyring(keyring *sharedauth.Keyring, tokenTTL, clockSkew time.Duration) (*AEADCodec, error) {
	return NewAEADCodecWithKeyringAndAudience(keyring, tokenTTL, clockSkew, "relay-001", nil)
}

func NewAEADCodecWithAudience(keyID string, secret []byte, tokenTTL, clockSkew time.Duration, audience string, replay ReplayCache) (*AEADCodec, error) {
	keyring, err := sharedauth.NewSingleKeyring(keyID, secret)
	if err != nil {
		return nil, err
	}
	var sharedReplay sharedauth.ReplayCache
	if replay != nil {
		sharedReplay = replayAdapter{inner: replay}
	}
	inner, err := sharedauth.NewRouteCodec(keyring, sharedauth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    audience,
		TokenTTL:    tokenTTL,
		MaxTokenTTL: tokenTTL,
		ClockSkew:   clockSkew,
		Replay:      sharedReplay,
	})
	if err != nil {
		return nil, err
	}
	return &AEADCodec{inner: inner}, nil
}

func NewAEADCodecWithKeyringAndAudience(keyring *sharedauth.Keyring, tokenTTL, clockSkew time.Duration, audience string, replay ReplayCache) (*AEADCodec, error) {
	var sharedReplay sharedauth.ReplayCache
	if replay != nil {
		sharedReplay = replayAdapter{inner: replay}
	}
	inner, err := sharedauth.NewRouteCodec(keyring, sharedauth.CodecConfig{
		Profile:     "telebridge",
		Purpose:     "telebridge_stream",
		Audience:    audience,
		TokenTTL:    tokenTTL,
		MaxTokenTTL: tokenTTL,
		ClockSkew:   clockSkew,
		Replay:      sharedReplay,
	})
	if err != nil {
		return nil, err
	}
	return &AEADCodec{inner: inner}, nil
}

func (c *AEADCodec) KeyID() string           { return c.inner.KeyID() }
func (c *AEADCodec) TokenTTL() time.Duration { return c.inner.TokenTTL() }

func (c *AEADCodec) SealRoute(meta RouteMeta) (string, error) {
	return c.inner.SealRoute(sharedauth.RouteMeta{
		Version:    meta.Version,
		SessionID:  meta.SessionID,
		ClientID:   meta.ClientID,
		TargetHost: meta.TargetHost,
		TargetPort: meta.TargetPort,
		IssuedAt:   meta.IssuedAt,
		ExpiresAt:  meta.ExpiresAt,
		NonceID:    meta.NonceID,
		KeyID:      meta.KeyID,
		Profile:    "telebridge",
		Purpose:    "telebridge_stream",
		Audience:   meta.Audience,
		Mode:       meta.PolicyHint,
	})
}

func (c *AEADCodec) OpenRoute(token string) (RouteMeta, error) {
	meta, err := c.inner.OpenRoute(token)
	if err != nil {
		return RouteMeta{}, err
	}
	return toRouteMeta(meta), nil
}

func (c *AEADCodec) OpenRouteWithReplay(ctx context.Context, token string) (RouteMeta, error) {
	meta, err := c.inner.OpenRouteWithReplay(ctx, token)
	if err != nil {
		if errors.Is(err, sharedauth.ErrTokenReplay) {
			return RouteMeta{}, ErrReplay
		}
		return RouteMeta{}, err
	}
	return toRouteMeta(meta), nil
}

func toRouteMeta(meta sharedauth.RouteMeta) RouteMeta {
	return RouteMeta{
		Version:    meta.Version,
		SessionID:  meta.SessionID,
		TargetHost: meta.TargetHost,
		TargetPort: meta.TargetPort,
		ClientID:   meta.ClientID,
		Purpose:    meta.Purpose,
		Audience:   meta.Audience,
		Profile:    meta.Profile,
		IssuedAt:   meta.IssuedAt,
		ExpiresAt:  meta.ExpiresAt,
		NonceID:    meta.NonceID,
		KeyID:      meta.KeyID,
		PolicyHint: meta.Mode,
	}
}

type replayAdapter struct {
	inner ReplayCache
}

func (r replayAdapter) SeenOrStore(ctx context.Context, namespace string, nonceID string, expiresAt time.Time) (bool, error) {
	return r.inner.SeenOrStore(ctx, namespace, nonceID, expiresAt)
}
