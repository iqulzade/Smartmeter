package auth

import (
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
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

// Register godoc
// @Summary      Register a new user
// @Description  Creates an account (individual/business/site) on the free plan and returns tokens.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body RegisterRequest true "Registration data"
// @Success      201 {object} TokenResponse
// @Failure      400 {object} web.ErrorResponse
// @Failure      409 {object} web.ErrorResponse
// @Router       /auth/register [post]
func (h *Handler) Register(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "Geçersiz istek gövdesi")
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	req.Phone = strings.TrimSpace(req.Phone)
	req.AccountType = strings.TrimSpace(req.AccountType)

	if _, err := mail.ParseAddress(req.Email); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_email", "Geçerli bir e-posta adresi girin")
	}
	if err := validatePassword(req.Password); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "weak_password", err.Error())
	}
	if len(req.FullName) < 2 {
		return web.Error(c, fiber.StatusBadRequest, "invalid_name", "Ad soyad en az 2 karakter olmalı")
	}
	accountType, ok := selfServeAccountType(req.AccountType)
	if !ok {
		return web.Error(c, fiber.StatusBadRequest, "invalid_account_type", "Geçersiz hesap tipi")
	}

	user, err := h.svc.Register(ctx, req.Email, req.Password, req.FullName, req.Phone, accountType)
	if errors.Is(err, ErrEmailExists) {
		return web.Error(c, fiber.StatusConflict, "email_exists", "Bu e-posta adresi zaten kayıtlı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}

	h.audit.Record(ctx, user.ID, "register", "user", "Yeni kullanıcı kaydı", c.IP())

	access, refresh, err := h.svc.GenerateTokens(ctx, user)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.Status(fiber.StatusCreated).JSON(TokenResponse{AccessToken: access, RefreshToken: refresh, ExpiresIn: h.expiresIn()})
}

// Login godoc
// @Summary      Log in
// @Description  Authenticates a user. If MFA is enabled returns a TOTP challenge.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body LoginRequest true "Credentials"
// @Success      200 {object} TokenResponse
// @Failure      401 {object} web.ErrorResponse
// @Router       /auth/login [post]
func (h *Handler) Login(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	result, err := h.svc.Login(ctx, req.Email, req.Password)
	if errors.Is(err, ErrInvalidCreds) || errors.Is(err, ErrAccountDisabled) {
		return web.Error(c, fiber.StatusUnauthorized, "invalid_credentials", "E-posta veya şifre hatalı")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}

	if result.TOTPRequired {
		partial, _, err := h.svc.GenerateTokens(ctx, result.User)
		if err != nil {
			return web.ServerError(c, h.log, err)
		}
		return c.JSON(TOTPChallengeResponse{TOTPRequired: true, PartialToken: partial, Message: "TOTP doğrulaması gerekli"})
	}

	h.audit.Record(ctx, result.User.ID, "login", "session", "Kullanıcı girişi", c.IP())

	access, refresh, err := h.svc.GenerateTokens(ctx, result.User)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(TokenResponse{AccessToken: access, RefreshToken: refresh, ExpiresIn: h.expiresIn()})
}

// VerifyLoginTOTP godoc
// @Summary      Complete MFA login
// @Description  Verifies the TOTP code using the partial token from login.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body TOTPVerifyRequest true "TOTP code"
// @Success      200 {object} TokenResponse
// @Failure      401 {object} web.ErrorResponse
// @Router       /auth/totp/verify-login [post]
func (h *Handler) VerifyLoginTOTP(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var req TOTPVerifyRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	if err := h.svc.ValidateTOTP(ctx, userID, req.Code); err != nil {
		if errors.Is(err, ErrInvalidTOTP) {
			return web.Error(c, fiber.StatusUnauthorized, "invalid_totp", "Geçersiz doğrulama kodu")
		}
		return web.ServerError(c, h.log, err)
	}

	user, err := h.svc.GetUserByID(ctx, userID)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	h.audit.Record(ctx, userID, "login_totp", "session", "TOTP ile giriş", c.IP())

	access, refresh, err := h.svc.GenerateTokens(ctx, user)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(TokenResponse{AccessToken: access, RefreshToken: refresh, ExpiresIn: h.expiresIn()})
}

// SetupTOTP godoc
// @Summary      Begin TOTP enrolment
// @Tags         auth
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} TOTPSetupResponse
// @Failure      409 {object} web.ErrorResponse
// @Router       /auth/totp/setup [post]
func (h *Handler) SetupTOTP(c *fiber.Ctx) error {
	ctx := c.UserContext()
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	secret, url, err := h.svc.SetupTOTP(ctx, userID)
	if errors.Is(err, ErrTOTPAlreadyOn) {
		return web.Error(c, fiber.StatusConflict, "totp_already_enabled", "TOTP zaten etkin")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(TOTPSetupResponse{Secret: secret, URL: url})
}

// EnableTOTP godoc
// @Summary      Confirm and enable TOTP
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body TOTPVerifyRequest true "TOTP code"
// @Success      200 {object} web.MessageResponse
// @Failure      400 {object} web.ErrorResponse
// @Router       /auth/totp/enable [post]
func (h *Handler) EnableTOTP(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var req TOTPVerifyRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	if err := h.svc.VerifyAndEnableTOTP(ctx, userID, req.Code); err != nil {
		if errors.Is(err, ErrInvalidTOTP) {
			return web.Error(c, fiber.StatusBadRequest, "invalid_totp", "Geçersiz doğrulama kodu")
		}
		return web.ServerError(c, h.log, err)
	}
	h.audit.Record(ctx, userID, "enable_totp", "user", "TOTP etkinleştirildi", c.IP())
	return c.JSON(web.MessageResponse{Message: "TOTP başarıyla etkinleştirildi"})
}

// DisableTOTP godoc
// @Summary      Disable TOTP
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body TOTPVerifyRequest true "Current TOTP code"
// @Success      200 {object} web.MessageResponse
// @Failure      400 {object} web.ErrorResponse
// @Router       /auth/totp/disable [post]
func (h *Handler) DisableTOTP(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var req TOTPVerifyRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	if err := h.svc.DisableTOTP(ctx, userID, req.Code); err != nil {
		switch {
		case errors.Is(err, ErrInvalidTOTP):
			return web.Error(c, fiber.StatusBadRequest, "invalid_totp", "Geçersiz doğrulama kodu")
		case errors.Is(err, ErrTOTPNotEnabled):
			return web.Error(c, fiber.StatusBadRequest, "totp_not_enabled", "TOTP zaten etkin değil")
		default:
			return web.ServerError(c, h.log, err)
		}
	}
	h.audit.Record(ctx, userID, "disable_totp", "user", "TOTP devre dışı bırakıldı", c.IP())
	return c.JSON(web.MessageResponse{Message: "TOTP devre dışı bırakıldı"})
}

// ChangePassword godoc
// @Summary      Change password
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body ChangePasswordRequest true "Old and new password"
// @Success      200 {object} web.MessageResponse
// @Failure      400 {object} web.ErrorResponse
// @Router       /auth/change-password [post]
func (h *Handler) ChangePassword(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var req ChangePasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}
	if err := validatePassword(req.NewPassword); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "weak_password", err.Error())
	}
	userID, ok := h.userID(c)
	if !ok {
		return web.Unauthorized(c)
	}

	if err := h.svc.ChangePassword(ctx, userID, req.CurrentPassword, req.NewPassword); err != nil {
		if errors.Is(err, ErrWrongPassword) {
			return web.Error(c, fiber.StatusBadRequest, "wrong_password", "Mevcut şifre hatalı")
		}
		return web.ServerError(c, h.log, err)
	}
	h.audit.Record(ctx, userID, "change_password", "user", "Şifre değiştirildi", c.IP())
	return c.JSON(web.MessageResponse{Message: "Şifre başarıyla değiştirildi"})
}

