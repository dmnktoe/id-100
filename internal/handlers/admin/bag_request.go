package admin

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"id-100/internal/logger"
	"id-100/internal/repository"
)

// AdminBagRequestCompleteHandler marks a bag request as handled
func AdminBagRequestCompleteHandler(c *echo.Context) error {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid id"})
	}

	rowsAffected, err := repository.MarkBagRequestHandled(c.Request().Context(), id)
	if err != nil {
		logger.Error(c.Request().Context(), "mark bag request handled", err, slog.Int("bag_request_id", id))
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "server error"})
	}

	if rowsAffected == 0 {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "not found"})
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
