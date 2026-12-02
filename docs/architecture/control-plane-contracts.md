# Control-Plane Contracts — SGP-V (LabOps)

HTTP, WebSocket, local-content, and user-state API contracts served by the LabOps Go daemon.

## Base URL

```
http://localhost:3000
```

Port defaults to `3000` and can be overridden with `LABOPS_API_PORT`.

## Orchestrator & Health Routes

| Method | Path | Description | Auth |
| --- | --- | --- | --- |
| `GET` | `/health` | Daemon & Docker Engine liveness probe (`{"status":"ok"\|"degraded","docker":"connected"\|"disconnected",...}`). | none |
| `GET` | `/health/images` | Cached release-manifest and local image digest drift report. | `ORCHESTRATOR_SECRET` |
| `POST` | `/health/images/check` | Refresh release manifest from CDN and recompute image status. | `ORCHESTRATOR_SECRET` |
| `POST` | `/health/images/pull-labs` | Pull outdated or missing lab images from ECR Public. | `ORCHESTRATOR_SECRET` |
| `GET` | `/schemas/yaml` | Return the lab JSON Schema (`lab-schema.json`). | `ORCHESTRATOR_SECRET` |
| `GET` | `/schemas/sample` | Download the reference `lab-sample.yaml`. | `ORCHESTRATOR_SECRET` |
| `POST` | `/labs` | Start or reuse a lab container for `user_id` + `lab_id`, run setup, and return session metadata. | `ORCHESTRATOR_SECRET` |
| `GET` | `/labs` | List lab containers and active session count. | `ORCHESTRATOR_SECRET` |
| `GET` | `/labs/by_key` | Resolve an existing lab session by query params `user_id` and `lab_id`. | `ORCHESTRATOR_SECRET` |
| `GET` | `/labs/{session_id}` | Get current status and remaining TTL for a lab session. | `ORCHESTRATOR_SECRET` |
| `POST` | `/labs/{session_id}/activate` | Symlink lab scripts/instructions inside a running lab container. | `ORCHESTRATOR_SECRET` |
| `POST` | `/labs/{session_id}/stop` | Pause/stop a running lab container. | `ORCHESTRATOR_SECRET` |
| `POST` | `/labs/{session_id}/resume` | Resume a stopped lab container. | `ORCHESTRATOR_SECRET` |
| `DELETE` | `/labs/{session_id}` | Destroy a lab container and remove its session. | `ORCHESTRATOR_SECRET` |
| `POST` | `/labs/{session_id}/exec` | Run a shell command inside a lab container (used by task validation). | `ORCHESTRATOR_SECRET` |
| `POST` | `/labs/{session_id}/inspect` | Check file existence, permissions, ownership, or content inside a lab container. | `ORCHESTRATOR_SECRET` |
| `POST` | `/labs/{session_id}/validate` | Run `/usr/local/checks/validator.sh` inside a lab container. | `ORCHESTRATOR_SECRET` |
| `GET` | `/labs/{session_id}/ports/{port}` | Check whether a port is listening or published inside a lab container. | `ORCHESTRATOR_SECRET` |
| `GET` | `/labs/{session_id}/open-ports` | List open/published ports inside a lab container. | `ORCHESTRATOR_SECRET` |
| `ANY` | `/labs/{session_id}/proxy/{port}[/{path...}]` | HTTP reverse proxy to a port inside a running lab container. | none |
| `POST` | `/demos` | Start or reuse a disposable demo container by `user_id` + `demo_id`. | `ORCHESTRATOR_SECRET` |
| `GET` | `/demos/by_key` | Look up a running demo container by query params `user_id` and `demo_id`. | `ORCHESTRATOR_SECRET` |
| `POST` | `/demos/{name}/exec` | Run a command inside a demo container. | `ORCHESTRATOR_SECRET` |
| `POST` / `DELETE` | `/demos/{name}/reset` · `/demos/{name}` | Destroy a demo container. | `ORCHESTRATOR_SECRET` |
| `GET` | `/demos/{name}/ports/{port}` | Check whether a port is listening inside a demo container. | `ORCHESTRATOR_SECRET` |
| `ANY` | `/demos/{name}/proxy/{port}[/{path...}]` | HTTP reverse proxy to a port inside a running demo container. | none |

## WebSocket Route

| Endpoint | Description | Handshake & Protocol |
| --- | --- | --- |
| `WS` `/ws/terminal` | Interactive terminal attached to a container's `tmux` session (`lab` or `demo`). | First WebSocket frame must be JSON auth: `{"type":"auth","token":...}` where `token` carries `ORCHESTRATOR_SECRET` plus either `{kind:"lab",session_id}` or `{kind:"demo",demo_id,user_id}`. Control frames support JSON `{"type":"resize","cols":N,"rows":N}` and `{"type":"ping"}` → `{"type":"pong"}`; terminal output is streamed as binary frames. Close codes: `4001` (invalid token), `4003` (missing session), `4009` (container not running). |

## Local Content & User-State APIs

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/api/local-content/version` | Return installed local content version (`{"version":"..."}`). |
| `GET` | `/api/local-content/catalog` | Return course catalog entries from `~/.labops/content`. |
| `GET` | `/api/local-content/courses/{courseId}` | Return full course metadata, modules, chapters, and labs. |
| `GET` | `/api/local-content/courses/{courseId}/assets/{assetPath...}` | Serve course static assets from the local content store. |
| `GET` | `/api/local-content/chapters/{courseId}/{chapterId}` | Return chapter metadata and Markdown body. |
| `GET` | `/api/local-content/labs/{courseId}/{labId}/config` | Return resolved `lab.yaml` configuration and environment. |
| `GET` | `/api/local-content/labs/{courseId}/{labId}/instructions` | Return lab Markdown instructions. |
| `GET` | `/api/local-content/labs/{courseId}/{labId}/tasks` | Return lab task definitions. |
| `GET` / `POST` | `/api/user/state` | Read or update user profile in `~/.labops/user_state.json`. |
| `POST` | `/api/user/enroll` | Enroll the local user in a course. |
| `POST` | `/api/user/progress` | Record chapter or lab completion progress. |
| `ANY` | `/git/*` | Reverse proxy to the local Gitea server (`http://localhost:3001`). |

## Authentication / Shared Secret

- `ORCHESTRATOR_SECRET` (default `local-dev-super-secret`) is accepted via `Authorization: Bearer <secret>`, `X-Orchestrator-Secret`, `?token=<secret>`, or the first WebSocket auth frame.
- Additional accepted secrets can be supplied via `ALLOWED_ORCHESTRATOR_SECRETS` (comma-separated).
- The Next.js UI reads `NEXT_PUBLIC_ORCHESTRATOR_SECRET` (default `local-dev-super-secret`).
