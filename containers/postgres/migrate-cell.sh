#!/usr/bin/env bash
# migrate-cell.sh — move ONE cell from the local server to a CloudNativePG cluster; steps 1-6 of
# docs/postgres.md §"Migrate a cell to the cluster". It never reopens admission: steps 7 and 8 are
# printed for the operator.
#
# The dump is cell-controlled input (restore.sh says why), so the data load never runs as a
# superuser. It runs from this host, through a port-forward made with a SEPARATE kube identity
# (--load-kubeconfig), over a session that authenticates as the one-shot role assay_restore. A trap
# tears assay_restore down on every exit path, NOLOGIN first; VALID UNTIL is the second layer.
set -euo pipefail

PG_PROG=migrate-cell.sh
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
. "$(cd "$(dirname "$0")" && pwd -P)/lib.sh"

usage() {
	cat <<'EOF'
Usage: migrate-cell.sh --cell <name> --kubectl <namespace>/<cluster> --load-kubeconfig <file>
         --target-dsn <dsn> --target-passfile <abs path> --backup-dir <dir>
         [--log <file>] [--deadline-minutes <n>] [--project <p>]

Moves one cell's database from compose project <p> (default assay-postgres) to a CloudNativePG
cluster. Before it runs, the cluster holds the cell's DatabaseRole (login: false) and Database,
both applied, with every extension of the source database declared; the target database is empty.

  --kubectl <ns>/<cluster>  the target. Your own kubeconfig runs the in-pod steps (pods/exec).
  --load-kubeconfig <file>  a kubeconfig that holds only `get` on pods and `create` on
                            pods/portforward in the namespace. The data load's port-forward uses
                            it and nothing else does. Required.
  --target-dsn <dsn>        what the cell will use afterwards, keyword=value form, no password,
                            with dbname and user equal to the cell's database name,
                            sslmode=verify-full and sslrootcert=<abs path of the cluster's CA>.
  --target-passfile <path>  the cell's pgpass file for the cluster: one line, mode 0600 or 0400,
                            the password of the cell's role Secret.
  --backup-dir <dir>        where backup.sh writes the final dump; outside this repository.
  --log <file>              the migration log (default <backup-dir>/migration-<db>-<stamp>.log).
  --deadline-minutes <n>    how long assay_restore stays valid (default 60).

Steps:
  1. check versions, the target objects and extensions; refuses before changing anything;
  2. `cellctl down`, then the source role NOLOGIN; refuses while it can log in or holds a session;
  3. one final backup.sh run: its start time and sha256 are the declared recovery point;
  4. load as assay_restore with pg_restore --role=<cell role> --no-owner --exit-on-error
     --single-transaction, extension entries left out; teardown (1) NOLOGIN (2) terminate
     (3) REASSIGN OWNED + DROP OWNED (4) DROP ROLE; REVOKE ... FROM PUBLIC on the database;
  5. compare the sorted data-only text of the dump with the target's, and the extension lists;
  6. `cellctl set` CELL_DB_DSN and CELL_DB_PASSFILE. The source role stays NOLOGIN and the source
     database is kept.

Needs: docker compose, ASSAY_PG_SECRETS_DIR set, kubectl, psql and pg_restore of the server's
major version, cellctl, python3, awk.
EOF
}

cell="" target="" load_kc="" target_dsn="" target_passfile="" backup_dir="" logfile="" deadline=60
while [ $# -gt 0 ]; do
	case "$1" in
	--cell) cell=${2:?--cell needs a value}; shift 2 ;;
	--kubectl) target=${2:?--kubectl needs a value}; shift 2 ;;
	--load-kubeconfig) load_kc=${2:?--load-kubeconfig needs a value}; shift 2 ;;
	--target-dsn) target_dsn=${2:?--target-dsn needs a value}; shift 2 ;;
	--target-passfile) target_passfile=${2:?--target-passfile needs a value}; shift 2 ;;
	--backup-dir) backup_dir=${2:?--backup-dir needs a value}; shift 2 ;;
	--log) logfile=${2:?--log needs a value}; shift 2 ;;
	--deadline-minutes) deadline=${2:?--deadline-minutes needs a value}; shift 2 ;;
	--project) PG_PROJECT=${2:?--project needs a value}; shift 2 ;;
	-h | --help) usage; exit 0 ;;
	*) usage >&2; die "unknown argument '$1'" 2 ;;
	esac
