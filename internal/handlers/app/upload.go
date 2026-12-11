package app

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chai2010/webp"
	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"

	"id-100/internal/imgutil"
	"id-100/internal/middleware"
	"id-100/internal/repository"
	"id-100/internal/sentryhelper"
	"id-100/internal/seo"
	"id-100/internal/templates"
	"id-100/internal/utils"
)

const (
	minPlayerNameLength = 2
	maxPlayerNameLength = 100
	maxPlayerCityLength = 100
	maxCommentLength    = 100
)

// UploadGetHandler displays the upload form
func UploadGetHandler(c *echo.Context) error {
	ctx := c.Request().Context()
	stats := utils.GetFooterStats()

	// Get deriven list
	list, err := repository.GetDerivenForUpload(ctx)
	if err != nil {
		return c.String(http.StatusInternalServerError, "Datenbankfehler")
	}

	// Fetch session uploads for this token/session
	tokenID, _ := c.Get(middleware.ContextKeyTokenID).(int)
	sessionNumber, _ := c.Get(middleware.ContextKeySessionNumber).(int)
	sessionContribs, err := repository.GetSessionUploads(ctx, tokenID, sessionNumber)
	if err != nil {
		log.Printf("Failed to fetch session uploads: %v", err)
		sentryhelper.CaptureError(c, err, sentry.LevelWarning)
		sessionContribs = []map[string]interface{}{}
	}

	// Normalize image URLs
	for _, sc := range sessionContribs {
		if imgUrl, ok := sc["image_url"].(string); ok {
			sc["image_url"] = utils.EnsureFullImageURL(imgUrl)
		}
	}

	currentPlayer, _ := c.Get(middleware.ContextKeyCurrentPlayer).(string)
	maxUploads, _ := c.Get(middleware.ContextKeyMaxUploads).(int)
	totalUploads, _ := c.Get(middleware.ContextKeyTotalUploads).(int)

	// Build a map[string]bool of derive numbers that were uploaded in THIS session/token
	uploadedNumbers := make(map[string]bool)
	totalPoints := 0
	for _, sc := range sessionContribs {
		if num, ok := sc["number"].(int); ok {
			uploadedNumbers[strconv.Itoa(num)] = true
			// Find the points for this derive number
			for _, d := range list {
				if d.Number == num {
					totalPoints += d.Points
					break
				}
			}
		}
	}

	// Generate SEO metadata
	baseURL := seo.GetBaseURLFromRequest(c.Scheme(), c.Request().Host, c.Request().Header.Get("X-Forwarded-Host"))
	builder := seo.NewBuilder(baseURL)
	seoMeta := builder.ForPage("upload")

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":           seoMeta.Title,
		"SEO":             seoMeta,
		"Deriven":         list,
		"ContentTemplate": "upload.content",
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
		"FooterStats":     stats,
		"SessionContribs": sessionContribs,
		"SelectedNumber":  c.QueryParam("number"),
		"CurrentPlayer":   currentPlayer,
		"UploadedNumbers": uploadedNumbers,
		"TotalPoints":     totalPoints,
		"LimitReached":    totalUploads >= maxUploads,
		"MaxUploads":      maxUploads,
	}))
}

