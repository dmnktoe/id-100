package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	qrcode "github.com/skip2/go-qrcode"

	"id-100/internal/logger"
	"id-100/internal/repository"
	"id-100/internal/utils"
)

func AdminDownloadQRHandler(c *echo.Context, baseURL string) error {
	tokenID := c.Param("id")

	if _, err := strconv.Atoi(tokenID); err != nil {
		return c.String(http.StatusNotFound, "Token not found")
	}
	token, bagName, err := repository.GetTokenByID(c.Request().Context(), tokenID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.String(http.StatusNotFound, "Token not found")
	}
	if err != nil {
		logger.Error(c.Request().Context(), "load token for QR code", err, slog.String("token_id", tokenID))
		return c.String(http.StatusInternalServerError, "Database error")
	}

	uploadURL := fmt.Sprintf("%s/upload?token=%s", baseURL, token)

	format := c.QueryParam("format")
	if format == "" {
		format = "png" // default
	}

	switch format {
	case "svg":
		svg, err := utils.GenerateQRCodeSVG(uploadURL, bagName)
		if err != nil {
			return c.String(http.StatusInternalServerError, "QR generation failed")
		}
		c.Response().Header().Set("Content-Type", "image/svg+xml")
		// Use mime.FormatMediaType to safely encode filename
		filename := fmt.Sprintf("qr_%s.svg", utils.SanitizeFilename(bagName))
		c.Response().Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		return c.String(http.StatusOK, svg)

	case "png":
		qr, err := qrcode.New(uploadURL, qrcode.High)
		if err != nil {
			return c.String(http.StatusInternalServerError, "QR generation failed")
		}

		pngBytes, err := qr.PNG(512)
		if err != nil {
			return c.String(http.StatusInternalServerError, "PNG generation failed")
		}

		c.Response().Header().Set("Content-Type", "image/png")
		// Use SanitizeFilename to prevent header injection
		filename := fmt.Sprintf("qr_%s.png", utils.SanitizeFilename(bagName))
		c.Response().Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		return c.Blob(http.StatusOK, "image/png", pngBytes)

	default:
		return c.String(http.StatusBadRequest, "Invalid format. Use 'svg' or 'png'")
	}
}
