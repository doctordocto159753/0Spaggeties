package config

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Validate performs the full structural validation pass.
//
// The order of operations matters: base first, then profile selection, then
// per-profile rules. Network components must not be constructed before this
// call returns successfully.
func (c *AppConfig) Validate() error {
	if c.Version != DefaultConfigVersion {
		return fmt.Errorf("config.version=%d is unsupported (supported: %d)", c.Version, DefaultConfigVersion)
	}
	profile, err := c.ActiveProfileName()
	if err != nil {
		return err
	}
	if err := c.Base.validate(); err != nil {
		return err
	}
	switch profile {
	case ProfileNational:
		return c.Profiles.National.validate()
	case ProfileReality:
		return c.Profiles.Reality.validate()
	case ProfilePostchi:
		return c.Profiles.Postchi.validate()
	case ProfileMHRBridge:
		return c.Profiles.MHRBridge.validate()
	case ProfileCDNFinalizer:
		return c.Profiles.CDNFinalizer.validate()
	}
	return fmt.Errorf("internal: unhandled profile %q", profile)
}

// ----------------------------------------------------------------------------
// base
// ----------------------------------------------------------------------------

func (b *BaseConfig) validate() error {
	httpEnabled := b.HTTPConnect.Enabled == nil || *b.HTTPConnect.Enabled
	socksEnabled := b.SOCKS5Enabled || (b.SOCKS5.Enabled != nil && *b.SOCKS5.Enabled)
	if !httpEnabled && !socksEnabled {
		return fmt.Errorf("at least one listener must be enabled (base.http_connect.enabled or base.socks5.enabled)")
	}

	listen := strings.TrimSpace(b.HTTPConnect.Host)
	if listen == "" {
		listen = strings.TrimSpace(b.ListenHost)
	}
	if listen == "" {
		return fmt.Errorf("base.listen_host is required")
	}
	if !b.PublicBindAllowed && isPublicBind(listen) {
		return fmt.Errorf(
			"base.listen_host=%q is a public bind; set public_bind_allowed: true to opt in (this exposes the laptop to the network)",
			listen,
		)
	}
	httpPort := b.HTTPConnect.Port
	if httpPort == 0 {
		httpPort = b.ListenPort
	}
	if err := validatePort("base.listen_port", httpPort); err != nil {
		return err
	}
	if socksEnabled {
		socksHost := strings.TrimSpace(b.SOCKS5.Host)
		if socksHost == "" {
			socksHost = strings.TrimSpace(b.SOCKS5Host)
		}
		if socksHost == "" {
			return fmt.Errorf("base.socks5_host is required when base.socks5_enabled=true")
		}
		if !b.PublicBindAllowed && isPublicBind(socksHost) {
			return fmt.Errorf(
				"base.socks5_host=%q is a public bind; set public_bind_allowed: true to opt in",
				socksHost,
			)
		}
		socksPort := b.SOCKS5.Port
		if socksPort == 0 {
			socksPort = b.SOCKS5Port
		}
		if err := validatePort("base.socks5_port", socksPort); err != nil {
			return err
		}
		if b.SOCKS5.AuthEnabled {
			if strings.TrimSpace(b.SOCKS5.UsernameEnv) == "" || strings.TrimSpace(b.SOCKS5.PasswordEnv) == "" {
				return fmt.Errorf("base.socks5.username_env and password_env are required when base.socks5.auth_enabled=true")
			}
			if looksLikeRawSecret(b.SOCKS5.UsernameEnv) || looksLikeRawSecret(b.SOCKS5.PasswordEnv) {
				return fmt.Errorf("base.socks5 auth values must be environment variable names, not raw secrets")
			}
		}
		if b.SOCKS5.HandshakeTimeout <= 0 {
			return fmt.Errorf("base.socks5.handshake_timeout must be > 0")
		}
	}
	if httpEnabled && socksEnabled {
		httpAddr := fmt.Sprintf("%s:%d", strings.TrimSpace(b.HTTPConnect.Host), b.HTTPConnect.Port)
		socksAddr := fmt.Sprintf("%s:%d", strings.TrimSpace(b.SOCKS5.Host), b.SOCKS5.Port)
		if httpAddr == socksAddr {
			return fmt.Errorf("base.http_connect and base.socks5 cannot bind the same address %q", httpAddr)
		}
	}
	if b.MaxConnections <= 0 {
		return fmt.Errorf("base.max_connections must be > 0")
	}
	if b.ShutdownGrace <= 0 {
		return fmt.Errorf("base.shutdown_grace must be > 0")
	}
	if b.ConnectionIdle <= 0 {
		return fmt.Errorf("base.connection_idle_timeout must be > 0")
	}
	switch strings.ToLower(b.LogLevel) {
	case "debug", "info", "warn", "warning", "error":
	default:
		return fmt.Errorf("base.log_level %q is unsupported", b.LogLevel)
	}
	switch b.LogFormat {
	case "text", "json":
	default:
		return fmt.Errorf("base.log_format %q is unsupported (expected text or json)", b.LogFormat)
	}
	return nil
}

