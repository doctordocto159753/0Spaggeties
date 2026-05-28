package endpoint

type ResultKind string

const (
	ResultSuccess        ResultKind = "success"
	ResultNetworkTimeout ResultKind = "network_timeout"
	ResultTLSFailure     ResultKind = "tls_failure"
	ResultAuthFailure    ResultKind = "auth_failure"
	ResultPolicyDenied   ResultKind = "policy_denied"
	ResultQuota          ResultKind = "quota"
	ResultReplayReject   ResultKind = "replay_reject"
)

type Result struct {
	Kind ResultKind
	Err  error
}

func applyResult(it *item, cfg RotationConfig, result Result) {
	switch result.Kind {
	case ResultSuccess:
		it.successes++
		it.failures = 0
		if it.successes >= cfg.SuccessRecoveryThreshold {
			it.state = StateHealthy
			it.cooldown = zeroTime()
		}
	case ResultTLSFailure:
		it.state = StateUnhealthy
		it.failures++
	case ResultQuota:
		it.state = StateCooldown
		it.cooldown = now().Add(cfg.Cooldown)
	case ResultNetworkTimeout:
		it.failures++
		it.state = StateDegraded
		if it.failures >= cfg.FailureThreshold {
			it.state = StateCooldown
			it.cooldown = now().Add(cfg.Cooldown)
		}
	case ResultAuthFailure, ResultPolicyDenied, ResultReplayReject:
		return
	default:
		if result.Err != nil {
			it.failures++
			it.state = StateDegraded
		}
	}
}
