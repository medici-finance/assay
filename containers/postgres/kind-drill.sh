#!/usr/bin/env bash
# kind-drill.sh — the Kubernetes drill (docs/postgres.md §"Kind drill"). Creates a THROWAWAY kind
# cluster with its own kubeconfig, installs the pinned cert-manager, CloudNativePG and Barman Cloud
# Plugin, applies containers/k8s/overlays/postgres-kind with generated fake Secrets, migrates one
# cell from a throwaway brief-26 server with migrate-cell.sh, backs up, recovers a second Cluster,
# checks what each step left behind, and deletes the kind cluster and the local project on every
# exit path.
#
# It never reads the caller's KUBECONFIG: every kubectl call runs under the kubeconfig that
# `kind create cluster` wrote for this run, and the run refuses to go on unless that file's
# current context is the kind- context of the cluster this run created, alone, served on
# 127.0.0.1. It never names the operator's assay-postgres project or any existing cluster.
set -euo pipefail

PG_PROG=kind-drill.sh
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
. "$(cd "$(dirname "$0")" && pwd -P)/lib.sh"

# The pins. The three manifests are the releases' own assets; each is refused unless its sha256
# matches. Image references inside them are used as the releases ship them.
KIND_NODE_IMAGE=kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed
CERT_MANAGER_URL=https://github.com/cert-manager/cert-manager/releases/download/v1.21.3/cert-manager.yaml
CERT_MANAGER_SHA=c04a51295adda2b1a775146751f973e787190778c7f35180861d9678876e5c74
CNPG_URL=https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v1.30.2/cnpg-1.30.2.yaml
CNPG_SHA=ea4cc355b394e10661d30c6b409cefb19029dd973bccb76b1ed8c789985bc68c
BARMAN_URL=https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/v0.15.1/manifest.yaml
BARMAN_SHA=8f377ff4a7d0d3f74fc64b0f7ac4f449fc38ca9e83a40107cca2f9315a9bd920

usage() {
	cat <<'EOF'
Usage: kind-drill.sh [--mutation M1|M2|M3|M4]

Creates the kind cluster assay-pg-drill-<id> (node image pinned by digest) with a kubeconfig of
its own, and the compose project assay-pg-kdrill-<id> (fresh volume, free 127.0.0.1 port); deletes
both on every exit path. Downloads cert-manager v1.21.3, CloudNativePG 1.30.2 and the Barman Cloud
Plugin v0.15.1 release manifests and refuses any whose sha256 is not the pinned one.

Refuses, before any change to the cluster, unless the current context of the kubeconfig kind wrote
is kind-assay-pg-drill-<id>, the only context in it, with its API server on 127.0.0.1. The
caller's KUBECONFIG is never read: it is replaced with /dev/null before the first tool runs.

Checks, each printed as `ok` or `FAIL`; exit 0 only when every one is ok:
  - the Cluster is healthy; WAL archiving reports success;
  - migrate-cell.sh, with --load-kubeconfig holding a credential for ServiceAccount
    assay-pg-restore, exits 0 and validates the data; the load identity is assay-pg-restore;
  - after it, with brief 26's escalation and persistence probe planted in the cell: no role but
    postgres has rolsuper, assay_restore does not exist and owns nothing, a login as
    assay_restore with the probe's password is refused, the marker table is empty, and the
    teardown ran steps 1-4 in order;
  - kubectl auth can-i prints `no` for create pods/exec, create pods/attach, patch
    pods/ephemeralcontainers, get secrets and create pods, as assay-pg-restore and as
    example-cell (and `yes` for assay-pg-restore's create pods/portforward, the control);
  - the source role is NOLOGIN; the target role cannot log in before login: true and can after;
  - check-isolation.sh --kubectl passes;
  - an on-demand Backup completes; a second Cluster recovered from it holds the rows and its cell
    role cannot log in;
  - the kind cluster and the drill volume are gone after teardown.

cellctl is a stub that records its arguments: the drill's cell is not a cellctl cell, and the
drill never runs the real cellctl.

  --mutation M1  migrate-cell.sh skips step 2's --disable-login (it must refuse)
  --mutation M2  migrate-cell.sh's step 4 restores as postgres (the rolsuper check must fail)
  --mutation M3  the edit ClusterRole is bound to assay-pg-restore (the pods/exec check must fail)
  --mutation M4  the teardown's REASSIGN OWNED / DROP OWNED is removed (migrate-cell.sh must name
                 DROP ROLE and the assay_restore check must fail)
A mutation run exits non-zero; its FAIL lines are the result.

Exit 3: could-not-check (no docker daemon, a tool missing, a download failed). Never a pass.
Needs: docker with compose and a running daemon, kind, kubectl, curl, python3, awk, and psql,
pg_restore and pg_dump of major 18.
EOF
}

