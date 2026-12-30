#!/usr/bin/env bash
# Install or update the fleet.
#
#   install.sh --context NAME --set FLEET_REPO=owner/name [--image REGISTRY/fleet:TAG] [--set KEY=VALUE]...
#   install.sh --context NAME --test        fake GitHub and fake model, for a throwaway cluster
#   install.sh --context NAME --test-gitlab the same with a fake GitLab
# A fleet for tests never goes over a real one, nor a real one over a fleet for tests.
#
# It asks what may merge without a person, once; --merging approve (nothing, the default until you answer) or
# --merging auto (low-risk jobs) answers it here. Change it later on the board or with "fleet set merge_mode=...".
# Without --context it shows the current cluster and asks you to type its name.
# Keys come from the environment or files, else it asks:
#   FORGE_TOKEN / FORGE_TOKEN_FILE, or for a GitHub App: FORGE_APP_KEY_FILE (PEM), with
#                                   --set FORGE_APP_ID=... --set FORGE_INSTALLATION_ID=...
#   MODEL_KEY   / MODEL_KEY_FILE, or with --set MODEL_LOGIN=subscription:
#   CLAUDE_CODE_OAUTH_TOKEN / CLAUDE_CODE_OAUTH_TOKEN_FILE, which "claude setup-token" makes
#   With --set MODEL_LOGIN=codex there is no model key; it asks for the CODEX_POOL_ settings that are missing, and for
#   OPENBAO_CA_FILE (PEM), only if no public authority signed OpenBao's certificate; give it again to change it
#   REVIEWER_FORGE_APP_KEY_FILE, only with --set REVIEWER=...
# On a GitLab server (--set FORGE=gitlab --set FORGE_URL=https://...) instead of App keys:
#   FORGE_TOKEN / FORGE_TOKEN_FILE and, with --set REVIEWER=..., REVIEWER_FORGE_TOKEN / REVIEWER_FORGE_TOKEN_FILE
#   FORGE_CA_FILE (PEM), only if no public authority signed the server's certificate
# If your registry asks for a login to pull: REGISTRY_USER and REGISTRY_TOKEN / REGISTRY_TOKEN_FILE; give them again to change them
# All other secrets are generated. Existing secret values are never printed, and changed only with
#   --renew KEY   as in --renew FORGE_TOKEN, when that token runs out
# --set keys are listed in base/fleet.env. Settings already in the cluster are kept unless set again
# (not with --test and --test-gitlab, which always use the fleet.env of their overlays). The controller's image and the number of
# controllers stay as they are in the cluster too; --image changes the first, kubectl scale the second.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/lib.sh"
usage() { sed -n '2,28s/^# \{0,1\}//p' "$0"; exit 2; }
context= test= image= sets= renew= merging= timeout=300s
while [ $# -gt 0 ]; do
  case $1 in
    --context|--image|--set|--timeout|--renew|--merging) [ $# -ge 2 ] || usage ;;
  esac
  case $1 in
    --context) context=$2; shift ;;
    --image) image=$2; shift ;;
    --timeout) timeout=$2; shift ;;
    --merging)
      case $2 in approve|auto) merging=$2 ;; *) die "--merging is approve (a person approves every merge) or auto (low-risk jobs merge by themselves)" ;; esac
      shift ;;
    --renew)
      case $2 in FORGE_TOKEN|REVIEWER_FORGE_TOKEN|FORGE_APP_KEY|REVIEWER_FORGE_APP_KEY|FORGE_CA|MODEL_KEY|CLAUDE_CODE_OAUTH_TOKEN) renew+=" $2" ;; *) die "--renew: $2 is not a key that comes from you" ;; esac
      shift ;;
    --set)
      grep -qE "^${2%%=*}=" "$here/base/fleet.env" || die "unknown setting '${2%%=*}' (see base/fleet.env)"
      case $2 in *=*) ;; *) usage ;; esac
      sets+="$2"$'\n'; shift ;;
    --test) test=test ;;
    --test-gitlab) test=test-gitlab ;;
    *) usage ;;
  esac
  shift
