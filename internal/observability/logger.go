package observability

import (
	"fmt"

	"falafel/internal/logging"
)

type LogSink struct {
	logger *logging.Logger
}

func NewLogSink(logger *logging.Logger) *LogSink {
	return &LogSink{logger: logger}
}

func (s *LogSink) Emit(e Event) {
	if s == nil || s.logger == nil {
		return
	}
	fields := map[string]any{
		"event_code": e.Code,
		"component":  e.Component,
	}
	for k, v := range e.Fields {
		fields[k] = v
	}
	msg := e.Message
	if msg == "" {
		msg = fmt.Sprintf("%s.%s", e.Component, e.Code)
	}
	switch e.Level {
	case LevelDebug:
		s.logger.Debug(msg, fields)
	case LevelWarn:
		s.logger.Warn(msg, fields)
	case LevelError:
		s.logger.Error(msg, fields)
	default:
		s.logger.Info(msg, fields)
	}
}
