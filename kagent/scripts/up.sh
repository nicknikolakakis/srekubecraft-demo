#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
CTX=kind-kagent

grep -qx kagent <<< "$(kind get clusters 2>/dev/null)" ||
  kind create cluster --config kubernetes/cluster/kind-config.yaml --wait 120s
# imperative: the CLI also creates PostgreSQL, SQL setup and CA Secrets outside Helm
python3 scripts/install.py
kubectl --context "$CTX" apply -f kubernetes/cluster/controller-nodeport.yaml
scripts/ticket-token.sh "$CTX"
flux --context "$CTX" install --components=source-controller,kustomize-controller
kubectl --context "$CTX" apply -f kubernetes/flux/sync.yaml
kubectl --context "$CTX" -n flux-system wait kustomization/kagent-agents --for=condition=Ready --timeout=300s
kubectl --context "$CTX" -n kagent wait agent/triage agent/triage-tickets --for=condition=Ready --timeout=180s
