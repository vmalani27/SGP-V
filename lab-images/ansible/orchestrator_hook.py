#!/usr/bin/env python3
"""
Orchestrator integration hook for the multi-node Ansible EX294 lab.

Keeps control-plane services on `labops-net` strictly separate from
per-session Sysbox workstation networks (`lops-d*`) and Incus VM bridges (`lops-v*`).
"""

from __future__ import annotations

from dataclasses import asdict
from pathlib import Path
from typing import Dict, Any

import session_lifecycle as sl

CONTROL_PLANE_NETWORK = "labops-net"
EXERCISES_DIR = Path(__file__).parent / "exercises"


def provision_session(session_id: str, dry_run: bool = False, apply_nft: bool = False) -> Dict[str, Any]:
    """Create a session, generate its DNS inventory, and return orchestrator metadata."""
    rec = sl.create_session(session_id, dry_run=dry_run, apply_nft=apply_nft)
    inv_path = Path(rec.key_dir) / "inventory.ini"
    if not dry_run:
        sl.write_inventory(rec, inv_path)
    return {
        "session": asdict(rec),
        "inventory_path": str(inv_path),
        "control_plane_network": CONTROL_PLANE_NETWORK,
        "nft_commands": [" ".join(c) for c in sl.nft_update_commands(rec, "add")],
    }


def teardown_session(session_id: str, dry_run: bool = False, apply_nft: bool = False) -> Dict[str, Any]:
    """Destroy a session and return cleanup metadata."""
    sl.destroy_session(session_id, dry_run=dry_run, apply_nft=apply_nft)
    return {"session_id": session_id, "destroyed": True}


def available_exercises() -> list[str]:
    """Return exercise names that have a state-based grade.py."""
    if not EXERCISES_DIR.exists():
        return []
    return sorted(p.parent.name for p in EXERCISES_DIR.glob("*/grade.py"))
