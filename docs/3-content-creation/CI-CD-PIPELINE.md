# GitOps Content Pipeline (CI/CD)

LabOps treats curriculum content as code. Changes under `content-v2/` are validated, packaged into deterministic tarballs, and published via GitHub Actions to Amazon S3 and CloudFront, where the local `labops` daemon syncs them.

## Architecture Overview

```mermaid
flowchart TD
    A["Git Push / Workflow Dispatch (content-v2/)"] --> B["GitHub Actions Runner"]
    B --> C{"scripts/validate_content.py"}
    C -->|Fails| D["Pipeline Halts"]
    C -->|Passes| E["scripts/generate_manifest.py (content.tar.gz + manifest.json + latest.json)"]
    E --> F["AWS OIDC Authentication"]
    F --> G["Amazon S3 + CloudFront CDN"]
    G --> H["LabOps Go Daemon Syncer (polls latest.json, verifies SHA-256, extracts to ~/.labops/content)"]
```

## 1. Source of Truth

The `content-v2/` directory is the canonical source for all curriculum content:

- `index.json`: global course catalog.
- `environments/{name}.yaml`: shared lab environment definitions.
- `courses/{courseId}/course.yaml`: course metadata and module list.
- `courses/{courseId}/modules/{moduleId}/module.yaml`: ordered chapter and lab items.
- `courses/{courseId}/modules/{moduleId}/chapters/{chapterId}.md`: chapter lessons and optional `:::terminal-demo` blocks.
- `courses/{courseId}/modules/{moduleId}/labs/{labId}/lab.yaml` & `instructions.md`: lab environment, setup commands, tasks, and validation checks.

## 2. GitHub Actions Pipeline

Release and preview workflows (`.github/workflows/publish-dev-preview.yml`, `publish-beta.yml`, `promote-prod.yml`, `release-tag.yml`) execute the following stages:

### Step 1: Content Validation

Runs `python scripts/validate_content.py content-v2` to enforce YAML schemas, directory structure, environment resolution, and authoring standards (`content-v2/LAB_AUTHORING_STANDARDS.md`).

### Step 2: Artifact Generation

Runs `scripts/generate_manifest.py` to produce a deterministic `content.tar.gz`, a per-file `manifest.json`, and `latest.json` (containing `version` and `artifact_sha256` of the uncompressed tar bytes). Channel release metadata is assembled with `scripts/generate_release_manifest.py`.

### Step 3: AWS OIDC Authentication

Workflows authenticate to AWS using `aws-actions/configure-aws-credentials` with short-lived OIDC tokens rather than static IAM keys.

### Step 4: S3 & CloudFront Publish

Artifacts are uploaded to S3 under channel prefixes (`latest.json`, `published/{version}/content.tar.gz`, `published/{version}/manifest.json`, and `releases/{channel}.json`) and served through CloudFront.

## 3. Local Client Sync

On each learner machine, the `labops` Go daemon's content syncer (`core/internal/content/syncer.go`) polls `latest.json` on startup and every `SYNC_INTERVAL` (default `15m`). When a new version is published, it downloads `content.tar.gz`, verifies `artifact_sha256` and per-file SHA-256 digests, and atomically updates `~/.labops/content`.
