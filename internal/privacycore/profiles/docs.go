package profiles

func Description(name string) string {
	switch name {
	case LowLatency:
		return "minimal shaping for latency-sensitive interactive traffic"
	case Browsing:
		return "moderate bounded padding and low jitter for bursty browsing-like workloads"
	case TelegramLike:
		return "conservative idle-tolerant shaping for interactive messaging-like workloads"
	case Bulk:
		return "larger block padding and no per-frame jitter for bulk transfer"
	case AIChat:
		return "small-to-medium streaming-friendly padding and low jitter"
	case Custom:
		return "operator-controlled shaping with validation"
	default:
		return ""
	}
}
