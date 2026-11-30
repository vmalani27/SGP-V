package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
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

func EnsureRunning(channel string, cfg config.Config) error {
	if running, _ := IsRunning(); running {
		if st, err := ReadState(); err == nil && st.Channel == channel {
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

	if fi, sErr := os.Stat(logPath); sErr == nil && fi.Size() > 2*1024*1024 {
		_ = os.Rename(logPath, logPath+".old")
	}

	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open daemon log: %w", err)
	}
	defer logFile.Close()

	cmd := exec.Command(exe, "_daemon")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(
		os.Environ(),
		"LABOPS_CHANNEL="+channel,
		"CDN_URL="+cfg.CDNURL,
		"LABOPS_CONTENT_DIR="+config.ContentDir(),
	)
	platform.SetDetachedSysProcAttr(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start background sync daemon: %w", err)
	}

	_ = WriteState(State{
		PID:       cmd.Process.Pid,
		Channel:   channel,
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

func Run(cfg config.Config) bool {
	logger := log.New(os.Stdout, "", log.LstdFlags)
	contentDir := config.ContentDir()

	interval := 15 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("SYNC_INTERVAL")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			interval = parsed
		} else {
			logger.Printf("[content-sync] Invalid SYNC_INTERVAL %q, defaulting to 15m", raw)
		}
	}

	_ = WriteState(State{
		PID:       os.Getpid(),
		Channel:   cfg.Channel,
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
	wslDistro := ""
	if available, distro := platform.CheckWSL2Available(); available {
		wslDistro = distro
	}
	orchService := orchestrator.NewService(orchestrator.ConfigFrom(cfg, wslDistro))
	srv := server.New(server.Options{
		ContentStore:       content.NewStore(contentDir),
		UserStore:          userstate.NewStore(labOpsDir),
		OrchestratorURL:    cfg.OrchestratorURL,
		GitURL:             cfg.GitURL,
		NativeOrchestrator: orchService.Handler(),
		UIHandler:          ui.Handler(),
	})
	httpAddr := ":3000"
	if raw := strings.TrimSpace(os.Getenv("LABOPS_API_PORT")); raw != "" {
		httpAddr = ":" + raw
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
