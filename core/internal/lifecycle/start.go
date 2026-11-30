package lifecycle

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"labops/internal/cliio"
	"labops/internal/config"
	"labops/internal/content"
	"labops/internal/daemon"
	"labops/internal/dockerx"
	"labops/internal/health"
	"labops/internal/manifest"
	"labops/internal/platform"
)

func Start(cfg config.Config, args []string) bool {
	contentDir := config.ContentDir()
	localVer := content.ReadLocalVersionFrom(contentDir)
	if localVer == "" {
		_ = content.Sync(cfg.CDNURL, cfg.Channel, contentDir, false)
	} else {
		go func() {
			_ = content.Sync(cfg.CDNURL, cfg.Channel, contentDir, false)
		}()
	}

	wslAvailable, wslDistro := platform.CheckWSL2Available()

	for _, arg := range args {
		lower := strings.ToLower(arg)
		if lower == "--restart" || lower == "-r" {
			Stop()
			break
		}
	}

	for _, arg := range args {
		lower := strings.ToLower(arg)
		if lower == "--vm" || lower == "-v" || lower == "--vagrant" {
			cliio.Println("Notice: Vagrant/VM mode is currently disabled. Defaulting to Docker runtime.")
			break
		}
		if lower == "--docker" || lower == "-d" || lower == "--desktop" {
			return startDockerMode(cfg)
		}
		if lower == "--wsl" || lower == "-w" {
			if wslAvailable {
				return startWSL2Mode(cfg, wslDistro)
			}
			cliio.Println("Error: WSL2 with systemd is not ready.")
			return false
		}
	}

	if dockerx.IsDaemonRunning() {
		return startDockerMode(cfg)
	}

	if wslAvailable {
		return startWSL2Mode(cfg, wslDistro)
	}

	return startDockerMode(cfg)
}

func Restart(cfg config.Config, args []string) bool {
	Stop()
	return Start(cfg, args)
}

func EnsureImageSynced(wslDistro string, img manifest.ManagedImage, silent bool) (ok bool, updated bool) {
	expectedDigest := dockerx.NormalizeDigest(img.Digest)
	exists, drifted := dockerx.HasImageDrift(wslDistro, img.Remote, expectedDigest)
	displayName := img.Name
	if displayName == "" {
		displayName = img.Remote
	}
	if !exists || drifted {
		if !silent {
			if drifted {
				cliio.Printf("  -> Updating %s...\n", displayName)
			} else {
				cliio.Printf("  -> Downloading %s...\n", displayName)
			}
		}
		if !dockerx.PullImageWithDigest(wslDistro, img.Remote, expectedDigest, silent, cliio.Printf, os.Stdout, os.Stderr) {
			if !silent {
				cliio.Printf("  Error: failed to pull %s\n", displayName)
			}
			return false, false
		}
		updated = true
	}

	tagUpdated, tagErr := dockerx.SyncImageTags(wslDistro, img.Remote, img.Tags, silent, cliio.Printf)
	if tagErr != nil {
		if !silent {
			cliio.Printf("  Warning: %v\n", tagErr)
		}
		return false, updated
	}
	if tagUpdated {
		updated = true
	}
	return true, updated
}

func PreloadImages(wslDistro string, images []manifest.ManagedImage, silent bool) (allOK bool, anyUpdated bool) {
	allOK = true
	for _, img := range images {
		ok, updated := EnsureImageSynced(wslDistro, img, silent)
		if !ok {
			allOK = false
		}
		if updated {
			anyUpdated = true
		}
	}
	return allOK, anyUpdated
}

func countPendingImageUpdates(wslDistro string, images []manifest.ManagedImage) (drifted int, missing int) {
	for _, img := range images {
		exists, isDrifted := dockerx.HasImageDrift(wslDistro, img.Remote, dockerx.NormalizeDigest(img.Digest))
		if !exists {
			missing++
		} else if isDrifted {
			drifted++
		}
	}
	return drifted, missing
}

