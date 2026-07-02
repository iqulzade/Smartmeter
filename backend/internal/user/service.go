// Package user owns the user profile and account lifecycle: viewing/updating a
// profile, KVKK deletion requests, and admin user management.
package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/smartmeter/backend/internal/models"
)

var (
	ErrNotFound    = errors.New("user: not found")
	ErrInvalidRole = errors.New("user: invalid role")
)

type Service struct {
	db  *sqlx.DB
	log *slog.Logger
}

func NewService(db *sqlx.DB, log *slog.Logger) *Service {
	return &Service{db: db, log: log}
}

const userColumns = `id, email, password_hash, full_name, COALESCE(phone, '') AS phone, role, account_type,
	COALESCE(totp_secret, '') AS totp_secret, totp_enabled, is_active, site_id,
	deletion_requested_at, created_at, updated_at`

// GetByID loads a user, returning ErrNotFound when absent.
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	var u models.User
	err := s.db.QueryRowxContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id).StructScan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("user: get by id: %w", err)
	}
	return &u, nil
}

// UpdateProfile updates the mutable profile fields and returns the fresh row.
func (s *Service) UpdateProfile(ctx context.Context, id uuid.UUID, fullName, phone string) (*models.User, error) {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET full_name = $1, phone = $2, updated_at = NOW() WHERE id = $3`,
		fullName, phone, id,
	)
	if err != nil {
		return nil, fmt.Errorf("user: update profile: %w", err)
	}
	return s.GetByID(ctx, id)
}

// RequestDeletion starts the KVKK erasure flow: the account is deactivated and
// flagged immediately; personal data is purged after 30 days by PurgeExpiredDeletions.
func (s *Service) RequestDeletion(ctx context.Context, id uuid.UUID) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("user: begin tx: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`UPDATE users SET deletion_requested_at = NOW(), is_active = false, updated_at = NOW()
		 WHERE id = $1 AND deletion_requested_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("user: flag deletion: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Either the user does not exist or deletion was already requested.
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE user_id = $1`, id); err != nil {
		return fmt.Errorf("user: revoke tokens: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("user: commit deletion request: %w", err)
	}
	return nil
}

// PurgeExpiredDeletions anonymises users whose deletion was requested more than
// 30 days ago. Intended to be called periodically by a scheduled job (KVKK 30
// day rule). Returns the number of users purged.
func (s *Service) PurgeExpiredDeletions(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users SET
			email = 'deleted-' || id || '@anonymized.local',
			full_name = 'Silinmiş Kullanıcı',
			phone = NULL,
			password_hash = '',
			totp_secret = NULL,
			totp_enabled = false
		WHERE deletion_requested_at IS NOT NULL
		  AND deletion_requested_at < NOW() - INTERVAL '30 days'
		  AND email NOT LIKE 'deleted-%@anonymized.local'`)
	if err != nil {
		return 0, fmt.Errorf("user: purge deletions: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// List returns a paginated slice of users plus the total count (admin).
func (s *Service) List(ctx context.Context, limit, offset int) ([]models.User, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("user: count: %w", err)
	}

	users := []models.User{}
	rows, err := s.db.QueryxContext(ctx,
		`SELECT `+userColumns+` FROM users ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("user: list: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var u models.User
		if err := rows.StructScan(&u); err != nil {
			return nil, 0, fmt.Errorf("user: scan: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("user: rows: %w", err)
	}
	return users, total, nil
}

// UpdateRole changes a user's RBAC role (admin only).
func (s *Service) UpdateRole(ctx context.Context, id uuid.UUID, role models.Role) error {
	if !role.Valid() {
		return ErrInvalidRole
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET role = $1, updated_at = NOW() WHERE id = $2`, role, id)
	if err != nil {
		return fmt.Errorf("user: update role: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateStatus activates or deactivates a user (admin only).
func (s *Service) UpdateStatus(ctx context.Context, id uuid.UUID, active bool) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE users SET is_active = $1, updated_at = NOW() WHERE id = $2`, active, id)
	if err != nil {
		return fmt.Errorf("user: update status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
