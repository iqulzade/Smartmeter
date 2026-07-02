package meter

import (
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/platform/web"
)

// Notifier is the narrow slice of the notification service this package needs.
// Optional (may be nil) so tests can omit it.
type Notifier interface {
	NotifyOwnershipVerified(userID uuid.UUID, serial string)
}

type Handler struct {
	svc      *Service
	audit    *audit.Recorder
	verifier OwnershipVerifier
	notifier Notifier
	log      *slog.Logger
}

func NewHandler(svc *Service, rec *audit.Recorder, verifier OwnershipVerifier, notifier Notifier, log *slog.Logger) *Handler {
	return &Handler{svc: svc, audit: rec, verifier: verifier, notifier: notifier, log: log}
}

// ListMeters godoc
// @Summary      List my meters
// @Tags         meter
// @Produce      json
// @Security     BearerAuth
// @Success      200 {array} MeterView
// @Router       /meters [get]
func (h *Handler) ListMeters(c *fiber.Ctx) error {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		return web.Unauthorized(c)
	}
	ctx := c.UserContext()

	var (
		meters []MeterView
		err    error
	)
	// Site managers see the whole site; everyone else sees their own meters.
	if models.AccountType(claims.AccountType) == models.AccountSite && claims.SiteID != "" {
		siteID, perr := uuid.Parse(claims.SiteID)
		if perr != nil {
			return web.Unauthorized(c)
		}
		meters, err = h.svc.ListBySite(ctx, siteID)
	} else {
		userID, perr := uuid.Parse(claims.UserID)
		if perr != nil {
			return web.Unauthorized(c)
		}
		meters, err = h.svc.ListByUser(ctx, userID)
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(fiber.Map{"meters": meters})
}

// SeriesRange godoc
// @Summary      Consumption series for a coarse range
// @Tags         meter
// @Produce      json
// @Security     BearerAuth
// @Param        id    path  string true  "Meter ID"
// @Param        range query string false "day | week | month | year (default week)"
// @Success      200 {object} SeriesResponse
// @Router       /meters/{id}/series [get]
func (h *Handler) SeriesRange(c *fiber.Ctx) error {
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}
	label, from, to, points, err := h.svc.SeriesByRange(c.UserContext(), m.ID, c.Query("range", "week"))
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(SeriesResponse{
		MeterID:   m.ID,
		Unit:      m.UtilityType.Unit(),
		UnitPrice: m.UtilityType.UnitPrice(),
		Currency:  models.Currency,
		Bucket:    label,
		From:      from,
		To:        to,
		Points:    points,
	})
}

// GetMeter godoc
// @Summary      Get a meter
// @Tags         meter
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Meter ID"
// @Success      200 {object} models.Meter
// @Failure      404 {object} web.ErrorResponse
// @Router       /meters/{id} [get]
func (h *Handler) GetMeter(c *fiber.Ctx) error {
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}
	return c.JSON(m)
}

// AddReading godoc
// @Summary      Add a manual meter reading
// @Tags         meter
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Meter ID"
// @Param        request body AddReadingRequest true "Reading"
// @Success      201 {object} web.MessageResponse
// @Failure      400 {object} web.ErrorResponse
// @Router       /meters/{id}/readings [post]
func (h *Handler) AddReading(c *fiber.Ctx) error {
	ctx := c.UserContext()
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}

	var req AddReadingRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "Geçersiz istek gövdesi")
	}
	ts := time.Now()
	if req.Time != nil {
		ts = *req.Time
	}

	if err := h.svc.AddManualReading(ctx, m, req.Value, ts); err != nil {
		if errors.Is(err, ErrInvalidValue) {
			return web.Error(c, fiber.StatusBadRequest, "invalid_value", "Okuma değeri pozitif olmalı")
		}
		return web.ServerError(c, h.log, err)
	}
	if m.UserID != nil {
		h.audit.Record(ctx, *m.UserID, "add_reading", "meter", "Manuel okuma: "+m.SerialNumber, c.IP())
	}
	return c.Status(fiber.StatusCreated).JSON(web.MessageResponse{Message: "Okuma kaydedildi"})
}

// LatestReading godoc
// @Summary      Latest reading (near real-time)
// @Tags         meter
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Meter ID"
// @Success      200 {object} models.Reading
// @Failure      404 {object} web.ErrorResponse
// @Router       /meters/{id}/readings/latest [get]
func (h *Handler) LatestReading(c *fiber.Ctx) error {
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}
	r, err := h.svc.Latest(c.UserContext(), m.ID)
	if errors.Is(err, ErrNoReadings) {
		return web.Error(c, fiber.StatusNotFound, "no_readings", "Henüz okuma yok")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(r)
}

