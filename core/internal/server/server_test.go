package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"labops/internal/content"
	"labops/internal/userstate"
)

func setupTestContentDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")

	mustWrite := func(rel string, body []byte) {
		t.Helper()
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, body, 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	mustWrite("version", []byte("v1.2.3\n"))
	mustWrite(filepath.Join("data", "catalog.json"), []byte(`{
  "courses": [
    {
      "id": "docker-101",
      "title": "Docker 101",
      "description": "Learn Docker",
      "level": "beginner",
      "totalChapters": 1,
      "totalLabs": 1,
      "modules": []
    }
  ]
}`))

	_ = dataDir
	mustWrite(filepath.Join("data", "environments", "docker.yaml"), []byte("image: labops-docker:latest\nprivileged: true\n"))
	mustWrite(filepath.Join("data", "courses", "docker-101", "course.yaml"), []byte(`id: docker-101
title: Docker 101
description: Learn Docker
modules:
  - mod-1
spec:
  host: ubuntu
  runtime: docker
  scope: containers
`))
	mustWrite(filepath.Join("data", "courses", "docker-101", "modules", "mod-1", "module.yaml"), []byte(`id: mod-1
title: Getting Started
description: Module 1
items:
  - type: chapter
    id: intro
  - type: lab
    id: lab-1
`))
	mustWrite(filepath.Join("data", "courses", "docker-101", "modules", "mod-1", "chapters", "intro.md"), []byte("# Welcome to Docker\n\nHello containers.\n"))
	mustWrite(filepath.Join("data", "courses", "docker-101", "modules", "mod-1", "labs", "lab-1", "lab.yaml"), []byte(`title: First Container Lab
description: Run your first container
chapterId: intro
environment: docker
tasks:
  - id: task-1
    title: Pull alpine
`))
	mustWrite(filepath.Join("data", "courses", "docker-101", "modules", "mod-1", "labs", "lab-1", "instructions.md"), []byte("## Task 1\nRun `docker run alpine`.\n"))
	mustWrite(filepath.Join("data", "courses", "docker-101", "assets", "images", "diagram.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))

	return root
}

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	contentDir := setupTestContentDir(t)
	userDir := t.TempDir()
	srv := New(Options{
		ContentStore: content.NewStore(contentDir),
		UserStore:    userstate.NewStore(userDir),
	})
	return srv, contentDir
}

func doRequest(t *testing.T, h http.Handler, method, target string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if raw, ok := body.(string); ok {
			buf.WriteString(raw)
		} else {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatalf("encode body: %v", err)
			}
		}
	}
	req := httptest.NewRequest(method, target, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCORSMiddleware(t *testing.T) {
	srv, _ := newTestServer(t)
	h := srv.Handler()

	// Allowed localhost preflight
	rec := doRequest(t, h, http.MethodOptions, "/api/local-content/version", nil, map[string]string{
		"Origin":                        "http://localhost:3000",
		"Access-Control-Request-Method": "GET",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for preflight, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("expected Access-Control-Allow-Origin=http://localhost:3000, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected Access-Control-Allow-Credentials=true, got %q", got)
	}

	// Allowed 127.0.0.1 origin
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/version", nil, map[string]string{
		"Origin": "http://127.0.0.1:8080",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:8080" {
		t.Fatalf("expected Access-Control-Allow-Origin=http://127.0.0.1:8080, got %q", got)
	}

	// Disallowed origin does not receive ACAO header
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/version", nil, map[string]string{
		"Origin": "https://evil.example.com",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty Access-Control-Allow-Origin for disallowed origin, got %q", got)
	}
}

