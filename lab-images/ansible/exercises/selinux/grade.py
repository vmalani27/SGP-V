#!/usr/bin/env python3
"""
State-based grader for the `selinux` EX294-style exercise.

Checks live node state over SSH: SELinux Enforcing, persistent boolean
`httpd_can_network_connect` on, and `/srv/www` labeled `httpd_sys_content_t`.
Never reads student playbook text.
"""

from __future__ import annotations

import argparse
import subprocess
import sys
from typing import List


def check_node(host: str, user: str, key_path: str) -> tuple[bool, str]:
    remote = (
        "test \"$(getenforce)\" = Enforcing && "
        "getsebool httpd_can_network_connect | grep -q ' --> on$' && "
        "ls -Zd /srv/www | grep -q 'httpd_sys_content_t' && "
        "echo SELINUX_OK"
    )
    cmd = [
        "ssh",
        "-o", "BatchMode=yes",
        "-o", "StrictHostKeyChecking=no",
        "-o", "ConnectTimeout=5",
        "-i", key_path,
        f"{user}@{host}",
        remote,
    ]
    res = subprocess.run(cmd, text=True, capture_output=True)
    ok = res.returncode == 0 and "SELINUX_OK" in res.stdout
    detail = res.stdout.strip() or res.stderr.strip() or f"exit={res.returncode}"
    return ok, detail


def main(argv: List[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Grade selinux exercise by checking live node state")
    parser.add_argument("--hosts", nargs="+", required=True)
    parser.add_argument("--user", default="student")
    parser.add_argument("--key", required=True)
    args = parser.parse_args(argv)

    all_ok = True
    for host in args.hosts:
        ok, detail = check_node(host, args.user, args.key)
        print(f"[{'PASS' if ok else 'FAIL'}] {host}: {detail}")
        if not ok:
            all_ok = False
    return 0 if all_ok else 1


if __name__ == "__main__":
    sys.exit(main())
