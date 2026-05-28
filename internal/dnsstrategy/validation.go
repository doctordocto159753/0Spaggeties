package dnsstrategy

import (
	"fmt"
	"net/netip"
	"strings"
)

func (c *Config) ApplyDefaults() {
	def := DefaultConfig()
	if c.Strategy == "" {
		c.Strategy = def.Strategy
	}
	if !c.PreserveDomainTargets {
		c.PreserveDomainTargets = def.PreserveDomainTargets
	}
	if c.Scopes.Endpoint.DefaultResolver == "" {
		c.Scopes.Endpoint = def.Scopes.Endpoint
	}
	if c.Scopes.Target.DefaultResolution == "" {
		c.Scopes.Target = def.Scopes.Target
	}
	if c.Scopes.Diagnostics.MaxParallel == 0 {
		c.Scopes.Diagnostics = def.Scopes.Diagnostics
	}
	if c.IPVersion.Default == "" {
		c.IPVersion = def.IPVersion
	}
	if c.Hosts.Aliases == nil {
		c.Hosts.Aliases = def.Hosts.Aliases
	}
	if c.Hosts.Pins == nil {
		c.Hosts.Pins = def.Hosts.Pins
	}
	if c.Servers == nil {
		c.Servers = def.Servers
	}
	if c.Rules == nil {
		c.Rules = def.Rules
	}
	if c.DoH.Mode == "" {
		c.DoH = def.DoH
	}
	if c.DoT.Mode == "" {
		c.DoT = def.DoT
	}
	if c.LeakPolicy == (LeakPolicyConfig{}) {
		c.LeakPolicy = def.LeakPolicy
	}
}

func (c Config) Validate() error {
	if c.Strategy != "remote_by_default" {
		return fmt.Errorf("%w: dns.strategy must be remote_by_default", ErrInvalidConfig)
	}
	if c.Scopes.Target.DefaultResolution != "remote" {
		return fmt.Errorf("%w: target.default_resolution must be remote", ErrInvalidConfig)
	}
	if c.LeakPolicy.BlockLocalTargetResolution && c.Scopes.Target.LocalResolutionAllowed {
		return fmt.Errorf("%w: target local resolution conflicts with leak policy", ErrInvalidConfig)
	}
	if c.DoH.Enabled && c.SecureMode && !c.DoHDotAcknowledged {
		return fmt.Errorf("%w: DoH in secure mode requires explicit acknowledgement", ErrInvalidConfig)
	}
	if c.DoT.Enabled && c.SecureMode && !c.DoHDotAcknowledged {
		return fmt.Errorf("%w: DoT in secure mode requires explicit acknowledgement", ErrInvalidConfig)
	}
	for _, pin := range c.Hosts.Pins {
		if strings.TrimSpace(pin.Host) == "" {
			return fmt.Errorf("%w: pin host required", ErrInvalidConfig)
		}
		for _, raw := range pin.IPs {
			if _, err := netip.ParseAddr(raw); err != nil {
				return fmt.Errorf("%w: pin %s invalid IP %q", ErrInvalidConfig, pin.Host, raw)
			}
		}
	}
	return nil
}
