package main

import (
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
)

// demoPassword is shared by every demo account (meets the backend policy).
const demoPassword = "Demo1234"

type demoUser struct {
	Email       string
	Name        string
	AccountType string // individual | business | site
	Buildings   int    // buildings to own (0 for site, which uses site-scope)
}

// Fixed demo accounts so anyone can log in and immediately see rich charts.
var demoUsers = []demoUser{
	{"daire1@smartmeter.test", "Ayşe Yılmaz", "individual", 1},
	{"daire2@smartmeter.test", "Mehmet Demir", "individual", 1},
	{"daire3@smartmeter.test", "Zeynep Kaya", "individual", 1},
	{"daire4@smartmeter.test", "Ali Çelik", "individual", 1},
	{"daire5@smartmeter.test", "Fatma Şahin", "individual", 1},
	{"daire6@smartmeter.test", "Mustafa Aydın", "individual", 1},
	{"daire7@smartmeter.test", "Elif Arslan", "individual", 1},
	{"daire8@smartmeter.test", "Can Öztürk", "individual", 1},
	{"isletme@smartmeter.test", "Anadolu Market", "business", 3},
	{"site@smartmeter.test", "Demo Site Yönetimi", "site", 0},
}

// runDemo provisions fixed demo accounts (daire / işletme / site), assigns them
// meters, and backfills a long history so daily/weekly/monthly/yearly charts are
// all populated. Idempotent: re-running tops up rather than duplicating.
func runDemo(pg *sqlx.DB, days int, log *slog.Logger) error {
	if days < 365 {
		days = 395 // ensure the yearly view is full
	}

	if err := seedAssets(pg, 12, log); err != nil {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(demoPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("demo: hash password: %w", err)
	}

	for _, du := range demoUsers {
		var siteID *uuid.UUID
		if du.AccountType == "site" {
			id, err := freeSiteID(pg)
			if err != nil {
				return fmt.Errorf("demo: pick site: %w", err)
			}
			siteID = &id
		}
		uid, err := ensureUser(pg, du.Email, string(hash), du.Name, du.AccountType, siteID)
		if err != nil {
			return fmt.Errorf("demo: ensure user %s: %w", du.Email, err)
		}
		if du.Buildings > 0 {
			if err := assignBuildings(pg, uid, du.Buildings); err != nil {
				return fmt.Errorf("demo: assign buildings to %s: %w", du.Email, err)
			}
		}
	}

	if err := runSeed(pg, days, log); err != nil {
		return err
	}

	log.Info("demo: accounts ready",
		slog.Int("users", len(demoUsers)),
		slog.String("password", demoPassword),
		slog.Int("history_days", days))
	return nil
}

// ensureUser returns the user's id, creating it (with a free subscription) when
// the email does not already exist.
func ensureUser(pg *sqlx.DB, email, passwordHash, name, accountType string, siteID *uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	if err := pg.Get(&id, `SELECT id FROM users WHERE email = $1`, email); err == nil {
		return id, nil // already exists
	}

	id = uuid.New()
	if _, err := pg.Exec(
		`INSERT INTO users (id, email, password_hash, full_name, role, account_type, site_id, is_active)
		 VALUES ($1,$2,$3,$4,'user',$5,$6,true)`,
		id, email, passwordHash, name, accountType, nullableUUID(siteID)); err != nil {
		return uuid.Nil, err
	}
	if _, err := pg.Exec(
		`INSERT INTO subscriptions (user_id, plan, status) VALUES ($1, 'free', 'active')`, id); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// assignBuildings tops the user up to `target` owned buildings, taking the
// lowest-numbered free buildings (deterministic, leaves later sites intact).
func assignBuildings(pg *sqlx.DB, userID uuid.UUID, target int) error {
	var have int
	if err := pg.Get(&have, `SELECT COUNT(DISTINCT building_id) FROM meters WHERE user_id = $1`, userID); err != nil {
		return err
	}
	for k := have; k < target; k++ {
		var b uuid.UUID
		err := pg.Get(&b,
			`SELECT building_id FROM meters
			 WHERE user_id IS NULL AND building_id IS NOT NULL
			 GROUP BY building_id ORDER BY MIN(external_ref) LIMIT 1`)
		if err != nil {
			break // no free buildings left
		}
		if _, err := pg.Exec(`UPDATE meters SET user_id = $1 WHERE building_id = $2 AND user_id IS NULL`, userID, b); err != nil {
			return err
		}
	}
	return nil
}

// freeSiteID returns a site none of whose meters are individually owned, so it
// can be handed to a site-manager demo account without overlap.
func freeSiteID(pg *sqlx.DB) (uuid.UUID, error) {
	var id uuid.UUID
	err := pg.Get(&id, `
		SELECT s.id FROM sites s
		WHERE s.external_ref IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM meters m WHERE m.site_id = s.id AND m.user_id IS NOT NULL)
		ORDER BY s.external_ref LIMIT 1`)
	return id, err
}
