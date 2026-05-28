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
	DefaultConfigVersion     = 1
	DefaultListenHost        = "127.0.0.1"
	DefaultListenPort        = 10808
	DefaultSOCKS5Host        = "127.0.0.1"
	DefaultSOCKS5Port        = 10809
	DefaultSOCKS5AuthEnabled = false
	DefaultSOCKS5HandshakeTO = 10 * time.Second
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

	DefaultHTTPConnectEnabled = true
	DefaultSOCKS5Enabled      = false

	DefaultMHRMode           = "legacy_gas_json"
	DefaultMHRGasHost        = "script.google.com"
	DefaultMHRFrontDomain    = "www.google.com"
	DefaultMHRGoogleIP       = "216.239.38.120"
	DefaultMHRRequestTimeout = 60 * time.Second
	DefaultMHRConnectTimeout = 10 * time.Second
	DefaultMHRVerifySSL      = true
	DefaultMHRWire           = "mhr_fused_v1"
	DefaultMHRPoolStrategy   = "failover"

	DefaultCDNStreamPath       = "/stream"
	DefaultCDNPoolStrategy     = "failover"
	DefaultCDNIdleTimeout      = 180 * time.Second
	DefaultCDNSessionMaxDur    = 900 * time.Second
	DefaultCDNTokenTTL         = 30 * time.Second
	DefaultPolicyDenyPrivateIP = true
	DefaultPolicyDenyLoopback  = true
	DefaultPolicyHideTarget    = true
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
