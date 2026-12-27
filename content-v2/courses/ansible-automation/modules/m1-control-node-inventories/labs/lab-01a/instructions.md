# LAB-01A — Control Node Config, Inventory & Ad-Hoc Fluency

In this lab you operate from the `sysbox-runc` workstation (`lops-d*`) using `ansible-navigator` with the Docker Execution Environment (`labops-ee:rocky9`) to manage four Incus KVM Rocky Linux 9 nodes (`servera.lab.example.com` through `serverd.lab.example.com` on `lops-v*`).

## Workspace Setup

Work inside `~/lab-01a`. Keep your project-local `ansible.cfg` and `inventory.ini` in that directory so Ansible resolves them ahead of `~/.ansible.cfg` and `/etc/ansible/ansible.cfg`.

## Objectives

- Configure project-local `[defaults]` and `[privilege_escalation]` settings for `student` with passwordless `sudo`.
- Define `[web]`, `[db]`, and `[prod:children]` in `inventory.ini`.
- Confirm SSH reachability and privilege escalation across all four managed VMs.
- Apply a scoped ad-hoc change exclusively to the `db` group and confirm `web` remains untouched.

*Note: This lab slot (`LAB-01A`) is expandable to `LAB-01B`–`LAB-01N` for additional M1 control-node and inventory exercises.*
