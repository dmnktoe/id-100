package middleware

import (
	"net/http"
	"testing"
)

func TestInitSessionStore(t *testing.T) {
	tests := []struct {
		name         string
		secret       string
		isProduction bool
	}{
		{
			name:         "development mode",
			secret:       "dev-secret-key",
			isProduction: false,
		},
		{
			name:         "production mode",
			secret:       "prod-secret-key",
			isProduction: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			InitSessionStore(tt.secret, tt.isProduction)

			if Store == nil {
				t.Fatal("Store should not be nil after initialization")
			}

			if Store.Options == nil {
				t.Fatal("Store.Options should not be nil")
			}

			if Store.Options.Path != "/" {
				t.Errorf("Store.Options.Path = %q, want %q", Store.Options.Path, "/")
			}

			if Store.Options.MaxAge != 86400*30 {
				t.Errorf("Store.Options.MaxAge = %d, want %d", Store.Options.MaxAge, 86400*30)
			}

			if !Store.Options.HttpOnly {
				t.Error("Store.Options.HttpOnly should be true")
			}

			if Store.Options.Secure != tt.isProduction {
				t.Errorf("Store.Options.Secure = %v, want %v", Store.Options.Secure, tt.isProduction)
			}
		})
	}
}

func TestInitSessionStoreSecureFlag(t *testing.T) {
	// Test that Secure flag is correctly set based on environment
	InitSessionStore("test-secret", false)
	if Store.Options.Secure {
		t.Error("In development, Secure should be false")
	}

	InitSessionStore("test-secret", true)
	if !Store.Options.Secure {
		t.Error("In production, Secure should be true")
	}
}

func TestBasicAuth(t *testing.T) {
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASSWORD", "s3cret-pass")

	tests := []struct {
		name       string
		user, pass string
		send       bool
		want       int
	}{
		{name: "no credentials", send: false, want: http.StatusUnauthorized},
		{name: "correct credentials", user: "admin", pass: "s3cret-pass", send: true, want: http.StatusOK},
		{name: "wrong password", user: "admin", pass: "s3cret-pasS", send: true, want: http.StatusUnauthorized},
		{name: "password prefix", user: "admin", pass: "s3cret", send: true, want: http.StatusUnauthorized},
		{name: "wrong user", user: "root", pass: "s3cret-pass", send: true, want: http.StatusUnauthorized},
		{name: "empty credentials", user: "", pass: "", send: true, want: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, rec := newTestContext(http.MethodGet, "/admin")
			if tt.send {
				c.Request().SetBasicAuth(tt.user, tt.pass)
			}
			if err := BasicAuth(passThrough)(c); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") == "" {
				t.Error("missing WWW-Authenticate header")
			}
		})
	}

	t.Run("unconfigured credentials fail closed", func(t *testing.T) {
		t.Setenv("ADMIN_PASSWORD", "")
		c, rec := newTestContext(http.MethodGet, "/admin")
		c.Request().SetBasicAuth("admin", "")
		if err := BasicAuth(passThrough)(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("status %d, want 500", rec.Code)
		}
	})
}

func TestSameOriginOnly(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{name: "same-origin POST", method: http.MethodPost, headers: map[string]string{"Sec-Fetch-Site": "same-origin"}, want: http.StatusOK},
		{name: "cross-site POST", method: http.MethodPost, headers: map[string]string{"Sec-Fetch-Site": "cross-site"}, want: http.StatusForbidden},
		{name: "same-site POST from another subdomain", method: http.MethodPost, headers: map[string]string{"Sec-Fetch-Site": "same-site"}, want: http.StatusForbidden},
		{name: "older browser, foreign Origin", method: http.MethodPost, headers: map[string]string{"Origin": "https://evil.example"}, want: http.StatusForbidden},
		{name: "older browser, own Origin", method: http.MethodPost, headers: map[string]string{"Origin": "https://id-100.test"}, want: http.StatusOK},
		{name: "non-browser client", method: http.MethodPost, want: http.StatusOK},
		{name: "cross-site GET is a safe method", method: http.MethodGet, headers: map[string]string{"Sec-Fetch-Site": "cross-site"}, want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, rec := newTestContext(tt.method, "https://id-100.test/admin/tokens/1/reset")
			for k, v := range tt.headers {
				c.Request().Header.Set(k, v)
			}
			if err := SameOriginOnly(passThrough)(c); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
