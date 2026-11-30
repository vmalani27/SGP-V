package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type managedImage struct {
	Key    string
	Name   string
	Remote string
	Digest string
	Tags   []string
}

type ReleaseContentMeta struct {
	Version        string `json:"version"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	ArchiveURL     string `json:"archive_url"`
	CatalogURL     string `json:"catalog_url"`
}

type ReleaseImageMeta struct {
	Remote string `json:"remote"`
	Digest string `json:"digest,omitempty"`
	Alias  string `json:"alias,omitempty"`
}

type ReleaseManifest struct {
	Version     string                      `json:"version"`
	Channel     string                      `json:"channel"`
	PublishedAt string                      `json:"published_at"`
	Content     ReleaseContentMeta          `json:"content"`
	Images      map[string]ReleaseImageMeta `json:"images"`
}

type installState struct {
	ReleaseVersion string            `json:"release_version,omitempty"`
	Channel        string            `json:"channel"`
	ContentVersion string            `json:"content_version,omitempty"`
	UpdatedAt      string            `json:"updated_at"`
	Images         map[string]string `json:"images"`
	ImageDigests   map[string]string `json:"image_digests"`
}

var defaultChannel = "dev"
var defaultCDNURL = ""
var defaultRegistry = ""

func registryBase() string {
	if reg := strings.TrimSpace(os.Getenv("ECR_PUBLIC_REGISTRY")); reg != "" {
		return strings.TrimRight(reg, "/")
	}
	return strings.TrimRight(defaultRegistry, "/")
}

func isRetiredImageKey(key string) bool {
	return key == "content-sync"
}

func labOpsImages(channel string) []managedImage {
	base := registryBase()
	tag := channel
	if strings.HasPrefix(channel, "preview-") {
		tag = strings.TrimPrefix(channel, "preview-")
	}
	return []managedImage{
		{Key: "frontend", Name: "Frontend Service", Remote: base + "/labops-frontend:" + tag},
		{Key: "orchestrator", Name: "Orchestrator Service", Remote: base + "/labops-orchestrator:" + tag},
		{Key: "proxy", Name: "Proxy Image", Remote: base + "/labops-proxy:" + tag},
		{Key: "git-server", Name: "Git Server Image", Remote: base + "/labops-git-server:latest"},
		{Key: "labops-ubuntu", Name: "Base Ubuntu Lab Image", Remote: base + "/labops-ubuntu:" + tag, Tags: []string{"labops-ubuntu:latest"}},
		{Key: "labops-centos", Name: "CentOS Stream 9 Lab", Remote: base + "/labops-centos:" + tag, Tags: []string{"labops-centos:latest"}},
		{Key: "labops-docker", Name: "Docker Lab (DinD)", Remote: base + "/labops-docker:" + tag, Tags: []string{"labops-docker:latest"}},
		{Key: "labops-docker-fundamentals", Name: "Docker Fundamentals Lab", Remote: base + "/labops-docker-fundamentals:" + tag, Tags: []string{"labops-docker-fundamentals:latest"}},
		{Key: "labops-docker-build", Name: "Docker Build Lab", Remote: base + "/labops-docker-build:" + tag, Tags: []string{"labops-docker-build:latest"}},
		{Key: "labops-git-fundamentals", Name: "Git Fundamentals Lab", Remote: base + "/labops-git-fundamentals:" + tag, Tags: []string{"labops-git-fundamentals:latest"}},
	}
}

func managedImagesFromManifest(manifest *ReleaseManifest) []managedImage {
	if manifest == nil || len(manifest.Images) == 0 {
		return nil
	}

	keys := make([]string, 0, len(manifest.Images))
	for k := range manifest.Images {
		if isRetiredImageKey(k) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var images []managedImage
	for _, key := range keys {
		meta := manifest.Images[key]
		img := managedImage{
			Key:    key,
			Name:   imageDisplayName(key),
			Remote: strings.TrimSpace(meta.Remote),
			Digest: normalizeDigest(meta.Digest),
		}
		if alias := strings.TrimSpace(meta.Alias); alias != "" {
			img.Tags = []string{alias}
		}
		images = append(images, img)
	}
	return images
}

// GetManagedImages resolves target images & tags directly from the CDN release manifest.
func GetManagedImages(channel string) ([]managedImage, error) {
	cdnURL := GetContentCDNURL()
	manifest, err := fetchReleaseManifest(cdnURL, channel)
	if err != nil || manifest == nil || len(manifest.Images) == 0 {
		if err != nil {
			return nil, fmt.Errorf("failed to fetch release manifest for channel '%s' from %s: %v", channel, cdnURL, err)
		}
		return nil, fmt.Errorf("empty or invalid release manifest for channel '%s' from %s", channel, cdnURL)
	}

	return managedImagesFromManifest(manifest), nil
}

func imageDisplayName(key string) string {
	switch key {
	case "frontend":
		return "Frontend Service"
	case "orchestrator":
		return "Orchestrator Service"
	case "content-sync":
		return "Content-Sync Sidecar"
	case "proxy":
		return "Proxy Image"
	case "git-server":
		return "Git Server Image"
	case "labops-ubuntu":
		return "Base Ubuntu Lab Image"
	case "labops-centos":
		return "CentOS Stream 9 Lab"
	case "labops-docker":
		return "Docker Lab (DinD)"
	case "labops-docker-fundamentals":
		return "Docker Fundamentals Lab"
	case "labops-docker-build":
		return "Docker Build Lab"
	case "labops-git-fundamentals":
		return "Git Fundamentals Lab"
	default:
		return key
	}
}

func selectedChannel() string {
	for i, arg := range os.Args[2:] {
		lower := strings.ToLower(arg)
		if (lower == "--channel" || lower == "-c") && i+1 < len(os.Args[2:]) {
			return strings.ToLower(os.Args[2+i+1])
		}
		if strings.HasPrefix(lower, "--channel=") {
			return strings.ToLower(strings.TrimPrefix(lower, "--channel="))
		}
	}
	channel := strings.TrimSpace(os.Getenv("LABOPS_CHANNEL"))
	if channel == "" {
		return defaultChannel
	}
	return channel
}

// GetContentCDNURL returns the content CDN URL injected at build or overridden via environment.
func GetContentCDNURL() string {
	var cdn string
	if env := strings.TrimSpace(os.Getenv("CDN_URL")); env != "" {
		cdn = env
	} else {
		cdn = defaultCDNURL
	}
	cdn = strings.TrimRight(cdn, "/")
	if idx := strings.Index(cdn, "://"); idx != -1 {
		proto := cdn[:idx+3]
		rest := strings.ReplaceAll(cdn[idx+3:], "//", "/")
		cdn = proto + rest
	}
	return cdn
}

func fetchReleaseManifest(cdnURL string, channel string) (*ReleaseManifest, error) {
	if cdnURL == "" {
		return nil, fmt.Errorf("no CDN URL configured")
	}
	url := fmt.Sprintf("%s/releases/%s.json", strings.TrimRight(cdnURL, "/"), channel)
	client := http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d fetching release manifest", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var manifest ReleaseManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("invalid release manifest JSON: %v", err)
	}
	return &manifest, nil
}

func statePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(configDir, "labops")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.json"), nil
}

func readInstallState() (*installState, error) {
	path, err := statePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var state installState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func normalizeDigest(value string) string {
	d := strings.ToLower(strings.TrimSpace(value))
	if d == "" {
		return ""
	}
	if !strings.Contains(d, ":") {
		d = "sha256:" + d
	}
	return d
}

func shortDigest(digest string) string {
	d := strings.TrimPrefix(normalizeDigest(digest), "sha256:")
	if len(d) > 12 {
		return d[:12]
	}
	return d
}

func extractDigestsFromRepoDigests(repoDigests []string) []string {
	digests := make([]string, 0, len(repoDigests))
	for _, item := range repoDigests {
		if idx := strings.Index(item, "@"); idx != -1 {
			if norm := normalizeDigest(item[idx+1:]); norm != "" {
				digests = append(digests, norm)
			}
		}
	}
	return digests
}

func containsDigest(digests []string, target string) bool {
	normTarget := normalizeDigest(target)
	if normTarget == "" {
		return false
	}
	for _, d := range digests {
		if normalizeDigest(d) == normTarget {
			return true
		}
	}
	return false
}

func imageRepoWithoutTag(ref string) string {
	ref = strings.TrimSpace(ref)
	if idx := strings.Index(ref, "@"); idx != -1 {
		ref = ref[:idx]
	}
	lastSlash := strings.LastIndex(ref, "/")
	lastColon := strings.LastIndex(ref, ":")
	if lastColon > lastSlash {
		return ref[:lastColon]
	}
	return ref
}

func localImageDigests(wslDistro string, image string) ([]string, bool) {
	out, _, err := RunDockerCmd(wslDistro, "image", "inspect", "--format", "{{json .RepoDigests}}", image)
	if err != nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(out)
	if trimmed == "" || trimmed == "null" {
		return nil, true
	}
	var repoDigests []string
	if err := json.Unmarshal([]byte(trimmed), &repoDigests); err != nil {
		return nil, true
	}
	return extractDigestsFromRepoDigests(repoDigests), true
}

func imageDigest(image string, useWSL bool, wslDistro string) string {
	targetDistro := ""
	if useWSL {
		targetDistro = wslDistro
	}
	digests, exists := localImageDigests(targetDistro, image)
	if !exists || len(digests) == 0 {
		return ""
	}
	return digests[0]
}

func evalImageDrift(exists bool, localDigests []string, expectedDigest string) (bool, bool) {
	if !exists {
		return false, false
	}
	normExpected := normalizeDigest(expectedDigest)
	if normExpected == "" || len(localDigests) == 0 {
		return true, false
	}
	if containsDigest(localDigests, normExpected) {
		return true, false
	}
	return true, true
}

func hasImageDrift(wslDistro string, imageName string, expectedDigest string) (bool, bool) {
	localDigests, exists := localImageDigests(wslDistro, imageName)
	return evalImageDrift(exists, localDigests, expectedDigest)
}

func runDockerPull(wslDistro string, target string, silent bool) error {
	var cmd *exec.Cmd
	if wslDistro != "" && wslDistro != "native" {
		cmd = exec.Command("wsl.exe", "-d", wslDistro, "docker", "pull", target)
	} else {
		cmd = exec.Command("docker", "pull", target)
	}
	if !silent {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	return cmd.Run()
}

func runDockerPullWithRetry(wslDistro string, target string, silent bool) bool {
	const maxRetries = 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if err := runDockerPull(wslDistro, target, silent); err == nil {
			return true
		}
		if attempt < maxRetries {
			backoff := time.Duration(attempt*4) * time.Second
			if !silent {
				Printf("  Warning: pull failed for %s, retrying in %v...\n", target, backoff)
			}
			time.Sleep(backoff)
		}
	}
	return false
}

// pullImageWithDigest pulls by immutable manifest digest when available and binds the mutable remote tag to it.
func pullImageWithDigest(wslDistro string, remote string, expectedDigest string, silent bool) bool {
	normDigest := normalizeDigest(expectedDigest)
	pullTarget := remote
	if normDigest != "" {
		if repo := imageRepoWithoutTag(remote); repo != "" {
			pullTarget = repo + "@" + normDigest
		}
	}

	if runDockerPullWithRetry(wslDistro, pullTarget, silent) {
		if pullTarget != remote {
			tagSrc := pullTarget
			if imgID, _, idErr := RunDockerCmd(wslDistro, "image", "inspect", "--format", "{{.Id}}", pullTarget); idErr == nil && strings.TrimSpace(imgID) != "" {
				tagSrc = strings.TrimSpace(imgID)
			}
			if _, stderr, tagErr := RunDockerCmd(wslDistro, "image", "tag", tagSrc, remote); tagErr != nil {
				if !silent {
					Printf("  Error: failed to tag %s as %s: %s (%v)\n", tagSrc, remote, stderr, tagErr)
				}
				return false
			}
		}
		return true
	}

	if pullTarget != remote {
		if !silent {
			Printf("  Warning: digest pull failed for %s, falling back to %s...\n", pullTarget, remote)
		}
		return runDockerPullWithRetry(wslDistro, remote, silent)
	}
	return false
}

// syncImageTags ensures alias tags point to the exact same image ID as sourceImage.
func syncImageTags(wslDistro string, sourceImage string, tags []string, silent bool) (updated bool, err error) {
	if len(tags) == 0 {
		return false, nil
	}
	srcID, _, srcErr := RunDockerCmd(wslDistro, "image", "inspect", "--format", "{{.Id}}", sourceImage)
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		tagID, _, tagErr := RunDockerCmd(wslDistro, "image", "inspect", "--format", "{{.Id}}", tag)
		if tagErr != nil || (srcErr == nil && strings.TrimSpace(tagID) != strings.TrimSpace(srcID)) {
			if !silent {
				Printf("  -> Tagging %s as %s...\n", sourceImage, tag)
			}
			if _, stderr, err := RunDockerCmd(wslDistro, "image", "tag", sourceImage, tag); err != nil {
				return updated, fmt.Errorf("failed to tag %s as %s: %s (%v)", sourceImage, tag, stderr, err)
			}
			updated = true
		}
	}
	return updated, nil
}

func pruneDanglingImages(wslDistro string) {
	_, _, _ = RunDockerCmd(wslDistro, "image", "prune", "-f")
}

func buildInstallStateFromManifest(channel string, manifest *ReleaseManifest, wslDistro string) installState {
	state := installState{
		Channel:        channel,
		ReleaseVersion: manifest.Version,
		ContentVersion: manifest.Content.Version,
		UpdatedAt:      time.Now().UTC().Format(time.RFC3339),
		Images:         make(map[string]string),
		ImageDigests:   make(map[string]string),
	}
	for _, img := range managedImagesFromManifest(manifest) {
		state.Images[img.Key] = img.Remote
		digest := img.Digest
		if digest == "" {
			if digests, exists := localImageDigests(wslDistro, img.Remote); exists && len(digests) > 0 {
				digest = digests[0]
			}
		}
		state.ImageDigests[img.Key] = digest
	}
	if state.ContentVersion == "" {
		state.ContentVersion = ReadLocalContentVersion()
	}
	return state
}

func saveInstallState(state installState) error {
	path, err := statePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// RunUpdate installs or updates the student-facing application and lab images.
func RunUpdate() bool {
	wslReady, wslDistro := CheckWSLDockerReady()
	useWSL := false

	if !IsDockerDaemonRunning() {
		if wslReady {
			useWSL = true
		} else {
			Println("LabOps cannot update because the Docker daemon is not running on host or inside WSL2.")
			return false
		}
	}

	targetDistro := ""
	if useWSL {
		targetDistro = wslDistro
	}
	if !EnsureDockerReady(targetDistro) {
		Println("LabOps cannot update because the Docker daemon did not respond in time.")
		return false
	}

	channel := selectedChannel()
	cdnURL := GetContentCDNURL()
	manifest, err := fetchReleaseManifest(cdnURL, channel)

	state := installState{
		Channel:      channel,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		Images:       make(map[string]string),
		ImageDigests: make(map[string]string),
	}

	if useWSL {
		Printf("Updating LabOps (%s channel) via WSL2 (%s)\n", channel, wslDistro)
	} else {
		Printf("Updating LabOps (%s channel)\n", channel)
	}
	if manifest != nil {
		Printf("Release version: %s\n", manifest.Version)
		state.ReleaseVersion = manifest.Version
		state.ContentVersion = manifest.Content.Version
	} else {
		Printf("Notice: No release manifest for channel '%s' (falling back to direct channel tags)\n", channel)
		if err != nil {
			// Intentionally silent or verbose if needed
		}
	}

	Println("==================================================")
	Println("[1/2] Updating course curriculum content...")
	if err := SyncCourseContent(cdnURL, true); err != nil {
		Printf("Warning: Could not sync latest content from %s: %v\n", cdnURL, err)
		Println("Continuing with cached course content...")
	}

	Println("\n[2/2] Updating managed container images...")

	if manifest != nil && len(manifest.Images) > 0 {
		images := managedImagesFromManifest(manifest)
		for index, img := range images {
			exists, drifted := hasImageDrift(targetDistro, img.Remote, img.Digest)
			if exists && !drifted && img.Digest != "" {
				Printf("  - [%d/%d] %s is already up to date (%s).\n", index+1, len(images), img.Name, shortDigest(img.Digest))
			} else {
				Printf("  - [%d/%d] Updating %s (%s)...\n", index+1, len(images), img.Name, img.Remote)
				if !pullImageWithDigest(targetDistro, img.Remote, img.Digest, false) {
					Printf("Update failed for %s\n", img.Name)
					return false
				}
			}

			if _, tagErr := syncImageTags(targetDistro, img.Remote, img.Tags, false); tagErr != nil {
				Printf("Update failed while tagging %s: %v\n", img.Name, tagErr)
				return false
			}

			state.Images[img.Key] = img.Remote
			digest := img.Digest
			if digest == "" {
				digest = imageDigest(img.Remote, useWSL, wslDistro)
			}
			state.ImageDigests[img.Key] = digest
		}
	} else {
		images := labOpsImages(channel)
		for index, image := range images {
			Printf("  - [%d/%d] Updating %s...\n", index+1, len(images), image.Name)
			if !pullImageWithDigest(targetDistro, image.Remote, "", false) {
				Printf("Update failed for %s\n", image.Name)
				return false
			}
			if _, tagErr := syncImageTags(targetDistro, image.Remote, image.Tags, false); tagErr != nil {
				Printf("Update failed while preparing %s: %v\n", image.Name, tagErr)
				return false
			}
			key := image.Key
			if key == "" {
				key = image.Name
			}
			state.Images[key] = image.Remote
			state.ImageDigests[key] = imageDigest(image.Remote, useWSL, wslDistro)
		}
	}

	if state.ContentVersion == "" {
		state.ContentVersion = ReadLocalContentVersion()
	}

	if err := saveInstallState(state); err != nil {
		Printf("Images updated, but LabOps state could not be saved: %v\n", err)
		return false
	}

	Println("\nCleaning up unused dangling image layers...")
	pruneDanglingImages(targetDistro)

	Println("==================================================")
	Println("LabOps is up to date. Run 'labops start' to launch it.")
	return true
}

// RunVersion displays the locally recorded application update state.
func RunVersion() bool {
	path, err := statePath()
	if err != nil {
		Printf("Unable to locate LabOps state: %v\n", err)
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			Println("LabOps is not installed. Run 'labops update' first.")
			return true
		}
		Printf("Unable to read LabOps state: %v\n", err)
		return false
	}
	var state installState
	if err := json.Unmarshal(data, &state); err != nil {
		Printf("LabOps state is invalid: %v\n", err)
		return false
	}
	if state.ReleaseVersion != "" {
		Printf("LabOps release:  %s\n", state.ReleaseVersion)
	} else {
		Println("LabOps release:  (custom / dev build)")
	}
	Printf("LabOps channel:  %s\n", state.Channel)
	Printf("Content CDN:     %s\n", GetContentCDNURL())
	Printf("Content version: %s\n", ReadLocalContentVersion())
	Printf("Content cache:   %s\n", GetContentDir())
	Printf("Last update:     %s\n", state.UpdatedAt)
	Printf("Managed images:  %d\n", len(state.Images))
	if len(state.ImageDigests) > 0 {
		Println("\nInstalled Images & Digests:")
		keys := make([]string, 0, len(state.ImageDigests))
		for k := range state.ImageDigests {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, img := range keys {
			digest := state.ImageDigests[img]
			if digest != "" {
				Printf("  - %-28s %s\n", img, digest)
			} else {
				Printf("  - %-28s %s\n", img, state.Images[img])
			}
		}
	}
	return true
}