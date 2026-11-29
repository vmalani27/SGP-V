# Chapter 3: Searching and Text Triage on the CLI

## The Situation

Checkout requests are failing intermittently on a CentOS web server. The Nginx access log in `/var/log` has thousands of lines, and opening it in a GUI editor or scrolling line by line in `cat` takes too long. You need to isolate only `500` errors, count how often they happen, identify which client IP is hitting the failing route, and patch a configuration setting safely.

Unix text utilities follow one pattern: each tool does a small job cleanly and connects over pipes (`|`) so you can filter, count, and transform logs in seconds.

## Filtering Lines with `grep`

`grep` searches files or piped input for lines matching a pattern:

```bash
grep "ERROR" /var/log/messages
```

Common flags you will reach for during an incident:
- `-i`: Case-insensitive match (`grep -i "timeout" app.log`).
- `-n`: Print line numbers alongside each match.
- `-r`: Search recursively through a directory (`grep -r "listen" /etc/nginx/`).
- `-v`: Invert the match to hide noisy lines (`grep -v "200 OK" access.log`).
- `-c`: Print only the count of matching lines.

## Inspecting Tops, Tails, and Counts (`head`, `tail`, `wc`)

Never run `cat` on a multi-megabyte log file. Inspect slices instead:

```bash
# First 10 lines of a config file
head -n 10 /etc/nginx/nginx.conf

# Last 20 lines of a log
tail -n 20 /var/log/dnf.log

# Follow new log lines live as requests arrive (Ctrl+C to stop)
tail -f /var/log/dnf.log
```

Use `wc -l` to count lines—for example, counting how many lines matched a `grep` filter:

```bash
grep -v "^#" /etc/nginx/nginx.conf | wc -l
```

## Extracting Fields, Sorting, and Deduplicating (`awk`, `cut`, `sort`, `uniq`)

Structured logs (like web access logs) separate fields with spaces or delimiters. You can slice columns and aggregate them in a single pipeline:

```bash
# Print the 1st and 7th space-separated columns from a log line
awk '{print $1, $7}' access.log

# Count unique occurrences (sort MUST come before uniq -c)
awk '{print $1}' access.log | sort | uniq -c | sort -nr
```

Why does `sort` always come before `uniq -c`? Because `uniq` only collapses **adjacent** duplicate lines. Without sorting first, identical IPs scattered across the log remain separate counts.

When fields use a fixed delimiter such as `:` in `/etc/passwd`, `cut` is concise:

```bash
cut -d: -f1,7 /etc/passwd | head -n 5
```

## Stream Editing Configs with `sed`

`sed` performs non-interactive text replacements, which makes it useful both for cleaning piped output and updating configuration keys in automation:

```bash
# Preview a substitution on stdout without changing the file
sed 's/timeout=5/timeout=30/' app.conf

# Apply the substitution in-place with -i
sed -i 's/timeout=5/timeout=30/' app.conf
```

Adding `g` at the end (`s/old/new/g`) replaces every occurrence on a line instead of only the first. Always preview without `-i` first when modifying important configs.

## Why This Matters in DevOps

**Incident triage.** Every web proxy, systemd service, and container emits structured text logs. A 3-command pipeline (`grep` | `awk` | `sort | uniq -c`) finds a misbehaving client or failing endpoint faster than spinning up a dashboard query.

**Automation scripts.** CI/CD pipelines routinely use `grep -q` (quiet exit-code check) and `sed -i` to validate or patch config templates before building container images.

## Key Takeaways

- Use `grep` (`-i`, `-n`, `-r`, `-v`, `-c`) to filter text by pattern.
- Use `head`, `tail -n`, `tail -f`, and `wc -l` to inspect and count large files without flooding your terminal.
- Combine `awk` (or `cut`) with `sort | uniq -c | sort -nr` to rank top values in structured logs.
- Use `sed 's/old/new/'` to transform text streams and `sed -i` to update files in place after verifying the preview.
