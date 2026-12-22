#!/usr/bin/env bash
# kind-drill.test.sh — offline checks of kind-drill.sh's refusals. Fakes stand in for docker, kind,
# kubectl and curl, and the caller's KUBECONFIG is a sentinel file: nothing here reaches a cluster,
# a registry or the Docker daemon. It checks that the drill:
#   - refuses an unknown argument and an unknown mutation;
#   - reports could-not-check, never a pass, without kind or without a Docker daemon;
#   - refuses to go on unless the current context is the kind- context of the cluster it created,
#     alone in its own kubeconfig and served on 127.0.0.1, and then deletes only that cluster;
#   - deletes nothing when its own create failed;
#   - never runs kubectl under the caller's KUBECONFIG;
#   - creates its cluster from the pinned node image, and refuses a release manifest whose sha256
#     is not the pinned one (the control case: the context checks pass and the run reaches it).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
dir=""
trap '[ -z "$dir" ] || rm -rf "$dir"' EXIT
dir=$(mktemp -d)

bin="$dir/bin" log="$dir/calls.log" sentinel="$dir/operator.kubeconfig"
mkdir "$bin" "$dir/home" "$dir/tmp"
printf 'apiVersion: v1\nkind: Config\ncurrent-context: operator-prod\n' >"$sentinel"

# The system tools, linked one by one, so that one of them can be made absent.
for t in bash cat chmod cp date dirname env grep head mkdir mktemp mv rm sed sort tr awk wc sleep \
	cut tail basename python3 tee touch ls id uname readlink; do
	p=$(command -v "$t" 2>/dev/null) || continue
	case "$p" in /*) ln -s "$p" "$bin/$t" ;; esac
done

fake() {
	{
		printf '#!%s\n' "$bin/bash"
		# shellcheck disable=SC2016 # expanded by the fake, not here
		printf '%s\n' 'printf "%s %s | KUBECONFIG=%s\n" "${0##*/}" "$*" "${KUBECONFIG-unset}" >>"$FAKE_LOG"'
		cat
	} >"$bin/$1"
	chmod +x "$bin/$1"
}

fake docker <<'EOF'
case "$1" in
info) exit "${FAKE_DOCKER_INFO_RC:-0}" ;;
esac
exit 97
EOF

fake kind <<'EOF'
case "$1 $2" in
"get clusters") exit 0 ;;
"delete cluster") exit 0 ;;
"create cluster")
	shift 2
	name="" kc=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--name) name=$2; shift 2 ;;
		--kubeconfig) kc=$2; shift 2 ;;
		*) shift ;;
		esac
	done
	[ "${FAKE_KIND_CREATE_RC:-0}" = 0 ] || exit "$FAKE_KIND_CREATE_RC"
	{
		printf 'apiVersion: v1\nkind: Config\ncurrent-context: %s\ncontexts:\n' "${FAKE_CURRENT:-kind-$name}"
		printf -- '- name: kind-%s\n' "$name"
		[ -z "${FAKE_EXTRA_CONTEXT:-}" ] || printf -- '- name: %s\n' "$FAKE_EXTRA_CONTEXT"
		printf 'clusters:\n- server: %s\n' "${FAKE_SERVER:-https://127.0.0.1:40001}"
	} >"$kc"
	;;
*) exit 97 ;;
esac
EOF

fake kubectl <<'EOF'
case "$*" in
"config current-context") sed -n 's/^current-context: //p' "$KUBECONFIG" ;;
"config get-contexts -o name") sed -n 's/^- name: //p' "$KUBECONFIG" ;;
"config view --minify -o jsonpath={.clusters[0].cluster.server}") sed -n 's/^- server: //p' "$KUBECONFIG" ;;
*) exit 97 ;;
esac
EOF

fake curl <<'EOF'
while [ $# -gt 0 ]; do
	case "$1" in
	-o) printf 'not the pinned release\n' >"$2"; shift 2 ;;
	*) shift ;;
	esac
done
EOF

for t in psql pg_restore pg_dump; do fake "$t" <<<'exit 97'; done

