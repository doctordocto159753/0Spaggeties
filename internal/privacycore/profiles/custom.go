package profiles

import "falafel/internal/privacycore"

func CustomConfig(base privacycore.Config) (privacycore.Config, error) {
	return Apply(base, Custom)
}
