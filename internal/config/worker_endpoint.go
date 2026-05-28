package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"falafel/internal/worker"
)

var (
	ErrWorkerMissingDialAddr       = errors.New("config: worker dial_addr missing after normalization")
	ErrWorkerMissingTLSServerName  = errors.New("config: worker tls_server_name required for TLS with IP dial_addr")
	ErrWorkerMissingHTTPAuthority  = errors.New("config: worker http_authority missing after normalization")
	ErrWorkerInvalidStreamPath     = errors.New("config: worker stream_path must start with '/'")
	ErrWorkerProductionTLSInsecure = errors.New("config: tls_skip_verify forbidden unless allow_insecure_worker_urls is enabled (test-only)")
)

// WorkerEffectiveEnabled returns true when enabled is nil or explicitly true.
func WorkerEffectiveEnabled(enabled *bool) bool {
	if enabled == nil {
		return true
	}
	return *enabled
}

// NormalizeNationalWorkerEndpoint combines explicit fields and/or edge_url.
func NormalizeNationalWorkerEndpoint(w *WorkerConfig, allowInsecureURLs, allowTLSSkip bool) (worker.EndpointIdentity, error) {
	return normalizeWorkerEndpoint(normalizeInput{
		prefix:            "national_server.workers",
		name:              w.Name,
		legacyURL:         w.EdgeURL,
		dialAddr:          w.DialAddr,
		tlsServer:         w.TLSServerName,
		httpAuth:          w.HTTPAuthority,
		streamPath:        w.StreamPath,
		scheme:            w.Scheme,
		tlsSkipVerify:     w.TLSSkipVerify,
		allowInsecureURLs: allowInsecureURLs,
		allowTLSSkip:      allowTLSSkip,
	})
}

// NormalizePostchiWorkerEndpoint combines url shorthand and/or explicit fields.
func NormalizePostchiWorkerEndpoint(w *PostchiWorkerConfig, allowInsecureURLs, allowTLSSkip bool) (worker.EndpointIdentity, error) {
	return normalizeWorkerEndpoint(normalizeInput{
		prefix:            "postchiha.postchi_workers",
		name:              w.Name,
		legacyURL:         w.URL,
		dialAddr:          w.DialAddr,
		tlsServer:         w.TLSServerName,
		httpAuth:          w.HTTPAuthority,
		streamPath:        w.StreamPath,
		scheme:            w.Scheme,
		tlsSkipVerify:     w.TLSSkipVerify,
		allowInsecureURLs: allowInsecureURLs,
		allowTLSSkip:      allowTLSSkip,
	})
}

// NormalizeEdgeWorkerEndpoint combines edge_url and/or explicit fields.
func NormalizeEdgeWorkerEndpoint(e *EdgeWorkerConfig, allowInsecureURLs, allowTLSSkip bool) (worker.EndpointIdentity, error) {
	return normalizeWorkerEndpoint(normalizeInput{
		prefix:            "postchiha.edge_workers",
		name:              e.Name,
		legacyURL:         e.EdgeURL,
		dialAddr:          e.DialAddr,
		tlsServer:         e.TLSServerName,
		httpAuth:          e.HTTPAuthority,
		streamPath:        e.StreamPath,
		scheme:            e.Scheme,
		tlsSkipVerify:     e.TLSSkipVerify,
		allowInsecureURLs: allowInsecureURLs,
		allowTLSSkip:      allowTLSSkip,
	})
}

// NormalizeMHRWorkerEndpoint combines edge_url and/or explicit endpoint fields.
func NormalizeMHRWorkerEndpoint(w *WorkerConfig, allowInsecureURLs, allowTLSSkip bool) (worker.EndpointIdentity, error) {
	return normalizeWorkerEndpoint(normalizeInput{
		prefix:            "mhr_bridge.worker_endpoints",
		name:              w.Name,
		legacyURL:         w.EdgeURL,
		dialAddr:          w.DialAddr,
		tlsServer:         w.TLSServerName,
		httpAuth:          w.HTTPAuthority,
		streamPath:        w.StreamPath,
		scheme:            w.Scheme,
		tlsSkipVerify:     w.TLSSkipVerify,
		allowInsecureURLs: allowInsecureURLs,
		allowTLSSkip:      allowTLSSkip,
	})
}

type normalizeInput struct {
	prefix, name      string
	legacyURL         string
	dialAddr          string
	tlsServer         string
	httpAuth          string
	streamPath        string
	scheme            string
	tlsSkipVerify     bool
	allowInsecureURLs bool
	allowTLSSkip      bool
}

