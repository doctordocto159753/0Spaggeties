package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
)

func NewNonce(size int) ([]byte, error) {
	if size <= 0 || size > 64 {
		return nil, fmt.Errorf("auth nonce size %d is invalid", size)
	}
	out := make([]byte, size)
	if _, err := rand.Read(out); err != nil {
		return nil, err
	}
	return out, nil
}

func NewSessionID() string { return uuid.NewString() }

func NewNonceID() string {
	b, err := NewNonce(16)
	if err != nil {
		return uuid.NewString()
	}
	return hex.EncodeToString(b)
}
