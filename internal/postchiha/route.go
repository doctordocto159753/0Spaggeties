package postchiha

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

var opaqueRouteIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,63}$`)

// ValidateOpaqueRouteID validates route IDs that may cross laptop→national→edge.
// Route IDs must be opaque labels, never hostnames, IPs, URLs, ports, or any
// locator-like value. Keep this in sync with worker/postchiha_* route guards.
func ValidateOpaqueRouteID(route string) error {
	r := strings.TrimSpace(route)
	if r == "" {
		return fmt.Errorf("edge route id is required")
	}
	if !opaqueRouteIDPattern.MatchString(r) {
		return fmt.Errorf("edge route id must be an opaque label")
	}
	lc := strings.ToLower(r)
	for _, bad := range []string{"finalizer", "upstream", "origin", "host", "port", "http", "https"} {
		if strings.Contains(lc, bad) {
			return fmt.Errorf("edge route id must not resemble a locator")
		}
	}
	if strings.ContainsAny(r, ".:/\\") {
		return fmt.Errorf("edge route id must not contain locator punctuation")
	}
	if net.ParseIP(r) != nil {
		return fmt.Errorf("edge route id must not be an IP address")
	}
	return nil
}
