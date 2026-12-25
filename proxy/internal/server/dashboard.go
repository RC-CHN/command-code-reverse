package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/commandcode"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/config"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/keypool"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/metrics"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/session"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/stats"
)

//go:embed all:dashboard
var dashboardFiles embed.FS

func (s *Server) mountDashboard(mux *http.ServeMux) {
	assets, _ := fs.Sub(dashboardFiles, "dashboard/dist")
	files := http.StripPrefix("/dashboard/", dashboardAssets(assets))
	mux.Handle("GET /dashboard/", dashboardHeaders(files))
	mux.Handle("GET /dashboard/api/config", dashboardHeaders(http.HandlerFunc(s.handleDashboardConfig)))
	api := http.NewServeMux()
	api.HandleFunc("GET /dashboard/api/stats", s.handleDashboardStats)
	api.HandleFunc("GET /dashboard/api/keys/{id}/usage", s.handleDashboardUsage)
	mux.Handle("GET /dashboard/api/", dashboardHeaders(s.dashboardAuth(api)))
}

func dashboardHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) dashboardAuth(next http.Handler) http.Handler {
	if s.cfg.DashboardAPIKey == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provided := bearerToken(r)
		a, b := sha256.Sum256([]byte(provided)), sha256.Sum256([]byte(s.cfg.DashboardAPIKey))
		if provided == "" || subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
			writeError(w, http.StatusUnauthorized, "authentication_error", "Invalid dashboard API key", 0)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// The page only needs to know whether to ask for a key, never the key itself.
func (s *Server) handleDashboardConfig(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		AuthRequired bool `json:"authRequired"`
	}{AuthRequired: s.cfg.DashboardAPIKey != ""})
}

func (s *Server) handleDashboardStats(w http.ResponseWriter, r *http.Request) {
	endpoint := r.URL.Query().Get("endpoint")
	if endpoint == "" {
		endpoint = "llm"
	}
	if endpoint != "llm" && endpoint != "jev" {
		writeError(w, 400, "invalid_request_error", "endpoint must be llm or jev", 0)
		return
	}
	routing := s.routing(endpoint)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		stats.Snapshot
		Routing        keypool.RoutingSnapshot `json:"routing"`
		AuthMode       config.AuthMode         `json:"authMode"`
		Version        string                  `json:"version"`
		Runtime        metrics.Runtime         `json:"runtime"`
		SessionCache   session.Status          `json:"sessionCache"`
		MetricsEnabled bool                    `json:"metricsEnabled"`
	}{s.dashboard.Snapshot(endpoint), routing, s.cfg.AuthMode, s.deps.Version, metrics.ReadRuntime(s.startedAt), s.deps.Conversations.Status(), s.renderMetrics != nil})
}

func (s *Server) handleDashboardUsage(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AuthMode != config.AuthManaged {
		writeError(w, 400, "invalid_request_error", "Passthrough credentials are not retained for billing queries", 0)
		return
	}
	index := -1
	for i := range s.cfg.APIKeys {
		if r.PathValue("id") == stats.KeyID(i) {
			index = i
			break
		}
	}
	if index < 0 {
		writeError(w, 404, "not_found", "Unknown key slot", 0)
		return
	}
	if s.deps.FetchUsage == nil {
		writeError(w, 501, "not_implemented", "Usage queries are not configured", 0)
		return
	}
	value, err := s.accountUsage[index].get(r.Context(), cachePolicy{
		ttl: time.Minute, failureTTL: time.Minute, timeout: 15 * time.Second,
	}, func(ctx context.Context) (*commandcode.AccountUsage, error) {
		select {
		case s.usageSlots <- struct{}{}:
			defer func() { <-s.usageSlots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return s.deps.FetchUsage(ctx, s.cfg.APIKeys[index])
	})
	if err != nil {
		// Errors may contain account data or credentials; never send them to UI.
		writeError(w, 502, "upstream_error", "Upstream usage query unavailable; retry after one minute", 60)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

// observeInference wraps auth as well as handlers so rejected requests are
// counted, while billing, probes and dashboard polling never affect usage.
func (s *Server) observeInference(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		endpoint := ""
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/v1/chat/completions":
				endpoint = "llm"
			case "/v1/systemone":
				endpoint = "jev"
			}
		}
		if s.dashboard == nil || endpoint == "" {
			next.ServeHTTP(w, r)
			return
		}
		ctx, observed := s.dashboard.Begin(r.Context(), endpoint)
		writer := &observedWriter{ResponseWriter: w, status: 200}
		defer func() { observed.Finish(writer.status, r.Context().Err() != nil, writer.failed) }()
		next.ServeHTTP(writer, r.WithContext(ctx))
	})
}

type observedWriter struct {
	http.ResponseWriter
	status        int
	wrote, failed bool
}

func (w *observedWriter) WriteHeader(status int) {
	if !w.wrote && status >= 200 {
		w.status, w.wrote = status, true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *observedWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	if err != nil {
		w.failed = true
	}
	return n, err
}

func (w *observedWriter) Flush() {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if err := http.NewResponseController(w.ResponseWriter).Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		w.failed = true
	}
}

func (w *observedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// routing is a read-only preview and never probes or reserves a key.
func (s *Server) routing(endpoint string) keypool.RoutingSnapshot {
	out := keypool.RoutingSnapshot{Keys: []keypool.RouteStatus{}}
	if s.cfg.AuthMode != config.AuthManaged {
		return out
	}
	fetch := s.deps.Routing
	if endpoint == "jev" {
		fetch = s.deps.JevRouting
	}
	if fetch != nil {
		return fetch()
	}
	return out
}

// Vite asset names contain content hashes. Only these public resources are
// immutable; the page and all data endpoints remain no-store.
func dashboardAssets(assets fs.FS) http.Handler {
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(name, "assets/") && (strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".css")) {
			if _, err := fs.Stat(assets, name); err == nil {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				w.Header().Set("Vary", "Accept-Encoding")
				if acceptsGzip(r.Header.Get("Accept-Encoding")) {
					if _, err := fs.Stat(assets, name+".gz"); err == nil {
						typ := "text/javascript; charset=utf-8"
						if strings.HasSuffix(name, ".css") {
							typ = "text/css; charset=utf-8"
						}
						w.Header().Set("Content-Type", typ)
						w.Header().Set("Content-Encoding", "gzip")
						compressed := r.Clone(r.Context())
						compressed.URL.Path += ".gz"
						files.ServeHTTP(w, compressed)
						return
					}
				}
			}
		}
		files.ServeHTTP(w, r)
	})
}

func acceptsGzip(header string) bool {
	wildcard := false
	for _, coding := range strings.Split(header, ",") {
		parts := strings.Split(coding, ";")
		name := strings.TrimSpace(parts[0])
		quality := 1.0
		for _, param := range parts[1:] {
			k, v, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.EqualFold(k, "q") {
				parsed, err := strconv.ParseFloat(v, 64)
				if err != nil || parsed < 0 || parsed > 1 {
					quality = 0
				} else {
					quality = parsed
				}
			}
		}
		if strings.EqualFold(name, "gzip") {
			return quality > 0
		}
		if name == "*" {
			wildcard = quality > 0
		}
	}
	return wildcard
}
