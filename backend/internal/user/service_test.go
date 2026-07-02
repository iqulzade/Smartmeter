package user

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

func userRow(id uuid.UUID) *sqlmock.Rows {
	return sqlmock.NewRows(testutil.UserColumns()).AddRow(
		id, "u@e.com", "hash", "Ad Soyad", "", "user", "individual",
		"", false, true, nil, nil, time.Now(), time.Now(),
	)
}

func TestGetByID_Found(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).WillReturnRows(userRow(id))

	u, err := svc.GetByID(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, id, u.ID)
}

func TestGetByID_NotFound(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT .* FROM users WHERE id").
		WillReturnRows(sqlmock.NewRows(testutil.UserColumns()))

	_, err := svc.GetByID(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestService_UpdateProfile(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectExec("UPDATE users SET full_name").
		WithArgs("Yeni Ad", "5559998877", id).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .* FROM users WHERE id").WithArgs(id).WillReturnRows(userRow(id))

	u, err := svc.UpdateProfile(context.Background(), id, "Yeni Ad", "5559998877")
	require.NoError(t, err)
	assert.Equal(t, id, u.ID)
}

func TestRequestDeletion_Success(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE users SET deletion_requested_at").WithArgs(id).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM refresh_tokens").WithArgs(id).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	assert.NoError(t, svc.RequestDeletion(context.Background(), id))
}

func TestRequestDeletion_AlreadyRequested(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE users SET deletion_requested_at").WithArgs(id).
		WillReturnResult(sqlmock.NewResult(0, 0))

	assert.ErrorIs(t, svc.RequestDeletion(context.Background(), id), ErrNotFound)
}

func TestPurgeExpiredDeletions(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectExec("UPDATE users SET").WillReturnResult(sqlmock.NewResult(0, 3))

	n, err := svc.PurgeExpiredDeletions(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(3), n)
}

func TestList(t *testing.T) {
	svc, mock := newService(t)
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT .* FROM users ORDER BY created_at").
		WithArgs(20, 0).
		WillReturnRows(userRow(uuid.New()))

	users, total, err := svc.List(context.Background(), 0, -5)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Len(t, users, 1)
}

func TestService_UpdateRole(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectExec("UPDATE users SET role").WithArgs(models.RoleAdmin, id).
		WillReturnResult(sqlmock.NewResult(0, 1))

	assert.NoError(t, svc.UpdateRole(context.Background(), id, models.RoleAdmin))
}

func TestService_UpdateRole_Invalid(t *testing.T) {
	svc, _ := newService(t)
	assert.ErrorIs(t, svc.UpdateRole(context.Background(), uuid.New(), models.Role("root")), ErrInvalidRole)
}

func TestService_UpdateRole_NotFound(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectExec("UPDATE users SET role").WithArgs(models.RoleUser, id).
		WillReturnResult(sqlmock.NewResult(0, 0))

	assert.ErrorIs(t, svc.UpdateRole(context.Background(), id, models.RoleUser), ErrNotFound)
}

func TestService_UpdateStatus(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectExec("UPDATE users SET is_active").WithArgs(false, id).
		WillReturnResult(sqlmock.NewResult(0, 1))

	assert.NoError(t, svc.UpdateStatus(context.Background(), id, false))
}

func TestService_UpdateStatus_NotFound(t *testing.T) {
	svc, mock := newService(t)
	id := uuid.New()
	mock.ExpectExec("UPDATE users SET is_active").WithArgs(true, id).
		WillReturnResult(sqlmock.NewResult(0, 0))

	assert.ErrorIs(t, svc.UpdateStatus(context.Background(), id, true), ErrNotFound)
}