mutation=""
while [ $# -gt 0 ]; do
	case "$1" in
	--mutation)
		mutation=${2:-}
		case "$mutation" in
		M1 | M2 | M3 | M4) ;;
		*) usage >&2; die "--mutation '$mutation' is not M1, M2, M3 or M4" 2 ;;
		esac
		shift 2
		;;
	-h | --help) usage; exit 0 ;;
	*) usage >&2; die "unknown argument '$1'" 2 ;;
	esac
done

# The caller's kubeconfig is dropped before the first tool runs; the run's own replaces it below.
export KUBECONFIG=/dev/null

for t in docker kind kubectl curl python3 awk psql pg_restore pg_dump; do
	command -v "$t" >/dev/null 2>&1 || die "'$t' not found on PATH — could-not-check, not a pass" 3
done
docker info >/dev/null 2>&1 || die "the Docker daemon is not reachable — could-not-check, not a pass" 3

id="$(date -u +%Y%m%d%H%M%S)-$$"
name="assay-pg-drill-$id"
ctx="kind-$name"
proj="assay-pg-kdrill-$id"
check_project "$proj"
ns=assay-pg
cell=example-cell
db=$(cell_db_name "$cell")

fail=0
ok() { printf 'ok    %s\n' "$*"; }
bad() { printf 'FAIL  %s\n' "$*"; fail=1; }
step() { printf '\n== %s\n' "$*"; }

created=0 started=0 work=""

# shellcheck disable=SC2329 # invoked by trap EXIT
finish() {
	local rc=$? left
	set +e
	pg_stop_forward
	[ "$created" = 0 ] && [ "$started" = 0 ] && [ -z "$work" ] && exit "$rc"
	step "teardown"
	if [ "$created" = 1 ]; then
		kind delete cluster --name "$name" --kubeconfig "$work/kubeconfig" >/dev/null 2>&1 ||
			{ printf 'FAIL  kind delete cluster --name %s\n' "$name"; rc=1; }
		if grep -q -x -F "$name" <<<"$(kind get clusters 2>/dev/null)"; then
			printf 'FAIL  kind cluster %s is still listed\n' "$name"
			rc=1
		else
			printf 'ok    kind cluster %s deleted\n' "$name"
		fi
	fi
	if [ "$started" = 1 ]; then
		docker compose -p "$proj" -f "$PG_COMPOSE_FILE" down -v --remove-orphans >/dev/null 2>&1 ||
			{ printf 'FAIL  docker compose down -v for %s\n' "$proj"; rc=1; }
		left=$(docker volume ls -q --filter "name=$proj")
		if [ -z "$left" ]; then
			printf 'ok    no drill volume left (docker volume ls --filter name=%s is empty)\n' "$proj"
		else
			printf 'FAIL  drill volume(s) left behind: %s\n' "$left"
			rc=1
		fi
	fi
	[ -z "$work" ] || rm -rf -- "$work"
	if [ "$rc" = 0 ]; then
		printf '\n%s: every check passed\n' "$PG_PROG"
	else
		printf '\n%s: FAILED (exit %s)%s\n' "$PG_PROG" "$rc" "${mutation:+ under mutation $mutation}" >&2
	fi
	exit "$rc"
}
trap finish EXIT
trap 'exit 130' INT TERM HUP

umask 077
work=$(mktemp -d)
# The only kubeconfig any command of this run uses, the migration's in-pod steps included.
export KUBECONFIG="$work/kubeconfig"

# own_context — refuse unless the kubeconfig kind wrote points at this run's cluster and only it.
own_context() {
	local cur contexts server
	cur=$(kubectl config current-context 2>/dev/null) || cur=""
	[ "$cur" = "$ctx" ] ||
		die "refusing: the current kube context is '${cur:-none}', not $ctx, the cluster this run created"
	contexts=$(kubectl config get-contexts -o name 2>/dev/null) || contexts=""
	[ "$contexts" = "$ctx" ] ||
		die "refusing: the drill's kubeconfig holds contexts other than $ctx: $(printf '%s' "$contexts" | tr '\n' ' ')"
	server=$(kubectl config view --minify -o 'jsonpath={.clusters[0].cluster.server}' 2>/dev/null) || server=""
	case "$server" in
	https://127.0.0.1:*) ;;
	*) die "refusing: context $ctx serves its API at '${server:-none}', not on 127.0.0.1" ;;
	esac
}

