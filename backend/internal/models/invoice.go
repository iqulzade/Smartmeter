package models

import (
	"time"

	"github.com/google/uuid"
)

// InvoiceStatus is the payment lifecycle of an invoice.
type InvoiceStatus string

const (
	InvoiceStatusPaid    InvoiceStatus = "paid"
	InvoiceStatusUnpaid  InvoiceStatus = "unpaid"
	InvoiceStatusOverdue InvoiceStatus = "overdue"
)

// Valid reports whether s is a known invoice status.
func (s InvoiceStatus) Valid() bool {
	switch s {
	case InvoiceStatusPaid, InvoiceStatusUnpaid, InvoiceStatusOverdue:
		return true
	default:
		return false
	}
}

// Invoice is a materialised monthly utility bill for a single meter. The charge
// breakdown is snapshotted at issue time so historical bills are immutable.
type Invoice struct {
	ID            uuid.UUID     `db:"id"             json:"id"`
	MeterID       uuid.UUID     `db:"meter_id"       json:"meter_id"`
	UserID        *uuid.UUID    `db:"user_id"        json:"-"`
	SiteID        *uuid.UUID    `db:"site_id"        json:"-"`
	UtilityType   UtilityType   `db:"utility_type"   json:"utility_type"`
	InvoiceNumber string        `db:"invoice_number" json:"invoice_number"`
	PeriodStart   time.Time     `db:"period_start"   json:"period_start"`
	PeriodEnd     time.Time     `db:"period_end"     json:"period_end"`
	Consumption   float64       `db:"consumption"    json:"consumption"`
	Unit          string        `db:"unit"           json:"unit"`
	UnitPrice     float64       `db:"unit_price"     json:"unit_price"`
	Subtotal      float64       `db:"subtotal"       json:"subtotal"`
	FixedCharge   float64       `db:"fixed_charge"   json:"fixed_charge"`
	TaxRate       float64       `db:"tax_rate"       json:"tax_rate"`
	TaxAmount     float64       `db:"tax_amount"     json:"tax_amount"`
	Total         float64       `db:"total"          json:"total"`
	Currency      string        `db:"currency"       json:"currency"`
	Status        InvoiceStatus `db:"status"         json:"status"`
	IssuedAt      time.Time     `db:"issued_at"      json:"issued_at"`
	DueDate       time.Time     `db:"due_date"       json:"due_date"`
	PaidAt        *time.Time    `db:"paid_at"        json:"paid_at,omitempty"`
	CreatedAt     time.Time     `db:"created_at"      json:"created_at"`
}
