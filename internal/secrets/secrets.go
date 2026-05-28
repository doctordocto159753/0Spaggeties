// Package secrets centralizes secret loading and redaction.
//
// The Secret type is the only structure that should hold raw secret material
// at runtime. It deliberately implements fmt.Stringer, fmt.Formatter, and
// json/text marshaling so that accidental log statements never expose the
// underlying value.
//
// Callers should resolve env-var references at startup, after config
// validation, and never store the resulting Secret in YAML, files, or
// fields readable by the network. Anywhere logging is desired, use the
// redaction helpers in this package on the surrounding context.
package secrets

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// ErrMissing is returned when a required environment variable is empty.
//
// The error intentionally does not embed the env value (there is none) and
// only mentions the env-var name. It is safe to bubble up to logs.
type ErrMissing struct {
	EnvVar string
}

func (e *ErrMissing) Error() string {
	return fmt.Sprintf("required environment variable %q is not set", e.EnvVar)
}

// Secret wraps an environment-sourced credential. The raw value is unexported
// and only accessible via Reveal(); all other access paths return [REDACTED].
type Secret struct {
	envVar string
	value  string
}

// LoadRequiredEnv resolves the named env var and returns a Secret. Empty
// values produce an *ErrMissing whose message includes only the env-var
// name. The env value itself is never logged or echoed.
func LoadRequiredEnv(envVar string) (Secret, error) {
	envVar = strings.TrimSpace(envVar)
	if envVar == "" {
		return Secret{}, errors.New("environment variable name is required")
	}
	v := os.Getenv(envVar)
	if v == "" {
		return Secret{envVar: envVar}, &ErrMissing{EnvVar: envVar}
	}
	return Secret{envVar: envVar, value: v}, nil
}

// FromValue builds a Secret directly from a string. It exists for tests and
// for situations where the value is generated in-memory (for example, a
// freshly minted UUID for a friend). Callers must still ensure the value
// is not persisted to disk.
func FromValue(envVar, value string) Secret {
	return Secret{envVar: envVar, value: value}
}

// EnvVar returns the env-var name that backed this secret. It is safe to log.
func (s Secret) EnvVar() string { return s.envVar }

// IsZero reports whether the secret carries no value. It is safe to log.
func (s Secret) IsZero() bool { return s.value == "" }

// Reveal returns the raw secret. Use only inside the call chain that needs
// the credential (e.g. a single AEAD seal) and never store the result in
// long-lived fields, logs, or errors.
func (s Secret) Reveal() string { return s.value }

// Bytes returns the raw secret as a byte slice. Callers must not retain a
// reference to the underlying array past the immediate cryptographic op.
func (s Secret) Bytes() []byte { return []byte(s.value) }

// String implements fmt.Stringer and always returns [REDACTED].
func (s Secret) String() string { return "[REDACTED]" }

// GoString implements fmt.GoStringer to keep %#v output redaction-clean.
func (s Secret) GoString() string { return "[REDACTED]" }

// Format implements fmt.Formatter so verbs like %v, %s, %q, and %x return
// the same redacted token instead of the underlying value.
func (s Secret) Format(state fmt.State, verb rune) {
	_, _ = state.Write([]byte("[REDACTED]"))
}

// MarshalJSON ensures Secret never lands in JSON output by accident.
func (s Secret) MarshalJSON() ([]byte, error) {
	return []byte(`"[REDACTED]"`), nil
}

// MarshalText ensures Secret never lands in plain-text encoders.
func (s Secret) MarshalText() ([]byte, error) {
	return []byte("[REDACTED]"), nil
}

// MarshalYAML is the YAML counterpart of MarshalText.
func (s Secret) MarshalYAML() (interface{}, error) {
	return "[REDACTED]", nil
}

// Redact returns the input with any registered secret value replaced by
// [REDACTED]. It is intended for error messages and log fields that may
// contain interpolated user-supplied strings.
//
// Callers must pass every relevant Secret instance; the function makes no
// global registry. If the caller knows a secret might appear in s but does
// not have its value, it should not pass s to logs at all.
func Redact(s string, masks ...Secret) string {
	out := s
	for _, m := range masks {
		if m.value == "" {
			continue
		}
		out = strings.ReplaceAll(out, m.value, "[REDACTED]")
	}
	return out
}

// RedactBytes is the []byte variant of Redact.
func RedactBytes(b []byte, masks ...Secret) []byte {
	if len(b) == 0 {
		return b
	}
	out := make([]byte, len(b))
	copy(out, b)
	for _, m := range masks {
		if m.value == "" {
			continue
		}
		out = []byte(strings.ReplaceAll(string(out), m.value, "[REDACTED]"))
	}
	return out
}