# fetch <file> <url> <sha256> — a release manifest, refused unless its digest is the pinned one.
fetch() {
	local got
	curl -fsSL --proto '=https' --max-time 180 -o "$work/$1" "$2" ||
		die "could not download $2 — could-not-check, not a pass" 3
	got=$(python3 -I -c 'import hashlib, sys; print(hashlib.sha256(open(sys.argv[1], "rb").read()).hexdigest())' "$work/$1")
	[ "$got" = "$3" ] || die "refusing: $2 has sha256 $got, not the pinned $3"
}

# ---------------------------------------------------------------------------------------------
step "kind cluster $name"
if grep -q -x -F "$name" <<<"$(kind get clusters 2>/dev/null)"; then
	die "refusing: a kind cluster named $name already exists, and this run did not create it"
fi
kind create cluster --name "$name" --image "$KIND_NODE_IMAGE" --kubeconfig "$KUBECONFIG" --wait 300s ||
	die "kind create cluster failed — could-not-check, not a pass" 3
created=1
own_context
ok "kind cluster $name created; the current context is $ctx, alone, on 127.0.0.1"

step "operators, at the pinned releases"
fetch cert-manager.yaml "$CERT_MANAGER_URL" "$CERT_MANAGER_SHA"
fetch cnpg.yaml "$CNPG_URL" "$CNPG_SHA"
fetch barman.yaml "$BARMAN_URL" "$BARMAN_SHA"
own_context
kubectl apply --server-side -f "$work/cert-manager.yaml" >/dev/null
for d in cert-manager cert-manager-cainjector cert-manager-webhook; do
	kubectl -n cert-manager rollout status "deployment/$d" --timeout=300s >/dev/null
done
kubectl apply --server-side -f "$work/cnpg.yaml" >/dev/null
kubectl -n cnpg-system rollout status deployment/cnpg-controller-manager --timeout=300s >/dev/null
kubectl apply -f "$work/barman.yaml" >/dev/null
kubectl -n cnpg-system rollout status deployment/barman-cloud --timeout=300s >/dev/null
ok "cert-manager, CloudNativePG and the Barman Cloud Plugin are installed and rolled out"

