package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"id-100/internal/database"
)

func TestBagRequest(t *testing.T) {
	ctx := context.Background()
	email := fmt.Sprintf("anfrage-%d@beispiel.de", time.Now().UnixNano())
	t.Cleanup(func() {
		database.DB.Exec(ctx, "DELETE FROM bag_requests WHERE lower(email) = lower($1)", email)
	})

	stored := func() int {
		t.Helper()
		var n int
		if err := database.DB.QueryRow(ctx,
			"SELECT COUNT(*) FROM bag_requests WHERE lower(email) = lower($1)", email).Scan(&n); err != nil {
			t.Fatalf("count requests: %v", err)
		}
		return n
	}
	request := func(address string) int {
		t.Helper()
		return newBrowser(t).postForm("/werkzeug-anfordern", url.Values{"email": {address}}).status
	}

	for _, invalid := range []string{"", "keine-adresse", "Name <" + email + ">", email + ", zweite@beispiel.de"} {
		if status := request(invalid); status != http.StatusBadRequest {
			t.Errorf("request with %q: status %d, want 400", invalid, status)
		}
	}
	if got := stored(); got != 0 {
		t.Fatalf("invalid requests stored %d rows", got)
	}

	if status := request(email); status != http.StatusOK {
		t.Fatalf("valid request: status %d, want 200", status)
	}
	// A repeated submission is answered like the first one but not stored again
	if status := request(strings.ToUpper(email)); status != http.StatusOK {
		t.Errorf("repeated request: status %d, want 200", status)
	}
	if got := stored(); got != 1 {
		t.Errorf("open requests for one address = %d, want 1", got)
	}

	// Once the request is handled the same person can ask again
	if _, err := database.DB.Exec(ctx, "UPDATE bag_requests SET handled = TRUE WHERE email = $1", email); err != nil {
		t.Fatalf("mark handled: %v", err)
	}
	if status := request(email); status != http.StatusOK {
		t.Errorf("request after handling: status %d, want 200", status)
	}
	if got := stored(); got != 2 {
		t.Errorf("requests after handling = %d, want 2", got)
	}

	oversized := url.Values{"email": {email}, "pad": {strings.Repeat("x", 128<<10)}}
	if status := newBrowser(t).postForm("/werkzeug-anfordern", oversized).status; status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized request: status %d, want 413", status)
	}
}

func TestAdminShowsTheTotalOfAllBagRequests(t *testing.T) {
	ctx := context.Background()
	open := fmt.Sprintf("offen-%d@beispiel.de", time.Now().UnixNano())
	handled := fmt.Sprintf("erledigt-%d@beispiel.de", time.Now().UnixNano())
	t.Cleanup(func() {
		database.DB.Exec(ctx, "DELETE FROM bag_requests WHERE email IN ($1, $2)", open, handled)
	})
	if _, err := database.DB.Exec(ctx,
		"INSERT INTO bag_requests (email, handled) VALUES ($1, FALSE), ($2, TRUE)", open, handled); err != nil {
		t.Fatalf("insert requests: %v", err)
	}
	var total int
	if err := database.DB.QueryRow(ctx, "SELECT COUNT(*) FROM bag_requests").Scan(&total); err != nil {
		t.Fatalf("count requests: %v", err)
	}

	// The list is filtered to the open requests; "Alle" still names the total
	req, _ := http.NewRequest(http.MethodGet, appServer.URL+"/admin?tab=requests&bag_status=open", nil)
	req.SetBasicAuth(testAdminUser, testAdminPass)
	res := newBrowser(t).do(req)
	if res.status != http.StatusOK {
		t.Fatalf("admin dashboard: status %d", res.status)
	}
	if want := fmt.Sprintf("Alle (%d)", total); !strings.Contains(res.body, want) {
		t.Errorf("admin dashboard does not show %q", want)
	}
}
