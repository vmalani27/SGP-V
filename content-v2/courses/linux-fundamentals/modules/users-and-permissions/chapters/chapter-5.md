# Chapter 5: Permissions, Ownership, and `umask`

## The Situation

A deployment finishes, you run the app, and it immediately exits with `Permission denied` reading its own config file. Meanwhile, SSH refuses to connect using your deploy key with `WARNING: UNPROTECTED PRIVATE KEY FILE!`.

The quickest panic reflex—running `chmod 777` on the folder—breaks security checks like SSH and exposes secrets to every account on the host. Understanding Linux ownership and permission bits lets you solve the exact cause cleanly.

## Reading `ls -l` Output

Run `ls -la` on any file and inspect the first ten characters:

```text
-rw-r----- 1 student deployers 128 Nov 29 07:10 config.ini
```

Break those ten characters into four sections:
1. **File type (`-`)**: `-` regular file, `d` directory, `l` symbolic link.
2. **Owner (`u`) permissions (`rw-`)**: What the owning user (`student`) can do.
3. **Group (`g`) permissions (`r--`)**: What members of the owning group (`deployers`) can do.
4. **Other (`o`) permissions (`---`)**: What everyone else on the machine can do.

## Files vs. Directories: What `r`, `w`, and `x` Mean

The same three letters behave differently on regular files versus directories:

| Bit | Octal | On a Regular File | On a Directory |
| :--- | :---: | :--- | :--- |
| `r` (read) | `4` | Read file contents | List filenames inside the directory (`ls`) |
| `w` (write) | `2` | Modify or truncate contents | Create, rename, or delete entries in the directory |
| `x` (execute) | `1` | Run the file as a program or script | Enter/traverse the directory (`cd`, access files inside) |

Notice the directory trap that catches beginners: a directory with `r--` (`4`) lets you list filenames, yet fails with `Permission denied` when you try to `cd` into it or read a file inside because it lacks `x` (`1`).

## Octal Modes and `chmod`

Add the numbers `4` (read), `2` (write), and `1` (execute) for each triad:

- `600` (`rw-------`): Private keys (`~/.ssh/id_rsa`), `.git-credentials`, API secrets. Only the owner can read or write.
- `640` (`rw-r-----`): Sensitive service configs owned by `root` and readable by a service group.
- `644` (`rw-r--r--`): Standard non-secret config files and documentation.
- `750` (`rwxr-x---`): Scripts or app directories shared with a team group, closed to others.
- `755` (`rwxr-xr-x`): Public directories and executable scripts in `/usr/local/bin`.

Apply modes using either octal numbers or symbolic notation:

```bash
# Octal mode
chmod 600 ~/.ssh/deploy_key

# Symbolic mode: add execute permission for owner and group
chmod ug+x ~/scripts/deploy.sh
```

## Changing Ownership (`chown`)

Permission bits only evaluate *after* Linux checks who owns the file. If a file is owned by `root:root` with mode `600`, no non-root service user can read it—even if `chmod` looks right to you.

```bash
# Change both user and group owner
sudo chown deployer:deployers /srv/payments/config.ini

# Change recursively across a directory tree
sudo chown -R deployer:deployers /srv/payments
```

## Default Permissions and `umask`

When a process creates a new file or directory, Linux starts from base permissions (`666` for files, `777` for directories) and subtracts the shell's **`umask`**:

```bash
umask
```

On CentOS Stream, a default `umask` of `0022` strips write permission for group and other (`2`), yielding:
- New files: `666 - 022 = 644` (`rw-r--r--`)
- New directories: `777 - 022 = 755` (`rwxr-xr-x`)

Setting `umask 0027` in a deployment script automatically keeps newly created files private to the owner and group (`640` / `750`).

## Why This Matters in DevOps

**SSH and Git auth.** OpenSSH refuses to use a private key readable by group or others—anything looser than `600` (or `400`) triggers an immediate rejection.

**Containers and mounted volumes.** When you bind-mount a host folder into a Docker container, the UID/GID inside the container must match the file ownership on the host, otherwise the container crashes with `EACCES: permission denied`.

## Key Takeaways

- Permission triads apply separately to **user (`u`)**, **group (`g`)**, and **other (`o`)** with values `r=4`, `w=2`, `x=1`.
- Directories require `x` (execute) to enter (`cd`) or access files inside them.
- Fix root-owned file issues with `chown user:group`, not `chmod 777`.
- Use `600` for private keys and secrets, `755`/`750` for executables and directories, and `umask` to control defaults on new files.