func isPublicBind(host string) bool {
	switch strings.TrimSpace(host) {
	case "0.0.0.0", "::", "[::]":
		return true
	}
	return false
}

// ----------------------------------------------------------------------------
// national_server
// ----------------------------------------------------------------------------

func (n *NationalProfile) validate() error {
	if strings.TrimSpace(n.Base.SecretEnv) == "" {
		return fmt.Errorf("national_server.base.secret_env is required (env var name only)")
	}
	if looksLikeRawSecret(n.Base.SecretEnv) {
		return fmt.Errorf("national_server.base.secret_env must be an environment variable name, not a raw secret")
	}
	if len(n.Base.Workers) == 0 {
		return fmt.Errorf("national_server.base.workers is required and must contain at least one worker")
	}
	// allow_insecure_worker_urls is an advanced-only opt-in. We treat it as
	// off unless the advanced layer is also enabled.
	allowInsecure := n.Advanced.Enabled && n.Advanced.AllowInsecure
	allowTLSSkip := allowInsecure
	seen := make(map[string]struct{}, len(n.Base.Workers))
	enabled := 0
	for i := range n.Base.Workers {
		w := &n.Base.Workers[i]
		if strings.TrimSpace(w.Name) == "" {
			return fmt.Errorf("national_server worker[%d].name is required", i)
		}
		if _, dup := seen[w.Name]; dup {
			return fmt.Errorf("national_server worker name %q is duplicated", w.Name)
		}
		seen[w.Name] = struct{}{}
		if strings.TrimSpace(w.EdgeURL) == "" && strings.TrimSpace(w.DialAddr) == "" {
			return fmt.Errorf("national_server worker %q: dial_addr or edge_url is required", w.Name)
		}
		if strings.TrimSpace(w.EdgeURL) != "" {
			if err := validateWorkerURL("national_server.workers", w.Name, w.EdgeURL, allowInsecure); err != nil {
				return err
			}
		}
		if w.HealthURL != "" {
			if err := validateWorkerURL("national_server.workers.health_url", w.Name, w.HealthURL, allowInsecure); err != nil {
				return err
			}
		}
		if w.Weight < 0 {
			return fmt.Errorf("national_server worker %q has negative weight", w.Name)
		}
		ep, err := NormalizeNationalWorkerEndpoint(w, allowInsecure, allowTLSSkip)
		if err != nil {
			return fmt.Errorf("national_server worker %q: %w", w.Name, err)
		}
		w.ResolvedEndpoint = ep
		if WorkerEffectiveEnabled(w.Enabled) {
			enabled++
		}
	}
	if enabled == 0 {
		return fmt.Errorf("national_server: at least one enabled worker is required")
	}
	if !n.Advanced.Enabled {
		return nil
	}
	return validateNationalAdvanced(&n.Advanced)
}

