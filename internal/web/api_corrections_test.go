package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/soerenschneider/barnacle/internal/lock"
	"github.com/soerenschneider/barnacle/pkg/api"
)

const opsURL = "/api/v1/audits/" + testRun + "/operations"

func doJSON(t *testing.T, h http.Handler, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var b []byte
	switch v := body.(type) {
	case nil:
	case string:
		b = []byte(v)
	default:
		var err error
		if b, err = json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, bytes.NewReader(b))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// expect checks the status of a response and decodes its body strictly into v, if given.
func expect(t *testing.T, rec *httptest.ResponseRecorder, status int, v any) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("got %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
	if v == nil {
		v = &api.Error{}
	}
	decodeStrict(t, rec.Body.Bytes(), v)
}

func showReclassification(filename string) api.Reclassification {
	return api.Reclassification{Type: api.MediaTypeShow, Title: "Severance", Season: new(2), Filename: filename}
}

func TestAPIOperations(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	var list api.OperationList
	expect(t, doJSON(t, h, http.MethodGet, opsURL, nil), http.StatusOK, &list)
	kinds := make([]string, 0, len(list.Items))
	for _, o := range list.Items {
		kinds = append(kinds, string(o.Kind)+"/"+itoa(o.Index))
	}
	if want := "moved/0 moved/1 trashed/0 deleted/0"; strings.Join(kinds, " ") != want {
		t.Errorf("got %v, want %s", kinds, want)
	}
	mkv := list.Items[0]
	if *mkv.Status != api.OperationStatusPresent || *mkv.Name != "Severance.S02E05.1080p.WEB.mkv" ||
		!slices.Equal(mkv.Actions, []api.CorrectionAction{api.CorrectionActionReclassify, api.CorrectionActionRestore}) {
		t.Errorf("moved file: %+v", mkv)
	}
	if deleted := list.Items[3]; deleted.Status != nil || len(deleted.Actions) != 0 || deleted.To != nil {
		t.Errorf("deleted file: %+v", deleted)
	}

	list = api.OperationList{}
	expect(t, doJSON(t, h, http.MethodGet, opsURL+"?q=.SRT", nil), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Index != 1 {
		t.Errorf("search: %+v", list.Items)
	}

	var o api.Operation
	expect(t, doJSON(t, h, http.MethodGet, opsURL+"/trashed/0", nil), http.StatusOK, &o)
	if o.Kind != api.OperationKindTrashed || *o.From != l.path("loot/The.Bear.S03E01/The.Bear.S03E01.1080p.WEB.mkv") {
		t.Errorf("trashed file: %+v", o)
	}

	for target, status := range map[string]int{
		opsURL + "/moved/9":                                    http.StatusNotFound,
		opsURL + "/dir/0":                                      http.StatusNotFound,
		opsURL + "/moved/-1":                                   http.StatusNotFound,
		opsURL + "/moved/x":                                    http.StatusBadRequest,
		"/api/v1/audits/20200101_000000/operations":            http.StatusNotFound,
		"/api/v1/audits/nope/operations":                       http.StatusNotFound,
		"/api/v1/audits/20200101_000000":                       http.StatusNotFound,
		opsURL + "?q=" + strings.Repeat("x", maxQueryLength+1): http.StatusBadRequest,
	} {
		rec := doJSON(t, h, http.MethodGet, target, nil)
		if rec.Code != status {
			t.Errorf("%s: got %d, want %d: %s", target, rec.Code, status, rec.Body.String())
		}
	}

	var a api.Audit
	expect(t, doJSON(t, h, http.MethodGet, "/api/v1/audits/"+testRun, nil), http.StatusOK, &a)
	if a.Id != testRun || len(a.FilesMoved) != 2 {
		t.Errorf("audit: %+v", a)
	}

	var st api.Stats
	expect(t, doJSON(t, h, http.MethodGet, "/api/v1/stats", nil), http.StatusOK, &st)
	if st != (api.Stats{Audits: 1, Moved: 2, Trashed: 1, Deleted: 1}) {
		t.Errorf("stats: %+v", st)
	}

	var lib api.Library
	expect(t, doJSON(t, h, http.MethodGet, "/api/v1/library", nil), http.StatusOK, &lib)
	if !slices.Equal(lib.Movies, []string{"Severance"}) || !slices.Equal(lib.Shows, []string{"Severance (2022)"}) {
		t.Errorf("library: %+v", lib)
	}
}

func TestAPISuggestAndPreview(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	var sug api.ReclassificationSuggestion
	expect(t, doJSON(t, h, http.MethodGet, opsURL+"/moved/0/reclassification", nil), http.StatusOK, &sug)
	want := api.Reclassification{
		Type: api.MediaTypeShow, Title: "Severance", Season: new(2), Filename: "Severance.S02E05.1080p.WEB.mkv",
	}
	if s := sug.Suggestion; s.Type != want.Type || s.Title != want.Title || *s.Season != 2 || s.Year != nil ||
		s.Filename != want.Filename || !slices.Equal(sug.Types, []api.MediaType{api.MediaTypeMovie, api.MediaTypeShow}) {
		t.Errorf("suggestion: %+v", sug)
	}
	// the deleted file can not be reclassified
	expect(t, doJSON(t, h, http.MethodGet, opsURL+"/deleted/0/reclassification", nil), http.StatusConflict, nil)

	var plan api.ReclassificationPlan
	target := opsURL + "/moved/0/reclassification/preview"
	expect(t, doJSON(t, h, http.MethodPost, target, showReclassification("Severance.S02E05.mkv")), http.StatusOK, &plan)
	if len(plan.Moves) != 2 || !plan.ExistingFolder || plan.Folder != l.path("shows/Severance (2022)") ||
		plan.Moves[0].To != l.path("shows/Severance (2022)/S02/Severance.S02E05.mkv") ||
		plan.Moves[1].To != l.path("shows/Severance (2022)/S02/Severance.S02E05.en.srt") {
		t.Errorf("plan: %+v", plan)
	}
	if !exists(l.path("movies/Severance/Severance.S02E05.1080p.WEB.mkv")) {
		t.Error("a preview must not move files")
	}

	invalid := map[string]api.Reclassification{
		"no season":    {Type: api.MediaTypeShow, Title: "Foo", Filename: "a.mkv"},
		"no title":     {Type: api.MediaTypeMovie, Title: " ", Filename: "a.mkv"},
		"escape":       {Type: api.MediaTypeMovie, Title: "Foo", Filename: "../a.mkv"},
		"invalid type": {Type: "music", Title: "Foo", Filename: "a.mkv"},
	}
	for name, body := range invalid {
		if rec := doJSON(t, h, http.MethodPost, target, body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d %s", name, rec.Code, rec.Body.String())
		}
	}
	expect(t, doJSON(t, h, http.MethodPost, target, "{not json"), http.StatusBadRequest, nil)
}

func TestAPIReclassifyAndRestore(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	var res api.CorrectionResult
	target := opsURL + "/moved/0/reclassify"
	expect(t, doJSON(t, h, http.MethodPost, target, showReclassification("Severance.S02E05.mkv")), http.StatusOK, &res)
	dest := l.path("shows/Severance (2022)/S02/Severance.S02E05.mkv")
	if !exists(dest) || !exists(l.path("shows/Severance (2022)/S02/Severance.S02E05.en.srt")) ||
		exists(l.path("movies/Severance")) {
		t.Error("the files were not moved, or the empty movie folder was not removed")
	}
	if len(res.Moves) != 2 || res.AuditId == nil || *res.Operation.Status != api.OperationStatusRelocated ||
		*res.Operation.CurrentPath != dest || len(res.Operation.Actions) != 0 || len(res.Related) != 1 ||
		*res.Related[0].Status != api.OperationStatusRelocated {
		t.Errorf("result: %+v", res)
	}

	// the correction is an audit of its own, which offers the next corrections
	var ops api.OperationList
	expect(t, doJSON(t, h, http.MethodGet, "/api/v1/audits/"+*res.AuditId+"/operations", nil), http.StatusOK, &ops)
	// both files and the season folder that was created
	if len(ops.Items) != 3 || *ops.Items[0].To != dest || len(ops.Items[0].Actions) == 0 ||
		ops.Items[2].Kind != api.OperationKindDirectoryCreated {
		t.Errorf("correction audit: %+v", ops.Items)
	}
	expect(t, doJSON(t, h, http.MethodPost, target, showReclassification("x.mkv")), http.StatusConflict, nil)

	res = api.CorrectionResult{}
	expect(t, doJSON(t, h, http.MethodPost, opsURL+"/trashed/0/restore", nil), http.StatusOK, &res)
	if !exists(l.path("loot/The.Bear.S03E01/The.Bear.S03E01.1080p.WEB.mkv")) || res.AuditId == nil {
		t.Errorf("not restored: %+v", res)
	}
	expect(t, doJSON(t, h, http.MethodPost, opsURL+"/trashed/0/restore", nil), http.StatusConflict, nil)
	expect(t, doJSON(t, h, http.MethodPost, opsURL+"/moved/7/restore", nil), http.StatusNotFound, nil)
}

func TestAPIRefusesWhileBarnacleRuns(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{})

	lk, err := lock.Acquire(l.cfg.GetLockFile())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lk.Release() })

	var e api.Error
	expect(t, doJSON(t, h, http.MethodPost, opsURL+"/trashed/0/restore", nil), http.StatusConflict, &e)
	if !strings.Contains(e.Error, "running") {
		t.Errorf("unexpected error: %s", e.Error)
	}
}

func TestAPIReadOnly(t *testing.T) {
	l := newTestLibrary(t)
	h := newTestServer(t, l.cfg, Options{ReadOnly: true})

	expect(t, doJSON(t, h, http.MethodGet, opsURL+"/moved/0/reclassification", nil), http.StatusForbidden, nil)
	for _, target := range []string{"/moved/0/reclassification/preview", "/moved/0/reclassify"} {
		expect(t, doJSON(t, h, http.MethodPost, opsURL+target, showReclassification("a.mkv")), http.StatusForbidden, nil)
	}
	expect(t, doJSON(t, h, http.MethodPost, opsURL+"/trashed/0/restore", nil), http.StatusForbidden, nil)

	var o api.Operation
	expect(t, doJSON(t, h, http.MethodGet, opsURL+"/moved/0", nil), http.StatusOK, &o)
	if len(o.Actions) != 0 {
		t.Errorf("a read-only server offers no actions: %v", o.Actions)
	}
	if !exists(l.path("trash/The.Bear.S03E01/The.Bear.S03E01.1080p.WEB.mkv")) {
		t.Error("a read-only server must not move files")
	}
}