func syncManagedImagesOnStart(wslDistro string, relManifest *manifest.ReleaseManifest, stackImages []manifest.ManagedImage, labImages []manifest.ManagedImage) (allOK bool, anyUpdated bool) {
	allImages := append(append([]manifest.ManagedImage{}, stackImages...), labImages...)
	drifted, missing := countPendingImageUpdates(wslDistro, allImages)
	totalPending := drifted + missing

	if totalPending > 0 {
		versionSuffix := ""
		if relManifest != nil && relManifest.Version != "" {
			versionSuffix = fmt.Sprintf(" (%s)", relManifest.Version)
		}
		if drifted > 0 {
			cliio.Printf("New update detected%s: %d image(s) out of date. Updating...\n", versionSuffix, totalPending)
		} else {
			cliio.Printf("Downloading %d required container image(s)%s...\n", totalPending, versionSuffix)
		}
		cliio.Println("--------------------------------------------------")
	}

	stackOK, stackUpdated := PreloadImages(wslDistro, stackImages, false)
	labOK, labUpdated := PreloadImages(wslDistro, labImages, false)
	allOK = stackOK && labOK
	anyUpdated = stackUpdated || labUpdated

	if totalPending > 0 {
		cliio.Println("--------------------------------------------------")
		if allOK {
			if drifted > 0 {
				cliio.Println("Update complete. Launching LabOps...")
			} else {
				cliio.Println("Images ready. Launching LabOps...")
			}
		} else {
			cliio.Println("Warning: Some images could not be updated. Continuing startup...")
		}
	}

	return allOK, anyUpdated
}

func StartNativeStack(cfg config.Config, wslDistro string) bool {
	return startNativeStack(cfg, wslDistro)
}

