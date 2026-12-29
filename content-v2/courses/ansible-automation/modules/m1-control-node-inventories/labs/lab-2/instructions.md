# LAB-02 — Execution Environments, `host_vars`/`group_vars` & Dynamic Inventory

Work inside `~/lab-2` on the `labops-ansible-workstation` container.

## Objectives

- Verify `~/.ansible-navigator.yml` matches the `ansible-navigator` schema for Docker CE and `stdout` mode.
- Organize variables in `group_vars/web.yml` and `host_vars/servera.lab.example.com.yml` and inspect precedence with `ansible-inventory`.
- Author and test an executable Python dynamic inventory script (`dyn_inv.py`) covering `servera.lab.example.com` through `serverd.lab.example.com`.
