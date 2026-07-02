// Package logger provides a process-wide structured logger built on log/slog.
// JSON output is used so logs are machine-parseable by aggregation tools.
package logger

import (
	"log/slog"
	"os"
	"strings"
)

// New builds a slog.Logger. The level is parsed from the given string
// ("debug", "info", "warn", "error"); anything else falls back to info.
// In "development" environment a human-readable text handler is used,
// otherwise structured JSON is emitted.
func New(level, environment string) *slog.Logger {
	opts := &slog.HandlerOptions{
		Level:     parseLevel(level),
		AddSource: false,
	}

	var handler slog.Handler
	if strings.EqualFold(environment, "development") {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}

	return slog.New(handler)
}

// SetDefault installs the logger as the package-level default so that
// slog.Info / slog.Error calls anywhere in the codebase are routed to it.
func SetDefault(l *slog.Logger) {
	slog.SetDefault(l)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
