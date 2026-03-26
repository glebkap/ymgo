// Package log provides a logging interface and implementations for ymgo.
// The Logger interface is adapted from gopkg/log with Fields redefined as
// map[string]any to avoid external dependencies.
package log

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Fields represents structured logging fields.
type Fields = map[string]any

// Level represents the severity of a log message.
type Level string

const (
	DEBUG   Level = "debug"
	INFO    Level = "info"
	WARNING Level = "warning"
	ERROR   Level = "error"
)

// Logger is the logging interface used by ymgo.
// Adapted from gopkg/log with Fields = map[string]any instead of logrus.Fields.
type Logger interface {
	Debug(message string, fields ...Fields)
	Info(message string, fields ...Fields)
	Warning(message string, fields ...Fields)
	Error(message string, fields ...Fields)
	WithFields(fields ...Fields) Logger
}

// NopLogger is a no-op Logger that discards all log messages.
// It is used as the default logger when none is provided.
type NopLogger struct{}

func (NopLogger) Debug(string, ...Fields)        {}
func (NopLogger) Info(string, ...Fields)          {}
func (NopLogger) Warning(string, ...Fields)       {}
func (NopLogger) Error(string, ...Fields)         {}
func (n NopLogger) WithFields(...Fields) Logger   { return n }

// WriterLogger is a simple Logger implementation that writes JSON-like log
// lines to an io.Writer. It is safe for concurrent use.
type WriterLogger struct {
	mu     sync.Mutex
	writer io.Writer
	level  Level
	fields Fields
}

// NewWriterLogger creates a WriterLogger that writes to w at the given level.
// If w is nil, os.Stdout is used. If level is empty, INFO is used.
func NewWriterLogger(w io.Writer, level Level) *WriterLogger {
	if w == nil {
		w = os.Stdout
	}
	if level == "" {
		level = INFO
	}
	return &WriterLogger{
		writer: w,
		level:  level,
	}
}

func (l *WriterLogger) Debug(message string, fields ...Fields) {
	if levelOrder(l.level) <= levelOrder(DEBUG) {
		l.log(DEBUG, message, fields)
	}
}

func (l *WriterLogger) Info(message string, fields ...Fields) {
	if levelOrder(l.level) <= levelOrder(INFO) {
		l.log(INFO, message, fields)
	}
}

func (l *WriterLogger) Warning(message string, fields ...Fields) {
	if levelOrder(l.level) <= levelOrder(WARNING) {
		l.log(WARNING, message, fields)
	}
}

func (l *WriterLogger) Error(message string, fields ...Fields) {
	if levelOrder(l.level) <= levelOrder(ERROR) {
		l.log(ERROR, message, fields)
	}
}

// WithFields returns a new WriterLogger with the given fields merged in.
func (l *WriterLogger) WithFields(fields ...Fields) Logger {
	merged := make(Fields, len(l.fields))
	for k, v := range l.fields {
		merged[k] = v
	}
	for _, f := range fields {
		for k, v := range f {
			merged[k] = v
		}
	}
	return &WriterLogger{
		writer: l.writer,
		level:  l.level,
		fields: merged,
	}
}

func (l *WriterLogger) log(lvl Level, message string, extraFields []Fields) {
	merged := make(Fields, len(l.fields)+4)
	for k, v := range l.fields {
		merged[k] = v
	}
	for _, f := range extraFields {
		for k, v := range f {
			merged[k] = v
		}
	}

	var b strings.Builder
	b.WriteString(`{"time":"`)
	b.WriteString(time.Now().UTC().Format(time.RFC3339))
	b.WriteString(`","level":"`)
	b.WriteString(string(lvl))
	b.WriteString(`","msg":"`)
	b.WriteString(escapeJSON(message))
	b.WriteString(`"`)
	for k, v := range merged {
		b.WriteString(`,"`)
		b.WriteString(escapeJSON(k))
		b.WriteString(`":"`)
		b.WriteString(escapeJSON(fmt.Sprintf("%v", v)))
		b.WriteString(`"`)
	}
	b.WriteString("}\n")

	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = io.WriteString(l.writer, b.String())
}

func escapeJSON(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func levelOrder(l Level) int {
	switch l {
	case DEBUG:
		return 0
	case INFO:
		return 1
	case WARNING:
		return 2
	case ERROR:
		return 3
	default:
		return 1
	}
}

// Err returns a Fields with the "err" key set to the given error.
func Err(err error) Fields {
	return Fields{"err": err}
}

// Component returns a Fields with the "component" key set.
func Component(name string) Fields {
	return Fields{"component": name}
}
