package observability

import "time"

type Level string

const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

type Event struct {
	Time      time.Time         `json:"time"`
	Level     Level             `json:"level"`
	Component string            `json:"component"`
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
}

func NewEvent(level Level, component, code, message string, fields map[string]string) Event {
	out := Event{
		Time:      time.Now().UTC(),
		Level:     level,
		Component: component,
		Code:      code,
		Message:   message,
	}
	if len(fields) > 0 {
		out.Fields = make(map[string]string, len(fields))
		for k, v := range fields {
			out.Fields[k] = v
		}
	}
	return out
}
