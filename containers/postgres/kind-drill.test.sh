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

printf 'kind-drill.test.sh: ok (9 cases)\n'
