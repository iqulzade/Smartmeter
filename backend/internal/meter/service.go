// Package meter owns metering assets and their time-series readings: listing a
// user's meters, manual reading entry, latest reading (near-real-time polling),
// time-bucketed series for charts, and consumption summaries.
package meter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/smartmeter/backend/internal/models"
)

type Service struct {
	db  *sqlx.DB
	log *slog.Logger
}

func NewService(db *sqlx.DB, log *slog.Logger) *Service {
	return &Service{db: db, log: log}
}

// allowedBuckets restricts time_bucket intervals to a safe, known set.
var allowedBuckets = map[string]bool{
	"15 minutes": true,
	"1 hour":     true,
	"1 day":      true,
}

const meterViewSelect = `
	SELECT m.id, m.serial_number, m.utility_type, m.is_smart, m.manufacturer, m.installation_date,
	       m.ownership_verified,
	       b.name AS building_name, s.name AS site_name, d.name AS district_name, c.name AS city_name
	FROM meters m
	LEFT JOIN buildings b ON b.id = m.building_id
	LEFT JOIN sites s     ON s.id = m.site_id
	LEFT JOIN districts d ON d.id = s.district_id
	LEFT JOIN cities c    ON c.id = d.city_id`

// ListByUser returns the meters owned by a user (individual/business scope).
func (s *Service) ListByUser(ctx context.Context, userID uuid.UUID) ([]MeterView, error) {
	return s.listMeterViews(ctx, meterViewSelect+` WHERE m.user_id = $1 ORDER BY m.utility_type`, userID)
}

// ListBySite returns every meter of a site (site-manager scope).
func (s *Service) ListBySite(ctx context.Context, siteID uuid.UUID) ([]MeterView, error) {
	return s.listMeterViews(ctx, meterViewSelect+` WHERE m.site_id = $1 ORDER BY b.name, m.utility_type`, siteID)
}

func (s *Service) listMeterViews(ctx context.Context, q string, arg interface{}) ([]MeterView, error) {
	rows, err := s.db.QueryxContext(ctx, q, arg)
	if err != nil {
		return nil, fmt.Errorf("meter: list: %w", err)
	}
	defer rows.Close()

	views := []MeterView{}
	for rows.Next() {
		var v MeterView
		if err := rows.StructScan(&v); err != nil {
			return nil, fmt.Errorf("meter: scan: %w", err)
		}
		v.Unit = v.UtilityType.Unit()
		views = append(views, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("meter: rows: %w", err)
	}
	return views, nil
}

// GetByID loads a meter (used for ownership checks and detail).
func (s *Service) GetByID(ctx context.Context, meterID uuid.UUID) (*models.Meter, error) {
	const q = `
		SELECT id, external_ref, building_id, site_id, user_id, serial_number, utility_type,
		       installation_date, is_smart, COALESCE(manufacturer, '') AS manufacturer, baseline,
		       ownership_verified, ownership_verified_at, created_at
		FROM meters WHERE id = $1`

	var m models.Meter
	err := s.db.QueryRowxContext(ctx, q, meterID).StructScan(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("meter: get by id: %w", err)
	}
	return &m, nil
}

// AddManualReading records a user-entered reading for a meter.
func (s *Service) AddManualReading(ctx context.Context, m *models.Meter, value float64, ts time.Time) error {
	if value <= 0 {
		return ErrInvalidValue
	}
	if ts.IsZero() {
		ts = time.Now()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO meter_readings (time, meter_id, user_id, value, unit, source)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		ts, m.ID, m.UserID, value, m.UtilityType.Unit(), models.ReadingSourceManual,
	)
	if err != nil {
		return fmt.Errorf("meter: add manual reading: %w", err)
	}
	return nil
}

// Latest returns the most recent reading for a meter (near-real-time polling).
func (s *Service) Latest(ctx context.Context, meterID uuid.UUID) (*models.Reading, error) {
	var r models.Reading
	err := s.db.QueryRowxContext(ctx,
		`SELECT time, meter_id, user_id, value, unit, source
		 FROM meter_readings WHERE meter_id = $1 ORDER BY time DESC LIMIT 1`, meterID,
	).StructScan(&r)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoReadings
	}
	if err != nil {
		return nil, fmt.Errorf("meter: latest reading: %w", err)
	}
	return &r, nil
}

