package notification

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/email"
	"github.com/smartmeter/backend/internal/platform/push"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newService(t *testing.T) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	log := testutil.Logger()
	return NewService(db, email.NewLogSender(log), push.NewLogSender(log), log), mock
}

func notifCols() []string {
	return []string{"id", "user_id", "type", "title", "body", "is_read", "read_at", "created_at"}
}

func TestList(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	rows := sqlmock.NewRows(notifCols()).AddRow(
		uuid.New(), uid, "payment_success", "Faturanız ödendi", "Ödeme alındı.",
		false, nil, time.Now())
	mock.ExpectQuery("SELECT id, user_id, type, title, body").WithArgs(uid, defaultListLimit).
		WillReturnRows(rows)

	items, err := svc.List(context.Background(), uid)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, models.NotificationPaymentSuccess, items[0].Type)
	assert.False(t, items[0].IsRead)
}

func TestUnreadCount(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM notifications").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))

	n, err := svc.UnreadCount(context.Background(), uid)
	require.NoError(t, err)
	assert.Equal(t, 3, n)
}

func TestMarkRead_OK(t *testing.T) {
	svc, mock := newService(t)
	uid, id := uuid.New(), uuid.New()
	mock.ExpectExec("UPDATE notifications SET is_read = TRUE").WithArgs(id, uid).
		WillReturnResult(sqlmock.NewResult(0, 1))

	require.NoError(t, svc.MarkRead(context.Background(), uid, id))
}

func TestMarkRead_AlreadyRead(t *testing.T) {
	svc, mock := newService(t)
	uid, id := uuid.New(), uuid.New()
	// No rows updated, but the notification exists → not a 404.
	mock.ExpectExec("UPDATE notifications SET is_read = TRUE").WithArgs(id, uid).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT EXISTS").WithArgs(id, uid).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	require.NoError(t, svc.MarkRead(context.Background(), uid, id))
}

func TestMarkRead_NotFound(t *testing.T) {
	svc, mock := newService(t)
	uid, id := uuid.New(), uuid.New()
	mock.ExpectExec("UPDATE notifications SET is_read = TRUE").WithArgs(id, uid).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT EXISTS").WithArgs(id, uid).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	assert.ErrorIs(t, svc.MarkRead(context.Background(), uid, id), ErrNotFound)
}

func TestMarkAllRead(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectExec("UPDATE notifications SET is_read = TRUE").WithArgs(uid).
		WillReturnResult(sqlmock.NewResult(0, 5))

	require.NoError(t, svc.MarkAllRead(context.Background(), uid))
}

func TestRegisterDevice_OK(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectExec("INSERT INTO push_devices").WithArgs(uid, "tok-123", "web").
		WillReturnResult(sqlmock.NewResult(1, 1))

	require.NoError(t, svc.RegisterDevice(context.Background(), uid, "tok-123", "web"))
}

func TestRegisterDevice_DefaultPlatform(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectExec("INSERT INTO push_devices").WithArgs(uid, "tok-123", "web").
		WillReturnResult(sqlmock.NewResult(1, 1))

	require.NoError(t, svc.RegisterDevice(context.Background(), uid, "tok-123", ""))
}

func TestRegisterDevice_Invalid(t *testing.T) {
	svc, _ := newService(t)
	uid := uuid.New()
	assert.ErrorIs(t, svc.RegisterDevice(context.Background(), uid, "", "web"), ErrInvalidDevice)
	assert.ErrorIs(t, svc.RegisterDevice(context.Background(), uid, "tok", "carrier-pigeon"), ErrInvalidDevice)
}

func TestUnregisterDevice(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectExec("DELETE FROM push_devices").WithArgs(uid, "tok-123").
		WillReturnResult(sqlmock.NewResult(0, 1))

	require.NoError(t, svc.UnregisterDevice(context.Background(), uid, "tok-123"))
}

func TestNotify_PersistsAndDelivers(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	c := paymentResultContent("SM-202605-abc", true)

	mock.ExpectExec("INSERT INTO notifications").
		WithArgs(uid, c.Type, c.Title, c.Body).
		WillReturnResult(sqlmock.NewResult(1, 1))
	// deliver: load email (present) then load push devices (none).
	mock.ExpectQuery("SELECT email FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("user@example.com"))
	mock.ExpectQuery("SELECT token FROM push_devices").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"token"}))

	require.NoError(t, svc.Notify(context.Background(), uid, c))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestNotify_WithPushDevices(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	c := ownershipVerifiedContent("ELE-1")

	mock.ExpectExec("INSERT INTO notifications").
		WithArgs(uid, c.Type, c.Title, c.Body).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT email FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("user@example.com"))
	mock.ExpectQuery("SELECT token FROM push_devices").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow("device-token-1"))

	require.NoError(t, svc.Notify(context.Background(), uid, c))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestList_Error(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectQuery("SELECT id, user_id, type, title, body").WithArgs(uid, defaultListLimit).
		WillReturnError(assert.AnError)

	_, err := svc.List(context.Background(), uid)
	require.Error(t, err)
}

