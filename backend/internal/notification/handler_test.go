package notification

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/email"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/platform/push"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newHandler(t *testing.T) (*Handler, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	log := testutil.Logger()
	svc := NewService(db, email.NewLogSender(log), push.NewLogSender(log), log)
	rec := audit.NewRecorder(db, log)
	return NewHandler(svc, rec, log), mock
}

func claimsMW(uid uuid.UUID) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Locals("claims", middleware.JWTClaims{UserID: uid.String(), Role: "user", AccountType: "individual", Plan: "free"})
		return c.Next()
	}
}

func do(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Test(req)
	require.NoError(t, err)
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestList_OK(t *testing.T) {
	h, mock := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Get("/notifications", claimsMW(uid), h.List)

	rows := sqlmock.NewRows(notifCols()).AddRow(
		uuid.New(), uid, "payment_success", "Faturanız ödendi", "Ödeme alındı.", false, nil, time.Now())
	mock.ExpectQuery("SELECT id, user_id, type, title, body").WithArgs(uid, defaultListLimit).WillReturnRows(rows)
	mock.ExpectQuery("SELECT COUNT").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	st, body := do(t, app, "GET", "/notifications", "")
	assert.Equal(t, 200, st)
	assert.Contains(t, body, "\"unread\":1")
	assert.Contains(t, body, "payment_success")
}

func TestUnreadCount_OK(t *testing.T) {
	h, mock := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Get("/notifications/unread-count", claimsMW(uid), h.UnreadCount)
	mock.ExpectQuery("SELECT COUNT").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

	st, body := do(t, app, "GET", "/notifications/unread-count", "")
	assert.Equal(t, 200, st)
	assert.Contains(t, body, "\"unread\":2")
}

func TestHandlerMarkRead_NotFound(t *testing.T) {
	h, mock := newHandler(t)
	uid, id := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/notifications/:id/read", claimsMW(uid), h.MarkRead)
	mock.ExpectExec("UPDATE notifications SET is_read = TRUE").WithArgs(id, uid).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT EXISTS").WithArgs(id, uid).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	st, _ := do(t, app, "POST", "/notifications/"+id.String()+"/read", "")
	assert.Equal(t, 404, st)
}

func TestMarkRead_BadID(t *testing.T) {
	h, _ := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Post("/notifications/:id/read", claimsMW(uid), h.MarkRead)
	st, _ := do(t, app, "POST", "/notifications/not-a-uuid/read", "")
	assert.Equal(t, 400, st)
}

func TestMarkAllRead_OK(t *testing.T) {
	h, mock := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Post("/notifications/read-all", claimsMW(uid), h.MarkAllRead)
	mock.ExpectExec("UPDATE notifications SET is_read = TRUE").WithArgs(uid).
		WillReturnResult(sqlmock.NewResult(0, 3))

	st, _ := do(t, app, "POST", "/notifications/read-all", "")
	assert.Equal(t, 200, st)
}

func TestHandlerRegisterDevice_OK(t *testing.T) {
	h, mock := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Post("/notifications/devices", claimsMW(uid), h.RegisterDevice)
	mock.ExpectExec("INSERT INTO push_devices").WithArgs(uid, "tok-1", "web").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, _ := do(t, app, "POST", "/notifications/devices", `{"token":"tok-1","platform":"web"}`)
	assert.Equal(t, 200, st)
}

func TestHandlerRegisterDevice_Invalid(t *testing.T) {
	h, _ := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Post("/notifications/devices", claimsMW(uid), h.RegisterDevice)
	st, _ := do(t, app, "POST", "/notifications/devices", `{"token":"","platform":"web"}`)
	assert.Equal(t, 400, st)
}

func TestUnregisterDevice_OK(t *testing.T) {
	h, mock := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Delete("/notifications/devices", claimsMW(uid), h.UnregisterDevice)
	mock.ExpectExec("DELETE FROM push_devices").WithArgs(uid, "tok-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	st, _ := do(t, app, "DELETE", "/notifications/devices", `{"token":"tok-1"}`)
	assert.Equal(t, 200, st)
}

func TestList_NoClaims(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Get("/notifications", h.List)
	st, _ := do(t, app, "GET", "/notifications", "")
	assert.Equal(t, 401, st)
}
