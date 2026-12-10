#!/usr/bin/env bash
# usage: up.sh <baseline|hardened>
set -euo pipefail
cd "$(dirname "$0")/.."
profile="$1"
kc() { kubectl --context "kind-p256-$profile" "$@"; }
ready() { for h in "$@"; do kc -n flux-system wait "hr/$h" --for=condition=Ready --timeout=300s; done; }

grep -qx "p256-$profile" <<< "$(kind get clusters 2>/dev/null)" ||
  kind create cluster --config "kubernetes/cluster/$profile.yaml" --wait 120s
flux --context "kind-p256-$profile" install --components=source-controller,helm-controller
kc apply -f kubernetes/flux/cert-manager.yaml
ready cert-manager
kc apply -f kubernetes/workloads/shop.yaml -f "kubernetes/workloads/certs-$profile.yaml"
if [ "$profile" = hardened ]; then
  kc apply -f kubernetes/workloads/istio-ca-hardened.yaml
  kc -n istio-system wait certificate/istio-ca --for=condition=Ready --timeout=120s
fi
kc apply -f kubernetes/flux/istio.yaml
ready istio-base istio-istiod istio-cni istio-ztunnel
kc -n shop wait certificate/web --for=condition=Ready --timeout=120s
kc -n shop rollout status deploy/web --timeout=180s
kc -n shop rollout status deploy/client --timeout=180s
