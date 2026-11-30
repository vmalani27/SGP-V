package setup

import (
	"path/filepath"
	"runtime"

	"labops/internal/cliio"
	"labops/internal/config"
	"labops/internal/dockerx"
	"labops/internal/platform"
	"labops/internal/updater"
)

func Run(cfg config.Config) bool {
	cliio.Println("Setting up LabOps Native Environment...")
	cliio.Println("==================================================")

	switch runtime.GOOS {
	case "windows":
		cliio.Println("Target Platform: Windows (WSL2 Native Runtime)")
		sysd, distro, err := platform.CheckWSL2Systemd()
		if err != nil || !sysd || distro == "" {
			cliio.Println("\n[Action Required] WSL2 Configuration:")
			cliio.Println("  1. Ensure WSL2 with Ubuntu is installed (e.g. 'wsl --install -d Ubuntu-22.04')")
			cliio.Println("  2. Ensure systemd is enabled by adding to /etc/wsl.conf:")
			cliio.Println("     [boot]")
			cliio.Println("     systemd=true")
			cliio.Println("  3. Restart WSL: 'wsl --shutdown'")
			return false
		}
		cliio.Printf("  - WSL2 Linux distribution: OK (%s)\n", distro)
		cliio.Println("  - Systemd enabled: OK")

		wslReady, _ := dockerx.CheckWSLDockerReady()
		if !wslReady && !dockerx.IsDaemonRunning() {
			cliio.Printf("  - Docker Engine is not running in %s or on Windows host.\n", distro)
			cliio.Println("    Please ensure Docker is installed and running inside your WSL2 distro:")
			cliio.Printf("    wsl -d %s -u root systemctl start docker\n", distro)
			return false
		}
		cliio.Printf("  - Docker Engine: OK (WSL2: %s)\n", distro)

	case "linux":
		cliio.Println("Target Platform: Linux Native")
		if !platform.CheckDependency("docker") {
			cliio.Println("Error: 'docker' CLI is not installed.")
			cliio.Println("Please install Docker: https://docs.docker.com/engine/install/")
			return false
		}
		if !dockerx.IsDaemonRunning() {
			cliio.Println("Error: Docker daemon is not running. Please start it with: sudo systemctl start docker")
			return false
		}
		cliio.Println("  - Docker Engine: OK")

	case "darwin":
		cliio.Println("Target Platform: macOS")
		if !platform.CheckDependency("docker") {
			cliio.Println("Error: Docker Desktop is not installed.")
			cliio.Println("Please install Docker Desktop: https://www.docker.com/products/docker-desktop/")
			return false
		}
		if !dockerx.IsDaemonRunning() {
			cliio.Println("Error: Docker Desktop is not running. Please start Docker Desktop.")
			return false
		}
		cliio.Println("  - Docker Engine: OK")
	}

	p, err := config.StatePath()
	if err == nil {
		cliio.Printf("  - Configuration directory: OK (%s)\n", filepath.Dir(p))
	}

	cliio.Println("\n==================================================")
	cliio.Println("Local prerequisites verified!")
	cliio.Println("Downloading managed LabOps images...")
	cliio.Println("--------------------------------------------------")

	if !updater.Run(cfg) {
		cliio.Println("\nWarning: Image download encountered an issue. You can re-run 'labops update' later.")
	}

	cliio.Println("\n==================================================")
	cliio.Println("Setup complete! You can now launch LabOps with:")
	cliio.Println("   labops start")
	return true
}
