# Lab 1: Exploring the Linux Filesystem

## Scenario

You have connected to a CentOS Stream 9 host running an internal `billing` service. Its configuration, log output, control binary, and sample environment file are spread across standard Linux filesystem locations.

Before you can troubleshoot or modify the service, locate its artifacts across the filesystem and prepare a clean workspace in your home directory.

## Objectives

1. Locate files by name and type across `/etc`, `/var/log`, and `/usr/local/bin`.
2. Inspect hidden dotfiles inside a project directory.
3. Build a nested directory structure and copy configuration artifacts cleanly.
4. Distinguish between absolute and relative path behavior in Linux.

## Quick Reference

```bash
pwd
ls -la <directory>
find <root> -type f -name "<pattern>"
mkdir -p <path/to/nested/dir>
cp <source> <destination>
```
