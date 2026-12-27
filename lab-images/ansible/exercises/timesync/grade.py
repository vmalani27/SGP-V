#!/usr/bin/env python3
"""
State-based grader for the `timesync` EX294-style exercise.

Checks the actual live state of managed nodes over SSH (chronyd active and
time.lab.example.com configured in /etc/chrony.conf). Never reads student playbook text.
"""

from __future__ import annotations

import argparse
import subprocess
import sys
from typing import List


def check_node(host: str, user: str, key_path: str) -> tuple[bool, str]:
    cmd = [
        "ssh",
        "-o", "BatchMode=yes",
        "-o", "StrictHostKeyChecking=no",
        "-o", "ConnectTimeout=5",
        "-i", key_path,
        f"{user}@{host}",
        "systemctl is-active chronyd && grep -Eq '^(server|pool)[[:space:]]+time\\.lab\\.example\\.com' /etc/chrony.conf && echo TIMESYNC_OK",
    ]
    res = subprocess.run(cmd, text=True, capture_output=True)
    ok = res.returncode == 0 and "TIMESYNC_OK" in res.stdout
    detail = res.stdout.strip() or res.stderr.strip() or f"exit={res.returncode}"
    return ok, detail


def main(argv: List[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Grade timesync exercise by checking live node state")
    parser.add_argument("--hosts", nargs="+", required=True, help="Managed node DNS names or IPs")
    parser.add_argument("--user", default="student")
    parser.add_argument("--key", required=True, help="Path to session SSH private key")
    args = parser.parse_args(argv)

    all_ok = True
    for host in args.hosts:
        ok, detail = check_node(host, args.user, args.key)
        status = "PASS" if ok else "FAIL"
        print(f"[{status}] {host}: {detail}")
        if not ok:
            all_ok = False
    return 0 if all_ok else 1


if __name__ == "__main__":
    sys.exit(main())
