package main

import (
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"labops/internal/config"
	"labops/internal/content"
	"labops/internal/dockerx"
	"labops/internal/manifest"
	"labops/internal/platform"
)

// PollEndpoint pings an HTTP URL and returns true when it responds with 200 OK.
func PollEndpoint(url string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	client := http.Client{Timeout: 2 * time.Second}

	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return false
}

// PollOrchestratorEndpoint checks the orchestrator health via the Nginx gateway or legacy port.
func PollOrchestratorEndpoint(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	client := http.Client{Timeout: 2 * time.Second}

	for time.Now().Before(deadline) {
		if resp, err := client.Get("http://localhost:3000/health"); err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return true
		}
		if resp, err := client.Get("http://localhost:8001/health"); err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return false
}

// IsAlreadyHealthy performs a fast check to see if the LabOps stack is already running and responsive.
func IsAlreadyHealthy() bool {
	client := http.Client{Timeout: 1200 * time.Millisecond}

	resp, err := client.Get("http://localhost:3000")
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 500 {
		return false
	}
	resp.Body.Close()

	if resp2, err := client.Get("http://localhost:3000/health"); err == nil && resp2.StatusCode == http.StatusOK {
		resp2.Body.Close()
		return true
	} else if resp2 != nil {
		resp2.Body.Close()
	}

	if resp3, err := client.Get("http://localhost:8001/health"); err == nil && resp3.StatusCode == http.StatusOK {
		resp3.Body.Close()
		return true
	} else if resp3 != nil {
		resp3.Body.Close()
	}

	return false
}

// EnsureImageSynced verifies that a managed image exists locally and matches the expected upstream digest.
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
				Printf("  -> Updating %s...\n", displayName)
			} else {
				Printf("  -> Downloading %s...\n", displayName)
			}
		}
		if !dockerx.PullImageWithDigest(wslDistro, img.Remote, expectedDigest, silent, Printf, os.Stdout, os.Stderr) {
			if !silent {
				Printf("  Error: failed to pull %s\n", displayName)
			}
			return false, false
		}
		updated = true
	}

	tagUpdated, tagErr := dockerx.SyncImageTags(wslDistro, img.Remote, img.Tags, silent, Printf)
	if tagErr != nil {
		if !silent {
			Printf("  Warning: %v\n", tagErr)
		}
		return false, updated
	}
	if tagUpdated {
		updated = true
	}
	return true, updated
}

// PreloadImages pulls and tags images sequentially with backoff retry to avoid ECR rate limiting.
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
			Printf("New update detected%s: %d image(s) out of date. Updating...\n", versionSuffix, totalPending)
		} else {
			Printf("Downloading %d required container image(s)%s...\n", totalPending, versionSuffix)
		}
		Println("--------------------------------------------------")
	}

	stackOK, stackUpdated := PreloadImages(wslDistro, stackImages, false)
	labOK, labUpdated := PreloadImages(wslDistro, labImages, false)
	allOK = stackOK && labOK
	anyUpdated = stackUpdated || labUpdated

	if totalPending > 0 {
		Println("--------------------------------------------------")
		if allOK {
			if drifted > 0 {
				Println("Update complete. Launching LabOps...")
			} else {
				Println("Images ready. Launching LabOps...")
			}
		} else {
			Println("Warning: Some images could not be updated. Continuing startup...")
		}
	}

	return allOK, anyUpdated
}