func startNativeStack(cfg config.Config, wslDistro string) bool {
	inWSL := platform.IsWSLEnvironment()
	sysboxReady := dockerx.IsSysboxAvailable(wslDistro)

	var modeName string
	if sysboxReady {
		if inWSL {
			modeName = "WSL2 Native Mode (Sysbox Runtime, Unprivileged)"
		} else if wslDistro != "" && wslDistro != "native" {
			modeName = fmt.Sprintf("WSL2 Mode (%s, Sysbox Runtime)", wslDistro)
		} else {
			modeName = "Native Linux Mode (Sysbox Runtime)"
		}
	} else if inWSL || (wslDistro != "" && wslDistro != "native") {
		if wslDistro != "" && wslDistro != "native" {
			modeName = fmt.Sprintf("WSL2 Mode (%s, Privileged Fallback)", wslDistro)
		} else {
			modeName = "WSL2 Native Mode (Standard runc / Privileged Fallback)"
		}
	} else {
		modeName = "Docker Desktop / Local Mode (Privileged)"
	}

	cliio.Printf("\nStarting LabOps in %s...\n", modeName)
	cliio.Println("--------------------------------------------------")

	if !dockerx.EnsureReady(wslDistro, os.Stdout, os.Stderr, cliio.Printf) {
		cliio.Println("Error: Docker daemon did not respond in time.")
		cliio.Println("Please ensure Docker is running or start Docker inside WSL2.")
		return false
	}

	if health.IsAlreadyHealthy() {
		_ = daemon.EnsureRunning(cfg.Channel, cfg)
		cliio.Println("LabOps is already running at http://localhost:3000")
		_ = platform.OpenBrowser("http://localhost:3000")
		return true
	}

	labopsDir, err := config.LabOpsDir()
	if err != nil {
		cliio.Printf("Error: Unable to determine home directory: %v\n", err)
		return false
	}
	contentDir := config.ContentDir()
	if err := os.MkdirAll(contentDir, 0o755); err != nil {
		cliio.Printf("Error: Unable to create content directory: %v\n", err)
		return false
	}
	gitDataDir, err := config.GitDataDir()
	if err != nil {
		cliio.Printf("Error: Unable to create git data directory: %v\n", err)
		return false
	}

	var labopsVol, contentVol, gitDataVol string
	if runtime.GOOS == "windows" && wslDistro != "" && wslDistro != "native" {
		labopsVol = platform.ToWSLPath(labopsDir)
		contentVol = platform.ToWSLPath(contentDir)
		gitDataVol = platform.ToWSLPath(gitDataDir)
	} else {
		labopsVol = labopsDir
		contentVol = contentDir
		gitDataVol = gitDataDir
	}

	imageTag := strings.TrimPrefix(cfg.Channel, "preview-")

	gitImage := cfg.Registry + "/labops-git-server:latest"
	feImage := cfg.Registry + "/labops-frontend:" + imageTag
	proxyImage := cfg.Registry + "/labops-proxy:" + imageTag

	var stackImages, labImages []manifest.ManagedImage
	relManifest, mErr := manifest.FetchReleaseManifest(cfg.CDNURL, cfg.Channel)
	if mErr == nil && relManifest != nil && len(relManifest.Images) > 0 {
		stackImages, labImages = manifest.CategorizeManagedImages(manifest.ManagedImagesFromManifest(relManifest))
	} else {
		relManifest = nil
		stackImages, labImages = manifest.CategorizeManagedImages(manifest.DefaultImages(cfg.Registry, cfg.Channel))
	}

	for _, img := range stackImages {
		switch img.Key {
		case "git-server":
			gitImage = img.Remote
		case "frontend":
			feImage = img.Remote
		case "proxy":
			proxyImage = img.Remote
		}
	}

	allImagesOK, anyImagesUpdated := syncManagedImagesOnStart(wslDistro, relManifest, stackImages, labImages)

	if anyImagesUpdated {
		dockerx.PruneDanglingImages(wslDistro)
	}
	if relManifest != nil && allImagesOK {
		existingState, stateErr := config.ReadInstallState()
		if anyImagesUpdated || stateErr != nil || existingState.ReleaseVersion != relManifest.Version {
			localVer := content.ReadLocalVersionFrom(contentDir)
			_ = config.SaveInstallState(manifest.BuildInstallStateFromManifest(cfg.Channel, relManifest, wslDistro, localVer))
		}
	}

	cliio.Print("[1/4] Preparing workspace network... ")
	_, _, _ = dockerx.RunCmd(wslDistro, "network", "create", "labops-net")

	dockerx.CleanContainers(wslDistro, "labops-proxy", "labops-frontend", "labops-orchestrator", "labops-git-server", "labops-content-sync")
	cliio.Println("done.")

	if !platform.CheckPortAvailable(3000) {
		cliio.Println("\nError: Port 3000 is already in use by another application on your machine.")
		cliio.Println("Please close the conflicting application or run 'labops stop' to reset stale containers.")
		return false
	}

	cliio.Print("[2/4] Starting core services... ")

	gitCmd := []string{
		"run", "-d",
		"--name", "labops-git-server",
		"--net", "labops-net",
		"--net-alias", "git-server",
		"--restart", "unless-stopped",
		"-p", "3001:3000",
		"-v", gitDataVol + ":/data",
		"-e", "USER_UID=1000",
		"-e", "USER_GID=1000",
		"-e", "GITEA__database__DB_TYPE=sqlite3",
		"-e", "GITEA__database__PATH=/data/gitea/gitea.db",
		"-e", "GITEA__security__INSTALL_LOCK=true",
		"-e", "GITEA__security__SECRET_KEY=labops-secret-gitea-key-prod-random",
		"-e", "GITEA__server__DOMAIN=localhost",
		"-e", "GITEA__server__HTTP_PORT=3000",
		"-e", "GITEA__server__ROOT_URL=http://localhost:3000/git/",
		"-e", "GITEA__server__DISABLE_SSH=true",
		"-e", "GITEA__server__LFS_START_SERVER=false",
		"-e", "GITEA__service__DISABLE_REGISTRATION=false",
		"-e", "GITEA__service__REQUIRE_SIGNIN_VIEW=false",
		"-e", "GITEA__service__ENABLE_CAPTCHA=false",
		"-e", "GITEA__repository__ENABLE_PUSH_CREATE_USER=true",
		"-e", "GITEA__repository__DEFAULT_PRIVATE=public",
		gitImage,
		"sh", "-c", "(/bin/sh -c 'until su-exec git gitea admin user list >/dev/null 2>&1; do sleep 2; done; su-exec git gitea admin user create --username student --password password123 --email student@example.local --admin || true') & exec /usr/bin/entrypoint",
	}
	if _, stderr, err := dockerx.RunCmd(wslDistro, gitCmd...); err != nil {
		cliio.Println("FAILED")
		cliio.Printf("Error starting Git Server: %s\n", stderr)
		return false
	}

	if err := daemon.EnsureRunning(cfg.Channel, cfg); err != nil {
		cliio.Printf("Warning: Background content-sync daemon could not start: %v ", err)
	}

	cliio.Print("[3/4] Initializing gateway and web UI... ")

	feCmd := []string{
		"run", "-d",
		"--name", "labops-frontend",
		"--net", "labops-net",
		"--net-alias", "frontend",
		"--add-host", "host.docker.internal:host-gateway",
		"--restart", "unless-stopped",
		"-v", labopsVol + ":/app/.user_data",
		"-v", contentVol + ":/app/.content:ro",
		"-e", "NODE_ENV=production",
		"-e", "NEXT_TELEMETRY_DISABLED=1",
		"-e", "INTERNAL_ORCHESTRATOR_URL=http://host.docker.internal:4000",
		"-e", "NEXT_PUBLIC_ORCHESTRATOR_SECRET=local-dev-super-secret",
		"-e", "USER_DATA_DIR=/app/.user_data",
		"-e", "CONTENT_LOCAL_DIR=/app/.content",
		feImage,
	}
	if _, stderr, err := dockerx.RunCmd(wslDistro, feCmd...); err != nil {
		cliio.Println("FAILED")
		cliio.Printf("Error starting Frontend: %s\n", stderr)
		return false
	}

	proxyCmd := []string{
		"run", "-d",
		"--name", "labops-proxy",
		"--net", "labops-net",
		"--net-alias", "proxy",
		"--add-host", "host.docker.internal:host-gateway",
		"--restart", "unless-stopped",
		"-p", "3000:80",
		proxyImage,
	}
	if _, stderr, err := dockerx.RunCmd(wslDistro, proxyCmd...); err != nil {
		cliio.Println("FAILED")
		if strings.Contains(strings.ToLower(stderr), "port is already allocated") || strings.Contains(strings.ToLower(stderr), "address already in use") {
			cliio.Println("\nError: Port 3000 is already in use by another application on your machine.")
			cliio.Println("Please close the conflicting application or run 'labops stop' to reset stale containers.")
		} else {
			cliio.Printf("Error starting Proxy gateway: %s\n", stderr)
		}
		return false
	}
	cliio.Println("done.")

	cliio.Print("[4/4] Verifying health... ")
	frontendURL := "http://localhost:3000"
	if !health.PollOrchestratorEndpoint(45*time.Second) || !health.PollEndpoint(frontendURL, 45*time.Second) {
		cliio.Println("FAILED")
		cliio.Println("Error: Workspace took too long to respond. Run 'labops restart' or check 'labops logs'.")
		return false
	}

	cliio.Println("done.")
	cliio.Println("Opening http://localhost:3000 in your browser...")

	if err := platform.OpenBrowser(frontendURL); err != nil {
		cliio.Println("Please open http://localhost:3000 manually.")
	}

	return true
}

