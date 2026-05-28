package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"falafel/internal/config"
	"falafel/internal/gateway"
	"falafel/internal/logging"
	"falafel/internal/observability"
	"falafel/internal/secrets"
	"falafel/internal/transport"
)

type DialerFactory func(ctx context.Context, cfg *config.AppConfig, profile config.ProfileName, logger *logging.Logger) (transport.StreamDialer, func(), error)

type Options struct {
	DialerFactory   DialerFactory
	EventBufferSize int
	Metrics         observability.Metrics
	SupportDir      string
}

type Runtime struct {
	mu sync.RWMutex

	opts Options

	cfgPath string
	cfg     *config.AppConfig
	logger  *logging.Logger

	eventBuf    *observability.RingBufferSink
	eventSink   observability.Sink
	metrics     observability.Metrics
	diagnostics *observability.Registry

	status             observability.RuntimeStatus
	diagnosticsHistory []observability.DiagnosticResult

	runCtx    context.Context
	runCancel context.CancelFunc
	runDone   chan struct{}
	runErr    error

	dialerCloser func()
}

type listenerReady struct {
	name string
	addr string
}

func NewRuntime(opts Options) *Runtime {
	if opts.DialerFactory == nil {
		opts.DialerFactory = DefaultDialerFactory
	}
	if opts.EventBufferSize <= 0 {
		opts.EventBufferSize = 512
	}
	if opts.Metrics == nil {
		opts.Metrics = observability.NewInMemoryMetrics()
	}
	r := &Runtime{opts: opts}
	r.status.State = observability.RuntimeStateClosed
	r.status.ProfileHealth = observability.Health{Component: "profile", State: observability.HealthUnknown}
	return r
}

