package fingerprint

import "fmt"

const (
	minHTTP2FrameSize = 16384
	maxHTTP2FrameSize = 16777215
)

func ValidateHTTP2(cfg HTTP2Config, carrier string) error {
	if !cfg.Enabled {
		return nil
	}
	if carrier == "websocket" {
		return nil
	}
	if cfg.MaxFrameSize < minHTTP2FrameSize || cfg.MaxFrameSize > maxHTTP2FrameSize {
		return fmt.Errorf("%w: http2.max_frame_size must be between %d and %d", ErrInvalidConfig, minHTTP2FrameSize, maxHTTP2FrameSize)
	}
	if cfg.InitialWindowSize == 0 {
		return fmt.Errorf("%w: http2.initial_window_size must be > 0", ErrInvalidConfig)
	}
	if cfg.MaxConcurrentStreams == 0 {
		return fmt.Errorf("%w: http2.max_concurrent_streams must be > 0", ErrInvalidConfig)
	}
	return nil
}
