package auth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/config"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// fakePlans is a PlanResolver stub that avoids a DB round-trip in tests.
type fakePlans struct{ plan models.Plan }

func (f fakePlans) ActivePlan(context.Context, uuid.UUID) models.Plan { return f.plan }

func newService(t *testing.T) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	cfg := &config.Config{
		JWTSecret:       "test-secret-key-for-jwt-signing",
		TOTPIssuer:      "SmartMeterTest",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	}
	return NewService(db, cfg, testutil.Logger(), fakePlans{plan: models.PlanFree}), mock
}

func TestRegister_Success(t *testing.T) {
	svc, mock := newService(t)

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("yeni@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO users").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO subscriptions").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	user, err := svc.Register(context.Background(), "yeni@example.com", "Sifre123", "Ad Soyad", "5551112233", models.AccountIndividual)
	require.NoError(t, err)
	assert.Equal(t, models.RoleUser, user.Role)
	assert.Equal(t, models.AccountIndividual, user.AccountType)
	assert.NotEqual(t, "Sifre123", user.PasswordHash)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRegister_EmailExists(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("var@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	_, err := svc.Register(context.Background(), "var@example.com", "Sifre123", "Ad", "", models.AccountIndividual)
	assert.ErrorIs(t, err, ErrEmailExists)
}

func userRow(id uuid.UUID, hash string, totpEnabled, active bool) *sqlmock.Rows {
	return sqlmock.NewRows(testutil.UserColumns()).AddRow(
		id, "user@example.com", hash, "Ad Soyad", "", "user", "individual",
		"", totpEnabled, active, nil, nil, time.Now(), time.Now(),
	)
}

func TestLogin_Success(t *testing.T) {
	svc, mock := newService(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("Sifre123"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WithArgs("user@example.com").
		WillReturnRows(userRow(uuid.New(), string(hash), false, true))

	res, err := svc.Login(context.Background(), "user@example.com", "Sifre123")
	require.NoError(t, err)
	assert.False(t, res.TOTPRequired)
}

func TestLogin_WrongPassword(t *testing.T) {
	svc, mock := newService(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("Sifre123"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnRows(userRow(uuid.New(), string(hash), false, true))

	_, err := svc.Login(context.Background(), "user@example.com", "Yanlis1A")
	assert.ErrorIs(t, err, ErrInvalidCreds)
}

func TestLogin_Disabled(t *testing.T) {
	svc, mock := newService(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("Sifre123"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnRows(userRow(uuid.New(), string(hash), false, false))

	_, err := svc.Login(context.Background(), "user@example.com", "Sifre123")
	assert.ErrorIs(t, err, ErrAccountDisabled)
}

func TestLogin_Unknown(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()))

	_, err := svc.Login(context.Background(), "yok@example.com", "Sifre123")
	assert.ErrorIs(t, err, ErrInvalidCreds)
}

func TestLogin_TOTPRequired(t *testing.T) {
	svc, mock := newService(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("Sifre123"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnRows(userRow(uuid.New(), string(hash), true, true))

	res, err := svc.Login(context.Background(), "user@example.com", "Sifre123")
	require.NoError(t, err)
	assert.True(t, res.TOTPRequired)
}

func TestGenerateTokens(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	access, refresh, err := svc.GenerateTokens(context.Background(),
		&models.User{ID: uuid.New(), Role: models.RoleUser, AccountType: models.AccountIndividual})
	require.NoError(t, err)
	assert.NotEmpty(t, access)
	assert.NotEmpty(t, refresh)
}

func TestRefreshTokens_Invalid(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT user_id, expires_at FROM refresh_tokens").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "expires_at"}))

	_, _, err := svc.RefreshTokens(context.Background(), "nope")
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestRefreshTokens_Expired(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT user_id, expires_at FROM refresh_tokens").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "expires_at"}).AddRow(uuid.New(), time.Now().Add(-time.Hour)))
	mock.ExpectExec("DELETE FROM refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))

	_, _, err := svc.RefreshTokens(context.Background(), "expired")
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestRefreshTokens_Success(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT user_id, expires_at FROM refresh_tokens").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "expires_at"}).AddRow(id, time.Now().Add(time.Hour)))
	mock.ExpectExec("DELETE FROM refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .* FROM users WHERE id").
		WillReturnRows(userRow(id, "hash", false, true))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))

	access, refresh, err := svc.RefreshTokens(context.Background(), "valid")
	require.NoError(t, err)
	assert.NotEmpty(t, access)
	assert.NotEmpty(t, refresh)
}

func TestSetupTOTP(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT email, totp_enabled FROM users").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"email", "totp_enabled"}).AddRow("u@e.com", false))
	mock.ExpectExec("UPDATE users SET totp_secret").WillReturnResult(sqlmock.NewResult(0, 1))

	secret, url, err := svc.SetupTOTP(context.Background(), id)
	require.NoError(t, err)
	assert.NotEmpty(t, secret)
	assert.Contains(t, url, "otpauth://")
}

func TestSetupTOTP_AlreadyOn(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT email, totp_enabled FROM users").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"email", "totp_enabled"}).AddRow("u@e.com", true))

	_, _, err := svc.SetupTOTP(context.Background(), id)
	assert.ErrorIs(t, err, ErrTOTPAlreadyOn)
}

func TestVerifyAndEnableTOTP(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	secret, code := testutil.TOTPSecretAndCode(t)

	mock.ExpectQuery("SELECT COALESCE\\(totp_secret").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret"}).AddRow(secret))
	mock.ExpectExec("UPDATE users SET totp_enabled = true").WillReturnResult(sqlmock.NewResult(0, 1))

	assert.NoError(t, svc.VerifyAndEnableTOTP(context.Background(), id, code))
}

func TestDisableTOTP(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	secret, code := testutil.TOTPSecretAndCode(t)

	mock.ExpectQuery("SELECT COALESCE\\(totp_secret, ''\\), totp_enabled FROM users").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret", "totp_enabled"}).AddRow(secret, true))
	mock.ExpectExec("UPDATE users SET totp_enabled = false").WillReturnResult(sqlmock.NewResult(0, 1))

	assert.NoError(t, svc.DisableTOTP(context.Background(), id, code))
}

func TestDisableTOTP_NotEnabled(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT COALESCE\\(totp_secret, ''\\), totp_enabled FROM users").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret", "totp_enabled"}).AddRow("", false))

	assert.ErrorIs(t, svc.DisableTOTP(context.Background(), id, "123456"), ErrTOTPNotEnabled)
}

func TestChangePassword_Success(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Eski123A"), bcrypt.DefaultCost)

	mock.ExpectQuery("SELECT password_hash FROM users").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"password_hash"}).AddRow(string(hash)))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE users SET password_hash").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	assert.NoError(t, svc.ChangePassword(context.Background(), id, "Eski123A", "Yeni123B"))
}

func TestChangePassword_WrongCurrent(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Eski123A"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT password_hash FROM users").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"password_hash"}).AddRow(string(hash)))

	assert.ErrorIs(t, svc.ChangePassword(context.Background(), id, "Wrong1AA", "Yeni123B"), ErrWrongPassword)
}

