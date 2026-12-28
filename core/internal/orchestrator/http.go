package orchestrator

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed schemas/lab-schema.json schemas/lab-sample.yaml
var schemaFiles embed.FS

var schemaHelp = map[string]string{
	"schema_url": "/schemas/yaml",
	"sample_url": "/schemas/sample",
	"help":       "If your lab.yaml has errors, download the sample from /schemas/sample for reference.",
}

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /health/images", s.withAuth(s.handleImageStatus))
	mux.HandleFunc("POST /health/images/check", s.withAuth(s.handleImageCheck))
	mux.HandleFunc("POST /health/images/pull-labs", s.withAuth(s.handleImagePull))
	mux.HandleFunc("GET /schemas/yaml", s.withAuth(s.handleSchemaYAML))
	mux.HandleFunc("GET /schemas/sample", s.withAuth(s.handleSchemaSample))
	mux.HandleFunc("POST /labs", s.withAuth(s.handleStartLab))
	mux.HandleFunc("GET /labs", s.withAuth(s.handleListLabs))
	mux.HandleFunc("GET /labs/by_key", s.withAuth(s.handleLabByKey))
	mux.HandleFunc("GET /labs/{session_id}", s.withAuth(s.handleGetLab))
	mux.HandleFunc("POST /labs/{session_id}/activate", s.withAuth(s.handleActivateLab))
	mux.HandleFunc("POST /labs/{session_id}/stop", s.withAuth(s.handleStopLab))
	mux.HandleFunc("POST /labs/{session_id}/resume", s.withAuth(s.handleResumeLab))
	mux.HandleFunc("DELETE /labs/{session_id}", s.withAuth(s.handleDestroyLab))
	mux.HandleFunc("POST /labs/{session_id}/validate", s.withAuth(s.handleValidateLab))
	mux.HandleFunc("POST /labs/{session_id}/inspect", s.withAuth(s.handleInspectLab))
	mux.HandleFunc("POST /labs/{session_id}/exec", s.withAuth(s.handleExecLab))
	mux.HandleFunc("GET /labs/{session_id}/ports/{port}", s.withAuth(s.handleLabPort))
	mux.HandleFunc("GET /labs/{session_id}/open-ports", s.withAuth(s.handleLabOpenPorts))
	mux.HandleFunc("/labs/{session_id}/proxy/{port}", s.handleLabProxy)
	mux.HandleFunc("/labs/{session_id}/proxy/{port}/{path...}", s.handleLabProxy)
	mux.HandleFunc("POST /demos", s.withAuth(s.handleCreateDemo))
	mux.HandleFunc("GET /demos/by_key", s.withAuth(s.handleDemoByKey))
	mux.HandleFunc("POST /demos/{name}/exec", s.withAuth(s.handleExecDemo))
	mux.HandleFunc("POST /demos/{name}/reset", s.withAuth(s.handleResetDemo))
	mux.HandleFunc("DELETE /demos/{name}", s.withAuth(s.handleDestroyDemo))
	mux.HandleFunc("GET /demos/{name}/ports/{port}", s.withAuth(s.handleDemoPort))
	mux.HandleFunc("GET /demos/{name}/open-ports", s.withAuth(s.handleDemoOpenPorts))
	mux.HandleFunc("/demos/{name}/proxy/{port}", s.handleDemoProxy)
	mux.HandleFunc("/demos/{name}/proxy/{port}/{path...}", s.handleDemoProxy)
	mux.HandleFunc("/ws/terminal", s.handleTerminal)
	return mux
}

func (s *Service) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := ""
		header := r.Header.Get("Authorization")
		if len(header) >= 7 && strings.EqualFold(header[:7], "Bearer ") {
			token = strings.TrimSpace(header[7:])
		}
		if token == "" {
			token = strings.TrimSpace(r.Header.Get("X-Orchestrator-Secret"))
		}
		if token == "" {
			token = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if !s.cfg.AllowedSecrets[token] {
			writeDetail(w, http.StatusUnauthorized, "Invalid ORCHESTRATOR_SECRET. Local-first orchestrator access requires the shared secret.")
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeDetail(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]string{"detail": detail})
}

func writeSchemaDetail(w http.ResponseWriter, status int, detail string) {
	payload := map[string]string{"detail": detail}
	for key, value := range schemaHelp {
		payload[key] = value
	}
	writeJSON(w, status, payload)
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		writeDetail(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return false
	}
	return true
}

