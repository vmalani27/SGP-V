package orchestrator

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLabProxyForwardsRequestWithoutSecret(t *testing.T) {
	inspect := `{
		"Id":"abcdef1234567890",
		"Name":"/labops-lab-abc123",
		"Created":"2026-01-02T03:04:05Z",
		"State":{"Running":true,"Status":"running"},
		"Config":{"Image":"labops-docker:latest","Labels":{}},
		"NetworkSettings":{"IPAddress":"10.0.0.5","Networks":{}}
	}`
	service := testService(func(args ...string) (string, string, error) {
		return inspect, "", nil
	})
	service.proxyClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: http.StatusAccepted,
			Header:     http.Header{"X-Proxied": []string{"yes"}},
			Body:       io.NopCloser(strings.NewReader(fmt.Sprintf("%s %s?%s %s", req.Method, req.URL.Path, req.URL.RawQuery, string(body)))),
			Request:    req,
		}, nil
	})}
	request := httptest.NewRequest(http.MethodPost, "/labs/abc123/proxy/8080/hello?x=1", strings.NewReader("ping"))
	response := httptest.NewRecorder()
	service.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", response.Code, response.Body.String())
	}
	if response.Header().Get("X-Proxied") != "yes" {
		t.Fatalf("expected proxied header, got %q", response.Header().Get("X-Proxied"))
	}
	if got, want := response.Body.String(), "POST /hello?x=1 ping"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}

func TestProxyRoutesDoNotRequireSecret(t *testing.T) {
	service := testService(func(...string) (string, string, error) {
		return "", "not found", fmt.Errorf("exit status 1")
	})
	for _, path := range []string{"/labs/missing/proxy/8080", "/demos/missing/proxy/8080"} {
		response := httptest.NewRecorder()
		service.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code == http.StatusUnauthorized {
			t.Fatalf("%s unexpectedly required secret auth", path)
		}
		if response.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d", path, response.Code)
		}
	}
}
