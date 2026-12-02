package server

import (
	"encoding/json"
	"net/http"
	"regexp"

	"labops/internal/content"
	"labops/internal/userstate"
)

var allowedOriginPattern = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1)(:\d+)?$`)

// Options configures the dependencies for the LabOps HTTP server.
type Options struct {
	ContentStore *content.Store
	UserStore    *userstate.Store
	GitURL       string // base URL of the git server, e.g. "http://git-server:3000". Empty disables git proxy.
	// GitHTTPClient overrides the HTTP client used for git proxy requests.
	// When nil, a default client with a 60-second timeout is used.
	// Inject a custom client in tests to avoid real TCP connections.
	GitHTTPClient *http.Client
	// NativeOrchestrator serves lab and demo routes locally.
	NativeOrchestrator http.Handler
	// UIHandler, when set, serves the embedded static frontend at "/" and unmatched routes.
	UIHandler http.Handler
}

// Server serves the LabOps local content and user state APIs.
type Server struct {
	content   *content.Store
	user      *userstate.Store
	gitURL    string
	gitClient *http.Client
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
		gitURL:    opts.GitURL,
		gitClient: gc,
		nativeOrc: opts.NativeOrchestrator,
		uiHandler: opts.UIHandler,
		mux:       http.NewServeMux(),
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

	// Service endpoints
	s.mux.HandleFunc("/git/", s.handleGitProxy)

	for _, prefix := range []string{"/health", "/labs", "/demos", "/schemas", "/ws"} {
		s.mux.Handle(prefix, s.nativeOrchestratorHandler())
		s.mux.Handle(prefix+"/", s.nativeOrchestratorHandler())
	}

	if s.uiHandler != nil {
		s.mux.Handle("/", s.uiHandler)
	}
}

func (s *Server) nativeOrchestratorHandler() http.Handler {
	if s.nativeOrc != nil {
		return s.nativeOrc
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusServiceUnavailable, "native orchestrator not configured")
	})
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
