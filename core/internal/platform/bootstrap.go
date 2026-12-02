package platform

import (
	"context"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// EnsureWSL2Provisioned verifies that Docker CE daemon (dockerd) and Sysbox are installed inside the WSL2 distro.
// If either component is missing, it automatically provisions the WSL2 environment using root privileges.
func EnsureWSL2Provisioned(wslDistro string, out io.Writer, errOut io.Writer, logf func(string, ...any)) bool {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}

	if wslDistro == "" || wslDistro == "native" {
		return true
	}

	// Require both the Sysbox binary and registration in this distro's Docker engine.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmdCheck := exec.CommandContext(ctx, "wsl.exe", "-d", wslDistro, "sh", "-c", "[ -x /usr/bin/dockerd ] && [ -x /usr/bin/docker ] && [ -x /usr/bin/sysbox-runc ] && docker info --format '{{json .Runtimes}}' | grep -q sysbox-runc")
	if cmdCheck.Run() == nil {
		return true
	}

	logf("\n[Bootstrap] Auto-provisioning WSL2 (%s) with Docker CE & Sysbox runtime...\n", wslDistro)
	logf("This initial setup may take 1-2 minutes. Please wait...\n")

	script := `set -euo pipefail
export DEBIAN_FRONTEND=noninteractive

echo "nameserver 1.1.1.1" >> /etc/resolv.conf || true
echo "nameserver 8.8.8.8" >> /etc/resolv.conf || true

apt-get update -y
apt-get install -y ca-certificates curl gnupg lsb-release jq apt-transport-https rsync kmod

install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | gpg --dearmor --yes --batch -o /etc/apt/keyrings/docker.gpg
UBUNTU_RELEASE=$(lsb_release -cs 2>/dev/null || echo "jammy")
if [ "$UBUNTU_RELEASE" != "jammy" ] && [ "$UBUNTU_RELEASE" != "focal" ]; then
  UBUNTU_RELEASE="jammy"
fi
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu ${UBUNTU_RELEASE} stable" | tee /etc/apt/sources.list.d/docker.list > /dev/null
apt-get update -y

if [ ! -x /usr/bin/dockerd ] || [ ! -x /usr/bin/docker ]; then
  echo "Installing Docker CE Engine & CLI..."
  apt-mark unhold docker-ce docker-ce-cli containerd.io 2>/dev/null || true
  apt-get install --reinstall -y docker-ce=5:27.5.1-1~ubuntu.22.04~jammy docker-ce-cli=5:27.5.1-1~ubuntu.22.04~jammy containerd.io=1.7.29-1~ubuntu.22.04~jammy docker-buildx-plugin docker-compose-plugin || apt-get install --reinstall -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  apt-mark hold docker-ce docker-ce-cli containerd.io || true
fi

if [ ! -x /usr/bin/sysbox-runc ]; then
  echo "Installing Sysbox CE runtime..."
  SYSBOX_VERSION="0.7.0"
  SYSBOX_URLS=(
    "https://downloads.nestybox.com/sysbox/releases/v${SYSBOX_VERSION}/sysbox-ce_${SYSBOX_VERSION}-0.linux_amd64.deb"
    "https://github.com/nestybox/sysbox/releases/download/v${SYSBOX_VERSION}/sysbox-ce_${SYSBOX_VERSION}.linux_amd64.deb"
    "https://github.com/nestybox/sysbox/releases/download/v${SYSBOX_VERSION}/sysbox-ce_${SYSBOX_VERSION}-0.linux_amd64.deb"
  )
  DOWNLOADED=0
  for URL in "${SYSBOX_URLS[@]}"; do
    echo "Downloading Sysbox from $URL..."
    if curl -fsSL --retry 3 --retry-delay 2 --retry-connrefused -o /tmp/sysbox-ce.deb "$URL"; then
      DOWNLOADED=1
      break
    fi
  done
  if [ "$DOWNLOADED" -eq 0 ]; then
		echo "ERROR: Failed to download Sysbox runtime from release mirrors." >&2
    exit 1
  fi
  systemctl stop docker docker.socket 2>/dev/null || service docker stop 2>/dev/null || true
  apt-get install -y /tmp/sysbox-ce.deb
  rm -f /tmp/sysbox-ce.deb
fi

echo "Registering Sysbox in Docker..."
command -v jq >/dev/null 2>&1 || { echo "ERROR: jq is required to update Docker runtime configuration." >&2; exit 1; }
mkdir -p /etc/docker
if [ -f /etc/docker/daemon.json ]; then
	jq '.runtimes = ((.runtimes // {}) + {"sysbox-runc":{"path":"/usr/bin/sysbox-runc"}})' /etc/docker/daemon.json > /etc/docker/daemon.json.tmp
	mv /etc/docker/daemon.json.tmp /etc/docker/daemon.json
else
	printf '{"runtimes":{"sysbox-runc":{"path":"/usr/bin/sysbox-runc"}}}\n' > /etc/docker/daemon.json
fi

systemctl daemon-reload 2>/dev/null || true
systemctl enable --now sysbox 2>/dev/null || service sysbox start 2>/dev/null || true
systemctl restart docker 2>/dev/null || service docker restart 2>/dev/null || true
systemctl enable --now docker 2>/dev/null || service docker start 2>/dev/null || true
`

	cleanScript := strings.ReplaceAll(script, "\r\n", "\n")
	cmd := exec.Command("wsl.exe", "-d", wslDistro, "-u", "root", "bash")
	cmd.Stdin = strings.NewReader(cleanScript)
	cmd.Stdout = out
	cmd.Stderr = errOut
	err := cmd.Run()
	if err != nil {
		logf("Warning: WSL2 auto-bootstrap encountered an issue: %v\n", err)
		return false
	}

	logf("WSL2 environment auto-provisioned successfully!\n")
	return true
}

