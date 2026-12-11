package middleware

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/sessions"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"id-100/internal/database"
	"id-100/internal/sentryhelper"
)

const (
	// UploadCooldownDuration is the minimum time between uploads for the same token
	UploadCooldownDuration = 5 * time.Second

	// maxTokenFormSize bounds the form-encoded body that is parsed while looking for a token
	maxTokenFormSize = int64(2 * 1024 * 1024)
)

// Context keys set by the token middleware for the handlers behind it
const (
	ContextKeyTokenID           = "token_id"
	ContextKeyBagName           = "bag_name"
	ContextKeySessionNumber     = "session_number"
	ContextKeyCurrentPlayer     = "current_player"
	ContextKeyCurrentPlayerCity = "current_player_city"
	ContextKeyMaxUploads        = "max_uploads"
	ContextKeyTotalUploads      = "total_uploads"
)

// uploadToken is the state of a bag ("Werkzeug") as stored in upload_tokens
type uploadToken struct {
	id                int
	isActive          bool
	maxUploads        int
	totalUploads      int
	totalSessions     int
	currentPlayer     string
	currentPlayerCity string
	bagName           string
}

// TokenWithSession authenticates a bag by its upload token and requires a registered player.
// Without a player the name form is rendered instead of the handler.
var TokenWithSession = tokenAuth(true)

// TokenForNameEntry authenticates a bag by its upload token but lets the request through
// before a player is registered. It guards the endpoint that registers the player.
var TokenForNameEntry = tokenAuth(false)

// tokenAuth resolves the upload token of a request and validates it against the database on
// every request; the database is the only source of truth for the bag state.
//
// The token is taken from the QR code URL (?token=...) or, afterwards, from the session cookie.
// A cookie is bound to the bag session it was issued in: once that session has ended (the
// player ended it or an admin reset the bag) the cookie is rejected, so a previous player has
// to hold the bag and scan the QR code again to get back in.
func tokenAuth(requirePlayer bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()

			// An undecodable cookie (rotated secret, tampering) still yields a fresh session
			session, err := Store.Get(req, SessionName)
			if err != nil {
				log.Printf("Session error: %v", err)
			}

			token := presentedToken(c)
			fromCookie := false
			if token == "" {
				token, _ = session.Values[SessionKeyToken].(string)
				fromCookie = token != ""
			}
			if token == "" {
				return renderAccessDenied(c)
			}

			tok, err := lookupToken(req.Context(), token)
			if errors.Is(err, pgx.ErrNoRows) {
				if fromCookie {
					dropSession(c, session)
				}
				return renderTokenPage(c, http.StatusForbidden, "Ungültiger Token", "invalid_token.content", nil)
			}
			if err != nil {
				log.Printf("Token validation error: %v", err)
				sentryhelper.CaptureException(c, err)
				return c.String(http.StatusInternalServerError, "Datenbankfehler")
			}

			if fromCookie {
				if n, ok := GetSessionNumber(session.Values[SessionKeySessionNum]); !ok || n != tok.totalSessions {
					dropSession(c, session)
					return renderAccessDenied(c)
				}
			} else {
				saved := saveSession(c, session, token, tok.totalSessions)

				// Take the token out of the address bar so it does not end up in the browser
				// history, in analytics or in error reports. Only when the cookie was written:
				// without it the redirect target would be denied.
				if saved && req.Method == http.MethodGet {
					return c.Redirect(http.StatusSeeOther, urlWithoutToken(req.URL))
				}
			}

			c.Set(ContextKeyTokenID, tok.id)
			c.Set(ContextKeyBagName, tok.bagName)
			c.Set(ContextKeySessionNumber, tok.totalSessions)
			c.Set(ContextKeyCurrentPlayer, tok.currentPlayer)
			c.Set(ContextKeyCurrentPlayerCity, tok.currentPlayerCity)
			c.Set(ContextKeyMaxUploads, tok.maxUploads)
			c.Set(ContextKeyTotalUploads, tok.totalUploads)

			// A deactivated bag must not be usable at all, including registering a player
			if !tok.isActive {
				return renderTokenPage(c, http.StatusForbidden, "Token deaktiviert", "token_deactivated.content", nil)
			}

			if requirePlayer && tok.currentPlayer == "" {
				return RenderNameForm(c, http.StatusOK, "")
			}

			return next(c)
		}
	}
}

