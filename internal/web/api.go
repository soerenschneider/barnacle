package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal"
	"github.com/soerenschneider/barnacle/internal/web/apiserver"
	"github.com/soerenschneider/barnacle/pkg/api"
)

// apiServer implements the JSON API generated from apiserver/openapi.yaml, using the models of pkg/api. It offers what
// the web UI offers, built on the same functions.
type apiServer struct {
	s *Server
}

var _ apiserver.StrictServerInterface = apiServer{}

// registerAPI adds the routes of the JSON API to mux. Malformed requests and failing handlers are answered with the
// Error schema of the spec, rather than the plain text errors of the generated code.
func (s *Server) registerAPI(mux *http.ServeMux) {
	strict := apiserver.NewStrictHandlerWithOptions(apiServer{s: s}, nil, apiserver.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  apiErrorHandler(http.StatusBadRequest),
		ResponseErrorHandlerFunc: apiErrorHandler(http.StatusInternalServerError),
	})
	apiserver.HandlerWithOptions(strict, apiserver.StdHTTPServerOptions{
		BaseRouter:       mux,
		Middlewares:      []apiserver.MiddlewareFunc{noStore},
		ErrorHandlerFunc: apiErrorHandler(http.StatusBadRequest),
	})
}

func apiErrorHandler(status int) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		msg := err.Error()
		if status >= http.StatusInternalServerError {
			log.Error().Err(err).Str("path", r.URL.Path).Msg("API request failed")
			msg = http.StatusText(status)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if encErr := json.NewEncoder(w).Encode(api.Error{Error: msg}); encErr != nil {
			log.Debug().Err(encErr).Msg("Could not write API error")
		}
	}
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// GetOpenAPI serves the document the API is generated from.
func (a apiServer) GetOpenAPI(
	context.Context, apiserver.GetOpenAPIRequestObject,
) (apiserver.GetOpenAPIResponseObject, error) {
	return apiserver.GetOpenAPI200ApplicationyamlResponse{
		Body:          bytes.NewReader(apiserver.Spec),
		ContentLength: int64(len(apiserver.Spec)),
	}, nil
}

// GetHealth reports whether the server is able to serve the audit log. It answers 503 if the audit dir can not be
// read, without revealing its path.
func (a apiServer) GetHealth(
	context.Context, apiserver.GetHealthRequestObject,
) (apiserver.GetHealthResponseObject, error) {
	h := api.Health{Status: api.HealthStatusOk, Version: internal.BuildVersion, ReadOnly: a.s.opts.ReadOnly}
	if err := checkReadableDir(a.s.cfg.AuditDir); err != nil {
		log.Warn().Err(err).Msg("Health check failed, can not read audit dir")
		h.Status = api.HealthStatusUnavailable
		h.Error = new(errAuditDir.Error())
		return apiserver.GetHealth503JSONResponse(h), nil
	}
	return apiserver.GetHealth200JSONResponse(h), nil
}

// checkReadableDir returns an error if dir can not be listed. Only a single entry is read, so probes stay cheap for
// large audit dirs.
func checkReadableDir(dir string) error {
	f, err := os.Open(dir) //nolint:gosec // G304: the configured audit dir
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err = f.ReadDir(1); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// errorWithoutPath returns the message of err without the path of the file it is about, which the name of the
// audit file already identifies.
func errorWithoutPath(err error) string {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return pathErr.Op + ": " + pathErr.Err.Error()
	}
	return err.Error()
}

// errorStatus maps the errors of looking up and correcting operations to HTTP status codes.
func errorStatus(err error) int {
	switch {
	case errors.Is(err, errNotFound):
		return http.StatusNotFound
	case errors.Is(err, errReadOnly):
		return http.StatusForbidden
	}
	if _, ok := errors.AsType[*conflictError](err); ok {
		return http.StatusConflict
	}
	if _, ok := errors.AsType[*invalidError](err); ok {
		return http.StatusUnprocessableEntity
	}
	return http.StatusInternalServerError
}