done

# --- Step 1: every refusal here happens before anything changes ---------------------------------
[ -n "$load_kc" ] ||
	die "--load-kubeconfig is required: the data load never port-forwards with your own kubeconfig" 2
[ -n "$cell" ] && [ -n "$target" ] && [ -n "$target_dsn" ] && [ -n "$target_passfile" ] && [ -n "$backup_dir" ] ||
	{ usage >&2; die "--cell, --kubectl, --target-dsn, --target-passfile and --backup-dir are required" 2; }
[ -f "$load_kc" ] && [ -r "$load_kc" ] || die "--load-kubeconfig '$load_kc' is not a readable file" 2
# It holds a bearer credential, so it gets the same mode rule as the target passfile.
require_secret_mode "$load_kc" "load kubeconfig"
[[ "$deadline" =~ ^[0-9]+$ ]] && [ "$deadline" -ge 1 ] || die "--deadline-minutes '$deadline' is not a positive integer" 2
check_project "$PG_PROJECT"
kube_ref "$target"
db=$(cell_db_name "$cell")
[ -z "${DRY_RUN:-}" ] || die "DRY_RUN is set, so cellctl would only print what it should do — unset it" 2

# The DSN: keyword=value words only, and no password anywhere in it.
case "$target_dsn" in
*\'* | *\"* | *\\* | *://*) die "--target-dsn must be keyword=value words: no URI, quotes or backslashes" 2 ;;
esac
dsn_host="" dsn_port=5432 dsn_db="" dsn_user="" dsn_sslmode="" rootcert=""
set -f
for word in $target_dsn; do
	case "$word" in
	host=*) dsn_host=${word#*=} ;;
	port=*) dsn_port=${word#*=} ;;
	dbname=*) dsn_db=${word#*=} ;;
	user=*) dsn_user=${word#*=} ;;
	sslmode=*) dsn_sslmode=${word#*=} ;;
	sslrootcert=*) rootcert=${word#*=} ;;
	connect_timeout=*) ;;
	*) die "--target-dsn holds a word other than host, port, dbname, user, sslmode, sslrootcert or connect_timeout (a DSN never carries a password)" 2 ;;
	esac
