# Chapter 11: Disk Space, Inodes, and Log Archival

## The Situation

At 3am, a database stops accepting writes and your application logs `No space left on device`. You check total disk usage or delete one file, yet space still looks tight—or worse, `df -h` shows free gigabytes remaining while the kernel still refuses to create a single new empty file.

Disk incidents require checking both **block space** (`df -h`), **inode capacity** (`df -i`), and **which directories actually grew** (`du`), then compressing old logs safely with `tar`.

## Filesystem Usage (`df -h` vs. `df -i`)

`df` reports usage per mounted filesystem:

```bash
# Human-readable block space (KB, MB, GB)
df -h

# Inode table usage (total number of files/directories)
df -i
```

Every file or directory consumes one **inode** (the metadata record storing permissions, owner, timestamps, and block pointers). Millions of tiny 1KB cache files can exhaust 100% of inodes while `df -h` still reports 40% free disk space. Checking both `df -h` and `df -i` prevents misdiagnosis.

## Pinpointing What Ate the Disk (`du`)

Once `df -h` identifies a full mount (such as `/` or `/var`), `du` measures directory sizes on disk:

```bash
# Summarize total size of each immediate subdirectory under /var/log
sudo du -sh /var/log/* 2>/dev/null | sort -h
```

Key flags:
- `-s`: Summary only (do not print every nested file).
- `-h`: Human-readable sizes (`K`, `M`, `G`).
- `--max-depth=1`: Alternative to `/*` that includes hidden subdirectories.
- `sort -h`: Sorts human-readable suffixes (`4.0K` before `12M` before `1.5G`).

## Archiving and Compressing Logs with `tar`

Before deleting old log directories, teams compress them into a `.tar.gz` archive for retention or S3 upload:

```bash
# Create (-c) a gzip-compressed (-z) archive file (-f)
sudo tar -czf /var/backups/legacy-2025.tar.gz -C /var/log/legacy-app 2025

# Inspect archive contents without extracting (-t)
tar -tzf /var/backups/legacy-2025.tar.gz

# Extract (-x) into a target directory
tar -xzf /var/backups/legacy-2025.tar.gz -C /tmp/restore
```

Text logs typically compress by 80–95% with `gzip`. Always list the archive with `tar -tzf` to confirm every expected file is safely inside **before** removing the uncompressed original directory.

## Deleting Open Log Files Safely

One classic Linux trap: if a running service still holds an open file descriptor to `/var/log/app.log` and you run `rm /var/log/app.log`, the filename vanishes from `ls`, **yet the disk space is not freed** until that service closes the file or restarts. Truncating in place (`truncate -s 0 <file>`) or triggering `logrotate` avoids dangling deleted files.

## Why This Matters in DevOps

**CI runners and Docker hosts.** Unpruned build caches, unrotated `/var/log` files, and exited container layers fill root volumes fast. `df -h` + `du -sh` + `tar` is the standard maintenance toolkit.

## Key Takeaways

- Check both block capacity (`df -h`) and inode exhaustion (`df -i`) when diagnosing `No space left on device`.
- Use `du -sh <dir>/* | sort -h` to pinpoint which directory grew largest.
- Create compressed archives with `tar -czf`, verify them with `tar -tzf` before deleting source files, and extract with `tar -xzf`.
