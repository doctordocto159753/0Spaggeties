package adaptive

func SafeDecisionSummary(d Decision) map[string]string {
	return map[string]string{"reason": d.Reason}
}
