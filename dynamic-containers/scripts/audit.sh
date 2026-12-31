#!/usr/bin/env bash
set -euo pipefail
# lists admission policies and webhooks that see pods but not updates to pods/dynamic
kubectl --context "${CTX:?}" get validatingadmissionpolicies,mutatingadmissionpolicies,validatingwebhookconfigurations,mutatingwebhookconfigurations -o json |
  jq -r 'def hits($res; $ops): any(.rules[]?;
      any(.apiGroups[]; IN("", "*")) and any(.resources[]; IN($res[])) and any(.operations[]; IN($ops[])));
    .items[] | "\(.kind)/\(.metadata.name)" as $id
    | (.spec.matchConstraints | select(.) | {id: $id, rules: .resourceRules}),
      (.webhooks[]? | {id: "\($id)/\(.name)", rules})
    | select(hits(["pods", "*", "*/*"]; ["CREATE", "UPDATE", "*"]))
    | select(hits(["pods/dynamic", "pods/*", "*/dynamic", "*/*"]; ["UPDATE", "*"]) | not)
    | .id'
