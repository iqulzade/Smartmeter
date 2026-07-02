// Package web holds shared HTTP response helpers so every domain returns a
// consistent JSON envelope and never leaks internal error details to clients.
package web

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"
)

// ErrorResponse is the standard error envelope. Error is a stable machine code;
// Message is an optional human-readable (Turkish) text for end users.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

// MessageResponse is a simple success envelope carrying a user-facing message.
type MessageResponse struct {
	Message string `json:"message"`
}

// Error writes a structured error response with the given status and code.
func Error(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(ErrorResponse{Error: code, Message: message})
}

// ServerError logs the underlying cause (which must never reach the client) and
// returns a generic 500 so internals stay private.
func ServerError(c *fiber.Ctx, log *slog.Logger, err error) error {
	requestID, _ := c.Locals("request_id").(string)
	log.Error("internal server error",
		slog.String("request_id", requestID),
		slog.String("path", c.Path()),
		slog.Any("error", err),
	)
	return c.Status(fiber.StatusInternalServerError).JSON(ErrorResponse{Error: "server_error"})
}

// Unauthorized is a convenience for the common 401 case.
func Unauthorized(c *fiber.Ctx) error {
	return Error(c, fiber.StatusUnauthorized, "unauthorized", "")
}