func TestContentEndpoints(t *testing.T) {
	srv, _ := newTestServer(t)
	h := srv.Handler()

	// GET /api/local-content/version
	rec := doRequest(t, h, http.MethodGet, "/api/local-content/version", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("version status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlNoStore {
		t.Fatalf("version Cache-Control = %q, want %q", got, cacheControlNoStore)
	}
	var verResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &verResp); err != nil {
		t.Fatalf("decode version: %v", err)
	}
	if verResp["version"] != "v1.2.3" {
		t.Fatalf("version = %q, want v1.2.3", verResp["version"])
	}

	// Fallback version when version file is missing
	emptySrv := New(Options{
		ContentStore: content.NewStore(t.TempDir()),
		UserStore:    userstate.NewStore(t.TempDir()),
	})
	rec = doRequest(t, emptySrv.Handler(), http.MethodGet, "/api/local-content/version", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty version status = %d, want 200", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &verResp)
	if verResp["version"] != "dev-local" {
		t.Fatalf("fallback version = %q, want dev-local", verResp["version"])
	}

	// GET /api/local-content/catalog
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/catalog", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status = %d, want 200", rec.Code)
	}
	var catalog []content.CatalogEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(catalog) != 1 || catalog[0].ID != "docker-101" {
		t.Fatalf("unexpected catalog: %+v", catalog)
	}

	// GET /api/local-content/courses/{courseId}
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/courses/docker-101", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("course status = %d, want 200", rec.Code)
	}
	var course content.Course
	if err := json.Unmarshal(rec.Body.Bytes(), &course); err != nil {
		t.Fatalf("decode course: %v", err)
	}
	if course.ID != "docker-101" || len(course.Modules) != 1 || len(course.Modules[0].Chapters) != 1 {
		t.Fatalf("unexpected course: %+v", course)
	}

	rec = doRequest(t, h, http.MethodGet, "/api/local-content/courses/unknown-course", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing course status = %d, want 404", rec.Code)
	}

	// GET /api/local-content/courses/{courseId}/assets/{assetPath...}
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/courses/docker-101/assets/images/diagram.svg", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("asset status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Fatalf("asset Content-Type = %q, want image/svg+xml", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlAsset {
		t.Fatalf("asset Cache-Control = %q, want %q", got, cacheControlAsset)
	}
	if rec.Body.String() != `<svg xmlns="http://www.w3.org/2000/svg"></svg>` {
		t.Fatalf("unexpected asset body: %q", rec.Body.String())
	}

	rec = doRequest(t, h, http.MethodGet, "/api/local-content/courses/docker-101/assets/images/missing.png", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset status = %d, want 404", rec.Code)
	}

	// GET /api/local-content/chapters/{courseId}/{chapterId}
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/chapters/docker-101/intro", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("chapter status = %d, want 200", rec.Code)
	}
	var chResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &chResp); err != nil {
		t.Fatalf("decode chapter: %v", err)
	}
	if chResp["content"] != "# Welcome to Docker\n\nHello containers.\n" {
		t.Fatalf("unexpected chapter content: %#v", chResp["content"])
	}

	rec = doRequest(t, h, http.MethodGet, "/api/local-content/chapters/docker-101/missing", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing chapter status = %d, want 404", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &chResp); err != nil {
		t.Fatalf("decode missing chapter: %v", err)
	}
	if val, exists := chResp["content"]; !exists || val != nil {
		t.Fatalf("expected content: null on 404, got %#v", chResp)
	}
	if chResp["error"] == "" {
		t.Fatalf("expected error message on chapter 404")
	}

	// GET /api/local-content/labs/{courseId}/{labId}/config
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/labs/docker-101/lab-1/config", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("lab config status = %d, want 200", rec.Code)
	}
	var cfgResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &cfgResp); err != nil {
		t.Fatalf("decode lab config: %v", err)
	}
	envMap, ok := cfgResp["environment"].(map[string]any)
	if !ok || envMap["name"] != "docker" || envMap["image"] != "labops-docker:latest" {
		t.Fatalf("unexpected resolved environment: %#v", cfgResp["environment"])
	}

	rec = doRequest(t, h, http.MethodGet, "/api/local-content/labs/docker-101/missing-lab/config", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing lab config status = %d, want 404", rec.Code)
	}

	// GET /api/local-content/labs/{courseId}/{labId}/instructions
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/labs/docker-101/lab-1/instructions", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("lab instructions status = %d, want 200", rec.Code)
	}
	var instrResp content.LabInstructions
	if err := json.Unmarshal(rec.Body.Bytes(), &instrResp); err != nil {
		t.Fatalf("decode lab instructions: %v", err)
	}
	if instrResp.LabID != "lab-1" || instrResp.ModuleID != "mod-1" || instrResp.ChapterID != "intro" || instrResp.Instructions == nil {
		t.Fatalf("unexpected lab instructions: %+v", instrResp)
	}

	rec = doRequest(t, h, http.MethodGet, "/api/local-content/labs/docker-101/missing-lab/instructions", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing lab instructions status = %d, want 404", rec.Code)
	}

	// GET /api/local-content/labs/{courseId}/{labId}/tasks
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/labs/docker-101/lab-1/tasks", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("lab tasks status = %d, want 200", rec.Code)
	}
	var tasksResp struct {
		LabID string           `json:"lab_id"`
		Tasks []map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tasksResp); err != nil {
		t.Fatalf("decode lab tasks: %v", err)
	}
	if tasksResp.LabID != "lab-1" || len(tasksResp.Tasks) != 1 || tasksResp.Tasks[0]["id"] != "task-1" {
		t.Fatalf("unexpected lab tasks: %+v", tasksResp)
	}

	rec = doRequest(t, h, http.MethodGet, "/api/local-content/labs/docker-101/missing-lab/tasks", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing lab tasks status = %d, want 404", rec.Code)
	}
}

