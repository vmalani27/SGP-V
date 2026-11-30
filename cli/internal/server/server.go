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
}

// Server serves the LabOps local content and user state APIs.
type Server struct {
	content *content.Store
	user    *userstate.Store
	mux     *http.ServeMux
	handler http.Handler
}

// New constructs a Server with all content and user routes registered.
func New(opts Options) *Server {
	s := &Server{
		content: opts.ContentStore,
		user:    opts.UserStore,
		mux:     http.NewServeMux(),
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
