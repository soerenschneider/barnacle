package web

import (
	"context"
	"net/http"
	"strings"

	"github.com/soerenschneider/barnacle/internal/web/apiserver"
	"github.com/soerenschneider/barnacle/pkg/api"
)

// SuggestReclassification returns what the web UI prefills its correction form with.
func (a apiServer) SuggestReclassification(
	_ context.Context, req apiserver.SuggestReclassificationRequestObject,
) (apiserver.SuggestReclassificationResponseObject, error) {
	_, o, err := a.s.lookupOp(req.AuditId, req.Kind, req.Index)
	if err == nil && a.s.opts.ReadOnly {
		err = errReadOnly
	}
	if err == nil && !o.CanFix {
		err = conflict("this file can not be reclassified")
	}
	if err != nil {
		return suggestReclassificationError(err), nil
	}

	sug := a.s.suggest(o)
	ret := apiserver.SuggestReclassification200JSONResponse{
		Suggestion: api.Reclassification{
			Type:     api.MediaType(sug.Type),
			Title:    sug.Title,
			Filename: sug.FileName,
		},
		Types: []api.MediaType{},
	}
	if sug.Year != 0 {
		ret.Suggestion.Year = &sug.Year
	}
	if sug.Season != 0 {
		ret.Suggestion.Season = &sug.Season
	}
	if a.s.cfg.MoviesBaseDir != "" {
		ret.Types = append(ret.Types, api.MediaTypeMovie)
	}
	if a.s.cfg.TVShowsBaseDir != "" {
		ret.Types = append(ret.Types, api.MediaTypeShow)
	}
	return ret, nil
}

// PreviewReclassification returns the moves a reclassification would make, like the preview of the web UI.
func (a apiServer) PreviewReclassification(
	_ context.Context, req apiserver.PreviewReclassificationRequestObject,
) (apiserver.PreviewReclassificationResponseObject, error) {
	plan, err := a.planReclassification(req)
	if err != nil {
		return previewReclassificationError(err), nil
	}
	return apiserver.PreviewReclassification200JSONResponse{
		Moves:          toFileMoves(plan.Moves),
		Folder:         plan.Folder,
		ExistingFolder: plan.Existing,
	}, nil
}

func (a apiServer) planReclassification(req apiserver.PreviewReclassificationRequestObject) (*fixPlan, error) {
	if a.s.opts.ReadOnly {
		return nil, errReadOnly
	}
	fix, err := toFixRequest(req.Body)
	if err != nil {
		return nil, err
	}
	h, o, err := a.s.lookupOp(req.AuditId, req.Kind, req.Index)
	if err != nil {
		return nil, err
	}
	return a.s.planFix(h, o, fix)
}

// Reclassify moves a file to where it belongs, like the fix of the web UI.
func (a apiServer) Reclassify(
	_ context.Context, req apiserver.ReclassifyRequestObject,
) (apiserver.ReclassifyResponseObject, error) {
	res, err := a.reclassifyFile(req)
	if err != nil {
		return reclassifyError(err), nil
	}
	return apiserver.Reclassify200JSONResponse(*res), nil
}

func (a apiServer) reclassifyFile(req apiserver.ReclassifyRequestObject) (*api.CorrectionResult, error) {
	fix, err := toFixRequest(req.Body)
	if err != nil {
		return nil, err
	}
	return a.correct(req.AuditId, req.Kind, req.Index, func(h *history, o op) (*actionResult, error) {
		plan, planErr := a.s.planFix(h, o, fix)
		if planErr != nil {
			return nil, planErr
		}
		return a.s.execute(plan.Moves, plan.related, fixMessage(plan))
	})
}

// Restore returns a file to the loot dir, like the web UI does.
func (a apiServer) Restore(
	_ context.Context, req apiserver.RestoreRequestObject,
) (apiserver.RestoreResponseObject, error) {
	res, err := a.correct(req.AuditId, req.Kind, req.Index, func(h *history, o op) (*actionResult, error) {
		moves, related, planErr := a.s.planRestore(h, o)
		if planErr != nil {
			return nil, planErr
		}
		return a.s.execute(moves, related, "Returned to the loot dir, the next run sorts it again")
	})
	if err != nil {
		return restoreError(err), nil
	}
	return apiserver.Restore200JSONResponse(*res), nil
}

// correct performs a correction and returns the operations it changed as they are now.
func (a apiServer) correct(
	auditID string, kind api.OperationKind, index int32, action func(*history, op) (*actionResult, error),
) (*api.CorrectionResult, error) {
	internalKind, err := fromAPIKind(kind)
	if err != nil {
		return nil, err
	}
	o, res, err := a.s.perform(auditID, internalKind, itoa(int(index)), action)
	if err != nil {
		return nil, err
	}

	updated, related, correction := a.s.refreshed(o, res)
	ret := &api.CorrectionResult{
		Message:   res.Message,
		Moves:     toFileMoves(res.Moves),
		Operation: toOperation(&updated),
		Related:   make([]api.Operation, 0, len(related)),
	}
	for i := range related {
		ret.Related = append(ret.Related, toOperation(&related[i]))
	}
	if correction != nil {
		ret.AuditId = &correction.ID
	}
	return ret, nil
}

