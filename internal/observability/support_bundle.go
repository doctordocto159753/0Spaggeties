package observability

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"falafel/internal/redact"
)

type BundleInput struct {
	Status      RuntimeStatus      `json:"status"`
	Events      []Event            `json:"events"`
	Metrics     MetricSnapshot     `json:"metrics"`
	Diagnostics []DiagnosticResult `json:"diagnostics"`
	Config      map[string]any     `json:"config,omitempty"`
}

func WriteSupportBundle(dir string, input BundleInput) (string, error) {
	input = sanitizeBundleInput(input)
	if dir == "" {
		dir = filepath.Join("logs", "support")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "0spaggeties-support-" + time.Now().UTC().Format("20060102-150405") + ".zip"
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	if err := writeBundleJSON(zw, "status.json", input.Status); err != nil {
		return "", err
	}
	if err := writeBundleJSON(zw, "events.json", input.Events); err != nil {
		return "", err
	}
	if err := writeBundleJSON(zw, "metrics.json", input.Metrics); err != nil {
		return "", err
	}
	if err := writeBundleJSON(zw, "diagnostics.json", input.Diagnostics); err != nil {
		return "", err
	}
	if len(input.Config) > 0 {
		sanitizedConfig := sanitizeAny("config", input.Config)
		cfgMap, _ := sanitizedConfig.(map[string]any)
		if err := writeBundleJSON(zw, "config.sanitized.json", cfgMap); err != nil {
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return path, nil
}

func sanitizeBundleInput(input BundleInput) BundleInput {
	input.Status.LastError = sanitizeStringField("last_error", input.Status.LastError)
	input.Status.ActiveProfile = sanitizeStringField("active_profile", input.Status.ActiveProfile)
	for i := range input.Status.EndpointHealth {
		input.Status.EndpointHealth[i].Detail = sanitizeStringField("detail", input.Status.EndpointHealth[i].Detail)
		input.Status.EndpointHealth[i].LastError = sanitizeStringField("last_error", input.Status.EndpointHealth[i].LastError)
		if len(input.Status.EndpointHealth[i].Fields) > 0 {
			for k, v := range input.Status.EndpointHealth[i].Fields {
				input.Status.EndpointHealth[i].Fields[k] = sanitizeStringField(k, v)
			}
		}
	}
	for i := range input.Events {
		input.Events[i].Message = sanitizeStringField("message", input.Events[i].Message)
		if len(input.Events[i].Fields) > 0 {
			for k, v := range input.Events[i].Fields {
				input.Events[i].Fields[k] = sanitizeStringField(k, v)
			}
		}
	}
	for i := range input.Diagnostics {
		input.Diagnostics[i].Message = sanitizeStringField("message", input.Diagnostics[i].Message)
		if len(input.Diagnostics[i].Fields) > 0 {
			for k, v := range input.Diagnostics[i].Fields {
				input.Diagnostics[i].Fields[k] = sanitizeStringField(k, v)
			}
		}
	}
	return input
}

func sanitizeAny(field string, value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, raw := range v {
			if shouldDropField(key) {
				continue
			}
			out[key] = sanitizeAny(key, raw)
		}
		return out
	case []any:
		out := make([]any, 0, len(v))
		for _, item := range v {
			out = append(out, sanitizeAny(field, item))
		}
		return out
	case string:
		return sanitizeStringField(field, v)
	default:
		return v
	}
}

func sanitizeStringField(field, value string) string {
	key := strings.ToLower(strings.TrimSpace(field))
	if key == "" {
		return value
	}
	switch {
	case strings.Contains(key, "ech_config"),
		strings.Contains(key, "config_list"):
		return "[REDACTED]"
	case key == "ech":
		return "[REDACTED]"
	case strings.Contains(key, "secret"),
		strings.Contains(key, "token"),
		strings.Contains(key, "password"),
		strings.Contains(key, "private_key"),
		strings.Contains(key, "auth"),
		strings.Contains(key, "key_env"),
		strings.Contains(key, "ca_key"):
		return "[REDACTED]"
	case strings.Contains(key, "target"), strings.Contains(key, "host"), strings.Contains(key, "domain"):
		return redact.TargetHost(value)
	case strings.Contains(key, "script"), strings.Contains(key, "deployment"):
		return redact.ScriptID(value)
	case strings.Contains(key, "url"), strings.Contains(key, "endpoint"), strings.Contains(key, "authority"):
		return redact.EndpointURL(value)
	}
	return value
}

func shouldDropField(field string) bool {
	key := strings.ToLower(strings.TrimSpace(field))
	if key == "" {
		return false
	}
	switch {
	case strings.Contains(key, "ech_config"), strings.Contains(key, "config_list"):
		return true
	case strings.Contains(key, "private_key"), strings.Contains(key, "ca_key"):
		return true
	case strings.Contains(key, "secret"), strings.Contains(key, "token"), strings.Contains(key, "password"):
		return true
	case key == "env":
		return true
	case strings.Contains(key, "auth_key"), strings.Contains(key, "key_env"):
		return true
	}
	return false
}

func writeBundleJSON(zw *zip.Writer, name string, payload any) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}
