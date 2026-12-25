// Package server wires the HTTP surface of commandcode-proxy:
// OpenAI-compatible routes, auth, health probes, metrics, and models.
package server

import (
	"net/http"
	"time"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/commandcode"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/config"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/session"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/stats"
)

// Server holds the dependencies shared by all handlers.
type Server struct {
	cfg       *config.Config
	deps      Deps
	models    *modelCatalog
	startedAt time.Time

	// renderMetrics produces the /metrics payload; nil when disabled.
	renderMetrics func() string
	// readyz caches the upstream probe result.
	readyz       readyzCache
	dashboard    *stats.Store
	accountUsage []cachedFetch[*commandcode.AccountUsage]
	usageSlots   chan struct{}
}

// New builds the root handler with all routes mounted.
func New(cfg *config.Config, deps Deps, renderMetrics func() string) http.Handler {
	if deps.Sessions == nil {
		deps.Sessions = session.NewStore(cfg.SessionSeed)
	}
	if deps.Conversations == nil {
		var cache session.Cache
		if cfg.SessionCacheBackend != "off" {
			cache = session.NewMemoryCache(cfg.SessionCacheMaxEntries, cfg.SessionCacheTTL)
		}
		deps.Conversations = session.NewResolver(deps.Sessions, cache)
	}
	s := &Server{cfg: cfg, deps: deps, renderMetrics: renderMetrics, startedAt: time.Now()}
	s.models = newModelCatalog(deps.FetchModels)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("GET /version", s.handleVersion)

	// Authenticated API surface.
	api := http.NewServeMux()
	api.HandleFunc("POST /v1/chat/completions", s.handleChatCompletions)
	api.HandleFunc("POST /v1/systemone", s.handleSystemOne)
	api.HandleFunc("GET /v1/models", s.handleModels)
	api.HandleFunc("GET /v1/models/{id...}", s.handleModelGet) // IDs contain "/"
	api.HandleFunc("GET /v1/credits", s.handleCredits)
	mux.Handle("/v1/", s.observeInference(s.authMiddleware(api)))
	if cfg.DashboardEnabled || renderMetrics != nil {
		capacity := cfg.DashboardRecent
		if !cfg.DashboardEnabled {
			capacity = 1
		}
		s.dashboard = stats.New(capacity, len(cfg.APIKeys), commandcode.NewTraceID())
	}
	if cfg.DashboardEnabled {
		s.accountUsage = make([]cachedFetch[*commandcode.AccountUsage], len(cfg.APIKeys))
		s.usageSlots = make(chan struct{}, 2)
		s.mountDashboard(mux)
	}

	return mux
}

// handleHealthz reports liveness (process is up).
func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}
