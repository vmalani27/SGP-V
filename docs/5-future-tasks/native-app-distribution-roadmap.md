# Native App Distribution & Control-Plane Consolidation Roadmap

**Status:** Proposed / Planning  
**Scope:** Application packaging, distribution, and control-plane consolidation (`cli/`, `next-app/`, `orchestrator/`, `sidecars/content-sync/`, `proxy/`).  
**Non-Goal:** Replacing Docker/Sysbox for **lab and demo sandboxes**. Lab environments (`labops-ubuntu`, `labops-centos`, `labops-docker`, `labops-docker-fundamentals`, `labops-docker-build`, `labops-git-fundamentals`) and `labops-git-server` remain container-based.

---

## 1. Problem Statement

Currently, running LabOps locally requires pulling and running **5 control-plane containers** (`labops-proxy`, `labops-frontend`, `labops-orchestrator`, `labops-content-sync`, `labops-git-server`) in addition to **6 lab runtime images**:

1. **Registry Rate-Limiting Risk at Scale**: Anonymous pulls from Amazon ECR Public (`public.ecr.aws`) can throttle shared university, office, or NAT IPs—affecting both app updates and large lab images.
2. **Container Overhead for a Local UI/Control Plane**: Shipping Next.js, FastAPI/Python, and Nginx inside separate Docker images forces `--privileged` Docker-socket mounting on `labops-orchestrator`, duplicates content-sync logic (`cli/content.go` vs. `sidecars/content-sync/`), and makes minor frontend/CLI fixes require multi-image rebuilds and pulls.
3. **End-User UX**: Installing Python virtual environments or Node.js on student machines is slow and fragile across OSes, while exposing `localhost:3000` across multiple containers feels server-centric rather than like a cohesive local app.

---

## 2. Target Architecture

Consolidate the **application control plane** into the single Go binary (`labops`), while keeping **lab sandboxes** in Docker/Sysbox:

```text
labops (single native Go binary / .msi / .exe / Linux package)
├── Embedded Static UI (//go:embed from next-app static export)
├── Local HTTP + WebSocket Server (replaces proxy + frontend server + orchestrator)
│   ├── /api/local-content/*   (reads ~/.labops/content)
│   ├── /api/user/*            (reads/writes ~/.labops/user_state.json)
│   ├── /labs/*, /demos/*      (manages Docker/WSL2 lab & demo containers)
│   ├── /health/*              (Docker daemon & upstream manifest/image checks)
│   ├── /ws/*                  (PTY WebSocket bridge to docker exec)
│   └── /git/*                 (reverse proxy to labops-git-server when running)
├── Background Content & Manifest Sync (merged from sidecars/content-sync)
└── WSL2 / Docker / Sysbox Bootstrap & Doctor (existing cli/ logic)
```

### Key Architectural Decisions
- **Keep React/Next.js UI (`next-app/`)**: Do not rewrite the frontend in Go templates. Export `next-app` as static HTML/JS/CSS and embed it in the Go binary via `//go:embed`.
- **Port `orchestrator/` to Go**: Re-implement container lifecycle, task inspection/exec, timeout sweeping, and WebSocket PTY attach in Go (via Docker Engine API / CLI over local socket or `wsl.exe`).
- **Keep Lab Environments in Docker/Sysbox**: Only the control plane moves to native execution.

---

## 3. Step-by-Step Implementation Plan

### Phase 1 — Immediate ECR Mitigation (No Rewrite Required)

**Goal:** Cut registry pull volume immediately while the current container stack is still active.

- [ ] **1.1 Lazy Per-Track Lab Image Preloading**
  - Stop pulling all 6 lab images upfront in `StartNativeStack` ([`cli/start.go`](../../cli/start.go)).
  - Pull only the core control-plane stack on `labops start`, and fetch lab images on demand (or when the user opens a specific track) via `/health/images/pull-labs` or an image-keyed pull endpoint.
- [ ] **1.2 On-Demand `labops-git-server`**
  - Launch `labops-git-server` only when a Git course/lab requires it instead of on every `labops start`.
