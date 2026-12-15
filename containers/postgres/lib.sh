# shellcheck shell=bash
# lib.sh — shared helpers for the containers/postgres scripts (docs/postgres.md). Sourced, never
# run. Every helper refuses rather than guesses, and none puts a password on an argv or in an
# environment variable: secrets travel on stdin and in mode-0600 files only.

PG_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
PG_COMPOSE_FILE="$PG_DIR/compose.yaml"
PG_SCRAM="$PG_DIR/scram-verifier.py"
# The operator's compose project. Every script takes --project to point elsewhere (the drill
# always does); nothing here ever starts or stops a project except drill.sh's own.
PG_PROJECT=assay-postgres
PG_PROG=${PG_PROG:-postgres}

die() {
	printf '%s: %s\n' "$PG_PROG" "$1" >&2
	exit "${2:-1}"
}

say() {
	printf '%s: %s\n' "$PG_PROG" "$*"
}

# need_tools: refuse when a client tool the script relies on is missing.
need_tools() {
	local t
	for t in "$@"; do
		command -v "$t" >/dev/null 2>&1 || die "'$t' not found on PATH — install it first"
	done
}

# need_secrets_dir: compose resolves the file (exec included) only with ASSAY_PG_SECRETS_DIR set.
need_secrets_dir() {
	[ -n "${ASSAY_PG_SECRETS_DIR:-}" ] ||
		die "ASSAY_PG_SECRETS_DIR is unset — set it to the directory holding superuser.password, as for 'docker compose up' (docs/postgres.md)"
}

check_project() {
	[[ "$1" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || die "--project '$1' is not a compose project name ([a-z0-9][a-z0-9_-]*)"
}

pg_compose() {
	docker compose -p "$PG_PROJECT" -f "$PG_COMPOSE_FILE" "$@"
}

# pg_super [psql args...] — a superuser psql INSIDE the container, over its local socket as the OS
# user postgres (peer authentication; compose.yaml's initdb arguments). SQL arrives on stdin.
pg_super() {
	pg_compose exec -T -u postgres postgres psql -X -q --no-password -v ON_ERROR_STOP=1 "$@"
}

# pg_value [psql args...] — one unaligned, tuples-only result from SQL on stdin.
pg_value() {
	pg_super -At "$@"
}

# require_running: the server is up and answering. Never starts it.
require_running() {
	printf 'SELECT 1;\n' | pg_value -d postgres >/dev/null 2>&1 ||
		die "cannot reach the server of compose project '$PG_PROJECT' — start it first (docs/postgres.md §Start and stop)"
}

# cell_db_name <cell> — the database and role name for a cell, or a refusal: `cell_` plus the cell
# name lowercased, with each '-', '/' and '.' replaced by '_'.
cell_db_name() {
	local cell=$1 mapped
	[[ "$cell" =~ ^[A-Za-z0-9][A-Za-z0-9._/-]*$ ]] ||
		die "cell name '$cell' is outside ^[A-Za-z0-9][A-Za-z0-9._/-]*\$"
	mapped=$(printf '%s' "$cell" | LC_ALL=C tr '[:upper:]' '[:lower:]' | tr -- '-/.' '___')
	mapped="cell_$mapped"
	[ "${#mapped}" -le 63 ] ||
		die "cell name '$cell' maps to '$mapped', ${#mapped} bytes — over PostgreSQL's 63-byte identifier limit"
	printf '%s\n' "$mapped"
}

# cell_comment <cell> — what COMMENT ON DATABASE records for a cell database; the collision check
# compares against it.
cell_comment() {
	printf 'assay cell: %s\n' "$1"
}

# file_mode <path> — the permission bits in octal (GNU stat, then BSD stat).
file_mode() {
	stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1"
}

# require_secret_mode <path> <what> — a regular file at mode 0600 or 0400.
require_secret_mode() {
	local m
	[ -f "$1" ] || die "$2 '$1' is not a regular file"
	m=$(file_mode "$1") || die "cannot read the mode of $2 '$1'"
	case "$m" in
	600 | 400) ;;
	*) die "$2 '$1' has mode $m — it must be 0600 or 0400" ;;
	esac
}

