// Package subscription manages the billing/feature axis: which plan a user is
// on and which features that grants. Entitlement resolution lives in the models
// catalogue; this package owns persistence and lifecycle.
package subscription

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

// ErrNotFound is returned when a user has no active subscription.
var ErrNotFound = errors.New("subscription: no active subscription")

type Service struct {
	db  *sqlx.DB
	log *slog.Logger
}

func NewService(db *sqlx.DB, log *slog.Logger) *Service {
	return &Service{db: db, log: log}
}

const activeStatuses = "('trialing','active','past_due')"

// CreateDefault provisions the free plan for a newly registered user.
func (s *Service) CreateDefault(ctx context.Context, userID uuid.UUID) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO subscriptions (user_id, plan, status) VALUES ($1, $2, $3)`,
		userID, models.PlanFree, models.SubStatusActive,
	)
	if err != nil {
		return fmt.Errorf("subscription: create default: %w", err)
	}
	return nil
}

// ActivePlan returns the user's current plan, defaulting to free when no active
// subscription exists so feature checks always have a safe baseline.
func (s *Service) ActivePlan(ctx context.Context, userID uuid.UUID) models.Plan {
	var plan models.Plan
	err := s.db.QueryRowContext(ctx,
		`SELECT plan FROM subscriptions
		 WHERE user_id = $1 AND status IN `+activeStatuses+`
		 ORDER BY created_at DESC LIMIT 1`, userID,
	).Scan(&plan)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.log.Warn("failed to resolve active plan, defaulting to free",
				slog.String("user_id", userID.String()), slog.Any("error", err))
		}
		return models.PlanFree
	}
	return plan
}

// ActivatePremium upgrades the user's active subscription to the Premium plan
// for one month. It updates the latest active row (every user has one from
// registration); if none exists it inserts a fresh Premium subscription. Called
// after a confirmed premium payment.
func (s *Service) ActivatePremium(ctx context.Context, userID uuid.UUID) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE subscriptions
		SET plan = $2, status = $3,
		    current_period_start = NOW(),
		    current_period_end = NOW() + INTERVAL '1 month',
		    updated_at = NOW()
		WHERE id = (
			SELECT id FROM subscriptions
			WHERE user_id = $1 AND status IN `+activeStatuses+`
			ORDER BY created_at DESC LIMIT 1
		)`,
		userID, models.PlanPremium, models.SubStatusActive)
	if err != nil {
		return fmt.Errorf("subscription: activate premium: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("subscription: rows affected: %w", err)
	}
	if affected == 0 {
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO subscriptions (user_id, plan, status, current_period_start, current_period_end)
			VALUES ($1, $2, $3, NOW(), NOW() + INTERVAL '1 month')`,
			userID, models.PlanPremium, models.SubStatusActive); err != nil {
			return fmt.Errorf("subscription: insert premium: %w", err)
		}
	}
	return nil
}

// GetActive returns the user's active subscription record.
func (s *Service) GetActive(ctx context.Context, userID uuid.UUID) (*models.Subscription, error) {
	var sub models.Subscription
	err := s.db.QueryRowxContext(ctx,
		`SELECT id, user_id, plan, status, current_period_start, current_period_end,
		        COALESCE(iyzico_subscription_ref, '') AS iyzico_subscription_ref,
		        COALESCE(iyzico_customer_ref, '') AS iyzico_customer_ref,
		        created_at, updated_at
		 FROM subscriptions
		 WHERE user_id = $1 AND status IN `+activeStatuses+`
		 ORDER BY created_at DESC LIMIT 1`, userID,
	).StructScan(&sub)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("subscription: get active: %w", err)
	}
	return &sub, nil
}
