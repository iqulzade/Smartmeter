package payment

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/invoice"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newHandler(t *testing.T, p Provider) (*Handler, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	inv := invoice.NewService(db, testutil.Logger())
	svc := NewService(db, inv, &fakeSubs{}, p, "http://api.test/api/v1/payments/iyzico/callback", nil, testutil.Logger())
	rec := audit.NewRecorder(db, testutil.Logger())
	return NewHandler(svc, "http://app.test", rec, testutil.Logger()), mock
}

func userClaims(uid uuid.UUID) middleware.JWTClaims {
	return middleware.JWTClaims{UserID: uid.String(), Role: "user", AccountType: "individual", Plan: "free"}
}

func claimsMW(c middleware.JWTClaims) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		ctx.Locals("claims", c)
		return ctx.Next()
	}
}

// invoiceViewRow builds a GetByID row (invoiceViewSelect column order).
func invoiceViewRow(id uuid.UUID, uid *uuid.UUID, status string) *sqlmock.Rows {
	cols := []string{
		"id", "meter_id", "user_id", "site_id", "utility_type", "invoice_number",
		"period_start", "period_end", "consumption", "unit", "unit_price",
		"subtotal", "fixed_charge", "tax_rate", "tax_amount", "total", "currency",
		"status", "issued_at", "due_date", "paid_at", "created_at",
		"serial_number", "building_name", "site_name", "city_name",
	}
	now := time.Now()
	ps := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(cols).AddRow(
		id, uuid.New(), uid, nil, "electricity", "SM-202605-abc",
		ps, ps.AddDate(0, 1, 0), 240.0, "kWh", 2.40,
		576.0, 35.0, 0.20, 122.2, 733.2, "₺",
		status, now, now, nil, now,
		"ELE-1", strptr("B1"), strptr("Site A"), strptr("İstanbul"))
}

func strptr(s string) *string { return &s }

func postForm(t *testing.T, app *fiber.App, path string, form url.Values) (int, string) {
	t.Helper()
	var body string
	if form != nil {
		body = form.Encode()
	}
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := app.Test(req)
	require.NoError(t, err)
	return resp.StatusCode, resp.Header.Get("Location")
}

func TestPayInvoice_OK(t *testing.T) {
	fp := &fakeProvider{startRes: CheckoutResult{Token: "tok-1", FormContent: "<form/>"}}
	h, mock := newHandler(t, fp)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/invoices/:id/pay", claimsMW(userClaims(uid)), h.PayInvoice)

	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).WillReturnRows(invoiceViewRow(id, &uid, "unpaid"))
	mock.ExpectQuery("SELECT email, full_name FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email", "full_name"}).AddRow("a@b.test", "Ayşe Yılmaz"))
	mock.ExpectExec("INSERT INTO payments").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE payments SET provider_token").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, _ := postForm(t, app, "/invoices/"+id.String()+"/pay", nil)
	assert.Equal(t, 200, st)
}

func TestPayInvoice_AlreadyPaid(t *testing.T) {
	h, mock := newHandler(t, &fakeProvider{})
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/invoices/:id/pay", claimsMW(userClaims(uid)), h.PayInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).WillReturnRows(invoiceViewRow(id, &uid, "paid"))

	st, _ := postForm(t, app, "/invoices/"+id.String()+"/pay", nil)
	assert.Equal(t, 409, st)
}

func TestPayInvoice_Forbidden(t *testing.T) {
	h, mock := newHandler(t, &fakeProvider{})
	id, owner, other := uuid.New(), uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/invoices/:id/pay", claimsMW(userClaims(other)), h.PayInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).WillReturnRows(invoiceViewRow(id, &owner, "unpaid"))

	st, _ := postForm(t, app, "/invoices/"+id.String()+"/pay", nil)
	assert.Equal(t, 403, st)
}

