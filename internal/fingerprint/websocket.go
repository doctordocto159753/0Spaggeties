package fingerprint

import "fmt"

func ValidateWebSocket(cfg Config) error {
	if cfg.WebSocket.AllowHTTP2RFC8441 && !cfg.HTTP2.Enabled {
		return fmt.Errorf("%w: websocket HTTP/2 RFC8441 requires http2.enabled=true", ErrInvalidConfig)
	}
	return nil
}
