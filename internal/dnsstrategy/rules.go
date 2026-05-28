package dnsstrategy

import "strings"

func (c Config) MatchRule(host string, scope Scope) *RuleConfig {
	for i := range c.Rules {
		rule := &c.Rules[i]
		if len(rule.AppliesTo) > 0 && !scoped(rule.AppliesTo, scope) {
			continue
		}
		if anyDomainMatch(rule.Domains, host) {
			return rule
		}
		for _, suffix := range rule.Suffixes {
			if strings.HasSuffix(strings.ToLower(host), strings.ToLower(strings.TrimPrefix(suffix, "."))) {
				return rule
			}
		}
	}
	return nil
}

func (c Config) DomainStrategy(scope Scope, profile string) DomainStrategy {
	switch profile {
	case "mhr_bridge", "reality_server":
		return StrategyProfileControlled
	}
	if scope == ScopeTarget {
		return StrategyRemoteTarget
	}
	if scope == ScopeEndpoint {
		return StrategyEndpointUseIP
	}
	return StrategyAsIs
}
