package privacycore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

const fixedHeaderLen = 48
const maxFramePayload = 16 << 20

type Codec struct {
	keys      SessionKeys
	direction Direction
	aead      cipher.AEAD
}

func NewCodec(keys SessionKeys, direction Direction) (*Codec, error) {
	block, err := aes.NewCipher(keys.KeyFor(direction))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Codec{keys: keys, direction: direction, aead: aead}, nil
}

func (c *Codec) Seal(frame Frame) ([]byte, error) {
	if !frame.Type.Stable() {
		return nil, ErrUnsupportedFrame
	}
	frame.KeyID = c.keys.KeyID
	frame.SessionID = c.keys.SessionID
	if frame.IssuedAt.IsZero() {
		frame.IssuedAt = time.Now().UTC()
	}
	header, err := marshalHeader(frame, uint32(len(frame.Payload)+c.aead.Overhead()))
	if err != nil {
		return nil, err
	}
	ad := c.associatedData(frame, uint32(len(frame.Payload)+c.aead.Overhead()))
	ct := c.aead.Seal(nil, Nonce(c.keys.NonceSaltFor(c.direction), frame.Sequence), frame.Payload, ad)
	out := make([]byte, 0, len(header)+len(frame.KeyID)+len(frame.SessionID)+len(ct))
	out = append(out, header...)
	out = append(out, []byte(frame.KeyID)...)
	out = append(out, []byte(frame.SessionID)...)
	out = append(out, ct...)
	return out, nil
}

func (c *Codec) Open(encoded []byte) (Frame, error) {
	frame, ct, err := parseFrame(encoded)
	if err != nil {
		return Frame{}, err
	}
	return c.openParsed(frame, ct)
}

func (c *Codec) ReadFrame(r io.Reader) (Frame, error) {
	header := make([]byte, fixedHeaderLen)
	if _, err := io.ReadFull(r, header); err != nil {
		return Frame{}, err
	}
	keyLen := int(header[8])
	sessionLen := int(header[9])
	ctLen := int(binary.BigEndian.Uint32(header[44:48]))
	if keyLen == 0 || sessionLen == 0 || ctLen < c.aead.Overhead() || ctLen > maxFramePayload+c.aead.Overhead() {
		return Frame{}, ErrProtocol
	}
	rest := make([]byte, keyLen+sessionLen+ctLen)
	if _, err := io.ReadFull(r, rest); err != nil {
		return Frame{}, err
	}
	encoded := append(header, rest...)
	return c.Open(encoded)
}

func (c *Codec) openParsed(frame Frame, ciphertext []byte) (Frame, error) {
	if frame.KeyID != c.keys.KeyID {
		return Frame{}, ErrWrongKeyID
	}
	if frame.SessionID != c.keys.SessionID {
		return Frame{}, ErrWrongSession
	}
	ad := c.associatedData(frame, uint32(len(ciphertext)))
	pt, err := c.aead.Open(nil, Nonce(c.keys.NonceSaltFor(c.direction), frame.Sequence), ciphertext, ad)
	if err != nil {
		return Frame{}, ErrAuthFailed
	}
	frame.Payload = pt
	return frame, nil
}

func (c *Codec) associatedData(frame Frame, ciphertextLen uint32) []byte {
	var b bytes.Buffer
	b.Write(Magic[:])
	b.WriteByte(1)
	b.WriteByte(byte(frame.Type))
	_ = binary.Write(&b, binary.BigEndian, frame.Flags)
	b.WriteString(c.keys.KeyID)
	b.WriteByte(0)
	b.WriteString(c.keys.SessionID)
	b.WriteByte(0)
	_ = binary.Write(&b, binary.BigEndian, frame.Sequence)
	_ = binary.Write(&b, binary.BigEndian, frame.IssuedAt.Unix())
	b.Write(frame.TrackingID[:])
	_ = binary.Write(&b, binary.BigEndian, ciphertextLen)
	b.WriteString(c.keys.Profile)
	b.WriteByte(0)
	b.WriteString(c.keys.Purpose)
	return b.Bytes()
}

func marshalHeader(frame Frame, ciphertextLen uint32) ([]byte, error) {
	if len(frame.KeyID) == 0 || len(frame.KeyID) > 255 || len(frame.SessionID) == 0 || len(frame.SessionID) > 255 {
		return nil, ErrProtocol
	}
	header := make([]byte, fixedHeaderLen)
	copy(header[:4], Magic[:])
	header[4] = 1
	header[5] = byte(frame.Type)
	binary.BigEndian.PutUint16(header[6:8], frame.Flags)
	header[8] = byte(len(frame.KeyID))
	header[9] = byte(len(frame.SessionID))
	binary.BigEndian.PutUint64(header[10:18], frame.Sequence)
	binary.BigEndian.PutUint64(header[18:26], uint64(frame.IssuedAt.Unix()))
	copy(header[26:42], frame.TrackingID[:])
	binary.BigEndian.PutUint32(header[44:48], ciphertextLen)
	return header, nil
}

func parseFrame(encoded []byte) (Frame, []byte, error) {
	if len(encoded) < fixedHeaderLen {
		return Frame{}, nil, ErrProtocol
	}
	if !bytes.Equal(encoded[:4], Magic[:]) {
		return Frame{}, nil, ErrUnsupportedVersion
	}
	if encoded[4] != 1 {
		return Frame{}, nil, ErrUnsupportedVersion
	}
	if encoded[42] != 0 || encoded[43] != 0 {
		return Frame{}, nil, ErrProtocol
	}
	frameType := FrameType(encoded[5])
	if !frameType.Stable() {
		return Frame{}, nil, ErrUnsupportedFrame
	}
	keyLen := int(encoded[8])
	sessionLen := int(encoded[9])
	ctLen := int(binary.BigEndian.Uint32(encoded[44:48]))
	total := fixedHeaderLen + keyLen + sessionLen + ctLen
	if keyLen == 0 || sessionLen == 0 || ctLen == 0 || ctLen > maxFramePayload+64 || len(encoded) != total {
		return Frame{}, nil, fmt.Errorf("%w: invalid lengths", ErrProtocol)
	}
	var tracking [16]byte
	copy(tracking[:], encoded[26:42])
	frame := Frame{
		Type:       frameType,
		Flags:      binary.BigEndian.Uint16(encoded[6:8]),
		Sequence:   binary.BigEndian.Uint64(encoded[10:18]),
		IssuedAt:   time.Unix(int64(binary.BigEndian.Uint64(encoded[18:26])), 0).UTC(),
		TrackingID: tracking,
		KeyID:      string(encoded[fixedHeaderLen : fixedHeaderLen+keyLen]),
		SessionID:  string(encoded[fixedHeaderLen+keyLen : fixedHeaderLen+keyLen+sessionLen]),
	}
	return frame, encoded[fixedHeaderLen+keyLen+sessionLen:], nil
}
