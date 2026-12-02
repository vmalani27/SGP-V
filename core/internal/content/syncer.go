package content

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"labops/internal/manifest"
)

// VersionInfo represents the metadata published in latest.json or release manifests.
type VersionInfo struct {
	Version        string          `json:"version"`
	ArtifactSHA256 string          `json:"artifact_sha256"`
	PublishedAt    string          `json:"published_at,omitempty"`
	FromVersion    *string         `json:"from_version,omitempty"`
	Changes        json.RawMessage `json:"changes,omitempty"`
	DownloadURL    string          `json:"download_url,omitempty"`
	CatalogURL     string          `json:"catalog_url,omitempty"`
}

// Syncer manages CDN/local curriculum content synchronization with ETag caching.
type Syncer struct {
	Client     *http.Client
	LogFn      func(format string, args ...any)
	cdnURL     string
	channel    string
	contentDir string
	interval   time.Duration
	lastETag   string
}

func (s *Syncer) printf(format string, args ...any) {
	if s.LogFn != nil {
		s.LogFn(format, args...)
		return
	}
	fmt.Printf(format+"\n", args...)
}

// NewSyncer constructs a Syncer configured for the given CDN, channel, and directory.
func NewSyncer(cdnURL, channel, contentDir string, interval time.Duration) *Syncer {
	if contentDir == "" {
		contentDir = DefaultDir()
	}
	if channel == "" {
		channel = "dev"
	}
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	return &Syncer{
		Client:     &http.Client{Timeout: 60 * time.Second},
		cdnURL:     strings.TrimRight(cdnURL, "/"),
		channel:    channel,
		contentDir: contentDir,
		interval:   interval,
	}
}

// SetHTTPClient overrides the HTTP client used by the Syncer.
func (s *Syncer) SetHTTPClient(c *http.Client) {
	if c != nil {
		s.Client = c
	}
}

func (s *Syncer) httpClient() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return &http.Client{Timeout: 60 * time.Second}
}

// DefaultDir returns the host directory where course content is cached.
func DefaultDir() string {
	if custom := os.Getenv("LABOPS_CONTENT_DIR"); custom != "" {
		return custom
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".labops", "content")
	}
	return filepath.Join(home, ".labops", "content")
}

// ReadLocalVersionFrom returns the installed content version in contentDir.
func ReadLocalVersionFrom(contentDir string) string {
	verBytes, err := os.ReadFile(filepath.Join(contentDir, "version"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(verBytes))
}

// findLocalOutVersion checks if out/latest.json exists in local repo.
func findLocalOutVersion() (*VersionInfo, string, error) {
	candidates := []string{
		"out",
		filepath.Join("..", "out"),
	}
	exe, err := os.Executable()
	if err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "out"), filepath.Join(filepath.Dir(exe), "..", "out"))
	}

	for _, c := range candidates {
		latestPath := filepath.Join(c, "latest.json")
		if data, err := os.ReadFile(latestPath); err == nil {
			var info VersionInfo
			if err := json.Unmarshal(data, &info); err == nil && info.Version != "" {
				return &info, c, nil
			}
		}
	}
	return nil, "", fmt.Errorf("no local out/ directory found")
}

func extractTar(tarReader io.Reader, destDir string) error {
	tr := tar.NewReader(tarReader)
	cleanDest := filepath.Clean(destDir)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		targetPath := filepath.Join(destDir, header.Name)
		cleanTarget := filepath.Clean(targetPath)
		if !strings.HasPrefix(cleanTarget, cleanDest+string(filepath.Separator)) && cleanTarget != cleanDest {
			return fmt.Errorf("illegal file path in archive: %s", header.Name)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			outFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, os.FileMode(header.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(outFile, tr); err != nil {
				outFile.Close()
				return err
			}
			outFile.Close()
		}
	}
	return nil
}

