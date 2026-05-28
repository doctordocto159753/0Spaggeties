package privacycore

import "time"

var Magic = [4]byte{'0', 'P', 'C', '1'}

type Frame struct {
	Type       FrameType
	Flags      uint16
	KeyID      string
	SessionID  string
	Sequence   uint64
	TrackingID [16]byte
	IssuedAt   time.Time
	Payload    []byte
}
