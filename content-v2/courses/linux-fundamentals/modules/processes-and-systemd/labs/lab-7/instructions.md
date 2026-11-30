# Lab 7: Inspecting Processes and Sending Signals

## Scenario

Two background worker processes are currently running on this CentOS host:

1. `graceful-worker`: catches `SIGTERM`, writes a shutdown checkpoint to `/tmp/graceful-worker.ckpt`, and exits cleanly.
2. `stubborn-worker`: ignores `SIGTERM` completely and keeps looping until forcefully terminated.

Locate both processes, shut down `graceful-worker` cleanly so it records its checkpoint, and forcefully stop `stubborn-worker`.

## Objectives

1. Find running processes and their PIDs using `ps` and `pgrep`.
2. Terminate a signal-aware process gracefully with `SIGTERM`.
3. Escalate to `SIGKILL` only when a process ignores `SIGTERM`.

## Quick Reference

```bash
ps aux
pgrep -af <pattern>
kill <PID>
kill -9 <PID>
```