// atomicSwap safely replaces targetDir with tmpDir.
func atomicSwap(tmpDir, targetDir string) error {
	parent := filepath.Dir(targetDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}

	backupDir := targetDir + "_old"
	_ = os.RemoveAll(backupDir)

	targetExists := false
	if _, err := os.Stat(targetDir); err == nil {
		targetExists = true
		if err := os.Rename(targetDir, backupDir); err != nil {
			// On Windows file locks, fallback to RemoveAll
			if err := os.RemoveAll(targetDir); err != nil {
				return fmt.Errorf("failed to replace active content directory: %v", err)
			}
			targetExists = false
		}
	}

	if err := os.Rename(tmpDir, targetDir); err != nil {
		if targetExists {
			_ = os.Rename(backupDir, targetDir)
		}
		return fmt.Errorf("failed to activate new content directory: %v", err)
	}

	if targetExists {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}

func resolveCDNResourceURL(cdnURL string, rawURL string, defaultPath string) string {
	base := strings.TrimRight(cdnURL, "/")
	if rawURL == "" {
		return base + defaultPath
	}
	if strings.HasPrefix(rawURL, "/") {
		return base + rawURL
	}
	return rawURL
}

func (s *Syncer) hasValidLocalContent() bool {
	if ReadLocalVersionFrom(s.contentDir) == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(s.contentDir, "data", "courses"))
	return err == nil && fi.IsDir()
}

func (s *Syncer) fetchManifestOrVersion() (info *VersionInfo, etag string, notModified bool, err error) {
	if s.cdnURL == "" {
		return nil, "", false, fmt.Errorf("no CDN URL configured")
	}

	reqClient := &http.Client{
		Timeout:   5 * time.Second,
		Transport: s.httpClient().Transport,
	}
	doGet := func(targetURL string, useETag bool) (*http.Response, error) {
		req, rErr := http.NewRequest(http.MethodGet, targetURL, nil)
		if rErr != nil {
			return nil, rErr
		}
		if useETag && s.lastETag != "" {
			req.Header.Set("If-None-Match", s.lastETag)
		}
		return reqClient.Do(req)
	}

	// 1. Prefer channel release manifest (<cdn>/releases/<channel>.json)
	manifestURL := fmt.Sprintf("%s/releases/%s.json", s.cdnURL, s.channel)
	resp, reqErr := doGet(manifestURL, true)
	if reqErr == nil {
		if resp.StatusCode == http.StatusNotModified {
			resp.Body.Close()
			if s.hasValidLocalContent() {
				return nil, s.lastETag, true, nil
			}
			s.lastETag = ""
			resp, reqErr = doGet(manifestURL, false)
		}
	}

	if reqErr == nil && resp != nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			bodyBytes, rErr := io.ReadAll(resp.Body)
			if rErr != nil {
				return nil, "", false, rErr
			}
			etag = resp.Header.Get("ETag")
			var relManifest manifest.ReleaseManifest
			if json.Unmarshal(bodyBytes, &relManifest) == nil && relManifest.Content.Version != "" {
				return &VersionInfo{
					Version:        relManifest.Content.Version,
					ArtifactSHA256: relManifest.Content.ArtifactSHA256,
					PublishedAt:    relManifest.PublishedAt,
					DownloadURL:    relManifest.Content.ArchiveURL,
					CatalogURL:     relManifest.Content.CatalogURL,
				}, etag, false, nil
			}
			var direct VersionInfo
			if json.Unmarshal(bodyBytes, &direct) == nil && direct.Version != "" {
				return &direct, etag, false, nil
			}
		} else if resp.StatusCode != http.StatusNotFound {
			reqErr = fmt.Errorf("unexpected status %d from %s", resp.StatusCode, manifestURL)
		}
	}

	// 2. Fallback to <cdn>/latest.json
	latestURL := s.cdnURL + "/latest.json"
	fResp, fErr := doGet(latestURL, true)
	if fErr != nil {
		if reqErr != nil {
			return nil, "", false, reqErr
		}
		return nil, "", false, fErr
	}
	if fResp.StatusCode == http.StatusNotModified {
		fResp.Body.Close()
		if s.hasValidLocalContent() {
			return nil, s.lastETag, true, nil
		}
		s.lastETag = ""
		fResp, fErr = doGet(latestURL, false)
		if fErr != nil {
			return nil, "", false, fErr
		}
	}
	defer fResp.Body.Close()

	if fResp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("unexpected status %d from %s", fResp.StatusCode, latestURL)
	}
	bodyBytes, rErr := io.ReadAll(fResp.Body)
	if rErr != nil {
		return nil, "", false, rErr
	}
	var latestInfo VersionInfo
	if err := json.Unmarshal(bodyBytes, &latestInfo); err != nil {
		return nil, "", false, fmt.Errorf("invalid latest.json: %v", err)
	}
	if latestInfo.Version == "" {
		return nil, "", false, fmt.Errorf("empty version in latest.json")
	}
	return &latestInfo, fResp.Header.Get("ETag"), false, nil
}