func normalizeWorkerEndpoint(in normalizeInput) (worker.EndpointIdentity, error) {
	if in.tlsSkipVerify && !in.allowTLSSkip {
		return worker.EndpointIdentity{}, fmt.Errorf("%w: %s %q", ErrWorkerProductionTLSInsecure, in.prefix, in.name)
	}

	legacy := strings.TrimSpace(in.legacyURL)
	explicitDial := strings.TrimSpace(in.dialAddr)
	if legacy == "" && explicitDial == "" {
		return worker.EndpointIdentity{}, fmt.Errorf("%w: %s %q (set dial_addr or edge_url/url)",
			ErrWorkerMissingDialAddr, in.prefix, in.name)
	}

	useHTTPS := true
	schemeGuess := strings.ToLower(strings.TrimSpace(in.scheme))

	var lu *url.URL
	if legacy != "" {
		if err := validateWorkerURL(in.prefix+".url", in.name, legacy, in.allowInsecureURLs); err != nil {
			return worker.EndpointIdentity{}, err
		}
		parsed, err := url.Parse(legacy)
		if err != nil {
			return worker.EndpointIdentity{}, fmt.Errorf("%s %q: %w", in.prefix, in.name, err)
		}
		lu = parsed
		useHTTPS = lu.Scheme == "https"
	} else if schemeGuess == "http" {
		if !in.allowInsecureURLs {
			return worker.EndpointIdentity{}, fmt.Errorf(
				"%s %q: scheme http requires profiles.*.advanced.enabled and allow_insecure_worker_urls",
				in.prefix, in.name,
			)
		}
		useHTTPS = false
	} else if schemeGuess != "" && schemeGuess != "https" {
		return worker.EndpointIdentity{}, fmt.Errorf("%s %q: unsupported scheme %q (use https or http)", in.prefix, in.name, in.scheme)
	}

	var hostFromURL, portFromURL string
	if lu != nil {
		hostFromURL = lu.Hostname()
		portFromURL = lu.Port()
		if portFromURL == "" {
			if useHTTPS {
				portFromURL = "443"
			} else {
				portFromURL = "80"
			}
		}
	}

	id := worker.EndpointIdentity{
		UseHTTPS:      useHTTPS,
		TLSSkipVerify: in.tlsSkipVerify && in.allowTLSSkip,
	}

	switch {
	case explicitDial != "":
		id.DialAddr = explicitDial
		if _, _, serr := net.SplitHostPort(id.DialAddr); serr != nil {
			dh := strings.TrimSpace(id.DialAddr)
			if dh == "" {
				return worker.EndpointIdentity{}, fmt.Errorf("%w: %s %q", ErrWorkerMissingDialAddr, in.prefix, in.name)
			}
			dp := "443"
			if !useHTTPS {
				dp = "80"
			}
			id.DialAddr = net.JoinHostPort(dh, dp)
		}
	case hostFromURL != "":
		id.DialAddr = net.JoinHostPort(hostFromURL, portFromURL)
	default:
		return worker.EndpointIdentity{}, fmt.Errorf("%w: %s %q", ErrWorkerMissingDialAddr, in.prefix, in.name)
	}

	dialHost, dialPort, err := net.SplitHostPort(id.DialAddr)
	if err != nil {
		return worker.EndpointIdentity{}, fmt.Errorf("%s %q: invalid dial_addr %q: %w", in.prefix, in.name, id.DialAddr, err)
	}
	isIPDial := net.ParseIP(dialHost) != nil
	hostFromURLIsIP := hostFromURL != "" && net.ParseIP(hostFromURL) != nil

	switch {
	case !useHTTPS:
		id.TLSServerName = ""
	case strings.TrimSpace(in.tlsServer) != "":
		id.TLSServerName = strings.TrimSpace(in.tlsServer)
	case hostFromURL != "" && !hostFromURLIsIP:
		id.TLSServerName = hostFromURL
	case !isIPDial:
		id.TLSServerName = dialHost
	default:
		return worker.EndpointIdentity{}, fmt.Errorf("%w: %s %q",
			ErrWorkerMissingTLSServerName, in.prefix, in.name)
	}

	auth := strings.TrimSpace(in.httpAuth)
	switch {
	case auth != "":
		id.HTTPAuthority = auth
	case hostFromURL != "":
		id.HTTPAuthority = httpAuthorityFromHostPort(hostFromURL, portFromURL, useHTTPS)
	case !isIPDial:
		id.HTTPAuthority = httpAuthorityFromHostPort(dialHost, dialPort, useHTTPS)
	case id.TLSServerName != "":
		id.HTTPAuthority = httpAuthorityFromHostPort(id.TLSServerName, dialPort, useHTTPS)
	default:
		return worker.EndpointIdentity{}, fmt.Errorf("%w: %s %q",
			ErrWorkerMissingHTTPAuthority, in.prefix, in.name)
	}

	sp := strings.TrimSpace(in.streamPath)
	if sp == "" {
		if lu != nil && lu.EscapedPath() != "" {
			id.StreamPath = lu.EscapedPath()
		} else {
			id.StreamPath = "/"
		}
	} else {
		id.StreamPath = sp
	}
	if !strings.HasPrefix(id.StreamPath, "/") {
		return worker.EndpointIdentity{}, fmt.Errorf("%w: %s %q",
			ErrWorkerInvalidStreamPath, in.prefix, in.name)
	}

	return id, nil
}

func httpAuthorityFromHostPort(host, port string, useHTTPS bool) string {
	if host == "" {
		return ""
	}
	if useHTTPS && port == "443" {
		return host
	}
	if !useHTTPS && port == "80" {
		return host
	}
	return net.JoinHostPort(host, port)
}
