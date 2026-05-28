package config

import "time"

// Defaults centralizes every default runtime value. Other packages must not
// hardcode equivalents — they should either accept the typed runtime config
// produced by this package, or read from these constants when no config is
// available.
//
// Two rules guide this file:
//
//  1. Defaults that are safe for an unattended laptop user must be embedded
//     here. Anything else belongs in advanced mode.
//  2. Network decisions never live behind a default. Endpoints, secrets,
//     pool members and finalizers are always explicit.
const (
	DefaultListenHost        = "127.0.0.1"
	DefaultListenPort        = 10808
	DefaultSOCKS5Port        = 10809
	DefaultPublicBindAllowed = false

	DefaultLogLevel  = "info"
	DefaultLogFormat = "text"

	DefaultMaxConnections      = 512
	DefaultShutdownGrace       = 10 * time.Second
	DefaultConnectionIdle      = 90 * time.Second
	DefaultStreamCopyBufferKiB = 64

	DefaultRealityFlow        = "xtls-rprx-vision"
	DefaultRealityFingerprint = "chrome"
	DefaultRealityNetwork     = "tcp"
	DefaultRealitySecurity    = "reality"
	DefaultRealityEncryption  = "none"

	// National.
	DefaultNationalStrategy           = "failover"
	DefaultNationalHealthInterval     = 30 * time.Second
	DefaultNationalHealthTimeout      = 5 * time.Second
	DefaultNationalFailureThreshold   = 3
	DefaultNationalRecoveryThreshold  = 2
	DefaultNationalRetryMaxAttempts   = 2
	DefaultNationalRetryPerAttemptTO  = 10 * time.Second
	DefaultNationalIdleTransport      = 90 * time.Second
	DefaultNationalRespHeaderTimeout  = 15 * time.Second
	DefaultNationalForceHTTP2         = true
	DefaultNationalDisableCompression = true

	// Postchiha envelope.
	DefaultPostchiOuterTTL         = 30 * time.Second
	DefaultPostchiInnerTTL         = 30 * time.Second
	DefaultPostchiAllowedClockSkew = 10 * time.Second
	DefaultPostchiReplayCacheSize  = 10000
	DefaultPostchiFinalizerNeeded  = true

	// MHR bridge.
	DefaultMHRFrontDomain           = "www.google.com"
	DefaultMHRGASHost               = "script.google.com"
	DefaultMHRRequestTimeout        = 30 * time.Second
	DefaultMHRConnectTimeout        = 15 * time.Second
	DefaultMHRScriptCooldown429     = 10 * time.Minute
	DefaultMHRScriptCooldownTimeout = 30 * time.Second
	DefaultMHRWorkerStrategy        = "health_aware"
	DefaultMHRLegacyMaxRequestBody  = 262144
	DefaultMHRLegacyMaxResponseBody = 1048576
	DefaultMHRRawTCPTicketTTL       = 30 * time.Second

	DefaultRuntimeReadinessTimeout = 10 * time.Second
	DefaultRuntimeStartupGrace     = 5 * time.Second

	// CDN finalizer.
	DefaultCDNFinalizerStrategy           = "health_aware"
	DefaultCDNFinalizerCooldown           = 30 * time.Second
	DefaultCDNFinalizerCarrier            = "h2_post"
	DefaultCDNFinalizerTokenTTL           = 30 * time.Second
	DefaultCDNFinalizerReplayWindow       = 120 * time.Second
	DefaultCDNFinalizerReplayMaxEntries   = 10000
	DefaultCDNFinalizerIdleTimeout        = 180 * time.Second
	DefaultCDNFinalizerMaxSessionDuration = 900 * time.Second
)

// SupportedStrategies returns the load-balancing strategies the WorkerPool
// implementation supports. The set is closed; advanced mode validation must
// reject anything outside this list.
func SupportedStrategies() []string {
	return []string{
		"failover",
		"round_robin",
		"weighted_round_robin",
		"health_aware",
	}
}

// SupportedEdgePlatforms enumerates the edge classes accepted by postchiha.
func SupportedEdgePlatforms() []string {
	return []string{"cloudflare", "vercel", "codespace", "custom"}
}

// SupportedEdgeRoles enumerates the deployment roles accepted by postchiha.
func SupportedEdgeRoles() []string {
	return []string{"primary", "fallback", "lab", "degraded"}
}
