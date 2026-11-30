from __future__ import annotations

import json
import logging
import threading
import urllib.error
import urllib.request
from datetime import datetime, timezone
from typing import Any

from app.config import CDN_URL, IMAGE_CHECK_INTERVAL_SECONDS, LABOPS_CHANNEL
from app.services.docker_service import DockerService, get_docker_service

logger = logging.getLogger(__name__)

APP_IMAGE_KEYS = {"frontend", "orchestrator", "proxy", "git-server"}
RETIRED_IMAGE_KEYS = {"content-sync"}

IMAGE_DISPLAY_NAMES = {
    "frontend": "Frontend Service",
    "orchestrator": "Orchestrator Service",
    "content-sync": "Content-Sync Sidecar",
    "proxy": "Proxy Gateway",
    "git-server": "Git Server",
    "labops-ubuntu": "Base Ubuntu Lab",
    "labops-centos": "CentOS Stream 9 Lab",
    "labops-docker": "Docker Lab (DinD)",
    "labops-docker-fundamentals": "Docker Fundamentals Lab",
    "labops-docker-build": "Docker Build Lab",
    "labops-git-fundamentals": "Git Fundamentals Lab",
}


def _extract_digests(repo_digests: list[str] | None) -> list[str]:
    digests: list[str] = []
    for item in repo_digests or []:
        if "@" in item:
            digests.append(item.split("@", 1)[1].strip().lower())
    return digests


def _normalize_digest(value: str | None) -> str:
    if not value:
        return ""
    d = value.strip().lower()
    if d and not d.startswith("sha256:"):
        d = f"sha256:{d}"
    return d


