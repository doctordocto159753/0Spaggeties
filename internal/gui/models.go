package gui

type RuntimeStatusView struct {
	State         string                `json:"state"`
	ActiveProfile string                `json:"active_profile"`
	HTTPProxy     string                `json:"http_proxy"`
	SOCKS5Proxy   string                `json:"socks5_proxy"`
	ProfileHealth string                `json:"profile_health"`
	ActiveStreams uint64                `json:"active_streams"`
	BytesUp       uint64                `json:"bytes_up"`
	BytesDown     uint64                `json:"bytes_down"`
	LastError     string                `json:"last_error,omitempty"`
	Components    []ComponentHealthView `json:"components"`
}

type ComponentHealthView struct {
	Component string `json:"component"`
	State     string `json:"state"`
	Detail    string `json:"detail,omitempty"`
}

type EventView struct {
	Time      string            `json:"time"`
	Level     string            `json:"level"`
	Component string            `json:"component"`
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
}

type ValidationResult struct {
	OK       bool      `json:"ok"`
	Errors   []string  `json:"errors,omitempty"`
	Warnings []Warning `json:"warnings,omitempty"`
}

type Warning struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}

type ProfileDescriptor struct {
	Name                 string `json:"name"`
	DisplayName          string `json:"display_name"`
	Description          string `json:"description"`
	Stability            string `json:"stability"`
	Shareable            bool   `json:"shareable"`
	SupportsHTTPConnect  bool   `json:"supports_http_connect"`
	SupportsSOCKS5       bool   `json:"supports_socks5"`
	RequiresRemoteDeploy bool   `json:"requires_remote_deploy"`
	RequiresMITM         bool   `json:"requires_mitm"`
}