// StartNativeStack manages the container stack natively without docker-compose.
func StartNativeStack(wslDistro string) bool {
	inWSL := platform.IsWSLEnvironment()
	sysboxReady := dockerx.IsSysboxAvailable(wslDistro)

	var modeName, runtimeMode string
	if sysboxReady {
		runtimeMode = "sysbox"
		if inWSL {
			modeName = "WSL2 Native Mode (Sysbox Runtime, Unprivileged)"
		} else if wslDistro != "" && wslDistro != "native" {
			modeName = fmt.Sprintf("WSL2 Mode (%s, Sysbox Runtime)", wslDistro)
		} else {
			modeName = "Native Linux Mode (Sysbox Runtime)"
		}
	} else if inWSL || (wslDistro != "" && wslDistro != "native") {
		runtimeMode = "privileged"
		if wslDistro != "" && wslDistro != "native" {
			modeName = fmt.Sprintf("WSL2 Mode (%s, Privileged Fallback)", wslDistro)
		} else {
			modeName = "WSL2 Native Mode (Standard runc / Privileged Fallback)"
		}
	} else {
		runtimeMode = "privileged"
		modeName = "Docker Desktop / Local Mode (Privileged)"
	}

	Printf("\nStarting LabOps in %s...\n", modeName)
	Println("--------------------------------------------------")

	if !dockerx.EnsureReady(wslDistro, os.Stdout, os.Stderr, Printf) {
		Println("Error: Docker daemon did not respond in time.")
		Println("Please ensure Docker is running or start Docker inside WSL2.")
		return false
	}

	cfg := runtimeConfig()

	// Fast-path: if workspace is already running and healthy
	if IsAlreadyHealthy() {
		_ = ensureSyncDaemonRunning(cfg.Channel)
		Println("LabOps is already running at http://localhost:3000")
		_ = platform.OpenBrowser("http://localhost:3000")
		return true
	}

	labopsDir, err := config.LabOpsDir()
	if err != nil {
		Printf("Error: Unable to determine home directory: %v\n", err)
		return false
	}
	contentDir := config.ContentDir()
	if err := os.MkdirAll(contentDir, 0o755); err != nil {
		Printf("Error: Unable to create content directory: %v\n", err)
		return false
	}
	gitDataDir, err := config.GitDataDir()
	if err != nil {
		Printf("Error: Unable to create git data directory: %v\n", err)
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
	orchImage := cfg.Registry + "/labops-orchestrator:" + imageTag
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
		case "orchestrator":
			orchImage = img.Remote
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

	// [1/4] Preparing workspace network
	Print("[1/4] Preparing workspace network... ")
	_, _, _ = dockerx.RunCmd(wslDistro, "network", "create", "labops-net")

	dockerx.CleanContainers(wslDistro, "labops-proxy", "labops-frontend", "labops-orchestrator", "labops-git-server", "labops-content-sync")
	Println("done.")

	if !platform.CheckPortAvailable(3000) {
		Println("\nError: Port 3000 is already in use by another application on your machine.")
		Println("Please close the conflicting application or run 'labops stop' to reset stale containers.")
		return false
	}

	// [2/4] Starting core services (git-server, content-sync daemon, orchestrator)
	Print("[2/4] Starting core services... ")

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
		Println("FAILED")
		Printf("Error starting Git Server: %s\n", stderr)
		return false
	}

	if err := ensureSyncDaemonRunning(cfg.Channel); err != nil {
		Printf("Warning: Background content-sync daemon could not start: %v ", err)
	}

	orchCmd := []string{
		"run", "-d",
		"--name", "labops-orchestrator",
		"--net", "labops-net",
		"--net-alias", "orchestrator",
		"--restart", "unless-stopped",
		"--privileged",
		"--user", "0:0",
		"-v", "/var/run/docker.sock:/var/run/docker.sock",
		"-e", "DOCKER_HOST=unix:///var/run/docker.sock",
		"-e", "LAB_PREFIX=labops-lab",
		"-e", "DEMO_PREFIX=labops-demo",
		"-e", "LAB_TIMEOUT_MINUTES=40",
		"-e", "DEMO_TIMEOUT_MINUTES=30",
		"-e", "CONTAINER_RUNTIME_MODE=" + runtimeMode,
		"-e", "ORCHESTRATOR_SECRET=local-dev-super-secret",
		"-e", "CDN_URL=" + cfg.CDNURL,
		"-e", "LABOPS_CHANNEL=" + cfg.Channel,
		"-e", "IMAGE_TAG=" + imageTag,
		orchImage,
	}
	if _, stderr, err := dockerx.RunCmd(wslDistro, orchCmd...); err != nil {
		Println("FAILED")
		Printf("Error starting Orchestrator: %s\n", stderr)
		return false
	}
	Println("done.")

	// [3/4] Initializing gateway and web UI
	Print("[3/4] Initializing gateway and web UI... ")

	feCmd := []string{
		"run", "-d",
		"--name", "labops-frontend",
		"--net", "labops-net",
		"--net-alias", "frontend",
		"--restart", "unless-stopped",
		"-v", labopsVol + ":/app/.user_data",
		"-v", contentVol + ":/app/.content:ro",
		"-e", "NODE_ENV=production",
		"-e", "NEXT_TELEMETRY_DISABLED=1",
		"-e", "INTERNAL_ORCHESTRATOR_URL=http://orchestrator:8000",
		"-e", "NEXT_PUBLIC_ORCHESTRATOR_SECRET=local-dev-super-secret",
		"-e", "USER_DATA_DIR=/app/.user_data",
		"-e", "CONTENT_LOCAL_DIR=/app/.content",
		feImage,
	}
	if _, stderr, err := dockerx.RunCmd(wslDistro, feCmd...); err != nil {
		Println("FAILED")
		Printf("Error starting Frontend: %s\n", stderr)
		return false
	}

	proxyCmd := []string{
		"run", "-d",
		"--name", "labops-proxy",
		"--net", "labops-net",
		"--net-alias", "proxy",
		"--restart", "unless-stopped",
		"-p", "3000:80",
		proxyImage,
	}
	if _, stderr, err := dockerx.RunCmd(wslDistro, proxyCmd...); err != nil {
		Println("FAILED")
		if strings.Contains(strings.ToLower(stderr), "port is already allocated") || strings.Contains(strings.ToLower(stderr), "address already in use") {
			Println("\nError: Port 3000 is already in use by another application on your machine.")
			Println("Please close the conflicting application or run 'labops stop' to reset stale containers.")
		} else {
			Printf("Error starting Proxy gateway: %s\n", stderr)
		}
		return false
	}
	Println("done.")

	// [4/4] Verifying health
	Print("[4/4] Verifying health... ")
	frontendURL := "http://localhost:3000"
	if !PollOrchestratorEndpoint(45*time.Second) || !PollEndpoint(frontendURL, 45*time.Second) {
		Println("FAILED")
		Println("Error: Workspace took too long to respond. Run 'labops restart' or check 'labops logs'.")
		return false
	}

	Println("done.")
	Println("Opening http://localhost:3000 in your browser...")

	if err := platform.OpenBrowser(frontendURL); err != nil {
		Println("Please open http://localhost:3000 manually.")
	}

	return true
}

