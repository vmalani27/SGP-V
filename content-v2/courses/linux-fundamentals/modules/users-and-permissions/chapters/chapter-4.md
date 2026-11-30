# Chapter 4: Users, Groups, and Least-Privilege `sudo`

## The Situation

Your team sets up an automated CI runner that needs to SSH into a CentOS server, copy build artifacts into `/srv/releases`, and restart a single service. Giving that runner the `root` password means one compromised CI token can wipe the entire machine. Running everything as your personal user account breaks when teammates rotate.

Linux solves this through multi-user isolation: every user has a numeric identity, belongs to one or more groups, and receives only the administrative privileges they genuinely need.

## How Linux Identifies Users (`UID`, `GID`, and `/etc/passwd`)

Linux kernels do not enforce security using usernames—they use numeric **User IDs (`UID`)** and **Group IDs (`GID`)**.

- `UID 0` is `root`, the superuser with unrestricted access to the system.
- `UID 1`–`999` on CentOS Stream 9 are reserved for system and service accounts (such as `nginx` or `systemd-coredump`) that should never have interactive login shells.
- `UID 1000+` are regular human or automation accounts such as `student`.

Inspect your current identity and look at account metadata:

```bash
id
grep "^student:" /etc/passwd
```

Each line in `/etc/passwd` has seven colon-separated fields: `username:x:UID:GID:comment:home_dir:login_shell`. Notice that service accounts typically end with `/sbin/nologin` so nobody can log in interactively as them.

Groups are defined in `/etc/group`. A user has one primary group and any number of supplementary groups.

## Creating Accounts and Managing Groups

On CentOS Stream 9, account administration uses `useradd`, `groupadd`, and `usermod`:

```bash
# Create a shared team group
sudo groupadd app-team

# Create a user with a home directory (-m) and bash shell (-s)
sudo useradd -m -s /bin/bash -G app-team alice

# Add an existing user to a supplementary group WITHOUT removing existing groups (-aG)
sudo usermod -aG app-team student
```

> **Warning:** Always pass `-aG` (append + group) together with `usermod`. Using `usermod -G group user` without `-a` replaces the user's entire supplementary group list, which can accidentally strip `wheel` (`sudo`) access.

Group membership changes take effect on the user's **next** login session. In an active terminal, `id <username>` reads `/etc/group` directly to show the updated groups.

## Privilege Escalation: `su` vs. `sudo`

- **`su - <user>`** switches your shell to another user (or `root` if omitted) and requires the target account's password.
- **`sudo <command>`** runs a single command with elevated privileges using *your own* password (or `NOPASSWD` rule) if policy allows it, and logs every invocation to the system journal.

### CentOS (`wheel`) vs. Ubuntu (`sudo`)

If you move between Ubuntu and CentOS/RHEL hosts, watch the admin group name:
- **Ubuntu / Debian** grants full `sudo` rights to members of the `sudo` group.
- **CentOS / RHEL** grants full `sudo` rights to members of the `wheel` group.

## Scoping Privileges with `/etc/sudoers.d/`

Instead of handing out unrestricted `ALL` access or editing `/etc/sudoers` directly, drop small modular rule files in `/etc/sudoers.d/`:

```text
deployer ALL=(root) NOPASSWD: /usr/bin/systemctl restart nginx
```

This rule allows `deployer` to restart `nginx` without a password, while blocking any other root command. Always set `/etc/sudoers.d/<name>` permissions to `0440` and validate syntax with `sudo visudo -cf /etc/sudoers.d/<name>`—a syntax error in sudoers can lock out `sudo` system-wide.

## Why This Matters in DevOps

**Container security.** Running a container as `root` (the default if `USER` is omitted in a `Dockerfile`) gives a compromised app root inside the container namespace. Creating a dedicated non-root user and switching with `USER` mirrors host least-privilege hygiene.

**Automation accounts.** Deployment keys used by GitHub Actions or Ansible should map to dedicated service accounts restricted via `/etc/sudoers.d/`, never shared `root` logins.

## Key Takeaways

- Linux tracks accounts by numeric `UID` and `GID` in `/etc/passwd` and `/etc/group`; `UID 0` is `root`.
- Always use `usermod -aG <group> <user>` so existing supplementary groups are preserved.
- On CentOS Stream, administrative `sudo` access uses the `wheel` group rather than `sudo`.
- Scope automation accounts with minimal `/etc/sudoers.d/` rules (`0440` mode) validated with `visudo -c`.
