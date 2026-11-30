# Control-Plane API & WebSocket Contracts

Authoritative contract specification between the frontend (`next-app/`), reverse proxy (`proxy/nginx.conf`), and the native Go orchestrator in `core/internal/orchestrator`, verified against the live WSL stack (`http://localhost:3000` and host daemon port `4000`).

The Python orchestrator in `orchestrator/` remains as historical reference only; it is no longer part of the active runtime stack.

---

## 1. Routing & Authentication Boundary

### Gateway Routing (`proxy/nginx.conf`)
All browser traffic enters `http://localhost:3000`:

| Path Pattern | Upstream | Notes |
|---|---|---|
| `/ws/*` | `core_upstream` (`host.docker.internal:4000`) | WebSocket upgrade (`86400s` read/send timeout) |
| `/labs`, `/labs/*`, `/demos`, `/demos/*`, `/health`, `/health/*`, `/schemas`, `/schemas/*` | `core_upstream` (`host.docker.internal:4000`) | `300s` read timeout, including `/labs|demos/{id}/proxy/*` |
| `/git/*` | `git-server:3000` | Strips `/git/` prefix; `100M` max body |
| `/` (everything else, including `/api/*`) | `frontend:3000` | Next.js pages, static assets, `/api/local-content/*`, `/api/user/*` |

The Go control plane in `core/internal/server` owns this route boundary via `core/internal/orchestrator`, including `/schemas/*`.

### Orchestrator Secret Verification (`core/internal/orchestrator/http.go`)
Protected orchestrator routes enforce `verify_orchestrator_secret`, checking in order:
1. `Authorization: Bearer <secret>`
2. `x-orchestrator-secret: <secret>` header
3. `?token=<secret>` query parameter

Allowed secrets (`ALLOWED_SECRETS`) include `ORCHESTRATOR_SECRET` (default `local-dev-super-secret`) plus `"local-dev-super-secret"` and `"vansh-is-smart"`. Invalid/missing secret returns `401`.

**Unauthenticated endpoints (must stay open):**
- `GET /health`
- `WS /ws/terminal` (authenticates via the first WebSocket message, never URL query params)
- `ANY /labs/{session_id}/proxy/{port}[/{path}]` and `ANY /demos/{name}/proxy/{port}[/{path}]` (opened directly in browser tabs by `LabClient.tsx`)

---

## 2. Orchestrator Contracts

### 2.1 Health & Upstream Image Updates (`orchestrator/app/api/health.py`)

| Method & Path | Auth | Response |
|---|---|---|
| `GET /health` | None | `{"status": "ok", "docker": "connected", "server_version": "27.5.1"}` (or `"status": "degraded"`, `"docker": "disconnected"`, `"error": "..."`) |
| `GET /health/images` | Secret | Cached `ImageUpdateService` report (same shape as `/health/images/check`) |
| `POST /health/images/check` | Secret | Forces manifest refresh (`releases/{LABOPS_CHANNEL}.json` with ETag) and compares local `RepoDigests` against upstream `digest` |
| `POST /health/images/pull-labs` | Secret | Pulls outdated/missing `lab` images only (never restarts running `app` containers); returns `{"pulled": [...], "failed": [{"key": "...", "error": "..."}], "status": <report>}` |

`ImageUpdateService` status payload (`GET /health/images`, `POST /health/images/check`):
```json
{
  "has_update": false,
  "requires_app_restart": false,
  "has_lab_updates": false,
  "channel": "preview-fix-audit-remediation",
  "release_version": "fix-audit-remediation-06a4b9a",
  "published_at": "2026-11-30T08:14:35.644290+00:00",
  "checked_at": "2026-11-30T08:20:06.565016+00:00",
  "check_interval_seconds": 900,
  "outdated_count": 0,
  "missing_count": 0,
  "dangling_count": 0,
  "update_command": "labops stop && labops update && labops start",
  "error": null,
  "images": [
    {
      "key": "frontend",
      "name": "Frontend Service",
      "category": "app",
      "remote": "public.ecr.aws/i9t1l0m7/labops-frontend:fix-audit-remediation",
      "alias": null,
      "status": "up_to_date",
      "update_available": false,
      "upstream_digest": "sha256:...",
      "local_digests": ["sha256:..."],
      "size_bytes": 196000000
    }
  ],
  "local_images": []
}
```
- `status` values: `"up_to_date"`, `"outdated"`, `"missing"`, `"local_build"` (no `RepoDigests`).
- Retired key `"content-sync"` is ignored.

