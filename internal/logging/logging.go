// Package logging provides a structured logger used throughout Falafel.
//
// The logger is small on purpose. It guarantees three things:
//
//  1. Every field whose key matches a sensitive pattern is redacted, even
//     when the caller forgets to wrap the value in a Secret.
//  2. Any value that is a fmt.Stringer (such as secrets.Secret) is rendered
//     via its String() method, which itself returns [REDACTED] for secrets.
//  3. Logging never panics on nil maps or unusual types.
package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Level mirrors the standard severity levels.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

// ParseLevel converts a textual level into the matching constant.
// Unknown or empty input maps to LevelInfo.
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return LevelDebug
	case "warn", "warning":
		return LevelWarn
	case "error", "err":
		return LevelError
	default:
		return LevelInfo
	}
}

// Logger is the public type. It is safe for concurrent use.
type Logger struct {
	mu      sync.Mutex
	out     io.Writer
	level   Level
	json    bool
	service string
	fields  map[string]any
}

// New constructs a logger. Passing nil for out routes to os.Stdout.
func New(service string, level Level, jsonOut bool, out io.Writer) *Logger {
	if out == nil {
		out = os.Stdout
	}
	return &Logger{
		out:     out,
		level:   level,
		json:    jsonOut,
		service: service,
		fields:  make(map[string]any),
	}
}

// WithFields returns a child logger that always emits the given fields.
func (l *Logger) WithFields(kv map[string]any) *Logger {
	child := &Logger{
		out:     l.out,
		level:   l.level,
		json:    l.json,
		service: l.service,
		fields:  make(map[string]any, len(l.fields)+len(kv)),
	}
	for k, v := range l.fields {
		child.fields[k] = v
	}
	for k, v := range kv {
		child.fields[k] = v
	}
	return child
}

// sensitiveKeys lists fragments matched case-insensitively against field
// keys. Any field whose key contains one of these fragments is redacted.
// The list is small and explicit; do not extend it without review.
var sensitiveKeys = []string{
	"secret",
	"token",
	"key",
	"uuid",
	"short_id",
	"shortid",
	"password",
	"authorization",
	"auth",
	"replay",
	"finalizer",
	"edge_route",
	"edge_hint",
	"postchi_secret",
	"target",
	"target_host",
	"target_port",
	"sni",
	"host",
	"hostname",
}

// isSensitive returns whether a field key matches a redacted fragment.
func isSensitive(key string) bool {
	lc := strings.ToLower(key)
	for _, frag := range sensitiveKeys {
		if strings.Contains(lc, frag) {
			return true
		}
	}
	return false
}

// renderValue applies value-level safety to a single field value.
// secrets.Secret types are stringified via their Stringer (=> [REDACTED]).
// Errors are rendered as Error(); other types use fmt.Sprint.
func renderValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case fmt.Stringer:
		return t.String()
	case error:
		return t.Error()
	default:
		return fmt.Sprint(v)
	}
}

// emit is the single render path. It applies key-based redaction first and
// value-level rendering second so a Secret remains redacted even when its
// surrounding key looks benign.
func (l *Logger) emit(lvl Level, msg string, kv map[string]any) {
	if lvl < l.level {
		return
	}
	merged := make(map[string]string, len(l.fields)+len(kv))
	for k, v := range l.fields {
		if isSensitive(k) {
			merged[k] = "[REDACTED]"
			continue
		}
		merged[k] = renderValue(v)
	}
	for k, v := range kv {
		if isSensitive(k) {
			merged[k] = "[REDACTED]"
			continue
		}
		merged[k] = renderValue(v)
	}
	level := levelName(lvl)
	timestamp := time.Now().UTC().Format(time.RFC3339Nano)

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.json {
		entry := map[string]string{
			"ts":      timestamp,
			"level":   level,
			"service": l.service,
			"msg":     msg,
		}
		for k, v := range merged {
			if _, taken := entry[k]; taken {
				k = "f_" + k
			}
			entry[k] = v
		}
		buf, err := json.Marshal(entry)
		if err == nil {
			_, _ = l.out.Write(append(buf, '\n'))
		}
		return
	}
	var b strings.Builder
	b.WriteString(timestamp)
	b.WriteString(" [")
	b.WriteString(level)
	b.WriteString("] ")
	b.WriteString(l.service)
	b.WriteString(": ")
	b.WriteString(msg)
	for k, v := range merged {
		b.WriteString(" ")
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(v)
	}
	b.WriteByte('\n')
	_, _ = l.out.Write([]byte(b.String()))
}

func levelName(l Level) string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "INFO"
	}
}

func (l *Logger) Debug(msg string, kv map[string]any) { l.emit(LevelDebug, msg, kv) }
func (l *Logger) Info(msg string, kv map[string]any)  { l.emit(LevelInfo, msg, kv) }
func (l *Logger) Warn(msg string, kv map[string]any)  { l.emit(LevelWarn, msg, kv) }
func (l *Logger) Error(msg string, kv map[string]any) { l.emit(LevelError, msg, kv) }
