package meter

import (
	"context"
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

func meterCols() []string {
	return []string{
		"id", "external_ref", "building_id", "site_id", "user_id", "serial_number",
		"utility_type", "installation_date", "is_smart", "manufacturer", "baseline",
		"ownership_verified", "ownership_verified_at", "created_at",
	}
}

func TestListByUser(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	cols := []string{"id", "serial_number", "utility_type", "is_smart", "ownership_verified", "manufacturer",
		"installation_date", "building_name", "site_name", "district_name", "city_name"}
	bn, sn, dn, cn := "B1", "Site A", "Kadıköy", "İstanbul"
	mock.ExpectQuery("SELECT m.id, m.serial_number").WithArgs(uid).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			uuid.New(), "ELE-1", "electricity", true, false, nil, nil, bn, sn, dn, cn))

	views, err := svc.ListByUser(context.Background(), uid)
	require.NoError(t, err)
	require.Len(t, views, 1)
	assert.Equal(t, "kWh", views[0].Unit)
	assert.Equal(t, "Site A", *views[0].SiteName)
}

func TestGetByID_Found(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	uid := uuid.New()
	mock.ExpectQuery("SELECT id, external_ref, building_id").WithArgs(id).
		WillReturnRows(sqlmock.NewRows(meterCols()).AddRow(
			id, nil, nil, nil, uid, "ELE-1", "electricity", nil, true, "", 0.3, false, nil, time.Now()))

	m, err := svc.GetByID(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, models.UtilityElectricity, m.UtilityType)
	assert.True(t, Owns(m, uid))
}

func TestGetByID_NotFound(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT id, external_ref, building_id").
		WillReturnRows(sqlmock.NewRows(meterCols()))

	_, err := svc.GetByID(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestAddManualReading_InvalidValue(t *testing.T) {
	svc, _ := newService(t)
	m := &models.Meter{ID: uuid.New(), UtilityType: models.UtilityWater}
	assert.ErrorIs(t, svc.AddManualReading(context.Background(), m, 0, time.Now()), ErrInvalidValue)
}

func TestAddManualReading_OK(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	m := &models.Meter{ID: uuid.New(), UserID: &uid, UtilityType: models.UtilityElectricity}
	mock.ExpectExec("INSERT INTO meter_readings").WillReturnResult(sqlmock.NewResult(1, 1))

	assert.NoError(t, svc.AddManualReading(context.Background(), m, 5.5, time.Now()))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestLatest_Found(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT time, meter_id, user_id, value").WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"time", "meter_id", "user_id", "value", "unit", "source"}).
			AddRow(time.Now(), id, nil, 3.2, "kWh", "simulated"))

	r, err := svc.Latest(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, 3.2, r.Value)
}

func TestLatest_None(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT time, meter_id, user_id, value").
		WillReturnRows(sqlmock.NewRows([]string{"time", "meter_id", "user_id", "value", "unit", "source"}))

	_, err := svc.Latest(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrNoReadings)
}

func TestSeries(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	now := time.Now()
	mock.ExpectQuery("SELECT time_bucket").
		WillReturnRows(sqlmock.NewRows([]string{"bucket", "value"}).
			AddRow(now.Add(-time.Hour), 1.5).AddRow(now, 2.5))

	pts, err := svc.Series(context.Background(), id, "1 hour", now.Add(-2*time.Hour), now.Add(time.Hour))
	require.NoError(t, err)
	assert.Len(t, pts, 2)
	assert.Equal(t, 2.5, pts[1].Value)
}

func TestSeries_BadBucketFallsBack(t *testing.T) {
	svc, mock := newService(t)
	// Even with an unknown bucket, the query still runs (service substitutes "1 hour").
	mock.ExpectQuery("SELECT time_bucket").
		WillReturnRows(sqlmock.NewRows([]string{"bucket", "value"}))

	_, err := svc.Series(context.Background(), uuid.New(), "5 seconds", time.Now().Add(-time.Hour), time.Now())
	require.NoError(t, err)
}

func TestSummary(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT COALESCE\\(SUM\\(value\\)").
		WillReturnRows(sqlmock.NewRows([]string{"sum", "count"}).AddRow(123.4, 96))

	total, count, err := svc.Summary(context.Background(), id, time.Now().Add(-24*time.Hour), time.Now())
	require.NoError(t, err)
	assert.Equal(t, 123.4, total)
	assert.Equal(t, 96, count)
}

func TestAddManualReading_DefaultsTimestamp(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	m := &models.Meter{ID: uuid.New(), UserID: &uid, UtilityType: models.UtilityNaturalGas}
	mock.ExpectExec("INSERT INTO meter_readings").WillReturnResult(sqlmock.NewResult(1, 1))

	// Zero time => service should substitute time.Now().
	assert.NoError(t, svc.AddManualReading(context.Background(), m, 2.0, time.Time{}))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestOwns(t *testing.T) {
	uid := uuid.New()
	assert.True(t, Owns(&models.Meter{UserID: &uid}, uid))
	assert.False(t, Owns(&models.Meter{}, uid))
	other := uuid.New()
	assert.False(t, Owns(&models.Meter{UserID: &other}, uid))
}
