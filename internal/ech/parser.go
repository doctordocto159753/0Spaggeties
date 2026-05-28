package ech

import (
	"encoding/base64"
	"fmt"
	"strings"
)

func DecodeStaticConfig(cfg Config) ([]byte, error) {
	value := strings.TrimSpace(cfg.Static.ECHConfigListBase64)
	if value == "" {
		return nil, fmt.Errorf("%w: static.ech_config_list_base64 is empty", ErrInvalidConfig)
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("%w: static.ech_config_list_base64 is not valid base64", ErrInvalidConfig)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: static ECHConfigList is empty", ErrInvalidConfig)
	}
	return raw, nil
}

func HasStaticConfig(cfg Config) bool {
	return strings.TrimSpace(cfg.Static.ECHConfigListBase64) != ""
}
