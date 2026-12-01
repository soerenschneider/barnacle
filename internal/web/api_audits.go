package web

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/soerenschneider/barnacle/internal/audit"
	"github.com/soerenschneider/barnacle/internal/web/apiserver"
	"github.com/soerenschneider/barnacle/pkg/api"
)

const (
	defaultAPILimit = 100
	maxAPILimit     = 1000
	minAPIYear      = 1970
	maxAPIYear      = 9999
	monthsPerYear   = 12
	maxQueryLength  = 200
)

// apiKinds maps the kinds of operations to their names in the API.
var apiKinds = map[string]api.OperationKind{
	kindMoved:   api.OperationKindMoved,
	kindTrashed: api.OperationKindTrashed,
	kindDeleted: api.OperationKindDeleted,
	kindDir:     api.OperationKindDirectoryCreated,
	kindError:   api.OperationKindError,
}

// ListAudits returns what barnacle did, newest first, optionally filtered by year, month and text.
func (a apiServer) ListAudits(
	_ context.Context, req apiserver.ListAuditsRequestObject,
) (apiserver.ListAuditsResponseObject, error) {
	p := req.Params
	badRequest := func(err error) apiserver.ListAudits400JSONResponse {
		return apiserver.ListAudits400JSONResponse{BadRequestJSONResponse: apiserver.BadRequestJSONResponse{
			Error: err.Error(),
		}}
	}
	// the generated code only checks the types of parameters, not their bounds
	year, err := paramInRange("year", p.Year, 0, minAPIYear, maxAPIYear)
	if err != nil {
		return badRequest(err), nil
	}
	month, err := paramInRange("month", p.Month, 0, 1, monthsPerYear)
	if err != nil {
		return badRequest(err), nil
	}
	if month != 0 && year == 0 {
		return badRequest(errors.New("month requires year")), nil
	}
	limit, err := paramInRange("limit", p.Limit, defaultAPILimit, 1, maxAPILimit)
	if err != nil {
		return badRequest(err), nil
	}
	offset, err := paramInRange("offset", p.Offset, 0, 0, math.MaxInt32)
	if err != nil {
		return badRequest(err), nil
	}
	q, err := queryParam(p.Q)
	if err != nil {
		return badRequest(err), nil
	}

	h, err := a.s.history()
	if err != nil {
		return apiserver.ListAudits500JSONResponse{
			InternalErrorJSONResponse: apiserver.InternalErrorJSONResponse{Error: err.Error()},
		}, nil
	}

	list := api.AuditList{Items: []api.Audit{}, Limit: limit, Offset: offset}
	for i := range h.runs {
		r := &h.runs[i]
		if !inPeriod(r.When, year, month) || q != "" && !anyMatch(ops(r), q) {
			continue
		}
		if list.Total >= offset && len(list.Items) < limit {
			list.Items = append(list.Items, toAudit(r))
		}
		list.Total++
	}
	return apiserver.ListAudits200JSONResponse(list), nil
}

// GetAudit returns a single audit.
func (a apiServer) GetAudit(
	_ context.Context, req apiserver.GetAuditRequestObject,
) (apiserver.GetAuditResponseObject, error) {
	h, err := a.s.history()
	if err != nil {
		return apiserver.GetAudit500JSONResponse{
			InternalErrorJSONResponse: apiserver.InternalErrorJSONResponse{Error: err.Error()},
		}, nil
	}
	r, err := h.find(req.AuditId)
	if err != nil {
		return apiserver.GetAudit404JSONResponse{NotFoundJSONResponse: apiserver.NotFoundJSONResponse{
			Error: "audit not found",
		}}, nil
	}
	return apiserver.GetAudit200JSONResponse(toAudit(r)), nil
}

// ListOperations returns the operations of an audit with their current state, like the web UI shows them.
func (a apiServer) ListOperations(
	_ context.Context, req apiserver.ListOperationsRequestObject,
) (apiserver.ListOperationsResponseObject, error) {
	q, err := queryParam(req.Params.Q)
	if err != nil {
		return apiserver.ListOperations400JSONResponse{BadRequestJSONResponse: apiserver.BadRequestJSONResponse{
			Error: err.Error(),
		}}, nil
	}
	h, err := a.s.history()
	if err != nil {
		return apiserver.ListOperations500JSONResponse{
			InternalErrorJSONResponse: apiserver.InternalErrorJSONResponse{Error: err.Error()},
		}, nil
	}
	r, err := h.find(req.AuditId)
	if err != nil {
		return apiserver.ListOperations404JSONResponse{NotFoundJSONResponse: apiserver.NotFoundJSONResponse{
			Error: "audit not found",
		}}, nil
	}

	all := ops(r)
	if q != "" {
		all = slices.DeleteFunc(all, func(o op) bool { return !o.matches(q) })
	}
	list := api.OperationList{Items: make([]api.Operation, 0, len(all))}
	all = a.s.resolve(h, all)
	for i := range all {
		list.Items = append(list.Items, toOperation(&all[i]))
	}
	return apiserver.ListOperations200JSONResponse(list), nil
}

