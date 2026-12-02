# Lab 4: Provisioning Accounts and Least-Privilege sudo

## Scenario

A new automated deployment pipeline needs its own non-root service account on this CentOS host. Rather than sharing your `student` credentials or allowing unrestricted root access, you must provision a `deployers` group, create a `deployer` account, and grant a tightly scoped `sudoers` rule allowing `deployer` to check and restart `nginx` only.

## Objectives

1. Create a dedicated group and user account with a home directory and `/bin/bash`.
2. Add an existing user to a supplementary group safely without overwriting existing memberships.
3. Configure and validate a least-privilege `/etc/sudoers.d/` policy file.

## Quick Reference

```bash
id <user>
sudo groupadd <group>
sudo useradd -m -s /bin/bash -G <group> <user>
sudo usermod -aG <group> <user>
sudo visudo -cf /etc/sudoers.d/<file>
```
