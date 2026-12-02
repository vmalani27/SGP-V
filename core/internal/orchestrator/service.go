package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"labops/internal/dockerx"
	"labops/internal/manifest"
)

type Service struct {
	cfg             Config
	cliRunner       func(...string) (string, string, error)
	proxyClient     *http.Client
	sessionsMu      sync.RWMutex
	sessions        map[string]LabSession
	demoAttachMu    sync.Mutex
	demoAttachments map[string]int
	keyLocksMu      sync.Mutex
	keyLocks        map[string]*sync.Mutex
	provisionLock   sync.Mutex
	imageMu         sync.Mutex
	lastStatus      map[string]any
	lastManifest    *manifest.ReleaseManifest
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup
}

func NewService(cfg Config) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	service := &Service{
		cfg:             cfg,
		cliRunner:       func(args ...string) (string, string, error) { return dockerx.RunCmd(cfg.WSLDistro, args...) },
		sessions:        map[string]LabSession{},
		demoAttachments: map[string]int{},
		keyLocks:        map[string]*sync.Mutex{},
		ctx:             ctx,
		cancel:          cancel,
	}
	service.recoverSessions()
	service.startSweepers()
	return service
}

func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
}

func (s *Service) keyLock(key string) *sync.Mutex {
	s.keyLocksMu.Lock()
	defer s.keyLocksMu.Unlock()
	lock, ok := s.keyLocks[key]
	if !ok {
		lock = &sync.Mutex{}
		s.keyLocks[key] = lock
	}
	return lock
}

func (s *Service) getSession(id string) (LabSession, bool) {
	s.sessionsMu.RLock()
	defer s.sessionsMu.RUnlock()
	session, ok := s.sessions[id]
	return session, ok
}

func (s *Service) putSession(session LabSession) {
	s.sessionsMu.Lock()
	defer s.sessionsMu.Unlock()
	s.sessions[session.SessionID] = session
}

func (s *Service) deleteSession(id string) {
	s.sessionsMu.Lock()
	defer s.sessionsMu.Unlock()
	delete(s.sessions, id)
}

func (s *Service) acquireDemoAttachment(containerName string) {
	s.demoAttachMu.Lock()
	defer s.demoAttachMu.Unlock()
	if s.demoAttachments == nil {
		s.demoAttachments = map[string]int{}
	}
	s.demoAttachments[containerName]++
}

func (s *Service) releaseDemoAttachment(containerName string) int {
	s.demoAttachMu.Lock()
	defer s.demoAttachMu.Unlock()
	if s.demoAttachments == nil {
		return 0
	}
	if s.demoAttachments[containerName] <= 1 {
		delete(s.demoAttachments, containerName)
		return 0
	}
	s.demoAttachments[containerName]--
	return s.demoAttachments[containerName]
}

func (s *Service) evictOldestContainers(containers []containerInfo, keepMax int) {
	if keepMax < 0 {
		keepMax = 0
	}
	if len(containers) <= keepMax {
		return
	}
	sorted := append([]containerInfo(nil), containers...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Created < sorted[j].Created })
	for _, info := range sorted[:len(sorted)-keepMax] {
		_ = s.removeContainer(info.Name)
		if strings.HasPrefix(info.Name, s.cfg.LabPrefix+"-") {
			s.deleteSession(strings.TrimPrefix(info.Name, s.cfg.LabPrefix+"-"))
		}
	}
}

func (s *Service) allSessions() []LabSession {
	s.sessionsMu.RLock()
	defer s.sessionsMu.RUnlock()
	result := make([]LabSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		result = append(result, session)
	}
	return result
}

func (s *Service) refreshSession(session LabSession) LabSession {
	remaining := int(time.Until(session.ExpiresAt).Seconds())
	if remaining < 0 {
		remaining = 0
	}
	session.RemainingSeconds = remaining
	return session
}

func (s *Service) recoverSessions() {
	infos, _ := s.listContainers(s.cfg.LabPrefix)
	for _, info := range infos {
		sessionID := strings.TrimPrefix(info.Name, s.cfg.LabPrefix+"-")
		if sessionID == "" || sessionID == info.Name {
			continue
		}
		if _, ok := s.getSession(sessionID); ok {
			continue
		}
		status := StatusRunning
		if info.Status == "exited" || info.Status == "dead" {
			status = StatusStopped
		}
		s.putSession(s.buildSession(
			sessionID,
			labTypeFromImage(info.Image),
			info.Labels[labelLabID],
			info.ID,
			info.Name,
			status,
			parseCreatedAt(info.Created),
			info.Labels[labelUserID],
		))
	}
}

