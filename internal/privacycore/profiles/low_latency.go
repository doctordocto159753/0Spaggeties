package profiles

import "falafel/internal/privacycore"

func LowLatencyConfig(base privacycore.Config) (privacycore.Config, error) {
	return Apply(base, LowLatency)
}
