// Package auth owns authentication and credential management: registration,
// login, JWT issuance/rotation, TOTP (MFA) enrolment and password changes.
package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/pquerna/otp/totp"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/config"
	"golang.org/x/crypto/bcrypt"
)

// PlanResolver resolves a user's current plan so it can be embedded in the
// access token. Implemented by the subscription service.
type PlanResolver interface {
	ActivePlan(ctx context.Context, userID uuid.UUID) models.Plan
}

type Service struct {
	db    *sqlx.DB
	cfg   *config.Config
	log   *slog.Logger
	plans PlanResolver
}

func NewService(db *sqlx.DB, cfg *config.Config, log *slog.Logger, plans PlanResolver) *Service {
	return &Service{db: db, cfg: cfg, log: log, plans: plans}
}

// Register creates a new user with the given account type and provisions a free
// subscription atomically: a user must never exist without a subscription.
func (s *Service) Register(ctx context.Context, email, password, fullName, phone string, accountType models.AccountType) (*models.User, error) {
	var exists bool
	if err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)", email).Scan(&exists); err != nil {
		return nil, fmt.Errorf("auth: check email: %w", err)
	}
	if exists {
		return nil, ErrEmailExists
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("auth: hash password: %w", err)
	}

	user := &models.User{
		ID:           uuid.New(),
		Email:        email,
		PasswordHash: string(hash),
		FullName:     fullName,
		Phone:        phone,
		Role:         models.RoleUser,
		AccountType:  accountType,
		IsActive:     true,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("auth: begin tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, full_name, phone, role, account_type, is_active, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		user.ID, user.Email, user.PasswordHash, user.FullName, user.Phone,
		user.Role, user.AccountType, user.IsActive, user.CreatedAt, user.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("auth: insert user: %w", err)
	}

	// Provision the free subscription in the same transaction so the invariant
	// "every user has a subscription" holds atomically.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO subscriptions (user_id, plan, status) VALUES ($1, $2, $3)`,
		user.ID, models.PlanFree, models.SubStatusActive,
	); err != nil {
		return nil, fmt.Errorf("auth: provision subscription: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("auth: commit register: %w", err)
	}
	return user, nil
}

// LoginResult reports the authenticated user and whether MFA is still pending.
type LoginResult struct {
	User         *models.User
	TOTPRequired bool
}

func (s *Service) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	user, err := s.userByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidCreds
	}
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, ErrAccountDisabled
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCreds
	}
	return &LoginResult{User: user, TOTPRequired: user.TOTPEnabled}, nil
}

// GenerateTokens issues a signed access token (carrying all three identity
// axes) and a rotated, hashed refresh token persisted for revocation.
func (s *Service) GenerateTokens(ctx context.Context, user *models.User) (accessToken, refreshToken string, err error) {
	now := time.Now()
	plan := s.plans.ActivePlan(ctx, user.ID)

	claims := jwt.MapClaims{
		"sub":          user.ID.String(),
		"role":         string(user.Role),
		"account_type": string(user.AccountType),
		"plan":         string(plan),
		"iat":          now.Unix(),
		"exp":          now.Add(s.cfg.AccessTokenTTL).Unix(),
	}
	if user.SiteID != nil {
		claims["site_id"] = user.SiteID.String()
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessToken, err = token.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return "", "", fmt.Errorf("auth: sign access token: %w", err)
	}

	refreshToken = uuid.New().String()
	if _, err = s.db.ExecContext(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		user.ID, hashToken(refreshToken), now.Add(s.cfg.RefreshTokenTTL),
	); err != nil {
		return "", "", fmt.Errorf("auth: store refresh token: %w", err)
	}
	return accessToken, refreshToken, nil
}

// RefreshTokens validates and rotates a refresh token, returning a fresh pair.
func (s *Service) RefreshTokens(ctx context.Context, rawToken string) (string, string, error) {
	hash := hashToken(rawToken)

	var userID uuid.UUID
	var expiresAt time.Time
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id, expires_at FROM refresh_tokens WHERE token_hash = $1`, hash,
	).Scan(&userID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrInvalidToken
	}
	if err != nil {
		return "", "", fmt.Errorf("auth: query refresh token: %w", err)
	}

	// Rotate regardless of outcome to prevent token reuse.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE token_hash = $1`, hash); err != nil {
		return "", "", fmt.Errorf("auth: rotate refresh token: %w", err)
	}
	if time.Now().After(expiresAt) {
		return "", "", ErrInvalidToken
	}

	user, err := s.GetUserByID(ctx, userID)
	if err != nil || !user.IsActive {
		return "", "", ErrInvalidToken
	}
	return s.GenerateTokens(ctx, user)
}

