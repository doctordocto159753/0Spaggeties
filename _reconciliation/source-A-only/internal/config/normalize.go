package config

import "strings"

func NormalizeScriptIDs(single string, list []string) []string {
	return dedupeNonEmpty(append([]string{single}, list...))
}

func NormalizeFrontDomains(single string, list []string) []string {
	out := dedupeNonEmpty(append([]string{single}, list...))
	if len(out) == 0 {
		return []string{DefaultMHRFrontDomain}
	}
	return out
}

func NormalizeGoogleIPs(single string, list []string) []string {
	out := dedupeNonEmpty(append([]string{single}, list...))
	if len(out) == 0 {
		return []string{DefaultMHRGoogleIP}
	}
	return out
}

func NormalizeMHRMode(raw string) string {
	mode := strings.TrimSpace(raw)
	if mode == "" {
		return DefaultMHRMode
	}
	return mode
}

func NormalizeEndpointEnabled(enabled *bool) bool {
	return WorkerEffectiveEnabled(enabled)
}

func dedupeNonEmpty(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		s := strings.TrimSpace(v)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
