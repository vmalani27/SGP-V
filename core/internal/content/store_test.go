package content

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func setupSampleStore(t *testing.T, useDataSubdir bool) (string, string) {
	t.Helper()
	root := t.TempDir()
	dataRoot := root
	if useDataSubdir {
		dataRoot = filepath.Join(root, "data")
	}

	writeTestFile(t, filepath.Join(dataRoot, "environments", "docker-basic.yaml"), `base_image: "labops-docker:latest"
pre_pull:
  - alpine:latest
`)

	courseDir := filepath.Join(dataRoot, "courses", "docker-mastery")
	writeTestFile(t, filepath.Join(courseDir, "course.yaml"), `id: docker-mastery
title: Docker Mastery
description: Containers and images.
prerequisites:
  - Basic Linux CLI
spec:
  host: Ubuntu 22.04 LTS
  runtime: Docker 27.x
  scope: Beginners
keyTakeaways:
  - Build multi-stage images
quickLinks:
  - label: Docker Docs
    href: https://docs.docker.com/
modules:
  - mod-one
  - missing-mod
`)

	modDir := filepath.Join(courseDir, "modules", "mod-one")
	writeTestFile(t, filepath.Join(modDir, "module.yaml"), `id: mod-one
title: Module One
description: First module
order: 1
items:
  - type: chapter
    id: chapter-1
  - type: lab
    id: lab-1
  - type: chapter
    id: chapter-2
  - type: lab
    id: lab-2
  - string-only-item
`)

	writeTestFile(t, filepath.Join(modDir, "chapters", "chapter-1.md"), `Intro line

#   First Chapter Title  

Body text here.
`)
	writeTestFile(t, filepath.Join(modDir, "chapters", "chapter-2.md"), `No H1 heading here
## Only H2
`)

	writeTestFile(t, filepath.Join(modDir, "labs", "lab-1", "lab.yaml"), `id: lab-1
title: Hello World Lab
description: Run your first container.
chapterId: chapter-1
environment: docker-basic
tasks:
  - id: task-1
    summary: Run alpine
    type: terminal_action
`)
	writeTestFile(t, filepath.Join(modDir, "labs", "lab-1", "instructions.md"), "# Lab 1 Instructions\n\nRun docker ps.\n")

	writeTestFile(t, filepath.Join(modDir, "labs", "lab-2", "lab.yaml"), `id: lab-2
environment: nonexistent-env
`)

	return root, dataRoot
}

func TestNewStoreDefaultDir(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "custom-content")
	t.Setenv("LABOPS_CONTENT_DIR", custom)

	s := NewStore("")
	if s.contentDir != custom {
		t.Fatalf("expected contentDir %q, got %q", custom, s.contentDir)
	}
}

func TestVersion(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)

	if got := s.Version(); got != "dev-local" {
		t.Fatalf("expected fallback dev-local, got %q", got)
	}

	// Fallback to <dataDir>/version
	writeTestFile(t, filepath.Join(root, "data", "courses", "c1", "course.yaml"), "id: c1\n")
	writeTestFile(t, filepath.Join(root, "data", "version"), "  v1.2.3-data \n")
	if got := s.Version(); got != "v1.2.3-data" {
		t.Fatalf("expected v1.2.3-data, got %q", got)
	}

	// Primary <contentDir>/version overrides <dataDir>/version
	writeTestFile(t, filepath.Join(root, "version"), "  v2.0.0-root \n")
	if got := s.Version(); got != "v2.0.0-root" {
		t.Fatalf("expected v2.0.0-root, got %q", got)
	}
}

