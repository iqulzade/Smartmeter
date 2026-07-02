package payment

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/invoice"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/platform/web"
)

type Handler struct {
	svc        *Service
	appBaseURL string
	audit      *audit.Recorder
	log        *slog.Logger
}

func NewHandler(svc *Service, appBaseURL string, rec *audit.Recorder, log *slog.Logger) *Handler {
	return &Handler{svc: svc, appBaseURL: appBaseURL, audit: rec, log: log}
}

// PayInvoice godoc
// @Summary      Start paying an invoice (hosted checkout)
// @Tags         payment
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Invoice ID"
// @Success      200 {object} StartResponse
// @Failure      404 {object} web.ErrorResponse
// @Failure      409 {object} web.ErrorResponse
// @Router       /invoices/{id}/pay [post]
func (h *Handler) PayInvoice(c *fiber.Ctx) error {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		return web.Unauthorized(c)
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_id", "Geçersiz fatura kimliği")
	}

	inv, err := h.svc.Invoices().GetByID(c.UserContext(), id)
	if errors.Is(err, invoice.ErrNotFound) {
		return web.Error(c, fiber.StatusNotFound, "not_found", "Fatura bulunamadı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	if !invoice.CanAccess(inv, claims) {
		return web.Error(c, fiber.StatusForbidden, "forbidden", "Bu faturaya erişiminiz yok")
	}

	actorID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return web.Unauthorized(c)
	}

	res, err := h.svc.StartPayment(c.UserContext(), inv, actorID)
	if errors.Is(err, ErrAlreadyPaid) {
		return web.Error(c, fiber.StatusConflict, "already_paid", "Bu fatura zaten ödenmiş")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}

	h.audit.Record(c.UserContext(), actorID, "payment_start", "invoice", "Ödeme başlatıldı: "+inv.InvoiceNumber, c.IP())
	return c.JSON(res)
}

// Callback handles the provider's redirect after payment. It is public (the
// provider/browser calls it with a token) and confirms the outcome server-side,
// then redirects the user back to the invoice with a result flag.
//
// @Summary  Payment provider callback (İyzico)
// @Tags     payment
// @Accept   x-www-form-urlencoded
// @Param    token formData string true "Checkout Form token"
// @Success  302
// @Router   /payments/iyzico/callback [post]
func (h *Handler) Callback(c *fiber.Ctx) error {
	token := c.FormValue("token")
	if token == "" {
		token = c.Query("token")
	}
	if token == "" {
		return c.Redirect(h.appBaseURL+"/dashboard/invoices?payment=error", fiber.StatusFound)
	}

	outcome, err := h.svc.HandleCallback(c.UserContext(), token)
	if errors.Is(err, ErrPaymentNotFound) {
		return c.Redirect(h.appBaseURL+"/dashboard/invoices?payment=error", fiber.StatusFound)
	}
	if err != nil {
		// Never surface a 500 to the user's browser here; log and send them back.
		h.log.Error("payment callback failed", slog.Any("error", err))
		return c.Redirect(h.appBaseURL+"/dashboard/invoices?payment=error", fiber.StatusFound)
	}

	status := "failed"
	if outcome.Success {
		status = "success"
	}
	if outcome.UserID != nil {
		h.audit.Record(c.UserContext(), *outcome.UserID, "payment_callback", string(outcome.Purpose),
			"Ödeme sonucu: "+status, c.IP())
	}

	// Premium purchases return to the subscription page; invoice payments to the
	// invoice detail.
	if outcome.Purpose == models.PaymentPurposePremium {
		return c.Redirect(
			fmt.Sprintf("%s/dashboard/subscription?payment=%s", h.appBaseURL, status),
			fiber.StatusFound,
		)
	}
	invoiceID := ""
	if outcome.InvoiceID != nil {
		invoiceID = outcome.InvoiceID.String()
	}
	return c.Redirect(
		fmt.Sprintf("%s/dashboard/invoices/%s?payment=%s", h.appBaseURL, invoiceID, status),
		fiber.StatusFound,
	)
}

// StartPremium godoc
// @Summary      Start a Premium subscription purchase (hosted checkout)
// @Description  Individual accounts only. Charges the fixed monthly Premium price via İyzico.
// @Tags         payment
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} StartResponse
// @Failure      403 {object} web.ErrorResponse
// @Failure      409 {object} web.ErrorResponse
// @Router       /subscriptions/premium/checkout [post]
func (h *Handler) StartPremium(c *fiber.Ctx) error {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		return web.Unauthorized(c)
	}
	// Premium is individual-only (daire).
	if models.AccountType(claims.AccountType) != models.AccountIndividual {
		return web.Error(c, fiber.StatusForbidden, "individual_only", "Premium yalnızca bireysel (daire) hesaplar içindir")
	}
	actorID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return web.Unauthorized(c)
	}

	res, err := h.svc.StartPremium(c.UserContext(), actorID)
	if errors.Is(err, ErrAlreadyPremium) {
		return web.Error(c, fiber.StatusConflict, "already_premium", "Zaten Premium aboneliğiniz var")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}

	h.audit.Record(c.UserContext(), actorID, "premium_checkout_start", "subscription", "Premium ödemesi başlatıldı", c.IP())
	return c.JSON(res)
}
