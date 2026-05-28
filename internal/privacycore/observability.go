package privacycore

type Observer interface {
	Inc(name string, labels map[string]string)
	Observe(name string, value float64, labels map[string]string)
}

func SafeLabels(labels map[string]string) map[string]string {
	out := make(map[string]string, len(labels))
	for k, v := range labels {
		if _, forbidden := ForbiddenMetricLabels[k]; forbidden {
			continue
		}
		out[k] = v
	}
	return out
}