func TestReadCatalog(t *testing.T) {
	t.Run("empty returns non-nil slice", func(t *testing.T) {
		s := NewStore(t.TempDir())
		entries, err := s.ReadCatalog()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if entries == nil || len(entries) != 0 {
			t.Fatalf("expected non-nil empty slice, got %#v", entries)
		}
	})

	t.Run("catalog.json computes missing totals", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "data", "courses", "c1", "course.yaml"), "id: c1\n")
		writeTestFile(t, filepath.Join(root, "data", "catalog.json"), `{
  "version": "1",
  "courses": [
    {
      "id": "c1",
      "title": "Course 1",
      "description": "Desc 1",
      "level": "beginner",
      "stage": "Foundations",
      "modules": [
        {"id": "m1", "chapters": [{"id": "ch1"}, {"id": "ch2"}], "labs": [{"id": "l1"}]}
      ]
    },
    {
      "id": "c2",
      "title": "Course 2",
      "description": "Desc 2",
      "totalChapters": 5,
      "totalLabs": 3
    }
  ]
}`)
		s := NewStore(root)
		entries, err := s.ReadCatalog()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 2 {
			t.Fatalf("expected 2 entries, got %d", len(entries))
		}
		if entries[0].TotalChapters != 2 || entries[0].TotalLabs != 1 || entries[0].Stage != "Foundations" {
			t.Fatalf("unexpected computed entry[0]: %+v", entries[0])
		}
		if entries[1].TotalChapters != 5 || entries[1].TotalLabs != 3 || entries[1].Modules == nil {
			t.Fatalf("unexpected entry[1]: %+v", entries[1])
		}
	})

	t.Run("contentDir catalog.json and index.json fallback", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "data", "courses", "c1", "course.yaml"), "id: c1\n")
		writeTestFile(t, filepath.Join(root, "index.json"), `{
  "version": "2.0",
  "courses": [{"id": "idx-1", "title": "Index Course", "description": "From index", "level": "beginner"}]
}`)
		s := NewStore(root)
		entries, err := s.ReadCatalog()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 1 || entries[0].ID != "idx-1" {
			t.Fatalf("expected index.json fallback entry, got %+v", entries)
		}

		// Now write catalog.json in contentDir and verify it takes precedence over index.json
		writeTestFile(t, filepath.Join(root, "catalog.json"), `{
  "courses": [{"id": "cat-1", "title": "Catalog Course", "description": "From catalog"}]
}`)
		entries, err = s.ReadCatalog()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 1 || entries[0].ID != "cat-1" {
			t.Fatalf("expected catalog.json entry, got %+v", entries)
		}
	})
}

func TestReadCourse(t *testing.T) {
	root, _ := setupSampleStore(t, true)
	s := NewStore(root)

	missing, err := s.ReadCourse("does-not-exist")
	if err != nil || missing != nil {
		t.Fatalf("expected (nil, nil) for missing course, got (%v, %v)", missing, err)
	}

	if _, err := s.ReadCourse("../escape"); err == nil {
		t.Fatal("expected error for courseID traversal")
	}

	course, err := s.ReadCourse("docker-mastery")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if course == nil {
		t.Fatal("expected non-nil course")
	}
	if course.ID != "docker-mastery" || course.Title != "Docker Mastery" {
		t.Fatalf("unexpected course header: %+v", course)
	}
	if course.Spec == nil || course.Spec.Runtime != "Docker 27.x" {
		t.Fatalf("unexpected course spec: %+v", course.Spec)
	}
	if len(course.Prerequisites) != 1 || course.Prerequisites[0] != "Basic Linux CLI" {
		t.Fatalf("unexpected prerequisites: %+v", course.Prerequisites)
	}
	if len(course.KeyTakeaways) != 1 || course.KeyTakeaways[0] != "Build multi-stage images" {
		t.Fatalf("unexpected keyTakeaways: %+v", course.KeyTakeaways)
	}
	if len(course.QuickLinks) != 1 || course.QuickLinks[0].Label != "Docker Docs" {
		t.Fatalf("unexpected quickLinks: %+v", course.QuickLinks)
	}
	if len(course.Modules) != 1 {
		t.Fatalf("expected 1 valid module, got %d", len(course.Modules))
	}

	mod := course.Modules[0]
	if mod.Order == nil || *mod.Order != 1 {
		t.Fatalf("expected module order 1, got %v", mod.Order)
	}
	if len(mod.Chapters) != 2 {
		t.Fatalf("expected 2 chapters, got %d", len(mod.Chapters))
	}
	if mod.Chapters[0].Title != "First Chapter Title" || mod.Chapters[0].Order != 1 {
		t.Fatalf("unexpected chapter 0: %+v", mod.Chapters[0])
	}
	if mod.Chapters[1].Title != "chapter-2" || mod.Chapters[1].Order != 3 {
		t.Fatalf("unexpected chapter 1 fallback title/order: %+v", mod.Chapters[1])
	}
	if len(mod.Labs) != 2 {
		t.Fatalf("expected 2 labs, got %d", len(mod.Labs))
	}
	if mod.Labs[0].Title != "Hello World Lab" || mod.Labs[0].Order != 2 {
		t.Fatalf("unexpected lab 0: %+v", mod.Labs[0])
	}
	if mod.Labs[1].Title != "lab-2" || mod.Labs[1].Order != 4 {
		t.Fatalf("unexpected lab 1 fallback: %+v", mod.Labs[1])
	}
	if len(mod.Items) != 4 {
		t.Fatalf("expected 4 flattened items, got %d", len(mod.Items))
	}
	if mod.Items[1].ModuleID != "mod-one" || mod.Items[1].ModuleTitle != "Module One" || mod.Items[1].Type != "lab" {
		t.Fatalf("unexpected flattened item[1]: %+v", mod.Items[1])
	}

	// Ensure JSON serialization matches schema
	if _, err := json.Marshal(course); err != nil {
		t.Fatalf("json marshal course: %v", err)
	}
}

