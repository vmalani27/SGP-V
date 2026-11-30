package lifecycle

import (
	"strings"

	"labops/internal/cliio"
	"labops/internal/daemon"
	"labops/internal/dockerx"
)

func Logs() bool {
	wslDistro := ""
	if !dockerx.IsDaemonRunning() {
		wslReady, distro := dockerx.CheckWSLDockerReady()
		if wslReady {
			wslDistro = distro
		}
	}

	containers := []string{"labops-proxy", "labops-frontend", "labops-git-server"}
	foundLogs := false

	cliio.Println("LabOps Service Logs (last 40 lines per service)")
	cliio.Println("==================================================")

	if daemonLogs := daemon.ReadLogs(40); daemonLogs != "" {
		foundLogs = true
		cliio.Println("\n--- Daemon: content-sync ---")
		cliio.Println(daemonLogs)
	}

	for _, c := range containers {
		out, stderr, err := dockerx.RunCmd(wslDistro, "logs", "--tail", "40", c)
		if err == nil && (len(out) > 0 || len(stderr) > 0) {
			foundLogs = true
			cliio.Printf("\n--- Container: %s ---\n", c)
			if len(out) > 0 {
				cliio.Println(out)
			}
			if len(stderr) > 0 && !strings.Contains(stderr, "No such container") {
				cliio.Println(stderr)
			}
		}
	}

	if !foundLogs {
		cliio.Println("No active LabOps logs were found.")
	}
	cliio.Println("==================================================")
	return true
}
