//go:build noxray

package xray

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// ErrNoXray is returned by every operation when the binary was built with
// the `noxray` build tag. The tag exists only for diagnostic purposes; the
// runtime never accepts a reality_server profile in this mode.
//
// ErrNoXray wraps ErrStartup so callers using errors.Is(err, xray.ErrStartup)
// catch the diagnostic-mode failure alongside any real startup error.
var ErrNoXray = fmt.Errorf("%w: xray engine is disabled (built with -tags noxray); rebuild without the noxray tag for production REALITY", ErrStartup)

// Ensure unused import elimination keeps errors imported for future code.
var _ = errors.New

// noopEngine refuses to do anything useful.
type noopEngine struct{}

// StartEngine refuses to start in diagnostic mode.
func StartEngine(conf []byte) (Engine, error) {
	return nil, ErrNoXray
}

func (e *noopEngine) DialTarget(ctx context.Context, host string, port int) (io.ReadWriteCloser, error) {
	return nil, ErrNoXray
}

func (e *noopEngine) Close() error { return nil }

func (e *noopEngine) Mode() string { return ModeNoXray }
