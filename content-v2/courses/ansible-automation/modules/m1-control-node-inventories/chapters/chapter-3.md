# CH03 — Structured & Dynamic Inventories

## Why Flat Inventories Break Down in Real Organizations

A single flat `inventory.ini` works when you manage four lab servers. In a real company, teams grow along two axes at once:

- **By team / function:** `database`, `backend`, `web`
- **By maturity / environment:** `dev`, `staging`, `beta`, `prod`

When multiple teams manage their own servers across on-premise GitHub or GitLab repositories, keeping every host and variable in one file creates constant merge conflicts. Grouping hosts cleanly lets the database team update its `staging`, `beta`, and `prod` database servers in parallel while the backend team independently manages its own fleet.

## Ranges & Nested Groups (`:children`)

Group hosts by role and maturity, then compose them with `[group:children]`:

```ini
[web_staging]
servera.lab.example.com

[web_prod]
serverb.lab.example.com

[db_staging]
serverc.lab.example.com

[db_prod]
serverd.lab.example.com

[web:children]
web_staging
web_prod

[db:children]
db_staging
db_prod

[staging:children]
web_staging
db_staging

[prod:children]
web_prod
db_prod
```

Host ranges keep numbered fleets compact:

```ini
[web]
server[a:b].lab.example.com

[db]
server[c:d].lab.example.com
```

Verify the hierarchy at any time with `ansible-inventory`:

```bash
ansible-inventory -i ./inventory.ini --graph
```

## Structured Variables (`group_vars/` and `host_vars/`)

Move variables out of `inventory.ini` into YAML directories alongside your inventory so each team owns only the files it cares about:

```text
lab-3/
  ansible.cfg
  inventory.ini
  group_vars/
    all.yml
    web.yml
    db.yml
    prod.yml
  host_vars/
    servera.lab.example.com.yml
```

Ansible merges variables in ascending precedence:

1. `group_vars/all.yml` (shared defaults across every team)
2. `group_vars/<group>.yml` (team or environment overrides such as `db.yml` or `prod.yml`)
3. `host_vars/<host>.yml` (single-server exceptions)

Inspect the final merged variables for a specific host:

```bash
ansible-inventory -i ./inventory.ini --host servera.lab.example.com
ansible-inventory -i ./inventory.ini --list
```

## Targeting by Team and Environment

Combine group names with host patterns to run changes safely across one team or one maturity tier:

```bash
# Database team, staging only
ansible 'db:&staging' -i ./inventory.ini -m ansible.builtin.ping

# Every production server across all teams
ansible prod -i ./inventory.ini -m ansible.builtin.ping
```

## Dynamic Inventories

In cloud and autoscaling environments where hosts appear and disappear constantly, Ansible can also source inventory data dynamically from inventory plugins or external scripts that output JSON via `--list`. Pass any dynamic source with `-i` just like a static file.
