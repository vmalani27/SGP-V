# Lab 3: Triaging Production Logs and Patching Config

## Scenario

The checkout service has been throwing HTTP `500` errors. An application access log sits at `/var/log/checkout/access.log`, and the service's route timeout config is at `~/checkout/routes.conf`.

Filter the log to isolate failures, identify the top IP address triggering `500` responses, and update the stale timeout setting in `routes.conf`.

## Objectives

1. Filter log entries by status code and count matching failures.
2. Aggregate structured log columns to find the highest-frequency failing client IP.
3. Update a configuration file setting cleanly without corrupting other entries.

## Quick Reference

```bash
grep "<pattern>" <file>
awk '{print $1}' <file> | sort | uniq -c | sort -nr
sed -i 's/old/new/' <file>
```