# sha256_of <file> — the hex digest alone.
sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

# scram_selftest: the client-side verifier must reproduce the RFC 7677 vector before any
# password is hashed with it. There is no fallback to sending plaintext.
scram_selftest() {
	need_tools python3
	python3 -I "$PG_SCRAM" selftest ||
		die "the SCRAM-SHA-256 verifier failed its RFC 7677 self-test — refusing (no plaintext fallback)"
}

# scram_verifier_from_passfile <pgpass file> — the verifier for the password on the file's one
# line, computed on this host. The password goes file -> awk -> python on pipes only.
scram_verifier_from_passfile() {
	local v
	v=$(awk -F: '!/^[[:space:]]*#/ && NF == 5 { print $5 }' "$1" | python3 -I "$PG_SCRAM") ||
		die "could not compute a SCRAM verifier from '$1' — refusing (no plaintext fallback)"
	[[ "$v" =~ ^SCRAM-SHA-256\$[0-9]+:[A-Za-z0-9+/=]+\$[A-Za-z0-9+/=]+:[A-Za-z0-9+/=]+$ ]] ||
		die "the computed verifier is not in SCRAM-SHA-256 form — refusing (no plaintext fallback)"
	printf '%s\n' "$v"
}

# random_password — 32 random bytes, base64url without padding (43 characters of [A-Za-z0-9_-]).
# Written straight to stdout for a pipe or a mode-0600 file; never an argument.
random_password() {
	head -c 32 /dev/urandom | base64 | tr -d '\n=' | tr '+/' '-_'
	printf '\n'
}

# into_container <path in container> — copy stdin to a mode-0600 file inside the container, as
# the OS user postgres. Only the path is an argument; the content travels on stdin.
into_container() {
	# shellcheck disable=SC2016 # $1 is expanded by the container's sh, on purpose.
	pg_compose exec -T -u postgres postgres sh -c 'umask 077 && cat > "$1"' sh "$1"
}

# container_tmpdir <prefix> — a fresh mktemp -d directory inside the container, owned by postgres.
container_tmpdir() {
	local d
	d=$(pg_compose exec -T -u postgres postgres mktemp -d "/tmp/$1.XXXXXXXX" | tr -d '\r')
	[[ "$d" =~ ^/tmp/[a-z-]+\.[A-Za-z0-9]+$ ]] || die "could not create a temporary directory in the container"
	printf '%s\n' "$d"
}

# --- CloudNativePG (--kubectl) ------------------------------------------------------------------
# The cluster counterparts of pg_super/pg_value: a superuser psql INSIDE the current primary's
# pod, over its local socket, with the caller's own kubeconfig (it needs pods/exec).

# kube_ref <namespace>/<cluster> — sets KUBE_NS and KUBE_CLUSTER, or refuses.
kube_ref() {
	local re='^[a-z0-9]([a-z0-9-]*[a-z0-9])?/[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
	[[ "$1" =~ $re ]] || die "'$1' is not <namespace>/<cluster>" 2
	KUBE_NS=${1%%/*}
	KUBE_CLUSTER=${1#*/}
}

# pg_drill_target <namespace/cluster> <private work directory>. Each CNPG
# Cluster in the drill has its own default server CA. Select the service
# name and its trust anchor together, including after recovery.
pg_drill_target() {
	local cert
	pg_drill_tls=""
	kube_ref "$1"
	cert="$2/$KUBE_CLUSTER-ca.crt"
	kubectl -n "$KUBE_NS" get secret "$KUBE_CLUSTER-ca" -o 'jsonpath={.data.ca\.crt}' </dev/null |
		python3 -I -c 'import base64, sys; sys.stdout.buffer.write(base64.b64decode(sys.stdin.read(), validate=True))' >"$cert" ||
		return 1
	[ -s "$cert" ] || return 1
	pg_drill_tls="host=$KUBE_CLUSTER-rw sslmode=verify-full sslrootcert=$cert"
}

