package mhrbridge

import "falafel/internal/profile"

func readyHealth(mode string, workerCount int) profile.Health {
	return profile.Health{
		State:          profile.HealthReady,
		Mode:           mode,
		WorkerCount:    workerCount,
		HealthyWorkers: workerCount,
	}
}
