package web

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"go.uber.org/multierr"

	"github.com/soerenschneider/barnacle/internal"
	"github.com/soerenschneider/barnacle/internal/audit"
	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/lock"
	"github.com/soerenschneider/barnacle/internal/model"
)

var (
	errReadOnly = errors.New("barnacle serve is running read-only")
	errAuditDir = errors.New("can not read audit dir")
)

// invalidError is a correction the user has to change, e.g. a show without season.
type invalidError struct{ msg string }

func (e *invalidError) Error() string { return e.msg }

func invalid(format string, a ...any) error { return &invalidError{msg: fmt.Sprintf(format, a...)} }

// conflictError is a correction that is not possible in the current state, e.g. as the destination exists.
type conflictError struct{ msg string }

func (e *conflictError) Error() string { return e.msg }

func conflict(format string, a ...any) error { return &conflictError{msg: fmt.Sprintf(format, a...)} }

// maxAuditFileAttempts limits the search for an unused audit file name, as names only have a resolution of seconds.
const maxAuditFileAttempts = 60

// fixPlan describes the moves that correct a file, including files that belong to it such as subtitles.
type fixPlan struct {
	Moves []audit.FileMove
	// Folder is the movie or show directory the file is moved to.
	Folder string
	// Existing is true if Folder already exists in the library.
	Existing bool

	related []op
}

// Main is the move of the file the correction was requested for.
func (p *fixPlan) Main() audit.FileMove { return p.Moves[0] }

// Companions are the moves of files that belong to the main file.
func (p *fixPlan) Companions() []audit.FileMove { return p.Moves[1:] }

func (s *Server) planFix(h *history, o op, req fixRequest) (*fixPlan, error) {
	if !o.CanFix {
		return nil, conflict("this file can not be corrected")
	}

	baseDir := s.cfg.MoviesBaseDir
	if req.mediaType() == model.MediaTypeShows {
		baseDir = s.cfg.TVShowsBaseDir
	}
	switch {
	case baseDir == "":
		return nil, invalid("no library directory configured for %s", req.mediaType())
	case req.Title == "":
		return nil, invalid("enter a title")
	case req.mediaType() == model.MediaTypeShows && req.Season <= 0:
		return nil, invalid("enter a season")
	}
	if err := validateFileName(req.FileName); err != nil {
		return nil, err
	}

	fileInfo := &model.FileInfo{
		Name:             req.FileName,
		FullPath:         o.To,
		GuessedMediaType: req.mediaType(),
		Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
			Title:  req.Title,
			Year:   req.Year,
			Season: req.Season,
		}},
	}
	dest, err := internal.ComputeDestination(s.cfg, fileInfo)
	if err != nil {
		return nil, invalid("could not compute destination: %v", err)
	}

	folder := filepath.Dir(dest)
	if req.mediaType() == model.MediaTypeShows {
		folder = filepath.Dir(folder)
	}
	// the title ends up as a directory name, it must not escape the library
	if filepath.Dir(folder) != filepath.Clean(baseDir) || !within(baseDir, dest) {
		return nil, invalid("invalid title")
	}

	plan := &fixPlan{
		Moves:    []audit.FileMove{{From: o.To, To: dest}},
		Folder:   folder,
		Existing: exists(folder),
	}

	oldStem := stem(o.Name)
	newStem := stem(req.FileName)
	plan.related = s.companions(h, o)
	for i := range plan.related {
		c := &plan.related[i]
		name := newStem + strings.TrimPrefix(c.Name, oldStem)
		plan.Moves = append(plan.Moves, audit.FileMove{From: c.To, To: filepath.Join(filepath.Dir(dest), name)})
	}

	if err = checkMoves(plan.Moves); err != nil {
		return nil, err
	}
	return plan, nil
}

func fixMessage(plan *fixPlan) string {
	return "Moved to “" + filepath.Base(plan.Folder) + "”"
}

