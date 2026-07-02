// Package payment turns an unpaid invoice into a hosted-checkout session and
// settles it from the provider callback. Card data never reaches this service —
// the provider hosts the form; we only persist references and the outcome and,
// on a confirmed success, mark the invoice paid.
package payment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/smartmeter/backend/internal/invoice"
	"github.com/smartmeter/backend/internal/models"
)

// Notifier is the narrow slice of the notification service this package needs.
// It is optional (may be nil) so tests and mock setups can omit it.
type Notifier interface {
	NotifyPaymentResult(userID uuid.UUID, invoiceNumber string, success bool)
	NotifyPremiumActivated(userID uuid.UUID)
}

// Subscriptions is the narrow slice of the subscription service this package
// needs to sell and activate the Premium plan.
type Subscriptions interface {
	ActivePlan(ctx context.Context, userID uuid.UUID) models.Plan
	ActivatePremium(ctx context.Context, userID uuid.UUID) error
}

type Service struct {
	db          *sqlx.DB
	invoices    *invoice.Service
	subs        Subscriptions
	provider    Provider
	callbackURL string
	notifier    Notifier
	log         *slog.Logger
}

func NewService(db *sqlx.DB, invoices *invoice.Service, subs Subscriptions, provider Provider, callbackURL string, notifier Notifier, log *slog.Logger) *Service {
	return &Service{db: db, invoices: invoices, subs: subs, provider: provider, callbackURL: callbackURL, notifier: notifier, log: log}
}

// Invoices exposes the invoice service so the handler can load + access-check an
// invoice before starting its payment.
func (s *Service) Invoices() *invoice.Service { return s.invoices }

// buyer holds the minimal customer fields the gateway needs.
type buyer struct {
	Email    string `db:"email"`
	FullName string `db:"full_name"`
}

// StartPayment creates a pending payment for an unpaid invoice and initialises a
// hosted checkout. actorID is the paying (authenticated) user.
func (s *Service) StartPayment(ctx context.Context, inv *invoice.InvoiceView, actorID uuid.UUID) (*StartResponse, error) {
	if inv.Status == models.InvoiceStatusPaid {
		return nil, ErrAlreadyPaid
	}

	var b buyer
	err := s.db.QueryRowxContext(ctx,
		`SELECT email, full_name FROM users WHERE id = $1`, actorID).StructScan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, fmt.Errorf("payment: load buyer: %w", err)
	}

	conversationID := uuid.New()
	paymentID := uuid.New()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO payments (id, invoice_id, purpose, user_id, provider, conversation_id, status, price, currency)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		paymentID, inv.ID, models.PaymentPurposeInvoice, actorID, s.provider.Name(), conversationID,
		models.PaymentStatusPending, inv.Total, inv.Currency,
	); err != nil {
		return nil, fmt.Errorf("payment: create pending: %w", err)
	}

	res, err := s.provider.StartCheckout(ctx, CheckoutInput{
		ConversationID: conversationID.String(),
		Price:          inv.Total,
		Currency:       "TRY",
		CallbackURL:    s.callbackURL,
		Buyer:          BuyerInfo{ID: actorID.String(), Name: b.FullName, Email: b.Email, City: deref(inv.CityName)},
		Item: ItemInfo{
			ID:       inv.ID.String(),
			Name:     fmt.Sprintf("%s faturası %s", inv.UtilityType, inv.PeriodStart.Format("2006-01")),
			Category: "Utility",
		},
	})
	if err != nil {
		s.markFailed(ctx, paymentID, "init_failed", err.Error())
		return nil, err
	}

	if _, err := s.db.ExecContext(ctx,
		`UPDATE payments SET provider_token = $1, updated_at = NOW() WHERE id = $2`,
		res.Token, paymentID); err != nil {
		return nil, fmt.Errorf("payment: save token: %w", err)
	}

	return &StartResponse{PaymentID: paymentID, FormContent: res.FormContent, PageURL: res.PageURL}, nil
}

