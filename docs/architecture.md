# Architecture — SGP-V (LabOps)

A high-level view of the LabOps Go-native runtime.

```mermaid
flowchart TB
    Student(["Student Browser\n(http://localhost:3000)"])
    Daemon(["LabOps Go Daemon\n(:3000)"])
    UI[["Embedded Next.js UI"]]
    API[["HTTP & WS API\n/health /labs /demos /schemas /ws /api/*"]]
    Content[["Content Sync\n(CDN poll, SHA-256 verify)"]]
    Git[["Git Server (Gitea)\nhost :3001 -> container :3000"]]
    Labs[["Sysbox Sandboxes\n(--runtime sysbox-runc)"]]

    Student -->|HTTP / WS| Daemon
    Daemon -->|//go:embed| UI
    Daemon -->|serve| API
    Daemon -->|sync| Content
    Daemon -->|/git/* proxy| Git
    Daemon -->|docker exec / run| Labs
```

## Components

| Component | Responsibility |
| --- | --- |
| **Go daemon** (`labops`) | Single native process that embeds the static UI, serves all HTTP & WebSocket routes, runs the content-sync loop, manages lab/demo containers, and starts the local Git server. |
| **Embedded UI** | Built from `next-app/out/` and embedded via `//go:embed all:dist` in `core/internal/ui/`. |
| **HTTP & WS API** | Routes: `/health/*`, `/labs/*`, `/demos/*`, `/schemas/*`, `/ws/terminal`, `/git/*`, `/api/local-content/*`, and `/api/user/*`. |
| **Content sync** | Polls CloudFront (`latest.json`) every `SYNC_INTERVAL` (default `15m`), verifies `artifact_sha256` and per-file hashes, and extracts bundles into `~/.labops/content`. |
| **Git server** | Local Gitea container (`labops-git-server`) on host port `3001` (container port `3000`), proxied at `/git/*` with persistent data under `~/.labops/git-data`. |
| **Lab & demo sandboxes** | Sysbox-isolated containers (`labops-lab-*`, `labops-demo-*`) running `systemd` and optional nested `dockerd` on the `labops-net` bridge network. |
