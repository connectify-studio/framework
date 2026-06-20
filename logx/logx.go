// Package logx builds a slog logger that writes JSON records to a connector's
// log file, optionally teeing to stderr when verbose.
package logx

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// Logger wraps an *slog.Logger and the underlying file so callers can close it.
type Logger struct {
	*slog.Logger
	file *os.File
}

// Open creates (or appends to) {logsDir}/{name}.log and returns a JSON logger.
// When verbose is true, records are also written to stderr. The log file is
// created with 0600 permissions.
func Open(logsDir, name string, verbose bool) (*Logger, error) {
	path := filepath.Join(logsDir, name+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	var w io.Writer = f
	level := slog.LevelInfo
	if verbose {
		w = io.MultiWriter(f, os.Stderr)
		level = slog.LevelDebug
	}
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return &Logger{
		Logger: slog.New(handler).With("connector", name),
		file:   f,
	}, nil
}

// Close releases the underlying log file.
func (l *Logger) Close() error {
	if l.file == nil {
		return nil
	}
	return l.file.Close()
}
