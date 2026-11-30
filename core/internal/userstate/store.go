package userstate

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"labops/internal/config"
)

const (
	// CurrentVersion is the supported user_state.json schema version.
	CurrentVersion = 1

	defaultUserID      = "local-developer"
	defaultDisplayName = "Local Developer"
	defaultStatus      = "completed"
	userStateFileName  = "user_state.json"
)

// ProfileData represents the local user's profile metadata.
type ProfileData struct {
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// Document represents the persisted user_state.json schema (version 1).
type Document struct {
	Version         int                                     `json:"version"`
	Profile         ProfileData                             `json:"profile"`
	EnrolledCourses []string                                `json:"enrolledCourses"`
	CourseProgress  map[string]map[string]map[string]string `json:"courseProgress"`
	LabProgress     map[string]map[string]map[string]string `json:"labProgress"`
}

// Store manages thread-safe atomic reads and writes for user_state.json.
type Store struct {
	mu       sync.Mutex
	filePath string
	initErr  error
}

// NewStore creates a Store backed by <dir>/user_state.json.
// Directory resolution order: userDataDir argument, USER_DATA_DIR env var, config.LabOpsDir().
func NewStore(userDataDir string) *Store {
	dir, err := resolveUserDataDir(userDataDir)
	if err != nil {
		return &Store{initErr: err}
	}
	return &Store{
		filePath: filepath.Join(dir, userStateFileName),
	}
}

func resolveUserDataDir(userDataDir string) (string, error) {
	if d := strings.TrimSpace(userDataDir); d != "" {
		return d, nil
	}
	if env := strings.TrimSpace(os.Getenv("USER_DATA_DIR")); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs, nil
		}
		return env, nil
	}
	return config.LabOpsDir()
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func defaultDocument() *Document {
	now := nowISO()
	return &Document{
		Version: CurrentVersion,
		Profile: ProfileData{
			UserID:      defaultUserID,
			DisplayName: defaultDisplayName,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		EnrolledCourses: []string{},
		CourseProgress:  map[string]map[string]map[string]string{},
		LabProgress:     map[string]map[string]map[string]string{},
	}
}

func normalizeProgressMap(m map[string]map[string]map[string]string) map[string]map[string]map[string]string {
	if m == nil {
		return map[string]map[string]map[string]string{}
	}
	for courseID, modules := range m {
		if modules == nil {
			m[courseID] = map[string]map[string]string{}
			continue
		}
		for moduleID, items := range modules {
			if items == nil {
				modules[moduleID] = map[string]string{}
			}
		}
	}
	return m
}

func normalizeDocument(doc *Document) {
	if doc.EnrolledCourses == nil {
		doc.EnrolledCourses = []string{}
	}
	doc.CourseProgress = normalizeProgressMap(doc.CourseProgress)
	doc.LabProgress = normalizeProgressMap(doc.LabProgress)
}

// Read returns the parsed user state if valid (version == 1); otherwise it
// initializes a default state, persists it atomically, and returns it.
func (s *Store) Read() (*Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.readLocked()
}

func (s *Store) readLocked() (*Document, error) {
	if s.initErr != nil {
		return nil, s.initErr
	}

	raw, err := os.ReadFile(s.filePath)
	if err == nil {
		var doc Document
		if jsonErr := json.Unmarshal(raw, &doc); jsonErr == nil && doc.Version == CurrentVersion {
			normalizeDocument(&doc)
			return &doc, nil
		}
	}

	fresh := defaultDocument()
	if writeErr := s.writeLocked(fresh); writeErr != nil {
		return nil, writeErr
	}
	return fresh, nil
}

// Write normalizes nil slices/maps to empty non-nil values and atomically persists doc.
func (s *Store) Write(doc *Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.writeLocked(doc)
}

func (s *Store) writeLocked(doc *Document) error {
	if s.initErr != nil {
		return s.initErr
	}
	if doc == nil {
		return errors.New("userstate: cannot write nil document")
	}

	normalizeDocument(doc)

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "user_state.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func ensureEnrolled(doc *Document, courseID string) bool {
	for _, existing := range doc.EnrolledCourses {
		if existing == courseID {
			return false
		}
	}
	doc.EnrolledCourses = append(doc.EnrolledCourses, courseID)
	return true
}

// EnrollCourse idempotently adds courseID to EnrolledCourses and persists the state.
func (s *Store) EnrollCourse(courseID string) (*Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.readLocked()
	if err != nil {
		return nil, err
	}
	if ensureEnrolled(doc, courseID) {
		doc.Profile.UpdatedAt = nowISO()
		if err := s.writeLocked(doc); err != nil {
			return nil, err
		}
	}
	return doc, nil
}

// SetChapterProgress records a chapter status (defaulting to "completed" if empty),
// auto-enrolls courseID if absent, and persists the updated state.
func (s *Store) SetChapterProgress(courseID, moduleID, chapterID, status string) (*Document, error) {
	return s.setProgress(courseID, moduleID, chapterID, status, func(d *Document) map[string]map[string]map[string]string {
		return d.CourseProgress
	})
}

// SetLabProgress records a lab status (defaulting to "completed" if empty),
// auto-enrolls courseID if absent, and persists the updated state.
func (s *Store) SetLabProgress(courseID, moduleID, labID, status string) (*Document, error) {
	return s.setProgress(courseID, moduleID, labID, status, func(d *Document) map[string]map[string]map[string]string {
		return d.LabProgress
	})
}

func (s *Store) setProgress(
	courseID, moduleID, itemID, status string,
	targetMap func(*Document) map[string]map[string]map[string]string,
) (*Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.readLocked()
	if err != nil {
		return nil, err
	}

	if status == "" {
		status = defaultStatus
	}

	progress := targetMap(doc)
	if progress[courseID] == nil {
		progress[courseID] = map[string]map[string]string{}
	}
	if progress[courseID][moduleID] == nil {
		progress[courseID][moduleID] = map[string]string{}
	}
	progress[courseID][moduleID][itemID] = status

	ensureEnrolled(doc, courseID)
	doc.Profile.UpdatedAt = nowISO()

	if err := s.writeLocked(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// UpdateProfile updates the user's displayName and persists the state.
func (s *Store) UpdateProfile(displayName string) (*Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.readLocked()
	if err != nil {
		return nil, err
	}
	doc.Profile.DisplayName = displayName
	doc.Profile.UpdatedAt = nowISO()
	if err := s.writeLocked(doc); err != nil {
		return nil, err
	}
	return doc, nil
}