done
case ${image##*/} in ""|*:*) ;; *) die "--image needs a tag or digest" ;; esac
command -v openssl >/dev/null || die "openssl is needed"
choose_context "The fleet will be installed there."

umask 077
tmp=$(mktemp -d "$here/.render.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

fresh=
ours fleet || fresh=1
ours fleet-work || true

# --- settings and secrets are worked out first; nothing is applied until all are there ---
have=
[ -n "$fresh" ] || have=$(k -n fleet get secret fleet-secrets --ignore-not-found -o go-template='{{range $k,$v := .data}}{{$k}} {{end}}')
has() { case " $have " in *" $1 "*) return 0 ;; *) return 1 ;; esac; }
# A fleet for tests and a real one share their names, so one must not be put over the other. A test one has TEST_ONLY in its secret; those made
# before that have the volume of the fake forge, which uninstall.sh keeps as long as the secret.
if [ -z "$fresh" ]; then
  there=$have$(k -n fleet get configmap fleet-config --ignore-not-found -o name) # without the secret it was not made by this script
  fake=; ! has TEST_ONLY || fake=1
  [ -n "$fake" ] || fake=$(k -n fleet get persistentvolumeclaim fake-forge --ignore-not-found -o name)
  if [ -n "$test" ] && [ -n "$there" ] && [ -z "$fake" ]; then
    die "there is a real fleet on '$context', and --$test would replace its forge and model by fakes; use a throwaway cluster. Nothing changed"
  elif [ -z "$test" ] && [ -n "$fake" ]; then
    die "the fleet on '$context' is one for tests, with made-up keys and data; remove it first with uninstall.sh --delete-data. Nothing changed"
  fi
fi
overlay=../base database=../components/bundled-database
[ -z "$test" ] || { overlay=../overlays/$test; database=; } # that overlay has the database already
live=
if [ -z "$fresh$test" ]; then
  live=$(k -n fleet get configmap fleet-config --ignore-not-found -o go-template='{{range $k,$v := .data}}{{$k}}={{$v}}{{"\n"}}{{end}}')
  # The default of earlier versions. Workers cannot look a name up any more.
  live=$(printf '%s\n' "$live" | grep -vx 'FLEET_URL=http://fleet-controller.fleet.svc:8080' || true)
fi
# What runs there stays, unless it is named here: the manifests have fleet:dev, which no other machine can fetch.
old= count=
if [ -z "$fresh" ]; then
  old=$(k -n fleet get deployment fleet-controller --ignore-not-found -o jsonpath='{.spec.template.spec.containers[0].image}')
  count=$(k -n fleet get deployment fleet-controller --ignore-not-found -o jsonpath='{.spec.replicas}')
  image=${image:-$old}
fi
# The worker image follows the controller's only while they are the same: one with tools of its own stays.
if [ -n "$image" ]; then
  worker=$(printf '%s\n' "$live" | sed -n 's/^WORKER_IMAGE=//p' | tail -1)
  if [ -z "$worker" ] || [ "$worker" = "$old" ]; then live+=$'\n'"WORKER_IMAGE=$image"; fi
fi
setting() { printf '%s\n%s' "$live" "$sets" | sed -n "s/^$1=//p" | tail -1; }
gitlab=
if [ -z "$test" ]; then
  case $(setting FORGE) in
    gitlab) gitlab=1; [ -n "$(setting FORGE_URL)" ] || die "FORGE=gitlab also needs --set FORGE_URL=https://..., the address of the server" ;;
    ""|github) ;;
    *) die "FORGE must be github or gitlab" ;;
  esac
fi
[ -z "$gitlab" ] || [ -z "${FORGE_APP_KEY_FILE:-}${REVIEWER_FORGE_APP_KEY_FILE:-}" ] || die "App keys are for GitHub; on GitLab give FORGE_TOKEN and REVIEWER_FORGE_TOKEN"
if [ -z "$test$gitlab" ] && { [ -n "${FORGE_APP_KEY_FILE:-}" ] || has FORGE_APP_KEY; }; then
  live+=$'\n'"FORGE_APP_KEY_FILE=/etc/fleet/forge/app.pem"
