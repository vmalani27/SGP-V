# Setup Guide — LabOps

LabOps runs as a single local Go daemon (`labops`) on `http://localhost:3000` that serves the embedded Next.js UI, local content/progress APIs, lab/demo orchestration, WebSocket terminals (`/ws/terminal`), and a reverse proxy (`/git/*`) to the local Gitea container on port `3001`.

## 1. Prerequisites

| # | Requirement | Notes |
| --- | --- | --- |
| 1 | **Go 1.22+ & Node.js/npm** (or a pre-built `labops` binary) | Required to build from source via `core/build.sh` or `core/build.bat`. |
| 2 | **WSL2 with systemd (Windows) or native Linux** | On Windows, LabOps selects a WSL2 Linux distribution with `systemd` enabled. |
| 3 | **Docker Engine + Sysbox (`sysbox-runc`)** | Lab and demo containers require Docker Engine with `sysbox-runc` registered. Run `labops setup` to provision Docker CE and Sysbox in WSL2 or Linux. |
| 4 | **Hardware virtualization** | CPU virtualization (VT-x / AMD-V), at least 4 GB RAM, and 10 GB free disk space. |

## 2. Environment Variables (Optional)

LabOps works with built-in defaults and stores state under `~/.labops`. You can override runtime settings via process environment variables:

```
# HTTP server port (default :3000)
LABOPS_API_PORT=3000

# Content sync interval (default 15m)
SYNC_INTERVAL=15m

# Local content cache override (default ~/.labops/content)
LABOPS_CONTENT_DIR=~/.labops/content

# Shared secret for local orchestrator & WebSocket terminal auth (default local-dev-super-secret)
ORCHESTRATOR_SECRET=local-dev-super-secret
```

If you customize `ORCHESTRATOR_SECRET` when building the UI, set the matching `NEXT_PUBLIC_ORCHESTRATOR_SECRET` when running `npm run build` in `next-app/`.

## 3. Provisioning & Starting LabOps

```bash
# 1. Verify system prerequisites
labops doctor

# 2. Provision Docker Engine + Sysbox if needed (WSL2 or Linux)
labops setup

# 3. Start Gitea, sync content/images, and launch the daemon on :3000
labops start
```

`labops start` ensures Docker and `sysbox-runc` are ready, syncs curriculum content and managed container images, starts `labops-git-server` on host port `3001`, launches the background `_daemon` process, and opens `http://localhost:3000`.

## 4. Verification

```bash
# Check stack status and logs
labops status
labops logs

# Daemon & Docker health
curl http://localhost:3000/health
# => {"docker":"connected","server_version":"...","status":"ok"}

# Installed content bundle version
curl http://localhost:3000/api/local-content/version
# => {"version":"..."}

# Local Gitea companion (via proxy or direct)
curl -I http://localhost:3001/
```

## 5. Daily Workflow

- **UI edits** (`next-app/`): rebuild the static export (`npm --prefix next-app run build`), rebuild `core/` with `core/build.sh` or `core/build.bat` so the new `dist/` is embedded, then run `labops restart`.
- **Go changes** (`core/`): rebuild the binary and run `labops restart`.
- **Content updates** (`content-v2/`): validate with `python scripts/validate_content.py content-v2`; published content updates are picked up automatically on `SYNC_INTERVAL` or manually via `labops update`.

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| `labops start` fails on port `3000` | Stop the process occupying port `3000` or run `labops stop` to clean up stale processes. |
| `labops doctor` / `start` reports missing Sysbox | Run `labops setup` to install and register `sysbox-runc` in the target WSL2 distro or Linux host. |
| WebSocket terminal disconnects with `4001` | Ensure `ORCHESTRATOR_SECRET` on the daemon matches `NEXT_PUBLIC_ORCHESTRATOR_SECRET` compiled into the UI. |
| Empty course catalog after start | Run `labops update` to force an immediate curriculum sync from the configured CDN, or inspect `labops logs`. |
