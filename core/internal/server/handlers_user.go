package server

import (
	"encoding/json"
	"net/http"
)

func (s *Server) handleGetUserState(w http.ResponseWriter, r *http.Request) {
	if s.user == nil {
		writeError(w, http.StatusInternalServerError, "user store not configured")
		return
	}
	doc, err := s.user.Read()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to read user state")
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handlePostUserState(w http.ResponseWriter, r *http.Request) {
	if s.user == nil {
		writeError(w, http.StatusInternalServerError, "user store not configured")
		return
	}

	var req struct {
		DisplayName string `json:"displayName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	if req.DisplayName != "" {
		updated, err := s.user.UpdateProfile(req.DisplayName)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to update user profile")
			return
		}
		writeJSON(w, http.StatusOK, updated)
		return
	}

	doc, err := s.user.Read()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to read user state")
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleEnrollCourse(w http.ResponseWriter, r *http.Request) {
	if s.user == nil {
		writeError(w, http.StatusInternalServerError, "user store not configured")
		return
	}

	var req struct {
		CourseID string `json:"courseId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if req.CourseID == "" {
		writeError(w, http.StatusBadRequest, "courseId is required")
		return
	}

	doc, err := s.user.EnrollCourse(req.CourseID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to enroll course")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "enrolled",
		"courseId": req.CourseID,
		"state":    doc,
	})
}

func (s *Server) handleUserProgress(w http.ResponseWriter, r *http.Request) {
	if s.user == nil {
		writeError(w, http.StatusInternalServerError, "user store not configured")
		return
	}

	var req struct {
		CourseID  string `json:"courseId"`
		ModuleID  string `json:"moduleId"`
		ChapterID string `json:"chapterId"`
		LabID     string `json:"labId"`
		Status    string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if req.CourseID == "" || req.ModuleID == "" {
		writeError(w, http.StatusBadRequest, "courseId and moduleId are required")
		return
	}
	if req.Status == "" {
		req.Status = "completed"
	}

	if req.ChapterID != "" {
		doc, err := s.user.SetChapterProgress(req.CourseID, req.ModuleID, req.ChapterID, req.Status)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to update progress")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":   "ok",
			"progress": doc.CourseProgress[req.CourseID],
		})
		return
	}

	if req.LabID != "" {
		doc, err := s.user.SetLabProgress(req.CourseID, req.ModuleID, req.LabID, req.Status)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to update progress")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"labsProgress": doc.LabProgress[req.CourseID],
		})
		return
	}

	writeError(w, http.StatusBadRequest, "Either chapterId or labId must be provided")
}
