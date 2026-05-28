package worker

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

// NewHTTPClient builds an http.Client that dials ep.DialAddr for TCP whether
// the request URL uses HTTP or HTTPS, sets TLS ServerName/SNI via
// http.Transport.TLSClientConfig for HTTPS so stdlib completes the TLS stack
// and ALPN (HTTP/2) works with ForceAttemptHTTP2.
//
// Requests must still use EndpointIdentity.StreamURL (or equivalent) with
// HTTPAuthority as host; callers set req.Host to HTTPAuthority explicitly
// where needed.
func NewHTTPClient(ep EndpointIdentity, tune HTTPTune) *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	tr := &http.Transport{
		ForceAttemptHTTP2:     tune.ForceHTTP2,
		DisableCompression:    tune.DisableCompression,
		IdleConnTimeout:       tune.IdleTimeout,
		ResponseHeaderTimeout: tune.ResponseHeaderTimeout,
		ExpectContinueTimeout: time.Second,
		Proxy:                 nil,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, ep.DialAddr)
		},
	}
	if ep.UseHTTPS {
		cfg := &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: ep.TLSServerName,
		}
		if len(tune.EncryptedClientHelloConfigList) > 0 {
			cfg.EncryptedClientHelloConfigList = append([]byte(nil), tune.EncryptedClientHelloConfigList...)
			cfg.MinVersion = tls.VersionTLS13
		}
		if tune.TestOnlyRootCAs != nil {
			cfg.RootCAs = tune.TestOnlyRootCAs
		}
		if ep.TLSSkipVerify {
			cfg.InsecureSkipVerify = true
		}
		tr.TLSClientConfig = cfg
	}
	return &http.Client{Transport: tr}
}
