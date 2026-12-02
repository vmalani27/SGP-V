# Lab 2: Controlling Streams, Pipes, and Exit Codes

## Scenario

An automated health-check script `/usr/local/bin/health-report` writes normal service telemetry to `stdout` and diagnostic failures to `stderr`, then exits with a status code indicating whether the node is healthy.

Your job is to separate its output streams, merge them when required, build a pipeline, and capture its exact exit status.

## Objectives

1. Separate `stdout` and `stderr` into distinct files using redirection.
2. Combine both streams into a single log file in the correct redirection order.
3. Chain commands using pipes (`|`) and inspect exit status codes (`$?`).

## Quick Reference

```bash
command > stdout.log 2> stderr.log
command > all.log 2>&1
echo $?
command1 | wc -l
```