// GetOperation returns a single operation with its current state.
func (a apiServer) GetOperation(
	_ context.Context, req apiserver.GetOperationRequestObject,
) (apiserver.GetOperationResponseObject, error) {
	_, o, err := a.s.lookupOp(req.AuditId, req.Kind, req.Index)
	if err != nil {
		if errorStatus(err) == http.StatusNotFound {
			return apiserver.GetOperation404JSONResponse{NotFoundJSONResponse: apiserver.NotFoundJSONResponse{
				Error: err.Error(),
			}}, nil
		}
		return apiserver.GetOperation500JSONResponse{
			InternalErrorJSONResponse: apiserver.InternalErrorJSONResponse{Error: err.Error()},
		}, nil
	}
	return apiserver.GetOperation200JSONResponse(toOperation(&o)), nil
}

// GetStats returns the totals the web UI shows.
func (a apiServer) GetStats(
	context.Context, apiserver.GetStatsRequestObject,
) (apiserver.GetStatsResponseObject, error) {
	h, err := a.s.history()
	if err != nil {
		return apiserver.GetStats500JSONResponse{
			InternalErrorJSONResponse: apiserver.InternalErrorJSONResponse{Error: err.Error()},
		}, nil
	}
	st := h.stats()
	return apiserver.GetStats200JSONResponse{
		Audits: st.Runs, Moved: st.Moved, Trashed: st.Trashed, Deleted: st.Deleted, Errors: st.Errors,
	}, nil
}

// lookupOp finds the operation identified by the parameters of an API request.
func (s *Server) lookupOp(auditID string, kind api.OperationKind, index int32) (*history, op, error) {
	internalKind, err := fromAPIKind(kind)
	if err != nil {
		return nil, op{}, err
	}
	h, err := s.history()
	if err != nil {
		return nil, op{}, err
	}
	o, err := s.findOp(h, auditID, internalKind, strconv.Itoa(int(index)))
	if err != nil {
		return nil, op{}, fmt.Errorf("operation %w", err)
	}
	return h, o, nil
}

func fromAPIKind(kind api.OperationKind) (string, error) {
	for k, v := range apiKinds {
		if v == kind {
			return k, nil
		}
	}
	return "", fmt.Errorf("operation kind %q %w", kind, errNotFound)
}

func queryParam(q *string) (string, error) {
	if q == nil {
		return "", nil
	}
	if len(*q) > maxQueryLength {
		return "", fmt.Errorf("q must not be longer than %d characters", maxQueryLength)
	}
	return strings.TrimSpace(*q), nil
}

// paramInRange returns the value of an optional parameter, or def if it is not given.
func paramInRange(name string, p *int32, def, minVal, maxVal int) (int, error) {
	if p == nil {
		return def, nil
	}
	if v := int(*p); v >= minVal && v <= maxVal {
		return v, nil
	}
	return 0, fmt.Errorf("invalid %s %d, expected a number between %d and %d", name, *p, minVal, maxVal)
}

// inPeriod returns true if t is within the given year and month in local time; zero values match everything.
func inPeriod(t time.Time, year, month int) bool {
	if year == 0 {
		return true
	}
	if t.IsZero() {
		return false
	}
	t = t.Local() //nolint:gosmopolitan // the filter applies to the server's time zone, like audit file names
	return t.Year() == year && (month == 0 || int(t.Month()) == month)
}

func toAudit(r *run) api.Audit {
	a := &r.Audit
	ret := api.Audit{
		Id:                 r.ID,
		DirectoriesCreated: nonNil(a.DirectoriesCreated),
		FilesMoved:         toFileMoves(a.FilesMoved),
		FilesTrashed:       toFileMoves(a.FilesTrashed),
		FilesDeleted:       nonNil(a.FilesDeleted),
		Errors:             nonNil(a.Errors),
	}
	if !r.When.IsZero() {
		ret.Timestamp = &r.When
	}
	if a.Version != "" {
		ret.Version = &a.Version
	}
	if r.Err != nil {
		ret.Error = new(errorWithoutPath(r.Err))
	}
	return ret
}

func toOperation(o *op) api.Operation {
	ret := api.Operation{
		AuditId: o.RunID,
		Kind:    apiKinds[o.Kind],
		Index:   o.Index,
		Name:    optional(o.Name),
		From:    optional(o.From),
		To:      optional(o.To),
		Message: optional(o.Text),
		Actions: []api.CorrectionAction{},
	}
	if o.Status != "" {
		ret.Status = new(api.OperationStatus(o.Status))
	}
	if o.Status == statusRelocated {
		ret.CurrentPath = optional(o.Now)
	}
	if o.CanFix {
		ret.Actions = append(ret.Actions, api.CorrectionActionReclassify)
	}
	if o.CanRestore {
		ret.Actions = append(ret.Actions, api.CorrectionActionRestore)
	}
	return ret
}

func toFileMoves(moves []audit.FileMove) []api.FileMove {
	ret := make([]api.FileMove, 0, len(moves))
	for _, m := range moves {
		ret = append(ret, api.FileMove{From: m.From, To: m.To})
	}
	return ret
}

// nonNil returns s, or an empty slice if it is nil, as the spec requires arrays rather than null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// optional returns nil for empty strings, which the API omits.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