// SyncOnce checks for a newer curriculum release and atomically swaps contentDir/data if updated.
func (s *Syncer) SyncOnce(verbose bool) error {
	targetDir := s.contentDir
	currentVer := ReadLocalVersionFrom(targetDir)

	var info *VersionInfo
	var localOutDir string
	var isLocal bool
	var etag string

	if s.cdnURL != "" {
		remoteInfo, remoteETag, notModified, err := s.fetchManifestOrVersion()
		if notModified {
			if verbose {
				s.printf("Course content is up to date (version %s)", currentVer)
			}
			return nil
		}
		if err == nil && remoteInfo != nil {
			info = remoteInfo
			etag = remoteETag
		}
	}

	if info == nil {
		localInfo, outDir, lErr := findLocalOutVersion()
		if lErr == nil && localInfo != nil {
			info = localInfo
			localOutDir = outDir
			isLocal = true
		}
	}

	if info == nil {
		if currentVer != "" {
			if verbose {
				s.printf("Course content: Using offline cache (version %s)", currentVer)
			}
			return nil
		}
		return fmt.Errorf("could not resolve course content from CDN or local files")
	}

	if info.Version == "" || info.Version == "dev" || info.Version == "stable" {
		if verbose {
			s.printf("Course content: No published content version in manifest (%s)", info.Version)
		}
		return nil
	}

	// Check if already current
	if currentVer == info.Version && s.hasValidLocalContent() {
		if etag != "" {
			s.lastETag = etag
		}
		if verbose {
			s.printf("Course content is up to date (version %s)", currentVer)
		}
		return nil
	}

	if verbose {
		s.printf("Updating course content to version %s...", info.Version)
	}

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return fmt.Errorf("failed to create content dir: %v", err)
	}

	tmpDataDir := filepath.Join(targetDir, fmt.Sprintf("data_tmp_%s_%d", info.Version, time.Now().UnixNano()))
	_ = os.RemoveAll(tmpDataDir)
	if err := os.MkdirAll(tmpDataDir, 0o755); err != nil {
		return fmt.Errorf("failed to create temp content dir: %v", err)
	}
	defer func() {
		_ = os.RemoveAll(tmpDataDir)
	}()

	// Read tarball (from remote CDN or local out/)
	var gzBytes []byte
	if isLocal {
		tarPath := filepath.Join(localOutDir, "published", info.Version, "content.tar.gz")
		var rErr error
		gzBytes, rErr = os.ReadFile(tarPath)
		if rErr != nil {
			return fmt.Errorf("failed to read local content tarball: %v", rErr)
		}
	} else {
		downloadURL := resolveCDNResourceURL(s.cdnURL, info.DownloadURL, fmt.Sprintf("/published/%s/content.tar.gz", info.Version))
		resp, err := s.httpClient().Get(downloadURL)
		if err != nil {
			return fmt.Errorf("failed to download content from %s: %v", downloadURL, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("failed to download content (%s returned %d)", downloadURL, resp.StatusCode)
		}
		var rErr error
		gzBytes, rErr = io.ReadAll(resp.Body)
		if rErr != nil {
			return fmt.Errorf("failed to read downloaded content stream: %v", rErr)
		}
	}

	// Decompress gzip
	gzReader, err := gzip.NewReader(bytes.NewReader(gzBytes))
	if err != nil {
		return fmt.Errorf("corrupt content gzip archive: %v", err)
	}
	uncompressedBytes, err := io.ReadAll(gzReader)
	gzReader.Close()
	if err != nil {
		return fmt.Errorf("failed to decompress content tarball: %v", err)
	}

	// Verify checksum (uncompressed tar SHA-256 matches manifest)
	if info.ArtifactSHA256 != "" {
		hasher := sha256.New()
		hasher.Write(uncompressedBytes)
		computedHash := hex.EncodeToString(hasher.Sum(nil))
		if !strings.HasPrefix(computedHash, info.ArtifactSHA256) && !strings.HasPrefix(info.ArtifactSHA256, computedHash[:16]) {
			return fmt.Errorf("checksum mismatch: expected %s, got %s", info.ArtifactSHA256, computedHash[:16])
		}
	}

	// Extract tar entries into tmpDataDir
	if err := extractTar(bytes.NewReader(uncompressedBytes), tmpDataDir); err != nil {
		return fmt.Errorf("failed to extract content tar: %v", err)
	}

	// Fetch or copy catalog.json
	var catalogBytes []byte
	if isLocal {
		catalogBytes, _ = os.ReadFile(filepath.Join(localOutDir, "published", info.Version, "catalog.json"))
		if len(catalogBytes) == 0 {
			catalogBytes, _ = os.ReadFile(filepath.Join(localOutDir, "catalog.json"))
		}
	} else {
		catURL := resolveCDNResourceURL(s.cdnURL, info.CatalogURL, "/catalog.json")
		catClient := http.Client{
			Timeout:   8 * time.Second,
			Transport: s.httpClient().Transport,
		}
		if cResp, err := catClient.Get(catURL); err == nil {
			if cResp.StatusCode == http.StatusOK {
				catalogBytes, _ = io.ReadAll(cResp.Body)
			}
			cResp.Body.Close()
		}
	}

	if len(catalogBytes) > 0 {
		_ = os.WriteFile(filepath.Join(tmpDataDir, "catalog.json"), catalogBytes, 0o644)
	}

	// Verify structural integrity of extracted directory before swap
	if _, err := os.Stat(filepath.Join(tmpDataDir, "courses")); err != nil {
		return fmt.Errorf("content verification failed: missing courses/ directory in archive")
	}

	// Atomic Directory Swap on contentDir/data (preserves contentDir bind-mount inode for running containers)
	activeDataDir := filepath.Join(targetDir, "data")
	if err := atomicSwap(tmpDataDir, activeDataDir); err != nil {
		return fmt.Errorf("atomic directory swap failed: %v", err)
	}

	if len(catalogBytes) > 0 {
		_ = os.WriteFile(filepath.Join(targetDir, "catalog.json"), catalogBytes, 0o644)
	}

	// Write version marker and changes.json after active data swap
	_ = os.WriteFile(filepath.Join(targetDir, "version"), []byte(info.Version+"\n"), 0o644)

	changesData := map[string]interface{}{
		"version":      info.Version,
		"from_version": info.FromVersion,
		"changes":      info.Changes,
		"updatedAt":    info.PublishedAt,
	}
	if info.PublishedAt == "" {
		changesData["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
	}
	changesBytes, _ := json.MarshalIndent(changesData, "", "  ")
	_ = os.WriteFile(filepath.Join(targetDir, "changes.json"), append(changesBytes, '\n'), 0o644)

	if etag != "" {
		s.lastETag = etag
	}

	if verbose {
		s.printf("Course content installed successfully (version %s)", info.Version)
	}
	return nil
}

// RunLoop runs periodic background content synchronization until stopCh is closed.
func (s *Syncer) RunLoop(stopCh <-chan struct{}, logFn func(format string, args ...any)) {
	if logFn == nil {
		logFn = func(string, ...any) {}
	}
	if s.LogFn == nil {
		s.LogFn = logFn
	}
	logFn("[content-sync] Starting background sync (channel=%s, cdn=%s, dir=%s, interval=%v)", s.channel, s.cdnURL, s.contentDir, s.interval)

	if strings.ToLower(os.Getenv("SYNC_ON_START")) != "false" {
		if err := s.SyncOnce(true); err != nil {
			logFn("[content-sync] Initial sync warning: %v", err)
		}
	}

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			logFn("[content-sync] Stopping background sync...")
			return
		case <-ticker.C:
			if err := s.SyncOnce(true); err != nil {
				logFn("[content-sync] Sync check error: %v", err)
			}
		}
	}
}

// Sync downloads, verifies, and atomically installs course content on the host.
func Sync(cdnURL, channel, contentDir string, verbose bool) error {
	syncer := NewSyncer(cdnURL, channel, contentDir, 15*time.Minute)
	return syncer.SyncOnce(verbose)
}
