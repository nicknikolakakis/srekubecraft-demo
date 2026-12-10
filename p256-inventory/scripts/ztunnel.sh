#!/usr/bin/env bash
# usage: ztunnel.sh <baseline|hardened>, reads workload certs from ztunnel memory
set -euo pipefail
cd "$(dirname "$0")/.."
profile="$1"
kc=(kubectl --context "kind-p256-$profile" -n istio-system)
node="p256-$profile-worker"
pod=$("${kc[@]}" get pods -l app=ztunnel --field-selector "spec.nodeName=$node" -o name)
# a stale forward would answer for the wrong cluster
if lsof -nP -iTCP:15100 -sTCP:LISTEN >/dev/null; then
  echo "port 15100 is in use, stop that process first" >&2
  exit 1
fi
# no function here, so $! is kubectl itself and the trap really stops it
"${kc[@]}" port-forward "$pod" 15100:15000 >/dev/null &
pid=$!
trap 'kill "$pid"' EXIT
curl -fsS --retry 10 --retry-connrefused --retry-delay 1 http://127.0.0.1:15100/config_dump |
  bin/scanner -source ztunnel-memory | tee "results/$profile-ztunnel.tsv" | column -t -s $'\t'
