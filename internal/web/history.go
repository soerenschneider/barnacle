package web

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/soerenschneider/barnacle/internal/audit"
	"github.com/soerenschneider/barnacle/internal/config"
)

// Kinds of operations recorded in an audit file. Only moves and trash moves can be acted upon.
const (
	kindMoved   = "moved"
	kindTrashed = "trashed"
	kindDeleted = "deleted"
	kindDir     = "dir"
	kindError   = "error"
)

// Status of the file an operation produced.
const (
	statusPresent   = "present"
	statusRelocated = "relocated"
	statusMissing   = "missing"
)

var runIDRegex = regexp.MustCompile(`^\d{8}_\d{6}$`)

var errNotFound = errors.New("not found")

// history is the audit log as read from disk, together with an index to track files across runs.
type history struct {
	runs []run
	// next maps the destination of a move to the destination of a later move of the same file.
	next map[string]string
}

type run struct {
	ID    string
	When  time.Time
	Err   error
	Audit audit.SimpleAudit
}

// runID returns the identifier of an audit file, the timestamp within its file name.
func runID(file string) string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), "audit_"), ".json")
}

func loadHistory(dir string) (*history, error) {
	entries, err := audit.LoadHistory(dir)
	if err != nil {
		return nil, err
	}

	h := &history{next: map[string]string{}}
	for i := range entries {
		e := &entries[i]
		h.runs = append(h.runs, run{ID: runID(e.File), When: e.When(), Err: e.Err, Audit: e.Audit})
	}

	// entries are sorted newest first, so moves of newer runs overwrite older ones
	for i := len(h.runs) - 1; i >= 0; i-- {
		a := &h.runs[i].Audit
		for _, m := range slices.Concat(a.FilesMoved, a.FilesTrashed) {
			h.next[m.From] = m.To
		}
	}
	return h, nil
}

func (h *history) find(id string) (*run, error) {
	if !runIDRegex.MatchString(id) {
		return nil, errNotFound
	}
	for i := range h.runs {
		if h.runs[i].ID == id {
			return &h.runs[i], nil
		}
	}
	return nil, errNotFound
}

// currentLocation follows a file through later runs and corrections and returns where it is now, or an empty string
// if it does not exist anymore.
func (h *history) currentLocation(path string) string {
	seen := map[string]bool{}
	for cur := path; cur != "" && !seen[cur]; cur = h.next[cur] {
		seen[cur] = true
		if exists(cur) {
			return cur
		}
	}
	return ""
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// op is a single operation of a run, prepared for display.
type op struct {
	RunID string
	Kind  string
	Index int
	From  string
	To    string
	// Name is the file name the operation is about.
	Name string
	// Text is the message of an error.
	Text string

	Status string
	// Now is the current location of a relocated file.
	Now string

	CanFix     bool
	CanRestore bool

	// OOB renders the operation as an out-of-band update, for files an action moved along with another one.
	OOB bool
}

// DOMID is a stable identifier of the operation, used as HTML id.
func (o op) DOMID() string {
	return "op-" + o.RunID + "-" + o.Kind + "-" + itoa(o.Index)
}

// URL is the base path of the operation's endpoints.
func (o op) URL() string {
	return "/runs/" + o.RunID + "/" + o.Kind + "/" + itoa(o.Index)
}

// Current is the path the file of the operation is located at now.
func (o op) Current() string {
	if o.Status == statusRelocated {
		return o.Now
	}
	return o.To
}

// ops returns the operations of a run, without their status. See resolve.
func ops(r *run) []op {
	a := &r.Audit
	ret := make([]op, 0, len(a.FilesMoved)+len(a.FilesTrashed)+len(a.FilesDeleted)+len(a.Errors))
	for i, m := range a.FilesMoved {
		ret = append(ret, op{RunID: r.ID, Kind: kindMoved, Index: i, From: m.From, To: m.To, Name: filepath.Base(m.To)})
	}
	for i, m := range a.FilesTrashed {
		ret = append(ret, op{RunID: r.ID, Kind: kindTrashed, Index: i, From: m.From, To: m.To, Name: filepath.Base(m.To)})
	}
	for i, f := range a.FilesDeleted {
		ret = append(ret, op{RunID: r.ID, Kind: kindDeleted, Index: i, From: f, Name: filepath.Base(f)})
	}
	for i, d := range a.DirectoriesCreated {
		ret = append(ret, op{RunID: r.ID, Kind: kindDir, Index: i, To: d, Name: filepath.Base(d)})
	}
	for i, e := range a.Errors {
		ret = append(ret, op{RunID: r.ID, Kind: kindError, Index: i, Text: e})
	}
	return ret
}

// resolve determines where the files of moves are now and which actions they offer. This accesses the filesystem, so
// it is only done for the operations that are shown.
func (s *Server) resolve(h *history, ops []op) []op {
	for i := range ops {
		o := &ops[i]
		if o.Kind != kindMoved && o.Kind != kindTrashed {
			continue
		}

		switch now := h.currentLocation(o.To); now {
		case "":
			o.Status = statusMissing
		case o.To:
			o.Status = statusPresent
		default:
			o.Status = statusRelocated
			o.Now = now
		}

		// Only the run that put the file at its current place offers actions, older entries of a file are history.
		if o.Status == statusPresent && !s.opts.ReadOnly {
			o.CanFix = s.cfg.MoviesBaseDir != "" || s.cfg.TVShowsBaseDir != ""
			o.CanRestore = !exists(o.From) && within(s.cfg.LootDir, o.From)
		}
	}
	return ops
}

func (s *Server) findOp(h *history, id, kind, idx string) (op, error) {
	r, err := h.find(id)
	if err != nil {
		return op{}, err
	}
	i, err := atoi(idx)
	if err != nil {
		return op{}, errNotFound
	}
	all := ops(r)
	for j := range all {
		if all[j].Kind == kind && all[j].Index == i {
			return s.resolve(h, all[j:j+1])[0], nil
		}
	}
	return op{}, errNotFound
}

// within returns true if path is located within dir. An empty dir contains nothing.
func within(dir, path string) bool {
	if dir == "" || path == "" {
		return false
	}
	inside, err := config.IsSubPath(dir, path)
	return err == nil && inside && filepath.Clean(dir) != filepath.Clean(path)
}

// runSummary is a run prepared for the list of runs.
type runSummary struct {
	ID       string
	When     time.Time
	Err      error
	Moved    int
	Trashed  int
	Deleted  int
	Dirs     int
	Errors   int
	Open     bool
	Ops      []op
	Filtered bool
}

func summarize(r *run) runSummary {
	return runSummary{
		ID:      r.ID,
		When:    r.When,
		Err:     r.Err,
		Moved:   len(r.Audit.FilesMoved),
		Trashed: len(r.Audit.FilesTrashed),
		Deleted: len(r.Audit.FilesDeleted),
		Dirs:    len(r.Audit.DirectoriesCreated),
		Errors:  len(r.Audit.Errors),
	}
}

// matches returns true if the query matches any path or message of the operation, ignoring case.
func (o op) matches(q string) bool {
	q = strings.ToLower(q)
	for _, s := range []string{o.From, o.To, o.Text} {
		if strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	return false
}