// StartWSL2Mode boots LabOps using Docker inside the specified WSL2 distribution.
func StartWSL2Mode(distro string) bool {
	return StartNativeStack(distro)
}

// StartDockerMode boots LabOps using the local Docker Desktop / Docker Engine.
func StartDockerMode() bool {
	if !platform.CheckDependency("docker") {
		if wslAvailable, distro := platform.CheckWSL2Available(); wslAvailable {
			Printf("Host 'docker' CLI not found, but detected WSL2 (%s).\n", distro)
			Println("Switching to Native WSL2 Mode...")
			return StartWSL2Mode(distro)
		}
		if runtime.GOOS == "linux" {
			Println("Host 'docker' CLI not found. Attempting Native Linux auto-provisioning...")
			if platform.EnsureNativeLinuxProvisioned(os.Stdout, os.Stderr, Printf) && dockerx.EnsureReady("", os.Stdout, os.Stderr, Printf) {
				return StartNativeStack("")
			}
			Println("Error: 'docker' CLI is not found in PATH.")
			Println("Please install Docker CE or run 'sudo apt-get install docker-ce docker-ce-cli'.")
			return false
		}
		Println("Error: 'docker' CLI is not found in PATH.")
		Println("Please install Docker Desktop or ensure docker is in your PATH.")
		return false
	}

	if !dockerx.IsDaemonRunning() {
		if wslAvailable, distro := platform.CheckWSL2Available(); wslAvailable {
			Printf("Docker daemon not running on Windows host, but detected WSL2 (%s).\n", distro)
			Println("Switching to Native WSL2 Mode...")
			return StartWSL2Mode(distro)
		}
		if runtime.GOOS == "linux" {
			Println("Docker daemon not running. Attempting to start daemon / auto-provision...")
			if platform.EnsureNativeLinuxProvisioned(os.Stdout, os.Stderr, Printf) && dockerx.EnsureReady("", os.Stdout, os.Stderr, Printf) {
				return StartNativeStack("")
			}
			Println("Error: Docker daemon is not running.")
			Println("Please start Docker daemon with 'sudo systemctl start docker' or run labops as root.")
			return false
		}
		Println("Error: Docker daemon is not running.")
		Println("Please start Docker Desktop or start Docker inside WSL2 and try again.")
		return false
	}

	return StartNativeStack("")
}

// RunStart handles runtime selection, port checks, and environment bootstrap.
func RunStart() bool {
	cfg := runtimeConfig()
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

	for _, arg := range os.Args[2:] {
		lower := strings.ToLower(arg)
		if lower == "--restart" || lower == "-r" {
			RunStop()
			break
		}
	}

	for _, arg := range os.Args[2:] {
		lower := strings.ToLower(arg)
		if lower == "--vm" || lower == "-v" || lower == "--vagrant" {
			Println("Notice: Vagrant/VM mode is currently disabled. Defaulting to Docker runtime.")
			break
		}
		if lower == "--docker" || lower == "-d" || lower == "--desktop" {
			return StartDockerMode()
		}
		if lower == "--wsl" || lower == "-w" {
			if wslAvailable {
				return StartWSL2Mode(wslDistro)
			}
			Println("Error: WSL2 with systemd is not ready.")
			return false
		}
	}

	if dockerx.IsDaemonRunning() {
		return StartDockerMode()
	}

	if wslAvailable {
		return StartWSL2Mode(wslDistro)
	}

	return StartDockerMode()
}

// RunRestart stops any running services and performs a clean start.
func RunRestart() bool {
	RunStop()
	return RunStart()
}