func TestUserEndpoints(t *testing.T) {
	srv, _ := newTestServer(t)
	h := srv.Handler()

	// GET /api/user/state
	rec := doRequest(t, h, http.MethodGet, "/api/user/state", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get user state = %d, want 200", rec.Code)
	}
	var doc userstate.Document
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode user state: %v", err)
	}
	if doc.Version != 1 || doc.Profile.UserID != "local-developer" || doc.Profile.DisplayName != "Local Developer" {
		t.Fatalf("unexpected default user state: %+v", doc)
	}

	// POST /api/user/state with empty displayName keeps existing displayName
	rec = doRequest(t, h, http.MethodPost, "/api/user/state", map[string]string{"displayName": ""}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("post empty displayName = %d, want 200", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &doc)
	if doc.Profile.DisplayName != "Local Developer" {
		t.Fatalf("expected displayName unchanged, got %q", doc.Profile.DisplayName)
	}

	// POST /api/user/state with non-empty displayName updates profile
	rec = doRequest(t, h, http.MethodPost, "/api/user/state", map[string]string{"displayName": "Alice"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("post displayName = %d, want 200", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &doc)
	if doc.Profile.DisplayName != "Alice" {
		t.Fatalf("expected displayName=Alice, got %q", doc.Profile.DisplayName)
	}

	// POST /api/user/state invalid JSON -> 400
	rec = doRequest(t, h, http.MethodPost, "/api/user/state", "{bad", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json = %d, want 400", rec.Code)
	}

	// POST /api/user/enroll missing courseId -> 400
	rec = doRequest(t, h, http.MethodPost, "/api/user/enroll", map[string]string{}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("enroll missing courseId = %d, want 400", rec.Code)
	}

	// POST /api/user/enroll valid
	rec = doRequest(t, h, http.MethodPost, "/api/user/enroll", map[string]string{"courseId": "docker-101"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("enroll = %d, want 200", rec.Code)
	}
	var enrollResp struct {
		Status   string             `json:"status"`
		CourseID string             `json:"courseId"`
		State    userstate.Document `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &enrollResp); err != nil {
		t.Fatalf("decode enroll: %v", err)
	}
	if enrollResp.Status != "enrolled" || enrollResp.CourseID != "docker-101" || len(enrollResp.State.EnrolledCourses) != 1 {
		t.Fatalf("unexpected enroll response: %+v", enrollResp)
	}

	// POST /api/user/progress validation errors
	rec = doRequest(t, h, http.MethodPost, "/api/user/progress", map[string]string{"courseId": "docker-101"}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("progress missing moduleId = %d, want 400", rec.Code)
	}
	rec = doRequest(t, h, http.MethodPost, "/api/user/progress", map[string]string{"courseId": "docker-101", "moduleId": "mod-1"}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("progress missing chapterId and labId = %d, want 400", rec.Code)
	}

	// POST /api/user/progress chapter
	rec = doRequest(t, h, http.MethodPost, "/api/user/progress", map[string]string{
		"courseId":  "docker-101",
		"moduleId":  "mod-1",
		"chapterId": "intro",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("chapter progress = %d, want 200", rec.Code)
	}
	var chProgResp struct {
		Status   string                       `json:"status"`
		Progress map[string]map[string]string `json:"progress"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &chProgResp); err != nil {
		t.Fatalf("decode chapter progress: %v", err)
	}
	if chProgResp.Status != "ok" || chProgResp.Progress["mod-1"]["intro"] != "completed" {
		t.Fatalf("unexpected chapter progress: %+v", chProgResp)
	}

	// POST /api/user/progress lab
	rec = doRequest(t, h, http.MethodPost, "/api/user/progress", map[string]string{
		"courseId": "docker-101",
		"moduleId": "mod-1",
		"labId":    "lab-1",
		"status":   "in_progress",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("lab progress = %d, want 200", rec.Code)
	}
	var labProgResp struct {
		Status       string                       `json:"status"`
		LabsProgress map[string]map[string]string `json:"labsProgress"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &labProgResp); err != nil {
		t.Fatalf("decode lab progress: %v", err)
	}
	if labProgResp.Status != "ok" || labProgResp.LabsProgress["mod-1"]["lab-1"] != "in_progress" {
		t.Fatalf("unexpected lab progress: %+v", labProgResp)
	}

	// Verify final persisted state via GET /api/user/state
	rec = doRequest(t, h, http.MethodGet, "/api/user/state", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("final get user state = %d, want 200", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &doc)
	if doc.Profile.DisplayName != "Alice" ||
		doc.CourseProgress["docker-101"]["mod-1"]["intro"] != "completed" ||
		doc.LabProgress["docker-101"]["mod-1"]["lab-1"] != "in_progress" {
		t.Fatalf("unexpected persisted user state: %+v", doc)
	}
}

func TestWSProxyNotConfigured(t *testing.T) {
	// Server with no OrchestratorURL → /ws/terminal returns 503.
	srv := New(Options{
		ContentStore: content.NewStore(t.TempDir()),
		UserStore:    userstate.NewStore(t.TempDir()),
	})
	rec := doRequest(t, srv.Handler(), "GET", "/ws/terminal", nil, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503, got %d", rec.Code)
	}
}

func TestOrchestratorProxyRoutes(t *testing.T) {
	srv := New(Options{
		ContentStore: content.NewStore(t.TempDir()),
		UserStore:    userstate.NewStore(t.TempDir()),
	})
	for _, path := range []string{"/health", "/health/images", "/labs", "/labs/by_key", "/demos", "/demos/demo-1/reset", "/schemas/yaml", "/schemas/sample"} {
		rec := doRequest(t, srv.Handler(), http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s: want 503, got %d", path, rec.Code)
		}
	}
}

func TestOrchestratorProxyForwardsRoutes(t *testing.T) {
	type request struct {
		method string
		path   string
		want   string
	}
	cases := []request{
		{http.MethodGet, "/health/images", "/health/images"},
		{http.MethodGet, "/labs/by_key?user_id=u&lab_id=l", "/labs/by_key?user_id=u&lab_id=l"},
		{http.MethodPost, "/demos/demo-1/reset?user_id=u", "/demos/demo-1/reset?user_id=u"},
		{http.MethodGet, "/schemas/yaml", "/schemas/yaml"},
	}

	seen := make([]string, 0, len(cases))
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		seen = append(seen, req.URL.RequestURI())
		rec := httptest.NewRecorder()
		rec.WriteHeader(http.StatusOK)
		_, _ = rec.WriteString("ok")
		res := rec.Result()
		return res, nil
	})}

	srv := New(Options{
		ContentStore:           content.NewStore(t.TempDir()),
		UserStore:              userstate.NewStore(t.TempDir()),
		OrchestratorURL:        "http://orchestrator.invalid:8000",
		OrchestratorHTTPClient: client,
	})

	for _, tc := range cases {
		rec := doRequest(t, srv.Handler(), tc.method, tc.path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d body=%s", tc.path, rec.Code, rec.Body.String())
		}
	}
	if len(seen) != len(cases) {
		t.Fatalf("want %d upstream requests, got %d: %v", len(cases), len(seen), seen)
	}
	for i, tc := range cases {
		if seen[i] != tc.want {
			t.Fatalf("request %d: want upstream URI %q, got %q", i, tc.want, seen[i])
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitProxyNotConfigured(t *testing.T) {
	// Server with no GitURL → /git/ returns 503.
	srv := New(Options{
		ContentStore: content.NewStore(t.TempDir()),
		UserStore:    userstate.NewStore(t.TempDir()),
	})
	rec := doRequest(t, srv.Handler(), "GET", "/git/some/repo", nil, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503, got %d", rec.Code)
	}
}

func TestGitProxyStripsPrefix(t *testing.T) {
	// Upstream stub records the path it received; verify /git prefix is stripped.
	// We use net.Pipe to avoid binding a real TCP port (Windows sandbox blocks loopback TCP).
	var capturedPath string
	stubHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	})

	// Build an in-memory stub server over a net.Pipe listener.
	pl := newPipeListener()
	stub := httptest.NewUnstartedServer(stubHandler)
	stub.Listener = pl
	stub.Start()
	t.Cleanup(stub.Close)

	// Build an HTTP client that dials through the pipe instead of TCP.
	pipeClient := &http.Client{
		Transport: &http.Transport{
			DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return pl.Dial()
			},
		},
	}

	srv := New(Options{
		ContentStore:  content.NewStore(t.TempDir()),
		UserStore:     userstate.NewStore(t.TempDir()),
		GitURL:        stub.URL,
		GitHTTPClient: pipeClient,
	})
	rec := doRequest(t, srv.Handler(), "GET", "/git/owner/repo.git/info/refs", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if capturedPath != "/owner/repo.git/info/refs" {
		t.Fatalf("want captured path /owner/repo.git/info/refs, got %q", capturedPath)
	}
}

func TestUIHandlerMount(t *testing.T) {
	uiStub := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ui:" + r.URL.Path))
	})
	srv := New(Options{
		ContentStore: content.NewStore(t.TempDir()),
		UserStore:    userstate.NewStore(t.TempDir()),
		UIHandler:    uiStub,
	})
	h := srv.Handler()

	rec := doRequest(t, h, http.MethodGet, "/dashboard", nil, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "ui:/dashboard" {
		t.Fatalf("GET /dashboard = %d %q, want 200 ui:/dashboard", rec.Code, rec.Body.String())
	}

	// Specific /api routes still take precedence over UI fallback
	rec = doRequest(t, h, http.MethodGet, "/api/local-content/version", nil, nil)
	if rec.Code != http.StatusOK || rec.Body.String() == "ui:/api/local-content/version" {
		t.Fatalf("GET /api/local-content/version fell through to UI: %d %q", rec.Code, rec.Body.String())
	}
}

// pipeListener is a net.Listener backed by net.Pipe, with no real TCP socket.
type pipeListener struct {
	ch     chan net.Conn
	closed chan struct{}
	addr   pipeAddr
}

func newPipeListener() *pipeListener {
	return &pipeListener{
		ch:     make(chan net.Conn, 8),
		closed: make(chan struct{}),
		addr:   pipeAddr{},
	}
}

// Dial creates a connected pair and queues the server-side end in the listener.
func (l *pipeListener) Dial() (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.ch <- server:
	case <-l.closed:
		client.Close()
		server.Close()
		return nil, net.ErrClosed
	}
	return client, nil
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	select {
	case <-l.closed:
	default:
		close(l.closed)
	}
	return nil
}

func (l *pipeListener) Addr() net.Addr { return l.addr }

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }
