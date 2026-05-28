package mhrbridge

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"falafel/internal/transport"
)

type Classifier struct {
	directHosts   map[string]struct{}
	denyPrivateIP bool
	denyLoopback  bool
}

func NewClassifier(directHosts []string, denyPrivateIP, denyLoopback bool) *Classifier {
	hosts := make(map[string]struct{}, len(directHosts))
	for _, host := range directHosts {
		if normalized := strings.TrimSpace(strings.ToLower(host)); normalized != "" {
			hosts[normalized] = struct{}{}
		}
	}
	return &Classifier{
		directHosts:   hosts,
		denyPrivateIP: denyPrivateIP,
		denyLoopback:  denyLoopback,
	}
}

func (c *Classifier) ValidateTarget(target transport.Target) error {
	host := strings.TrimSpace(target.Host)
	if host == "" {
		return fmt.Errorf("%w: empty host", ErrNoMHRRoute)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil
	}
	if c.denyLoopback && ip.IsLoopback() {
		return fmt.Errorf("%w: loopback targets are blocked", ErrNoMHRRoute)
	}
	if c.denyPrivateIP && isPrivateIP(ip) {
		return fmt.Errorf("%w: private targets are blocked", ErrNoMHRRoute)
	}
	return nil
}

func (c *Classifier) IsDirectHost(target transport.Target) bool {
	host := strings.ToLower(strings.TrimSpace(target.Host))
	if host == "" {
		return false
	}
	if _, ok := c.directHosts[host]; ok {
		return true
	}
	return IsGoogleOwned(host)
}

func (c *Classifier) IsOpaqueLikely(target transport.Target) bool {
	switch target.Port {
	case 80, 443:
		return false
	default:
		return true
	}
}

func IsGoogleOwned(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, suffix := range []string{
		".google.com",
		".googlevideo.com",
		".gstatic.com",
		".youtube.com",
		".ytimg.com",
		".ggpht.com",
		".googleapis.com",
		".googleusercontent.com",
	} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	switch host {
	case "google.com", "youtube.com", "gstatic.com", "googleapis.com":
		return true
	}
	return false
}

func isPrivateIP(ip net.IP) bool {
	if ip.IsPrivate() {
		return true
	}
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	if v4[0] == 169 && v4[1] == 254 {
		return true
	}
	return false
}

func hostPort(target transport.Target) string {
	return net.JoinHostPort(target.Host, strconv.Itoa(target.Port))
}
