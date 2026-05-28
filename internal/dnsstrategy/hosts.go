package dnsstrategy

import (
	"fmt"
	"net/netip"
	"strings"
)

func (c Config) Alias(host string, scope Scope) string {
	for _, alias := range c.Hosts.Aliases {
		if !scoped(alias.Scopes, scope) {
			continue
		}
		if domainMatch(alias.Match, host) {
			return strings.TrimSpace(alias.RewriteTo)
		}
	}
	return host
}

func (c Config) Pin(host string, scope Scope) ([]netip.Addr, bool, error) {
	for _, pin := range c.Hosts.Pins {
		if !scoped(pin.Scopes, scope) || !strings.EqualFold(pin.Host, host) {
			continue
		}
		addrs := make([]netip.Addr, 0, len(pin.IPs))
		for _, raw := range pin.IPs {
			addr, err := netip.ParseAddr(strings.TrimSpace(raw))
			if err != nil {
				return nil, true, fmt.Errorf("%w: pin %s has invalid IP %q", ErrInvalidConfig, pin.Host, raw)
			}
			if !c.IPVersion.AllowIPv6 && addr.Is6() {
				continue
			}
			addrs = append(addrs, addr)
		}
		return addrs, true, nil
	}
	return nil, false, nil
}
