# CH04 — Playbook Anatomy, Execution & Validation

A playbook is an ordered YAML list of **plays**. Each play maps a host pattern to an ordered list of **tasks** using fully qualified collection names (FQCNs) such as `ansible.builtin.dnf` and `ansible.posix.firewalld`.

## YAML & Playbook Structure

- Start playbooks with `---` (YAML document start) and indent strictly with **spaces** (2 spaces per level; never tabs).
- Lists begin with `- `; dictionaries use `key: value`.
- Quote strings that start with `{`, `[`, or `{{`, and always quote file modes (`'0644'`, `'0755'`).
- Use key-value YAML arguments instead of legacy `key=value` shorthand.

```yaml
---
- name: Configure baseline web server
  hosts: web
  become: true
  tasks:
    - name: Install httpd package
      ansible.builtin.dnf:
        name: httpd
        state: present

    - name: Start and enable httpd
      ansible.builtin.service:
        name: httpd
        state: started
        enabled: true
```

To try this play, work inside `~/ansible-demo` and save it as `site.yml`.

## Module Documentation (`ansible-navigator doc`)

Look up required arguments and return values inside the Execution Environment before writing a task:

```bash
ansible-navigator doc ansible.builtin.copy -m stdout
ansible-navigator doc -s ansible.builtin.service -m stdout
```

*Runtime note:* Red Hat EX294 uses Podman with `ee-supported-rhel8` / RHEL EEs. LabOps uses Docker CE inside `sysbox-runc` with `labops-ee:rocky9` (`[UNVERIFIED]` for offline collection parity).

## Running & Validating Playbooks

| Command | Purpose |
| --- | --- |
| `ansible-navigator run site.yml -m stdout --syntax-check` | Parse YAML and module parameters without connecting to hosts |
| `ansible-navigator run site.yml -m stdout --check` | Dry-run mode; report intended changes without modifying nodes |
| `ansible-navigator run site.yml -m stdout` | Execute the playbook and stream plain text to stdout |
| `ansible-navigator run site.yml -m stdout -v` .. `-vvvv` | Increase verbosity (tasks → SSH connection debug) |

`--check` is not guaranteed to predict every side effect of `command`, `shell`, or `raw`.

## Idempotency & Non-Idempotent Modules

A declarative task reports `changed` only when the remote node differs from the requested state; a second run reports `ok` (`changed=0`).

- **`ansible.builtin.command`, `ansible.builtin.shell`, and `ansible.builtin.raw`** execute every time and are **not idempotent by default**.
- Guard them with `creates` (skip if path exists) or `removes` (skip if path is absent) when a declarative module is unavailable.

```yaml
- name: Generate marker once
  ansible.builtin.command:
    cmd: /usr/bin/touch /var/lib/labops.initialized
    creates: /var/lib/labops.initialized
```

*Scope note:* `loop`, `when`, handlers, Vault, and roles are deferred to later chapters.
