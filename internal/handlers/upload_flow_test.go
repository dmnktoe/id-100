package handlers_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/chai2010/webp"
	"github.com/labstack/echo/v5"

	"id-100/internal/config"
	"id-100/internal/database"
	"id-100/internal/handlers"
	"id-100/internal/middleware"
	"id-100/internal/repository"
	"id-100/internal/templates"
	"id-100/internal/utils"
)

// These tests drive the real routes, middleware and templates against a PostgreSQL database
// and a fake S3 endpoint. They need TEST_DATABASE_URL and are skipped without it.

const (
	testAdminUser = "admin"
	testAdminPass = "correct horse battery staple"
	testBucket    = "test-bucket"
)

var (
	appServer *httptest.Server
	storage   *fakeS3
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		log.Println("TEST_DATABASE_URL not set, skipping database integration tests")
		os.Exit(m.Run())
	}

	// Templates and static files are resolved relative to the repository root
	if err := os.Chdir("../.."); err != nil {
		log.Fatalf("chdir to repository root: %v", err)
	}

	storage = &fakeS3{objects: map[string][]byte{}}
	s3Server := httptest.NewServer(storage)

	os.Setenv("DATABASE_URL", dsn)
	os.Setenv("ADMIN_USERNAME", testAdminUser)
	os.Setenv("ADMIN_PASSWORD", testAdminPass)
	os.Setenv("S3_ENDPOINT", s3Server.URL)
	os.Setenv("S3_BUCKET", testBucket)
	os.Setenv("S3_REGION", "us-east-1")
	os.Setenv("S3_ACCESS_KEY", "test")
	os.Setenv("S3_SECRET_KEY", "test")

	database.Init()
	middleware.InitSessionStore("test-session-secret", false)

	e := echo.New()
	e.Renderer = templates.New(&config.Config{})
	handlers.RegisterRoutes(e, "http://id-100.test")
	appServer = httptest.NewServer(e)

	code := m.Run()

	appServer.Close()
	s3Server.Close()
	database.Close()
	os.Exit(code)
}

type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	puts    int
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/"+testBucket+"/")
	body, _ := io.ReadAll(r.Body)

	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		f.objects[key] = body
		f.puts++
		w.Header().Set("ETag", `"test"`)
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeS3) has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.objects[key]
	return ok
}

func (f *fakeS3) object(key string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.objects[key]
}

func (f *fakeS3) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.objects)
}

func (f *fakeS3) putCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.puts
}

type bag struct {
	id    int
	token string
	name  string
}

func newBag(t *testing.T, maxUploads int) bag {
	t.Helper()
	if appServer == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()

	token, err := utils.GenerateSecureToken(40)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	name := "Testwerkzeug " + token[:8]
	id, err := repository.CreateToken(ctx, token, name, maxUploads)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	t.Cleanup(func() {
		database.DB.Exec(ctx,
			"DELETE FROM contributions WHERE id IN (SELECT contribution_id FROM upload_logs WHERE token_id = $1)", id)
		database.DB.Exec(ctx, "DELETE FROM upload_tokens WHERE id = $1", id)
	})
	return bag{id: id, token: token, name: name}
}

type tokenState struct {
	player, city  string
	totalUploads  int
	totalSessions int
}

func (b bag) state(t *testing.T) tokenState {
	t.Helper()
	var s tokenState
	err := database.DB.QueryRow(context.Background(),
		`SELECT COALESCE(current_player, ''), COALESCE(current_player_city, ''), total_uploads, total_sessions
		 FROM upload_tokens WHERE id = $1`, b.id).Scan(&s.player, &s.city, &s.totalUploads, &s.totalSessions)
	if err != nil {
		t.Fatalf("read token state: %v", err)
	}
	return s
}

// endCooldown backdates the bag's uploads so the next upload is not rate limited
func (b bag) endCooldown(t *testing.T) {
	t.Helper()
	_, err := database.DB.Exec(context.Background(),
		"UPDATE upload_logs SET uploaded_at = uploaded_at - INTERVAL '1 minute' WHERE token_id = $1", b.id)
	if err != nil {
		t.Fatalf("backdate uploads: %v", err)
	}
}