func TestReadChapterContent(t *testing.T) {
	root, _ := setupSampleStore(t, false)
	s := NewStore(root)

	content, ok, err := s.ReadChapterContent("docker-mastery", "chapter-1")
	if err != nil || !ok {
		t.Fatalf("expected chapter-1 content, got ok=%v err=%v", ok, err)
	}
	if content == "" {
		t.Fatal("expected non-empty chapter content")
	}

	_, ok, err = s.ReadChapterContent("docker-mastery", "missing-chapter")
	if err != nil || ok {
		t.Fatalf("expected missing chapter (false, nil), got ok=%v err=%v", ok, err)
	}

	if _, _, err := s.ReadChapterContent("docker-mastery", "../secret"); err == nil {
		t.Fatal("expected error for chapterID traversal")
	}
}

func TestReadLabConfigInstructionsAndTasks(t *testing.T) {
	root, _ := setupSampleStore(t, true)
	s := NewStore(root)

	cfg, err := s.ReadLabConfig("docker-mastery", "lab-1")
	if err != nil || cfg == nil {
		t.Fatalf("expected lab-1 config, got (%v, %v)", cfg, err)
	}
	envMap, ok := cfg["environment"].(map[string]any)
	if !ok {
		t.Fatalf("expected resolved environment map, got %T", cfg["environment"])
	}
	if envMap["name"] != "docker-basic" || envMap["base_image"] != "labops-docker:latest" {
		t.Fatalf("unexpected resolved environment: %+v", envMap)
	}
	if _, err := json.Marshal(cfg); err != nil {
		t.Fatalf("expected lab config to marshal to JSON: %v", err)
	}

	// Missing environment yaml keeps string, missing tasks gets empty slice
	cfg2, err := s.ReadLabConfig("docker-mastery", "lab-2")
	if err != nil || cfg2 == nil {
		t.Fatalf("expected lab-2 config, got (%v, %v)", cfg2, err)
	}
	if cfg2["environment"] != "nonexistent-env" {
		t.Fatalf("expected unresolved env string, got %v", cfg2["environment"])
	}
	if _, hasTasks := cfg2["tasks"]; !hasTasks {
		t.Fatal("expected tasks key to be populated")
	}

	if missingCfg, err := s.ReadLabConfig("docker-mastery", "no-such-lab"); err != nil || missingCfg != nil {
		t.Fatalf("expected (nil, nil) for missing lab config, got (%v, %v)", missingCfg, err)
	}

	// Instructions
	inst, err := s.ReadLabInstructions("docker-mastery", "lab-1")
	if err != nil || inst == nil {
		t.Fatalf("expected lab-1 instructions, got (%v, %v)", inst, err)
	}
	if inst.LabID != "lab-1" || inst.Title != "Hello World Lab" || inst.ModuleID != "mod-one" || inst.ChapterID != "chapter-1" {
		t.Fatalf("unexpected lab instructions metadata: %+v", inst)
	}
	if inst.Instructions == nil || *inst.Instructions == "" {
		t.Fatal("expected non-nil instructions text")
	}

	inst2, err := s.ReadLabInstructions("docker-mastery", "lab-2")
	if err != nil || inst2 == nil {
		t.Fatalf("expected lab-2 instructions struct, got (%v, %v)", inst2, err)
	}
	if inst2.Instructions != nil || inst2.Title != "lab-2" {
		t.Fatalf("expected nil instructions for missing instructions.md, got %+v", inst2)
	}

	// Tasks
	tasks, ok, err := s.ReadLabTasks("docker-mastery", "lab-1")
	if err != nil || !ok || len(tasks) != 1 || tasks[0]["id"] != "task-1" {
		t.Fatalf("unexpected lab-1 tasks: ok=%v err=%v tasks=%+v", ok, err, tasks)
	}

	tasks2, ok, err := s.ReadLabTasks("docker-mastery", "lab-2")
	if err != nil || !ok || tasks2 == nil || len(tasks2) != 0 {
		t.Fatalf("expected empty non-nil tasks slice for lab-2, got ok=%v err=%v tasks=%#v", ok, err, tasks2)
	}

	_, ok, err = s.ReadLabTasks("docker-mastery", "no-such-lab")
	if err != nil || ok {
		t.Fatalf("expected (nil, false, nil) for missing lab tasks, got ok=%v err=%v", ok, err)
	}
}

