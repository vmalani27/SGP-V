package lifecycle

import (
	"strings"

	"labops/internal/cliio"
	"labops/internal/daemon"
	"labops/internal/dockerx"
	"labops/internal/health"
)

func Stop() bool {
	wslDistro := ""
	if !dockerx.IsDaemonRunning() {
		wslReady, distro := dockerx.CheckWSLDockerReady()
		if wslReady {
			wslDistro = distro
		}
	}

	hasContainers := false
	if dockerx.IsDaemonRunning() {
		if out, _, err := dockerx.RunCmd("", "ps", "-a", "-q", "--filter", "name=labops-"); err == nil && len(out) > 0 {
			hasContainers = true
		}
	}
	if wslDistro != "" {
		if out, _, err := dockerx.RunCmd(wslDistro, "ps", "-a", "-q", "--filter", "name=labops-"); err == nil && len(out) > 0 {
			hasContainers = true
		}
	}

	daemonRunning, _ := daemon.IsRunning()

	if !hasContainers && !daemonRunning && !health.IsAlreadyHealthy() {
		cliio.Println("LabOps is not running.")
		return true
	}

	cliio.Print("Stopping LabOps... ")

	_, _ = daemon.Stop()

	stackContainers := []string{"labops-proxy", "labops-frontend", "labops-orchestrator", "labops-git-server", "labops-content-sync"}

	stopTarget := func(targetDistro string) {
		if out, _, err := dockerx.RunCmd(targetDistro, "ps", "-a", "-q", "--filter", "name=labops-"); err == nil && len(out) > 0 {
			ids := strings.Fields(out)
			args := append([]string{"rm", "-f"}, ids...)
			_, _, _ = dockerx.RunCmd(targetDistro, args...)
		} else {
			dockerx.CleanContainers(targetDistro, stackContainers...)
		}
		_, _, _ = dockerx.RunCmd(targetDistro, "network", "rm", "labops-net")
	}

	if dockerx.IsDaemonRunning() {
		stopTarget("")
	}
	if wslDistro != "" {
		stopTarget(wslDistro)
	}

	cliio.Println("done.")
	return true
}
