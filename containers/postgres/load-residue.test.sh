#!/usr/bin/env bash
# load-residue.test.sh — the step-5 comparison against what the load's own code leaves behind.
# It runs brief 26's escalation and persistence probe through migrate-cell.sh's load and teardown
# SQL in ONE disposable local PostgreSQL container (--network none, removed on exit). Nothing here
# reaches a cluster. Without a Docker daemon or the image it reports could-not-check (exit 3).
#
# regression: the 2026-12-15 row-9 rehearsal. Teardown step 3 (REASSIGN OWNED, then DROP OWNED)
# hands the probe's app.escaped, created as assay_restore after RESET ROLE, to the cell, and step 5
# then failed on it as an extra table. The comparison now leaves out exactly the relations
# assay_restore owned before step 3, read from the catalog, and still fails on any other extra
# table and on any dump table.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
source "$here/lib.sh"

image=${ASSAY_PG_TEST_IMAGE:-postgres:18-alpine}
fail() {
	printf 'load-residue.test.sh: %s\n' "$*" >&2
	exit 1
}
docker info >/dev/null 2>&1 || {
	printf 'load-residue.test.sh: the Docker daemon is not reachable — could-not-check, not a pass\n' >&2
	exit 3
}
docker image inspect "$image" >/dev/null 2>&1 || {
	printf 'load-residue.test.sh: image %s is not present locally (this test never pulls) — could-not-check, not a pass\n' "$image" >&2
	exit 3
}

dir="" ctr=""
cleanup() {
	[ -z "$ctr" ] || docker rm -f "$ctr" >/dev/null 2>&1 || true
	[ -z "$dir" ] || rm -rf "$dir"
}
trap cleanup EXIT
dir=$(mktemp -d)
# Trust inside a container with no network: the load's authentication is not under test here.
ctr=$(docker run -d --network none -e POSTGRES_HOST_AUTH_METHOD=trust "$image")
for _ in $(seq 1 60); do
	docker exec "$ctr" pg_isready -q -h 127.0.0.1 -U postgres 2>/dev/null && break
	sleep 1
done
docker exec "$ctr" pg_isready -q -h 127.0.0.1 -U postgres || fail "the container's server did not start"

# sql <user> <db> — psql over TCP inside the container, so the session user is <user>.
sql() {
	docker exec -i "$ctr" psql -X -q -At -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$1" -d "$2"
}

db=cell
sql postgres postgres <<SQL
CREATE ROLE $db LOGIN;
CREATE DATABASE ${db}_src OWNER $db;
CREATE DATABASE $db OWNER $db;
SQL
# The probe as kind-drill.sh plants it, in the source database.
sql "$db" "${db}_src" <<SQL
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
  BEGIN INSERT INTO app.marker VALUES ('probe escaped as ' || current_user); EXCEPTION WHEN OTHERS THEN NULL; END;
  BEGIN EXECUTE format('SET ROLE %I', cell); EXCEPTION WHEN OTHERS THEN NULL; END;
  RETURN true;
END
\$probe\$;
CREATE TABLE app.probed (id int PRIMARY KEY, CONSTRAINT probe CHECK (app.probe()));
INSERT INTO app.probed SELECT generate_series(1, 3);
SQL
docker exec -u postgres "$ctr" pg_dump -Fc -d "${db}_src" -f /tmp/cell.dump

# migrate-cell.sh's one-shot role and load: the same attributes and pg_restore flags.
sql postgres postgres <<SQL
CREATE ROLE assay_restore LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 1;
GRANT "$db" TO assay_restore WITH INHERIT FALSE, SET TRUE;
GRANT CONNECT ON DATABASE "$db" TO assay_restore;
SQL
docker exec "$ctr" pg_restore -h 127.0.0.1 -U assay_restore -d "$db" --role="$db" --no-owner \
	--exit-on-error --single-transaction /tmp/cell.dump

# Teardown steps 1 and 2, the residue record, then step 3, as migrate-cell.sh runs them.
sql postgres postgres <<<"ALTER ROLE assay_restore NOLOGIN;"
printf '%s\n' "$PG_LOAD_RESIDUE_SQL" | sql postgres "$db" >"$dir/residue.list"
printf 'SET search_path = pg_catalog;\nREASSIGN OWNED BY assay_restore TO "%s";\nDROP OWNED BY assay_restore;\n' "$db" | sql postgres "$db"
sql postgres postgres <<<"DROP ROLE assay_restore;"

