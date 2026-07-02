// Command generator populates the demo data for the SmartMeter platform.
//
// Modes:
//
//	import    Seed the curated (embedded) Turkish asset hierarchy into Postgres
//	          and assign each individual user a building's meters.
//	demo      Create fixed demo accounts (daire / işletme / site) with a long
//	          history so all chart ranges are populated.
//	seed      Backfill 15-minute historical readings for the demo meter set.
//	invoices  Materialise one monthly invoice per demo meter from readings.
//	simulate  Continuously append near-real-time readings until interrupted.
//	all       import + seed + invoices + simulate.
//
// Example:
//
//	go run ./cmd/generator -mode=demo -days=395
package main

import (
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/smartmeter/backend/internal/platform/config"
	"github.com/smartmeter/backend/internal/platform/database"
	"github.com/smartmeter/backend/internal/platform/logger"
)

func main() {
	mode := flag.String("mode", "all", "import | demo | seed | invoices | simulate | all")
	sites := flag.Int("sites", 20, "number of sites to seed")
	days := flag.Int("days", 30, "days of history to seed")
	tick := flag.Duration("tick", 7*time.Second, "interval between live readings")
	flag.Parse()

	cfg := config.Load()
	log := logger.New(cfg.LogLevel, cfg.Environment)

	pg, err := database.NewPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Error("generator: connect to Postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer pg.Close()

	// Ensure the schema exists (safe if the API already ran migrations).
	if err := database.RunMigrations(pg, "migrations"); err != nil {
		log.Error("generator: migrations", slog.Any("error", err))
		os.Exit(1)
	}

	run := func(name string, fn func() error) {
		if err := fn(); err != nil {
			log.Error("generator: "+name+" failed", slog.Any("error", err))
			os.Exit(1)
		}
	}

	switch *mode {
	case "import":
		run("import", func() error { return runImport(pg, *sites, log) })
	case "demo":
		run("demo", func() error { return runDemo(pg, *days, log) })
		run("invoices", func() error { return runInvoices(pg, log) })
	case "seed":
		run("seed", func() error { return runSeed(pg, *days, log) })
	case "invoices":
		run("invoices", func() error { return runInvoices(pg, log) })
	case "simulate":
		run("simulate", func() error { return runSimulate(pg, *tick, log) })
	case "all":
		run("import", func() error { return runImport(pg, *sites, log) })
		run("seed", func() error { return runSeed(pg, *days, log) })
		run("invoices", func() error { return runInvoices(pg, log) })
		run("simulate", func() error { return runSimulate(pg, *tick, log) })
	default:
		log.Error("generator: unknown mode", slog.String("mode", *mode))
		os.Exit(1)
	}
}
