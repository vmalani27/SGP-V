# LabOps Documentation

Documentation for **LabOps**, a local-first interactive DevOps learning platform. All services run on the learner's machine with zero cloud compute required during study.

## 1. Philosophy & Architecture

| Doc | What it covers |
| --- | --- |
| [Architecture & Tools](1-philosophy/architecture-and-tools.md) | Core philosophy for the native Go control plane, embedded UI, Sysbox isolation, and local-first storage. |
| [Architecture](architecture.md) | High-level runtime topology of the Go daemon, embedded UI, Git server, and Sysbox sandboxes. |
| [System Architecture](architecture/system-architecture.md) | Deployment topology, CI/CD artifact delivery, and end-to-end lab execution sequence. |
| [Control-Plane Contracts](architecture/control-plane-contracts.md) | HTTP, WebSocket, auth, local-content, and user-state API contracts. |

## 2. Development & Operations

| Doc | What it covers |
| --- | --- |
| [Setup Guide](2-development/setup.md) | Prerequisites (Go, Node.js, WSL2/Linux Docker Engine + Sysbox), starting the daemon, and verification. |
| [Development Guide](2-development/development.md) | Building from source, UI/Go/content workflows, cross-compiling releases, and runtime defaults. |
| [LabOps Core Developer Guide](2-development/labops-core.md) | `core/` module layout, command-to-package map, build invariants, and testing policy. |
| [Core Packages](2-development/core-packages.md) | Package-by-package map of `core/internal/`. |
| [Base Images](2-development/base-images.md) | Build inputs for the daemon, embedded UI, Gitea, and student lab images. |
| [Testing](2-development/TESTING.md) | Go unit/vet checks, WebSocket regression tests, content validation, and smoke checks. |
| [Vagrant VM Testing](2-development/vagrant-testing.md) | Dual-mode (`prod` bare-VM `curl \| bash` + `local` build) Vagrant harness and E2E test suite. |

## 3. Content Creation & Pipeline

| Doc | What it covers |
| --- | --- |
| [Content Authoring](3-content-creation/CONTENT-AUTHORING.md) | Writing courses, modules, chapters, labs, and task validation using outcome-based prompts. |
| [Content Pipeline](3-content-creation/CONTENT-PIPELINE.md) | Canonical `content-v2/` schema, validation, manifest packaging, and local sync behavior. |
| [CI/CD Pipeline](3-content-creation/CI-CD-PIPELINE.md) | GitHub Actions workflows publishing curriculum bundles and binaries to S3/CloudFront and images to ECR Public. |

## 4. Deployment & Compatibility

| Doc | What it covers |
| --- | --- |
| [Deployment Guide](4-deployment/deployment-guide.md) | Local runtime requirements, CDN distribution, and sandbox security notes. |
| [Why Self-Hosted Runners](4-deployment/why-self-hosted-runners.md) | Design rationale for self-hosted CI/CD build infrastructure. |
| [Sysbox Compatibility Matrix](5-future-tasks/investigate-compatiblity-matrix-linux.md) | Kernel, Docker CE, and Sysbox compatibility qualification plan. |

## Codebase at a Glance

```
SGP-V/
├── core/                # Native Go control plane, embedded UI, and `labops` binary
├── next-app/            # Next.js frontend — statically exported into core/internal/ui/dist
├── lab-images/          # Dockerfiles for student lab & demo environments
├── content-v2/          # Canonical course content (Git, Docker, Linux courses & labs)
├── scripts/             # Content validation, manifest generation, and image registry scripts
├── docs/                # Documentation suite
└── .github/workflows/   # CI/CD (content publish, image build, binary release)
```
