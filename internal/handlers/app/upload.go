package app

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chai2010/webp"
	"github.com/labstack/echo/v5"

	"id-100/internal/imgutil"
	"id-100/internal/logger"
	"id-100/internal/middleware"
	"id-100/internal/repository"
	"id-100/internal/seo"
	"id-100/internal/templates"
	"id-100/internal/utils"
)

const (
	minPlayerNameLength = 2
	maxPlayerNameLength = 100
	maxPlayerCityLength = 100
	maxCommentLength    = 100

	// uploadedURL is where a player lands after a successful upload
	uploadedURL = "/upload?uploaded=1"
	// uploadFailedMessage is shown for failures the player cannot do anything about
	uploadFailedMessage = "Der Upload ist fehlgeschlagen. Bitte versuche es erneut."

	// maxImageEdge is the longest side of a stored image; larger uploads are scaled down
	maxImageEdge = 2560
)

// UploadGetHandler displays the upload form
func UploadGetHandler(c *echo.Context) error {
	ctx := c.Request().Context()
	stats := utils.GetFooterStats()

	// Get deriven list
	list, err := repository.GetDerivenForUpload(ctx)
	if err != nil {
		logger.Error(ctx, "list deriven for upload", err)
		return c.String(http.StatusInternalServerError, "Datenbankfehler")
	}

	// Fetch session uploads for this token/session
	tokenID, _ := c.Get(middleware.ContextKeyTokenID).(int)
	sessionNumber, _ := c.Get(middleware.ContextKeySessionNumber).(int)
	sessionContribs, err := repository.GetSessionUploads(ctx, tokenID, sessionNumber)
	if err != nil {
		logger.Warn(c.Request().Context(), "fetch session uploads", err, slog.Int("token_id", tokenID))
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
	baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)
	builder := seo.NewBuilder(baseURL)
	seoMeta := builder.ForPage("upload")

	return c.Render(http.StatusOK, "layout", templates.MergeTemplateData(map[string]interface{}{
		"Title":            seoMeta.Title,
		"SEO":              seoMeta,
		"Deriven":          list,
		"ContentTemplate":  "upload.content",
		"CurrentPath":      c.Request().URL.Path,
		"CurrentYear":      time.Now().Year(),
		"FooterStats":      stats,
		"SessionContribs":  sessionContribs,
		"SelectedNumber":   c.QueryParam("number"),
		"CurrentPlayer":    currentPlayer,
		"UploadedNumbers":  uploadedNumbers,
		"TotalPoints":      totalPoints,
		"LimitReached":     totalUploads >= maxUploads,
		"MaxUploads":       maxUploads,
		"RemainingUploads": maxUploads - totalUploads,
		"JustUploaded":     c.QueryParam("uploaded") != "",
	}))
}

