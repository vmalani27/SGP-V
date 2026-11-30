package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestUIHandlerRoutes(t *testing.T) {
	mockFS := fstest.MapFS{
		"index.html":                      {Data: []byte("<html>home</html>")},
		"dashboard.html":                  {Data: []byte("<html>dashboard</html>")},
		"404.html":                        {Data: []byte("<html>not found</html>")},
		"courses/_.html":                  {Data: []byte("<html>course shell</html>")},
		"courses/_.txt":                   {Data: []byte("course rsc")},
		"courses/_/chapters/_.html":       {Data: []byte("<html>chapter shell</html>")},
		"courses/_/chapters/_.txt":        {Data: []byte("chapter rsc")},
		"courses/_/labs/_.html":           {Data: []byte("<html>lab shell</html>")},
		"courses/_/labs/_.txt":            {Data: []byte("lab rsc")},
		"_next/static/chunks/app.js":      {Data: []byte("console.log('ok');")},
	}

	h := NewHandler(mockFS)

	cases := []struct {
		name      string
		path      string
		wantCode  int
		wantBody  string
		wantCache string
	}{
		{"root", "/", http.StatusOK, "<html>home</html>", "no-cache"},
		{"static page clean url", "/dashboard", http.StatusOK, "<html>dashboard</html>", "no-cache"},
		{"dynamic course html", "/courses/docker-fundamentals", http.StatusOK, "<html>course shell</html>", "no-cache"},
		{"dynamic course rsc", "/courses/docker-fundamentals.txt", http.StatusOK, "course rsc", "no-cache"},
		{"dynamic chapter html", "/courses/docker-fundamentals/chapters/ch-1", http.StatusOK, "<html>chapter shell</html>", "no-cache"},
		{"dynamic chapter rsc", "/courses/docker-fundamentals/chapters/ch-1.txt", http.StatusOK, "chapter rsc", "no-cache"},
		{"dynamic lab html", "/courses/docker-fundamentals/labs/lab-1", http.StatusOK, "<html>lab shell</html>", "no-cache"},
		{"dynamic lab rsc", "/courses/docker-fundamentals/labs/lab-1.txt", http.StatusOK, "lab rsc", "no-cache"},
		{"immutable next asset", "/_next/static/chunks/app.js", http.StatusOK, "console.log('ok');", "public, max-age=31536000, immutable"},
		{"unknown path returns 404", "/does/not/exist", http.StatusNotFound, "<html>not found</html>", "no-cache"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("GET %s status = %d, want %d", tc.path, rec.Code, tc.wantCode)
			}
			if rec.Body.String() != tc.wantBody {
				t.Fatalf("GET %s body = %q, want %q", tc.path, rec.Body.String(), tc.wantBody)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.wantCache {
				t.Fatalf("GET %s Cache-Control = %q, want %q", tc.path, got, tc.wantCache)
			}
		})
	}
}
