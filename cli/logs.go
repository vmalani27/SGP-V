package main

import (
	"strings"

	"labops/internal/dockerx"
)

// RunLogs displays troubleshooting logs from active LabOps containers and the content-sync daemon.
func RunLogs() bool {
	wslDistro := ""
	if !dockerx.IsDaemonRunning() {
		wslReady, distro := dockerx.CheckWSLDockerReady()
		if wslReady {
			wslDistro = distro
		}
	}

	containers := []string{"labops-proxy", "labops-frontend", "labops-orchestrator", "labops-git-server"}
	foundLogs := false

	Println("LabOps Service Logs (last 40 lines per service)")
	Println("==================================================")

	if daemonLogs := readDaemonLogs(40); daemonLogs != "" {
		foundLogs = true
		Println("\n--- Daemon: content-sync ---")
		Println(daemonLogs)
	}

	for _, c := range containers {
		out, stderr, err := dockerx.RunCmd(wslDistro, "logs", "--tail", "40", c)
		if err == nil && (len(out) > 0 || len(stderr) > 0) {
			foundLogs = true
			Printf("\n--- Container: %s ---\n", c)
			if len(out) > 0 {
				Println(out)
			}
			if len(stderr) > 0 && !strings.Contains(stderr, "No such container") {
				Println(stderr)
			}
		}
	}

	if !foundLogs {
		Println("No active LabOps logs were found.")
	}
	Println("==================================================")
	return true
}
