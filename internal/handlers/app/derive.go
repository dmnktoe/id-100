package app

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"id-100/internal/logger"
	"id-100/internal/models"
	"id-100/internal/repository"
	"id-100/internal/seo"
	"id-100/internal/templates"
	"id-100/internal/utils"
)

func DerivenHandler(c *echo.Context) error {
	stats := utils.GetFooterStats()

	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	cityFilter := c.QueryParam("city")
	limit := 20

	cities, err := repository.GetDistinctCities(c.Request().Context())
	if err != nil {
		logger.Warn(c.Request().Context(), "list cities for filter", err)
		cities = []string{}
	}

	totalCount, err := repository.GetDerivenCount(c.Request().Context(), cityFilter)
	if err != nil {
		logger.Warn(c.Request().Context(), "count deriven", err)
		totalCount = 100 // fallback
	}
	totalPages := (totalCount + limit - 1) / limit
	if page > totalPages {
		page = max(totalPages, 1)
	}
	offset := (page - 1) * limit

	deriven, err := repository.GetDerivenList(c.Request().Context(), cityFilter, limit, offset)
	if err != nil {
		logger.Error(c.Request().Context(), "list deriven", err)
		return c.String(http.StatusInternalServerError, "Datenbankfehler")
	}

	for i := range deriven {
		deriven[i].ImageUrl = utils.EnsureFullImageURL(deriven[i].ImageUrl)
		if deriven[i].Points <= 1 {
			deriven[i].PointsTier = 1
		} else if deriven[i].Points == 2 {
			deriven[i].PointsTier = 2
		} else {
			deriven[i].PointsTier = 3
		}
	}

	var pages []models.PageNumber

	pages = append(pages, models.PageNumber{Number: 1, IsCurrent: page == 1})

	if page > 3 {
		pages = append(pages, models.PageNumber{IsDots: true})
	}

	if page > 2 {
		pages = append(pages, models.PageNumber{Number: page - 1, IsCurrent: false})
	}

	if page > 1 && page < totalPages {
		pages = append(pages, models.PageNumber{Number: page, IsCurrent: true})
	}

	if page < totalPages-1 {
		pages = append(pages, models.PageNumber{Number: page + 1, IsCurrent: false})
	}

	if page < totalPages-2 {
		pages = append(pages, models.PageNumber{IsDots: true})
	}

	if totalPages > 1 {
		pages = append(pages, models.PageNumber{Number: totalPages, IsCurrent: page == totalPages})
	}

	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)
	builder := seo.NewBuilder(baseURL)
	seoMeta := builder.ForIndex(page)

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":           seoMeta.Title,
		"SEO":             seoMeta,
		"Deriven":         deriven,
		"CurrentPage":     page,
		"TotalPages":      totalPages,
		"Pages":           pages,
		"HasNext":         page < totalPages,
		"HasPrev":         page > 1,
		"NextPage":        page + 1,
		"PrevPage":        page - 1,
		"Cities":          cities,
		"SelectedCity":    cityFilter,
		"ContentTemplate": "ids.content",
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
		"FooterStats":     stats,
		"PreloadFrame":    true,
	}))
}

func DeriveHandler(c *echo.Context) error {
	stats := utils.GetFooterStats()
	num := c.Param("number")
	pageParam := c.QueryParam("page")
	cityFilter := c.QueryParam("city")

	if _, err := strconv.Atoi(num); err != nil {
		return c.Redirect(http.StatusSeeOther, "/")
	}
	d, err := repository.GetDeriveByNumber(c.Request().Context(), num)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.Redirect(http.StatusSeeOther, "/")
	}
	if err != nil {
		logger.Error(c.Request().Context(), "load derive", err, slog.String("number", num))
		return c.String(http.StatusInternalServerError, "Datenbankfehler")
	}

	d.ImageUrl = utils.EnsureFullImageURL(d.ImageUrl)
	if d.Points <= 1 {
		d.PointsTier = 1
	} else if d.Points == 2 {
		d.PointsTier = 2
	} else {
		d.PointsTier = 3
	}

	contribs, err := repository.GetDeriveContributions(c.Request().Context(), d.ID, cityFilter)
	if err != nil {
		logger.Error(c.Request().Context(), "list contributions of derive", err, slog.Int("derive_id", d.ID))
		return c.String(http.StatusInternalServerError, "Fehler beim Laden der Beiträge")
	}

	for i := range contribs {
		contribs[i].ImageUrl = utils.EnsureFullImageURL(contribs[i].ImageUrl)
	}

	if c.QueryParam("partial") == "1" {
		// The fragment is the drawer's content, not a page of its own
		c.Response().Header().Set("X-Robots-Tag", "noindex")
		return c.Render(http.StatusOK, "id_detail.content", map[string]interface{}{
			"Derive":        d,
			"Contributions": contribs,
			"PageParam":     pageParam,
			"CityFilter":    cityFilter,
			"IsPartial":     true,
		})
	}

	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)

	builder := seo.NewBuilder(baseURL)
	seoMeta := builder.ForID(d.Number, d.Description, d.ImageUrl)

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":           seoMeta.Title,
		"SEO":             seoMeta,
		"Derive":          d,
		"Contributions":   contribs,
		"PageParam":       pageParam,
		"CityFilter":      cityFilter,
		"IsPartial":       false,
		"ContentTemplate": "id_detail.content",
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
		"FooterStats":     stats,
		"PreloadFrame":    true,
	}))
}
