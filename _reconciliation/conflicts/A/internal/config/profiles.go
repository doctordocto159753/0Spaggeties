package config

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidProfile is the public sentinel for any rejected `active_profile`.
// Callers branch with errors.Is rather than parsing error text. The wrapped
// detail tells the operator which name was rejected and which names are
// supported.
var ErrInvalidProfile = errors.New("config: invalid active_profile")

// ErrInvalidConfig is the public sentinel for any structural validation
// failure (missing required field, invalid value, forbidden combination).
// Validation helpers wrap it with the offending path.
var ErrInvalidConfig = errors.New("config: invalid configuration")

// ErrPostchiClientFinalizerLocatorForbidden is returned when laptop YAML
// carries finalizer host/port (forbidden; finalizer locator is edge-only).
var ErrPostchiClientFinalizerLocatorForbidden = errors.New("config: postchiha laptop must not configure finalizer host/port")

// ProfileName is the typed name of a supported runtime profile.
//
// The set of names is intentionally closed and centrally registered so that
// the rest of the codebase can branch on profiles without scattered string
// comparisons. Unknown or deprecated names (notably the removed `local` and
// `foreign_server` profiles) must be rejected before any network component
// is constructed; they are not aliases.
type ProfileName string

const (
	ProfileNational     ProfileName = "national_server"
	ProfileReality      ProfileName = "reality_server"
	ProfilePostchi      ProfileName = "postchiha"
	ProfileMHRBridge    ProfileName = "mhr_bridge"
	ProfileCDNFinalizer ProfileName = "cdn_finalizer"
)

// supportedProfiles is the authoritative registry of runtime profiles.
// It is declared as a slice so iteration order is stable for error messages.
var supportedProfiles = []ProfileName{
	ProfileNational,
	ProfileReality,
	ProfilePostchi,
	ProfileMHRBridge,
	ProfileCDNFinalizer,
}

// deprecatedProfiles documents legacy names that must produce a clear,
// actionable error. They are not treated as aliases.
var deprecatedProfiles = map[string]string{
	"local":           "the `local` profile has been removed; run reality_server, national_server, or postchiha instead",
	"foreign_server":  "the `foreign_server` profile has been removed; run reality_server, national_server, or postchiha instead",
	"foreign":         "the `foreign_server` profile has been removed; run reality_server, national_server, or postchiha instead",
	"reality":         "use `reality_server` rather than the legacy `reality` alias",
	"google_fronting": "removed; use mhr_bridge",
	"domain_fronting": "removed; use mhr_bridge or cdn_finalizer",
	"custom_domain":   "removed; use cdn_finalizer",
	"mhr_cfw_fused":   "removed; use mhr_bridge",
}

// ParseProfile validates a textual profile name and returns the typed value.
// It is the single entry point used by config validation; callers must not
// re-implement profile recognition.
func ParseProfile(raw string) (ProfileName, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("%w: active_profile is required (expected one of %s)", ErrInvalidProfile, SupportedProfilesString())
	}
	if msg, ok := deprecatedProfiles[strings.ToLower(name)]; ok {
		return "", fmt.Errorf("%w: unsupported profile %q: %s", ErrInvalidProfile, name, msg)
	}
	for _, p := range supportedProfiles {
		if string(p) == name {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: unsupported profile %q (expected one of %s)", ErrInvalidProfile, name, SupportedProfilesString())
}

// SupportedProfiles returns a copy of the canonical profile list.
func SupportedProfiles() []ProfileName {
	out := make([]ProfileName, len(supportedProfiles))
	copy(out, supportedProfiles)
	return out
}

// SupportedProfilesString returns a human-readable list of supported profiles
// suitable for error messages.
func SupportedProfilesString() string {
	parts := make([]string, 0, len(supportedProfiles))
	for _, p := range supportedProfiles {
		parts = append(parts, string(p))
	}
	return strings.Join(parts, ", ")
}
