package user

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/subscription"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newHandler(t *testing.T) (*Handler, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	svc := NewService(db, testutil.Logger())
	subs := subscription.NewService(db, testutil.Logger())
	rec := audit.NewRecorder(db, testutil.Logger())
	return NewHandler(svc, subs, rec, testutil.Logger()), mock
}

func claimsMW(userID, role string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Locals("claims", middleware.JWTClaims{UserID: userID, Role: role, Plan: "free"})
		return c.Next()
	}
}

func do(t *testing.T, app *fiber.App, method, path string, body any) int {
	t.Helper()
	var buf []byte
	if body != nil {
		buf, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	return resp.StatusCode
}

func userRows(id uuid.UUID) *sqlmock.Rows {
	return sqlmock.NewRows(testutil.UserColumns()).AddRow(
		id, "u@e.com", "hash", "Ad Soyad", "", "user", "individual",
		"", false, true, nil, nil, time.Now(), time.Now(),
	)
}

func TestMe(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Get("/me", claimsMW(id.String(), "user"), h.Me)
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).WillReturnRows(userRows(id))

	assert.Equal(t, 200, do(t, app, "GET", "/me", nil))
}

func TestMe_NoClaims(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Get("/me", h.Me)
	assert.Equal(t, 401, do(t, app, "GET", "/me", nil))
}

func TestUpdateProfile(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Patch("/me", claimsMW(id.String(), "user"), h.UpdateProfile)
	mock.ExpectExec("UPDATE users SET full_name").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).WillReturnRows(userRows(id))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "PATCH", "/me", map[string]string{"full_name": "Yeni Ad", "phone": "5551112233"}))
}

func TestUpdateProfile_InvalidName(t *testing.T) {
	h, _ := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Patch("/me", claimsMW(id.String(), "user"), h.UpdateProfile)
	assert.Equal(t, 400, do(t, app, "PATCH", "/me", map[string]string{"full_name": "A"}))
}

func TestGetSubscription(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Get("/me/subscription", claimsMW(id.String(), "user"), h.GetSubscription)
	cols := []string{
		"id", "user_id", "plan", "status", "current_period_start", "current_period_end",
		"iyzico_subscription_ref", "iyzico_customer_ref", "created_at", "updated_at",
	}
	mock.ExpectQuery("SELECT id, user_id, plan, status").WithArgs(id).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			uuid.New(), id, "premium", "active", time.Now(), time.Now(), "", "", time.Now(), time.Now()))

	assert.Equal(t, 200, do(t, app, "GET", "/me/subscription", nil))
}

func TestRequestDeletion(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Delete("/me", claimsMW(id.String(), "user"), h.RequestDeletion)
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE users SET deletion_requested_at").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "DELETE", "/me", nil))
}

func TestListUsers(t *testing.T) {
	h, mock := newHandler(t)
	app := fiber.New()
	app.Get("/admin/users", claimsMW(uuid.NewString(), "admin"), h.ListUsers)
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT .* FROM users ORDER BY").WillReturnRows(userRows(uuid.New()))

	assert.Equal(t, 200, do(t, app, "GET", "/admin/users?limit=20&offset=0", nil))
}

func TestGetUser_InvalidID(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Get("/admin/users/:id", claimsMW(uuid.NewString(), "admin"), h.GetUser)
	assert.Equal(t, 400, do(t, app, "GET", "/admin/users/not-a-uuid", nil))
}

func TestGetUser_Found(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Get("/admin/users/:id", claimsMW(uuid.NewString(), "admin"), h.GetUser)
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).WillReturnRows(userRows(id))

	assert.Equal(t, 200, do(t, app, "GET", "/admin/users/"+id.String(), nil))
}

func TestUpdateRole(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Patch("/admin/users/:id/role", claimsMW(uuid.NewString(), "admin"), h.UpdateRole)
	mock.ExpectExec("UPDATE users SET role").WithArgs(models.RoleAdmin, id).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "PATCH", "/admin/users/"+id.String()+"/role", map[string]string{"role": "admin"}))
}

func TestUpdateRole_Invalid(t *testing.T) {
	h, _ := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Patch("/admin/users/:id/role", claimsMW(uuid.NewString(), "admin"), h.UpdateRole)
	assert.Equal(t, 400, do(t, app, "PATCH", "/admin/users/"+id.String()+"/role", map[string]string{"role": "root"}))
}

func TestGetSubscription_NotFound(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Get("/me/subscription", claimsMW(id.String(), "user"), h.GetSubscription)
	cols := []string{
		"id", "user_id", "plan", "status", "current_period_start", "current_period_end",
		"iyzico_subscription_ref", "iyzico_customer_ref", "created_at", "updated_at",
	}
	mock.ExpectQuery("SELECT id, user_id, plan, status").WithArgs(id).WillReturnRows(sqlmock.NewRows(cols))

	assert.Equal(t, 404, do(t, app, "GET", "/me/subscription", nil))
}

func TestGetUser_NotFound(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Get("/admin/users/:id", claimsMW(uuid.NewString(), "admin"), h.GetUser)
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()))

	assert.Equal(t, 404, do(t, app, "GET", "/admin/users/"+id.String(), nil))
}

func TestRequestDeletion_AlreadyRequested_Handler(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Delete("/me", claimsMW(id.String(), "user"), h.RequestDeletion)
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE users SET deletion_requested_at").WillReturnResult(sqlmock.NewResult(0, 0))

	assert.Equal(t, 409, do(t, app, "DELETE", "/me", nil))
}

func TestUpdateRole_NotFound_Handler(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Patch("/admin/users/:id/role", claimsMW(uuid.NewString(), "admin"), h.UpdateRole)
	mock.ExpectExec("UPDATE users SET role").WithArgs(models.RoleUser, id).WillReturnResult(sqlmock.NewResult(0, 0))

	assert.Equal(t, 404, do(t, app, "PATCH", "/admin/users/"+id.String()+"/role", map[string]string{"role": "user"}))
}

func TestUpdateRole_BadID(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Patch("/admin/users/:id/role", claimsMW(uuid.NewString(), "admin"), h.UpdateRole)
	assert.Equal(t, 400, do(t, app, "PATCH", "/admin/users/bad/role", map[string]string{"role": "user"}))
}

func TestUpdateStatus_NotFound_Handler(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Patch("/admin/users/:id/status", claimsMW(uuid.NewString(), "admin"), h.UpdateStatus)
	mock.ExpectExec("UPDATE users SET is_active").WithArgs(true, id).WillReturnResult(sqlmock.NewResult(0, 0))

	assert.Equal(t, 404, do(t, app, "PATCH", "/admin/users/"+id.String()+"/status", map[string]bool{"is_active": true}))
}

func TestUpdateStatus_BadID(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Patch("/admin/users/:id/status", claimsMW(uuid.NewString(), "admin"), h.UpdateStatus)
	assert.Equal(t, 400, do(t, app, "PATCH", "/admin/users/xxx/status", map[string]bool{"is_active": false}))
}

func TestUpdateStatus(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Patch("/admin/users/:id/status", claimsMW(uuid.NewString(), "admin"), h.UpdateStatus)
	mock.ExpectExec("UPDATE users SET is_active").WithArgs(false, id).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.Equal(t, 200, do(t, app, "PATCH", "/admin/users/"+id.String()+"/status", map[string]bool{"is_active": false}))
}
