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

	"labops/internal/config"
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

func TestRunContainerRequiresSysboxRuntime(t *testing.T) {
	var runArgs []string
	inspect := `{"Id":"container-id","Name":"/labops-lab-test","Created":"2026-01-02T03:04:05Z","State":{"Running":true,"Status":"running"},"Config":{"Image":"labops-docker:latest","Labels":{}},"NetworkSettings":{"IPAddress":""}}`
	service := testService(func(args ...string) (string, string, error) {
		switch args[0] {
		case "network":
			return "", "not found", errors.New("network not found")
		case "run":
			runArgs = append([]string(nil), args...)
			return "container-id", "", nil
		case "container":
			return inspect, "", nil
		default:
			return "", "unexpected command", errors.New("unexpected command")
		}
	})

	if _, err := service.runContainer("labops-docker:latest", "labops-lab-test", nil); err != nil {
		t.Fatalf("runContainer() error = %v", err)
	}
	joined := strings.Join(runArgs, " ")
	if !strings.Contains(joined, "--runtime sysbox-runc") {
		t.Fatalf("container args %q do not require sysbox-runc", joined)
	}
	if strings.Contains(joined, "--privileged") {
		t.Fatalf("container args %q unexpectedly enable privileged mode", joined)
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

func TestConfigFromRespectsCustomSecret(t *testing.T) {
	t.Setenv("ORCHESTRATOR_SECRET", "custom-secret-123")
	t.Setenv("ALLOWED_ORCHESTRATOR_SECRETS", "")
	cfg := ConfigFrom(config.Config{Channel: "dev"}, "")
	if !cfg.AllowedSecrets["custom-secret-123"] {
		t.Fatal("expected custom ORCHESTRATOR_SECRET to be allowed")
	}
	if cfg.AllowedSecrets["local-dev-super-secret"] {
		t.Fatal("default secret should not be allowed when ORCHESTRATOR_SECRET is overridden")
	}
	if cfg.AllowedSecrets["vansh-is-smart"] {
		t.Fatal("hardcoded legacy secret should never be allowed")
	}
}

func TestStartLabCleansUpContainerOnSetupFailure(t *testing.T) {
	var removed string
	inspect := `{
		"Id":"abcdef1234567890",
		"Name":"/labops-lab-created",
		"Created":"2026-01-02T03:04:05Z",
		"State":{"Running":true,"Status":"running"},
		"Config":{"Image":"labops-docker:latest","Labels":{"com.labops.user_id":"u1","com.labops.lab_id":"lab-1"}},
		"NetworkSettings":{"IPAddress":"172.18.0.5","Networks":{"labops-net":{"IPAddress":"172.18.0.5"}}}
	}`
	service := testService(func(args ...string) (string, string, error) {
		switch args[0] {
		case "ps":
			return "", "", nil
		case "image":
			return "{}", "", nil
		case "network":
			return "[]", "", nil
		case "run":
			return "abcdef123456", "", nil
		case "container":
			return inspect, "", nil
		case "exec":
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "bad-setup") {
				return "", "boom", errors.New("exit status 1")
			}
			return "", "", nil
		case "rm":
			removed = args[len(args)-1]
			return "", "", nil
		default:
			return "", "", nil
		}
	})

	body := bytes.NewBufferString(`{"lab_id":"lab-1","user_id":"u1","setup":[{"command":"bad-setup"}]}`)
	request := httptest.NewRequest(http.MethodPost, "/labs", body)
	request.Header.Set("Authorization", "Bearer local-dev-super-secret")
	response := httptest.NewRecorder()
	service.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", response.Code, response.Body.String())
	}
	if removed == "" {
		t.Fatal("expected failed container to be removed")
	}
	if len(service.allSessions()) != 0 {
		t.Fatalf("expected failed session to be deleted, got %d sessions", len(service.allSessions()))
	}
}

func TestEvictOldestContainersRemovesOnlyExcess(t *testing.T) {
	var removed []string
	service := testService(func(args ...string) (string, string, error) {
		if args[0] == "rm" {
			removed = append(removed, args[len(args)-1])
		}
		return "", "", nil
	})
	service.putSession(LabSession{SessionID: "old", ContainerName: "labops-lab-old"})
	service.putSession(LabSession{SessionID: "new", ContainerName: "labops-lab-new"})

	containers := []containerInfo{
		{Name: "labops-lab-new", Created: "2026-01-02T03:05:00Z"},
		{Name: "labops-lab-old", Created: "2026-01-02T03:04:00Z"},
	}
	service.evictOldestContainers(containers, 1)
	if len(removed) != 1 || removed[0] != "labops-lab-old" {
		t.Fatalf("expected only labops-lab-old removed, got %v", removed)
	}
	if _, ok := service.getSession("old"); ok {
		t.Fatal("expected evicted session old to be removed from sessions")
	}
	if _, ok := service.getSession("new"); !ok {
		t.Fatal("expected newer session new to remain in sessions")
	}
}

