# LAB-1 — Control Node Config, Inventory & Ad-Hoc Fluency

In this lab you operate from the `labops-ansible-workstation` container to manage four CentOS Stream 9 nodes (`servera.lab.example.com` through `serverd.lab.example.com`).

## Workspace Setup

Work inside `~/lab-1`. Keep your project-local `ansible.cfg` and `inventory.ini` in that directory so Ansible resolves them ahead of `~/.ansible.cfg` and `/etc/ansible/ansible.cfg`.

## Objectives

- Configure project-local `[defaults]` and `[privilege_escalation]` settings for `student` with passwordless `sudo`.
- Define `[web]`, `[db]`, and `[prod:children]` in `inventory.ini`.
- Confirm SSH reachability and privilege escalation across all four managed nodes.
- Apply a scoped ad-hoc change exclusively to the `db` group and confirm `web` remains untouched.
