# Development Guide

This document covers local setup, building the Next.js static UI and native Go `labops` binary, running the LabOps stack, choosing the right CDN/channel for local builds, AWS dev/beta bucket details, and the repository script inventory.

## 1. Architecture Overview

LabOps runs as a single native Go daemon (`labops`) bound to `127.0.0.1:3000` that embeds the static Next.js export (`next-app/out/`) and serves all local HTTP and WebSocket routes. Docker Engine (with `sysbox-runc`) runs isolated student lab/demo containers and the local Gitea companion (`labops-git-server` on host port `3001`).

| Package | Responsibility |
| --- | --- |
| `core/internal/daemon` | Composition root — starts the HTTP server on `127.0.0.1:3000`, content sync loop, PID file, and `1h` / `2 MB` log rotation. |
| `core/internal/server` | HTTP mux, localhost CORS, embedded static UI serving, `/api/local-content/*`, `/api/user/*`, and `/git/*` reverse proxy. |
| `core/internal/orchestrator` | Native container lifecycle, exec/validation, batched open-port probing, HTTP port proxying, TTL sweepers, and WebSocket PTY terminal bridging. |
| `core/internal/content` | CDN syncer (polls `<cdn>/releases/<channel>.json` with `latest.json` fallback, verifies SHA-256, extracts to `~/.labops/content`) and read-only store. |
| `core/internal/userstate` | Local file-locked JSON progress store (`~/.labops/user_state.json`). |
| `core/internal/ui` | `//go:embed all:dist` handler serving the static Next.js export copied into `core/internal/ui/dist/`. |
| `core/internal/platform` & `dockerx` | OS/WSL2 detection, Docker CLI execution, WSL2 `Seccomp_filters`, and `sysbox-runc` enforcement. |

## 2. Prerequisites & Local Stack Setup

1. Install **Go 1.22+** and **Node.js 20+ / npm**, ensuring both toolchains are on `PATH`.
2. Ensure **Docker Engine** with **`sysbox-runc`** is available (inside a WSL2 distro with `systemd` on Windows, or natively on Linux).
3. On first-time machine setup, verify prerequisites and provision Docker CE / Sysbox if missing:

```bash
labops doctor
labops setup
```

4. Start, inspect, restart, and stop the local LabOps stack:

```bash
labops start     # Preloads images, starts labops-git-server (:3001) & daemon (127.0.0.1:3000)
labops status    # Shows Gitea + Core Server & UI status and PID
labops logs      # Prints ~/.labops/daemon.log
labops restart   # Restarts the daemon (run after rebuilding the binary or UI)
labops stop      # Stops the daemon cleanly
```

On WSL2, always run the compiled Linux `labops` binary from a Linux ext4 filesystem path (for example `~/.local/bin/labops`, optionally symlinked from the workspace) rather than executing the Go ELF directly from `/mnt/<drive>/...`.

## 3. Compiling the Next.js UI & Building the `labops` Binary Locally

### Option A: Automated build scripts (`core/build.sh` / `core/build.bat`)

Both build scripts compile `next-app/` to `next-app/out/`, copy the export into `core/internal/ui/dist/`, and compile the Go binary with `-ldflags` injecting `main.defaultChannel`, `main.defaultRegistry`, and `main.defaultCDNURL`:

```bash
# Linux / WSL2 / macOS
CDN_URL="https://d14gsrjbqa9k9d.cloudfront.net" ./core/build.sh beta
./core/build.sh all beta   # Cross-compile linux/amd64, darwin/amd64, windows/amd64
```

```powershell
# Windows (PowerShell)
$env:CDN_URL = "https://d14gsrjbqa9k9d.cloudfront.net"
.\core\build.bat beta
.\core\build.bat all beta
```

> Only the placeholder `core/internal/ui/dist/index.html` is tracked in git. Restore clean tracked state after a local build if needed with `git checkout -- core/internal/ui/dist/` and delete untracked build artifacts before committing.

### Option B: Manual Frontend + Go Build Steps

1. Compile the static Next.js frontend export:

```bash
npm --prefix next-app ci
npm --prefix next-app run build   # Outputs static site to next-app/out/
```

For fast UI-only iteration against an already running Go daemon on `127.0.0.1:3000`, you can also run `npm --prefix next-app run dev` or lint with `npm --prefix next-app run lint`.

2. Embed `next-app/out/` into `core/internal/ui/dist/` and compile the Go binary cleanly:

