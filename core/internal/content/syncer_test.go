package content

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newMockSyncClient(handler http.HandlerFunc) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler(rec, req)
			resp := rec.Result()
			resp.Request = req
			return resp, nil
		}),
	}
}

func buildTestContentTarGz(t *testing.T) ([]byte, string) {
	t.Helper()
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)

	files := map[string]string{
		"courses/git-fundamentals/course.yaml": "id: git-fundamentals\ntitle: Git Fundamentals\n",
	}
	for name, body := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header: %v", err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatalf("write tar body: %v", err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}

	sum := sha256.Sum256(tarBuf.Bytes())
	sha := hex.EncodeToString(sum[:])

	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	if _, err := gw.Write(tarBuf.Bytes()); err != nil {
		t.Fatalf("write gzip: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return gzBuf.Bytes(), sha
}

func TestContentSyncerManifestETagAndSwap(t *testing.T) {
	tarGz, tarSHA := buildTestContentTarGz(t)
	var manifestHits int
	var sawETag string

	contentDir := filepath.Join(t.TempDir(), "content")
	syncer := NewSyncer("https://cdn.example.test", "preview-test", contentDir, time.Minute)
	syncer.SetHTTPClient(newMockSyncClient(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/preview-test.json":
			manifestHits++
			if inm := r.Header.Get("If-None-Match"); inm != "" {
				sawETag = inm
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"etag-v1"`)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"version":      "preview-test-abc123",
				"channel":      "preview-test",
				"published_at": "2026-11-30T00:00:00Z",
				"content": map[string]any{
					"version":         "ver-001",
					"artifact_sha256": tarSHA[:16],
					"archive_url":     "/published/ver-001/content.tar.gz",
					"catalog_url":     "/published/ver-001/catalog.json",
				},
			})
		case "/published/ver-001/content.tar.gz":
			_, _ = io.Copy(w, bytes.NewReader(tarGz))
		case "/published/ver-001/catalog.json":
			_, _ = w.Write([]byte(`[{"id":"git-fundamentals"}]`))
		default:
			http.NotFound(w, r)
		}
	}))

	if err := syncer.SyncOnce(false); err != nil {
		t.Fatalf("first SyncOnce failed: %v", err)
	}
	if ver := ReadLocalVersionFrom(contentDir); ver != "ver-001" {
		t.Fatalf("expected version ver-001, got %q", ver)
	}
	courseFile := filepath.Join(contentDir, "data", "courses", "git-fundamentals", "course.yaml")
	if _, err := os.Stat(courseFile); err != nil {
		t.Fatalf("expected extracted course.yaml at %s: %v", courseFile, err)
	}
	if _, err := os.Stat(filepath.Join(contentDir, "changes.json")); err != nil {
		t.Fatalf("expected changes.json: %v", err)
	}

	// Second call must send ETag and accept 304 Not Modified without re-downloading
	if err := syncer.SyncOnce(false); err != nil {
		t.Fatalf("second SyncOnce failed: %v", err)
	}
	if manifestHits != 2 || sawETag != `"etag-v1"` {
		t.Fatalf("expected 2 manifest hits with If-None-Match \"etag-v1\", got hits=%d etag=%q", manifestHits, sawETag)
	}
}

func TestContentSyncerFallsBackToLatestJSON(t *testing.T) {
	tarGz, tarSHA := buildTestContentTarGz(t)

	contentDir := filepath.Join(t.TempDir(), "content")
	syncer := NewSyncer("https://cdn.example.test", "missing", contentDir, time.Minute)
	syncer.SetHTTPClient(newMockSyncClient(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/missing.json":
			http.NotFound(w, r)
		case "/latest.json":
			_ = json.NewEncoder(w).Encode(VersionInfo{
				Version:        "ver-fallback",
				ArtifactSHA256: tarSHA[:16],
			})
		case "/published/ver-fallback/content.tar.gz":
			_, _ = io.Copy(w, bytes.NewReader(tarGz))
		case "/catalog.json":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))

	if err := syncer.SyncOnce(false); err != nil {
		t.Fatalf("fallback SyncOnce failed: %v", err)
	}
	if ver := ReadLocalVersionFrom(contentDir); ver != "ver-fallback" {
		t.Fatalf("expected ver-fallback, got %q", ver)
	}
}
