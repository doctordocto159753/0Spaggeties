package config

import "strings"

func (b *PostchiBase) EffectiveFinalizerSecretEnv() string {
	if b == nil {
		return ""
	}
	s := strings.TrimSpace(b.FinalizerSecretEnv)
	if s != "" {
		return s
	}
	if b.DeprecatedClientFinalizer != nil {
		return strings.TrimSpace(b.DeprecatedClientFinalizer.FinalizerSecretEnv)
	}
	return ""
}

func (b *PostchiBase) HasDeprecatedFinalizerLocator() bool {
	if b == nil || b.DeprecatedClientFinalizer == nil {
		return false
	}
	d := b.DeprecatedClientFinalizer
	return strings.TrimSpace(d.Server) != "" || d.Port != 0
}
