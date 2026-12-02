# Testing Guide — LabOps

This document describes the verification suite for LabOps Core (`core/`) and the curriculum content pipeline.

## 1. Go Unit & Vet

```bash
cd core
go test -count=1 ./...
go vet ./...
```

- `go test -count=1 ./...` runs all package tests under `core/internal/`, covering content sync/store, daemon lifecycle and log rotation (`daemon_test.go`), Docker/manifest helpers, HTTP server routes, static UI serving, user state persistence, and native orchestrator/proxy/WebSocket tests.
- `go vet ./...` checks for static analysis issues; also verify Linux-specific PTY code with `GOOS=linux GOARCH=amd64 go vet ./...` when developing on Windows or macOS.

## 2. Content Validation

```bash
python scripts/validate_content.py content-v2
```

- Parses `content-v2/` YAML and Markdown, checks authoring standards (`content-v2/LAB_AUTHORING_STANDARDS.md`), and validates schemas.
- Must pass before publishing or merging content changes.

## 3. Orchestrator & WebSocket Regression Tests

```bash
cd core
go test -count=1 ./internal/orchestrator -run TestWebSocket
```

- Verifies token validation and unknown-session close codes (`4001`, `4003`).
- Verifies WebSocket write-after-close safety (`TestWebSocketWriteAfterCloseIsDropped`) and timeout classification (`TestIsWebSocketTimeout`).
- Run `go test -count=1 ./internal/orchestrator` to also verify demo label resolution (`TestResolveTerminalTargetDemoByLabels`), batched open-port probing (`TestListeningPortsBatchesProbeInSingleExec`, `TestListeningPortsEmptyReturnsEmptyArray`, `TestDemoOpenPortsEndpoint`), HTTP proxy chunked/redirect behavior (`http_proxy_test.go`), claim parsing, image aliasing, and container reuse.

## 4. Local Smoke Verification (Optional)

```bash
# Start the daemon
labops start

# Check daemon & Docker health
curl http://localhost:3000/health

# Check installed content version
curl http://localhost:3000/api/local-content/version

# Check stack status and logs
labops status
labops logs
```

## 5. Vagrant VM End-to-End Suite

To test bare-Linux `curl | bash` installation (or local source builds) inside an isolated Ubuntu 22.04 VM with Sysbox, run `.\vagrant\time-boot.bat` or `vagrant up` with `LABOPS_RUN_TESTS=1`. See the [Vagrant VM Testing Guide](vagrant-testing.md) for `prod`/`local` modes, CDN overrides, and verification stages.

## 6. Pre-Merge Checklist

```bash
cd core && go test -count=1 ./... && go vet ./...
cd .. && python scripts/validate_content.py content-v2
```

All commands above must exit with status `0`.
