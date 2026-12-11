package handlers_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var jsonLD = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

func TestPublicPagesCarrySEOMetadata(t *testing.T) {
	b := newBrowser(t)

	home := b.get("/")
	if home.status != http.StatusOK {
		t.Fatalf("home: status %d", home.status)
	}
	if !strings.Contains(home.body, `<link rel="canonical" href="`+appServer.URL+`/"`) {
		t.Error("home page has no canonical link to itself")
	}
	if strings.Contains(home.body, `name="robots"`) {
		t.Error("home page must not carry a robots restriction")
	}

	// The filter narrows the list but is the same page for search engines
	filtered := b.get("/?city=Kassel")
	if !strings.Contains(filtered.body, `<link rel="canonical" href="`+appServer.URL+`/"`) {
		t.Error("filtered overview does not point to the unfiltered page as canonical")
	}

	detail := b.get("/id/5?page=2&city=Kassel")
	if !strings.Contains(detail.body, `<link rel="canonical" href="`+appServer.URL+`/id/5"`) {
		t.Error("ID page has no canonical link without the list parameters")
	}
	for _, page := range []response{home, detail} {
		match := jsonLD.FindStringSubmatch(page.body)
		if match == nil {
			t.Fatal("page has no structured data")
		}
		var data map[string]any
		if err := json.Unmarshal([]byte(match[1]), &data); err != nil {
			t.Errorf("structured data is not valid JSON: %v\n%s", err, match[1])
		}
		if data["@context"] != "https://schema.org" {
			t.Errorf("structured data context = %v", data["@context"])
		}
	}
}

func TestTokenPagesStayOutOfSearchResults(t *testing.T) {
	bg := newBag(t, 10)
	b := newBrowser(t)

	const noindex = `<meta name="robots" content="noindex, nofollow"`
	if denied := b.get("/upload"); !strings.Contains(denied.body, noindex) {
		t.Error("access denied page is indexable")
	}
	b.scan(bg)
	if nameForm := b.get("/upload"); !strings.Contains(nameForm.body, noindex) {
		t.Error("name form is indexable")
	}
	b.register(bg, "Ada", "Kassel")
	upload := b.get("/upload")
	if !strings.Contains(upload.body, noindex) || strings.Contains(upload.body, `rel="canonical"`) {
		t.Error("upload page is indexable")
	}

	req, _ := http.NewRequest(http.MethodGet, appServer.URL+"/id/5?partial=1", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("partial request: %v", err)
	}
	res.Body.Close()
	if got := res.Header.Get("X-Robots-Tag"); got != "noindex" {
		t.Errorf("drawer fragment X-Robots-Tag = %q, want noindex", got)
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	b := newBrowser(t)

	robots := b.get("/robots.txt")
	if robots.status != http.StatusOK || !strings.Contains(robots.body, "Sitemap: "+appServer.URL+"/sitemap.xml") {
		t.Errorf("robots.txt: status %d, body %q", robots.status, robots.body)
	}

	sitemap := b.get("/sitemap.xml")
	if sitemap.status != http.StatusOK || !strings.Contains(sitemap.body, "<loc>"+appServer.URL+"/id/5</loc>") {
		t.Errorf("sitemap: status %d, misses the ID pages", sitemap.status)
	}
	if strings.Contains(sitemap.body, "/upload") {
		t.Error("sitemap lists the upload page")
	}
}

func TestIndexPageNumberIsClampedToTheLastPage(t *testing.T) {
	b := newBrowser(t)
	last := `<link rel="canonical" href="` + appServer.URL + `/?page=5"`

	for _, page := range []string{"9999", "461168601842738792"} {
		res := b.get("/?page=" + page)
		if res.status != http.StatusOK {
			t.Errorf("page %s: status %d, want 200", page, res.status)
		}
		if !strings.Contains(res.body, last) {
			t.Errorf("page %s is not served as the last page", page)
		}
	}
}
