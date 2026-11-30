# LabOps Core Developer Guide (`core/`, formerly `cli/`)

Status: root-file logic refactor and `cli/` → `core/` rename have landed; orchestrator/static-UI porting remains.

This guide defines what the native Go component of LabOps is, why `cli/` was the wrong name for it, and how its source tree is organized. The binary remains `labops`; only the repository directory and internal organization changed.

---

## 1. Why `cli/` was renamed

`cli/` no longer means "a small command-line frontend". It already contains, or is becoming, the native control plane for LabOps:

- the `labops` command surface (`start`, `stop`, `status`, `logs`, `update`, `doctor`, `setup`),
- a long-running `_daemon` process with PID/log lifecycle management,
- background curriculum content synchronization from CloudFront/S3,
- local content and user-state HTTP APIs backed by `~/.labops`,
- HTTP and WebSocket proxying for the existing orchestrator and git server,
- host integration for Windows, WSL2, Docker, and Sysbox,
- image manifest/drift reconciliation used by both start and update flows,
- the future home for the embedded static UI and the ported orchestrator engine.

Calling it `cli/` hides most of that. Calling it `backend/` is also wrong: it is not a separate server tier. It is the native core that owns local machine integration and composes all local services.

### Recommended name

Use `core/` as the repository directory and **LabOps Core** as the human-facing name.

Rejected alternatives:

| Name | Why not |
|------|---------|
| `cli/` | Too narrow; CLI is only one interface to the component. |
| `backend/` | Implies a remote/server-only role; this code runs on the user's machine. |
| `labops-core/` | Redundant inside the LabOps repository; `core/` reads better in paths. |
| `control-plane/` | Accurate for part of the code, but omits CLI, bootstrap, image, and packaging concerns. |

The product/installed binary name stays `labops`. External commands and artifacts stay unchanged.

---

## 2. What LabOps Core owns

LabOps Core is the composition root for the local application.

### It owns

- command dispatch and exit codes,
- local configuration resolution and `~/.labops` paths,
- install-state, user-state, and cached-content storage,
- daemon lifecycle: PID file, log rotation, start/stop/status behavior,
- local HTTP server routes for `/api/local-content/*` and `/api/user/*`,
- compatibility proxies for `/health/*`, `/labs/*`, `/demos/*`, `/schemas/*`, `/git/*`, and `/ws/terminal`,
- Docker/WSL2/Sysbox checks and container orchestration helpers,
- release-manifest fetching, image digest drift checks, and image reconciliation,
- curriculum sync scheduling,
- future embedded UI serving and native orchestrator implementation.

### It does not own yet

- Python orchestrator session logic: `orchestrator/app/api/*`,
- Python WebSocket terminal implementation: `orchestrator/app/websocket/terminal.py`,
- static Next.js output: currently built in `next-app/` and served by the frontend container.

Those responsibilities move into LabOps Core in later Phase 3 work. See
[Native App Distribution Roadmap](../5-future-tasks/native-app-distribution-roadmap.md) and
[Control-Plane Contracts](../architecture/control-plane-contracts.md).

---

## 3. Current structure

Current module root:

```text
core/
├── main.go                 # package main entrypoint and ldflags vars
├── commands.go             # thin RunX adapters; no domain logic
├── content_test.go         # integration-tagged legacy content test
├── build.sh / build.bat    # local build scripts
└── internal/
    ├── cliio/              # Windows-safe stdout helpers
    ├── commands/           # use-case orchestration called by root adapters
    ├── config/             # runtime config + install state
    ├── content/            # curriculum syncer + local content store
    ├── daemon/             # PID, liveness, logs, detached daemon process
    ├── diagnostics/        # doctor checks
    ├── dockerx/            # Docker command runner + image helpers
    ├── health/             # local endpoint polling helpers
    ├── lifecycle/          # start/restart/stop/status/logs workflows
    ├── manifest/           # release manifest + retired image handling
    ├── orchestrator/       # HTTP proxy to the Python orchestrator
    ├── platform/           # OS, WSL2, console, detached process helpers
    ├── server/             # local HTTP API + WS/git/orchestrator proxies
    ├── setup/              # prerequisite setup flow
    ├── updater/            # update flow + version display
    └── userstate/          # ~/.labops/user_state.json store
```

The split into `internal/` is complete for root command logic: `main.go` and `commands.go` are the only root Go files with executable code, and domain workflows live in `internal/` packages. The directory rename has landed; remaining work is the Phase 3 orchestrator/static-UI port.

---

## 4. Target structure

