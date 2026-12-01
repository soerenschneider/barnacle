package web

import (
	"cmp"
	"fmt"
	"html/template"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type alias struct {
	label string
	dir   string
}

// aliases replace well-known directories, such as the loot dir, with a short label.
type aliases []alias

func newAliases(dirs map[string]string) aliases {
	var as aliases
	for label, dir := range dirs {
		if dir == "" {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		as = append(as, alias{label: label, dir: filepath.Clean(dir)})
	}
	// longest first, so nested dirs (e.g. a trash dir inside the library) win
	slices.SortFunc(as, func(a, b alias) int {
		return cmp.Or(cmp.Compare(len(b.dir), len(a.dir)), cmp.Compare(a.label, b.label))
	})
	return as
}

// shortPath is a path split into an optional alias label and the remainder.
type shortPath struct {
	Label string
	Rest  string
	Full  string
}

func (as aliases) shorten(path string) shortPath {
	if path == "" {
		return shortPath{}
	}
	abs := path
	if a, err := filepath.Abs(path); err == nil {
		abs = a
	}
	for _, a := range as {
		rel, err := filepath.Rel(a.dir, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		if rel == "." {
			rel = ""
		}
		return shortPath{Label: a.label, Rest: rel, Full: path}
	}
	return shortPath{Rest: path, Full: path}
}

var templateFuncs = template.FuncMap{
	"dir":  filepath.Dir,
	"base": filepath.Base,
	"ago":  ago,
	"date": func(t time.Time) string {
		if t.IsZero() {
			return "unknown date"
		}
		return t.Local().Format("Mon, Jan 2 2006") //nolint:gosmopolitan // the UI shows times in the user's time zone
	},
	"clock": func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.Local().Format(time.TimeOnly) //nolint:gosmopolitan // the UI shows times in the user's time zone
	},
	"iso": func(t time.Time) string { return t.Format(time.RFC3339) },
	"plural": func(n int, singular, plural string) string {
		if n == 1 {
			return singular
		}
		return plural
	},
}

func ago(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	const (
		day   = 24 * time.Hour
		week  = 7 * day
		month = 30 * day
		year  = 365 * day
	)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < day:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d < week:
		return fmt.Sprintf("%dd ago", int(d/day))
	case d < month:
		return fmt.Sprintf("%dw ago", int(d/week))
	case d < year:
		return fmt.Sprintf("%dmo ago", int(d/month))
	default:
		return fmt.Sprintf("%dy ago", int(d/year))
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func atoi(s string) (int, error) {
	i, err := strconv.Atoi(s)
	if err != nil || i < 0 {
		return 0, fmt.Errorf("invalid index %q", s)
	}
	return i, nil
}
