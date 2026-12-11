package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"id-100/internal/logger"
	"id-100/internal/repository"
	"id-100/internal/seo"
)

// SitemapHandler generates and serves the sitemap.xml
func SitemapHandler(c *echo.Context) error {
	// Get base URL from request
	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)

	// Get all ID numbers from the database
	deriven, err := repository.GetDerivenList(c.Request().Context(), "", 1000, 0) // Get up to 1000 IDs
	if err != nil {
		logger.Error(c.Request().Context(), "list deriven for sitemap", err)
		return c.String(http.StatusInternalServerError, "Failed to generate sitemap")
	}

	// Extract ID numbers
	idNumbers := make([]int, len(deriven))
	for i, d := range deriven {
		idNumbers[i] = d.Number
	}

	// Generate sitemap
	sitemapXML, err := seo.GenerateSitemap(baseURL, idNumbers)
	if err != nil {
		logger.Error(c.Request().Context(), "generate sitemap", err)
		return c.String(http.StatusInternalServerError, "Failed to generate sitemap")
	}

	return c.Blob(http.StatusOK, "application/xml; charset=utf-8", sitemapXML)
}

// RobotsHandler serves robots.txt: everything public may be crawled, and crawlers learn where
// the sitemap is. The admin area is behind a password anyway.
func RobotsHandler(c *echo.Context) error {
	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)
	return c.String(http.StatusOK, "User-agent: *\nDisallow: /admin\n\nSitemap: "+baseURL+"/sitemap.xml\n")
}
