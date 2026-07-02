// Package invoice serves materialised monthly utility invoices: listing a
// user's (or a site's) invoices and fetching one with its full charge breakdown.
// Invoices are produced by the demo generator (Faz 1) and, later, by a real
// billing source (Faz 2); this package only reads them.
package invoice

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type Service struct {
	db  *sqlx.DB
	log *slog.Logger
}

func NewService(db *sqlx.DB, log *slog.Logger) *Service {
	return &Service{db: db, log: log}
}

const invoiceViewSelect = `
	SELECT i.id, i.meter_id, i.user_id, i.site_id, i.utility_type, i.invoice_number,
	       i.period_start, i.period_end, i.consumption, i.unit, i.unit_price,
	       i.subtotal, i.fixed_charge, i.tax_rate, i.tax_amount, i.total, i.currency,
	       i.status, i.issued_at, i.due_date, i.paid_at, i.created_at,
	       m.serial_number, b.name AS building_name, s.name AS site_name, c.name AS city_name
	FROM invoices i
	JOIN meters m         ON m.id = i.meter_id
	LEFT JOIN buildings b ON b.id = m.building_id
	LEFT JOIN sites s     ON s.id = m.site_id
	LEFT JOIN districts d ON d.id = s.district_id
	LEFT JOIN cities c    ON c.id = d.city_id`

// ListForUser returns a user's invoices, newest billing period first.
func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]InvoiceView, error) {
	return s.list(ctx, invoiceViewSelect+` WHERE i.user_id = $1 ORDER BY i.period_start DESC`, userID)
}

// ListForSite returns every invoice of a site (site-manager scope).
func (s *Service) ListForSite(ctx context.Context, siteID uuid.UUID) ([]InvoiceView, error) {
	return s.list(ctx, invoiceViewSelect+` WHERE i.site_id = $1 ORDER BY i.period_start DESC, s.name`, siteID)
}

func (s *Service) list(ctx context.Context, q string, arg interface{}) ([]InvoiceView, error) {
	rows, err := s.db.QueryxContext(ctx, q, arg)
	if err != nil {
		return nil, fmt.Errorf("invoice: list: %w", err)
	}
	defer rows.Close()

	views := []InvoiceView{}
	for rows.Next() {
		var v InvoiceView
		if err := rows.StructScan(&v); err != nil {
			return nil, fmt.Errorf("invoice: scan: %w", err)
		}
		views = append(views, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("invoice: rows: %w", err)
	}
	return views, nil
}

// GetByID loads a single invoice (with location context) for detail and the
// caller's access check.
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*InvoiceView, error) {
	var v InvoiceView
	err := s.db.QueryRowxContext(ctx, invoiceViewSelect+` WHERE i.id = $1`, id).StructScan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("invoice: get by id: %w", err)
	}
	return &v, nil
}
