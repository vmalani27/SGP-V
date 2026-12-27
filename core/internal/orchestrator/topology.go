package orchestrator

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ManagedNodeSpec describes a single managed-node container in an environment YAML.
type ManagedNodeSpec struct {
	Name     string `yaml:"name"`
	Type     string `yaml:"type"`
	Image    string `yaml:"image"`
	Hostname string `yaml:"hostname"`
}

// EnvironmentTopology describes optional multi-node container topologies declared
// in content-v2/environments/<name>.yaml.
type EnvironmentTopology struct {
	NetworkMode  string            `yaml:"network_mode"`
	Domain       string            `yaml:"domain"`
	ManagedNodes []ManagedNodeSpec `yaml:"managed_nodes"`
}

type environmentFile struct {
	BaseImage string              `yaml:"base_image"`
	Topology  EnvironmentTopology `yaml:"topology"`
}

// loadEnvironmentFile reads content/data/environments/<name>.yaml (or content/environments/<name>.yaml).
func loadEnvironmentFile(name string) (*environmentFile, error) {
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("invalid environment name: %q", name)
	}
	baseDir := os.Getenv("CONTENT_LOCAL_DIR")
	if baseDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		baseDir = filepath.Join(home, ".labops", "content")
	}
	raw, err := os.ReadFile(filepath.Join(baseDir, "data", "environments", name+".yaml"))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join(baseDir, "environments", name+".yaml"))
		if err != nil {
			return nil, err
		}
	}
	var cfg environmentFile
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// startSessionTopology creates a per-session Docker bridge network, starts all
// container managed nodes declared in the environment YAML with DNS aliases,
// and returns the network name to attach the workstation container to.
func (s *Service) startSessionTopology(sessionID string, envName string) (string, []string, error) {
	cfg, err := loadEnvironmentFile(envName)
	if err != nil || len(cfg.Topology.ManagedNodes) == 0 {
		return "", nil, nil
	}

	netName := "labops-net-" + sessionID
	if res := s.run("network", "create", netName); res.err != nil {
		return "", nil, fmt.Errorf("create topology network %s: %w", netName, res.err)
	}

	var started []string
	for _, node := range cfg.Topology.ManagedNodes {
		if node.Type != "" && node.Type != "container" {
			continue
		}
		img := node.Image
		if img == "" {
			img = "labops-ansible-node:latest"
		}
		alias := node.Hostname
		if alias == "" {
			alias = node.Name
		}
		cName := fmt.Sprintf("labops-node-%s-%s", sessionID, node.Name)
		args := []string{
			"run", "-d",
			"--name", cName,
			"--hostname", alias,
			"--network", netName,
			"--network-alias", alias,
			"--network-alias", node.Name,
			"--label", "com.labops.session_id=" + sessionID,
			"--label", "com.labops.role=managed-node",
			img,
		}
		if os.Getenv("CONTAINER_RUNTIME_MODE") == "sysbox" {
			args = append([]string{"run", "-d", "--runtime=sysbox-runc"}, args[2:]...)
		}
		if res := s.run(args...); res.err != nil {
			s.stopSessionTopology(sessionID)
			return "", nil, fmt.Errorf("start managed node %s: %w", cName, res.err)
		}
		started = append(started, cName)
	}
	return netName, started, nil
}

// stopSessionTopology removes all managed-node containers and the per-session
// Docker bridge network for sessionID.
func (s *Service) stopSessionTopology(sessionID string) {
	out := s.run("ps", "-aq", "--filter", "label=com.labops.session_id="+sessionID)
	if out.err == nil && strings.TrimSpace(out.stdout) != "" {
		ids := strings.Fields(out.stdout)
		args := append([]string{"rm", "-f"}, ids...)
		_ = s.run(args...)
	}
	_ = s.run("network", "rm", "labops-net-"+sessionID)
}

// generateSessionSSHKey creates an ephemeral ed25519 keypair in keyDir.
func generateSessionSSHKey(keyDir string) (privPath, pubKey string, err error) {
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return "", "", err
	}
	privPath = filepath.Join(keyDir, "id_ed25519")
	cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-N", "", "-f", privPath, "-q")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("ssh-keygen failed: %w: %s", err, string(out))
	}
	pubBytes, err := os.ReadFile(privPath + ".pub")
	if err != nil {
		return "", "", err
	}
	return privPath, strings.TrimSpace(string(pubBytes)), nil
}
