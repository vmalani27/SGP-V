package setup

import (
	"os"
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

		if !dockerx.EnsureReady(distro, os.Stdout, os.Stderr, cliio.Printf) {
			cliio.Printf("Error: Docker Engine could not be provisioned in WSL2 distro %q.\n", distro)
			return false
		}
		if !dockerx.IsSysboxAvailable(distro) {
			cliio.Printf("Error: Sysbox is required but is not registered in WSL2 distro %q.\n", distro)
			return false
		}
		cliio.Printf("  - Docker Engine + Sysbox: OK (WSL2: %s)\n", distro)

	case "linux":
		cliio.Println("Target Platform: Linux Native")
		if !platform.CheckDependency("docker") {
			cliio.Println("Error: 'docker' CLI is not installed.")
			cliio.Println("Please install Docker: https://docs.docker.com/engine/install/")
			return false
		}
		if !dockerx.EnsureReady("", os.Stdout, os.Stderr, cliio.Printf) {
			cliio.Println("Error: Docker Engine could not be provisioned on Linux.")
			return false
		}
		if !dockerx.IsSysboxAvailable("") {
			cliio.Println("Error: Sysbox is required but is not registered in the Linux Docker Engine.")
			return false
		}
		cliio.Println("  - Docker Engine + Sysbox: OK")

	case "darwin":
		cliio.Println("Error: LabOps labs require Sysbox on native Linux or inside WSL2 on Windows; macOS Docker Desktop is not supported.")
		return false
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
