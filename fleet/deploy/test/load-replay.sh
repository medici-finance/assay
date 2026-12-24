#!/usr/bin/env bash
# Load a replay into the fakes of a test install.   load-replay.sh [--context NAME] [--keep-db] DIR
#   DIR/base.git  becomes the only repository of the fake forge, named FLEET_REPO
#   DIR/scripts   becomes the fake model's scripts (optional)
# Starts from nothing: worker pods, the fakes' old contents and, unless --keep-db, all fleet state are deleted.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/../lib.sh"
context= keep= dir=
while [ $# -gt 0 ]; do
  case $1 in
    --context) context=${2:-}; shift ;;
    --keep-db) keep=1 ;;
    *) dir=$1 ;;
  esac
  shift
done
[ -d "$dir/base.git" ] || die "usage: load-replay.sh [--context NAME] [--keep-db] DIR   (DIR/base.git is missing)"
choose_context "The fake forge, fake model and fleet state there will be replaced."
setting() { k -n fleet get configmap fleet-config -o jsonpath="{.data.$1}"; }
case $(setting FORGE_URL) in http://fake-forge.*) ;; *) die "this is not a test install (FORGE_URL is not the fake forge)" ;; esac
repo=$(setting FLEET_REPO)

k -n fleet scale deployment/fleet-controller --replicas=0 >/dev/null
k -n fleet wait --for=delete pod -l app.kubernetes.io/name=fleet-controller --timeout=60s >/dev/null
k -n fleet-work delete pod --all --grace-period=0 --force >/dev/null 2>&1

in_forge() { k -n fleet exec -i deployment/fake-forge -- "$@"; }
in_forge sh -c 'rm -rf /data/* /tmp/base.git'
tar -C "$dir" -cf - base.git | in_forge tar -C /tmp --no-same-owner -xf -
in_forge fleet-fakes seed --dir /data --repo "$repo" --from /tmp/base.git --ref HEAD
in_forge rm -rf /tmp/base.git
if [ -d "$dir/scripts" ]; then
  k -n fleet exec deployment/fake-model -- sh -c 'rm -rf /scripts/*'
  tar -C "$dir" -cf - scripts | k -n fleet exec -i deployment/fake-model -- tar -C /scripts --no-same-owner --strip-components=1 -xf -
fi
if [ -z "$keep" ]; then
  k -n fleet exec postgres-0 -- psql -q -h 127.0.0.1 -U fleet -c 'SET client_min_messages=warning; DROP SCHEMA public CASCADE; CREATE SCHEMA public'
fi

k -n fleet rollout restart deployment/fake-forge deployment/fake-model >/dev/null
k -n fleet scale deployment/fleet-controller --replicas=1 >/dev/null
for d in fake-forge fake-model fleet-controller; do k -n fleet rollout status "deployment/$d" --timeout=300s; done
echo "main of $repo: $(in_forge git -c safe.directory='*' --git-dir "/data/$repo.git" rev-parse main)"
echo "scripts: $(k -n fleet exec deployment/fake-model -- sh -c 'ls /scripts | wc -l')"
