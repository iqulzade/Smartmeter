package logger

import (
	"log/slog"
	"testing"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		in   string
		want slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"DEBUG", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"warning", slog.LevelWarn},
		{"error", slog.LevelError},
		{"  error  ", slog.LevelError},
		{"unknown", slog.LevelInfo},
		{"", slog.LevelInfo},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := parseLevel(tt.in); got != tt.want {
				t.Errorf("parseLevel(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestNew(t *testing.T) {
	if l := New("debug", "development"); l == nil {
		t.Fatal("expected non-nil logger for development")
	}
	if l := New("info", "production"); l == nil {
		t.Fatal("expected non-nil logger for production")
	}
}

func TestSetDefault(t *testing.T) {
	l := New("info", "production")
	SetDefault(l)
	if slog.Default() != l {
		t.Error("SetDefault did not install the logger as default")
	}
}
