package main

import (
	"fmt"
	"runtime"
	"sync"

	"labops/internal/dockerx"
	"labops/internal/platform"
)

// RunDoctor runs all hardware and software diagnostics concurrently in a clean, student-friendly format.
func RunDoctor() bool {
	platform.InitWindowsConsole()

	Println("LabOps System Check")
	Println("------------------------------------")

	var wg sync.WaitGroup

	var virt bool
	var ram, disk float64
	var dockerHostRunning bool
	var wslReady bool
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
		dockerHostRunning = dockerx.IsDaemonRunning()
		if !dockerHostRunning && runtime.GOOS == "windows" {
			wslReady, _ = dockerx.CheckWSLDockerReady()
		}
		isHealthy = IsAlreadyHealthy()
	}()

	wg.Wait()
	platform.InitWindowsConsole()

	allPassed := true
	var failureHints []string

	// 1. System requirements (Virtualization + RAM + Disk)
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
		Printf("  [OK]   %-21s %s\n", "System requirements", sysDetail)
	} else {
		allPassed = false
		Printf("  [FAIL] %-21s %s\n", "System requirements", sysDetail)
	}

	// 2. Lab Runtime Engine (Docker)
	engineOk := false
	var engineDetail string

	if dockerHostRunning || wslReady {
		engineOk = true
		engineDetail = "Ready"
	} else {
		if platform.CheckDependency("docker") {
			engineDetail = "Stopped (Docker Engine is not running)"
			failureHints = append(failureHints, "Start Docker Desktop or start Docker inside your terminal ('sudo service docker start').")
		} else {
			engineDetail = "Docker not installed"
			failureHints = append(failureHints, "Install Docker Desktop to run container labs.")
		}
	}

	if engineOk {
		Printf("  [OK]   %-21s %s\n", "Lab Runtime Engine", engineDetail)
	} else {
		allPassed = false
		Printf("  [FAIL] %-21s %s\n", "Lab Runtime Engine", engineDetail)
	}

	// 3. Local Workspace Port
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
		Printf("  [OK]   %-21s %s\n", "Workspace Port", portDetail)
	} else {
		allPassed = false
		Printf("  [FAIL] %-21s %s\n", "Workspace Port", portDetail)
	}

	// Result Summary
	Println()
	if allPassed {
		Println("Everything looks good! Run 'labops start' to begin.")
		return true
	}

	Println("Action Needed:")
	for _, hint := range failureHints {
		Printf("  • %s\n", hint)
	}

	return false
}