func TestGetLabSyncsStoppedStatusAndDeletesMissing(t *testing.T) {
	state := "stopped"
	service := testService(func(args ...string) (string, string, error) {
		if args[0] == "container" && args[1] == "inspect" {
			if state == "stopped" {
				return `{"Id":"1","Name":"/labops-lab-s1","Created":"2026-01-02T03:04:05Z","State":{"Running":false,"Status":"exited"},"Config":{"Image":"labops-centos:latest","Labels":{}},"NetworkSettings":{}}`, "", nil
			}
			return "", "No such container", errors.New("exit status 1")
		}
		return "", "", nil
	})
	service.putSession(LabSession{SessionID: "s1", ContainerName: "labops-lab-s1", Status: StatusRunning})

	req := httptest.NewRequest(http.MethodGet, "/labs/s1", nil)
	req.Header.Set("Authorization", "Bearer local-dev-super-secret")
	rec := httptest.NewRecorder()
	service.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var session LabSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if session.Status != StatusStopped {
		t.Fatalf("expected stopped status, got %s", session.Status)
	}

	state = "missing"
	rec2 := httptest.NewRecorder()
	service.Handler().ServeHTTP(rec2, req)
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when container gone, got %d", rec2.Code)
	}
	if _, ok := service.getSession("s1"); ok {
		t.Fatal("expected missing session to be deleted")
	}
}

func TestListeningPortsBatchesProbeInSingleExec(t *testing.T) {
	execCalls := 0
	service := testService(func(args ...string) (string, string, error) {
		if args[0] == "container" && args[1] == "inspect" {
			return `{"Id":"1","Name":"/labops-lab-p1","Created":"2026-01-02T03:04:05Z","State":{"Running":true,"Status":"running"},"Config":{"Image":"labops-docker:latest","Labels":{}},"NetworkSettings":{}}`, "", nil
		}
		if args[0] == "exec" {
			execCalls++
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "docker ps") {
				return "0.0.0.0:8080->80/tcp", "", nil
			}
			if strings.Contains(joined, "/proc/net/tcp") {
				return "  0: 00000000:1388 00000000:0000 0A\n", "", nil
			}
			if strings.Contains(joined, "/dev/tcp/127.0.0.1/") {
				return "5000\n", "", nil
			}
		}
		return "", "", nil
	})

	ports := service.listeningPorts("labops-lab-p1")
	if execCalls != 3 {
		t.Fatalf("expected 3 batched exec calls (docker ps, /proc/net/tcp, batch probe), got %d", execCalls)
	}
	if len(ports) != 2 || ports[0] != 5000 || ports[1] != 8080 {
		t.Fatalf("unexpected ports: %v", ports)
	}
}

func TestDemoOpenPortsEndpoint(t *testing.T) {
	inspect := `{
		"Id":"d1",
		"Name":"/labops-demo-d1",
		"Created":"2026-01-02T03:04:05Z",
		"State":{"Running":true,"Status":"running"},
		"Config":{"Image":"labops-centos:latest","Labels":{"com.labops.user_id":"u1","com.labops.demo_id":"demo-1"}},
		"NetworkSettings":{}
	}`
	service := testService(func(args ...string) (string, string, error) {
		switch args[0] {
		case "ps":
			if strings.Contains(strings.Join(args, " "), "labops-demo") {
				return "labops-demo-d1", "", nil
			}
			return "", "", nil
		case "container":
			if args[len(args)-1] == "labops-demo-d1" {
				return inspect, "", nil
			}
			return "", "No such container", errors.New("exit status 1")
		case "exec":
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "/dev/tcp/127.0.0.1/") {
				return "8080\n", "", nil
			}
			return "", "", nil
		default:
			return "", "", nil
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/demos/demo-1/open-ports?user_id=u1", nil)
	req.Header.Set("Authorization", "Bearer local-dev-super-secret")
	rec := httptest.NewRecorder()
	service.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"open_ports":[8080]`) {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestListeningPortsEmptyReturnsEmptyArray(t *testing.T) {
	inspect := `{"Id":"1","Name":"/labops-demo-d1","Created":"2026-01-02T03:04:05Z","State":{"Running":true,"Status":"running"},"Config":{"Image":"labops-ubuntu:latest","Labels":{"com.labops.demo_id":"demo-empty"}},"NetworkSettings":{}}`
	service := testService(func(args ...string) (string, string, error) {
		switch args[0] {
		case "ps":
			return "labops-demo-d1", "", nil
		case "container":
			if args[len(args)-1] == "labops-demo-d1" {
				return inspect, "", nil
			}
			return "", "No such container", errors.New("exit status 1")
		default:
			return "", "", nil
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/demos/demo-empty/open-ports", nil)
	req.Header.Set("Authorization", "Bearer local-dev-super-secret")
	rec := httptest.NewRecorder()
	service.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"open_ports":[]`) {
		t.Fatalf("expected open_ports to be [] rather than null, got %s", rec.Body.String())
	}
}