func (s *Server) planRestore(h *history, o op) ([]audit.FileMove, []op, error) {
	if !o.CanRestore {
		return nil, nil, conflict("this file can not be returned to the loot dir")
	}

	moves := []audit.FileMove{{From: o.To, To: o.From}}
	related := slices.DeleteFunc(s.companions(h, o), func(c op) bool { return !c.CanRestore })
	for i := range related {
		moves = append(moves, audit.FileMove{From: related[i].To, To: related[i].From})
	}
	return moves, related, checkMoves(moves)
}

// companions returns the files that were moved by the same run into the same directory as the file of o and that
// share its name, such as subtitles that barnacle renamed to match their video.
func (s *Server) companions(h *history, o op) []op {
	r, err := h.find(o.RunID)
	if err != nil {
		return nil
	}

	prefix := stem(o.Name) + "."
	var ret []op
	all := ops(r)
	for i := range all {
		c := &all[i]
		if c.Kind == o.Kind && c.Index != o.Index && filepath.Dir(c.To) == filepath.Dir(o.To) &&
			strings.HasPrefix(c.Name, prefix) {
			ret = append(ret, *c)
		}
	}
	return slices.DeleteFunc(s.resolve(h, ret), func(c op) bool { return c.Status != statusPresent })
}

func checkMoves(moves []audit.FileMove) error {
	seen := map[string]bool{}
	for _, m := range moves {
		if m.From == m.To {
			return conflict("the file is already located there")
		}
		if seen[m.To] {
			return conflict("two files would be moved to %s", m.To)
		}
		seen[m.To] = true
		if exists(m.To) {
			return conflict("%s already exists", m.To)
		}
	}
	return nil
}

