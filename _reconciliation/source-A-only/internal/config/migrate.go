package config

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func Migrate(data []byte) ([]byte, error) {
	var root map[string]any
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if root == nil {
		root = map[string]any{}
	}

	if raw, ok := root["active_profile"].(string); ok {
		if strings.TrimSpace(raw) == "mhr_cfw_fused" {
			return nil, fmt.Errorf("%w: unsupported profile %q: use %q", ErrInvalidProfile, raw, ProfileMHRBridge)
		}
	}

	if _, ok := root["version"]; !ok {
		root["version"] = DefaultConfigVersion
	}

	base, _ := root["base"].(map[string]any)
	if base == nil {
		base = map[string]any{}
		root["base"] = base
	}

	if gateway, ok := root["gateway"].(map[string]any); ok {
		if addr, ok := gateway["listen_addr"].(string); ok {
			host, port, err := splitHostPort(addr)
			if err == nil {
				if _, set := base["listen_host"]; !set {
					base["listen_host"] = host
				}
				if _, set := base["listen_port"]; !set {
					base["listen_port"] = port
				}
			}
		}
		if disableSOCKS5, ok := gateway["disable_socks5"].(bool); ok {
			base["socks5_enabled"] = !disableSOCKS5
		}
	}
	delete(root, "gateway")

	out, err := yaml.Marshal(root)
	if err != nil {
		return nil, fmt.Errorf("migrate config: %w", err)
	}
	return out, nil
}

func splitHostPort(addr string) (string, int, error) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return "", 0, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return "", 0, err
	}
	return host, port, nil
}