Current module layout:

```text
core/
├── go.mod
├── go.sum
├── main.go                 # command registry, default* ldflags vars, os.Exit only
├── commands.go             # thin RunX adapters; no domain logic
├── build.sh
├── build.bat
└── internal/
    ├── cliio/              # stdout/stderr formatting and CRLF behavior
    ├── commands/           # use-case orchestration called by root adapters
    ├── config/             # config resolution + install state
    ├── content/            # syncer + read-only content store
    ├── daemon/             # PID, liveness, logs, rotation, detached lifecycle
    ├── diagnostics/        # doctor checks and structured results
    ├── dockerx/            # Docker CLI/API wrapper + images/containers helpers
    ├── lifecycle/          # start/restart native stack + container specs
    ├── manifest/           # release manifest + drift report
    ├── orchestrator/       # compatibility proxy now; full engine later
    ├── platform/           # OS/WSL2/Sysbox/bootstrap/process primitives
    ├── server/             # HTTP router, handlers, websocket/git proxies
    ├── setup/              # prerequisite install/fix actions
    ├── ui/                 # future embedded next-app/out static assets
    └── updater/            # update flow, version info, prune, state refresh
```

### Root-file rule

Files at the root of `core/` should only:

- declare `main.defaultChannel`, `main.defaultRegistry`, and `main.defaultCDNURL`,
- register command names,
- parse top-level arguments,
- call an `internal/commands` use case,
- print a returned summary,
- choose the process exit code.

Root files must not:

- run Docker commands directly,
- read or write `~/.labops` files directly,
- construct HTTP routes or proxy handlers,
- implement image drift, content sync, or doctor checks,
- contain large business workflows.

This makes the root a composition root: references and linking only.

---

## 5. Refactor map: move, do not delete

The active logic in root files must be moved into `internal/` packages. Do not delete these files simply because they are root-level; delete only obsolete duplicates or stale artifacts after verification.

| Current root file | Action | Target |
|-------------------|--------|--------|
| `main.go` | Done; keep at root minimal | `core/main.go` with command registry and ldflags vars only |
| `commands.go` | Done; thin adapters only | `core/commands.go` |
| `console.go` | Moved | `internal/cliio` |
| `start.go` | Moved | `internal/lifecycle`, `internal/health`, `internal/daemon`; root `RunStart` calls `internal/commands.Start` |
| `update.go` | Moved | `internal/updater`; root `RunUpdate`/`RunVersion` are adapters |
| `doctor.go` | Moved | `internal/diagnostics`; root `RunDoctor` is an adapter |
| `setup.go` | Moved | `internal/setup`; uses `cliio` instead of raw `fmt.Println` |
| `daemon.go` | Moved | `internal/daemon` and `internal/server`; root `RunDaemon` calls `internal/commands.Daemon` |
| `status.go` | Moved to adapter | `internal/lifecycle.Status`; root delegates through `commands.go` |
| `stop.go` | Moved to adapter | `internal/lifecycle.Stop`; root delegates through `commands.go` |
| `logs.go` | Moved to adapter | `internal/lifecycle.Logs`; root delegates through `commands.go` |
| `daemon_test.go` | Moved helper test | `internal/daemon`; redundant server-options test removed |
| `content_test.go` | Tagged as explicit integration test | Move to `internal/content` remains optional |

### Explicitly obsolete artifacts

These are not active source and can be removed during the migration:

- `build-linux.bat` — duplicates `build.bat linux` and contains a machine-specific hardcoded path.
- `core/labops` and `core/labops-linux` — stale ignored binary artifacts.
- Any root test that writes to the real `~/.labops/content` or depends on a public CloudFront URL without a build tag.

---

## 6. Rename migration checklist

The rename is complete. It was mechanical but touched CI, scripts, docs, and helper tooling. For a clean tree, use `git mv cli core` so history is preserved.

```powershell
git mv cli core
```

Then update references in:

- `.github/workflows/build-cli.yml`
- `.github/workflows/publish-dev-preview.yml`
- `.github/workflows/publish-beta.yml`
- `.github/workflows/release-tag.yml`
- `cli/build.sh` → `core/build.sh`
- `cli/build.bat` → `core/build.bat`
- `vagrant/time-boot.bat`
- `README.md`
- `docs/README.md`
- `docs/5-future-tasks/native-app-distribution-roadmap.md`
- `docs/architecture/control-plane-contracts.md`
- `docs/architecture/system-architecture.md`
- any historical doc that should remain current rather than archival

Use this search after the move:

