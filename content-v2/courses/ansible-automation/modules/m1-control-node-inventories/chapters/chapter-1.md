# CH01 — Architecture, Config & Ad-Hoc Fluency

## Lab Environment Architecture

Each `LOPS-EX294` session provisions an isolated multi-node topology with clear separation between control-plane, workstation, and managed nodes:

- **Control-plane services (`labops-net`):** Stay strictly isolated from student session traffic.
- **Workstation (`lops-d*`):** Runs inside a `sysbox-runc` container (Rocky Linux 9) with inner Docker CE as the container engine for `ansible-navigator` and the Execution Environment `labops-ee:rocky9`. *(Difference vs. Red Hat EX294: Red Hat uses Podman; LabOps uses Docker CE inside Sysbox because rootless Podman hits a `sysbox-fs` procfs error on `/proc/sys/crypto/fips_enabled`.)*
- **Shared utility (`lops-util`):** Read-only container registry and offline collection/package mirror (hosting `fedora.linux_system_roles`, `ansible.posix`, `community.general`, and cached Rocky 9 RPMs).
- **Managed nodes (`lops-v*`):** Four Incus KVM virtual machines (`servera.lab.example.com` through `serverd.lab.example.com`) running Rocky Linux 9 GenericCloud with `systemd`, `sshd`, `firewalld`, SELinux `Enforcing`, and real block storage support.

Authentication uses an **ephemeral per-session `ed25519` SSH keypair** generated at session start. The `student` account connects over SSH and holds passwordless `sudo` on all four managed nodes.

## Control Node vs. Managed Nodes

Ansible operates agentlessly over SSH:

1. The workstation executes `ansible` or `ansible-navigator` inside `labops-ee:rocky9`.
2. Ansible reads the inventory, connects to `servera`–`serverd` over TCP port 22 as `student` using the session `ed25519` key, and transfers Python task payloads.
3. Each managed node executes the payload locally (using `sudo` when `become` is enabled), returns JSON results, and deletes the temporary payload.

## `ansible.cfg` Precedence & Essential Settings

Ansible loads the **first** configuration file it finds in this exact order (it does not merge files):

1. `ANSIBLE_CONFIG` environment variable
2. `./ansible.cfg` in the current working directory
3. `~/.ansible.cfg` in the user's home directory
4. `/etc/ansible/ansible.cfg`

Keep a project-local `./ansible.cfg` in every lab workspace:

```ini
[defaults]
inventory = ./inventory.ini
remote_user = student
private_key_file = ~/.ssh/id_ed25519
host_key_checking = false

[privilege_escalation]
become = true
become_method = sudo
become_user = root
become_ask_pass = false
```

## Static Inventories (`inventory.ini`)

Organize managed nodes into functional groups and parent groups with `[group:children]`:

```ini
[web]
servera.lab.example.com
serverb.lab.example.com

[db]
serverc.lab.example.com
serverd.lab.example.com

[prod:children]
web
db
```

Verify inventory structure and reachability before running changes:

```bash
ansible-inventory -i ./inventory.ini --graph
ansible all -i ./inventory.ini -m ping
ansible-navigator inventory -m stdout --ce docker --eei labops-ee:rocky9 --pp missing -i ./inventory.ini
```

## Ad-Hoc Command Fluency

Ad-hoc commands execute a single module directly against targeted hosts or groups:

- `command` (default): Executes a binary without a shell (safer; no pipes or redirection).
- `shell`: Runs through `/bin/sh` when pipes, redirects, or environment expansion are required.
- `copy`, `file`, `user`, `systemd`, `dnf`: Declarative, idempotent modules for system state.

Common flags: `-i` (inventory), `-u` (SSH user), `-b` (`become` root), `--limit` (restrict target hosts/groups), `-m` (module), `-a` (module arguments).

```bash
# Check effective privilege escalation across all nodes
ansible all -i ./inventory.ini -b -m command -a "id"

# Run a shell pipeline only on the web group
ansible web -i ./inventory.ini -m shell -a "uname -r | cut -d- -f1"

# Ensure a directory exists on the db group
ansible db -i ./inventory.ini -b -m file -a "path=/srv/labops state=directory mode=0755"
```
