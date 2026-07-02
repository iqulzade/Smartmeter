package iyzico

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFormatPrice(t *testing.T) {
	cases := map[float64]string{330: "330.00", 12.5: "12.50", 2532.68: "2532.68"}
	for in, want := range cases {
		if got := FormatPrice(in); got != want {
			t.Errorf("FormatPrice(%v)=%q want %q", in, got, want)
		}
	}
}

// TestAuthHeaders verifies the IYZWSv2 signature is HMAC-SHA256 over
// randomKey + uriPath + body, hex-encoded, and packed as documented.
func TestAuthHeaders(t *testing.T) {
	c := New("api-key", "secret-key", "https://example.test")
	path := "/payment/iyzipos/checkoutform/initialize/auth/ecom"
	body := []byte(`{"locale":"tr"}`)

	auth, rnd := c.authHeaders(path, body)
	if !strings.HasPrefix(auth, "IYZWSv2 ") {
		t.Fatalf("authorization missing IYZWSv2 prefix: %q", auth)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(auth, "IYZWSv2 "))
	if err != nil {
		t.Fatalf("authorization not base64: %v", err)
	}
	parts := string(decoded)
	if !strings.Contains(parts, "apiKey:api-key") || !strings.Contains(parts, "randomKey:"+rnd) {
		t.Fatalf("authorization params missing apiKey/randomKey: %q", parts)
	}

	// Recompute the signature independently.
	mac := hmac.New(sha256.New, []byte("secret-key"))
	mac.Write([]byte(rnd + path + string(body)))
	want := hex.EncodeToString(mac.Sum(nil))
	if !strings.Contains(parts, "signature:"+want) {
		t.Fatalf("signature mismatch; want signature:%s in %q", want, parts)
	}
}

func TestInitializeCheckoutForm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != pathInitialize {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") == "" || r.Header.Get("x-iyzi-rnd") == "" {
			t.Error("missing auth headers")
		}
		b, _ := io.ReadAll(r.Body)
		var req InitializeRequest
		if err := json.Unmarshal(b, &req); err != nil {
			t.Errorf("bad request body: %v", err)
		}
		_ = json.NewEncoder(w).Encode(InitializeResult{
			Status: "success", Token: "tok-123",
			CheckoutFormContent: "<script>iyzi</script>",
			PaymentPageURL:      "https://cpp.test/?token=tok-123",
			ConversationID:      req.ConversationID,
		})
	}))
	defer srv.Close()

	c := New("k", "s", srv.URL)
	res, err := c.InitializeCheckoutForm(context.Background(), InitializeRequest{
		ConversationID: "conv-1", Price: "330.00", PaidPrice: "330.00", Currency: "TRY",
	})
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if !res.OK() || res.Token != "tok-123" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.PaymentPageURL == "" || res.CheckoutFormContent == "" {
		t.Error("expected form content and page url")
	}
}

func TestRetrieveCheckoutForm_Paid(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != pathRetrieve {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(RetrieveResult{
			Status: "success", PaymentStatus: "SUCCESS", PaymentID: "pay-9", PaidPrice: 330,
		})
	}))
	defer srv.Close()

	c := New("k", "s", srv.URL)
	res, err := c.RetrieveCheckoutForm(context.Background(), "tok", "conv-1")
	if err != nil {
		t.Fatalf("retrieve: %v", err)
	}
	if !res.Paid() {
		t.Fatalf("expected paid, got %+v", res)
	}
	if res.PaymentID != "pay-9" {
		t.Errorf("paymentId=%q want pay-9", res.PaymentID)
	}
}

func TestRetrieveCheckoutForm_Failed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(RetrieveResult{Status: "success", PaymentStatus: "FAILURE"})
	}))
	defer srv.Close()

	c := New("k", "s", srv.URL)
	res, err := c.RetrieveCheckoutForm(context.Background(), "tok", "conv-1")
	if err != nil {
		t.Fatalf("retrieve: %v", err)
	}
	if res.Paid() {
		t.Error("expected not paid for FAILURE status")
	}
}

func TestPost_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()

	c := New("k", "s", srv.URL)
	_, err := c.InitializeCheckoutForm(context.Background(), InitializeRequest{})
	if err == nil {
		t.Fatal("expected error on 500")
	}
}
