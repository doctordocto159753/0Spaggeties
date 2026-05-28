package adaptive

import "time"

type Decision struct {
	JitterMax        time.Duration
	PaddingOverhead  float64
	CoverProbability float64
	CoalesceWindow   time.Duration
	Reason           string
}

func DisabledDecision() Decision {
	return Decision{Reason: "disabled"}
}
