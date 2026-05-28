package fingerprint

func SafeLabels(labels map[string]string) map[string]string {
	out := make(map[string]string, len(labels))
	for k, v := range labels {
		if containsAnyFold(k, []string{"target", "token", "client_ip", "endpoint", "url", "tracking", "session"}) {
			continue
		}
		out[k] = v
	}
	return out
}