func validateNationalAdvanced(adv *NationalAdvanced) error {
	if !contains(SupportedStrategies(), adv.LoadBalancing.Strategy) {
		return fmt.Errorf("national_server.advanced.load_balancing.strategy %q is unsupported (expected one of %s)",
			adv.LoadBalancing.Strategy, strings.Join(SupportedStrategies(), ", "))
	}
	hc := adv.LoadBalancing.HealthCheck
	if hc.Enabled {
		if hc.Interval <= 0 {
			return fmt.Errorf("national_server.advanced.health_check.interval must be > 0")
		}
		if hc.Timeout <= 0 {
			return fmt.Errorf("national_server.advanced.health_check.timeout must be > 0")
		}
		if hc.FailureThreshold <= 0 {
			return fmt.Errorf("national_server.advanced.health_check.failure_threshold must be > 0")
		}
		if hc.RecoveryThreshold <= 0 {
			return fmt.Errorf("national_server.advanced.health_check.recovery_threshold must be > 0")
		}
	}
	r := adv.LoadBalancing.Retry
	if r.MaxAttempts < 0 {
		return fmt.Errorf("national_server.advanced.retry.max_attempts must be >= 0")
	}
	if r.MaxAttempts > 0 && r.PerAttemptTimeout <= 0 {
		return fmt.Errorf("national_server.advanced.retry.per_attempt_timeout must be > 0 when retries are enabled")
	}
	if adv.Transport.StreamCopyBufferKiB <= 0 {
		return fmt.Errorf("national_server.advanced.transport.stream_copy_buffer_kb must be > 0")
	}
	return nil
}

// ----------------------------------------------------------------------------
// reality_server
// ----------------------------------------------------------------------------

// RealityForbiddenFields is the closed list of legacy keys that must never
// appear in a reality_server profile. They mirror the historical scanner /
// tester / endpoint-discovery surface and are recorded here so that
// regressions are blocked statically. Strict YAML decoding rejects unknown
// keys, so this list serves as the authoritative documentation and as a
// hook for higher-level lints/tests to enforce the rule against legacy
// configs.
var RealityForbiddenFields = []string{
	"tester",
	"scanner",
	"cidrs",
	"best_ip",
	"backup_ip",
	"endpoints_discovery",
}

func (r *RealityProfile) validate() error {
	if strings.TrimSpace(r.Base.Server) == "" {
		return fmt.Errorf("reality_server.base.server is required")
	}
	if err := validatePort("reality_server.base.port", r.Base.Port); err != nil {
		return err
	}
	if strings.TrimSpace(r.Base.SNI) == "" {
		return fmt.Errorf("reality_server.base.sni is required")
	}
	for _, field := range []struct {
		name, value string
	}{
		{"uuid_env", r.Base.UUIDEnv},
		{"public_key_env", r.Base.PublicKeyEnv},
		{"short_id_env", r.Base.ShortIDEnv},
	} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("reality_server.base.%s is required (env var name)", field.name)
		}
		if looksLikeRawSecret(field.value) {
			return fmt.Errorf(
				"reality_server.base.%s must be an environment variable name (uppercase letters, digits and underscores), not a raw secret",
				field.name,
			)
		}
	}
	if r.Base.Flow != "" && r.Base.Flow != "xtls-rprx-vision" && r.Base.Flow != "none" {
		return fmt.Errorf("reality_server.base.flow %q is unsupported", r.Base.Flow)
	}
	if !r.Advanced.Enabled {
		return nil
	}
	if r.Advanced.Stream.CopyBufferKiB <= 0 {
		return fmt.Errorf("reality_server.advanced.stream.copy_buffer_kb must be > 0")
	}
	if r.Advanced.XrayBalancer.Enabled {
		if len(r.Advanced.XrayBalancer.Endpoints) == 0 {
			return fmt.Errorf("reality_server.advanced.xray_balancer.endpoints must be non-empty when balancer is enabled")
		}
		names := make(map[string]struct{}, len(r.Advanced.XrayBalancer.Endpoints))
		for i, ep := range r.Advanced.XrayBalancer.Endpoints {
			if strings.TrimSpace(ep.Name) == "" {
				return fmt.Errorf("reality_server.advanced.xray_balancer.endpoints[%d].name is required", i)
			}
			if _, dup := names[ep.Name]; dup {
				return fmt.Errorf("reality_server.advanced.xray_balancer.endpoints[%d].name %q is duplicated", i, ep.Name)
			}
			names[ep.Name] = struct{}{}
			if strings.TrimSpace(ep.Server) == "" {
				return fmt.Errorf("reality_server.advanced.xray_balancer.endpoints[%d].server is required", i)
			}
			if err := validatePort("reality_server.advanced.xray_balancer.endpoints", ep.Port); err != nil {
				return err
			}
		}
	}
	return nil
}

// ----------------------------------------------------------------------------
// postchiha
// ----------------------------------------------------------------------------