// UploadPostHandler handles image upload
func UploadPostHandler(c *echo.Context) error {
	ctx := c.Request().Context()

	// Get token info from middleware context
	tokenID, ok := c.Get(middleware.ContextKeyTokenID).(int)
	if !ok {
		return c.String(http.StatusForbidden, "Token nicht gefunden")
	}

	currentPlayer, _ := c.Get(middleware.ContextKeyCurrentPlayer).(string)
	currentPlayerCity, _ := c.Get(middleware.ContextKeyCurrentPlayerCity).(string)
	sessionNumber, _ := c.Get(middleware.ContextKeySessionNumber).(int)

	deriveNumber, err := strconv.Atoi(c.FormValue("derive_number"))
	if err != nil {
		return c.String(http.StatusBadRequest, "Ungültige Aufgabennummer")
	}

	// Resolve the task before the image is processed and stored
	deriveID, err := repository.GetDeriveIDByNumber(ctx, deriveNumber)
	if err != nil {
		return c.String(http.StatusNotFound, "Aufgabe nicht gefunden")
	}

	file, err := c.FormFile("image")
	if err != nil {
		return c.String(http.StatusBadRequest, "Kein Bild gefunden")
	}

	src, err := file.Open()
	if err != nil {
		return c.String(http.StatusBadRequest, "Datei konnte nicht geöffnet werden")
	}
	defer src.Close()
	// Decode and auto-orient based on EXIF so mobile uploads keep the correct rotation
	img, err := imgutil.DecodeAutoOriented(src)
	if errors.Is(err, imgutil.ErrTooLarge) {
		return c.String(http.StatusRequestEntityTooLarge, "Das Bild ist zu groß")
	}
	if err != nil {
		return c.String(http.StatusBadRequest, "Ungültiges Bildformat oder Korrektur fehlgeschlagen")
	}
	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, &webp.Options{Lossless: false, Quality: 75}); err != nil {
		return c.String(http.StatusInternalServerError, "WebP-Kodierung fehlgeschlagen")
	}

	fileName, err := newImageFileName(deriveNumber)
	if err != nil {
		log.Printf("Failed to generate image file name: %v", err)
		sentryhelper.CaptureException(c, err)
		return c.String(http.StatusInternalServerError, "Upload fehlgeschlagen")
	}

	if err := utils.UploadToS3(ctx, fileName, buf.Bytes(), "image/webp"); err != nil {
		log.Printf("S3 upload error: %v", err)
		sentryhelper.CaptureException(c, err)
		return c.String(http.StatusInternalServerError, "Upload fehlgeschlagen")
	}

	// generate tiny LQIP (data-uri) and store it
	lqip, lqipErr := utils.GenerateLQIP(img, 24)
	if lqipErr != nil {
		log.Printf("LQIP generation failed: %v", lqipErr)
		sentryhelper.CaptureError(c, lqipErr, sentry.LevelWarning)
		lqip = ""
	}

	// Get optional user comment
	userComment := c.FormValue("comment")
	if runes := []rune(userComment); len(runes) > maxCommentLength {
		userComment = string(runes[:maxCommentLength])
	}

	// Store just the filename in DB
	contributionID, err := repository.CreateContribution(ctx, repository.NewContribution{
		Session:      repository.UploadSession{TokenID: tokenID, SessionNumber: sessionNumber},
		DeriveID:     deriveID,
		DeriveNumber: deriveNumber,
		ImageURL:     fileName,
		ImageLqip:    lqip,
		PlayerName:   currentPlayer,
		PlayerCity:   currentPlayerCity,
		Comment:      userComment,
	})
	if err != nil {
		// Nothing references the stored image, remove it again
		if s3Err := utils.DeleteFromS3(ctx, fileName); s3Err != nil {
			log.Printf("Failed to remove unreferenced image %s: %v", fileName, s3Err)
			sentryhelper.CaptureError(c, s3Err, sentry.LevelWarning)
		}

		switch {
		case errors.Is(err, repository.ErrUploadLimitReached):
			maxUploads, _ := c.Get(middleware.ContextKeyMaxUploads).(int)
			return middleware.RenderLimitReached(c, maxUploads, maxUploads)
		case errors.Is(err, repository.ErrAlreadyUploaded):
			return c.String(http.StatusConflict, "Für diese Aufgabe hast du bereits ein Bild hochgeladen")
		case errors.Is(err, repository.ErrSessionEnded):
			return c.String(http.StatusForbidden, "Die Session wurde beendet. Bitte scanne den QR-Code erneut.")
		}
		log.Printf("DB Error inserting contribution: %v", err)
		sentryhelper.CaptureException(c, err)
		return c.String(http.StatusInternalServerError, "DB Error")
	}

	// Emit a structured informational log to Sentry
	// This will be correlated with the current request's trace/context.
	sentryhelper.Logger(c).Info().Emitf("upload success: contribution=%d derive=%d token=%d player=%s", contributionID, deriveNumber, tokenID, currentPlayer)

	return c.Redirect(http.StatusSeeOther, "/upload?uploaded=1")
}

