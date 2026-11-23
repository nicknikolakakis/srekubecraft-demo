# Self-hosted Claude Managed Agents on Kind

Run [Claude Managed Agents self-hosted sandboxes](https://platform.claude.com/docs/en/managed-agents/self-hosted-sandboxes) on a local Kind cluster. Anthropic runs the agent loop; every session's commands run in a gVisor pod here, with egress limited to `api.anthropic.com`. Fully [self-hosted Managed Agents](https://platform.claude.com/docs/en/managed-agents/self-hosted) (private beta) is step 3.

| Step | What | Status |
| --- | --- | --- |
| 1 | Cluster prerequisites the charts need: Kubernetes 1.30+, upstream agent-sandbox controller with extensions, a sandboxed `RuntimeClass` (gVisor), a CNI that enforces NetworkPolicy (Cilium) | Done |
| 2 | Self-hosted sandboxes: Anthropic runs the agent loop, tool calls run in gVisor pods here via the public `cma-sandboxes` chart, egress locked to `api.anthropic.com` | Done |
| 3 | Full self-hosted: the `cma-server` chart from the private-beta release archive, with the step 2 sandboxes pointed at it | TODO, needs beta access |

| Component | Version |
| --- | --- |
| Kubernetes (Kind node) | `v1.37.0` |
| Cilium | `1.20.1` |
| Flux | `v2.10.0` |
| agent-sandbox controller + extensions | `v1.0.1`, the version `cma-sandboxes` 0.1.0 was run on |
| gVisor | `release-20261102.0`, sha512-pinned tarball |
| `cma-sandboxes` chart + images | `0.1.0`, images pinned by digest |
| `ant` CLI | `2.12.1` |

## Prerequisites

- Docker, `kind`, `kubectl`, `helm`, `cilium` CLI, `flux` CLI, `task`, `jq`, `zstd`
- Step 2: `ant` CLI, `gopass`, `openssl`, `uv`, `yq`, and a Claude API key: on the laptop, or in the `cma-client` namespace for `task cma:job`, never in `cma` where the model's commands run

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

## Step 2: self-hosted sandboxes

Anthropic runs the agent loop. The chart's dispatcher polls the environment's queue and hands each session a pre-warmed gVisor pod; only the dispatcher holds the environment key.

```bash
# laptop, Claude API key: creates the self_hosted environment + agent, IDs land in anthropic/claude-lock.json
cd anthropic && ANTHROPIC_API_KEY="$(gopass show -o personal/anthropic/key)" ant apply environment.yaml agent.yaml && cd ..
# Console only: Environments > cma-demo-kind > Generate environment key, store it at personal/anthropic/cma-env-key
task cma:render      # helm template of cma-sandboxes into kubernetes/cma/chart.yaml
task cma:namespace   # restricted PSS namespace
task cma:tls         # dispatcher certificate + CA ConfigMap
task cma:secret      # environment key from gopass via stdin
task cma:apply       # kustomize: chart minus cma-sandbox-internet, plus the api.anthropic.com CNP
```

Then start a session in one of three ways and ask it to run `uname -a; dmesg | head -3; curl -sS -m 5 https://example.com`. Expected: kernel `4.19.0-gvisor`, `Starting gVisor...`, and curl timing out. The dispatcher logs `work item handed out` and a `SandboxClaim` binds a warm pod.

```bash
# 1. Console: Start session on the agent, environment cma-demo-kind
# 2. laptop: API key read from gopass, never leaves the machine
task cma:session PROMPT="..."
# 3. Job in cma-client: its own namespace holds the API key, egress limited to api.anthropic.com
task cma:client:image cma:client:apply
task cma:client:secret   # API key from gopass via stdin
task cma:job PROMPT="..."
```

The API key and the model-authored commands never share a namespace: `cma-client` has the key, `cma` runs the commands and only the dispatcher there holds the environment key.

Removal (no Helm release, so do it in the chart guide's order): `kubectl -n cma scale deploy cma-dispatcher --replicas=0`, delete `sandboxwarmpool cma-sandbox` and all `sandboxclaims`, wait until `kubectl -n cma get sandboxes,pods,pvc` is empty, then `kubectl delete -k kubernetes/cma`. `kubectl delete namespace cma-client` removes the Job and the API key Secret.

## Gotchas found while building this

1. **gVisor pods cannot reach ClusterIP services under Cilium kube-proxy replacement.** Socket-LB rewrites the ClusterIP in the host kernel's `connect()` hook, and gVisor's own netstack never calls it, so DNS to `10.96.0.10` times out. The [Cilium docs](https://docs.cilium.io/en/stable/network/kubernetes/kubeproxy-free/) name gVisor and give the fix: `socketLB.hostNamespaceOnly=true` (task `cilium:gvisor`).
2. **Kind's node image still uses the containerd v2 config format**, even with containerd 2.3.4, so the `runsc` handler goes under `plugins."io.containerd.grpc.v1.cri"` and not the v3 path.
3. **gVisor releases since 2026-07 ship as a `gvisor.tar.zstd` tarball** (`runsc`, the shim and a `gvisor-bin/` directory that must stay next to `runsc`). Kind nodes have no `zstd`, so it is unpacked on the host and copied in with `docker cp`.
4. **An egress check that trusts `wget`'s exit code lies.** A 404 from the target also exits 1, so the probe looks for any HTTP response instead.
5. **The `cma-sandboxes` chart is public**, not part of the private-beta archive: `oci://us-docker.pkg.dev/anthropic-public-registry/sandboxes/charts/cma-sandboxes`. Only full self-hosting (`cma-server`) needs the archive.
6. **Off GKE the chart's only egress mode is `publicInternet`**, and an extra NetworkPolicy cannot narrow it because policies only add allows. The kustomization deletes `cma-sandbox-internet` and adds a `CiliumNetworkPolicy` with `toFQDNs: api.anthropic.com`. It works under gVisor because Cilium's DNS proxy redirect does not depend on the host `connect()` hook, but the DNS rule needs `rules: dns` or `toFQDNs` never learns the IPs.
7. **agent-sandbox v0.5.x to v1.0.x is not an in-place Flux upgrade.** v1.0.0 removed `v1alpha1` and the conversion webhook; server-side apply leaves `webhook.clientConfig` with no `strategy` and the CRD dry-run fails with `spec.conversion.strategy: Required value`. The release notes give a 4-step migration; a fresh `task down && task up` skips it.
8. **Kind needs `egress.clusterIsPrivate: true`.** The API endpoint and nodes sit on the Docker network `172.18.0.0/16`, pods and services in `10/8`, all inside the ranges the chart already blocks.
9. **The environment key exists only in the Console**, even for an environment created with `ant apply`. `task cma:secret` pipes it from gopass into `kubectl` through stdin so it never shows up in argv.
