# Vagrant VM Testing & Production-Parity Setup

`vagrant/` provisions an isolated Ubuntu 22.04 LTS VM (`generic/ubuntu2204`, 4 vCPUs, 3072 MB RAM, nested virtualization enabled for Sysbox) on VMware Desktop or VirtualBox to verify the full Linux installation, self-provisioning, and container lifecycle end to end.

## 1. Provisioning Modes (`LABOPS_MODE`)

`vagrant/Vagrantfile` supports two modes controlled by the `LABOPS_MODE` environment variable:

| Mode | Preinstalled Tools | Installer Source | What It Tests |
| --- | --- | --- | --- |
| **`prod`** *(default)* | None (bare Ubuntu 22.04 box) | `curl -fsSL <LABOPS_INSTALL_URL> \| bash` as non-root `vagrant` | Real student installation flow: `install.sh` downloads `labops-linux-amd64`, `labops start` runs `EnsureNativeLinuxProvisioned` to install Docker CE + Sysbox CE, grants `docker` group/`setfacl` socket access, and pulls CDN content + digest-pinned ECR images. |
| **`local`** | Docker CE (`install-docker.sh`), Sysbox CE (`install-sysbox.sh`), lab images (`build-lab-images.sh`) | Syncs local `../core`, `../next-app`, `../lab-images` and runs `core/build.sh` | Tests uncommitted local changes to `core/`, `next-app/`, or `lab-images/` compiled inside the VM before pushing. |

### Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `LABOPS_MODE` | `prod` | Set to `prod` for bare-VM `curl \| bash` parity or `local` for local source compilation. |
| `LABOPS_INSTALL_URL` | `https://d37f3tb4gwcvf6.cloudfront.net/install.sh` | Installer URL in `prod` mode (override with Beta or a branch preview URL). |
| `LABOPS_CHANNEL` | `beta` | Build channel used in `local` mode when compiling `core/build.sh`. |
| `CDN_URL` | `https://d14gsrjbqa9k9d.cloudfront.net` | CDN URL compiled via `ldflags` in `local` mode. |
| `LABOPS_RUN_TESTS` | unset | Set to `1` to run `provisioning/test-e2e.sh` automatically during `vagrant up`. |

## 2. Running Vagrant Tests

### Production-Parity Run (Default)

Test the published Production installer on a clean VM:

```powershell
.\vagrant\time-boot.bat
```

Or run manually from `vagrant/`:

```powershell
cd vagrant
$env:LABOPS_RUN_TESTS = "1"
vagrant up
```

### Testing Against Beta or a Feature Preview

Point `LABOPS_INSTALL_URL` to the target environment's `install.sh`:

```powershell
# Beta (dev branch)
$env:LABOPS_INSTALL_URL = "https://d14gsrjbqa9k9d.cloudfront.net/install.sh"
.\vagrant\time-boot.bat

# Feature preview branch (e.g. feature/vagrant-testing -> slug feature-vagrant-testing)
$env:LABOPS_INSTALL_URL = "https://d3rqfqpemi0u1s.cloudfront.net/previews/feature-vagrant-testing/install.sh"
.\vagrant\time-boot.bat
```

### Local Source-Build Run (`LABOPS_MODE=local`)

Test local edits in `core/` and `next-app/` inside a clean VM:

```powershell
$env:LABOPS_MODE = "local"
.\vagrant\time-boot.bat
```

To re-run only the E2E verification suite against an already-booted VM:

```powershell
cd vagrant
vagrant ssh -c "bash /vagrant/provisioning/test-e2e.sh"
```

## 3. What `test-e2e.sh` Verifies

`vagrant/provisioning/test-e2e.sh` runs inside the guest as user `vagrant` and verifies:

1. **CLI & Sysbox runtime**: `labops status` succeeds and `docker info` reports `sysbox-runc` without `sudo`.
2. **Daemon, content sync & Gitea proxy**:
   - `GET /health` returns `status=ok`, `docker=connected`.
   - `GET /api/local-content/version` and `/api/local-content/courses` return synced curriculum metadata.
   - `GET /git/` proxies cleanly to `labops-git-server` (`:3001`).
3. **Sysbox lab lifecycle & port proxying**:
   - `POST /labs` starts `labops-ubuntu:latest` with `HostConfig.Runtime == "sysbox-runc"`.
   - Starts a `127.0.0.1:8080` Python HTTP server inside the container and asserts `GET /labs/{sid}/open-ports` detects `[8080]`.
   - Verifies `GET /labs/{sid}/proxy/8080/` returns the decoded chunked response (`200`) and `GET /labs/{sid}/proxy/8080/redir` rewrites root-relative `Location` headers (`302` -> `/labs/{sid}/proxy/8080/login`).
   - Cleans up the lab container (`DELETE /labs/{sid}`).
4. **System diagnostics**: `labops doctor` passes all host checks.

`vagrant/time-boot.bat` also checks `http://localhost:3000/health` from the Windows host via Vagrant port forwarding (`guest: 3000 -> host: 3000`) before invoking `test-e2e.sh`. Inside the guest, `install-labops.sh` sets `LABOPS_API_PORT=0.0.0.0:3000` (overriding the host-default `127.0.0.1:3000` bind) so forwarded NAT traffic from Windows reaches the daemon.

## 4. Vagrant File Layout

| File | Role |
| --- | --- |
| `vagrant/Vagrantfile` | Dual-mode (`prod` / `local`) VM config, nested virtualization, and port forwards (`2222`, `3000`, `3001`). |
| `vagrant/time-boot.bat` | Windows boot timer, host `/health` check, and automated `test-e2e.sh` runner. |
| `vagrant/provisioning/install-labops.sh` | Runs `curl \| bash` in `prod` mode or compiles `core/build.sh` in `local` mode, configures `LABOPS_API_PORT=0.0.0.0:3000`, and enables `labops.service`. |
| `vagrant/provisioning/test-e2e.sh` | In-VM E2E verification script (`status`, `doctor`, content sync, `/git/`, Sysbox lab, `open-ports`, HTTP proxy). |
| `vagrant/provisioning/install-docker.sh` | Installs pinned Docker CE `5:27.5.1` (`local` mode only). |
| `vagrant/provisioning/install-sysbox.sh` | Installs Sysbox CE `0.7.0` and configures `/etc/docker/daemon.json` (`local` mode only). |
| `vagrant/provisioning/build-lab-images.sh` | Pulls/builds lab images for local source testing (`local` mode only). |

## 5. Syntax & Config Validation

Validate changes to `Vagrantfile` and provisioning scripts before booting a VM:

```powershell
cd vagrant
vagrant validate

$env:LABOPS_MODE = "local"; $env:LABOPS_RUN_TESTS = "1"
vagrant validate
```

```bash
bash -n vagrant/provisioning/install-labops.sh
bash -n vagrant/provisioning/test-e2e.sh
```
