# Deployment & Distribution Guide

This guide covers local machine runtime requirements, CDN artifact distribution, and security considerations for LabOps.

## 1. LabOps Core Runtime Requirements

LabOps runs as a native Go daemon (`labops`) with the Next.js UI embedded. Lab and demo containers require Docker Engine with `sysbox-runc` registered. On Windows, the CLI selects a WSL2 Linux distribution with `systemd` and uses its Docker Engine; on Linux, it uses the local Docker Engine.

### Setup

1. On Windows, install a WSL2 Linux distro with `systemd` enabled. On Linux, use a supported distribution.
2. Run `labops setup` to install and configure Docker Engine and Sysbox in the selected WSL2 distro or on the Linux host.
3. Run `labops doctor` and confirm both the Docker Engine and Sysbox checks pass.
4. Run `labops start`. Startup stops with an error if Sysbox is unavailable.

## 2. Local Application

The Go daemon serves the embedded static UI, local content and progress APIs, lab orchestration, and terminal WebSockets. The local Gitea container (`labops-git-server`) provides a Git remote for exercises.

- The daemon listens locally on port `3000` by default (configurable via `LABOPS_API_PORT`).
- Gitea listens on host port `3001` (proxied at `/git/*`); its database and repositories persist under `~/.labops/git-data`.
- Course content is synced from the configured CloudFront CDN and cached under `~/.labops/content`.

## 3. Artifact Distribution (AWS S3, CloudFront & ECR Public)

- **S3 & CloudFront:** Curriculum bundles (`latest.json`, `published/{version}/content.tar.gz`, `manifest.json`), release manifests (`releases/{channel}.json`), and compiled `labops` binaries are stored in S3 and distributed via Amazon CloudFront.
- **Amazon ECR Public:** Base lab images (`labops-ubuntu`, `labops-centos`, `labops-docker`, `labops-docker-fundamentals`, `labops-docker-build`, `labops-git-fundamentals`) and `labops-git-server` are published to ECR Public and pulled by digest when a digest is present in the release manifest.

## 4. Security Considerations

1. **Isolated Lab Network:** Sysbox containers (`labops-lab-*`, `labops-demo-*`) attach to the `labops-net` bridge network. In hosted or shared-VM deployments, block routing from container bridge networks to cloud metadata endpoints (such as AWS IMDS `169.254.169.254`).
2. **Orchestrator Secret & Terminal Tokens:** Local runs default `ORCHESTRATOR_SECRET` to `local-dev-super-secret` (matching `NEXT_PUBLIC_ORCHESTRATOR_SECRET`). Any shared or remote deployment must set a strong `ORCHESTRATOR_SECRET` or issue short-lived per-session tokens.
3. **Resource Limits:** In multi-user or hosted environments, enforce CPU, memory, and PID limits on Sysbox containers to prevent noisy-neighbor exhaustion.
