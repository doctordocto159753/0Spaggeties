package profiles

import "falafel/internal/privacycore"

func TelegramLikeConfig(base privacycore.Config) (privacycore.Config, error) {
	return Apply(base, TelegramLike)
}
