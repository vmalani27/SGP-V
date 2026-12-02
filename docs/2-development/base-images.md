# Build and Runtime Images

The native Go daemon (`labops`) owns the local control plane and embeds the static Next.js UI. Docker runs the local Git companion server and isolated student lab/demo containers. Lab image definitions live in `lab-images/`, and the Go orchestrator pulls and launches those images with `sysbox-runc`.

## Build Inputs

| Artifact | Build input | Result |
| --- | --- | --- |
| `labops` daemon binary | Go toolchain (1.22+) on the build machine; `core/build.sh` or `core/build.bat` runs `go build` with `CGO_ENABLED=0`. | Standalone native binary (`labops` / `labops.exe`) with the static UI embedded. |
| Static Next.js UI | Node.js and npm on the build machine; `core/build.sh` / `core/build.bat` runs `npm ci` and `npm run build` in `next-app/`. | `next-app/out/`, copied into `core/internal/ui/dist/` and embedded via `//go:embed all:dist`. |
| Student lab images | Docker Buildx and Dockerfiles in `lab-images/`; CI workflows build and publish them to Amazon ECR Public. | Runtime images listed below, managed by the Go lifecycle and orchestrator. |

## Runtime Images

| Role | Image | Notes |
| --- | --- | --- |
| Local Git server | `public.ecr.aws/i9t1l0m7/labops-git-server:latest` | Started by `labops start` on host port `3001` (container port `3000`) and proxied at `/git/*`. Its database and repositories persist under `~/.labops/git-data`. |
| Linux lab base environments | `labops-ubuntu`, `labops-centos` | Ubuntu 22.04 and CentOS Stream 9 base student environments with `systemd` (PID 1) and `sudo`. |
| Specialized lab environments | `labops-docker`, `labops-docker-fundamentals`, `labops-docker-build`, `labops-git-fundamentals` | Preconfigured student environments for Docker-in-Docker (`systemd` + nested `dockerd`) and Git exercises. |
