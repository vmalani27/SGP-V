# Chapter 7: Processes, PIDs, and Signals

## The Situation

A background worker script on your CentOS server starts pegging CPU at 100%, or a web service freezes during shutdown and stops responding to new requests. Rebooting the entire server knocks out every healthy service running beside it. Instead, you need to identify the exact running process, see who launched it, and send the right signal so it shuts down cleanly—or force-stop it only when it refuses to exit.

## What Is a Process (`PID`, `PPID`, and `PID 1`)

A program file sitting in `/usr/bin` is inert data on disk. When Linux executes that program, the kernel creates a **process**: a live instance with its own memory space, environment variables, open files, and a unique **Process ID (`PID`)**.

Every process except the very first one is spawned by a parent process (**Parent PID / `PPID`**), forming a tree rooted at **`PID 1`**:
- On a Linux host or VM (and inside our CentOS Stream 9 lab container), `PID 1` is **`systemd`** (`/sbin/init`).
- Inside a standard application Docker container, `PID 1` is whatever command `ENTRYPOINT` / `CMD` launched directly.

Inspect running processes on your terminal:

```bash
ps aux
```

Key columns in `ps aux`:
- `USER`: Which account owns the process (determines its file and port permissions).
- `PID`: The numeric process ID.
- `%CPU` / `%MEM`: Current CPU and memory share.
- `STAT`: Process state (`R` running, `S` sleeping, `Z` zombie—exited but not yet reaped by its parent).
- `COMMAND`: The executable and arguments.

Filter for a specific process without scrolling through every daemon:

```bash
pgrep -af python3
```

For a live, updating view of CPU and memory consumers, run `top` (press `q` to quit).

## Background Jobs vs. Daemon Processes

When you start a long-running command in an interactive shell, it holds the foreground until it finishes or you press `Ctrl+C`. Appending `&` runs it in the background of that shell session:

```bash
sleep 60 &
jobs
```

Interactive background jobs still belong to your terminal session; if the terminal closes, they receive `SIGHUP` and exit unless detached or managed as a `systemd` service.

## Signals: `SIGTERM` vs. `SIGKILL` vs. `SIGINT`

Linux communicates lifecycle events to running processes using **signals**:

| Signal | Number | Key / Trigger | Behavior |
| :--- | :---: | :--- | :--- |
| `SIGHUP` | `1` | Terminal hangup / reload | Often tells daemons like Nginx to reload config without dropping traffic |
| `SIGINT` | `2` | `Ctrl+C` | Interrupts a foreground process |
| `SIGTERM` | `15` | `kill <PID>` (default) | Polite shutdown request; the process can flush buffers, close DB connections, and exit `0` |
| `SIGKILL` | `9` | `kill -9 <PID>` | Kernel terminates the process immediately; cannot be caught, ignored, or cleaned up |

Always send `SIGTERM` (`kill <PID>`) first:

```bash
kill 1234
```

Only escalate to `SIGKILL` (`kill -9 <PID>`) when a hung process ignores `SIGTERM` and refuses to exit.

Notice the connection back to exit codes from Chapter 2: when a process dies due to signal `N`, Linux reports exit code `128 + N`. That is why `SIGKILL` (`9`) produces exit code `137` (`128 + 9`), and `SIGTERM` (`15`) produces `143` (`128 + 15`) if uncaught.

## Why This Matters in DevOps

**Container shutdowns.** When you run `docker stop <container>` or Kubernetes deletes a Pod, the runtime sends `SIGTERM` to `PID 1` and waits a grace period (10 seconds in Docker, 30 seconds in Kubernetes) before sending `SIGKILL`. Applications that fail to handle `SIGTERM` suffer abrupt `137` kills and risk corrupting in-flight transactions.

## Key Takeaways

- Every running program is a process identified by a `PID` under a parent `PPID`, rooted at `PID 1`.
- Inspect processes with `ps aux`, `pgrep -af`, and `top`.
- Send `SIGTERM` (`kill <PID>`) first so apps can shut down gracefully; reserve `SIGKILL` (`kill -9 <PID>`) for processes that ignore `SIGTERM`.
- Uncaught signal termination produces exit status `128 + signal` (such as `137` for `SIGKILL`).