fi
# The logins of Codex are in OpenBao, so what is needed here is the way to them.
login=$(setting MODEL_LOGIN) codex=
if [ "$login" = codex ]; then
  [ -z "$test" ] || die "the test cluster has a fake model, which Codex cannot use"
  codex=1
  # want KEY PROMPT DEFAULT: a setting that Codex needs, from --set, the cluster or the terminal.
  want() {
    [ -z "$(setting "$1")" ] || return 0
    local value=
    if [ -t 0 ]; then read -r -p "$2${3:+ [$3]}: " value; value=${value:-$3}; fi
    [ -n "$value" ] || die "MODEL_LOGIN=codex also needs --set $1=..., $2"
    sets+="$1=$value"$'\n'
  }
  known=$(setting CODEX_POOL_ADDR)
  want CODEX_POOL_ADDR "the address of OpenBao, as https://bao.example.com:8200" ""
  if [ -z "$known" ] && [ -z "${OPENBAO_CA_FILE:-}" ] && [ -t 0 ]; then
    read -r -p "the file with OpenBao's CA (PEM), or Enter if a public authority signed its certificate: " OPENBAO_CA_FILE
  fi
  want CODEX_POOL_ROLE "the role for the fleet in OpenBao" ""
  want CODEX_POOL_AUDIENCE "the audience which that role asks for" openbao
  want CODEX_POOL_MOUNT "where the KV version 2 store is mounted" ""
  want CODEX_POOL_PATH "the path of the pool in it" pool
  printf %s "$(setting CODEX_POOL_AUDIENCE)" | grep -qE '^[A-Za-z0-9._:/-]+$' || die "CODEX_POOL_AUDIENCE has a character that does not belong there"
  if [ -n "${OPENBAO_CA_FILE:-}" ]; then
    openssl x509 -in "$OPENBAO_CA_FILE" -noout 2>/dev/null || die "OPENBAO_CA_FILE: $OPENBAO_CA_FILE holds no certificate"
    sets+=$'CODEX_POOL_CA_FILE=/etc/fleet/openbao/ca.crt\n'
  fi
  # The model that is there by default is one of Anthropic.
  case $sets in MODEL=*|*$'\n'MODEL=*) ;; *) case $(setting MODEL) in ""|claude-*) sets+=$'MODEL=\n' ;; esac ;; esac
  case $(setting MODEL) in claude-*) die "MODEL is one of Anthropic: name one that Codex can use, or --set MODEL= and Codex chooses" ;; esac
  # Codex chooses, or the price is not known: then money cannot be counted.
  case $(setting MODEL):$(setting MODEL_PRICES) in
    :*) priced= ;;
    *:*"\"$(setting MODEL)\""*) priced=1 ;;
    *) priced= ;;
  esac
  [ -n "$priced" ] || want CODEX_RUNS_PER_DAY "how many builds and reviews may start in a day, as the price of the model is not known" ""
  [ -z "$priced" ] || [ -z "$(setting CODEX_RUNS_PER_DAY)" ] || die "MODEL_PRICES has the price, so the day's money is the limit; add --set CODEX_RUNS_PER_DAY="
fi
# Later lines win.
printf '%s\n%s' "$live" "$sets" | awk -F= 'NF>1 && $1!="" {v[$1]=$0} END {for (k in v) print v[k]}' >"$tmp/settings.env"
if [ -z "$test" ] && ! grep -qE '^FLEET_REPO=.+' "$tmp/settings.env"; then
  die "say which repository to work on: --set FLEET_REPO=owner/name"
fi
# The controller refuses these too, but only once everything is installed.
if [ -n "$(setting REVIEWER)" ]; then
  who="APP-NAME:ACCOUNT-NUMBER, as in my-reviews:123456789; the name is the one in the App's address, the number is what gh api users/APP-NAME%5Bbot%5D --jq .id prints"
  [ -z "$gitlab" ] || who="USER-NAME:USER-NUMBER, as in fleet-reviews:12345678"
  printf %s "$(setting REVIEWER)" | grep -qE '^[A-Za-z0-9_.-]+:[1-9][0-9]*$' || die "REVIEWER is '$(setting REVIEWER)', but must be $who"
  [ -n "$(setting FLEET_ON_BEHALF_OF)" ] || die "REVIEWER also needs --set FLEET_ON_BEHALF_OF=..., your name in the Assay roster"
