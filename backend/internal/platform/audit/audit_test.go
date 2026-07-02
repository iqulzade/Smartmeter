package audit

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRecorder(t *testing.T) (*Recorder, sqlmock.Sqlmock) {
	t.Helper()
	mockDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mockDB.Close() })
	db := sqlx.NewDb(mockDB, "postgres")
	return NewRecorder(db, slog.New(slog.NewTextHandler(io.Discard, nil))), mock
}

func TestRecord_Success(t *testing.T) {
	rec, mock := newRecorder(t)
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))

	rec.Record(context.Background(), uuid.New(), "login", "session", "detail", "127.0.0.1")
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRecord_SwallowsError(t *testing.T) {
	rec, mock := newRecorder(t)
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnError(errors.New("db down"))

	// Must not panic or propagate; failure is only logged.
	rec.Record(context.Background(), uuid.New(), "login", "session", "detail", "127.0.0.1")
	assert.NoError(t, mock.ExpectationsWereMet())
}
