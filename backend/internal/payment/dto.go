package payment

import (
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
)

// StartResponse is returned to the client to render the hosted payment form.
type StartResponse struct {
	PaymentID   uuid.UUID `json:"payment_id"`
	FormContent string    `json:"form_content"`
	PageURL     string    `json:"page_url,omitempty"`
}

// CallbackOutcome is the internal result of processing a provider callback.
// InvoiceID is set only for invoice payments (nil for premium purchases).
type CallbackOutcome struct {
	Purpose   models.PaymentPurpose
	InvoiceID *uuid.UUID
	UserID    *uuid.UUID
	Success   bool
}