done
set +f
[ -n "$dsn_host" ] || die "--target-dsn names no host" 2
[ "$dsn_db" = "$db" ] && [ "$dsn_user" = "$db" ] || die "--target-dsn must set dbname=$db and user=$db" 2
[ "$dsn_sslmode" = verify-full ] || die "--target-dsn must set sslmode=verify-full" 2
case "$rootcert" in
/*) [ -f "$rootcert" ] && [ -r "$rootcert" ] || die "sslrootcert '$rootcert' is not a readable file" 2 ;;
*) die "--target-dsn must set sslrootcert to the absolute path of the cluster's CA certificate" 2 ;;
esac

case "$target_passfile" in
/*) ;;
*) die "--target-passfile '$target_passfile' is not an absolute path" 2 ;;
esac
need_tools kubectl psql pg_restore python3 cellctl docker awk
require_secret_mode "$target_passfile" "target passfile"
# The check prints a reason, never a field value.
bad=$(awk -F: -v host="$dsn_host" -v port="$dsn_port" -v db="$db" '
	/^[[:space:]]*(#|$)/ { next }
	{
		n++
		if (NF != 5) bad = "a line that is not host:port:database:user:password"
		else if ($1 != host && $1 != "*") bad = "the host field does not match --target-dsn"
		else if ($2 != port && $2 != "*") bad = "the port field does not match --target-dsn"
		else if ($3 != db && $3 != "*") bad = "the database field is not " db
		else if ($4 != db) bad = "the user field is not " db
		else if ($5 == "") bad = "an empty password"
	}
	END {
		if (n != 1) print "it must hold exactly one entry (found " n + 0 ")"
		else if (bad != "") print bad
	}' "$target_passfile")
[ -z "$bad" ] || die "target passfile '$target_passfile': $bad"

need_secrets_dir
scram_selftest
require_running

# Queries into a CELL database run as a superuser, and the cell owns that database (its settings
# included): pin search_path first, and read catalogs only — never a relation or view of the cell.
safe() { printf 'SET search_path = pg_catalog;\n%s\n' "$1"; }
src() { safe "$2" | pg_value -d "$1"; }
tgt() { safe "$2" | kube_value -d "$1"; }

[ "$(src postgres "SELECT count(*) FROM pg_roles WHERE rolname = '$db';")" = 1 ] ||
	die "role $db does not exist on the source server — nothing to migrate"
[ "$(src postgres "SELECT count(*) FROM pg_database WHERE datname = '$db';")" = 1 ] ||
	die "database $db does not exist on the source server — rebuild from canonical sources instead (docs/postgres.md)"

# The target objects, found by spec.name and spec.cluster.name.
roles=$(kubectl -n "$KUBE_NS" get databaseroles.postgresql.cnpg.io -o \
	"jsonpath={range .items[?(@.spec.name==\"$db\")]}{.spec.cluster.name}|{.metadata.name}|{.status.applied}|{.spec.login}{\"\\n\"}{end}" </dev/null) ||
	die "cannot read the DatabaseRole objects in $KUBE_NS"
roles=$(printf '%s\n' "$roles" | awk -F'|' -v c="$KUBE_CLUSTER" '$1 == c')
[ -n "$roles" ] && [ "$(printf '%s\n' "$roles" | grep -c .)" = 1 ] ||
	die "there must be exactly one DatabaseRole for role $db on cluster $KUBE_CLUSTER in $KUBE_NS"
IFS='|' read -r _ role_object role_applied role_login <<<"$roles"
[ "$role_applied" = true ] || die "DatabaseRole $role_object is not applied yet"
[ "$role_login" != true ] ||
	die "DatabaseRole $role_object has login: true — the target must not accept the cell until step 8; set login: false"

dbs=$(kubectl -n "$KUBE_NS" get databases.postgresql.cnpg.io -o \
	"jsonpath={range .items[?(@.spec.name==\"$db\")]}{.spec.cluster.name}|{.metadata.name}|{.status.applied}|{.spec.owner}|{range .spec.extensions[*]}{.name}={.ensure} {end}{\"\\n\"}{end}" </dev/null) ||
	die "cannot read the Database objects in $KUBE_NS"
dbs=$(printf '%s\n' "$dbs" | awk -F'|' -v c="$KUBE_CLUSTER" '$1 == c')
[ -n "$dbs" ] && [ "$(printf '%s\n' "$dbs" | grep -c .)" = 1 ] ||
	die "there must be exactly one Database for $db on cluster $KUBE_CLUSTER in $KUBE_NS"
IFS='|' read -r _ db_object db_applied db_owner declared <<<"$dbs"
[ "$db_applied" = true ] || die "Database $db_object is not applied yet"
[ "$db_owner" = "$db" ] || die "Database $db_object is owned by '$db_owner', not $db"

[ "$(tgt postgres "SELECT rolcanlogin FROM pg_roles WHERE rolname = '$db';")" = f ] ||
	die "role $db on the target can log in, or does not exist — it must exist with NOLOGIN"
[ "$(tgt postgres "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = '$db';")" = "$db" ] ||
	die "database $db on the target does not exist or is not owned by $db"
[ "$(tgt postgres "SELECT count(*) FROM pg_roles WHERE rolname = 'assay_restore';")" = 0 ] ||
	die "role assay_restore already exists on the target: another run, or a failed teardown — refusing"

user_relations="SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname <> 'information_schema' AND n.nspname NOT LIKE 'pg\\_%'
   AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')"
[ "$(tgt "$db" "$user_relations;")" = 0 ] ||
	die "database $db on the target is not empty — a load goes into an empty database only"

src_version=$(src postgres "SELECT current_setting('server_version_num');")
tgt_version=$(tgt postgres "SELECT current_setting('server_version_num');")
[[ "$src_version" =~ ^[0-9]{6}$ ]] && [[ "$tgt_version" =~ ^[0-9]{6}$ ]] ||
	die "could not read both server versions"
[ "$((src_version / 10000))" = "$((tgt_version / 10000))" ] ||
	die "server major versions differ (source $src_version, target $tgt_version) — refusing"
[ "$tgt_version" -ge "$src_version" ] ||
	die "the target's minor version is older than the source's (source $src_version, target $tgt_version) — refusing"
client_major=$(pg_restore --version | sed -n -E 's/^pg_restore \(PostgreSQL\) ([0-9]+).*/\1/p')
[ "$client_major" = "$((src_version / 10000))" ] ||
	die "this host's pg_restore is major '${client_major:-unknown}', the servers are $((src_version / 10000)) — install the matching client"

