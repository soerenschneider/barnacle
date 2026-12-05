package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/soerenschneider/barnacle/internal/audit"
	"github.com/soerenschneider/barnacle/internal/web/apiserver"
	"github.com/soerenschneider/barnacle/pkg/api"
)

// decodeStrict decodes JSON and fails on fields the generated types do not know.
func decodeStrict(t *testing.T, data []byte, v any) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("could not decode %s: %v", data, err)
	}
}

// localTime returns a time in the local time zone, which audit file names and the year and month filters use.
func localTime(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.Local) //nolint:gosmopolitan // see above
}

// writeAudit writes an audit file with a fixed timestamp, so filters do not depend on the current date.
func writeAudit(t *testing.T, l testLibrary, id string, when time.Time, a *audit.SimpleAudit) {
	t.Helper()
	a.Timestamp = when
	if err := a.WriteToFile(l.path("audit/audit_" + id + ".json")); err != nil {
		t.Fatal(err)
	}
}

func TestListAudits(t *testing.T) {
	l := newTestLibrary(t)
	fixture := l.path("audit/audit_" + testRun + ".json")
	data, err := os.ReadFile(fixture) //nolint:gosec // G304: a file in the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	var a audit.SimpleAudit
	if err = json.Unmarshal(data, &a); err != nil {
		t.Fatal(err)
	}
	writeAudit(t, l, testRun, localTime(2026, 11, 28, 20, 15), &a)
	writeAudit(t, l, "20261115_100000", localTime(2026, 11, 15, 10, 0), audit.NewSimpleAudit())
	writeAudit(t, l, "20251231_230000", localTime(2025, 12, 31, 23, 0), audit.NewSimpleAudit())
	// unparsable, its time comes from the file name
	if err = os.WriteFile(l.path("audit/audit_20261129_080000.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newTestServer(t, l.cfg, Options{BasePath: "/barnacle"})

	list := func(t *testing.T, target string) api.AuditList {
		t.Helper()
		rec := do(t, h, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" ||
			rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: got %d %v %s", target, rec.Code, rec.Header(), rec.Body.String())
		}
		var got api.AuditList
		decodeStrict(t, rec.Body.Bytes(), &got)
		return got
	}
	ids := func(l api.AuditList) string {
		ret := make([]string, 0, len(l.Items))
		for _, a := range l.Items {
			ret = append(ret, a.Id)
		}
		return strings.Join(ret, " ")
	}

	got := list(t, "/barnacle/api/v1/audits")
	if want := "20261129_080000 " + testRun + " 20261115_100000 20251231_230000"; ids(got) != want ||
		got.Total != 4 || got.Limit != defaultAPILimit || got.Offset != 0 {
		t.Fatalf("got %s (%d/%d/%d), want %s newest first", ids(got), got.Total, got.Limit, got.Offset, want)
	}

	broken := got.Items[0]
	if broken.Error == nil || broken.Timestamp == nil || len(broken.FilesMoved) != 0 {
		t.Errorf("broken audit: %+v", broken)
	}
	run := got.Items[1]
	wantMoves := []api.FileMove{
		{From: l.path("loot/Sev/Severance.S02E05.1080p.WEB.mkv"), To: l.path("movies/Severance/Severance.S02E05.1080p.WEB.mkv")},
		{From: l.path("loot/Sev/English.srt"), To: l.path("movies/Severance/Severance.S02E05.1080p.WEB.en.srt")},
	}
	if !slices.Equal(run.FilesMoved, wantMoves) || len(run.FilesTrashed) != 1 ||
		!slices.Equal(run.FilesDeleted, []string{l.path("loot/Sev/sample.mkv")}) || run.Error != nil ||
		!run.Timestamp.Equal(localTime(2026, 11, 28, 20, 15)) {
		t.Errorf("audit: %+v", run)
	}
	// empty operations are arrays, not null
	rec := do(t, h, http.MethodGet, "/api/v1/audits?year=2025", nil)
	if !strings.Contains(rec.Body.String(), `"files_moved":[]`) {
		t.Errorf("empty operations must be arrays: %s", rec.Body.String())
	}

	for target, want := range map[string]string{
		"/api/v1/audits?year=2025":                  "20251231_230000",
		"/api/v1/audits?year=2026&month=11":         "20261129_080000 " + testRun + " 20261115_100000",
		"/api/v1/audits?year=2026&month=12":         "",
		"/api/v1/audits?year=2026&month=11&limit=1": "20261129_080000",
		"/api/v1/audits?year=2026&offset=1&limit=1": testRun,
		"/api/v1/audits?offset=10":                  "",
	} {
		if page := list(t, target); ids(page) != want {
			t.Errorf("%s: got %q, want %q", target, ids(page), want)
		}
	}
	if page := list(t, "/api/v1/audits?year=2026&limit=1"); page.Total != 3 {
		t.Errorf("total must count all matching audits, got %d", page.Total)
	}

	// out of bounds, inconsistent, and values the generated binding rejects
	for _, q := range []string{
		"since=-1", "since=x", "limit=0", "limit=1001", "offset=-1", "year=1969", "month=13", "month=0&year=2026", "month=11",
		"limit=x", "year=twenty", "offset=99999999999",
	} {
		rec = do(t, h, http.MethodGet, "/api/v1/audits?"+q, nil)
		var e api.Error
		decodeStrict(t, rec.Body.Bytes(), &e)
		if rec.Code != http.StatusBadRequest || e.Error == "" ||
			rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%s: got %d %s", q, rec.Code, rec.Body.String())
		}
	}

	l.cfg.AuditDir = l.path("missing")
	rec = do(t, h, http.MethodGet, "/api/v1/audits", nil)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), l.root) {
		t.Errorf("unreadable audit dir: got %d %s", rec.Code, rec.Body.String())
	}
}

