package orchestrator

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"labops/internal/dockerx"
)

var imageAliases = map[string]string{
	"docker-build":            "labops-docker-build:latest",
	"docker":                  "labops-docker:latest",
	"ubuntu":                  "labops-ubuntu:latest",
	"centos":                  "labops-centos:latest",
	"centos-basic":            "labops-centos:latest",
	"linux-basic":             "labops-ubuntu:latest",
	"linux-fundamentals":      "labops-centos:latest",
	"docker-basic":            "labops-docker:latest",
	"docker-fundamentals":     "labops-docker-fundamentals:latest",
	"git":                     "labops-git-fundamentals:latest",
	"git-basic":               "labops-git-fundamentals:latest",
	"git-fundamentals":        "labops-git-fundamentals:latest",
	"labops-git-fundamentals": "labops-git-fundamentals:latest",
	"ansible":                 "sysbox-phase0-ws:rocky9",
	"ansible-automation":      "sysbox-phase0-ws:rocky9",
}

type containerInfo struct {
	ID       string
	Name     string
	Status   string
	Image    string
	Created  string
	Labels   map[string]string
	IP       string
	Running  bool
	Networks []string
}

type dockerInspect struct {
	ID      string `json:"Id"`
	Name    string `json:"Name"`
	Created string `json:"Created"`
	State   struct {
		Running bool   `json:"Running"`
		Status  string `json:"Status"`
	} `json:"State"`
	Config struct {
		Image  string            `json:"Image"`
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	NetworkSettings struct {
		IPAddress string `json:"IPAddress"`
		Networks  map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

type imageInspect struct {
	ID          string   `json:"Id"`
	RepoDigests []string `json:"RepoDigests"`
	Size        int64    `json:"Size"`
	Created     string   `json:"Created"`
	RepoTags    []string `json:"RepoTags"`
}

type cliResult struct {
	stdout string
	stderr string
	err    error
	code   int
}

func (s *Service) run(args ...string) cliResult {
	stdout, stderr, err := s.cliRunner(args...)
	code := 0
	if err != nil {
		code = -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		}
	}
	return cliResult{stdout: strings.TrimSpace(stdout), stderr: strings.TrimSpace(stderr), err: err, code: code}
}

func (s *Service) defaultRunner(args ...string) (string, string, error) {
	return dockerx.RunCmd(s.cfg.WSLDistro, args...)
}

func shortID(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

func (s *Service) inspectContainer(name string) (containerInfo, error) {
	result := s.run("container", "inspect", "--format", "{{json .}}", name)
	if result.err != nil {
		return containerInfo{}, fmt.Errorf("container '%s' not found", name)
	}
	var raw dockerInspect
	if err := json.Unmarshal([]byte(result.stdout), &raw); err != nil {
		return containerInfo{}, fmt.Errorf("inspect container '%s': %v", name, err)
	}
	info := containerInfo{
		ID:      shortID(raw.ID),
		Name:    strings.TrimPrefix(raw.Name, "/"),
		Status:  raw.State.Status,
		Image:   raw.Config.Image,
		Created: raw.Created,
		Labels:  raw.Config.Labels,
		IP:      raw.NetworkSettings.IPAddress,
		Running: raw.State.Running || raw.State.Status == "running",
	}
	for netName, net := range raw.NetworkSettings.Networks {
		info.Networks = append(info.Networks, netName)
		if info.IP == "" && net.IPAddress != "" {
			info.IP = net.IPAddress
		}
	}
	if info.Labels == nil {
		info.Labels = map[string]string{}
	}
	return info, nil
}

func (s *Service) listContainers(prefix string) ([]containerInfo, error) {
	result := s.run("ps", "-a", "--filter", "name="+prefix, "--format", "{{.Names}}")
	if result.err != nil {
		return nil, result.err
	}
	var infos []containerInfo
	for _, line := range strings.Split(result.stdout, "\n") {
		name := strings.TrimSpace(line)
		if name == "" || !strings.HasPrefix(name, prefix+"-") {
			continue
		}
		info, err := s.inspectContainer(name)
		if err == nil {
			infos = append(infos, info)
		}
	}
	return infos, nil
}

func (s *Service) containersByLabels(labels map[string]string) ([]containerInfo, error) {
	labAll, _ := s.listContainers(s.cfg.LabPrefix)
	demoAll, _ := s.listContainers(s.cfg.DemoPrefix)
	all := append(labAll, demoAll...)
	var matched []containerInfo
	for _, info := range all {
		ok := true
		for key, value := range labels {
			if info.Labels[key] != value {
				ok = false
				break
			}
		}
		if ok {
			matched = append(matched, info)
		}
	}
	return matched, nil
}

func (s *Service) runningByLabels(labels map[string]string) (containerInfo, bool) {
	matched, _ := s.containersByLabels(labels)
	var newest *containerInfo
	for i := range matched {
		if !matched[i].Running {
			continue
		}
		if newest == nil || matched[i].Created > newest.Created {
			item := matched[i]
			newest = &item
		}
	}
	if newest == nil {
		return containerInfo{}, false
	}
	return *newest, true
}

func splitImageRef(ref string) (string, string) {
	if idx := strings.LastIndex(ref, ":"); idx > strings.LastIndex(ref, "/") {
		return ref[:idx], ref[idx+1:]
	}
	return ref, ""
}

func (s *Service) canonicalECRRef(normalized string) string {
	mapping := map[string]string{
		"labops-ubuntu:latest":              "labops-ubuntu",
		"labops-centos:latest":              "labops-centos",
		"labops-docker:latest":              "labops-docker",
		"labops-docker-fundamentals:latest": "labops-docker-fundamentals",
		"labops-docker-build:latest":        "labops-docker-build",
		"labops-git-fundamentals:latest":    "labops-git-fundamentals",
	}
	base, ok := mapping[normalized]
	if !ok {
		return ""
	}
	tag := s.cfg.Channel
	if idx := strings.Index(tag, "preview-"); idx == 0 {
		tag = strings.TrimPrefix(tag, "preview-")
	}
	return strings.TrimRight(s.cfg.Registry, "/") + "/" + base + ":" + tag
}

func resolveImageFromEnv(name string) string {
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return ""
	}
	baseDir := os.Getenv("CONTENT_LOCAL_DIR")
	if baseDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			baseDir = filepath.Join(home, ".labops", "content")
		}
	}
	if baseDir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(baseDir, "data", "environments", name+".yaml"))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join(baseDir, "environments", name+".yaml"))
		if err != nil {
			return ""
		}
	}
	var envCfg struct {
		BaseImage string `yaml:"base_image"`
	}
	if err := yaml.Unmarshal(raw, &envCfg); err != nil {
		return ""
	}
	return strings.TrimSpace(envCfg.BaseImage)
}

