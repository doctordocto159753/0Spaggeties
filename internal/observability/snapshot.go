package observability

import "time"

type RuntimeState string

const (
	RuntimeStateUnknown  RuntimeState = "unknown"
	RuntimeStateStarting RuntimeState = "starting"
	RuntimeStateReady    RuntimeState = "ready"
	RuntimeStateDegraded RuntimeState = "degraded"
	RuntimeStateFailed   RuntimeState = "failed"
	RuntimeStateClosed   RuntimeState = "closed"
)

type RuntimeStatus struct {
	State          RuntimeState     `json:"state"`
	ActiveProfile  string           `json:"active_profile"`
	ListenAddrs    []ListenerStatus `json:"listen_addrs"`
	StartedAt      time.Time        `json:"started_at,omitempty"`
	Uptime         string           `json:"uptime,omitempty"`
	ProfileHealth  Health           `json:"profile_health"`
	GatewayHealth  []Health         `json:"gateway_health"`
	EndpointHealth []Health         `json:"endpoint_health"`
	Counters       RuntimeCounters  `json:"counters"`
	LastError      string           `json:"last_error,omitempty"`
}

type ListenerStatus struct {
	Name  string `json:"name"`
	Addr  string `json:"addr"`
	State string `json:"state"`
}

type RuntimeCounters struct {
	ActiveStreams uint64 `json:"active_streams"`
	StreamsOpened uint64 `json:"streams_opened"`
	StreamsFailed uint64 `json:"streams_failed"`
	BytesUp       uint64 `json:"bytes_up"`
	BytesDown     uint64 `json:"bytes_down"`
}