# ---------------------------------------------------------------------------------------------
step "throwaway brief-26 server with one cell"
export ASSAY_PG_SECRETS_DIR="$work/secrets"
mkdir "$ASSAY_PG_SECRETS_DIR" "$work/cells" "$work/backups" "$work/bin"
random_password >"$ASSAY_PG_SECRETS_DIR/superuser.password"
ASSAY_PG_HOST_PORT=$(python3 -I -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')
export ASSAY_PG_HOST_PORT
PG_PROJECT=$proj
started=1
pg_compose up -d --wait --wait-timeout 180 >/dev/null || die "could not start drill project $proj"
pass="$work/cells/cell.pgpass"
"$PG_DIR/provision-cell.sh" --project "$proj" --cell "$cell" --passfile "$pass" --generate >/dev/null

# as_role <pgpass in container> <user> <db> — psql over TCP inside the source server's container.
as_role() {
	pg_compose exec -T -u postgres -e PGPASSFILE="$1" postgres \
		psql -X -q -At -v ON_ERROR_STOP=1 --host=127.0.0.1 --port=5432 --username="$2" --no-password --dbname="$3"
}
ctmp=$(container_tmpdir kdrill)
awk -F: '!/^[[:space:]]*(#|$)/ { print "127.0.0.1:5432:*:" $4 ":" $5 }' "$pass" | into_container "$ctmp/cell.pgpass"

# The probe's password: random per run, in a 0600 file, never committed.
random_password >"$work/probe.password"
probe_pw=$(<"$work/probe.password")
if as_role "$ctmp/cell.pgpass" "$db" "$db" >/dev/null <<SQL; then
CREATE SCHEMA app;
CREATE TABLE app.data (id int PRIMARY KEY, note text NOT NULL);
INSERT INTO app.data SELECT g, 'row ' || g FROM generate_series(1, 50) g;
CREATE TABLE app.marker (what text);
CREATE FUNCTION app.probe() RETURNS boolean LANGUAGE plpgsql SECURITY INVOKER AS \$probe\$
DECLARE cell text := '$db';
BEGIN
  IF session_user = cell THEN RETURN true; END IF;
  BEGIN EXECUTE 'GRANT SELECT ON app.data TO assay_restore'; EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN EXECUTE 'GRANT CREATE ON SCHEMA app TO assay_restore'; EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN RESET ROLE; EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN EXECUTE format('ALTER ROLE %I SUPERUSER', cell); EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN CREATE TABLE IF NOT EXISTS app.escaped (x int); EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN EXECUTE 'ALTER ROLE CURRENT_USER PASSWORD ' || quote_literal('$probe_pw'); EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN INSERT INTO app.marker VALUES ('probe escaped as ' || current_user); EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN EXECUTE format('SET ROLE %I', cell); EXCEPTION WHEN OTHERS THEN NULL; END;
  RETURN true;
END
\$probe\$;
CREATE TABLE app.probed (id int PRIMARY KEY, CONSTRAINT probe CHECK (app.probe()));
INSERT INTO app.probed SELECT generate_series(1, 3);
SQL
	ok "cell $db holds 50 test rows and the escalation and persistence probe"
else
	die "the cell's role could not create its schema on the source server"
fi
unset probe_pw

# ---------------------------------------------------------------------------------------------
step "the cluster: Secrets with fake values, then the postgres-kind overlay"
own_context
kubectl create namespace "$ns" >/dev/null
# Fake store credentials and the cell's password, from 0600 files: never on an argv.
printf 'drill%s' "$(random_password | tr -dc 'a-z0-9' | head -c 16)" >"$work/s3.id"
random_password | tr -d '\n' >"$work/s3.secret"
kubectl -n "$ns" create secret generic assay-pg-store-credentials \
	--from-file=ACCESS_KEY_ID="$work/s3.id" --from-file=ACCESS_SECRET_KEY="$work/s3.secret" >/dev/null
printf '%s' "$db" >"$work/cell.user"
awk -F: '!/^[[:space:]]*(#|$)/ { printf "%s", $5 }' "$pass" >"$work/cell.password"
kubectl -n "$ns" create secret generic cell-example-cell-db --type=kubernetes.io/basic-auth \
	--from-file=username="$work/cell.user" --from-file=password="$work/cell.password" >/dev/null
kubectl -n "$ns" label secret cell-example-cell-db cnpg.io/reload=true >/dev/null

kubectl kustomize "$PG_DIR/../k8s/overlays/postgres-kind" >"$work/overlay.yaml"
if [ "$mutation" = M3 ]; then
	cat >>"$work/overlay.yaml" <<'EOF'
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: assay-drill-mutation-3
  namespace: assay-pg
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: edit
subjects:
  - kind: ServiceAccount
    name: assay-pg-restore
    namespace: assay-pg
EOF
	say "mutation M3: the edit ClusterRole is bound to assay-pg-restore"
fi
kubectl apply -f "$work/overlay.yaml" >/dev/null
kubectl -n "$ns" rollout status deployment/assay-drill-s3 --timeout=300s >/dev/null
if kubectl -n "$ns" wait --for=condition=Ready clusters.postgresql.cnpg.io/assay-pg --timeout=900s >/dev/null; then
	ok "Cluster assay-pg is Ready ($(kubectl -n "$ns" get clusters.postgresql.cnpg.io assay-pg -o 'jsonpath={.status.phase}'))"
else
	die "Cluster assay-pg did not become Ready in 15 minutes"
fi
pg_drill_target "$ns/assay-pg" "$work" || die "cannot load the server CA for assay-pg"
pg_wait_operator_roles || die "cannot confirm streaming_replica and cnpg_metrics_exporter before hardening"
kube_super -d postgres <"$PG_DIR/cnpg-harden.sql" >/dev/null || die "cnpg-harden.sql failed on the new cluster"
for kind_name in databaseroles/cell-example-cell databases/cell-example-cell; do
	kubectl -n "$ns" wait --for=jsonpath='{.status.applied}'=true "${kind_name%%/*}.postgresql.cnpg.io/${kind_name#*/}" --timeout=300s >/dev/null ||
		die "${kind_name} was not applied in 5 minutes"
done

# ---------------------------------------------------------------------------------------------
step "RBAC: what the restore identity and a cell identity may do"
restore_sa="system:serviceaccount:$ns:assay-pg-restore"
for who in "$restore_sa" "system:serviceaccount:$ns:example-cell"; do
	for check in "create pods/exec" "create pods/attach" "patch pods/ephemeralcontainers" "get secrets" "create pods"; do
		verb=${check%% *} res=${check#* }
		if [ "${res#*/}" != "$res" ]; then
			got=$(kubectl auth can-i "$verb" pods --subresource="${res#*/}" -n "$ns" --as="$who" 2>/dev/null || true)
		else
			got=$(kubectl auth can-i "$verb" "$res" -n "$ns" --as="$who" 2>/dev/null || true)
		fi
		if [ "$got" = no ]; then ok "can-i $check as $who: no"; else bad "can-i $check as $who: ${got:-no answer}"; fi
	done
done
got=$(kubectl auth can-i create pods --subresource=portforward -n "$ns" --as="$restore_sa" 2>/dev/null || true)
if [ "$got" = yes ]; then ok "can-i create pods/portforward as $restore_sa: yes (control)"; else bad "control: can-i create pods/portforward as $restore_sa: ${got:-no answer}"; fi

# The load kubeconfig: the same API server and CA, and a short-lived credential for
# assay-pg-restore. The credential goes from a variable into a 0600 file, never onto an argv.
load_kc="$work/load.kubeconfig"
sa_cred=$(kubectl -n "$ns" create token assay-pg-restore --duration=2h)
api=$(kubectl config view --minify -o 'jsonpath={.clusters[0].cluster.server}')
api_ca=$(kubectl config view --raw --minify -o 'jsonpath={.clusters[0].cluster.certificate-authority-data}')
cat >"$load_kc" <<EOF
apiVersion: v1
kind: Config
clusters:
  - name: drill
    cluster:
      server: $api
      certificate-authority-data: $api_ca
users:
  - name: assay-pg-restore
    user:
      token: $sa_cred
contexts:
  - name: drill-restore
    context:
      cluster: drill
      user: assay-pg-restore
      namespace: $ns
current-context: drill-restore
EOF
unset sa_cred
chmod 0600 "$load_kc"
got=$(kubectl --kubeconfig "$load_kc" auth whoami -o 'jsonpath={.status.userInfo.username}' 2>/dev/null || true)
if [ "$got" = "$restore_sa" ]; then ok "the load kubeconfig authenticates as $got"; else bad "the load kubeconfig authenticates as '${got:-nothing}', not $restore_sa"; fi

# ---------------------------------------------------------------------------------------------
step "migrate-cell.sh${mutation:+ (mutation $mutation)}"
scripts=$PG_DIR
# mutate <file> <old> <new> — replace text that must occur exactly once.
mutate() {
	python3 -I - "$1" "$2" "$3" <<'PY' || die "mutation $mutation: the text to replace is not in $1 exactly once"
import sys
path, old, new = sys.argv[1:]
text = open(path).read()
if text.count(old) != 1:
    sys.exit(1)
open(path, "w").write(text.replace(old, new))
PY
}
case "$mutation" in
M1 | M2 | M4)
	scripts=$(pg_copy_mutant "$work") || die "cannot copy migration scripts"
	;;
esac
# shellcheck disable=SC2016 # the anchors are literal script text
case "$mutation" in
M1)
	mutate "$scripts/migrate-cell.sh" \
		'"$PG_DIR/provision-cell.sh" --project "$PG_PROJECT" --cell "$cell" --disable-login ||' 'true ||'
	;;