// newImageFileName returns a unique object key for an uploaded image. The random part keeps
// two uploads for the same task within one second from overwriting each other.
func newImageFileName(deriveNumber int) (string, error) {
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	return fmt.Sprintf("derive_%d_%d_%s.webp", deriveNumber, time.Now().Unix(), hex.EncodeToString(suffix)), nil
}

// SetPlayerNameHandler handles the name entry form submission
func SetPlayerNameHandler(c *echo.Context) error {
	// The bag is the one the token middleware authenticated, never one named in the form
	tokenID, ok := c.Get(middleware.ContextKeyTokenID).(int)
	if !ok {
		return c.String(http.StatusForbidden, "Token nicht gefunden")
	}

	playerName := strings.TrimSpace(c.FormValue("player_name"))
	playerCity := strings.TrimSpace(c.FormValue("player_city"))

	if n := utf8.RuneCountInString(playerName); n < minPlayerNameLength || n > maxPlayerNameLength {
		return middleware.RenderNameForm(c, http.StatusBadRequest,
			fmt.Sprintf("Bitte gib einen Namen mit %d bis %d Zeichen ein.", minPlayerNameLength, maxPlayerNameLength))
	}
	if utf8.RuneCountInString(playerCity) > maxPlayerCityLength {
		return middleware.RenderNameForm(c, http.StatusBadRequest,
			fmt.Sprintf("Der Ort darf höchstens %d Zeichen lang sein.", maxPlayerCityLength))
	}

	// Consent checkbox (required)
	if c.FormValue("agree_privacy") == "" {
		return middleware.RenderNameForm(c, http.StatusBadRequest,
			"Bitte bestätige die Datenschutzerklärung und dass du keine erkennbaren Personen ohne Einwilligung hochlädst.")
	}

	if err := repository.SetCurrentPlayer(c.Request().Context(), tokenID, playerName, playerCity); err != nil {
		log.Printf("Error setting player name for token_id=%d: %v", tokenID, err)
		sentryhelper.CaptureException(c, err)
		return middleware.RenderNameForm(c, http.StatusInternalServerError,
			"Dein Name konnte nicht gespeichert werden. Bitte versuche es erneut.")
	}

	// Redirect to upload page
	return c.Redirect(http.StatusSeeOther, "/upload")
}

// EndSessionHandler allows a user to end their session and reset the bag for the next player
func EndSessionHandler(c *echo.Context) error {
	tokenID, ok := c.Get(middleware.ContextKeyTokenID).(int)
	if !ok {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "Invalid token",
		})
	}

	// Reset the token using the same function as admin
	rows, err := repository.ResetToken(c.Request().Context(), strconv.Itoa(tokenID))
	if err != nil {
		log.Printf("Database error in EndSessionHandler: %v", err)
		sentryhelper.CaptureException(c, err)
		return c.JSON(http.StatusInternalServerError, map[string]string{
			"error": "Database error",
		})
	}

	if rows == 0 {
		return c.JSON(http.StatusNotFound, map[string]string{
			"error": "Token not found",
		})
	}

	// The next player gets in by scanning the QR code, this device is done with the bag
	middleware.EndSession(c)

	return c.JSON(http.StatusOK, map[string]string{
		"status":  "success",
		"message": "Session beendet. Das Werkzeug kann jetzt an den nächsten Spieler weitergegeben werden.",
	})
}