func TestReadAssetAndPathTraversal(t *testing.T) {
	root, dataRoot := setupSampleStore(t, true)
	s := NewStore(root)

	courseDir := filepath.Join(dataRoot, "courses", "docker-mastery")
	writeTestFile(t, filepath.Join(dataRoot, "courses", "other-course", "secret.txt"), "top-secret")
	writeTestFile(t, filepath.Join(root, "outside.txt"), "outside")

	extCases := []struct {
		name string
		mime string
	}{
		{"diagram.svg", "image/svg+xml"},
		{"shot.PNG", "image/png"},
		{"layer.webp", "image/webp"},
		{"photo.jpg", "image/jpeg"},
		{"photo2.jpeg", "image/jpeg"},
		{"anim.gif", "image/gif"},
		{"fav.ico", "image/x-icon"},
		{"modern.avif", "image/avif"},
		{"data.bin", "application/octet-stream"},
	}

	for _, tc := range extCases {
		writeTestFile(t, filepath.Join(courseDir, "assets", tc.name), "bytes-"+tc.name)
		data, mime, ok, err := s.ReadAsset("docker-mastery", tc.name)
		if err != nil || !ok {
			t.Fatalf("ReadAsset(%q) failed: ok=%v err=%v", tc.name, ok, err)
		}
		if mime != tc.mime {
			t.Fatalf("ReadAsset(%q) mime = %q, want %q", tc.name, mime, tc.mime)
		}
		if string(data) != "bytes-"+tc.name {
			t.Fatalf("ReadAsset(%q) unexpected body %q", tc.name, string(data))
		}
	}

	// Fallback directly under course directory
	writeTestFile(t, filepath.Join(courseDir, "nested", "direct.png"), "direct-png")
	data, mime, ok, err := s.ReadAsset("docker-mastery", "nested/direct.png")
	if err != nil || !ok || mime != "image/png" || string(data) != "direct-png" {
		t.Fatalf("ReadAsset direct fallback failed: ok=%v err=%v mime=%q data=%q", ok, err, mime, string(data))
	}

	// Missing valid asset
	_, _, ok, err = s.ReadAsset("docker-mastery", "missing.png")
	if err != nil || ok {
		t.Fatalf("expected (false, nil) for missing asset, got ok=%v err=%v", ok, err)
	}

	// Path traversal attempts must be rejected
	traversalPaths := []string{
		"../other-course/secret.txt",
		"../../outside.txt",
		"assets/../../other-course/secret.txt",
		`..\..\outside.txt`,
		"/etc/passwd",
		`\etc\passwd`,
		"",
		".",
		"..",
		"bad\x00.png",
	}
	for _, tp := range traversalPaths {
		_, _, ok, err := s.ReadAsset("docker-mastery", tp)
		if ok || err == nil {
			t.Fatalf("expected path traversal rejection for %q, got ok=%v err=%v", tp, ok, err)
		}
	}

	if _, _, ok, err := s.ReadAsset("../other-course", "secret.txt"); ok || err == nil {
		t.Fatal("expected courseID traversal rejection")
	}
}
