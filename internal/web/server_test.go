package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/soerenschneider/barnacle/internal/audit"
	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/pkg/api"
)

const testRun = "20261128_201500"

type testLibrary struct {
	cfg  *config.Config
	root string
}

func (l testLibrary) path(rel string) string { return filepath.Join(l.root, rel) }

// newTestLibrary creates a library with a show that was wrongly sorted as a movie, together with its subtitle, and a
// show episode that was trashed.
func newTestLibrary(t *testing.T) testLibrary {
	t.Helper()
	l := testLibrary{root: t.TempDir()}
	l.cfg = &config.Config{
		LootDir:          l.path("loot"),
		MoviesBaseDir:    l.path("movies"),
		TVShowsBaseDir:   l.path("shows"),
		TrashDir:         l.path("trash"),
		AuditDir:         l.path("audit"),
		AuditFileEnabled: true,
	}

	files := []string{
		"movies/Severance/Severance.S02E05.1080p.WEB.mkv",
		"movies/Severance/Severance.S02E05.1080p.WEB.en.srt",
		"trash/The.Bear.S03E01/The.Bear.S03E01.1080p.WEB.mkv",
	}
	for _, d := range []string{"loot", "audit", "shows/Severance (2022)/S01"} {
		mustMkdir(t, l.path(d))
	}
	for _, f := range files {
		mustMkdir(t, filepath.Dir(l.path(f)))
		if err := os.WriteFile(l.path(f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	a := audit.NewSimpleAudit()
	a.AddFilesMoved(audit.FileMove{From: l.path("loot/Sev/Severance.S02E05.1080p.WEB.mkv"), To: l.path(files[0])})
	a.AddFilesMoved(audit.FileMove{From: l.path("loot/Sev/English.srt"), To: l.path(files[1])})
	a.AddFilesTrashed(audit.FileMove{From: l.path("loot/The.Bear.S03E01/The.Bear.S03E01.1080p.WEB.mkv"), To: l.path(files[2])})
	a.AddFilesDeleted(l.path("loot/Sev/sample.mkv"))
	if err := a.WriteToFile(l.path("audit/audit_" + testRun + ".json")); err != nil {
		t.Fatal(err)
	}
	return l
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
}

func newTestServer(t *testing.T, cfg *config.Config, opts Options) http.Handler {
	t.Helper()
	srv, err := New(cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler()
}

func do(t *testing.T, h http.Handler, method, target string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func showFix(filename string) url.Values {
	return url.Values{"type": {"show"}, "title": {"Severance"}, "season": {"2"}, "filename": {filename}}
}

func TestIndexAndRun(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	rec := do(t, h, http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="run-`+testRun+`"`) {
		t.Fatalf("index: got %d, run missing", rec.Code)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("missing CSP, got %q", csp)
	}

	rec = do(t, h, http.MethodGet, "/runs/"+testRun, nil)
	body := rec.Body.String()
	for _, want := range []string{"/runs/" + testRun + "/moved/0/fix", "/runs/" + testRun + "/trashed/0/restore", "sample.mkv"} {
		if !strings.Contains(body, want) {
			t.Errorf("run detail does not contain %q", want)
		}
	}

	rec = do(t, h, http.MethodGet, "/results?q=bear", nil)
	if body = rec.Body.String(); !strings.Contains(body, "The.Bear.S03E01") || strings.Contains(body, "English") {
		t.Error("search did not filter operations")
	}
}

func TestNotFound(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})
	for _, target := range []string{
		"/runs/..%2f..%2fetc",
		"/runs/20990101_000000",
		"/runs/" + testRun + "/moved/7",
		"/runs/" + testRun + "/moved/-1",
		"/runs/" + testRun + "/deleted/0/fix",
	} {
		if rec := do(t, h, http.MethodGet, target, nil); rec.Code == http.StatusOK {
			t.Errorf("%s: expected an error, got %d", target, rec.Code)
		}
	}
}

func TestFixFormIsPrefilled(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	body := do(t, h, http.MethodGet, "/runs/"+testRun+"/moved/0/fix", nil).Body.String()
	for _, want := range []string{`value="show" checked`, `name="title" value="Severance"`, `name="season" value="2"`} {
		if !strings.Contains(body, want) {
			t.Errorf("form does not contain %q", want)
		}
	}
}

func TestPreview(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})
	target := "/runs/" + testRun + "/moved/0/preview"

	body := do(t, h, http.MethodPost, target, showFix("Severance.S02E05.1080p.WEB.mkv")).Body.String()
	for _, want := range []string{"Severance (2022)/S02/Severance.S02E05.1080p.WEB.mkv", "Existing folder", "1 related file"} {
		if !strings.Contains(body, want) {
			t.Errorf("preview does not contain %q:\n%s", want, body)
		}
	}

	tests := map[string]url.Values{
		"invalid title":     {"type": {"movie"}, "title": {".."}, "filename": {"a.mkv"}},
		"invalid file name": {"type": {"movie"}, "title": {"Foo"}, "filename": {"../a.mkv"}},
		"enter a season":    {"type": {"show"}, "title": {"Foo"}, "filename": {"a.mkv"}},
		"enter a title":     {"type": {"movie"}, "title": {" "}, "filename": {"a.mkv"}},
	}
	for want, form := range tests {
		if body = do(t, h, http.MethodPost, target, form).Body.String(); !strings.Contains(body, want) {
			t.Errorf("expected %q, got:\n%s", want, body)
		}
	}
}

func TestFix(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	rec := do(t, h, http.MethodPost, "/runs/"+testRun+"/moved/0/fix", showFix("Severance.S02E05.mkv"))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "toast-ok") || !strings.Contains(rec.Body.String(), "Moved since") {
		t.Errorf("unexpected response:\n%s", rec.Body.String())
	}

	// the subtitle is renamed along with the video
	for _, f := range []string{"shows/Severance (2022)/S02/Severance.S02E05.mkv", "shows/Severance (2022)/S02/Severance.S02E05.en.srt"} {
		if !exists(l.path(f)) {
			t.Errorf("%s does not exist", f)
		}
	}
	if exists(l.path("movies/Severance")) {
		t.Error("empty movie dir was not removed")
	}
	if !exists(l.path("movies")) {
		t.Error("library dir was removed")
	}

	// the correction is recorded in a new audit file
	entries, err := audit.LoadHistory(l.cfg.AuditDir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected 2 audit files, got %d (%v)", len(entries), err)
	}
	if got := len(entries[0].Audit.FilesMoved); got != 2 {
		t.Errorf("expected 2 recorded moves, got %d", got)
	}

	// the old entry is history now and can not be acted upon again
	rec = do(t, h, http.MethodPost, "/runs/"+testRun+"/moved/0/fix", showFix("again.mkv"))
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Hx-Retarget") == "" {
		t.Errorf("expected a stale entry to be rejected, got %d", rec.Code)
	}
}

func TestFixRefusesToOverwrite(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	existing := l.path("shows/Severance (2022)/S01/taken.mkv")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"type": {"show"}, "title": {"Severance"}, "season": {"1"}, "filename": {"taken.mkv"}}
	if rec := do(t, h, http.MethodPost, "/runs/"+testRun+"/moved/0/fix", form); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected conflict to be rejected, got %d", rec.Code)
	}
	if data, _ := os.ReadFile(existing); string(data) != "keep" { //nolint:gosec // test file
		t.Error("existing file was overwritten")
	}
}

func TestRestore(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	rec := do(t, h, http.MethodPost, "/runs/"+testRun+"/trashed/0/restore", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if !exists(l.path("loot/The.Bear.S03E01/The.Bear.S03E01.1080p.WEB.mkv")) {
		t.Error("file was not restored")
	}
	if exists(l.path("trash/The.Bear.S03E01")) {
		t.Error("empty trash dir was not removed")
	}
}

func TestReadOnly(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{ReadOnly: true})

	if body := do(t, h, http.MethodGet, "/runs/"+testRun, nil).Body.String(); strings.Contains(body, "/fix") {
		t.Error("read-only UI offers corrections")
	}
	if rec := do(t, h, http.MethodPost, "/runs/"+testRun+"/trashed/0/restore", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected read-only to reject actions, got %d", rec.Code)
	}
	if !exists(l.path("trash/The.Bear.S03E01/The.Bear.S03E01.1080p.WEB.mkv")) {
		t.Error("file was moved in read-only mode")
	}
}

func TestRequestProtection(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{LoopbackOnly: true})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/runs/"+testRun+"/trashed/0/restore", http.NoBody)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-site request: expected 403, got %d", rec.Code)
	}

	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	req.Host = "attacker.example:8080"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("foreign host: expected 403, got %d", rec.Code)
	}
}

func TestIsLoopbackHost(t *testing.T) {
	tests := map[string]bool{
		"localhost":        true,
		"LOCALHOST:8080":   true,
		"127.0.0.1:8080":   true,
		"127.1.2.3":        true,
		"[::1]:8080":       true,
		"::1":              true,
		"0.0.0.0:8080":     false,
		"192.168.1.2:8080": false,
		"example.com":      false,
		"localhost.evil":   false,
	}
	for host, want := range tests {
		if got := IsLoopbackHost(host); got != want {
			t.Errorf("IsLoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestShorten(t *testing.T) {
	as := newAliases(map[string]string{"movies": "/srv/media/movies", "trash": "/srv/media/movies/.trash", "none": ""})
	tests := map[string]shortPath{
		"/srv/media/movies/X (2020)":   {Label: "movies", Rest: "X (2020)"},
		"/srv/media/movies/.trash/a":   {Label: "trash", Rest: "a"},
		"/srv/media/movies":            {Label: "movies"},
		"/srv/media/moviesextra/a.mkv": {Rest: "/srv/media/moviesextra/a.mkv"},
	}
	for path, want := range tests {
		got := as.shorten(path)
		if got.Label != want.Label || got.Rest != want.Rest {
			t.Errorf("shorten(%q) = %+v, want %+v", path, got, want)
		}
	}
}

func TestAuditFileNamesDoNotCollide(t *testing.T) {
	l := newTestLibrary(t)
	srv, err := New(l.cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}

	a := audit.NewSimpleAudit()
	a.AddFilesMoved(audit.FileMove{From: "a", To: "b"})
	first, err := srv.writeAudit(a)
	if err != nil {
		t.Fatal(err)
	}
	second, err := srv.writeAudit(a)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("audit file %s was overwritten", first)
	}

	var parsed audit.SimpleAudit
	data, _ := os.ReadFile(second) //nolint:gosec // test file
	// the fixture of the test library has no seq, so the corrections are the first ones to get one
	if err = json.Unmarshal(data, &parsed); err != nil || len(parsed.FilesMoved) != 1 || parsed.Seq != 2 {
		t.Errorf("unexpected audit file content: %s", data)
	}
}

func TestNormalizeBasePath(t *testing.T) {
	valid := map[string]string{"": "", "/": "", "/barnacle": "/barnacle", "/barnacle/": "/barnacle", "/a/b-c.d": "/a/b-c.d"}
	for in, want := range valid {
		if got, err := normalizeBasePath(in); err != nil || got != want {
			t.Errorf("normalizeBasePath(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"barnacle", "/a/../b", "/a//b", "/a b", `/"><script>`, "/runs", "/static/x", "/a?b"} {
		if _, err := normalizeBasePath(in); err == nil {
			t.Errorf("normalizeBasePath(%q) should fail", in)
		}
	}
}

func TestBasePath(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{BasePath: "/barnacle/"})

	body := do(t, h, http.MethodGet, "/barnacle/", nil).Body.String()
	for _, want := range []string{
		`href="/barnacle/static/app.css"`,
		`src="/barnacle/static/htmx.min.js"`,
		`hx-get="/barnacle/results"`,
		`hx-get="/barnacle/runs/` + testRun + `"`,
		`action="/barnacle/"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index does not contain %q", want)
		}
	}
	if strings.Contains(body, `"/static/`) || strings.Contains(body, `hx-get="/runs/`) {
		t.Error("index contains URLs without base path")
	}

	body = do(t, h, http.MethodGet, "/barnacle/runs/"+testRun, nil).Body.String()
	if !strings.Contains(body, `hx-get="/barnacle/runs/`+testRun+`/moved/0/fix"`) {
		t.Error("operation URLs lack the base path")
	}

	// a proxy may or may not strip the prefix
	for _, target := range []string{"/barnacle/static/app.css", "/static/app.css", "/barnacle/runs/" + testRun, "/runs/" + testRun} {
		if rec := do(t, h, http.MethodGet, target, nil); rec.Code != http.StatusOK {
			t.Errorf("%s: got %d", target, rec.Code)
		}
	}

	rec := do(t, h, http.MethodGet, "/barnacle?q=bear", nil)
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/barnacle/?q=bear" {
		t.Errorf("expected redirect to /barnacle/?q=bear, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/barnacle/results?q=bear", http.NoBody)
	req.Header.Set("Hx-Request", "true")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Hx-Replace-Url"); got != "/barnacle/?q=bear" {
		t.Errorf("unexpected Hx-Replace-Url %q", got)
	}

	// actions work through the prefix
	if rec = do(t, h, http.MethodPost, "/barnacle/runs/"+testRun+"/trashed/0/restore", nil); rec.Code != http.StatusOK {
		t.Errorf("restore through base path: got %d", rec.Code)
	}

	if _, err := New(l.cfg, Options{BasePath: "/runs"}); err == nil {
		t.Error("expected a colliding base path to be rejected")
	}
}

func TestAllowedHosts(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{LoopbackOnly: true, AllowedHosts: []string{"Media.Example.com"}})

	for host, want := range map[string]int{
		"media.example.com":      http.StatusOK,
		"MEDIA.example.com:443":  http.StatusOK,
		"localhost:8080":         http.StatusOK,
		"":                       http.StatusOK,
		"evil.example.com":       http.StatusForbidden,
		"media.example.com.evil": http.StatusForbidden,
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("host %q: got %d, want %d", host, rec.Code, want)
		}
	}
}

// TestAllowedHostsTrustOrigin covers proxies that rewrite the Host header when the browser does not send
// Sec-Fetch-Site, e.g. on plain HTTP.
func TestAllowedHostsTrustOrigin(t *testing.T) {
	post := func(h http.Handler) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/runs/"+testRun+"/trashed/0/restore", http.NoBody)
		req.Host = "127.0.0.1:8080"
		req.Header.Set("Origin", "http://media.example.com:8443")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	l := newTestLibrary(t)
	if code := post(newTestServer(t, l.cfg, Options{LoopbackOnly: true})); code != http.StatusForbidden {
		t.Errorf("unknown origin: expected 403, got %d", code)
	}
	opts := Options{LoopbackOnly: true, AllowedHosts: []string{"media.example.com:8443"}}
	if code := post(newTestServer(t, l.cfg, opts)); code != http.StatusOK {
		t.Errorf("allowed origin: expected 200, got %d", code)
	}

	for _, invalid := range []string{"https://media.example.com", "media.example.com/x", "user@media.example.com"} {
		if _, err := New(l.cfg, Options{AllowedHosts: []string{invalid}}); err == nil {
			t.Errorf("expected allowed host %q to be rejected", invalid)
		}
	}
}

func TestHealth(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{ReadOnly: true, BasePath: "/barnacle"})

	for _, target := range []string{"/healthz", "/barnacle/healthz"} {
		rec := do(t, h, http.MethodGet, target, nil)
		var got api.Health
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Status != api.HealthStatusOk ||
			!got.ReadOnly {
			t.Errorf("%s: got %d %s", target, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: health must not be cached", target)
		}
	}
	if rec := do(t, h, http.MethodHead, "/healthz", nil); rec.Code != http.StatusOK {
		t.Errorf("HEAD: got %d", rec.Code)
	}

	l.cfg.AuditDir = l.path("missing")
	rec := do(t, h, http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), l.root) {
		t.Errorf("unreadable audit dir: got %d %s", rec.Code, rec.Body.String())
	}
	if _, err := New(l.cfg, Options{BasePath: "/healthz"}); err == nil {
		t.Error("expected base path /healthz to be rejected")
	}
}