extensions="SELECT extname || '|' || nspname FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace ORDER BY 1;"
src_exts=$(src "$db" "$extensions")
while IFS='|' read -r ext _; do
	[ -n "$ext" ] || continue
	[[ "$ext" =~ ^[a-z0-9_-]+$ ]] || die "source extension name '$ext' is not [a-z0-9_-]+ — refusing"
	case " $declared " in
	*" $ext= "* | *" $ext=present "*) ;;
	*) die "source extension '$ext' is not declared in Database $db_object spec.extensions — declare it, wait for applied, re-run" ;;
	esac
	[ "$(tgt postgres "SELECT count(*) FROM pg_available_extensions WHERE name = '$ext';")" = 1 ] ||
		die "the target image does not provide source extension '$ext' — refusing"
done <<<"$src_exts"
[ "$(tgt "$db" "$extensions")" = "$src_exts" ] ||
	die "the extensions installed on the target (names and schemas) differ from the source's — make Database $db_object match"

# --- From here on the run changes things: a trap undoes what must never survive ------------------
umask 077
# Until finish is installed below, this trap alone removes the work directory on any exit.
work=""
trap '[ -z "$work" ] || rm -rf -- "$work"' EXIT
work=$(mktemp -d)
run_id="$(date -u +%Y%m%dT%H%M%SZ)-$$"
final_log=$logfile
logfile=${final_log:-$work/log}
: >>"$logfile" || die "cannot write the log '$logfile'"

note() {
	say "$*"
	printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >>"$logfile"
}
fail() {
	note "$1" >&2
	exit "${2:-1}"
}

role_attempted=0 role_created=0 switched=0

teardown() {
	local failed=0
	note "teardown step 1: ALTER ROLE assay_restore NOLOGIN"
	printf 'ALTER ROLE assay_restore NOLOGIN;\n' | kube_super -d postgres ||
		{ note "teardown step 1: ALTER ROLE assay_restore NOLOGIN failed" >&2; failed=1; }
	note "teardown step 2: terminate every session of assay_restore"
	printf "SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE usename = 'assay_restore';\n" | kube_value -d postgres >/dev/null ||
		{ note "teardown step 2: pg_terminate_backend for assay_restore failed" >&2; failed=1; }
	# Before step 3 hands them to $db: the relations the load's own code created as assay_restore,
	# outside SET ROLE. They hold nothing from the dump; step 5 names them and leaves out exactly
	# these. No record, no step 5: it then refuses rather than compare.
	if printf '%s\n' "$PG_LOAD_RESIDUE_SQL" | kube_value -d "$db" >"$work/residue.tmp"; then
		mv "$work/residue.tmp" "$work/residue.list"
	else
		note "teardown: could not record the relations assay_restore owns in $db" >&2
	fi
	note "teardown step 3: in $db, REASSIGN OWNED BY assay_restore TO $db; DROP OWNED BY assay_restore"
	printf 'SET search_path = pg_catalog;\nREASSIGN OWNED BY assay_restore TO "%s";\nDROP OWNED BY assay_restore;\n' "$db" | kube_super -d "$db" ||
		{ note "teardown step 3: REASSIGN OWNED / DROP OWNED BY assay_restore failed" >&2; failed=1; }
	note "teardown step 4: DROP ROLE assay_restore"
	printf 'DROP ROLE assay_restore;\n' | kube_super -d postgres ||
		{ note "teardown step 4: DROP ROLE assay_restore failed" >&2; failed=1; }
	return "$failed"
}