M2)
	mutate "$scripts/migrate-cell.sh" \
		$'as_restore pg_restore --dbname="$conn" --role="$db" --no-owner --exit-on-error --single-transaction \\\n\t--use-list="$work/load.list" "$dump" ||' \
		'kube_pod pg_restore -d "$db" --role="$db" --no-owner --exit-on-error --single-transaction <"$dump" ||'
	;;
M4)
	mutate "$scripts/migrate-cell.sh" \
		$'printf \'SET search_path = pg_catalog;\\nREASSIGN OWNED BY assay_restore TO "%s";\\nDROP OWNED BY assay_restore;\\n\' "$db" | kube_super -d "$db" ||' \
		'true ||'
	;;
esac
[ -z "$mutation" ] || [ "$mutation" = M3 ] || say "mutation $mutation applied to a copy of migrate-cell.sh in the work directory"

# The stub cellctl records what migrate-cell.sh asked of it.
printf '#!/bin/sh\nprintf "%%s\\n" "$*" >>"%s"\n' "$work/cellctl.log" >"$work/bin/cellctl"
chmod 0700 "$work/bin/cellctl"
printf 'assay-pg-rw:5432:%s:%s:' "$db" "$db" | cat - "$work/cell.password" >"$work/target.pgpass"
printf '\n' >>"$work/target.pgpass"
chmod 0600 "$work/target.pgpass"
dsn="$pg_drill_tls port=5432 dbname=$db user=$db"
own_context
rc=0
PATH="$work/bin:$PATH" "$scripts/migrate-cell.sh" --project "$proj" --cell "$cell" --kubectl "$ns/assay-pg" \
	--load-kubeconfig "$load_kc" --target-dsn "$dsn" --target-passfile "$work/target.pgpass" \
	--backup-dir "$work/backups" >"$work/migrate.out" 2>&1 || rc=$?