// UploadPostHandler handles image upload
func UploadPostHandler(c *echo.Context) error {
	ctx := c.Request().Context()

	// Get token info from middleware context
	tokenID, ok := c.Get(middleware.ContextKeyTokenID).(int)
	if !ok {
		return uploadFailed(c, http.StatusForbidden, "Token nicht gefunden")
	}

	currentPlayer, _ := c.Get(middleware.ContextKeyCurrentPlayer).(string)
	currentPlayerCity, _ := c.Get(middleware.ContextKeyCurrentPlayerCity).(string)
	sessionNumber, _ := c.Get(middleware.ContextKeySessionNumber).(int)

	deriveNumber, err := strconv.Atoi(c.FormValue("derive_number"))
	if err != nil {
		return uploadFailed(c, http.StatusBadRequest, "Bitte wähle eine Aufgabe aus.")
	}

	// Resolve the task before the image is processed and stored
	deriveID, err := repository.GetDeriveIDByNumber(ctx, deriveNumber)
	if err != nil {
		return uploadFailed(c, http.StatusNotFound, "Diese Aufgabe gibt es nicht.")
	}

	file, err := c.FormFile("image")
	if err != nil {
		return uploadFailed(c, http.StatusBadRequest, "Bitte wähle ein Bild aus.")
	}

	src, err := file.Open()
	if err != nil {
		return uploadFailed(c, http.StatusBadRequest, "Das Bild konnte nicht gelesen werden. Bitte versuche es erneut.")
	}
	defer src.Close()
	// Decode and auto-orient based on EXIF so mobile uploads keep the correct rotation
	img, err := imgutil.DecodeAutoOriented(src)
	if errors.Is(err, imgutil.ErrTooLarge) {
		return uploadFailed(c, http.StatusRequestEntityTooLarge, "Das Bild ist zu groß. Bitte wähle ein kleineres Bild.")
	}
	if err != nil {
		return uploadFailed(c, http.StatusBadRequest, "Dieses Bildformat wird nicht unterstützt. Bitte lade ein JPG oder PNG hoch.")
	}
	img = imgutil.FitWithin(img, maxImageEdge)

	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, &webp.Options{Lossless: false, Quality: 75}); err != nil {
		logger.Error(ctx, "encode image as WebP", err)
		return uploadFailed(c, http.StatusInternalServerError, uploadFailedMessage)
	}

	fileName, err := newImageFileName(deriveNumber)
	if err != nil {
		logger.Error(ctx, "generate image file name", err)
		return uploadFailed(c, http.StatusInternalServerError, uploadFailedMessage)
	}

	if err := utils.UploadToS3(ctx, fileName, buf.Bytes(), "image/webp"); err != nil {
		logger.Error(ctx, "store image", err, slog.String("image", fileName))
		return uploadFailed(c, http.StatusInternalServerError, uploadFailedMessage)
	}

	// generate tiny LQIP (data-uri) and store it
	lqip, lqipErr := utils.GenerateLQIP(img, 24)
	if lqipErr != nil {
		logger.Warn(ctx, "generate image placeholder", lqipErr, slog.String("image", fileName))
		lqip = ""
	}

	// Get optional user comment
	userComment := c.FormValue("comment")
	if runes := []rune(userComment); len(runes) > maxCommentLength {
		userComment = string(runes[:maxCommentLength])
	}

	// Store just the filename in DB
	_, err = repository.CreateContribution(ctx, repository.NewContribution{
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
			logger.Warn(ctx, "remove unreferenced image", s3Err, slog.String("image", fileName))
		}

		switch {
		case errors.Is(err, repository.ErrUploadLimitReached):
			if wantsJSON(c) {
				return uploadFailed(c, http.StatusForbidden, "Du hast das Upload-Limit erreicht.")
			}
			maxUploads, _ := c.Get(middleware.ContextKeyMaxUploads).(int)
			return middleware.RenderLimitReached(c, maxUploads, maxUploads)
		case errors.Is(err, repository.ErrAlreadyUploaded):
			return uploadFailed(c, http.StatusConflict, "Für diese Aufgabe hast du bereits ein Bild hochgeladen.")
		case errors.Is(err, repository.ErrSessionEnded):
			return uploadFailed(c, http.StatusForbidden, "Die Session wurde beendet. Bitte scanne den QR-Code erneut.")
		}
		logger.Error(ctx, "insert contribution", err, slog.Int("token_id", tokenID), slog.Int("derive_number", deriveNumber))
		return uploadFailed(c, http.StatusInternalServerError, uploadFailedMessage)
	}

	if wantsJSON(c) {
		return c.JSON(http.StatusOK, map[string]string{"redirect": uploadedURL})
	}
	return c.Redirect(http.StatusSeeOther, uploadedURL)
}

// wantsJSON reports whether the request comes from the upload page's script, which shows the
// outcome inside the form. A plain form submission gets a redirect or a text message instead.
func wantsJSON(c *echo.Context) bool {
	return strings.Contains(c.Request().Header.Get("Accept"), "application/json")
}

// uploadFailed answers a failed upload in the form the client asked for
func uploadFailed(c *echo.Context, status int, message string) error {
	if wantsJSON(c) {
		return c.JSON(status, map[string]string{"error": message})
	}
	return c.String(status, message)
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
		logger.Error(c.Request().Context(), "set player name", err, slog.Int("token_id", tokenID))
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
		logger.Error(c.Request().Context(), "end session", err, slog.Int("token_id", tokenID))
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
