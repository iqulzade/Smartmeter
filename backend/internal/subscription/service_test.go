package subscription

import (
	"context"
	"errors"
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

func TestCreateDefault(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectExec("INSERT INTO subscriptions").
		WithArgs(sqlmock.AnyArg(), models.PlanFree, models.SubStatusActive).
		WillReturnResult(sqlmock.NewResult(1, 1))

	require.NoError(t, svc.CreateDefault(context.Background(), uuid.New()))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestActivePlan_Found(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT plan FROM subscriptions").
		WillReturnRows(sqlmock.NewRows([]string{"plan"}).AddRow("premium"))

	assert.Equal(t, models.PlanPremium, svc.ActivePlan(context.Background(), uuid.New()))
}

func TestActivePlan_DefaultsToFree(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT plan FROM subscriptions").
		WillReturnError(errors.New("no rows / db error"))

	assert.Equal(t, models.PlanFree, svc.ActivePlan(context.Background(), uuid.New()))
}

func TestActivatePremium_UpdatesExisting(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	mock.ExpectExec("UPDATE subscriptions").
		WithArgs(uid, models.PlanPremium, models.SubStatusActive).
		WillReturnResult(sqlmock.NewResult(0, 1))

	require.NoError(t, svc.ActivatePremium(context.Background(), uid))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestActivatePremium_InsertsWhenNoActiveRow(t *testing.T) {
	svc, mock := newService(t)
	uid := uuid.New()
	// No active row updated → falls back to insert.
	mock.ExpectExec("UPDATE subscriptions").
		WithArgs(uid, models.PlanPremium, models.SubStatusActive).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO subscriptions").
		WithArgs(uid, models.PlanPremium, models.SubStatusActive).
		WillReturnResult(sqlmock.NewResult(1, 1))

	require.NoError(t, svc.ActivatePremium(context.Background(), uid))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestGetActive_Found(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	cols := []string{
		"id", "user_id", "plan", "status", "current_period_start", "current_period_end",
		"iyzico_subscription_ref", "iyzico_customer_ref", "created_at", "updated_at",
	}
	mock.ExpectQuery("SELECT id, user_id, plan, status").
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			uuid.New(), id, "premium", "active", time.Now(), time.Now(), "", "", time.Now(), time.Now(),
		))

	sub, err := svc.GetActive(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, models.PlanPremium, sub.Plan)
}

func TestGetActive_NotFound(t *testing.T) {
	svc, mock := newService(t)
	cols := []string{
		"id", "user_id", "plan", "status", "current_period_start", "current_period_end",
		"iyzico_subscription_ref", "iyzico_customer_ref", "created_at", "updated_at",
	}
	mock.ExpectQuery("SELECT id, user_id, plan, status").
		WillReturnRows(sqlmock.NewRows(cols))

	_, err := svc.GetActive(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrNotFound)
}