```powershell
# PowerShell: embed next-app/out, cross-compile Linux amd64 binary, then restore placeholder index.html
try {
  Remove-Item -Recurse -Force core\internal\ui\dist\* -ErrorAction SilentlyContinue
  Copy-Item -Recurse -Force next-app\out\* core\internal\ui\dist\
  $env:CGO_ENABLED = '0'; $env:GOOS = 'linux'; $env:GOARCH = 'amd64'
  go -C core build `
    -ldflags="-s -w -X main.defaultChannel=beta -X main.defaultRegistry=public.ecr.aws/i9t1l0m7 -X main.defaultCDNURL=https://d14gsrjbqa9k9d.cloudfront.net" `
    -trimpath -o labops-linux-amd64 .
} finally {
  Remove-Item -Recurse -Force core\internal\ui\dist\* -ErrorAction SilentlyContinue
  git checkout -- core/internal/ui/dist/index.html
}
```

For Go-only edits where the UI in `next-app/` did not change, you only need to keep the current `next-app/out/` embedded during `go build`, move/install the binary, and run `labops restart`.

## 4. Choosing the Channel & CDN URL for Local Builds

`core` fetches `<cdn>/releases/<channel>.json` (with `<cdn>/latest.json` fallback) for curriculum bundles and managed image manifests. Pick your `-ldflags` channel and CDN based on what you are working on:

- **Working on local changes with no branch preview deployed (default local baseline)**:
  Bind the `dev` release branch's published channel and CDN (**Beta CDN**, published by `.github/workflows/publish-beta.yml` from the `dev` branch):
  - `main.defaultChannel`: `beta`
  - `main.defaultCDNURL`: `https://d14gsrjbqa9k9d.cloudfront.net`
  - `main.defaultRegistry`: `public.ecr.aws/i9t1l0m7`

> Note: `core/build.sh` and `core/build.bat` default to channel `dev` and `https://d3rqfqpemi0u1s.cloudfront.net` if passed no arguments. That CloudFront distribution serves `/previews/<slug>/` paths rather than a root `latest.json` or `releases/dev.json`, so explicitly pass channel `beta` and `CDN_URL=https://d14gsrjbqa9k9d.cloudfront.net` when working against the `dev` branch release.

- **Working on bug fixes for a branch that already has a CI preview deployment** (`feature/*`, `fix/*`, `preview/*`):
  Bind that existing branch preview's slug (`preview-<slug>`) and isolated preview CDN prefix on the Dev CloudFront distribution (for example, branch `fix/audit-remediation` has slug `fix-audit-remediation`):
  - `main.defaultChannel`: `preview-fix-audit-remediation`
  - `main.defaultCDNURL`: `https://d3rqfqpemi0u1s.cloudfront.net/previews/fix-audit-remediation`
  - `main.defaultRegistry`: `public.ecr.aws/i9t1l0m7`

Compile-time defaults can also be overridden at runtime without rebuilding via `--channel` / `LABOPS_CHANNEL`, `CDN_URL`, and `ECR_PUBLIC_REGISTRY`.

## 5. AWS S3 Buckets & CloudFront Distributions (Dev & Beta)

Details below reflect AWS account `586177432842` (`ap-south-1`):

| Environment | Workflow / Branch | S3 Bucket (`ap-south-1`) | CloudFront Dist ID | CDN Base URL | Bucket Paths & Release Channel |
| --- | --- | --- | --- | --- | --- |
| **Dev (Branch Previews)** | `publish-dev-preview.yml` (`feature/*`, `fix/*`, `preview/*`) | `content-dev-586177432842-ap-south-1-an` | `EGYXOZ0SBPHYU` | `https://d3rqfqpemi0u1s.cloudfront.net` | Stores branch previews under `previews/<slug>/` (e.g., `previews/fix-audit-remediation/` with `latest.json`, `catalog.json`, `published/`, `releases/`, `downloads/`, `assets/`, `index.html`, `install.sh`). Channel: `preview-<slug>`, CDN: `https://d3rqfqpemi0u1s.cloudfront.net/previews/<slug>`. |
| **Beta (`dev` Branch Releases)** | `publish-beta.yml` (`dev` branch) | `content-beta-586177432842-ap-south-1-an` | `E3URBAJHRZD48H` | `https://d14gsrjbqa9k9d.cloudfront.net` | Stores unified `dev`-branch releases at bucket root (`latest.json`, `catalog.json`, `published/`, `releases/beta.json`, `downloads/`, `assets/`, `index.html`, `install.sh`) plus `/beta/`. Channel: `beta`, CDN: `https://d14gsrjbqa9k9d.cloudfront.net`. |
| **Prod (Promoted Releases)** | `promote-prod.yml` / `release-tag.yml` (`master` / tags) | `content-prod-586177432842-ap-south-1-an` | `E1CRT7BJZLLR3D` | `https://d37f3tb4gwcvf6.cloudfront.net` | `content-prod-586177432842-ap-south-1-an` is currently empty; `E1CRT7BJZLLR3D` (`LabOps Production Distribution`) currently points its origin to `content-beta-586177432842-ap-south-1-an`. |

## 6. Repository Script Inventory

