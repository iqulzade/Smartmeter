package payment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/smartmeter/backend/internal/platform/iyzico"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitName(t *testing.T) {
	cases := []struct{ in, name, surname string }{
		{"", "Müşteri", "-"},
		{"Ayşe", "Ayşe", "-"},
		{"Ayşe Yılmaz", "Ayşe", "Yılmaz"},
		{"Ali Veli Han", "Ali Veli", "Han"},
	}
	for _, c := range cases {
		n, s := splitName(c.in)
		assert.Equal(t, c.name, n, "name for %q", c.in)
		assert.Equal(t, c.surname, s, "surname for %q", c.in)
	}
}

func TestGatewayEmail(t *testing.T) {
	cases := map[string]string{
		"daire1@smartmeter.test": "daire1@smartmeter.com",
		"a@b.example":            "a@b.com",
		"real@gmail.com":         "real@gmail.com",
		"":                       "musteri@smartmeter.com",
		"no-at-sign":             "musteri@smartmeter.com",
		"missing@domain":         "musteri@smartmeter.com",
	}
	for in, want := range cases {
		if got := gatewayEmail(in); got != want {
			t.Errorf("gatewayEmail(%q)=%q want %q", in, got, want)
		}
	}
}

func TestMockProvider(t *testing.T) {
	p := NewMockProvider()
	assert.Equal(t, "mock", p.Name())

	res, err := p.StartCheckout(context.Background(), CheckoutInput{
		ConversationID: "conv-1", Price: 330, CallbackURL: "http://api.test/cb",
	})
	require.NoError(t, err)
	assert.Equal(t, "mock-conv-1", res.Token)
	assert.Contains(t, res.FormContent, "http://api.test/cb")
	assert.Contains(t, res.FormContent, "mock-conv-1")

	out, err := p.FetchResult(context.Background(), "mock-conv-1", "conv-1")
	require.NoError(t, err)
	assert.True(t, out.Success)
}

func TestIyzicoProvider_StartCheckout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify the adapter maps fields correctly.
		var req iyzico.InitializeRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Currency != "TRY" || req.Price != "330.00" || len(req.BasketItems) != 1 {
			t.Errorf("bad mapped request: %+v", req)
		}
		if req.Buyer.Name != "Ayşe" || req.Buyer.Surname != "Yılmaz" {
			t.Errorf("bad buyer split: %+v", req.Buyer)
		}
		_ = json.NewEncoder(w).Encode(iyzico.InitializeResult{
			Status: "success", Token: "tok", CheckoutFormContent: "<s/>", PaymentPageURL: "https://cpp/x",
		})
	}))
	defer srv.Close()

	p := NewIyzicoProvider(iyzico.New("k", "s", srv.URL))
	assert.Equal(t, "iyzico", p.Name())
	res, err := p.StartCheckout(context.Background(), CheckoutInput{
		ConversationID: "conv-1", Price: 330, Currency: "TRY", CallbackURL: "http://api/cb",
		Buyer: BuyerInfo{ID: "u1", Name: "Ayşe Yılmaz", Email: "a@b.test", City: "İzmir"},
		Item:  ItemInfo{ID: "i1", Name: "electricity faturası", Category: "Utility"},
	})
	require.NoError(t, err)
	assert.Equal(t, "tok", res.Token)
	assert.Equal(t, "https://cpp/x", res.PageURL)
}

func TestIyzicoProvider_StartCheckout_Rejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(iyzico.InitializeResult{
			Status: "failure", ErrorCode: "5001", ErrorMessage: "imza hatası",
		})
	}))
	defer srv.Close()

	p := NewIyzicoProvider(iyzico.New("k", "s", srv.URL))
	_, err := p.StartCheckout(context.Background(), CheckoutInput{ConversationID: "c", Price: 1, Currency: "TRY"})
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "imza hatası"))
}

func TestIyzicoProvider_FetchResult(t *testing.T) {
	t.Run("paid", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(iyzico.RetrieveResult{Status: "success", PaymentStatus: "SUCCESS", PaymentID: "p9"})
		}))
		defer srv.Close()
		p := NewIyzicoProvider(iyzico.New("k", "s", srv.URL))
		out, err := p.FetchResult(context.Background(), "tok", "c")
		require.NoError(t, err)
		assert.True(t, out.Success)
		assert.Equal(t, "p9", out.Ref)
	})

	t.Run("not paid", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(iyzico.RetrieveResult{Status: "success", PaymentStatus: "FAILURE"})
		}))
		defer srv.Close()
		p := NewIyzicoProvider(iyzico.New("k", "s", srv.URL))
		out, err := p.FetchResult(context.Background(), "tok", "c")
		require.NoError(t, err)
		assert.False(t, out.Success)
	})

	t.Run("api failure", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(iyzico.RetrieveResult{Status: "failure", ErrorCode: "1", ErrorMessage: "x"})
		}))
		defer srv.Close()
		p := NewIyzicoProvider(iyzico.New("k", "s", srv.URL))
		out, err := p.FetchResult(context.Background(), "tok", "c")
		require.NoError(t, err)
		assert.False(t, out.Success)
		assert.Equal(t, "1", out.ErrorCode)
	})
}
