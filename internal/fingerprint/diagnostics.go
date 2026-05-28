package fingerprint

func Diagnostics() []string {
	return []string{
		"fingerprint.show-effective-profile",
		"fingerprint.check-tls-profile",
		"fingerprint.check-http2-profile",
		"fingerprint.check-alpn",
		"fingerprint.check-websocket-profile",
		"fingerprint.check-dns-signature",
		"fingerprint.check-active-probe-response",
		"fingerprint.check-quic-posture",
		"fingerprint.check-profile-consistency",
	}
}
