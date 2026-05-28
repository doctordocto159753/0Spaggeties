package profiles

import "falafel/internal/privacycore"

func AIChatConfig(base privacycore.Config) (privacycore.Config, error) {
	return Apply(base, AIChat)
}
