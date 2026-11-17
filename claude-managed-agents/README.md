# Self-hosted Claude Managed Agents on Kind

Work in progress. The goal is to run [self-hosted Claude Managed Agents](https://platform.claude.com/docs/en/managed-agents/self-hosted) (private beta) on a local Kind cluster using the `generic` platform of the `cma-sandboxes` chart.

| Step | What | Status |
| --- | --- | --- |
| 1 | Cluster prerequisites the charts need: Kubernetes 1.30+, upstream agent-sandbox controller with extensions, a sandboxed `RuntimeClass` (gVisor), a CNI that enforces NetworkPolicy (Cilium) | Done |
| 2 | Self-hosted sandboxes: Anthropic runs the agent loop, tool calls run in sandbox pods here | TODO |
| 3 | Full self-hosted: `cma-server` + `cma-sandboxes` charts from the release archive | TODO, needs beta access |

| Component | Version |
| --- | --- |
| Kubernetes (Kind node) | `v1.37.0` |
| Cilium | `1.20.1` |
| Flux | `v2.10.0` |
| agent-sandbox controller + extensions | `v0.5.6` (Flux manifest reused from `../agent-sandbox`) |
| gVisor | `release-20261102.0`, sha512-pinned tarball |

## Prerequisites

- Docker, `kind`, `kubectl`, `helm`, `cilium` CLI, `flux` CLI, `task`, `jq`, `zstd`

## Quickstart

```bash
task up       # cluster, Cilium, Flux, gVisor, agent-sandbox controller, verify
task verify   # rerun the probe on its own
task down     # delete the cluster
```

`task verify` runs one pod under `runtimeClassName: gvisor` in a restricted namespace whose NetworkPolicy allows DNS only:

```
PASS gvisor: guest kernel is gVisor
PASS dns: allowed by policy
PASS egress: blocked by NetworkPolicy
```

## Gotchas found while building this

1. **gVisor pods cannot reach ClusterIP services under Cilium kube-proxy replacement.** Socket-LB rewrites the ClusterIP in the host kernel's `connect()` hook, and gVisor's own netstack never calls it, so DNS to `10.96.0.10` times out. The [Cilium docs](https://docs.cilium.io/en/stable/network/kubernetes/kubeproxy-free/) name gVisor and give the fix: `socketLB.hostNamespaceOnly=true` (task `cilium:gvisor`).
2. **Kind's node image still uses the containerd v2 config format**, even with containerd 2.3.4, so the `runsc` handler goes under `plugins."io.containerd.grpc.v1.cri"` and not the v3 path.
3. **gVisor releases since 2026-07 ship as a `gvisor.tar.zstd` tarball** (`runsc`, the shim and a `gvisor-bin/` directory that must stay next to `runsc`). Kind nodes have no `zstd`, so it is unpacked on the host and copied in with `docker cp`.
4. **An egress check that trusts `wget`'s exit code lies.** A 404 from the target also exits 1, so the probe looks for any HTTP response instead.
