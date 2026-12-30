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

In cloud and autoscaling environments where hosts change frequently, Ansible can also source inventory data dynamically from inventory plugins or external scripts that output JSON via `--list`. Pass any dynamic source with `-i` just like a static file.
