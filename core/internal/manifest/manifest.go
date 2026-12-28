package manifest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"labops/internal/config"
	"labops/internal/dockerx"
)

// ManagedImage describes a container image managed by the LabOps CLI.
type ManagedImage struct {
	Key    string
	Name   string
	Remote string
	Digest string
	Tags   []string
}

// ReleaseContentMeta describes published curriculum content metadata in a release manifest.
type ReleaseContentMeta struct {
	Version        string `json:"version"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	ArchiveURL     string `json:"archive_url"`
	CatalogURL     string `json:"catalog_url"`
}

// ReleaseImageMeta describes a single image entry in a release manifest.
type ReleaseImageMeta struct {
	Remote string `json:"remote"`
	Digest string `json:"digest,omitempty"`
	Alias  string `json:"alias,omitempty"`
}

// ReleaseManifest represents a channel release manifest fetched from the CDN.
type ReleaseManifest struct {
	Version     string                      `json:"version"`
	Channel     string                      `json:"channel"`
	PublishedAt string                      `json:"published_at"`
	Content     ReleaseContentMeta          `json:"content"`
	Images      map[string]ReleaseImageMeta `json:"images"`
}

// IsRetiredImageKey reports whether key refers to a retired image that should be skipped.
func IsRetiredImageKey(key string) bool {
	return key == "content-sync" || key == "orchestrator" || key == "frontend" || key == "proxy"
}

// ImageDisplayName returns the human-friendly name for a managed image key.
func ImageDisplayName(key string) string {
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

// DefaultImages returns the fallback list of managed images when no release manifest is available.
func DefaultImages(registryBase string, channel string) []ManagedImage {
	base := strings.TrimRight(registryBase, "/")
	tag := channel
	if strings.HasPrefix(channel, "preview-") {
		tag = strings.TrimPrefix(channel, "preview-")
	}
	return []ManagedImage{
		{Key: "git-server", Name: "Git Server Image", Remote: base + "/labops-git-server:latest"},
		{Key: "labops-ubuntu", Name: "Base Ubuntu Lab Image", Remote: base + "/labops-ubuntu:" + tag, Tags: []string{"labops-ubuntu:latest"}},
		{Key: "labops-centos", Name: "CentOS Stream 9 Lab", Remote: base + "/labops-centos:" + tag, Tags: []string{"labops-centos:latest"}},
		{Key: "labops-docker", Name: "Docker Lab (DinD)", Remote: base + "/labops-docker:" + tag, Tags: []string{"labops-docker:latest"}},
		{Key: "labops-docker-fundamentals", Name: "Docker Fundamentals Lab", Remote: base + "/labops-docker-fundamentals:" + tag, Tags: []string{"labops-docker-fundamentals:latest"}},
		{Key: "labops-docker-build", Name: "Docker Build Lab", Remote: base + "/labops-docker-build:" + tag, Tags: []string{"labops-docker-build:latest"}},
		{Key: "labops-git-fundamentals", Name: "Git Fundamentals Lab", Remote: base + "/labops-git-fundamentals:" + tag, Tags: []string{"labops-git-fundamentals:latest"}},
		{Key: "labops-ansible-workstation", Name: "Ansible EX294 Workstation", Remote: base + "/labops-ansible-workstation:" + tag, Tags: []string{"labops-ansible-workstation:latest"}},
		{Key: "labops-ansible-node", Name: "Ansible EX294 Managed Node", Remote: base + "/labops-ansible-node:" + tag, Tags: []string{"labops-ansible-node:latest"}},
	}
}

// FetchReleaseManifest retrieves and parses the release manifest JSON for a channel from the CDN.
func FetchReleaseManifest(cdnURL string, channel string) (*ReleaseManifest, error) {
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

// ManagedImagesFromManifest converts a ReleaseManifest into sorted ManagedImage entries, filtering retired keys.
func ManagedImagesFromManifest(manifest *ReleaseManifest) []ManagedImage {
	if manifest == nil || len(manifest.Images) == 0 {
		return nil
	}

	keys := make([]string, 0, len(manifest.Images))
	for k := range manifest.Images {
		if IsRetiredImageKey(k) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var images []ManagedImage
	for _, key := range keys {
		meta := manifest.Images[key]
		img := ManagedImage{
			Key:    key,
			Name:   ImageDisplayName(key),
			Remote: strings.TrimSpace(meta.Remote),
			Digest: dockerx.NormalizeDigest(meta.Digest),
		}
		if alias := strings.TrimSpace(meta.Alias); alias != "" {
			img.Tags = []string{alias}
		}
		images = append(images, img)
	}
	return images
}

// GetManagedImages resolves target images & tags directly from the CDN release manifest.
func GetManagedImages(cdnURL string, channel string) ([]ManagedImage, error) {
	manifest, err := FetchReleaseManifest(cdnURL, channel)
	if err != nil || manifest == nil || len(manifest.Images) == 0 {
		if err != nil {
			return nil, fmt.Errorf("failed to fetch release manifest for channel '%s' from %s: %v", channel, cdnURL, err)
		}
		return nil, fmt.Errorf("empty or invalid release manifest for channel '%s' from %s", channel, cdnURL)
	}

	return ManagedImagesFromManifest(manifest), nil
}

// CategorizeManagedImages splits managed images into core application stack images vs course lab environment images.
func CategorizeManagedImages(all []ManagedImage) (stack []ManagedImage, lab []ManagedImage) {
	for _, img := range all {
		if len(img.Tags) > 0 {
			lab = append(lab, img)
		} else {
			stack = append(stack, img)
		}
	}
	return stack, lab
}

// BuildInstallStateFromManifest builds a config.InstallState snapshot from a release manifest and local Docker state.
func BuildInstallStateFromManifest(channel string, manifest *ReleaseManifest, wslDistro string, localContentVer string) config.InstallState {
	state := config.InstallState{
		Channel:      channel,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		Images:       make(map[string]string),
		ImageDigests: make(map[string]string),
	}
	if manifest != nil {
		state.ReleaseVersion = manifest.Version
		state.ContentVersion = manifest.Content.Version
	}
	for _, img := range ManagedImagesFromManifest(manifest) {
		state.Images[img.Key] = img.Remote
		digest := img.Digest
		if digest == "" {
			if digests, exists := dockerx.LocalImageDigests(wslDistro, img.Remote); exists && len(digests) > 0 {
				digest = digests[0]
			}
		}
		state.ImageDigests[img.Key] = digest
	}
	if state.ContentVersion == "" {
		state.ContentVersion = localContentVer
	}
	return state
}
