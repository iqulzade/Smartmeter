package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/config"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func newHandler(t *testing.T) (*Handler, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	cfg := &config.Config{
		JWTSecret:       "test-secret-key-for-jwt-signing",
		TOTPIssuer:      "SmartMeterTest",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	}
	svc := NewService(db, cfg, testutil.Logger(), fakePlans{plan: models.PlanFree})
	rec := audit.NewRecorder(db, testutil.Logger())
	return NewHandler(svc, rec, testutil.Logger()), mock
}

// claimsMW injects authenticated claims like JWTAuth would.
func claimsMW(userID string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Locals("claims", middleware.JWTClaims{UserID: userID, Role: "user", Plan: "free"})
		return c.Next()
	}
}

func do(t *testing.T, app *fiber.App, method, path string, body any) int {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		buf, _ := json.Marshal(body)
		rdr = bytes.NewReader(buf)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	return resp.StatusCode
}

func TestValidatePassword(t *testing.T) {
	cases := map[string]bool{"Ab1": true, "sifre123": true, "SIFRE123": true, "SifreAbc": true, "Sifre123": false}
	for pw, wantErr := range cases {
		err := validatePassword(pw)
		if wantErr {
			assert.Error(t, err, pw)
		} else {
			assert.NoError(t, err, pw)
		}
	}
}

func TestHandlerRegister_Validation(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Post("/r", h.Register)

	assert.Equal(t, 400, do(t, app, "POST", "/r", map[string]string{"email": "bad", "password": "Sifre123", "full_name": "Ad"}))
	assert.Equal(t, 400, do(t, app, "POST", "/r", map[string]string{"email": "a@b.com", "password": "weak", "full_name": "Ad"}))
	assert.Equal(t, 400, do(t, app, "POST", "/r", map[string]string{"email": "a@b.com", "password": "Sifre123", "full_name": "A"}))
	// Enterprise is not self-serve; other unknown types are rejected too.
	assert.Equal(t, 400, do(t, app, "POST", "/r", map[string]string{"email": "a@b.com", "password": "Sifre123", "full_name": "Ad Soyad", "account_type": "enterprise"}))
	assert.Equal(t, 400, do(t, app, "POST", "/r", map[string]string{"email": "a@b.com", "password": "Sifre123", "full_name": "Ad Soyad", "account_type": "banana"}))
}

func TestSelfServeAccountType(t *testing.T) {
	for _, in := range []string{"", "individual", "business", "site"} {
		_, ok := selfServeAccountType(in)
		assert.True(t, ok, in)
	}
	def, ok := selfServeAccountType("")
	assert.True(t, ok)
	assert.Equal(t, models.AccountIndividual, def)
	for _, in := range []string{"enterprise", "admin", "xyz"} {
		_, ok := selfServeAccountType(in)
		assert.False(t, ok, in)
	}
}

func TestHandlerRegister_Business(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Post("/r", h.Register)

	mock.ExpectQuery("SELECT EXISTS").WithArgs("isletme@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO users").WithArgs(
		sqlmock.AnyArg(), "isletme@example.com", sqlmock.AnyArg(), "İşletme Sahibi", "",
		"user", "business", true, sqlmock.AnyArg(), sqlmock.AnyArg(),
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO subscriptions").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 201, do(t, app, "POST", "/r", map[string]string{
		"email": "isletme@example.com", "password": "Sifre123", "full_name": "İşletme Sahibi", "account_type": "business",
	}))
}

func TestHandlerRegister_Conflict(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Post("/r", h.Register)
	mock.ExpectQuery("SELECT EXISTS").WithArgs("var@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	assert.Equal(t, 409, do(t, app, "POST", "/r", map[string]string{"email": "var@example.com", "password": "Sifre123", "full_name": "Ad Soyad"}))
}

func TestHandlerRegister_Success(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Post("/r", h.Register)

	mock.ExpectQuery("SELECT EXISTS").WithArgs("yeni@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO users").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO subscriptions").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 201, do(t, app, "POST", "/r", map[string]string{"email": "yeni@example.com", "password": "Sifre123", "full_name": "Ad Soyad"}))
}

func TestHandlerLogin_Invalid(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Post("/l", h.Login)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()))

	assert.Equal(t, 401, do(t, app, "POST", "/l", map[string]string{"email": "yok@example.com", "password": "Sifre123"}))
}

func TestHandlerLogin_Success(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Post("/l", h.Login)
	hash, _ := bcrypt.GenerateFromPassword([]byte("Sifre123"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()).AddRow(
			uuid.New(), "user@example.com", string(hash), "Ad", "", "user", "individual",
			"", false, true, nil, nil, time.Now(), time.Now()))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/l", map[string]string{"email": "user@example.com", "password": "Sifre123"}))
}

func TestHandlerRefresh_Invalid(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Post("/refresh", h.RefreshToken)
	mock.ExpectQuery("SELECT user_id, expires_at FROM refresh_tokens").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "expires_at"}))

	assert.Equal(t, 401, do(t, app, "POST", "/refresh", map[string]string{"refresh_token": "bad"}))
}

