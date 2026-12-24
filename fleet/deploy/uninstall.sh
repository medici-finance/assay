#!/usr/bin/env bash
# Remove the fleet.   uninstall.sh [--context NAME] [--delete-data]
# Keeps the database volume and its secret unless --delete-data is given, so install.sh picks up where it was.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/lib.sh"
context= data=
while [ $# -gt 0 ]; do
  case $1 in
    --context) [ $# -ge 2 ] || die "--context needs a name"; context=$2; shift ;;
    --delete-data) data=1 ;;
    *) sed -n '2,3s/^# \{0,1\}//p' "$0"; exit 2 ;;
  esac
  shift
done
if [ -n "$data" ]; then choose_context "The fleet AND ITS DATABASE will be deleted there."
else choose_context "The fleet will be removed there; its database is kept."; fi

fleet= work=
! ours fleet || fleet=1
! ours fleet-work || work=1
# Controller first, so it cannot start more workers.
[ -z "$fleet" ] || k -n fleet delete deployment fleet-controller --ignore-not-found
[ -z "$work" ] || k delete namespace fleet-work
[ -n "$fleet" ] || { echo "nothing left to remove"; exit 0; }
if [ -n "$data" ]; then
  k delete namespace fleet
else
  k -n fleet delete deployment,statefulset,service,configmap,networkpolicy,serviceaccount -l app.kubernetes.io/part-of=assay-fleet
  echo "kept in namespace fleet:"
  k -n fleet get pvc,secret -o name
fi