func resolveImage(image, moduleID, courseID string) string {
	if image != "" {
		if envImg := resolveImageFromEnv(image); envImg != "" {
			return envImg
		}
		if alias, ok := imageAliases[image]; ok {
			return alias
		}
		return image
	}
	if envImg := resolveImageFromEnv(moduleID); envImg != "" {
		return envImg
	}
	if envImg := resolveImageFromEnv(courseID); envImg != "" {
		return envImg
	}
	if moduleID != "" {
		if moduleID == "building-images" || moduleID == "docker-build" {
			return "labops-docker-build:latest"
		}
		if strings.Contains(moduleID, "git") {
			return "labops-git-fundamentals:latest"
		}
		if strings.Contains(moduleID, "docker") || strings.Contains(moduleID, "container") {
			return "labops-docker-fundamentals:latest"
		}
	}
	if courseID != "" {
		if strings.Contains(courseID, "linux") || strings.Contains(courseID, "centos") {
			return "labops-centos:latest"
		}
		if strings.Contains(courseID, "git") {
			return "labops-git-fundamentals:latest"
		}
		if strings.Contains(courseID, "docker") {
			return "labops-docker-fundamentals:latest"
		}
	}
	return "labops-docker-fundamentals:latest"
}

func (s *Service) imageExists(image string) bool {
	return s.run("image", "inspect", image).err == nil
}

func (s *Service) ensureImage(image string) (string, error) {
	normalized := resolveImage(image, "", "")
	if s.imageExists(normalized) {
		return normalized, nil
	}
	if image != "" && image != normalized && s.imageExists(image) {
		return image, nil
	}
	remote := s.canonicalECRRef(normalized)
	if remote == "" {
		remote = image
	}
	if remote == "" {
		return "", fmt.Errorf("image '%s' is not present locally and has no registry reference", image)
	}
	pull := s.run("pull", remote)
	if pull.err != nil {
		return "", fmt.Errorf("image '%s' (resolved to '%s') was not found locally, and on-demand pull from '%s' failed: %s", image, normalized, remote, strings.TrimSpace(pull.stdout+pull.stderr))
	}
	if normalized != remote {
		if tag := s.run("image", "tag", remote, normalized); tag.err != nil {
			return "", fmt.Errorf("tag pulled image as '%s': %s", normalized, tag.stderr)
		}
	}
	return normalized, nil
}

