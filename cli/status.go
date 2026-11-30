package main

import (
	"strings"

	"labops/internal/dockerx"
)

// RunStatus checks if LabOps services are running and prints clean status info.
func RunStatus() bool {
	wslDistro := ""
	if !dockerx.IsDaemonRunning() {
		wslReady, distro := dockerx.CheckWSLDockerReady()
		if wslReady {
			wslDistro = distro
		} else {
			Println("LabOps is not running (Docker daemon is inactive).")
			return false
		}
	}

	services := []struct {
		Name  string
		Key   string
		Label string
	}{
		{Name: "labops-proxy", Key: "Web UI (Proxy)", Label: "http://localhost:3000"},
		{Name: "labops-frontend", Key: "Frontend", Label: ""},
		{Name: "labops-orchestrator", Key: "Orchestrator Engine", Label: ""},
		{Name: "labops-git-server", Key: "Git Server", Label: "http://localhost:3001"},
	}

	Println("LabOps Stack Status:")
	Println("--------------------------------------------------")

	anyRunning := false
	for _, s := range services {
		out, _, err := dockerx.RunCmd(wslDistro, "inspect", "--format", "{{.State.Status}}", s.Name)
		statusStr := strings.TrimSpace(out)
		if err == nil && statusStr == "running" {
			anyRunning = true
			if s.Label != "" {
				Printf("  [OK]   %-22s %s (%s)\n", s.Key, s.Label, statusStr)
			} else {
				Printf("  [OK]   %-22s %s\n", s.Key, statusStr)
			}
		} else {
			Printf("  [STOP] %-22s Stopped\n", s.Key)
		}
	}

	if daemonRunning, daemonPID := isSyncDaemonRunning(); daemonRunning {
		anyRunning = true
		Printf("  [OK]   %-22s running (pid %d)\n", "Content Sync", daemonPID)
	} else {
		Printf("  [STOP] %-22s Stopped\n", "Content Sync")
	}

	Println("--------------------------------------------------")
	if anyRunning {
		if IsAlreadyHealthy() {
			Println("LabOps is active at http://localhost:3000")
			return true
		}
		Println("LabOps services are running (starting up at http://localhost:3000)...")
		return true
	}

	Println("LabOps is not active. Run 'labops start' to launch.")
	return false
}
