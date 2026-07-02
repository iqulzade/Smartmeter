package invoice

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/platform/web"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// ListInvoices godoc
// @Summary      List my invoices
// @Tags         invoice
// @Produce      json
// @Security     BearerAuth
// @Success      200 {array} InvoiceView
// @Router       /invoices [get]
func (h *Handler) ListInvoices(c *fiber.Ctx) error {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		return web.Unauthorized(c)
	}
	ctx := c.UserContext()

	var (
		invoices []InvoiceView
		err      error
	)
	// Site managers see the whole site; everyone else sees their own invoices.
	if models.AccountType(claims.AccountType) == models.AccountSite && claims.SiteID != "" {
		siteID, perr := uuid.Parse(claims.SiteID)
		if perr != nil {
			return web.Unauthorized(c)
		}
		invoices, err = h.svc.ListForSite(ctx, siteID)
	} else {
		userID, perr := uuid.Parse(claims.UserID)
		if perr != nil {
			return web.Unauthorized(c)
		}
		invoices, err = h.svc.ListForUser(ctx, userID)
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(fiber.Map{"invoices": invoices})
}

// GetInvoice godoc
// @Summary      Get an invoice with its full charge breakdown
// @Tags         invoice
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Invoice ID"
// @Success      200 {object} InvoiceView
// @Failure      404 {object} web.ErrorResponse
// @Router       /invoices/{id} [get]
func (h *Handler) GetInvoice(c *fiber.Ctx) error {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		return web.Unauthorized(c)
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_id", "Geçersiz fatura kimliği")
	}

	v, err := h.svc.GetByID(c.UserContext(), id)
	if errors.Is(err, ErrNotFound) {
		return web.Error(c, fiber.StatusNotFound, "not_found", "Fatura bulunamadı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}

	if !CanAccess(v, claims) {
		return web.Error(c, fiber.StatusForbidden, "forbidden", "Bu faturaya erişiminiz yok")
	}
	return c.JSON(v)
}

// CanAccess reports whether the caller may read the invoice: platform admins,
// the owner (user_id), or a site manager whose site matches the invoice's site.
func CanAccess(v *InvoiceView, claims middleware.JWTClaims) bool {
	if models.Role(claims.Role) == models.RoleAdmin {
		return true
	}
	if userID, err := uuid.Parse(claims.UserID); err == nil && v.UserID != nil && *v.UserID == userID {
		return true
	}
	if models.AccountType(claims.AccountType) == models.AccountSite &&
		claims.SiteID != "" && v.SiteID != nil && v.SiteID.String() == claims.SiteID {
		return true
	}
	return false
}
