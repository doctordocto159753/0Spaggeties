package dnsstrategy

import "strings"

func domainMatch(pattern, host string) bool {
	pattern = strings.TrimSpace(strings.ToLower(pattern))
	host = strings.TrimSpace(strings.ToLower(host))
	if strings.HasPrefix(pattern, "domain:") {
		domain := strings.TrimPrefix(pattern, "domain:")
		return host == domain || strings.HasSuffix(host, "."+domain)
	}
	if strings.HasPrefix(pattern, "geosite:") {
		return false
	}
	return host == pattern
}

func scoped(scopes []string, scope Scope) bool {
	if len(scopes) == 0 {
		return true
	}
	for _, s := range scopes {
		if strings.EqualFold(strings.TrimSpace(s), string(scope)) {
			return true
		}
	}
	return false
}

func anyDomainMatch(patterns []string, host string) bool {
	for _, pattern := range patterns {
		if domainMatch(pattern, host) {
			return true
		}
	}
	return false
}
