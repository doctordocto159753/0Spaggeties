package reality

import "falafel/internal/profile"

func lazyPendingHealth() profile.Health {
	return profile.Health{State: profile.HealthReady, Detail: "xray lazy start pending", Mode: "uninitialised"}
}
