// Package reality wires the reality_server profile to the embedded Xray
// engine. It is intentionally small — the package contains no scanner,
// tester, BestIP function, CIDR loop, or endpoint substitution. The only
// way an endpoint reaches the network is via the explicit operator config.
package reality

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"

	"falafel/internal/config"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/xray"
)

// ErrClosed is returned by DialStream after Close has run. It is a typed
// sentinel so callers can branch without parsing error text.
var ErrClosed = errors.New("reality dialer is closed")

// startFunc allows tests to substitute the engine factory without touching
// the Xray-core dependency.
type startFunc func(conf []byte) (xray.Engine, error)

// Dialer implements transport.StreamDialer over an embedded Xray engine.
//
// The dialer is lazy: it stores the sealed JSON config produced at
// construction and starts the Xray instance on the first DialStream call.
// Concurrent first-dials are guaranteed to start the engine exactly once
// via sync.Once; subsequent dials skip the start path. Close is safe at
// any point — pending first dials see ErrClosed.
type Dialer struct {
	conf  []byte
	start startFunc

	once   sync.Once
	mu     sync.RWMutex
	engine xray.Engine
	startErr error

	closed atomic.Bool
}

// New builds a Dialer from a validated config and resolved secrets. The
// secrets are read once and inserted into the Xray JSON; the bytes never
// leave this constructor.
//
// Passing the resolved Secret values explicitly keeps the dependency
// boundary obvious. Callers must check secrets.LoadRequiredEnv ahead of
// this call to surface missing env vars early. The Xray instance is not
// started here; it is started lazily on the first DialStream call.
func New(cfg config.RealityProfile, uuid, publicKey, shortID secrets.Secret) (*Dialer, error) {
	return newWithStart(cfg, uuid, publicKey, shortID, xray.StartEngine)
}

// newWithStart is the test seam. It is unexported to keep the dependency
// direction explicit; tests in this package build their own engine.
func newWithStart(cfg config.RealityProfile, uuid, publicKey, shortID secrets.Secret, start startFunc) (*Dialer, error) {
	stubPort, err := allocateEphemeralLoopbackPort()
	if err != nil {
		return nil, fmt.Errorf("allocate stub inbound port: %w", err)
	}
	opts := xray.RealityOptions{
		Server:          cfg.Base.Server,
		Port:            cfg.Base.Port,
		UUID:            uuid.Reveal(),
		PublicKey:       publicKey.Reveal(),
		ShortID:         shortID.Reveal(),
		SNI:             cfg.Base.SNI,
		Flow:            cfg.Base.Flow,
		Fingerprint:     cfg.Advanced.Xray.Fingerprint,
		Network:         cfg.Advanced.Xray.Network,
		Security:        cfg.Advanced.Xray.Security,
		Encryption:      cfg.Advanced.Xray.Encryption,
		StubInboundPort: stubPort,
	}
	var conf []byte
	if cfg.Advanced.Enabled && cfg.Advanced.XrayBalancer.Enabled {
		endpoints := make([]xray.RealityEndpoint, 0, len(cfg.Advanced.XrayBalancer.Endpoints))
		for _, ep := range cfg.Advanced.XrayBalancer.Endpoints {
			endpoints = append(endpoints, xray.RealityEndpoint{
				Name:   ep.Name,
				Server: ep.Server,
				Port:   ep.Port,
			})
		}
		conf, err = xray.BuildRealityBalancerConfig(opts, endpoints)
	} else {
		conf, err = xray.BuildRealityClientConfig(opts)
	}
	if err != nil {
		return nil, fmt.Errorf("build reality config: %w", err)
	}
	if start == nil {
		start = xray.StartEngine
	}
	return &Dialer{conf: conf, start: start}, nil
}

func allocateEphemeralLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listen address type %T", ln.Addr())
	}
	return addr.Port, nil
}

// DialStream forwards a target to the embedded Xray instance. The first
// call starts the engine; concurrent first-dials share the same start
// attempt. If the engine fails to start, subsequent calls receive the
// cached startup error so callers can fail closed without leaking the
// reason in user-visible text.
//
// Pre-stream retry policy is left to the caller; reality_server itself
// does not retry because Xray manages connection state internally.
func (d *Dialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	if d.closed.Load() {
		return nil, ErrClosed
	}
	d.once.Do(func() {
		eng, err := d.start(d.conf)
		d.mu.Lock()
		defer d.mu.Unlock()
		if err != nil {
			d.startErr = fmt.Errorf("start reality engine: %w", err)
			return
		}
		// Re-check Close: a concurrent Close between once entry and
		// now should immediately release the freshly-started engine.
		if d.closed.Load() {
			_ = eng.Close()
			d.startErr = ErrClosed
			return
		}
		d.engine = eng
	})
	d.mu.RLock()
	engine := d.engine
	startErr := d.startErr
	d.mu.RUnlock()
	if startErr != nil {
		return nil, startErr
	}
	if engine == nil {
		return nil, ErrClosed
	}
	return engine.DialTarget(ctx, target.Host, target.Port)
}

// Close releases the embedded engine and rejects future dials. It is safe
// to call before the engine has started; in that case the dialer simply
// transitions to the closed state without ever starting Xray.
func (d *Dialer) Close() error {
	if !d.closed.CompareAndSwap(false, true) {
		return nil
	}
	d.mu.Lock()
	engine := d.engine
	d.engine = nil
	d.mu.Unlock()
	if engine == nil {
		return nil
	}
	return engine.Close()
}

// Mode returns the underlying engine mode for diagnostics. Before the
// first dial the dialer reports "uninitialised"; after start, the engine
// drives the value.
func (d *Dialer) Mode() string {
	d.mu.RLock()
	engine := d.engine
	d.mu.RUnlock()
	if engine == nil {
		if d.closed.Load() {
			return "closed"
		}
		return "uninitialised"
	}
	return engine.Mode()
}
