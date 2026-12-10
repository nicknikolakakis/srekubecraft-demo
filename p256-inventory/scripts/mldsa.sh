#!/usr/bin/env bash
# usage: mldsa.sh <baseline|hardened>, the failures are the result
set -euo pipefail
cd "$(dirname "$0")/.."
profile="$1"
kc() { kubectl --context "kind-p256-$profile" "$@"; }
mkdir -p .work
openssl req -x509 -newkey ML-DSA-65 -nodes -days 30 -subj "/CN=mldsa-test-ca" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -keyout .work/mldsa.key -out .work/mldsa.crt 2>/dev/null
kc -n cert-manager create secret tls mldsa-ca --cert=.work/mldsa.crt --key=.work/mldsa.key ||
  kc -n cert-manager create secret generic mldsa-ca --type=kubernetes.io/tls \
    --from-file=tls.crt=.work/mldsa.crt --from-file=tls.key=.work/mldsa.key
kc apply -f kubernetes/workloads/mldsa-issuer.yaml
kc wait clusterissuer/mldsa --for=condition=Ready --timeout=20s || true
kc get clusterissuer mldsa -o jsonpath='{.status.conditions[0].message}{"\n"}'
