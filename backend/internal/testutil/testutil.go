// Package testutil holds shared test helpers: a discard logger, an in-memory
// mock database, JWT signing and TOTP code generation. Keeping these in one
// place removes setup duplication across domain tests.
package testutil

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jmoiron/sqlx"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
)

// Logger returns a slog.Logger that discards all output.
func Logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// MockDB returns a sqlx DB backed by go-sqlmock plus the mock controller.
func MockDB(t *testing.T) (*sqlx.DB, sqlmock.Sqlmock) {
	t.Helper()
	mockDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mockDB.Close() })
	return sqlx.NewDb(mockDB, "postgres"), mock
}

// UserColumns is the full ordered column set returned by user SELECTs, matching
// the queries in the auth and user services.
func UserColumns() []string {
	return []string{
		"id", "email", "password_hash", "full_name", "phone", "role", "account_type",
		"totp_secret", "totp_enabled", "is_active", "site_id", "deletion_requested_at",
		"created_at", "updated_at",
	}
}

// SignToken signs a JWT with the given claims and secret (HS256).
func SignToken(t *testing.T, secret string, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(secret))
	require.NoError(t, err)
	return signed
}

// TOTPSecretAndCode generates a TOTP secret and a currently-valid code.
func TOTPSecretAndCode(t *testing.T) (secret, code string) {
	t.Helper()
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Test", AccountName: "u@e.com"})
	require.NoError(t, err)
	code, err = totp.GenerateCode(key.Secret(), time.Now())
	require.NoError(t, err)
	return key.Secret(), code
}
