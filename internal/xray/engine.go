package xray

// Engine describes the minimum surface a REALITY dialer needs from the
// underlying Xray instance. The interface is satisfied by the embedded
// implementation in engine_xray.go and rejected by the diagnostic stub
// in engine_noxray.go.
//
// Splitting the interface here lets reality_server consumers depend on
// xray.Engine without forcing the noxray builds to compile against
// xtls/xray-core.
import (
	"context"
	"io"
)

// Engine is the runtime hook for a configured Xray instance.
type Engine interface {
	// DialTarget opens an outbound stream towards the requested host/port
	// through the REALITY outbound configured at construction time.
	DialTarget(ctx context.Context, host string, port int) (io.ReadWriteCloser, error)
	// Close releases the underlying Xray instance and all related resources.
	Close() error
	// Mode reports the runtime mode for diagnostics. Values are
	// "embedded" or "noxray".
	Mode() string
}

// ModeEmbedded is the production build of REALITY.
const ModeEmbedded = "embedded"

// ModeNoXray is the diagnostic stub. It refuses to dial.
const ModeNoXray = "noxray"
