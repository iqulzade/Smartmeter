package config

import (
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

var (
	// ErrInsecureJWTSecret is returned when the default JWT secret is used in production.
	ErrInsecureJWTSecret = errors.New("config: default JWT secret must not be used in production")
	// ErrWeakJWTSecret is returned when the JWT secret is too short to be safe.
	ErrWeakJWTSecret = errors.New("config: JWT secret must be at least 16 characters")
	// ErrMissingPaymentKeys is returned when İyzico credentials are absent in production.
	ErrMissingPaymentKeys = errors.New("config: İyzico API/secret keys are required in production")
)

type Config struct {
	Environment     string
	LogLevel        string
	ServerPort      string
	DatabaseURL     string
	RedisURL        string
	JWTSecret       string
	TOTPIssuer      string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	RateLimitMax    int
	RateLimitWindow time.Duration

	// Payment (İyzico). When the keys are empty the payment service falls back
	// to a mock provider so local dev works without credentials.
	IyzicoAPIKey    string
	IyzicoSecretKey string
	IyzicoBaseURL   string
	// AppBaseURL is the public frontend origin used to redirect the user back
	// after payment; APIBaseURL is the public backend origin İyzico calls back.
	AppBaseURL string
	APIBaseURL string

	// E-Devlet meter-ownership verification. When absent, a mock verifier is
	// used (real e-Devlet Kapısı access is not openly available in Faz 1).
	EdevletAPIURL string
	EdevletAPIKey string

	// Email notifications (SMTP). When SMTPHost is empty, a log-only sender is
	// used so local dev works without a mail server.
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string

	// Push notifications (Firebase Cloud Messaging). When FCMServerKey is empty,
	// a log-only sender is used.
	FCMServerKey string
}

func Load() *Config {
	godotenv.Load()

	return &Config{
		Environment:     getEnv("ENVIRONMENT", "dev"),
		LogLevel:        getEnv("LOG_LEVEL", "info"),
		ServerPort:      getEnv("SERVER_PORT", "8080"),
		DatabaseURL:     getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/smartmeter_db?sslmode=disable"),
		RedisURL:        getEnv("REDIS_URL", "redis://localhost:6379"),
		JWTSecret:       getEnv("JWT_SECRET", "change-me-in-production"),
		TOTPIssuer:      getEnv("TOTP_ISSUER", "SmartMeter"),
		AccessTokenTTL:  getDurationEnv("ACCESS_TOKEN_TTL_MINUTES", 15) * time.Minute,
		RefreshTokenTTL: getDurationEnv("REFRESH_TOKEN_TTL_HOURS", 168) * time.Hour,
		RateLimitMax:    getIntEnv("RATE_LIMIT_MAX", 60),
		RateLimitWindow: getDurationEnv("RATE_LIMIT_WINDOW_SECONDS", 60) * time.Second,

		IyzicoAPIKey:    getEnv("IYZICO_API_KEY", ""),
		IyzicoSecretKey: getEnv("IYZICO_SECRET_KEY", ""),
		IyzicoBaseURL:   getEnv("IYZICO_BASE_URL", "https://sandbox-api.iyzipay.com"),
		AppBaseURL:      getEnv("APP_BASE_URL", "http://localhost:3000"),
		APIBaseURL:      getEnv("API_BASE_URL", "http://localhost:8080"),

		EdevletAPIURL: getEnv("EDEVLET_API_URL", ""),
		EdevletAPIKey: getEnv("EDEVLET_API_KEY", ""),

		SMTPHost:     getEnv("SMTP_HOST", ""),
		SMTPPort:     getIntEnv("SMTP_PORT", 587),
		SMTPUsername: getEnv("SMTP_USERNAME", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", "SmartMeter <no-reply@smartmeter.local>"),

		FCMServerKey: getEnv("FCM_SERVER_KEY", ""),
	}
}

// PaymentsConfigured reports whether real İyzico credentials are present. When
// false the payment service uses the mock provider (local dev / tests).
func (c *Config) PaymentsConfigured() bool {
	return c.IyzicoAPIKey != "" && c.IyzicoSecretKey != ""
}

// EdevletConfigured reports whether real E-Devlet credentials are present. When
// false a mock verifier is used (real API access is out of scope for Faz 1).
func (c *Config) EdevletConfigured() bool {
	return c.EdevletAPIURL != "" && c.EdevletAPIKey != ""
}

// EmailConfigured reports whether an SMTP host is set. When false the
// notification service uses a log-only email sender (local dev / tests).
func (c *Config) EmailConfigured() bool {
	return c.SMTPHost != ""
}

// PushConfigured reports whether an FCM server key is set. When false the
// notification service uses a log-only push sender.
func (c *Config) PushConfigured() bool {
	return c.FCMServerKey != ""
}

// Validate ensures critical configuration is safe for the target environment.
// It returns an error rather than panicking so the caller controls shutdown.
func (c *Config) Validate() error {
	if c.IsProduction() && c.JWTSecret == "change-me-in-production" {
		return ErrInsecureJWTSecret
	}
	if len(c.JWTSecret) < 16 {
		return ErrWeakJWTSecret
	}
	if c.IsProduction() && !c.PaymentsConfigured() {
		return ErrMissingPaymentKeys
	}
	return nil
}

// IsProduction reports whether the service runs in a production-like environment.
func (c *Config) IsProduction() bool {
	return c.Environment == "prod"
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getDurationEnv(key string, fallback int) time.Duration {
	return time.Duration(getIntEnv(key, fallback))
}