// Series godoc
// @Summary      Time-bucketed consumption series
// @Tags         meter
// @Produce      json
// @Security     BearerAuth
// @Param        id     path  string true  "Meter ID"
// @Param        from   query string false "RFC3339 start (default now-7d)"
// @Param        to     query string false "RFC3339 end (default now)"
// @Param        bucket query string false "15 minutes | 1 hour | 1 day (default 1 hour)"
// @Success      200 {object} SeriesResponse
// @Router       /meters/{id}/readings [get]
func (h *Handler) Series(c *fiber.Ctx) error {
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}
	to := parseTime(c.Query("to"), time.Now())
	from := parseTime(c.Query("from"), to.Add(-7*24*time.Hour))
	bucket := c.Query("bucket", "1 hour")

	points, err := h.svc.Series(c.UserContext(), m.ID, bucket, from, to)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(SeriesResponse{
		MeterID: m.ID, Unit: m.UtilityType.Unit(), Bucket: bucket, From: from, To: to, Points: points,
	})
}

// Summary godoc
// @Summary      Consumption summary for a period
// @Tags         meter
// @Produce      json
// @Security     BearerAuth
// @Param        id   path  string true  "Meter ID"
// @Param        from query string false "RFC3339 start (default now-30d)"
// @Param        to   query string false "RFC3339 end (default now)"
// @Success      200 {object} SummaryResponse
// @Router       /meters/{id}/summary [get]
func (h *Handler) Summary(c *fiber.Ctx) error {
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}
	to := parseTime(c.Query("to"), time.Now())
	from := parseTime(c.Query("from"), to.Add(-30*24*time.Hour))

	total, count, err := h.svc.Summary(c.UserContext(), m.ID, from, to)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(SummaryResponse{
		MeterID: m.ID, Unit: m.UtilityType.Unit(), From: from, To: to, Total: total, Count: count,
	})
}

// VerifyOwnership godoc
// @Summary      Verify meter ownership via E-Devlet
// @Tags         meter
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Meter ID"
// @Param        request body VerifyOwnershipRequest true "Identity + subscriber no"
// @Success      200 {object} VerifyOwnershipResponse
// @Failure      400 {object} web.ErrorResponse
// @Router       /meters/{id}/verify-ownership [post]
func (h *Handler) VerifyOwnership(c *fiber.Ctx) error {
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}
	ctx := c.UserContext()

	if m.OwnershipVerified {
		return c.JSON(VerifyOwnershipResponse{Verified: true, Message: "Sayaç sahipliği zaten doğrulanmış"})
	}

	var req VerifyOwnershipRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "Geçersiz istek gövdesi")
	}

	res, err := h.verifier.Verify(ctx, VerifyInput{
		IdentityNumber: req.IdentityNumber,
		SubscriberNo:   req.SubscriberNo,
		SerialNumber:   m.SerialNumber,
		UtilityType:    m.UtilityType,
	})
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	if !res.Verified {
		return web.Error(c, fiber.StatusUnprocessableEntity, "verification_failed", res.Reason)
	}

	if err := h.svc.MarkOwnershipVerified(ctx, m.ID); err != nil {
		return web.ServerError(c, h.log, err)
	}
	if m.UserID != nil {
		h.audit.Record(ctx, *m.UserID, "verify_ownership", "meter", "E-Devlet doğrulama: "+m.SerialNumber, c.IP())
		if h.notifier != nil {
			h.notifier.NotifyOwnershipVerified(*m.UserID, m.SerialNumber)
		}
	}
	return c.JSON(VerifyOwnershipResponse{Verified: true, Message: "Sayaç sahipliği doğrulandı"})
}

// ownedMeter loads the meter from the path and verifies the caller may access
// it (owner, or admin). On failure it writes the response and returns ok=false.
func (h *Handler) ownedMeter(c *fiber.Ctx) (*models.Meter, bool) {
	claims, hasClaims := middleware.ClaimsFrom(c)
	if !hasClaims {
		_ = web.Unauthorized(c)
		return nil, false
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		_ = web.Error(c, fiber.StatusBadRequest, "invalid_id", "Geçersiz sayaç kimliği")
		return nil, false
	}
	m, err := h.svc.GetByID(c.UserContext(), id)
	if errors.Is(err, ErrNotFound) {
		_ = web.Error(c, fiber.StatusNotFound, "not_found", "Sayaç bulunamadı")
		return nil, false
	}
	if err != nil {
		_ = web.ServerError(c, h.log, err)
		return nil, false
	}

	if models.Role(claims.Role) == models.RoleAdmin {
		return m, true
	}
	// Owner (individual/business).
	if userID, perr := uuid.Parse(claims.UserID); perr == nil && Owns(m, userID) {
		return m, true
	}
	// Site manager: any meter within their site.
	if models.AccountType(claims.AccountType) == models.AccountSite &&
		claims.SiteID != "" && m.SiteID != nil && m.SiteID.String() == claims.SiteID {
		return m, true
	}
	_ = web.Error(c, fiber.StatusForbidden, "forbidden", "Bu sayaca erişiminiz yok")
	return nil, false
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

func parseTime(s string, fallback time.Time) time.Time {
	if s == "" {
		return fallback
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return fallback
}
