# Native App Distribution & Control-Plane Roadmap

**Status:** The Go control plane (`core/internal/orchestrator`, `core/internal/server`, `core/internal/content`) and embedded static Next.js UI (`core/internal/ui`) are complete and active on `http://localhost:3000`. Lab sandboxes (`labops-ubuntu`, `labops-centos`, `labops-docker`, `labops-docker-fundamentals`, `labops-docker-build`, `labops-git-fundamentals`) and `labops-git-server` run in Docker with `sysbox-runc`.

## 1. Current Native Architecture

```bash
labops (single native Go binary)
├── Embedded Static UI (//go:embed all:dist from next-app/out)
├── Local HTTP + WebSocket Server (:3000)
│   ├── /api/local-content/*   (reads ~/.labops/content)
│   ├── /api/user/*            (reads/writes ~/.labops/user_state.json)
│   ├── /labs/*, /demos/*      (manages Docker/Sysbox lab & demo containers)
│   ├── /health/*              (Docker daemon & release manifest image checks)
│   ├── /ws/terminal           (PTY WebSocket bridge to container tmux)
│   └── /git/*                 (reverse proxy to labops-git-server on :3001)
├── Background Content & Manifest Sync (core/internal/content)
└── WSL2 / Linux / Docker / Sysbox Bootstrap & Doctor
```

## 2. Completed Milestones

- [x] **Static Next.js Export**: `next-app/` uses client-side fetching against `/api/local-content/*` and `/api/user/*` and exports to `next-app/out/`.
- [x] **Content Sync in Go**: `core/internal/content/syncer.go` polls CloudFront `latest.json` and atomically updates `~/.labops/content`.
- [x] **Native Go Orchestrator & WS Terminal**: `core/internal/orchestrator/` implements session recovery, lab/demo lifecycle, exec/inspect/validate, port proxying, and `/ws/terminal` PTY bridging.
- [x] **Embedded UI & Single-Port Daemon**: `core/internal/ui/` embeds `next-app/out/` and serves everything on `:3000` alongside `labops-git-server` on `:3001`.

## 3. Remaining Packaging & Optimization Work

- [ ] **Lazy Per-Track Lab Image Preloading**: Fetch track-specific lab images on demand instead of pulling all lab images during `labops start`.
- [ ] **On-Demand `labops-git-server`**: Start Gitea only when a Git course or lab is opened.
- [ ] **Self-Update for the Native Binary**: Include binary checksums in `releases/<channel>.json` and upgrade `labops` itself during `labops update`.
- [ ] **OS Installers**: Package Windows `.msi` / `.exe` installers and Linux `.deb` / `.rpm` packages alongside raw binaries.
- [ ] **Optional Native Window Shell**: Evaluate wrapping the Go server + embedded UI in Wails/WebView2.
