package dnsstrategy

import (
	"net/netip"
)

type PostResolvePolicy struct {
	DenyPrivate   bool `yaml:"deny_private"`
	DenyLoopback  bool `yaml:"deny_loopback"`
	DenyLinkLocal bool `yaml:"deny_link_local"`
	DenyMulticast bool `yaml:"deny_multicast"`
}

func (p PostResolvePolicy) Check(addrs []netip.Addr) error {
	for _, addr := range addrs {
		if p.DenyPrivate && addr.IsPrivate() {
			return ErrPrivateAddress
		}
		if p.DenyLoopback && addr.IsLoopback() {
			return ErrPolicyRejected
		}
		if p.DenyLinkLocal && addr.IsLinkLocalUnicast() {
			return ErrPolicyRejected
		}
		if p.DenyMulticast && addr.IsMulticast() {
			return ErrPolicyRejected
		}
	}
	return nil
}

func (c Config) CheckExpectIPs(addrs []netip.Addr, expect []string) error {
	if len(expect) == 0 {
		return nil
	}
	for _, addr := range addrs {
		for _, rule := range expect {
			if ipClassMatches(addr, rule) {
				return nil
			}
		}
	}
	return ErrExpectIPMismatch
}

func ipClassMatches(addr netip.Addr, class string) bool {
	switch class {
	case "geoip:private":
		return addr.IsPrivate()
	case "loopback":
		return addr.IsLoopback()
	case "link_local":
		return addr.IsLinkLocalUnicast()
	case "multicast":
		return addr.IsMulticast()
	case "geoip:cn":
		return addr.Is4() && (addr.As4()[0] == 223 || addr.As4()[0] == 120 || addr.String() == "1.12.12.12")
	default:
		parsed, err := netip.ParseAddr(class)
		return err == nil && parsed == addr
	}
}
