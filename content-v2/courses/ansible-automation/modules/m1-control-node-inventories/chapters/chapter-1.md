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

An ad-hoc command runs a single Ansible module against a host pattern directly from the CLI. Use it for connectivity checks, fact queries, and single-step fixes before putting repeatable work into a playbook.

```bash
ansible <host-pattern> -i <inventory> -m <module> -a "<args>" [options]
```

You can run the same command directly with `ansible` on the workstation or inside the Execution Environment with `ansible-navigator exec --`:

```bash
ansible all -m ansible.builtin.ping
ansible-navigator exec -- ansible all -m ansible.builtin.ping
```

### `stdout` and Output Modes

- **Module output:** `ansible.builtin.command` and `ansible.builtin.shell` return `stdout`, `stderr`, `rc`, and `changed`. Declarative modules such as `dnf`, `service`, `file`, and `user` return `changed`, `msg`, and state fields instead of raw `stdout`.
- **Runner output:** `ansible` prints directly to terminal `stdout`. For `ansible-navigator`, set `mode: stdout` in `~/.ansible-navigator.yml` (or pass `-m stdout`) to stream plain text instead of opening the TUI.

| Flag | Purpose |
| --- | --- |
| `-i <path>` | Override the inventory file from `ansible.cfg` |
| `-m <module>` | Module FQCN (defaults to `ansible.builtin.command`) |
| `-a "<args>"` | Module arguments (`key=value` pairs, or a raw command string) |
| `-b` | Enable privilege escalation (`sudo` to `root` by default) |
| `--become-user` | Escalate to a user other than `root` |
| `-K` | Prompt for the `sudo` password when passwordless `sudo` is absent |
| `-l <pattern>` | Restrict execution to a subset of hosts or groups |
| `-o` | Print one line per host |
| `-C` | Dry-run mode (report intended changes without modifying nodes) |
| `-D` | Show before/after diffs where supported |
| `-e "k=v"` | Pass extra variables at highest precedence |
| `-v` / `-vvv` | Increase output verbosity for SSH and module debugging |

### Core Modules Against `servera`–`serverd`

Prefer stateful `ansible.builtin` modules so repeated runs report `changed: false` when the node already matches the target state.

```bash
# Facts and connectivity
ansible all -m ansible.builtin.ping -o
ansible all -m ansible.builtin.setup -a "filter=ansible_distribution_version" -o
ansible servera.lab.example.com -m ansible.builtin.setup -a "filter=ansible_default_ipv4"

# Privilege escalation check
ansible all -b -m ansible.builtin.command -a "id -un" -o

# Packages and services
ansible all -b -m ansible.builtin.dnf -a "name=chrony state=present"
ansible web -b -m ansible.builtin.service -a "name=sshd state=started enabled=true"

# Files, content, and users
ansible all -b -m ansible.builtin.file -a "path=/srv/app state=directory owner=root group=root mode='0755'"
ansible all -b -m ansible.builtin.copy -a "content='managed-by-ansible\n' dest=/etc/motd mode='0644'"
ansible all -b -m ansible.builtin.lineinfile -a "path=/etc/sysctl.conf line='net.ipv4.ip_forward=1' state=present"
ansible all -b -m ansible.builtin.group -a "name=opsgid state=present"
ansible all -b -m ansible.builtin.user -a "name=deploy group=opsgid shell=/bin/bash state=present"
```

### `command` vs. `shell`

`ansible.builtin.command` runs binaries directly without a shell, so pipes (`|`), redirects (`>`), and variable expansion (`$VAR`) are treated as literal arguments. Use `ansible.builtin.shell` when you need shell syntax.

```bash
ansible all -m ansible.builtin.command -a "uname -r"
ansible all -b -m ansible.builtin.shell -a "df -h | grep '/$'"
```

Quote arguments carefully so your local shell does not expand `*`, `$VAR`, or `;` before Ansible receives them.

### Host Patterns

| Pattern | Matches |
| --- | --- |
| `all` | Every host in the inventory |
| `web` | Hosts in the `web` group |
| `web:db` | Hosts in `web` or `db` |
| `web:&prod` | Hosts in both `web` and `prod` |
| `prod:!db` | Hosts in `prod` except `db` |
| `server[a:b].lab.example.com` | `servera.lab.example.com` and `serverb.lab.example.com` |

Check the target list with `ansible-inventory --list` or `--limit` before running destructive changes. If `ANSIBLE_CONFIG` is exported in your environment, it takes precedence over `./ansible.cfg`; check the active config with `ansible --version`.