# kube_primary — the pod the Cluster names as its current primary. It returns non-zero rather than
# dying, so a caller in a teardown can name the step that failed.
kube_primary() {
	local pod
	pod=$(kubectl -n "$KUBE_NS" get clusters.postgresql.cnpg.io "$KUBE_CLUSTER" \
		-o 'jsonpath={.status.currentPrimary}' </dev/null) || return 1
	[[ "$pod" =~ ^[a-z0-9][a-z0-9-]*$ ]] || return 1
	printf '%s\n' "$pod"
}

# kube_pod <command...> — run a command in the primary's postgres container; stdin passes through.
kube_pod() {
	local pod
	pod=$(kube_primary) || {
		say "cannot find the primary of $KUBE_NS/$KUBE_CLUSTER" >&2
		return 1
	}
	kubectl -n "$KUBE_NS" exec -i "$pod" -c postgres -- "$@"
}

kube_super() {
	kube_pod psql -X -q --no-password -v ON_ERROR_STOP=1 "$@"
}

kube_value() {
	kube_super -At "$@"
}

# CNPG reports Ready before it has necessarily provisioned both grantees in
# cnpg-harden.sql. Poll the prerequisite, never retry partially executed DDL.
pg_wait_operator_roles() {
	local n count
	for ((n=0; n<60; n++)); do
		count=$(printf "%s\n" "SELECT count(*) FROM pg_roles WHERE rolname IN ('streaming_replica', 'cnpg_metrics_exporter');" |
			kube_value -d postgres) || return 1
		[ "$count" != 2 ] || return 0
		sleep 2
	done
	return 1
}

# One foreground client per forward. A previous client's disconnect can close
# kubectl's stream. Never retry a restore or recycle its port for a later probe.
pg_forward_pid="" pg_forward_port=""
pg_stop_forward() {
	if [ -n "$pg_forward_pid" ]; then
		kill "$pg_forward_pid" 2>/dev/null || true
		wait "$pg_forward_pid" 2>/dev/null || true
		pg_forward_pid=""
	fi
	pg_forward_port=""
}

# pg_start_forward <log> <pod> [kubectl global flags...]. Call in the parent
# shell, whose EXIT trap owns the child. Never print the kubeconfig or raw log.
pg_start_forward() {
	local log=$1 pod=$2 n reason="timed out waiting for bind"
	shift 2
	pg_stop_forward
	: >"$log" || return 1
	kubectl "$@" -n "$KUBE_NS" port-forward --address 127.0.0.1 "pod/$pod" :5432 \
		</dev/null >>"$log" 2>&1 &
	pg_forward_pid=$!
	for ((n=0; n<60; n++)); do
		pg_forward_port=$(sed -n -E 's/^Forwarding from 127\.0\.0\.1:([0-9]+) -> 5432$/\1/p' "$log" | head -n 1)
		kill -0 "$pg_forward_pid" 2>/dev/null || { reason="process exited"; break; }
		[ -z "$pg_forward_port" ] || return 0
		sleep 0.5
	done
	pg_stop_forward
	# Only fixed categories can reach stderr. Logs may include the API
	# address, local paths or credential-plugin output.
	if grep -Eiq 'forbidden|unauthorized' "$log"; then
		reason="permission denied"
	elif grep -Fiq 'connection refused' "$log"; then
		reason="connection refused"
	fi
	printf 'port-forward: %s\n' "$reason" >&2
	return 1
}

# pg_drill_login <passfile> <user> <db> — current_user over TLS verify-full through the forward.
pg_drill_login() {
	[ -n "$pg_drill_tls" ] || return 1
	printf 'SELECT current_user;\n' | libpq_only "$1" psql -X -q -At -v ON_ERROR_STOP=1 --no-password \
		--dbname="$pg_drill_tls hostaddr=127.0.0.1 port=$pg_forward_port user=$2 dbname=$3 connect_timeout=10"
}

