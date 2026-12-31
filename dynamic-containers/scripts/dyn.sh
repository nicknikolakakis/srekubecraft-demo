#!/usr/bin/env bash
set -euo pipefail
# usage: dyn.sh add <pod> <tool> [kubectl flags] | dyn.sh rm <pod> <container>
kc() { kubectl --context "${CTX:?}" -n agents "$@"; }
cmd="$1" pod="$2" name="$3"
shift 3
case "$cmd" in
  add)
    # a name cannot be reused while its old status is still in the Pod
    new="$name-$(date +%s)"
    kc patch pod "$pod" --subresource=dynamic --type=strategic "$@" \
      -p "$(sed "s/name: $name\$/name: $new/" "kubernetes/patches/$name.yaml")" >&2
    echo "$new"
    ;;
  rm)
    kc patch pod "$pod" --subresource=dynamic --type=strategic "$@" \
      -p "{\"spec\":{\"containers\":[{\"name\":\"$name\",\"\$patch\":\"delete\"}]}}" >&2
    ;;
  *) echo "unknown command: $cmd" >&2; exit 2 ;;
esac
