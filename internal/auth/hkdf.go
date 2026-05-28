package auth

import (
	"crypto/sha256"
	"fmt"
	"io"

	"golang.org/x/crypto/hkdf"
)

func DeriveAEADKey(master []byte, profile, purpose, keyID string) ([]byte, error) {
	if len(master) == 0 {
		return nil, fmt.Errorf("derive key: master secret required")
	}
	if profile == "" || purpose == "" || keyID == "" {
		return nil, fmt.Errorf("derive key: profile, purpose, and key id are required")
	}
	info := fmt.Sprintf("falafel/%s/%s/%s/v1", profile, purpose, keyID)
	reader := hkdf.New(sha256.New, master, nil, []byte(info))
	key := make([]byte, 32)
	if _, err := io.ReadFull(reader, key); err != nil {
		return nil, err
	}
	return key, nil
}