// GetLibrary returns the titles the web UI suggests for reclassifications.
func (a apiServer) GetLibrary(
	context.Context, apiserver.GetLibraryRequestObject,
) (apiserver.GetLibraryResponseObject, error) {
	movies, shows := a.s.library()
	return apiserver.GetLibrary200JSONResponse{Movies: movies, Shows: shows}, nil
}

func toFixRequest(body *api.Reclassification) (fixRequest, error) {
	if body == nil {
		return fixRequest{}, invalid("missing request body")
	}
	if !body.Type.Valid() {
		return fixRequest{}, invalid("invalid type %q, expected movie or show", body.Type)
	}
	ret := fixRequest{
		Type:     string(body.Type),
		Title:    strings.TrimSpace(body.Title),
		FileName: strings.TrimSpace(body.Filename),
	}
	if body.Year != nil {
		ret.Year = *body.Year
	}
	if body.Season != nil {
		ret.Season = *body.Season
	}
	if ret.Year < 0 || ret.Season < 0 {
		return fixRequest{}, invalid("year and season must not be negative")
	}
	return ret, nil
}

// suggestReclassificationError maps err to the error responses of SuggestReclassification.
func suggestReclassificationError(err error) apiserver.SuggestReclassificationResponseObject {
	b := api.Error{Error: err.Error()}
	switch errorStatus(err) {
	case http.StatusNotFound:
		return apiserver.SuggestReclassification404JSONResponse{NotFoundJSONResponse: apiserver.NotFoundJSONResponse(b)}
	case http.StatusForbidden:
		return apiserver.SuggestReclassification403JSONResponse{ReadOnlyJSONResponse: apiserver.ReadOnlyJSONResponse(b)}
	case http.StatusConflict:
		return apiserver.SuggestReclassification409JSONResponse{ConflictJSONResponse: apiserver.ConflictJSONResponse(b)}
	default:
		return apiserver.SuggestReclassification500JSONResponse{
			InternalErrorJSONResponse: apiserver.InternalErrorJSONResponse(b),
		}
	}
}

// previewReclassificationError maps err to the error responses of PreviewReclassification.
func previewReclassificationError(err error) apiserver.PreviewReclassificationResponseObject {
	b := api.Error{Error: err.Error()}
	switch errorStatus(err) {
	case http.StatusNotFound:
		return apiserver.PreviewReclassification404JSONResponse{NotFoundJSONResponse: apiserver.NotFoundJSONResponse(b)}
	case http.StatusForbidden:
		return apiserver.PreviewReclassification403JSONResponse{ReadOnlyJSONResponse: apiserver.ReadOnlyJSONResponse(b)}
	case http.StatusConflict:
		return apiserver.PreviewReclassification409JSONResponse{ConflictJSONResponse: apiserver.ConflictJSONResponse(b)}
	case http.StatusUnprocessableEntity:
		return apiserver.PreviewReclassification422JSONResponse{
			InvalidCorrectionJSONResponse: apiserver.InvalidCorrectionJSONResponse(b),
		}
	default:
		return apiserver.PreviewReclassification500JSONResponse{
			InternalErrorJSONResponse: apiserver.InternalErrorJSONResponse(b),
		}
	}
}

// reclassifyError maps err to the error responses of Reclassify.
func reclassifyError(err error) apiserver.ReclassifyResponseObject {
	b := api.Error{Error: err.Error()}
	switch errorStatus(err) {
	case http.StatusNotFound:
		return apiserver.Reclassify404JSONResponse{NotFoundJSONResponse: apiserver.NotFoundJSONResponse(b)}
	case http.StatusForbidden:
		return apiserver.Reclassify403JSONResponse{ReadOnlyJSONResponse: apiserver.ReadOnlyJSONResponse(b)}
	case http.StatusConflict:
		return apiserver.Reclassify409JSONResponse{ConflictJSONResponse: apiserver.ConflictJSONResponse(b)}
	case http.StatusUnprocessableEntity:
		return apiserver.Reclassify422JSONResponse{InvalidCorrectionJSONResponse: apiserver.InvalidCorrectionJSONResponse(b)}
	default:
		return apiserver.Reclassify500JSONResponse{CorrectionFailedJSONResponse: apiserver.CorrectionFailedJSONResponse(b)}
	}
}

// restoreError maps err to the error responses of Restore.
func restoreError(err error) apiserver.RestoreResponseObject {
	b := api.Error{Error: err.Error()}
	switch errorStatus(err) {
	case http.StatusNotFound:
		return apiserver.Restore404JSONResponse{NotFoundJSONResponse: apiserver.NotFoundJSONResponse(b)}
	case http.StatusForbidden:
		return apiserver.Restore403JSONResponse{ReadOnlyJSONResponse: apiserver.ReadOnlyJSONResponse(b)}
	case http.StatusConflict:
		return apiserver.Restore409JSONResponse{ConflictJSONResponse: apiserver.ConflictJSONResponse(b)}
	default:
		return apiserver.Restore500JSONResponse{CorrectionFailedJSONResponse: apiserver.CorrectionFailedJSONResponse(b)}
	}
}