func StartWSL2Mode(cfg config.Config, distro string) bool {
	return startWSL2Mode(cfg, distro)
}

func startWSL2Mode(cfg config.Config, distro string) bool {
	return startNativeStack(cfg, distro)
}

func StartDockerMode(cfg config.Config) bool {
	return startDockerMode(cfg)
}

func startDockerMode(cfg config.Config) bool {
	if !platform.CheckDependency("docker") {
		if wslAvailable, distro := platform.CheckWSL2Available(); wslAvailable {
			cliio.Printf("Host 'docker' CLI not found, but detected WSL2 (%s).\n", distro)
			cliio.Println("Switching to Native WSL2 Mode...")
			return startWSL2Mode(cfg, distro)
		}
		if runtime.GOOS == "linux" {
			cliio.Println("Host 'docker' CLI not found. Attempting Native Linux auto-provisioning...")
			if platform.EnsureNativeLinuxProvisioned(os.Stdout, os.Stderr, cliio.Printf) && dockerx.EnsureReady("", os.Stdout, os.Stderr, cliio.Printf) {
				return startNativeStack(cfg, "")
			}
			cliio.Println("Error: 'docker' CLI is not found in PATH.")
			cliio.Println("Please install Docker CE or run 'sudo apt-get install docker-ce docker-ce-cli'.")
			return false
		}
		cliio.Println("Error: 'docker' CLI is not found in PATH.")
		cliio.Println("Please install Docker Desktop or ensure docker is in your PATH.")
		return false
	}

	if !dockerx.IsDaemonRunning() {
		if wslAvailable, distro := platform.CheckWSL2Available(); wslAvailable {
			cliio.Printf("Docker daemon not running on Windows host, but detected WSL2 (%s).\n", distro)
			cliio.Println("Switching to Native WSL2 Mode...")
			return startWSL2Mode(cfg, distro)
		}
		if runtime.GOOS == "linux" {
			cliio.Println("Docker daemon not running. Attempting to start daemon / auto-provision...")
			if platform.EnsureNativeLinuxProvisioned(os.Stdout, os.Stderr, cliio.Printf) && dockerx.EnsureReady("", os.Stdout, os.Stderr, cliio.Printf) {
				return startNativeStack(cfg, "")
			}
			cliio.Println("Error: Docker daemon is not running.")
			cliio.Println("Please start Docker daemon with 'sudo systemctl start docker' or run labops as root.")
			return false
		}
		cliio.Println("Error: Docker daemon is not running.")
		cliio.Println("Please start Docker Desktop or start Docker inside WSL2 and try again.")
		return false
	}

	return startNativeStack(cfg, "")
}
