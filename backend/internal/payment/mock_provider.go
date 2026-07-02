package payment

import (
	"context"
	"fmt"
	"html"
)

// MockProvider is a stand-in used in local dev when no İyzico credentials are
// configured. It renders a tiny form that posts the token straight to the
// callback and always confirms success, so the end-to-end flow works offline.
type MockProvider struct{}

// NewMockProvider returns a no-credentials payment provider for local dev.
func NewMockProvider() Provider { return &MockProvider{} }

func (p *MockProvider) Name() string { return "mock" }

func (p *MockProvider) StartCheckout(_ context.Context, in CheckoutInput) (CheckoutResult, error) {
	token := "mock-" + in.ConversationID
	// A minimal self-contained form mimicking the hosted İyzico form. The user
	// clicks "Öde" and the browser posts the token to our callback.
	form := fmt.Sprintf(`<form method="POST" action="%s" style="display:flex;flex-direction:column;gap:12px">
  <p style="margin:0;color:#5a6472">Test ödeme sağlayıcısı (mock) — gerçek kart gerekmez.</p>
  <input type="hidden" name="token" value="%s" />
  <button type="submit" style="height:48px;border:0;border-radius:9999px;background:#0c1322;color:#fff;font-weight:600;cursor:pointer">
    %s ₺ Öde (mock)
  </button>
</form>`, html.EscapeString(in.CallbackURL), html.EscapeString(token), html.EscapeString(fmt.Sprintf("%.2f", in.Price)))
	return CheckoutResult{Token: token, FormContent: form}, nil
}

func (p *MockProvider) FetchResult(_ context.Context, _, _ string) (PaymentResult, error) {
	return PaymentResult{Success: true, Ref: "mock-payment"}, nil
}
