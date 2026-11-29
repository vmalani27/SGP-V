# Chapter 2: Streams, Redirection, Pipes, and Exit Codes

## The Situation

A CI job runs a deployment script and reports a green build, yet the application never updated. Or a command prints an error to your screen, you redirect its output to a file with `> output.txt`, and when you open `output.txt` it is completely empty.

Both surprises come from treating terminal output as one undifferentiated stream and ignoring exit codes. Every Linux process communicates through three numbered file descriptors and finishes with a numeric status code.

## The Three Standard Streams

When any program starts, the kernel attaches three standard I/O streams to it:

| Stream | File Descriptor | Default Target | Purpose |
| :--- | :---: | :--- | :--- |
| `stdin` | `0` | Keyboard | Input read by a command |
| `stdout` | `1` | Terminal screen | Normal data output |
| `stderr` | `2` | Terminal screen | Diagnostic warnings and error messages |

Because `stdout` (1) and `stderr` (2) both print to your terminal by default, they look identical to the eye. Under the hood, they are separate channels so automated pipelines can consume normal output without choking on warnings.

## Redirection (`>`, `>>`, `2>`, `2>&1`)

Redirection tells the shell to route a file descriptor to a file instead of the terminal:

```bash
# Overwrite stdout (FD 1) into a file
ls /etc/os-release > ~/stdout.txt

# Append stdout instead of overwriting
echo "second line" >> ~/stdout.txt

# Redirect ONLY stderr (FD 2) into an error log
ls /nonexistent/path 2> ~/errors.log

# Send stdout to a file, and point stderr to the same destination as stdout
ls /etc/os-release /nonexistent/path > ~/combined.log 2>&1
```

Order matters with `2>&1`. The shell evaluates redirections left to right:
- `> combined.log 2>&1` first points `stdout` (`1`) to `combined.log`, then points `stderr` (`2`) to wherever `stdout` (`1`) is currently going (`combined.log`).
- `2>&1 > combined.log` points `stderr` to the terminal first, then moves `stdout` to the file—leaving errors on the screen.

When you want to silence noisy error output during a search, redirect `stderr` to `/dev/null` (the kernel's discard device):

```bash
find /etc -name "*.conf" 2>/dev/null
```

## Chaining Commands with Pipes (`|`)

A pipe (`|`) connects the `stdout` of the left command directly into the `stdin` of the right command—without writing any intermediate file to disk:

```bash
cat /etc/passwd | wc -l
```

By default, pipes carry only `stdout`. Errors written to `stderr` still go straight to the terminal unless merged with `2>&1` before the pipe.

## Exit Codes (`$?`) and Conditional Execution

Every process returns an integer exit code to its parent shell when it finishes. The shell stores the most recent command's exit code in `$?`:

- **`0`**: Success.
- **Non-zero (`1`–`255`)**: Failure. Common conventions include `1` (general error), `2` (invalid CLI usage), `126` (permission denied on executable), `127` (command not found), and `137` (`128 + 9`, killed by `SIGKILL`).

Check `$?` immediately after running a command (reading `$?` itself resets `$?` on the next command):

```bash
ls /etc/os-release >/dev/null
echo $?

ls /does-not-exist 2>/dev/null
echo $?
```

Shell operators let you chain commands based on exit codes:
- `cmd1 && cmd2`: Runs `cmd2` **only if** `cmd1` exited `0`.
- `cmd1 || cmd2`: Runs `cmd2` **only if** `cmd1` exited non-zero.

That is why CI runners stop a build as soon as any step exits non-zero, and why `mkdir -p dir && cd dir` prevents `cd` failures from running later commands in the wrong folder.

## Why This Matters in DevOps

**Docker logs.** `docker logs` captures both `stdout` and `stderr` from container `PID 1`. Apps configured to write errors to `stderr` and access logs to `stdout` automatically surface in container log aggregators.

**CI/CD pipelines.** GitHub Actions and shell scripts rely entirely on exit codes to decide pass or fail. Swallowing a failure with `|| true` or misinterpreting `2>` hides broken deployments.

## Key Takeaways

- Linux processes use three standard streams: `stdin` (`0`), `stdout` (`1`), and `stderr` (`2`).
- Use `>` to overwrite `stdout`, `>>` to append, `2>` to capture `stderr`, and `> file 2>&1` to capture both together.
- Pipes (`|`) feed one command's `stdout` into the next command's `stdin`.
- Exit code `0` means success and any non-zero value stored in `$?` signals failure; `&&` and `||` branch on exit status.
