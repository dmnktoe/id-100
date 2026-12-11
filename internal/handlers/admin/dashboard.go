package admin

import (
	"log"
	"net/http"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"

	"id-100/internal/models"
	"id-100/internal/repository"
	"id-100/internal/sentryhelper"
	"id-100/internal/templates"
	"id-100/internal/utils"
)

// AdminDashboardHandler shows the admin dashboard
func AdminDashboardHandler(c *echo.Context) error {
	// Get all tokens
	tokens, err := repository.GetAllTokens(c.Request().Context())
	if err != nil {
		return c.String(http.StatusInternalServerError, "Database error")
	}

	// Get recent contributions
	recentContribs, err := repository.GetRecentContributions(c.Request().Context(), 20)
	if err != nil {
		log.Printf("Failed to fetch recent contributions: %v", err)
		sentryhelper.CaptureError(c, err, sentry.LevelWarning)
		recentContribs = []models.RecentContrib{}
	}

	// Normalize image URLs
	for i := range recentContribs {
		recentContribs[i].ImageUrl = utils.EnsureFullImageURL(recentContribs[i].ImageUrl)
	}

	// Fetch bag requests (with optional status filter)
	status := c.QueryParam("bag_status")
	tab := c.QueryParam("tab")
	if tab != "tokens" && tab != "requests" && tab != "contribs" {
		tab = "tokens"
	}

	// Get counts for filter badges
	openCount, handledCount, err := repository.GetBagRequestCounts(c.Request().Context())
	if err != nil {
		log.Printf("Failed to fetch bag request counts: %v", err)
		sentryhelper.CaptureError(c, err, sentry.LevelWarning)
		openCount, handledCount = 0, 0
	}

	// Get bag requests
	bagRequests, err := repository.GetBagRequests(c.Request().Context(), status, 50)
	if err != nil {
		log.Printf("Failed to fetch bag requests: %v", err)
		sentryhelper.CaptureError(c, err, sentry.LevelWarning)
		bagRequests = []models.BagRequest{}
	}

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":           "Admin Dashboard",
		"ContentTemplate": "admin_dashboard.content",
		"AdditionalCSS":   "admin.styles.css",
		"Tokens":          tokens,
		"RecentContribs":  recentContribs,
		"BagRequests":     bagRequests,
		"BagStatus":       status,
		"OpenCount":       openCount,
		"HandledCount":    handledCount,
		"TotalCount":      openCount + handledCount,
		"Tab":             tab,
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
	}))
}
