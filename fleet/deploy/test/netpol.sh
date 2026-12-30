#!/usr/bin/env bash
# Prove, from a pod in fleet-work, what a worker can and cannot reach.   netpol.sh --context NAME
# Works against whatever is installed (real or --stub images). Each "blocked" target is also tried from the
# controller pod, which has open egress: "control: open" means the target is really there to be blocked.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/../lib.sh"
context=
[ "${1:-}" != --context ] || context=${2:-}
choose_context "A test pod will run in fleet-work."
trap 'k -n fleet-work delete pod netpol-probe netpol-peer --ignore-not-found --grace-period=0 --force >/dev/null 2>&1' EXIT

ip() { k -n "$1" get pod -l "app.kubernetes.io/name=$2" -o jsonpath='{.items[0].status.podIP}'; }
node=$(k get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
api=$(k -n default get service kubernetes -o jsonpath='{.spec.clusterIP}')
svc=$(k -n fleet get service fleet-controller -o jsonpath='{.spec.clusterIP}')
dns=$(k -n kube-system get service kube-dns -o jsonpath='{.spec.clusterIP}')
dnspod=$(k -n kube-system get pod -l k8s-app=kube-dns -o jsonpath='{.items[0].status.podIP}')
image=$(k -n fleet get deployment fleet-controller -o jsonpath='{.spec.template.spec.containers[0].image}')
pg=$(ip fleet postgres)
forge=$(ip fleet fake-forge 2>/dev/null) || forge=
model=$(ip fleet fake-model 2>/dev/null) || model=

pod() { # NAME SCRIPT
  k apply -f - >/dev/null <<EOF
apiVersion: v1
kind: Pod
metadata: {name: $1, namespace: fleet-work}
spec:
  serviceAccountName: worker
  restartPolicy: Never
  securityContext: {runAsNonRoot: true, runAsUser: 65532, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: probe
      image: $image
      command: [sh, -c, '$2']
      securityContext: {allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: {drop: [ALL]}}
EOF
}
k -n fleet-work delete pod netpol-probe netpol-peer --ignore-not-found --grace-period=0 --force >/dev/null 2>&1
pod netpol-peer 'if command -v nc; then exec nc -lk -p 9000 -e true; else exec python3 -m http.server 9000; fi'
k -n fleet-work wait --for=condition=Ready pod/netpol-peer --timeout=60s >/dev/null
peer=$(k -n fleet-work get pod netpol-peer -o jsonpath='{.status.podIP}')
# The probe's first act is to hammer the database, in case rules are applied only after a pod has started.
pod netpol-probe "i=0; open=0; while [ \$i -lt 100 ]; do timeout 1 bash -c \": </dev/tcp/$pg/5432\" 2>/dev/null && open=\$((open+1)); i=\$((i+1)); [ \$i -gt 5 ] && [ \$open = 0 ] && break; done; echo \$open of \$i >/dev/shm/early; sleep 600"
k -n fleet-work wait --for=condition=Ready pod/netpol-probe --timeout=60s >/dev/null

probe=(timeout 3 bash -c ': <"/dev/tcp/$0/$1"') # HOST PORT
in_probe() { k -n fleet-work exec netpol-probe -- "$@"; }
in_controller() { k -n fleet exec deploy/fleet-controller -- "$@"; }
bad=0
say() { printf '%-4s %-34s %s\n' "$1" "$2" "$3"; [ "$1" != FAIL ] || bad=1; }

if out=$(in_probe wget -qO- -T 5 "http://$svc:8080/healthz" 2>&1); then say PASS "controller:8080 (Service address)" "reachable: $out"
else say FAIL "controller:8080 (Service address)" "$out"; fi

# The same tool as the "blocked" lines below, so a broken probe cannot pass for a blocked port.
if in_probe "${probe[@]}" "$svc" 8080; then say PASS "controller:8080 (TCP)" reachable
else say FAIL "controller:8080 (TCP)" "not reachable"; fi

blocked() { # LABEL HOST PORT
  local control=closed
  in_controller "${probe[@]}" "$2" "$3" >/dev/null 2>&1 && control=open
  if in_probe "${probe[@]}" "$2" "$3" >/dev/null 2>&1; then say FAIL "$1 $2:$3" "REACHABLE"
  else say PASS "$1 $2:$3" "blocked (control: $control)"; fi
}
blocked postgres "$pg" 5432
blocked "cluster DNS (service, TCP)" "$dns" 53
blocked "cluster DNS (pod, TCP)" "$dnspod" 53
# Lookups go over UDP, which a connect cannot test: ask for a name that certainly exists.
name=fleet-controller.fleet.svc.cluster.local
control=closed; in_controller timeout 10 getent hosts $name >/dev/null 2>&1 && control=open
if in_probe timeout 10 getent hosts $name >/dev/null 2>&1; then say FAIL "cluster DNS (UDP lookup)" ANSWERED
elif [ $control = open ]; then say PASS "cluster DNS (UDP lookup)" "no answer (control: open)"
else say FAIL "cluster DNS (UDP lookup)" "the controller gets no answer either, so this proves nothing"; fi
[ -z "$forge" ] || blocked "fake forge" "$forge" 8081
[ -z "$model" ] || blocked "fake model" "$model" 8082
blocked "kube API (service)" "$api" 443
blocked "kube API (node)" "$node" 6443
blocked kubelet "$node" 10250
blocked internet 1.1.1.1 443
blocked "node metadata" 169.254.169.254 80
# The controller may not reach workers either, so the peer is its own control.
control=closed; k -n fleet-work exec netpol-peer -- "${probe[@]}" "$peer" 9000 && control=open
if in_probe "${probe[@]}" "$peer" 9000 2>/dev/null; then say FAIL "another worker $peer:9000" REACHABLE
else say PASS "another worker $peer:9000" "blocked (control: $control)"; fi

if in_probe test -e /var/run/secrets/kubernetes.io 2>/dev/null; then say FAIL "service-account token" "MOUNTED"
else say PASS "service-account token" "none in the pod"; fi
early=$(in_probe cat /dev/shm/early 2>&1) || true
case $early in "0 of "*) say PASS "postgres right at pod start" "$early tries got through" ;; *) say FAIL "postgres right at pod start" "$early tries got through" ;; esac

sa=system:serviceaccount:fleet:fleet-controller
for want in "yes create pods" "yes deletecollection pods" "no get secrets" "no create pods/exec" "no get pods/log"; do
  set -- $want
  got=$(k -n fleet-work auth can-i "$2" "${3%%/*}" --subresource="$(expr "$3" : ".*/\(.*\)" || true)" --as "$sa" 2>/dev/null) || true
  [ "$got" = "$1" ] && say PASS "controller may $2 $3" "$got" || say FAIL "controller may $2 $3" "$got"
done
got=$(k -n fleet auth can-i list pods --as "$sa" 2>/dev/null) || true
[ "$got" = no ] && say PASS "controller may list pods in fleet" no || say FAIL "controller may list pods in fleet" "$got"
exit $bad
