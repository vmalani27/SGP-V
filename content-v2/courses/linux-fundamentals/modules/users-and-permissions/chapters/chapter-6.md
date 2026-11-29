# Chapter 6: Environment Variables, `$PATH`, and Shell Startup

## The Situation

You unpack an internal CLI tool into `/opt/ops-cli/bin/opsctl`, confirm the file is executable, and type `opsctl` in your terminal—only for bash to return `bash: opsctl: command not found` and exit code `127`. Meanwhile, an application reads configuration from `APP_ENV`, yet even though you ran `APP_ENV=production` in your shell, the script still sees nothing.

Both failures come down to how shells manage **environment variables** and resolve **`$PATH`**.

## Shell Variables vs. Exported Environment Variables

When you assign a variable in bash without `export`, it lives **only inside the current shell process**. Any child process—such as a Python script, build tool, or subshell—cannot see it:

```bash
# Local shell variable only (invisible to child processes)
APP_ENV=staging
python3 -c 'import os; print(os.environ.get("APP_ENV"))'
# Output: None

# Exported to child processes
export APP_ENV=staging
python3 -c 'import os; print(os.environ.get("APP_ENV"))'
# Output: staging
```

Inspect all exported variables currently inherited by commands you run:

```bash
printenv
```

Or inspect a single variable with `echo "$APP_ENV"` or `printenv APP_ENV`.

## How Linux Finds Commands: `$PATH`

When you type a bare command name like `git`, `ls`, or `opsctl` (without a `/` in it), the shell does **not** search the entire hard drive. Instead, it splits `$PATH` on colons (`:`) and checks each directory from left to right until it finds an executable match:

```bash
echo "$PATH"
which python3
command -v ls
```

If an executable sits in `/opt/ops-cli/bin/opsctl` and `/opt/ops-cli/bin` is not listed in `$PATH`, you can only run it by full path (`/opt/ops-cli/bin/opsctl`) until you append that folder to `PATH`:

```bash
export PATH="$PATH:/opt/ops-cli/bin"
```

Adding a directory at the end (`$PATH:/new/dir`) preserves system defaults first; adding it at the front (`/new/dir:$PATH`) lets your directory override system binaries of the same name.

## Making Settings Persistent (`~/.bashrc` and `/etc/profile.d/`)

Running `export` interactively lasts only until you close that terminal session. To persist variables across future shells:

- **`~/.bashrc`**: Loaded every time an interactive non-login bash shell starts for your user (most terminal sessions and `docker exec` bash shells).
- **`~/.bash_profile`**: Loaded for login shells on CentOS/RHEL (and typically sources `~/.bashrc`).
- **`/etc/profile.d/*.sh`**: System-wide drop-in scripts applied for all users on login.

After editing `~/.bashrc`, apply the changes immediately to your **current** terminal with `source`:

```bash
source ~/.bashrc
```

## Why This Matters in DevOps

**12-Factor configuration and Docker.** Containers pass secrets, database URLs, and environment names via `ENV` in Dockerfiles or `-e KEY=VALUE` at `docker run`. Everything you learn about `export` and `printenv` is the exact mechanism container runtimes inject into `PID 1`.

**CI runner toolchains.** Installing Go, Terraform, or custom binaries in a pipeline step only works in later steps if `$PATH` is updated persistently for the runner environment.

## Key Takeaways

- Unexported variables remain private to the current shell; `export VAR=value` passes them to child processes.
- Inspect exported variables with `printenv` and locate executables with `which` or `command -v`.
- The shell searches only directories listed in `$PATH` in left-to-right order; missing entries cause exit code `127` (`command not found`).
- Persist user environment settings in `~/.bashrc` and reload immediately with `source ~/.bashrc`.
