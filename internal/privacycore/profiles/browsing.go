package profiles

import "falafel/internal/privacycore"

func BrowsingConfig(base privacycore.Config) (privacycore.Config, error) {
	return Apply(base, Browsing)
}