// RefreshToken godoc
// @Summary      Rotate tokens
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body RefreshRequest true "Refresh token"
// @Success      200 {object} TokenResponse
// @Failure      401 {object} web.ErrorResponse
// @Router       /auth/refresh [post]
func (h *Handler) RefreshToken(c *fiber.Ctx) error {
	ctx := c.UserContext()

	var req RefreshRequest
	if err := c.BodyParser(&req); err != nil {
		return web.Error(c, fiber.StatusBadRequest, "invalid_request", "")
	}

	access, refresh, err := h.svc.RefreshTokens(ctx, req.RefreshToken)
	if errors.Is(err, ErrInvalidToken) {
		return web.Error(c, fiber.StatusUnauthorized, "invalid_token", "Geçersiz veya süresi dolmuş token")
	}
	if err != nil {
		return web.ServerError(c, h.log, err)
	}
	return c.JSON(TokenResponse{AccessToken: access, RefreshToken: refresh, ExpiresIn: h.expiresIn()})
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

func (h *Handler) expiresIn() int64 {
	return int64(h.svc.cfg.AccessTokenTTL.Seconds())
}

// validatePassword enforces a minimum password policy: length and character mix.
// selfServeAccountType validates the account type a user may pick at sign-up.
// Empty defaults to individual (daire). Only individual/business/site are
// self-serve; enterprise is provisioned manually and is rejected here.
func selfServeAccountType(raw string) (models.AccountType, bool) {
	switch models.AccountType(raw) {
	case "":
		return models.AccountIndividual, true
	case models.AccountIndividual, models.AccountBusiness, models.AccountSite:
		return models.AccountType(raw), true
	default:
		return "", false
	}
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return errors.New("Şifre en az 8 karakter olmalı")
	}
	var hasUpper, hasLower, hasDigit bool
	for _, ch := range password {
		switch {
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsLower(ch):
			hasLower = true
		case unicode.IsDigit(ch):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return errors.New("Şifre en az 1 büyük harf, 1 küçük harf ve 1 rakam içermeli")
	}
	return nil
}
