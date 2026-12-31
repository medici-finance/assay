#!/usr/bin/env bash
# Prove that of the fleet only the controller reaches OpenBao.   netpol-openbao.sh --context NAME
#
# For an OpenBao that runs in the same cluster. It sends no login and reads nothing from OpenBao: each try only opens a connection.
# It makes four pods and one namespace of its own (fleet-nettest-...) and deletes them at the end:
#   a worker            in fleet-work, like a real one
#   a neighbour         in fleet, without the controller's label. Its own way out is open, so what stops it is the rule at OpenBao
#   a look-alike        in the new namespace, with the controller's label, and next to it one without
# Every "blocked" counts only if the controller got through to the same address before and after, and the pod reached something else.
# Not tested: pods on the host's network, and namespaces that other rules at OpenBao let in.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/../lib.sh"
context=
[ "${1:-}" != --context ] || context=${2:-}
choose_context "Four test pods and a namespace will be made, and deleted at the end."

ours fleet && ours fleet-work || die "the fleet is not installed here"
in_controller() { k -n fleet exec deploy/fleet-controller -c controller -- "$@"; }
url=$(in_controller sh -c 'printf %s "${CODEX_POOL_ADDR:-}"')
[ -n "$url" ] || die "this fleet has no pool in OpenBao (CODEX_POOL_ADDR is empty)"
hostport=${url#*://}; hostport=${hostport%%/*}; host=${hostport%%:*}; port=${hostport##*:}
[ "$port" != "$hostport" ] || port=443
case $host in *.*.svc|*.*.svc.*) ;; *) die "$host is not a service of this cluster; its own firewall decides who reaches it" ;; esac
service=${host%%.*}; ns=${host#*.}; ns=${ns%%.*}

run=fleet-nettest-$(od -An -N3 -tx1 /dev/urandom | tr -d ' \n')
clean() {
  k -n fleet-work delete pod "$run" --ignore-not-found --grace-period=0 --force >/dev/null 2>&1 || true
  k -n fleet delete pod "$run" --ignore-not-found --grace-period=0 --force >/dev/null 2>&1 || true
  k delete namespace "$run" --ignore-not-found --wait=false >/dev/null 2>&1 || true
}
trap clean EXIT
trap 'exit 130' HUP INT TERM

image=$(k -n fleet get deployment fleet-controller -o jsonpath='{.spec.template.spec.containers[?(@.name=="controller")].image}')
dns=$(k -n kube-system get service kube-dns -o jsonpath='{.spec.clusterIP}')
fleet=$(k -n fleet get service fleet-controller -o jsonpath='{.spec.clusterIP}')
# The service's address, and each server behind it: a rule can hold for one and not for the other. Those that are not ready count too.
targets=$(k -n "$ns" get service "$service" -o jsonpath='{.spec.clusterIP}') || die "service $service in $ns cannot be read"
selector=$(k -n "$ns" get service "$service" -o go-template='{{range $k,$v := .spec.selector}}{{$k}}={{$v}},{{end}}'); selector=${selector%,}
[ -n "$selector" ] || die "service $ns/$service selects no pods"
want=$(k -n "$ns" get service "$service" -o jsonpath="{.spec.ports[?(@.port==$port)].targetPort}")
podport=$port; case $want in ''|*[!0-9]*) ;; *) podport=$want ;; esac
servers=$(k -n "$ns" get pod -l "$selector" --field-selector=status.phase=Running -o jsonpath='{range .items[*]}{.status.podIP}{"\n"}{end}')
[ -n "$servers" ] || die "no running pod behind $ns/$service"
[ "$targets" != None ] || targets=
all=$( { [ -z "$targets" ] || echo "$targets $port"; for ip in $servers; do echo "$ip $podport"; done; } )

