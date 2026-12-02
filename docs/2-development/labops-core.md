# LabOps Core Developer Guide (`core/`)

**LabOps Core** (`core/`) is the native Go control plane and CLI for LabOps. It compiles to the single `labops` binary (`labops.exe` on Windows) that embeds the static Next.js UI, manages local storage under `~/.labops`, serves the HTTP and WebSocket APIs, and orchestrates Docker/Sysbox lab containers.

## 1. What LabOps Core Owns

- CLI command dispatch and exit codes (`start`, `stop`, `restart`, `status`, `logs`, `update`, `version`, `doctor`, `setup`, and internal `_daemon`).
- Local configuration resolution, install state, and `~/.labops` persistence (`daemon.pid`, rotating `daemon.log` / `daemon.log.old`, `user_state.json`, `content/`, `git-data/`).
- Background curriculum synchronization from CloudFront/S3 (`latest.json` + SHA-256 verified tarballs).
- Embedded static Next.js frontend serving at `/` on loopback `127.0.0.1:3000`.
- Local HTTP routes for `/api/local-content/*`, `/api/user/*`, `/health/*`, `/labs/*`, `/demos/*`, `/schemas/*`, and `/git/*` (including open-port discovery and container HTTP port proxying).
- Interactive WebSocket terminal PTY bridge at `/ws/terminal` attaching to container `tmux` sessions.
- Host integration for Windows (WSL2), native Linux, Docker Engine, and `sysbox-runc` enforcement.
- Release manifest checks, image digest drift reconciliation, and `labops-git-server` container lifecycle.

## 2. Module Layout & Root-File Rule

```
core/
├── go.mod                  # module labops (go 1.22)
├── go.sum
├── main.go                 # defaultChannel / defaultRegistry / defaultCDNURL ldflags vars, dispatch
├── commands.go             # thin Run* adapters delegating to internal/commands
├── build.sh / build.bat    # UI export + Go cross-compilation scripts
└── internal/
    ├── cliio/              # Windows-safe stdout/stderr helpers
    ├── commands/           # CLI use-case entrypoints
    ├── config/             # runtime Config + install state + ~/.labops paths
    ├── content/            # CDN syncer + read-only content store
    ├── daemon/             # PID/log management and _daemon HTTP server runner
    ├── diagnostics/        # labops doctor checks
    ├── dockerx/            # Docker CLI runner, WSL2/Sysbox detection, image helpers
    ├── health/             # endpoint polling helpers
    ├── lifecycle/          # start, restart, stop, status, logs workflows
    ├── manifest/           # release manifest + image catalog helpers
    ├── orchestrator/       # container lifecycle, validation exec, WS PTY terminal
    ├── platform/           # OS, WSL2, console, process, and bootstrap primitives
    ├── server/             # HTTP router, CORS middleware, API/WS/Git handlers
    ├── setup/              # prerequisite setup actions
    ├── ui/                 # embedded next-app/out static assets
    ├── updater/            # update and version flows
    └── userstate/          # ~/.labops/user_state.json store
```

Files at the root of `core/` (`main.go` and `commands.go`) are strictly a composition root: they declare build-time `ldflags` defaults, parse top-level commands, invoke `internal/commands`, and set the exit code. Domain workflows live inside `core/internal/`.

## 3. Command-to-Package Map

| Command | Root adapter | Internal entrypoint | Primary packages |
| --- | --- | --- | --- |
| `labops start` | `RunStart` | `commands.Start` | `lifecycle`, `dockerx`, `manifest`, `daemon`, `platform` |
| `labops stop` | `RunStop` | `commands.Stop` | `lifecycle`, `dockerx`, `daemon` |
| `labops restart` | `RunRestart` | `commands.Restart` | `commands.Start`, `commands.Stop` |
| `labops status` | `RunStatus` | `commands.Status` | `lifecycle`, `daemon`, `dockerx` |
| `labops logs` | `RunLogs` | `commands.Logs` | `lifecycle`, `daemon`, `dockerx` |
| `labops update` | `RunUpdate` | `commands.Update` | `updater`, `content`, `manifest`, `dockerx`, `config` |
| `labops version` | `RunVersion` | `commands.Version` | `updater`, `config`, `content` |
| `labops doctor` | `RunDoctor` | `commands.Doctor` | `diagnostics`, `platform`, `dockerx` |
| `labops setup` | `RunSetup` | `commands.Setup` | `setup`, `platform`, `updater` |
| `labops _daemon` | `RunDaemon` | `commands.Daemon` | `daemon`, `server`, `orchestrator`, `content`, `userstate`, `ui` |

The internal `_daemon` subcommand must remain available to the detached background process spawned by `labops start`.

## 4. Build Invariants

- Module path: `module labops` (Go `1.22`).
- Distributed binary names: `labops-linux-amd64`, `labops-darwin-amd64`, `labops-windows-amd64.exe`.
- Compile-time `ldflags` targets: `main.defaultChannel`, `main.defaultRegistry`, `main.defaultCDNURL`.
- Build flags: `CGO_ENABLED=0` and `-trimpath` from `core/`.
- Runtime isolation: lab and demo containers always run with `--runtime sysbox-runc`; startup fails fast if Sysbox is missing or unavailable.

## 5. Verification

```bash
cd core
go test -count=1 ./...
go vet ./...
```

Cross-build check (PowerShell):

```powershell
cd core
$env:CGO_ENABLED = '0'
$env:GOOS = 'linux';   $env:GOARCH = 'amd64'; go build -trimpath -o labops-linux-amd64 .
$env:GOOS = 'darwin';  $env:GOARCH = 'amd64'; go build -trimpath -o labops-darwin-amd64 .
$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; go build -trimpath -o labops-windows-amd64.exe .
```
