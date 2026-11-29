# Lab 8: Operating systemd Services and Reading Logs

## Scenario

`nginx` is installed on this CentOS Stream 9 host, but it is currently stopped and disabled for boot. Bring the service online, verify it stays configured to launch automatically across reboots, and inspect its unit status and journal logs.

## Objectives

1. Distinguish `active` state from `enabled` state in `systemd`.
2. Start and enable `nginx` using `systemctl`.
3. Verify `nginx` responds locally and inspect service logs via `journalctl`.

## Quick Reference

```bash
systemctl status nginx
sudo systemctl enable --now nginx
systemctl is-active nginx
systemctl is-enabled nginx
sudo journalctl -u nginx -n 20 --no-pager
```