// UploadQuota rejects an upload once the bag's upload limit is reached or while the cooldown
// since the last upload is still running. It only guards the upload itself: at the limit a
// player still has to be able to see and delete uploads and to end the session.
// Must run after the token middleware.
func UploadQuota(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		tokenID, ok := c.Get(ContextKeyTokenID).(int)
		if !ok {
			return renderAccessDenied(c)
		}
		maxUploads, _ := c.Get(ContextKeyMaxUploads).(int)
		totalUploads, _ := c.Get(ContextKeyTotalUploads).(int)
		sessionNumber, _ := c.Get(ContextKeySessionNumber).(int)

		if totalUploads >= maxUploads {
			return RenderLimitReached(c, totalUploads, maxUploads)
		}

		var lastUpload *time.Time
		err := database.DB.QueryRow(c.Request().Context(),
			"SELECT MAX(uploaded_at) FROM upload_logs WHERE token_id = $1 AND session_number = $2",
			tokenID, sessionNumber).Scan(&lastUpload)
		if err != nil {
			log.Printf("Cooldown check failed for token_id=%d: %v", tokenID, err)
			sentryhelper.CaptureException(c, err)
			return c.String(http.StatusInternalServerError, "Datenbankfehler")
		}
		if lastUpload != nil {
			if remaining := UploadCooldownDuration - time.Since(*lastUpload); remaining > 0 {
				return c.JSON(http.StatusTooManyRequests, map[string]interface{}{
					"error":             fmt.Sprintf("Bitte warte noch %d Sekunden bis zum nächsten Upload.", int(remaining.Seconds())+1),
					"remaining_seconds": int(remaining.Seconds()),
				})
			}
		}

		return next(c)
	}
}

// RenderNameForm renders the form in which a player registers for the bag
func RenderNameForm(c *echo.Context, status int, formError string) error {
	bagName, _ := c.Get(ContextKeyBagName).(string)
	data := map[string]interface{}{"BagName": bagName}
	if formError != "" {
		data["FormError"] = formError
	}
	return renderTokenPage(c, status, "Willkommen", "enter_name.content", data)
}

// RenderLimitReached renders the page shown when the bag's upload limit is used up
func RenderLimitReached(c *echo.Context, totalUploads, maxUploads int) error {
	return renderTokenPage(c, http.StatusForbidden, "Upload-Limit erreicht", "limit_reached.content", map[string]interface{}{
		"TotalUploads": totalUploads,
		"MaxUploads":   maxUploads,
	})
}

// EndSession removes the token from the session cookie of the current request
func EndSession(c *echo.Context) {
	session, err := Store.Get(c.Request(), SessionName)
	if err != nil {
		log.Printf("Session error: %v", err)
	}
	dropSession(c, session)
}

func renderAccessDenied(c *echo.Context) error {
	return renderTokenPage(c, http.StatusForbidden, "Zugang verweigert", "access_denied.content", nil)
}

func renderTokenPage(c *echo.Context, status int, title, contentTemplate string, data map[string]interface{}) error {
	page := map[string]interface{}{
		"Title":           title,
		"ContentTemplate": contentTemplate,
		"CurrentPath":     c.Request().URL.Path,
		"CurrentYear":     time.Now().Year(),
	}
	for k, v := range data {
		page[k] = v
	}
	return c.Render(status, "layout", mergeTemplateData(page))
}

// presentedToken returns the token a request carries explicitly: in the query string (QR code)
// or in a form-encoded body. Multipart bodies are not parsed here, uploads can be large.
func presentedToken(c *echo.Context) string {
	if token := c.QueryParam("token"); token != "" {
		return token
	}
	req := c.Request()
	if req.Method != http.MethodPost {
		return ""
	}
	if !strings.Contains(req.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		return ""
	}
	req.Body = http.MaxBytesReader(c.Response(), req.Body, maxTokenFormSize)
	return c.FormValue("token")
}

func lookupToken(ctx context.Context, token string) (uploadToken, error) {
	var t uploadToken
	err := database.DB.QueryRow(ctx,
		`SELECT id, COALESCE(is_active, FALSE), COALESCE(max_uploads, 0), COALESCE(total_uploads, 0),
		        COALESCE(total_sessions, 0), COALESCE(current_player, ''), COALESCE(current_player_city, ''),
		        COALESCE(bag_name, '')
		 FROM upload_tokens WHERE token = $1`,
		token).Scan(&t.id, &t.isActive, &t.maxUploads, &t.totalUploads, &t.totalSessions,
		&t.currentPlayer, &t.currentPlayerCity, &t.bagName)
	return t, err
}

// saveSession stores the token and the bag session it belongs to in the cookie.
// It reports whether the cookie was written.
func saveSession(c *echo.Context, session *sessions.Session, token string, sessionNumber int) bool {
	// Start from an empty value set so nothing from another bag or an older release survives
	session.Values = map[interface{}]interface{}{
		SessionKeyToken:      token,
		SessionKeySessionNum: sessionNumber,
	}
	if err := session.Save(c.Request(), c.Response()); err != nil {
		log.Printf("Failed to save session: %v", err)
		sentryhelper.CaptureException(c, err)
		return false
	}
	return true
}

// dropSession expires the session cookie
func dropSession(c *echo.Context, session *sessions.Session) {
	session.Values = map[interface{}]interface{}{}
	opts := *Store.Options
	opts.MaxAge = -1
	session.Options = &opts
	if err := session.Save(c.Request(), c.Response()); err != nil {
		log.Printf("Failed to clear session: %v", err)
	}
}

// urlWithoutToken returns the request URL as a same-site relative URL without the token parameter
func urlWithoutToken(u *url.URL) string {
	q := u.Query()
	q.Del("token")
	target := url.URL{Path: "/" + strings.TrimLeft(u.Path, "/"), RawQuery: q.Encode()}
	return target.String()
}
