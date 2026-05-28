package auth

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
)

const (
	tokenPrefix  = "fl1."
	tokenMagic   = "FL"
	tokenVersion = byte(1)
	algAES256GCM = byte(1)
	maxTokenSize = 4096
)

type tokenHeader struct {
	Version byte
	Alg     byte
	KeyID   string
	Nonce   []byte
}

func encodeToken(h tokenHeader, ciphertext []byte) (string, error) {
	if len(h.KeyID) == 0 || len(h.KeyID) > 255 {
		return "", fmt.Errorf("%w: key id length", ErrTokenMalformed)
	}
	if len(h.Nonce) == 0 || len(h.Nonce) > 255 {
		return "", fmt.Errorf("%w: nonce length", ErrTokenMalformed)
	}
	buf := make([]byte, 0, 2+1+1+1+len(h.KeyID)+1+len(h.Nonce)+len(ciphertext))
	buf = append(buf, tokenMagic[0], tokenMagic[1], h.Version, h.Alg, byte(len(h.KeyID)))
	buf = append(buf, []byte(h.KeyID)...)
	buf = append(buf, byte(len(h.Nonce)))
	buf = append(buf, h.Nonce...)
	buf = append(buf, ciphertext...)
	if len(buf) > maxTokenSize {
		return "", ErrTokenTooLarge
	}
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

func decodeToken(token string) (tokenHeader, []byte, error) {
	if len(token) < len(tokenPrefix)+8 || token[:len(tokenPrefix)] != tokenPrefix {
		return tokenHeader{}, nil, ErrTokenMalformed
	}
	raw, err := base64.RawURLEncoding.DecodeString(token[len(tokenPrefix):])
	if err != nil {
		return tokenHeader{}, nil, ErrTokenMalformed
	}
	if len(raw) > maxTokenSize {
		return tokenHeader{}, nil, ErrTokenTooLarge
	}
	if len(raw) < 7 {
		return tokenHeader{}, nil, ErrTokenMalformed
	}
	if binary.BigEndian.Uint16(raw[:2]) != binary.BigEndian.Uint16([]byte(tokenMagic)) {
		return tokenHeader{}, nil, ErrTokenUnsupported
	}
	version := raw[2]
	if version != tokenVersion {
		return tokenHeader{}, nil, ErrTokenUnsupported
	}
	alg := raw[3]
	if alg != algAES256GCM {
		return tokenHeader{}, nil, ErrTokenUnsupported
	}
	keyLen := int(raw[4])
	offset := 5
	if keyLen <= 0 || len(raw) < offset+keyLen+1 {
		return tokenHeader{}, nil, ErrTokenMalformed
	}
	keyID := string(raw[offset : offset+keyLen])
	offset += keyLen
	nonceLen := int(raw[offset])
	offset++
	if nonceLen <= 0 || len(raw) < offset+nonceLen+1 {
		return tokenHeader{}, nil, ErrTokenMalformed
	}
	nonce := append([]byte(nil), raw[offset:offset+nonceLen]...)
	offset += nonceLen
	if len(raw[offset:]) == 0 {
		return tokenHeader{}, nil, ErrTokenMalformed
	}
	return tokenHeader{
		Version: version,
		Alg:     alg,
		KeyID:   keyID,
		Nonce:   nonce,
	}, raw[offset:], nil
}