func TestHandlerSetupTOTP(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Post("/s", claimsMW(id.String()), h.SetupTOTP)
	mock.ExpectQuery("SELECT email, totp_enabled FROM users").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"email", "totp_enabled"}).AddRow("u@e.com", false))
	mock.ExpectExec("UPDATE users SET totp_secret").WillReturnResult(sqlmock.NewResult(0, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/s", map[string]string{}))
}

func TestHandlerEnableTOTP(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	secret, code := testutil.TOTPSecretAndCode(t)
	app := fiber.New()
	app.Post("/e", claimsMW(id.String()), h.EnableTOTP)
	mock.ExpectQuery("SELECT COALESCE\\(totp_secret").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret"}).AddRow(secret))
	mock.ExpectExec("UPDATE users SET totp_enabled = true").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/e", map[string]string{"code": code}))
}

func TestHandlerChangePassword(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Eski123A"), bcrypt.DefaultCost)
	app := fiber.New()
	app.Post("/cp", claimsMW(id.String()), h.ChangePassword)
	mock.ExpectQuery("SELECT password_hash FROM users").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"password_hash"}).AddRow(string(hash)))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE users SET password_hash").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/cp", map[string]string{"current_password": "Eski123A", "new_password": "Yeni123B"}))
}

func TestHandlerLogin_TOTPRequired(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Post("/l", h.Login)
	hash, _ := bcrypt.GenerateFromPassword([]byte("Sifre123"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()).AddRow(
			uuid.New(), "user@example.com", string(hash), "Ad", "", "user", "individual",
			"SECRET", true, true, nil, nil, time.Now(), time.Now()))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/l", map[string]string{"email": "user@example.com", "password": "Sifre123"}))
}

func TestHandlerVerifyLoginTOTP_Success(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	secret, code := testutil.TOTPSecretAndCode(t)
	app := fiber.New()
	app.Post("/v", claimsMW(id.String()), h.VerifyLoginTOTP)

	mock.ExpectQuery("SELECT totp_secret FROM users WHERE id = .* AND totp_enabled").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret"}).AddRow(secret))
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()).AddRow(
			id, "u@e.com", "hash", "Ad", "", "user", "individual", secret, true, true, nil, nil, time.Now(), time.Now()))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/v", map[string]string{"code": code}))
}

func TestHandlerVerifyLoginTOTP_Invalid(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Post("/v", claimsMW(id.String()), h.VerifyLoginTOTP)
	mock.ExpectQuery("SELECT totp_secret FROM users WHERE id = .* AND totp_enabled").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret"}).AddRow("JBSWY3DPEHPK3PXP"))

	assert.Equal(t, 401, do(t, app, "POST", "/v", map[string]string{"code": "000000"}))
}

func TestHandlerDisableTOTP(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	secret, code := testutil.TOTPSecretAndCode(t)
	app := fiber.New()
	app.Post("/d", claimsMW(id.String()), h.DisableTOTP)
	mock.ExpectQuery("SELECT COALESCE\\(totp_secret, ''\\), totp_enabled FROM users").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret", "totp_enabled"}).AddRow(secret, true))
	mock.ExpectExec("UPDATE users SET totp_enabled = false").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/d", map[string]string{"code": code}))
}

func TestHandlerRefresh_Success(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Post("/refresh", h.RefreshToken)
	mock.ExpectQuery("SELECT user_id, expires_at FROM refresh_tokens").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "expires_at"}).AddRow(id, time.Now().Add(time.Hour)))
	mock.ExpectExec("DELETE FROM refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .* FROM users WHERE id").
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()).AddRow(
			id, "u@e.com", "hash", "Ad", "", "user", "individual", "", false, true, nil, nil, time.Now(), time.Now()))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "POST", "/refresh", map[string]string{"refresh_token": "valid"}))
}

func TestServiceGetUserByID(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()).AddRow(
			id, "u@e.com", "hash", "Ad", "", "user", "individual", "", false, true, nil, nil, time.Now(), time.Now()))

	u, err := svc.GetUserByID(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, id, u.ID)
}

func TestHandlerEnableTOTP_Invalid(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Post("/e", claimsMW(id.String()), h.EnableTOTP)
	mock.ExpectQuery("SELECT COALESCE\\(totp_secret").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret"}).AddRow("JBSWY3DPEHPK3PXP"))

	assert.Equal(t, 400, do(t, app, "POST", "/e", map[string]string{"code": "000000"}))
}

func TestHandlerDisableTOTP_NotEnabled(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Post("/d", claimsMW(id.String()), h.DisableTOTP)
	mock.ExpectQuery("SELECT COALESCE\\(totp_secret, ''\\), totp_enabled FROM users").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret", "totp_enabled"}).AddRow("", false))

	assert.Equal(t, 400, do(t, app, "POST", "/d", map[string]string{"code": "123456"}))
}

func TestHandlerChangePassword_Weak(t *testing.T) {
	h, _ := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Post("/cp", claimsMW(id.String()), h.ChangePassword)
	assert.Equal(t, 400, do(t, app, "POST", "/cp", map[string]string{"current_password": "Eski123A", "new_password": "weak"}))
}

func TestHandlerChangePassword_Wrong(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Eski123A"), bcrypt.DefaultCost)
	app := fiber.New()
	app.Post("/cp", claimsMW(id.String()), h.ChangePassword)
	mock.ExpectQuery("SELECT password_hash FROM users").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"password_hash"}).AddRow(string(hash)))

	assert.Equal(t, 400, do(t, app, "POST", "/cp", map[string]string{"current_password": "Wrong1AA", "new_password": "Yeni123B"}))
}

func TestServiceVerifyAndEnableTOTP_Invalid(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT COALESCE\\(totp_secret").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret"}).AddRow("JBSWY3DPEHPK3PXP"))

	assert.ErrorIs(t, svc.VerifyAndEnableTOTP(context.Background(), id, "000000"), ErrInvalidTOTP)
}

func TestHandlerProtected_NoClaims(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Post("/s", h.SetupTOTP) // no claims injected
	assert.Equal(t, 401, do(t, app, "POST", "/s", map[string]string{}))
}
