# LabOps — DevOps Learning Platform

**LabOps** is a local‑first, open‑source platform for hands‑on DevOps education.
All services run on the student’s machine; there are no cloud back‑ends, no
Firebase, and no per‑student cloud compute costs.

## Core concepts

- **Authentic terminal in the browser** — real Linux command line, zero local
  dependencies.
- **Breakable playgrounds** — full root access inside ephemeral containers;
  everything is walled off from the host.
- **Instant, step‑by‑step grading** — the orchestrator validates work by running
  commands inside the container and returns a pass/fail with hints.
- **Try commands as you read** — embedded mini‑terminals next to instructional
  text.
- **Zero waiting** — labs boot in seconds on commodity hardware.
- **Structured learning path** — courses are broken into chapters and tasks that
  track progress locally.

## Quick start (students)

```bash
# 1. Verify your machine supports virtualisation and Docker is running
labops doctor

# 2. Launch the workspace (starts the Go daemon, optional Git server, and
#    opens http://localhost:3000 in your browser)
labops start

# 3. Check status
labops status

# 4. Stop when finished
labops stop
```

## Development (contributors)

```bash
# 1. Clone the repo
git clone https://github.com/vmalani27/SGP-V.git
cd SGP-V

# 2. Build the CLI binary (Linux/macOS)
./core/build.sh        # or ./core/build.bat on Windows

# 3. Start the platform from source
./labops start

# 4. Open http://localhost:3000 to view the UI and start labs
```

### Build options

- `./core/build.sh all` – cross‑compile Linux/amd64, darwin/amd64, windows/amd64.
- `./core/build.sh` – build for the current OS/arch only.
- Preview binaries can be built with custom `ldflags` (see `core/build.sh`
  comments).

## Architecture (current stack)

The platform is a **single Go process** (`labops`) that:

- Embeds a static Next.js UI (`next-app/out`).
- Serves HTTP APIs (`/health`, `/labs`, `/demos`, `/schemas`, `/ws`,
  `/git/*`).
- Runs a content‑sync loop that polls AWS CloudFront for new curriculum
  releases (SHA256‑verified).
- Optionally starts a Git server (Gitea) on port `3001` when a data directory
  is present.

No separate containers, No Firebase, No Vagrant, No Python backend are required
for a basic local‑first run.

## Status

- ✅ 100 % local‑first – no remote databases or cloud services.
- ✅ Static CloudFront CDN for curriculum distribution.
- ✅ Automated content‑sync daemon (Go, < 8 MB RAM idle).
- ✅ Unified gateway on `http://localhost:3000`.
- ✅ Zero‑plumbing CLI (`labops`).
- ✅ Interactive lab sandboxes with tmux‑backed terminal persistence.

## Roadmap (in progress)

- Complete validation test suites for advanced persistent‑storage and Kubernetes modules.
- Course‑content immutability enforcement (`structuralHash` runtime validation).
- Offline bundle preloader for environments without internet access.
