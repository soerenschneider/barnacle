// Package web implements "barnacle serve": a small web UI to review the audit log and correct barnacle's mistakes,
// such as a show that was sorted as a movie or a download that was trashed by accident.
package web

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/config"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// Options configures the web UI.
type Options struct {
	// ReadOnly disables all actions that modify files.
	ReadOnly bool
	// LoopbackOnly rejects requests whose Host header is not a loopback address or one of AllowedHosts. This
	// protects a server listening on localhost against DNS rebinding attacks.
	LoopbackOnly bool
	// AllowedHosts are the public host names of the UI behind a reverse proxy, as "host" or "host:port". They are
	// accepted by LoopbackOnly, for proxies that pass the original Host header on, and are trusted origins for the
	// cross-origin protection, for proxies that rewrite it.
	AllowedHosts []string
	// BasePath is the path prefix the UI is served under, e.g. "/barnacle" behind a reverse proxy. Requests are
	// accepted with and without the prefix, so it does not matter whether the proxy strips it.
	BasePath string
}

// reservedPaths are the top level paths of the UI, a base path must not start with one of them.
var reservedPaths = []string{"static", "results", "runs", "healthz", "api"}

var basePathRegex = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+$`)

// normalizeBasePath returns p without trailing slash, or an empty string for the root.
func normalizeBasePath(p string) (string, error) {
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "", nil
	}
	if !basePathRegex.MatchString(p) || path.Clean(p) != p {
		return "", fmt.Errorf("invalid base path %q, expected something like /barnacle", p)
	}
	first, _, _ := strings.Cut(p[1:], "/")
	if slices.Contains(reservedPaths, first) {
		return "", fmt.Errorf("base path %q collides with the path /%s of the UI", p, first)
	}
	return p, nil
}

// Server serves the web UI.
type Server struct {
	cfg      *config.Config
	opts     Options
	tmpl     *template.Template
	basePath string
	cop      *http.CrossOriginProtection

	// mu serializes actions that modify files within this process; the lock file guards against concurrent runs.
	mu sync.Mutex
}

// New returns a Server for the given configuration.
func New(cfg *config.Config, opts Options) (*Server, error) {
	as := newAliases(map[string]string{
		"loot":   cfg.LootDir,
		"movies": cfg.MoviesBaseDir,
		"shows":  cfg.TVShowsBaseDir,
		"music":  cfg.MusicBaseDir,
		"ebooks": cfg.EbooksBaseDir,
		"trash":  cfg.TrashDir,
	})

	basePath, err := normalizeBasePath(opts.BasePath)
	if err != nil {
		return nil, err
	}

	// Browsers only send Sec-Fetch-Site to secure origins. Without it, the Origin is compared to the Host header,
	// which a proxy may have rewritten, so the public origins are trusted explicitly.
	cop := http.NewCrossOriginProtection()
	for _, host := range opts.AllowedHosts {
		if strings.ContainsAny(host, "/?#@") {
			return nil, fmt.Errorf("invalid allowed host %q, expected a host name like media.example.com", host)
		}
		for _, scheme := range []string{"https", "http"} {
			if err = cop.AddTrustedOrigin(scheme + "://" + host); err != nil {
				return nil, fmt.Errorf("invalid allowed host %q: %w", host, err)
			}
		}
	}

	funcs := maps.Clone(templateFuncs)
	funcs["short"] = as.shorten
	funcs["prefix"] = func() string { return basePath }
	tmpl, err := template.New("").Funcs(funcs).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("could not parse templates: %w", err)
	}

	return &Server{cfg: cfg, opts: opts, tmpl: tmpl, basePath: basePath, cop: cop}, nil
}

// BasePath returns the normalized path prefix the UI is served under, empty for the root.
func (s *Server) BasePath() string { return s.basePath }

// Handler returns the HTTP handler of the web UI.
func (s *Server) Handler() http.Handler {
	static, _ := fs.Sub(staticFS, "static")

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(http.FileServerFS(static))))
	s.registerAPI(mux)
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /results", s.handleResults)
	mux.HandleFunc("GET /runs/{run}", s.handleRun)
	mux.HandleFunc("GET /runs/{run}/{kind}/{idx}", s.handleOp)
	mux.HandleFunc("GET /runs/{run}/{kind}/{idx}/fix", s.handleFixForm)
	mux.HandleFunc("POST /runs/{run}/{kind}/{idx}/preview", s.handlePreview)
	mux.HandleFunc("POST /runs/{run}/{kind}/{idx}/fix", s.handleFix)
	mux.HandleFunc("POST /runs/{run}/{kind}/{idx}/restore", s.handleRestore)

	var h http.Handler = mux
	if s.basePath != "" {
		h = stripBasePath(s.basePath, h)
	}
	h = s.cop.Handler(h)
	if s.opts.LoopbackOnly {
		h = loopbackHostOnly(s.opts.AllowedHosts, h)
	}
	return securityHeaders(h)
}

// stripBasePath removes the base path from requests. Requests without it are passed on unchanged, as a reverse proxy
// may already have stripped it.
func stripBasePath(base string, next http.Handler) http.Handler {
	stripped := http.StripPrefix(base, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == base:
			target := base + "/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			//nolint:gosec // G710: the target is the validated base path, the query can not change the host
			http.Redirect(w, r, target, http.StatusMovedPermanently)
		case strings.HasPrefix(p, base+"/"):
			stripped.ServeHTTP(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	var b strings.Builder
	if err := s.tmpl.ExecuteTemplate(&b, name, data); err != nil {
		log.Error().Err(err).Str("template", name).Msg("Could not render template")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(b.String()))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy",
			"default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; "+
				"form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}

// loopbackHostOnly rejects requests for host names other than loopback addresses and the allowed hosts, so a
// malicious website can not use DNS rebinding to talk to a server that only listens on localhost. Requests without
// a Host header (HTTP/1.0, e.g. HAProxy health checks) are allowed, as browsers always send one.
func loopbackHostOnly(allowed []string, next http.Handler) http.Handler {
	allowedNames := make([]string, 0, len(allowed))
	for _, a := range allowed {
		allowedNames = append(allowedNames, hostname(a))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "" && !IsLoopbackHost(r.Host) && !slices.Contains(allowedNames, hostname(r.Host)) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// hostname returns the lower-cased host name of hostport, which may or may not contain a port.
func hostname(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

// IsLoopbackHost returns true if hostport (with or without a port) is "localhost" or a loopback IP address.
func IsLoopbackHost(hostport string) bool {
	host := hostname(hostport)
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