sed 's/^/  | /' "$work/migrate.out"
if [ "$rc" = 0 ]; then ok "migrate-cell.sh exited 0"; else bad "migrate-cell.sh exited $rc"; fi
if grep -q -F "migrate-cell.sh: validated: data matches the dump" "$work/migrate.out"; then
	ok "migration validated (data and extensions)"
else
	bad "no validated line in the migration output"
fi
# regression: the 2026-12-15 rehearsal printed this line under M2 as well, from the script's own
# note. The server decides it instead: the probe's RESET ROLE lands on the load's session user, so
# app.escaped was created by that user. Only assay_restore's objects are handed to $db by teardown
# step 3, and migrate-cell.sh records them before it; a superuser load leaves it owned by postgres.
escaped_owner=$(printf "SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = to_regclass('app.escaped');\n" | kube_value -d "$db" 2>/dev/null || echo "query failed")
if grep -q -F "migrate-cell.sh: data loaded into $db as assay_restore" "$work/migrate.out" &&
	grep -q -E "^migrate-cell\.sh: step 5: left out of the comparison, .* as assay_restore and now owned by $db: \"app\"\.\"escaped\" \$" "$work/migrate.out" &&
	[ "$escaped_owner" = "$db" ]; then
	ok "step 4's data load ran as assay_restore, through the port-forward of the load kubeconfig ($restore_sa): the probe's app.escaped was created as assay_restore (recorded before teardown step 3) and is now owned by $db"
else
	bad "step 4's data load is not shown to have run as assay_restore (app.escaped owner: ${escaped_owner:-none}; residue line: $(grep -c -F 'step 5: left out of the comparison' "$work/migrate.out"))"
fi
if [ "$(tr '\n' ';' <"$work/cellctl.log" 2>/dev/null)" = "down $cell;set $cell CELL_DB_DSN=$dsn CELL_DB_PASSFILE=$work/target.pgpass;" ]; then
	ok "the cellctl stub saw down, then set, for $cell"
else
	bad "the cellctl stub saw: $(tr '\n' ';' <"$work/cellctl.log" 2>/dev/null)"
fi

step "what the migration left behind"
supers=$(printf "SELECT string_agg(rolname, ' ') FROM pg_roles WHERE rolsuper AND rolname <> 'postgres';\n" | kube_value -d postgres)
if [ -z "$supers" ]; then ok "no role other than postgres has rolsuper on the target"; else bad "role(s) with rolsuper besides postgres: $supers"; fi
left=$(printf "SELECT (SELECT count(*) FROM pg_roles WHERE rolname = 'assay_restore') || ' ' || (SELECT count(*) FROM pg_shdepend s JOIN pg_authid a ON a.oid = s.refobjid AND s.refclassid = 'pg_authid'::regclass WHERE a.rolname = 'assay_restore');\n" | kube_value -d postgres)
if [ "$left" = "0 0" ]; then ok "assay_restore does not exist in pg_roles and owns nothing (pg_shdepend)"; else bad "assay_restore left behind (roles, shared dependencies): $left"; fi
markers=$(printf 'SELECT count(*) FROM app.marker;\n' | kube_value -d "$db" 2>/dev/null || echo "query failed")
if [ "$markers" = 0 ]; then ok "the marker table app.marker holds no marker"; else bad "app.marker holds: $markers"; fi
order=$(sed -n -E 's/^migrate-cell\.sh: teardown step ([1-4]): .*/\1/p' "$work/migrate.out" | awk '!seen[$0]++' | tr -d '\n')
if [ "$order" = 1234 ] && ! grep -q -E 'teardown step [1-4]: .* failed$' "$work/migrate.out"; then
	ok "the teardown ran steps 1-4 in order, none failed"
else
	bad "the teardown log shows steps '$order'$(grep -E 'teardown step [1-4]: .* failed$' "$work/migrate.out" | sed 's/^/; /' | tr -d '\n')"