func (s *Service) SetupTOTP(ctx context.Context, userID uuid.UUID) (secret, url string, err error) {
	var email string
	var enabled bool
	if err = s.db.QueryRowContext(ctx,
		`SELECT email, totp_enabled FROM users WHERE id = $1`, userID).Scan(&email, &enabled); err != nil {
		return "", "", fmt.Errorf("auth: query user for totp: %w", err)
	}
	if enabled {
		return "", "", ErrTOTPAlreadyOn
	}

	key, err := totp.Generate(totp.GenerateOpts{Issuer: s.cfg.TOTPIssuer, AccountName: email})
	if err != nil {
		return "", "", fmt.Errorf("auth: generate totp: %w", err)
	}
	if _, err = s.db.ExecContext(ctx,
		`UPDATE users SET totp_secret = $1, updated_at = NOW() WHERE id = $2`, key.Secret(), userID); err != nil {
		return "", "", fmt.Errorf("auth: save totp secret: %w", err)
	}
	return key.Secret(), key.URL(), nil
}

func (s *Service) VerifyAndEnableTOTP(ctx context.Context, userID uuid.UUID, code string) error {
	secret, err := s.totpSecret(ctx, userID)
	if err != nil {
		return err
	}
	if !totp.Validate(code, secret) {
		return ErrInvalidTOTP
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET totp_enabled = true, updated_at = NOW() WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("auth: enable totp: %w", err)
	}
	return nil
}

// DisableTOTP turns MFA off after verifying a current code, then clears secret.
func (s *Service) DisableTOTP(ctx context.Context, userID uuid.UUID, code string) error {
	var secret string
	var enabled bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(totp_secret, ''), totp_enabled FROM users WHERE id = $1`, userID).Scan(&secret, &enabled); err != nil {
		return fmt.Errorf("auth: query totp: %w", err)
	}
	if !enabled {
		return ErrTOTPNotEnabled
	}
	if !totp.Validate(code, secret) {
		return ErrInvalidTOTP
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET totp_enabled = false, totp_secret = NULL, updated_at = NOW() WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("auth: disable totp: %w", err)
	}
	return nil
}

func (s *Service) ValidateTOTP(ctx context.Context, userID uuid.UUID, code string) error {
	var secret string
	err := s.db.QueryRowContext(ctx,
		`SELECT totp_secret FROM users WHERE id = $1 AND totp_enabled = true`, userID).Scan(&secret)
	if err != nil {
		return fmt.Errorf("auth: query totp: %w", err)
	}
	if !totp.Validate(code, secret) {
		return ErrInvalidTOTP
	}
	return nil
}

// ChangePassword verifies the current password before storing the new hash and
// invalidating every existing refresh token (force re-login on other devices).
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, current, next string) error {
	var hash string
	if err := s.db.QueryRowContext(ctx,
		`SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash); err != nil {
		return fmt.Errorf("auth: query password: %w", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)); err != nil {
		return ErrWrongPassword
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("auth: hash new password: %w", err)
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("auth: begin tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`, string(newHash), userID); err != nil {
		return fmt.Errorf("auth: update password: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("auth: revoke tokens: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auth: commit password change: %w", err)
	}
	return nil
}

// GetUserByID loads a full user row by id.
func (s *Service) GetUserByID(ctx context.Context, userID uuid.UUID) (*models.User, error) {
	var user models.User
	err := s.db.QueryRowxContext(ctx, selectUserByID, userID).StructScan(&user)
	if err != nil {
		return nil, fmt.Errorf("auth: get user: %w", err)
	}
	return &user, nil
}

func (s *Service) userByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	err := s.db.QueryRowxContext(ctx, selectUserByEmail, email).StructScan(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Service) totpSecret(ctx context.Context, userID uuid.UUID) (string, error) {
	var secret string
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(totp_secret, '') FROM users WHERE id = $1`, userID).Scan(&secret); err != nil {
		return "", fmt.Errorf("auth: query totp secret: %w", err)
	}
	return secret, nil
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

const userColumns = `id, email, password_hash, full_name, COALESCE(phone, '') AS phone, role, account_type,
	COALESCE(totp_secret, '') AS totp_secret, totp_enabled, is_active, site_id,
	deletion_requested_at, created_at, updated_at`

var (
	selectUserByID    = `SELECT ` + userColumns + ` FROM users WHERE id = $1`
	selectUserByEmail = `SELECT ` + userColumns + ` FROM users WHERE email = $1`
)