class ImageUpdateService:
    _instance: "ImageUpdateService | None" = None

    def __new__(cls) -> "ImageUpdateService":
        if cls._instance is None:
            cls._instance = super().__new__(cls)
            cls._instance._init_state()
        return cls._instance

    def _init_state(self) -> None:
        self._lock = threading.Lock()
        self._last_etag: str = ""
        self._cached_manifest: dict[str, Any] | None = None
        self._last_status: dict[str, Any] | None = None
        self._last_error: str | None = None

    def _fetch_release_manifest(self) -> tuple[dict[str, Any] | None, str | None]:
        if not CDN_URL or not LABOPS_CHANNEL:
            return None, "CDN_URL or LABOPS_CHANNEL is not configured"

        url = f"{CDN_URL}/releases/{LABOPS_CHANNEL}.json"
        req = urllib.request.Request(url, method="GET")
        if self._last_etag and self._cached_manifest is not None:
            req.add_header("If-None-Match", self._last_etag)

        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                etag = resp.headers.get("ETag", "")
                if etag:
                    self._last_etag = etag
                data = json.loads(resp.read().decode("utf-8"))
                if isinstance(data, dict):
                    self._cached_manifest = data
                    return data, None
                return None, "Invalid release manifest payload"
        except urllib.error.HTTPError as exc:
            if exc.code == 304 and self._cached_manifest is not None:
                return self._cached_manifest, None
            return self._cached_manifest, f"HTTP {exc.code} fetching {url}"
        except Exception as exc:
            return self._cached_manifest, f"Failed to check {url}: {exc}"

    def _inspect_local_images(
        self, docker_svc: DockerService
    ) -> tuple[dict[str, Any], list[dict[str, Any]], int]:
        all_images = docker_svc.client.images.list()
        tag_map: dict[str, Any] = {}
        local_inventory: list[dict[str, Any]] = []
        dangling_count = 0

        for img in all_images:
            tags = list(img.tags or [])
            if not tags:
                dangling_count += 1
                continue

            is_labops = any("labops" in t for t in tags)
            if is_labops:
                attrs = img.attrs or {}
                local_inventory.append(
                    {
                        "id": img.short_id,
                        "tags": tags,
                        "repo_digests": attrs.get("RepoDigests") or [],
                        "size_bytes": attrs.get("Size", 0),
                        "created": attrs.get("Created", ""),
                    }
                )

            for tag in tags:
                tag_map[tag] = img

        return tag_map, local_inventory, dangling_count

    def check_for_updates(self, force_manifest: bool = False) -> dict[str, Any]:
        with self._lock:
            if force_manifest:
                self._last_etag = ""

            manifest, fetch_error = self._fetch_release_manifest()
            self._last_error = fetch_error

            docker_svc = get_docker_service()
            tag_map, local_inventory, dangling_count = self._inspect_local_images(docker_svc)

            images_report: list[dict[str, Any]] = []
            outdated_count = 0
            missing_count = 0
            app_update_required = False
            lab_update_available = False

            manifest_images = (manifest or {}).get("images") or {}
            for key in sorted(manifest_images.keys()):
                if key in RETIRED_IMAGE_KEYS:
                    continue
                meta = manifest_images.get(key) or {}
                remote = (meta.get("remote") or "").strip()
                alias = (meta.get("alias") or "").strip()
                upstream_digest = _normalize_digest(meta.get("digest"))
                category = "app" if key in APP_IMAGE_KEYS else "lab"

                local_img = tag_map.get(remote) or (tag_map.get(alias) if alias else None)
                local_digests: list[str] = []
                local_size = 0
                if local_img is not None:
                    attrs = local_img.attrs or {}
                    local_digests = _extract_digests(attrs.get("RepoDigests"))
                    local_size = attrs.get("Size", 0)

                if local_img is None:
                    status = "missing"
                    update_available = True
                    missing_count += 1
                elif not upstream_digest:
                    status = "up_to_date"
                    update_available = False
                elif not local_digests:
                    # Local dev build (not pulled from registry) has no RepoDigests
                    status = "local_build"
                    update_available = False
                elif upstream_digest in local_digests:
                    status = "up_to_date"
                    update_available = False
                else:
                    status = "outdated"
                    update_available = True
                    outdated_count += 1

                if update_available:
                    if category == "app":
                        app_update_required = True
                    else:
                        lab_update_available = True

                images_report.append(
                    {
                        "key": key,
                        "name": IMAGE_DISPLAY_NAMES.get(key, key),
                        "category": category,
                        "remote": remote,
                        "alias": alias or None,
                        "status": status,
                        "update_available": update_available,
                        "upstream_digest": upstream_digest or None,
                        "local_digests": local_digests,
                        "size_bytes": local_size,
                    }
                )

            has_update = (outdated_count + missing_count) > 0
            status_payload = {
                "has_update": has_update,
                "requires_app_restart": app_update_required,
                "has_lab_updates": lab_update_available,
                "channel": LABOPS_CHANNEL,
                "release_version": (manifest or {}).get("version"),
                "published_at": (manifest or {}).get("published_at"),
                "checked_at": datetime.now(timezone.utc).isoformat(),
                "check_interval_seconds": IMAGE_CHECK_INTERVAL_SECONDS,
                "outdated_count": outdated_count,
                "missing_count": missing_count,
                "dangling_count": dangling_count,
                "update_command": "labops stop && labops update && labops start",
                "error": fetch_error,
                "images": images_report,
                "local_images": local_inventory,
            }
            self._last_status = status_payload
            return status_payload

    def get_cached_status(self) -> dict[str, Any]:
        if self._last_status is not None:
            return self._last_status
        return self.check_for_updates(force_manifest=False)

    def pull_updated_lab_images(self) -> dict[str, Any]:
        """Pull outdated or missing lab runtime images (never touches running app containers)."""
        current = self.check_for_updates(force_manifest=True)
        docker_svc = get_docker_service()
        pulled: list[str] = []
        failed: list[dict[str, str]] = []

        for img in current.get("images", []):
            if img.get("category") != "lab" or not img.get("update_available"):
                continue
            remote = img.get("remote")
            alias = img.get("alias")
            if not remote:
                continue
            try:
                if ":" in remote:
                    repo, tag = remote.rsplit(":", 1)
                    pulled_img = docker_svc.client.images.pull(repo, tag=tag)
                else:
                    pulled_img = docker_svc.client.images.pull(remote)
                if alias:
                    if ":" in alias:
                        a_repo, a_tag = alias.rsplit(":", 1)
                        pulled_img.tag(a_repo, tag=a_tag)
                    else:
                        pulled_img.tag(alias)
                pulled.append(img["key"])
            except Exception as exc:
                failed.append({"key": img["key"], "error": str(exc)})

        refreshed = self.check_for_updates(force_manifest=False)
        return {
            "pulled": pulled,
            "failed": failed,
            "status": refreshed,
        }


def get_image_update_service() -> ImageUpdateService:
    return ImageUpdateService()
