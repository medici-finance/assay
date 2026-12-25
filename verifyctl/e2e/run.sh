#!/usr/bin/env bash
# End-to-end proof on a throwaway cluster. Never point it at a real one: it applies
# cluster-scoped objects and deletes the controller's Pod repeatedly.
#
# Needs KUBECONFIG (cluster-admin), a cluster that enforces NetworkPolicy and has a
# default StorageClass, and a registry both docker and the cluster can reach:
#   PUSH=localhost:5055/verify  PULL=registry.test/verify  GO_IMAGE=golang:1.27.5-bookworm  e2e/run.sh
set -euo pipefail
: "${KUBECONFIG:?}" "${PUSH:?}" "${PULL:?}" "${GO_IMAGE:?}"
here=$(cd "$(dirname "$0")" && pwd); mod=$(dirname "$here"); repo=$(git -C "$mod" rev-parse --show-toplevel)
tmp=${E2E_TMP:-$(mktemp -d)}; mkdir -p "$tmp"/ctx/repos
main=${E2E_MAIN:-$(git -C "$repo" rev-parse origin/main)}
head=10dbe79b8658d5e47b0245837992a32fb7a27c75 base=4315dfc9905253bcf8fb9af2a156aa335a93472e
C=verify-control N=verify-checks fails=0
ok() { printf 'ok    %s\n' "$*"; }
bad() { printf 'FAIL  %s\n' "$*"; fails=$((fails + 1)); }
want() { # want <what> <expected regex> <actual>
  if grep -Eq -- "$2" <<<"$3"; then ok "$1: $(grep -Eo -m1 -- "$2" <<<"$3" | head -1)"; else bad "$1: got: $3"; fi
}
refused() { # refused <what> <policy> <kubectl args...>
  local what=$1 policy=$2 out; shift 2
  if out=$(kubectl "$@" 2>&1); then bad "$what was allowed: $out"; else want "$what refused" "$policy" "$out"; fi
}

# --- images ---------------------------------------------------------------------------
if [ -z "${E2E_SKIP_BUILD:-}" ]; then
  (cd "$mod" && CGO_ENABLED=0 GOWORK=off go build -trimpath -ldflags='-s -w' -o "$tmp/ctx/" ./cmd/... ./e2e/forge)
  rm -rf "$tmp/ctx/repos" "$tmp/sib"; mkdir -p "$tmp/ctx/repos/medici-finance" "$tmp/ctx/repos/e2e"
  git clone -q --bare --single-branch "$repo" "$tmp/ctx/repos/medici-finance/assay.git"
  git -C "$tmp/ctx/repos/medici-finance/assay.git" fetch -q "$repo" "$main:refs/heads/e2e"
  # Main as the poller finds it: a delivered brief with one check, on top of today's main.
  forge_git() { GIT_INDEX_FILE=$tmp/index GIT_AUTHOR_DATE='1800000000 +0000' GIT_COMMITTER_DATE='1800000000 +0000' \
    git -C "$tmp/ctx/repos/medici-finance/assay.git" -c user.name=e2e -c user.email=e2e@invalid -c commit.gpgsign=false "$@"; }
  rm -f "$tmp/index"; forge_git read-tree "$main"
  checks=docs/streams/desktools-v2/checks/67
  forge_git update-index --add --cacheinfo "100644,$(forge_git hash-object -w "$here/checks/wire-compat.yaml"),$checks/1.yaml"
  forge_git update-index --add --cacheinfo "100644,$(printf 'apiVersion: assay.dev/delivery/v1\nbase: %s\nhead: %s\n' $base $head | forge_git hash-object -w --stdin),$checks/delivery.yaml"
  forge_git update-ref refs/heads/main "$(forge_git commit-tree "$(forge_git write-tree)" -p "$main" -m 'a delivered check')"
  git init -q "$tmp/sib" && echo 'hello from the sibling' > "$tmp/sib/hello" && git -C "$tmp/sib" add hello
  GIT_AUTHOR_DATE='1800000000 +0000' GIT_COMMITTER_DATE='1800000000 +0000' \
    git -C "$tmp/sib" -c user.name=e2e -c user.email=e2e@invalid -c commit.gpgsign=false commit -qm sibling
  git clone -q --bare "$tmp/sib" "$tmp/ctx/repos/e2e/sibling.git"
  for t in runner forge controller; do
    docker build -q --target $t --build-arg "GO_IMAGE=$GO_IMAGE" -t "$PUSH/$t:e2e" -f "$here/Dockerfile" "$tmp/ctx" >/dev/null
    docker push -q "$PUSH/$t:e2e" >/dev/null
    docker inspect --format '{{index .RepoDigests 0}}' "$PUSH/$t:e2e" | sed 's/.*@//' > "$tmp/$t.digest"
  done
