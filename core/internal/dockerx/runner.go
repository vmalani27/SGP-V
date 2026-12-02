package dockerx

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"labops/internal/platform"
)

// RunCmd executes a docker CLI command either natively on host or inside WSL2 if wslDistro is specified.
func RunCmd(wslDistro string, args ...string) (string, string, error) {
	var cmd *exec.Cmd
	if wslDistro != "" && wslDistro != "native" {
		fullArgs := append([]string{"-d", wslDistro, "docker"}, args...)
		cmd = exec.Command("wsl.exe", fullArgs...)
	} else {
		cmd = exec.Command("docker", args...)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return strings.TrimSpace(outBuf.String()), strings.TrimSpace(errBuf.String()), err
}

// IsDaemonRunning checks if the local Docker daemon is responsive.
func IsDaemonRunning() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "info")
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	return cmd.Run() == nil
}

// CheckWSLDockerReady checks if a WSL2 Linux distribution with systemd and Docker is available.
func CheckWSLDockerReady() (bool, string) {
	ok, distro := platform.CheckWSL2Available()
	if !ok {
		return false, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wsl.exe", "-d", distro, "docker", "info")
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if cmd.Run() == nil {
		return true, distro
	}
	return false, distro
}

// EnsureReady ensures that the target Docker engine (host or WSL2) is active and ready to process commands.
func EnsureReady(wslDistro string, out io.Writer, errOut io.Writer, logf func(string, ...any)) bool {
	if _, _, err := RunCmd(wslDistro, "info"); err == nil {
		if wslDistro != "" && wslDistro != "native" {
			if !platform.EnsureWSL2Provisioned(wslDistro, out, errOut, logf) {
				return false
			}
		} else if runtime.GOOS == "linux" {
			if !platform.EnsureNativeLinuxProvisioned(out, errOut, logf) {
				return false
			}
		}
		return true
	}

	if wslDistro != "" && wslDistro != "native" {
		if !platform.EnsureWSL2Provisioned(wslDistro, out, errOut, logf) {
			return false
		}

		ctx1, cancel1 := context.WithTimeout(context.Background(), 5*time.Second)
		_ = exec.CommandContext(ctx1, "wsl.exe", "-d", wslDistro, "-u", "root", "service", "docker", "start").Run()
		cancel1()

		ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
		_ = exec.CommandContext(ctx2, "wsl.exe", "-d", wslDistro, "-u", "root", "systemctl", "start", "docker").Run()
		cancel2()
	} else if runtime.GOOS == "linux" {
		if !platform.EnsureNativeLinuxProvisioned(out, errOut, logf) {
			return false
		}

		ctx1, cancel1 := context.WithTimeout(context.Background(), 5*time.Second)
		_ = exec.CommandContext(ctx1, "systemctl", "start", "docker").Run()
		cancel1()

		ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
		_ = exec.CommandContext(ctx2, "service", "docker", "start").Run()
		cancel2()
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(1 * time.Second)
		if _, _, err := RunCmd(wslDistro, "info"); err == nil {
			return true
		}
	}

	return false
}

// isWSLEnvironment checks if the execution is running inside Windows Subsystem for Linux (WSL).
func isWSLEnvironment() bool {
	if runtime.GOOS == "windows" {
		return false
	}
	data, err := os.ReadFile("/proc/version")
	if err == nil {
		lower := strings.ToLower(string(data))
		if strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl") {
			return true
		}
	}
	return false
}

// IsSysboxAvailable checks if sysbox-runc is available and functional.
func IsSysboxAvailable(wslDistro string) bool {
	if runtime.GOOS == "windows" && wslDistro != "" && wslDistro != "native" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "wsl.exe", "-d", wslDistro, "sh", "-c", "[ -x /usr/bin/sysbox-runc ] && awk '/^Seccomp_filters:/ { if ($2 != \"0\") exit 1 }' /proc/1/status && docker info --format '{{json .Runtimes}}' | grep -q sysbox-runc")
		_, err := cmd.Output()
		return err == nil
	}

	// If in WSL, verify PID 1 does not have conflicting seccomp filters (e.g. mirrored networking)
	if isWSLEnvironment() {
		statusData, err := os.ReadFile("/proc/1/status")
		if err == nil {
			for _, line := range strings.Split(string(statusData), "\n") {
				if strings.HasPrefix(strings.ToLower(line), "seccomp_filters:") {
					parts := strings.Fields(line)
					if len(parts) >= 2 && parts[1] != "0" {
						// Conflicting seccomp listener detected (e.g. WSL2 mirrored networking)
						return false
					}
				}
			}
		}
	}

	// Check if sysbox-runc binary exists.
	if _, err := exec.LookPath("sysbox-runc"); err != nil {
		if _, err := os.Stat("/usr/bin/sysbox-runc"); err != nil {
			return false
		}
	}

	// Check the selected local Docker daemon's registered runtimes.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "info", "--format", "{{.Runtimes}}")
	if out, err := cmd.Output(); err == nil && strings.Contains(string(out), "sysbox-runc") {
		return true
	}

	return false
}

// CleanContainers forcefully removes the named containers from the target Docker engine.
func CleanContainers(wslDistro string, names ...string) {
	if len(names) == 0 {
		return
	}
	args := append([]string{"rm", "-f"}, names...)
	_, _, _ = RunCmd(wslDistro, args...)
}

// ExecPullStream executes a docker pull command, streaming stdout/stderr when silent is false.
func ExecPullStream(wslDistro string, target string, silent bool, out io.Writer, errOut io.Writer) error {
	var cmd *exec.Cmd
	if wslDistro != "" && wslDistro != "native" {
		cmd = exec.Command("wsl.exe", "-d", wslDistro, "docker", "pull", target)
	} else {
		cmd = exec.Command("docker", "pull", target)
	}
	if !silent {
		if out != nil {
			cmd.Stdout = out
		} else {
			cmd.Stdout = os.Stdout
		}
		if errOut != nil {
			cmd.Stderr = errOut
		} else {
			cmd.Stderr = os.Stderr
		}
	}
	return cmd.Run()
}
