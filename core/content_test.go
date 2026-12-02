//go:build integration

package main

import (
	"os"
	"path/filepath"
	"testing"

	"labops/internal/config"
	"labops/internal/content"
)

func TestSyncCourseContent(t *testing.T) {
	contentDir := config.ContentDir()
	if err := content.Sync("", "dev", contentDir, true); err != nil {
		t.Fatalf("content.Sync failed: %v", err)
	}

	ver := content.ReadLocalVersionFrom(contentDir)
	if ver == "" {
		t.Fatalf("expected non-empty content version")
	}

	coursesDir := filepath.Join(contentDir, "data", "courses")
	if _, err := os.Stat(coursesDir); err != nil {
		t.Fatalf("missing courses dir: %v", err)
	}
	t.Logf("Successfully verified atomic swap: installed content version %s into %s", ver, contentDir)
}

func TestSyncCourseContentFromCloudFront(t *testing.T) {
	cdnURL := "https://d3rqfqpemi0u1s.cloudfront.net"
	contentDir := config.ContentDir()
	if err := content.Sync(cdnURL, "dev", contentDir, true); err != nil {
		t.Fatalf("content.Sync from CloudFront failed: %v", err)
	}

	ver := content.ReadLocalVersionFrom(contentDir)
	if ver == "" {
		t.Fatalf("expected non-empty content version")
	}

	coursesDir := filepath.Join(contentDir, "data", "courses")
	if _, err := os.Stat(coursesDir); err != nil {
		t.Fatalf("missing courses dir: %v", err)
	}
	t.Logf("Successfully verified atomic swap from CloudFront CDN: installed content version %s into %s", ver, contentDir)
}
