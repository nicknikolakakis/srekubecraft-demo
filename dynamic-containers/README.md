# Dynamic Containers for AI Agents

Kubernetes v1.38 can add containers to a running Pod through `pods/dynamic` ([KEP-5972](https://github.com/kubernetes/enhancements/tree/master/keps/sig-node/5972-dynamic-containers), alpha). This demo treats each agent tool call as one of those containers, times it against a new Pod, and checks what the tool shares with the agent.

No LLM and no API key. The "agent" is a shell loop, so every result comes from Kubernetes.

## Prerequisites

`kind` v0.33.0, `docker`, `kubectl` v1.38, `task`, `jq`, Go 1.27. There is no official v1.38 Kind node image yet, so `task up` builds one from the v1.38.0 release.

## Run it

```bash
task up
task hello
task shared
task secret
task podsecurity
task bypass
task audit
task restart
task pids
task full
task qos
task bench
task down
```

| Task | Shows |
| --- | --- |
| `hello` | A container added and removed, the Pod NotReady in between, logs gone after removal |
| `shared` | The tool reads the agent's localhost and gets its service account token mount |
| `secret` | An identity that cannot get Secrets reads one through `pods/dynamic` |
| `podsecurity` | Pod Security `restricted` rejects a root container |
| `bypass` | A policy on `pods` misses `pods/dynamic` until the rule lists it |
| `audit` | Policies and webhooks that miss an `UPDATE` on `pods/dynamic` |
| `restart` | Finished tools restart under `restartPolicy: Always` |
| `pids` | One tool uses the Pod's PID budget and the agent dies. Run once per cluster |
| `full` | On a full node the tool stays `Unallocated`, then starts by itself when room appears |
| `qos` | `Guaranteed` and `BestEffort` Pods reject a tool that would change their class |
| `bench` | 20 tool calls per mode, about a minute |

`bypass` leaves the corrected policy in place. Set `CLUSTER=<name>` on any task to use another cluster name.