func TestPayInvoice_NotFound(t *testing.T) {
	h, mock := newHandler(t, &fakeProvider{})
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/invoices/:id/pay", claimsMW(userClaims(uid)), h.PayInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"id"}))

	st, _ := postForm(t, app, "/invoices/"+id.String()+"/pay", nil)
	assert.Equal(t, 404, st)
}

func TestPayInvoice_NoClaims(t *testing.T) {
	h, _ := newHandler(t, &fakeProvider{})
	app := fiber.New()
	app.Post("/invoices/:id/pay", h.PayInvoice)
	st, _ := postForm(t, app, "/invoices/"+uuid.NewString()+"/pay", nil)
	assert.Equal(t, 401, st)
}

func TestHandlerStartPremium_OK(t *testing.T) {
	fp := &fakeProvider{startRes: CheckoutResult{Token: "tok-p", FormContent: "<form/>"}}
	h, mock := newHandler(t, fp)
	uid := uuid.New()
	app := fiber.New()
	app.Post("/subscriptions/premium/checkout", claimsMW(userClaims(uid)), h.StartPremium)

	mock.ExpectQuery("SELECT email, full_name FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email", "full_name"}).AddRow("a@b.test", "Ali"))
	mock.ExpectExec("INSERT INTO payments").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE payments SET provider_token").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, _ := postForm(t, app, "/subscriptions/premium/checkout", nil)
	assert.Equal(t, 200, st)
}

func TestHandlerStartPremium_IndividualOnly(t *testing.T) {
	h, _ := newHandler(t, &fakeProvider{})
	uid := uuid.New()
	claims := middleware.JWTClaims{UserID: uid.String(), Role: "user", AccountType: "business", Plan: "free"}
	app := fiber.New()
	app.Post("/subscriptions/premium/checkout", claimsMW(claims), h.StartPremium)

	st, _ := postForm(t, app, "/subscriptions/premium/checkout", nil)
	assert.Equal(t, 403, st)
}

func TestCallback_Success(t *testing.T) {
	fp := &fakeProvider{fetchRes: PaymentResult{Success: true, Ref: "pay-1"}}
	h, mock := newHandler(t, fp)
	invID, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/payments/iyzico/callback", h.Callback)

	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("tok").
		WillReturnRows(pendingPaymentRow(invID, uid, "tok"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE payments SET status").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE invoices SET status").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, loc := postForm(t, app, "/payments/iyzico/callback", url.Values{"token": {"tok"}})
	assert.Equal(t, 302, st)
	assert.Contains(t, loc, "/dashboard/invoices/"+invID.String())
	assert.Contains(t, loc, "payment=success")
}

func TestCallback_Failed(t *testing.T) {
	fp := &fakeProvider{fetchRes: PaymentResult{Success: false, ErrorCode: "FAILURE"}}
	h, mock := newHandler(t, fp)
	invID, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/payments/iyzico/callback", h.Callback)

	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("tok").
		WillReturnRows(pendingPaymentRow(invID, uid, "tok"))
	mock.ExpectExec("UPDATE payments SET status").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, loc := postForm(t, app, "/payments/iyzico/callback", url.Values{"token": {"tok"}})
	assert.Equal(t, 302, st)
	assert.Contains(t, loc, "payment=failed")
}

func TestCallback_NoToken(t *testing.T) {
	h, _ := newHandler(t, &fakeProvider{})
	app := fiber.New()
	app.Post("/payments/iyzico/callback", h.Callback)
	st, loc := postForm(t, app, "/payments/iyzico/callback", nil)
	assert.Equal(t, 302, st)
	assert.Contains(t, loc, "payment=error")
}

func TestCallback_PaymentNotFound(t *testing.T) {
	h, mock := newHandler(t, &fakeProvider{})
	app := fiber.New()
	app.Post("/payments/iyzico/callback", h.Callback)
	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("missing").
		WillReturnRows(sqlmock.NewRows(paymentCols()))

	st, loc := postForm(t, app, "/payments/iyzico/callback", url.Values{"token": {"missing"}})
	assert.Equal(t, 302, st)
	assert.Contains(t, loc, "payment=error")
}