# Match PostgreSQL's own refusal for the tested role, one cause per reason: a refusal that two
# causes could produce proves neither. pg_hba is checked before the role's attributes, so under a
# reject rule only hba-reject can match, and it says nothing about LOGIN. Never count transport
# errors as proof.
pg_login_rejected() {
	local role=$1 reason=$2 detail=$3
	case "$reason" in
	dropped) [[ "$detail" =~ FATAL:[[:space:]]+"password authentication failed for user \"$role\"" ]] ;;
	nologin) [[ "$detail" =~ FATAL:[[:space:]]+"role \"$role\" is not permitted to log in" ]] ;;
	hba-reject) [[ "$detail" =~ FATAL:[[:space:]]+"pg_hba.conf rejects connection for host ".*", user \"$role\", database \"$role\"," ]] ;;
	*) return 1 ;;
	esac
}

# Preserve the repository layout used by backup.sh's non-git root fallback.
# The drill's backup directory is a sibling of this disposable repository.
pg_copy_mutant() {
	local scripts="$1/mutant/containers/postgres"
	mkdir -p "$scripts" && cp -R "$PG_DIR/." "$scripts/" || return 1
	printf '%s\n' "$scripts"
}


# libpq_only <passfile> <client> [args...] — run a libpq client on this host with every inherited
# PG* variable dropped, so the one setting it takes from the environment is the passfile's path:
# no inherited password, service file, host address or session option reaches the connection.
libpq_only() {
	local passfile=$1
	shift
	(
		for v in $(compgen -e PG); do unset "$v"; done
		PGPASSFILE=$passfile exec "$@"
	)
}

# The relations a load's own code created as assay_restore, outside SET ROLE, one per line as a
# pg_dump pattern with both parts double-quoted, so that no character in a name is a wildcard. Run
# it in the loaded database after teardown steps 1 and 2 and before step 3, which hands these
# relations to the cell role. A name with a control character prints as '!', which
# pg_residue_excludes refuses.
# shellcheck disable=SC2034 # used by migrate-cell.sh and load-residue.test.sh
PG_LOAD_RESIDUE_SQL="SET search_path = pg_catalog;
SELECT CASE WHEN n.nspname ~ '[[:cntrl:]]' OR c.relname ~ '[[:cntrl:]]' THEN '!'
  ELSE '\"' || replace(n.nspname, '\"', '\"\"') || '\".\"' || replace(c.relname, '\"', '\"\"') || '\"' END
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace JOIN pg_roles r ON r.oid = c.relowner
 WHERE r.rolname = 'assay_restore' AND c.relkind IN ('r', 'p', 'S', 'm', 'f')
 ORDER BY 1;"

# pg_residue_excludes <file> — one --exclude-table argument per line of a PG_LOAD_RESIDUE_SQL
# record. It refuses (exit 1, no output) any line that is not exactly two double-quoted parts.
pg_residue_excludes() {
	local line excl=()
	while IFS= read -r line || [ -n "$line" ]; do
		[[ "$line" =~ ^\"([^\"]|\"\")+\"\.\"([^\"]|\"\")+\"$ ]] || return 1
		excl+=("--exclude-table=$line")
	done <"$1"
	[ "${#excl[@]}" = 0 ] || printf '%s\n' "${excl[@]}"
}

# Compare data-only pg_dump and pg_restore output independently of row order.
# A COPY header records the table and columns even when there are zero rows.
normalize_dump_data() {
	LC_ALL=C awk '
		in_copy {
			if ($0 == "\\.") in_copy = 0
			else print table "\trow\t" $0
			next
		}
		/^COPY .* FROM stdin;$/ {
			table = $0
			sub(/^COPY /, "", table)
			sub(/ FROM stdin;$/, "", table)
			print table "\ttable"
			in_copy = 1
			next
		}
		/^--/ || /^\\restrict / || /^\\unrestrict / || /^$/ { next }
		{ print }
	' | LC_ALL=C sort
}
