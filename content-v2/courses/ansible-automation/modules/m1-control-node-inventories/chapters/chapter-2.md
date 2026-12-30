# CH02 — Execution Environments & Tooling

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

## Linting with `ansible-lint`

Validate syntax and style before running playbooks against `servera`–`serverd`:

```bash
ansible-lint playbook.yml
```