---

### 2.2 Lab Lifecycle & Exec (`orchestrator/app/api/labs.py`, `models/session.py`)

All `/labs/*` endpoints except `/labs/{session_id}/proxy/{port}*` require `verify_orchestrator_secret`.

#### `LabSession` model
```json
{
  "session_id": "9b2dca99f974",
  "lab_type": "custom",
  "lab_id": "lab-1",
  "container_id": "669929ab24a9",
  "container_name": "labops-lab-9b2dca99f974",
  "status": "running",
  "created_at": "2026-11-30T08:29:31.628861Z",
  "user_id": "local-developer",
  "expires_at": "2026-11-30T09:09:31.628861Z",
  "remaining_seconds": 2396
}
```
- `status` enum: `"starting"`, `"running"`, `"stopping"`, `"stopped"`, `"error"`.
- Labels attached to containers: `com.labops.user_id`, `com.labops.course_id`, `com.labops.lab_id`.
- Background sweeper destroys lab containers older than `LAB_TIMEOUT_MINUTES` (`40` min).
- `MAX_CONCURRENT_LABS` (`5`): tears down existing lab containers when limit is reached before starting a new one.

#### Endpoints

| Method & Path | Request | Response / Behavior |
|---|---|---|
| `POST /labs` | `{"lab_id", "image", "user_id", "course_id", "module_id", "apt_packages", "pre_pull", "setup": [{"command": "..."}]}` | Guarded by `global_provisioning_lock`. Reuses existing running container matching `(user_id, lab_id)` labels if present. Otherwise starts container (`sysbox-runc` or `privileged`), runs `pre_pull` (after `wait_for_docker`), runs `setup` commands as `root`, `chown -R student:student /home/student`, activates `/usr/local/labs/{n}` symlinks if present, starts detached `tmux` session `"lab"` as `student`, returns `LabSession`. |
| `GET /labs` | — | Returns `{"labs": [<container_info + session_id/lab_type/lab_id/status>], "active_sessions": N}`. The frontend normalizes this envelope to an array in `api.labs.list()`. |
| `GET /labs/by_key?user_id=...&lab_id=...` | Query params | Finds containers matching `com.labops.user_id` + `com.labops.lab_id`, recovers `LabSession` into `sessions`, returns newest `LabSession` or `404`. |
| `GET /labs/{session_id}` | — | Returns `LabSession` or `404`. |
| `POST /labs/{session_id}/activate` | `{"lab_id": "lab-N"}` | Runs `activate_lab` (`lab_id_to_number`), updates `session.lab_id`, returns `LabSession`. |
| `POST /labs/{session_id}/stop` | — | Stops container (`timeout=10`), sets `status="stopped"`, returns `LabSession`. |
| `POST /labs/{session_id}/resume` | — | Starts stopped container, sets `status="running"`, returns `LabSession`. |
| `DELETE /labs/{session_id}` | — | Force-removes container + volumes (`v=True`), deletes from `sessions`, returns `{"detail": "Lab '<id>' destroyed"}`. |
| `POST /labs/{session_id}/exec` | `{"command": "...", "user": "student"}` | Runs `["/bin/bash", "-c", command]` (via `sudo -u student` when non-root so supplementary groups like `docker` apply). Returns `{"command", "exit_code", "output"}`. |
| `POST /labs/{session_id}/inspect` | `{"path": "...", "check": "exists\|permissions\|owner\|contains"}` | Runs `test -e`, `stat -c %a`, `stat -c %U:%G`, or `cat` as `student`. Returns `{"path", "check", "result"}`. (`400` on unknown check). |
| `POST /labs/{session_id}/validate` | — | Executes `/bin/bash /usr/local/checks/validator.sh` as `root` and returns parsed JSON stdout. *(Frontend `api.ts` currently validates tasks via `POST /labs/{session_id}/exec` instead.)* |
| `GET /labs/{session_id}/ports/{port}` | — | Checks inner `docker ps --format {{.Ports}}` then TCP connect to container IP / name (`0.5s` timeout). Returns `{"open": bool, "port": int, "container"?: str}`. |
| `GET /labs/{session_id}/open-ports` | — | Scans inner `docker ps`, `/proc/net/tcp{,6}` (`st == 0A`, excluding `22, 2375, 2376, 12000`), and common candidate ports (`80, 443, 3000, 3001, 4000, 5000, 5173, 8000, 8080, 8081, 8888, 9000, 9090, 9091`). Returns `{"open_ports": [int], "session_id": str, "container": str}`. |
| `ANY /labs/{session_id}/proxy/{port}[/{path}]` | No auth | HTTP reverse-proxy to `http://{host_target}:{port}/{path}` (`5s` timeout, `502` JSON on connection error). |

