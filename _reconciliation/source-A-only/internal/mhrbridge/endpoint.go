package mhrbridge

import (
	"net"
	"net/url"
	"strings"

	"falafel/internal/config"
	"falafel/internal/worker"
)

func endpointIdentityFromMHR(ep config.MHRWorkerEndpoint) worker.EndpointIdentity {
	u, _ := url.Parse(strings.TrimSpace(ep.StreamURL))
	useHTTPS := u != nil && strings.EqualFold(u.Scheme, "https")
	host := ""
	path := "/"
	if u != nil {
		host = u.Host
		if u.Path != "" {
			path = u.Path
		}
	}
	dialAddr := strings.TrimSpace(ep.DialAddr)
	if dialAddr == "" {
		dialAddr = host
	}
	if _, _, err := net.SplitHostPort(dialAddr); err != nil && dialAddr != "" {
		if useHTTPS {
			dialAddr = net.JoinHostPort(dialAddr, "443")
		} else {
			dialAddr = net.JoinHostPort(dialAddr, "80")
		}
	}
	tlsServer := strings.TrimSpace(ep.TLSServerName)
	if tlsServer == "" && u != nil {
		tlsServer = u.Hostname()
	}
	httpAuthority := strings.TrimSpace(ep.HTTPAuthority)
	if httpAuthority == "" {
		httpAuthority = host
	}
	return worker.EndpointIdentity{
		DialAddr:      dialAddr,
		TLSServerName: tlsServer,
		HTTPAuthority: httpAuthority,
		StreamPath:    path,
		UseHTTPS:      useHTTPS,
	}
}