func labTypeFromImage(image string) string {
	for _, kind := range []string{"linux", "git", "docker"} {
		if strings.Contains(image, kind) {
			return kind
		}
	}
	return "unknown"
}

func sessionFromContainer(cfg Config, info containerInfo) LabSession {
	sessionID := strings.TrimPrefix(info.Name, cfg.LabPrefix+"-")
	status := StatusStopped
	if info.Status == "running" {
		status = StatusRunning
	}
	created := parseCreatedAt(info.Created)
	expires := created.Add(cfg.LabTimeout)
	remaining := int(time.Until(expires).Seconds())
	if remaining < 0 {
		remaining = 0
	}
	return LabSession{
		SessionID:        sessionID,
		LabType:          "custom",
		LabID:            info.Labels[labelLabID],
		ContainerID:      normalizePtr(info.ID),
		ContainerName:    info.Name,
		Status:           status,
		CreatedAt:        created.UTC(),
		UserID:           normalizeUser(info.Labels[labelUserID]),
		ExpiresAt:        expires.UTC(),
		RemainingSeconds: remaining,
	}
}

func (s *Service) startSweepers() {
	s.wg.Add(3)
	go s.labTimeoutLoop()
	go s.demoTimeoutLoop()
	go s.imageCheckLoop()
}

func (s *Service) labTimeoutLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			for _, session := range s.allSessions() {
				if session.Status != StatusRunning {
					continue
				}
				if time.Since(session.CreatedAt) < s.cfg.LabTimeout {
					continue
				}
				_ = s.removeContainer(session.ContainerName)
				s.deleteSession(session.SessionID)
			}
		}
	}
}

func (s *Service) demoTimeoutLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(120 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			infos, _ := s.listContainers(s.cfg.DemoPrefix)
			for _, info := range infos {
				if time.Since(parseCreatedAt(info.Created)) >= s.cfg.DemoTimeout {
					_ = s.removeContainer(info.Name)
				}
			}
		}
	}
}

func (s *Service) imageCheckLoop() {
	defer s.wg.Done()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-timer.C:
			s.checkImageUpdates(false)
			interval := s.cfg.ImageCheckInterval
			if interval < 60*time.Second {
				interval = 60 * time.Second
			}
			timer.Reset(interval)
		}
	}
}

var appImageKeys = map[string]bool{
	"frontend":     true,
	"orchestrator": true,
	"proxy":        true,
	"git-server":   true,
}

func (s *Service) managedImages(current *manifest.ReleaseManifest) []manifest.ManagedImage {
	if current != nil && len(current.Images) > 0 {
		return manifest.ManagedImagesFromManifest(current)
	}
	return manifest.DefaultImages(s.cfg.Registry, s.cfg.Channel)
}

func (s *Service) imageSize(image string) int64 {
	result := s.run("image", "inspect", "--format", "{{.Size}}", image)
	if result.err != nil {
		return 0
	}
	var size int64
	for _, value := range strings.Fields(result.stdout) {
		if parsed, ok := parseSize(value); ok {
			size = parsed
			break
		}
	}
	return size
}

func parseSize(value string) (int64, bool) {
	var size int64
	if _, err := fmt.Sscan(value, &size); err != nil {
		return 0, false
	}
	return size, true
}

