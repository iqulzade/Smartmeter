package payment

import "errors"

var (
	ErrInvoiceNotFound = errors.New("payment: invoice not found")
	ErrForbidden       = errors.New("payment: invoice not accessible by user")
	ErrAlreadyPaid     = errors.New("payment: invoice already paid")
	ErrPaymentNotFound = errors.New("payment: payment not found for token")
	ErrAlreadyPremium  = errors.New("payment: user already on premium plan")
)
