package dnsstrategy

import "time"

type CDNFinalizerDNSConfig struct {
	EndpointResolution EndpointResolutionConfig `yaml:"endpoint_resolution"`
	TargetResolution   TargetResolutionConfig   `yaml:"target_resolution"`
	RemoteResolver     RemoteResolverConfig     `yaml:"remote_resolver"`
	PostResolvePolicy  PostResolvePolicy        `yaml:"post_resolve_policy"`
}

type TeleBridgeDNSConfig struct {
	RelayEndpointResolution EndpointResolutionConfig `yaml:"relay_endpoint_resolution"`
	TargetResolution        TargetResolutionConfig   `yaml:"target_resolution"`
	RemoteResolver          RemoteResolverConfig     `yaml:"remote_resolver"`
	PostResolvePolicy       TeleBridgePostPolicy     `yaml:"post_resolve_policy"`
}

type MHRBridgeDNSConfig struct {
	Mode        string                  `yaml:"mode"`
	Preserve    MHRPreserveConfig       `yaml:"preserve"`
	Endpoint    MHRDNSOverrides         `yaml:"endpoint_resolution"`
	Aliases     []HostAlias             `yaml:"host_aliases"`
	Diagnostics MHRDiagnosticsDNSConfig `yaml:"diagnostics"`
}

type PostchihaDNSConfig struct {
	WorkerEndpointResolution EndpointResolutionConfig `yaml:"worker_endpoint_resolution"`
	FinalTargetResolution    TargetResolutionConfig   `yaml:"final_target_resolution"`
	Privacy                  PostchihaPrivacyDNS      `yaml:"privacy"`
	PostResolvePolicy        PostResolvePolicy        `yaml:"post_resolve_policy"`
}

type RealityDNSConfig struct {
	EndpointResolution EndpointResolutionConfig `yaml:"endpoint_resolution"`
	TargetResolution   TargetResolutionConfig   `yaml:"target_resolution"`
	XrayDNSPassthrough XrayDNSPassthrough       `yaml:"xray_dns_passthrough"`
}

type EndpointResolutionConfig struct {
	Mode                 string `yaml:"mode"`
	AllowHostPins        bool   `yaml:"allow_host_pins"`
	AllowStaticIPWithSNI bool   `yaml:"allow_static_ip_with_sni"`
	PreferIPVersion      string `yaml:"prefer_ip_version"`
}

type TargetResolutionConfig struct {
	Mode                   string `yaml:"mode"`
	LocalResolutionAllowed bool   `yaml:"local_resolution_allowed"`
	PreserveDomainTarget   bool   `yaml:"preserve_domain_target"`
}

type RemoteResolverConfig struct {
	Tag             string        `yaml:"tag"`
	PreferIPVersion string        `yaml:"prefer_ip_version"`
	Timeout         time.Duration `yaml:"timeout"`
	CacheTTL        time.Duration `yaml:"cache_ttl"`
}

type TeleBridgePostPolicy struct {
	PostResolvePolicy `yaml:",inline"`
	AllowedPorts      []int `yaml:"allowed_ports"`
}

type MHRPreserveConfig struct {
	GoogleIPAsDialAddr     bool `yaml:"google_ip_as_dial_addr"`
	FrontDomainAsSNI       bool `yaml:"front_domain_as_sni"`
	GASHostAsHTTPAuthority bool `yaml:"gas_host_as_http_authority"`
}

type MHRDNSOverrides struct {
	WorkerEndpoint EndpointResolutionConfig `yaml:"worker_endpoint"`
	AppsScriptHost EndpointResolutionConfig `yaml:"apps_script_host"`
	FrontDomain    EndpointResolutionConfig `yaml:"front_domain"`
}

type MHRDiagnosticsDNSConfig struct {
	TestSNIUsesGoogleIP     bool `yaml:"test_sni_uses_google_ip"`
	ScanIPsDoesNotMutateDNS bool `yaml:"scan_ips_does_not_mutate_dns"`
}

type PostchihaPrivacyDNS struct {
	DoNotResolveInnerTargetOnClient bool `yaml:"do_not_resolve_inner_target_on_client"`
	DoNotExposeTargetToWorkerDNS    bool `yaml:"do_not_expose_target_to_worker_dns"`
}

type XrayDNSPassthrough struct {
	Enabled    bool   `yaml:"enabled"`
	ConfigPath string `yaml:"config_path"`
}
