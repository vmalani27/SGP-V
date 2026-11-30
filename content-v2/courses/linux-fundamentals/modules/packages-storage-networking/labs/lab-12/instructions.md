# Lab 12: Fixing Socket Bindings and Local Host Resolution

## Scenario

A team deployed a Python web service via `web-app.service` on port `8080`. Local tests work on `127.0.0.1:8080`, yet traffic arriving on any other interface is refused because the service is bound strictly to loopback. In addition, the hostname `metrics.internal` does not resolve on this host.

Diagnose the listening socket, reconfigure `web-app.service` to listen on all interfaces (`0.0.0.0:8080`), and configure local resolution for `metrics.internal`.

## Objectives

1. Inspect listening TCP sockets and bound IP addresses with `ss`.
2. Reconfigure a `systemd` service from `127.0.0.1` to `0.0.0.0` and restart it.
3. Map an internal hostname in `/etc/hosts` and verify end-to-end HTTP connectivity.

## Quick Reference

```bash
sudo ss -tlnp
sudo systemctl daemon-reload
sudo systemctl restart web-app
getent hosts metrics.internal
curl -s http://metrics.internal:8080
```
