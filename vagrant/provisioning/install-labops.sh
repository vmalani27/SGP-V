#!/usr/bin/env bash
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive

LABOPS_MODE="${LABOPS_MODE:-prod}"
LABOPS_INSTALL_URL="${LABOPS_INSTALL_URL:-https://d37f3tb4gwcvf6.cloudfront.net/install.sh}"
LABOPS_CHANNEL="${LABOPS_CHANNEL:-beta}"
CDN_URL="${CDN_URL:-https://d14gsrjbqa9k9d.cloudfront.net}"
SERVICE_FILE="/etc/systemd/system/labops.service"
BIN_PATH="/usr/local/bin/labops"

if [ "$LABOPS_MODE" = "local" ]; then
  GO_VERSION="1.22.12"
  GO_ARCH="$(dpkg --print-architecture)"
  CORE_DIR="/opt/sgp/core"
  BUILD_ROOT="/home/vagrant/labops-build"

  case "$GO_ARCH" in
    amd64|arm64) ;;
    *) echo "Unsupported Go architecture: $GO_ARCH" >&2; exit 1 ;;
  esac

  echo "==> [local] Installing Go ${GO_VERSION} and Node.js 20 build tools..."
  apt-get update -y
  apt-get install -y ca-certificates curl xz-utils rsync

  if [ ! -x /usr/local/go/bin/go ] || ! /usr/local/go/bin/go version | grep -q "go${GO_VERSION}"; then
    rm -rf /usr/local/go
    curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz" -o /tmp/go.tar.gz
    tar -C /usr/local -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
  fi

  if ! command -v node >/dev/null 2>&1 || ! node --version | grep -q '^v20\.'; then
    curl -fsSL https://deb.nodesource.com/setup_20.x | bash -
    apt-get install -y nodejs
  fi

  if [ ! -f "$CORE_DIR/main.go" ] || [ ! -f "$CORE_DIR/build.sh" ]; then
    echo "LabOps Core source not found at $CORE_DIR" >&2
    exit 1
  fi

  echo "==> [local] Building Linux LabOps binary + embedded UI (channel=${LABOPS_CHANNEL}, cdn=${CDN_URL})..."
  sudo -u vagrant mkdir -p "$BUILD_ROOT/core" "$BUILD_ROOT/next-app"
  sudo -u vagrant rsync -a --delete "$CORE_DIR/" "$BUILD_ROOT/core/"
  sudo -u vagrant rsync -a --delete \
    --exclude=node_modules --exclude=.next --exclude=out \
    /opt/sgp/next-app/ "$BUILD_ROOT/next-app/"
  sudo -u vagrant env \
    PATH="/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin" \
    CDN_URL="$CDN_URL" \
    bash -c "cd '$BUILD_ROOT/core' && bash ./build.sh '$LABOPS_CHANNEL'"
  install -m 0755 "$BUILD_ROOT/core/labops" "$BIN_PATH"
else
  echo "==> [prod] Running production installer as non-root user 'vagrant': ${LABOPS_INSTALL_URL}"
  apt-get update -y
  apt-get install -y ca-certificates curl

  # Run the exact student curl|bash flow without preinstalled Docker/Sysbox.
  # LABOPS_API_PORT=0.0.0.0:3000 allows Vagrant host port forwarding (localhost:3000 -> guest:3000).
  sudo -u vagrant -H env \
    LABOPS_API_PORT="0.0.0.0:3000" \
    bash -c 'curl -fsSL "$1" | bash' _ "$LABOPS_INSTALL_URL"

  if [ -x /home/vagrant/.local/bin/labops ]; then
    ln -sf /home/vagrant/.local/bin/labops "$BIN_PATH"
  elif [ ! -x "$BIN_PATH" ]; then
    echo "Error: labops binary not found after installer finished." >&2
    exit 1
  fi
fi

echo "==> Installing systemd unit (${SERVICE_FILE})..."
cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=LabOps Core application
After=network-online.target docker.service
Wants=network-online.target
Requires=docker.service

[Service]
Type=oneshot
User=vagrant
Group=docker
Environment=HOME=/home/vagrant
Environment=LABOPS_API_PORT=0.0.0.0:3000
WorkingDirectory=/home/vagrant
ExecStart=${BIN_PATH} start
ExecStop=${BIN_PATH} stop
RemainAfterExit=yes
TimeoutStartSec=0
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable labops.service

if [ "$LABOPS_MODE" = "local" ]; then
  systemctl restart labops.service
fi

echo "==> Waiting for http://127.0.0.1:3000/health..."
for i in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:3000/health >/dev/null 2>&1; then
    break
  fi
  sleep 2
done
curl -fsS http://127.0.0.1:3000/health
echo ""
echo "==> LabOps Core is available at http://localhost:3000 (mode=${LABOPS_MODE})"
