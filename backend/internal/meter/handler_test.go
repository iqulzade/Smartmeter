package meter

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/platform/audit"
	"github.com/smartmeter/backend/internal/platform/middleware"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newHandler(t *testing.T) (*Handler, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	svc := NewService(db, testutil.Logger())
	rec := audit.NewRecorder(db, testutil.Logger())
	return NewHandler(svc, rec, NewMockVerifier(), nil, testutil.Logger()), mock
}

func claimsMW(userID, role string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Locals("claims", middleware.JWTClaims{UserID: userID, Role: role, Plan: "free"})
		return c.Next()
	}
}

func do(t *testing.T, app *fiber.App, method, path string, body any) (int, []byte) {
	t.Helper()
	var buf []byte
	if body != nil {
		buf, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	out := make([]byte, resp.ContentLength)
	if resp.ContentLength > 0 {
		_, _ = resp.Body.Read(out)
	}
	return resp.StatusCode, out
}

func meterRow(id, uid uuid.UUID) *sqlmock.Rows {
	cols := []string{
		"id", "external_ref", "building_id", "site_id", "user_id", "serial_number",
		"utility_type", "installation_date", "is_smart", "manufacturer", "baseline",
		"ownership_verified", "ownership_verified_at", "created_at",
	}
	return sqlmock.NewRows(cols).AddRow(id, nil, nil, nil, uid, "ELE-1", "electricity", nil, true, "", 0.3, false, nil, time.Now())
}

func TestListMeters(t *testing.T) {
	h, mock := newHandler(t)
	uid := uuid.New()
	app := fiber.New()
	app.Get("/meters", claimsMW(uid.String(), "user"), h.ListMeters)
	cols := []string{"id", "serial_number", "utility_type", "is_smart", "ownership_verified", "manufacturer",
		"installation_date", "building_name", "site_name", "district_name", "city_name"}
	mock.ExpectQuery("SELECT m.id, m.serial_number").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(uuid.New(), "ELE-1", "electricity", true, false, nil, nil, nil, nil, nil, nil))

	st, _ := do(t, app, "GET", "/meters", nil)
	assert.Equal(t, 200, st)
}

func TestGetMeter_Owned(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id", claimsMW(uid.String(), "user"), h.GetMeter)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))

	st, _ := do(t, app, "GET", "/meters/"+id.String(), nil)
	assert.Equal(t, 200, st)
}

func TestGetMeter_Forbidden(t *testing.T) {
	h, mock := newHandler(t)
	id, owner, other := uuid.New(), uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id", claimsMW(other.String(), "user"), h.GetMeter)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, owner))

	st, _ := do(t, app, "GET", "/meters/"+id.String(), nil)
	assert.Equal(t, 403, st)
}

func TestGetMeter_AdminBypass(t *testing.T) {
	h, mock := newHandler(t)
	id, owner := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id", claimsMW(uuid.NewString(), "admin"), h.GetMeter)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, owner))

	st, _ := do(t, app, "GET", "/meters/"+id.String(), nil)
	assert.Equal(t, 200, st)
}

func TestGetMeter_NotFound(t *testing.T) {
	h, mock := newHandler(t)
	id := uuid.New()
	app := fiber.New()
	app.Get("/meters/:id", claimsMW(uuid.NewString(), "user"), h.GetMeter)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).
		WillReturnRows(sqlmock.NewRows(meterCols()))

	st, _ := do(t, app, "GET", "/meters/"+id.String(), nil)
	assert.Equal(t, 404, st)
}

func TestGetMeter_BadID(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Get("/meters/:id", claimsMW(uuid.NewString(), "user"), h.GetMeter)
	st, _ := do(t, app, "GET", "/meters/not-a-uuid", nil)
	assert.Equal(t, 400, st)
}

func TestAddReading_OK(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/meters/:id/readings", claimsMW(uid.String(), "user"), h.AddReading)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))
	mock.ExpectExec("INSERT INTO meter_readings").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, _ := do(t, app, "POST", "/meters/"+id.String()+"/readings", map[string]float64{"value": 12.5})
	assert.Equal(t, 201, st)
}

func TestAddReading_InvalidValue(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/meters/:id/readings", claimsMW(uid.String(), "user"), h.AddReading)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))

	st, _ := do(t, app, "POST", "/meters/"+id.String()+"/readings", map[string]float64{"value": 0})
	assert.Equal(t, 400, st)
}

func TestLatestReading(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id/readings/latest", claimsMW(uid.String(), "user"), h.LatestReading)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))
	mock.ExpectQuery("SELECT time, meter_id, user_id, value").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"time", "meter_id", "user_id", "value", "unit", "source"}).
			AddRow(time.Now(), id, uid, 4.2, "kWh", "simulated"))

	st, _ := do(t, app, "GET", "/meters/"+id.String()+"/readings/latest", nil)
	assert.Equal(t, 200, st)
}

func TestSeriesEndpoint(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id/readings", claimsMW(uid.String(), "user"), h.Series)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))
	mock.ExpectQuery("SELECT time_bucket").
		WillReturnRows(sqlmock.NewRows([]string{"bucket", "value"}).AddRow(time.Now(), 1.0))

	st, _ := do(t, app, "GET", "/meters/"+id.String()+"/readings?bucket=1%20hour", nil)
	assert.Equal(t, 200, st)
}

func TestSummaryEndpoint(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id/summary", claimsMW(uid.String(), "user"), h.Summary)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))
	mock.ExpectQuery("SELECT COALESCE\\(SUM\\(value\\)").
		WillReturnRows(sqlmock.NewRows([]string{"sum", "count"}).AddRow(50.0, 10))

	st, _ := do(t, app, "GET", "/meters/"+id.String()+"/summary", nil)
	assert.Equal(t, 200, st)
}

