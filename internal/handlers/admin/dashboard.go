package admin

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"id-100/internal/logger"
	"id-100/internal/models"
	"id-100/internal/repository"
	"id-100/internal/templates"
	"id-100/internal/utils"
)

func AdminDashboardHandler(c *echo.Context) error {
	tokens, err := repository.GetAllTokens(c.Request().Context())
	if err != nil {
		logger.Error(c.Request().Context(), "list tokens for dashboard", err)
		return c.String(http.StatusInternalServerError, "Database error")
	}

	recentContribs, err := repository.GetRecentContributions(c.Request().Context(), 20)
	if err != nil {
		logger.Warn(c.Request().Context(), "fetch recent contributions", err)
		recentContribs = []models.RecentContrib{}
	}

	for i := range recentContribs {
		recentContribs[i].ImageUrl = utils.EnsureFullImageURL(recentContribs[i].ImageUrl)
	}

	status := c.QueryParam("bag_status")
	tab := c.QueryParam("tab")
	if tab != "tokens" && tab != "requests" && tab != "contribs" {
		tab = "tokens"
	}

	openCount, handledCount, err := repository.GetBagRequestCounts(c.Request().Context())
	if err != nil {
		logger.Warn(c.Request().Context(), "fetch bag request counts", err)
		openCount, handledCount = 0, 0
	}

	bagRequests, err := repository.GetBagRequests(c.Request().Context(), status, 50)
	if err != nil {
		logger.Warn(c.Request().Context(), "fetch bag requests", err)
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
