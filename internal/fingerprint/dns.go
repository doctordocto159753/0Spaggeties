package fingerprint

func DNSSignatureSafe(cfg Config) bool {
	cfg.ApplyDefaults()
	return cfg.DNSSignature.UseDNSControlPlane &&
		cfg.DNSSignature.ForbidLocalTargetResolution &&
		cfg.DNSSignature.DoHDotDefault == "disabled"
}
