package diagnostics

import (
	"fmt"
	"runtime"
	"sync"

	"labops/internal/cliio"
	"labops/internal/dockerx"
	"labops/internal/health"
	"labops/internal/platform"
)

func Run() bool {
	platform.InitWindowsConsole()

	cliio.Println("LabOps System Check")
	cliio.Println("------------------------------------")

	var wg sync.WaitGroup

	var virt bool
	var ram, disk float64
	var dockerHostRunning bool
	var wslReady bool
	var wslDistro string
	var sysboxReady bool
	var isHealthy bool

	wg.Add(4)

	go func() {
		defer wg.Done()
		virt, _ = platform.CheckVirtualization()
	}()

	go func() {
		defer wg.Done()
		ram, _ = platform.CheckRAM()
	}()

	go func() {
		defer wg.Done()
		disk, _ = platform.CheckDisk()
	}()

	go func() {
		defer wg.Done()
		if runtime.GOOS == "windows" {
			wslReady, wslDistro = platform.CheckWSL2Available()
			if wslReady {
				_, _, err := dockerx.RunCmd(wslDistro, "info")
				dockerHostRunning = err == nil
				if dockerHostRunning {
					sysboxReady = dockerx.IsSysboxAvailable(wslDistro)
				}
			}
		} else {
			dockerHostRunning = dockerx.IsDaemonRunning()
			if dockerHostRunning && runtime.GOOS == "linux" {
				sysboxReady = dockerx.IsSysboxAvailable("")
			}
		}
		isHealthy = health.IsAlreadyHealthy()
	}()

	wg.Wait()
	platform.InitWindowsConsole()

	allPassed := true
	var failureHints []string

	sysOk := true
	var sysDetail string
	if !virt {
		sysOk = false
		sysDetail = "Hardware virtualization disabled in BIOS"
		failureHints = append(failureHints, "Enable CPU Virtualization (VT-x / AMD-V) in your computer's BIOS/UEFI settings.")
	} else if ram > 0 && ram < 4.0 {
		sysOk = false
		sysDetail = fmt.Sprintf("Insufficient RAM (%.1f GB, minimum 4 GB required)", ram)
		failureHints = append(failureHints, "LabOps requires at least 4 GB of system RAM to run smoothly.")
	} else if disk > 0 && disk < 10.0 {
		sysOk = false
		sysDetail = fmt.Sprintf("Low disk space (%.1f GB free, minimum 10 GB required)", disk)
		failureHints = append(failureHints, "Free up at least 10 GB of disk space for container storage and lab environments.")
	} else {
		ramGB := int(ram + 0.5)
		diskGB := int(disk + 0.5)
		if ramGB > 0 && diskGB > 0 {
			sysDetail = fmt.Sprintf("%d GB RAM / %d GB Free Disk", ramGB, diskGB)
		} else {
			sysDetail = "Hardware requirements met"
		}
	}

	if sysOk {
		cliio.Printf("  [OK]   %-21s %s\n", "System requirements", sysDetail)
	} else {
		allPassed = false
		cliio.Printf("  [FAIL] %-21s %s\n", "System requirements", sysDetail)
	}

	engineOk := false
	var engineDetail string

	if dockerHostRunning {
		engineOk = true
		if runtime.GOOS == "windows" {
			engineDetail = fmt.Sprintf("WSL2 Docker ready (%s)", wslDistro)
		} else {
			engineDetail = "Ready"
		}
	} else {
		if runtime.GOOS == "windows" {
			engineDetail = "WSL2 distro with systemd/Docker not available"
			failureHints = append(failureHints, "Install or select a WSL2 Linux distro with systemd; Docker Desktop is not a supported lab runtime.")
		} else if platform.CheckDependency("docker") {
			engineDetail = "Stopped (Docker Engine is not running)"
			failureHints = append(failureHints, "Start the local Docker Engine ('sudo systemctl start docker').")
		} else {
			engineDetail = "Docker not installed"
			failureHints = append(failureHints, "Install Docker Engine and Sysbox to run container labs.")
		}
	}

	if engineOk {
		cliio.Printf("  [OK]   %-21s %s\n", "Lab Runtime Engine", engineDetail)
	} else {
		allPassed = false
		cliio.Printf("  [FAIL] %-21s %s\n", "Lab Runtime Engine", engineDetail)
	}

	sysboxOk := sysboxReady
	sysboxDetail := "Registered in Docker"
	if !dockerHostRunning {
		sysboxOk = false
		sysboxDetail = "Cannot verify without the required Docker engine"
	} else if !sysboxReady {
		sysboxDetail = "sysbox-runc is missing or not registered"
		failureHints = append(failureHints, "Run 'labops setup' to install/register Sysbox in the selected WSL2 or Linux Docker engine.")
	}
	if sysboxOk {
		cliio.Printf("  [OK]   %-21s %s\n", "Container Isolation", sysboxDetail)
	} else {
		allPassed = false
		cliio.Printf("  [FAIL] %-21s %s\n", "Container Isolation", sysboxDetail)
	}

	portOk := false
	var portDetail string

	if isHealthy {
		portOk = true
		portDetail = "Available (LabOps is active)"
	} else {
		if platform.CheckPortAvailable(3000) {
			portOk = true
			portDetail = "Available"
		} else {
			portDetail = "Unavailable (Port 3000 is occupied)"
			failureHints = append(failureHints, "Close applications using local port 3000 or run 'labops stop' to reset stale processes.")
		}
	}

	if portOk {
		cliio.Printf("  [OK]   %-21s %s\n", "Workspace Port", portDetail)
	} else {
		allPassed = false
		cliio.Printf("  [FAIL] %-21s %s\n", "Workspace Port", portDetail)
	}

	cliio.Println()
	if allPassed {
		cliio.Println("Everything looks good! Run 'labops start' to begin.")
		return true
	}

	cliio.Println("Action Needed:")
	for _, hint := range failureHints {
		cliio.Printf("  • %s\n", hint)
	}

	return false
}
