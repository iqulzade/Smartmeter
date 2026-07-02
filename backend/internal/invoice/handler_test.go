package invoice

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newHandler(t *testing.T) (*Handler, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	return NewHandler(NewService(db, testutil.Logger()), testutil.Logger()), mock
}

func claimsMW(c middleware.JWTClaims) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		ctx.Locals("claims", c)
		return ctx.Next()
	}
}

func do(t *testing.T, app *fiber.App, method, path string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	out := make([]byte, resp.ContentLength)
	if resp.ContentLength > 0 {
		_, _ = resp.Body.Read(out)
	}
	return resp.StatusCode, out
}

func userClaims(uid uuid.UUID) middleware.JWTClaims {
	return middleware.JWTClaims{UserID: uid.String(), Role: "user", AccountType: "individual", Plan: "free"}
}

func rowsFor(id, mid uuid.UUID, uid, sid *uuid.UUID) *sqlmock.Rows {
	return sqlmock.NewRows(invoiceCols()).AddRow(invoiceRow(id, mid, uid, sid)...)
}

func TestListInvoices_User(t *testing.T) {
	h, mock := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Get("/invoices", claimsMW(userClaims(uid)), h.ListInvoices)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(uid).
		WillReturnRows(rowsFor(uuid.New(), uuid.New(), &uid, nil))

	st, body := do(t, app, "GET", "/invoices")
	assert.Equal(t, 200, st)
	var out struct {
		Invoices []json.RawMessage `json:"invoices"`
	}
	require.NoError(t, json.Unmarshal(body, &out))
	assert.Len(t, out.Invoices, 1)
}

func TestListInvoices_Site(t *testing.T) {
	h, mock := newHandler(t)
	sid := uuid.New()
	claims := middleware.JWTClaims{UserID: uuid.NewString(), Role: "user", AccountType: "site", SiteID: sid.String()}
	app := fiber.New()
	app.Get("/invoices", claimsMW(claims), h.ListInvoices)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(sid).
		WillReturnRows(rowsFor(uuid.New(), uuid.New(), nil, &sid))

	st, _ := do(t, app, "GET", "/invoices")
	assert.Equal(t, 200, st)
}

func TestListInvoices_NoClaims(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Get("/invoices", h.ListInvoices)
	st, _ := do(t, app, "GET", "/invoices")
	assert.Equal(t, 401, st)
}

func TestGetInvoice_Owned(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/invoices/:id", claimsMW(userClaims(uid)), h.GetInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).
		WillReturnRows(rowsFor(id, uuid.New(), &uid, nil))

	st, _ := do(t, app, "GET", "/invoices/"+id.String())
	assert.Equal(t, 200, st)
}

func TestGetInvoice_Forbidden(t *testing.T) {
	h, mock := newHandler(t)
	id, owner, other := uuid.New(), uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/invoices/:id", claimsMW(userClaims(other)), h.GetInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).
		WillReturnRows(rowsFor(id, uuid.New(), &owner, nil))

	st, _ := do(t, app, "GET", "/invoices/"+id.String())
	assert.Equal(t, 403, st)
}

func TestGetInvoice_AdminBypass(t *testing.T) {
	h, mock := newHandler(t)
	id, owner := uuid.New(), uuid.New()
	claims := middleware.JWTClaims{UserID: uuid.NewString(), Role: "admin"}
	app := fiber.New()
	app.Get("/invoices/:id", claimsMW(claims), h.GetInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).
		WillReturnRows(rowsFor(id, uuid.New(), &owner, nil))

	st, _ := do(t, app, "GET", "/invoices/"+id.String())
	assert.Equal(t, 200, st)
}

func TestGetInvoice_SiteManager(t *testing.T) {
	h, mock := newHandler(t)
	id, sid := uuid.New(), uuid.New()
	claims := middleware.JWTClaims{UserID: uuid.NewString(), Role: "user", AccountType: "site", SiteID: sid.String()}
	app := fiber.New()
	app.Get("/invoices/:id", claimsMW(claims), h.GetInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).
		WillReturnRows(rowsFor(id, uuid.New(), nil, &sid))

	st, _ := do(t, app, "GET", "/invoices/"+id.String())
	assert.Equal(t, 200, st)
}

func TestGetInvoice_NotFound(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Get("/invoices/:id", claimsMW(userClaims(uuid.New())), h.GetInvoice)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).WillReturnRows(sqlmock.NewRows(invoiceCols()))

	st, _ := do(t, app, "GET", "/invoices/"+id.String())
	assert.Equal(t, 404, st)
}

func TestGetInvoice_BadID(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Get("/invoices/:id", claimsMW(userClaims(uuid.New())), h.GetInvoice)
	st, _ := do(t, app, "GET", "/invoices/not-a-uuid")
	assert.Equal(t, 400, st)
}