func (r *Runtime) Start(path string) error {
	r.mu.Lock()
	if r.runCancel != nil {
		r.mu.Unlock()
		return fmt.Errorf("app: runtime already running")
	}
	if strings.TrimSpace(path) == "" {
		r.mu.Unlock()
		return fmt.Errorf("app: config path is required")
	}
	cfg, err := config.Load(path)
	if err != nil {
		r.mu.Unlock()
		return err
	}
	profile, err := cfg.ActiveProfileName()
	if err != nil {
		r.mu.Unlock()
		return err
	}
	logger := logging.New(
		"0spaggeties",
		logging.ParseLevel(cfg.Base.LogLevel),
		cfg.Base.LogFormat == "json",
		nil,
	)
	events := observability.NewRingBufferSink(r.opts.EventBufferSize, true)
	eventSink := observability.NewMultiSink(events, observability.NewLogSink(logger))
	metrics := r.opts.Metrics
	diagnostics := observability.NewRegistry()

	runtimeCtx, cancel := context.WithCancel(context.Background())
	dialer, closer, err := r.opts.DialerFactory(runtimeCtx, cfg, profile, logger)
	if err != nil {
		cancel()
		r.mu.Unlock()
		return err
	}
	readyCh := make(chan listenerReady, 4)
	services, listeners, err := r.buildServices(cfg, dialer, logger, eventSink, metrics, readyCh)
	if err != nil {
		cancel()
		closer()
		r.mu.Unlock()
		return err
	}
	manager := gateway.NewManager(services...)

	r.cfgPath = path
	r.cfg = cfg
	r.logger = logger
	r.eventBuf = events
	r.eventSink = eventSink
	r.metrics = metrics
	r.diagnostics = diagnostics
	r.diagnosticsHistory = nil
	r.runCtx = runtimeCtx
	r.runCancel = cancel
	r.runDone = make(chan struct{})
	r.runErr = nil
	r.dialerCloser = closer

	now := time.Now().UTC()
	r.status = observability.RuntimeStatus{
		State:         observability.RuntimeStateStarting,
		ActiveProfile: string(profile),
		ListenAddrs:   listeners,
		StartedAt:     now,
		ProfileHealth: observability.Health{State: observability.HealthStarting, Component: "profile." + string(profile), UpdatedAt: now},
		GatewayHealth: makeGatewayHealth(listeners, observability.HealthStarting),
		Counters:      observability.RuntimeCounters{},
	}
	r.registerDiagnosticsLocked()
	r.eventSink.Emit(observability.NewEvent(observability.LevelInfo, "runtime", "runtime.starting", "0Spaggeties runtime starting", map[string]string{"profile": string(profile)}))

	go func() {
		err := manager.Serve(runtimeCtx)
		r.mu.Lock()
		defer r.mu.Unlock()
		if err != nil && !errors.Is(err, context.Canceled) {
			r.runErr = err
			r.status.State = observability.RuntimeStateFailed
			r.status.LastError = err.Error()
			r.status.ProfileHealth = observability.Health{State: observability.HealthFailed, Component: r.status.ProfileHealth.Component, Detail: "gateway manager failed", LastError: err.Error(), UpdatedAt: time.Now().UTC()}
			r.status.GatewayHealth = makeGatewayHealth(r.status.ListenAddrs, observability.HealthFailed)
			r.eventSink.Emit(observability.NewEvent(observability.LevelError, "runtime", "runtime.failed", "runtime failed", map[string]string{"error": err.Error()}))
		} else {
			r.status.State = observability.RuntimeStateClosed
			r.status.ProfileHealth = observability.Health{State: observability.HealthClosed, Component: r.status.ProfileHealth.Component, UpdatedAt: time.Now().UTC()}
			r.status.GatewayHealth = makeGatewayHealth(r.status.ListenAddrs, observability.HealthClosed)
			r.eventSink.Emit(observability.NewEvent(observability.LevelInfo, "runtime", "runtime.stopped", "runtime stopped", nil))
		}
		if r.dialerCloser != nil {
			r.dialerCloser()
			r.dialerCloser = nil
		}
		r.runCancel = nil
		close(r.runDone)
	}()

	done := r.runDone
	r.mu.Unlock()

	if err := r.waitForReadiness(readyCh, done, len(services), cfg.Runtime.ReadinessTimeout); err != nil {
		cancel()
		if done != nil {
			<-done
		}
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runCancel == nil {
		if r.runErr != nil {
			return r.runErr
		}
		return fmt.Errorf("app: runtime stopped during startup")
	}
	r.status.State = observability.RuntimeStateReady
	r.status.ProfileHealth = observability.Health{State: observability.HealthReady, Component: "profile." + string(profile), UpdatedAt: time.Now().UTC()}
	r.status.GatewayHealth = makeGatewayHealth(listeners, observability.HealthReady)
	r.eventSink.Emit(observability.NewEvent(observability.LevelInfo, "runtime", "runtime.ready", "0Spaggeties runtime ready", map[string]string{"profile": string(profile)}))
	return nil
}

func (r *Runtime) buildServices(cfg *config.AppConfig, dialer transport.StreamDialer, logger *logging.Logger, sink observability.Sink, metrics observability.Metrics, readyCh chan<- listenerReady) ([]gateway.Service, []observability.ListenerStatus, error) {
	services := make([]gateway.Service, 0, 2)
	listeners := make([]observability.ListenerStatus, 0, 2)

	httpCfg := cfg.Base.EffectiveHTTPConnect()
	if httpCfg.Enabled {
		addr := net.JoinHostPort(httpCfg.Host, strconv.Itoa(httpCfg.Port))
		svc, err := gateway.NewConnectService(gateway.Options{
			Addr:           addr,
			Dialer:         dialer,
			Logger:         logger.WithFields(map[string]any{"component": "gateway.http_connect"}),
			MaxConnections: cfg.Base.MaxConnections,
			IdleTimeout:    cfg.Base.ConnectionIdle,
			ShutdownGrace:  cfg.Base.ShutdownGrace,
			BufferPool:     transport.NewBufferPool(0),
			EventSink:      sink,
			Metrics:        metrics,
			OnReady:        notifyReady(readyCh),
		})
		if err != nil {
			return nil, nil, err
		}
		services = append(services, svc)
		listeners = append(listeners, observability.ListenerStatus{Name: svc.Name(), Addr: svc.Addr(), State: "enabled"})
	}

	socksCfg := cfg.Base.EffectiveSOCKS5()
	if socksCfg.Enabled {
		authMode := gateway.SOCKS5AuthNone
		username := ""
		password := ""
		if strings.EqualFold(socksCfg.AuthMode, "password") {
			authMode = gateway.SOCKS5AuthPassword
			secretUser, err := secrets.LoadRequiredEnv(socksCfg.UsernameEnv)
			if err != nil {
				return nil, nil, err
			}
			secretPass, err := secrets.LoadRequiredEnv(socksCfg.PasswordEnv)
			if err != nil {
				return nil, nil, err
			}
			username = secretUser.Reveal()
			password = secretPass.Reveal()
		}
		addr := net.JoinHostPort(socksCfg.Host, strconv.Itoa(socksCfg.Port))
		svc, err := gateway.NewSOCKS5Service(gateway.SOCKS5Options{
			Addr:                 addr,
			Dialer:               dialer,
			Logger:               logger.WithFields(map[string]any{"component": "gateway.socks5"}),
			MaxConnections:       cfg.Base.MaxConnections,
			IdleTimeout:          cfg.Base.ConnectionIdle,
			ShutdownGrace:        cfg.Base.ShutdownGrace,
			BufferPool:           transport.NewBufferPool(0),
			AuthMode:             authMode,
			Username:             username,
			Password:             password,
			DialEstablishTimeout: 30 * time.Second,
			OnReady:              notifyReady(readyCh),
		})
		if err != nil {
			return nil, nil, err
		}
		services = append(services, svc)
		listeners = append(listeners, observability.ListenerStatus{Name: svc.Name(), Addr: svc.Addr(), State: "enabled"})
	}

	if len(services) == 0 {
		return nil, nil, fmt.Errorf("runtime: no gateway listeners enabled")
	}
	return services, listeners, nil
}

func notifyReady(ch chan<- listenerReady) func(string, string) {
	return func(name, addr string) {
		select {
		case ch <- listenerReady{name: name, addr: addr}:
		default:
		}
	}
}

func (r *Runtime) waitForReadiness(readyCh <-chan listenerReady, done <-chan struct{}, expected int, timeout time.Duration) error {
	if expected <= 0 {
		return fmt.Errorf("runtime: no gateway listeners enabled")
	}
	if timeout <= 0 {
		timeout = config.DefaultRuntimeReadinessTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	seen := make(map[string]struct{}, expected)
	for len(seen) < expected {
		select {
		case ready := <-readyCh:
			key := ready.name + "\x00" + ready.addr
			seen[key] = struct{}{}
		case <-done:
			r.mu.RLock()
			err := r.runErr
			lastErr := r.status.LastError
			state := r.status.State
			r.mu.RUnlock()
			if err != nil {
				return err
			}
			if lastErr != "" {
				return fmt.Errorf("app: runtime startup failed: %s", lastErr)
			}
			return fmt.Errorf("app: runtime stopped before readiness (state=%s)", state)
		case <-timer.C:
			return fmt.Errorf("app: runtime readiness timeout after %s", timeout)
		}
	}
	return nil
}

func makeGatewayHealth(listeners []observability.ListenerStatus, state observability.HealthState) []observability.Health {
	out := make([]observability.Health, 0, len(listeners))
	now := time.Now().UTC()
	for _, l := range listeners {
		out = append(out, observability.Health{State: state, Component: "gateway." + l.Name, UpdatedAt: now})
	}
	return out
}

func (r *Runtime) Stop() error {
	r.mu.RLock()
	cancel := r.runCancel
	done := r.runDone
	r.mu.RUnlock()
	if cancel == nil {
		return ErrNotRunning
	}
	cancel()
	if done != nil {
		<-done
	}
	return nil
}

func (r *Runtime) Status() observability.RuntimeStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := r.status
	if !out.StartedAt.IsZero() && (out.State == observability.RuntimeStateReady || out.State == observability.RuntimeStateDegraded) {
		out.Uptime = time.Since(out.StartedAt).Truncate(time.Second).String()
	}
	out.ListenAddrs = append([]observability.ListenerStatus(nil), out.ListenAddrs...)
	out.GatewayHealth = append([]observability.Health(nil), out.GatewayHealth...)
	out.EndpointHealth = append([]observability.Health(nil), out.EndpointHealth...)
	return out
}

func (r *Runtime) RecentEvents() []observability.Event {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.eventBuf == nil {
		return nil
	}
	return r.eventBuf.Snapshot()
}

func (r *Runtime) RunDiagnostic(name string) (observability.DiagnosticResult, error) {
	r.mu.RLock()
	reg := r.diagnostics
	r.mu.RUnlock()
	if reg == nil {
		return observability.DiagnosticResult{}, fmt.Errorf("runtime diagnostics unavailable")
	}
	res, err := reg.Run(context.Background(), name)
	if err != nil {
		return observability.DiagnosticResult{}, err
	}
	r.mu.Lock()
	r.diagnosticsHistory = append(r.diagnosticsHistory, res)
	r.mu.Unlock()
	return res, nil
}

func (r *Runtime) ListDiagnostics() []string {
	r.mu.RLock()
	reg := r.diagnostics
	r.mu.RUnlock()
	if reg == nil {
		return nil
	}
	list := reg.List()
	sort.Strings(list)
	return list
}

func (r *Runtime) ProfileDescriptors() []ProfileDescriptor {
	return DefaultProfileDescriptors()
}

func (r *Runtime) ExportSupportBundle() (string, error) {
	r.mu.RLock()
	status := r.status
	events := []observability.Event(nil)
	if r.eventBuf != nil {
		events = r.eventBuf.Snapshot()
	}
	metrics := observability.MetricSnapshot{}
	if r.metrics != nil {
		metrics = r.metrics.Snapshot()
	}
	diags := append([]observability.DiagnosticResult(nil), r.diagnosticsHistory...)
	cfgMap := map[string]any{}
	if r.cfg != nil {
		data, err := json.Marshal(r.cfg)
		if err == nil {
			_ = json.Unmarshal(data, &cfgMap)
		}
	}
	supportDir := r.opts.SupportDir
	r.mu.RUnlock()
	return observability.WriteSupportBundle(supportDir, observability.BundleInput{
		Status:      status,
		Events:      events,
		Metrics:     metrics,
		Diagnostics: diags,
		Config:      cfgMap,
	})
}

func (r *Runtime) Run(ctx context.Context, path string) error {
	if err := r.Start(path); err != nil {
		return err
	}
	r.mu.RLock()
	done := r.runDone
	r.mu.RUnlock()
	if done == nil {
		return fmt.Errorf("runtime internal error: missing done channel")
	}
	select {
	case <-ctx.Done():
		_ = r.Stop()
		return nil
	case <-done:
		r.mu.RLock()
		err := r.runErr
		r.mu.RUnlock()
		return err
	}
}

func (r *Runtime) registerDiagnosticsLocked() {
	if r.diagnostics == nil {
		return
	}
	_ = r.diagnostics.Register(runtimeCheckConfig{r: r})
	_ = r.diagnostics.Register(runtimeCheckListeners{r: r})
}

type runtimeCheckConfig struct{ r *Runtime }

type runtimeCheckListeners struct{ r *Runtime }

func (d runtimeCheckConfig) Name() string        { return "runtime.check-config" }
func (d runtimeCheckConfig) Description() string { return "validates runtime config is loaded" }
func (d runtimeCheckConfig) Run(context.Context) observability.DiagnosticResult {
	d.r.mu.RLock()
	defer d.r.mu.RUnlock()
	if d.r.cfg == nil {
		return observability.DiagnosticResult{Name: d.Name(), Status: "fail", Message: "config not loaded", ErrorClass: "runtime_not_ready"}
	}
	return observability.DiagnosticResult{Name: d.Name(), Status: "pass", Message: "config loaded"}
}

func (d runtimeCheckListeners) Name() string        { return "runtime.check-listeners" }
func (d runtimeCheckListeners) Description() string { return "checks active gateway listeners" }
func (d runtimeCheckListeners) Run(context.Context) observability.DiagnosticResult {
	d.r.mu.RLock()
	defer d.r.mu.RUnlock()
	if len(d.r.status.ListenAddrs) == 0 {
		return observability.DiagnosticResult{Name: d.Name(), Status: "fail", Message: "no listeners active", ErrorClass: "listener_unavailable"}
	}
	return observability.DiagnosticResult{Name: d.Name(), Status: "pass", Message: "listeners active", Fields: map[string]string{"count": strconv.Itoa(len(d.r.status.ListenAddrs))}}
}

func DefaultProfileDescriptors() []ProfileDescriptor {
	return []ProfileDescriptor{
		{Name: "postchiha", DisplayName: "Postchiha", Description: "Two-layer private envelope profile", Stability: "stable", SupportsHTTPConnect: true, SupportsSOCKS5: true, RequiresRemoteDeploy: true},
		{Name: "reality_server", DisplayName: "Reality Server", Description: "Embedded Xray/Reality profile", Stability: "stable", Shareable: true, SupportsHTTPConnect: true, SupportsSOCKS5: true},
		{Name: "mhr_bridge", DisplayName: "mhr_bridge", Description: "Google front/SNI + GAS/Worker bridge profile", Stability: "beta", SupportsHTTPConnect: true, SupportsSOCKS5: true, RequiresRemoteDeploy: true},
		{Name: "cdn_finalizer", DisplayName: "cdn_finalizer", Description: "Token-auth finalizer stream profile", Stability: "beta", SupportsHTTPConnect: true, SupportsSOCKS5: true, RequiresRemoteDeploy: true},
		{Name: "telebridge", DisplayName: "TeleBridge", Description: "Opaque stream transport subsystem", Stability: "beta", SupportsSOCKS5: true, RequiresRemoteDeploy: true},
	}
}
