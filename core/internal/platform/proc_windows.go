//go:build windows

package platform

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

const (
	winDetachedProcess                = 0x00000008
	winCreateNewProcessGroup          = 0x00000200
	winProcessQueryLimitedInfo        = 0x1000
	winStillActiveExitCode     uint32 = 259
)

// SetDetachedSysProcAttr configures cmd to run detached without a console window on Windows.
func SetDetachedSysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: winDetachedProcess | winCreateNewProcessGroup,
		HideWindow:    true,
	}
}

// IsProcessAlive reports whether a process with the given PID is currently active.
func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := syscall.OpenProcess(winProcessQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(handle)

	var exitCode uint32
	if err := syscall.GetExitCodeProcess(handle, &exitCode); err != nil {
		return false
	}
	return exitCode == winStillActiveExitCode
}

// TerminateProcess stops the process with the given PID and waits briefly for it to exit.
func TerminateProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := proc.Kill(); err != nil {
		return err
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !IsProcessAlive(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}
