package orchestrator

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// roundTripFunc lets us build an http.RoundTripper from a plain function.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// handlerTransport returns an http.RoundTripper that serves requests directly
// through the given http.Handler without opening any TCP socket.
// This is necessary in sandbox environments where outbound TCP to 127.0.0.1 is blocked.
func handlerTransport(h http.Handler) http.RoundTripper {
	return roundTripFunc(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		res := rec.Result()
		// Copy body so it can be read by the caller.
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, res.Body)
		_ = res.Body.Close()
		res.Body = io.NopCloser(&buf)
		return res, nil
	})
}

// stubProxy creates a Proxy whose HTTP client routes requests directly through
// the stub handler without dialling any TCP socket.
func stubProxy(t *testing.T, stub *httptest.Server) *Proxy {
	t.Helper()
	client := &http.Client{Transport: handlerTransport(stub.Config.Handler)}
	return NewWithClient(stub.URL, client)
}

// TestProxyForwardsPath verifies that the path, method, and a custom header
// reach the upstream stub unchanged.
func TestProxyForwardsPath(t *testing.T) {
	const wantPath = "/labs/abc-123"
	const wantHeader = "x-orchestrator-secret"
	const wantHeaderVal = "supersecret"

	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wantPath {
			t.Errorf("got path %q, want %q", r.URL.Path, wantPath)
		}
		if r.Method != http.MethodGet {
			t.Errorf("got method %q, want GET", r.Method)
		}
		if got := r.Header.Get(wantHeader); got != wantHeaderVal {
			t.Errorf("got header %q = %q, want %q", wantHeader, got, wantHeaderVal)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(stub.Close)

	p := stubProxy(t, stub)

	req := httptest.NewRequest(http.MethodGet, wantPath, nil)
	req.Header.Set(wantHeader, wantHeaderVal)
	rec := httptest.NewRecorder()

	p.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("got status %d, want 200", rec.Code)
	}
}

// TestProxyForwardsQueryString verifies that query parameters are forwarded verbatim.
func TestProxyForwardsQueryString(t *testing.T) {
	const wantQuery = "token=abc&foo=bar"

	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.RawQuery; got != wantQuery {
			t.Errorf("got query %q, want %q", got, wantQuery)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(stub.Close)

	p := stubProxy(t, stub)

	req := httptest.NewRequest(http.MethodGet, "/labs?"+wantQuery, nil)
	rec := httptest.NewRecorder()

	p.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("got status %d, want 200", rec.Code)
	}
}

// TestProxyReturnsUpstreamStatus verifies that a non-2xx status from the stub
// is relayed back unchanged to the caller.
func TestProxyReturnsUpstreamStatus(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(stub.Close)

	p := stubProxy(t, stub)

	req := httptest.NewRequest(http.MethodGet, "/labs/missing", nil)
	rec := httptest.NewRecorder()

	p.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("got status %d, want 404", rec.Code)
	}
}

// TestProxyUpstreamDown verifies that when the upstream is unreachable the proxy
// returns 502 with a JSON error body containing "upstream unavailable".
// Uses an erroring RoundTripper to simulate a connection failure without TCP.
func TestProxyUpstreamDown(t *testing.T) {
	failTransport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, &unavailableError{"simulated dial failure"}
	})
	p := NewWithClient("http://legacy-orchestrator.invalid:8000", &http.Client{Transport: failTransport})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	p.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("got status %d, want 502", rec.Code)
	}

	body, _ := io.ReadAll(rec.Body)
	var payload map[string]string
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("response body is not valid JSON: %v — body: %s", err, body)
	}
	errMsg, ok := payload["error"]
	if !ok {
		t.Fatalf("JSON body missing 'error' key: %s", body)
	}
	if !strings.Contains(errMsg, "upstream unavailable") {
		t.Errorf("error message %q does not contain 'upstream unavailable'", errMsg)
	}
}

// unavailableError is a simple error type used to simulate upstream dial failures.
type unavailableError struct{ msg string }

func (e *unavailableError) Error() string { return e.msg }

// TestProxyStripsHopByHop verifies that hop-by-hop headers returned by the
// upstream (e.g. Connection: keep-alive) are NOT forwarded to the caller.
func TestProxyStripsHopByHop(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Custom", "preserved")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(stub.Close)

	p := stubProxy(t, stub)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	p.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("got status %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Connection"); got != "" {
		t.Errorf("Connection header should be stripped, got %q", got)
	}
	if got := rec.Header().Get("X-Custom"); got != "preserved" {
		t.Errorf("X-Custom header should be preserved, got %q", got)
	}
}