func validateFileName(name string) error {
	switch {
	case name == "":
		return invalid("enter a file name")
	case name == "." || name == "..", strings.ContainsAny(name, `/\`), strings.ContainsRune(name, 0):
		return invalid("invalid file name")
	}
	return nil
}

func stem(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

type actionResult struct {
	Message   string
	AuditFile string
	Moves     []audit.FileMove
	// Related are the operations of files that were moved along.
	Related []op
}

// execute performs the moves and records them in a new audit file. The first move is the one the action was requested
// for; if it fails, nothing else is moved. The operations of the files moved along are passed as related.
func (s *Server) execute(moves []audit.FileMove, related []op, message string) (*actionResult, error) {
	auditLog := audit.NewSimpleAudit()

	var errs error
	for i, m := range moves {
		createdDir, err := internal.Relocate(m.From, m.To)
		if createdDir != "" {
			auditLog.AddDirCreated(createdDir)
		}
		if err != nil {
			err = fmt.Errorf("failed to move %s to %s: %w", m.From, m.To, err)
			auditLog.AddError(err)
			errs = multierr.Append(errs, err)
			if i == 0 {
				break
			}
			continue
		}
		log.Info().Str("from", m.From).Str("to", m.To).Msg("Moved file")
		auditLog.AddFilesMoved(m)
		s.removeEmptyParents(m.From)
	}

	file, auditErr := s.writeAudit(auditLog)
	if auditErr != nil {
		log.Error().Err(auditErr).Msg("Could not write audit file")
		errs = multierr.Append(errs, fmt.Errorf("could not write audit file: %w", auditErr))
	}

	if errs != nil {
		return nil, errs
	}
	if n := len(moves) - 1; n > 0 {
		files := "files"
		if n == 1 {
			files = "file"
		}
		message += fmt.Sprintf(" (with %d related %s)", n, files)
	}
	return &actionResult{Message: message, AuditFile: file, Moves: moves, Related: related}, nil
}

func (s *Server) writeAudit(a *audit.SimpleAudit) (string, error) {
	if !s.cfg.AuditFileEnabled || (a.IsEmpty() && len(a.Errors) == 0) {
		return "", nil
	}

	t := a.Timestamp
	for range maxAuditFileAttempts {
		file := filepath.Join(s.cfg.AuditDir, fmt.Sprintf("audit_%s.json", t.Format(config.AuditLogFormat)))
		if !exists(file) {
			return file, a.WriteToFile(file)
		}
		t = t.Add(time.Second)
	}
	return "", errors.New("could not find an unused audit file name")
}

// removeEmptyParents removes the directories that became empty by moving file away, e.g. a wrongly created movie
// directory. It never removes a configured directory or anything outside of one.
func (s *Server) removeEmptyParents(file string) {
	var root string
	for _, dir := range []string{
		s.cfg.LootDir, s.cfg.MoviesBaseDir, s.cfg.TVShowsBaseDir, s.cfg.MusicBaseDir, s.cfg.EbooksBaseDir, s.cfg.TrashDir,
	} {
		// the longest match wins, e.g. a trash dir located within the library
		if within(dir, file) && len(dir) > len(root) {
			root = dir
		}
	}

	for dir := filepath.Dir(file); within(root, dir); dir = filepath.Dir(dir) {
		// fails for directories that are not empty, which ends the cleanup
		if err := os.Remove(dir); err != nil {
			return
		}
		log.Info().Str("dir", dir).Msg("Removed empty directory")
	}
}

// perform runs a correction of an operation, for the web UI and the API alike. Corrections are serialized with each
// other and with runs of barnacle, and the operation is looked up after acquiring the lock, so the action sees the
// current state of the file.
func (s *Server) perform(
	runID, kind, idx string, action func(*history, op) (*actionResult, error),
) (op, *actionResult, error) {
	if s.opts.ReadOnly {
		return op{}, nil, errReadOnly
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	unlock, err := s.acquireLock()
	if err != nil {
		return op{}, nil, err
	}
	defer unlock()

	h, err := s.history()
	if err != nil {
		return op{}, nil, err
	}
	o, err := s.findOp(h, runID, kind, idx)
	if err != nil {
		return op{}, nil, err
	}
	if !o.CanFix && !o.CanRestore {
		return o, nil, conflict("the file was moved or removed since, it can not be corrected anymore")
	}

	res, err := action(h, o)
	if err != nil {
		log.Warn().Err(err).Str("file", o.To).Msg("Correction failed")
		return o, nil, err
	}
	return o, res, nil
}

// refreshed returns the operation and the operations of the files moved along with it as they are after a correction,
// and the run that recorded the correction, if any.
func (s *Server) refreshed(o op, res *actionResult) (op, []op, *run) {
	h, err := s.history()
	if err != nil {
		return o, res.Related, nil
	}
	if updated, findErr := s.findOp(h, o.RunID, o.Kind, itoa(o.Index)); findErr == nil {
		o = updated
	}
	related := make([]op, 0, len(res.Related))
	for i := range res.Related {
		rel := &res.Related[i]
		if updated, findErr := s.findOp(h, rel.RunID, rel.Kind, itoa(rel.Index)); findErr == nil {
			related = append(related, updated)
		}
	}
	var correction *run
	if res.AuditFile != "" {
		correction, _ = h.find(runID(res.AuditFile))
	}
	return o, related, correction
}

// history loads the audit log. The error does not reveal the path of the audit dir.
func (s *Server) history() (*history, error) {
	h, err := loadHistory(s.cfg.AuditDir)
	if err != nil {
		log.Error().Err(err).Msg("Could not read audit dir")
		return nil, errAuditDir
	}
	return h, nil
}

// acquireLock prevents corrections while barnacle runs, so a run never sees half-corrected files.
func (s *Server) acquireLock() (func(), error) {
	l, err := lock.Acquire(s.cfg.GetLockFile())
	if err != nil {
		if errors.Is(err, lock.ErrLocked) {
			return nil, conflict("barnacle is running right now, try again in a moment")
		}
		return nil, err
	}
	return func() {
		if releaseErr := l.Release(); releaseErr != nil {
			log.Warn().Err(releaseErr).Msg("Could not release lock")
		}
	}, nil
}

// getLibraryItems returns the names of the directories within a library, e.g. all shows.
func getLibraryItems(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var ret []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			ret = append(ret, e.Name())
		}
	}
	slices.Sort(ret)
	return ret, nil
}
