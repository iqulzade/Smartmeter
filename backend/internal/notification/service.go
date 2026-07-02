// Package notification is the in-app notification centre plus best-effort
// delivery to external channels (email, push). Every user-facing event persists
// one notification row so the user sees it in the app; delivery to email/push is
// additive and must never break the triggering request. Event helpers run
// asynchronously with a detached context so a slow mail server never delays the
// user's request.
package notification

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/email"
	"github.com/smartmeter/backend/internal/platform/push"
)

// defaultListLimit caps how many notifications a single list call returns.
const defaultListLimit = 50

type Service struct {
	db    *sqlx.DB
	email email.Sender
	push  push.Sender
	log   *slog.Logger
}

func NewService(db *sqlx.DB, emailSender email.Sender, pushSender push.Sender, log *slog.Logger) *Service {
	return &Service{db: db, email: emailSender, push: pushSender, log: log}
}

const notificationSelect = `
	SELECT id, user_id, type, title, body, is_read, read_at, created_at
	FROM notifications`

// List returns a user's notifications, newest first (capped).
func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]models.Notification, error) {
	rows, err := s.db.QueryxContext(ctx,
		notificationSelect+` WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`,
		userID, defaultListLimit)
	if err != nil {
		return nil, fmt.Errorf("notification: list: %w", err)
	}
	defer rows.Close()

	items := []models.Notification{}
	for rows.Next() {
		var n models.Notification
		if err := rows.StructScan(&n); err != nil {
			return nil, fmt.Errorf("notification: scan: %w", err)
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notification: rows: %w", err)
	}
	return items, nil
}

// UnreadCount returns how many unread notifications a user has (badge).
func (s *Service) UnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	if err := s.db.GetContext(ctx, &n,
		`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND is_read = FALSE`, userID); err != nil {
		return 0, fmt.Errorf("notification: unread count: %w", err)
	}
	return n, nil
}

// MarkRead marks one notification read. It scopes by user_id so a caller can
// only touch their own rows; a miss returns ErrNotFound.
func (s *Service) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE notifications SET is_read = TRUE, read_at = NOW()
		 WHERE id = $1 AND user_id = $2 AND is_read = FALSE`, id, userID)
	if err != nil {
		return fmt.Errorf("notification: mark read: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("notification: rows affected: %w", err)
	}
	if affected == 0 {
		// Either the row does not exist / isn't the caller's, or it was already
		// read. Verify existence to distinguish a genuine 404.
		var exists bool
		if err := s.db.GetContext(ctx, &exists,
			`SELECT EXISTS(SELECT 1 FROM notifications WHERE id = $1 AND user_id = $2)`, id, userID); err != nil {
			return fmt.Errorf("notification: exists check: %w", err)
		}
		if !exists {
			return ErrNotFound
		}
	}
	return nil
}

// MarkAllRead marks every unread notification of a user as read.
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE notifications SET is_read = TRUE, read_at = NOW()
		 WHERE user_id = $1 AND is_read = FALSE`, userID); err != nil {
		return fmt.Errorf("notification: mark all read: %w", err)
	}
	return nil
}

// RegisterDevice stores (or refreshes) a push token for the user. A token is
// globally unique; re-registering re-points it at the current user.
func (s *Service) RegisterDevice(ctx context.Context, userID uuid.UUID, token, platform string) error {
	if token == "" {
		return ErrInvalidDevice
	}
	if platform == "" {
		platform = models.PushPlatformWeb
	}
	if !models.ValidPushPlatform(platform) {
		return ErrInvalidDevice
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO push_devices (user_id, token, platform)
		VALUES ($1, $2, $3)
		ON CONFLICT (token)
		DO UPDATE SET user_id = EXCLUDED.user_id, platform = EXCLUDED.platform, last_seen_at = NOW()`,
		userID, token, platform); err != nil {
		return fmt.Errorf("notification: register device: %w", err)
	}
	return nil
}

// UnregisterDevice removes a push token owned by the user (e.g. on logout).
func (s *Service) UnregisterDevice(ctx context.Context, userID uuid.UUID, token string) error {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM push_devices WHERE user_id = $1 AND token = $2`, userID, token); err != nil {
		return fmt.Errorf("notification: unregister device: %w", err)
	}
	return nil
}

// Notify persists a notification and delivers it to the user's email and push
// devices. Persistence errors are returned; delivery is best-effort (logged).
func (s *Service) Notify(ctx context.Context, userID uuid.UUID, c content) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO notifications (user_id, type, title, body) VALUES ($1, $2, $3, $4)`,
		userID, c.Type, c.Title, c.Body); err != nil {
		return fmt.Errorf("notification: insert: %w", err)
	}
	s.deliver(ctx, userID, c)
	return nil
}

// deliver sends the notification to the user's email and registered push
// devices. All failures are swallowed (logged) — the in-app record already
// exists and is the source of truth.
func (s *Service) deliver(ctx context.Context, userID uuid.UUID, c content) {
	var addr string
	if err := s.db.GetContext(ctx, &addr,
		`SELECT email FROM users WHERE id = $1`, userID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.log.Warn("notification: load email", slog.Any("error", err))
	}
	if addr != "" {
		if err := s.email.Send(ctx, email.Message{To: addr, Subject: c.Title, Body: c.Body}); err != nil {
			s.log.Warn("notification: email delivery failed", slog.Any("error", err))
		}
	}

	var tokens []string
	if err := s.db.SelectContext(ctx, &tokens,
		`SELECT token FROM push_devices WHERE user_id = $1`, userID); err != nil {
		s.log.Warn("notification: load devices", slog.Any("error", err))
	}
	if len(tokens) > 0 {
		if err := s.push.Send(ctx, push.Message{
			Tokens: tokens, Title: c.Title, Body: c.Body,
			Data: map[string]string{"type": string(c.Type)},
		}); err != nil {
			s.log.Warn("notification: push delivery failed", slog.Any("error", err))
		}
	}
}

// async runs Notify in the background with a detached context so a slow channel
// never delays the caller's request. Used by the event helpers below.
func (s *Service) async(userID uuid.UUID, c content) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.Notify(ctx, userID, c); err != nil {
			s.log.Error("notification: async notify failed",
				slog.String("user_id", userID.String()),
				slog.String("type", string(c.Type)),
				slog.Any("error", err))
		}
	}()
}

// --- Event helpers (fire-and-forget) --------------------------------------
// These satisfy the narrow Notifier interfaces declared by the payment and
// meter packages, keeping those domains decoupled from this one.

// NotifyPaymentResult notifies the user of a payment outcome.
func (s *Service) NotifyPaymentResult(userID uuid.UUID, invoiceNumber string, success bool) {
	s.async(userID, paymentResultContent(invoiceNumber, success))
}

// NotifyOwnershipVerified notifies the user that a meter's ownership was
// verified.
func (s *Service) NotifyOwnershipVerified(userID uuid.UUID, serial string) {
	s.async(userID, ownershipVerifiedContent(serial))
}

// NotifyPremiumActivated notifies the user that their Premium plan is active.
func (s *Service) NotifyPremiumActivated(userID uuid.UUID) {
	s.async(userID, premiumActivatedContent())
}
