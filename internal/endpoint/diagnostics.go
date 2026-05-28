package endpoint

func Diagnostics() []string {
	return []string{"endpoint.show-pool", "endpoint.check-cooldown", "endpoint.check-stickiness"}
}
