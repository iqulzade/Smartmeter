package payment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/invoice"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeProvider is a controllable Provider for tests.
type fakeProvider struct {
	startRes  CheckoutResult
	startErr  error
	fetchRes  PaymentResult
	fetchErr  error
	startCall int
	fetchCall int
}

func (f *fakeProvider) Name() string { return "fake" }
func (f *fakeProvider) StartCheckout(context.Context, CheckoutInput) (CheckoutResult, error) {
	f.startCall++
	return f.startRes, f.startErr
}
func (f *fakeProvider) FetchResult(context.Context, string, string) (PaymentResult, error) {
	f.fetchCall++
	return f.fetchRes, f.fetchErr
}

func newService(t *testing.T, p Provider) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	inv := invoice.NewService(db, testutil.Logger())
	return NewService(db, inv, &fakeSubs{}, p, "http://api.test/api/v1/payments/iyzico/callback", nil, testutil.Logger()), mock
}

func unpaidInvoice(id uuid.UUID, uid *uuid.UUID) *invoice.InvoiceView {
	city := "İstanbul"
	return &invoice.InvoiceView{
		Invoice: models.Invoice{
			ID: id, UserID: uid, UtilityType: models.UtilityElectricity,
			InvoiceNumber: "SM-202605-abc", PeriodStart: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
			Total: 330.0, Currency: "₺", Status: models.InvoiceStatusUnpaid,
		},
		CityName: &city,
	}
}

func paymentCols() []string {
	return []string{
		"id", "invoice_id", "purpose", "user_id", "provider", "conversation_id", "provider_token", "provider_ref",
		"status", "price", "currency", "error_code", "error_message", "created_at", "updated_at",
	}
}

func TestStartPayment_OK(t *testing.T) {
	fp := &fakeProvider{startRes: CheckoutResult{Token: "tok-1", FormContent: "<form/>", PageURL: "https://cpp/x"}}
	svc, mock := newService(t, fp)
	uid := uuid.New()
	inv := unpaidInvoice(uuid.New(), &uid)

	mock.ExpectQuery("SELECT email, full_name FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email", "full_name"}).AddRow("a@b.test", "Ayşe Yılmaz"))
	mock.ExpectExec("INSERT INTO payments").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE payments SET provider_token").WillReturnResult(sqlmock.NewResult(1, 1))

	res, err := svc.StartPayment(context.Background(), inv, uid)
	require.NoError(t, err)
	assert.Equal(t, "<form/>", res.FormContent)
	assert.Equal(t, "https://cpp/x", res.PageURL)
	assert.Equal(t, 1, fp.startCall)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestStartPayment_AlreadyPaid(t *testing.T) {
	svc, _ := newService(t, &fakeProvider{})
	uid := uuid.New()
	inv := unpaidInvoice(uuid.New(), &uid)
	inv.Status = models.InvoiceStatusPaid

	_, err := svc.StartPayment(context.Background(), inv, uid)
	assert.ErrorIs(t, err, ErrAlreadyPaid)
}

func TestStartPayment_BuyerMissing(t *testing.T) {
	svc, mock := newService(t, &fakeProvider{})
	uid := uuid.New()
	inv := unpaidInvoice(uuid.New(), &uid)
	mock.ExpectQuery("SELECT email, full_name FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email", "full_name"}))

	_, err := svc.StartPayment(context.Background(), inv, uid)
	assert.ErrorIs(t, err, ErrForbidden)
}

