# Ansible EX294 Multi-Node Lab — Architecture & Phase 0/1 Design Note

## 1. Topology (Per Isolated Student Session)
| Component | Runtime | Image / Base | Purpose |
|---|---|---|---|
| `workstation` | Docker + `sysbox-runc` (no `--privileged`, no added caps, no manual cgroup mounts) | Rocky Linux 9 (`sysbox-phase0-ws:rocky9`) | Only terminal exposed to student; runs `ansible-navigator` with inner Docker CE |
| `utility` | Docker + `sysbox-runc` | `registry:2` / mirror / git | Shared read-only container registry, collection mirror, git server (`lops-util`) |
| `servera`–`serverd` | Incus KVM VMs (`/dev/kvm`) | `labops-rocky9-generic` (`Rocky-9-GenericCloud-Base.latest.x86_64.qcow2`) + `cloud-init:config` | Real Rocky 9 kernel with `systemd`, `sshd`, `firewalld`, SELinux `Enforcing`, `parted`/LVM/swap |

## 2. Docker EE vs. Red Hat Podman EE (Recorded Difference)
- **Red Hat EX294 environment:** Uses **Podman** as the `ansible-navigator` container engine (`container-engine: podman`).
- **LabOps environment:** Uses **Docker CE** inside Sysbox (`container-engine: docker`).
- **Why:** In Phase 0 under `sysbox-runc` 0.7.2 CE on Debian 13 (kernel 6.12), rootless Podman failed first on `newuidmap` (`subuid`/`subgid` out of mapped range + missing filecaps) and, after fixing both, failed on a `sysbox-fs` procfs error reading `/proc/sys/crypto/fips_enabled` (`input/output error`). Rootful Podman also failed without `/dev/fuse` (`fuse: device not found`). Docker inside Sysbox works natively out of the box and ran `ansible-navigator` against all 4 Rocky 9 VMs cleanly.
- **Student impact:** Commands inside the execution environment (`ansible-navigator run`, collections, `become`, `dnf`, SELinux, LVM) behave identically; only the underlying container engine CLI differs (`docker` vs `podman`).

## 3. Reconciled Phase 0 Item 5 RAM Measurement
The **`12,557 MiB` peak host RAM** measurement (out of `14,811 MiB` total, `0 MiB` swap) had **all 4 VMs running simultaneously** alongside `labops-ws` and `labops-utility`:
- `labops-selinux-test` (`10.200.0.247` — acting as `servera`)
- `labops-serverb` (`10.200.0.115`, 768 MiB cap)
- `labops-serverc` (`10.200.0.68`, 768 MiB cap)
- `labops-serverd` (`10.200.0.31`, 768 MiB cap)

Measured progression:
- Baseline (2 VMs + `labops-ws` already running): `11,209 MiB` used (`3,601 MiB` avail)
- Idle (4 VMs + `labops-ws` + `labops-utility`): `12,489 MiB` used (`2,321 MiB` avail)
- Peak during 4-node `pb4.yml` (`ansible-navigator` Docker EE, duration `10s`): **`12,557 MiB` used (`2,253 MiB` avail), `0 MiB` swap**
- Delta for adding 3 × 768 MiB VMs + `utility` + 4-node playbook: **`+1,348 MiB`**

## 4. Network Isolation (`nftables inet labops`)
All bridge names respect the Linux 15-character `IFNAMSIZ` limit (`lops-v<4hex>`, `lops-d<4hex>`, `lops-util`).
A single `nftables` `forward` hook at `priority -5` governs both Docker and Incus bridges in one place (because `DOCKER-USER` alone did not reliably allow `lops-da <-> lops-va` traffic across Incus bridges).

Verified **15 / 15 PASS** in Phase 0:
- Allowed: `ws-a -> vm-a`, `ws-b -> vm-b`, `ws-a/b -> util-t`, `vm-a -> util-t`
- Dropped: `ws-a <-> ws-b`, `ws-a -> vm-b`, `ws-b -> vm-a`, `vm-a <-> vm-b`, `vm-a -> ws-b`, `vm-b -> ws-a`, `util-t -> ws-a/b`

## 5. Offline Package & Collection Mirror (`lops-util`)
- **No permanent outbound `DOCKER-USER` rules** are added for individual session bridges (`lops-v*`) or host NICs (`wlp2s0`).
- **Target path:** Run a local read-only mirror/cache container on `lops-util` serving cached Rocky 9 BaseOS/AppStream RPMs, container images (`labops-ee:rocky9`), and vendored Ansible collection tarballs (including `fedora.linux_system_roles`). Managed VMs and workstations point their `.repo` / `ansible.cfg` / `ansible-navigator.yml` at `lops-util` over the already-permitted one-way `session_ifaces -> lops-util` rule.

### Offline Collection Cache Steps (no Galaxy 503 dependency)
1. **Fetch once on a host with Galaxy/mirror access** into a local directory (e.g., `/opt/labops-mirror/collections/`):
   ```bash
   ansible-galaxy collection download fedora.linux_system_roles ansible.posix community.general \
     -p /opt/labops-mirror/collections/
   ```
2. **Serve read-only on `lops-util`** (HTTP via `nginx:alpine` or `registry:2` sidecar for images).
3. **Install offline in `labops-ee:rocky9`** using `--no-deps` against the cached tarballs:
   ```dockerfile
   COPY collections/*.tar.gz /tmp/collections/
   RUN ansible-galaxy collection install /tmp/collections/*.tar.gz --no-deps -p /usr/share/ansible/collections \
       && rm -rf /tmp/collections
   ```
4. **Verify:** `docker run --rm labops-ee:rocky9 ansible-galaxy collection list` must show `ansible.posix`, `community.general`, and `fedora.linux_system_roles`.

## 6. Known Gaps / Not Yet Live-Tested
- **4-VM `ansible-navigator` + `fedora.linux_system_roles` convergence:** `smoke-p3` and `smoke-sel` verified single-VM provisioning, offline state changes, state-based grading (`FAIL` → `PASS`), and clean teardown; full 4-VM `fedora.linux_system_roles` playbook runs are pending Galaxy recovery or a cached collection tarball.
- **Populated `lops-util` offline RPM/collection cache:** Design and build steps are documented above, but no live `nginx`/RPM mirror container is currently running on `lops-util`.
- **Dynamic `nftables` set add/delete under a multi-session run:** Static `table inet labops` isolation passed **15 / 15** in Phase 0; automated `add`/`delete element` via `session_lifecycle.py --apply-nft` has not yet been live-tested with two concurrent orchestrator-driven sessions.
