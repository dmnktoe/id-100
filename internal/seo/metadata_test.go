package seo

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBuilder_ForPage(t *testing.T) {
	baseURL := "https://example.com"
	builder := NewBuilder(baseURL)

	tests := []struct {
		pageName    string
		expectedURL string
	}{
		{"home", "https://example.com/"},
		{"leitfaden", "https://example.com/leitfaden"},
		{"impressum", "https://example.com/impressum"},
		{"datenschutz", "https://example.com/datenschutz"},
		{"upload", "https://example.com/upload"},
		{"request_bag", "https://example.com/werkzeug-anfordern"},
	}

	for _, tt := range tests {
		t.Run(tt.pageName, func(t *testing.T) {
			meta := builder.ForPage(tt.pageName)

			if meta.Title == "" {
				t.Errorf("ForPage(%q) Title is empty", tt.pageName)
			}
			if meta.URL != tt.expectedURL {
				t.Errorf("ForPage(%q) URL = %q; want %q", tt.pageName, meta.URL, tt.expectedURL)
			}
			if meta.Description == "" {
				t.Errorf("ForPage(%q) Description is empty", tt.pageName)
			}
			if wantNoIndex := tt.pageName == "upload"; meta.NoIndex != wantNoIndex {
				t.Errorf("ForPage(%q) NoIndex = %v; want %v", tt.pageName, meta.NoIndex, wantNoIndex)
			}
		})
	}

	// Test unknown page returns default
	t.Run("unknown_page", func(t *testing.T) {
		meta := builder.ForPage("unknown")
		defaultMeta := builder.Default()

		if meta.Title != defaultMeta.Title {
			t.Error("ForPage(unknown) should return default title")
		}
	})
}

func TestBuilder_ForID(t *testing.T) {
	baseURL := "https://example.com"
	builder := NewBuilder(baseURL)

	meta := builder.ForID(42, "Custom description", "https://example.com/image.jpg")

	if want := "ID #42 - Innenstadt ID - 100"; meta.Title != want {
		t.Errorf("ForID Title = %q; want %q", meta.Title, want)
	}
	if meta.Description != "Custom description" {
		t.Errorf("ForID Description = %q; want 'Custom description'", meta.Description)
	}
	if meta.URL != "https://example.com/id/42" {
		t.Errorf("ForID URL = %q; want 'https://example.com/id/42'", meta.URL)
	}
	if meta.Type != "article" {
		t.Errorf("ForID Type = %q; want 'article'", meta.Type)
	}
	if meta.NoIndex {
		t.Error("ID pages must be indexable")
	}

	encoded, err := json.Marshal(meta.StructuredData)
	if err != nil {
		t.Fatalf("structured data is not valid JSON: %v", err)
	}
	for _, want := range []string{`"BreadcrumbList"`, `"https://example.com/id/42"`, `"https://example.com/#website"`} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("structured data misses %s: %s", want, encoded)
		}
	}

	// Without a description and image the defaults are used
	fallback := builder.ForID(99, "", "")
	if fallback.Description == "" {
		t.Error("ForID with empty description should generate default description")
	}
	if fallback.ImageURL != "https://example.com/static/assets/images/og-image.png" {
		t.Errorf("ForID without image: ImageURL = %q; want the default image", fallback.ImageURL)
	}

	long := builder.ForID(7, strings.Repeat("Straßenbahn ", 40), "")
	if n := utf8.RuneCountInString(long.Description); n > maxDescriptionLength {
		t.Errorf("long description has %d characters; want at most %d", n, maxDescriptionLength)
	}
	if !strings.HasSuffix(long.Description, "Straßenbahn…") {
		t.Errorf("long description should end at a word boundary: %q", long.Description)
	}
}

func TestBuilder_Default(t *testing.T) {
	baseURL := "https://example.com"
	builder := NewBuilder(baseURL)

	meta := builder.Default()

	if meta.Title == "" {
		t.Error("Default metadata Title is empty")
	}
	if meta.Description == "" {
		t.Error("Default metadata Description is empty")
	}
	if meta.URL != "https://example.com/" {
		t.Errorf("Default metadata URL = %q; want %q", meta.URL, "https://example.com/")
	}
	if meta.Type != "website" {
		t.Errorf("Default metadata Type = %q; want 'website'", meta.Type)
	}
	if meta.StructuredData["@type"] != "WebSite" {
		t.Errorf("Default structured data type = %v; want WebSite", meta.StructuredData["@type"])
	}
}

func TestBuilder_ForIndex(t *testing.T) {
	builder := NewBuilder("https://example.com")

	if got := builder.ForIndex(1).URL; got != "https://example.com/" {
		t.Errorf("ForIndex(1) URL = %q; want the home page", got)
	}
	if got := builder.ForIndex(3).URL; got != "https://example.com/?page=3" {
		t.Errorf("ForIndex(3) URL = %q; want page 3", got)
	}
}

func TestBaseURL(t *testing.T) {
	t.Setenv("BASE_URL", "")
	if got := BaseURL("http", "localhost:8080"); got != "http://localhost:8080" {
		t.Errorf("BaseURL without configuration = %q; want the request host", got)
	}

	// A configured public URL wins over whatever host the client sent
	t.Setenv("BASE_URL", "https://example.com/")
	if got := BaseURL("http", "evil.example"); got != "https://example.com" {
		t.Errorf("BaseURL with configuration = %q; want %q", got, "https://example.com")
	}
}

func TestGenerateSitemap(t *testing.T) {
	out, err := GenerateSitemap("https://example.com", []int{1, 42})
	if err != nil {
		t.Fatalf("GenerateSitemap: %v", err)
	}
	sitemap := string(out)

	for _, want := range []string{
		"<loc>https://example.com/</loc>",
		"<loc>https://example.com/leitfaden</loc>",
		"<loc>https://example.com/id/42</loc>",
	} {
		if !strings.Contains(sitemap, want) {
			t.Errorf("sitemap misses %s", want)
		}
	}
	// The upload page only works with the token of a bag
	if strings.Contains(sitemap, "/upload") {
		t.Error("sitemap lists the upload page")
	}
}
