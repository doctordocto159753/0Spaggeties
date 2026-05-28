package endpoint

func SafeMetricLabels(labels map[string]string) map[string]string {
	out := make(map[string]string, len(labels))
	for k, v := range labels {
		if k == "endpoint_url" || k == "target_host" || k == "token" {
			continue
		}
		out[k] = v
	}
	return out
}
