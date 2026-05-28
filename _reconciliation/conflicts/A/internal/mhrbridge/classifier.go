package mhrbridge

import (
	"net"
	"strings"

	"falafel/internal/transport"
)

type Classifier struct {
	directHosts map[string]struct{}
}

func NewClassifier(directHosts []string) *Classifier {
	out := map[string]struct{}{}
	for _, host := range directHosts {
		h := strings.ToLower(strings.TrimSpace(host))
		if h == "" {
			continue
		}
		out[h] = struct{}{}
	}
	return &Classifier{directHosts: out}
}

func (c *Classifier) IsGoogleOwned(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return strings.HasSuffix(h, ".google.com") || strings.HasSuffix(h, ".youtube.com") || h == "google.com" || h == "youtube.com"
}

func (c *Classifier) IsConfiguredDirect(host string) bool {
	_, ok := c.directHosts[strings.ToLower(strings.TrimSpace(host))]
	return ok
}

func (c *Classifier) IsOpaqueLikely(target transport.Target) bool {
	return target.Port != 80 && target.Port != 443
}

func IsPrivateOrLoopbackHost(host string) bool {
	h := strings.TrimSpace(host)
	if ip := net.ParseIP(h); ip != nil {
		if ip.IsLoopback() {
			return true
		}
		if ip.IsPrivate() {
			return true
		}
	}
	lc := strings.ToLower(h)
	return lc == "localhost"
}