- [ ] **1.3 Evaluate CDN-Backed Lab Image Tarballs (Optional for High-Concurrency NATs)**
  - Measure whether exporting compressed lab images (e.g., `docker save | zstd`) to S3/CloudFront and loading via `docker load` is worthwhile for classrooms behind a single IP, noting the tradeoff of losing OCI layer deduplication across derived lab images.

---

### Phase 2 — Make `next-app/` Static-Export Ready

**Goal:** Eliminate the Node.js runtime (`labops-frontend` container) without rewriting any UI components.

- [ ] **2.1 Audit Next.js Server Dependencies**
  - Currently, the only server-side routes under `next-app/app/api/` are:
    - `next-app/app/api/local-content/*` (catalog, courses, chapters, assets, lab config/instructions/tasks, version)
    - `next-app/app/api/user/*` (`enroll`, `progress`, `state`)
  - Verify no Next.js server components or middleware require runtime Node APIs (`fs`, `process.env` secrets) at request time.
- [ ] **2.2 Move Local-Content & User-State APIs to the Backend**
  - Implement `/api/local-content/*` and `/api/user/*` in the backend (`orchestrator` first for parity testing, then Go), reading `~/.labops/content` and reading/writing `~/.labops/user_state.json`.
  - Remove the corresponding route handlers from `next-app/app/api/`.
- [ ] **2.3 Switch `next-app` to Static Export**
  - Configure `output: 'export'` (and `images: { unoptimized: true }` if needed) in `next-app/next.config.*`.
  - Ensure dynamic client routes (`/courses/[courseId]`, `/courses/[courseId]/chapters/[chapterId]`, `/courses/[courseId]/labs/[labId]`) work purely with client-side data fetching (or hash/query/catch-all static routing).
  - Verify `npm run build` produces a self-contained `next-app/out/` directory that runs identically when served by any static HTTP server.

---

### Phase 3 — Consolidate `orchestrator/`, `content-sync`, and `proxy/` into Go

**Goal:** Replace 4 of the 5 control-plane containers with a single native Go process managed by `cli/`.

- [x] **3.1 Merge `sidecars/content-sync` into `cli/`**
  - Reuse `SyncCourseContent` ([`cli/content.go`](../../cli/content.go)) in a background ticker goroutine (`SYNC_INTERVAL`, default `15m`) started alongside the local daemon.
  - Retire the standalone `labops-content-sync` container image.
- [ ] **3.2 Port `orchestrator/` HTTP Endpoints to Go**
  - Re-implement the endpoints documented in [`control-plane-contracts.md`](../architecture/control-plane-contracts.md) (from [`orchestrator/app/main.py`](../../orchestrator/app/main.py) and `orchestrator/app/api/`):
    - `GET /health`, `GET /health/images`, `POST /health/images/check`, `POST /health/images/pull-labs`
    - `POST /labs`, `GET /labs`, `DELETE /labs/{id}`, `POST /labs/{id}/exec`, `POST /labs/{id}/inspect`, and task validation endpoints
    - `POST /demos`, `GET /demos`, `DELETE /demos/{id}`, `POST /demos/{id}/exec`, `POST /demos/by_key`
  - Preserve session recovery from container labels (`com.labops.*`), per-key provisioning mutexes, `MAX_CONCURRENT_LABS`, and background timeout sweepers (`LAB_TIMEOUT_MINUTES`, `DEMO_TIMEOUT_MINUTES`).
  - Use the existing host/WSL2 Docker abstraction (`docker` CLI or Docker Engine API over Unix socket / WSL2 pipe) so Windows + WSL2 Sysbox continues to work identically without `--privileged` orchestrator containers.
- [ ] **3.3 Port WebSocket Terminal Bridge (`/ws/*`) to Go**
  - Re-implement `orchestrator/app/websocket/terminal.py` using Go WebSockets attached to an interactive `docker exec` PTY session (handling resize events, stdin/stdout streaming, and clean teardown on disconnect).
