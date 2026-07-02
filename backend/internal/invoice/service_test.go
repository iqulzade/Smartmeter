package invoice

import (
	"context"
	"database/sql/driver"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newService(t *testing.T) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := testutil.MockDB(t)
	return NewService(db, testutil.Logger()), mock
}

// invoiceCols returns the column set for invoiceViewSelect (invoice fields +
// joined location names), in order.
func invoiceCols() []string {
	return []string{
		"id", "meter_id", "user_id", "site_id", "utility_type", "invoice_number",
		"period_start", "period_end", "consumption", "unit", "unit_price",
		"subtotal", "fixed_charge", "tax_rate", "tax_amount", "total", "currency",
		"status", "issued_at", "due_date", "paid_at", "created_at",
		"serial_number", "building_name", "site_name", "city_name",
	}
}

// invoiceRow builds the ordered driver values for one invoiceViewSelect row.
func invoiceRow(id, meterID uuid.UUID, userID *uuid.UUID, siteID *uuid.UUID) []driver.Value {
	now := time.Now()
	ps := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	pe := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	return []driver.Value{
		id, meterID, userID, siteID, "electricity", "SM-202605-000001",
		ps, pe, 240.0, "kWh", 2.40,
		576.0, 35.0, 0.20, 122.2, 733.2, "₺",
		"unpaid", now, pe.AddDate(0, 0, 15), nil, now,
		"ELE-1", strptr("B1"), strptr("Site A"), strptr("İstanbul"),
	}
}

func strptr(s string) *string { return &s }

func TestListForUser(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mid := uuid.New()
	rows := sqlmock.NewRows(invoiceCols()).AddRow(invoiceRow(uuid.New(), mid, &uid, nil)...)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(uid).WillReturnRows(rows)

	views, err := svc.ListForUser(context.Background(), uid)
	require.NoError(t, err)
	require.Len(t, views, 1)
	assert.Equal(t, models.UtilityElectricity, views[0].UtilityType)
	assert.Equal(t, 733.2, views[0].Total)
	assert.Equal(t, "ELE-1", views[0].SerialNumber)
	assert.Equal(t, "Site A", *views[0].SiteName)
}

func TestListForSite(t *testing.T) {
	svc, mock := newService(t)
	sid := uuid.New()
	rows := sqlmock.NewRows(invoiceCols()).AddRow(invoiceRow(uuid.New(), uuid.New(), nil, &sid)...)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(sid).WillReturnRows(rows)

	views, err := svc.ListForSite(context.Background(), sid)
	require.NoError(t, err)
	require.Len(t, views, 1)
}

func TestGetByID_Found(t *testing.T) {
	svc, mock := newService(t)
	id, mid, uid := uuid.New(), uuid.New(), uuid.New()
	rows := sqlmock.NewRows(invoiceCols()).AddRow(invoiceRow(id, mid, &uid, nil)...)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WithArgs(id).WillReturnRows(rows)

	v, err := svc.GetByID(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, uid, *v.UserID)
	assert.Equal(t, models.InvoiceStatusUnpaid, v.Status)
}

func TestGetByID_NotFound(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT i.id, i.meter_id").WillReturnRows(sqlmock.NewRows(invoiceCols()))

	_, err := svc.GetByID(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrNotFound)
}
