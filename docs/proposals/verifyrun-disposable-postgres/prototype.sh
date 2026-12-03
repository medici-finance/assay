#!/bin/bash
# Prototype: a disposable PostgreSQL inside one row's network namespace.
set -eu
S=/opt/sg/statusgen
outer=$(readlink /proc/self/ns/net)
X=$(mktemp -d); chmod 755 $X
echo "container: uid=$(id -u) outer-net=$outer"
(
unshare --user --map-root-user --net $S __verifyrun-netns "$outer" /bin/bash -c '
set -eu
X=$1
echo "row: uid=$(id -u) net=$(readlink /proc/self/ns/net) ifaces=$(ls /sys/class/net | tr "\n" " ")"
d=$(mktemp -d)
pw=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d " \n")
printf "%s\n" "$pw" > $d/pw; chmod 600 $d/pw
unshare --user --map-user=999 --map-group=999 /bin/bash -c "
  set -eu
  echo \"server: uid=\$(id -u) net=\$(readlink /proc/self/ns/net)\"
  initdb -D $d/data -U fixture_admin --pwfile=$d/pw -A scram-sha-256 >/dev/null
  pg_ctl -D $d/data -l $d/log -o \"-c listen_addresses=127.0.0.1 -c port=5432 -k $d\" -w start >/dev/null
"
fpw=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d " \n")
PGPASSWORD=$pw psql -qAt -h 127.0.0.1 -U fixture_admin -d postgres -c "CREATE ROLE fixture_row LOGIN CREATEDB CREATEROLE NOSUPERUSER PASSWORD '"'"'$fpw'"'"'"
hostport=127.0.0.1:5432
dsn="postgresql://fixture_row:$fpw@$hostport/postgres?sslmode=disable"
echo "row: fixture role super|createrole=$(psql -qAt "$dsn" -c "select rolsuper, rolcreaterole from pg_roles where rolname=current_user")"
psql -qAt "$dsn" -c "CREATE DATABASE assay_pg_probe" && echo "row: createdb ok over the URL-form DSN"
touch $X/up
for i in $(seq 1 300); do [ -e $X/probed ] && break; sleep 0.1; done
psql -qAt "$dsn" -c "select 1" >/dev/null && echo "row: server still up after outside probe"
unshare --user --map-user=999 --map-group=999 pg_ctl -D $d/data -m immediate -w stop >/dev/null
rm -rf "$d"
left=$(cat /proc/[0-9]*/comm 2>/dev/null | grep -c "^postgres" || true)
echo "row: teardown left-processes=$left dir-exists=$([ -e "$d" ] && echo yes || echo no)"
' row "$X"
) &
for i in $(seq 1 900); do [ -e $X/up ] && break; sleep 0.1; done; [ -e $X/up ] && echo "container-ns: server reported up" || echo "container-ns: server NOT up (probe invalid)"
if timeout 2 bash -c 'exec 3<>/dev/tcp/127.0.0.1/5432' 2>/dev/null; then echo "container-ns: 127.0.0.1:5432 REACHABLE"; else echo "container-ns: 127.0.0.1:5432 refused"; fi
touch $X/probed
wait
echo "container: after row, postgres processes=$(cat /proc/[0-9]*/comm 2>/dev/null | grep -c "^postgres" || true)"
