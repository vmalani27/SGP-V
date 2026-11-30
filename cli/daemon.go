package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type daemonState struct {
	PID       int    `json:"pid"`
	Channel   string `json:"channel"`
	StartedAt string `json:"started_at"`
}

func labopsStateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".labops")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func daemonPidPath() (string, error) {
	dir, err := labopsStateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.pid"), nil
}

func daemonLogPath() (string, error) {
	dir, err := labopsStateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.log"), nil
}

func readDaemonState() (*daemonState, error) {
	path, err := daemonPidPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var st daemonState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func writeDaemonState(st daemonState) error {
	path, err := daemonPidPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func removeDaemonState() {
	if path, err := daemonPidPath(); err == nil {
		_ = os.Remove(path)
	}
}

func isSyncDaemonRunning() (bool, int) {
	st, err := readDaemonState()
	if err != nil || st.PID <= 0 {
		return false, 0
	}
	if !isProcessAlive(st.PID) {
		removeDaemonState()
		return false, 0
	}
	return true, st.PID
}

func ensureSyncDaemonRunning(channel string) error {
	if running, _ := isSyncDaemonRunning(); running {
		if st, err := readDaemonState(); err == nil && st.Channel == channel {
			return nil
		}
		_, _ = stopSyncDaemon()
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}

	logPath, err := daemonLogPath()
	if err != nil {
		return fmt.Errorf("resolve daemon log path: %w", err)
	}

	// Rotate oversized log (> 2MB) before opening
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
		"CDN_URL="+GetContentCDNURL(),
		"LABOPS_CONTENT_DIR="+GetContentDir(),
	)
	setDetachedSysProcAttr(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start background sync daemon: %w", err)
	}

	_ = writeDaemonState(daemonState{
		PID:       cmd.Process.Pid,
		Channel:   channel,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})
	_ = cmd.Process.Release()
	return nil
}

func stopSyncDaemon() (bool, error) {
	running, pid := isSyncDaemonRunning()
	if !running {
		removeDaemonState()
		return false, nil
	}
	err := terminateProcess(pid)
	removeDaemonState()
	return true, err
}

func tailLogString(raw string, tailLines int) string {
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

func readDaemonLogs(tailLines int) string {
	logPath, err := daemonLogPath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	return tailLogString(string(data), tailLines)
}

// RunDaemon executes the long-running background content-sync daemon.
func RunDaemon() bool {
	logger := log.New(os.Stdout, "", log.LstdFlags)

	channel := strings.TrimSpace(os.Getenv("LABOPS_CHANNEL"))
	if channel == "" {
		channel = defaultChannel
	}
	cdnURL := GetContentCDNURL()
	contentDir := GetContentDir()

	interval := 15 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("SYNC_INTERVAL")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			interval = parsed
		} else {
			logger.Printf("[content-sync] Invalid SYNC_INTERVAL %q, defaulting to 15m", raw)
		}
	}

	_ = writeDaemonState(daemonState{
		PID:       os.Getpid(),
		Channel:   channel,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})
	defer removeDaemonState()

	stopCh := make(chan struct{})
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigCh
		close(stopCh)
	}()

	syncer := NewContentSyncer(cdnURL, channel, contentDir, interval)
	syncer.RunLoop(stopCh, logger.Printf)
	return true
}