---

### 2.3 Demo Lifecycle (`orchestrator/app/api/demos.py`)

Demos are disposable, ungraded containers addressed by Docker labels (`com.labops.user_id`, `com.labops.demo_id`) with prefix `labops-demo-` and a `DEMO_TIMEOUT_MINUTES` (`30` min) sweeper.

| Method & Path | Auth | Request / Behavior | Response |
|---|---|---|---|
| `POST /demos` | Secret | `{"demo_id", "image", "user_id", "course_id", "module_id", "pre_pull"}`. Per-`(user_id, demo_id)` mutex + `global_provisioning_lock`. Destroys & recreates if existing container image mismatches `resolve_image(...)`. Waits for inner Docker if `docker` binary exists or `pre_pull` non-empty; ensures `usermod -aG docker student`. | Reused: `{"name", "status", "container_id", "reused": true}`<br>Created: `{"name", "status", "container_id"}` |
| `GET /demos/by_key?user_id=...&demo_id=...` | Secret | Returns newest **running** container matching labels, or `404`. | Container info dict |
| `POST /demos/{name}/exec` | Secret | `{"command", "user": "root", "user_id": ""}`. `{name}` may be container name or `demo_id`. Returns `409` if container is not running. | `{"exit_code": int, "output": str}` |
| `POST /demos/{name}/reset?user_id=...` | Secret | `{name}` may be container name or `demo_id`. Destroys container if present (no-op if gone). | `{"status": "destroyed"}` |
| `DELETE /demos/{name}?user_id=...` | Secret | `{name}` may be container name or `demo_id`. Destroys container if present (no-op if gone). | `{"status": "destroyed"}` |
| `GET /demos/{name}/ports/{port}?user_id=...` | Secret | TCP connect probe (`0.3s` timeout). | `{"open": bool, "port": int, "container"?: str}` |
| `ANY /demos/{name}/proxy/{port}[/{path}]?user_id=...` | No auth | Proxies HTTP to `http://{host_target}:{port}/{path}`. | Proxied response or `502` JSON |

---

### 2.4 WebSocket Terminal (`orchestrator/app/websocket/terminal.py`)

Endpoint: `WS /ws/terminal`

1. **Auth Handshake (First Message)**
   - Client (`LabTerminal.tsx`) connects and immediately sends JSON:
     ```json
     {"type": "auth", "token": "<ws_token_json_string>"}
     ```
   - `ws_token` is a JSON-encoded claim string:
     - Lab: `{"token": "<secret>", "session_id": "<sid>", "kind": "lab"}`
     - Demo: `{"token": "<secret>", "demo_id": "<demo_id>", "user_id": "<user_id>", "kind": "demo"}`
2. **Close Codes**
   - `4001`: Missing or invalid `ORCHESTRATOR_SECRET`
   - `4003`: Session/demo container not found (`Session mismatch`)
   - `4009`: Target container exists but is not `running`
   - `1011`: Internal error
3. **Session & PTY Streaming**
   - Attaches inside the container via `root` + `sudo -H -u student` to `tmux` session `"lab"` (for labs) or `"demo"` (for demos), creating the detached session if missing, enabling `mouse on`, `history-limit 5000`, `set-clipboard on`, and recording the attach PID in `/tmp/.tmux_attach_*.pid`.
   - On WebSocket disconnect/idle (`60s` idle timeout, `10s` send timeout), kills the recorded `tmux attach-session` PID cleanly without killing the `tmux` session or container.
4. **Frame Types**
   - **Client → Server**:
     - Raw bytes / UTF-8 text → written to PTY stdin
     - `{"type": "resize", "cols": 80, "rows": 24}` → resizes Docker exec PTY
     - `{"type": "ping"}` → server replies `{"type": "pong"}` (text JSON frame)
   - **Server → Client**:
     - Binary frames → raw PTY stdout/stderr bytes (including OSC 52 clipboard sequences)
     - Text JSON frame `{"type": "pong"}` → ignored by `xterm.write`

---

## 3. Frontend Local-Content & User-State Contracts (`next-app/app/api/*`)

