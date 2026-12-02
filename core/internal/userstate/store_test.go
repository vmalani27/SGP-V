package userstate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestReadInitializesDefaultState(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	doc, err := store.Read()
	if err != nil {
		t.Fatalf("Read() failed: %v", err)
	}

	if doc.Version != 1 {
		t.Errorf("Version = %d, want 1", doc.Version)
	}
	if doc.Profile.UserID != "local-developer" {
		t.Errorf("Profile.UserID = %q, want %q", doc.Profile.UserID, "local-developer")
	}
	if doc.Profile.DisplayName != "Local Developer" {
		t.Errorf("Profile.DisplayName = %q, want %q", doc.Profile.DisplayName, "Local Developer")
	}
	if doc.Profile.CreatedAt == "" || doc.Profile.UpdatedAt == "" {
		t.Errorf("expected non-empty CreatedAt and UpdatedAt, got %+v", doc.Profile)
	}
	if doc.EnrolledCourses == nil || len(doc.EnrolledCourses) != 0 {
		t.Errorf("EnrolledCourses = %#v, want non-nil empty slice", doc.EnrolledCourses)
	}
	if doc.CourseProgress == nil || len(doc.CourseProgress) != 0 {
		t.Errorf("CourseProgress = %#v, want non-nil empty map", doc.CourseProgress)
	}
	if doc.LabProgress == nil || len(doc.LabProgress) != 0 {
		t.Errorf("LabProgress = %#v, want non-nil empty map", doc.LabProgress)
	}

	statePath := filepath.Join(dir, "user_state.json")
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("expected %s to exist: %v", statePath, err)
	}
}

