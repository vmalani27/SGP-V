// Package server provides the LabOps HTTP server and proxy handlers.
package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// handleWSTerminal tunnels a WebSocket connection from the browser to the
// orchestrator's /ws/terminal endpoint using raw TCP hijacking.
//
// Flow:
//  1. Validate the Upgrade: websocket header.
//  2. Dial a raw TCP connection to the orchestrator.
//  3. Send a hand-crafted HTTP/1.1 upgrade request upstream.
//  4. Read the upstream's 101 response.
//  5. Hijack the browser connection and write the 101 response.
//  6. Bidirectionally pipe data until either side closes.
func (s *Server) handleWSTerminal(w http.ResponseWriter, r *http.Request) {
	if s.orchURL == "" {
		writeError(w, http.StatusServiceUnavailable, "orchestrator not configured")
		return
	}

	// 1. Require Upgrade: websocket
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		writeError(w, http.StatusBadRequest, "missing Upgrade: websocket header")
		return
	}

	// Parse the orchestrator URL to extract host:port.
	parsed, err := url.Parse(s.orchURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "invalid orchestrator URL")
		return
	}
	host := parsed.Host
	if host == "" {
		writeError(w, http.StatusInternalServerError, "orchestrator URL has no host")
		return
	}
	// Ensure host includes port; default ports for http/ws = 80, https/wss = 443.
	if _, _, err := net.SplitHostPort(host); err != nil {
		switch parsed.Scheme {
		case "https", "wss":
			host = net.JoinHostPort(host, "443")
		default:
			host = net.JoinHostPort(host, "80")
		}
	}

	// 2. Dial upstream TCP connection.
	upstream, err := net.Dial("tcp", host)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("cannot reach orchestrator: %v", err))
		return
	}
	defer upstream.Close() //nolint:errcheck

	// 3. Build and send the HTTP/1.1 upgrade request to upstream.
	upstreamPath := "/ws/terminal"
	if r.URL.RawQuery != "" {
		upstreamPath += "?" + r.URL.RawQuery
	}
	var sb strings.Builder
	sb.WriteString("GET " + upstreamPath + " HTTP/1.1\r\n")
	sb.WriteString("Host: " + host + "\r\n")
	sb.WriteString("Upgrade: websocket\r\n")
	sb.WriteString("Connection: Upgrade\r\n")
	for _, hdr := range []string{"Sec-WebSocket-Key", "Sec-WebSocket-Version", "Sec-WebSocket-Protocol", "Sec-WebSocket-Extensions"} {
		if v := r.Header.Get(hdr); v != "" {
			sb.WriteString(hdr + ": " + v + "\r\n")
		}
	}
	sb.WriteString("\r\n")
	if _, err := io.WriteString(upstream, sb.String()); err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("upstream write error: %v", err))
		return
	}

	// 4. Read the upstream HTTP response.
	upReader := bufio.NewReader(upstream)
	upResp, err := http.ReadResponse(upReader, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("upstream response error: %v", err))
		return
	}

	// 5. If upstream did not return 101, relay the error to the browser.
	if upResp.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(upResp.Body)
		upResp.Body.Close() //nolint:errcheck
		w.WriteHeader(upResp.StatusCode)
		_, _ = w.Write(body)
		return
	}
	upResp.Body.Close() //nolint:errcheck

	// 6. Hijack the browser connection.
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		writeError(w, http.StatusInternalServerError, "server does not support hijacking")
		return
	}
	browserConn, brw, err := hijacker.Hijack()
	if err != nil {
		// Response already hijacked or headers sent; nothing we can do.
		return
	}
	defer browserConn.Close() //nolint:errcheck

	// 7. Send the 101 Switching Protocols response to the browser.
	var resp strings.Builder
	resp.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	resp.WriteString("Upgrade: websocket\r\n")
	resp.WriteString("Connection: Upgrade\r\n")
	for _, hdr := range []string{"Sec-WebSocket-Accept", "Sec-WebSocket-Protocol", "Sec-WebSocket-Extensions"} {
		if v := upResp.Header.Get(hdr); v != "" {
			resp.WriteString(hdr + ": " + v + "\r\n")
		}
	}
	resp.WriteString("\r\n")
	if _, err := io.WriteString(brw, resp.String()); err != nil {
		return
	}
	if err := brw.Flush(); err != nil {
		return
	}

	// 8. Bidirectional copy until either side closes.
	done := make(chan struct{}, 2)
	copyHalf := func(dst io.Writer, src io.Reader) {
		_, _ = io.Copy(dst, src)
		done <- struct{}{}
	}
	go copyHalf(upstream, brw)
	go copyHalf(brw, upReader)
	<-done
	// Closing both connections (deferred above) will unblock the other goroutine.
}