fi
if grep -q '^FORGE_APP_KEY_FILE=.' "$tmp/settings.env"; then
  for key in FORGE_APP_ID FORGE_INSTALLATION_ID; do
    grep -qE "^$key=.+" "$tmp/settings.env" || die "a GitHub App key also needs --set $key=..."
  done
  ! has FORGE_TOKEN || echo "note: secret fleet-secrets still has FORGE_TOKEN, which is used before the App key" >&2
fi
{
  echo "resources: [$overlay]"
  [ -z "$database" ] || echo "components: [$database${codex:+, ../components/openbao}]"
  if [ -n "$codex" ]; then
    cat <<EOF
patches:
  - patch: |-
      apiVersion: apps/v1
      kind: Deployment
      metadata: {name: fleet-controller, namespace: fleet}
      spec: {template: {spec: {volumes: [{name: openbao-token, projected: {sources: [{serviceAccountToken: {path: token, audience: "$(setting CODEX_POOL_AUDIENCE)", expirationSeconds: 600}}]}}]}}}
EOF
  fi
  if [ -s "$tmp/settings.env" ]; then
    echo "generatorOptions: {disableNameSuffixHash: true}"
    echo "configMapGenerator: [{name: fleet-config, namespace: fleet, behavior: merge, envs: [settings.env]}]"
  fi
  case $count in ""|0) ;; *) echo "replicas: [{name: fleet-controller, count: $count}]" ;; esac
  if [ -n "$image" ]; then
    case $image in
      *@*) echo "images: [{name: fleet, newName: '${image%@*}', digest: '${image#*@}'}]" ;;
      *) echo "images: [{name: fleet, newName: '${image%:*}', newTag: '${image##*:}'}]" ;;
    esac
  fi
} >"$tmp/kustomization.yaml"
kubectl kustomize "$tmp" >"$tmp/all.yaml"

# Secrets: collect only what is missing, in files, so no value is ever in an argument list.
mkdir "$tmp/new"
# ask KEY PROMPT: from $KEY, else the file $KEY_FILE, else the terminal.
ask() {
  case " $renew " in *" $1 "*) ;; *) ! has "$1" || return 0 ;; esac
  local value=${!1:-} file=$1_FILE
  [ -n "$value" ] || [ -z "${!file:-}" ] || value=$(cat "${!file}")
  if [ -z "$value" ] && [ -n "$test" ]; then value=$(openssl rand -hex 24); fi
  if [ -z "$value" ] && [ -t 0 ]; then read -rs -p "$2 (not shown): " value; echo; fi
  [ -n "$value" ] || die "$1 is needed: set $1 or $1_FILE"
  printf %s "$value" >"$tmp/new/$1"
}
if [ -n "$gitlab" ]; then
  ask FORGE_TOKEN "GitLab access token of the account that lands"
  [ -z "${FORGE_CA_FILE:-}${FORGE_CA:-}" ] || ask FORGE_CA "Certificate"
elif [ -z "$test" ] && [ -n "${FORGE_APP_KEY_FILE:-}" ]; then ask FORGE_APP_KEY "GitHub App key"
elif ! has FORGE_APP_KEY; then ask FORGE_TOKEN "Forge token"; fi
case $login in
  subscription)
    [ -z "$test" ] || die "the test cluster has a fake model, which takes no subscription"
    ask CLAUDE_CODE_OAUTH_TOKEN "Token of your Claude subscription, from \"claude setup-token\"" ;;
  ""|key) ask MODEL_KEY "Model API key" ;;
  codex) ;;
  *) die "MODEL_LOGIN must be key, subscription or codex" ;;
esac
# Each of the two works in one place only, and the wrong one would show only once a job runs.
if [ -f "$tmp/new/MODEL_KEY" ]; then
  case $(cat "$tmp/new/MODEL_KEY") in sk-ant-oat*) die "that is the token of a subscription, not an API key; to use it add --set MODEL_LOGIN=subscription" ;; esac