func TestLatestReading_None(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id/readings/latest", claimsMW(uid.String(), "user"), h.LatestReading)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))
	mock.ExpectQuery("SELECT time, meter_id, user_id, value").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"time", "meter_id", "user_id", "value", "unit", "source"}))

	st, _ := do(t, app, "GET", "/meters/"+id.String()+"/readings/latest", nil)
	assert.Equal(t, 404, st)
}

func TestSummaryEndpoint_WithDates(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id/summary", claimsMW(uid.String(), "user"), h.Summary)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))
	mock.ExpectQuery("SELECT COALESCE\\(SUM\\(value\\)").
		WillReturnRows(sqlmock.NewRows([]string{"sum", "count"}).AddRow(7.0, 3))

	url := "/meters/" + id.String() + "/summary?from=2026-06-01T00:00:00Z&to=2026-06-10T00:00:00Z"
	st, _ := do(t, app, "GET", url, nil)
	assert.Equal(t, 200, st)
}

func TestParseTime(t *testing.T) {
	fb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, fb, parseTime("", fb))
	assert.Equal(t, fb, parseTime("garbage", fb))
	got := parseTime("2026-06-15T12:00:00Z", fb)
	assert.Equal(t, 2026, got.Year())
	assert.Equal(t, time.June, got.Month())
}

func TestListMeters_NoClaims(t *testing.T) {
	h, _ := newHandler(t)
	app := fiber.New()
	app.Get("/meters", h.ListMeters)
	st, _ := do(t, app, "GET", "/meters", nil)
	assert.Equal(t, 401, st)
}

func verifiedMeterRow(id, uid uuid.UUID, verified bool) *sqlmock.Rows {
	cols := []string{
		"id", "external_ref", "building_id", "site_id", "user_id", "serial_number",
		"utility_type", "installation_date", "is_smart", "manufacturer", "baseline",
		"ownership_verified", "ownership_verified_at", "created_at",
	}
	return sqlmock.NewRows(cols).AddRow(id, nil, nil, nil, uid, "ELE-1", "electricity", nil, true, "", 0.3, verified, nil, time.Now())
}

func TestVerifyOwnership_OK(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/meters/:id/verify-ownership", claimsMW(uid.String(), "user"), h.VerifyOwnership)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(verifiedMeterRow(id, uid, false))
	mock.ExpectExec("UPDATE meters SET ownership_verified").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, _ := do(t, app, "POST", "/meters/"+id.String()+"/verify-ownership",
		map[string]string{"identity_number": "10000000146", "subscriber_no": "TR-1"})
	assert.Equal(t, 200, st)
}

func TestVerifyOwnership_Failed(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/meters/:id/verify-ownership", claimsMW(uid.String(), "user"), h.VerifyOwnership)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(verifiedMeterRow(id, uid, false))

	st, _ := do(t, app, "POST", "/meters/"+id.String()+"/verify-ownership",
		map[string]string{"identity_number": "111", "subscriber_no": "TR-1"})
	assert.Equal(t, 422, st)
}

func TestVerifyOwnership_AlreadyVerified(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/meters/:id/verify-ownership", claimsMW(uid.String(), "user"), h.VerifyOwnership)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(verifiedMeterRow(id, uid, true))

	st, _ := do(t, app, "POST", "/meters/"+id.String()+"/verify-ownership",
		map[string]string{"identity_number": "10000000146", "subscriber_no": "TR-1"})
	assert.Equal(t, 200, st)
}

type fakeNotifier struct {
	called bool
	userID uuid.UUID
	serial string
}

func (f *fakeNotifier) NotifyOwnershipVerified(userID uuid.UUID, serial string) {
	f.called = true
	f.userID = userID
	f.serial = serial
}

func TestVerifyOwnership_Notifies(t *testing.T) {
	db, mock := testutil.MockDB(t)
	svc := NewService(db, testutil.Logger())
	rec := audit.NewRecorder(db, testutil.Logger())
	fn := &fakeNotifier{}
	h := NewHandler(svc, rec, NewMockVerifier(), fn, testutil.Logger())

	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Post("/meters/:id/verify-ownership", claimsMW(uid.String(), "user"), h.VerifyOwnership)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(verifiedMeterRow(id, uid, false))
	mock.ExpectExec("UPDATE meters SET ownership_verified").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	st, _ := do(t, app, "POST", "/meters/"+id.String()+"/verify-ownership",
		map[string]string{"identity_number": "10000000146", "subscriber_no": "TR-1"})
	assert.Equal(t, 200, st)
	assert.True(t, fn.called)
	assert.Equal(t, uid, fn.userID)
	assert.Equal(t, "ELE-1", fn.serial)
}

func TestReport_PDF(t *testing.T) {
	h, mock := newHandler(t)
	id, uid := uuid.New(), uuid.New()
	app := fiber.New()
	app.Get("/meters/:id/report.pdf", claimsMW(uid.String(), "user"), h.Report)
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).WillReturnRows(meterRow(id, uid))
	mock.ExpectQuery("GROUP BY bucket").
		WillReturnRows(sqlmock.NewRows([]string{"bucket", "value"}).
			AddRow(time.Now().Add(-48*time.Hour), 12.5).AddRow(time.Now().Add(-24*time.Hour), 9.0))
	mock.ExpectQuery("SELECT s.name, c.name").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"name", "name"}).AddRow("Site A", "İstanbul"))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest("GET", "/meters/"+id.String()+"/report.pdf?range=month", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)
	assert.Equal(t, "application/pdf", resp.Header.Get("Content-Type"))
	assert.Contains(t, resp.Header.Get("Content-Disposition"), ".pdf")
}
