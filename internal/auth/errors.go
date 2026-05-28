package auth

import "errors"

var (
	ErrTokenMalformed    = errors.New("auth: token malformed")
	ErrTokenUnsupported  = errors.New("auth: token unsupported")
	ErrTokenExpired      = errors.New("auth: token expired")
	ErrTokenNotYetValid  = errors.New("auth: token not yet valid")
	ErrTokenReplay       = errors.New("auth: replay detected")
	ErrUnknownKey        = errors.New("auth: unknown key")
	ErrWrongAudience     = errors.New("auth: wrong audience")
	ErrWrongPurpose      = errors.New("auth: wrong purpose")
	ErrWrongProfile      = errors.New("auth: wrong profile")
	ErrDecryptFailed     = errors.New("auth: decrypt failed")
	ErrTokenTooLarge     = errors.New("auth: token too large")
	ErrTokenTTLExceeded  = errors.New("auth: ttl exceeded")
	ErrKeyUsageForbidden = errors.New("auth: key usage forbidden")
)