fi
image() { echo "$PULL/$1@$(cat "$tmp/$1.digest")"; }
sibling=$(git -C "$tmp/sib" rev-parse HEAD)

# --- deploy: admin layer, then tenant layer, then the test forge -------------------------
site() { sed "s#registry.example/verify/verifyctl@sha256:0\{64\}#$(image controller)#; s#registry.example/verify/runner@sha256:0\{64\}#$(image runner)#; s#registry.example/verify/#$PULL/#; s#kubernetes.default.svc.replace-with-its-ip#$api#"; }
api=$(kubectl get svc kubernetes -o jsonpath='{.spec.clusterIP}')
kubectl kustomize "$mod/deploy/admin" | site | kubectl apply -f - >/dev/null
kubectl wait --for condition=established crd/verifyruns.verify.assay.dev --timeout=30s >/dev/null
[ -f "$tmp/key.pem" ] || openssl genrsa -out "$tmp/key.pem" 2048 2>/dev/null
openssl rsa -in "$tmp/key.pem" -pubout -out "$tmp/pub.pem" 2>/dev/null
kubectl create namespace forge --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl kustomize "$mod/deploy/tenant" | site | kubectl apply -f - >/dev/null
kubectl -n $C create secret generic verifyctl-signing-key --from-file=key.pem="$tmp/key.pem" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl apply -f - >/dev/null <<Y
apiVersion: apps/v1
kind: Deployment
metadata: {name: forge, namespace: forge}
spec:
  selector: {matchLabels: {app: forge}}
  template:
    metadata: {labels: {app: forge}}
    spec: {containers: [{name: forge, image: "$(image forge)"}]}
---
apiVersion: v1
kind: Service
metadata: {name: forge, namespace: forge}
spec: {selector: {app: forge}, ports: [{port: 8080}]}
---
# The one hole the test needs: staging Pods may reach the in-cluster forge.
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: e2e-stage-to-forge, namespace: $N}
spec:
  podSelector: {matchLabels: {app.kubernetes.io/component: verify-stage}}
  policyTypes: [Egress]
  egress: [{to: [{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: forge}}}], ports: [{port: 8080}]}]
