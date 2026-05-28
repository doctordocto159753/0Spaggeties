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
	migrated, err := Migrate(data)
	if err != nil {
		return nil, err
	}
	var cfg AppConfig
	dec := yaml.NewDecoder(bytes.NewReader(migrated))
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
	if c.Version == 0 {
		c.Version = DefaultConfigVersion
	}
	c.Base.applyDefaults()
	c.Profiles.National.applyDefaults()
	c.Profiles.Reality.applyDefaults()
	c.Profiles.Postchi.applyDefaults()
	c.Profiles.MHRBridge.applyDefaults()
	c.Profiles.CDNFinalizer.applyDefaults()
	return nil
}

func (b *BaseConfig) applyDefaults() {
	if b.HTTPConnect.Enabled == nil {
		v := DefaultHTTPConnectEnabled
		b.HTTPConnect.Enabled = &v
	}
	if b.SOCKS5.Enabled == nil {
		v := DefaultSOCKS5Enabled || b.SOCKS5Enabled
		b.SOCKS5.Enabled = &v
	}
	if b.HTTPConnect.Host == "" {
		b.HTTPConnect.Host = b.ListenHost
	}
	if b.HTTPConnect.Port == 0 {
		b.HTTPConnect.Port = b.ListenPort
	}
	if b.ListenHost == "" {
		b.ListenHost = DefaultListenHost
	}
	if b.ListenPort == 0 {
		b.ListenPort = DefaultListenPort
	}
	if b.HTTPConnect.Host == "" {
		b.HTTPConnect.Host = b.ListenHost
	}
	if b.HTTPConnect.Port == 0 {
		b.HTTPConnect.Port = b.ListenPort
	}
	if b.SOCKS5Host == "" {
		b.SOCKS5Host = DefaultSOCKS5Host
	}
	if b.SOCKS5Port == 0 {
		b.SOCKS5Port = DefaultSOCKS5Port
	}
	if b.SOCKS5.Host == "" {
		b.SOCKS5.Host = b.SOCKS5Host
	}
	if b.SOCKS5.Port == 0 {
		b.SOCKS5.Port = b.SOCKS5Port
	}
	if b.SOCKS5.HandshakeTimeout == 0 {
		b.SOCKS5.HandshakeTimeout = DefaultSOCKS5HandshakeTO
	}
	b.SOCKS5Enabled = b.SOCKS5.Enabled != nil && *b.SOCKS5.Enabled
	b.SOCKS5Host = b.SOCKS5.Host
	b.SOCKS5Port = b.SOCKS5.Port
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
}

func (m *MHRBridgeProfile) applyDefaults() {
	m.Base.Mode = NormalizeMHRMode(m.Base.Mode)
	m.Base.GAS.ScriptIDs = NormalizeScriptIDs(m.Base.GAS.ScriptID, m.Base.GAS.ScriptIDs)
	m.Base.GAS.FrontDomains = NormalizeFrontDomains(m.Base.GAS.FrontDomain, m.Base.GAS.FrontDomains)
	m.Base.GAS.GoogleIPs = NormalizeGoogleIPs(m.Base.GAS.GoogleIP, m.Base.GAS.GoogleIPs)
	if m.Base.GAS.GASHost == "" {
		m.Base.GAS.GASHost = DefaultMHRGasHost
	}
	if m.Base.GAS.RequestTimeout == 0 {
		m.Base.GAS.RequestTimeout = DefaultMHRRequestTimeout
	}
	if m.Base.GAS.ConnectTimeout == 0 {
		m.Base.GAS.ConnectTimeout = DefaultMHRConnectTimeout
	}
	if m.Base.GAS.VerifySSL == nil {
		v := DefaultMHRVerifySSL
		m.Base.GAS.VerifySSL = &v
	}
	if m.Base.Worker.Wire == "" {
		m.Base.Worker.Wire = DefaultMHRWire
	}
	if m.Advanced.Pool.Strategy == "" {
		m.Advanced.Pool.Strategy = DefaultMHRPoolStrategy
	}
}

func (c *CDNFinalizerProfile) applyDefaults() {
	if c.Advanced.Pool.Strategy == "" {
		c.Advanced.Pool.Strategy = DefaultCDNPoolStrategy
	}
	if c.Advanced.Stream.IdleTimeout == 0 {
		c.Advanced.Stream.IdleTimeout = DefaultCDNIdleTimeout
	}
	if c.Advanced.Stream.MaxSessionDuration == 0 {
		c.Advanced.Stream.MaxSessionDuration = DefaultCDNSessionMaxDur
	}
	if c.Advanced.Auth.TokenTTL == 0 {
		c.Advanced.Auth.TokenTTL = DefaultCDNTokenTTL
	}
	if !c.Advanced.Enabled {
		c.Advanced.Policy.DenyPrivateIP = DefaultPolicyDenyPrivateIP
		c.Advanced.Policy.DenyLoopback = DefaultPolicyDenyLoopback
		c.Advanced.Policy.HideTargetInLogs = DefaultPolicyHideTarget
	}
	for i := range c.Base.Endpoints {
		if c.Base.Endpoints[i].StreamPath == "" {
			c.Base.Endpoints[i].StreamPath = DefaultCDNStreamPath
		}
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

// ActiveProfileName parses the configured profile string into a typed name.
func (c *AppConfig) ActiveProfileName() (ProfileName, error) {
	return ParseProfile(c.ActiveProfile)
}
