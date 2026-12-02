package orchestrator

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

type LabStatus string

const (
	StatusStarting LabStatus = "starting"
	StatusRunning  LabStatus = "running"
	StatusStopping LabStatus = "stopping"
	StatusStopped  LabStatus = "stopped"
	StatusError    LabStatus = "error"
)

type LabSession struct {
	SessionID        string    `json:"session_id"`
	LabType          string    `json:"lab_type"`
	LabID            string    `json:"lab_id"`
	ContainerID      *string   `json:"container_id"`
	ContainerName    string    `json:"container_name"`
	Status           LabStatus `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UserID           *string   `json:"user_id"`
	ExpiresAt        time.Time `json:"expires_at"`
	RemainingSeconds int       `json:"remaining_seconds"`
}

type SetupCommand struct {
	Command string `json:"command"`
}

type StartLabRequest struct {
	LabID       string         `json:"lab_id"`
	Image       string         `json:"image"`
	UserID      string         `json:"user_id"`
	CourseID    string         `json:"course_id"`
	ModuleID    string         `json:"module_id"`
	AptPackages []string       `json:"apt_packages"`
	PrePull     []string       `json:"pre_pull"`
	Setup       []SetupCommand `json:"setup"`
}

type ActivateLabRequest struct {
	LabID string `json:"lab_id"`
}

type InspectRequest struct {
	Path  string `json:"path"`
	Check string `json:"check"`
}

type ExecRequest struct {
	Command string `json:"command"`
	User    string `json:"user"`
}

type CreateDemoRequest struct {
	DemoID   string   `json:"demo_id"`
	Image    string   `json:"image"`
	UserID   string   `json:"user_id"`
	CourseID string   `json:"course_id"`
	ModuleID string   `json:"module_id"`
	PrePull  []string `json:"pre_pull"`
}

type ExecDemoRequest struct {
	Command string `json:"command"`
	User    string `json:"user"`
	UserID  string `json:"user_id"`
}

func newSessionID() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err == nil {
		return hex.EncodeToString(buf)
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

func normalizeUser(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func parseCreatedAt(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Now().UTC()
	}
	value = strings.Replace(value, "Z", "+00:00", 1)
	if idx := strings.Index(value, "."); idx != -1 {
		prefix, rest := value[:idx], value[idx+1:]
		for _, sign := range []string{"+", "-"} {
			if at := strings.Index(rest, sign); at != -1 {
				frac, zone := rest[:at], rest[at:]
				if len(frac) > 6 {
					frac = frac[:6]
				}
				rest = frac + zone
				break
			}
		}
		if !strings.ContainsAny(rest, "+-") && len(rest) > 6 {
			rest = rest[:6]
		}
		value = prefix + "." + rest
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}

func (s *Service) buildSession(sessionID, labType, labID, containerID, containerName string, status LabStatus, created time.Time, userID string) LabSession {
	if created.IsZero() {
		created = time.Now().UTC()
	}
	expires := created.Add(s.cfg.LabTimeout)
	remaining := int(time.Until(expires).Seconds())
	if remaining < 0 {
		remaining = 0
	}
	return LabSession{
		SessionID:        sessionID,
		LabType:          labType,
		LabID:            labID,
		ContainerID:      normalizePtr(containerID),
		ContainerName:    containerName,
		Status:           status,
		CreatedAt:        created.UTC(),
		UserID:           normalizeUser(userID),
		ExpiresAt:        expires.UTC(),
		RemainingSeconds: remaining,
	}
}

func normalizePtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