# At its start each pod tries the service at once and for some seconds, in case rules reach a pod only after it has begun.
first=$(echo "$all" | head -1)
pod() { # NAMESPACE NAME LABELS
  k apply -f - >/dev/null <<EOF
apiVersion: v1
kind: Pod
metadata: {name: $2, namespace: $1, labels: {$3}}
spec:
  automountServiceAccountToken: false
  restartPolicy: Never
  terminationGracePeriodSeconds: 0
  securityContext: {runAsNonRoot: true, runAsUser: 65532, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: probe
      image: $image
      command: [bash, -c, 'n=0; for i in 1 2 3 4 5 6; do timeout 1 bash -c ": </dev/tcp/${first% *}/${first#* }" 2>/dev/null && n=\$((n+1)); done; echo "\$n of 6" >/dev/shm/early; sleep 900']
      resources: {requests: {cpu: 10m, memory: 32Mi}, limits: {memory: 128Mi}}
      securityContext: {allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: {drop: [ALL]}}
EOF
}
echo "OpenBao: $service in $ns, port $port; $(echo "$servers" | wc -l | tr -d ' ') server(s)"
k create -f - >/dev/null <<EOF
apiVersion: v1
kind: Namespace
metadata: {name: $run, labels: {pod-security.kubernetes.io/enforce: restricted}}
EOF
pod fleet-work "$run" ""
pod fleet "$run" ""
pod "$run" labelled "app.kubernetes.io/name: fleet-controller"
pod "$run" plain ""
for p in "fleet-work $run" "fleet $run" "$run labelled" "$run plain"; do
  k -n "${p% *}" wait --for=condition=Ready "pod/${p#* }" --timeout=90s >/dev/null || die "the test pod in ${p% *} did not start, so nothing is proven"
done

bad=0 unsure=0
say() { printf '%-7s %-58s %s\n' "$1" "$2" "$3"; case $1 in FAIL) bad=1 ;; UNKNOWN) unsure=1 ;; esac; }
reach='timeout 4 bash -c ": </dev/tcp/$0/$1" 2>/dev/null && echo open || echo closed'
from() { # NAMESPACE POD HOST PORT: open, closed, or nothing when the pod could not be asked
  k -n "$1" exec "$2" -- bash -c "$reach" "$3" "$4" 2>/dev/null || true
}
controller() { in_controller bash -c "$reach" "$1" "$2" 2>/dev/null || true; }

before=
while read -r ip p; do
  got=$(controller "$ip" "$p"); before="$before$ip=$got "
  if [ "$got" = open ]; then say PASS "controller -> $ip:$p" "reachable, as it must be"
  else say FAIL "controller -> $ip:$p" "NOT reachable"; fi
done <<<"$all"

results=
check() { # LABEL NAMESPACE POD CONTROL-HOST CONTROL-PORT
  local ip p got early
  if [ "$(from "$2" "$3" "$4" "$5")" != open ]; then say UNKNOWN "$1" "it reaches nothing else either, so this proves nothing"; return; fi
  while read -r ip p; do
    got=$(from "$2" "$3" "$ip" "$p")
    results="$results$1|$ip|$p|${got:-none}
"
  done <<<"$all"
  early=
  for _ in 1 2 3 4 5 6 7 8; do early=$(k -n "$2" exec "$3" -- cat /dev/shm/early 2>/dev/null) && break; sleep 1; done
  case $early in "0 of "*) say PASS "$1, right at its start" "$early tries got through" ;; "") say UNKNOWN "$1, right at its start" "no answer" ;;
    *) say FAIL "$1, right at its start" "$early tries got through" ;; esac
}
check "worker" fleet-work "$run" "$fleet" 8080
check "neighbour in fleet" fleet "$run" "$dns" 53
check "controller's label, other namespace" "$run" labelled "$dns" 53
check "no label, other namespace" "$run" plain "$dns" 53

after=
while read -r ip p; do after="$after$ip=$(controller "$ip" "$p") "; done <<<"$all"
while IFS='|' read -r label ip p got; do
  [ -n "$label" ] || continue
  case $got in
    open) say FAIL "$label -> $ip:$p" "REACHABLE" ;;
    closed)
      case " $before" in *" $ip=open "*) case " $after" in *" $ip=open "*) say PASS "$label -> $ip:$p" "blocked"; continue ;; esac ;; esac
      say UNKNOWN "$label -> $ip:$p" "the controller did not get through either, so this proves nothing" ;;
    *) say UNKNOWN "$label -> $ip:$p" "the test pod could not be asked" ;;
  esac
done <<<"$results"

echo
if [ $bad = 1 ]; then echo "RESULT: FAIL. Add no login and no worker."; exit 1; fi
if [ $unsure = 1 ]; then echo "RESULT: NOT PROVEN. Run it again; if it stays so, look at the lines marked UNKNOWN."; exit 2; fi
echo "RESULT: PASS. Of the pods tried, only the controller reaches OpenBao."
