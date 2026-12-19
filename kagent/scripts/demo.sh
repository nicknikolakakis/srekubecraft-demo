#!/usr/bin/env bash
# usage: demo.sh <pods|egress|approve|subagent|revoke>
set -euo pipefail
CTX=kind-kagent
GW=http://127.0.0.1:8083
HITL=https://kagent.dev/extensions/hitl/v1
KAGENT="${KAGENT:-kagent}"
CALL="wget -q -T 10 -O - --header 'Authorization: Bearer kagent-credential-injected' http://ticket-api.tickets.svc.cluster.local:8080/headers; echo \"exit=\$?\""
kc() { kubectl --context "$CTX" "$@"; }
session() { "$KAGENT" agent session create --agent "$1" -o json | jq -r .session.id; }
redact() { sed -E 's/demo-[0-9a-f]{24}/demo-<REDACTED>/g'; }

# send <agent> <session> <text> [taskId] [hitl metadata json]
send() {
  jq -n --arg s "$2" --arg t "$3" --arg task "${4:-}" --argjson meta "${5:-null}" --arg m "$(uuidgen)" --arg x "$HITL" \
    '{jsonrpc:"2.0",id:"1",method:"SendMessage",params:{message:({messageId:$m,contextId:$s,role:"ROLE_USER",extensions:[$x],parts:[{text:$t}]}
      + (if $task != "" then {taskId:$task} else {} end)
      + (if $meta then {metadata:{($x):$meta}} else {} end))}}' |
    curl -sf -m 280 -X POST "$GW/agents/kagent/$1" -H 'Content-Type: application/json' \
      -H 'X-User-Id: admin@kagent.dev' -H 'A2A-Version: 1.0' -H "A2A-Extensions: $HITL" -d @-
}
tool_results() { jq -r '.result.task.artifacts[]?.parts[]? | .data.response.result // empty'; }
run_call() { send "$1" "$2" "Run exactly this with the bash tool and return only the raw output: $CALL" | tool_results | redact; }

case "${1:-}" in
  pods)
    for a in triage triage-tickets; do send "$a" "$(session "$a")" "Reply with the word ok." >/dev/null; done
    "$KAGENT" agent session list
    kc -n kagent get pods
    kc -n ate-system logs ds/atelet --since=2m | jq -rR 'fromjson? | select(.method) | "\(.time) \(.method) \(.req.actor_name)"' | tail -6
    ;;
  egress)
    for a in triage triage-tickets; do echo "== $a =="; run_call "$a" "$(session "$a")"; done
    ;;
  approve)
    s=$(session triage)
    r=$(send triage "$s" "Scale the deployment ticket-api in namespace tickets to 2 replicas.")
    jq '{state:.result.task.status.state, request:.result.task.status.message.metadata[$x]}' --arg x "$HITL" <<< "$r"
    echo "replicas before approval: $(kc -n tickets get deploy ticket-api -o jsonpath='{.spec.replicas}')"
    id=$(jq -r --arg x "$HITL" '.result.task.status.message.metadata[$x].tools[0].id' <<< "$r")
    send triage "$s" approved "$(jq -r .result.task.id <<< "$r")" \
      "{\"type\":\"tool_approval_response\",\"approvals\":[{\"id\":\"$id\",\"approved\":true}]}" |
      jq '{state:.result.task.status.state, task:.result.task.id}'
    echo "replicas after approval: $(kc -n tickets get deploy ticket-api -o jsonpath='{.spec.replicas}')"
    ;;
  subagent)
    send triage-tickets "$(session triage-tickets)" "Hand over to the scribe now. Scribe: with your bash tool run exactly: $CALL" |
      jq -r '.result.task.artifacts[]?.parts[]? | .data | select(.args.agent_name or .response.result) | (.args.agent_name // .response.result)' | redact
    ;;
  revoke)
    s=$(session triage-tickets)
    echo "== with the policy =="; run_call triage-tickets "$s"
    kc -n kagent patch agent triage-tickets --type=json -p '[{"op":"remove","path":"/spec/egressPolicyRefs"}]'
    echo "== same session, reference removed =="; run_call triage-tickets "$s"
    # Flux puts the reference back from Git
    flux --context "$CTX" reconcile kustomization kagent-agents 2>/dev/null || kc apply -k kubernetes/agents
    ;;
  *) echo "usage: $0 <pods|egress|approve|subagent|revoke>"; exit 1 ;;
esac
