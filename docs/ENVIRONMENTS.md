# DevPal: Environment control

Design notes for letting DevPal (running in Docker) control other systems: the local machine, remote machines over SSH, and VMs on the host.

## Goal
An environment handler with one interface (`envctl.Environment`) and several backends. First two backends: local and remote (ssh + sftp). VM power control (VMware) comes next.

## How a containerized DevPal can control VMs on the host
1. **Mount the libvirt socket** (KVM/QEMU): `-v /var/run/libvirt/libvirt-sock:...`, with `virsh` or libvirt bindings in the image. Simple, but anything holding the socket controls every VM.
2. **libvirt over the network** (`qemu+ssh://`, `qemu+tls://`): no host mounts, key or certs passed as secrets. Better for security and multi-host.
3. **Hypervisor API**: VirtualBox `vboxwebsrv`, vSphere/ESXi API, Proxmox REST, Hyper-V over WinRM/SSH, VMware `vmrest`.
4. **Host-side agent**: a small service exposing an allow-listed API (`start`, `stop`, `snapshot`, `status`).

Caveats:
- Docker Desktop on macOS/Windows runs containers in its own VM, so socket mounts do not reach the host. Use options 2-4.
- Do not use `--privileged` or `/dev/kvm` just to control VMs. Those are for running VMs inside the container.
- `/var/run/docker.sock` is root-equivalent on the host. Avoid it for this.

## Chosen setup for this project
Host: Arch Linux. Hypervisor: VMware Workstation (AUR `vmware-workstation`, modules from `vmware-host-modules`; enable `vmware-networks.service` and `vmware-usbarbitrator.service`). Workstation Pro is free for personal use; check Broadcom's current terms.

### VMware control options
**A. `vmrest` (REST API shipped with Workstation), start here**
- Set credentials once: `vmrest -C`.
- Run `vmrest -i <docker-bridge-ip> -p 8697` (check with `ip addr show docker0`; a compose network has a different gateway, check `docker network inspect`). The default bind is 127.0.0.1, which a bridged container cannot reach. Do not bind 0.0.0.0.
- In `compose.yaml`: `extra_hosts: ["host.docker.internal:host-gateway"]`, then call `http://host.docker.internal:8697/api/vms`.
- Covers list, power on/off/suspend, IP addresses, networks, shared folders. To our knowledge it does not do snapshots or guest commands. Verify against the API spec your version serves.
- Keep the vmrest password encrypted in DevPal's settings, same as the git token.

**B. SSH + `vmrun` on the host**
- `vmrun` is the full CLI: `start`, `stop`, `suspend`, `snapshot`, `revertToSnapshot`, `runProgramInGuest`, `copyFileToGuest`. Guest operations need VMware Tools or open-vm-tools in the VM.
- Dedicated host user, key restricted in `authorized_keys` (`command="..."` or a wrapper script).
- Do not run `vmrun` inside the container by mounting `/usr/lib/vmware`; it depends on host libraries and kernel modules.

### Security notes
- Least privilege: dedicated users, restricted keys, bridge-only binding.
- Secrets (SSH keys, passwords) via env, Docker secrets, or DevPal's encrypted settings. Never in code or logs.
- Verify SSH host keys (known_hosts). Do not disable checking.

## Architecture
Package `src/envctl`:
- `Environment` interface: `Exec(ctx, ExecRequest) (ExecResult, error)`, `Upload`, `Download`, `Stat`, `List`, `Remove`, `MkdirAll`, `Close`.
- `Local`: `os/exec` for commands, `os` for files.
- `Remote`: `golang.org/x/crypto/ssh` for commands, `github.com/pkg/sftp` for files. Pure Go, so builds stay `CGO_ENABLED=0`.
- Later: a `VMProvider` interface (`List`, `Start`, `Stop`, `Suspend`, `Snapshot`) with `VmrestProvider` and `VmrunSSHProvider`. A VM with an IP can then be reached through `Remote`.

Planned (not yet done):
1. Config section for environments (encrypted secrets), web routes under `/api/environments`.
2. `VmrestProvider` and compose `extra_hosts`.
3. `VmrunSSHProvider` for snapshots and guest commands.
4. UI page.
5. Pipelines using an environment as an execution target (see `SCOPE.md`, decision 1).