func TestStartPayment_ProviderError(t *testing.T) {
	fp := &fakeProvider{startErr: errors.New("boom")}
	svc, mock := newService(t, fp)
	uid := uuid.New()
	inv := unpaidInvoice(uuid.New(), &uid)

	mock.ExpectQuery("SELECT email, full_name FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email", "full_name"}).AddRow("a@b.test", "Ali"))
	mock.ExpectExec("INSERT INTO payments").WillReturnResult(sqlmock.NewResult(1, 1))
	// On failure the pending payment is marked failed.
	mock.ExpectExec("UPDATE payments SET status").WillReturnResult(sqlmock.NewResult(1, 1))

	_, err := svc.StartPayment(context.Background(), inv, uid)
	require.Error(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func pendingPaymentRow(invID uuid.UUID, uid uuid.UUID, token string) *sqlmock.Rows {
	return sqlmock.NewRows(paymentCols()).AddRow(
		uuid.New(), invID, "invoice", uid, "iyzico", uuid.New(), token, nil,
		"pending", 330.0, "₺", nil, nil, time.Now(), time.Now())
}

// premiumPaymentRow is a pending premium purchase (no invoice_id).
func premiumPaymentRow(uid uuid.UUID, token string) *sqlmock.Rows {
	return sqlmock.NewRows(paymentCols()).AddRow(
		uuid.New(), nil, "premium", uid, "iyzico", uuid.New(), token, nil,
		"pending", 49.0, "₺", nil, nil, time.Now(), time.Now())
}

type fakeNotifier struct {
	called       bool
	number       string
	success      bool
	premiumUser  uuid.UUID
	premiumFired bool
}

func (f *fakeNotifier) NotifyPaymentResult(_ uuid.UUID, number string, success bool) {
	f.called = true
	f.number = number
	f.success = success
}

func (f *fakeNotifier) NotifyPremiumActivated(userID uuid.UUID) {
	f.premiumFired = true
	f.premiumUser = userID
}

// fakeSubs implements payment.Subscriptions for tests.
type fakeSubs struct {
	plan      models.Plan
	activated uuid.UUID
	actErr    error
}

func (f *fakeSubs) ActivePlan(_ context.Context, _ uuid.UUID) models.Plan { return f.plan }
func (f *fakeSubs) ActivatePremium(_ context.Context, userID uuid.UUID) error {
	f.activated = userID
	return f.actErr
}

func TestHandleCallback_Notifies(t *testing.T) {
	fp := &fakeProvider{fetchRes: PaymentResult{Success: true, Ref: "pay-1"}}
	db, mock := testutil.MockDB(t)
	inv := invoice.NewService(db, testutil.Logger())
	fn := &fakeNotifier{}
	svc := NewService(db, inv, &fakeSubs{}, fp, "http://api.test/cb", fn, testutil.Logger())
	invID, uid := uuid.New(), uuid.New()

	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("tok").
		WillReturnRows(pendingPaymentRow(invID, uid, "tok"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE payments SET status").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE invoices SET status").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	// notify() resolves the invoice number for the message.
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(invID).
		WillReturnRows(invoiceViewRow(invID, &uid, "paid"))

	out, err := svc.HandleCallback(context.Background(), "tok")
	require.NoError(t, err)
	assert.True(t, out.Success)
	assert.True(t, fn.called)
	assert.True(t, fn.success)
	assert.Equal(t, "SM-202605-abc", fn.number)
}

func TestHandleCallback_Success(t *testing.T) {
	fp := &fakeProvider{fetchRes: PaymentResult{Success: true, Ref: "pay-1"}}
	svc, mock := newService(t, fp)
	invID, uid := uuid.New(), uuid.New()

	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("tok").
		WillReturnRows(pendingPaymentRow(invID, uid, "tok"))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE payments SET status").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE invoices SET status").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	out, err := svc.HandleCallback(context.Background(), "tok")
	require.NoError(t, err)
	assert.True(t, out.Success)
	require.NotNil(t, out.InvoiceID)
	assert.Equal(t, invID, *out.InvoiceID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestHandleCallback_Failed(t *testing.T) {
	fp := &fakeProvider{fetchRes: PaymentResult{Success: false, ErrorCode: "FAILURE", ErrorMessage: "iptal"}}
	svc, mock := newService(t, fp)
	invID, uid := uuid.New(), uuid.New()

	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("tok").
		WillReturnRows(pendingPaymentRow(invID, uid, "tok"))
	mock.ExpectExec("UPDATE payments SET status").WillReturnResult(sqlmock.NewResult(1, 1))

	out, err := svc.HandleCallback(context.Background(), "tok")
	require.NoError(t, err)
	assert.False(t, out.Success)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestHandleCallback_NotFound(t *testing.T) {
	svc, mock := newService(t, &fakeProvider{})
	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("missing").
		WillReturnRows(sqlmock.NewRows(paymentCols()))

	_, err := svc.HandleCallback(context.Background(), "missing")
	assert.ErrorIs(t, err, ErrPaymentNotFound)
}

func TestHandleCallback_AlreadySuccessIdempotent(t *testing.T) {
	fp := &fakeProvider{}
	svc, mock := newService(t, fp)
	invID, uid := uuid.New(), uuid.New()
	rows := sqlmock.NewRows(paymentCols()).AddRow(
		uuid.New(), invID, "invoice", uid, "iyzico", uuid.New(), "tok", "pay-1",
		"success", 330.0, "₺", nil, nil, time.Now(), time.Now())
	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("tok").WillReturnRows(rows)

	out, err := svc.HandleCallback(context.Background(), "tok")
	require.NoError(t, err)
	assert.True(t, out.Success)
	assert.Equal(t, 0, fp.fetchCall, "should not re-fetch an already-successful payment")
}

func TestStartPremium_OK(t *testing.T) {
	fp := &fakeProvider{startRes: CheckoutResult{Token: "tok-p", FormContent: "<form/>"}}
	db, mock := testutil.MockDB(t)
	inv := invoice.NewService(db, testutil.Logger())
	subs := &fakeSubs{plan: models.PlanFree}
	svc := NewService(db, inv, subs, fp, "http://api.test/cb", nil, testutil.Logger())
	uid := uuid.New()

	mock.ExpectQuery("SELECT email, full_name FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email", "full_name"}).AddRow("a@b.test", "Ali Veli"))
	mock.ExpectExec("INSERT INTO payments").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE payments SET provider_token").WillReturnResult(sqlmock.NewResult(1, 1))

	res, err := svc.StartPremium(context.Background(), uid)
	require.NoError(t, err)
	assert.Equal(t, "<form/>", res.FormContent)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestStartPremium_AlreadyPremium(t *testing.T) {
	db, mock := testutil.MockDB(t)
	inv := invoice.NewService(db, testutil.Logger())
	subs := &fakeSubs{plan: models.PlanPremium}
	svc := NewService(db, inv, subs, &fakeProvider{}, "http://api.test/cb", nil, testutil.Logger())

	_, err := svc.StartPremium(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrAlreadyPremium)
	_ = mock
}

func TestHandleCallback_PremiumActivates(t *testing.T) {
	fp := &fakeProvider{fetchRes: PaymentResult{Success: true, Ref: "pay-p"}}
	db, mock := testutil.MockDB(t)
	inv := invoice.NewService(db, testutil.Logger())
	subs := &fakeSubs{plan: models.PlanFree}
	fn := &fakeNotifier{}
	svc := NewService(db, inv, subs, fp, "http://api.test/cb", fn, testutil.Logger())
	uid := uuid.New()

	mock.ExpectQuery("SELECT id, invoice_id, purpose").WithArgs("tok").
		WillReturnRows(premiumPaymentRow(uid, "tok"))
	mock.ExpectExec("UPDATE payments SET status").WillReturnResult(sqlmock.NewResult(1, 1))

	out, err := svc.HandleCallback(context.Background(), "tok")
	require.NoError(t, err)
	assert.True(t, out.Success)
	assert.Equal(t, models.PaymentPurposePremium, out.Purpose)
	assert.Nil(t, out.InvoiceID)
	assert.Equal(t, uid, subs.activated)
	assert.True(t, fn.premiumFired)
	assert.Equal(t, uid, fn.premiumUser)
	assert.NoError(t, mock.ExpectationsWereMet())
}
