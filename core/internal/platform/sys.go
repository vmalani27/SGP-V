package platform

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CheckPortAvailable checks if a local TCP port is free to bind.
func CheckPortAvailable(port int) bool {
	address := fmt.Sprintf("127.0.0.1:%d", port)
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return false
	}
	listener.Close()
	return true
}

// OpenBrowser opens the default web browser to the specified URL.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		return fmt.Errorf("unsupported platform for open browser: %s", runtime.GOOS)
	}
	return cmd.Start()
}

// ToWSLPath converts a Windows file path (e.g. D:\repo) to a WSL path (e.g. /mnt/d/repo).
func ToWSLPath(path string) string {
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	if len(path) >= 2 && path[1] == ':' {
		drive := strings.ToLower(string(path[0]))
		rest := strings.ReplaceAll(path[2:], `\`, `/`)
		return fmt.Sprintf("/mnt/%s%s", drive, rest)
	}
	return filepath.ToSlash(path)
}

// IsWSLEnvironment checks if the execution is running inside Windows Subsystem for Linux (WSL).
func IsWSLEnvironment() bool {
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

// CheckDependency verifies if a binary is present in the system PATH.
func CheckDependency(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// CheckVirtualization checks if hardware virtualization is enabled in firmware/CPU.
func CheckVirtualization() (bool, error) {
	switch runtime.GOOS {
	case "windows":
		return GetWindowsVirtualization()

	case "darwin":
		cmd := exec.Command("sysctl", "-n", "machdep.cpu.features")
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			return false, err
		}
		return strings.Contains(strings.ToLower(out.String()), "vmx"), nil

	case "linux":
		file, err := os.Open("/proc/cpuinfo")
		if err != nil {
			return false, err
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "flags") {
				for _, flag := range strings.Fields(line) {
					if flag == "vmx" || flag == "svm" {
						return true, nil
					}
				}
			}
		}
		return false, nil

	default:
		return false, fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
}

// CheckRAM checks total system RAM in gigabytes (GB).
func CheckRAM() (float64, error) {
	switch runtime.GOOS {
	case "windows":
		return GetWindowsRAM()

	case "darwin":
		cmd := exec.Command("sysctl", "-n", "hw.memsize")
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			return 0, err
		}
		bytesVal, err := strconv.ParseFloat(strings.TrimSpace(out.String()), 64)
		if err != nil {
			return 0, err
		}
		return bytesVal / (1024 * 1024 * 1024), nil

	case "linux":
		file, err := os.Open("/proc/meminfo")
		if err != nil {
			return 0, err
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "MemTotal:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					kbVal, err := strconv.ParseFloat(fields[1], 64)
					if err != nil {
						return 0, err
					}
					return kbVal / (1024 * 1024), nil
				}
			}
		}
		return 0, fmt.Errorf("could not find MemTotal in /proc/meminfo")

	default:
		return 0, fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
}

// CheckDisk checks free space in GB on the primary partition.
func CheckDisk() (float64, error) {
	switch runtime.GOOS {
	case "windows":
		return GetWindowsDisk()

	case "darwin", "linux":
		cmd := exec.Command("df", "-k", "/")
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			return 0, err
		}

		lines := strings.Split(out.String(), "\n")
		if len(lines) < 2 {
			return 0, fmt.Errorf("unexpected output from df: %s", out.String())
		}
		fields := strings.Fields(lines[1])
		if len(fields) >= 4 {
			kbVal, err := strconv.ParseFloat(fields[3], 64)
			if err != nil && len(lines) >= 3 {
				fields = strings.Fields(lines[2])
				if len(fields) >= 3 {
					kbVal, err = strconv.ParseFloat(fields[2], 64)
				}
			}
			if err == nil {
				return kbVal / (1024 * 1024), nil
			}
		}
		return 0, fmt.Errorf("could not parse df output")

	default:
		return 0, fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
}

// CheckHypervisorInstalled checks standard paths in addition to the system PATH.
func CheckHypervisorInstalled() (hasVirtualBox bool, hasVMware bool) {
	hasVirtualBox = CheckDependency("vboxmanage")
	hasVMware = CheckDependency("vmware") || CheckDependency("vmrun")

	if hasVirtualBox && hasVMware {
		return true, true
	}

	if runtime.GOOS == "windows" {
		if !hasVirtualBox {
			vboxPaths := []string{
				`C:\Program Files\Oracle\VirtualBox\VBoxManage.exe`,
				`C:\Program Files (x86)\Oracle\VirtualBox\VBoxManage.exe`,
			}
			for _, path := range vboxPaths {
				if _, err := os.Stat(path); err == nil {
					hasVirtualBox = true
					break
				}
			}
		}
		if !hasVMware {
			vmwarePaths := []string{
				`C:\Program Files\VMware\VMware Workstation\vmrun.exe`,
				`C:\Program Files (x86)\VMware\VMware Workstation\vmrun.exe`,
				`C:\Program Files\VMware\VMware Player\vmrun.exe`,
			}
			for _, path := range vmwarePaths {
				if _, err := os.Stat(path); err == nil {
					hasVMware = true
					break
				}
			}
		}
	}

	if runtime.GOOS == "darwin" {
		if !hasVirtualBox {
			if _, err := os.Stat("/Applications/VirtualBox.app"); err == nil {
				hasVirtualBox = true
			}
		}
		if !hasVMware {
			if _, err := os.Stat("/Applications/VMware Fusion.app"); err == nil {
				hasVMware = true
			}
		}
	}

	return hasVirtualBox, hasVMware
}

// ListWSLDistros returns available WSL Linux distributions (excluding docker-desktop internal distros).
func ListWSLDistros() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wsl.exe", "-l", "-q")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	cleaned := strings.ReplaceAll(string(out), "\x00", "")
	lines := strings.Split(cleaned, "\n")
	var distros []string
	for _, line := range lines {
		d := strings.TrimSpace(line)
		if d == "" {
			continue
		}
		lower := strings.ToLower(d)
		if strings.HasPrefix(lower, "docker-desktop") {
			continue
		}
		distros = append(distros, d)
	}

	sort.SliceStable(distros, func(i, j int) bool {
		di := strings.ToLower(distros[i])
		dj := strings.ToLower(distros[j])
		if strings.Contains(di, "22.04") {
			return true
		}
		if strings.Contains(dj, "22.04") {
			return false
		}
		if strings.Contains(di, "ubuntu") && !strings.Contains(dj, "ubuntu") {
			return true
		}
		return false
	})

	return distros
}

// ParseWSLConfSystemd reports whether /etc/wsl.conf content enables systemd under [boot].
func ParseWSLConfSystemd(content string) bool {
	lines := strings.Split(content, "\n")
	inBoot := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inBoot = strings.EqualFold(line, "[boot]")
			continue
		}
		if inBoot && strings.HasPrefix(strings.ToLower(line), "systemd=") {
			val := strings.TrimSpace(strings.SplitN(line, "=", 2)[1])
			if strings.EqualFold(val, "true") {
				return true
			}
		}
	}
	return false
}

// CheckWSL2Systemd checks if /etc/wsl.conf contains systemd=true in WSL2.
func CheckWSL2Systemd() (bool, string, error) {
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile("/etc/wsl.conf")
		if err != nil {
			return false, "", err
		}
		return ParseWSLConfSystemd(string(data)), "native", nil
	}

	if runtime.GOOS != "windows" {
		return false, "", nil
	}

	preferred := strings.TrimSpace(os.Getenv("LABOPS_WSL_DISTRO"))
	distros := ListWSLDistros()
	if preferred != "" {
		// An explicit selection is a latch: never silently switch Docker engines.
		distros = []string{preferred}
	}

	if len(distros) == 0 {
		return false, "", fmt.Errorf("no WSL2 Linux distributions found")
	}

	for _, distro := range distros {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, "wsl.exe", "-d", distro, "cat", "/etc/wsl.conf")
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		_ = cmd.Run()
		cancel()

		if ParseWSLConfSystemd(outBuf.String()) {
			return true, distro, nil
		}

		ctx2, cancel2 := context.WithTimeout(context.Background(), 4*time.Second)
		cmd2 := exec.CommandContext(ctx2, "wsl.exe", "-d", distro, "systemctl", "is-system-running")
		var outBuf2, errBuf2 bytes.Buffer
		cmd2.Stdout = &outBuf2
		cmd2.Stderr = &errBuf2
		err2 := cmd2.Run()
		cancel2()
		if err2 == nil {
			s := strings.TrimSpace(outBuf2.String())
			if s == "running" || s == "degraded" {
				return true, distro, nil
			}
		}
	}

	return false, distros[0], nil
}

// CheckWSL2Available checks if a WSL2 Linux distribution with systemd is available.
func CheckWSL2Available() (bool, string) {
	if runtime.GOOS != "windows" {
		return false, ""
	}
	sysd, distro, err := CheckWSL2Systemd()
	if err != nil || !sysd || distro == "" || distro == "native" {
		return false, ""
	}
	return true, distro
}

// CheckPort80Availability checks if local port 80 (or fallback 8080) is available.
func CheckPort80Availability() (bool, int) {
	port := 80
	if !CheckPortAvailable(port) {
		port = 8080
		if !CheckPortAvailable(port) {
			return false, 0
		}
	}
	return true, port
}
