package lifecycle

import (
	"strings"

	"labops/internal/cliio"
	"labops/internal/daemon"
	"labops/internal/dockerx"
	"labops/internal/health"
)

func Status() bool {
	wslDistro := ""
	if !dockerx.IsDaemonRunning() {
		wslReady, distro := dockerx.CheckWSLDockerReady()
		if wslReady {
			wslDistro = distro
		} else {
			cliio.Println("LabOps is not running (Docker daemon is inactive).")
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
		{Name: "labops-git-server", Key: "Git Server", Label: "http://localhost:3001"},
	}

	cliio.Println("LabOps Stack Status:")
	cliio.Println("--------------------------------------------------")

	anyRunning := false
	for _, s := range services {
		out, _, err := dockerx.RunCmd(wslDistro, "inspect", "--format", "{{.State.Status}}", s.Name)
		statusStr := strings.TrimSpace(out)
		if err == nil && statusStr == "running" {
			anyRunning = true
			if s.Label != "" {
				cliio.Printf("  [OK]   %-22s %s (%s)\n", s.Key, s.Label, statusStr)
			} else {
				cliio.Printf("  [OK]   %-22s %s\n", s.Key, statusStr)
			}
		} else {
			cliio.Printf("  [STOP] %-22s Stopped\n", s.Key)
		}
	}

	if daemonRunning, daemonPID := daemon.IsRunning(); daemonRunning {
		anyRunning = true
		cliio.Printf("  [OK]   %-22s running (pid %d)\n", "Content Sync", daemonPID)
	} else {
		cliio.Printf("  [STOP] %-22s Stopped\n", "Content Sync")
	}

	cliio.Println("--------------------------------------------------")
	if anyRunning {
		if health.IsAlreadyHealthy() {
			cliio.Println("LabOps is active at http://localhost:3000")
			return true
		}
		cliio.Println("LabOps services are running (starting up at http://localhost:3000)...")
		return true
	}

	cliio.Println("LabOps is not active. Run 'labops start' to launch.")
	return false
}
