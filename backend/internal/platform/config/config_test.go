package config

import (
	"errors"
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	for _, k := range []string{"ENVIRONMENT", "LOG_LEVEL", "SERVER_PORT", "JWT_SECRET", "RATE_LIMIT_MAX"} {
		t.Setenv(k, "")
	}

	cfg := Load()

	if cfg.ServerPort != "8080" {
		t.Errorf("expected default port 8080, got %q", cfg.ServerPort)
	}
	if cfg.Environment != "dev" {
		t.Errorf("expected default environment dev, got %q", cfg.Environment)
	}
	if cfg.AccessTokenTTL != 15*time.Minute {
		t.Errorf("expected access TTL 15m, got %v", cfg.AccessTokenTTL)
	}
	if cfg.RateLimitMax != 60 {
		t.Errorf("expected default rate limit 60, got %d", cfg.RateLimitMax)
	}
}

func TestLoad_FromEnv(t *testing.T) {
	t.Setenv("SERVER_PORT", "9000")
	t.Setenv("ENVIRONMENT", "prod")
	t.Setenv("ACCESS_TOKEN_TTL_MINUTES", "30")
	t.Setenv("RATE_LIMIT_MAX", "100")

	cfg := Load()

	if cfg.ServerPort != "9000" {
		t.Errorf("expected port 9000, got %q", cfg.ServerPort)
	}
	if cfg.AccessTokenTTL != 30*time.Minute {
		t.Errorf("expected 30m TTL, got %v", cfg.AccessTokenTTL)
	}
	if cfg.RateLimitMax != 100 {
		t.Errorf("expected rate limit 100, got %d", cfg.RateLimitMax)
	}
}

func TestLoad_InvalidIntFallsBack(t *testing.T) {
	t.Setenv("RATE_LIMIT_MAX", "not-a-number")
	if cfg := Load(); cfg.RateLimitMax != 60 {
		t.Errorf("expected fallback 60, got %d", cfg.RateLimitMax)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{"prod default secret rejected", Config{Environment: "prod", JWTSecret: "change-me-in-production"}, ErrInsecureJWTSecret},
		{"short secret rejected", Config{Environment: "dev", JWTSecret: "short"}, ErrWeakJWTSecret},
		{"prod without payment keys rejected", Config{Environment: "prod", JWTSecret: "a-sufficiently-long-secret-value"}, ErrMissingPaymentKeys},
		{"dev without payment keys passes", Config{Environment: "dev", JWTSecret: "a-sufficiently-long-secret-value"}, nil},
		{"valid prod with payment keys passes", Config{Environment: "prod", JWTSecret: "a-sufficiently-long-secret-value", IyzicoAPIKey: "k", IyzicoSecretKey: "s"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.cfg.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoad_PaymentDefaults(t *testing.T) {
	for _, k := range []string{"IYZICO_API_KEY", "IYZICO_SECRET_KEY", "IYZICO_BASE_URL", "APP_BASE_URL", "API_BASE_URL"} {
		t.Setenv(k, "")
	}
	cfg := Load()
	if cfg.IyzicoBaseURL != "https://sandbox-api.iyzipay.com" {
		t.Errorf("expected sandbox base url default, got %q", cfg.IyzicoBaseURL)
	}
	if cfg.AppBaseURL != "http://localhost:3000" || cfg.APIBaseURL != "http://localhost:8080" {
		t.Errorf("unexpected base url defaults: app=%q api=%q", cfg.AppBaseURL, cfg.APIBaseURL)
	}
	if cfg.PaymentsConfigured() {
		t.Error("expected PaymentsConfigured false when keys are empty")
	}
}

func TestPaymentsConfigured(t *testing.T) {
	if !(&Config{IyzicoAPIKey: "k", IyzicoSecretKey: "s"}).PaymentsConfigured() {
		t.Error("expected configured true when both keys set")
	}
	if (&Config{IyzicoAPIKey: "k"}).PaymentsConfigured() {
		t.Error("expected configured false when secret missing")
	}
}

func TestIsProduction(t *testing.T) {
	if !(&Config{Environment: "prod"}).IsProduction() {
		t.Error("expected IsProduction true for prod")
	}
	if (&Config{Environment: "dev"}).IsProduction() {
		t.Error("expected IsProduction false for dev")
	}
}
