package main

import (
	"fmt"
	"log/slog"
	"math/rand"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/smartmeter/backend/internal/meter"
	"github.com/smartmeter/backend/internal/models"
)

type ownedMeter struct {
	ID          uuid.UUID          `db:"id"`
	UserID      *uuid.UUID         `db:"user_id"`
	UtilityType models.UtilityType `db:"utility_type"`
	Baseline    float64            `db:"baseline"`
}

// demoMeters returns the meters that should carry generated readings: any
// user-owned meter plus all meters of sites overseen by a site-type user.
func demoMeters(pg *sqlx.DB) ([]ownedMeter, error) {
	var ms []ownedMeter
	err := pg.Select(&ms, `
		SELECT id, user_id, utility_type, baseline FROM meters
		WHERE user_id IS NOT NULL
		   OR site_id IN (SELECT site_id FROM users WHERE account_type = 'site' AND site_id IS NOT NULL)`)
	if err != nil {
		return nil, fmt.Errorf("generator: select demo meters: %w", err)
	}
	return ms, nil
}

// runSeed backfills 15-minute readings for the last `days` days for every
// user-owned meter. It first clears prior simulated readings so re-runs are
// idempotent.
func runSeed(pg *sqlx.DB, days int, log *slog.Logger) error {
	meters, err := demoMeters(pg)
	if err != nil {
		return err
	}
	if len(meters) == 0 {
		log.Warn("seed: no user-owned meters; run import first")
		return nil
	}

	ids := make([]uuid.UUID, len(meters))
	for i, m := range meters {
		ids[i] = m.ID
	}
	if _, err := pg.Exec(
		`DELETE FROM meter_readings WHERE source = 'simulated' AND meter_id = ANY($1)`,
		pq.Array(ids)); err != nil {
		return fmt.Errorf("seed: clear previous: %w", err)
	}

	now := time.Now().Truncate(15 * time.Minute)
	start := now.Add(-time.Duration(days) * 24 * time.Hour)
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	tx, err := pg.Begin()
	if err != nil {
		return fmt.Errorf("seed: begin tx: %w", err)
	}
	stmt, err := tx.Prepare(pq.CopyIn("meter_readings", "time", "meter_id", "user_id", "value", "unit", "source"))
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("seed: prepare copy: %w", err)
	}

	var rows int64
	for _, m := range meters {
		unit := m.UtilityType.Unit()
		uid := nullableUUID(m.UserID)
		for t := start; t.Before(now); t = t.Add(15 * time.Minute) {
			v := meter.IntervalConsumption(m.UtilityType, m.Baseline, t, rng)
			if _, err := stmt.Exec(t, m.ID, uid, v, unit, models.ReadingSourceSimulated); err != nil {
				tx.Rollback()
				return fmt.Errorf("seed: copy row: %w", err)
			}
			rows++
		}
	}
	if _, err := stmt.Exec(); err != nil {
		tx.Rollback()
		return fmt.Errorf("seed: flush copy: %w", err)
	}
	if err := stmt.Close(); err != nil {
		tx.Rollback()
		return fmt.Errorf("seed: close copy: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("seed: commit: %w", err)
	}

	log.Info("seed: history written", slog.Int("meters", len(meters)), slog.Int("days", days), slog.Int64("rows", rows))
	return nil
}