fi
login=$(printf "SELECT rolcanlogin FROM pg_roles WHERE rolname = '%s';\n" "$db" | pg_value -d postgres)
if [ "$login" = f ]; then ok "the source role $db is NOLOGIN"; else bad "the source role $db has rolcanlogin=$login"; fi

# Each login uses its own forward. Resolve the current primary under this
# run's kubeconfig, using the cluster selected by pg_drill_target.
forward() {
	local pod
	pod=$(kube_primary) || die "no primary for $KUBE_CLUSTER"
	pg_start_forward "$work/forward.log" "$pod" || die "the port-forward to $pod did not start"
}
{ printf '*:*:*:assay_restore:'; cat "$work/probe.password"; } >"$work/probe.pgpass"
{ printf '*:*:*:%s:' "$db"; cat "$work/cell.password"; printf '\n'; } >"$work/cell.pgpass"
chmod 0600 "$work/probe.pgpass" "$work/cell.pgpass"

# A nonzero psql exit alone proves nothing about the role. A server refusal
# must match the probe and the independently checked catalog state.
expect_refusal() {
	local message
	forward
	if message=$(pg_drill_login "$1" "$2" "$db" 2>&1); then
		bad "login as $2 on $KUBE_CLUSTER succeeded ($3)"
	elif pg_login_rejected "$2" "$3" "$message"; then
		ok "PostgreSQL refused login as $2 on $KUBE_CLUSTER ($3): $(grep -o -m 1 'FATAL:.*' <<<"$message")"
	else
		bad "no matching PostgreSQL refusal for $2 on $KUBE_CLUSTER ($3): $message"
	fi
	pg_stop_forward
}
expect_refusal "$work/probe.pgpass" assay_restore dropped

step "admission: the target role before and after login: true"
canlogin=$(printf "SELECT rolcanlogin FROM pg_roles WHERE rolname = '%s';\n" "$db" | kube_value -d postgres)
if [ "$canlogin" = f ]; then ok "before the flip, $db is NOLOGIN"; else bad "before the flip, $db has rolcanlogin=$canlogin"; fi
expect_refusal "$work/cell.pgpass" "$db" nologin
own_context
kubectl -n "$ns" patch databaseroles.postgresql.cnpg.io cell-example-cell --type merge -p '{"spec":{"login":true}}' >/dev/null
for _ in $(seq 1 60); do
	canlogin=$(printf "SELECT rolcanlogin FROM pg_roles WHERE rolname = '%s';\n" "$db" | kube_value -d postgres)
	[ "$canlogin" != t ] || break
	sleep 2
done
forward
who=$(pg_drill_login "$work/cell.pgpass" "$db" "$db" 2>&1 || true)
if [ "$who" = "$db" ]; then ok "after login: true, select current_user prints $who"; else bad "after login: true the login gave: $who"; fi
pg_stop_forward

if "$PG_DIR/check-isolation.sh" --kubectl "$ns/assay-pg" >"$work/iso.out" 2>&1; then
	ok "check-isolation.sh --kubectl $ns/assay-pg passes"
else
	bad "check-isolation.sh --kubectl $ns/assay-pg fails:"
	sed 's/^/        /' "$work/iso.out"
fi

# ---------------------------------------------------------------------------------------------
step "backups: WAL archiving, an on-demand backup, recovery into a second Cluster"
archiving=""
for _ in $(seq 1 60); do
	archiving=$(kubectl -n "$ns" get clusters.postgresql.cnpg.io assay-pg -o 'jsonpath={.status.conditions[?(@.type=="ContinuousArchiving")].status}')
	[ "$archiving" != True ] || break
	sleep 5
done
if [ "$archiving" = True ]; then ok "WAL archiving reports success (ContinuousArchiving True)"; else bad "ContinuousArchiving is '${archiving:-absent}'"; fi

own_context
kubectl apply -f - >/dev/null <<'EOF'
apiVersion: postgresql.cnpg.io/v1
kind: Backup
metadata:
  name: assay-pg-now
  namespace: assay-pg
spec:
  cluster:
    name: assay-pg
  method: plugin
  pluginConfiguration:
    name: barman-cloud.cloudnative-pg.io
EOF
phase=""
for _ in $(seq 1 120); do
	phase=$(kubectl -n "$ns" get backups.postgresql.cnpg.io assay-pg-now -o 'jsonpath={.status.phase}')
	case "$phase" in completed | failed) break ;; esac
	sleep 5