There are **19 operational scripts/commands** across `core/`, `lab-images/`, `next-app/`, and `scripts/`:

### Build, Image & Frontend Scripts

| Location | Script / Command | Purpose |
| --- | --- | --- |
| `core/build.sh` | `./core/build.sh [clean\|all\|<channel>]` | Builds `next-app/out`, copies it to `core/internal/ui/dist/`, and compiles `labops` (or all targets) for Linux/WSL2/macOS. |
| `core/build.bat` | `.\core\build.bat [clean\|all\|linux\|<channel>]` | Windows equivalent of `core/build.sh`. |
| `lab-images/build.sh` | `./lab-images/build.sh [tag]` | Refreshes `preloads/*.tar`, builds all 6 lab images (`ubuntu`, `centos`, `docker`, `docker-fundamentals`, `docker-build`, `git-fundamentals`), and pushes to ECR Public. |
| `lab-images/build.bat` | `.\lab-images\build.bat [tag]` | Windows companion image build/push script. |
| `next-app/package.json` | `npm --prefix next-app run dev` | Starts Next.js local dev server for frontend UI iteration. |
| `next-app/package.json` | `npm --prefix next-app run build` | Builds optimized static export into `next-app/out/`. |
| `next-app/package.json` | `npm --prefix next-app run start` | Runs `next start`. |
| `next-app/package.json` | `npm --prefix next-app run lint` | Runs `next lint`. |
| `next-app/package.json` | `npm --prefix next-app run clean` / `clean:docker` | Runs `next-app/scripts/clean.js` to clear `.content`, `.next`, `.user_data`, and `node_modules` (and optional Docker Compose frontend state). |

### Curriculum, Packaging & Release Scripts (`scripts/`)

| Script | Purpose |
| --- | --- |
| `scripts/validate_content.py` | CLI gate wrapping `validator.py` (`python scripts/validate_content.py content-v2`). |
| `scripts/validator.py` | Validates `index.json`, `course.yaml`, `module.yaml`, Markdown chapters, lab YAMLs, and `LAB_AUTHORING_STANDARDS.md` rules. |
| `scripts/generate_content.py` | LLM-assisted course/lab authoring workflow driven by `scripts/roadmap.yaml` (`content-drafts/` staging). |
| `scripts/download_course_assets.py` | Downloads course diagrams for `git-fundamentals` and `docker-mastery`. |
| `scripts/generate_manifest.py` | Builds deterministic `out/published/<version>/content.tar.gz`, `manifest.json`, and `out/latest.json` from `content-v2/`. |
| `scripts/generate_release_manifest.py` | Builds unified `out/releases/<tag>/release.json` and `out/releases/<channel>.json` linking content hashes and ECR image digests. |
| `scripts/manage_image_registry.py` | Queries/records OCI image digests and branch slugs in AWS DynamoDB for incremental CI image builds. |
| `scripts/promote_release.py` | Promotes an approved Beta release from Beta S3/ECR to Prod S3/ECR without rebuilding artifacts. |
| `scripts/update_prod_cdn_routing.py` | Updates S3 bucket policy / CloudFront routing configuration for Beta/Prod distribution. |

## 7. Testing & Verification

```bash
cd core
go test -count=1 ./...
go vet ./...
```

```bash
cd core
go test -count=1 ./internal/orchestrator -run TestWebSocket
```

```bash
python scripts/validate_content.py content-v2
```

When developing on Windows or macOS, also verify Linux-specific PTY code compiles cleanly:

```powershell
$env:GOOS='linux'; $env:GOARCH='amd64'; go -C core vet ./...
```

## 8. Authoring Content

1. Author courses, modules, chapters, and labs under `content-v2/courses/<course-id>/...` following `content-v2/LAB_AUTHORING_STANDARDS.md`.
2. Run `python scripts/validate_content.py content-v2` and fix any errors.
3. Commit and push changes; CI validates and publishes versioned curriculum bundles to S3/CloudFront.

## 9. Runtime Constraints & Defaults

- **Loopback daemon binding & log rotation**: the daemon binds to `127.0.0.1:3000` and rotates `~/.labops/daemon.log` every `1h` or at `2 MB` to `daemon.log.old`.
- **Local-only user state**: student enrollment and progress are stored in `~/.labops/user_state.json`.
- **Sysbox required**: lab and demo containers require `sysbox-runc` on WSL2 or native Linux; startup fails if Sysbox is missing.
- **WebSocket idle deadline**: `/ws/terminal` uses a 60s read deadline (the UI sends keepalive pings every 15s) and terminates only the WebSocket attach client on disconnect, leaving `tmux` running.
- **Container TTLs**: background sweepers reclaim running labs after `40m` (`LAB_TIMEOUT_MINUTES`) and demos after `30m` (`DEMO_TIMEOUT_MINUTES`).
