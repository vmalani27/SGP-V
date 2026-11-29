# Chapter 10: CentOS Package Management with `dnf` and `rpm`

## The Situation

You log onto a CentOS Stream 9 production host and try to inspect an unfamiliar config file at `/etc/nginx/nginx.conf`, or a build script fails because `tree` is missing. On Ubuntu, you reach for `apt` and `dpkg`. On CentOS, Rocky, and Red Hat Enterprise Linux, those commands do not exist—packages are RPM archives managed by **`dnf`** and **`rpm`**.

Knowing how to install software cleanly, trace which package owns a file, and inspect repository sources saves you from downloading mystery binaries off the internet.

## `dnf` vs. `apt` (CentOS vs. Ubuntu Mapping)

If you have seen Ubuntu tutorials before, map the commands directly:

| Task | CentOS / RHEL (`dnf` / `rpm`) | Ubuntu / Debian (`apt` / `dpkg`) |
| :--- | :--- | :--- |
| Search repositories | `dnf search <name>` | `apt search <name>` |
| Install a package | `sudo dnf install -y <pkg>` | `sudo apt install -y <pkg>` |
| Remove a package | `sudo dnf remove -y <pkg>` | `sudo apt remove -y <pkg>` |
| List installed packages | `dnf list --installed` or `rpm -qa` | `dpkg -l` |
| Package details | `dnf info <pkg>` or `rpm -qi <pkg>` | `apt show <pkg>` |
| Find which package owns a file | `rpm -qf /path/to/file` | `dpkg -S /path/to/file` |
| List files installed by a package | `rpm -ql <pkg>` | `dpkg -L <pkg>` |

Unlike `apt`, `dnf` refreshes repository metadata automatically on demand without requiring a separate `update` step before every install.

## Querying the Local RPM Database (`rpm`)

Every installed RPM package registers its files, permissions, and version in the local RPM database—so these queries work instantly even with zero internet access:

```bash
# Which package owns /etc/nginx/nginx.conf?
rpm -qf /etc/nginx/nginx.conf

# Print just the short package name
rpm -qf --qf '%{NAME}\n' /etc/nginx/nginx.conf

# List every file installed by the nginx package
rpm -ql nginx

# List only configuration files owned by nginx
rpm -qc nginx
```

When you find a stray config file in `/etc/` during an incident, `rpm -qf` immediately tells you whether it belongs to an RPM package or was created manually by a teammate.

## Installing Packages and Local `.rpm` Files with `dnf`

To install from configured CentOS repositories in `/etc/yum.repos.d/`:

```bash
sudo dnf install -y tree
```

In air-gapped or offline environments where external repositories are unreachable, `dnf` can also install a `.rpm` file directly from local disk while resolving dependencies:

```bash
sudo dnf install -y /opt/packages/tree-*.rpm
```

Inspect active repository definitions anytime by listing `/etc/yum.repos.d/`:

```bash
ls -la /etc/yum.repos.d/
```

## Why This Matters in DevOps

**Base images and Dockerfiles.** Choosing `FROM quay.io/centos/centos:stream9` or RHEL UBI images in enterprise pipelines requires writing `RUN dnf install -y ... && dnf clean all` instead of `apt-get`, and cleaning `/var/cache/dnf` to keep container layers small.

**Security auditing.** When a CVE lands in a shared library, `rpm -qa` and `rpm -qf` let you audit exact installed versions across hosts.

## Key Takeaways

- CentOS Stream 9 uses `dnf` for repository package installation/removal and `rpm` for low-level package database inspection.
- Use `rpm -qf <path>` to identify which package owns a file, and `rpm -ql` / `rpm -qc` to list files or configs belonging to a package.
- Repository definitions live in `/etc/yum.repos.d/`.
- `dnf install -y <file.rpm>` installs local `.rpm` packages directly without needing external network access.
