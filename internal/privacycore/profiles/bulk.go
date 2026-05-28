package profiles

import "falafel/internal/privacycore"

func BulkConfig(base privacycore.Config) (privacycore.Config, error) {
	return Apply(base, Bulk)
}
