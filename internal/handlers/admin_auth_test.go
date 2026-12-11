package handlers_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"id-100/internal/repository"
)

func TestAdminRejectsCrossSiteRequests(t *testing.T) {
	bg := newBag(t, 10)
	ctx := context.Background()
	registered, err := repository.RegisterPlayer(ctx,
		repository.UploadSession{TokenID: bg.id, SessionNumber: bg.state(t).totalSessions}, "Ada", "Kassel")
	if err != nil || !registered {
		t.Fatalf("register player: registered = %v, err = %v", registered, err)
	}
	resetURL := appServer.URL + "/admin/tokens/" + strconv.Itoa(bg.id) + "/reset"

	request := func(fetchSite string, authenticated bool) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, resetURL, nil)
		if authenticated {
			req.SetBasicAuth(testAdminUser, testAdminPass)
		}
		if fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", fetchSite)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	// A form on another website, submitted by an admin's browser with cached credentials
	if status := request("cross-site", true); status != http.StatusForbidden {
		t.Errorf("cross-site admin POST: status %d, want 403", status)
	}
	if got := bg.state(t).player; got != "Ada" {
		t.Fatalf("the bag was reset by a cross-site request (player %q)", got)
	}

	if status := request("same-origin", false); status != http.StatusUnauthorized {
		t.Errorf("without credentials: status %d, want 401", status)
	}
	if status := request("same-origin", true); status != http.StatusOK {
		t.Errorf("same-origin admin POST: status %d, want 200", status)
	}
	if got := bg.state(t).player; got != "" {
		t.Errorf("the bag was not reset by the admin (player %q)", got)
	}
	// Scripts and curl send no browser metadata and keep working
	if status := request("", true); status != http.StatusOK {
		t.Errorf("non-browser admin POST: status %d, want 200", status)
	}
}
