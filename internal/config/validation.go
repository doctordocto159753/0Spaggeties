package config

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"falafel/internal/fingerprint"
)

// Validate performs the full structural validation pass.
//
// The order of operations matters: base first, then profile selection, then
// per-profile rules. Network components must not be constructed before this
// call returns successfully.
func (c *AppConfig) Validate() error {
	profile, err := c.ActiveProfileName()
	if err != nil {
		return err
	}
	if err := c.Base.validate(); err != nil {
		return err
	}
	if err := c.Runtime.validate(); err != nil {
		return err
	}
	if err := c.ECH.Validate(); err != nil {
		return err
	}
	privacyRemoteCapable := profile == ProfileCDNFinalizer || profile == ProfileMHRBridge
	if err := c.PrivacyCore.Validate(privacyRemoteCapable); err != nil {
		return err
	}
	if err := c.Replay.Validate(true); err != nil {
		return err
	}
	if _, err := fingerprint.ValidateWithTraffic(c.Fingerprint, c.PrivacyCore.TrafficProfile, true); err != nil {
		return err
	}
	if err := c.DNS.Validate(); err != nil {
		return err
	}
	if err := c.NetworkPolicy.ValidateProduction(true); err != nil {
		return fmt.Errorf("network_policy: QUIC cannot be enabled in production defaults")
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

func (r RuntimeConfig) validate() error {
	if r.ReadinessTimeout <= 0 {
		return fmt.Errorf("runtime.readiness_timeout must be > 0")
	}
	if r.StartupGrace <= 0 {
		return fmt.Errorf("runtime.startup_grace must be > 0")
	}
	return nil
}

// ----------------------------------------------------------------------------
// base
// ----------------------------------------------------------------------------

func (b *BaseConfig) validate() error {
	listen := strings.TrimSpace(b.ListenHost)
	if listen == "" {
		return fmt.Errorf("base.listen_host is required")
	}
	if !b.PublicBindAllowed && isPublicBind(listen) {
		return fmt.Errorf(
			"base.listen_host=%q is a public bind; set public_bind_allowed: true to opt in (this exposes the laptop to the network)",
			listen,
		)
	}
	if err := validatePort("base.listen_port", b.ListenPort); err != nil {
		return err
	}
	httpCfg := b.EffectiveHTTPConnect()
	if strings.TrimSpace(httpCfg.Host) == "" {
		return fmt.Errorf("base.http_connect.host is required")
	}
	if err := validatePort("base.http_connect.port", httpCfg.Port); err != nil {
		return err
	}
	if httpCfg.Enabled && isPublicBind(httpCfg.Host) && !b.PublicBindAllowed {
		return fmt.Errorf("base.http_connect.host=%q is a public bind; set public_bind_allowed: true to opt in", httpCfg.Host)
	}
	socksCfg := b.EffectiveSOCKS5()
	if strings.TrimSpace(socksCfg.Host) == "" {
		return fmt.Errorf("base.socks5.host is required")
	}
	if err := validatePort("base.socks5.port", socksCfg.Port); err != nil {
		return err
	}
	if !httpCfg.Enabled && !socksCfg.Enabled {
		return fmt.Errorf("at least one listener must be enabled: base.http_connect.enabled or base.socks5.enabled")
	}
	switch strings.TrimSpace(strings.ToLower(socksCfg.AuthMode)) {
	case "none", "password":
	default:
		return fmt.Errorf("base.socks5.auth_mode %q is unsupported (expected none or password)", socksCfg.AuthMode)
	}
	socksPublic := isPublicBind(socksCfg.Host)
	if socksCfg.Enabled && socksPublic && !b.PublicBindAllowed {
		return fmt.Errorf("base.socks5.host=%q is a public bind; set public_bind_allowed: true to opt in", socksCfg.Host)
	}
	if socksCfg.Enabled && strings.EqualFold(socksCfg.AuthMode, "password") {
		if strings.TrimSpace(socksCfg.UsernameEnv) == "" {
			return fmt.Errorf("base.socks5.username_env is required when auth_mode=password")
		}
		if strings.TrimSpace(socksCfg.PasswordEnv) == "" {
			return fmt.Errorf("base.socks5.password_env is required when auth_mode=password")
		}
		if looksLikeRawSecret(socksCfg.UsernameEnv) {
			return fmt.Errorf("base.socks5.username_env must be an environment variable name, not a raw secret")
		}
		if looksLikeRawSecret(socksCfg.PasswordEnv) {
			return fmt.Errorf("base.socks5.password_env must be an environment variable name, not a raw secret")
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

func (m *MHRBridgeProfile) validate() error {
	mode := m.Mode()
	switch mode {
	case MHRModeLegacyGASJSON, MHRModeDirectGoogle, MHRModeBootstrapWorker, MHRModeDirectWorker, MHRModeRawTCPBootstrap:
	default:
		switch strings.TrimSpace(m.Base.Mode) {
		case "raw_tcp_via_gas", "full_duplex_gas", "stream_over_gas":
			return fmt.Errorf("Apps Script cannot carry raw TCP; use TeleBridge, cdn_finalizer, or worker_stream.")
		}
		return fmt.Errorf("mhr_bridge.base.mode %q is unsupported", m.Base.Mode)
	}
	if mode == MHRModeLegacyGASJSON {
		if err := m.LegacyGASJSON.validate(); err != nil {
			return err
		}
		return fmt.Errorf("mhr_bridge mode legacy_gas_json is request/response only and cannot back HTTP CONNECT/SOCKS streams")
	}
	if mode == MHRModeDirectGoogle {
		return fmt.Errorf("mhr_bridge mode direct_google is not implemented in V0.3")
	}
	if mode == MHRModeRawTCPBootstrap {
		if err := m.RawTCPBootstrap.validate(); err != nil {
			return err
		}
		return fmt.Errorf("mhr_bridge mode raw_tcp_bootstrap is delegation-only and cannot back HTTP CONNECT/SOCKS streams")
	}

	if strings.TrimSpace(m.Base.AuthKeyEnv) != "" && looksLikeRawSecret(m.Base.AuthKeyEnv) {
		return fmt.Errorf("mhr_bridge.base.auth_key_env must be an env var name, not a raw secret")
	}
	if strings.TrimSpace(m.Base.WorkerSecretEnv) != "" && looksLikeRawSecret(m.Base.WorkerSecretEnv) {
		return fmt.Errorf("mhr_bridge.base.worker_secret_env must be an env var name, not a raw secret")
	}
	if strings.TrimSpace(m.Base.EnvelopeSecretEnv) != "" && looksLikeRawSecret(m.Base.EnvelopeSecretEnv) {
		return fmt.Errorf("mhr_bridge.base.envelope_secret_env must be an env var name, not a raw secret")
	}
	if m.Advanced.VerifySSL != nil && !*m.Advanced.VerifySSL {
		return fmt.Errorf("mhr_bridge.advanced.verify_ssl=false is not allowed in production config")
	}

	needsGAS := mode == MHRModeLegacyGASJSON || mode == MHRModeBootstrapWorker
	if needsGAS {
		if strings.TrimSpace(m.Base.AuthKeyEnv) == "" {
			return fmt.Errorf("mhr_bridge.base.auth_key_env is required for mode %q", mode)
		}
		if len(m.Base.ScriptIDs) == 0 {
			return fmt.Errorf("mhr_bridge.base.script_ids is required for mode %q", mode)
		}
	}
	if mode == MHRModeLegacyGASJSON || mode == MHRModeDirectGoogle {
		if strings.TrimSpace(m.Base.GoogleIP) == "" {
			return fmt.Errorf("mhr_bridge.base.google_ip is required for mode %q", mode)
		}
		if strings.TrimSpace(m.Base.FrontDomain) == "" {
			return fmt.Errorf("mhr_bridge.base.front_domain is required for mode %q", mode)
		}
	}

	needsWorker := mode == MHRModeBootstrapWorker || mode == MHRModeDirectWorker
	if needsWorker {
		if strings.TrimSpace(m.Base.WorkerSecretEnv) == "" {
			return fmt.Errorf("mhr_bridge.base.worker_secret_env is required for mode %q", mode)
		}
		if len(m.Base.WorkerEndpoints) == 0 {
			return fmt.Errorf("mhr_bridge.base.worker_endpoints is required for mode %q", mode)
		}
		allowInsecure := m.Advanced.Enabled && m.Advanced.AllowInsecureWorkerURLs
		allowTLSSkip := allowInsecure
		enabled := 0
		seen := make(map[string]struct{}, len(m.Base.WorkerEndpoints))
		for i := range m.Base.WorkerEndpoints {
			w := &m.Base.WorkerEndpoints[i]
			if strings.TrimSpace(w.Name) == "" {
				return fmt.Errorf("mhr_bridge.base.worker_endpoints[%d].name is required", i)
			}
			if _, dup := seen[w.Name]; dup {
				return fmt.Errorf("mhr_bridge worker endpoint name %q is duplicated", w.Name)
			}
			seen[w.Name] = struct{}{}
			if strings.TrimSpace(w.EdgeURL) == "" && strings.TrimSpace(w.DialAddr) == "" {
				return fmt.Errorf("mhr_bridge worker endpoint %q: dial_addr or edge_url is required", w.Name)
			}
			if strings.TrimSpace(w.EdgeURL) != "" {
				if err := validateWorkerURL("mhr_bridge.worker_endpoints", w.Name, w.EdgeURL, allowInsecure); err != nil {
					return err
				}
			}
			if w.HealthURL != "" {
				if err := validateWorkerURL("mhr_bridge.worker_endpoints.health_url", w.Name, w.HealthURL, allowInsecure); err != nil {
					return err
				}
			}
			ep, err := NormalizeMHRWorkerEndpoint(w, allowInsecure, allowTLSSkip)
			if err != nil {
				return fmt.Errorf("mhr_bridge worker endpoint %q: %w", w.Name, err)
			}
			w.ResolvedEndpoint = ep
			if WorkerEffectiveEnabled(w.Enabled) {
				enabled++
			}
		}
		if enabled == 0 {
			return fmt.Errorf("mhr_bridge: at least one enabled worker endpoint is required")
		}
		if !contains(SupportedStrategies(), m.Advanced.WorkerStrategy) {
			return fmt.Errorf("mhr_bridge.advanced.worker_strategy %q is unsupported (expected one of %s)",
				m.Advanced.WorkerStrategy, strings.Join(SupportedStrategies(), ", "))
		}
	}

	if m.Advanced.RequestTimeout <= 0 {
		return fmt.Errorf("mhr_bridge.advanced.request_timeout must be > 0")
	}
	if m.Advanced.ConnectTimeout <= 0 {
		return fmt.Errorf("mhr_bridge.advanced.connect_timeout must be > 0")
	}
	if m.Advanced.Transport.StreamCopyBufferKiB <= 0 {
		return fmt.Errorf("mhr_bridge.advanced.transport.stream_copy_buffer_kb must be > 0")
	}
	if m.Advanced.ScriptCooldown429 <= 0 {
		return fmt.Errorf("mhr_bridge.advanced.script_cooldown_429 must be > 0")
	}
	if m.Advanced.ScriptCooldownTimeout <= 0 {
		return fmt.Errorf("mhr_bridge.advanced.script_cooldown_timeout must be > 0")
	}
	switch strings.TrimSpace(m.Advanced.OpaqueStream.Strategy) {
	case "", "telebridge":
	default:
		return fmt.Errorf("mhr_bridge.advanced.opaque_stream.strategy %q is unsupported (expected telebridge)", m.Advanced.OpaqueStream.Strategy)
	}
	return nil
}

func (l MHRLegacyGASJSONConfig) validate() error {
	if !l.Enabled {
		return fmt.Errorf("mhr_bridge.legacy_gas_json.enabled=true is required for request/response-only legacy GAS JSON")
	}
	if l.MaxRequestBodyBytes <= 0 {
		return fmt.Errorf("mhr_bridge.legacy_gas_json.max_request_body_bytes must be > 0")
	}
	if l.MaxResponseBodyBytes <= 0 {
		return fmt.Errorf("mhr_bridge.legacy_gas_json.max_response_body_bytes must be > 0")
	}
	if l.Timeout <= 0 {
		return fmt.Errorf("mhr_bridge.legacy_gas_json.timeout must be > 0")
	}
	for _, scheme := range l.AllowedSchemes {
		switch strings.ToLower(strings.TrimSpace(scheme)) {
		case "http", "https":
		default:
			return fmt.Errorf("mhr_bridge.legacy_gas_json.allowed_schemes supports only http/https")
		}
	}
	return nil
}

func (r MHRRawTCPBootstrapConfig) validate() error {
	if !r.Enabled {
		return fmt.Errorf("mhr_bridge.raw_tcp_bootstrap.enabled=true is required for delegation bootstrap")
	}
	switch strings.TrimSpace(r.DelegateTo) {
	case "telebridge", "worker_stream":
	default:
		return fmt.Errorf("mhr_bridge.raw_tcp_bootstrap.delegate_to must be telebridge or worker_stream")
	}
	if r.TicketTTL <= 0 {
		return fmt.Errorf("mhr_bridge.raw_tcp_bootstrap.ticket_ttl must be > 0")
	}
	return nil
}

func (c *CDNFinalizerProfile) validate() error {
	if strings.TrimSpace(c.Base.SecretEnv) == "" {
		return fmt.Errorf("cdn_finalizer.base.secret_env is required (env var name only)")
	}
	if looksLikeRawSecret(c.Base.SecretEnv) {
		return fmt.Errorf("cdn_finalizer.base.secret_env must be an env var name, not a raw secret")
	}
	if strings.TrimSpace(c.Base.FinalizerID) == "" {
		return fmt.Errorf("cdn_finalizer.base.finalizer_id is required")
	}
	if len(c.Base.Endpoints) == 0 {
		return fmt.Errorf("cdn_finalizer.base.endpoints must be non-empty")
	}
	seen := make(map[string]struct{}, len(c.Base.Endpoints))
	enabled := 0
	for i, ep := range c.Base.Endpoints {
		if strings.TrimSpace(ep.Name) == "" {
			return fmt.Errorf("cdn_finalizer.base.endpoints[%d].name is required", i)
		}
		if _, dup := seen[ep.Name]; dup {
			return fmt.Errorf("cdn_finalizer endpoint %q is duplicated", ep.Name)
		}
		seen[ep.Name] = struct{}{}
		if strings.TrimSpace(ep.DialAddr) == "" {
			return fmt.Errorf("cdn_finalizer endpoint %q dial_addr is required", ep.Name)
		}
		if _, _, err := net.SplitHostPort(ep.DialAddr); err != nil {
			return fmt.Errorf("cdn_finalizer endpoint %q dial_addr invalid: %v", ep.Name, err)
		}
		if strings.TrimSpace(ep.TLSServerName) == "" {
			return fmt.Errorf("cdn_finalizer endpoint %q tls_server_name is required", ep.Name)
		}
		if strings.TrimSpace(ep.HTTPAuthority) == "" {
			return fmt.Errorf("cdn_finalizer endpoint %q http_authority is required", ep.Name)
		}
		if !strings.HasPrefix(strings.TrimSpace(ep.StreamPath), "/") {
			return fmt.Errorf("cdn_finalizer endpoint %q stream_path must start with '/'", ep.Name)
		}
		if ep.HealthURL != "" {
			if err := validateWorkerURL("cdn_finalizer.endpoints.health_url", ep.Name, ep.HealthURL, false); err != nil {
				return err
			}
		}
		if WorkerEffectiveEnabled(ep.Enabled) {
			enabled++
		}
	}
	if enabled == 0 {
		return fmt.Errorf("cdn_finalizer requires at least one enabled endpoint")
	}
	if !contains(SupportedStrategies(), c.Advanced.Pool.Strategy) {
		return fmt.Errorf("cdn_finalizer.advanced.pool.strategy %q is unsupported (expected one of %s)",
			c.Advanced.Pool.Strategy, strings.Join(SupportedStrategies(), ", "))
	}
	if c.Advanced.Pool.Cooldown <= 0 {
		return fmt.Errorf("cdn_finalizer.advanced.pool.cooldown must be > 0")
	}
	if c.Advanced.Stream.Carrier != "h2_post" {
		return fmt.Errorf("cdn_finalizer.advanced.stream.carrier %q is unsupported (expected h2_post for MVP)", c.Advanced.Stream.Carrier)
	}
	if c.Advanced.Stream.IdleTimeout <= 0 {
		return fmt.Errorf("cdn_finalizer.advanced.stream.idle_timeout must be > 0")
	}
	if c.Advanced.Stream.MaxSessionDuration <= 0 {
		return fmt.Errorf("cdn_finalizer.advanced.stream.max_session_duration must be > 0")
	}
	if c.Advanced.Stream.CopyBufferKiB <= 0 {
		return fmt.Errorf("cdn_finalizer.advanced.stream.copy_buffer_kb must be > 0")
	}
	if strings.TrimSpace(c.Advanced.Auth.KeyID) == "" && strings.TrimSpace(c.Advanced.Auth.ActiveKeyID) == "" {
		return fmt.Errorf("cdn_finalizer.advanced.auth.key_id is required")
	}
	if c.Advanced.Auth.TokenTTL <= 0 {
		return fmt.Errorf("cdn_finalizer.advanced.auth.token_ttl must be > 0")
	}
	if c.Advanced.Replay.Enabled {
		if c.Advanced.Replay.Window <= 0 {
			return fmt.Errorf("cdn_finalizer.advanced.replay.window must be > 0 when replay is enabled")
		}
		if c.Advanced.Replay.MaxEntries <= 0 {
			return fmt.Errorf("cdn_finalizer.advanced.replay.max_entries must be > 0 when replay is enabled")
		}
	}
	if len(c.Advanced.Policy.AllowedPorts) == 0 {
		return fmt.Errorf("cdn_finalizer.advanced.policy.allowed_ports must be non-empty")
	}
	for _, p := range c.Advanced.Policy.AllowedPorts {
		if err := validatePort("cdn_finalizer.advanced.policy.allowed_ports", p); err != nil {
			return err
		}
	}
	if c.Advanced.Compat.ExposeTargetHeaders && !c.Advanced.Enabled {
		return fmt.Errorf("cdn_finalizer.advanced.compat.expose_target_headers requires cdn_finalizer.advanced.enabled: true")
	}
	return nil
}
