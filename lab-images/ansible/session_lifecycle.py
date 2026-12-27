#!/usr/bin/env python3
"""
Phase 1 session & network lifecycle manager for the multi-node Ansible EX294 lab.

Manages isolated per-session topologies without --privileged, added capabilities,
or manual cgroup mounts:
  - Incus bridge:  lops-v<sid>  (<= 15 chars, Linux IFNAMSIZ limit)
  - Docker bridge: lops-d<sid>  (<= 15 chars, Linux IFNAMSIZ limit)
  - Managed VMs:   labops-<sid>-server{a,b,c,d} (Incus KVM, labops-rocky9-generic)
  - Workstation:   labops-<sid>-ws (Sysbox sysbox-runc, Docker CE for ansible-navigator)
  - Shared util:   lops-util (registry / mirror / git)
  - Firewall:      Dynamic nftables `inet labops` set/map elements (no blanket accept)
  - State store:   Persistent JSON file (~/.labops/ansible-sessions.json)
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
from dataclasses import asdict, dataclass, field
from pathlib import Path
from typing import List, Optional

STATE_FILE = Path(os.environ.get("LABOPS_ANSIBLE_STATE", "~/.labops/ansible-sessions.json")).expanduser()
DEFAULT_VM_IMAGE = os.environ.get("LABOPS_VM_IMAGE", "labops-rocky9-generic")
DEFAULT_VM_POOL = os.environ.get("LABOPS_VM_POOL", "labops-pool")
DEFAULT_WS_IMAGE = os.environ.get("LABOPS_WS_IMAGE", "sysbox-phase0-ws:rocky9")
DEFAULT_UTIL_NET = os.environ.get("LABOPS_UTIL_NET", "lops-util")
MANAGED_NODES = ("servera", "serverb", "serverc", "serverd")


def short_id(session_id: str) -> str:
    """Return a deterministic 4-char hex token so bridge names stay <= 15 chars."""
    return hashlib.sha1(session_id.encode("utf-8")).hexdigest()[:4]


def bridge_names(sid: str) -> tuple[str, str]:
    """Return (incus_bridge, docker_bridge), each guaranteed <= 15 characters."""
    vbr = f"lops-v{sid}"
    dbr = f"lops-d{sid}"
    assert len(vbr) <= 15 and len(dbr) <= 15, f"Bridge name too long: {vbr}, {dbr}"
    return vbr, dbr


def subnet_octet(sid: str) -> int:
    """Deterministically map session token to a /24 third octet in 10..249."""
    return 10 + (int(sid, 16) % 240)


@dataclass
class SessionRecord:
    session_id: str
    sid: str
    incus_bridge: str
    docker_bridge: str
    vm_subnet: str
    docker_subnet: str
    workstation_name: str
    vm_names: List[str] = field(default_factory=list)
    vm_ips: dict = field(default_factory=dict)
    key_dir: str = ""
    created_at: float = field(default_factory=time.time)
    last_active_at: float = field(default_factory=time.time)


def load_state() -> dict:
    if not STATE_FILE.exists():
        return {"sessions": {}}
    return json.loads(STATE_FILE.read_text(encoding="utf-8"))


def save_state(state: dict) -> None:
    STATE_FILE.parent.mkdir(parents=True, exist_ok=True)
    tmp = STATE_FILE.with_suffix(".tmp")
    tmp.write_text(json.dumps(state, indent=2, sort_keys=True), encoding="utf-8")
    tmp.replace(STATE_FILE)


def run_cmd(cmd: List[str], check: bool = True, capture: bool = False, dry_run: bool = False) -> subprocess.CompletedProcess:
    if dry_run:
        print(f"[DRY-RUN] {' '.join(cmd)}")
        return subprocess.CompletedProcess(cmd, 0, stdout="", stderr="")
    return subprocess.run(cmd, check=check, text=True, capture_output=capture)


def incus_cmd(args: List[str], **kwargs) -> subprocess.CompletedProcess:
    """Run incus CLI, transparently using sg incus-admin if needed."""
    cmd = ["incus", *args]
    return run_cmd(cmd, **kwargs)


def nft_update_commands(rec: SessionRecord, action: str) -> List[List[str]]:
    """
    Build nftables commands to add or remove session interfaces and
    intra-session pairs in `table inet labops`.
    """
    verb = "add" if action == "add" else "delete"
    vbr, dbr = rec.incus_bridge, rec.docker_bridge
    return [
        ["nft", verb, "element", "inet", "labops", "session_ifaces", f"{{ {dbr}, {vbr} }}"],
        ["nft", verb, "element", "inet", "labops", "intra_session", f"{{ {dbr} . {vbr}, {vbr} . {dbr} }}"],
    ]


def generate_session_keypair(session_id: str, dry_run: bool = False) -> Path:
    key_dir = Path(tempfile.gettempdir()) / f"labops-ssh-{session_id}"
    if dry_run:
        print(f"[DRY-RUN] ssh-keygen -t ed25519 -N '' -f {key_dir / 'id_ed25519'}")
        return key_dir
    if key_dir.exists():
        shutil.rmtree(key_dir)
    key_dir.mkdir(parents=True, mode=0o700)
    run_cmd(["ssh-keygen", "-t", "ed25519", "-N", "", "-f", str(key_dir / "id_ed25519"), "-q"])
    return key_dir


def create_session(
    session_id: str,
    vm_memory: str = "768MiB",
    vm_cpus: str = "1",
    ws_memory: str = "2g",
    ws_cpus: str = "2",
    ws_pids: str = "512",
    dry_run: bool = False,
    apply_nft: bool = False,
) -> SessionRecord:
    state = load_state()
    if session_id in state["sessions"]:
        raise RuntimeError(f"Session '{session_id}' already exists")

    sid = short_id(session_id)
    vbr, dbr = bridge_names(sid)
    oct_ = subnet_octet(sid)
    vm_subnet = f"10.201.{oct_}.0/24"
    vm_gw = f"10.201.{oct_}.1/24"
    docker_subnet = f"10.202.{oct_}.0/24"
    ws_name = f"labops-{sid}-ws"
    vm_names = [f"labops-{sid}-{node}" for node in MANAGED_NODES]

    key_dir = generate_session_keypair(session_id, dry_run=dry_run)
    pubkey = "ssh-ed25519 DRYRUN" if dry_run else (key_dir / "id_ed25519.pub").read_text(encoding="utf-8").strip()

    rec = SessionRecord(
        session_id=session_id,
        sid=sid,
        incus_bridge=vbr,
        docker_bridge=dbr,
        vm_subnet=vm_subnet,
        docker_subnet=docker_subnet,
        workstation_name=ws_name,
        vm_names=vm_names,
        key_dir=str(key_dir),
    )

    # 1. Per-session Incus bridge
    incus_cmd(
        ["network", "create", vbr, f"ipv4.address={vm_gw}", "ipv4.nat=true", "ipv6.address=none"],
        dry_run=dry_run,
    )

    # 2. Per-session Docker workstation network (explicit bridge name <= 15 chars)
    run_cmd(
        [
            "docker", "network", "create",
            "--subnet", docker_subnet,
            "-o", f"com.docker.network.bridge.name={dbr}",
            dbr,
        ],
        dry_run=dry_run,
    )

    # 3. Dynamic nftables updates (never run sudo silently; print if apply_nft=False)
    for nft_cmd in nft_update_commands(rec, "add"):
        if apply_nft:
            run_cmd(nft_cmd, dry_run=dry_run)
        else:
            print(f"[NFT-PENDING] sudo {' '.join(nft_cmd)}")

    # 4. Launch 4 minimal Rocky 9 GenericCloud VMs with cloud-init SSH key injection
    user_data = (
        "#cloud-config\n"
        "users:\n"
        "  - name: student\n"
        "    sudo: ALL=(ALL) NOPASSWD:ALL\n"
        "    shell: /bin/bash\n"
        "    ssh_authorized_keys:\n"
        f"      - {pubkey}\n"
        "ssh_pwauth: false\n"
    )
    for vm_name in vm_names:
        incus_cmd(
            [
                "init", DEFAULT_VM_IMAGE, vm_name, "--vm",
                "--storage", DEFAULT_VM_POOL,
                "--network", vbr,
                "--config", f"limits.cpu={vm_cpus}",
                "--config", f"limits.memory={vm_memory}",
                "--config", "security.secureboot=false",
            ],
            dry_run=dry_run,
        )
        incus_cmd(["config", "set", vm_name, f"cloud-init.user-data={user_data}"], dry_run=dry_run)
        incus_cmd(["config", "device", "add", vm_name, "cloud-init", "disk", "source=cloud-init:config"], dry_run=dry_run)
        incus_cmd(["start", vm_name], dry_run=dry_run)

    # 5. Launch Sysbox workstation container (no --privileged, no cap-add, no cgroup mounts)
    run_cmd(
        [
            "docker", "run", "-d",
            "--runtime=sysbox-runc",
            "--name", ws_name,
            "--network", dbr,
            "--memory", ws_memory,
            "--cpus", ws_cpus,
            "--pids-limit", ws_pids,
            DEFAULT_WS_IMAGE,
        ],
        dry_run=dry_run,
    )

    if not dry_run:
        state["sessions"][session_id] = asdict(rec)
        save_state(state)
    return rec


def destroy_session(session_id: str, dry_run: bool = False, apply_nft: bool = False) -> None:
    state = load_state()
    data = state["sessions"].get(session_id)
    if not data:
        raise RuntimeError(f"Session '{session_id}' not found in {STATE_FILE}")
    rec = SessionRecord(**data)

    # 1. Remove workstation container
    run_cmd(["docker", "rm", "-f", rec.workstation_name], check=False, dry_run=dry_run)

    # 2. Delete all 4 VMs and any extra block volumes
    for vm_name in rec.vm_names:
        incus_cmd(["delete", "-f", vm_name], check=False, dry_run=dry_run)
        incus_cmd(["storage", "volume", "delete", DEFAULT_VM_POOL, f"{vm_name}-extra"], check=False, dry_run=dry_run)

    # 3. Remove nftables elements before deleting bridges
    for nft_cmd in nft_update_commands(rec, "delete"):
        if apply_nft:
            run_cmd(nft_cmd, check=False, dry_run=dry_run)
        else:
            print(f"[NFT-PENDING] sudo {' '.join(nft_cmd)}")

    # 4. Delete Docker network and Incus bridge so no stale interfaces remain
    run_cmd(["docker", "network", "rm", rec.docker_bridge], check=False, dry_run=dry_run)
    incus_cmd(["network", "delete", rec.incus_bridge], check=False, dry_run=dry_run)

    # 5. Remove ephemeral session SSH keys
    if rec.key_dir and not dry_run:
        shutil.rmtree(rec.key_dir, ignore_errors=True)

    if not dry_run:
        del state["sessions"][session_id]
        save_state(state)


def write_inventory(rec: SessionRecord, output_path: Path) -> Path:
    """Write a per-session INI inventory using DNS names (lab.example.com)."""
    lines = ["[managed]"]
    for node in MANAGED_NODES:
        lines.append(f"{node}.lab.example.com")
    lines.extend([
        "",
        "[managed:vars]",
        "ansible_user=student",
        f"ansible_ssh_private_key_file={rec.key_dir}/id_ed25519",
        'ansible_ssh_common_args="-o StrictHostKeyChecking=no"',
        "",
    ])
    output_path.parent.mkdir(parents=True, exist_ok=True)
    output_path.write_text("\n".join(lines), encoding="utf-8")
    return output_path


def list_sessions() -> None:
    state = load_state()
    print(json.dumps(state, indent=2, sort_keys=True))


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(description="LabOps Ansible EX294 session lifecycle manager")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_create = sub.add_parser("create", help="Provision an isolated session")
    p_create.add_argument("session_id", nargs="?", default=None)
    p_create.add_argument("--dry-run", action="store_true")
    p_create.add_argument("--apply-nft", action="store_true")

    p_destroy = sub.add_parser("destroy", help="Tear down a session and clean up interfaces")
    p_destroy.add_argument("session_id")
    p_destroy.add_argument("--dry-run", action="store_true")
    p_destroy.add_argument("--apply-nft", action="store_true")

    sub.add_parser("list", help="List persisted sessions")

    args = parser.parse_args(argv)
    if args.cmd == "create":
        sid = args.session_id or f"s-{secrets.token_hex(3)}"
        rec = create_session(sid, dry_run=args.dry_run, apply_nft=args.apply_nft)
        print(json.dumps(asdict(rec), indent=2))
    elif args.cmd == "destroy":
        destroy_session(args.session_id, dry_run=args.dry_run, apply_nft=args.apply_nft)
        print(f"Destroyed session '{args.session_id}'")
    elif args.cmd == "list":
        list_sessions()
    return 0


if __name__ == "__main__":
    sys.exit(main())