func (s *Service) networkExists(name string) bool {
	if name == "" {
		return false
	}
	return s.run("network", "inspect", name).err == nil
}

func (s *Service) runContainer(image, name string, labels map[string]string) (containerInfo, error) {
	args := []string{"run", "-d", "--runtime", "sysbox-runc", "--name", name, "--hostname", name}
	for _, key := range []string{labelUserID, labelCourseID, labelLabID, labelDemoID} {
		if value, ok := labels[key]; ok && value != "" {
			args = append(args, "--label", key+"="+value)
		}
	}
	if s.networkExists(s.cfg.Network) {
		args = append(args, "--network", s.cfg.Network)
	}
	args = append(args, image)
	result := s.run(args...)
	if result.err != nil {
		return containerInfo{}, fmt.Errorf("failed to start container: %s", strings.TrimSpace(result.stdout+result.stderr))
	}
	return s.inspectContainer(name)
}

func (s *Service) stopContainer(name string) error {
	result := s.run("stop", "-t", "10", name)
	if result.err != nil {
		return fmt.Errorf("failed to stop container '%s': %s", name, result.stderr)
	}
	return nil
}

func (s *Service) startContainer(name string) error {
	result := s.run("start", name)
	if result.err != nil {
		return fmt.Errorf("failed to resume container '%s': %s", name, result.stderr)
	}
	return nil
}

func (s *Service) removeContainer(name string) error {
	result := s.run("rm", "-f", "-v", name)
	if result.err != nil {
		return fmt.Errorf("failed to remove container '%s': %s", name, result.stderr)
	}
	return nil
}

func (s *Service) exec(name, user string, args ...string) (int, string, error) {
	info, err := s.inspectContainer(name)
	if err != nil {
		return -1, "", err
	}
	if !info.Running {
		return -1, "", fmt.Errorf("Cannot exec into container '%s': it is in state '%s', not 'running'", name, info.Status)
	}

	base := []string{"exec"}
	if user != "" && user != "root" {
		if len(args) >= 2 && args[0] == "/bin/bash" && args[1] == "-c" {
			sudoArgs := append([]string{"exec", name, "sudo", "-u", user, "/bin/bash", "-c"}, args[2:]...)
			result := s.run(sudoArgs...)
			if result.code == 127 && strings.Contains(result.stdout+result.stderr, "sudo") {
				fallback := append([]string{"exec", "-u", user, name}, args...)
				result = s.run(fallback...)
			}
			return result.code, combineOutput(result.stdout, result.stderr), result.err
		}
		base = append(base, "-u", user, name)
	} else {
		base = append(base, name)
	}
	base = append(base, args...)
	result := s.run(base...)
	return result.code, combineOutput(result.stdout, result.stderr), result.err
}

func combineOutput(stdout, stderr string) string {
	stdout = strings.TrimSpace(stdout)
	stderr = strings.TrimSpace(stderr)
	if stdout == "" {
		return stderr
	}
	if stderr == "" {
		return stdout
	}
	return stdout + "\n" + stderr
}

func (s *Service) execScript(name, user, script string) (int, string, error) {
	return s.exec(name, user, "/bin/bash", "-c", script)
}

func (s *Service) waitForDocker(name string) error {
	for attempt := 0; attempt < 300; attempt++ {
		code, _, err := s.exec(name, "root", "docker", "info")
		if err == nil && code == 0 {
			return nil
		}
		sleep(1)
	}
	return fmt.Errorf("Docker daemon not ready in '%s' within 300s", name)
}

func sleep(seconds int) {
	time.Sleep(time.Duration(seconds) * time.Second)
}

func timeSleepMillis(milliseconds int) {
	time.Sleep(time.Duration(milliseconds) * time.Millisecond)
}

func (s *Service) prePullImages(name string, images []string) error {
	for _, image := range images {
		code, output, err := s.exec(name, "root", "docker", "pull", image)
		if err != nil || code != 0 {
			return fmt.Errorf("failed to pre-pull image '%s' in '%s': %s", image, name, output)
		}
	}
	return nil
}

