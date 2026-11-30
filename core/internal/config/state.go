package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// InstallState records the locally installed release, content, and image state.
type InstallState struct {
	ReleaseVersion string            `json:"release_version,omitempty"`
	Channel        string            `json:"channel"`
	ContentVersion string            `json:"content_version,omitempty"`
	UpdatedAt      string            `json:"updated_at"`
	Images         map[string]string `json:"images"`
	ImageDigests   map[string]string `json:"image_digests"`
}

// StatePath returns the path to the persistent LabOps state file, creating its parent directory if needed.
func StatePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(configDir, "labops")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.json"), nil
}

// ReadInstallState reads and parses the persisted InstallState from disk.
func ReadInstallState() (*InstallState, error) {
	path, err := StatePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var state InstallState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

// SaveInstallState persists the InstallState to disk as indented JSON.
func SaveInstallState(state InstallState) error {
	path, err := StatePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
