package postchiha

import "falafel/internal/profile"

func readyHealth(workerCount, healthyCount, edgeCount int, detail string) profile.Health {
	return profile.Health{
		State:          profile.HealthReady,
		WorkerCount:    workerCount,
		HealthyWorkers: healthyCount,
		EdgeCount:      edgeCount,
		Detail:         detail,
	}
}
