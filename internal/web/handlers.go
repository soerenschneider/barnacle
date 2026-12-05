package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/media"
	"github.com/soerenschneider/barnacle/internal/model"
)

const pageSize = 25

type stats struct {
	Runs    int
	Moved   int
	Trashed int
	Deleted int
	Errors  int
}

type pageData struct {
	Query      string
	Stats      stats
	Runs       []runSummary
	NextOffset int
	ReadOnly   bool
	DryRun     bool
	AuditDir   string
	Error      string
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data := s.results(r)
	s.render(w, http.StatusOK, "page", data)
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	data := s.results(r)
	if r.Header.Get("Hx-Request") == "true" && r.URL.Query().Get("offset") == "" {
		target := s.basePath + "/"
		if data.Query != "" {
			target += "?q=" + url.QueryEscape(data.Query)
		}
		w.Header().Set("Hx-Replace-Url", target)
	}
	name := "results"
	if r.URL.Query().Get("offset") != "" {
		name = "run-list"
	}
	s.render(w, http.StatusOK, name, data)
}

func (s *Server) results(r *http.Request) pageData {
	data := pageData{
		Query:    strings.TrimSpace(r.URL.Query().Get("q")),
		ReadOnly: s.opts.ReadOnly,
		DryRun:   s.cfg.DryRun,
		AuditDir: s.cfg.AuditDir,
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	offset = max(offset, 0)

	h, err := loadHistory(s.cfg.AuditDir)
	if err != nil {
		data.Error = err.Error()
		return data
	}

	data.Stats = h.stats()
	var matching []runSummary
	for i := range h.runs {
		run := &h.runs[i]
		sum := summarize(run)
		if data.Query != "" {
			if !anyMatch(ops(run), data.Query) {
				continue
			}
			sum.Open = true
			sum.Filtered = true
		}
		matching = append(matching, sum)
	}

	end := min(offset+pageSize, len(matching))
	if offset < end {
		data.Runs = matching[offset:end]
	}
	if end < len(matching) {
		data.NextOffset = end
	}

	// only the shown runs need their operations, which requires checking the filesystem
	if data.Query != "" {
		for i := range data.Runs {
			run, _ := h.find(data.Runs[i].ID)
			matching := slices.DeleteFunc(ops(run), func(o op) bool { return !o.matches(data.Query) })
			data.Runs[i].Ops = s.resolve(h, matching)
		}
	}
	return data
}

// stats returns the totals across all runs.
func (h *history) stats() stats {
	var ret stats
	for i := range h.runs {
		a := &h.runs[i].Audit
		ret.Runs++
		ret.Moved += len(a.FilesMoved)
		ret.Trashed += len(a.FilesTrashed)
		ret.Deleted += len(a.FilesDeleted)
		ret.Errors += len(a.Errors)
	}
	return ret
}

func anyMatch(ops []op, q string) bool {
	return slices.ContainsFunc(ops, func(o op) bool { return o.matches(q) })
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	h, err := loadHistory(s.cfg.AuditDir)
	if err != nil {
		s.renderError(w, http.StatusInternalServerError, err)
		return
	}
	run, err := h.find(r.PathValue("run"))
	if err != nil {
		s.renderError(w, http.StatusNotFound, err)
		return
	}
	s.render(w, http.StatusOK, "ops", runDetail{Run: summarize(run), Ops: s.resolve(h, ops(run))})
}

type runDetail struct {
	Run runSummary
	Ops []op
}

func (s *Server) handleOp(w http.ResponseWriter, r *http.Request) {
	_, o, err := s.lookup(r)
	if err != nil {
		s.renderError(w, http.StatusNotFound, err)
		return
	}
	s.render(w, http.StatusOK, "op", o)
}

func (s *Server) lookup(r *http.Request) (*history, op, error) {
	h, err := loadHistory(s.cfg.AuditDir)
	if err != nil {
		return nil, op{}, err
	}
	o, err := s.findOp(h, r.PathValue("run"), r.PathValue("kind"), r.PathValue("idx"))
	return h, o, err
}

type fixFormData struct {
	Op        op
	Type      string
	Title     string
	Year      string
	Season    string
	FileName  string
	HasMovies bool
	HasShows  bool
	Library   []string
}

func (s *Server) handleFixForm(w http.ResponseWriter, r *http.Request) {
	_, o, err := s.lookup(r)
	if err != nil {
		s.renderError(w, http.StatusNotFound, err)
		return
	}
	if !o.CanFix {
		s.renderError(w, http.StatusConflict, errors.New("this file can not be corrected"))
		return
	}

	sug := s.suggest(o)
	movies, shows := s.library()
	data := fixFormData{
		Op:        o,
		Type:      sug.Type,
		Title:     sug.Title,
		FileName:  sug.FileName,
		HasMovies: s.cfg.MoviesBaseDir != "",
		HasShows:  s.cfg.TVShowsBaseDir != "",
		Library:   slices.Concat(movies, shows),
	}
	if sug.Year != 0 {
		data.Year = strconv.Itoa(sug.Year)
	}
	if sug.Season != 0 {
		data.Season = strconv.Itoa(sug.Season)
	}
	s.render(w, http.StatusOK, "fix-form", data)
}

// suggest returns what barnacle can tell about the file of o from its name, to prefill a correction.
func (s *Server) suggest(o op) fixRequest {
	parsed := media.ParseMediaInfo(o.Name)
	ret := fixRequest{Type: "movie", Title: parsed.Title, Year: parsed.Year, Season: parsed.Season, FileName: o.Name}
	hasMovies, hasShows := s.cfg.MoviesBaseDir != "", s.cfg.TVShowsBaseDir != ""
	if (parsed.IsTvShow() || within(s.cfg.TVShowsBaseDir, o.To)) && hasShows || !hasMovies {
		ret.Type = "show"
	}
	return ret
}

// library returns the names of the movies and of the shows in the library, empty for libraries that are not
// configured.
func (s *Server) library() ([]string, []string) {
	list := func(dir string) []string {
		if dir == "" {
			return []string{}
		}
		items, err := getLibraryItems(dir)
		if err != nil {
			log.Warn().Err(err).Str("dir", dir).Msg("Could not list library")
			return []string{}
		}
		return items
	}
	return list(s.cfg.MoviesBaseDir), list(s.cfg.TVShowsBaseDir)
}

type previewData struct {
	Plan  *fixPlan
	Error string
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	h, o, err := s.lookup(r)
	if err != nil {
		s.renderError(w, http.StatusNotFound, err)
		return
	}
	plan, err := s.planFix(h, o, parseFixRequest(r))
	if err != nil {
		s.render(w, http.StatusOK, "preview", previewData{Error: err.Error()})
		return
	}
	s.render(w, http.StatusOK, "preview", previewData{Plan: plan})
}

func (s *Server) handleFix(w http.ResponseWriter, r *http.Request) {
	req := parseFixRequest(r)
	s.act(w, r, func(h *history, o op) (*actionResult, error) {
		plan, err := s.planFix(h, o, req)
		if err != nil {
			return nil, err
		}
		return s.execute(plan.Moves, plan.related, fixMessage(plan))
	})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	s.act(w, r, func(h *history, o op) (*actionResult, error) {
		moves, related, err := s.planRestore(h, o)
		if err != nil {
			return nil, err
		}
		return s.execute(moves, related, "Returned to the loot dir, the next run sorts it again")
	})
}

type actionResultData struct {
	Op      op
	Related []op
	Toast   toast
	Run     *runSummary
}

type toast struct {
	OK  bool
	Msg string
}

// act runs an action on the operation identified by the request and responds with the updated operation.
func (s *Server) act(w http.ResponseWriter, r *http.Request, action func(*history, op) (*actionResult, error)) {
	o, res, err := s.perform(r.PathValue("run"), r.PathValue("kind"), r.PathValue("idx"), action)
	if err != nil {
		s.actionError(w, r, err)
		return
	}

	// the action changed the status of the operation and may have added a run
	updated, related, correction := s.refreshed(o, res)
	data := actionResultData{Toast: toast{OK: true, Msg: res.Message}, Op: updated}
	for i := range related {
		related[i].OOB = true
	}
	data.Related = related
	if correction != nil {
		sum := summarize(correction)
		data.Run = &sum
	}
	s.render(w, http.StatusOK, "action-result", data)
}

// actionError shows err within the operation the action was triggered for.
func (s *Server) actionError(w http.ResponseWriter, r *http.Request, err error) {
	id := op{RunID: r.PathValue("run"), Kind: r.PathValue("kind")}
	if i, convErr := atoi(r.PathValue("idx")); convErr == nil {
		id.Index = i
	}
	w.Header().Set("Hx-Retarget", "#"+id.DOMID()+" .op-msg")
	w.Header().Set("Hx-Reswap", "innerHTML")
	s.render(w, http.StatusUnprocessableEntity, "alert", err.Error())
}

func (s *Server) renderError(w http.ResponseWriter, status int, err error) {
	s.render(w, status, "alert", err.Error())
}

// fixRequest is the user's correction of a file.
type fixRequest struct {
	Type     string
	Title    string
	Year     int
	Season   int
	FileName string
}

func parseFixRequest(r *http.Request) fixRequest {
	year, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("year")))
	season, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("season")))
	return fixRequest{
		Type:     r.FormValue("type"),
		Title:    strings.TrimSpace(r.FormValue("title")),
		Year:     year,
		Season:   season,
		FileName: strings.TrimSpace(r.FormValue("filename")),
	}
}

func (f fixRequest) mediaType() model.MediaType {
	if f.Type == "show" {
		return model.MediaTypeShows
	}
	return model.MediaTypeMovies
}