fi
if [ -f "$tmp/new/CLAUDE_CODE_OAUTH_TOKEN" ]; then
  case $(cat "$tmp/new/CLAUDE_CODE_OAUTH_TOKEN") in sk-ant-oat*) ;; *) die "that is not a token from \"claude setup-token\", which starts with sk-ant-oat" ;; esac
fi
# The fake forge takes "<token>-<account>" as the credential of that account.
if [ -n "$test" ] && ! has REVIEWER_FORGE_TOKEN; then
  if [ -f "$tmp/new/FORGE_TOKEN" ]; then token=$(cat "$tmp/new/FORGE_TOKEN")
  else token=$(k -n fleet get secret fleet-secrets -o go-template='{{.data.FORGE_TOKEN | base64decode}}'); fi
  printf %s "$token-reviewer-app" >"$tmp/new/REVIEWER_FORGE_TOKEN"
fi
[ -n "$test" ] || ! grep -q "^REVIEWER=." "$tmp/settings.env" ||
  if [ -n "$gitlab" ]; then ask REVIEWER_FORGE_TOKEN "GitLab access token of the reviewer"
  else ask REVIEWER_FORGE_APP_KEY "GitHub App key of the reviewer"; fi
for key in $renew; do
  [ -f "$tmp/new/$key" ] || die "--renew $key: give the new one in $key or ${key}_FILE; and only a key that this installation uses can be renewed"
done
[ -z "$test" ] || has TEST_ONLY || printf yes >"$tmp/new/TEST_ONLY"
for key in OPERATOR_TOKEN ATTEMPT_SECRET; do
  has $key || openssl rand -hex 32 | tr -d '\n' >"$tmp/new/$key"
done
if ! has POSTGRES_PASSWORD; then
  volume=
  [ -n "$fresh" ] || volume=$(k -n fleet get pvc data-postgres-0 --ignore-not-found -o name)
  [ -z "$volume" ] ||
    die "the database exists but its password is gone from secret fleet-secrets; restore POSTGRES_PASSWORD first"
  openssl rand -hex 24 | tr -d '\n' >"$tmp/new/POSTGRES_PASSWORD"
fi
if ! has DATABASE_URL; then
  if [ -f "$tmp/new/POSTGRES_PASSWORD" ]; then pw=$(cat "$tmp/new/POSTGRES_PASSWORD")
  else pw=$(k -n fleet get secret fleet-secrets -o go-template='{{.data.POSTGRES_PASSWORD | base64decode}}'); fi
  host=postgres.fleet.svc
  printf 'postgres://fleet:%s@%s:5432/fleet?sslmode=disable' "$pw" "$host" >"$tmp/new/DATABASE_URL"
fi

if [ -n "${REGISTRY_USER:-}" ]; then
  [ -n "$image" ] || die "REGISTRY_USER also needs --image, which names the registry"
  registry=${image%%/*} pull=${REGISTRY_TOKEN:-}
  case $registry in "$image"|*[!A-Za-z0-9.:-]*) die "--image names no registry" ;; *.*|*:*|localhost) ;; *) registry=https://index.docker.io/v1/ ;; esac
  [ -n "$pull" ] || [ -z "${REGISTRY_TOKEN_FILE:-}" ] || pull=$(cat "$REGISTRY_TOKEN_FILE")
  if [ -z "$pull" ] && [ -t 0 ]; then read -rs -p "Token with which the cluster pulls from $registry (not shown): " pull; echo; fi
  [ -n "$pull" ] || die "REGISTRY_TOKEN is needed: set REGISTRY_TOKEN or REGISTRY_TOKEN_FILE"
  printf '{"auths":{"%s":{"auth":"%s"}}}' "$registry" "$(printf '%s:%s' "$REGISTRY_USER" "$pull" | base64 | tr -d '\n')" >"$tmp/pull.json"
fi

# --- apply ---
k apply -f "$here/base/namespaces.yaml" >/dev/null
if [ -f "$tmp/pull.json" ]; then
  for ns in fleet fleet-work; do
    k -n $ns create secret generic fleet-pull --type=kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson="$tmp/pull.json" --dry-run=client -o yaml | k apply -f - >/dev/null
  done
  echo "secret fleet-pull: set in fleet and fleet-work"
fi
if [ -n "$codex" ] && [ -n "${OPENBAO_CA_FILE:-}" ]; then
  k -n fleet create configmap fleet-openbao-ca --from-file=ca.crt="$OPENBAO_CA_FILE" --dry-run=client -o yaml | k apply -f - >/dev/null
fi
if [ -n "$(ls "$tmp/new")" ]; then
  if [ -z "$have" ] && [ -z "$(k -n fleet get secret fleet-secrets --ignore-not-found -o name)" ]; then
    k -n fleet create secret generic fleet-secrets --from-file="$tmp/new" >/dev/null
  else
    { printf '{"data":{'; sep=
      for f in "$tmp"/new/*; do printf '%s"%s":"%s"' "$sep" "${f##*/}" "$(base64 <"$f" | tr -d '\n')"; sep=,; done
      printf '}}'; } >"$tmp/patch.json"
    k -n fleet patch secret fleet-secrets --patch-file "$tmp/patch.json" >/dev/null
  fi
  echo "secret fleet-secrets: set $(ls "$tmp/new" | tr '\n' ' ')"
