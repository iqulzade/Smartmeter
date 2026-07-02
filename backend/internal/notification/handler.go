package notification

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/platform/web"
)

type Handler struct {
	svc   *Service
	audit *audit.Recorder
	log   *slog.Logger
}

func NewHandler(svc *Service, rec *audit.Recorder, log *slog.Logger) *Handler {
	return &Handler{svc: svc, audit: rec, log: log}
}

// callerID extracts and parses the authenticated user id.
func callerID(c *fiber.Ctx) (uuid.UUID, bool) {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(claims.UserID)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

// List godoc
// @Summary      List my notifications (with unread count)
// @Tags         notification
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} ListResponse
// @Router       /notifications [get]
func (h *Handler) List(c *fiber.Ctx) error {
	userID, ok := callerID(c)
	if !ok {
		return web.Unauthorized(c)
	}
	ctx := c.UserContext()

	items, err := h.svc.List(ctx, userID)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	unread, err := h.svc.UnreadCount(ctx, userID)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(ListResponse{Notifications: items, Unread: unread})
}

// UnreadCount godoc
// @Summary      Unread notification count (badge)
// @Tags         notification
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} UnreadResponse
// @Router       /notifications/unread-count [get]
func (h *Handler) UnreadCount(c *fiber.Ctx) error {
	userID, ok := callerID(c)
	if !ok {
		return web.Unauthorized(c)
	}
	n, err := h.svc.UnreadCount(c.UserContext(), userID)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(UnreadResponse{Unread: n})
}

// MarkRead godoc
// @Summary      Mark a notification read
// @Tags         notification
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Notification ID"
// @Success      200 {object} web.MessageResponse
// @Failure      404 {object} web.ErrorResponse
// @Router       /notifications/{id}/read [post]
func (h *Handler) MarkRead(c *fiber.Ctx) error {
	userID, ok := callerID(c)
	if !ok {
		return web.Unauthorized(c)
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_id", "Geçersiz bildirim kimliği")
	}
	err = h.svc.MarkRead(c.UserContext(), userID, id)
	if errors.Is(err, ErrNotFound) {
		return web.Error(c, fiber.StatusNotFound, "not_found", "Bildirim bulunamadı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(web.MessageResponse{Message: "Bildirim okundu olarak işaretlendi"})
}

// MarkAllRead godoc
// @Summary      Mark all notifications read
// @Tags         notification
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} web.MessageResponse
// @Router       /notifications/read-all [post]
func (h *Handler) MarkAllRead(c *fiber.Ctx) error {
	userID, ok := callerID(c)
	if !ok {
		return web.Unauthorized(c)
	}
	if err := h.svc.MarkAllRead(c.UserContext(), userID); err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(web.MessageResponse{Message: "Tüm bildirimler okundu olarak işaretlendi"})
}

// RegisterDevice godoc
// @Summary      Register a push device token
// @Tags         notification
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body body RegisterDeviceRequest true "Device token"
// @Success      200 {object} web.MessageResponse
// @Failure      400 {object} web.ErrorResponse
// @Router       /notifications/devices [post]
func (h *Handler) RegisterDevice(c *fiber.Ctx) error {
	userID, ok := callerID(c)
	if !ok {
		return web.Unauthorized(c)
	}
	var req RegisterDeviceRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_body", "Geçersiz istek gövdesi")
	}
	err := h.svc.RegisterDevice(c.UserContext(), userID, req.Token, req.Platform)
	if errors.Is(err, ErrInvalidDevice) {
		return web.Error(c, fiber.StatusBadRequest, "invalid_device", "Geçersiz cihaz bilgisi")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	h.audit.Record(c.UserContext(), userID, "push_device_register", "notification", "Push cihazı kaydedildi", c.IP())
	return c.JSON(web.MessageResponse{Message: "Cihaz kaydedildi"})
}

// UnregisterDevice godoc
// @Summary      Unregister a push device token
// @Tags         notification
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body body RegisterDeviceRequest true "Device token"
// @Success      200 {object} web.MessageResponse
// @Router       /notifications/devices [delete]
func (h *Handler) UnregisterDevice(c *fiber.Ctx) error {
	userID, ok := callerID(c)
	if !ok {
		return web.Unauthorized(c)
	}
	var req RegisterDeviceRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_body", "Geçersiz istek gövdesi")
	}
	if err := h.svc.UnregisterDevice(c.UserContext(), userID, req.Token); err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(web.MessageResponse{Message: "Cihaz kaydı silindi"})
}
