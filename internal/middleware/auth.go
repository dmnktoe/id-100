package middleware

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"os"

	"github.com/gorilla/sessions"
	"github.com/labstack/echo/v5"

	"id-100/internal/logger"
)

// Store is the session store
var Store *sessions.CookieStore

// InitSessionStore initializes the session store with the provided secret
func InitSessionStore(secret string, isProduction bool) {
	Store = sessions.NewCookieStore([]byte(secret))
	Store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   86400 * 30, // 30 days
		HttpOnly: true,
		Secure:   isProduction, // Enable in production with HTTPS
		SameSite: http.SameSiteLaxMode,
	}
}

// BasicAuth provides basic authentication middleware for admin routes
func BasicAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		adminUser := os.Getenv("ADMIN_USERNAME")
		adminPass := os.Getenv("ADMIN_PASSWORD")

		if adminUser == "" || adminPass == "" {
			logger.Error(c.Request().Context(), "ADMIN_USERNAME or ADMIN_PASSWORD not set", nil)
			return c.String(500, "Server misconfiguration")
		}

		username, password, ok := c.Request().BasicAuth()
		if !ok {
			c.Response().Header().Set("WWW-Authenticate", `Basic realm="Admin Area"`)
			return c.String(401, "Unauthorized")
		}

		// Both comparisons always run, so the response time does not tell which one failed
		userMatch := constantTimeEqual(username, adminUser)
		passMatch := constantTimeEqual(password, adminPass)

		if !userMatch || !passMatch {
			c.Response().Header().Set("WWW-Authenticate", `Basic realm="Admin Area"`)
			return c.String(401, "Unauthorized")
		}
		return next(c)
	}
}

// constantTimeEqual compares two secrets without leaking their content or length through timing.
// subtle.ConstantTimeCompare returns early for inputs of different length, hence the hashing.
func constantTimeEqual(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

// SameOriginOnly rejects state-changing requests that a browser sends from another site.
// Browsers attach cached Basic Auth credentials to cross-site requests as well, so without this
// check any website an admin visits could submit a form to the admin endpoints (CSRF).
// Requests without browser metadata (curl, scripts) are not affected.
func SameOriginOnly(next echo.HandlerFunc) echo.HandlerFunc {
	protection := http.NewCrossOriginProtection()
	return func(c *echo.Context) error {
		if err := protection.Check(c.Request()); err != nil {
			return c.String(http.StatusForbidden, "Cross-origin request rejected")
		}
		return next(c)
	}
}
