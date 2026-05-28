package privacycore

type FrameType byte

const (
	FrameData  FrameType = 0x01
	FramePAD   FrameType = 0x02
	FrameCover FrameType = 0x03
	FramePing  FrameType = 0x04
	FramePong  FrameType = 0x05
	FrameClose FrameType = 0x06
	FrameReset FrameType = 0x07
	FrameError FrameType = 0x08
	FrameRekey FrameType = 0x09
)

func (t FrameType) Stable() bool {
	switch t {
	case FrameData, FramePAD, FrameCover, FramePing, FramePong, FrameClose, FrameReset:
		return true
	default:
		return false
	}
}

func (t FrameType) Control() bool {
	switch t {
	case FramePing, FramePong, FrameClose, FrameReset, FrameError, FrameRekey:
		return true
	default:
		return false
	}
}

type Direction string

const (
	ClientToServer Direction = "client_to_server"
	ServerToClient Direction = "server_to_client"
)

func (d Direction) Reverse() Direction {
	if d == ClientToServer {
		return ServerToClient
	}
	return ClientToServer
}
