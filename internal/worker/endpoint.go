package worker

import (
	"crypto/x509"
	"fmt"
	"net/url"
	"time"
)

// EndpointIdentity separates TCP dial target, TLS SNI, HTTP :authority, and
// request path. It must never be derived from the user relay target.
type EndpointIdentity struct {
	DialAddr      string
	TLSServerName string
	HTTPAuthority string
	StreamPath    string
	UseHTTPS      bool
	TLSSkipVerify bool
}

// StreamURL builds the HTTPS or HTTP URL for requests (authority + path).
// TCP still dials DialAddr via the transport.
func (e EndpointIdentity) StreamURL() string {
	scheme := "http"
	if e.UseHTTPS {
		scheme = "https"
	}
	u := url.URL{Scheme: scheme, Host: e.HTTPAuthority, Path: e.StreamPath}
	return u.String()
}

// CacheKey keys cached http.Clients when multiple workers share transports.
func (e EndpointIdentity) CacheKey() string {
	s := "http"
	if e.UseHTTPS {
		s = "https"
	}
	skip := "0"
	if e.TLSSkipVerify {
		skip = "1"
	}
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s", s, e.DialAddr, e.TLSServerName, e.HTTPAuthority, e.StreamPath, skip)
}

// HTTPTune maps profile transport knobs into the shared worker HTTP client builder.
type HTTPTune struct {
	ForceHTTP2            bool
	DisableCompression    bool
	IdleTimeout           time.Duration
	ResponseHeaderTimeout time.Duration
	// TestOnlyRootCAs is used only in tests (e.g. httptest TLS). Leave nil in production callers.
	TestOnlyRootCAs *x509.CertPool
	// EncryptedClientHelloConfigList enables client-side ECH for endpoint TLS when available.
	EncryptedClientHelloConfigList []byte
}
