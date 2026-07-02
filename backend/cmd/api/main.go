// SmartMeter API — Phase 1 (auth, RBAC, subscriptions).
//
// @title                      SmartMeter API
// @version                    1.0
// @description                Türkiye pazarına yönelik akıllı sayaç yönetim platformu API'si.
// @BasePath                   /api/v1
// @securityDefinitions.apikey BearerAuth
// @in                         header
// @name                       Authorization
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/smartmeter/backend/internal/auth"
	"github.com/smartmeter/backend/internal/buildinfo"
	"github.com/smartmeter/backend/internal/invoice"
	"github.com/smartmeter/backend/internal/meter"
	"github.com/smartmeter/backend/internal/notification"
	"github.com/smartmeter/backend/internal/payment"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/config"
	"github.com/smartmeter/backend/internal/platform/database"
	"github.com/smartmeter/backend/internal/platform/edevlet"
	"github.com/smartmeter/backend/internal/platform/email"
	"github.com/smartmeter/backend/internal/platform/iyzico"
	"github.com/smartmeter/backend/internal/platform/logger"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/platform/push"
	"github.com/smartmeter/backend/internal/subscription"
	"github.com/smartmeter/backend/internal/user"
)

func main() {
	cfg := config.Load()

	log := logger.New(cfg.LogLevel, cfg.Environment)
	logger.SetDefault(log)

	if err := cfg.Validate(); err != nil {
		log.Error("invalid configuration", slog.Any("error", err))
		os.Exit(1)
	}

	db, err := database.NewPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect to PostgreSQL/TimescaleDB", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()
	log.Info("connected to PostgreSQL/TimescaleDB")

	// Redis is not yet used by any feature; a failure should not block startup.
	// Degrade gracefully and warn so local dev works without Redis running.
	if redisClient, err := database.NewRedis(cfg.RedisURL); err != nil {
		log.Warn("Redis unavailable, continuing without it", slog.Any("error", err))
	} else {
		defer redisClient.Close()
		log.Info("connected to Redis")
	}

	if err := database.RunMigrations(db, "migrations"); err != nil {
		log.Error("migration failed", slog.Any("error", err))
		os.Exit(1)
	}

	// Wire dependencies (constructor injection, no global state).
	recorder := audit.NewRecorder(db, log)
	subsService := subscription.NewService(db, log)

	// Notification delivery channels: real SMTP/FCM when configured, otherwise
	// log-only senders so local dev works without a mail server or FCM key.
	var emailSender email.Sender
	if cfg.EmailConfigured() {
		emailSender = email.NewSMTPSender(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom)
		log.Info("notifications: SMTP email sender enabled", slog.String("host", cfg.SMTPHost))
	} else {
		emailSender = email.NewLogSender(log)
		log.Warn("notifications: SMTP not configured, using log-only email sender (dev only)")
	}
	var pushSender push.Sender
	if cfg.PushConfigured() {
		pushSender = push.NewFCMSender(cfg.FCMServerKey)
		log.Info("notifications: FCM push sender enabled")
	} else {
		pushSender = push.NewLogSender(log)
		log.Warn("notifications: FCM key absent, using log-only push sender (dev only)")
	}
	notificationService := notification.NewService(db, emailSender, pushSender, log)
	notificationHandler := notification.NewHandler(notificationService, recorder, log)
	authService := auth.NewService(db, cfg, log, subsService)
	authHandler := auth.NewHandler(authService, recorder, log)
	userService := user.NewService(db, log)
	userHandler := user.NewHandler(userService, subsService, recorder, log)
	meterService := meter.NewService(db, log)
	// Ownership verifier: real E-Devlet when configured, otherwise a mock.
	var verifier meter.OwnershipVerifier
	if cfg.EdevletConfigured() {
		verifier = meter.NewEdevletVerifier(edevlet.New(cfg.EdevletAPIURL, cfg.EdevletAPIKey))
		log.Info("edevlet: verifier enabled", slog.String("base_url", cfg.EdevletAPIURL))
	} else {
		verifier = meter.NewMockVerifier()
		log.Warn("edevlet: keys absent, using mock ownership verifier (dev only)")
	}
	meterHandler := meter.NewHandler(meterService, recorder, verifier, notificationService, log)
	invoiceService := invoice.NewService(db, log)
	invoiceHandler := invoice.NewHandler(invoiceService, log)

	// Payment provider: real İyzico when credentials are present, otherwise a
	// mock that auto-approves so local dev works without keys.
	var paymentProvider payment.Provider
	if cfg.PaymentsConfigured() {
		paymentProvider = payment.NewIyzicoProvider(iyzico.New(cfg.IyzicoAPIKey, cfg.IyzicoSecretKey, cfg.IyzicoBaseURL))
		log.Info("payments: İyzico provider enabled", slog.String("base_url", cfg.IyzicoBaseURL))
	} else {
		paymentProvider = payment.NewMockProvider()
		log.Warn("payments: İyzico keys absent, using mock provider (dev only)")
	}
	callbackURL := cfg.APIBaseURL + "/api/v1/payments/iyzico/callback"
	paymentService := payment.NewService(db, invoiceService, subsService, paymentProvider, callbackURL, notificationService, log)
	paymentHandler := payment.NewHandler(paymentService, cfg.AppBaseURL, recorder, log)

	app := fiber.New(fiber.Config{
		AppName:               buildinfo.AppName,
		ServerHeader:          buildinfo.AppName,
		DisableStartupMessage: true,
		ErrorHandler:          newErrorHandler(log),
	})

	app.Use(middleware.RequestID())
	app.Use(recover.New())
	app.Use(middleware.RequestLogger(log))
	app.Use(cors.New(cors.Config{
		AllowOrigins: "http://localhost:3000",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization, X-Request-ID",
		AllowMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	}))
	app.Use(middleware.RateLimit(cfg.RateLimitMax, cfg.RateLimitWindow))

	registerSystemRoutes(app)
	registerSwagger(app)
	registerAPIRoutes(app, cfg, authHandler, userHandler, meterHandler, invoiceHandler, paymentHandler, notificationHandler)

	go func() {
		if err := app.Listen(":" + cfg.ServerPort); err != nil {
			log.Error("server stopped unexpectedly", slog.Any("error", err))
			os.Exit(1)
		}
	}()
	log.Info("server started",
		slog.String("app", buildinfo.AppName),
		slog.String("version", buildinfo.Version),
		slog.String("port", cfg.ServerPort),
		slog.String("env", cfg.Environment),
	)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("shutting down gracefully")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.ShutdownWithContext(ctx); err != nil {
		log.Error("graceful shutdown failed", slog.Any("error", err))
	}
}

func newErrorHandler(log *slog.Logger) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		code := fiber.StatusInternalServerError
		message := ""
		if e, ok := err.(*fiber.Error); ok {
			code = e.Code
			message = e.Message
		}
		// 5xx: never leak internals to the client; log the real cause.
		if code >= 500 {
			log.Error("unhandled error",
				slog.String("path", c.Path()),
				slog.Int("status", code),
				slog.Any("error", err),
			)
			return c.Status(code).JSON(fiber.Map{"error": "server_error"})
		}
		// 4xx: return a stable error code (e.g. not_found) plus the detail.
		return c.Status(code).JSON(fiber.Map{"error": errorCode(code), "message": message})
	}
}

// errorCode maps an HTTP status to a stable machine-readable error slug.
func errorCode(status int) string {
	switch status {
	case fiber.StatusNotFound:
		return "not_found"
	case fiber.StatusMethodNotAllowed:
		return "method_not_allowed"
	case fiber.StatusUnauthorized:
		return "unauthorized"
	case fiber.StatusForbidden:
		return "forbidden"
	case fiber.StatusBadRequest:
		return "bad_request"
	default:
		return "request_error"
	}
}
