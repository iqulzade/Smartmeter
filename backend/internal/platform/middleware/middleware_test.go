package middleware

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secret = "test-secret-key-for-jwt-signing"

func TestJWTAuth_MissingHeader(t *testing.T) {
	app := fiber.New()
	app.Use(JWTAuth(secret))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestJWTAuth_BadScheme(t *testing.T) {
	app := fiber.New()
	app.Use(JWTAuth(secret))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Token x")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestJWTAuth_WrongSecret(t *testing.T) {
	app := fiber.New()
	app.Use(JWTAuth(secret))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	bad := testutil.SignToken(t, "other-secret", jwt.MapClaims{"sub": "u1", "exp": time.Now().Add(time.Hour).Unix()})
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer "+bad)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestJWTAuth_Expired(t *testing.T) {
	app := fiber.New()
	app.Use(JWTAuth(secret))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	tok := testutil.SignToken(t, secret, jwt.MapClaims{"sub": "u1", "exp": time.Now().Add(-time.Hour).Unix()})
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestJWTAuth_ValidPopulatesAllAxes(t *testing.T) {
	app := fiber.New()
	app.Use(JWTAuth(secret))
	app.Get("/", func(c *fiber.Ctx) error {
		claims, _ := ClaimsFrom(c)
		return c.JSON(claims)
	})

	tok := testutil.SignToken(t, secret, jwt.MapClaims{
		"sub":          "u1",
		"role":         "admin",
		"account_type": "business",
		"plan":         "premium",
		"site_id":      "s1",
		"exp":          time.Now().Add(time.Hour).Unix(),
	})
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func withClaims(claims JWTClaims) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Locals(claimsKey, claims)
		return c.Next()
	}
}

func TestRequireRole(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		allowed    []models.Role
		wantStatus int
	}{
		{"admin ok", "admin", []models.Role{models.RoleAdmin}, fiber.StatusOK},
		{"user forbidden on admin", "user", []models.Role{models.RoleAdmin}, fiber.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/", withClaims(JWTClaims{Role: tt.role}), RequireRole(tt.allowed...), func(c *fiber.Ctx) error {
				return c.SendStatus(fiber.StatusOK)
			})
			resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}

func TestRequireRole_NoClaims(t *testing.T) {
	app := fiber.New()
	app.Get("/", RequireRole(models.RoleAdmin), func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
}

func TestRequireFeature(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		plan       string
		feature    models.Feature
		wantStatus int
	}{
		{"premium has lstm", "user", "premium", models.FeatureLSTMForecast, fiber.StatusOK},
		{"free lacks lstm", "user", "free", models.FeatureLSTMForecast, fiber.StatusForbidden},
		{"admin bypasses", "admin", "free", models.FeatureLSTMForecast, fiber.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/", withClaims(JWTClaims{Role: tt.role, Plan: tt.plan}), RequireFeature(tt.feature), func(c *fiber.Ctx) error {
				return c.SendStatus(fiber.StatusOK)
			})
			resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}

func TestRequireSameSite(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		userSite   string
		paramSite  string
		wantStatus int
	}{
		{"same site ok", "user", "s1", "s1", fiber.StatusOK},
		{"different site forbidden", "user", "s1", "s2", fiber.StatusForbidden},
		{"admin bypasses", "admin", "", "s2", fiber.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/sites/:siteId", withClaims(JWTClaims{Role: tt.role, SiteID: tt.userSite}), RequireSameSite(), func(c *fiber.Ctx) error {
				return c.SendStatus(fiber.StatusOK)
			})
			resp, err := app.Test(httptest.NewRequest("GET", "/sites/"+tt.paramSite, nil))
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}

func TestRateLimit(t *testing.T) {
	app := fiber.New()
	app.Use(RateLimit(2, time.Minute))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	for i := 0; i < 2; i++ {
		resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	}
	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusTooManyRequests, resp.StatusCode)
}

func TestRequestIDAndLogger(t *testing.T) {
	app := fiber.New()
	app.Use(RequestID())
	app.Use(RequestLogger(testutil.Logger()))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	app.Get("/bad", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusBadRequest) })
	app.Get("/err", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusInternalServerError) })

	resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Header.Get("X-Request-ID"))

	for _, p := range []string{"/bad", "/err"} {
		r, err := app.Test(httptest.NewRequest("GET", p, nil))
		require.NoError(t, err)
		assert.NotNil(t, r)
	}
}

func TestRequestID_PreservesIncoming(t *testing.T) {
	app := fiber.New()
	app.Use(RequestID())
	app.Get("/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-ID", "fixed")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, "fixed", resp.Header.Get("X-Request-ID"))
}
