package telebridge

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	sharedpolicy "falafel/internal/policy"
	"falafel/internal/privacycore"
	"falafel/internal/telebridge/auth"
	"falafel/internal/telebridge/carrier"
	"falafel/internal/telebridge/endpoint"
	"falafel/internal/transport"
)

type ClientDialer struct {
	sessions             *SessionManager
	carrier              carrier.Carrier
	auth                 auth.Codec
	endpoints            endpoint.Provider
	policy               *ClientPolicy
	privacy              privacycore.Config
	privacySecret        []byte
	privacyFrameObserver privacycore.FrameObserver
}

type ClientPolicy struct {
	engine *sharedpolicy.Engine
}

func NewClientPolicy(ports []int) *ClientPolicy {
	return NewClientPolicyWithRules(ports, true, true, true, true)
}

func NewClientPolicyWithRules(ports []int, denyPrivateRanges, denyLoopback, denyLinkLocal, denyMulticast bool) *ClientPolicy {
	engine, _ := sharedpolicy.New(sharedpolicy.Config{
		AllowPorts:        ports,
		DenyPrivateRanges: denyPrivateRanges,
		DenyLoopback:      denyLoopback,
		DenyLinkLocal:     denyLinkLocal,
		DenyMulticast:     denyMulticast,
		ResolveDomains:    false,
	})
	return &ClientPolicy{engine: engine}
}

func (p *ClientPolicy) Check(target transport.Target) error {
	if p.engine == nil {
		return fmt.Errorf("%w: policy not configured", ErrPolicyDenied)
	}
	if err := p.engine.Check(context.Background(), sharedpolicy.Target{
		Host:    target.Host,
		Port:    target.Port,
		Profile: "telebridge",
		Purpose: "telebridge_stream",
	}); err != nil {
		return fmt.Errorf("%w: %v", ErrPolicyDenied, err)
	}
	return nil
}

type ClientOptions struct {
	Sessions             *SessionManager
	Carrier              carrier.Carrier
	Auth                 auth.Codec
	Endpoints            endpoint.Provider
	Policy               *ClientPolicy
	PrivacyCore          privacycore.Config
	PrivacySecret        []byte
	PrivacyFrameObserver privacycore.FrameObserver
}

func NewClientDialer(opts ClientOptions) (*ClientDialer, error) {
	if opts.Sessions == nil {
		return nil, fmt.Errorf("telebridge client requires session manager")
	}
	if opts.Carrier == nil {
		return nil, fmt.Errorf("telebridge client requires carrier")
	}
	if opts.Auth == nil {
		return nil, fmt.Errorf("telebridge client requires auth codec")
	}
	if opts.Endpoints == nil {
		return nil, fmt.Errorf("telebridge client requires endpoint provider")
	}
	if opts.Policy == nil {
		return nil, fmt.Errorf("telebridge client requires policy")
	}
	if opts.PrivacyCore.Enabled && len(opts.PrivacySecret) == 0 {
		return nil, fmt.Errorf("telebridge privacy_core enabled requires privacy secret from encryption.key_env")
	}
	return &ClientDialer{
		sessions:             opts.Sessions,
		carrier:              opts.Carrier,
		auth:                 opts.Auth,
		endpoints:            opts.Endpoints,
		policy:               opts.Policy,
		privacy:              opts.PrivacyCore,
		privacySecret:        append([]byte(nil), opts.PrivacySecret...),
		privacyFrameObserver: opts.PrivacyFrameObserver,
	}, nil
}

func (d *ClientDialer) DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error) {
	if err := d.policy.Check(target); err != nil {
		return nil, err
	}
	session, sessionCtx, err := d.sessions.Open(ctx, StreamRequest{
		Target:   target,
		ClientID: "falafel",
		Ingress:  "gateway",
	})
	if err != nil {
		return nil, err
	}
	d.sessions.SetState(session.ID, SessionOpening)
	meta := auth.RouteMeta{
		Version:    1,
		SessionID:  session.ID,
		TargetHost: target.Host,
		TargetPort: target.Port,
		ClientID:   session.ClientID,
		IssuedAt:   time.Now().Unix(),
		ExpiresAt:  time.Now().Add(d.auth.TokenTTL()).Unix(),
		NonceID:    uuid.NewString(),
		KeyID:      d.auth.KeyID(),
	}
	token, err := d.auth.SealRoute(meta)
	if err != nil {
		d.sessions.Close(session.ID, SessionFailed, err)
		return nil, fmt.Errorf("%w: %v", ErrAuthFailed, err)
	}
	ep, err := d.endpoints.Pick(sessionCtx, "stream")
	if err != nil {
		d.sessions.Close(session.ID, SessionFailed, err)
		return nil, fmt.Errorf("%w: %v", ErrNoEndpointAvailable, err)
	}
	spec := carrier.StreamSpec{
		SessionID:   session.ID,
		TargetHost:  target.Host,
		TargetPort:  target.Port,
		ClientID:    session.ClientID,
		Ingress:     session.Ingress,
		RouteToken:  token,
		KeyID:       d.auth.KeyID(),
		PrivacyCore: d.privacy.Enabled,
	}
	started := time.Now()
	stream, err := d.carrier.Open(sessionCtx, ep, spec)
	d.endpoints.Report(sessionCtx, ep, endpoint.DialResult{
		Err:      err,
		Duration: time.Since(started),
	})
	if err != nil {
		d.sessions.Close(session.ID, SessionFailed, err)
		return nil, fmt.Errorf("%w: %v", ErrCarrierOpenFailed, err)
	}
	if d.privacy.Enabled {
		stream, err = privacycore.WrapClient(stream, d.privacySecret, privacycore.StreamOptions{
			KeyID:         d.privacy.Encryption.KeyID,
			SessionID:     session.ID,
			Profile:       "telebridge",
			Purpose:       "telebridge_stream",
			Replay:        d.privacy.Replay,
			Config:        d.privacy,
			FrameObserver: d.privacyFrameObserver,
		})
		if err != nil {
			d.sessions.Close(session.ID, SessionFailed, err)
			return nil, err
		}
	}
	d.sessions.SetState(session.ID, SessionActive)
	return &trackedConn{
		sessionID: session.ID,
		manager:   d.sessions,
		rwc:       stream,
	}, nil
}

type trackedConn struct {
	sessionID string
	manager   *SessionManager
	rwc       io.ReadWriteCloser
}

func (c *trackedConn) Read(p []byte) (int, error) {
	n, err := c.rwc.Read(p)
	if n > 0 {
		c.manager.AddBytes(c.sessionID, 0, uint64(n))
	}
	return n, err
}

func (c *trackedConn) Write(p []byte) (int, error) {
	n, err := c.rwc.Write(p)
	if n > 0 {
		c.manager.AddBytes(c.sessionID, uint64(n), 0)
	}
	return n, err
}

func (c *trackedConn) CloseWrite() error {
	if hc, ok := c.rwc.(transport.HalfCloser); ok {
		return hc.CloseWrite()
	}
	return nil
}

func (c *trackedConn) Close() error {
	err := c.rwc.Close()
	c.manager.Close(c.sessionID, SessionClosed, err)
	return err
}
