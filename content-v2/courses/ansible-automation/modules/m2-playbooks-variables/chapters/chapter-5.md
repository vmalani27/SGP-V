# CH05 — Multi-Play Orchestration & Privilege Escalation

A single playbook can contain **multiple plays** executed strictly from top to bottom. Use multiple plays when different host groups require different roles, privilege levels, or verification steps.

## Multi-Play Ordering

- Play 1 executes all of its tasks across its target hosts before Play 2 begins.
- A common pattern is pairing a **privileged configuration play** (`become: true` on `web`) with an **unprivileged verification play** (`become: false` on a second host such as `db` or `serverc.lab.example.com`).

```yaml
---
- name: Configure web tier
  hosts: web
  become: true
  tasks:
    - name: Ensure httpd is active
      ansible.builtin.service:
        name: httpd
        state: started

- name: Verify HTTP reachability from db tier
  hosts: serverc.lab.example.com
  become: false
  tasks:
    - name: Check web response
      ansible.builtin.uri:
        url: http://servera.lab.example.com/
        status_code: 200
```

## Remote User Resolution Order

Ansible picks the SSH login user using this order (first match wins):

1. `ansible_user` host/group variable (or `-u` CLI connection flag)
2. Play-level `remote_user:`
3. `remote_user` in `ansible.cfg`
4. Current control-node / EE default user

Note that `-u` is a **connection option**, not an extra variable (`-e`).

## Privilege Escalation (`become`)

Set escalation at the play level or override it on an individual task:

| Directive | Purpose | Default |
| --- | --- | --- |
| `become` | Enable or disable escalation | `false` (unless set in `ansible.cfg`) |
| `become_method` | Escalation mechanism (`sudo`, `su`, etc.) | `sudo` |
| `become_user` | Target account on the managed node | `root` |

Play-level `become: true` applies to every task in that play unless a specific task explicitly sets `become: false`.

*Container caveat:* `firewalld` and kernel-level policy modules behave differently inside `sysbox-runc` containers than on KVM VMs; verify rule queries directly inside the target node (`[UNVERIFIED]` for persistent reboot rules on container nodes).

*Scope note:* Full variable precedence tables and `block`/`rescue`/`always` are deferred to later chapters.