type specServer struct {
	URL string `yaml:"url"`
}

type specServers struct {
	Servers []specServer `yaml:"servers"`
}

func TestOpenAPISpecIsServed(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{BasePath: "/barnacle"})

	rec := do(t, h, http.MethodGet, "/barnacle/api/openapi.yaml", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/yaml" ||
		!bytes.Equal(rec.Body.Bytes(), apiserver.Spec) {
		t.Fatalf("got %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	var s specServers
	if err := yaml.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	// relative to /barnacle/api/openapi.yaml, so it resolves to the base path
	if len(s.Servers) != 1 || s.Servers[0].URL != ".." {
		t.Errorf("unexpected servers: %+v", s.Servers)
	}
}

func TestListAuditsSince(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	// the fixture of the test library was written by an older version, without seq
	ids := map[int64]string{}
	for i := range 3 {
		a := audit.NewSimpleAudit()
		a.AddFilesMoved(audit.FileMove{From: "a", To: "b"})
		// the clock went backwards, seq still orders the audits
		a.Timestamp = localTime(2026, 11, 30-i, 12, 0)
		file, err := a.Write(l.cfg.AuditDir)
		if err != nil {
			t.Fatal(err)
		}
		ids[a.Seq] = runID(file)
	}
	if err := os.WriteFile(l.path("audit/audit_20261201_080000.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	for since, want := range map[string][]string{
		"0": {ids[3], ids[2], ids[1]},
		"1": {ids[3], ids[2]},
		"3": {},
		"9": {},
	} {
		rec := do(t, h, http.MethodGet, "/api/v1/audits?since="+since, nil)
		var got api.AuditList
		decodeStrict(t, rec.Body.Bytes(), &got)
		gotIDs := make([]string, 0, len(got.Items))
		for _, a := range got.Items {
			gotIDs = append(gotIDs, a.Id)
		}
		if rec.Code != http.StatusOK || !slices.Equal(gotIDs, want) || got.Total != len(want) {
			t.Errorf("since=%s: got %d %v (total %d), want %v", since, rec.Code, gotIDs, got.Total, want)
		}
	}

	// how a replica polls: the first item has the highest seq
	rec := do(t, h, http.MethodGet, "/api/v1/audits?since=1&limit=1", nil)
	var got api.AuditList
	decodeStrict(t, rec.Body.Bytes(), &got)
	if got.Total != 2 || len(got.Items) != 1 || got.Items[0].Seq == nil || *got.Items[0].Seq != 3 {
		t.Errorf("got %+v", got)
	}
}
