# Chapter 1: The Linux Filesystem and Navigation

## The Situation

You have just logged into a CentOS server after an alert fired for a billing API. There is no file explorer window and no desktop. Someone deployed the application, configured it somewhere on disk, and pointed its logs somewhere else. If you do not know how Linux organizes directories, you end up running random searches across the whole machine while production stays down.

Unlike Windows (which splits storage into drive letters like `C:\` and `D:\`), Linux mounts everything under a single inverted tree rooted at `/`. Learning that tree turns every unfamiliar server into predictable territory.

## The Filesystem Hierarchy Standard (FHS)

Every major Linux distribution—including CentOS Stream, Red Hat Enterprise Linux, and Ubuntu—follows the same top-level directory layout:

| Directory | Purpose | What You Look For Here |
| :--- | :--- | :--- |
| `/` | Root of the entire filesystem | Starting point of every absolute path |
| `/etc` | Host-wide configuration files | Nginx configs, `sudoers`, systemd unit overrides, `/etc/os-release` |
| `/var` | Variable data written at runtime | Application and system logs in `/var/log`, caches, databases |
| `/usr/bin` | Package-managed user commands | Standard binaries installed by `dnf` (`curl`, `git`, `python3`) |
| `/usr/local/bin` | Manually installed binaries | Custom CLI tools or scripts placed by your team |
| `/opt` | Third-party or bundled applications | Self-contained app directories (e.g., `/opt/billing-api`) |
| `/tmp` | Temporary scratch space | Ephemeral files (may be cleared on reboot) |
| `/home/<user>` | Personal user workspace | Your `~` directory (`/home/student`), dotfiles, local projects |

Inspect the OS identity file on your CentOS terminal to see `/etc` in practice:

```bash
cat /etc/os-release
```

Notice that configuration files in Linux are plain text, so standard reading tools (`cat`, `less`, `head`, `tail`) let you inspect almost any setting on the system.

## Absolute vs. Relative Paths

Every path in Linux falls into one of two categories:

- **Absolute paths** start with `/` and always resolve to the exact same location regardless of your current working directory (for example, `/var/log/messages` or `/home/student`).
- **Relative paths** start from wherever your shell currently sits (`.` means current directory, `..` means parent directory, and `~` expands to your home directory `/home/student`).

Check where you are, move around, and confirm your location:

```bash
pwd
cd /etc
pwd
cd ~
pwd
```

When writing automation scripts, `systemd` units, or `Dockerfile` instructions, prefer absolute paths. A relative path inside a cron job or service breaks as soon as the working directory changes.

## Hidden Files and Metadata (`ls -la`)

In Linux, any file or directory whose name begins with a dot (`.`) is hidden from a plain `ls` listing. Configuration files such as `.bashrc`, `.gitignore`, and `.env` use this convention so day-to-day directories stay uncluttered.

List all entries in your home directory with permissions, ownership, size, and hidden files included:

```bash
ls -la ~
```

Each line shows the entry type (`d` for directory, `-` for regular file, `l` for symbolic link), permission bits, owner, group, byte size, modification timestamp, and name.

## Finding Files Without Guessing (`find`)

When you know part of a filename or where an application might live, `find` walks a directory tree recursively:

```bash
find /etc -maxdepth 2 -name "*.conf" 2>/dev/null
```

Useful `find` filters you will use daily:
- `-name "*.log"` matches filenames matching a glob pattern (always quote the pattern so the shell does not expand it early).
- `-type f` restricts results to regular files; `-type d` restricts to directories.
- `-maxdepth N` stops `find` from descending endlessly into deep trees.

## Building Directory Trees (`mkdir`, `touch`, `cp`, `mv`, `rm`)

Creating and organizing files from the shell relies on five primitives:

```bash
mkdir -p ~/sandbox/configs
touch ~/sandbox/configs/app.conf
cp /etc/os-release ~/sandbox/os-release.bak
mv ~/sandbox/os-release.bak ~/sandbox/configs/
```

- `mkdir -p` creates parent directories automatically and succeeds silently if the path already exists.
- `cp -r` copies directories recursively.
- `rm -rf` removes directories recursively without prompting. Because Linux has no Trash bin on the CLI, double-check the path before running `rm -rf`.

## Why This Matters in DevOps

**Containers and Dockerfiles.** Inside a container image, your app still uses the same FHS layout. `WORKDIR /app` sets the working directory for relative `COPY` paths, while system configs stay in `/etc` and logs often map to `/var/log` or stdout.

**Configuration triage.** Whether debugging Nginx, Git credentials (`~/.gitconfig`), or SSH keys (`~/.ssh/`), knowing where system-wide (`/etc`) versus user-local (`~`) files live cuts triage time from minutes to seconds.

## Key Takeaways

- Linux uses a single directory tree starting at `/`; `/etc` holds configuration, `/var/log` holds logs, `/usr/local/bin` holds custom tools, and `~` is your home directory.
- Absolute paths begin with `/`; relative paths resolve from `pwd` using `.` and `..`.
- Hidden files begin with `.` and require `ls -la` to inspect.
- Use `find <path> -name "<pattern>"` to locate files across nested directories, and `mkdir -p` to build directory hierarchies safely.
