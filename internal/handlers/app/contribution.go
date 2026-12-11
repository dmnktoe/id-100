package app

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"

	"id-100/internal/middleware"
	"id-100/internal/repository"
	"id-100/internal/sentryhelper"
	"id-100/internal/utils"
)

// UserDeleteContributionHandler allows users to delete their own contributions from the current session
func UserDeleteContributionHandler(c *echo.Context) error {
	contributionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid contribution ID"})
	}

	// Get token info from middleware context
	tokenID, ok := c.Get(middleware.ContextKeyTokenID).(int)
	if !ok {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "Token not found"})
	}
	sessionNumber, _ := c.Get(middleware.ContextKeySessionNumber).(int)

	ctx := c.Request().Context()

	// Only a contribution of the current user's session is deleted
	imageURL, err := repository.DeleteContribution(ctx, contributionID,
		&repository.UploadSession{TokenID: tokenID, SessionNumber: sessionNumber})
	switch {
	case errors.Is(err, repository.ErrContributionNotFound):
		return c.JSON(http.StatusNotFound, map[string]string{"error": "Contribution not found"})
	case errors.Is(err, repository.ErrContributionNotOwned):
		return c.JSON(http.StatusForbidden, map[string]string{"error": "You can only delete your own uploads from this session"})
	case err != nil:
		log.Printf("Failed to delete contribution %d: %v", contributionID, err)
		sentryhelper.CaptureException(c, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to delete contribution"})
	}

	// Delete from S3 storage
	if imageURL != "" {
		s3Err := utils.DeleteFromS3(ctx, imageURL)
		if s3Err != nil {
			log.Printf("Failed to delete from S3 (continuing anyway): %v", s3Err)
			sentryhelper.CaptureError(c, s3Err, sentry.LevelWarning)
		}
	}

	return c.JSON(http.StatusOK, map[string]string{
		"status":  "success",
		"message": "Upload deleted successfully",
	})
}