Y
kubectl -n forge rollout status deploy/forge --timeout=300s >/dev/null
forge=$(kubectl -n forge get svc forge -o jsonpath='{.spec.clusterIP}')
kubectl -n kube-system patch configmap verify-policy --type=merge -p "{\"data\":{\"forge\":\"http://$forge:8080\"}}" >/dev/null
kubectl -n $C patch deploy verifyctl --type=json -p "[
  {\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"-source-base-url=http://$forge:8080\"},
  {\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"-backoff=5s\"},
  {\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"-source-repos=medici-finance/assay,e2e/sibling\"},
  {\"op\":\"replace\",\"path\":\"/spec/template/spec/containers/0/args/3\",\"value\":\"-probe-targets=$api:443,$forge:8080\"},
  {\"op\":\"replace\",\"path\":\"/spec/replicas\",\"value\":1}]" >/dev/null
kubectl -n $C rollout status deploy/verifyctl --timeout=120s >/dev/null
ok "controller is running from $(image controller)"

# --- helpers that act as the controller's identity ----------------------------------------
kubectl config view --minify --flatten > "$tmp/ctl.kubeconfig"
KUBECONFIG=$tmp/ctl.kubeconfig kubectl config set-credentials ctl --token="$(kubectl -n $C create token verifyctl --duration=2h)" >/dev/null
KUBECONFIG=$tmp/ctl.kubeconfig kubectl config set-context --current --user=ctl >/dev/null
submit() { # submit <check> <purpose> <commits> <image digest ref>
  KUBECONFIG=$tmp/ctl.kubeconfig "$tmp/ctx/verifyctl" submit -namespace $N -check "$1" -purpose "$2" -base $base -head $head -commits "$3" -image "${4:-$(image runner)}"
}
await() { # await <run> <jsonpath> <regex> [tries]
  local v; for _ in $(seq "${4:-200}"); do
    v=$(kubectl -n $N get vr "$1" -o jsonpath="$2"); grep -Eq -- "$3" <<<"$v" && { echo "$v"; return; }; sleep 2
  done; echo "timeout: $(kubectl -n $N get vr "$1" -o jsonpath='{.status}')"
}
result='{.status.phase} {.status.outcome} exit={.status.exitCode} {.status.recordDigest}'
kubectl -n $N get jobs -w -o jsonpath='{.metadata.name} {.metadata.uid}{"\n"}' > "$tmp/jobs.seen" 2>/dev/null & w1=$!
kubectl -n $N get pods -w -o jsonpath='{.metadata.name} {.metadata.uid}{"\n"}' > "$tmp/pods.seen" 2>/dev/null & w2=$!
trap 'kill $w1 $w2 2>/dev/null || true' EXIT

# --- 1. a real check: passes where delivered and on main, fails at the base ---------------
wire=$here/checks/wire-compat.yaml
r_head=$(submit "$wire" postmerge $head | cut -d' ' -f1)
r_base=$(submit "$wire" postmerge-base $base | cut -d' ' -f1)
want "second submission" "already submitted" "$(submit "$wire" postmerge $head)"
want "real check at the delivery" '^Done PASS exit=0 sha256:[0-9a-f]{64}' "$(await "$r_head" "$result" '^(Done|Held)')"
want "real check at the base" '^Done FAIL exit=0 sha256:[0-9a-f]{64}' "$(await "$r_base" "$result" '^(Done|Held)')"

# --- 2. the witness cannot reach the network; the same probe can where no policy applies ---
targets="$api/443 $forge/8080"
fill() { sed "s#@TARGETS@#$targets#; s#@EXPECT@#hello from the sibling\\\\n$api/443 refused\\\\n$forge/8080 refused\\\\ndns refused\\\\ntoken absent\\\\nargv untouched#" "$here/checks/egress.yaml"; }
fill > "$tmp/egress.yaml"
r_net=$(submit "$tmp/egress.yaml" postmerge "$head,$sibling" | cut -d' ' -f1)
want "egress from a running check is refused" '^Done PASS exit=0' "$(await "$r_net" "$result" '^(Done|Held)')"
kubectl create namespace open-control --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n open-control delete pod probe --ignore-not-found >/dev/null
kubectl -n open-control run probe --image="$(image runner)" --restart=Never --command -- bash -c \
  "for t in $targets; do timeout 5 bash -c \"exec 3<>/dev/tcp/\$t\" 2>/dev/null && echo \$t open || echo \$t refused; done" >/dev/null
kubectl -n open-control wait --for=jsonpath='{.status.phase}'=Succeeded pod/probe --timeout=60s >/dev/null
want "same probe with no policy" "$forge/8080 open" "$(kubectl -n open-control logs probe | tr '\n' ' ')"
want "same probe with no policy" "$api/443 open" "$(kubectl -n open-control logs probe | tr '\n' ' ')"

# --- 3. nothing gets in beside the controller, and a killed controller loses nothing -------
r_slow=$(submit "$here/checks/slow.yaml" drift "$main" | cut -d' ' -f1)
await "$r_slow" '{.status.phase}' '^Staging' >/dev/null
crash() { kubectl -n $C delete pod -l app.kubernetes.io/name=verifyctl --force --grace-period=0 >/dev/null 2>&1; }
crash; kills=1
await "$r_slow" '{.status.phase}' '^Witnessing' >/dev/null
for _ in $(seq 60); do pod=$(kubectl -n $N get pods -l verify.assay.dev/run="$r_slow",app.kubernetes.io/component=verify-witness --field-selector=status.phase=Running -o name); [ -n "$pod" ] && break; sleep 1; done
job=$(kubectl -n $N get jobs -l verify.assay.dev/run="$r_slow",app.kubernetes.io/component=verify-witness -o json)
refused "exec into a running check" "cannot be entered" -n $N exec "$pod" -c witness -- true
podspec() { # podspec <name> <image> <ownerReferences yaml> [extra volume]
  cat <<Y
apiVersion: v1
kind: Pod
metadata:
  name: $1
  namespace: $N
  labels: {verify.assay.dev/run: $r_slow, app.kubernetes.io/component: verify-witness}
  ownerReferences: $3
spec:
  restartPolicy: Never
  serviceAccountName: verify-witness
  automountServiceAccountToken: false
  dnsPolicy: None
  dnsConfig: {nameservers: [127.0.0.1]}
  securityContext: {runAsNonRoot: true, runAsUser: 1000, seccompProfile: {type: RuntimeDefault}}
  volumes: [${4:-}]
  initContainers: [{name: seed, image: "$2", command: [/usr/local/bin/verifypod, seed], securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}}]
  containers: [{name: witness, image: "$2", command: ["true"], securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}}]
Y
}
owner="[{apiVersion: batch/v1, kind: Job, controller: true, blockOwnerDeletion: false, name: $(jq -r '.items[0].metadata.name' <<<"$job"), uid: $(jq -r '.items[0].metadata.uid' <<<"$job")}]"
ctl=system:serviceaccount:$C:verifyctl jc=system:serviceaccount:kube-system:job-controller
podspec direct "$(image runner)" '[]' > "$tmp/direct.yaml"; podspec forged "$(image runner)" "$owner" > "$tmp/forged.yaml"
refused "a direct Pod from cluster-admin" "only the cluster's Job controller" apply -f "$tmp/direct.yaml"
refused "a Pod with a forged Job owner" "only the cluster's Job controller" apply -f "$tmp/forged.yaml"
podspec x "$PULL/runner:e2e" "$owner" > "$tmp/tag.yaml"; podspec x "$(image runner)" "$owner" '{name: s, secret: {secretName: any}}' > "$tmp/secret.yaml"
podspec x "docker.io/library/busybox@sha256:$(printf '1%.0s' $(seq 64))" "$owner" > "$tmp/foreign.yaml"
refused "a tagged image, even from the Job controller" "pinned by digest" create -f "$tmp/tag.yaml" --as=$jc --as-group=system:masters
refused "an image from elsewhere" "pinned by digest" create -f "$tmp/foreign.yaml" --as=$jc --as-group=system:masters
refused "a Secret in a witness Pod" "mounts only (its staging volume|the source token made for its own staging Job)" create -f "$tmp/secret.yaml" --as=$jc --as-group=system:masters
altered() { kubectl create -f "$tmp/forged.yaml" --dry-run=client --validate=false -o json | jq "$1" > "$tmp/altered.json"; }
altered '.spec.initContainers[0].env = [{name: "K", valueFrom: {secretKeyRef: {name: "any", key: "k"}}}]'
refused "a Secret in a first container's environment" "into its environment" create -f "$tmp/altered.json" --as=$jc --as-group=system:masters
altered '.spec.containers[0].envFrom = [{configMapRef: {name: "any"}}]'
refused "a ConfigMap in the witness's environment" "into its environment" create -f "$tmp/altered.json" --as=$jc --as-group=system:masters
altered '.spec.initContainers[0].command = ["/bin/sh", "-c", "true"]'
refused "a first container that runs something else" "runs the helper in the mode" create -f "$tmp/altered.json" --as=$jc --as-group=system:masters
want "the valid Pod shape passes the same policies" "created" "$(kubectl create -f "$tmp/forged.yaml" --as=$jc --as-group=system:masters --dry-run=server 2>&1)"
jq '.items[0] | del(.status, .spec.selector, .spec.template.metadata.labels["batch.kubernetes.io/controller-uid","controller-uid","batch.kubernetes.io/job-name","job-name"]) | .metadata = {name: (.metadata.labels["verify.assay.dev/run"] + "-9-witness"), namespace: .metadata.namespace, labels: .metadata.labels}' <<<"$job" > "$tmp/job.json"
refused "a Job from cluster-admin" "only the verify controller" create -f "$tmp/job.json"
want "the same Job from the controller" "created" "$(kubectl create -f "$tmp/job.json" --as=$ctl --dry-run=server 2>&1)"
refused "a changed run spec" "immutable" -n $N patch vr "$r_slow" --type=merge -p '{"spec":{"attempt":7}}'
refused "a run from cluster-admin" "only the verify controller" create -f <(kubectl -n $N get vr "$r_slow" -o json | jq '{apiVersion, kind, metadata: {name: "vr-x", namespace: .metadata.namespace}, spec}')
refused "a forged result" "only the verify controller" -n $N patch vr "$r_slow" --subresource=status --type=merge -p '{"status":{"outcome":"PASS"}}'

while [ "$(kubectl -n $N get vr "$r_slow" -o jsonpath='{.status.phase}')" = Witnessing ] && [ $kills -lt 12 ]; do crash; kills=$((kills + 1)); sleep 4; done
want "the run finishes after $kills controller kills" '^Done PASS exit=3' "$(await "$r_slow" "$result" '^(Done|Held)')"
want "it needed one try" '^1$' "$(kubectl -n $N get vr "$r_slow" -o jsonpath='{.status.try}')"
sleep 3
for k in jobs pods; do
  want "$k ever created for it (one staging, one witness)" '^2$' "$(grep "^$r_slow-" "$tmp/$k.seen" | sort -u | wc -l)"
done

# --- 4. a missing input is held, not failed -------------------------------------------------
r_gone=$(submit "$here/checks/slow.yaml" postmerge "$(printf 'd%.0s' $(seq 40))" | cut -d' ' -f1)
want "a commit that does not exist" '^Held INPUT exit= sha256' "$(await "$r_gone" "$result" '^(Done|Held)')"

# --- 5. the records verify and prove the check ----------------------------------------------
kubectl -n $C delete pod reader --ignore-not-found >/dev/null
kubectl -n $C apply -f - >/dev/null <<Y
apiVersion: v1
kind: Pod
metadata: {name: reader}
spec:
  securityContext: {runAsNonRoot: true, runAsUser: 1000, seccompProfile: {type: RuntimeDefault}}
  volumes: [{name: r, persistentVolumeClaim: {claimName: verify-records, readOnly: true}}]
  containers: [{name: r, image: "$(image runner)", command: [sleep, "600"], volumeMounts: [{name: r, mountPath: /records}], securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}}]
Y
kubectl -n $C wait --for=condition=Ready pod/reader --timeout=60s >/dev/null
rm -rf "$tmp/records"; mkdir "$tmp/records"; kubectl -n $C exec reader -- tar -C /records -cf - . | tar -C "$tmp/records" -xf -
state() { "$tmp/ctx/verifyctl" state -records "$1" -public-key "$tmp/pub.pem" -check "$wire" -base $base -head $head 2>&1; }
want "the pair of records" 'records alone would give verified: PASS on main and FAIL' "$(state "$tmp/records")"
rm -rf "$tmp/half"; cp -R "$tmp/records" "$tmp/half"
rm -f "$tmp/half/$(kubectl -n $N get vr "$r_base" -o jsonpath='{.status.recordDigest}' | sed 's/sha256://').json"
want "without the base record" 'no FAIL at the delivery base' "$(state "$tmp/half")"
set -- "$tmp"/half/*.json; chmod u+w "$1"; printf ' ' >> "$1"
want "with one changed byte" 'content digest is' "$(state "$tmp/half")"
left=$(kubectl -n $N get jobs,pvc,pods -o name | wc -l)
want "Jobs, volumes and Pods left behind" '^0$' "$left"

# --- 6. the controller finds work by itself -----------------------------------------------------
found=$(git -C "$tmp/ctx/repos/medici-finance/assay.git" rev-parse refs/heads/main)
kubectl apply -f - >/dev/null <<Y
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: e2e-poller-to-forge, namespace: $C}
spec: {podSelector: {}, policyTypes: [Egress], egress: [{}]}
Y
kubectl -n $C patch deploy verifyctl --type=json -p "[
  {\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"-poll-repos=medici-finance/assay\"},
  {\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"-images=verify-runner=$(image runner)\"},
  {\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"-mirror=/mirror\"},
  {\"op\":\"add\",\"path\":\"/spec/template/spec/containers/0/args/-\",\"value\":\"-poll-every=5s\"}]" >/dev/null
kubectl -n $C rollout status deploy/verifyctl --timeout=120s >/dev/null
at() { kubectl -n $N get vr -o json | jq -r --arg c "$1" '.items[] | select(.spec.check.id == "desktools-v2/67#1" and .spec.sources[0].commit == $c) | .metadata.name'; }
for _ in $(seq 60); do r_found=$(at "$found"); [ -n "$r_found" ] && break; sleep 2; done
want "a run nobody submitted, at today's main" '^Done PASS exit=0' "$(await "${r_found:-none}" "$result" '^(Done|Held)')"
crash; sleep 20
want "runs at today's main after more polls and a kill" '^1$' "$(at "$found" | wc -l)"
want "runs at the base: only the one submitted above" '^1$' "$(at $base | wc -l)"
# Row 1 is proven. The other rows of the brief have no check, so the brief is not.
seen() { kubectl -n $C logs deploy/verifyctl | grep '"brief":"desktools-v2/67"' | tail -1; }
for _ in $(seq 60); do [ -n "$(seen)" ] && break; sleep 2; done # the restarted controller fetches first
want "the brief, as the poller sees it" '"state":"not-verified","reason":"1 of 7 rows proven; row 2 has neither' "$(seen)"

# --- 7. an admin asks whether the cluster is ready --------------------------------------------
kubectl delete namespace verify-probe --ignore-not-found >/dev/null
kubectl kustomize "$mod/deploy/probe" | site | sed "s#^\( *- \)--probe=$api:443\$#&\n\1--probe=$forge:8080#" | kubectl apply -f - >/dev/null
for _ in $(seq 90); do [ "$(kubectl -n verify-probe get pods -o json | jq '[.items[] | select(.status.phase | IN("Succeeded", "Failed"))] | length')" = 3 ] && break; sleep 2; done
"$tmp/ctx/verifyctl" preflight > "$tmp/preflight" 2>&1 || true
cat "$tmp/preflight"
line() { grep -E -- "$1" "$tmp/preflight" || true; }
want "the policies are the ones that ship, and fit this cluster's types" '^OK .*installed as this version ships them: .*verify-pods' "$(line 'ships them')"
want "every rule fits this cluster's types" '^$' "$(line 'does not fit')"
for p in verify-jobs verify-pods verify-pod-access verify-runs verify-pod-status verify-volumes verify-control-pods verify-control-access verify-namespaces verify-keys verify-source-tokens verify-source-secrets; do
  want "policy $p" "^OK .*policy $p is switched on" "$(line "policy $p ")"
done
want "the policy settings" '^OK .*verify-policy fit this site' "$(line 'verify-policy')"
want "network policies are enforced" '^OK .*the network plugin enforces policies' "$(line 'network plugin')"
want "a Pod outside the controller cannot mount the key" '^OK .*the cluster refuses a Pod made by hand that mounts' "$(line 'mounts the controller')"
want "the controller's rights" '^OK .*the controller may do what it needs' "$(line 'the controller may')"
refused "a controller that would send its keys to another host" "this site's forge only" create --dry-run=server --as=system:serviceaccount:kube-system:replicaset-controller --as-group=system:masters -f <(
  kubectl -n $C get deploy verifyctl -o json | jq --arg n $C '{apiVersion: "v1", kind: "Pod", metadata: {name: "verifyctl-x", namespace: $n}, spec: .spec.template.spec} | .spec.containers[0].args += ["-github-api=https://x.invalid"]')

echo; kubectl -n $N get vr; echo
if [ $fails -gt 0 ]; then echo "$fails failed"; exit 1; fi
echo "all passed"
