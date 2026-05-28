package privacycore

import (
	"crypto/sha256"
	"fmt"
	"io"

	"golang.org/x/crypto/hkdf"
)

type SessionKeys struct {
	KeyID               string
	SessionID           string
	Profile             string
	Purpose             string
	ClientToServer      []byte
	ServerToClient      []byte
	ClientToServerNonce []byte
	ServerToClientNonce []byte
}

func DeriveSessionKeys(master []byte, keyID, sessionID, profile, purpose string) (SessionKeys, error) {
	if len(master) == 0 || keyID == "" || sessionID == "" || profile == "" || purpose == "" {
		return SessionKeys{}, fmt.Errorf("%w: key material, key id, session id, profile, and purpose are required", ErrInvalidConfig)
	}
	c2s, c2sNonce, err := deriveDirectionMaterial(master, keyID, sessionID, profile, purpose, ClientToServer)
	if err != nil {
		return SessionKeys{}, err
	}
	s2c, s2cNonce, err := deriveDirectionMaterial(master, keyID, sessionID, profile, purpose, ServerToClient)
	if err != nil {
		return SessionKeys{}, err
	}
	return SessionKeys{
		KeyID:               keyID,
		SessionID:           sessionID,
		Profile:             profile,
		Purpose:             purpose,
		ClientToServer:      c2s,
		ServerToClient:      s2c,
		ClientToServerNonce: c2sNonce,
		ServerToClientNonce: s2cNonce,
	}, nil
}

func deriveDirectionMaterial(master []byte, keyID, sessionID, profile, purpose string, direction Direction) ([]byte, []byte, error) {
	info := fmt.Sprintf("0spaggeties/privacycore/%s/%s/%s/%s/%s/v1", profile, purpose, keyID, sessionID, direction)
	reader := hkdf.New(sha256.New, master, []byte(sessionID), []byte(info))
	material := make([]byte, 36)
	if _, err := io.ReadFull(reader, material); err != nil {
		return nil, nil, err
	}
	return material[:32], material[32:36], nil
}

func (k SessionKeys) KeyFor(direction Direction) []byte {
	if direction == ClientToServer {
		return k.ClientToServer
	}
	return k.ServerToClient
}

func (k SessionKeys) NonceSaltFor(direction Direction) []byte {
	if direction == ClientToServer {
		return k.ClientToServerNonce
	}
	return k.ServerToClientNonce
}
