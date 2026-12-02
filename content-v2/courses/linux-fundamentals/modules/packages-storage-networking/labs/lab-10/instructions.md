# Lab 10: Querying and Installing Packages on CentOS

## Scenario

You are auditing installed software on a CentOS Stream 9 server. You need to identify which RPM package owns an existing configuration file in `/etc/nginx/`, inspect the package metadata, and install the `tree` utility cleanly.

A cached `tree` RPM package is available locally under `/opt/packages/` in case external repositories are unavailable.

## Objectives

1. Trace file ownership back to an installed RPM package using `rpm`.
2. Inspect package configuration files and metadata without external network dependency.
3. Install `tree` with `dnf` and verify the installed package state.

## Quick Reference

```bash
rpm -qf <file-path>
rpm -qc <package>
rpm -qi <package>
sudo dnf install -y /opt/packages/tree-*.rpm
rpm -q tree
```
