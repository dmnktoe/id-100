package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"id-100/internal/logger"
	"id-100/internal/repository"
	"id-100/internal/utils"
)

// AdminDeleteContributionHandler deletes a contribution from the admin panel
func AdminDeleteContributionHandler(c *echo.Context) error {
	contributionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid contribution ID"})
	}

	ctx := c.Request().Context()

	imageURL, err := repository.DeleteContribution(ctx, contributionID, nil)
	if errors.Is(err, repository.ErrContributionNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "Contribution not found"})
	}
	if err != nil {
		logger.Error(ctx, "delete contribution", err, slog.Int("contribution_id", contributionID))
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to delete contribution"})
	}

	// Delete from S3 storage if the image exists
	if imageURL != "" {
		s3Err := utils.DeleteFromS3(ctx, imageURL)
		if s3Err != nil {
			logger.Warn(ctx, "delete image of removed contribution", s3Err, slog.String("image", imageURL))
		}
	}

	return c.JSON(http.StatusOK, map[string]string{
		"status":  "success",
		"message": "Contribution deleted successfully",
	})
}
