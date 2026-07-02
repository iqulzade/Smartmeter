package middleware

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
)

// RateLimit limits requests per client IP within the given window.
func RateLimit(max int, window time.Duration) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   window,
		KeyGenerator: func(c *fiber.Ctx) string { return c.IP() },
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error":   "rate_limit_exceeded",
				"message": "Çok fazla istek gönderildi. Lütfen biraz bekleyin.",
			})
		},
	})
}

// AuthRateLimit is the stricter limit applied to authentication endpoints to
// blunt brute-force and credential-stuffing attempts.
func AuthRateLimit() fiber.Handler {
	return RateLimit(10, time.Minute)
}
