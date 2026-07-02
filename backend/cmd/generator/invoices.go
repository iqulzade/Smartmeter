package main

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/smartmeter/backend/internal/models"
)

type invoiceMeter struct {
	ID          uuid.UUID          `db:"id"`
	UserID      *uuid.UUID         `db:"user_id"`
	SiteID      *uuid.UUID         `db:"site_id"`
	UtilityType models.UtilityType `db:"utility_type"`
}

// monthRollup is one meter-month consumption total.
type monthRollup struct {
	Period      time.Time `db:"period"`
	Consumption float64   `db:"consumption"`
}

// runInvoices materialises one monthly invoice per demo meter from the seeded
// readings. Completed months only (the current month is still accruing). It
// clears prior invoices for these meters first, so re-runs stay idempotent and
// keep payment statuses fresh relative to "now".
func runInvoices(pg *sqlx.DB, log *slog.Logger) error {
	var meters []invoiceMeter
	err := pg.Select(&meters, `
		SELECT id, user_id, site_id, utility_type FROM meters
		WHERE user_id IS NOT NULL
		   OR site_id IN (SELECT site_id FROM users WHERE account_type = 'site' AND site_id IS NOT NULL)`)
	if err != nil {
		return fmt.Errorf("invoices: select meters: %w", err)
	}
	if len(meters) == 0 {
		log.Warn("invoices: no demo meters; run import/demo first")
		return nil
	}

	ids := make([]uuid.UUID, len(meters))
	for i, m := range meters {
		ids[i] = m.ID
	}
	if _, err := pg.Exec(`DELETE FROM invoices WHERE meter_id = ANY($1)`, pq.Array(ids)); err != nil {
		return fmt.Errorf("invoices: clear previous: %w", err)
	}

	tx, err := pg.Begin()
	if err != nil {
		return fmt.Errorf("invoices: begin tx: %w", err)
	}
	stmt, err := tx.Prepare(`
		INSERT INTO invoices (
			meter_id, user_id, site_id, utility_type, invoice_number,
			period_start, period_end, consumption, unit, unit_price,
			subtotal, fixed_charge, tax_rate, tax_amount, total, currency,
			status, issued_at, due_date, paid_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("invoices: prepare insert: %w", err)
	}
	defer stmt.Close()

	var count int64
	for _, m := range meters {
		var months []monthRollup
		if err := pg.Select(&months, `
			SELECT date_trunc('month', time) AS period, COALESCE(SUM(value), 0) AS consumption
			FROM meter_readings
			WHERE meter_id = $1 AND time < date_trunc('month', now())
			GROUP BY period ORDER BY period`, m.ID); err != nil {
			tx.Rollback()
			return fmt.Errorf("invoices: rollup %s: %w", m.ID, err)
		}

		for i, r := range months {
			inv := buildInvoice(m, r, i, len(months))
			if _, err := stmt.Exec(
				inv.MeterID, nullableUUID(inv.UserID), nullableUUID(inv.SiteID), inv.UtilityType, inv.InvoiceNumber,
				inv.PeriodStart, inv.PeriodEnd, inv.Consumption, inv.Unit, inv.UnitPrice,
				inv.Subtotal, inv.FixedCharge, inv.TaxRate, inv.TaxAmount, inv.Total, inv.Currency,
				inv.Status, inv.IssuedAt, inv.DueDate, nullableTime(inv.PaidAt),
			); err != nil {
				tx.Rollback()
				return fmt.Errorf("invoices: insert %s: %w", inv.InvoiceNumber, err)
			}
			count++
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("invoices: commit: %w", err)
	}

	log.Info("invoices: generated", slog.Int("meters", len(meters)), slog.Int64("invoices", count))
	return nil
}

// buildInvoice assembles one invoice from a meter and a month rollup. Status is
// assigned by recency so every meter shows the full demo mix: the most recent
// month is the open/current bill (unpaid), the one before it lapsed (overdue),
// and everything older is settled (paid).
func buildInvoice(m invoiceMeter, r monthRollup, idx, n int) models.Invoice {
	periodEnd := r.Period.AddDate(0, 1, 0)
	issued := periodEnd
	due := dueDate(r.Period)
	charge := models.CalcCharge(m.UtilityType, r.Consumption)

	inv := models.Invoice{
		MeterID:       m.ID,
		UserID:        m.UserID,
		SiteID:        m.SiteID,
		UtilityType:   m.UtilityType,
		InvoiceNumber: invoiceNumber(m.ID, r.Period),
		PeriodStart:   r.Period,
		PeriodEnd:     periodEnd,
		Consumption:   charge.Consumption,
		Unit:          m.UtilityType.Unit(),
		UnitPrice:     charge.UnitPrice,
		Subtotal:      charge.Subtotal,
		FixedCharge:   charge.FixedCharge,
		TaxRate:       charge.TaxRate,
		TaxAmount:     charge.TaxAmount,
		Total:         charge.Total,
		Currency:      models.Currency,
		IssuedAt:      issued,
		DueDate:       due,
	}

	switch idx {
	case n - 1: // most recent: the open/current bill
		inv.Status = models.InvoiceStatusUnpaid
	case n - 2: // the one before lapsed past its due date
		inv.Status = models.InvoiceStatusOverdue
	default: // settled
		inv.Status = models.InvoiceStatusPaid
		paid := due.AddDate(0, 0, -2)
		inv.PaidAt = &paid
	}
	return inv
}

// dueDate is 15 days after the bill is issued (the first day after the period).
func dueDate(period time.Time) time.Time {
	return period.AddDate(0, 1, 0).AddDate(0, 0, 15)
}

// invoiceNumber is deterministic per meter+month, so re-runs are stable and the
// global UNIQUE(invoice_number) constraint holds (meter id is unique).
func invoiceNumber(meterID uuid.UUID, period time.Time) string {
	hex := strings.ReplaceAll(meterID.String(), "-", "")
	return fmt.Sprintf("SM-%s-%s", period.Format("200601"), hex[:12])
}

// nullableTime yields a value safe for SQL: NULL when the pointer is nil.
func nullableTime(t *time.Time) interface{} {
	if t == nil {
		return nil
	}
	return *t
}
