#!/usr/bin/env bash
# Time N trivial worker-shaped pods from create to all running, then delete with no grace.
#   scale.sh --context NAME [N]     default 60
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/../lib.sh"
context=
[ "${1:-}" != --context ] || { context=${2:-}; shift 2; }
n=${1:-60}
choose_context "$n test pods will run in fleet-work."
image=$(k -n fleet get deployment fleet-controller -o jsonpath='{.spec.template.spec.containers[0].image}')
clean() { k -n fleet-work delete pod -l scale-test=1 --grace-period=0 --force >/dev/null 2>&1; }
trap clean EXIT
now() { date +%s%N; }
since() { awk -v a="$1" -v b="$(now)" 'BEGIN {printf "%.1f s", (b-a)/1e9}'; }
list=$(for i in $(seq "$n"); do cat <<EOF
---
apiVersion: v1
kind: Pod
metadata: {name: scale-$i, namespace: fleet-work, labels: {scale-test: "1"}}
spec:
  serviceAccountName: worker
  restartPolicy: Never
  enableServiceLinks: false
  securityContext: {runAsNonRoot: true, runAsUser: 65532, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: c
      image: $image
      command: [tini, --, sleep, "3600"]
      resources: {requests: {cpu: 20m, memory: 32Mi}, limits: {memory: 256Mi}}
      securityContext: {allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: {drop: [ALL]}}
EOF
done)
t=$(now)
echo "$list" | k create -f - >/dev/null
echo "created:      $(since "$t")"
count() { k -n fleet-work get pod -l scale-test=1 --field-selector "status.phase=$1" -o name | wc -l; }
half=
while r=$(count Running); [ "$r" -lt "$n" ]; do
  [ -n "$half" ] || [ "$r" -lt $((n / 2)) ] || { half=1; echo "half running: $(since "$t")"; }
  sleep 0.3
done
echo "all running:  $(since "$t")"
t=$(now)
k -n fleet-work delete pod -l scale-test=1 --grace-period=0 --force --wait=false >/dev/null 2>&1
while [ -n "$(k -n fleet-work get pod -l scale-test=1 -o name)" ]; do sleep 0.2; done
echo "API objects gone: $(since "$t")"
# With grace 0 the API forgets a pod before its processes are gone. On a local k3s, time those too.
if command -v k3s >/dev/null && k3s crictl ps >/dev/null 2>&1; then
  while [ -n "$(k3s crictl ps -q --label io.kubernetes.pod.namespace=fleet-work 2>/dev/null)" ]; do sleep 0.2; done
  echo "containers gone:  $(since "$t")"
fi
