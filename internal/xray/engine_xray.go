//go:build !noxray

package xray

import (
	"context"
	"fmt"
	"io"
	"sync"
	xnet "github.com/xtls/xray-core/common/net"
	core "github.com/xtls/xray-core/core"

	// Pull in distro registration (inbounds/outbounds/transports/transports-json)
	// so JSON configs referencing socks/freedom/VLESS/Reality/etc. instantiate.
	_ "github.com/xtls/xray-core/main/distro/all"
)
// startEngineMu serializes xray-core StartInstance calls.
//
// xray-core initializes process-wide dialer/global transport state during
// StartInstance. The race detector has shown that concurrent StartInstance
// calls can race inside xray-core transport/internet.InitSystemDialer.
// Keep this lock narrow: protect startup only, not runtime DialTarget calls.
var startEngineMu sync.Mutex
// embeddedEngine wraps an Xray instance built from a JSON config.
type embeddedEngine struct {
	inst *core.Instance
}

// StartEngine launches an embedded Xray instance.
//
// The caller supplies a fully-formed JSON configuration produced by
// BuildRealityClientConfig or BuildRealityBalancerConfig. StartEngine is
// the only place where Xray sees secret material; the bytes are not
// retained.
func StartEngine(conf []byte) (Engine, error) {
	if len(conf) == 0 {
		return nil, fmt.Errorf("%w: xray config is empty", ErrStartup)
	}

	startEngineMu.Lock()
	inst, err := core.StartInstance("json", conf)
	startEngineMu.Unlock()

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStartup, err)
	}
	return &embeddedEngine{inst: inst}, nil
}

func (e *embeddedEngine) DialTarget(ctx context.Context, host string, port int) (io.ReadWriteCloser, error) {
	if e.inst == nil {
		return nil, fmt.Errorf("xray instance is not initialised")
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid xray dial port %d", port)
	}
	dest := xnet.TCPDestination(xnet.ParseAddress(host), xnet.Port(uint16(port)))
	conn, err := core.Dial(ctx, e.inst, dest)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func (e *embeddedEngine) Close() error {
	if e.inst == nil {
		return nil
	}
	err := e.inst.Close()
	e.inst = nil
	return err
}

func (e *embeddedEngine) Mode() string { return ModeEmbedded }
