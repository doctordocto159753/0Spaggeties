package adaptive

import "time"

type Signals struct {
	QueueDepth      int
	WriteLatency    time.Duration
	EndpointHealthy bool
	TrafficProfile  string
	FailureRate     float64
	Congested       bool
}
