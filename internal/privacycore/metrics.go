package privacycore

const (
	MetricFramesDataTotal     = "privacy_frames_data_total"
	MetricFramesPADTotal      = "privacy_frames_pad_total"
	MetricFramesCoverTotal    = "privacy_frames_cover_total"
	MetricFramesRejectedTotal = "privacy_frames_rejected_total"
	MetricReplayRejectTotal   = "privacy_replay_reject_total"
	MetricAuthFailTotal       = "privacy_auth_fail_total"
	MetricPaddingBytesTotal   = "privacy_padding_bytes_total"
	MetricJitterDelayMS       = "privacy_jitter_delay_ms"
	MetricQueueDepth          = "privacy_queue_depth"
	MetricProtocolErrorTotal  = "privacy_protocol_error_total"
)

var ForbiddenMetricLabels = map[string]struct{}{
	"target":       {},
	"target_host":  {},
	"token":        {},
	"client_ip":    {},
	"endpoint_url": {},
	"tracking_id":  {},
}