These endpoints currently run inside Next.js API routes and must be ported to the Go unified backend before enabling `output: 'export'`:

### 3.1 Local Content (`/api/local-content/*`, backed by `~/.labops/content`)

| Method & Path | Response |
|---|---|
| `GET /api/local-content/version` | `{"version": "<string>"}` with `Cache-Control: no-store, no-cache, must-revalidate, proxy-revalidate` (`"dev-local"` fallback if missing) |
| `GET /api/local-content/catalog` | JSON array of `CourseCatalogEntry` objects (`200`) |
| `GET /api/local-content/courses/{courseId}` | Full `ContentCourse` JSON (`modules`, `chapters`, `labs`, `items`, `spec`, etc.) or `404` |
| `GET /api/local-content/courses/{courseId}/assets/{...assetPath}` | Binary file with resolved MIME type (`Cache-Control: public, max-age=86400, stale-while-revalidate=3600`) or `404` |
| `GET /api/local-content/chapters/{courseId}/{chapterId}` | `{"content": "<markdown>"}` or `404 {"content": null, "error": "..."}` |
| `GET /api/local-content/labs/{courseId}/{labId}/config` | Parsed `lab.yaml` JSON object or `404` |
| `GET /api/local-content/labs/{courseId}/{labId}/instructions` | `{"lab_id", "title", "module_id", "chapter_id", "instructions": "<markdown>\|null"}` or `404` |
| `GET /api/local-content/labs/{courseId}/{labId}/tasks` | `{"lab_id": "<labId>", "tasks": [...]}` or `404` |

### 3.2 User State (`/api/user/*`, backed by `~/.labops/user_state.json`)

Default user state document (`version: 1`):
```json
{
  "version": 1,
  "profile": {
    "userId": "local-developer",
    "displayName": "Local Developer",
    "createdAt": "...",
    "updatedAt": "..."
  },
  "enrolledCourses": [],
  "courseProgress": {},
  "labProgress": {}
}
```

| Method & Path | Request | Response |
|---|---|---|
| `GET /api/user/state` | — | Full `UserStateDocument` |
| `POST /api/user/state` | `{"displayName"?: "..."}` | Updated `UserStateDocument` |
| `POST /api/user/enroll` | `{"courseId": "..."}` | `{"status": "enrolled", "courseId": "...", "state": <UserStateDocument>}` (`400` if `courseId` missing) |
| `POST /api/user/progress` | `{"courseId", "moduleId", "chapterId"?, "labId"?, "status"?: "completed"}` | `{"status": "ok", "progress": <courseProgress[courseId]>}` or `{"status": "ok", "labsProgress": <labProgress[courseId]>}` (`400` if missing fields) |

---

## 4. Container Image Resolution (`orchestrator/app/services/docker_service.py`)

`resolve_image(image, module_id, course_id)` maps aliases (e.g. `ubuntu` → `labops-ubuntu:latest`, `centos` / `linux-fundamentals` → `labops-centos:latest`, `docker` → `labops-docker:latest`, `docker-fundamentals` → `labops-docker-fundamentals:latest`, `docker-build` → `labops-docker-build:latest`, `git` / `git-fundamentals` → `labops-git-fundamentals:latest`). If missing locally, falls back to on-demand pull from `${ECR_PUBLIC_REGISTRY}/{image}:${IMAGE_TAG}` and tags the local `:latest` alias.

---

## 5. Contract Mismatch Status

All mismatches found during the original live contract audit are resolved:

1. **`GET /labs` shape (`labs.py` vs. `api.ts` / `Navbar.tsx`)** — resolved: `GET /labs` remains an object envelope, and `api.labs.list()` now normalizes both `{"labs": [...]}` and legacy array responses to `LabListEntry[]`. `Navbar.tsx` additionally guards with `Array.isArray`.
2. **`POST /demos/{demoId}/reset` missing (`api.ts` vs. `demos.py`)** — resolved: `POST /demos/{name}/reset?user_id=...` destroys the live demo container idempotently and returns `{"status": "destroyed"}`.
3. **`DELETE /demos/{name}` returns `null` (`demos.py` vs. `api.ts`)** — resolved: `destroy_demo` returns `{"status": "destroyed"}`.
4. **`/schemas/*` not routed in `proxy/nginx.conf`** — resolved: Nginx and the Go control plane both proxy `/schemas` and `/schemas/*` to the orchestrator.