out="" rc=0
# run [VAR=value ...] [drill arguments ...]
run() {
	local -a envs=()
	while [ $# -gt 0 ] && [[ "$1" == FAKE_*=* ]]; do
		envs+=("$1")
		shift
	done
	: >"$log"
	rc=0
	out=$(env -i HOME="$dir/home" TMPDIR="$dir/tmp" PATH="$bin" KUBECONFIG="$sentinel" FAKE_LOG="$log" \
		${envs[@]+"${envs[@]}"} "$bin/bash" "$here/kind-drill.sh" "$@" 2>&1) || rc=$?
}
fail() {
	printf 'kind-drill.test.sh: %s\n--- output (exit %s):\n%s\n--- calls:\n' "$1" "$rc" "$out" >&2
	cat "$log" >&2 2>/dev/null || true
	exit 1
}
has() { grep -q -F -- "$1" <<<"$out"; }
# expect <exit> <message> [text...] — fail with the message unless the run exited <exit> and its
# output holds every text.
expect() {
	local code=$1 msg=$2 t
	shift 2
	[ "$rc" = "$code" ] || fail "$msg"
	for t in "$@"; do has "$t" || fail "$msg"; done
}
called() { grep -q -E -- "$1" "$log"; }
# Every case: kubectl never ran under the caller's kubeconfig, and nothing claimed a pass.
common() {
	! grep -q -F "KUBECONFIG=$sentinel" "$log" || fail "$1: a fake ran under the caller's KUBECONFIG"
	! has 'every check passed' || fail "$1: the run claimed a pass"
	! has 'command not found' || fail "$1: the exit path called something undefined"
}
# The cluster the run created, and that it deleted that one and no other.
deleted_own() {
	local made gone
	made=$(sed -n -E 's/^kind create cluster .*--name ([^ ]+).*/\1/p' "$log")
	gone=$(sed -n -E 's/^kind delete cluster .*--name ([^ ]+).*/\1/p' "$log")
	[ -n "$made" ] || fail "$1: no kind create cluster call"
	[ "$gone" = "$made" ] || fail "$1: created '$made' but deleted '${gone:-nothing}'"
}
no_cluster_writes() {
	! called '^kubectl (.* )?(apply|create|delete|patch|exec|label|port-forward|wait|rollout) ' ||
		fail "$1: kubectl changed or reached the cluster after a refusal"
}

run --bogus
expect 2 "an unknown argument was not refused with exit 2" "unknown argument '--bogus'"
common "unknown argument"

run --mutation M9
expect 2 "an unknown mutation was not refused with exit 2" "M9"
common "unknown mutation"

mv "$bin/kind" "$dir/kind.off"
run
mv "$dir/kind.off" "$bin/kind"
expect 3 "without kind the run did not report could-not-check (exit 3)" "could-not-check"
common "no kind"

run FAKE_DOCKER_INFO_RC=1
expect 3 "without a Docker daemon the run did not report could-not-check (exit 3)" "could-not-check"
! called '^kind create' || fail "without a Docker daemon the run still created a cluster"
common "no daemon"

run FAKE_CURRENT=operator-prod
expect 1 "a foreign current context was not refused" "refusing" "operator-prod"
deleted_own "foreign context"
no_cluster_writes "foreign context"
! called '^curl ' || fail "foreign context: the run went on to download"
common "foreign context"

run FAKE_EXTRA_CONTEXT=operator-prod
expect 1 "a second context in the drill's kubeconfig was not refused" "refusing" "operator-prod"
deleted_own "extra context"
no_cluster_writes "extra context"
common "extra context"

run FAKE_SERVER=https://192.0.2.10:6443
expect 1 "an API server off 127.0.0.1 was not refused" "refusing" "192.0.2.10"
deleted_own "remote server"
no_cluster_writes "remote server"
common "remote server"

run FAKE_KIND_CREATE_RC=1
[ "$rc" != 0 ] || fail "a failed kind create exited 0"
! called '^kind delete' || fail "after its own create failed, the run deleted a cluster it did not make"
common "create failed"

# Control: the context checks pass, so the run reaches the first download and refuses its digest.
run
expect 1 "control: the run did not reach and refuse the tampered manifest" "refusing" "sha256"
called '^kind create cluster .*--image kindest/node:v1\.36\.4@sha256:[0-9a-f]{64} ' ||
	fail "control: the cluster was not created from the pinned node image"
called '^curl ' || fail "control: the run never reached the download"
deleted_own "control"
no_cluster_writes "control"
common "control"

# Exercise a real copy like M2 and M4, with no git binary or Docker daemon.
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
. "$here/lib.sh"
scripts=$(pg_copy_mutant "$dir")
for dest in "$dir/backups" "$scripts/../../backups"; do
	out=$(env -i PATH="$bin" ASSAY_PG_SECRETS_DIR="$dir/home" FAKE_LOG="$log" \
		"$bin/bash" "$scripts/backup.sh" --out "$dest" 2>&1) && fail "fake docker accepted a backup"
	if [ "$dest" = "$dir/backups" ]; then
		[ -d "$dest" ] || fail "the mutant refused its external backup directory"
	else
		has 'inside the repository working tree' || fail "the mutant lost its in-tree dump guard"
	fi
done

# Ready can precede operator role reconciliation. Stub the SQL result, never the wait.
(
	kube_value() {
		grep -q "streaming_replica.*cnpg_metrics_exporter" || exit 1
		if [ -e "$dir/polled" ]; then echo 2; else touch "$dir/polled"; echo 1; fi
	}
	sleep() { :; }
	pg_wait_operator_roles || fail "the drill did not wait for the second role"
	kube_value() { cat >/dev/null; echo 1; }
	if pg_wait_operator_roles; then fail "one role sufficed for hardening"; fi
)

# The two CNPG Clusters issue independent CAs. Exercise the same target
# selection used for migration, admission and recovery without a live cluster.
(
	kubectl() {
		[ "$1 $2 $3 $4" = "-n demo get secret" ] && [ "$6" = -o ] &&
			[ "$7" = 'jsonpath={.data.ca\.crt}' ] || return 97
		case "$5" in
		assay-pg-ca) printf 'Zmlyc3Q=' ;;
		assay-pg-2-ca) printf 'c2Vjb25k' ;;
		empty-ca) return 0 ;;
		*) return 1 ;;
		esac
	}
	libpq_only() { cat >/dev/null; printf '%s\n' "$@"; }
	for cluster in assay-pg assay-pg-2; do
		pg_drill_target "demo/$cluster" "$dir" || fail "failed to select $cluster"
		probe=$(pg_forward_port=23000 pg_drill_login fake cell cell) || fail "no probe for $cluster"
		grep -Fxq -- "--dbname=host=$cluster-rw sslmode=verify-full sslrootcert=$dir/$cluster-ca.crt hostaddr=127.0.0.1 port=23000 user=cell dbname=cell connect_timeout=10" <<<"$probe" ||
			fail "probe target and CA differ for $cluster"
	done
	[ "$(cat "$dir/assay-pg-ca.crt")" = first ] && [ "$(cat "$dir/assay-pg-2-ca.crt")" = second ] ||
		fail "recovery reused or overwrote the primary CA"
	for cluster in empty missing; do
		if pg_drill_target "demo/$cluster" "$dir" 2>/dev/null; then fail "accepted $cluster CA"; fi
		[ -z "$pg_drill_tls" ] || fail "failed selection retained prior TLS settings"
	done
)

