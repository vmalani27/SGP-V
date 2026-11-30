# Chapter 12: IPs, Ports, Sockets, and DNS Diagnostics

## The Situation

You start a web service on port `8080`. On the server itself, `curl http://localhost:8080` returns `200 OK`. Yet when a teammate—or a load balancer health check—hits the server's real IP address, the connection is refused. Meanwhile, the app fails to reach `metrics.internal` because DNS cannot resolve the internal hostname.

Almost every "the app is running but nobody can connect" incident comes down to **bind address (`127.0.0.1` vs `0.0.0.0`)**, **port/socket state**, **DNS resolution**, or **host firewall rules**.

## IP Addresses: `127.0.0.1` vs. `0.0.0.0` vs. Interface IPs

Inspect the network interfaces and IP addresses on your CentOS host:

```bash
ip addr show
```

Every Linux host has at least two very different addresses you will see when configuring servers:
- **`127.0.0.1` (loopback / `lo`)**: Traffic never leaves the host. A process bound strictly to `127.0.0.1:8080` accepts local `curl localhost:8080` calls and **refuses** connections arriving on `eth0` or across a container network.
- **`0.0.0.0` (wildcard / all interfaces)**: Tells the kernel to accept connections on *every* IPv4 interface on the machine (both `127.0.0.1` and `eth0`).

## Ports and Listening Sockets (`ss -tlnp`)

A **socket** is an `IP:PORT` endpoint. Ports `0`–`1023` are **privileged ports** (`80` HTTP, `443` HTTPS, `22` SSH) and require `root` (or `CAP_NET_BIND_SERVICE`) to bind; ports `1024`–`65535` are available to regular non-root users.

Check which processes are actively listening for TCP connections:

```bash
sudo ss -tlnp
```

Flag breakdown:
- `-t`: TCP sockets
- `-l`: Listening sockets only
- `-n`: Numeric ports/IPs (skip slow reverse DNS lookups)
- `-p`: Show the owning process name and `PID`

Look closely at the `Local Address:Port` column:
- `127.0.0.1:8080`: Loopback only—external hosts and Docker port forwarding (`-p`) cannot reach it.
- `0.0.0.0:8080` or `*:8080`: Listening on all interfaces—reachable over the network.

## DNS Resolution and `/etc/hosts`

When you request `http://metrics.internal:8080`, Linux resolves the hostname to an IP address before opening a TCP socket:

1. **`/etc/hosts`** is checked first (local static hostname-to-IP overrides, e.g., `127.0.0.1 metrics.internal`).
2. **`/etc/resolv.conf`** supplies upstream DNS server IPs if the name is not in `/etc/hosts`.

Test hostname resolution using the OS resolver stack (which honors both `/etc/hosts` and DNS):

```bash
getent hosts localhost
```

And use `dig` (DNS lookup only, bypassing `/etc/hosts`) when checking upstream DNS servers.

## Testing Connectivity (`curl` and `nc`)

Use two layers of checks to isolate HTTP bugs from TCP/network blocks:

```bash
# Layer 4 (TCP handshake only — ignores HTTP paths/headers)
nc -zv 127.0.0.1 80

# Layer 7 (Full HTTP request + response headers)
curl -i http://127.0.0.1:80
```

If `nc -zv` hangs or prints `Connection refused`, the problem is the socket binding, crashed process, or firewall—never the HTTP route.

## Why This Matters in DevOps

**Docker port mapping (`-p 8080:80`).** If an app inside a container binds to `127.0.0.1:80`, Docker's `iptables` DNAT forwards traffic to the container's `eth0` interface and gets `Connection refused`. Containers must bind `0.0.0.0` to accept published port traffic.

**Kubernetes Services & Ingress.** Pod readiness probes and Service endpoints rely on the exact same `0.0.0.0:PORT` socket and DNS mechanics (`CoreDNS` + `/etc/hosts`).

## Key Takeaways

- Binding `127.0.0.1` restricts a service to loopback only; binding `0.0.0.0` exposes it on all network interfaces.
- Run `sudo ss -tlnp` to inspect listening TCP sockets, bind addresses, ports, and owning PIDs.
- Linux checks `/etc/hosts` before querying DNS servers in `/etc/resolv.conf`; verify resolution with `getent hosts <name>`.
- Separate Layer 4 TCP checks (`nc -zv`) from Layer 7 HTTP checks (`curl -i`) when diagnosing unreachable services.
