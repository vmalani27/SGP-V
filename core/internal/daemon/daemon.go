package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"labops/internal/config"
	"labops/internal/content"
	"labops/internal/orchestrator"
	"labops/internal/platform"
	"labops/internal/server"
	"labops/internal/ui"
	"labops/internal/userstate"
)

type State struct {
	PID       int    `json:"pid"`
	Channel   string `json:"channel"`
	WSLDistro string `json:"wsl_distro,omitempty"`
	StartedAt string `json:"started_at"`
}

func ReadState() (*State, error) {
	path, err := config.DaemonPidPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func WriteState(st State) error {
	path, err := config.DaemonPidPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func RemoveState() {
	if path, err := config.DaemonPidPath(); err == nil {
		_ = os.Remove(path)
	}
}

func IsRunning() (bool, int) {
	st, err := ReadState()
	if err != nil || st.PID <= 0 {
		return false, 0
	}
	if !platform.IsProcessAlive(st.PID) {
		RemoveState()
		return false, 0
	}
	return true, st.PID
}

func EnsureRunning(channel string, cfg config.Config, wslDistro string) error {
	if running, _ := IsRunning(); running {
		if st, err := ReadState(); err == nil && st.Channel == channel && st.WSLDistro == wslDistro {
			return nil
		}
		_, _ = Stop()
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}

	logPath, err := config.DaemonLogPath()
	if err != nil {
		return fmt.Errorf("resolve daemon log path: %w", err)
	}

	rotateLogIfNeeded(logPath, maxDaemonLogAge, maxDaemonLogBytes)

	cmd := exec.Command(exe, "_daemon")
	cmd.Env = append(
		os.Environ(),
		"LABOPS_CHANNEL="+channel,
		"CDN_URL="+cfg.CDNURL,
		"LABOPS_CONTENT_DIR="+config.ContentDir(),
	)
	if wslDistro != "" && wslDistro != "native" {
		cmd.Env = append(cmd.Env, "LABOPS_WSL_DISTRO="+wslDistro)
	}
	platform.SetDetachedSysProcAttr(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start background sync daemon: %w", err)
	}

	_ = WriteState(State{
		PID:       cmd.Process.Pid,
		Channel:   channel,
		WSLDistro: wslDistro,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})
	_ = cmd.Process.Release()
	return nil
}

func Stop() (bool, error) {
	running, pid := IsRunning()
	if !running {
		RemoveState()
		return false, nil
	}
	err := platform.TerminateProcess(pid)
	RemoveState()
	return true, err
}

func TailLogString(raw string, tailLines int) string {
	trimmed := strings.TrimRight(raw, "\r\n")
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if tailLines > 0 && len(lines) > tailLines {
		lines = lines[len(lines)-tailLines:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func ReadLogs(tailLines int) string {
	logPath, err := config.DaemonLogPath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	return TailLogString(string(data), tailLines)
}

const (
	maxDaemonLogAge   = time.Hour
	maxDaemonLogBytes = 2 * 1024 * 1024
)

type rotatingLogWriter struct {
	mu       sync.Mutex
	path     string
	maxAge   time.Duration
	maxBytes int64
	now      func() time.Time
	file     *os.File
	size     int64
	openedAt time.Time
}

func rotateLogIfNeeded(logPath string, maxAge time.Duration, maxBytes int64) {
	fi, err := os.Stat(logPath)
	if err != nil || fi.Size() == 0 {
		return
	}
	if (maxBytes > 0 && fi.Size() > maxBytes) || (maxAge > 0 && time.Since(fi.ModTime()) >= maxAge) {
		_ = os.Remove(logPath + ".old")
		_ = os.Rename(logPath, logPath+".old")
	}
}

func newRotatingLogWriter(path string, maxAge time.Duration, maxBytes int64) (*rotatingLogWriter, error) {
	return newRotatingLogWriterWithClock(path, maxAge, maxBytes, time.Now)
}

func newRotatingLogWriterWithClock(path string, maxAge time.Duration, maxBytes int64, now func() time.Time) (*rotatingLogWriter, error) {
	if now == nil {
		now = time.Now
	}
	w := &rotatingLogWriter{
		path:     path,
		maxAge:   maxAge,
		maxBytes: maxBytes,
		now:      now,
	}
	if err := w.openLocked(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingLogWriter) openLocked() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	w.file = f
	w.size = 0
	w.openedAt = w.now()
	if fi, err := f.Stat(); err == nil {
		w.size = fi.Size()
		if fi.Size() > 0 {
			w.openedAt = fi.ModTime()
		}
	}
	return nil
}

func (w *rotatingLogWriter) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	_ = os.Remove(w.path + ".old")
	_ = os.Rename(w.path, w.path+".old")
	return w.openLocked()
}

func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		if err := w.openLocked(); err != nil {
			return 0, err
		}
	}
	if w.size > 0 && ((w.maxAge > 0 && w.now().Sub(w.openedAt) >= w.maxAge) || (w.maxBytes > 0 && w.size+int64(len(p)) > w.maxBytes)) {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingLogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func Run(cfg config.Config) bool {
	var logOut io.Writer = os.Stdout
	if logPath, err := config.DaemonLogPath(); err == nil {
		if rotator, rErr := newRotatingLogWriter(logPath, maxDaemonLogAge, maxDaemonLogBytes); rErr == nil {
			defer rotator.Close()
			logOut = rotator
		}
	}
	log.SetOutput(logOut)
	logger := log.New(logOut, "", log.LstdFlags)
	contentDir := config.ContentDir()

	interval := 15 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("SYNC_INTERVAL")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			interval = parsed
		} else {
			logger.Printf("[content-sync] Invalid SYNC_INTERVAL %q, defaulting to 15m", raw)
		}
	}

	wslDistro := strings.TrimSpace(os.Getenv("LABOPS_WSL_DISTRO"))
	_ = WriteState(State{
		PID:       os.Getpid(),
		Channel:   cfg.Channel,
		WSLDistro: wslDistro,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})
	defer RemoveState()

	stopCh := make(chan struct{})
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigCh
		close(stopCh)
	}()

	labOpsDir, err := config.LabOpsDir()
	if err != nil {
		logger.Printf("[api] could not resolve LabOps dir: %v", err)
		labOpsDir = ""
	}
	if wslDistro == "" {
		if available, distro := platform.CheckWSL2Available(); available {
			wslDistro = distro
		}
	}
	orchService := orchestrator.NewService(orchestrator.ConfigFrom(cfg, wslDistro))
	srv := server.New(server.Options{
		ContentStore:       content.NewStore(contentDir),
		UserStore:          userstate.NewStore(labOpsDir),
		GitURL:             cfg.GitURL,
		NativeOrchestrator: orchService.Handler(),
		UIHandler:          ui.Handler(),
	})
	httpAddr := "127.0.0.1:3000"
	if raw := strings.TrimSpace(os.Getenv("LABOPS_API_PORT")); raw != "" {
		if strings.Contains(raw, ":") {
			httpAddr = raw
		} else {
			httpAddr = "127.0.0.1:" + raw
		}
	}
	httpSrv := &http.Server{
		Addr:    httpAddr,
		Handler: srv.Handler(),
	}
	go func() {
		logger.Printf("[api] listening on %s", httpAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Printf("[api] server error: %v", err)
		}
	}()
	go func() {
		<-stopCh
		orchService.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()

	syncer := content.NewSyncer(cfg.CDNURL, cfg.Channel, contentDir, interval)
	syncer.RunLoop(stopCh, logger.Printf)
	return true
}