# A stale bind line from a previous client must never select its dead port. Start
# two different forwards under the same restricted identity and reap both.
fake kubectl <<'EOF'
case "$*" in
"--kubeconfig load -n demo port-forward --address 127.0.0.1 pod/primary :5432")
	exec python3 -I - "$FAKE_PORT" "$FAKE_LOG" <<'PY'
import signal, sys, time
def stop(*_):
    with open(sys.argv[2], 'a') as log:
        log.write("stopped " + sys.argv[1] + "\n")
    sys.exit(0)
signal.signal(signal.SIGTERM, stop)
print("Forwarding from 127.0.0.1:" + sys.argv[1] + " -> 5432", flush=True)
time.sleep(4)
PY
	;;
"-n demo port-forward --address 127.0.0.1 pod/denied :5432")
	echo 'error: Forbidden by example.invalid/private' >&2
	exit 1 ;;
*) exit 97 ;;
esac
EOF
(
	export PATH="$bin" FAKE_LOG="$log" KUBE_NS=demo
	trap pg_stop_forward EXIT
	for port in 23001 23002; do
		export FAKE_PORT="$port"
		pg_start_forward "$dir/forward.log" primary --kubeconfig load || fail "forward failed"
		[ "$pg_forward_port" = "$port" ] || fail "forward reused an old bind"
		prev=$pg_forward_pid
		pg_stop_forward
		called "^stopped $port$" || fail "cleanup waited for natural exit instead of terminating $port"
		if kill -0 "$prev" 2>/dev/null; then fail "forward survived cleanup"; fi
	done
	# Hold back the bind line until the first poll sleeps, then let the
	# fake exit before the next poll. No timing assumptions about kubectl.
	kubectl() {
		while [ ! -f "$dir/release" ]; do command sleep 0.02; done
		printf 'Forwarding from 127.0.0.1:23003 -> 5432\n'
	}
	sleep() { touch "$dir/release"; wait "$pg_forward_pid"; }
	if pg_start_forward "$dir/forward.log" primary 2>"$dir/dead"; then fail "dead bind counted as ready"; fi
	[ "$(cat "$dir/dead")" = "port-forward: process exited" ] || fail "lost early exit diagnosis"
)
(
	export PATH="$bin" FAKE_LOG="$log" KUBE_NS=demo
	trap pg_stop_forward EXIT
	if pg_start_forward "$dir/forward.log" denied 2>"$dir/diagnosis"; then fail "denied forward succeeded"; fi
	[ "$(cat "$dir/diagnosis")" = "port-forward: permission denied" ] ||
		fail "missing or unredacted forward diagnosis"
)

