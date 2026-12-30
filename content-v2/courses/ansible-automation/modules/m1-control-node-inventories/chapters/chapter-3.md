# CH03 — Structured & Dynamic Inventories

## Structured Variables (`group_vars/` and `host_vars/`)

Keeping variables in `inventory.ini` becomes hard to maintain as groups grow. Move them into YAML directories alongside your inventory:

```text
lab-3/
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

## Ranges, Children & Host Patterns

Group related hosts with ranges and parent groups (`[group:children]`):

```ini
[web]
server[a:b].lab.example.com

[db]
server[c:d].lab.example.com

[prod:children]
web
db
```

## Dynamic Inventories

When hosts are provisioned dynamically, an executable script can return inventory data as JSON when invoked with `--list`:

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