func containerMap(info containerInfo) map[string]any {
	return map[string]any{
		"id":      info.ID,
		"name":    info.Name,
		"status":  info.Status,
		"image":   info.Image,
		"created": info.Created,
		"labels":  info.Labels,
	}
}

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	result := s.run("info", "--format", "{{.ServerVersion}}")
	if result.err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "degraded",
			"docker": "disconnected",
			"error":  strings.TrimSpace(result.stdout + result.stderr),
		})
		return
	}
	version := strings.TrimSpace(result.stdout)
	if version == "" {
		version = "unknown"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"docker":         "connected",
		"server_version": version,
	})
}

func (s *Service) handleImageStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cachedImageStatus())
}

func (s *Service) handleImageCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.checkImageUpdates(true))
}

func (s *Service) handleImagePull(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.pullUpdatedLabImages())
}

func (s *Service) handleSchemaYAML(w http.ResponseWriter, r *http.Request) {
	data, err := schemaFiles.ReadFile("schemas/lab-schema.json")
	if err != nil {
		writeDetail(w, http.StatusInternalServerError, "Schema file not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Service) handleSchemaSample(w http.ResponseWriter, r *http.Request) {
	data, err := schemaFiles.ReadFile("schemas/lab-sample.yaml")
	if err != nil {
		writeDetail(w, http.StatusInternalServerError, "Sample file not found")
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml")
	w.Header().Set("Content-Disposition", "attachment; filename=lab-sample.yaml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Service) handleStartLab(w http.ResponseWriter, r *http.Request) {
	var req StartLabRequest
	if !decodeBody(w, r, &req) {
		return
	}
	number, err := labNumber(req.LabID)
	if err != nil {
		writeSchemaDetail(w, http.StatusInternalServerError, err.Error())
		return
	}

	lock := s.keyLock(req.UserID + ":" + req.LabID)
	lock.Lock()
	defer lock.Unlock()
	s.provisionLock.Lock()
	defer s.provisionLock.Unlock()

	labels := map[string]string{labelUserID: req.UserID, labelCourseID: req.CourseID, labelLabID: req.LabID}
	if existing, ok := s.runningByLabels(map[string]string{labelUserID: req.UserID, labelLabID: req.LabID}); ok {
		session := sessionFromContainer(s.cfg, existing)
		s.putSession(session)
		writeJSON(w, http.StatusOK, s.refreshSession(session))
		return
	}

	all, _ := s.listContainers(s.cfg.LabPrefix)
	if s.cfg.MaxConcurrentLabs > 0 && len(all) >= s.cfg.MaxConcurrentLabs {
		s.evictOldestContainers(all, s.cfg.MaxConcurrentLabs-1)
	}

	sessionID := newSessionID()
	containerName := s.cfg.LabPrefix + "-" + sessionID
	session := s.buildSession(sessionID, "custom", req.LabID, "", containerName, StatusRunning, time.Now(), req.UserID)

	imageName, err := s.ensureImage(resolveImage(req.Image, req.ModuleID, req.CourseID))
	if err != nil {
		session.Status = StatusError
		s.putSession(session)
		writeSchemaDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	info, err := s.runContainer(imageName, containerName, labels)
	if err != nil {
		session.Status = StatusError
		s.putSession(session)
		writeSchemaDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	session.ContainerID = normalizePtr(info.ID)
	session.Status = StatusRunning

	failStart := func(detail string) {
		_ = s.removeContainer(containerName)
		s.stopSessionTopology(sessionID)
		s.deleteSession(sessionID)
		writeSchemaDetail(w, http.StatusInternalServerError, detail)
	}

	if netName, nodes, topoErr := s.startSessionTopology(sessionID, req.CourseID); topoErr == nil && netName != "" {
		_ = s.run("network", "connect", netName, containerName)
		s.injectSessionSSHKeys(containerName, nodes)
	}

	if len(req.PrePull) > 0 {
		if err := s.waitForDocker(containerName); err != nil {
			failStart(err.Error())
			return
		}
		if err := s.prePullImages(containerName, req.PrePull); err != nil {
			failStart(err.Error())
			return
		}
	} else if len(req.Setup) > 0 {
		code, _, _ := s.exec(containerName, "root", "which", "docker")
		if code == 0 {
			_ = s.waitForDocker(containerName)
		}
	}
	for _, setup := range req.Setup {
		code, output, execErr := s.execScript(containerName, "root", setup.Command)
		if execErr != nil || code != 0 {
			failStart(fmt.Sprintf("Setup command failed (exit %d): %s: %s", code, setup.Command, output))
			return
		}
	}
	if len(req.Setup) > 0 {
		_, _, _ = s.execScript(containerName, "root", "if [ -d /home/student ]; then chown -R student:student /home/student; fi")
	}
	if err := s.activateLab(containerName, number); err != nil {
		failStart(err.Error())
		return
	}

	code, _, err := s.exec(containerName, "root", "id", "-u", "student")
	for attempt := 0; err != nil || code != 0; attempt++ {
		if attempt >= 25 {
			break
		}
		sleepMillis(200)
		code, _, err = s.exec(containerName, "root", "id", "-u", "student")
	}
	_, _, _ = s.exec(containerName, "root", "sudo", "-H", "-u", "student", "tmux", "new-session", "-d", "-s", "lab", "bash -l")

	s.putSession(session)
	writeJSON(w, http.StatusOK, s.refreshSession(session))
}

func sleepMillis(milliseconds int) {
	timeSleepMillis(milliseconds)
}

func (s *Service) handleListLabs(w http.ResponseWriter, r *http.Request) {
	infos, _ := s.listContainers(s.cfg.LabPrefix)
	sessions := s.allSessions()
	result := make([]map[string]any, 0, len(infos))
	for _, info := range infos {
		entry := containerMap(info)
		for _, session := range sessions {
			if session.ContainerName != info.Name {
				continue
			}
			entry["session_id"] = session.SessionID
			entry["lab_type"] = session.LabType
			entry["lab_id"] = session.LabID
			entry["status"] = string(session.Status)
			break
		}
		result = append(result, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{"labs": result, "active_sessions": len(sessions)})
}

func (s *Service) handleLabByKey(w http.ResponseWriter, r *http.Request) {
	matched, _ := s.containersByLabels(map[string]string{
		labelUserID: r.URL.Query().Get("user_id"),
		labelLabID:  r.URL.Query().Get("lab_id"),
	})
	if len(matched) == 0 {
		writeDetail(w, http.StatusNotFound, "No live container for this user and lab")
		return
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].Created > matched[j].Created })
	session := sessionFromContainer(s.cfg, matched[0])
	s.putSession(session)
	writeJSON(w, http.StatusOK, s.refreshSession(session))
}

func (s *Service) handleGetLab(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("session_id")
	session, ok := s.getSession(id)
	if !ok {
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	info, err := s.inspectContainer(session.ContainerName)
	if err != nil {
		s.deleteSession(id)
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	if info.Running {
		session.Status = StatusRunning
	} else {
		session.Status = StatusStopped
	}
	s.putSession(session)
	writeJSON(w, http.StatusOK, s.refreshSession(session))
}

func (s *Service) handleActivateLab(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r.PathValue("session_id"))
	if !ok {
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	if session.Status != StatusRunning {
		writeDetail(w, http.StatusBadRequest, fmt.Sprintf("Cannot activate lab: container is %s", session.Status))
		return
	}
	var req ActivateLabRequest
	if !decodeBody(w, r, &req) {
		return
	}
	number, err := labNumber(req.LabID)
	if err != nil {
		writeSchemaDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.activateLab(session.ContainerName, number); err != nil {
		writeDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	session.LabID = req.LabID
	s.putSession(session)
	writeJSON(w, http.StatusOK, s.refreshSession(session))
}

func (s *Service) handleStopLab(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r.PathValue("session_id"))
	if !ok {
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	session.Status = StatusStopping
	if err := s.stopContainer(session.ContainerName); err != nil {
		session.Status = StatusError
		s.putSession(session)
		writeDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	session.Status = StatusStopped
	s.putSession(session)
	writeJSON(w, http.StatusOK, s.refreshSession(session))
}

func (s *Service) handleResumeLab(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r.PathValue("session_id"))
	if !ok {
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	if err := s.startContainer(session.ContainerName); err != nil {
		session.Status = StatusError
		s.putSession(session)
		writeDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	session.Status = StatusRunning
	s.putSession(session)
	writeJSON(w, http.StatusOK, s.refreshSession(session))
}

func (s *Service) handleDestroyLab(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("session_id")
	session, ok := s.getSession(id)
	if !ok {
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	if err := s.removeContainer(session.ContainerName); err != nil {
		writeDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.deleteSession(id)
	writeJSON(w, http.StatusOK, map[string]string{"detail": fmt.Sprintf("Lab '%s' destroyed", id)})
}

func (s *Service) handleValidateLab(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r.PathValue("session_id"))
	if !ok {
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	code, output, err := s.exec(session.ContainerName, "root", "/bin/bash", "/usr/local/checks/validator.sh")
	if err != nil || strings.TrimSpace(output) == "" {
		writeSchemaDetail(w, http.StatusInternalServerError, fmt.Sprintf("Validator failed with exit code %d", code))
		return
	}
	var result any
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		writeSchemaDetail(w, http.StatusInternalServerError, fmt.Sprintf("Validator returned invalid JSON: %s", truncate(output, 500)))
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func (s *Service) handleInspectLab(w http.ResponseWriter, r *http.Request) {
	session, ok := s.getSession(r.PathValue("session_id"))
	if !ok {
		writeDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	var req InspectRequest
	if !decodeBody(w, r, &req) {
		return
	}
	var args []string
	switch req.Check {
	case "exists":
		args = []string{"test", "-e", req.Path}
	case "permissions":
		args = []string{"stat", "-c", "%a", req.Path}
	case "owner":
		args = []string{"stat", "-c", "%U:%G", req.Path}
	case "contains":
		args = []string{"cat", req.Path}
	default:
		payload := map[string]any{"detail": fmt.Sprintf("Unknown check type: %s", req.Check), "valid_checks": []string{"exists", "permissions", "owner", "contains"}}
		for key, value := range schemaHelp {
			payload[key] = value
		}
		writeJSON(w, http.StatusBadRequest, payload)
		return
	}
	code, output, _ := s.exec(session.ContainerName, "student", args...)
	var result any
	if code == 0 {
		if req.Check == "exists" {
			result = true
		} else {
			result = output
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": req.Path, "check": req.Check, "result": result})
}

func (s *Service) handleExecLab(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("session_id")
	session, ok := s.getSession(id)
	if !ok {
		writeSchemaDetail(w, http.StatusNotFound, "Session not found")
		return
	}
	if session.Status != StatusRunning {
		writeSchemaDetail(w, http.StatusBadRequest, fmt.Sprintf("Container is %s", session.Status))
		return
	}
	var req ExecRequest
	if !decodeBody(w, r, &req) {
		return
	}
	user := req.User
	if user == "" {
		user = "student"
	}
	code, output, err := s.execScript(session.ContainerName, user, req.Command)
	if err != nil {
		writeSchemaDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"command": req.Command, "exit_code": code, "output": output})
}

func (s *Service) resolveContainer(id string) (containerInfo, bool) {
	if info, err := s.inspectContainer(id); err == nil {
		return info, true
	}
	name := id
	if !strings.HasPrefix(id, s.cfg.LabPrefix+"-") {
		name = s.cfg.LabPrefix + "-" + id
	}
	if info, err := s.inspectContainer(name); err == nil {
		return info, true
	}
	infos, _ := s.listContainers(s.cfg.LabPrefix)
	for _, info := range infos {
		if info.Name == name || strings.HasPrefix(info.ID, id) {
			return info, true
		}
	}
	return containerInfo{}, false
}

func (s *Service) handleLabPort(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"open": false, "port": r.PathValue("port")})
		return
	}
	info, ok := s.resolveContainer(r.PathValue("session_id"))
	if !ok || !info.Running {
		writeJSON(w, http.StatusOK, map[string]any{"open": false, "port": port})
		return
	}
	for _, published := range s.innerPublishedPorts(info.Name) {
		if published == port {
			writeJSON(w, http.StatusOK, map[string]any{"open": true, "port": port, "container": info.Name})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"open": s.portOpen(info.Name, port), "port": port, "container": info.Name})
}

func (s *Service) handleLabOpenPorts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("session_id")
	info, ok := s.resolveContainer(id)
	if !ok || !info.Running {
		writeJSON(w, http.StatusOK, map[string]any{"open_ports": []int{}, "session_id": id})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"open_ports": s.listeningPorts(info.Name), "session_id": id, "container": info.Name})
}

func (s *Service) handleCreateDemo(w http.ResponseWriter, r *http.Request) {
	var req CreateDemoRequest
	if !decodeBody(w, r, &req) {
		return
	}
	lock := s.keyLock("demo:" + req.UserID + ":" + req.DemoID)
	lock.Lock()
	defer lock.Unlock()
	s.provisionLock.Lock()
	defer s.provisionLock.Unlock()

	labels := map[string]string{labelUserID: req.UserID, labelDemoID: req.DemoID}
	imageName := resolveImage(req.Image, req.ModuleID, req.CourseID)
	if existing, ok := s.runningByLabels(labels); ok {
		existingImage := existing.Image
		if existingImage != imageName && !strings.Contains(existingImage, imageName) {
			_ = s.removeContainer(existing.Name)
		} else {
			writeJSON(w, http.StatusOK, map[string]any{
				"name":         existing.Name,
				"status":       existing.Status,
				"container_id": existing.ID,
				"reused":       true,
			})
			return
		}
	}

	labs, _ := s.listContainers(s.cfg.LabPrefix)
	demos, _ := s.listContainers(s.cfg.DemoPrefix)
	combined := append(labs, demos...)
	if s.cfg.MaxConcurrentLabs > 0 && len(combined) >= s.cfg.MaxConcurrentLabs {
		s.evictOldestContainers(combined, s.cfg.MaxConcurrentLabs-1)
	}

	name := s.cfg.DemoPrefix + "-" + newSessionID()
	resolved, err := s.ensureImage(imageName)
	if err != nil {
		writeDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	info, err := s.runContainer(resolved, name, labels)
	if err != nil {
		writeDetail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if netName, nodes, topoErr := s.startSessionTopology(name, req.CourseID); topoErr == nil && netName != "" {
		_ = s.run("network", "connect", netName, name)
		s.injectSessionSSHKeys(name, nodes)
	}
	ready := true
	if len(req.PrePull) > 0 {
		ready = s.waitForDocker(name) == nil && s.prePullImages(name, req.PrePull) == nil
	} else {
		code, _, _ := s.exec(name, "root", "which", "docker")
		if code == 0 {
			ready = s.waitForDocker(name) == nil
		}
	}
	_, _, _ = s.execScript(name, "root", "usermod -aG docker student")
	if !ready {
		_ = s.removeContainer(name)
		writeDetail(w, http.StatusInternalServerError, "failed to prepare demo container")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": info.Name, "status": info.Status, "container_id": info.ID})
}

func (s *Service) resolveDemo(name, userID string) (containerInfo, bool) {
	if info, err := s.inspectContainer(name); err == nil {
		return info, true
	}
	labels := map[string]string{labelDemoID: name}
	if userID != "" {
		labels[labelUserID] = userID
	}
	return s.runningByLabels(labels)
}

func (s *Service) handleDemoByKey(w http.ResponseWriter, r *http.Request) {
	demo, ok := s.runningByLabels(map[string]string{
		labelUserID: r.URL.Query().Get("user_id"),
		labelDemoID: r.URL.Query().Get("demo_id"),
	})
	if !ok {
		writeDetail(w, http.StatusNotFound, "No live demo container for this user and demo")
		return
	}
	writeJSON(w, http.StatusOK, containerMap(demo))
}

func (s *Service) handleExecDemo(w http.ResponseWriter, r *http.Request) {
	var req ExecDemoRequest
	if !decodeBody(w, r, &req) {
		return
	}
	name, ok := s.resolveDemo(r.PathValue("name"), req.UserID)
	if !ok {
		writeDetail(w, http.StatusNotFound, fmt.Sprintf("Demo container '%s' not found", r.PathValue("name")))
		return
	}
	user := req.User
	if user == "" {
		user = "root"
	}
	code, output, err := s.execScript(name.Name, user, req.Command)
	if err != nil {
		detail := err.Error()
		if strings.Contains(detail, "not 'running'") || strings.Contains(detail, "not running") || strings.Contains(detail, "not found") {
			writeDetail(w, http.StatusConflict, detail)
			return
		}
		writeDetail(w, http.StatusInternalServerError, detail)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"exit_code": code, "output": output})
}

func (s *Service) handleResetDemo(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	name, ok := s.resolveDemo(r.PathValue("name"), userID)
	if ok {
		_ = s.removeContainer(name.Name)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "destroyed"})
}

func (s *Service) handleDestroyDemo(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	name, ok := s.resolveDemo(r.PathValue("name"), userID)
	if ok {
		_ = s.removeContainer(name.Name)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "destroyed"})
}

func (s *Service) handleDemoPort(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"open": false, "port": r.PathValue("port")})
		return
	}
	name, ok := s.resolveDemo(r.PathValue("name"), r.URL.Query().Get("user_id"))
	if !ok || !name.Running {
		writeJSON(w, http.StatusOK, map[string]any{"open": false, "port": port})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"open": s.portOpen(name.Name, port), "port": port, "container": name.Name})
}

func (s *Service) handleDemoOpenPorts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("name")
	info, ok := s.resolveDemo(id, r.URL.Query().Get("user_id"))
	if !ok || !info.Running {
		writeJSON(w, http.StatusOK, map[string]any{"open_ports": []int{}, "demo_id": id})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"open_ports": s.listeningPorts(info.Name), "demo_id": id, "container": info.Name})
}