# Neither a transport failure, a bad test password, nor a different role proves NOLOGIN.
for msg in 'Connection refused' 'certificate verify failed' 'password retrieved from file' \
	'FATAL:  password authentication failed for user "cell"' 'FATAL:  role "other" is not permitted to log in'; do
	if pg_login_rejected cell nologin "$msg"; then fail "false refusal: $msg"; fi
done
pg_login_rejected cell nologin 'psql: error: FATAL:  role "cell" is not permitted to log in' || fail "missed NOLOGIN"
pg_login_rejected assay_restore dropped 'FATAL:  password authentication failed for user "assay_restore"' || fail "missed dropped role"
hba='FATAL:  pg_hba.conf rejects connection for host "127.0.0.1", user "cell", database "cell", SSL encryption'
nologin='psql: error: FATAL:  role "cell" is not permitted to log in'
pg_login_rejected cell hba-reject "$hba" || fail "missed the pg_hba reject rule's refusal"
if pg_login_rejected cell hba-reject 'Connection refused' || pg_login_rejected assay_restore dropped 'Connection refused'; then
	fail "transport failure counted as a login refusal"
fi
# regression: the 2026-12-15 rehearsal. The recovered cluster's check accepted either refusal, and
# under its reject-all rule the server never reaches the role's LOGIN attribute, so the check did
# not isolate NOLOGIN. No reason the drill uses may accept two causes.
while IFS= read -r reason; do
	if pg_login_rejected cell "$reason" "$hba" && pg_login_rejected cell "$reason" "$nologin"; then
		fail "refusal reason '$reason' accepts both a pg_hba reject and NOLOGIN"
	fi
done < <(sed -n -E 's/.*expect_refusal "[^"]*" "?[$a-z_]+"? ([a-z-]+)$/\1/p' "$here/kind-drill.sh" | sort -u)
# The recovered cluster's NOLOGIN claim is checked with nologin, after its reject-rule check.
# shellcheck disable=SC2016 # the drill's literal text
awk '/expect_refusal "\$work\/cell\.pgpass" "\$db" hba-reject$/ { seen = 1 }
	seen && /expect_refusal "\$work\/cell\.pgpass" "\$db" nologin$/ { found = 1 }
	END { exit !found }' "$here/kind-drill.sh" ||
	fail "kind-drill.sh has no NOLOGIN check on the recovered cluster"

printf 'kind-drill.test.sh: ok (9 preflight cases and 6 rehearsal regressions)\n'
