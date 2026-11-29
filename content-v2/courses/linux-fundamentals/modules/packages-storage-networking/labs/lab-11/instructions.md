# Lab 11: Diagnosing Disk Usage and Archiving Logs

## Scenario

`/var/log/legacy-app` has accumulated several megabytes of old 2025 log archives alongside active `current/` logs. Identify which subdirectory consumes the most disk space, compress the `2025` logs into `/var/backups/legacy-2025.tar.gz`, verify the archive contents, and remove the uncompressed `2025` directory to reclaim space.

## Objectives

1. Measure subdirectory disk usage using `du` and `sort -h`.
2. Archive and gzip-compress an old log directory using `tar -czf`.
3. Verify archive contents before removing the uncompressed source logs.

## Quick Reference

```bash
df -h
sudo du -sh /var/log/legacy-app/* | sort -h
sudo tar -czf /var/backups/legacy-2025.tar.gz -C /var/log/legacy-app 2025
tar -tzf /var/backups/legacy-2025.tar.gz
```