finish() {
	local rc=$? comment
	set +e
	# The creating transaction may have committed even though its client reported a failure.
	if [ "$role_attempted" = 1 ] && [ "$role_created" = 0 ]; then
		if comment=$(printf "SELECT shobj_description(oid, 'pg_authid') FROM pg_roles WHERE rolname = 'assay_restore';\n" | kube_value -d postgres); then
			[ "$comment" != "run $run_id" ] || role_created=1
		else
			note "could-not-check: whether assay_restore was created on the target — check it before anything else (check-isolation.sh --kubectl $target)" >&2
			rc=1
		fi
	fi
	if [ "$role_created" = 1 ]; then
		teardown || rc=1
	fi
	pg_stop_forward
	if [ "$rc" != 0 ]; then
		if [ "$switched" = 1 ]; then
			note "migration of cell '$cell' FAILED after the switch (exit $rc); admission stays closed on both servers" >&2
		else
			note "migration of cell '$cell' FAILED (exit $rc); nothing was switched. The source role stays as step 2 left it; to abort: provision-cell.sh --cell $cell --enable-login, then cellctl up $cell" >&2
		fi
	fi
	[ "$logfile" != "$work/log" ] || say "no log file was written (the run stopped before the backup)" >&2
	rm -rf -- "$work"
	exit "$rc"
}
trap finish EXIT
trap 'exit 130' INT TERM HUP

note "step 1: versions (source $src_version, target $tgt_version), target objects and extensions checked"

# --- Step 2: quiesce admission ------------------------------------------------------------------
note "step 2: stop the cell and set its source role NOLOGIN"
cellctl down "$cell" || fail "cellctl down $cell failed"
"$PG_DIR/provision-cell.sh" --project "$PG_PROJECT" --cell "$cell" --disable-login ||
	fail "could not set the source role NOLOGIN"
[ "$(src postgres "SELECT rolcanlogin FROM pg_roles WHERE rolname = '$db';")" = f ] ||
	fail "role $db on the source can still log in — refusing: nothing may write after the dump"
open=$(src postgres "SELECT count(*) FROM pg_stat_activity WHERE usename = '$db';")
[ "$open" = 0 ] || fail "$open session(s) of role $db are still open on the source — end them and re-run"

# --- Step 3: declare the recovery point ---------------------------------------------------------
note "step 3: final backup"
# Retention is raised so that this run never prunes an earlier recovery point.
out=$("$PG_DIR/backup.sh" --project "$PG_PROJECT" --out "$backup_dir" --keep 100000) ||
	fail "backup.sh failed. If the source cannot be dumped, rebuild from canonical sources with admission paused (docs/postgres.md); this script does not attempt that"
printf '%s\n' "$out"
dir=$(printf '%s\n' "$out" | sed -n -E 's/^backup\.sh: wrote (.*) \([0-9]+ files:.*$/\1/p')
dump="$dir/$db.dump"
[ -n "$dir" ] && [ -f "$dump" ] && [ -f "$dir/manifest" ] || fail "backup.sh wrote no $db.dump"
sum=$(sha256_of "$dump")
grep -q -x -F "sha256 $sum  $db.dump" "$dir/manifest" || fail "the manifest does not match $db.dump"
if [ "$logfile" = "$work/log" ]; then
	logfile="$(dirname "$dir")/migration-$db-$run_id.log"
	cat "$work/log" >>"$logfile" || fail "cannot write the log '$logfile'"