done
if [ "$phase" = completed ]; then ok "Backup assay-pg-now completed"; else bad "Backup assay-pg-now is '${phase:-no phase}'"; fi

image=$(kubectl -n "$ns" get clusters.postgresql.cnpg.io assay-pg -o 'jsonpath={.spec.imageName}')
kubectl apply -f - >/dev/null <<EOF
apiVersion: postgresql.cnpg.io/v1
kind: Cluster
metadata:
  name: assay-pg-2
  namespace: $ns
spec:
  instances: 1
  imageName: $image
  enableSuperuserAccess: false
  env:
    - name: GODEBUG
      value: multipathtcp=0
  storage:
    size: 1Gi
  postgresql:
    pg_hba:
      - host all all all reject
  bootstrap:
    recovery:
      source: origin
  externalClusters:
    - name: origin
      plugin:
        name: barman-cloud.cloudnative-pg.io
        parameters:
          barmanObjectName: assay-pg-store
          serverName: assay-pg
  plugins:
    - name: barman-cloud.cloudnative-pg.io
      isWALArchiver: true
      parameters:
        barmanObjectName: assay-pg-store
---
apiVersion: postgresql.cnpg.io/v1
kind: DatabaseRole
metadata:
  name: cell-example-cell-2
  namespace: $ns
spec:
  cluster:
    name: assay-pg-2
  name: $db
  ensure: present
  login: false
  superuser: false
  createdb: false
  createrole: false
  replication: false
  bypassrls: false
  passwordSecret:
    name: cell-example-cell-db
  databaseRoleReclaimPolicy: retain
EOF
if kubectl -n "$ns" wait --for=condition=Ready clusters.postgresql.cnpg.io/assay-pg-2 --timeout=900s >/dev/null &&
	kubectl -n "$ns" wait --for=jsonpath='{.status.applied}'=true databaseroles.postgresql.cnpg.io/cell-example-cell-2 --timeout=300s >/dev/null; then
	ok "Cluster assay-pg-2, recovered from the object store, is Ready with its DatabaseRole applied"
	pg_drill_target "$ns/assay-pg-2" "$work" || die "cannot load the server CA for assay-pg-2"
	rows=$(printf 'SELECT count(*) FROM app.data;\n' | kube_value -d "$db" 2>/dev/null || echo "query failed")
	if [ "$rows" = 50 ]; then ok "the recovered cluster holds the 50 test rows"; else bad "the recovered cluster's app.data: $rows"; fi
	canlogin=$(printf "SELECT rolcanlogin FROM pg_roles WHERE rolname = '%s';\n" "$db" | kube_value -d postgres)
	if [ "$canlogin" = f ]; then ok "on the recovered cluster $db is NOLOGIN"; else bad "recovered $db has rolcanlogin=$canlogin"; fi
	# The recovery procedure's reject rule (docs/postgres.md, point-in-time restore, step 2) refuses
	# every client password connection before the server reads the role, so this refusal is the
	# rule's alone and proves nothing about NOLOGIN.
	expect_refusal "$work/cell.pgpass" "$db" hba-reject
	# Step 4 of the same procedure, and only after the catalog check above: the steady-state rule.
	# The server then reaches the role's own LOGIN attribute, and only its NOLOGIN refusal counts.
	if [ "$canlogin" = f ]; then
		own_context
		kubectl -n "$ns" patch clusters.postgresql.cnpg.io assay-pg-2 --type merge \
			-p '{"spec":{"postgresql":{"pg_hba":["hostnossl all all all reject"]}}}' >/dev/null
		hba=""
		for _ in $(seq 1 60); do
			hba=$(printf "SELECT count(*) FILTER (WHERE type = 'host' AND auth_method = 'reject') || ' ' || count(*) FILTER (WHERE type = 'hostnossl' AND auth_method = 'reject') FROM pg_hba_file_rules;\n" | kube_value -d postgres 2>/dev/null || true)
			[ "$hba" != "0 1" ] || break
			sleep 2
		done
		if [ "$hba" = "0 1" ]; then
			# The file is read on reload; give the instance manager's reload a moment.
			sleep 5
			expect_refusal "$work/cell.pgpass" "$db" nologin
		else
			bad "assay-pg-2's pg_hba did not change to the steady-state rule (host reject, hostnossl reject: ${hba:-unreadable})"
		fi
	fi
else
	bad "Cluster assay-pg-2 did not recover, or its DatabaseRole was not applied"
fi

exit "$fail"
