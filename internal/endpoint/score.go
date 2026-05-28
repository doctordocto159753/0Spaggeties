package endpoint

func Score(state State) int {
	switch state {
	case StateHealthy:
		return 100
	case StateUnknown:
		return 80
	case StateDegraded:
		return 40
	case StateCooldown:
		return 10
	default:
		return 0
	}
}
