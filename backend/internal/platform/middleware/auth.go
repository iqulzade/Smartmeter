// Package middleware holds cross-cutting HTTP middleware: request identity,
// logging, rate limiting, authentication (JWT) and authorization (RBAC,
// feature gating).
package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/smartmeter/backend/internal/platform/web"
)

// claimsKey is the Locals key under which parsed claims are stored.
const claimsKey = "claims"

// JWTClaims is the authenticated identity extracted from the access token.
// It carries all three axes so authorization checks need no database lookup.
type JWTClaims struct {
	UserID      string
	Role        string
	AccountType string
	Plan        string
	SiteID      string
}

// JWTAuth validates the Bearer access token and stores the resulting claims in
// the request context. Requests without a valid token are rejected with 401.
func JWTAuth(secret string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := strings.TrimSpace(c.Get("Authorization"))
		if auth == "" {
			return web.Error(c, fiber.StatusUnauthorized, "unauthorized", "Eksik Authorization header")
		}
		// Accept "Bearer <token>" (case-insensitive) or a bare token, so the
		// Swagger UI works whether or not the "Bearer " prefix is typed.
		tokenStr := auth
		if len(auth) >= 7 && strings.EqualFold(auth[:7], "Bearer ") {
			tokenStr = strings.TrimSpace(auth[7:])
		}

		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(secret), nil
		})
		if err != nil || !token.Valid {
			return web.Error(c, fiber.StatusUnauthorized, "unauthorized", "Geçersiz veya süresi dolmuş token")
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			return web.Unauthorized(c)
		}

		c.Locals(claimsKey, JWTClaims{
			UserID:      stringClaim(claims, "sub"),
			Role:        stringClaim(claims, "role"),
			AccountType: stringClaim(claims, "account_type"),
			Plan:        stringClaim(claims, "plan"),
			SiteID:      stringClaim(claims, "site_id"),
		})
		return c.Next()
	}
}

// ClaimsFrom returns the authenticated claims from the request context.
func ClaimsFrom(c *fiber.Ctx) (JWTClaims, bool) {
	claims, ok := c.Locals(claimsKey).(JWTClaims)
	return claims, ok
}

func stringClaim(claims jwt.MapClaims, key string) string {
	if v, ok := claims[key].(string); ok {
		return v
	}
	return ""
}
