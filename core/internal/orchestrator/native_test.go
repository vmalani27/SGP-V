package orchestrator

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func testService(runner func(...string) (string, string, error)) *Service {
	if runner == nil {
		runner = func(...string) (string, string, error) { return "", "", nil }
	}
	return &Service{
		cfg: Config{
			Channel:           "dev",
			Registry:          "public.ecr.aws/i9t1l0m7",
			AllowedSecrets:    map[string]bool{"local-dev-super-secret": true},
			LabPrefix:         "labops-lab",
			DemoPrefix:        "labops-demo",
			MaxConcurrentLabs: 5,
			LabTimeout:        40 * time.Minute,
			DemoTimeout:       30 * time.Minute,
		},
		cliRunner: runner,
		sessions:  map[string]LabSession{},
		keyLocks:  map[string]*sync.Mutex{},
	}
}

func TestAuthRequiresSecret(t *testing.T) {
	service := testService(nil)
	handler := service.Handler()

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/schemas/yaml", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", response.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/schemas/yaml", nil)
	request.Header.Set("Authorization", "Bearer local-dev-super-secret")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
}

func TestHealthDegraded(t *testing.T) {
	service := testService(func(...string) (string, string, error) {
		return "", "docker unavailable", errors.New("exit status 1")
	})
	response := httptest.NewRecorder()
	service.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"status":"degraded"`) {
		t.Fatalf("expected degraded status, got %s", response.Body.String())
	}
}

func TestResolveImageAliases(t *testing.T) {
	cases := map[string]string{
		"docker-basic":        "labops-docker:latest",
		"linux-fundamentals":  "labops-centos:latest",
		"git-fundamentals":    "labops-git-fundamentals:latest",
		"custom-image:latest": "custom-image:latest",
	}
	for input, expected := range cases {
		if actual := resolveImage(input, "", ""); actual != expected {
			t.Fatalf("resolveImage(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestParseCreatedAtTruncatesNanoseconds(t *testing.T) {
	parsed := parseCreatedAt("2026-01-02T03:04:05.123456789Z")
	expected := time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)
	if !parsed.Equal(expected) {
		t.Fatalf("parseCreatedAt() = %s, want %s", parsed.Format(time.RFC3339Nano), expected.Format(time.RFC3339Nano))
	}
}

func TestStartLabReusesExistingContainer(t *testing.T) {
	inspect := `{
		"Id":"abcdef1234567890",
		"Name":"/labops-lab-abc123",
		"Created":"2026-01-02T03:04:05.123456789Z",
		"State":{"Running":true,"Status":"running"},
		"Config":{"Image":"labops-docker:latest","Labels":{"com.labops.user_id":"u1","com.labops.lab_id":"lab-1"}},
		"NetworkSettings":{"IPAddress":"172.18.0.5","Networks":{"labops-net":{"IPAddress":"172.18.0.5"}}}
	}`
	service := testService(func(args ...string) (string, string, error) {
		if args[0] == "ps" {
			if strings.Contains(strings.Join(args, " "), "labops-lab") {
				return "labops-lab-abc123", "", nil
			}
			return "", "", nil
		}
		if args[0] == "container" && args[1] == "inspect" {
			return inspect, "", nil
		}
		return "", "", nil
	})

	body := bytes.NewBufferString(`{"lab_id":"lab-1","user_id":"u1"}`)
	request := httptest.NewRequest(http.MethodPost, "/labs", body)
	request.Header.Set("Authorization", "Bearer local-dev-super-secret")
	response := httptest.NewRecorder()
	service.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	var session LabSession
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if session.SessionID != "abc123" {
		t.Fatalf("expected reused session abc123, got %s", session.SessionID)
	}
	if session.Status != StatusRunning {
		t.Fatalf("expected running session, got %s", session.Status)
	}
}
