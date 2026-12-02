# LabOps System Architecture & Delivery Reference

Technical reference for the LabOps Go-native runtime, artifact delivery pipeline, and interactive lab execution flow.

## Technical Baseline

1. **Digest-Verified Image & Content Sync**:
   - In `core/internal/updater/update.go` and `core/internal/lifecycle/start.go`, managed images are pulled by immutable digest (`repo@sha256:...` via `dockerx.PullImageWithDigest`) when a digest is present in the release manifest, then tagged locally with `SyncImageTags`.
   - In `core/internal/content/syncer.go`, the background sync loop polls `latest.json`, downloads `content.tar.gz`, verifies `artifact_sha256` and per-file SHA-256 hashes against `manifest.json`, and updates `~/.labops/content`.
2. **Gitea Companion**:
   - `git-server` runs `public.ecr.aws/i9t1l0m7/labops-git-server:latest` on host port `3001` (container port `3000`) and is reverse-proxied at `/git/*` by the Go daemon.
3. **Sysbox Required for Lab Containers**:
   - Windows selects a WSL2 Linux distro with `systemd` and Docker Engine; native Linux uses its local Docker Engine.
   - Lab and demo containers always use `--runtime sysbox-runc`. If Sysbox is unavailable, startup fails fast without a privileged fallback.

## View 1: System Deployment & Runtime Topology

```mermaid
flowchart TB
    subgraph Host ["User Host Machine (Windows + WSL2 / Native Linux)"]
        Daemon["LabOps Go Daemon (:3000)
Embedded Next.js UI + Orchestrator + Content Sync"]

        subgraph Storage ["Persistent Local Storage (~/.labops)"]
            UserState["~/.labops/user_state.json"]
            ContentDir["~/.labops/content"]
            GitDataDir["~/.labops/git-data"]
        end

        subgraph DockerHost ["Docker Engine Daemon (dockerd)"]
            subgraph BridgeNet ["Docker Bridge Network: labops-net"]
                GitServer["Git Server (Gitea)
Container :3000 <-> Host :3001"]
                SysboxLab["Student Lab / Demo Container
Runtime: sysbox-runc
systemd + optional nested dockerd"]
            end
        end
    end

    Browser["User Web Browser"] -->|"HTTP / WS (:3000)"| Daemon
    Daemon -->|"Read/Write"| UserState
    Daemon -->|"Sync & Serve"| ContentDir
    Daemon -->|"/git/* Reverse Proxy"| GitServer
    Daemon -->|"docker CLI / exec PTY"| SysboxLab
    GitDataDir -.->|"Bind Mount /data"| GitServer
    SysboxLab -.->|"http://git-server:3000"| GitServer
```

## View 2: Release, Publishing & Artifact Delivery

```mermaid
flowchart LR
    subgraph GitHub ["GitHub Actions CI"]
        BuildContent["Validate & Pack Content
validate_content.py + generate_manifest.py"]
        BuildImages["Build Multi-arch Lab Images
docker buildx"]
        GenManifest["Assemble Release Manifest
generate_release_manifest.py"]
        CompileCore["Cross-Compile Go Binary + Embedded UI
(Linux / macOS / Windows)"]
    end

    subgraph Cloud ["Distribution (AWS)"]
        ECRLabs["Amazon ECR Public
labops-ubuntu, labops-centos, labops-docker*, labops-git-server"]
        RelManifest["S3 + CloudFront
/releases/{channel}.json & /latest.json"]
        ContentTar["S3 + CloudFront
/published/{version}/content.tar.gz"]
        CoreBinaries["S3 + CloudFront
/downloads/labops-*"]
    end

    subgraph Client ["Client Machine"]
        LabOps["LabOps Go Daemon"]
        LocalContent["~/.labops/content"]
        LocalImages["Local Docker Cache"]
    end

    BuildContent --> GenManifest
    BuildImages --> ECRLabs
    BuildImages --> GenManifest
    GenManifest --> RelManifest
    BuildContent --> ContentTar
    CompileCore --> CoreBinaries

    LabOps -->|"Poll manifest"| RelManifest
    LabOps -->|"Pull by digest"| ECRLabs --> LocalImages
    LabOps -->|"Verify SHA-256 & extract"| ContentTar --> LocalContent
```

## View 3: Interactive Lab Execution & Session Lifecycle

```mermaid
sequenceDiagram
    autonumber
    actor Student as Student Browser
    participant Server as LabOps Daemon (:3000)
    participant Orch as Go Orchestrator (in-process)
    participant Docker as Docker Engine / Sysbox
    participant Lab as Lab Container (tmux)
    participant Gitea as Gitea (git-server:3000)

    Student->>Server: GET /courses/... (embedded UI + /api/local-content/*)
    Server-->>Student: Render UI from ~/.labops/content

    Student->>Server: POST /labs {image, setup, ...}
    Server->>Orch: Dispatch POST /labs
    Orch->>Docker: Inspect or pull lab image
    Orch->>Docker: docker run --runtime sysbox-runc
    Docker-->>Lab: Boot systemd (+ nested dockerd if present)
    Orch->>Lab: Run setup commands & activate lab
    Orch-->>Student: 200 OK {session_id, container_name}

    Student->>Orch: WebSocket connect /ws/terminal
    Student->>Orch: First message {"type":"auth","token":...}
    Orch->>Orch: Verify shared secret & resolve container
    Orch->>Lab: Attach PTY to tmux session (lab or demo)
    Lab-->>Student: Interactive xterm.js shell stream

    Student->>Lab: git push origin main
    Lab->>Gitea: HTTP POST http://git-server:3000/... (labops-net)
    Gitea-->>Lab: 200 OK
```
