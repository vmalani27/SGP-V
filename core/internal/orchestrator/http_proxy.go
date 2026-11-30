package orchestrator

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func (s *Service) runCLIWithInput(timeout time.Duration, input []byte, args ...string) cliResult {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var cmd *exec.Cmd
	fullArgs := args
	if s.cfg.WSLDistro != "" && s.cfg.WSLDistro != "native" {
		fullArgs = append([]string{"-d", s.cfg.WSLDistro, "docker"}, args...)
		cmd = exec.CommandContext(ctx, "wsl.exe", fullArgs...)
	} else {
		cmd = exec.CommandContext(ctx, "docker", fullArgs...)
	}
	cmd.Stdin = bytes.NewReader(input)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		code = -1
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		}
	}
	return cliResult{stdout: outBuf.String(), stderr: strings.TrimSpace(errBuf.String()), err: err, code: code}
}

func (s *Service) handleLabProxy(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("session_id")
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil || port <= 0 || port > 65535 {
		writeDetail(w, http.StatusBadRequest, "invalid port")
		return
	}
	info, ok := s.resolveContainer(sessionID)
	if !ok || !info.Running {
		writeDetail(w, http.StatusNotFound, "lab session not running")
		return
	}
	s.proxyHTTP(w, r, info, port, "lab session "+sessionID)
}

func (s *Service) handleDemoProxy(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	info, ok := s.resolveDemo(name, r.URL.Query().Get("user_id"))
	if !ok {
		writeDetail(w, http.StatusNotFound, "demo container not running")
		return
	}
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil || port <= 0 || port > 65535 {
		writeDetail(w, http.StatusBadRequest, "invalid port")
		return
	}
	s.proxyHTTP(w, r, info, port, "demo "+name)
}

func (s *Service) proxyHTTP(w http.ResponseWriter, r *http.Request, info containerInfo, port int, label string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		writeDetail(w, http.StatusBadRequest, "could not read request body")
		return
	}
	path := r.URL.Path
	idx := strings.Index(path, "/proxy/"+r.PathValue("port"))
	if idx >= 0 {
		path = path[idx+len("/proxy/"+r.PathValue("port")):]
	}
	if path == "" {
		path = "/"
	}
	target := fmt.Sprintf("http://%s:%d%s", proxyHost(info), port, path)
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	if info.IP != "" {
		req, reqErr := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
		if reqErr == nil {
			copyHeaders(req.Header, r.Header)
			client := s.proxyClient
			if client == nil {
				client = &http.Client{Timeout: 15 * time.Second}
			}
			resp, doErr := client.Do(req)
			if doErr == nil {
				copyProxyResponse(w, resp)
				return
			}
			err = doErr
		} else {
			err = reqErr
		}
	}

	curlArgs := []string{"exec", "-i", info.Name, "curl", "-sS", "-i", "--max-time", "15", "-X", r.Method}
	for key, values := range r.Header {
		if hopByHop[key] || strings.EqualFold(key, "Host") || strings.EqualFold(key, "Content-Length") {
			continue
		}
		for _, value := range values {
			curlArgs = append(curlArgs, "-H", key+": "+value)
		}
	}
	curlURL := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
	if r.URL.RawQuery != "" {
		curlURL += "?" + r.URL.RawQuery
	}
	curlArgs = append(curlArgs, curlURL)
	payload := body
	if len(payload) == 0 && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		curlArgs = append(curlArgs, "--data-binary", "@-")
	} else if len(payload) > 0 {
		curlArgs = append(curlArgs, "--data-binary", "@-")
	}
	result := s.runCLIWithInput(20*time.Second, payload, curlArgs...)
	if result.err != nil {
		writeDetail(w, http.StatusBadGateway, fmt.Sprintf("cannot reach %s: %v", label, err))
		return
	}
	curlReq, reqErr := http.NewRequest(r.Method, curlURL, nil)
	if reqErr != nil {
		writeDetail(w, http.StatusBadGateway, fmt.Sprintf("cannot parse %s response: %v", label, reqErr))
		return
	}
	resp, readErr := http.ReadResponse(bufio.NewReader(bytes.NewReader([]byte(result.stdout))), curlReq)
	if readErr != nil {
		writeDetail(w, http.StatusBadGateway, fmt.Sprintf("cannot parse %s response: %v", label, readErr))
		return
	}
	copyProxyResponse(w, resp)
}

func proxyHost(info containerInfo) string {
	if info.IP != "" {
		return info.IP
	}
	return info.Name
}

func copyProxyResponse(w http.ResponseWriter, resp *http.Response) {
	defer resp.Body.Close()
	for key, values := range resp.Header {
		if hopByHop[key] {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
