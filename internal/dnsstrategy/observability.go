package dnsstrategy

const (
	MetricEndpointResolveTotal         = "dns_endpoint_resolve_total"
	MetricRemoteResolveTotal           = "dns_remote_resolve_total"
	MetricLocalTargetResolveBlockTotal = "dns_local_target_resolve_block_total"
	MetricPolicyRejectTotal            = "dns_policy_reject_total"
	MetricPrivateRejectTotal           = "dns_private_reject_total"
	MetricRuleMatchTotal               = "dns_rule_match_total"
	MetricExpectIPRejectTotal          = "dns_expect_ip_reject_total"
	MetricSkipFallbackTotal            = "dns_skip_fallback_total"
)

var ForbiddenMetricLabels = map[string]struct{}{
	"target":        {},
	"target_host":   {},
	"target_domain": {},
	"token":         {},
	"client_ip":     {},
	"endpoint_url":  {},
}

func SafeLabels(labels map[string]string) map[string]string {
	out := make(map[string]string, len(labels))
	for key, value := range labels {
		if _, forbidden := ForbiddenMetricLabels[key]; forbidden {
			continue
		}
		out[key] = value
	}
	return out
}
