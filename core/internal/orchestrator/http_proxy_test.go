package orchestrator

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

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

func TestProxyErrorIncludesCLIReasonWhenNoIP(t *testing.T) {
	inspect := `{
		"Id":"abcdef1234567890",
		"Name":"/labops-lab-noip",
		"Created":"2026-01-02T03:04:05Z",
		"State":{"Running":true,"Status":"running"},
		"Config":{"Image":"labops-docker:latest","Labels":{}},
		"NetworkSettings":{"IPAddress":"","Networks":{}}
	}`
	service := testService(func(args ...string) (string, string, error) {
		return inspect, "", nil
	})
	request := httptest.NewRequest(http.MethodGet, "/labs/noip/proxy/8080/health", nil)
	response := httptest.NewRecorder()
	service.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", response.Code)
	}
	if strings.Contains(response.Body.String(), "<nil>") {
		t.Fatalf("proxy error should not contain <nil>: %s", response.Body.String())
	}
}

func TestProxyRewritesRootRelativeRedirects(t *testing.T) {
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
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"/dashboard?ok=1"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	})}
	request := httptest.NewRequest(http.MethodGet, "/labs/abc123/proxy/8080/", nil)
	response := httptest.NewRecorder()
	service.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", response.Code)
	}
	if got, want := response.Header().Get("Location"), "/labs/abc123/proxy/8080/dashboard?ok=1"; got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}
}

func TestStripInterimHTTPBlocksHandlesChunkedResponse(t *testing.T) {
	raw := "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n\r\n"
	stripped := stripInterimHTTPBlocks([]byte(raw))
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil)
	resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(stripped)), req)
	if err != nil {
		t.Fatalf("ReadResponse: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(body) != "hello" {
		t.Fatalf("body = %q, want %q", string(body), "hello")
	}
}
