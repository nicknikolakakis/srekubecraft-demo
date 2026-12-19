# kagent v1: agents without a Pod per agent

Two kagent Agents on Kind, built from one `AgentTemplate`, managed by Flux. The demo shows what
kagent v1.1.0 on Agent Substrate does with Sessions, egress, credentials and approvals.

Versions used: kagent v1.1.0 (`api.kagent.dev/v1alpha3`), Flux v2.10.2, Kind node v1.37.0, model `claude-haiku-4-5`.

## What runs

```mermaid
flowchart LR
  subgraph git[Git, applied by Flux]
    T[AgentTemplate oncall] --> S[AgentTemplate scribe]
    A1[Agent triage] --> T
    A2[Agent triage-tickets] --> T
    A2 --> E[EgressPolicy ticket-api]
  end
  subgraph cluster[Kind cluster]
    W[one worker Pod kagent-default]
    G[egress gateway]
    X[ticket-api echo service]
    K[Secret ticket-auth]
  end
  A1 -. Sessions .-> W
  A2 -. Sessions .-> W
  W --> G
  E --> G
  K --> G
  G -->|Authorization replaced| X
```

| Resource | Purpose |
|---|---|
| `AgentTemplate/oncall` | Read-only `k8s_*` tools, a second binding with `k8s_scale` and `k8s_rollout` under `requireApproval`, and the `scribe` subagent |
| `AgentTemplate/scribe` | Subagent with no MCP tools |
| `Agent/triage` | `oncall` with no egress policy |
| `Agent/triage-tickets` | `oncall` with `egressPolicyRefs: [ticket-api]` |
| `EgressPolicy/ticket-api` | Allows one in-cluster origin and injects `Authorization: Bearer` from a Secret |
| `Deployment/ticket-api` | go-httpbin, echoes the headers it received |

## What is imperative and what is Git

`kagent install` stays imperative. Besides six Helm releases, the CLI creates PostgreSQL, the SQL
setup and the CA Secrets outside Helm, so its `--dry-run` export is not a GitOps recipe. The two
Secrets (model key, ticket token) are also created by scripts. Everything under
`kubernetes/agents/` is applied by a Flux `Kustomization`.

## Run it

Needs `kind`, `kubectl`, `flux`, `jq`, `task` and the `kagent` v1.1.0 CLI on the `PATH`
(or set `KAGENT` to the binary). The model key comes from `ANTHROPIC_API_KEY`, or from a gopass
entry named in `GOPASS_PATH`. Host port 8083 must be free.

```bash
task up        # cluster, kagent, Flux, agents
task pods      # many Sessions, one worker Pod, Restore and Checkpoint per turn
task egress    # triage gets a DNS failure, triage-tickets gets the injected token
task approve   # k8s_scale pauses, an approval resumes the same task
task subagent  # scribe reaches the ticket API with the grant of its parent
task revoke    # the same Session loses access once the reference is gone
task down
```

## What to look for

- `task egress`: the sandbox sends `Bearer kagent-credential-injected`. The echo shows the real
  token, so the gateway replaced it. It also shows that an allowed destination can hand the
  credential back to the agent.
- `task approve`: replicas stay at 1 while the task is `TASK_STATE_INPUT_REQUIRED`, and the same
  task id completes after the approval. `requireApproval` covers the whole binding, not one tool.
- `task subagent`: nobody granted `scribe` anything. It runs in the Actor of its parent and
  shares the whole grant.
- `task revoke`: the reference is removed with `kubectl patch`, the next call from the same
  Session fails, then Flux restores the reference from Git.
- The `kagent` CLI cannot answer a paused task, so `scripts/demo.sh` talks A2A JSON-RPC directly.