```powershell
rg -n "cli/|cli\\\\|\./cli|working-directory: cli|Push-Location cli" .
```

### Build invariants

Keep these unchanged:

- module path: `module labops`,
- Go version: `1.22`,
- binary names: `labops-linux-amd64`, `labops-darwin-amd64`, `labops-windows-amd64.exe`,
- ldflags targets: `main.defaultChannel`, `main.defaultRegistry`, `main.defaultCDNURL`,
- build command shape: `go build ... .` from the module root,
- `CGO_ENABLED=0` and `-trimpath`.

Because the Go module path stays `labops`, internal imports such as `labops/internal/config` do not change when the directory is renamed.

---

## 7. Command/package responsibility map

| Command | Root adapter | Internal entrypoint | Packages involved |
|---------|--------------|---------------------|-------------------|
| `labops start` | `RunStart` | `commands.Start` | `lifecycle`, `dockerx`, `manifest`, `daemon`, `platform` |
| `labops stop` | `RunStop` | `commands.Stop` | `lifecycle`, `dockerx`, `daemon` |
| `labops restart` | `RunRestart` | `commands.Restart` | `commands.Start`, `commands.Stop` |
| `labops status` | `RunStatus` | `commands.Status` | `daemon`, `dockerx`, `config` |
| `labops logs` | `RunLogs` | `commands.Logs` | `daemon`, `dockerx` |
| `labops update` | `RunUpdate` | `commands.Update` | `updater`, `content`, `manifest`, `dockerx`, `config` |
| `labops version` | `RunVersion` | `commands.Version` | `updater`, `config`, `content` |
| `labops doctor` | `RunDoctor` | `commands.Doctor` | `diagnostics`, `platform`, `dockerx` |
| `labops setup` | `RunSetup` | `commands.Setup` | `setup`, `platform`, `updater` |
| `labops _daemon` | `RunDaemon` | `commands.Daemon` | `daemon`, `server`, `content`, `config`, `userstate` |

The `_daemon` command is internal but must remain available to the detached process spawned by `start`.

---

## 8. Testing policy

Internal packages own unit tests. Root tests should only verify dispatch/adapter behavior.

Required checks after each refactor step:

```powershell
cd core
go test -count=1 ./internal/...
go test -count=1 .
go vet ./...
```

Cross-build check:

```powershell
$env:CGO_ENABLED = '0'
$env:GOOS = 'linux';   $env:GOARCH = 'amd64'; go build -trimpath -o labops-linux-amd64 .
$env:GOOS = 'darwin';  $env:GOARCH = 'amd64'; go build -trimpath -o labops-darwin-amd64 .
$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; go build -trimpath -o labops-windows-amd64.exe .
```

With CI ldflags:

```powershell
go build -ldflags="-s -w -X main.defaultChannel=dev -X main.defaultRegistry=$env:ECR_PUBLIC_REGISTRY -X main.defaultCDNURL=$env:CDN_URL" -trimpath -o labops-linux-amd64 .
```

The current `test-and-build-cli` workflow only cross-compiles. After the root tests are hermetic, add `go test -count=1 ./...` and `go vet ./...` as required CI steps.

---

## 9. Recommended execution order

1. Done: land the current HTTP/WS/git proxy bridge first so builds are green.
2. Done: rename `cli/` → `core/` and update all references and build scripts.
3. Done in `core/`: extract `daemon.go`, `start.go`, `update.go`, `doctor.go`, and `setup.go` into internal packages without behavior changes.
4. Done in `core/`: reduce root files to the command adapters described in §4.
5. Convert or tag non-hermetic tests, then enable `go test ./...` in CI.
6. Continue Phase 3: port `/health/*`, `/labs/*`, `/demos/*`, and `/ws/terminal` from the Python orchestrator into `internal/orchestrator`.
7. Add `internal/ui` and embed `next-app/out` when static export is enabled.

Do not combine the port of orchestrator behavior with the directory rename. Keep the rename mechanical and reviewable, then change behavior in separate commits.

---

## 10. Definition of done

The Core refactor/rename is complete when:

- no tracked files remain under `cli/` and `core/` is the module root,
- all workflows, scripts, docs, and local helper scripts reference `core/`,
- `labops` binary names and public commands are unchanged,
- root Go files contain no domain logic,
- active root logic has been moved into `internal/`, not discarded,
- `go test -count=1 ./...`, `go vet ./...`, and all cross-builds pass,
- CI runs tests and vet in addition to builds,
- no ignored binaries or machine-specific scripts remain in the source tree.
