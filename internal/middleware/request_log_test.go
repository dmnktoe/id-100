package middleware

import "testing"

func TestRedactToken(t *testing.T) {
	tests := map[string]string{
		"/":                               "/",
		"/id/5?page=2":                    "/id/5?page=2",
		"/upload?token=secret":            "/upload?token=REDACTED",
		"/upload?number=5&token=secret":   "/upload?number=5&token=REDACTED",
		"/upload?token=one&token=two":     "/upload?token=REDACTED",
		"/upload?token=secret&bad=%zz":    "/upload",
		"/upload?nottoken=value&number=5": "/upload?nottoken=value&number=5",
	}
	for uri, want := range tests {
		if got := redactToken(uri); got != want {
			t.Errorf("redactToken(%q) = %q, want %q", uri, got, want)
		}
	}
}
