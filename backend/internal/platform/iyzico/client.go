// Package iyzico is a minimal HTTP client for the İyzico Checkout Form API:
// initialize a hosted payment form and retrieve its result. Only the two calls
// the platform needs are implemented. Card data never passes through here — the
// form is hosted by İyzico; we exchange a token for the outcome.
package iyzico

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

const (
	pathInitialize = "/payment/iyzipos/checkoutform/initialize/auth/ecom"
	pathRetrieve   = "/payment/iyzipos/checkoutform/auth/ecom/detail"

	// statusSuccess is the API-level status (HTTP is 200 even on logical failure).
	statusSuccess = "success"
	// PaymentSuccess is the retrieve-time payment outcome we treat as paid.
	PaymentSuccess = "SUCCESS"
)

// Client talks to the İyzico REST API using IYZWSv2 (HMAC-SHA256) auth.
type Client struct {
	apiKey    string
	secretKey string
	baseURL   string
	http      *http.Client
}

// New builds a client for the given credentials and base URL (sandbox or prod).
func New(apiKey, secretKey, baseURL string) *Client {
	return &Client{
		apiKey:    apiKey,
		secretKey: secretKey,
		baseURL:   baseURL,
		http:      &http.Client{Timeout: 20 * time.Second},
	}
}

// Address is a buyer billing/shipping address (İyzico requires both).
type Address struct {
	ContactName string `json:"contactName"`
	City        string `json:"city"`
	Country     string `json:"country"`
	Address     string `json:"address"`
}

// Buyer identifies the paying customer.
type Buyer struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Surname             string `json:"surname"`
	GsmNumber           string `json:"gsmNumber,omitempty"`
	Email               string `json:"email"`
	IdentityNumber      string `json:"identityNumber"`
	RegistrationAddress string `json:"registrationAddress"`
	IP                  string `json:"ip"`
	City                string `json:"city"`
	Country             string `json:"country"`
}

// BasketItem is one line of the order (the invoice, here).
type BasketItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Category1 string `json:"category1"`
	ItemType  string `json:"itemType"`
	Price     string `json:"price"`
}

// InitializeRequest is the Checkout Form initialize payload.
type InitializeRequest struct {
	Locale              string       `json:"locale"`
	ConversationID      string       `json:"conversationId"`
	Price               string       `json:"price"`
	PaidPrice           string       `json:"paidPrice"`
	Currency            string       `json:"currency"`
	BasketID            string       `json:"basketId"`
	PaymentGroup        string       `json:"paymentGroup"`
	CallbackURL         string       `json:"callbackUrl"`
	EnabledInstallments []int        `json:"enabledInstallments"`
	Buyer               Buyer        `json:"buyer"`
	ShippingAddress     Address      `json:"shippingAddress"`
	BillingAddress      Address      `json:"billingAddress"`
	BasketItems         []BasketItem `json:"basketItems"`
}

// InitializeResult is the initialize response.
type InitializeResult struct {
	Status              string `json:"status"`
	ErrorCode           string `json:"errorCode"`
	ErrorMessage        string `json:"errorMessage"`
	Token               string `json:"token"`
	CheckoutFormContent string `json:"checkoutFormContent"`
	PaymentPageURL      string `json:"paymentPageUrl"`
	ConversationID      string `json:"conversationId"`
}

// OK reports whether the call succeeded at the API level.
func (r InitializeResult) OK() bool { return r.Status == statusSuccess }

// RetrieveResult is the Checkout Form result response.
type RetrieveResult struct {
	Status         string  `json:"status"`
	ErrorCode      string  `json:"errorCode"`
	ErrorMessage   string  `json:"errorMessage"`
	PaymentStatus  string  `json:"paymentStatus"`
	PaymentID      string  `json:"paymentId"`
	ConversationID string  `json:"conversationId"`
	Price          float64 `json:"price"`
	PaidPrice      float64 `json:"paidPrice"`
}

// OK reports whether the call succeeded at the API level.
func (r RetrieveResult) OK() bool { return r.Status == statusSuccess }

// Paid reports a confirmed successful payment.
func (r RetrieveResult) Paid() bool { return r.OK() && r.PaymentStatus == PaymentSuccess }

// InitializeCheckoutForm starts a hosted payment form and returns its token and
// renderable content.
func (c *Client) InitializeCheckoutForm(ctx context.Context, req InitializeRequest) (*InitializeResult, error) {
	var out InitializeResult
	if err := c.post(ctx, pathInitialize, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RetrieveCheckoutForm fetches the final result for a form token. Always call
// this server-side to confirm the outcome — never trust the client.
func (c *Client) RetrieveCheckoutForm(ctx context.Context, token, conversationID string) (*RetrieveResult, error) {
	body := map[string]string{"locale": "tr", "conversationId": conversationID, "token": token}
	var out RetrieveResult
	if err := c.post(ctx, pathRetrieve, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FormatPrice renders a monetary amount the way İyzico expects (decimal string).
func FormatPrice(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func (c *Client) post(ctx context.Context, path string, reqBody, out any) error {
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("iyzico: marshal request: %w", err)
	}

	auth, rnd := c.authHeaders(path, body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("iyzico: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", auth)
	req.Header.Set("x-iyzi-rnd", rnd)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("iyzico: request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("iyzico: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("iyzico: unexpected status %d: %s", resp.StatusCode, string(respBody))
	}
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("iyzico: decode response: %w", err)
	}
	return nil
}

// authHeaders builds the IYZWSv2 Authorization header and the matching random
// key. signature = HMAC-SHA256(randomKey + uriPath + requestBody, secretKey),
// hex-encoded; the header carries base64("apiKey:..&randomKey:..&signature:..").
func (c *Client) authHeaders(uriPath string, body []byte) (authorization, randomKey string) {
	randomKey = newRandomKey()
	payload := randomKey + uriPath + string(body)

	mac := hmac.New(sha256.New, []byte(c.secretKey))
	mac.Write([]byte(payload))
	signature := hex.EncodeToString(mac.Sum(nil))

	authStr := "apiKey:" + c.apiKey + "&randomKey:" + randomKey + "&signature:" + signature
	authorization = "IYZWSv2 " + base64.StdEncoding.EncodeToString([]byte(authStr))
	return authorization, randomKey
}

func newRandomKey() string {
	return strconv.FormatInt(time.Now().UnixNano(), 10) + uuid.NewString()
}
