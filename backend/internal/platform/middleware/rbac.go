package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/web"
)

// RequireRole guards platform-level RBAC. In the three-axis model this is
// almost always RequireRole(RoleAdmin) for operator-only endpoints.
func RequireRole(roles ...models.Role) fiber.Handler {
	allowed := make(map[models.Role]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}

	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFrom(c)
		if !ok {
			return web.Unauthorized(c)
		}
		if !allowed[models.Role(claims.Role)] {
			return web.Error(c, fiber.StatusForbidden, "forbidden", "Bu işlem için yetkiniz yok")
		}
		return c.Next()
	}
}

// RequireFeature gates premium features. The user's plan comes from the token
// and entitlements are resolved from the in-memory catalogue (no DB hit).
// Admins bypass feature gating.
func RequireFeature(feature models.Feature) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFrom(c)
		if !ok {
			return web.Unauthorized(c)
		}
		if models.Role(claims.Role) == models.RoleAdmin {
			return c.Next()
		}
		if !models.PlanHasFeature(models.Plan(claims.Plan), feature) {
			return web.Error(c, fiber.StatusForbidden, "upgrade_required",
				"Bu özellik mevcut aboneliğinize dahil değil")
		}
		return c.Next()
	}
}

// RequireSameSite enforces data-scope isolation for site-scoped routes: a user
// may only touch their own site's data. Admins bypass the check.
func RequireSameSite() fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := ClaimsFrom(c)
		if !ok {
			return web.Unauthorized(c)
		}

		requestedSiteID := c.Params("siteId")
		if requestedSiteID == "" {
			return c.Next()
		}
		if models.Role(claims.Role) == models.RoleAdmin {
			return c.Next()
		}
		if claims.SiteID != requestedSiteID {
			return web.Error(c, fiber.StatusForbidden, "forbidden",
				"Başka bir sitenin verilerine erişemezsiniz")
		}
		return c.Next()
	}
}
