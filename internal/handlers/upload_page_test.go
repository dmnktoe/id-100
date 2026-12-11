package handlers_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestUploadPageGuidesThePlayer(t *testing.T) {
	bg := newBag(t, 3)
	b := newBrowser(t)
	b.register(bg, "Ada", "Kassel")

	page := b.get("/upload")
	for _, want := range []string{
		// The task text travels with the option so the page can show it for the selected ID
		`data-description="Miss die Höhe von fünf Bordsteinkanten."`,
		"Noch 3 von 3 Uploads frei.",
	} {
		if !strings.Contains(page.body, want) {
			t.Errorf("upload page misses %q", want)
		}
	}
	if strings.Contains(page.body, "Dein Beitrag wurde hochgeladen") {
		t.Error("upload page confirms an upload that did not happen")
	}

	t.Run("the page script gets JSON answers", func(t *testing.T) {
		res := b.uploadFromPage(7, testPNG(t))
		var ok struct{ Redirect string }
		if err := json.Unmarshal([]byte(res.body), &ok); err != nil || res.status != http.StatusOK {
			t.Fatalf("upload from the page: status %d, body %q", res.status, res.body)
		}
		if ok.Redirect != "/upload?uploaded=1" {
			t.Errorf("redirect = %q, want /upload?uploaded=1", ok.Redirect)
		}

		bg.endCooldown(t)
		res = b.uploadFromPage(7, testPNG(t))
		var failed struct{ Error string }
		if err := json.Unmarshal([]byte(res.body), &failed); err != nil || res.status != http.StatusConflict {
			t.Fatalf("duplicate upload from the page: status %d, body %q", res.status, res.body)
		}
		if !strings.Contains(failed.Error, "bereits ein Bild") {
			t.Errorf("error = %q, want the reason for the player", failed.Error)
		}

		res = b.uploadFromPage(8, []byte("kein Bild"))
		if err := json.Unmarshal([]byte(res.body), &failed); err != nil || res.status != http.StatusBadRequest {
			t.Fatalf("broken image from the page: status %d, body %q", res.status, res.body)
		}
	})

	t.Run("the page confirms the upload and shows what is left", func(t *testing.T) {
		page := b.get("/upload?uploaded=1")
		for _, want := range []string{"Dein Beitrag wurde hochgeladen", "Noch 2 von 3 Uploads frei."} {
			if !strings.Contains(page.body, want) {
				t.Errorf("upload page misses %q", want)
			}
		}
		// html/template replaces data: URLs it does not trust with this marker
		if strings.Contains(page.body, "ZgotmplZ") {
			t.Error("the preview of an uploaded image is not rendered")
		}
		if !strings.Contains(page.body, `src="data:image/`) {
			t.Error("the session upload has no blurred preview")
		}
	})

	t.Run("public pages render the image previews", func(t *testing.T) {
		for _, path := range []string{"/", "/id/7"} {
			if body := newBrowser(t).get(path).body; strings.Contains(body, "ZgotmplZ") {
				t.Errorf("%s contains an image preview that was not rendered", path)
			}
		}
	})
}