[ "$(cat "$dir/residue.list")" = '"app"."escaped"' ] ||
	fail "the residue record is not exactly the probe's table: $(tr '\n' ';' <"$dir/residue.list")"
[ "$(sql postgres "$db" <<<"SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = 'app.escaped'::regclass;")" = "$db" ] ||
	fail "app.escaped is not owned by $db after teardown step 3"

excludes=()
while IFS= read -r arg; do excludes+=("$arg"); done < <(pg_residue_excludes "$dir/residue.list")
[ "${#excludes[@]}" = 1 ] || fail "expected one --exclude-table argument, got ${#excludes[@]}"

docker exec "$ctr" pg_restore -a -f - /tmp/cell.dump | normalize_dump_data >"$dir/want.txt"
got() { docker exec -u postgres "$ctr" pg_dump -a --no-password -d "$db" "$@" | normalize_dump_data; }

# Before the fix the comparison read every table, and this is the rehearsal's failure.
got >"$dir/all.txt"
if cmp -s "$dir/want.txt" "$dir/all.txt"; then fail "the target equals the dump even with app.escaped counted"; fi
grep -q -F 'app.escaped (x)	table' "$dir/all.txt" || fail "the full target dump does not show app.escaped"

# The fix: exactly the recorded residue left out, and the data then matches.
got "${excludes[@]}" >"$dir/got.txt"
{ [ -s "$dir/want.txt" ] && cmp -s "$dir/want.txt" "$dir/got.txt"; } ||
	fail "with the recorded residue left out, the target still differs from the dump: $(diff "$dir/want.txt" "$dir/got.txt" | head -n 5 | tr '\n' ';')"

# Control: an extra table the cell itself owns is not residue, and still fails the comparison.
sql "$db" "$db" <<<"CREATE TABLE app.extra (x int);"
got "${excludes[@]}" >"$dir/extra.txt"
if cmp -s "$dir/want.txt" "$dir/extra.txt"; then fail "an extra cell-owned table passed the comparison"; fi
sql "$db" "$db" <<<"DROP TABLE app.extra;"

# Control: a dump table in the residue record cannot hide; the want side still holds it.
printf '%s\n' '"app"."data"' >"$dir/forged.list"
forged=()
while IFS= read -r arg; do forged+=("$arg"); done < <(pg_residue_excludes "$dir/forged.list")
got "${forged[@]}" >"$dir/forged.txt"
if cmp -s "$dir/want.txt" "$dir/forged.txt"; then fail "leaving out a dump table passed the comparison"; fi

# The exclusion builder refuses what it cannot quote, and an unquoted name is never a pattern.
for bad in '!' 'app.escaped' '"app"."esc' '"app"."*"x'; do
	printf '%s\n' "$bad" >"$dir/bad.list"
	if pg_residue_excludes "$dir/bad.list" >/dev/null 2>&1; then fail "pg_residue_excludes accepted: $bad"; fi
done
: >"$dir/empty.list"
[ -z "$(pg_residue_excludes "$dir/empty.list")" ] || fail "an empty residue record produced arguments"

# kind-drill.sh's step-4 check reads app.escaped's owner. Mutation M2's shape, a superuser load
# with --role, must leave it owned by postgres and record no residue. Last: it makes $db SUPERUSER.
sql postgres postgres <<<"CREATE DATABASE ${db}_m2 OWNER $db;"
docker exec "$ctr" pg_restore -h 127.0.0.1 -U postgres -d "${db}_m2" --role="$db" --no-owner \
	--exit-on-error --single-transaction /tmp/cell.dump
[ "$(sql postgres "${db}_m2" <<<"SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = 'app.escaped'::regclass;")" = postgres ] ||
	fail "under a superuser load app.escaped is not owned by postgres"
[ -z "$(printf '%s\n' "$PG_LOAD_RESIDUE_SQL" | sql postgres "${db}_m2")" ] ||
	fail "a superuser load recorded residue"

printf 'load-residue.test.sh: ok (residue recorded, left out exactly; extra cell table and forged dump table still fail; a superuser load leaves app.escaped to postgres)\n'
