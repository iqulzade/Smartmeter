//go:build integration

// Integration tests run against a real PostgreSQL/TimescaleDB instance.
// They are excluded from the default `go test ./...` by the build tag above.
//
// Run with a database available (e.g. via docker-compose):
//
//	TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/smartmeter_db?sslmode=disable \
//	  go test -tags=integration ./test/integration/...
package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/smartmeter/backend/internal/auth"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/config"
	"github.com/smartmeter/backend/internal/platform/database"
	"github.com/smartmeter/backend/internal/subscription"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRegisterAndLogin_RealDB(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}

	db, err := database.NewPostgres(dsn)
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, database.RunMigrations(db, "../../migrations"))

	cfg := &config.Config{
		JWTSecret:       "integration-test-secret-value",
		TOTPIssuer:      "SmartMeterIT",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	}
	subs := subscription.NewService(db, testutil.Logger())
	svc := auth.NewService(db, cfg, testutil.Logger(), subs)

	email := "it-" + uuid.NewString() + "@example.com"
	user, err := svc.Register(context.Background(), email, "Sifre123", "Entegre Test", "")
	require.NoError(t, err)
	require.Equal(t, models.RoleUser, user.Role)

	// A free subscription must have been provisioned atomically.
	require.Equal(t, models.PlanFree, subs.ActivePlan(context.Background(), user.ID))

	res, err := svc.Login(context.Background(), email, "Sifre123")
	require.NoError(t, err)
	require.False(t, res.TOTPRequired)
}
