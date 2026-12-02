# Lab 5: Fixing Broken Permissions and Ownership

## Scenario

A payments service directory at `/srv/payments` was unpacked as `root` with broken ownership and inconsistent modes. As a result:

1. `/srv/payments/run.sh` fails to execute and `/srv/payments` is owned by `root:root` instead of `student:student`.
2. `/srv/payments/secrets.env` is readable by everyone on the system (`0644`).
3. `/home/student/.ssh/deploy_key` was copied with world-readable permissions, which causes SSH to reject it.

Repair ownership and POSIX permissions across these files without opening anything to `777`.

## Objectives

1. Transfer ownership of an application directory tree with `chown`.
2. Lock down private keys and secret files to owner-only access (`0600`).
3. Make a deployment script executable for the owner while denying write access to others.

## Quick Reference

```bash
ls -la <path>
sudo chown -R <user>:<group> <path>
chmod 600 <secret-file>
chmod 750 <script-or-dir>
```
