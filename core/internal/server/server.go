package server

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"labops/internal/content"
	"labops/internal/orchestrator"
	"labops/internal/userstate"
)

var allowedOriginPattern = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1)(:\d+)?$`)

// Options configures the dependencies for the LabOps HTTP server.
type Options struct {
	ContentStore    *content.Store
	UserStore       *userstate.Store
	OrchestratorURL string // legacy base URL for the Python orchestrator fallback. Empty disables WS proxy.
	GitURL          string // base URL of the git server, e.g. "http://git-server:3000". Empty disables git proxy.
	// GitHTTPClient overrides the HTTP client used for git proxy requests.
	// When nil, a default client with a 60-second timeout is used.
	// Inject a custom client in tests to avoid real TCP connections.
	GitHTTPClient *http.Client
	// OrchestratorHTTPClient overrides the HTTP client used for orchestrator proxy requests.
	OrchestratorHTTPClient *http.Client
	// NativeOrchestrator, when set, serves orchestrator routes locally instead of proxying.
	NativeOrchestrator http.Handler
	// UIHandler, when set, serves the embedded static frontend at "/" and unmatched routes.
	UIHandler http.Handler
}

// Server serves the LabOps local content and user state APIs.
type Server struct {
	content   *content.Store
	user      *userstate.Store
	orchURL   string
	gitURL    string
	gitClient *http.Client
	orchProxy http.Handler
	nativeOrc http.Handler
	uiHandler http.Handler
	mux       *http.ServeMux
	handler   http.Handler
}

// New constructs a Server with all content and user routes registered.
func New(opts Options) *Server {
	gc := opts.GitHTTPClient
	if gc == nil {
		gc = gitClient
	}
	s := &Server{
		content:   opts.ContentStore,
		user:      opts.UserStore,
		orchURL:   opts.OrchestratorURL,
		gitURL:    opts.GitURL,
		gitClient: gc,
		nativeOrc: opts.NativeOrchestrator,
		uiHandler: opts.UIHandler,
		mux:       http.NewServeMux(),
	}
	if strings.TrimSpace(opts.OrchestratorURL) != "" {
		orchClient := opts.OrchestratorHTTPClient
		if orchClient == nil {
			orchClient = &http.Client{Timeout: 300 * time.Second}
		}
		s.orchProxy = orchestrator.NewWithClient(opts.OrchestratorURL, orchClient).Handler()
	}
	s.registerRoutes()
	s.handler = withLocalhostCORS(s.mux)
	return s
}

// Handler returns the root http.Handler wrapped with localhost CORS middleware.
func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) registerRoutes() {
	// Local content endpoints
	s.mux.HandleFunc("GET /api/local-content/version", s.handleContentVersion)
	s.mux.HandleFunc("GET /api/local-content/catalog", s.handleContentCatalog)
	s.mux.HandleFunc("GET /api/local-content/courses/{courseId}", s.handleCourse)
	s.mux.HandleFunc("GET /api/local-content/courses/{courseId}/assets/{assetPath...}", s.handleCourseAsset)
	s.mux.HandleFunc("GET /api/local-content/chapters/{courseId}/{chapterId}", s.handleChapter)
	s.mux.HandleFunc("GET /api/local-content/labs/{courseId}/{labId}/config", s.handleLabConfig)
	s.mux.HandleFunc("GET /api/local-content/labs/{courseId}/{labId}/instructions", s.handleLabInstructions)
	s.mux.HandleFunc("GET /api/local-content/labs/{courseId}/{labId}/tasks", s.handleLabTasks)

	// User state endpoints
	s.mux.HandleFunc("GET /api/user/state", s.handleGetUserState)
	s.mux.HandleFunc("POST /api/user/state", s.handlePostUserState)
	s.mux.HandleFunc("POST /api/user/enroll", s.handleEnrollCourse)
	s.mux.HandleFunc("POST /api/user/progress", s.handleUserProgress)

	// Proxy endpoints
	if s.nativeOrc == nil {
		s.mux.HandleFunc("/ws/terminal", s.handleWSTerminal)
	}
	s.mux.HandleFunc("/git/", s.handleGitProxy)

	if s.nativeOrc != nil {
		for _, prefix := range []string{"/health", "/labs", "/demos", "/schemas", "/ws"} {
			s.mux.Handle(prefix, s.nativeOrc)
			s.mux.Handle(prefix+"/", s.nativeOrc)
		}
	} else {
		// Orchestrator proxy (health, labs, demos, schemas)
		s.mux.HandleFunc("/health", s.handleOrchestratorProxy)
		s.mux.HandleFunc("/health/{rest...}", s.handleOrchestratorProxy)
		s.mux.HandleFunc("/labs", s.handleOrchestratorProxy)
		s.mux.HandleFunc("/labs/{rest...}", s.handleOrchestratorProxy)
		s.mux.HandleFunc("/demos", s.handleOrchestratorProxy)
		s.mux.HandleFunc("/demos/{rest...}", s.handleOrchestratorProxy)
		s.mux.HandleFunc("/schemas", s.handleOrchestratorProxy)
		s.mux.HandleFunc("/schemas/{rest...}", s.handleOrchestratorProxy)
	}

	if s.uiHandler != nil {
		s.mux.Handle("/", s.uiHandler)
	}
}

func (s *Server) handleOrchestratorProxy(w http.ResponseWriter, r *http.Request) {
	if s.orchProxy == nil {
		writeError(w, http.StatusServiceUnavailable, "orchestrator not configured")
		return
	}
	s.orchProxy.ServeHTTP(w, r)
}

func withLocalhostCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowedOriginPattern.MatchString(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			reqHeaders := r.Header.Get("Access-Control-Request-Headers")
			if reqHeaders != "" {
				w.Header().Set("Access-Control-Allow-Headers", reqHeaders)
			} else {
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Orchestrator-Secret")
			}
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal json encoding error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
