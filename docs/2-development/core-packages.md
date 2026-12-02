# Core Packages — LabOps

A concise map of the `core/internal/` packages that compose the native Go binary (`labops`). All internal packages live under the module root `core/` (module path `labops`).

## Package Hierarchy

```
core/
├── main.go                 # command dispatch, default ldflags vars, exit codes
├── commands.go             # thin Run* adapters delegating to internal/commands
├── build.sh / build.bat    # cross-platform UI + Go binary build scripts
└── internal/
    ├── cliio/              # Windows-safe stdout/stderr output helpers
    ├── commands/           # top-level CLI use-case runner
    ├── config/             # runtime config resolution + ~/.labops paths + install state
    ├── content/            # CloudFront/CDN content syncer + read-only store
    ├── daemon/             # detached _daemon process, PID/log files, HTTP server startup
    ├── diagnostics/        # labops doctor system & runtime checks
    ├── dockerx/            # Docker CLI runner, WSL2/Sysbox probes, image drift & pulls
    ├── health/             # local HTTP endpoint polling
    ├── lifecycle/          # start, restart, stop, status, logs workflows
    ├── manifest/           # release manifest parsing and managed image resolution
    ├── orchestrator/       # native container lifecycle, exec/validate, WS PTY terminal
    ├── platform/           # OS, WSL2, console, process, and bootstrap helpers
    ├── server/             # HTTP mux, localhost CORS, API/WS/Git handlers
    ├── setup/              # labops setup prerequisite provisioning
    ├── ui/                 # //go:embed all:dist static Next.js export handler
    ├── updater/            # labops update & labops version flows
    └── userstate/          # file-locked ~/.labops/user_state.json store
```

## daemon (`core/internal/daemon/daemon.go`)

- Hosts the background `_daemon` process spawned by `labops start`.
- Starts the HTTP server bound to loopback `127.0.0.1:3000` (port overridable via `LABOPS_API_PORT`).
- Runs the background curriculum sync loop every `SYNC_INTERVAL` (default `15m`) and forwards sync logs into the rotating daemon log.
- Writes PID metadata to `~/.labops/daemon.pid` and logs to `~/.labops/daemon.log` (rotated every `1h` or at `2 MB` to `~/.labops/daemon.log.old`).
- Handles graceful shutdown on `SIGINT` and `SIGTERM`.

## server (`core/internal/server/server.go`)

- Serves the embedded Next.js static UI at `/` and dynamic route shells.
- Handles `/api/local-content/*` from the local content store and `/api/user/*` from the user-state store.
- Mounts the native orchestrator handler at `/health`, `/labs`, `/demos`, `/schemas`, and `/ws`.
- Reverse-proxies `/git/*` to the local Gitea container on `http://localhost:3001`.

## orchestrator (`core/internal/orchestrator/`)

| File | Role |
| --- | --- |
| `config.go` | Reads `ORCHESTRATOR_SECRET`, `ALLOWED_ORCHESTRATOR_SECRETS`, `LAB_PREFIX`, `DEMO_PREFIX`, `LABOPS_NETWORK`, `MAX_CONCURRENT_LABS`, `LAB_TIMEOUT_MINUTES`, `DEMO_TIMEOUT_MINUTES`, and `IMAGE_CHECK_INTERVAL_SECONDS`. |
| `service.go` | Session recovery from container labels, per-key provisioning locks, image status checks, container eviction, demo terminal attachment ref-counting, and TTL sweepers (40m labs, 30m demos). |
| `http.go` / `http_proxy.go` | REST endpoints for labs and demos (including `GET /labs/{session_id}/open-ports` and `GET /demos/{name}/open-ports`), exec/inspect/validate, and in-container HTTP port proxying with `curl --raw` chunked decoding and root-relative redirect rewriting. |
| `docker.go` | Container creation with `--runtime sysbox-runc`, exec helpers, lab activation, and batched listening-port discovery (`openCandidatePorts`). |
| `websocket.go` | RFC 6455 WebSocket upgrade, first-message secret auth, lab/demo resolution, `tmux` PTY attach, coalesced resize handling, 60s idle read deadline, and per-connection ref-counted/pidfile teardown. |
| `pty_linux.go` / `pty_other.go` | Platform-specific PTY allocation and resize for `docker exec -it`. |
| `native_test.go` / `http_proxy_test.go` / `websocket_test.go` | Unit and regression tests for auth, image resolution, container reuse, open-port probing, HTTP proxy chunked/redirect handling, and WebSocket framing/close behavior. |

## content (`core/internal/content/`)

- **Syncer** (`syncer.go`): polls the CDN (`latest.json`) every `SYNC_INTERVAL` with ETag support, downloads `content.tar.gz`, verifies `artifact_sha256` and per-file SHA-256 digests, and atomically updates `~/.labops/content` (or `LABOPS_CONTENT_DIR`).
- **Store** (`store.go`): read-only content store serving catalog, courses, chapters, assets, and lab config/instructions/tasks via `/api/local-content/*`.

## userstate (`core/internal/userstate/`)

- Persists `~/.labops/user_state.json` with atomic file updates and lock protection.
- Backs `/api/user/state`, `/api/user/enroll`, and `/api/user/progress`.

## ui (`core/internal/ui/ui.go`)

- Uses `//go:embed all:dist` to embed the static Next.js export (`next-app/out/`) directly in the `labops` binary.
- Resolves static HTML and Next.js RSC `.txt` payloads for dynamic course, chapter, and lab routes.

## commands, lifecycle, diagnostics, dockerx, platform, setup, updater

- `commands/` dispatches `start`, `stop`, `restart`, `status`, `logs`, `update`, `version`, `doctor`, `setup`, and `_daemon`.
- `lifecycle/` manages Gitea startup, image preloading/drift checks, daemon lifecycle, and status/logs output.
- `diagnostics/` & `platform/` run hardware virtualization, RAM/disk, WSL2/Linux Docker Engine, Sysbox, and port 3000 checks.
- `dockerx/` executes Docker commands natively on Linux or via `wsl.exe -d <distro>` on Windows, and enforces WSL2 `Seccomp_filters` and `sysbox-runc` availability.
