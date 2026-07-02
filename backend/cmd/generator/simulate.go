package main

import (
	"context"
	"log/slog"
	"math/rand"
	"os/signal"
	"syscall"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/smartmeter/backend/internal/meter"
	"github.com/smartmeter/backend/internal/models"
)

// runSimulate appends a fresh reading for every user-owned meter on each tick,
// emulating meters reporting in near real-time. It runs until interrupted.
func runSimulate(pg *sqlx.DB, tick time.Duration, log *slog.Logger) error {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ticker := time.NewTicker(tick)
	defer ticker.Stop()

	log.Info("simulate: live generation started", slog.Duration("tick", tick), slog.String("hint", "Ctrl+C to stop"))

	writeOnce(pg, rng, log) // emit an immediate first reading
	for {
		select {
		case <-ctx.Done():
			log.Info("simulate: stopped")
			return nil
		case <-ticker.C:
			writeOnce(pg, rng, log)
		}
	}
}

func writeOnce(pg *sqlx.DB, rng *rand.Rand, log *slog.Logger) {
	meters, err := demoMeters(pg)
	if err != nil {
		log.Error("simulate: load meters", slog.Any("error", err))
		return
	}
	now := time.Now()
	written := 0
	for _, m := range meters {
		v := meter.IntervalConsumption(m.UtilityType, m.Baseline, now, rng)
		if _, err := pg.Exec(
			`INSERT INTO meter_readings (time, meter_id, user_id, value, unit, source)
			 VALUES ($1,$2,$3,$4,$5,$6)`,
			now, m.ID, nullableUUID(m.UserID), v, m.UtilityType.Unit(), models.ReadingSourceSimulated); err != nil {
			log.Error("simulate: insert reading", slog.String("meter_id", m.ID.String()), slog.Any("error", err))
			continue
		}
		written++
	}
	log.Debug("simulate: tick written", slog.Int("readings", written))
}
