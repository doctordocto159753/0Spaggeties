package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"falafel/internal/config"
	"falafel/internal/gateway"
	"falafel/internal/logging"
	"falafel/internal/profile"
	profiledefaults "falafel/internal/profile/defaults"
	"falafel/internal/secrets"
	"falafel/internal/transport"
)

type Controller interface {
	LoadConfig(path string) (*config.AppConfig, error)
	ValidateConfig(cfg *config.AppConfig) error
	Start(path string) error
	Stop() error
	Status() RuntimeStatus
	Events() <-chan Event
}

type App struct {
	mu          sync.RWMutex
	cfgPath     string
	cfg         *config.AppConfig
	logger      *logging.Logger
	profile     profile.Runtime
	manager     *gateway.Manager
	cancel      context.CancelFunc
	done        chan struct{}
	events      chan Event
	status      RuntimeStatus
	startStopMu sync.Mutex
}

func New() *App {
	return &App{
		events: make(chan Event, 256),
		status: RuntimeStatus{State: RuntimeStopped},
	}
}

func (a *App) LoadConfig(path string) (*config.AppConfig, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConfigInvalid, err)
	}
	return cfg, nil
}

func (a *App) ValidateConfig(cfg *config.AppConfig) error {
	if cfg == nil {
		return fmt.Errorf("%w: nil config", ErrConfigInvalid)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrConfigInvalid, err)
	}
	return nil
}

func (a *App) Start(path string) error {
	a.startStopMu.Lock()
	defer a.startStopMu.Unlock()

	if a.Status().State != RuntimeStopped {
		return fmt.Errorf("%w: start requires stopped state", ErrRuntimeState)
	}
	a.setState(RuntimeStarting, "")

	cfg, err := a.LoadConfig(path)
	if err != nil {
		a.setState(RuntimeFailed, err.Error())
		return err
	}
	profileName, err := cfg.ActiveProfileName()
	if err != nil {
		err = fmt.Errorf("%w: %v", ErrConfigInvalid, err)
		a.setState(RuntimeFailed, err.Error())
		return err
	}
	logger := logging.New("falafel", logging.ParseLevel(cfg.Base.LogLevel), cfg.Base.LogFormat == "json", nil)
	logger.Info("starting falafel", map[string]any{"profile": string(profileName)})
	a.emit("info", "runtime", "profile selected", map[string]string{"profile": string(profileName)})

	reg, err := profiledefaults.NewRegistry()
	if err != nil {
		a.setState(RuntimeFailed, err.Error())
		return err
	}
	rootCtx, cancel := context.WithCancel(context.Background())
	rt, err := reg.Build(rootCtx, profileName, profile.BuildDeps{
		Config: cfg,
		Logger: logger,
	})
	if err != nil {
		cancel()
		err = fmt.Errorf("%w: %v", ErrProfileBuild, err)
		a.setState(RuntimeFailed, err.Error())
		return err
	}
	a.emit("info", "profile", "profile built", map[string]string{"profile": string(profileName)})
	if err := rt.Start(rootCtx); err != nil {
		cancel()
		err = fmt.Errorf("%w: %v", ErrProfileStart, err)
		a.setState(RuntimeFailed, err.Error())
		return err
	}
	a.emit("info", "profile", "profile started", map[string]string{"profile": string(profileName)})

	services := make([]gateway.Service, 0, 2)
	listenAddrs := make([]string, 0, 2)
	pool := transport.NewBufferPool(streamBufferKiB(cfg, profileName) * 1024)

	if cfg.Base.HTTPConnect.Enabled != nil && *cfg.Base.HTTPConnect.Enabled {
		connectAddr := fmt.Sprintf("%s:%d", cfg.Base.HTTPConnect.Host, cfg.Base.HTTPConnect.Port)
		connect, err := gateway.NewConnectService(gateway.Options{
			Addr:           connectAddr,
			Dialer:         rt.Dialer(),
			Logger:         logger.WithFields(map[string]any{"component": "gateway", "gateway": "http_connect"}),
			MaxConnections: cfg.Base.MaxConnections,
			IdleTimeout:    cfg.Base.ConnectionIdle,
			ShutdownGrace:  cfg.Base.ShutdownGrace,
			BufferPool:     pool,
		})
		if err != nil {
			cancel()
			_ = rt.Stop(context.Background())
			err = fmt.Errorf("%w: %v", ErrGatewayStart, err)
			a.setState(RuntimeFailed, err.Error())
			return err
		}
		services = append(services, connect)
		listenAddrs = append(listenAddrs, connectAddr)
		a.emit("info", "gateway", "gateway listening", map[string]string{"name": connect.Name(), "addr": connect.Addr()})
	}

	if cfg.Base.SOCKS5.Enabled != nil && *cfg.Base.SOCKS5.Enabled {
		authMode := gateway.SOCKS5AuthNone
		username := ""
		password := ""
		if cfg.Base.SOCKS5.AuthEnabled {
			u, err := secrets.LoadRequiredEnv(cfg.Base.SOCKS5.UsernameEnv)
			if err != nil {
				cancel()
				_ = rt.Stop(context.Background())
				return fmt.Errorf("%w: %v", ErrGatewayStart, err)
			}
			p, err := secrets.LoadRequiredEnv(cfg.Base.SOCKS5.PasswordEnv)
			if err != nil {
				cancel()
				_ = rt.Stop(context.Background())
				return fmt.Errorf("%w: %v", ErrGatewayStart, err)
			}
			authMode = gateway.SOCKS5AuthPassword
			username = u.Reveal()
			password = p.Reveal()
		}
		socksAddr := fmt.Sprintf("%s:%d", cfg.Base.SOCKS5.Host, cfg.Base.SOCKS5.Port)
		socks, err := gateway.NewSOCKS5Service(gateway.SOCKS5Options{
			Addr:                 socksAddr,
			Dialer:               rt.Dialer(),
			Logger:               logger.WithFields(map[string]any{"component": "gateway", "gateway": "socks5"}),
			MaxConnections:       cfg.Base.MaxConnections,
			IdleTimeout:          cfg.Base.ConnectionIdle,
			ShutdownGrace:        cfg.Base.ShutdownGrace,
			HandshakeTimeout:     cfg.Base.SOCKS5.HandshakeTimeout,
			DialEstablishTimeout: 0,
			BufferPool:           pool,
			AuthMode:             authMode,
			Username:             username,
			Password:             password,
		})
		if err != nil {
			cancel()
			_ = rt.Stop(context.Background())
			err = fmt.Errorf("%w: %v", ErrGatewayStart, err)
			a.setState(RuntimeFailed, err.Error())
			return err
		}
		services = append(services, socks)
		listenAddrs = append(listenAddrs, socksAddr)
		a.emit("info", "gateway", "gateway listening", map[string]string{"name": socks.Name(), "addr": socks.Addr()})
	}

	mgr := gateway.NewManager(services...)

	a.mu.Lock()
	a.cfgPath = path
	a.cfg = cfg
	a.logger = logger
	a.profile = rt
	a.manager = mgr
	a.cancel = cancel
	a.done = make(chan struct{})
	a.status = RuntimeStatus{
		State:         RuntimeRunning,
		ActiveProfile: string(profileName),
		ListenAddrs:   listenAddrs,
		StartedAt:     time.Now().UTC(),
		ProfileHealth: rt.Health(rootCtx),
	}
	a.mu.Unlock()

	go a.run(rootCtx)
	return nil
}

