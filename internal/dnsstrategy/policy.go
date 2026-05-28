package dnsstrategy

func (p NetworkPolicyConfig) ApplyDefaults() NetworkPolicyConfig {
	def := DefaultNetworkPolicy()
	if !p.UDP.Enabled {
		p.UDP.RejectUDP443 = true
	}
	if !p.QUIC.Enabled {
		p.QUIC.RejectByDefault = true
	}
	if p.UDP == (UDPPolicyConfig{}) {
		p.UDP = def.UDP
	}
	if p.QUIC == (QUICPolicyConfig{}) {
		p.QUIC = def.QUIC
	}
	if !p.QUIC.Experimental {
		p.QUIC.Experimental = def.QUIC.Experimental
	}
	if !p.QUIC.RequireExplicitAcknowledgement {
		p.QUIC.RequireExplicitAcknowledgement = def.QUIC.RequireExplicitAcknowledgement
	}
	return p
}

func (p NetworkPolicyConfig) RejectsUDP443() bool {
	p = p.ApplyDefaults()
	return !p.UDP.Enabled || p.UDP.RejectUDP443
}

func (p NetworkPolicyConfig) QUICDisabled() bool {
	p = p.ApplyDefaults()
	return !p.QUIC.Enabled || p.QUIC.RejectByDefault
}

func (p NetworkPolicyConfig) ValidateProduction(production bool) error {
	p = p.ApplyDefaults()
	if p.QUIC.Enabled && p.QUIC.RequireExplicitAcknowledgement && !p.QUIC.Acknowledged {
		return ErrInvalidConfig
	}
	if production && p.QUIC.Enabled {
		return ErrInvalidConfig
	}
	return nil
}
