package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func newTestContext(method, target string) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	return echo.New().NewContext(req, rec), rec
}

func passThrough(c *echo.Context) error {
	return c.String(http.StatusOK, "ok")
}

func TestSessionCookieRoundTrip(t *testing.T) {
	InitSessionStore("test-secret", false)

	c, rec := newTestContext(http.MethodGet, "/upload")
	session, _ := Store.Get(c.Request(), SessionName)
	if !saveSession(c, session, "bag-token", 3) {
		t.Fatal("the session cookie could not be written")
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != SessionName || !cookies[0].HttpOnly {
		t.Fatalf("unexpected cookies: %v", cookies)
	}

	next, nextRec := newTestContext(http.MethodGet, "/upload")
	next.Request().AddCookie(cookies[0])
	restored, err := Store.Get(next.Request(), SessionName)
	if err != nil {
		t.Fatalf("decode cookie: %v", err)
	}
	if got, _ := restored.Values[SessionKeyToken].(string); got != "bag-token" {
		t.Errorf("token %q, want bag-token", got)
	}
	if n, ok := GetSessionNumber(restored.Values[SessionKeySessionNum]); !ok || n != 3 {
		t.Errorf("session number %v (ok=%v), want 3", n, ok)
	}

	dropSession(next, restored)
	cleared := nextRec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge >= 0 {
		t.Errorf("expected an expiring cookie, got %v", cleared)
	}
}

func TestURLWithoutToken(t *testing.T) {
	tests := map[string]string{
		"/upload?token=abc":                    "/upload",
		"/upload?number=5&token=abc":           "/upload?number=5",
		"/upload?token=abc&uploaded=1":         "/upload?uploaded=1",
		"//evil.example/upload?token=abc":      "/evil.example/upload",
		"/upload?token=abc&token=def&number=7": "/upload?number=7",
	}
	for in, want := range tests {
		req := httptest.NewRequest(http.MethodGet, "http://id-100.test/", nil)
		u, err := req.URL.Parse(in)
		if err != nil {
			t.Fatalf("parse %q: %v", in, err)
		}
		if strings.HasPrefix(in, "//") {
			u.Host, u.Path = "", "//evil.example/upload"
		}
		if got := urlWithoutToken(u); got != want {
			t.Errorf("urlWithoutToken(%q) = %q, want %q", in, got, want)
		}
	}
}
