# CH02 — Execution Environments & Dynamic Inventories

## Execution Environments (`ansible-navigator` + Docker CE)

An Execution Environment (EE) packages `ansible-core`, Python libraries, and Ansible collections into a single container image so plays run identically across workstations and CI.

In Red Hat EX294, `ansible-navigator` runs EEs with **Podman**. In LabOps, the workstation runs inside a `sysbox-runc` container and uses **Docker CE** as the container engine (`container-engine: docker`).

Place user defaults in `~/.ansible-navigator.yml` under the required top-level `ansible-navigator:` key:

```yaml
ansible-navigator:
  execution-environment:
    container-engine: docker
    image: labops-ee:rocky9
    pull:
      policy: missing
  mode: stdout
```

Use `ansible-navigator` to inspect the EE, collections, and module documentation:

```bash
ansible-navigator collections -m stdout
ansible-navigator doc ansible.builtin.file -m stdout
ansible-navigator inventory -i ~/ansible-demo/inventory.ini --graph -m stdout
```

## Building a Custom EE (`ansible-builder`)

`ansible-builder` generates a Containerfile and builds a custom EE image from `execution-environment.yml`:

```yaml
version: 3
images:
  base_image:
    name: quay.io/ansible/creator-ee:latest
dependencies:
  galaxy:
    collections:
      - name: ansible.posix
      - name: community.general
```

Build and verify the image:

```bash
ansible-builder build -t labops-ee:custom --container-runtime docker
docker run --rm labops-ee:custom ansible-galaxy collection list
```

## Structured Variables (`group_vars/` and `host_vars/`)

Keeping variables in `inventory.ini` becomes hard to maintain as groups grow. Move them into YAML directories alongside your inventory:

```text
lab-2/
  ansible.cfg
  inventory.ini
  group_vars/
    all.yml
    web.yml
  host_vars/
    servera.lab.example.com.yml
```

Ansible merges variables in ascending precedence:

1. `group_vars/all.yml`
2. `group_vars/<group>.yml` (e.g., `web.yml`)
3. `host_vars/<host>.yml` (e.g., `servera.lab.example.com.yml`)

Inspect the final merged variables for any host:

```bash
ansible-inventory -i ./inventory.ini --host servera.lab.example.com
ansible-inventory -i ./inventory.ini --list
```

## Dynamic Inventories

When hosts are provisioned dynamically, an executable script can return inventory data as JSON when invoked with `--list`.

```python
#!/usr/bin/env python3
import json
import sys

inventory = {
    "web": {"hosts": ["servera.lab.example.com", "serverb.lab.example.com"]},
    "db": {"hosts": ["serverc.lab.example.com", "serverd.lab.example.com"]},
    "_meta": {"hostvars": {}},
}

if "--list" in sys.argv:
    print(json.dumps(inventory))
else:
    print(json.dumps({}))
```

Make the script executable and pass it with `-i`:

```bash
chmod +x ./dyn_inv.py
ansible-inventory -i ./dyn_inv.py --graph
ansible all -i ./dyn_inv.py -m ansible.builtin.ping -o
```
