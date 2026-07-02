package user

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/platform/web"
	"github.com/smartmeter/backend/internal/subscription"
)

type Handler struct {
	svc   *Service
	subs  *subscription.Service
	audit *audit.Recorder
	log   *slog.Logger
}

func NewHandler(svc *Service, subs *subscription.Service, rec *audit.Recorder, log *slog.Logger) *Handler {
	return &Handler{svc: svc, subs: subs, audit: rec, log: log}
}

// Me godoc
// @Summary      Current user profile
// @Tags         user
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} models.User
// @Router       /me [get]
func (h *Handler) Me(c *fiber.Ctx) error {
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}
	u, err := h.svc.GetByID(c.UserContext(), userID)
	if errors.Is(err, ErrNotFound) {
		return web.Error(c, fiber.StatusNotFound, "not_found", "Kullanıcı bulunamadı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(u)
}

// UpdateProfile godoc
// @Summary      Update profile
// @Tags         user
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body UpdateProfileRequest true "Profile fields"
// @Success      200 {object} models.User
// @Failure      400 {object} web.ErrorResponse
// @Router       /me [patch]
func (h *Handler) UpdateProfile(c *fiber.Ctx) error {
	ctx := c.UserContext()
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	var req UpdateProfileRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	req.FullName = strings.TrimSpace(req.FullName)
	req.Phone = strings.TrimSpace(req.Phone)
	if len(req.FullName) < 2 {
		return web.Error(c, fiber.StatusBadRequest, "invalid_name", "Ad soyad en az 2 karakter olmalı")
	}

	u, err := h.svc.UpdateProfile(ctx, userID, req.FullName, req.Phone)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	h.audit.Record(ctx, userID, "update_profile", "user", "Profil güncellendi", c.IP())
	return c.JSON(u)
}

// GetSubscription godoc
// @Summary      Current subscription & features
// @Tags         user
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} SubscriptionResponse
// @Router       /me/subscription [get]
func (h *Handler) GetSubscription(c *fiber.Ctx) error {
	ctx := c.UserContext()
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	sub, err := h.subs.GetActive(ctx, userID)
	if errors.Is(err, subscription.ErrNotFound) {
		return web.Error(c, fiber.StatusNotFound, "no_subscription", "Aktif abonelik bulunamadı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(SubscriptionResponse{Subscription: sub, Features: models.FeaturesForPlan(sub.Plan)})
}

// RequestDeletion godoc
// @Summary      Request KVKK account deletion
// @Description  Deactivates the account immediately; personal data is purged within 30 days.
// @Tags         user
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} web.MessageResponse
// @Router       /me [delete]
func (h *Handler) RequestDeletion(c *fiber.Ctx) error {
	ctx := c.UserContext()
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	if err := h.svc.RequestDeletion(ctx, userID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return web.Error(c, fiber.StatusConflict, "already_requested", "Hesap silme talebi zaten mevcut veya kullanıcı yok")
		}
		return web.ServerError(c, h.log, err)
	}
	h.audit.Record(ctx, userID, "request_deletion", "user", "KVKK hesap silme talebi", c.IP())
	return c.JSON(web.MessageResponse{Message: "Hesap silme talebiniz alındı. Kişisel verileriniz 30 gün içinde silinecektir."})
}

// ListUsers godoc
// @Summary      List users (admin)
// @Tags         admin
// @Produce      json
// @Security     BearerAuth
// @Param        limit  query int false "Page size (max 100)"
// @Param        offset query int false "Offset"
// @Success      200 {object} UserListResponse
// @Router       /admin/users [get]
func (h *Handler) ListUsers(c *fiber.Ctx) error {
	ctx := c.UserContext()
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))

	users, total, err := h.svc.List(ctx, limit, offset)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(UserListResponse{Users: users, Total: total, Limit: limit, Offset: offset})
}

// GetUser godoc
// @Summary      Get a user by id (admin)
// @Tags         admin
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "User ID"
// @Success      200 {object} models.User
// @Failure      404 {object} web.ErrorResponse
// @Router       /admin/users/{id} [get]
func (h *Handler) GetUser(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_id", "Geçersiz kullanıcı kimliği")
	}
	u, err := h.svc.GetByID(c.UserContext(), id)
	if errors.Is(err, ErrNotFound) {
		return web.Error(c, fiber.StatusNotFound, "not_found", "Kullanıcı bulunamadı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(u)
}

// UpdateRole godoc
// @Summary      Change a user's role (admin)
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "User ID"
// @Param        request body UpdateRoleRequest true "New role"
// @Success      200 {object} web.MessageResponse
// @Failure      400 {object} web.ErrorResponse
// @Router       /admin/users/{id}/role [patch]
func (h *Handler) UpdateRole(c *fiber.Ctx) error {
	ctx := c.UserContext()
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_id", "Geçersiz kullanıcı kimliği")
	}

	var req UpdateRoleRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	if err := h.svc.UpdateRole(ctx, id, req.Role); err != nil {
		switch {
		case errors.Is(err, ErrInvalidRole):
			return web.Error(c, fiber.StatusBadRequest, "invalid_role", "Geçersiz rol")
		case errors.Is(err, ErrNotFound):
			return web.Error(c, fiber.StatusNotFound, "not_found", "Kullanıcı bulunamadı")
		default:
			return web.ServerError(c, h.log, err)
		}
	}
	h.audit.Record(ctx, h.actorID(c), "admin_update_role", "user", "Rol değiştirildi: "+id.String()+" -> "+string(req.Role), c.IP())
	return c.JSON(web.MessageResponse{Message: "Kullanıcı rolü güncellendi"})
}

// UpdateStatus godoc
// @Summary      Activate/deactivate a user (admin)
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "User ID"
// @Param        request body UpdateStatusRequest true "Active flag"
// @Success      200 {object} web.MessageResponse
// @Router       /admin/users/{id}/status [patch]
func (h *Handler) UpdateStatus(c *fiber.Ctx) error {
	ctx := c.UserContext()
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_id", "Geçersiz kullanıcı kimliği")
	}

	var req UpdateStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	if err := h.svc.UpdateStatus(ctx, id, req.IsActive); err != nil {
		if errors.Is(err, ErrNotFound) {
			return web.Error(c, fiber.StatusNotFound, "not_found", "Kullanıcı bulunamadı")
		}
		return web.ServerError(c, h.log, err)
	}
	h.audit.Record(ctx, h.actorID(c), "admin_update_status", "user", "Hesap durumu değişti: "+id.String(), c.IP())
	return c.JSON(web.MessageResponse{Message: "Kullanıcı durumu güncellendi"})
}

func (h *Handler) userID(c *fiber.Ctx) (uuid.UUID, bool) {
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

// actorID returns the admin performing the action (for audit), or Nil.
func (h *Handler) actorID(c *fiber.Ctx) uuid.UUID {
	id, _ := h.userID(c)
	return id
}
