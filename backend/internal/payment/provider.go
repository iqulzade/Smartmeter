package payment

import "context"

// Provider abstracts a payment gateway so the service is decoupled from İyzico
// and can be mocked in tests / local dev. Implementations must never require or
// expose card data — the hosted form handles it.
type Provider interface {
	// StartCheckout initialises a hosted checkout and returns its token plus the
	// renderable form content / page URL.
	StartCheckout(ctx context.Context, in CheckoutInput) (CheckoutResult, error)
	// FetchResult confirms the final outcome for a checkout token (server-side).
	FetchResult(ctx context.Context, token, conversationID string) (PaymentResult, error)
	// Name is the provider identifier stored on the payment row.
	Name() string
}

// BuyerInfo is the minimal customer identity a gateway needs.
type BuyerInfo struct {
	ID      string
	Name    string
	Surname string
	Email   string
	City    string
}

// ItemInfo describes the thing being paid for (the invoice).
type ItemInfo struct {
	ID       string
	Name     string
	Category string
}

// CheckoutInput is the neutral request to start a payment.
type CheckoutInput struct {
	ConversationID string
	Price          float64
	Currency       string // ISO code, e.g. "TRY"
	CallbackURL    string
	Buyer          BuyerInfo
	Item           ItemInfo
}

// CheckoutResult is what the client needs to render the hosted form.
type CheckoutResult struct {
	Token       string
	FormContent string // HTML/JS to embed inline
	PageURL     string // standalone hosted page (fallback)
}

// PaymentResult is the confirmed outcome of a checkout.
type PaymentResult struct {
	Success      bool
	Ref          string // provider payment id
	ErrorCode    string
	ErrorMessage string
}
