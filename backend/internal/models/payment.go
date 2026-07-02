package models

import (
	"time"

	"github.com/google/uuid"
)

// PaymentStatus is the lifecycle of a single payment attempt.
type PaymentStatus string

const (
	PaymentStatusPending PaymentStatus = "pending"
	PaymentStatusSuccess PaymentStatus = "success"
	PaymentStatusFailed  PaymentStatus = "failed"
)

// Payment providers.
const PaymentProviderIyzico = "iyzico"

// PaymentPurpose distinguishes what a payment settles.
type PaymentPurpose string

const (
	PaymentPurposeInvoice PaymentPurpose = "invoice"
	PaymentPurposePremium PaymentPurpose = "premium"
)

// PremiumMonthlyPrice is the individual Premium plan price (₺/month).
const PremiumMonthlyPrice = 49.0

// Payment records one payment attempt through a provider (invoice settlement or
// premium purchase). No card data is stored — only provider references and the
// outcome. InvoiceID is nil for a premium purchase.
type Payment struct {
	ID             uuid.UUID      `db:"id"              json:"id"`
	InvoiceID      *uuid.UUID     `db:"invoice_id"      json:"invoice_id,omitempty"`
	Purpose        PaymentPurpose `db:"purpose"         json:"purpose"`
	UserID         *uuid.UUID     `db:"user_id"         json:"-"`
	Provider       string         `db:"provider"        json:"provider"`
	ConversationID uuid.UUID      `db:"conversation_id" json:"-"`
	ProviderToken  *string        `db:"provider_token"  json:"-"`
	ProviderRef    *string        `db:"provider_ref"    json:"provider_ref,omitempty"`
	Status         PaymentStatus  `db:"status"          json:"status"`
	Price          float64        `db:"price"           json:"price"`
	Currency       string         `db:"currency"        json:"currency"`
	ErrorCode      *string        `db:"error_code"      json:"error_code,omitempty"`
	ErrorMessage   *string        `db:"error_message"   json:"error_message,omitempty"`
	CreatedAt      time.Time      `db:"created_at"      json:"created_at"`
	UpdatedAt      time.Time      `db:"updated_at"      json:"updated_at"`
}