- [ ] **3.4 Embed `next-app/out` & Replace Nginx Proxy**
  - Embed `next-app/out/` into the Go binary using `//go:embed`.
  - Serve static frontend assets at `/`, API/WebSocket handlers at `/api/*`, `/labs/*`, `/demos/*`, `/health/*`, `/ws/*`, and reverse-proxy `/git/*` to `labops-git-server` via Go's `net/http/httputil.NewSingleHostReverseProxy`.
  - Bind `127.0.0.1:3000` with fallback to an ephemeral port (`127.0.0.1:0`) if port `3000` is occupied, eliminating port-conflict failures.
- [ ] **3.5 Update `labops start` / `stop` / `status` / `logs`**
  - Manage the native background daemon (PID file + log file under `~/.labops/`) instead of spawning `labops-frontend`, `labops-orchestrator`, `labops-content-sync`, and `labops-proxy` containers.
  - Keep `docker-compose.yml` only if needed for local contributor development, or simplify it to dev-only hot reload.

---

### Phase 4 — Native Installers & CDN Distribution (MSI/EXE & Linux)

**Goal:** Deliver LabOps as a standard desktop/CLI install distributed via CloudFront rather than container images.

- [ ] **4.1 Self-Update Command for the Native Binary**
  - Add release binary metadata + SHA-256 checksums to `releases/<channel>.json` (generated by [`scripts/generate_release_manifest.py`](../../scripts/generate_release_manifest.py)).
  - Update `labops update` so it upgrades the `labops` binary itself from CloudFront in addition to syncing course content and checking lab image digests.
- [ ] **4.2 Windows Installer (`.exe` / `.msi`)**
  - Package `labops.exe` using **WiX Toolset** (`.msi`) or **Inno Setup** (`.exe`):
    - Installs `labops.exe` into `%ProgramFiles%\LabOps` and adds it to `PATH`.
    - Creates a Start Menu shortcut ("Launch LabOps") that runs `labops start` (or opens Chrome/Edge in `--app=http://127.0.0.1:<port>` standalone window mode).
    - Runs prerequisite checks (`wsl --status`, systemd, Docker/Sysbox readiness) via `labops doctor` / `labops setup`.
    - Optional code signing (Authenticode) to prevent Windows SmartScreen warnings.
- [ ] **4.3 Linux Packaging**
  - Keep [`landing/install.sh`](../../landing/install.sh) for one-line curl installation and optionally publish `.deb` / `.rpm` packages alongside the raw `labops-linux-amd64` binary in `.github/workflows/`.
- [ ] **4.4 Remove Retired App Images from CI**
  - Once verified across all channels (`dev`, `beta`, `stable`), stop building/pushing `labops-frontend`, `labops-orchestrator`, `labops-content-sync`, and `labops-proxy` in `.github/workflows/`.

---

### Phase 5 — Optional Native Desktop Window (Wails)

**Goal:** Remove the browser-tab experience if users prefer a dedicated desktop application window.

- [ ] **5.1 Wrap Go Backend + Embedded `next-app/out` in Wails (Go + WebView2)**
  - Reuse the Go control-plane package from Phase 3 inside a **Wails v2/v3** shell.
  - Provide a native system tray menu (Start/Stop LabOps, Open Logs, Check for Updates, Quit) and native window lifecycle while still talking to WSL2/Docker under the hood.

---

## 4. Verification Checklist Before Cutover

1. **Functional Parity**: Every course (`git-fundamentals`, `docker-mastery`, `linux-fundamentals`), interactive demo, PTY terminal resize/disconnect, and task validator passes end-to-end on Windows (WSL2 + Sysbox), Native Linux (Sysbox), and macOS (Docker Desktop).
2. **Startup & Footprint**: Measure cold `labops start` time, download size on a fresh machine, and peak RAM usage vs. the 5-container stack.
3. **Upgrade Path**: Existing users running `labops update` on the container-based CLI cleanly clean up retired `labops-frontend` / `labops-orchestrator` / `labops-content-sync` / `labops-proxy` containers and images without losing `~/.labops/user_state.json` or `~/.labops/git-data`.
