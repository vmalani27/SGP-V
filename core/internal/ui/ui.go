// Package ui embeds and serves the static Next.js frontend export.
package ui

import (
	"embed"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"
)

//go:embed all:dist
var embeddedDist embed.FS

// DistFS returns the embedded static UI filesystem rooted at dist/.
func DistFS() fs.FS {
	sub, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		return embeddedDist
	}
	return sub
}

// Handler returns an http.Handler that serves the embedded Next.js static export.
func Handler() http.Handler {
	return NewHandler(DistFS())
}

// NewHandler builds a static UI handler backed by the supplied filesystem.
func NewHandler(root fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cleanPath := path.Clean("/" + strings.TrimSpace(r.URL.Path))
		rel := strings.TrimPrefix(cleanPath, "/")

		// 1. Direct file hit (e.g. _next/static/*, favicon.ico, exact .html/.txt)
		if rel != "" && serveFileIfExists(w, r, root, rel, isImmutableAsset(rel)) {
			return
		}

		// 2. Clean URL HTML or Next.js static RSC .txt lookup
		if rel == "" {
			if serveFileIfExists(w, r, root, "index.html", false) {
				return
			}
		} else if strings.HasSuffix(rel, ".txt") {
			if target := resolveDynamicRSC(root, rel); target != "" && serveFileIfExists(w, r, root, target, false) {
				return
			}
		} else {
			if serveFileIfExists(w, r, root, rel+".html", false) {
				return
			}
			if serveFileIfExists(w, r, root, path.Join(rel, "index.html"), false) {
				return
			}
			if target := resolveDynamicHTML(root, rel); target != "" && serveFileIfExists(w, r, root, target, false) {
				return
			}
		}

		// 3. Custom 404 or index shell fallback
		if data, err := fs.ReadFile(root, "404.html"); err == nil {
			writeAssetBytes(w, r, "404.html", data, http.StatusNotFound, false)
			return
		}
		if data, err := fs.ReadFile(root, "index.html"); err == nil {
			writeAssetBytes(w, r, "index.html", data, http.StatusNotFound, false)
			return
		}
		http.NotFound(w, r)
	})
}

func resolveDynamicHTML(root fs.FS, rel string) string {
	parts := strings.Split(strings.Trim(rel, "/"), "/")
	var candidates []string
	if len(parts) == 4 && parts[0] == "courses" && parts[2] == "chapters" {
		candidates = []string{
			"courses/_/chapters/_.html",
			"courses/_/chapters/_/index.html",
		}
	} else if len(parts) == 4 && parts[0] == "courses" && parts[2] == "labs" {
		candidates = []string{
			"courses/_/labs/_.html",
			"courses/_/labs/_/index.html",
		}
	} else if len(parts) == 2 && parts[0] == "courses" {
		candidates = []string{
			"courses/_.html",
			"courses/_/index.html",
		}
	}
	return firstExisting(root, candidates)
}

func resolveDynamicRSC(root fs.FS, rel string) string {
	trimmed := strings.TrimSuffix(strings.Trim(rel, "/"), ".txt")
	trimmed = strings.TrimSuffix(trimmed, "/index")
	parts := strings.Split(trimmed, "/")
	var candidates []string
	if len(parts) == 4 && parts[0] == "courses" && parts[2] == "chapters" {
		candidates = []string{
			"courses/_/chapters/_.txt",
			"courses/_/chapters/_/index.txt",
		}
	} else if len(parts) == 4 && parts[0] == "courses" && parts[2] == "labs" {
		candidates = []string{
			"courses/_/labs/_.txt",
			"courses/_/labs/_/index.txt",
		}
	} else if len(parts) == 2 && parts[0] == "courses" {
		candidates = []string{
			"courses/_.txt",
			"courses/_/index.txt",
		}
	}
	return firstExisting(root, candidates)
}

func firstExisting(root fs.FS, candidates []string) string {
	for _, candidate := range candidates {
		info, err := fs.Stat(root, candidate)
		if err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func serveFileIfExists(w http.ResponseWriter, r *http.Request, root fs.FS, name string, immutable bool) bool {
	info, err := fs.Stat(root, name)
	if err != nil || info.IsDir() {
		return false
	}
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	writeAssetBytes(w, r, name, data, http.StatusOK, immutable)
	return true
}

func writeAssetBytes(w http.ResponseWriter, r *http.Request, name string, data []byte, status int, immutable bool) {
	ext := strings.ToLower(filepath.Ext(name))
	if ctype := mime.TypeByExtension(ext); ctype != "" {
		w.Header().Set("Content-Type", ctype)
	} else if ext == ".txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	if immutable {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func isImmutableAsset(rel string) bool {
	return strings.HasPrefix(rel, "_next/static/")
}
