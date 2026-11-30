package config

import (
	"os"
	"path/filepath"
	"strings"
)

// Config holds resolved runtime configuration for the LabOps CLI.
type Config struct {
	Channel         string
	CDNURL          string
	Registry        string
	DefaultChannel  string
	OrchestratorURL string // base URL of the orchestrator service, e.g. "http://localhost:8000"
	GitURL          string // base URL of the git server, e.g. "http://localhost:3001"
}

// SelectedChannel determines the active release channel from CLI args, environment, or defaults.
func SelectedChannel(defaultChannel string, args []string) string {
	for i, arg := range args {
		lower := strings.ToLower(arg)
		if (lower == "--channel" || lower == "-c") && i+1 < len(args) {
			return strings.ToLower(args[i+1])
		}
		if strings.HasPrefix(lower, "--channel=") {
			return strings.ToLower(strings.TrimPrefix(lower, "--channel="))
		}
	}
	channel := strings.TrimSpace(os.Getenv("LABOPS_CHANNEL"))
	if channel == "" {
		if defaultChannel == "" {
			return "dev"
		}
		return defaultChannel
	}
	return channel
}

// ResolveCDNURL returns the content CDN URL from CDN_URL or defaultCDNURL, normalized.
func ResolveCDNURL(defaultCDNURL string) string {
	var cdn string
	if env := strings.TrimSpace(os.Getenv("CDN_URL")); env != "" {
		cdn = env
	} else {
		cdn = defaultCDNURL
	}
	cdn = strings.TrimRight(cdn, "/")
	if idx := strings.Index(cdn, "://"); idx != -1 {
		proto := cdn[:idx+3]
		rest := strings.ReplaceAll(cdn[idx+3:], "//", "/")
		cdn = proto + rest
	}
	return cdn
}

// RegistryBase returns the container registry base URL from ECR_PUBLIC_REGISTRY or defaultRegistry.
func RegistryBase(defaultRegistry string) string {
	if reg := strings.TrimSpace(os.Getenv("ECR_PUBLIC_REGISTRY")); reg != "" {
		return strings.TrimRight(reg, "/")
	}
	return strings.TrimRight(defaultRegistry, "/")
}

// resolveEnvWithDefault returns the trimmed value of the environment variable
// named by key, or fallback if the variable is unset or blank.
func resolveEnvWithDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Resolve computes the effective Config from build defaults, environment variables, and CLI arguments.
func Resolve(defaultChannel, defaultCDNURL, defaultRegistry string, args []string) Config {
	defChan := defaultChannel
	if defChan == "" {
		defChan = "dev"
	}
	return Config{
		Channel:         SelectedChannel(defChan, args),
		CDNURL:          ResolveCDNURL(defaultCDNURL),
		Registry:        RegistryBase(defaultRegistry),
		DefaultChannel:  defChan,
		OrchestratorURL: resolveEnvWithDefault("ORCHESTRATOR_URL", "http://localhost:8000"),
		GitURL:          resolveEnvWithDefault("GIT_URL", "http://localhost:3001"),
	}
}

// LabOpsDir returns ~/.labops, creating it with mode 0755 if needed.
func LabOpsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".labops")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// ContentDir returns the host directory where course content is cached.
func ContentDir() string {
	if custom := os.Getenv("LABOPS_CONTENT_DIR"); custom != "" {
		return custom
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".labops", "content")
	}
	return filepath.Join(home, ".labops", "content")
}

// GitDataDir returns ~/.labops/git-data, creating it with mode 0755 if needed.
func GitDataDir() (string, error) {
	dir, err := LabOpsDir()
	if err != nil {
		return "", err
	}
	gitDir := filepath.Join(dir, "git-data")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		return "", err
	}
	return gitDir, nil
}

// DaemonPidPath returns the path to ~/.labops/daemon.pid.
func DaemonPidPath() (string, error) {
	dir, err := LabOpsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.pid"), nil
}

// DaemonLogPath returns the path to ~/.labops/daemon.log.
func DaemonLogPath() (string, error) {
	dir, err := LabOpsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "daemon.log"), nil
}
