# Content Pipeline (`content-v2/`)

End-to-end reference for the LabOps curriculum system: how `content-v2/` is structured, validated, packaged for CloudFront/S3, synced by the `labops` Go daemon into `~/.labops/content`, and served to the embedded Next.js UI.

## Runtime Architecture

| Component | Role |
| --- | --- |
| Validator | `scripts/validate_content.py` (CI gate and local authoring check) |
| Publisher | CI + `scripts/generate_manifest.py` → S3/CloudFront (`latest.json` + `published/{version}/...`) |
| Content Syncer | `core/internal/content/syncer.go` — polls `latest.json`, verifies SHA-256, extracts to `~/.labops/content` |
| Local Content Store | `core/internal/content/store.go` + `server/handlers_content.go` — serves `/api/local-content/*` |
| UI | Embedded Next.js static export (`next-app/`) fetching catalog, chapters, and labs from `/api/local-content/*` |
| Go Orchestrator | `core/internal/orchestrator/` — manages Sysbox lab/demo containers, `exec` validation, and `/ws/terminal` PTY sessions |

## Data Flow

```
content-v2/ (canonical source for authoring)
    │
    └──> CI (.github/workflows/)
           validate_content.py → generate_manifest.py → S3 + CloudFront
           (latest.json + published/{version}/{content.tar.gz, manifest.json})
           │
           ▼
LabOps Go Daemon (:3000)
    ├── Content Syncer (core/internal/content/syncer.go)
    │     1. Poll latest.json (startup + SYNC_INTERVAL, default 15m)
    │     2. Download published/{version}/content.tar.gz + manifest.json
    │     3. Verify artifact_sha256 (uncompressed tar) + per-file SHA-256
    │     4. Extract atomically to ~/.labops/content
    │
    ├── Embedded Next.js UI <-> /api/local-content/* & /api/user/*
    │     Serves catalog, TOC, chapters, lab instructions, tasks, and local progress
    │
    └── Go Orchestrator <-> Docker Engine + Sysbox
          POST /labs, POST /demos, POST /labs/{id}/exec, WS /ws/terminal
```

## 1. Canonical Folder Layout

```
content-v2/
  index.json                                # course catalog
  environments/
    {name}.yaml                             # shared env defs (docker-basic, linux-basic, ...)
  courses/{course-id}/
    course.yaml                             # course TOC — ordered module refs
    modules/{module-id}/
      module.yaml                           # module TOC — ordered `items`
      chapters/{chapter-id}.md              # theory markdown
      labs/{lab-id}/
        lab.yaml                            # tasks + environment reference
        instructions.md                     # lab intro markdown
```

## 2. File Templates

### `index.json` — course catalog

```json
{
  "version": "2.0",
  "courses": [
    {
      "id": "git-fundamentals",
      "title": "Git Fundamentals",
      "description": "From your first commit to advanced branching strategies and CI/CD integration.",
      "level": "beginner"
    }
  ]
}
```

| Field | Required | Notes |
| --- | --- | --- |
| `version` | yes | `"2.0"` |
| `courses[].id` | yes | lowercase alphanumeric + hyphens; unique |
| `courses[].title` | yes |  |
| `courses[].description` | yes |  |
| `courses[].level` | yes | `beginner` \| `intermediate` \| `advanced` |

### `courses/{id}/course.yaml` — course TOC

```yaml
id: git-fundamentals
title: Git Fundamentals
description: From your first commit to advanced branching strategies and CI/CD integration.
level: beginner
modules:
  - git-basics
  - branching-history
  - remote-collaboration
  - complete-workflow
```

### `courses/{id}/modules/{mod}/module.yaml` — module TOC

```yaml
id: git-basics
title: Git Basics
description: Learn the core concepts of version control and Git basics.
order: 1
items:
  - type: chapter
    id: chapter-1
  - type: lab
    id: lab-1
```

`items` defines the linear learning path; chapters and labs interleave in exact display order.

### `chapters/{id}.md` — theory markdown & `:::terminal-demo`

Plain Markdown. The first `#` heading provides the chapter title when omitted in `module.yaml`. Chapters can embed a live disposable terminal block:

```
:::terminal-demo
id: container-lifecycle          # REQUIRED — labels the demo container
image: labops-docker:latest
pre_pull:
  - alpine:latest
state:                            # optional live state chip in the header
  label: demo container
  command: docker inspect -f '{{.State.Status}}' demo 2>/dev/null || echo "not created"
steps:                            # ordered, guided click-to-insert commands
  - id: create-demo
    label: Create and start the container
    run: docker run -d --name demo alpine:latest sleep 300
    expect: |
      A long container ID is printed; the state chip flips to `running`.
:::
```

Each distinct `id` maps to one demo container per user, reused across slides in a chapter (preserving the `demo` tmux session and scrollback) and reclaimed after 30 minutes by the orchestrator's demo TTL sweeper.

### `labs/{lab-id}/lab.yaml` — lab definition

```yaml
id: lab-1
title: Hello World Container
difficulty: beginner
estimated_time: 10
xp: 50
tags: [docker, containers, fundamentals]
objectives:
  - Inspect the local image cache
  - Run a simple container
environment: docker-basic
tasks:
  - id: access-daemon
    title: Can you access the Docker daemon?
    prompt: Check whether the current user can reach the Docker daemon.
    type: multiple_choice
    options: [Yes, No]
    validation:
      expected_answer: "No"
    error_message: Docker should refuse the connection for now.
    hint: Run `docker ps` and inspect the permission error.

  - id: count-images
    title: Count images
    prompt: Ensure two images are loaded in the lab environment.
    type: terminal_action
    validation:
      expected_exit_code: 0
      command: "docker images -q | wc -l | tr -d ' ' | grep -qx 2"

completion:
  required_tasks: all
```

#### Task types

| Type | What the student does | Required `validation` fields |
| --- | --- | --- |
| `multiple_choice` | picks from `options` | `expected_answer` (static) or `command` (dynamic) |
| `terminal_action` | runs commands, clicks Check Answer | `command` + (`expected_exit_code` or `expected_output`) |
| `port_check` | checks a listening service | `command` |
| `file_check` | creates or edits a file | `path` + `contains` |

#### `validation.match_type`

| Value | Behavior |
| --- | --- |
| `contains` (default) | expected string is a substring of trimmed output |
| `exact` | output matches exactly (after trimming) |
| `regex` | regex match on trimmed output |
| `line_count` | output has exactly N lines |

When `expected_exit_code` is present, pass/fail is evaluated by command exit code and `match_type` is ignored.

### `environments/{name}.yaml`

```
# docker-basic.yaml
base_image: "labops-docker:latest"
pre_pull:
  - nginx:alpine
  - alpine:latest
```

## 3. Validation & Manifest Packaging

1. Run `python scripts/validate_content.py content-v2` (exit codes: `0` pass, `1` validation errors, `2` usage error).
2. CI runs `python scripts/generate_manifest.py content-v2/ out/` to emit: 
   ```
   latest.json                         # {version, artifact_sha256, published_at}
   published/{version}/content.tar.gz  # deterministic tar (mtime 0, uid/gid 0, mode 0644)
   published/{version}/manifest.json   # {version, files: [{path, sha256}]}
   ```
 
3. `artifact_sha256` is always the SHA-256 of the **uncompressed** tar stream so deterministic builds match across generator and Go syncer.

## 4. Runtime Serving & Validation Flow

- The Next.js UI fetches catalog, course structure, chapters, lab instructions, lab configs, and tasks from `/api/local-content/*` (backed by `core/internal/content/store.go`).
- Lab startup sends `{user_id, course_id, module_id, lab_id, image, apt_packages, pre_pull, setup}` to `POST /labs` (or resumes via `GET /labs/by_key`).
- Task validation in `next-app/lib/api.ts` dispatches by task type and runs container checks through `POST /labs/{session_id}/exec`.
- Terminal sessions connect over `WS /ws/terminal` with a first-message auth handshake.
- Student enrollment and progress persist locally via `/api/user/enroll` and `/api/user/progress` into `~/.labops/user_state.json`.

## 5. Course Structure Stability

Progress maps track completion by `{moduleId: {chapterId: "completed"}}` and `{moduleId: {labId: "completed"}}`. Keep existing module, chapter, and lab IDs stable when updating published courses; append new items rather than deleting or renaming active IDs.

## Related Docs

- [Documentation Index](../README.md)
- [Setup Guide](../2-development/setup.md)
- [Development Guide](../2-development/development.md)
- [Control-Plane Contracts](../architecture/control-plane-contracts.md)