fi
note "declared recovery point: started $(sed -n 's/^started //p' "$dir/manifest"), sha256 $sum, $dump"

# --- Step 4: load, never as a superuser ---------------------------------------------------------
note "step 4: load into $KUBE_NS/$KUBE_CLUSTER as the one-shot role assay_restore"
revoke="REVOKE CONNECT, TEMPORARY ON DATABASE \"$db\" FROM PUBLIC;"
{
	printf '%s\n' "$revoke"
	printf "COMMENT ON DATABASE \"%s\" IS '%s';\n" "$db" "$(cell_comment "$cell")"
} | kube_super -d postgres || fail "REVOKE on $db failed"

pg_restore -l "$dump" >"$work/full.list" || fail "'$dump' is not an archive this host's pg_restore reads"
# The extension entries are left out: the operator created the extensions from the Database object.
awk '!(/^[0-9]+;/ && (($4 == "EXTENSION" && $5 == "-") || ($4 == "COMMENT" && $5 == "-" && $6 == "EXTENSION")))' \
	"$work/full.list" >"$work/load.list"

# The port-forward, with the load identity only. It goes to the primary's pod: forwarding to a
# Service would need `get` on services, which the load identity does not hold.
primary=$(kube_primary) || fail "cannot find the primary of $KUBE_NS/$KUBE_CLUSTER"
load_forward() {
	pg_start_forward "$work/forward.log" "$primary" --kubeconfig "$load_kc" ||
		fail "the port-forward with --load-kubeconfig did not start for $1"
	# TLS still verifies the -rw name on both connections to this primary.
	conn="host=$KUBE_CLUSTER-rw hostaddr=127.0.0.1 port=$pg_forward_port user=assay_restore dbname=$db sslmode=verify-full sslrootcert=$rootcert connect_timeout=10"
}

# The password exists only in a mode-0600 file in $work; the server receives a verifier, in a
# session that logs no statement text. One transaction: the role never exists half-made.
{
	printf '%s-rw:*:%s:assay_restore:' "$KUBE_CLUSTER" "$db"
	random_password
} >"$work/restore.pgpass"
verifier=$(scram_verifier_from_passfile "$work/restore.pgpass")
until=$(printf "SELECT to_char((now() + interval '%s minutes') AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS') || '+00';\n" "$deadline" | kube_value -d postgres) ||
	fail "cannot read the target's clock"
role_attempted=1
{
	printf '%s\n' 'SET log_min_error_statement = panic;'
	printf '%s\n' 'SET log_statement = none;'
	printf '%s\n' 'SET pg_stat_statements.track_utility = off;'
	printf "CREATE ROLE assay_restore LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 1 VALID UNTIL '%s' PASSWORD '%s';\n" "$until" "$verifier"
	printf 'GRANT "%s" TO assay_restore WITH INHERIT FALSE, SET TRUE;\n' "$db"
	printf 'GRANT CONNECT ON DATABASE "%s" TO assay_restore;\n' "$db"
	printf "COMMENT ON ROLE assay_restore IS 'run %s';\n" "$run_id"
} | kube_super --single-transaction -d postgres || fail "creating role assay_restore failed"
unset verifier
role_created=1
note "created one-shot role assay_restore (VALID UNTIL $until; member of $db WITH INHERIT FALSE, SET TRUE)"

# as_restore <client> [args...] — only the passfile's PATH is in the environment.
as_restore() {
	local client=$1
	shift
	libpq_only "$work/restore.pgpass" "$client" --no-password "$@"
}

# Refuse rather than fall back: the session the data loads over is assay_restore, not a superuser.
load_forward psql
who=$(printf 'SELECT session_user || chr(124) || (SELECT rolsuper::text FROM pg_roles WHERE rolname = session_user);\n' |
	as_restore psql -X -q -At -v ON_ERROR_STOP=1 --dbname="$conn") || true
[ "$who" = "assay_restore|false" ] ||
	fail "the data-load session is not a non-superuser assay_restore session (got '${who:-no connection}') — refusing"