func TestValidateTOTP_Invalid(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT totp_secret FROM users WHERE id = .* AND totp_enabled").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"totp_secret"}).AddRow("JBSWY3DPEHPK3PXP"))

	assert.ErrorIs(t, svc.ValidateTOTP(context.Background(), id, "000000"), ErrInvalidTOTP)
}

func TestLogin_DBError(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT .* FROM users WHERE email").
		WillReturnError(assert.AnError)

	_, err := svc.Login(context.Background(), "user@example.com", "Sifre123")
	assert.Error(t, err)
	assert.NotErrorIs(t, err, ErrInvalidCreds)
}

func TestRefreshTokens_InactiveUser(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT user_id, expires_at FROM refresh_tokens").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "expires_at"}).AddRow(id, time.Now().Add(time.Hour)))
	mock.ExpectExec("DELETE FROM refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .* FROM users WHERE id").
		WillReturnRows(userRow(id, "hash", false, false)) // inactive

	_, _, err := svc.RefreshTokens(context.Background(), "valid")
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestSetupTOTP_QueryError(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT email, totp_enabled FROM users").WithArgs(id).
		WillReturnError(assert.AnError)

	_, _, err := svc.SetupTOTP(context.Background(), id)
	assert.Error(t, err)
}

func TestHashToken(t *testing.T) {
	assert.Equal(t, hashToken("x"), hashToken("x"))
	assert.NotEqual(t, hashToken("x"), hashToken("y"))
	assert.Len(t, hashToken("x"), 64)
}
