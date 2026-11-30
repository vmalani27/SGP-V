# Chapter 8: `systemd` Services and `journalctl`

## The Situation

You install `nginx` on a CentOS Stream server, run it, test the webpage, and close your ticket. Two weeks later, the machine reboots during kernel patching and the website stays offline. Nothing crashed—nobody told `systemd` to start `nginx` automatically at boot.

On modern Linux distributions, `systemd` (`PID 1`) manages every long-running service, tracks whether it is running right now, controls whether it starts at boot, and collects all service logs in a central binary journal.

## Active State vs. Enabled State

Beginners often assume "running" and "enabled" mean the same thing. In `systemd`, they are two independent properties:

| Property | Question Answered | Command to Change |
| :--- | :--- | :--- |
| **Active (`started` / `inactive`)** | Is the process running **right now**? | `systemctl start` / `systemctl stop` |
| **Enabled (`enabled` / `disabled`)** | Will it start automatically **on next boot**? | `systemctl enable` / `systemctl disable` |

That means a service can be `active` right now yet `disabled` (it disappears on reboot), or `enabled` yet `inactive` (configured for boot, currently stopped).

Combine both in one command when provisioning a new service:

```bash
sudo systemctl enable --now nginx
```

## Controlling and Inspecting Services (`systemctl`)

Everyday `systemctl` subcommands on CentOS Stream 9:

```bash
# Detailed status, PID, cgroup tree, and recent log lines
systemctl status nginx

# Quick script-friendly checks (return exit code 0 if true)
systemctl is-active nginx
systemctl is-enabled nginx

# Lifecycle operations
sudo systemctl start nginx
sudo systemctl reload nginx    # Reload config without dropping connections (if supported)
sudo systemctl restart nginx   # Full stop + start
sudo systemctl stop nginx
```

To list all running service units across the host:

```bash
systemctl list-units --type=service --state=running
```

## Reading Service Logs with `journalctl`

Instead of hunting through dozens of separate files in `/var/log`, `systemd` captures service `stdout` and `stderr` in the journal, queried with `journalctl`:

```bash
# View all logs for a single service unit
sudo journalctl -u nginx

# Show only the last 30 lines without paging
sudo journalctl -u nginx -n 30 --no-pager

# Filter by error priority or higher
sudo journalctl -u nginx -p err --no-pager

# Stream new logs live (Ctrl+C to stop)
sudo journalctl -u nginx -f
```

When a service fails immediately after `systemctl start`, running `journalctl -u <service> -n 30 --no-pager` almost always prints the exact syntax error or missing file path.

## Why This Matters in DevOps

**Container equivalents.** `systemctl enable` / `Restart=always` on a Linux host maps directly to Docker restart policies (`--restart unless-stopped`) and Kubernetes `Deployment` controllers. Similarly, `journalctl -u <service>` is the host-level counterpart to `docker logs <container>`.

## Key Takeaways

- `systemd` (`PID 1`) separates **active** runtime status (`start`/`stop`) from **enabled** boot persistence (`enable`/`disable`).
- Use `systemctl enable --now <service>` to start a service immediately and persist it across reboots.
- Check unit health with `systemctl status`, `is-active`, and `is-enabled`.
- Query per-service logs with `journalctl -u <service> -n 30 --no-pager` and `-p err`.
