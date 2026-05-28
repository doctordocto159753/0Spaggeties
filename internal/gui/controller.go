package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"falafel/internal/app"
	"falafel/internal/config"
	"falafel/internal/observability"
	"falafel/internal/redact"
	"gopkg.in/yaml.v3"
)

type Controller struct {
	runtime app.Controller
}

func NewController(runtime app.Controller) *Controller {
	return &Controller{runtime: runtime}
}

func DefaultConfigPath() string {
	appData := os.Getenv("APPDATA")
	if strings.TrimSpace(appData) == "" {
		return filepath.Join(".", "config.yaml")
	}
	return filepath.Join(appData, "0Spaggeties", "config.yaml")
}

func (c *Controller) LoadConfig(path string) (*config.AppConfig, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultConfigPath()
	}
	return config.Load(path)
}

func (c *Controller) SaveConfig(path string, cfg config.AppConfig) error {
	if err := cfg.ApplyDefaults(); err != nil {
		return err
	}
	vr := ValidateConfigModel(&cfg)
	if !vr.OK {
		return fmt.Errorf("config invalid")
	}
	if strings.TrimSpace(path) == "" {
		path = DefaultConfigPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (c *Controller) ValidateConfig(cfg config.AppConfig) ValidationResult {
	return ValidateConfigModel(&cfg)
}

func (c *Controller) Start(path string) error {
	if c.runtime == nil {
		return fmt.Errorf("runtime controller is not configured")
	}
	if strings.TrimSpace(path) == "" {
		path = DefaultConfigPath()
	}
	return c.runtime.Start(path)
}

func (c *Controller) Stop() error {
	if c.runtime == nil {
		return fmt.Errorf("runtime controller is not configured")
	}
	return c.runtime.Stop()
}

func (c *Controller) Status() RuntimeStatusView {
	if c.runtime == nil {
		return RuntimeStatusView{State: "stopped"}
	}
	status := c.runtime.Status()
	components := make([]ComponentHealthView, 0, len(status.GatewayHealth)+len(status.EndpointHealth)+1)
	components = append(components, ComponentHealthView{
		Component: status.ProfileHealth.Component,
		State:     string(status.ProfileHealth.State),
		Detail:    sanitizeString(status.ProfileHealth.Detail),
	})
	for _, h := range status.GatewayHealth {
		components = append(components, ComponentHealthView{
			Component: h.Component,
			State:     string(h.State),
			Detail:    sanitizeString(h.Detail),
		})
	}
	for _, h := range status.EndpointHealth {
		components = append(components, ComponentHealthView{
			Component: h.Component,
			State:     string(h.State),
			Detail:    sanitizeString(h.Detail),
		})
	}
	return RuntimeStatusView{
		State:         runtimeStateView(status.State),
		ActiveProfile: status.ActiveProfile,
		HTTPProxy:     listenerAddr(status.ListenAddrs, "http_connect"),
		SOCKS5Proxy:   listenerAddr(status.ListenAddrs, "socks5"),
		ProfileHealth: string(status.ProfileHealth.State),
		ActiveStreams: status.Counters.ActiveStreams,
		BytesUp:       status.Counters.BytesUp,
		BytesDown:     status.Counters.BytesDown,
		LastError:     sanitizeString(status.LastError),
		Components:    components,
	}
}

func runtimeStateView(state observability.RuntimeState) string {
	if state == observability.RuntimeStateClosed || state == observability.RuntimeStateUnknown {
		return "stopped"
	}
	return string(state)
}

func (c *Controller) RecentEvents() []EventView {
	if c.runtime == nil {
		return nil
	}
	events := c.runtime.RecentEvents()
	out := make([]EventView, 0, len(events))
	for _, e := range events {
		out = append(out, EventView{
			Time:      e.Time.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
			Level:     string(e.Level),
			Component: e.Component,
			Code:      e.Code,
			Message:   sanitizeString(e.Message),
			Fields:    sanitizeFields(e.Fields),
		})
	}
	return out
}

func (c *Controller) RunDiagnostic(name string) (observability.DiagnosticResult, error) {
	if c.runtime == nil {
		return observability.DiagnosticResult{}, fmt.Errorf("runtime controller is not configured")
	}
	res, err := c.runtime.RunDiagnostic(name)
	if err != nil {
		return observability.DiagnosticResult{}, err
	}
	res.Message = sanitizeString(res.Message)
	res.Fields = sanitizeFields(res.Fields)
	return res, nil
}

func (c *Controller) ListDiagnostics() []string {
	if c.runtime == nil {
		return nil
	}
	return c.runtime.ListDiagnostics()
}

func (c *Controller) ExportSupportBundle() (string, error) {
	if c.runtime == nil {
		return "", fmt.Errorf("runtime controller is not configured")
	}
	return c.runtime.ExportSupportBundle()
}

func (c *Controller) ProfileDescriptors() []ProfileDescriptor {
	descriptors := app.DefaultProfileDescriptors()
	if c.runtime != nil {
		descriptors = c.runtime.ProfileDescriptors()
	}
	out := make([]ProfileDescriptor, 0, len(descriptors))
	for _, d := range descriptors {
		out = append(out, ProfileDescriptor{
			Name:                 d.Name,
			DisplayName:          d.DisplayName,
			Description:          d.Description,
			Stability:            d.Stability,
			Shareable:            d.Shareable,
			SupportsHTTPConnect:  d.SupportsHTTPConnect,
			SupportsSOCKS5:       d.SupportsSOCKS5,
			RequiresRemoteDeploy: d.RequiresRemoteDeploy,
			RequiresMITM:         d.RequiresMITM,
		})
	}
	return out
}

func sanitizeString(in string) string {
	in = redactInlineKeyValues(in)
	in = redactScriptIDs(in)
	return in
}

func sanitizeFields(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		lk := strings.ToLower(k)
		switch {
		case strings.Contains(lk, "target"):
			out[k] = redact.TargetHost(v)
		case strings.Contains(lk, "script"):
			out[k] = redact.ScriptID(v)
		case strings.Contains(lk, "url"), strings.Contains(lk, "endpoint"):
			out[k] = redact.EndpointURL(v)
		case strings.Contains(lk, "token"), strings.Contains(lk, "secret"), strings.Contains(lk, "auth"):
			out[k] = redact.Secret(v)
		default:
			out[k] = sanitizeString(v)
		}
	}
	return out
}

func listenerAddr(list []observability.ListenerStatus, name string) string {
	for _, l := range list {
		if l.Name == name {
			return l.Addr
		}
	}
	return ""
}

var (
	inlineKVRe = regexp.MustCompile(`(?i)\b(token|secret|auth|password)\s*=\s*([^\s,;]+)`)
	scriptIDRe = regexp.MustCompile(`AKfy[a-zA-Z0-9_-]{6,}`)
)

func redactInlineKeyValues(in string) string {
	return inlineKVRe.ReplaceAllStringFunc(in, func(match string) string {
		parts := strings.SplitN(match, "=", 2)
		if len(parts) != 2 {
			return match
		}
		return strings.TrimSpace(parts[0]) + "=[REDACTED]"
	})
}

func redactScriptIDs(in string) string {
	return scriptIDRe.ReplaceAllStringFunc(in, redact.ScriptID)
}
