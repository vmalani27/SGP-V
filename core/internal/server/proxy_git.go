// Package server provides the LabOps HTTP server and proxy handlers.
package server

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// hopByHopHeaders lists headers that must not be forwarded by a proxy.
// See RFC 7230 §6.1 and RFC 2616 §13.5.1.
var hopByHopHeaders = map[string]bool{
	"Connection":          true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailers":            true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
}

// gitClient is the shared HTTP client used for git proxy requests.
// 60-second timeout matches nginx upstream configuration.
var gitClient = &http.Client{Timeout: 60 * time.Second}

// maxGitBodyBytes is the maximum accepted request body size (100 MB, matching nginx).
const maxGitBodyBytes = 100 << 20

// handleGitProxy reverse-proxies HTTP requests to the configured git server.
//
// It strips the leading "/git" prefix from the request path before forwarding,
// mirroring the behaviour of the nginx location block that strips the prefix
// before proxying to git-server:3000.
//
// On success the upstream status, response headers, and body are copied
// verbatim to the browser. On failure a JSON error body is returned.
func (s *Server) handleGitProxy(w http.ResponseWriter, r *http.Request) {
	if s.gitURL == "" {
		writeError(w, http.StatusServiceUnavailable, "git server not configured")
		return
	}

	// Strip the "/git" prefix; keep the leading "/" of the remainder.
	strippedPath := strings.TrimPrefix(r.URL.Path, "/git")
	if strippedPath == "" {
		strippedPath = "/"
	}

	// Build upstream URL.
	upstreamBase, err := url.Parse(s.gitURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "invalid git server URL")
		return
	}
	upstreamURL := *upstreamBase
	upstreamURL.Path = strippedPath
	upstreamURL.RawQuery = r.URL.RawQuery

	// Cap request body to 100 MB.
	var body io.Reader
	if r.Body != nil {
		body = io.LimitReader(r.Body, maxGitBodyBytes)
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL.String(), body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("could not build upstream request: %v", err))
		return
	}

	// Copy non-hop-by-hop request headers.
	for key, vals := range r.Header {
		if hopByHopHeaders[key] {
			continue
		}
		for _, v := range vals {
			req.Header.Add(key, v)
		}
	}

	// Set Host to the git server's host so upstream receives the correct Host header.
	req.Host = upstreamBase.Host

	// Execute upstream request.
	resp, err := s.gitClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("git server unavailable: %v", err))
		return
	}
	defer resp.Body.Close() //nolint:errcheck

	// Copy non-hop-by-hop response headers.
	for key, vals := range resp.Header {
		if hopByHopHeaders[key] {
			continue
		}
		for _, v := range vals {
			w.Header().Add(key, v)
		}
	}

	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