func (s *Service) localImageInventory() ([]map[string]any, int) {
	result := s.run("image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	var inventory []map[string]any
	for _, line := range strings.Split(result.stdout, "\n") {
		tag := strings.TrimSpace(line)
		if tag == "" || !strings.Contains(tag, "labops") {
			continue
		}
		inspect := s.run("image", "inspect", "--format", "{{json .}}", tag)
		if inspect.err != nil {
			continue
		}
		var raw imageInspect
		if err := json.Unmarshal([]byte(inspect.stdout), &raw); err != nil {
			continue
		}
		tags := raw.RepoTags
		if len(tags) == 0 {
			tags = []string{tag}
		}
		inventory = append(inventory, map[string]any{
			"id":           shortID(raw.ID),
			"tags":         tags,
			"repo_digests": dockerx.ExtractDigestsFromRepoDigests(raw.RepoDigests),
			"size_bytes":   raw.Size,
			"created":      raw.Created,
		})
	}
	dangling := s.run("image", "ls", "-f", "dangling=true", "-q")
	count := 0
	for _, line := range strings.Split(dangling.stdout, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return inventory, count
}

func (s *Service) checkImageUpdates(force bool) map[string]any {
	s.imageMu.Lock()
	defer s.imageMu.Unlock()

	var fetchErr string
	if force || s.lastManifest == nil {
		current, err := manifest.FetchReleaseManifest(s.cfg.CDNURL, s.cfg.Channel)
		if err == nil && current != nil {
			s.lastManifest = current
		} else if err != nil {
			fetchErr = err.Error()
		}
	}
	current := s.lastManifest
	images := s.managedImages(current)
	sort.Slice(images, func(i, j int) bool { return images[i].Key < images[j].Key })

	report := make([]map[string]any, 0, len(images))
	outdatedCount := 0
	missingCount := 0
	appUpdateRequired := false
	labUpdateAvailable := false

	for _, image := range images {
		remote := strings.TrimSpace(image.Remote)
		alias := ""
		if len(image.Tags) > 0 {
			alias = strings.TrimSpace(image.Tags[0])
		}
		upstreamDigest := dockerx.NormalizeDigest(image.Digest)
		category := "lab"
		if appImageKeys[image.Key] {
			category = "app"
		}
		localDigests, exists := dockerx.LocalImageDigests(s.cfg.WSLDistro, remote)
		if !exists && alias != "" {
			localDigests, exists = dockerx.LocalImageDigests(s.cfg.WSLDistro, alias)
		}
		status := "up_to_date"
		updateAvailable := false
		switch {
		case !exists:
			status = "missing"
			updateAvailable = true
			missingCount++
		case upstreamDigest == "":
			status = "up_to_date"
		case len(localDigests) == 0:
			status = "local_build"
		case dockerx.ContainsDigest(localDigests, upstreamDigest):
			status = "up_to_date"
		default:
			status = "outdated"
			updateAvailable = true
			outdatedCount++
		}
		if updateAvailable {
			if category == "app" {
				appUpdateRequired = true
			} else {
				labUpdateAvailable = true
			}
		}
		size := s.imageSize(remote)
		if size == 0 && alias != "" {
			size = s.imageSize(alias)
		}
		report = append(report, map[string]any{
			"key":              image.Key,
			"name":             manifest.ImageDisplayName(image.Key),
			"category":         category,
			"remote":           remote,
			"alias":            nullableString(alias),
			"status":           status,
			"update_available": updateAvailable,
			"upstream_digest":  nullableString(upstreamDigest),
			"local_digests":    localDigests,
			"size_bytes":       size,
		})
	}

	inventory, dangling := s.localImageInventory()
	releaseVersion := ""
	publishedAt := ""
	if current != nil {
		releaseVersion = current.Version
		publishedAt = current.PublishedAt
	}
	status := map[string]any{
		"has_update":             outdatedCount+missingCount > 0,
		"requires_app_restart":   appUpdateRequired,
		"has_lab_updates":        labUpdateAvailable,
		"channel":                s.cfg.Channel,
		"release_version":        nullableString(releaseVersion),
		"published_at":           nullableString(publishedAt),
		"checked_at":             time.Now().UTC().Format(time.RFC3339Nano),
		"check_interval_seconds": int(s.cfg.ImageCheckInterval.Seconds()),
		"outdated_count":         outdatedCount,
		"missing_count":          missingCount,
		"dangling_count":         dangling,
		"update_command":         "labops stop && labops update && labops start",
		"error":                  nullableString(fetchErr),
		"images":                 report,
		"local_images":           inventory,
	}
	s.lastStatus = status
	return status
}

func (s *Service) cachedImageStatus() map[string]any {
	s.imageMu.Lock()
	if s.lastStatus != nil {
		status := s.lastStatus
		s.imageMu.Unlock()
		return status
	}
	s.imageMu.Unlock()
	return s.checkImageUpdates(false)
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (s *Service) pullUpdatedLabImages() map[string]any {
	current := s.checkImageUpdates(true)
	var pulled []string
	var failed []map[string]string
	rawImages, _ := current["images"].([]map[string]any)
	for _, image := range rawImages {
		if image["category"] != "lab" || image["update_available"] != true {
			continue
		}
		remote, _ := image["remote"].(string)
		if remote == "" {
			continue
		}
		digest, _ := image["upstream_digest"].(string)
		if ok := dockerx.PullImageWithDigest(s.cfg.WSLDistro, remote, digest, true, nil, io.Discard, io.Discard); !ok {
			failed = append(failed, map[string]string{"key": fmtValue(image["key"]), "error": "pull failed"})
			continue
		}
		if alias, _ := image["alias"].(string); alias != "" {
			_, _ = dockerx.SyncImageTags(s.cfg.WSLDistro, remote, []string{alias}, true, nil)
		}
		pulled = append(pulled, fmtValue(image["key"]))
	}
	refreshed := s.checkImageUpdates(false)
	return map[string]any{"pulled": pulled, "failed": failed, "status": refreshed}
}

func fmtValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}