// Series returns time-bucketed consumption between from and to.
func (s *Service) Series(ctx context.Context, meterID uuid.UUID, bucket string, from, to time.Time) ([]BucketPoint, error) {
	if !allowedBuckets[bucket] {
		bucket = "1 hour"
	}
	const q = `
		SELECT time_bucket($1::interval, time) AS bucket, SUM(value) AS value
		FROM meter_readings
		WHERE meter_id = $2 AND time >= $3 AND time < $4
		GROUP BY bucket ORDER BY bucket`

	rows, err := s.db.QueryxContext(ctx, q, bucket, meterID, from, to)
	if err != nil {
		return nil, fmt.Errorf("meter: series: %w", err)
	}
	defer rows.Close()

	points := []BucketPoint{}
	for rows.Next() {
		var p BucketPoint
		if err := rows.StructScan(&p); err != nil {
			return nil, fmt.Errorf("meter: series scan: %w", err)
		}
		points = append(points, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("meter: series rows: %w", err)
	}
	return points, nil
}

// rangeSpec returns the [from, to) window plus the SQL bucket expression for a
// coarse range. Boundaries are aligned to bucket starts (in UTC, matching how
// time_bucket / date_trunc group) and the in-progress current bucket is
// excluded, so every returned bar is a full period (no misleading partial
// buckets at the edges). The bucket expression is fixed (never user input).
func rangeSpec(rng string, now time.Time) (from, to time.Time, bucketExpr, label string) {
	u := now.UTC()
	day := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	switch rng {
	case "day":
		to = u.Truncate(time.Hour)
		return to.Add(-24 * time.Hour), to, "time_bucket('1 hour', time)", "day"
	case "month":
		return day.AddDate(0, 0, -30), day, "time_bucket('1 day', time)", "month"
	case "year":
		month := time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
		return month.AddDate(0, -12, 0), month, "date_trunc('month', time)", "year"
	default: // week
		return day.AddDate(0, 0, -7), day, "time_bucket('1 day', time)", "week"
	}
}

// SeriesByRange returns the time-bucketed consumption series for a coarse range
// (day/week/month/year), choosing a sensible bucket width for each.
func (s *Service) SeriesByRange(ctx context.Context, meterID uuid.UUID, rng string) (label string, from, to time.Time, points []BucketPoint, err error) {
	var bucketExpr string
	from, to, bucketExpr, label = rangeSpec(rng, time.Now())

	q := fmt.Sprintf(`
		SELECT %s AS bucket, SUM(value) AS value
		FROM meter_readings
		WHERE meter_id = $1 AND time >= $2 AND time < $3
		GROUP BY bucket ORDER BY bucket`, bucketExpr)

	rows, e := s.db.QueryxContext(ctx, q, meterID, from, to)
	if e != nil {
		err = fmt.Errorf("meter: series range: %w", e)
		return
	}
	defer rows.Close()

	points = []BucketPoint{}
	for rows.Next() {
		var p BucketPoint
		if e := rows.StructScan(&p); e != nil {
			err = fmt.Errorf("meter: series scan: %w", e)
			return
		}
		points = append(points, p)
	}
	err = rows.Err()
	return
}

// Summary returns total consumption and sample count over a period.
func (s *Service) Summary(ctx context.Context, meterID uuid.UUID, from, to time.Time) (float64, int, error) {
	var total float64
	var count int
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(value), 0), COUNT(*) FROM meter_readings
		 WHERE meter_id = $1 AND time >= $2 AND time < $3`, meterID, from, to,
	).Scan(&total, &count)
	if err != nil {
		return 0, 0, fmt.Errorf("meter: summary: %w", err)
	}
	return total, count, nil
}

// MarkOwnershipVerified flags a meter's ownership as verified (idempotent).
func (s *Service) MarkOwnershipVerified(ctx context.Context, meterID uuid.UUID) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE meters SET ownership_verified = TRUE, ownership_verified_at = NOW()
		 WHERE id = $1 AND ownership_verified = FALSE`, meterID)
	if err != nil {
		return fmt.Errorf("meter: mark ownership verified: %w", err)
	}
	return nil
}

// Location returns a human "Site · City" label for a meter (best-effort; empty
// when unknown). Used by the PDF report header.
func (s *Service) Location(ctx context.Context, meterID uuid.UUID) string {
	var site, city sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT s.name, c.name
		FROM meters m
		LEFT JOIN sites s     ON s.id = m.site_id
		LEFT JOIN districts d ON d.id = s.district_id
		LEFT JOIN cities c    ON c.id = d.city_id
		WHERE m.id = $1`, meterID).Scan(&site, &city)
	if err != nil {
		return ""
	}
	parts := make([]string, 0, 2)
	if site.Valid && site.String != "" {
		parts = append(parts, site.String)
	}
	if city.Valid && city.String != "" {
		parts = append(parts, city.String)
	}
	return strings.Join(parts, " · ")
}

// Owns reports whether the meter belongs to the given user.
func Owns(m *models.Meter, userID uuid.UUID) bool {
	return m.UserID != nil && *m.UserID == userID
}
