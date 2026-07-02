// Package audit provides a single place to record security-relevant actions to
// the audit_logs table. A failed audit write must never break the user-facing
// request, so errors are logged rather than returned.
package audit

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type Recorder struct {
	db  *sqlx.DB
	log *slog.Logger
}

func NewRecorder(db *sqlx.DB, log *slog.Logger) *Recorder {
	return &Recorder{db: db, log: log}
}

// Record writes one audit entry. It swallows DB errors (logging them) so the
// caller's request flow is never disrupted by an audit failure.
func (r *Recorder) Record(ctx context.Context, userID uuid.UUID, action, resource, detail, ip string) {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO audit_logs (user_id, action, resource, detail, ip) VALUES ($1, $2, $3, $4, $5)`,
		userID, action, resource, detail, ip,
	)
	if err != nil {
		r.log.Error("failed to write audit log",
			slog.String("user_id", userID.String()),
			slog.String("action", action),
			slog.Any("error", err),
		)
	}
}
