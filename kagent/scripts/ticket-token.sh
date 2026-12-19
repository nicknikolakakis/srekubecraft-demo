#!/usr/bin/env bash
set -euo pipefail
CTX="${1:-kind-kagent}"
# demo-only token, read from stdin so it never sits in argv
printf 'demo-%s' "$(openssl rand -hex 12)" |
  kubectl --context "$CTX" -n kagent create secret generic ticket-auth \
    --from-file=token=/dev/stdin --dry-run=client -o yaml |
  kubectl --context "$CTX" apply -f -
