package auditbrowser

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/soerenschneider/barnacle/internal/audit"
)

func TestModel_DetailNavigation(t *testing.T) {
	entries := []audit.Entry{
		{File: "/a/audit_20260301_100000.json", Audit: audit.SimpleAudit{FilesMoved: []audit.FileMove{{From: "loot/x.mkv", To: "movies/x.mkv"}}}},
		{File: "/a/audit_20260201_100000.json", Audit: audit.SimpleAudit{FilesDeleted: []string{"trash/y.mkv"}}},
	}

	var m tea.Model = newModel("/a", entries, Options{})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if mm, ok := m.(model); !ok || mm.state != stateDetail {
		t.Fatal("expected detail view after enter")
	}
	if view := m.View().Content; !strings.Contains(view, "x.mkv") {
		t.Errorf("expected moved file in detail view, got:\n%s", view)
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if view := m.View().Content; !strings.Contains(view, "y.mkv") {
		t.Errorf("expected older run after 'n', got:\n%s", view)
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if mm, ok := m.(model); !ok || mm.state != stateList {
		t.Fatal("expected list view after esc")
	}
}

func TestItem_FilterValueContainsPaths(t *testing.T) {
	i := item{entry: audit.Entry{Audit: audit.SimpleAudit{FilesTrashed: []audit.FileMove{{From: "foo.mkv", To: "trash/foo.mkv"}}}}}
	if !strings.Contains(i.FilterValue(), "foo.mkv") {
		t.Error("expected filter value to contain trashed path")
	}
}

func TestGroupMoves(t *testing.T) {
	ms := []audit.FileMove{
		{From: "/loot/show/e1.mkv", To: "/tv/show/s01/e1.mkv"},
		{From: "/loot/movie/m.mkv", To: "/movies/m/m.mkv"},
		{From: "/loot/show/e2.mkv", To: "/tv/show/s01/e2.mkv"},
	}
	groups := groupMoves(ms)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
	if groups[0].fromDir != "/loot/show" || groups[0].toDir != "/tv/show/s01" || len(groups[0].moves) != 2 {
		t.Errorf("unexpected first group: %+v", groups[0])
	}
}

func TestGroupPaths(t *testing.T) {
	groups := groupPaths([]string{"/trash/a", "/other/c", "/trash/b"})
	if len(groups) != 2 || groups[0].dir != "/trash" || len(groups[0].names) != 2 || groups[0].names[1] != "b" {
		t.Errorf("unexpected groups: %+v", groups)
	}
}

func TestRenderEntry_DirShownOnce(t *testing.T) {
	e := audit.Entry{File: "f.json", Audit: audit.SimpleAudit{FilesMoved: []audit.FileMove{
		{From: "/loot/show/e1.mkv", To: "/tv/show/s01/e1.mkv"},
		{From: "/loot/show/e2.mkv", To: "/tv/show/s01/e2.mkv"},
	}}}
	out := renderEntry(e, 120, nil)
	if n := strings.Count(out, "/loot/show"); n != 1 {
		t.Errorf("expected source dir once, got %d times:\n%s", n, out)
	}
	if !strings.Contains(out, "e2.mkv") {
		t.Errorf("expected file name in output:\n%s", out)
	}
}

func TestCommonDir(t *testing.T) {
	tests := []struct {
		dirs []string
		want string
	}{
		{[]string{"/a/b/c", "/a/b/d"}, "/a/b"},
		{[]string{"/a/bc", "/a/bd"}, "/a"},
		{[]string{"/a/b", "/a/b/c"}, "/a/b"},
		{[]string{"/a", "/b"}, "/"},
		{[]string{"tests/movies/x", "tests/movies/y"}, "tests/movies"},
		{[]string{"a/x", "b/y"}, ""},
	}
	for _, tt := range tests {
		if got := commonDir(tt.dirs); got != tt.want {
			t.Errorf("commonDir(%v) = %q, want %q", tt.dirs, got, tt.want)
		}
	}
}

func TestTrimmer(t *testing.T) {
	if tr := newTrimmer([]string{"/loot/a", "/loot/a"}, nil); tr.prefix != "" {
		t.Errorf("expected no trimming for a single distinct dir, got %q", tr.prefix)
	}
	if tr := newTrimmer([]string{"/a", "/b"}, nil); tr.prefix != "" {
		t.Errorf("expected no trimming for root prefix, got %q", tr.prefix)
	}
	tr := newTrimmer([]string{"/home/u/loot/bbb", "/home/u/loot/bbc", "/home/u/loot"}, nil)
	if tr.prefix != "/home/u/loot" {
		t.Fatalf("unexpected prefix %q", tr.prefix)
	}
	if got := tr.rel("/home/u/loot/bbb"); got != "…/bbb" {
		t.Errorf("rel = %q", got)
	}
	if got := tr.rel("/home/u/loot"); got != "…/" {
		t.Errorf("rel of prefix itself = %q", got)
	}
}

func TestRenderEntry_PrefixShownOnce(t *testing.T) {
	e := audit.Entry{File: "f.json", Audit: audit.SimpleAudit{FilesMoved: []audit.FileMove{
		{From: "/home/u/loot/bbb/a.mp4", To: "tests/movies/bbb sunflower/a.mp4"},
		{From: "/home/u/loot/bbc/b.mov", To: "tests/movies/big buck bunny/b.mov"},
	}}}
	out := renderEntry(e, 120, nil)
	if n := strings.Count(out, "/home/u/loot"); n != 1 {
		t.Errorf("expected source prefix once, got %d times:\n%s", n, out)
	}
	if n := strings.Count(out, "tests/movies"); n != 1 {
		t.Errorf("expected destination prefix once, got %d times:\n%s", n, out)
	}
}

func TestAliases_Shorten(t *testing.T) {
	as := newAliases(Options{Dirs: map[string]string{"loot": "/data/loot/"}})
	tests := map[string]string{
		"/data/loot":          "[loot]",
		"/data/loot/show/s01": "[loot]/show/s01",
		"/data/lootbox/x":     "/data/lootbox/x",
		"/media/tv":           "/media/tv",
	}
	for in, want := range tests {
		if got := as.shorten(in); got != want {
			t.Errorf("shorten(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAliases_RelativeLootDir(t *testing.T) {
	as := newAliases(Options{Dirs: map[string]string{"loot": "./tests/loot"}})
	abs, _ := filepath.Abs("tests/loot")
	if got := as.shorten(filepath.Join(abs, "bbb")); got != "[loot]/bbb" {
		t.Errorf("expected absolute path to be aliased, got %q", got)
	}
	if got := as.shorten("tests/loot/bbb"); got != "[loot]/bbb" {
		t.Errorf("expected relative path to be aliased, got %q", got)
	}
}

func TestRenderEntry_LootDirAliased(t *testing.T) {
	e := audit.Entry{File: "f.json", Audit: audit.SimpleAudit{FilesMoved: []audit.FileMove{
		{From: "/data/loot/bbb/a.mp4", To: "/media/movies/bbb/a.mp4"},
		{From: "/data/loot/bbc/b.mov", To: "/media/movies/bbc/b.mov"},
	}}}
	out := renderEntry(e, 120, newAliases(Options{Dirs: map[string]string{"loot": "/data/loot"}}))
	if strings.Contains(out, "/data/loot") {
		t.Errorf("expected loot dir to be aliased:\n%s", out)
	}
	if !strings.Contains(out, "[loot]/bbb") || !strings.Contains(out, "[loot]/bbc") {
		t.Errorf("expected aliased group dirs:\n%s", out)
	}
}

func TestAliases_NestedPrefersMostSpecific(t *testing.T) {
	as := newAliases(Options{Dirs: map[string]string{"loot": "/data/loot", "trash": "/data/loot/.trash", "music": ""}})
	if got := as.shorten("/data/loot/.trash/x"); got != "[trash]/x" {
		t.Errorf("expected trash alias, got %q", got)
	}
	if got := as.shorten("/data/loot/x"); got != "[loot]/x" {
		t.Errorf("expected loot alias, got %q", got)
	}
}

func TestRenderEntry_LibraryDirsAliased(t *testing.T) {
	e := audit.Entry{File: "f.json", Audit: audit.SimpleAudit{FilesMoved: []audit.FileMove{
		{From: "/data/loot/show/e1.mkv", To: "/media/tv/Show/Season 01/e1.mkv"},
		{From: "/data/loot/movie/m.mkv", To: "/media/movies/Movie (2020)/m.mkv"},
	}}}
	as := newAliases(Options{Dirs: map[string]string{"loot": "/data/loot", "movies": "/media/movies", "shows": "/media/tv"}})
	out := renderEntry(e, 120, as)
	for _, want := range []string{"[loot]/show", "[shows]/Show/Season 01", "[movies]/Movie (2020)"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "/media") {
		t.Errorf("expected no common prefix trimming when dirs are aliased:\n%s", out)
	}
}

func TestRenderEntry_PrefixWithinAliasTrimmed(t *testing.T) {
	e := audit.Entry{File: "f.json", Audit: audit.SimpleAudit{FilesMoved: []audit.FileMove{
		{From: "/data/loot/pack/a/e1.mkv", To: "/out/a/e1.mkv"},
		{From: "/data/loot/pack/b/e2.mkv", To: "/out/b/e2.mkv"},
	}}}
	out := renderEntry(e, 120, newAliases(Options{Dirs: map[string]string{"loot": "/data/loot"}}))
	if !strings.Contains(out, "from: [loot]/pack") || !strings.Contains(out, "…/a") {
		t.Errorf("expected aliased prefix line:\n%s", out)
	}
}
