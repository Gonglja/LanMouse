// Package logging provides a small, concurrency-safe logger with optional file output.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Logger wraps slog.Logger and supports runtime level changes.
type Logger struct {
	mu    sync.RWMutex
	level slog.LevelVar
	text  *slog.Logger
	file  *os.File
	buf   *Buffer
}

// Buffer is a bounded in-memory log sink for the MyGo management UI.
type Buffer struct {
	mu    sync.RWMutex
	limit int
	lines []string
	part  string
}

// NewBuffer creates a ring buffer retaining up to limit lines.
func NewBuffer(limit int) *Buffer {
	if limit <= 0 {
		limit = 1000
	}
	return &Buffer{limit: limit}
}

// Write implements io.Writer and splits writes into lines.
func (b *Buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.part + string(p)
	parts := strings.Split(s, "\n")
	b.part = parts[len(parts)-1]
	for _, line := range parts[:len(parts)-1] {
		if line == "" {
			continue
		}
		b.lines = append(b.lines, line)
	}
	if len(b.lines) > b.limit {
		b.lines = append([]string(nil), b.lines[len(b.lines)-b.limit:]...)
	}
	return len(p), nil
}

// String returns the buffered lines joined by newlines.
func (b *Buffer) String() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := strings.Join(b.lines, "\n")
	if b.part != "" {
		if out != "" {
			out += "\n"
		}
		out += b.part
	}
	return out
}

// Clear removes buffered lines.
func (b *Buffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = nil
	b.part = ""
}

// New creates a logger writing to stderr and optionally a file.
func New(level string, logPath string) *Logger { return NewWithBuffer(level, logPath, nil) }

// NewWithBuffer creates a logger that also writes to an in-memory ring buffer.
func NewWithBuffer(level string, logPath string, buf *Buffer) *Logger {
	l := &Logger{buf: buf}
	l.level.Set(ParseLevel(level))
	var writers []io.Writer
	writers = append(writers, os.Stderr)
	if buf != nil {
		writers = append(writers, buf)
	}
	if logPath != "" {
		if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err == nil {
			if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				l.file = f
				writers = append(writers, f)
			}
		}
	}
	handler := slog.NewTextHandler(fanout(writers), &slog.HandlerOptions{
		Level: &l.level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				a.Key = "time"
			}
			return a
		},
	})
	l.text = slog.New(handler)
	return l
}

// fanout writes to every sink, ignoring individual failures so a broken sink
// (for example stderr in a windowed GUI process) cannot starve the others.
type fanout []io.Writer

func (w fanout) Write(p []byte) (int, error) {
	for _, sink := range w {
		if sink != nil {
			_, _ = sink.Write(p)
		}
	}
	return len(p), nil
}

// ParseLevel accepts protocol-style and slog level names.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug", "verbose":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error", "critical", "crit":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// SetLevel changes the minimum level at runtime.
func (l *Logger) SetLevel(s string) { l.level.Set(ParseLevel(s)) }

// Enabled implements slog.Leveler.
func (l *Logger) Enabled(_ context.Context, level slog.Level) bool { return level >= l.level.Level() }

// Debug logs at debug level.
func (l *Logger) Debug(msg string, args ...any) { l.text.Debug(msg, args...) }

// Info logs at info level.
func (l *Logger) Info(msg string, args ...any) { l.text.Info(msg, args...) }

// Warn logs at warning level.
func (l *Logger) Warn(msg string, args ...any) { l.text.Warn(msg, args...) }

// Error logs at error level.
func (l *Logger) Error(msg string, args ...any) { l.text.Error(msg, args...) }

// Printf preserves the classic printf-style call sites.
func (l *Logger) Printf(format string, args ...any) { l.Info(fmt.Sprintf(format, args...)) }

// Close closes the optional log file.
func (l *Logger) Close() error {
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}

// Default returns a stderr logger for package-level fallbacks.
func Default() *Logger { return New("info", "") }