fi
existed=$(k -n fleet get deployment -l app.kubernetes.io/part-of=assay-fleet -o name)
k apply -f "$tmp/all.yaml"
# Settings, secrets and a re-pushed tag do not restart a running pod by themselves. Restarting is safe.
[ -z "$existed" ] || k -n fleet rollout restart $existed

all=$(k -n fleet get deployment -l app.kubernetes.io/part-of=assay-fleet -o name)
for w in statefulset/postgres $all; do
  k -n fleet rollout status "$w" --timeout "$timeout" || {
    k -n fleet get pods
    # A controller that refuses to start says why in its log only.
    k -n fleet get pods -l "app.kubernetes.io/name=${w##*/}" -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.status.containerStatuses[0].ready}{"\n"}{end}' |
      while read -r pod ready; do
        [ "$ready" != true ] || continue
        echo "--- the end of the log of $pod:"
        k -n fleet logs "$pod" --previous --tail=15 </dev/null 2>/dev/null || k -n fleet logs "$pod" --tail=15 </dev/null || true
        echo "--- more: kubectl --context $context -n fleet logs $pod"
      done
    die "$w is not ready; if the log above does not say why, look at: kubectl --context $context -n fleet describe pods"
  }
done

# --- what may merge without a person: the operator says it, never this script ---
fleet() { k -n fleet exec deploy/fleet-controller -- fleet "$@"; }
state=
[ -n "$merging$test" ] || state=$(fleet status) || die "it runs, but does not say whether you have answered what may merge without you: look at the board"
if printf %s "$state" | grep -q '"merge_by": *""'; then
  if [ -t 0 ]; then
    cat <<'EOF'

What may merge without you in this repository? You can change the answer at any time.
  1  Nothing: I approve every merge.
  2  Low-risk jobs: marked for a model with no risk, inside the files that the brief names, approved by the separate
     reviewer, and with checks that noticed wrong results and passed. All others wait for me.
EOF
    read -r -p "1 or 2, or Enter to answer later: " answer || answer=
    case $answer in 1) merging=approve ;; 2) merging=auto ;; esac
  fi
  [ -n "$merging" ] || echo "note: what may merge without you is not answered yet; until you do, on the board, every merge waits for you" >&2
fi
[ -z "$merging" ] || fleet set merge_mode="$merging" >/dev/null

cat <<EOF

The fleet is running on $context.
Open the board:   kubectl --context $context -n fleet port-forward service/fleet-controller 8080:8080
                  then http://localhost:8080
Operator token:   kubectl --context $context -n fleet get secret fleet-secrets -o go-template='{{.data.OPERATOR_TOKEN | base64decode}}'
Check isolation:  $here/test/netpol.sh --context $context
EOF
[ -z "$codex" ] || echo "Check OpenBao:    $here/test/netpol-openbao.sh --context $context"
[ -z "$codex" ] || echo "Add a login:      $here/codex-login.sh --context $context LOGIN"
