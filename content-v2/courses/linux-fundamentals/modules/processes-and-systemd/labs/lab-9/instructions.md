# Lab 9: Repairing a Broken systemd Service Unit

## Scenario

An internal Python HTTP service at `/opt/status-api/server.py` was deployed with a broken `systemd` unit file at `/etc/systemd/system/status-api.service`. Right now, `status-api.service` fails to start, runs without an explicit non-root user or restart policy, and is not enabled at boot.

Inspect the failure, repair the unit file, reload `systemd`, and bring the service up cleanly.

## Objectives

1. Diagnose a failing `systemd` unit using `systemctl status` and `journalctl`.
2. Fix `/etc/systemd/system/status-api.service` (`ExecStart`, `User=student`, `Restart=on-failure`, `WantedBy=multi-user.target`).
3. Reload the `systemd` manager, enable and start `status-api`, and verify its HTTP response on port `8085`.

## Quick Reference

```bash
systemctl status status-api
sudo journalctl -u status-api -n 20 --no-pager
sudo systemctl daemon-reload
sudo systemctl enable --now status-api
curl -s http://127.0.0.1:8085
```
