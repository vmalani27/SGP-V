# Lab 6: Debugging PATH and Persistent Environment Config

## Scenario

An operations utility `opsctl` has been installed under `/opt/ops-cli/bin/opsctl`, and a helper script `/usr/local/bin/check-env` expects `APP_ENV` to be exported in the environment.

Right now, running `opsctl` fails with `command not found`, and `check-env` reports that `APP_ENV` is unset. Fix both persistently in your shell configuration so new terminal sessions inherit them automatically.

## Objectives

1. Distinguish local shell variables from exported environment variables.
2. Add a custom binary directory to `$PATH` persistently.
3. Export application configuration variables in `~/.bashrc` and verify in a fresh subshell.

## Quick Reference

```bash
echo "$PATH"
printenv APP_ENV
export PATH="$PATH:/opt/ops-cli/bin"
source ~/.bashrc
bash -ic 'which opsctl'
```