func labNumber(labID string) (int, error) {
	if !strings.HasPrefix(labID, "lab-") {
		return 0, fmt.Errorf("Invalid lab_id format: '%s'. Expected 'lab-N'.", labID)
	}
	value, err := strconv.Atoi(strings.TrimPrefix(labID, "lab-"))
	if err != nil {
		return 0, fmt.Errorf("Invalid lab_id format: '%s'. Expected 'lab-N' where N is a number.", labID)
	}
	return value, nil
}

func (s *Service) activateLab(name string, number int) error {
	src := fmt.Sprintf("/usr/local/labs/%d", number)
	code, _, err := s.execScript(name, "root", "test -d "+src)
	if err == nil && code == 0 {
		commands := []string{
			"mkdir -p /usr/local/checks",
			fmt.Sprintf("ln -sf %s/instructions.md /home/student/instructions.md", src),
			fmt.Sprintf("ln -sf %s/validator.sh /usr/local/checks/validator.sh", src),
			fmt.Sprintf("ln -sf %s/expected.json /usr/local/checks/expected.json", src),
			fmt.Sprintf("ln -sf %s/reset.sh /usr/local/checks/reset.sh", src),
		}
		for _, command := range commands {
			code, output, execErr := s.execScript(name, "root", command)
			if execErr != nil || code != 0 {
				return fmt.Errorf("Failed to activate lab %d: %s", number, output)
			}
		}
	}
	return nil
}

var portPattern = regexp.MustCompile(`:(\d+)->`)

func (s *Service) portOpen(name string, port int) bool {
	script := fmt.Sprintf("timeout 1 bash -c '</dev/tcp/127.0.0.1/%d'", port)
	code, _, err := s.execScript(name, "root", script)
	return err == nil && code == 0
}

func (s *Service) innerPublishedPorts(name string) []int {
	code, output, err := s.exec(name, "root", "docker", "ps", "--format", "{{.Ports}}")
	if err != nil || code != 0 {
		return nil
	}
	var ports []int
	for _, match := range portPattern.FindAllStringSubmatch(output, -1) {
		if value, err := strconv.Atoi(match[1]); err == nil && value >= 1 && value <= 65535 {
			ports = append(ports, value)
		}
	}
	return ports
}

func (s *Service) openCandidatePorts(name string, ports []int) []int {
	if len(ports) == 0 {
		return nil
	}
	parts := make([]string, 0, len(ports))
	for _, port := range ports {
		if port >= 1 && port <= 65535 {
			parts = append(parts, strconv.Itoa(port))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	script := "for p in " + strings.Join(parts, " ") + "; do (timeout 1 bash -c \"</dev/tcp/127.0.0.1/$p\") 2>/dev/null && echo $p; done; true"
	_, output, _ := s.execScript(name, "root", script)
	var open []int
	for _, field := range strings.Fields(output) {
		if value, err := strconv.Atoi(field); err == nil && value >= 1 && value <= 65535 {
			open = append(open, value)
		}
	}
	return open
}

func (s *Service) listeningPorts(name string) []int {
	published := s.innerPublishedPorts(name)
	candidate := map[int]bool{}
	for _, port := range []int{80, 443, 3000, 3001, 4000, 5000, 5173, 8000, 8080, 8081, 8888, 9000, 9090, 9091} {
		candidate[port] = true
	}
	code, output, err := s.exec(name, "root", "cat", "/proc/net/tcp", "/proc/net/tcp6")
	if err == nil && code == 0 {
		for _, line := range strings.Split(output, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 4 || fields[3] != "0A" {
				continue
			}
			parts := strings.Split(fields[1], ":")
			if len(parts) != 2 {
				continue
			}
			if value, err := strconv.ParseInt(parts[1], 16, 32); err == nil {
				port := int(value)
				if port >= 1 && port <= 65535 && port != 22 && port != 2375 && port != 2376 && port != 12000 {
					candidate[port] = true
				}
			}
		}
	}
	open := append([]int(nil), published...)
	seen := map[int]bool{}
	for _, port := range open {
		seen[port] = true
	}
	var toProbe []int
	for port := range candidate {
		if !seen[port] {
			toProbe = append(toProbe, port)
		}
	}
	if len(toProbe) > 0 {
		open = append(open, s.openCandidatePorts(name, uniqueSorted(toProbe))...)
	}
	return uniqueSorted(open)
}

func uniqueSorted(values []int) []int {
	seen := map[int]bool{}
	result := []int{}
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	for i := 1; i < len(result); i++ {
		for j := i; j > 0 && result[j] < result[j-1]; j-- {
			result[j], result[j-1] = result[j-1], result[j]
		}
	}
	return result
}