// StartPremium creates a pending premium purchase and initialises a hosted
// checkout for the fixed monthly price. The caller (handler) must have already
// verified the account is individual (Premium is individual-only).
func (s *Service) StartPremium(ctx context.Context, actorID uuid.UUID) (*StartResponse, error) {
	if s.subs != nil && s.subs.ActivePlan(ctx, actorID) == models.PlanPremium {
		return nil, ErrAlreadyPremium
	}

	var b buyer
	err := s.db.QueryRowxContext(ctx,
		`SELECT email, full_name FROM users WHERE id = $1`, actorID).StructScan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, fmt.Errorf("payment: load buyer: %w", err)
	}

	conversationID := uuid.New()
	paymentID := uuid.New()
	price := models.PremiumMonthlyPrice
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO payments (id, invoice_id, purpose, user_id, provider, conversation_id, status, price, currency)
		VALUES ($1, NULL, $2, $3, $4, $5, $6, $7, $8)`,
		paymentID, models.PaymentPurposePremium, actorID, s.provider.Name(), conversationID,
		models.PaymentStatusPending, price, models.Currency,
	); err != nil {
		return nil, fmt.Errorf("payment: create pending premium: %w", err)
	}

	res, err := s.provider.StartCheckout(ctx, CheckoutInput{
		ConversationID: conversationID.String(),
		Price:          price,
		Currency:       "TRY",
		CallbackURL:    s.callbackURL,
		Buyer:          BuyerInfo{ID: actorID.String(), Name: b.FullName, Email: b.Email, City: "İstanbul"},
		Item: ItemInfo{
			ID:       "premium-monthly",
			Name:     "SmartMeter Premium (1 ay)",
			Category: "Subscription",
		},
	})
	if err != nil {
		s.markFailed(ctx, paymentID, "init_failed", err.Error())
		return nil, err
	}

	if _, err := s.db.ExecContext(ctx,
		`UPDATE payments SET provider_token = $1, updated_at = NOW() WHERE id = $2`,
		res.Token, paymentID); err != nil {
		return nil, fmt.Errorf("payment: save token: %w", err)
	}

	return &StartResponse{PaymentID: paymentID, FormContent: res.FormContent, PageURL: res.PageURL}, nil
}

// HandleCallback confirms a checkout from its token and settles it on success:
// an invoice payment marks the invoice paid; a premium purchase activates the
// Premium plan. Idempotent: a second callback for an already-successful payment
// is a no-op that still reports success.
func (s *Service) HandleCallback(ctx context.Context, token string) (*CallbackOutcome, error) {
	var p models.Payment
	err := s.db.QueryRowxContext(ctx, `
		SELECT id, invoice_id, purpose, user_id, provider, conversation_id, provider_token, provider_ref,
		       status, price, currency, error_code, error_message, created_at, updated_at
		FROM payments WHERE provider_token = $1`, token).StructScan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("payment: load by token: %w", err)
	}

	// Already settled successfully: nothing to do.
	if p.Status == models.PaymentStatusSuccess {
		return s.outcome(p, true), nil
	}

	result, err := s.provider.FetchResult(ctx, token, p.ConversationID.String())
	if err != nil {
		return nil, err
	}

	if !result.Success {
		s.markFailed(ctx, p.ID, result.ErrorCode, result.ErrorMessage)
		s.notify(ctx, p, false)
		return s.outcome(p, false), nil
	}

	if p.Purpose == models.PaymentPurposePremium {
		if err := s.settlePremium(ctx, p, result.Ref); err != nil {
			return nil, err
		}
	} else {
		if err := s.settle(ctx, p, result.Ref); err != nil {
			return nil, err
		}
	}
	s.notify(ctx, p, true)
	return s.outcome(p, true), nil
}

// outcome builds the callback result carrying the purpose for redirect routing.
func (s *Service) outcome(p models.Payment, success bool) *CallbackOutcome {
	return &CallbackOutcome{Purpose: p.Purpose, InvoiceID: p.InvoiceID, UserID: p.UserID, Success: success}
}

// notify sends a best-effort result notification: premium activation or an
// invoice payment result. No-ops when no notifier or user is set.
func (s *Service) notify(ctx context.Context, p models.Payment, success bool) {
	if s.notifier == nil || p.UserID == nil {
		return
	}
	if p.Purpose == models.PaymentPurposePremium {
		if success {
			s.notifier.NotifyPremiumActivated(*p.UserID)
		}
		return
	}
	number := ""
	if p.InvoiceID != nil {
		number = p.InvoiceID.String()
		if inv, err := s.invoices.GetByID(ctx, *p.InvoiceID); err == nil {
			number = inv.InvoiceNumber
		}
	}
	s.notifier.NotifyPaymentResult(*p.UserID, number, success)
}

// settlePremium marks the payment successful and activates the Premium plan.
func (s *Service) settlePremium(ctx context.Context, p models.Payment, ref string) error {
	if p.UserID == nil {
		return fmt.Errorf("payment: premium payment %s has no user", p.ID)
	}
	if err := s.subs.ActivatePremium(ctx, *p.UserID); err != nil {
		return fmt.Errorf("payment: activate premium: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE payments SET status = $1, provider_ref = $2, error_code = NULL, error_message = NULL, updated_at = NOW()
		 WHERE id = $3`,
		models.PaymentStatusSuccess, ref, p.ID); err != nil {
		return fmt.Errorf("payment: mark premium success: %w", err)
	}
	return nil
}

// settle marks the payment successful and the invoice paid in one transaction.
func (s *Service) settle(ctx context.Context, p models.Payment, ref string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("payment: begin settle: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE payments SET status = $1, provider_ref = $2, error_code = NULL, error_message = NULL, updated_at = NOW()
		 WHERE id = $3`,
		models.PaymentStatusSuccess, ref, p.ID); err != nil {
		return fmt.Errorf("payment: mark success: %w", err)
	}
	// Only flip an unpaid invoice; never overwrite an already-paid one.
	if _, err := tx.ExecContext(ctx,
		`UPDATE invoices SET status = $1, paid_at = NOW() WHERE id = $2 AND status <> $1`,
		models.InvoiceStatusPaid, p.InvoiceID); err != nil {
		return fmt.Errorf("payment: mark invoice paid: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("payment: commit settle: %w", err)
	}
	return nil
}

func (s *Service) markFailed(ctx context.Context, paymentID uuid.UUID, code, message string) {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE payments SET status = $1, error_code = $2, error_message = $3, updated_at = NOW() WHERE id = $4`,
		models.PaymentStatusFailed, nullStr(code), nullStr(message), paymentID); err != nil {
		s.log.Error("payment: mark failed", slog.Any("error", err), slog.String("payment_id", paymentID.String()))
	}
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
