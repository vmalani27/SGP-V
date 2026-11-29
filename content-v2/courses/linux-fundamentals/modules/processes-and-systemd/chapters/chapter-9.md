# Chapter 9: Writing and Repairing `systemd` Unit Files

## The Situation

Your team deploys a Python API service onto a CentOS VM and writes a custom `systemd` unit file so it starts automatically. After running `systemctl start`, the service fails immediately with `status=203/EXEC` or keeps crashing without restarting. You open `/etc/systemd/system/`, edit the file, run `systemctl restart`, and `systemd` complains or ignores your edits completely.

Knowing where unit files live, how each section works, and when to run `daemon-reload` turns broken custom services into predictable deployments.

## Where Unit Files Live

`systemd` separates vendor-packaged units from local administrator units:

- **`/usr/lib/systemd/system/`**: Units installed by RPM packages (such as `nginx.service`). Never edit these directly—a `dnf update` will overwrite your changes.
- **`/etc/systemd/system/`**: Custom unit files written by your team and local overrides. Files here take precedence.

## Anatomy of a `.service` Unit File

A minimal production-ready service unit has three INI-style sections:

```ini
[Unit]
Description=Internal Status API
After=network.target

[Service]
Type=simple
User=student
WorkingDirectory=/opt/status-api
ExecStart=/usr/bin/python3 /opt/status-api/server.py
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
```

What each key controls:
- **`After=network.target`**: Ensures basic networking is up before launching.
- **`User=`**: Drops privileges from `root` to a dedicated non-root account.
- **`WorkingDirectory=`**: Sets the working directory before `ExecStart` runs.
- **`ExecStart=`**: **Must use an absolute path** to the executable (`/usr/bin/python3`, not bare `python3`). A typo or missing binary causes `203/EXEC`.
- **`Restart=on-failure`**: Automatically restarts the process if it exits non-zero.
- **`WantedBy=multi-user.target`**: Tells `systemctl enable` which boot target links to this unit.

## The Edit-Reload-Restart Cycle

Whenever you create or modify a file under `/etc/systemd/system/`, `systemd` keeps the old unit definition cached in memory until you reload its configuration:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now status-api
```

If you skip `daemon-reload`, `systemctl restart` continues running the stale unit definition and warns `Unit file changed on disk`.

## Diagnosing a Failed Unit

When a custom unit refuses to start:

1. Run `systemctl status <unit>` to check the exit code (`203/EXEC` = bad `ExecStart` path; `200/CHDIR` = missing `WorkingDirectory`; `217/USER` = non-existent `User=`).
2. Run `sudo journalctl -u <unit> -n 30 --no-pager` to read Python/app tracebacks from `stderr`.
3. Fix the unit file, run `sudo systemctl daemon-reload`, and restart.

## Why This Matters in DevOps

**VM deployments & Ansible.** Even in container-heavy teams, CI runners, Prometheus exporters, monitoring agents (`node_exporter`), and Docker itself (`docker.service`) run as `systemd` units on CentOS/RHEL hosts. Writing and debugging unit files is an everyday infrastructure skill.

## Key Takeaways

- Place custom service units in `/etc/systemd/system/<name>.service`; leave `/usr/lib/systemd/system/` to packages.
- Always use absolute paths in `ExecStart`, run services as a non-root `User=`, and configure `Restart=on-failure` plus `WantedBy=multi-user.target`.
- Run `sudo systemctl daemon-reload` after every unit file edit before starting or restarting the unit.
- Use `systemctl status` and `journalctl -u <unit>` to diagnose exit codes like `203/EXEC` and application errors.