// EnsureNativeLinuxProvisioned verifies and auto-provisions Docker CE & Sysbox CE on Native Linux if needed.
func EnsureNativeLinuxProvisioned(out io.Writer, errOut io.Writer, logf func(string, ...any)) bool {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}

	if runtime.GOOS != "linux" {
		return true
	}

	// 1. Try starting existing docker daemon first
	ctx1, cancel1 := context.WithTimeout(context.Background(), 5*time.Second)
	_ = exec.CommandContext(ctx1, "systemctl", "start", "docker").Run()
	cancel1()

	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	_ = exec.CommandContext(ctx2, "service", "docker", "start").Run()
	cancel2()

	// Fast check requires Sysbox to be registered in the Docker daemon, not just installed.
	cmdCheck := exec.Command("sh", "-c", "[ -x /usr/bin/dockerd ] && [ -x /usr/bin/docker ] && [ -x /usr/bin/sysbox-runc ] && docker info --format '{{json .Runtimes}}' | grep -q sysbox-runc")
	if cmdCheck.Run() == nil {
		return true
	}

	logf("\n[Bootstrap] Auto-provisioning Native Linux with Docker CE & Sysbox runtime...\n")
	logf("This initial setup may take 1-2 minutes. Please wait...\n")

	script := `set -euo pipefail
export DEBIAN_FRONTEND=noninteractive

if [ "$(id -u)" -ne 0 ]; then
  SUDO="sudo"
  CALLING_USER="$(id -un)"
else
  SUDO=""
  CALLING_USER="${SUDO_USER:-}"
fi

$SUDO apt-get update -y || true
$SUDO apt-get install -y ca-certificates curl gnupg lsb-release jq apt-transport-https rsync kmod acl "linux-headers-$(uname -r)" || $SUDO apt-get install -y ca-certificates curl gnupg lsb-release jq apt-transport-https rsync kmod acl || true

$SUDO install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | $SUDO gpg --dearmor --yes --batch -o /etc/apt/keyrings/docker.gpg || true
UBUNTU_RELEASE=$(lsb_release -cs 2>/dev/null || echo "jammy")
if [ "$UBUNTU_RELEASE" != "jammy" ] && [ "$UBUNTU_RELEASE" != "focal" ]; then
  UBUNTU_RELEASE="jammy"
fi
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu ${UBUNTU_RELEASE} stable" | $SUDO tee /etc/apt/sources.list.d/docker.list > /dev/null
$SUDO apt-get update -y || true

if [ ! -x /usr/bin/dockerd ] || [ ! -x /usr/bin/docker ]; then
  echo "Installing Docker CE Engine & CLI..."
  $SUDO apt-mark unhold docker-ce docker-ce-cli containerd.io 2>/dev/null || true
  $SUDO apt-get install --reinstall -y docker-ce=5:27.5.1-1~ubuntu.22.04~jammy docker-ce-cli=5:27.5.1-1~ubuntu.22.04~jammy containerd.io=1.7.29-1~ubuntu.22.04~jammy docker-buildx-plugin docker-compose-plugin || $SUDO apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  $SUDO apt-mark hold docker-ce docker-ce-cli containerd.io || true
fi

if [ ! -x /usr/bin/sysbox-runc ]; then
  echo "Installing Sysbox CE runtime..."
  SYSBOX_VERSION="0.7.0"
  SYSBOX_URLS=(
    "https://downloads.nestybox.com/sysbox/releases/v${SYSBOX_VERSION}/sysbox-ce_${SYSBOX_VERSION}-0.linux_amd64.deb"
    "https://github.com/nestybox/sysbox/releases/download/v${SYSBOX_VERSION}/sysbox-ce_${SYSBOX_VERSION}.linux_amd64.deb"
    "https://github.com/nestybox/sysbox/releases/download/v${SYSBOX_VERSION}/sysbox-ce_${SYSBOX_VERSION}-0.linux_amd64.deb"
  )
  DOWNLOADED=0
  for URL in "${SYSBOX_URLS[@]}"; do
    echo "Downloading Sysbox from $URL..."
    if curl -fsSL --retry 3 --retry-delay 2 --retry-connrefused -o /tmp/sysbox-ce.deb "$URL"; then
      DOWNLOADED=1
      break
    fi
  done
  if [ "$DOWNLOADED" -eq 0 ]; then
    echo "ERROR: Failed to download Sysbox runtime from release mirrors." >&2
    exit 1
  fi
  $SUDO systemctl stop docker docker.socket 2>/dev/null || $SUDO service docker stop 2>/dev/null || true
  $SUDO apt-get install -y /tmp/sysbox-ce.deb
  rm -f /tmp/sysbox-ce.deb
fi

echo "Registering Sysbox in Docker..."
command -v jq >/dev/null 2>&1 || { echo "ERROR: jq is required to update Docker runtime configuration." >&2; exit 1; }
$SUDO mkdir -p /etc/docker
if [ -f /etc/docker/daemon.json ]; then
	jq '.runtimes = ((.runtimes // {}) + {"sysbox-runc":{"path":"/usr/bin/sysbox-runc"}})' /etc/docker/daemon.json > /tmp/daemon.json
	$SUDO install -m 0644 /tmp/daemon.json /etc/docker/daemon.json
	rm -f /tmp/daemon.json
else
	printf '{"runtimes":{"sysbox-runc":{"path":"/usr/bin/sysbox-runc"}}}\n' | $SUDO tee /etc/docker/daemon.json >/dev/null
fi

$SUDO systemctl daemon-reload 2>/dev/null || true
$SUDO systemctl enable --now sysbox 2>/dev/null || $SUDO service sysbox start 2>/dev/null || true
$SUDO systemctl enable sysbox 2>/dev/null || true
$SUDO systemctl restart docker 2>/dev/null || $SUDO service docker restart 2>/dev/null || true
$SUDO systemctl enable --now docker 2>/dev/null || $SUDO service docker start 2>/dev/null || true

if [ -n "$CALLING_USER" ] && [ "$CALLING_USER" != "root" ]; then
  $SUDO groupadd -f docker 2>/dev/null || true
  $SUDO usermod -aG docker "$CALLING_USER" 2>/dev/null || true
  for i in 1 2 3 4 5; do
    if [ -S /var/run/docker.sock ]; then
      if command -v setfacl >/dev/null 2>&1; then
        $SUDO setfacl -m "u:${CALLING_USER}:rw" /var/run/docker.sock 2>/dev/null || true
      fi
      break
    fi
    sleep 1
  done
fi
`

	cleanScript := strings.ReplaceAll(script, "\r\n", "\n")
	cmd := exec.Command("bash", "-c", cleanScript)
	cmd.Stdout = out
	cmd.Stderr = errOut
	err := cmd.Run()
	if err != nil {
		logf("Warning: Native Linux auto-bootstrap encountered an issue: %v\n", err)
		return false
	}

	logf("Native Linux environment auto-provisioned successfully!\n")
	return true
}
