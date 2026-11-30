// Package orchestrator provides an HTTP reverse proxy that forwards requests
// to the Python FastAPI orchestrator service.
package orchestrator

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// hopByHop is the set of headers that must never be forwarded between hops.
// See RFC 7230 §6.1.
var hopByHop = map[string]bool{
	"Connection":          true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailers":            true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
}

// Proxy is a reverse-HTTP proxy that forwards requests to the orchestrator.
type Proxy struct {
	baseURL string       // legacy Python orchestrator base URL
	client  *http.Client // configurable for tests
}

// New returns a Proxy targeting baseURL (no trailing slash).
// The upstream HTTP client is configured with a 300-second timeout.
func New(baseURL string) *Proxy {
	return &Proxy{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: 300 * time.Second,
		},
	}
}

// NewWithClient returns a Proxy targeting baseURL using the given HTTP client.
func NewWithClient(baseURL string, client *http.Client) *Proxy {
	return &Proxy{baseURL: baseURL, client: client}
}

// Handler returns an http.Handler that:
//  1. Strips nothing from the path.
//  2. Copies all incoming request headers (including Authorization, x-orchestrator-secret).
//  3. Copies the query string verbatim.
//  4. Copies the full response status, headers (excluding hop-by-hop), and body back to the caller.
//  5. On upstream connection failure returns 502 {"error": "upstream unavailable: <reason>"}.
//  6. Uses the 300s timeout configured on the upstream HTTP client.
func (p *Proxy) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Build target URL.
		target, err := url.Parse(p.baseURL)
		if err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("bad proxy baseURL: %v", err))
			return
		}
		target.Path = r.URL.Path
		target.RawQuery = r.URL.RawQuery

		// Build the upstream request; pass body through for methods that carry one.
		upReq, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), r.Body)
		if err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("could not build upstream request: %v", err))
			return
		}

		// Copy all incoming headers except hop-by-hop.
		copyHeaders(upReq.Header, r.Header)

		// Forward to upstream.
		resp, err := p.client.Do(upReq)
		if err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("upstream unavailable: %v", err))
			return
		}
		defer resp.Body.Close()

		// Copy response headers (excluding hop-by-hop) to the caller.
		copyHeaders(w.Header(), resp.Header)

		w.WriteHeader(resp.StatusCode)

		// Stream the body.
		_, _ = io.Copy(w, resp.Body)
	})
}

// copyHeaders copies headers from src to dst, skipping hop-by-hop entries.
func copyHeaders(dst, src http.Header) {
	for k, vv := range src {
		if hopByHop[http.CanonicalHeaderKey(k)] {
			continue
		}
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

// writeError writes a JSON error body with the given status code.
func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body, _ := json.Marshal(map[string]string{"error": msg})
	_, _ = w.Write(body)
}