load_forward pg_restore
as_restore pg_restore --dbname="$conn" --role="$db" --no-owner --exit-on-error --single-transaction \
	--use-list="$work/load.list" "$dump" ||
	fail "pg_restore into $db failed — the load ran in one transaction, so $db holds no partial data"
note "data loaded into $db as assay_restore (SET ROLE $db)"

pg_stop_forward
torn=0
teardown || torn=1
role_attempted=0 role_created=0
[ "$torn" = 0 ] || fail "the teardown of assay_restore FAILED (the step is named above) — the migration stops here"

# Again after the load: code in the dump ran as the database's owner and could have re-granted.
printf '%s\n' "$revoke" | kube_super -d postgres || fail "REVOKE on $db failed"

# --- Step 5: validate ---------------------------------------------------------------------------
note "step 5: compare the dump with the target"
# The want side only converts the archive to text; the got side reads the target's tables with
# pg_dump, which copies rows out and runs no code of the cell.
kube_pod pg_restore -a -f - <"$dump" | normalize_dump_data >"$work/want.txt" || fail "could not read the dump's data"
[ -f "$work/residue.list" ] || fail "VALIDATION FAILED: no record of the relations the load created as assay_restore"
residue=$(pg_residue_excludes "$work/residue.list") ||
	fail "VALIDATION FAILED: the load created as assay_restore a relation whose name cannot be quoted for pg_dump"
excludes=()
while IFS= read -r arg; do [ -z "$arg" ] || excludes+=("$arg"); done <<<"$residue"
if [ "${#excludes[@]}" != 0 ]; then
	# Cell code in the dump ran during the load and created these after RESET ROLE; teardown step 3
	# handed them to $db. A dump table can never hide here: the want side still holds it.
	note "step 5: left out of the comparison, created during the load by the dump's own code as assay_restore and now owned by $db: $(tr '\n' ' ' <"$work/residue.list")"
fi
kube_pod pg_dump -a --no-password -d "$db" ${excludes[@]+"${excludes[@]}"} </dev/null | normalize_dump_data >"$work/got.txt" ||
	fail "could not dump the target"
if [ ! -s "$work/want.txt" ] || ! cmp -s "$work/want.txt" "$work/got.txt"; then
	# Table names only: row values never reach the console or the log.
	differing=$({ diff "$work/want.txt" "$work/got.txt" || true; } | awk -F'\t' '/^[<>] / && NF > 1 { sub(/^[<>] /, "", $1); print $1 }' | LC_ALL=C sort -u | tr '\n' ';')
	fail "VALIDATION FAILED: the target's data differs from the dump${differing:+ in: $differing}"
fi
[ "$(tgt "$db" "$extensions")" = "$src_exts" ] || fail "VALIDATION FAILED: the extension lists differ"
note "validated: data matches the dump ($(grep -c . "$work/want.txt") sorted data-only lines, every table, a consumer's schema-migration table included; ${#excludes[@]} relation(s) the load created as assay_restore left out); extensions match"

# --- Step 6: switch the cell's endpoint ---------------------------------------------------------
note "step 6: point the cell at the cluster"
cellctl set "$cell" "CELL_DB_DSN=$target_dsn" "CELL_DB_PASSFILE=$target_passfile" ||
	fail "cellctl set failed — check the cell's CELL_DB_DSN and CELL_DB_PASSFILE before anything else"
switched=1
note "switched. The source role stays NOLOGIN and the source database is kept; retiring it is a separate, manual step"

# --- Steps 7 and 8 are the operator's; this script performs neither -----------------------------
tables=$(tgt "$db" "$user_relations AND c.relkind IN ('r', 'p');") || fail "cannot count the target's tables"
if [ "$tables" = 0 ]; then
	note "nothing to reconcile: no consumer schema"
else
	note "NEXT, step 7 (yours): run the consumer's reconcile procedure against the new server, before any reopen"
fi
note "NEXT, step 8 (yours): set login: true on DatabaseRole $role_object in Git, wait for it to apply, then cellctl desk / cellctl up for $cell"
