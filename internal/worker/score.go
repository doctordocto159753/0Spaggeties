package worker

import "time"

// Score is the deterministic scoring function used by health_aware selection.
//
// It is exported so tests can pin the behavior. The score is roughly:
//
//	weight_score   = max(weight, 1)
//	state_score    = 1.0 (healthy), 0.6 (unknown), 0.3 (degraded), 0.0 (unhealthy)
//	failure_penalty= 1 / (1 + consecFailures)
//	latency_score  = 1 / (1 + latency_ms / 50)
//
// Final = weight_score * state_score * failure_penalty * latency_score.
//
// Higher is better. Equal scores break ties by stable order in Pool.Pick.
func Score(weight int, state State, latency time.Duration, consecFailures int) float64 {
	w := float64(weight)
	if w <= 0 {
		w = 1
	}
	var ss float64
	switch state {
	case StateHealthy:
		ss = 1.0
	case StateUnknown:
		ss = 0.6
	case StateDegraded:
		ss = 0.3
	default:
		ss = 0.0
	}
	fp := 1.0 / (1.0 + float64(consecFailures))
	latencyMs := float64(latency) / float64(time.Millisecond)
	ls := 1.0 / (1.0 + latencyMs/50.0)
	return w * ss * fp * ls
}
