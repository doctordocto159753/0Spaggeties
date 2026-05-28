package profile

type HealthState string

const (
	HealthUnknown  HealthState = "unknown"
	HealthStarting HealthState = "starting"
	HealthReady    HealthState = "ready"
	HealthHealthy  HealthState = "healthy"
	HealthDegraded HealthState = "degraded"
	HealthFailed   HealthState = "failed"
	HealthClosed   HealthState = "closed"
)

type Health struct {
	State          HealthState
	Message        string
	Detail         string
	LastError      string
	WorkerCount    int
	HealthyWorkers int
	EdgeCount      int
	Mode           string
}