func (b bag) contributionIDs(t *testing.T) []int {
	t.Helper()
	rows, err := database.DB.Query(context.Background(),
		"SELECT contribution_id FROM upload_logs WHERE token_id = $1 ORDER BY id", b.id)
	if err != nil {
		t.Fatalf("query contributions: %v", err)
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan contribution: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

// browser is an HTTP client with its own cookie jar that does not follow redirects
type browser struct {
	t      *testing.T
	client *http.Client
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &browser{t: t, client: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type response struct {
	status   int
	location string
	body     string
}

func (b *browser) do(req *http.Request) response {
	b.t.Helper()
	res, err := b.client.Do(req)
	if err != nil {
		b.t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return response{status: res.StatusCode, location: res.Header.Get("Location"), body: string(body)}
}

func (b *browser) get(path string) response {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, appServer.URL+path, nil)
	return b.do(req)
}

func (b *browser) postForm(path string, form url.Values) response {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, appServer.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.do(req)
}

func (b *browser) post(path string) response {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, appServer.URL+path, nil)
	return b.do(req)
}

func (b *browser) upload(deriveNumber int, imageData []byte) response {
	b.t.Helper()
	return b.do(uploadRequest(deriveNumber, imageData))
}

// uploadFromPage uploads like the script of the upload page, which asks for a JSON answer
func (b *browser) uploadFromPage(deriveNumber int, imageData []byte) response {
	b.t.Helper()
	req := uploadRequest(deriveNumber, imageData)
	req.Header.Set("Accept", "application/json")
	return b.do(req)
}

func uploadRequest(deriveNumber int, imageData []byte) *http.Request {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("derive_number", strconv.Itoa(deriveNumber))
	w.WriteField("comment", "Testkommentar")
	part, _ := w.CreateFormFile("image", "photo.png")
	part.Write(imageData)
	w.Close()

	req, _ := http.NewRequest(http.MethodPost, appServer.URL+"/upload", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func (b *browser) hasSessionCookie() bool {
	u, _ := url.Parse(appServer.URL)
	for _, c := range b.client.Jar.Cookies(u) {
		if c.Name == middleware.SessionName && c.Value != "" {
			return true
		}
	}
	return false
}

func (b *browser) scan(bg bag) response {
	b.t.Helper()
	return b.get("/upload?token=" + url.QueryEscape(bg.token))
}

func (b *browser) register(bg bag, name, city string) {
	b.t.Helper()
	if res := b.scan(bg); res.status != http.StatusSeeOther {
		b.t.Fatalf("scan: status %d, want 303", res.status)
	}
	res := b.postForm("/upload/set-name", url.Values{
		"player_name":   {name},
		"player_city":   {city},
		"agree_privacy": {"on"},
	})
	if res.status != http.StatusSeeOther || res.location != "/upload" {
		b.t.Fatalf("set-name: status %d location %q, want 303 to /upload\n%s", res.status, res.location, res.body)
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 5), 120, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func plainPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// hugePNGHeader is the start of a PNG that declares 30000 x 30000 pixels
func hugePNGHeader() []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], 30000)
	binary.BigEndian.PutUint32(ihdr[4:8], 30000)
	ihdr[8], ihdr[9] = 8, 2

	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	binary.Write(&buf, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	buf.Write(chunk)
	binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return buf.Bytes()
}

func TestScanStoresTokenInCookieAndRemovesItFromURL(t *testing.T) {
	bg := newBag(t, 10)
	b := newBrowser(t)

	res := b.get("/upload?number=5&token=" + url.QueryEscape(bg.token))
	if res.status != http.StatusSeeOther {
		t.Fatalf("status %d, want 303", res.status)
	}
	if res.location != "/upload?number=5" {
		t.Errorf("redirect to %q, want the same page without the token", res.location)
	}
	if !b.hasSessionCookie() {
		t.Fatal("no session cookie after scanning the QR code")
	}

	// From here on the cookie alone authenticates the bag
	res = b.get(res.location)
	if res.status != http.StatusOK {
		t.Fatalf("status %d after redirect, want 200", res.status)
	}
	if !strings.Contains(res.body, bg.name) || !strings.Contains(res.body, `id="nameForm"`) {
		t.Error("expected the name form for the scanned bag")
	}
	if strings.Contains(res.body, bg.token) {
		t.Error("the page must not contain the upload token")
	}
}

func TestUploadPageRequiresToken(t *testing.T) {
	bg := newBag(t, 10)

	t.Run("no token", func(t *testing.T) {
		if res := newBrowser(t).get("/upload"); res.status != http.StatusForbidden {
			t.Errorf("status %d, want 403", res.status)
		}
	})

	t.Run("unknown token", func(t *testing.T) {
		b := newBrowser(t)
		res := b.get("/upload?token=" + bg.token + "x")
		if res.status != http.StatusForbidden || !strings.Contains(res.body, "ungültiger token") {
			t.Errorf("status %d, want 403 with the invalid-token page", res.status)
		}
		if b.hasSessionCookie() {
			t.Error("an unknown token must not create a session")
		}
	})
}

func TestNameEntry(t *testing.T) {
	bg := newBag(t, 10)
	b := newBrowser(t)
	b.scan(bg)

	t.Run("missing consent re-renders the form with an error", func(t *testing.T) {
		res := b.postForm("/upload/set-name", url.Values{"player_name": {"Ada"}, "player_city": {"Kassel"}})
		if res.status != http.StatusBadRequest {
			t.Fatalf("status %d, want 400\n%s", res.status, res.body)
		}
		if !strings.Contains(res.body, "Bitte bestätige die Datenschutzerklärung") {
			t.Error("expected the consent error message")
		}
		if !strings.Contains(res.body, `value="Ada"`) || !strings.Contains(res.body, `value="Kassel"`) {
			t.Error("the rejected form lost the entered name or city")
		}
		if got := bg.state(t).player; got != "" {
			t.Errorf("player %q registered without consent", got)
		}
	})

	t.Run("name length is validated on the server", func(t *testing.T) {
		for _, name := range []string{"", "   ", "A", strings.Repeat("x", 101)} {
			res := b.postForm("/upload/set-name", url.Values{"player_name": {name}, "agree_privacy": {"on"}})
			if res.status != http.StatusBadRequest {
				t.Errorf("name %q: status %d, want 400", name, res.status)
			}
		}
		res := b.postForm("/upload/set-name", url.Values{
			"player_name": {"Ada"}, "player_city": {strings.Repeat("x", 101)}, "agree_privacy": {"on"},
		})
		if res.status != http.StatusBadRequest {
			t.Errorf("overlong city: status %d, want 400", res.status)
		}
		if got := bg.state(t).player; got != "" {
			t.Errorf("player %q registered with invalid input", got)
		}
	})

	t.Run("valid input registers the player", func(t *testing.T) {
		res := b.postForm("/upload/set-name", url.Values{
			"player_name": {"  Ada Lovelace "}, "player_city": {" Kassel "}, "agree_privacy": {"on"},
		})
		if res.status != http.StatusSeeOther || res.location != "/upload" {
			t.Fatalf("status %d location %q, want 303 to /upload", res.status, res.location)
		}
		s := bg.state(t)
		if s.player != "Ada Lovelace" || s.city != "Kassel" {
			t.Errorf("stored player %q city %q, want trimmed values", s.player, s.city)
		}

		res = b.get("/upload")
		if res.status != http.StatusOK || !strings.Contains(res.body, `id="uploadForm"`) || !strings.Contains(res.body, "Ada Lovelace") {
			t.Errorf("status %d, want the upload page of the registered player", res.status)
		}
		if strings.Contains(res.body, bg.token) {
			t.Error("the upload page must not contain the upload token")
		}
	})
}

func TestNameEntryOnlyChangesTheAuthenticatedBag(t *testing.T) {
	mine := newBag(t, 10)
	other := newBag(t, 10)
	b := newBrowser(t)

	// The token in the URL is the one that is validated; a different token smuggled into the
	// form body must not be acted on.
	res := b.postForm("/upload/set-name?token="+url.QueryEscape(mine.token), url.Values{
		"token":         {other.token},
		"player_name":   {"Mallory"},
		"agree_privacy": {"on"},
	})
	if res.status != http.StatusSeeOther {
		t.Fatalf("status %d, want 303", res.status)
	}
	if got := other.state(t).player; got != "" {
		t.Errorf("player %q was set on a bag that was not authenticated", got)
	}
	if got := mine.state(t).player; got != "Mallory" {
		t.Errorf("player %q on the authenticated bag, want Mallory", got)
	}
}

// Two devices can show the name form of one bag session. The form registers the first player
// only: a later submission must not rename the player who is already uploading.
func TestNameFormCannotReplaceARegisteredPlayer(t *testing.T) {
	bg := newBag(t, 10)
	first := newBrowser(t)
	second := newBrowser(t)
	second.scan(bg)
	first.register(bg, "Anna", "Kassel")

	res := second.postForm("/upload/set-name", url.Values{
		"player_name": {"Ben"}, "player_city": {"Berlin"}, "agree_privacy": {"on"},
	})
	if res.status != http.StatusSeeOther || res.location != "/upload" {
		t.Errorf("status %d location %q, want 303 to the upload page of the registered player", res.status, res.location)
	}
	if s := bg.state(t); s.player != "Anna" || s.city != "Kassel" {
		t.Errorf("player %q (%q) after the second form, want Anna (Kassel)", s.player, s.city)
	}
}

func TestDeactivatedBagIsLockedCompletely(t *testing.T) {
	bg := newBag(t, 10)
	if _, err := repository.DeactivateToken(context.Background(), strconv.Itoa(bg.id)); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	b := newBrowser(t)

	res := b.postForm("/upload/set-name?token="+url.QueryEscape(bg.token), url.Values{
		"player_name": {"Ada"}, "agree_privacy": {"on"},
	})
	if res.status != http.StatusForbidden {
		t.Errorf("set-name on a deactivated bag: status %d, want 403", res.status)
	}
	if got := bg.state(t).player; got != "" {
		t.Errorf("player %q registered on a deactivated bag", got)
	}

	res = b.get("/upload")
	if res.status != http.StatusForbidden || !strings.Contains(res.body, "token deaktiviert") {
		t.Errorf("status %d, want 403 with the deactivated page", res.status)
	}
}

func TestCookieEndsWithTheBagSession(t *testing.T) {
	bg := newBag(t, 10)
	previous := newBrowser(t)
	previous.register(bg, "Erste Spielerin", "Kassel")

	// The bag is handed on: an admin resets it and the next player registers
	if _, err := repository.ResetToken(context.Background(), strconv.Itoa(bg.id)); err != nil {
		t.Fatalf("reset: %v", err)
	}
	next := newBrowser(t)
	next.register(bg, "Zweiter Spieler", "Berlin")

	// The previous player's device still holds its cookie but must not get into the new session
	if res := previous.get("/upload"); res.status != http.StatusForbidden {
		t.Errorf("GET /upload with a cookie from an ended session: status %d, want 403", res.status)
	}
	if previous.hasSessionCookie() {
		t.Error("the stale cookie should have been cleared")
	}
	if res := previous.post("/upload/end-session"); res.status != http.StatusForbidden {
		t.Errorf("end-session with a stale cookie: status %d, want 403", res.status)
	}
	if s := bg.state(t); s.player != "Zweiter Spieler" || s.city != "Berlin" {
		t.Errorf("current player %q (%q) changed by the previous player's device", s.player, s.city)
	}

	// Holding the bag again (scanning the QR code) gets back in
	if res := previous.scan(bg); res.status != http.StatusSeeOther {
		t.Errorf("scan: status %d, want 303", res.status)
	}
	if res := previous.get("/upload"); res.status != http.StatusOK {
		t.Errorf("after scanning again: status %d, want 200", res.status)
	}
}

func TestEndSession(t *testing.T) {
	bg := newBag(t, 10)
	b := newBrowser(t)
	b.register(bg, "Ada", "Kassel")
	before := bg.state(t)

	res := b.post("/upload/end-session")
	if res.status != http.StatusOK || !strings.Contains(res.body, `"status":"success"`) {
		t.Fatalf("status %d body %s, want 200 success", res.status, res.body)
	}
	after := bg.state(t)
	if after.totalSessions != before.totalSessions+1 || after.player != "" || after.city != "" {
		t.Errorf("after end-session: %+v, want a new empty session", after)
	}
	if b.hasSessionCookie() {
		t.Error("the session cookie should be cleared when the session ends")
	}
	if res := b.get("/upload"); res.status != http.StatusForbidden {
		t.Errorf("GET /upload after end-session: status %d, want 403", res.status)
	}
}

func TestAssigningABagStartsANewSession(t *testing.T) {
	bg := newBag(t, 10)
	previous := newBrowser(t)
	previous.register(bg, "Anna", "Kassel")
	before := bg.state(t)

	if _, err := repository.AssignTokenToPlayer(context.Background(), strconv.Itoa(bg.id), "Ben"); err != nil {
		t.Fatalf("assign: %v", err)
	}

	after := bg.state(t)
	if after.player != "Ben" || after.city != "" || after.totalSessions != before.totalSessions+1 {
		t.Errorf("after assign: %+v, want Ben without a city in a new session", after)
	}
	if res := previous.get("/upload"); res.status != http.StatusForbidden {
		t.Errorf("previous player's device: status %d, want 403", res.status)
	}
}

func TestEndingASessionOnlyEndsThatSession(t *testing.T) {
	ctx := context.Background()
	bg := newBag(t, 10)
	newBrowser(t).register(bg, "Ada", "Kassel")
	before := bg.state(t)
	current := repository.UploadSession{TokenID: bg.id, SessionNumber: before.totalSessions}

	t.Run("a session that is over cannot end the current one", func(t *testing.T) {
		stale := repository.UploadSession{TokenID: bg.id, SessionNumber: before.totalSessions - 1}
		ended, err := repository.EndSession(ctx, stale)
		if err != nil || ended {
			t.Fatalf("ended = %v, err = %v, want false", ended, err)
		}
		if after := bg.state(t); after != before {
			t.Errorf("state changed from %+v to %+v", before, after)
		}
	})

	t.Run("a deactivated bag stays deactivated", func(t *testing.T) {
		if _, err := repository.DeactivateToken(ctx, strconv.Itoa(bg.id)); err != nil {
			t.Fatalf("deactivate: %v", err)
		}
		ended, err := repository.EndSession(ctx, current)
		if err != nil || ended {
			t.Fatalf("ended = %v, err = %v, want false", ended, err)
		}
		var active bool
		if err := database.DB.QueryRow(ctx, "SELECT is_active FROM upload_tokens WHERE id = $1", bg.id).Scan(&active); err != nil {
			t.Fatalf("read is_active: %v", err)
		}
		if active {
			t.Error("ending a session re-activated the bag")
		}
	})
}

func TestUploadAndDelete(t *testing.T) {
	bg := newBag(t, 10)
	b := newBrowser(t)
	b.register(bg, "Ada", "Kassel")
	putsBefore := storage.putCount()

	res := b.upload(7, testPNG(t))
	if res.status != http.StatusSeeOther || res.location != "/upload?uploaded=1" {
		t.Fatalf("upload: status %d location %q\n%s", res.status, res.location, res.body)
	}
	if got := bg.state(t).totalUploads; got != 1 {
		t.Errorf("total_uploads = %d, want 1", got)
	}
	ids := bg.contributionIDs(t)
	if len(ids) != 1 {
		t.Fatalf("%d contributions logged, want 1", len(ids))
	}
	var imageURL, userName, userCity string
	err := database.DB.QueryRow(context.Background(),
		"SELECT image_url, user_name, user_city FROM contributions WHERE id = $1", ids[0]).Scan(&imageURL, &userName, &userCity)
	if err != nil {
		t.Fatalf("read contribution: %v", err)
	}
	if userName != "Ada" || userCity != "Kassel" {
		t.Errorf("contribution by %q (%q), want Ada (Kassel)", userName, userCity)
	}
	if !storage.has(imageURL) {
		t.Errorf("image %q not in storage", imageURL)
	}

	t.Run("cooldown limits uploads only", func(t *testing.T) {
		if res := b.upload(8, testPNG(t)); res.status != http.StatusTooManyRequests {
			t.Errorf("second upload within the cooldown: status %d, want 429", res.status)
		}
		// The page and the other actions stay usable during the cooldown
		if res := b.get("/upload"); res.status != http.StatusOK {
			t.Errorf("GET /upload during the cooldown: status %d, want 200", res.status)
		}
	})

	t.Run("a task can only be uploaded once per session", func(t *testing.T) {
		bg.endCooldown(t)
		objects := storage.count()
		if res := b.upload(7, testPNG(t)); res.status != http.StatusConflict {
			t.Errorf("duplicate upload: status %d, want 409", res.status)
		}
		if got := bg.state(t).totalUploads; got != 1 {
			t.Errorf("total_uploads = %d after a rejected duplicate, want 1", got)
		}
		if storage.count() != objects || !storage.has(imageURL) {
			t.Error("a rejected duplicate must not leave an image behind or replace the accepted one")
		}
	})

	t.Run("rejected uploads leave nothing in storage", func(t *testing.T) {
		bg.endCooldown(t)
		puts := storage.putCount()
		if res := b.upload(99999, testPNG(t)); res.status != http.StatusNotFound {
			t.Errorf("unknown task: status %d, want 404", res.status)
		}
		if res := b.upload(9, hugePNGHeader()); res.status != http.StatusRequestEntityTooLarge {
			t.Errorf("900 megapixel image: status %d, want 413", res.status)
		}
		if res := b.upload(9, []byte("not an image")); res.status != http.StatusBadRequest {
			t.Errorf("invalid image: status %d, want 400", res.status)
		}
		if storage.putCount() != puts {
			t.Errorf("%d objects stored for rejected uploads", storage.putCount()-puts)
		}
	})

	t.Run("only the own session's uploads can be deleted", func(t *testing.T) {
		other := newBag(t, 10)
		stranger := newBrowser(t)
		stranger.register(other, "Mallory", "Berlin")

		path := "/upload/contributions/" + strconv.Itoa(ids[0]) + "/delete"
		if res := stranger.post(path); res.status != http.StatusForbidden {
			t.Errorf("delete by another bag: status %d, want 403", res.status)
		}
		if !storage.has(imageURL) {
			t.Fatal("image deleted by another bag")
		}

		if res := b.post(path); res.status != http.StatusOK {
			t.Errorf("delete own upload: status %d, want 200\n%s", res.status, res.body)
		}
		if storage.has(imageURL) {
			t.Error("image still in storage after deletion")
		}
		if got := bg.state(t).totalUploads; got != 0 {
			t.Errorf("total_uploads = %d after deletion, want 0", got)
		}
		if res := b.post(path); res.status != http.StatusNotFound {
			t.Errorf("delete again: status %d, want 404", res.status)
		}
	})

	if storage.putCount() == putsBefore {
		t.Error("no image reached storage")
	}
}

func TestLargePhotosAreStoredScaledDown(t *testing.T) {
	bg := newBag(t, 10)
	b := newBrowser(t)
	b.register(bg, "Ada", "Kassel")

	if res := b.upload(7, plainPNG(t, 4000, 3000)); res.status != http.StatusSeeOther {
		t.Fatalf("upload: status %d\n%s", res.status, res.body)
	}

	var imageURL string
	err := database.DB.QueryRow(context.Background(),
		"SELECT image_url FROM contributions WHERE id = $1", bg.contributionIDs(t)[0]).Scan(&imageURL)
	if err != nil {
		t.Fatalf("read contribution: %v", err)
	}
	stored, err := webp.DecodeConfig(bytes.NewReader(storage.object(imageURL)))
	if err != nil {
		t.Fatalf("decode stored image: %v", err)
	}
	if stored.Width != 2560 || stored.Height != 1920 {
		t.Errorf("stored image is %dx%d, want 2560x1920", stored.Width, stored.Height)
	}
}

func TestUploadLimit(t *testing.T) {
	bg := newBag(t, 1)
	b := newBrowser(t)
	b.register(bg, "Ada", "Kassel")

	if res := b.upload(11, testPNG(t)); res.status != http.StatusSeeOther {
		t.Fatalf("first upload: status %d, want 303\n%s", res.status, res.body)
	}
	bg.endCooldown(t)

	res := b.upload(12, testPNG(t))
	if res.status != http.StatusForbidden || !strings.Contains(res.body, "upload-limit erreicht") {
		t.Errorf("upload at the limit: status %d, want 403 with the limit page", res.status)
	}
	if got := bg.state(t).totalUploads; got != 1 {
		t.Errorf("total_uploads = %d, want 1", got)
	}

	// At the limit the player still sees the uploads and can delete one or end the session
	res = b.get("/upload")
	if res.status != http.StatusOK {
		t.Fatalf("GET /upload at the limit: status %d, want 200", res.status)
	}
	if strings.Contains(res.body, `id="uploadForm"`) || !strings.Contains(res.body, "endSession()") {
		t.Error("at the limit the page should hide the upload form and keep the end-session button")
	}
	if res := b.post("/upload/end-session"); res.status != http.StatusOK {
		t.Errorf("end-session at the limit: status %d, want 200", res.status)
	}
}

func TestUploadLimitHoldsUnderConcurrency(t *testing.T) {
	bg := newBag(t, 3)
	ctx := context.Background()
	registered, err := repository.RegisterPlayer(ctx,
		repository.UploadSession{TokenID: bg.id, SessionNumber: bg.state(t).totalSessions}, "Ada", "Kassel")
	if err != nil || !registered {
		t.Fatalf("register player: registered = %v, err = %v", registered, err)
	}
	session := repository.UploadSession{TokenID: bg.id, SessionNumber: bg.state(t).totalSessions}

	const attempts = 12
	results := make(chan error, attempts)
	for i := 0; i < attempts; i++ {
		go func(deriveNumber int) {
			deriveID, err := repository.GetDeriveIDByNumber(ctx, deriveNumber)
			if err != nil {
				results <- err
				return
			}
			_, err = repository.CreateContribution(ctx, repository.NewContribution{
				Session:      session,
				DeriveID:     deriveID,
				DeriveNumber: deriveNumber,
				ImageURL:     "concurrency-test.webp",
				PlayerName:   "Ada",
			})
			results <- err
		}(20 + i)
	}

	stored := 0
	for i := 0; i < attempts; i++ {
		switch err := <-results; err {
		case nil:
			stored++
		case repository.ErrUploadLimitReached:
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if stored != 3 {
		t.Errorf("%d uploads stored with a limit of 3", stored)
	}
	if got := bg.state(t).totalUploads; got != 3 {
		t.Errorf("total_uploads = %d, want 3", got)
	}
}

func TestAdminDeleteOfAnEarlierSessionKeepsTheCurrentCount(t *testing.T) {
	bg := newBag(t, 10)
	ctx := context.Background()
	store := func(deriveNumber int) int {
		t.Helper()
		deriveID, err := repository.GetDeriveIDByNumber(ctx, deriveNumber)
		if err != nil {
			t.Fatalf("derive %d: %v", deriveNumber, err)
		}
		id, err := repository.CreateContribution(ctx, repository.NewContribution{
			Session:      repository.UploadSession{TokenID: bg.id, SessionNumber: bg.state(t).totalSessions},
			DeriveID:     deriveID,
			DeriveNumber: deriveNumber,
			ImageURL:     "admin-delete-test.webp",
			PlayerName:   "Ada",
		})
		if err != nil {
			t.Fatalf("create contribution: %v", err)
		}
		return id
	}

	earlier := store(30)
	if _, err := repository.ResetToken(ctx, strconv.Itoa(bg.id)); err != nil {
		t.Fatalf("reset: %v", err)
	}
	current := store(31)

	if _, err := repository.DeleteContribution(ctx, earlier, nil); err != nil {
		t.Fatalf("delete earlier contribution: %v", err)
	}
	if got := bg.state(t).totalUploads; got != 1 {
		t.Errorf("total_uploads = %d after deleting an upload of an earlier session, want 1", got)
	}

	if _, err := repository.DeleteContribution(ctx, current, nil); err != nil {
		t.Fatalf("delete current contribution: %v", err)
	}
	if got := bg.state(t).totalUploads; got != 0 {
		t.Errorf("total_uploads = %d after deleting the current session's upload, want 0", got)
	}
}