func (p *PostchiProfile) validate() error {
	if strings.TrimSpace(p.Base.PostchiSecretEnv) == "" {
		return fmt.Errorf("postchiha.base.postchi_secret_env is required (env var name only)")
	}
	if looksLikeRawSecret(p.Base.PostchiSecretEnv) {
		return fmt.Errorf("postchiha.base.postchi_secret_env must be an env var name, not a raw secret")
	}
	if len(p.Base.PostchiWorkers) == 0 {
		return fmt.Errorf("postchiha.base.postchi_workers is required and must be non-empty")
	}
	allowInsecure := p.Advanced.Enabled && p.Advanced.AllowInsecure
	allowTLSSkip := allowInsecure
	if err := validatePostchiPool(p.Base.PostchiWorkers, allowInsecure, allowTLSSkip); err != nil {
		return err
	}
	if len(p.Base.EdgeWorkers) == 0 {
		return fmt.Errorf("postchiha.base.edge_workers is required and must be non-empty")
	}
	if err := validateEdgePool(p.Base.EdgeWorkers, allowInsecure, allowTLSSkip); err != nil {
		return err
	}
	if err := validateOpaqueEdgeRouteID(p.Base.EdgeRouteID); err != nil {
		return fmt.Errorf("%w: postchiha.base.edge_route_id must be an opaque route label: %v", ErrInvalidConfig, err)
	}
	required := DefaultPostchiFinalizerNeeded
	if p.Base.FinalizerRequired != nil {
		required = *p.Base.FinalizerRequired
	}
	innerEnv := p.Base.EffectiveFinalizerSecretEnv()
	if required {
		if innerEnv == "" {
			return fmt.Errorf("%w: postchiha.base.finalizer_secret_env is required when finalizer_required=true", ErrInvalidConfig)
		}
		if looksLikeRawSecret(innerEnv) {
			return fmt.Errorf("%w: postchiha.base.finalizer_secret_env must be an env var name, not a raw secret", ErrInvalidConfig)
		}
	} else if !(p.Advanced.Enabled && p.Advanced.DirectEdge.Enabled) {
		return fmt.Errorf("%w: postchiha finalizer_required=false requires postchiha.advanced.enabled and direct_edge.enabled", ErrInvalidConfig)
	}
	if p.Base.HasDeprecatedFinalizerLocator() {
		return fmt.Errorf("%w: remove postchiha.base.finalizer server/port from laptop config", ErrPostchiClientFinalizerLocatorForbidden)
	}
	if p.Advanced.AllowLegacyClientFinalizerLocator {
		return fmt.Errorf("%w: postchiha.advanced.allow_legacy_client_finalizer_locator is removed; finalizer locator is edge-only", ErrInvalidConfig)
	}
	if p.Advanced.DirectEdge.Enabled {
		if !p.Advanced.Enabled {
			return fmt.Errorf("postchiha.advanced.direct_edge.enabled requires postchiha.advanced.enabled: true")
		}
		if !p.Advanced.DirectEdge.WorkerDestinationPolicyAcknowledged {
			return fmt.Errorf("postchiha.advanced.direct_edge.worker_destination_policy_acknowledged must be true when direct_edge is enabled")
		}
	}
	if !p.Advanced.Enabled {
		return nil
	}
	return validatePostchiAdvanced(&p.Advanced)
}

var opaqueEdgeRoutePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,63}$`)

func validateOpaqueEdgeRouteID(route string) error {
	r := strings.TrimSpace(route)
	if r == "" {
		return fmt.Errorf("required")
	}
	if !opaqueEdgeRoutePattern.MatchString(r) {
		return fmt.Errorf("must match %s", opaqueEdgeRoutePattern.String())
	}
	if strings.ContainsAny(r, ".:/\\") {
		return fmt.Errorf("must not contain hostname, URL, IP, or port punctuation")
	}
	if net.ParseIP(r) != nil {
		return fmt.Errorf("must not be an IP address")
	}
	lc := strings.ToLower(r)
	for _, bad := range []string{"finalizer", "upstream", "origin", "host", "port", "http", "https"} {
		if strings.Contains(lc, bad) {
			return fmt.Errorf("must not resemble a locator")
		}
	}
	return nil
}

func validatePostchiAdvanced(adv *PostchiAdvanced) error {
	for _, s := range []struct {
		name, value string
	}{
		{"postchi_balancing.strategy", adv.PostchiBalancing.Strategy},
		{"edge_balancing.strategy", adv.EdgeBalancing.Strategy},
	} {
		if !contains(SupportedStrategies(), s.value) {
			return fmt.Errorf("postchiha.advanced.%s %q is unsupported", s.name, s.value)
		}
	}
	if adv.Envelope.OuterTTL <= 0 {
		return fmt.Errorf("postchiha.advanced.envelope.outer_ttl must be > 0")
	}
	if adv.Envelope.InnerTTL <= 0 {
		return fmt.Errorf("postchiha.advanced.envelope.inner_ttl must be > 0")
	}
	if adv.Envelope.ReplayCacheSize <= 0 {
		return fmt.Errorf("postchiha.advanced.envelope.replay_cache_size must be > 0")
	}
	if adv.Envelope.AllowedClockSkew < 0 {
		return fmt.Errorf("postchiha.advanced.envelope.allowed_clock_skew must be >= 0")
	}
	if adv.Stream.CopyBufferKiB <= 0 {
		return fmt.Errorf("postchiha.advanced.stream.copy_buffer_kb must be > 0")
	}
	return nil
}

func (m *MHRBridgeProfile) validate() error {
	mode := NormalizeMHRMode(m.Base.Mode)
	switch mode {
	case "legacy_gas_json", "bootstrap_worker", "direct_worker", "direct_google":
	default:
		return fmt.Errorf("mhr_bridge.base.mode %q is unsupported", m.Base.Mode)
	}
	gasEnabled := m.Base.GAS.Enabled
	workerEnabled := m.Base.Worker.Enabled
	switch mode {
	case "legacy_gas_json":
		if !gasEnabled {
			return fmt.Errorf("mhr_bridge mode legacy_gas_json requires gas.enabled=true")
		}
	case "bootstrap_worker":
		if !gasEnabled || !workerEnabled {
			return fmt.Errorf("mhr_bridge mode bootstrap_worker requires gas.enabled=true and worker.enabled=true")
		}
	case "direct_worker":
		if !workerEnabled {
			return fmt.Errorf("mhr_bridge mode direct_worker requires worker.enabled=true")
		}
	case "direct_google":
		if !m.Base.Direct.Enabled {
			return fmt.Errorf("mhr_bridge mode direct_google requires direct.enabled=true")
		}
	}
	if gasEnabled {
		if len(NormalizeGoogleIPs(m.Base.GAS.GoogleIP, m.Base.GAS.GoogleIPs)) == 0 {
			return fmt.Errorf("mhr_bridge.gas google_ip/google_ips is required when gas is enabled")
		}
		if len(NormalizeFrontDomains(m.Base.GAS.FrontDomain, m.Base.GAS.FrontDomains)) == 0 {
			return fmt.Errorf("mhr_bridge.gas front_domain/front_domains is required when gas is enabled")
		}
		if (mode == "legacy_gas_json" || mode == "bootstrap_worker") && len(NormalizeScriptIDs(m.Base.GAS.ScriptID, m.Base.GAS.ScriptIDs)) == 0 {
			return fmt.Errorf("mhr_bridge.gas script_id/script_ids is required for %s", mode)
		}
		if strings.TrimSpace(m.Base.GAS.AuthKeyEnv) == "" {
			return fmt.Errorf("mhr_bridge.gas.auth_key_env is required when gas is enabled")
		}
		if looksLikeRawSecret(m.Base.GAS.AuthKeyEnv) {
			return fmt.Errorf("mhr_bridge.gas.auth_key_env must be an env var name, not a raw secret")
		}
	}
	if workerEnabled {
		if strings.TrimSpace(m.Base.Worker.SecretEnv) == "" {
			return fmt.Errorf("mhr_bridge.worker.secret_env is required when worker is enabled")
		}
		if looksLikeRawSecret(m.Base.Worker.SecretEnv) {
			return fmt.Errorf("mhr_bridge.worker.secret_env must be an env var name, not a raw secret")
		}
		seen := map[string]struct{}{}
		enabled := 0
		for i, ep := range m.Base.Worker.Endpoints {
			name := strings.TrimSpace(ep.Name)
			if name == "" {
				return fmt.Errorf("mhr_bridge.worker.endpoints[%d].name is required", i)
			}
			if _, ok := seen[name]; ok {
				return fmt.Errorf("mhr_bridge.worker endpoint name %q is duplicated", name)
			}
			seen[name] = struct{}{}
			if NormalizeEndpointEnabled(ep.Enabled) {
				enabled++
			}
			if mode == "direct_worker" || mode == "bootstrap_worker" {
				if strings.TrimSpace(ep.StreamURL) == "" {
					return fmt.Errorf("mhr_bridge.worker endpoint %q stream_url is required for %s", name, mode)
				}
			}
			if mode == "bootstrap_worker" && strings.TrimSpace(ep.BootstrapURL) == "" && !gasEnabled {
				return fmt.Errorf("mhr_bridge.worker endpoint %q bootstrap_url required for bootstrap_worker when gas is disabled", name)
			}
		}
		if enabled == 0 {
			return fmt.Errorf("mhr_bridge.worker requires at least one enabled endpoint")
		}
	}
	if mode == "legacy_gas_json" && m.Base.Legacy.MITM.Enabled && m.Base.Legacy.MITM.CAKeyPath == "" && !m.Base.Legacy.MITM.AutoGenerate {
		return fmt.Errorf("mhr_bridge.legacy.mitm.ca_key_path is required when mitm.enabled=true and auto_generate=false")
	}
	return nil
}

func (c *CDNFinalizerProfile) validate() error {
	if strings.TrimSpace(c.Base.SecretEnv) == "" {
		return fmt.Errorf("cdn_finalizer.base.secret_env is required")
	}
	if looksLikeRawSecret(c.Base.SecretEnv) {
		return fmt.Errorf("cdn_finalizer.base.secret_env must be an env var name, not a raw secret")
	}
	if len(c.Base.Endpoints) == 0 {
		return fmt.Errorf("cdn_finalizer.base.endpoints must contain at least one endpoint")
	}
	seen := map[string]struct{}{}
	enabled := 0
	for i, ep := range c.Base.Endpoints {
		name := strings.TrimSpace(ep.Name)
		if name == "" {
			return fmt.Errorf("cdn_finalizer.base.endpoints[%d].name is required", i)
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf("cdn_finalizer endpoint name %q is duplicated", name)
		}
		seen[name] = struct{}{}
		if NormalizeEndpointEnabled(ep.Enabled) {
			enabled++
		}
		if strings.TrimSpace(ep.DialAddr) == "" {
			return fmt.Errorf("cdn_finalizer endpoint %q dial_addr is required", name)
		}
		if strings.TrimSpace(ep.TLSServerName) == "" {
			return fmt.Errorf("cdn_finalizer endpoint %q tls_server_name is required", name)
		}
		if strings.TrimSpace(ep.HTTPAuthority) == "" {
			return fmt.Errorf("cdn_finalizer endpoint %q http_authority is required", name)
		}
		if strings.TrimSpace(ep.StreamPath) == "" || !strings.HasPrefix(ep.StreamPath, "/") {
			return fmt.Errorf("cdn_finalizer endpoint %q stream_path is required and must start with '/'", name)
		}
	}
	if enabled == 0 {
		return fmt.Errorf("cdn_finalizer requires at least one enabled endpoint")
	}
	return nil
}

func validatePostchiPool(pool []PostchiWorkerConfig, allowInsecure, allowTLSSkip bool) error {
	names := make(map[string]struct{}, len(pool))
	enabled := 0
	for i := range pool {
		w := &pool[i]
		if strings.TrimSpace(w.Name) == "" {
			return fmt.Errorf("postchiha.base.postchi_workers[%d].name is required", i)
		}
		if _, dup := names[w.Name]; dup {
			return fmt.Errorf("postchiha.base.postchi_workers name %q is duplicated", w.Name)
		}
		names[w.Name] = struct{}{}
		if strings.TrimSpace(w.URL) == "" && strings.TrimSpace(w.DialAddr) == "" {
			return fmt.Errorf("postchiha.postchi_workers %q: dial_addr or url is required", w.Name)
		}
		if strings.TrimSpace(w.URL) != "" {
			if err := validateWorkerURL("postchiha.postchi_workers", w.Name, w.URL, allowInsecure); err != nil {
				return err
			}
		}
		if w.HealthURL != "" {
			if err := validateWorkerURL("postchiha.postchi_workers.health_url", w.Name, w.HealthURL, allowInsecure); err != nil {
				return err
			}
		}
		ep, err := NormalizePostchiWorkerEndpoint(w, allowInsecure, allowTLSSkip)
		if err != nil {
			return fmt.Errorf("postchiha.postchi_workers %q: %w", w.Name, err)
		}
		w.ResolvedEndpoint = ep
		if WorkerEffectiveEnabled(w.Enabled) {
			enabled++
		}
	}
	if enabled == 0 {
		return fmt.Errorf("postchiha: at least one enabled postchi_worker is required")
	}
	return nil
}

func validateEdgePool(pool []EdgeWorkerConfig, allowInsecure, allowTLSSkip bool) error {
	names := make(map[string]struct{}, len(pool))
	enabled := 0
	for i := range pool {
		e := &pool[i]
		if strings.TrimSpace(e.Name) == "" {
			return fmt.Errorf("postchiha.base.edge_workers[%d].name is required", i)
		}
		if _, dup := names[e.Name]; dup {
			return fmt.Errorf("postchiha.base.edge_workers name %q is duplicated", e.Name)
		}
		names[e.Name] = struct{}{}
		if !contains(SupportedEdgePlatforms(), e.Platform) {
			return fmt.Errorf("postchiha edge %q has unsupported platform %q (expected one of %s)",
				e.Name, e.Platform, strings.Join(SupportedEdgePlatforms(), ", "))
		}
		if !contains(SupportedEdgeRoles(), e.Role) {
			return fmt.Errorf("postchiha edge %q has unsupported role %q (expected one of %s)",
				e.Name, e.Role, strings.Join(SupportedEdgeRoles(), ", "))
		}
		if strings.TrimSpace(e.EdgeURL) == "" && strings.TrimSpace(e.DialAddr) == "" {
			return fmt.Errorf("postchiha edge %q: dial_addr or edge_url is required", e.Name)
		}
		if strings.TrimSpace(e.EdgeURL) != "" {
			if err := validateWorkerURL("postchiha.edge_workers", e.Name, e.EdgeURL, allowInsecure); err != nil {
				return err
			}
		}
		if e.HealthURL != "" {
			if err := validateWorkerURL("postchiha.edge_workers.health_url", e.Name, e.HealthURL, allowInsecure); err != nil {
				return err
			}
		}
		ep, err := NormalizeEdgeWorkerEndpoint(e, allowInsecure, allowTLSSkip)
		if err != nil {
			return fmt.Errorf("postchiha edge %q: %w", e.Name, err)
		}
		e.ResolvedEndpoint = ep
		if WorkerEffectiveEnabled(e.Enabled) {
			enabled++
		}
		if e.Weight < 0 {
			return fmt.Errorf("postchiha edge %q has negative weight", e.Name)
		}
		if e.AllowStatefulTunnel {
			if !e.SupportsLongStream {
				return fmt.Errorf("postchiha edge %q allow_stateful_tunnel requires supports_long_stream: true", e.Name)
			}
			if bound, finite := e.MaxStreamDuration.EffectiveBound(); finite && bound < 60*time.Second {
				return fmt.Errorf(
					"postchiha edge %q allow_stateful_tunnel is incompatible with max_stream_duration=%s (must be >=60s or unbounded)",
					e.Name, bound,
				)
			}
		}
		if e.Role == "primary" && !e.SupportsLongStream {
			return fmt.Errorf("postchiha edge %q has role=primary but supports_long_stream=false", e.Name)
		}
	}
	if enabled == 0 {
		return fmt.Errorf("postchiha: at least one enabled edge_worker is required")
	}
	return nil
}

// ----------------------------------------------------------------------------
// shared helpers
// ----------------------------------------------------------------------------

func validatePort(name string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%s must be between 1 and 65535 (got %d)", name, port)
	}
	return nil
}

func validateWorkerURL(prefix, name, raw string, allowInsecure bool) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%s %q has an empty URL", prefix, name)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s %q has an invalid URL: %w", prefix, name, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%s %q URL must be absolute (got %q)", prefix, name, raw)
	}
	if u.Scheme != "https" {
		if !(allowInsecure && u.Scheme == "http") {
			return fmt.Errorf(
				"%s %q URL must use https (got %q); set advanced.allow_insecure_worker_urls: true only for local test mode",
				prefix, name, u.Scheme,
			)
		}
	}
	return nil
}

func looksLikeRawSecret(value string) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	v := strings.TrimSpace(value)
	for _, r := range v {
		switch {
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '_':
		default:
			return true
		}
	}
	return false
}

func contains(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}