// failingEmail returns an error on every send, to exercise the best-effort
// delivery warning path.
type failingEmail struct{}

func (failingEmail) Name() string { return "fail" }
func (failingEmail) Send(context.Context, email.Message) error {
	return assert.AnError
}

func TestNotify_DeliveryErrorsSwallowed(t *testing.T) {
	db, mock := testutil.MockDB(t)
	log := testutil.Logger()
	svc := NewService(db, failingEmail{}, push.NewLogSender(log), log)
	uid := uuid.New()
	c := paymentResultContent("SM-9", false)

	mock.ExpectExec("INSERT INTO notifications").WithArgs(uid, c.Type, c.Title, c.Body).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT email FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("u@e.com"))
	// Device load fails too — still swallowed.
	mock.ExpectQuery("SELECT token FROM push_devices").WithArgs(uid).
		WillReturnError(assert.AnError)

	// Insert succeeds so Notify returns nil despite the delivery failures.
	require.NoError(t, svc.Notify(context.Background(), uid, c))
}

func TestUnreadCount_Error(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectQuery("SELECT COUNT").WithArgs(uid).WillReturnError(assert.AnError)
	_, err := svc.UnreadCount(context.Background(), uid)
	require.Error(t, err)
}

func TestNotify_LoadEmailError(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	c := paymentResultContent("SM-3", true)
	mock.ExpectExec("INSERT INTO notifications").WithArgs(uid, c.Type, c.Title, c.Body).
		WillReturnResult(sqlmock.NewResult(1, 1))
	// Loading the email fails → warned + skipped, no email.Send.
	mock.ExpectQuery("SELECT email FROM users").WithArgs(uid).WillReturnError(assert.AnError)
	mock.ExpectQuery("SELECT token FROM push_devices").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"token"}))

	require.NoError(t, svc.Notify(context.Background(), uid, c))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestNotify_InsertError(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	c := paymentResultContent("SM-4", true)
	mock.ExpectExec("INSERT INTO notifications").WillReturnError(assert.AnError)
	require.Error(t, svc.Notify(context.Background(), uid, c))
}

// signalPush closes done on Send — it is the final delivery step, so the async
// goroutine has finished all its DB work by the time done is closed. This lets a
// test wait deterministically (no racy polling of the mock).
type signalPush struct{ done chan struct{} }

func (signalPush) Name() string { return "signal" }
func (s signalPush) Send(context.Context, push.Message) error {
	close(s.done)
	return nil
}

func expectFullDelivery(mock sqlmock.Sqlmock, uid uuid.UUID, c content) {
	mock.ExpectExec("INSERT INTO notifications").WithArgs(uid, c.Type, c.Title, c.Body).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT email FROM users").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("u@e.com"))
	mock.ExpectQuery("SELECT token FROM push_devices").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow("device-1"))
}

func waitDone(t *testing.T, done chan struct{}, mock sqlmock.Sqlmock) {
	t.Helper()
	select {
	case <-done:
		require.NoError(t, mock.ExpectationsWereMet())
	case <-time.After(2 * time.Second):
		t.Fatal("async notification did not complete in time")
	}
}

func TestNotifyPaymentResult_Async(t *testing.T) {
	db, mock := testutil.MockDB(t)
	log := testutil.Logger()
	done := make(chan struct{})
	svc := NewService(db, email.NewLogSender(log), signalPush{done}, log)
	uid := uuid.New()

	expectFullDelivery(mock, uid, paymentResultContent("SM-1", true))
	svc.NotifyPaymentResult(uid, "SM-1", true)
	waitDone(t, done, mock)
}

func TestNotifyOwnershipVerified_Async(t *testing.T) {
	db, mock := testutil.MockDB(t)
	log := testutil.Logger()
	done := make(chan struct{})
	svc := NewService(db, email.NewLogSender(log), signalPush{done}, log)
	uid := uuid.New()

	expectFullDelivery(mock, uid, ownershipVerifiedContent("ELE-1"))
	svc.NotifyOwnershipVerified(uid, "ELE-1")
	waitDone(t, done, mock)
}
