package privacycore

import (
	"crypto/rand"
	"encoding/binary"
)

func Nonce(salt []byte, seq uint64) []byte {
	nonce := make([]byte, 12)
	if len(salt) != 4 {
		panic("privacycore: nonce salt must be 4 bytes")
	}
	copy(nonce[:4], salt)
	binary.BigEndian.PutUint64(nonce[4:], seq)
	return nonce
}

func NewTrackingID() ([16]byte, error) {
	var id [16]byte
	_, err := rand.Read(id[:])
	return id, err
}
