# Frontend (Next.js)

The UI layer for LabOps. Embedded static export runs inside the Go daemon on
`http://localhost:3000`; no separate Nginx or Node.js process is required at
runtime.

---

## 100 % local‑first

- **User progress & state** – persisted to `~/.labops/user_state.json` on the host;
  no cloud database (Firebase/Firestore) required.
- **Course content** – synced from AWS CloudFront CDN (or bundled locally) into
  `~/.labops/content`; served read‑only to the UI from the host filesystem.
- **Lab containers & terminal** – the browser connects directly to the Go daemon’s
  WebSocket endpoint (`/ws`); the daemon proxies to the sandbox container.  There
  is no intermediate cloud backend in the lab execution path.

---

## What it does

| Responsibility | Implementation |
|---|---|
| **Local user state** | `lib/user-store.ts` reads/writes user profiles, course enrollments,
  chapter completions, and lab progress directly to `user_state.json`. |
| **Local content serving** | `lib/content-local.ts` and `lib/content-server.ts` read
  `catalog.json`, courses, modules, chapters, and lab definitions directly from
  `/app/.content`. |
| **Course catalog & TOC** | Served locally via `/api/local-content/catalog` and
  `/api/local-content/courses/[id]`. |
| **Chapter viewer** | Interactive slide reader (`SlideReader.tsx`), markdown theory
  rendering, comprehension quizzes (`QuizSection.tsx`), and guided inline demos
  (`DemoTerminal.tsx`). |
| **Lab lifecycle & execution** | State machine (`LabBriefing.tsx` → `ProvisioningBoot.tsx`
  → `LabClient.tsx`), calling the daemon API (`POST /labs/{id}/exec`,
  `POST /labs/{id}/lifecycle`). |
| **Interactive terminal** | High‑performance xterm.js terminal with auto‑fit, OSC 52
  copy/paste, and WebSocket connection to the daemon (`/ws/terminal`). |
| **Task validation** | Evaluates tasks (`multiple_choice`, `terminal_action`, `port_check`);
  validation commands execute inside the student’s lab container via the daemon’s
  exec endpoint, with logic matching the client‑side expectations. |

---

## Architecture & data flow

```mermaid
flowchart TB
    Student(["Student Browser"])
    Daemon(["Go daemon\n(:3000)\nembed UI"])
    Content[["Host filesystem\n~/.labops/content"]]
    State[["Host filesystem\n~/.labops/user_state.json"]]

    Student -->|HTTP & WS| Daemon
    Daemon -->|embed| UI
    Daemon -->|serve| Content
    Daemon -->|serve| State
```

All traffic stays on `localhost`; there is no Nginx reverse proxy, no Docker
compose network, and no external API host required for day‑to‑day operation.

---

## Validation flow

1. Frontend reads the active task from local content (`/api/local-content/labs/{id}/tasks`).
2. Student completes the task in the embedded terminal.
3. Frontend dispatches validation to `POST /labs/{sessionId}/exec` via the daemon.
4. Daemon executes the test inside the sandbox container and returns `{exit_code, output}`.
5. Frontend verifies the exit code, regex pattern, exact‑match, or output line count.
6. On success, state is updated locally in `user_state.json` and the lab container
   is torn down via `DELETE /labs/{sessionId}`.

---

## Tech stack

- **Framework**: Next.js 15 (standalone output, App Router)
- **UI**: React 19, TypeScript, Tailwind CSS 3, Lucide React
- **Terminal**: xterm.js + WebLinks + Fit + OSC 52 clipboard integration
- **Content parsing**: `js-yaml` for YAML metadata, custom Markdown slide parser
- **Storage**: Node.js filesystem I/O for `user_state.json` and static content files

---

## Local development setup

```bash
cd next-app
npm install
npm run dev   # runs Next.js dev server (CHOKIDAR_USEPOLLING=true)
```

Open <http://localhost:3000> in a browser.  The dev server proxies API
calls to the concurrently running daemon (`http://localhost:3000`); no extra
configuration is needed when running both the daemon and the dev server on the
same machine.

---

## Environment variables

Default values are provided in `.env.sample` (also used by the daemon):

```env
# Orchestrator configuration
NEXT_PUBLIC_ORCHESTRATOR_URL=          # blank when behind same‑origin daemon
INTERNAL_ORCHESTRATOR_URL=http://host.docker.internal:4000  # only needed for
                                                                 # Docker‑in‑Dind labs
NEXT_PUBLIC_ORCHESTRATOR_SECRET=local-dev-super-secret

# Local storage paths (overridable)
USER_DATA_DIR=/app/.user_data          # contains user_state.json
CONTENT_LOCAL_DIR=/app/.content        # contains unpacked courses & catalog.json
```

When the daemon is started (`labops start`), it reads the same environment
variables from its own `.env` file; the values should match between the daemon
and the frontend for WS authentication and content‑path resolution.

---

## Key files & directory structure

```
next-app/
├ app/
│   ├ api/
│   │   ├ local-content/                 # Local filesystem content APIs
│   │   └── user/                        # User state & progress endpoints
│   ├ courses/[courseId]/                # Syllabus, module tree, chapter player
│   │   ├ chapters/[chapterId]/page.tsx
│   │   └─ labs/[labId]/page.tsx         # Lab briefing, provision boot, terminal
│   ├ dashboard/page.tsx                 # Enrolled courses & catalog overview
│   ├ layout.tsx, globals.css
│   └─ middleware.ts
├ components/
│   ├ ChapterClient.tsx                  # Markdown slide renderer
│   ├ LabClient.tsx                      # Lab lifecycle state coordinator
│   ├ LabTerminal.tsx                    # xterm.js WebSocket terminal component
│   ├ LabTaskRenderer.tsx                # Task step‑through engine
│   └─ …
├ lib/
│   ├ user-store.ts                      # Local user profile & progress manager
│   ├ content-local.ts                   # Reads local content directory
│   ├ content-server.ts                  # Server‑side catalog / course helper
│   ├ task-types.ts                      # Task validation interfaces
│   └─ api.ts                            # Orchestrator & local content API clients
├ Dockerfile
└─ package.json
```

*The Dockerfile is only needed when building a custom container; the default
runtime is the embedded static export inside the Go daemon.*
