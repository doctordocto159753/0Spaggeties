package config

import (
	"bytes"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Load parses, normalises and validates a configuration file.
//
// The loader uses strict YAML decoding so unknown fields fail loudly — this
// is the only way the base/advanced split can be trusted. Defaults are
// applied after decoding and validation runs last so it can rely on a
// fully-populated structure.
func Load(path string) (*AppConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	return Parse(data)
}

// Parse decodes raw YAML bytes. Exposed for tests and the share-reality
// CLI which embeds small configuration fragments.
func Parse(data []byte) (*AppConfig, error) {
	var cfg AppConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if err := cfg.ApplyDefaults(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ApplyDefaults populates unset fields with values from defaults.go.
//
// This is the only place where defaults are introduced. Consumers should
// never sprinkle `if x == 0 { x = N }` constructs across the codebase.
func (c *AppConfig) ApplyDefaults() error {
	c.ECH.ApplyDefaults()
	c.PrivacyCore.ApplyDefaults()
	c.Fingerprint.ApplyDefaults()
	if c.ECH.Enabled && !c.Fingerprint.ECH.Enabled {
		c.Fingerprint.ECH = c.ECH
		c.Fingerprint.ECH.ApplyDefaults()
	}
	c.Replay.ApplyDefaults()
	c.EndpointRotation.ApplyDefaults()
	c.ActiveProbeDefense.ApplyDefaults()
	c.DNS.ApplyDefaults()
	c.NetworkPolicy = c.NetworkPolicy.ApplyDefaults()
	c.Runtime.applyDefaults()
	c.Base.applyDefaults()
	c.Profiles.National.applyDefaults()
	c.Profiles.Reality.applyDefaults()
	c.Profiles.Postchi.applyDefaults()
	c.Profiles.MHRBridge.applyDefaults()
	c.Profiles.CDNFinalizer.applyDefaults()
	return nil
}

func (r *RuntimeConfig) applyDefaults() {
	if r.ReadinessTimeout == 0 {
		r.ReadinessTimeout = DefaultRuntimeReadinessTimeout
	}
	if r.StartupGrace == 0 {
		r.StartupGrace = DefaultRuntimeStartupGrace
	}
}

func (b *BaseConfig) applyDefaults() {
	if b.ListenHost == "" {
		b.ListenHost = DefaultListenHost
	}
	if b.ListenPort == 0 {
		b.ListenPort = DefaultListenPort
	}
	if b.LogLevel == "" {
		b.LogLevel = DefaultLogLevel
	}
	if b.LogFormat == "" {
		b.LogFormat = DefaultLogFormat
	}
	if b.MaxConnections == 0 {
		b.MaxConnections = DefaultMaxConnections
	}
	if b.ShutdownGrace == 0 {
		b.ShutdownGrace = DefaultShutdownGrace
	}
	if b.ConnectionIdle == 0 {
		b.ConnectionIdle = DefaultConnectionIdle
	}
	if b.HTTPConnect.Host == "" {
		b.HTTPConnect.Host = b.ListenHost
	}
	if b.HTTPConnect.Port == 0 {
		b.HTTPConnect.Port = b.ListenPort
	}
	if b.SOCKS5.Host == "" {
		b.SOCKS5.Host = b.ListenHost
	}
	if b.SOCKS5.Port == 0 {
		b.SOCKS5.Port = DefaultSOCKS5Port
	}
	if b.SOCKS5.AuthMode == "" {
		b.SOCKS5.AuthMode = "none"
	}
}

func (n *NationalProfile) applyDefaults() {
	adv := &n.Advanced
	if adv.LoadBalancing.Strategy == "" {
		adv.LoadBalancing.Strategy = DefaultNationalStrategy
	}
	hc := &adv.LoadBalancing.HealthCheck
	if hc.Interval == 0 {
		hc.Interval = DefaultNationalHealthInterval
	}
	if hc.Timeout == 0 {
		hc.Timeout = DefaultNationalHealthTimeout
	}
	if hc.FailureThreshold == 0 {
		hc.FailureThreshold = DefaultNationalFailureThreshold
	}
	if hc.RecoveryThreshold == 0 {
		hc.RecoveryThreshold = DefaultNationalRecoveryThreshold
	}
	r := &adv.LoadBalancing.Retry
	if r.MaxAttempts == 0 {
		r.MaxAttempts = DefaultNationalRetryMaxAttempts
	}
	if r.PerAttemptTimeout == 0 {
		r.PerAttemptTimeout = DefaultNationalRetryPerAttemptTO
	}
	t := &adv.Transport
	if t.IdleTimeout == 0 {
		t.IdleTimeout = DefaultNationalIdleTransport
	}
	if t.ResponseHeaderTimeout == 0 {
		t.ResponseHeaderTimeout = DefaultNationalRespHeaderTimeout
	}
	if t.StreamCopyBufferKiB == 0 {
		t.StreamCopyBufferKiB = DefaultStreamCopyBufferKiB
	}
	if !adv.Enabled {
		t.ForceHTTP2 = DefaultNationalForceHTTP2
		t.DisableCompression = DefaultNationalDisableCompression
	}
}

func (r *RealityProfile) applyDefaults() {
	if r.Base.Flow == "" {
		r.Base.Flow = DefaultRealityFlow
	}
	x := &r.Advanced.Xray
	if x.Fingerprint == "" {
		x.Fingerprint = DefaultRealityFingerprint
	}
	if x.Network == "" {
		x.Network = DefaultRealityNetwork
	}
	if x.Security == "" {
		x.Security = DefaultRealitySecurity
	}
	if x.Encryption == "" {
		x.Encryption = DefaultRealityEncryption
	}
	if r.Advanced.Stream.CopyBufferKiB == 0 {
		r.Advanced.Stream.CopyBufferKiB = DefaultStreamCopyBufferKiB
	}
}

func (p *PostchiProfile) applyDefaults() {
	if p.Base.FinalizerRequired == nil {
		def := DefaultPostchiFinalizerNeeded
		p.Base.FinalizerRequired = &def
	}
	env := &p.Advanced.Envelope
	if env.OuterTTL == 0 {
		env.OuterTTL = DefaultPostchiOuterTTL
	}
	if env.InnerTTL == 0 {
		env.InnerTTL = DefaultPostchiInnerTTL
	}
	if env.ReplayCacheSize == 0 {
		env.ReplayCacheSize = DefaultPostchiReplayCacheSize
	}
	if env.AllowedClockSkew == 0 {
		env.AllowedClockSkew = DefaultPostchiAllowedClockSkew
	}
	if p.Advanced.Stream.CopyBufferKiB == 0 {
		p.Advanced.Stream.CopyBufferKiB = DefaultStreamCopyBufferKiB
	}
	if p.Advanced.Stream.IdleTimeout == 0 {
		p.Advanced.Stream.IdleTimeout = DefaultConnectionIdle
	}
	if p.Advanced.PostchiBalancing.Strategy == "" {
		p.Advanced.PostchiBalancing.Strategy = DefaultNationalStrategy
	}
	if p.Advanced.EdgeBalancing.Strategy == "" {
		p.Advanced.EdgeBalancing.Strategy = DefaultNationalStrategy
	}
	hc := &p.Advanced.HealthCheck
	if hc.Interval == 0 {
		hc.Interval = DefaultNationalHealthInterval
	}
	if hc.Timeout == 0 {
		hc.Timeout = DefaultNationalHealthTimeout
	}
	if hc.FailureThreshold == 0 {
		hc.FailureThreshold = DefaultNationalFailureThreshold
	}
	if hc.RecoveryThreshold == 0 {
		hc.RecoveryThreshold = DefaultNationalRecoveryThreshold
	}
	r := &p.Advanced.Retry
	if r.MaxAttempts == 0 {
		r.MaxAttempts = DefaultNationalRetryMaxAttempts
	}
	if r.PerAttemptTimeout == 0 {
		r.PerAttemptTimeout = DefaultNationalRetryPerAttemptTO
	}
}

func (m *MHRBridgeProfile) applyDefaults() {
	if m.Base.FrontDomain == "" {
		m.Base.FrontDomain = DefaultMHRFrontDomain
	}
	if m.Base.GASHost == "" {
		m.Base.GASHost = DefaultMHRGASHost
	}
	adv := &m.Advanced
	if adv.RequestTimeout == 0 {
		adv.RequestTimeout = DefaultMHRRequestTimeout
	}
	if adv.ConnectTimeout == 0 {
		adv.ConnectTimeout = DefaultMHRConnectTimeout
	}
	if adv.WorkerStrategy == "" {
		adv.WorkerStrategy = DefaultMHRWorkerStrategy
	}
	if adv.ScriptCooldown429 == 0 {
		adv.ScriptCooldown429 = DefaultMHRScriptCooldown429
	}
	if adv.ScriptCooldownTimeout == 0 {
		adv.ScriptCooldownTimeout = DefaultMHRScriptCooldownTimeout
	}
	if adv.Transport.StreamCopyBufferKiB == 0 {
		adv.Transport.StreamCopyBufferKiB = DefaultStreamCopyBufferKiB
	}
	if m.LegacyGASJSON.MaxRequestBodyBytes == 0 {
		m.LegacyGASJSON.MaxRequestBodyBytes = DefaultMHRLegacyMaxRequestBody
	}
	if m.LegacyGASJSON.MaxResponseBodyBytes == 0 {
		m.LegacyGASJSON.MaxResponseBodyBytes = DefaultMHRLegacyMaxResponseBody
	}
	if len(m.LegacyGASJSON.AllowedSchemes) == 0 {
		m.LegacyGASJSON.AllowedSchemes = []string{"http", "https"}
	}
	if m.LegacyGASJSON.Timeout == 0 {
		m.LegacyGASJSON.Timeout = DefaultMHRRequestTimeout
	}
	if m.RawTCPBootstrap.DelegateTo == "" {
		m.RawTCPBootstrap.DelegateTo = "telebridge"
	}
	if m.RawTCPBootstrap.TicketTTL == 0 {
		m.RawTCPBootstrap.TicketTTL = DefaultMHRRawTCPTicketTTL
	}
}

func (c *CDNFinalizerProfile) applyDefaults() {
	adv := &c.Advanced
	if adv.Pool.Strategy == "" {
		adv.Pool.Strategy = DefaultCDNFinalizerStrategy
	}
	if adv.Pool.Cooldown == 0 {
		adv.Pool.Cooldown = DefaultCDNFinalizerCooldown
	}
	if adv.Stream.Carrier == "" {
		adv.Stream.Carrier = DefaultCDNFinalizerCarrier
	}
	if adv.Stream.IdleTimeout == 0 {
		adv.Stream.IdleTimeout = DefaultCDNFinalizerIdleTimeout
	}
	if adv.Stream.MaxSessionDuration == 0 {
		adv.Stream.MaxSessionDuration = DefaultCDNFinalizerMaxSessionDuration
	}
	if adv.Stream.CopyBufferKiB == 0 {
		adv.Stream.CopyBufferKiB = DefaultStreamCopyBufferKiB
	}
	if adv.Auth.TokenTTL == 0 {
		adv.Auth.TokenTTL = DefaultCDNFinalizerTokenTTL
	}
	if adv.Replay.Window == 0 {
		adv.Replay.Window = DefaultCDNFinalizerReplayWindow
	}
	if adv.Replay.MaxEntries == 0 {
		adv.Replay.MaxEntries = DefaultCDNFinalizerReplayMaxEntries
	}
	if len(adv.Policy.AllowedPorts) == 0 {
		adv.Policy.AllowedPorts = []int{80, 443}
	}
	if !adv.Enabled {
		adv.Policy.DenyPrivateIP = true
		adv.Policy.DenyLoopback = true
		adv.Policy.DenyLinkLocal = true
	}
}

// ActiveProfileName parses the configured profile string into a typed name.
func (c *AppConfig) ActiveProfileName() (ProfileName, error) {
	return ParseProfile(c.ActiveProfile)
}
