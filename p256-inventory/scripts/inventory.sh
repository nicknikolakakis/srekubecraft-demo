#!/usr/bin/env bash
# usage: inventory.sh <baseline|hardened>
set -euo pipefail
cd "$(dirname "$0")/.."
profile="$1"
ctx="kind-p256-$profile"
scan="bin/scanner"
out="results/$profile.tsv"

# keys are piped straight into the scanner, never written to disk
{
  kubectl --context "$ctx" get secrets,configmaps -A -o json | "$scan" -source api-objects
  kubectl --context "$ctx" get validatingwebhookconfigurations,mutatingwebhookconfigurations,crds,apiservices -o json | "$scan" -source ca-bundles
  for node in $(kind get nodes --name "p256-$profile"); do
    for dir in /etc/kubernetes /var/lib/kubelet/pki; do
      docker cp "$node:$dir" - | "$scan" -source "$node" -format tar
    done
  done
  server=$(kubectl --context "$ctx" config view --minify -o jsonpath='{.clusters[0].cluster.server}')
  "$scan" -source live-handshake -probe "${server#https://}"
} > "$out"
column -t -s $'\t' "$out"