func (a *App) run(ctx context.Context) {
	err := a.manager.Serve(ctx)
	if err != nil && !errors.Is(err, context.Canceled) {
		a.mu.RLock()
		logger := a.logger
		a.mu.RUnlock()
		if logger != nil {
			logger.Error("gateway serve error", map[string]any{"error": err.Error()})
		}
		a.emit("error", "runtime", "gateway failure", map[string]string{"error": err.Error()})
		a.setState(RuntimeFailed, err.Error())
	}
	a.mu.RLock()
	cancel := a.cancel
	prof := a.profile
	done := a.done
	a.mu.RUnlock()
	if prof != nil {
		_ = prof.Stop(context.Background())
		a.emit("info", "profile", "profile stopped", map[string]string{"profile": prof.Name()})
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		close(done)
	}
}

func (a *App) Stop() error {
	a.startStopMu.Lock()
	defer a.startStopMu.Unlock()

	if a.Status().State == RuntimeStopped {
		return nil
	}
	a.setState(RuntimeStopping, "")
	a.mu.RLock()
	cancel := a.cancel
	done := a.done
	logger := a.logger
	a.mu.RUnlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	if logger != nil {
		logger.Info("shutdown complete", nil)
	}
	a.emit("info", "runtime", "shutdown complete", nil)
	a.mu.Lock()
	a.status = RuntimeStatus{State: RuntimeStopped}
	a.cfg = nil
	a.profile = nil
	a.manager = nil
	a.cancel = nil
	a.done = nil
	a.mu.Unlock()
	return nil
}

func (a *App) Status() RuntimeStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	st := a.status
	st.ListenAddrs = append([]string(nil), st.ListenAddrs...)
	return st
}

func (a *App) Events() <-chan Event { return a.events }

func (a *App) setState(state RuntimeState, lastErr string) {
	a.mu.Lock()
	a.status.State = state
	a.status.LastError = lastErr
	a.mu.Unlock()
}

func (a *App) emit(level, component, message string, fields map[string]string) {
	evt := Event{
		Time:      time.Now().UTC(),
		Level:     level,
		Component: component,
		Message:   message,
		Fields:    fields,
	}
	select {
	case a.events <- evt:
	default:
		if level == "error" {
			select {
			case <-a.events:
			default:
			}
			select {
			case a.events <- evt:
			default:
			}
		}
	}
}

func streamBufferKiB(cfg *config.AppConfig, profileName config.ProfileName) int {
	switch profileName {
	case config.ProfileNational:
		return cfg.Profiles.National.Advanced.Transport.StreamCopyBufferKiB
	case config.ProfileReality:
		return cfg.Profiles.Reality.Advanced.Stream.CopyBufferKiB
	case config.ProfilePostchi:
		return cfg.Profiles.Postchi.Advanced.Stream.CopyBufferKiB
	}
	return config.DefaultStreamCopyBufferKiB
}
