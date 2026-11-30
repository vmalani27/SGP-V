package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"labops/internal/content"
)

const (
	cacheControlNoStore = "no-store, no-cache, must-revalidate, proxy-revalidate"
	cacheControlAsset   = "public, max-age=86400, stale-while-revalidate=3600"
)

func (s *Server) handleContentVersion(w http.ResponseWriter, r *http.Request) {
	if s.content == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"version": "unknown",
			"error":   "content store not configured",
		})
		return
	}
	version := s.content.Version()
	if version == "" {
		version = "dev-local"
	}
	w.Header().Set("Cache-Control", cacheControlNoStore)
	writeJSON(w, http.StatusOK, map[string]string{"version": version})
}

func (s *Server) handleContentCatalog(w http.ResponseWriter, r *http.Request) {
	if s.content == nil {
		writeError(w, http.StatusInternalServerError, "content store not configured")
		return
	}
	catalog, err := s.content.ReadCatalog()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if catalog == nil {
		catalog = []content.CatalogEntry{}
	}
	writeJSON(w, http.StatusOK, catalog)
}

func (s *Server) handleCourse(w http.ResponseWriter, r *http.Request) {
	if s.content == nil {
		writeError(w, http.StatusInternalServerError, "content store not configured")
		return
	}
	courseID := r.PathValue("courseId")
	course, err := s.content.ReadCourse(courseID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, fmt.Sprintf("Course '%s' not found", courseID))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if course == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("Course '%s' not found", courseID))
		return
	}
	writeJSON(w, http.StatusOK, course)
}

func (s *Server) handleCourseAsset(w http.ResponseWriter, r *http.Request) {
	if s.content == nil {
		http.Error(w, "Error loading content store: content store not configured", http.StatusInternalServerError)
		return
	}
	courseID := r.PathValue("courseId")
	assetPath := strings.TrimPrefix(r.PathValue("assetPath"), "/")
	if courseID == "" || assetPath == "" {
		http.Error(w, "Asset not found", http.StatusNotFound)
		return
	}

	data, mimeType, found, err := s.content.ReadAsset(courseID, assetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.Error(w, fmt.Sprintf("Asset '%s' not found for course '%s'", assetPath, courseID), http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("Error loading content store: %v", err), http.StatusInternalServerError)
		return
	}
	if !found {
		http.Error(w, fmt.Sprintf("Asset '%s' not found for course '%s'", assetPath, courseID), http.StatusNotFound)
		return
	}

	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", cacheControlAsset)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleChapter(w http.ResponseWriter, r *http.Request) {
	if s.content == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"content": nil,
			"error":   "content store not configured",
		})
		return
	}
	courseID := r.PathValue("courseId")
	chapterID := r.PathValue("chapterId")

	md, found, err := s.content.ReadChapterContent(courseID, chapterID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"content": nil,
				"error":   fmt.Sprintf("Chapter '%s' not found in course '%s'", chapterID, courseID),
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"content": nil,
			"error":   err.Error(),
		})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"content": nil,
			"error":   fmt.Sprintf("Chapter '%s' not found in course '%s'", chapterID, courseID),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"content": md})
}

func (s *Server) handleLabConfig(w http.ResponseWriter, r *http.Request) {
	if s.content == nil {
		writeError(w, http.StatusInternalServerError, "content store not configured")
		return
	}
	courseID := r.PathValue("courseId")
	labID := r.PathValue("labId")

	cfg, err := s.content.ReadLabConfig(courseID, labID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, fmt.Sprintf("Lab '%s' config not found in course '%s'", labID, courseID))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if cfg == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("Lab '%s' config not found in course '%s'", labID, courseID))
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleLabInstructions(w http.ResponseWriter, r *http.Request) {
	if s.content == nil {
		writeError(w, http.StatusInternalServerError, "content store not configured")
		return
	}
	courseID := r.PathValue("courseId")
	labID := r.PathValue("labId")

	instr, err := s.content.ReadLabInstructions(courseID, labID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, fmt.Sprintf("Lab '%s' not found in course '%s'", labID, courseID))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if instr == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("Lab '%s' not found in course '%s'", labID, courseID))
		return
	}
	writeJSON(w, http.StatusOK, instr)
}

func (s *Server) handleLabTasks(w http.ResponseWriter, r *http.Request) {
	courseID := r.PathValue("courseId")
	labID := r.PathValue("labId")

	if s.content == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"lab_id": labID,
			"tasks":  []map[string]any{},
			"error":  "content store not configured",
		})
		return
	}

	tasks, found, err := s.content.ReadLabTasks(courseID, labID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, fmt.Sprintf("Lab '%s' config not found in course '%s'", labID, courseID))
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"lab_id": labID,
			"tasks":  []map[string]any{},
			"error":  err.Error(),
		})
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, fmt.Sprintf("Lab '%s' config not found in course '%s'", labID, courseID))
		return
	}
	if tasks == nil {
		tasks = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"lab_id": labID,
		"tasks":  tasks,
	})
}
