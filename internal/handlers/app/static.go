package app

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"id-100/internal/seo"
	"id-100/internal/templates"
	"id-100/internal/utils"
)

func RulesHandler(c *echo.Context) error {
	stats := utils.GetFooterStats()

	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)
	builder := seo.NewBuilder(baseURL)
	seoMeta := builder.ForPage("leitfaden")

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":           seoMeta.Title,
		"SEO":             seoMeta,
		"ContentTemplate": "leitfaden.content",
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
		"FooterStats":     stats,
	}))
}

func ImpressumHandler(c *echo.Context) error {
	stats := utils.GetFooterStats()

	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)
	builder := seo.NewBuilder(baseURL)
	seoMeta := builder.ForPage("impressum")

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":           seoMeta.Title,
		"SEO":             seoMeta,
		"ContentTemplate": "impressum.content",
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
		"FooterStats":     stats,
	}))
}

func DatenschutzHandler(c *echo.Context) error {
	stats := utils.GetFooterStats()

	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)
	builder := seo.NewBuilder(baseURL)
	seoMeta := builder.ForPage("datenschutz")

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":           seoMeta.Title,
		"SEO":             seoMeta,
		"ContentTemplate": "datenschutz.content",
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
		"FooterStats":     stats,
	}))
}
