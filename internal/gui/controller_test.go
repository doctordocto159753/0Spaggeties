package gui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"falafel/internal/app"
	"falafel/internal/config"
	"falafel/internal/gui"
	"falafel/internal/observability"
)

type fakeRuntime struct {
	startCount int
	stopCount  int
	lastPath   string
	status     observability.RuntimeStatus
	events     []observability.Event
}

func (f *fakeRuntime) Start(path string) error { f.startCount++; f.lastPath = path; return nil }
func (f *fakeRuntime) Stop() error             { f.stopCount++; return nil }
func (f *fakeRuntime) Status() observability.RuntimeStatus {
	return f.status
}
func (f *fakeRuntime) RecentEvents() []observability.Event { return f.events }
func (f *fakeRuntime) RunDiagnostic(name string) (observability.DiagnosticResult, error) {
	return observability.DiagnosticResult{Name: name, Status: "pass", Message: "ok secret=abc"}, nil
}
func (f *fakeRuntime) ListDiagnostics() []string { return []string{"runtime.check-config"} }
func (f *fakeRuntime) ProfileDescriptors() []app.ProfileDescriptor {
	return []app.ProfileDescriptor{
		{Name: "mhr_bridge", DisplayName: "mhr_bridge", Stability: "beta", SupportsHTTPConnect: true, SupportsSOCKS5: true},
	}
}
func (f *fakeRuntime) ExportSupportBundle() (string, error) {
	return "bundle.zip", nil
}

func TestControllerStartStopCallsRuntimeOnce(t *testing.T) {
	rt := &fakeRuntime{}
	c := gui.NewController(rt)
	if err := c.Start("x.yaml"); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := c.Stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if rt.startCount != 1 || rt.stopCount != 1 {
		t.Fatalf("unexpected counts start=%d stop=%d", rt.startCount, rt.stopCount)
	}
}

func TestStatusViewRedactsSensitiveLastError(t *testing.T) {
	rt := &fakeRuntime{
		status: observability.RuntimeStatus{
			State:         observability.RuntimeStateFailed,
			ActiveProfile: "mhr_bridge",
			LastError:     "token=abc secret=xyz",
			ProfileHealth: observability.Health{Component: "profile.mhr_bridge", State: observability.HealthFailed},
			Counters:      observability.RuntimeCounters{ActiveStreams: 3, BytesUp: 10, BytesDown: 20},
		},
	}
	c := gui.NewController(rt)
	view := c.Status()
	if view.LastError == "token=abc secret=xyz" {
		t.Fatal("expected redacted last error")
	}
}

func TestRecentEventsSanitized(t *testing.T) {
	rt := &fakeRuntime{
		events: []observability.Event{
			observability.NewEvent(observability.LevelInfo, "auth", "auth.token_rejected", "runtime started", map[string]string{
				"target_host": "example.com",
				"script_id":   "AKfycbx123456",
				"token":       "secret-token",
				"secret_env":  "TOP_SECRET",
			}),
		},
	}
	c := gui.NewController(rt)
	events := c.RecentEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Fields["target_host"] == "example.com" {
		t.Fatal("target host must be redacted")
	}
	if !strings.HasPrefix(events[0].Fields["target_host"], "h:") {
		t.Fatalf("target host should be hashed/redacted, got %q", events[0].Fields["target_host"])
	}
	if events[0].Fields["script_id"] == "AKfycbx123456" {
		t.Fatal("script id must be masked")
	}
	if !strings.Contains(events[0].Fields["script_id"], "...") {
		t.Fatalf("script id should be masked, got %q", events[0].Fields["script_id"])
	}
	if events[0].Fields["token"] == "secret-token" {
		t.Fatal("token field must be redacted")
	}
	if events[0].Fields["secret_env"] == "TOP_SECRET" {
		t.Fatal("secret field must be redacted")
	}
	if events[0].Message != "runtime started" {
		t.Fatalf("ordinary message should remain readable, got %q", events[0].Message)
	}
}

func TestRunDiagnosticSanitizesInlineSecret(t *testing.T) {
	c := gui.NewController(&fakeRuntime{})
	out, err := c.RunDiagnostic("runtime.check-config")
	if err != nil {
		t.Fatalf("diagnostic: %v", err)
	}
	if out.Message == "ok secret=abc" {
		t.Fatal("inline secret must be redacted")
	}
}

func TestSaveConfigValidates(t *testing.T) {
	c := gui.NewController(&fakeRuntime{})
	cfg := config.AppConfig{
		ActiveProfile: "national_server",
		Base: config.BaseConfig{
			ListenHost:        "127.0.0.1",
			ListenPort:        8085,
			PublicBindAllowed: false,
			LogLevel:          "info",
			LogFormat:         "text",
			MaxConnections:    256,
			ShutdownGrace:     10 * time.Second,
			ConnectionIdle:    90 * time.Second,
		},
		Profiles: config.ProfilesConfig{
			National: config.NationalProfile{
				Base: config.NationalBase{
					SecretEnv: "FALAFEL_SECRET",
					Workers: []config.WorkerConfig{
						{
							Name:             "w1",
							EdgeURL:          "https://edge.example/stream",
							Weight:           100,
							ResolvedEndpoint: config.WorkerConfig{}.ResolvedEndpoint,
						},
					},
				},
			},
		},
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := c.SaveConfig(path, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stat: %v", err)
	}
	bad := cfg
	bad.Base.ListenPort = -1
	if err := c.SaveConfig(filepath.Join(t.TempDir(), "bad.yaml"), bad); err == nil {
		t.Fatal("expected validation failure")
	}
}

func TestDefaultConfigPathUses0SpaggetiesDir(t *testing.T) {
	t.Setenv("APPDATA", `C:\Users\dev\AppData\Roaming`)
	got := gui.DefaultConfigPath()
	want := filepath.Join(`C:\Users\dev\AppData\Roaming`, "0Spaggeties", "config.yaml")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
