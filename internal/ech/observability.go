package ech

const (
	MetricAttemptTotal  = "ech_attempt_total"
	MetricAppliedTotal  = "ech_applied_total"
	MetricFallbackTotal = "ech_fallback_total"
	MetricRejectTotal   = "ech_reject_total"
)

func SafeDiagnosticFields(result DiagnosticResult) map[string]string {
	fields := map[string]string{
		"diagnostic": result.Name,
		"profile":    result.Profile,
		"status":     result.Status,
		"reason":     result.Reason,
	}
	if result.Domain != "" {
		fields["endpoint_domain"] = result.Domain
	}
	return fields
}
