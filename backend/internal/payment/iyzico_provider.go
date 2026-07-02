package payment

import (
	"context"
	"fmt"
	"strings"

	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/iyzico"
)

// iyzicoProvider adapts the low-level İyzico client to the Provider interface.
type iyzicoProvider struct {
	client *iyzico.Client
}

// NewIyzicoProvider wraps an İyzico client as a payment Provider.
func NewIyzicoProvider(client *iyzico.Client) Provider {
	return &iyzicoProvider{client: client}
}

func (p *iyzicoProvider) Name() string { return models.PaymentProviderIyzico }

func (p *iyzicoProvider) StartCheckout(ctx context.Context, in CheckoutInput) (CheckoutResult, error) {
	price := iyzico.FormatPrice(in.Price)
	name, surname := splitName(in.Buyer.Name)
	city := in.Buyer.City
	if city == "" {
		city = "İstanbul"
	}

	req := iyzico.InitializeRequest{
		Locale:              "tr",
		ConversationID:      in.ConversationID,
		Price:               price,
		PaidPrice:           price,
		Currency:            in.Currency,
		BasketID:            in.ConversationID,
		PaymentGroup:        "PRODUCT",
		CallbackURL:         in.CallbackURL,
		EnabledInstallments: []int{1},
		Buyer: iyzico.Buyer{
			ID:                  in.Buyer.ID,
			Name:                name,
			Surname:             surname,
			Email:               gatewayEmail(in.Buyer.Email),
			IdentityNumber:      "74300864791", // İyzico sandbox sample TCKN
			RegistrationAddress: city,
			IP:                  "85.34.78.112",
			City:                city,
			Country:             "Turkey",
		},
		ShippingAddress: iyzico.Address{ContactName: in.Buyer.Name, City: city, Country: "Turkey", Address: city},
		BillingAddress:  iyzico.Address{ContactName: in.Buyer.Name, City: city, Country: "Turkey", Address: city},
		BasketItems: []iyzico.BasketItem{{
			ID: in.Item.ID, Name: in.Item.Name, Category1: in.Item.Category, ItemType: "VIRTUAL", Price: price,
		}},
	}

	res, err := p.client.InitializeCheckoutForm(ctx, req)
	if err != nil {
		return CheckoutResult{}, fmt.Errorf("payment: iyzico initialize: %w", err)
	}
	if !res.OK() {
		return CheckoutResult{}, fmt.Errorf("payment: iyzico initialize rejected: %s %s", res.ErrorCode, res.ErrorMessage)
	}
	return CheckoutResult{Token: res.Token, FormContent: res.CheckoutFormContent, PageURL: res.PaymentPageURL}, nil
}

func (p *iyzicoProvider) FetchResult(ctx context.Context, token, conversationID string) (PaymentResult, error) {
	res, err := p.client.RetrieveCheckoutForm(ctx, token, conversationID)
	if err != nil {
		return PaymentResult{}, fmt.Errorf("payment: iyzico retrieve: %w", err)
	}
	if !res.OK() {
		return PaymentResult{Success: false, ErrorCode: res.ErrorCode, ErrorMessage: res.ErrorMessage}, nil
	}
	if !res.Paid() {
		return PaymentResult{Success: false, ErrorCode: res.PaymentStatus, ErrorMessage: "Ödeme tamamlanmadı"}, nil
	}
	return PaymentResult{Success: true, Ref: res.PaymentID}, nil
}

// gatewayEmail returns an email the gateway accepts. İyzico rejects reserved
// TLDs (.test/.example/…) used by demo accounts, so those are remapped to .com;
// a missing/malformed address falls back to a valid placeholder. Real user
// emails pass through unchanged.
func gatewayEmail(email string) string {
	email = strings.TrimSpace(email)
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 || !strings.Contains(email[at+1:], ".") {
		return "musteri@smartmeter.com"
	}
	local, domain := email[:at], email[at+1:]
	for _, tld := range []string{".test", ".example", ".invalid", ".localhost"} {
		if strings.HasSuffix(strings.ToLower(domain), tld) {
			return local + "@" + strings.TrimSuffix(domain, tld) + ".com"
		}
	}
	return email
}

// splitName separates a full name into first/last for İyzico. A single token
// gets a placeholder surname (İyzico requires both).
func splitName(full string) (name, surname string) {
	full = strings.TrimSpace(full)
	if full == "" {
		return "Müşteri", "-"
	}
	parts := strings.Fields(full)
	if len(parts) == 1 {
		return parts[0], "-"
	}
	return strings.Join(parts[:len(parts)-1], " "), parts[len(parts)-1]
}