func TestReadReinitializesCorruptedOrWrongVersion(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "user_state.json")

	// Corrupted JSON
	if err := os.WriteFile(statePath, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := NewStore(dir)
	doc, err := store.Read()
	if err != nil {
		t.Fatalf("Read() on corrupted JSON failed: %v", err)
	}
	if doc.Version != 1 || doc.Profile.UserID != "local-developer" {
		t.Fatalf("unexpected doc after corrupted JSON recovery: %+v", doc)
	}

	// Unsupported version
	if err := os.WriteFile(statePath, []byte(`{"version":99}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err = store.Read()
	if err != nil {
		t.Fatalf("Read() on unsupported version failed: %v", err)
	}
	if doc.Version != 1 || doc.Profile.DisplayName != "Local Developer" {
		t.Fatalf("unexpected doc after unsupported version recovery: %+v", doc)
	}
}

func TestWriteNormalizesNilSlicesAndMapsInJSON(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	doc := &Document{
		Version: 1,
		Profile: ProfileData{
			UserID:      "local-developer",
			DisplayName: "Local Developer",
			CreatedAt:   "2026-01-01T00:00:00Z",
			UpdatedAt:   "2026-01-01T00:00:00Z",
		},
		EnrolledCourses: nil,
		CourseProgress:  nil,
		LabProgress:     nil,
	}

	if err := store.Write(doc); err != nil {
		t.Fatalf("Write() failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "user_state.json"))
	if err != nil {
		t.Fatalf("ReadFile() failed: %v", err)
	}

	rawStr := string(raw)
	if strings.Contains(rawStr, ": null") {
		t.Fatalf("JSON contains null field(s):\n%s", rawStr)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("Unmarshal() failed: %v", err)
	}

	if arr, ok := parsed["enrolledCourses"].([]interface{}); !ok || len(arr) != 0 {
		t.Errorf("enrolledCourses = %#v, want empty JSON array []", parsed["enrolledCourses"])
	}
	if m, ok := parsed["courseProgress"].(map[string]interface{}); !ok || len(m) != 0 {
		t.Errorf("courseProgress = %#v, want empty JSON object {}", parsed["courseProgress"])
	}
	if m, ok := parsed["labProgress"].(map[string]interface{}); !ok || len(m) != 0 {
		t.Errorf("labProgress = %#v, want empty JSON object {}", parsed["labProgress"])
	}
}

func TestUserDataDirEnvFallback(t *testing.T) {
	envDir := t.TempDir()
	t.Setenv("USER_DATA_DIR", envDir)

	store := NewStore("")
	if _, err := store.Read(); err != nil {
		t.Fatalf("Read() with USER_DATA_DIR failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(envDir, "user_state.json")); err != nil {
		t.Fatalf("expected user_state.json inside USER_DATA_DIR %q: %v", envDir, err)
	}
}

func TestEnrollCourseIdempotent(t *testing.T) {
	store := NewStore(t.TempDir())

	doc, err := store.EnrollCourse("docker-fundamentals")
	if err != nil {
		t.Fatalf("first EnrollCourse() failed: %v", err)
	}
	if len(doc.EnrolledCourses) != 1 || doc.EnrolledCourses[0] != "docker-fundamentals" {
		t.Fatalf("EnrolledCourses = %v, want [docker-fundamentals]", doc.EnrolledCourses)
	}

	doc, err = store.EnrollCourse("docker-fundamentals")
	if err != nil {
		t.Fatalf("second EnrollCourse() failed: %v", err)
	}
	if len(doc.EnrolledCourses) != 1 {
		t.Fatalf("expected idempotent enrollment, got %v", doc.EnrolledCourses)
	}

	doc, err = store.EnrollCourse("git-fundamentals")
	if err != nil {
		t.Fatalf("third EnrollCourse() failed: %v", err)
	}
	if len(doc.EnrolledCourses) != 2 {
		t.Fatalf("expected 2 enrolled courses, got %v", doc.EnrolledCourses)
	}
}

func TestSetChapterProgress(t *testing.T) {
	store := NewStore(t.TempDir())

	// Empty status defaults to "completed" and auto-enrolls course.
	doc, err := store.SetChapterProgress("linux-fundamentals", "mod-1", "ch-1", "")
	if err != nil {
		t.Fatalf("SetChapterProgress() failed: %v", err)
	}
	if got := doc.CourseProgress["linux-fundamentals"]["mod-1"]["ch-1"]; got != "completed" {
		t.Errorf("chapter status = %q, want %q", got, "completed")
	}
	if len(doc.EnrolledCourses) != 1 || doc.EnrolledCourses[0] != "linux-fundamentals" {
		t.Errorf("EnrolledCourses = %v, want [linux-fundamentals]", doc.EnrolledCourses)
	}

	// Explicit status and second chapter in same module.
	doc, err = store.SetChapterProgress("linux-fundamentals", "mod-1", "ch-2", "in_progress")
	if err != nil {
		t.Fatalf("SetChapterProgress() failed: %v", err)
	}
	if got := doc.CourseProgress["linux-fundamentals"]["mod-1"]["ch-2"]; got != "in_progress" {
		t.Errorf("chapter status = %q, want %q", got, "in_progress")
	}
	if got := doc.CourseProgress["linux-fundamentals"]["mod-1"]["ch-1"]; got != "completed" {
		t.Errorf("previous chapter status lost: got %q, want %q", got, "completed")
	}
	if len(doc.EnrolledCourses) != 1 {
		t.Errorf("expected no duplicate enrollment, got %v", doc.EnrolledCourses)
	}
}

func TestSetLabProgress(t *testing.T) {
	store := NewStore(t.TempDir())

	doc, err := store.SetLabProgress("docker-fundamentals", "mod-2", "lab-1", "")
	if err != nil {
		t.Fatalf("SetLabProgress() failed: %v", err)
	}
	if got := doc.LabProgress["docker-fundamentals"]["mod-2"]["lab-1"]; got != "completed" {
		t.Errorf("lab status = %q, want %q", got, "completed")
	}
	if len(doc.EnrolledCourses) != 1 || doc.EnrolledCourses[0] != "docker-fundamentals" {
		t.Errorf("EnrolledCourses = %v, want [docker-fundamentals]", doc.EnrolledCourses)
	}

	// Verify persisted on disk by reading with a fresh Store instance.
	reloaded, err := NewStore(filepath.Dir(store.filePath)).Read()
	if err != nil {
		t.Fatalf("reloaded Read() failed: %v", err)
	}
	if got := reloaded.LabProgress["docker-fundamentals"]["mod-2"]["lab-1"]; got != "completed" {
		t.Errorf("persisted lab status = %q, want %q", got, "completed")
	}
}

func TestUpdateProfile(t *testing.T) {
	store := NewStore(t.TempDir())

	initial, err := store.Read()
	if err != nil {
		t.Fatalf("Read() failed: %v", err)
	}

	updated, err := store.UpdateProfile("Ada Lovelace")
	if err != nil {
		t.Fatalf("UpdateProfile() failed: %v", err)
	}
	if updated.Profile.DisplayName != "Ada Lovelace" {
		t.Errorf("DisplayName = %q, want %q", updated.Profile.DisplayName, "Ada Lovelace")
	}
	if updated.Profile.UserID != initial.Profile.UserID {
		t.Errorf("UserID changed from %q to %q", initial.Profile.UserID, updated.Profile.UserID)
	}
	if updated.Profile.CreatedAt != initial.Profile.CreatedAt {
		t.Errorf("CreatedAt changed from %q to %q", initial.Profile.CreatedAt, updated.Profile.CreatedAt)
	}
}

func TestConcurrentWrites(t *testing.T) {
	store := NewStore(t.TempDir())

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers*3)

	for i := 0; i < workers; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			courseID := fmt.Sprintf("course-%d", i)
			if _, err := store.EnrollCourse(courseID); err != nil {
				errs <- err
				return
			}
			if _, err := store.SetChapterProgress(courseID, "mod-1", fmt.Sprintf("ch-%d", i), ""); err != nil {
				errs <- err
				return
			}
			if _, err := store.SetLabProgress(courseID, "mod-1", fmt.Sprintf("lab-%d", i), "completed"); err != nil {
				errs <- err
				return
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent operation failed: %v", err)
	}

	doc, err := store.Read()
	if err != nil {
		t.Fatalf("final Read() failed: %v", err)
	}
	if len(doc.EnrolledCourses) != workers {
		t.Fatalf("EnrolledCourses count = %d, want %d", len(doc.EnrolledCourses), workers)
	}
	for i := 0; i < workers; i++ {
		courseID := fmt.Sprintf("course-%d", i)
		if got := doc.CourseProgress[courseID]["mod-1"][fmt.Sprintf("ch-%d", i)]; got != "completed" {
			t.Errorf("missing chapter progress for %s: got %q", courseID, got)
		}
		if got := doc.LabProgress[courseID]["mod-1"][fmt.Sprintf("lab-%d", i)]; got != "completed" {
			t.Errorf("missing lab progress for %s: got %q", courseID, got)
		}
	}
}
