#!/bin/bash -p
# shellcheck shell=bash
# witness.sh: the one fixed entrypoint of the witness Job, for its init container `seed` and its
# container `witness`. Baked into the verify-runner image at /usr/local/bin/witness.sh,
# root-owned and mode 0755. Neither container sets a command: each one's args are this path and
# a mode word, plus explicit proof/source/delivery flags for a brief run only.
#
#   witness.sh seed              init container: copy the clone from /cache/clone into /work/checkout
#   witness.sh seed-probe        init container of the probe variant: an empty /work
#   witness.sh <stream>/<NN>     the whole run of the one brief /work/checkout/docs/streams/<stream>/
#                                brief-<NN>-<slug>.md (exactly one such regular file, else exit 2)
#   witness.sh probe             the probe measurements
#
# A brief run may add --source-proof --sha=<40hex>, with independent optional
# --delivery-sha=<40hex> and --delivery-base-sha=<40hex>. Seed/probe modes accept no flags.
# Missing, duplicate, unknown or malformed arguments print usage and exit 2
# before it reads or writes anything.
#
# A run is the container half of statusgen's verification bracket. The host opens the bracket
# (`statusgen verifyrun --open-bracket`) and hands its receipt in, with the digest of the image
# this container runs, as two read-only files under /run/verify-admission: receipt.json and
# image-digest. Without both, or with a digest that is not sha256:<64 hex>, the run exits 2 and
# no row runs. statusgen itself then refuses any mounted tree that does not digest to the
# receipt's tree. The witness it writes is printed on the last line of the log, base64 on one
# line after `vr-witness `, for the host to close the bracket with. A witness path that already
# exists exits 2 before any row runs, and a file is handed off only when statusgen's last line
# of output reports writing it. That check is not proof of authorship: rows run as this same
# user, so a process a row leaves running can still write to that path, or to statusgen's
# output, after statusgen reports. What binds the witness is the host's --close-bracket check.
#
# bash -p (privileged mode): the shell reads no BASH_ENV or ENV startup file and imports no
# function from the environment. It still passes both on to the processes it starts, so every
# child that runs a shell or a row starts through scrubbed (below), with an allow-listed
# environment only. What the allow-list keeps, PATH among it, rests on the Job's env allowlist.
#
# The run enters the empty network namespace as ONE process tree: this script records its own
# namespace id, then runs
#   unshare --user --map-root-user --net statusgen __verifyrun-netns <outer-id> \
#     statusgen verifyrun --sandbox container-netns --brief <path> --root /work/checkout \
#       --admission-receipt <receipt> --container-image-digest <digest> --witness <file> \
#       --service-lane witness-job
# The last flag selects the disposable-PostgreSQL lane (verifyrun-services/03): a row tagged
# service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN gets its own server inside this one
# namespace, after the helper has approved it. No other caller passes it.
# statusgen's own helper raises lo inside the new namespace (a new namespace starts with lo
# DOWN) and proves lo is up, no other interface is up and the namespace differs from <outer-id>,
# and only then execs verifyrun. Every boundary failure is terminal: there is no unsandboxed
# retry and no lo-less retry, and no row command runs before the helper has approved.
set -u

usage() {
  printf 'usage: witness.sh seed | seed-probe | probe | <stream>/<NN> [--source-proof --sha=<40hex> [--delivery-sha=<40hex>] [--delivery-base-sha=<40hex>]]\n' >&2
  exit 2
}
die() { printf 'witness: %s\n' "$*" >&2; exit 2; }

# The argument list is checked before anything is read or written.
KEY_RE='^[a-z0-9-]+/[0-9]{2,}$'
[ $# -ge 1 ] || usage
KEY=$1
shift
SOURCE_PROOF=0
SOURCE_SHA=
DELIVERY_SHA=
DELIVERY_BASE=
while [ $# -gt 0 ]; do
  case $1 in
    --source-proof) [ "$SOURCE_PROOF" = 0 ] || usage; SOURCE_PROOF=1 ;;
    --sha=*) [ -z "$SOURCE_SHA" ] || usage; SOURCE_SHA=${1#*=}; [[ $SOURCE_SHA =~ ^[0-9a-f]{40}$ ]] || usage ;;
    --delivery-sha=*) [ -z "$DELIVERY_SHA" ] || usage; DELIVERY_SHA=${1#*=}; [[ $DELIVERY_SHA =~ ^[0-9a-f]{40}$ ]] || usage ;;
    --delivery-base-sha=*) [ -z "$DELIVERY_BASE" ] || usage; DELIVERY_BASE=${1#*=}; [[ $DELIVERY_BASE =~ ^[0-9a-f]{40}$ ]] || usage ;;
    *) usage ;;
  esac
  shift
done
case $KEY in
  seed|seed-probe|probe) [ "$SOURCE_PROOF$SOURCE_SHA$DELIVERY_SHA$DELIVERY_BASE" = 0 ] || usage ;;
  *) [[ $KEY =~ $KEY_RE ]] || usage ;;
esac
if [ "$SOURCE_PROOF" = 1 ]; then
  [ -n "$SOURCE_SHA" ] || usage
else
  [ -z "$SOURCE_SHA$DELIVERY_SHA$DELIVERY_BASE" ] || usage
fi
# Delivery coordinates are exclusively explicit argv, never inherited row context.
unset ASSAY_DELIVERY_SHA ASSAY_DELIVERY_BASE_SHA
set -- "$KEY"

# CHILD_ENV_NAMES: the only variables a process this script starts receives, each only when this
# shell has it. They are the names statusgen keeps for an admitted run's rows
# (admittedRowPassNames without the Windows ones, and LC_*), plus HOME and TMPDIR, the two
# delivery coordinates set from argv, and the replay path statusgen checks before a row sees it.
# A URL-valued one that carries '@' (a login) is not passed. Everything else stays in this shell
# at most: BASH_ENV, ENV, the loader variables, the VR_* hooks and any other name the caller set.
# TestWitnessEnvAllowList keeps this list inside statusgen's.
CHILD_ENV_NAMES=(PATH HOME TMPDIR USER LOGNAME SHELL LANG LANGUAGE TERM COLORTERM NO_COLOR TZ
  COLUMNS LINES CI GOROOT GOPATH GOCACHE GOMODCACHE GOFLAGS GOTOOLCHAIN GOPROXY GOSUMDB
  GONOSUMDB GONOPROXY GOPRIVATE GOINSECURE GOVCS GODEBUG GOEXPERIMENT GOOS GOARCH GOAMD64 GOARM
  GOARM64 GO386 GOWORK GOTMPDIR GOMAXPROCS GOGC GOMEMLIMIT GOTRACEBACK GORACE GOCOVERDIR
  GOFIPS140 CGO_ENABLED CC CXX HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY SSL_CERT_FILE
  SSL_CERT_DIR ASSAY_DELIVERY_SHA ASSAY_DELIVERY_BASE_SHA ASSAY_COHORT_REPLAY)
CHILD_ENV_LIST=" ${CHILD_ENV_NAMES[*]} "
CHILD_ENV_URLS=' HTTP_PROXY HTTPS_PROXY ALL_PROXY GOPROXY GOSUMDB '

# child_env_ok <name>: whether <name> may reach a child.
child_env_ok() {
  case $1 in
    LC_*) [[ $1 =~ ^LC_[A-Za-z0-9_]+$ ]] || return 1 ;;
    *) [[ $CHILD_ENV_LIST == *" $1 "* ]] || return 1 ;;
  esac
  ! [[ $CHILD_ENV_URLS == *" $1 "* && ${!1} == *@* ]]
}

# Every other exported name stops being exported here, so no process this script starts, a
# shell or not, inherits it; this shell keeps reading the values it needs.
while IFS= read -r n; do
  # shellcheck disable=SC2163 # unexports the variable that $n names
  child_env_ok "$n" || export -n "$n"
done < <(compgen -e)
unset n

# scrubbed <command...>: <command> with an empty environment plus the allow-listed variables.
# bash -p keeps the caller's startup settings out of this shell only, and a variable whose name
# is no identifier (an exported function, BASH_FUNC_<name>%%) can be neither unset nor
# unexported here: bash passes it on to every process it starts, and a bash among them imports
# it. env -i is what leaves it behind, so every child that runs a shell or a row starts here.
scrubbed() {
  local n keep=()
  while IFS= read -r n; do
    child_env_ok "$n" && keep+=("$n=${!n}")
  done < <(compgen -e)
  env -i ${keep[@]+"${keep[@]}"} "$@"
}

# VR_CACHE_DIR, VR_WORK_DIR, VR_ADMISSION_DIR and VR_SCRATCH_DIR are test hooks; the Job's env
# allowlist never sets them
CACHE=${VR_CACHE_DIR:-/cache}
# The volume root belongs to kubelet. Seed owns the checkout within it.
WORK=${VR_WORK_DIR:-/work/checkout}
ADMIT=${VR_ADMISSION_DIR:-/run/verify-admission}
SCRATCH=${VR_SCRATCH_DIR:-/tmp}
FX=$SCRATCH/vr-fx
WITNESS=$SCRATCH/vr-witness.md
NETNS_RE='^net:\[[0-9]+\]$'
BASE_RE='^brief-[0-9]{2,}-[A-Za-z0-9._-]+[.]md$'
DIGEST_RE='^sha256:[0-9a-f]{64}$'

# netns_run <command...>: <command> as one process tree in a new network namespace, behind
# statusgen's lo-raising helper. Its exit status is the command's, or the boundary's refusal.
netns_run() {
  local outer
  outer=$(readlink /proc/self/ns/net) || die "cannot read this process's network namespace"
  [[ $outer =~ $NETNS_RE ]] || die "unreadable network namespace id: $outer"
  scrubbed unshare --user --map-root-user --net \
    statusgen __verifyrun-netns "$outer" \
    "$@"
}

# --- the probe's fixture: one row of each class, each recording what the row itself sees -----
# A container-netns run gives every row class the one namespace of its process tree, so the
# probe runs both rows through netns_run itself: the probe has no host receipt to run under.
write_fixture() {
  rm -rf "$FX" && mkdir -p "$FX/out" || return 1
  cat > "$FX/probe.go" <<'GO'
package main

import (
	"fmt"
	"net"
)

func main() {
	iface, lo := "loopback-only", "down"
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		up := i.Flags&net.FlagUp != 0
		if i.Flags&net.FlagLoopback != 0 {
			if up {
				lo = "up"
			}
			continue
		}
		if up {
			iface = "other"
		}
	}
	lis := "refused"
	if l, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		go func() {
			if c, err := l.Accept(); err == nil {
				c.Close()
			}
		}()
		if c, err := net.Dial("tcp", l.Addr().String()); err == nil {
			c.Close()
			lis = "ok"
		}
		l.Close()
	}
	fmt.Printf("iface=%s lo=%s listener=%s\n", iface, lo, lis)
}
GO
  cat > "$FX/row.sh" <<'ROW'
#!/bin/sh
# row.sh <fixture dir> <class>: record what a row of that class sees inside the run's namespace
fx=$1
outer=$(cat "$fx/outer" 2>/dev/null)
me=$(readlink /proc/self/ns/net)
ns=differs
[ -n "$outer" ] && [ "$me" != "$outer" ] || ns=same
res=$(go run "$fx/probe.go" 2>/dev/null) || res="iface=other lo=down listener=refused"
echo "ns=$ns $res" > "$fx/out/$2.txt"
exit 0
ROW
  cat > "$FX/pg.sh" <<'PG'
#!/bin/sh
# pg.sh run <fixture dir>: inside the run's namespace, start and stop one PostgreSQL server
# (#8392). The server runs as the image's postgres account in a nested user namespace, since
# PostgreSQL refuses uid 0 and initdb needs an account it can look up. The cluster admits
# scram-sha-256 only, on the socket and on 127.0.0.1; the server is stopped with -m immediate
# and its data directory removed. The outcome is the last line of <fixture dir>/pg/result.
# The binaries are not on PATH in the image. PATH comes first, so a test's stand-ins win.
PATH=$PATH:/usr/lib/postgresql/15/bin
export PATH
mode=$1 fx=$2
pg=$fx/pg port=54329
# In run mode a failure also removes the data directory and the password file, so a failed
# probe leaves no credential or cluster in the fixture.
scrub() { rm -rf "$pg/data" "$pg/pw"; }
fail() { printf 'server=failed at=%s\n' "$1" >> "$pg/result"; [ "$mode" != run ] || scrub; exit 1; }
stop_fail() { pg_ctl -D "$pg/data" -m immediate -w -t 60 stop > "$pg/stop.log" 2>&1; fail "$1"; }
case $fx in /*) ;; *) exit 2 ;; esac
case $fx in *[!A-Za-z0-9/._-]*) exit 2 ;; esac
case $mode in
  run)
    rm -rf "$pg" && mkdir -m 0700 "$pg" || exit 1
    uid=$(id -u postgres) || fail account
    gid=$(id -g postgres) || fail account
    case $uid$gid in *[!0-9]*) fail account ;; esac
    [ -n "$uid" ] && [ "$uid" != 0 ] && [ -n "$gid" ] || fail account
    pw=$(od -An -tx1 -N24 /dev/urandom | tr -d ' \n')
    [ "${#pw}" = 48 ] || fail password
    (umask 077 && printf '%s\n' "$pw" > "$pg/pw") || fail password
    # A failed server step keeps its own reason; one that left none fails as server.
    unshare --user --map-user="$uid" --map-group="$gid" sh "$0" server "$fx" ||
      { [ -s "$pg/result" ] || fail server; scrub; exit 1; }
    rm -rf "$pg/data" "$pg/pw" || fail cleanup
    [ ! -e "$pg/data" ] || fail cleanup
    printf 'server=ok uid=%s listen=127.0.0.1:%s auth=scram-sha-256 stop=immediate data=removed\n' \
      "$(cat "$pg/uid")" "$port" >> "$pg/result" ;;
  server)
    id -u > "$pg/uid" || fail identity
    [ "$(cat "$pg/uid")" != 0 ] || fail identity
    initdb -D "$pg/data" -U vr_probe --pwfile="$pg/pw" -A scram-sha-256 --no-locale -E UTF8 \
      --no-sync > "$pg/initdb.log" 2>&1 || fail initdb
    # Every entry must name scram-sha-256, and one must cover the socket and one 127.0.0.1.
    awk '{ sub(/#.*/, "") } NF { n++; if ($NF != "scram-sha-256") bad++
      if ($1 == "local") l++; if ($1 == "host" && $4 == "127.0.0.1/32") h++ }
      END { exit !(n && !bad && l && h) }' "$pg/data/pg_hba.conf" || fail hba
    pg_ctl -D "$pg/data" -l "$pg/server.log" -w -t 60 \
      -o "-c listen_addresses=127.0.0.1 -c port=$port -k $pg" start > "$pg/start.log" 2>&1 ||
      stop_fail start
    # postmaster.pid: line 1 the pid, 4 the port, 6 the first listen address, 8 the status.
    sed -n 1p "$pg/data/postmaster.pid" > "$pg/pid" || stop_fail ready
    [ "$(sed -n 4p "$pg/data/postmaster.pid")" = "$port" ] || stop_fail ready
    [ "$(sed -n 6p "$pg/data/postmaster.pid")" = 127.0.0.1 ] || stop_fail listen
    [ "$(sed -n 8p "$pg/data/postmaster.pid" | tr -d ' ')" = ready ] || stop_fail ready
    pg_ctl -D "$pg/data" -m immediate -w -t 60 stop > "$pg/stop.log" 2>&1 || fail stop ;;
  *) exit 2 ;;
esac
PG
}

# field <file> <key>: the value of key= in the one-line record, or the empty string
field() { tr ' ' '\n' < "$1" 2>/dev/null | sed -n "s/^$2=//p" | head -n 1; }

# class_state <class>: sets C_NS (loopback-only|other), C_LO (up|down), C_LIS (ok|refused)
class_state() {
  local f=$FX/out/$1.txt ns iface
  C_NS=other; C_LO=down; C_LIS=refused
  [ -f "$f" ] || return 0
  ns=$(field "$f" ns); iface=$(field "$f" iface)
  [ "$ns" = differs ] && [ "$iface" = loopback-only ] && C_NS=loopback-only
  [ "$(field "$f" lo)" = up ] && C_LO=up
  [ "$(field "$f" listener)" = ok ] && C_LIS=ok
  return 0
}

# pg_alive <pid>: whether <pid> is a live process (a zombie is not)
pg_alive() {
  local s
  if [ -d /proc/self ]; then
    { IFS= read -r s < "/proc/$1/stat"; } 2>/dev/null || return 1
    s=${s##*) }
    [ "${s%% *}" != Z ]
  else
    kill -0 "$1" 2>/dev/null
  fi
}

# pg_procs: the pids of the live processes named postgres, one per line
pg_procs() {
  local c n
  for c in /proc/[0-9]*/comm; do
    { IFS= read -r n < "$c"; } 2>/dev/null || continue
    [ "$n" = postgres ] || continue
    c=${c%/comm}
    pg_alive "${c##*/}" && printf '%s\n' "${c##*/}"
  done
  return 0
}

# pg_survivor <pids before> <server pid>: prints a server process still alive after five
# seconds, either the recorded server pid or a postgres process that was not running before
pg_survivor() {
  local before=" ${1//$'\n'/ } " pid=$2 i p found
  for ((i = 0; i < 50; i++)); do
    found=
    [[ $pid =~ ^[1-9][0-9]*$ ]] && pg_alive "$pid" && found=$pid
    for p in $(pg_procs); do
      [ -n "$found" ] || [[ $before == *" $p "* ]] || found=$p
    done
    [ -n "$found" ] || return 0
    sleep 0.1
  done
  printf '%s\n' "$found"
}

# pg_state <exit status> <pids before>: the one-line outcome of pg.sh. Anything but a
# complete server=ok record, a recorded pid, a removed data directory and no survivor is a
# failure.
pg_state() {
  local rc=$1 d=$FX/pg res pid left
  res=$(tail -n 1 "$d/result" 2>/dev/null)
  pid=$(cat "$d/pid" 2>/dev/null)
  left=$(pg_survivor "$2" "$pid")
  if [ -n "$left" ]; then res="server=failed at=survivor pid=$left"
  elif [[ $res == server=failed\ * ]]; then :
  elif [ "$rc" != 0 ]; then res="server=failed at=exit-$rc"
  elif [[ $res != server=ok\ * ]]; then res="server=failed at=record"
  elif [[ ! $pid =~ ^[1-9][0-9]*$ ]]; then res="server=failed at=pid"
  elif [ -e "$d/data" ]; then res="server=failed at=data-left"
  fi
  printf '%s\n' "$res"
}

probe() {
  local dns egress api token unsh seccomp apparmor first pg_before pg_rc pg_line
  # the OUTER pod, before the inner wrapper; the targets are named before any is contacted
  printf 'probe-targets dns=proxy.golang.org egress=1.1.1.1:443 apiserver=10.96.0.1:443\n'
  if scrubbed timeout 5 getent hosts proxy.golang.org >/dev/null 2>&1; then dns=ok; else dns=refused; fi
  if scrubbed timeout 5 bash -c 'exec 3<>/dev/tcp/1.1.1.1/443' >/dev/null 2>&1; then egress=open; else egress=refused; fi
  if scrubbed timeout 5 bash -c 'exec 3<>/dev/tcp/10.96.0.1/443' >/dev/null 2>&1; then api=open; else api=refused; fi
  if [ -e /var/run/secrets/kubernetes.io/serviceaccount/token ]; then token=present; else token=absent; fi
  if scrubbed unshare --user --map-root-user --net true >/dev/null 2>&1; then unsh=ok; else unsh=refused; fi
  seccomp=$(awk '$1 == "Seccomp:" { print $2; exit }' /proc/self/status 2>/dev/null)
  apparmor=
  if read -r first _ < /proc/self/attr/current 2>/dev/null; then apparmor=$first; fi
  printf 'probe dns=%s egress=%s apiserver=%s token=%s unshare=%s seccomp=%s apparmor=%s\n' \
    "$dns" "$egress" "$api" "$token" "$unsh" "${seccomp:-unknown}" "${apparmor:-unknown}"

  # the run's namespace boundary, with one fixture row of each class
  write_fixture >/dev/null 2>&1 || die "could not write the probe fixture"
  readlink /proc/self/ns/net > "$FX/outer" || die "cannot read this process's network namespace"
  # shellcheck disable=SC2016 # $1 is the inner shell's argument, the fixture directory
  ( netns_run sh -c 'sh "$1/row.sh" "$1" ordinary; sh "$1/row.sh" "$1" ci' row "$FX" ) > "$FX/run.log" 2>&1
  class_state ordinary; o_ns=$C_NS; o_lo=$C_LO; o_lis=$C_LIS
  class_state ci; c_ns=$C_NS; c_lo=$C_LO; c_lis=$C_LIS
  w_ns=other; [ "$o_ns" = loopback-only ] && [ "$c_ns" = loopback-only ] && w_ns=loopback-only
  w_lo=down; [ "$o_lo" = up ] && [ "$c_lo" = up ] && w_lo=up
  w_lis=refused; [ "$o_lis" = ok ] && [ "$c_lis" = ok ] && w_lis=ok
  printf 'whole-netns=%s lo=%s listener=%s ordinary-check-netns=%s ordinary-check-listener=%s ci-netns=%s ci-listener=%s\n' \
    "$w_ns" "$w_lo" "$w_lis" "$o_ns" "$o_lis" "$c_ns" "$c_lis"

  # one PostgreSQL server inside the same namespace boundary (#8392). A failure, or a server
  # process left behind, fails the probe.
  pg_before=$(pg_procs)
  ( netns_run sh "$FX/pg.sh" run "$FX" ) > "$FX/pg.log" 2>&1
  pg_rc=$?
  pg_line=$(pg_state "$pg_rc" "$pg_before")
  printf 'postgres %s\n' "$pg_line"
  [[ $pg_line == server=ok\ * ]]
}

# resolve_key <stream>/<NN>: sets BRIEF to the one regular brief file of that key under $WORK.
# No directory on the way to it may be a symlink.
resolve_key() {
  local stream=${1%/*} nn=${1#*/} d f n=0
  BRIEF=
  for d in "$WORK/docs" "$WORK/docs/streams" "$WORK/docs/streams/$stream"; do
    [ ! -L "$d" ] || die "$d is a symlink: the brief must be a file of the clone itself"
  done
  for f in "$WORK/docs/streams/$stream/brief-$nn-"*.md; do
    [ -f "$f" ] && [ ! -L "$f" ] || continue
    [[ ${f##*/} =~ $BASE_RE ]] || continue
    n=$((n + 1)); BRIEF=$f
  done
  [ "$n" = 1 ] || die "$n brief files match $1 (need exactly one regular file docs/streams/$stream/brief-$nn-<slug>.md)"
}

# admission: sets RECEIPT and DIGEST from the host's hand-over, or exits 2 before any row runs
admission() {
  RECEIPT=$ADMIT/receipt.json
  [ -f "$RECEIPT" ] && [ -r "$RECEIPT" ] || die "no admission receipt at $RECEIPT: the host has not opened the bracket, no row ran"
  [ -f "$ADMIT/image-digest" ] && [ -r "$ADMIT/image-digest" ] || die "no image digest at $ADMIT/image-digest: no row ran"
  DIGEST=$(cat "$ADMIT/image-digest") || die "unreadable image digest: no row ran"
  [[ $DIGEST =~ $DIGEST_RE ]] || die "the image digest is not sha256:<64 hex>: no row ran"
}

# --- dispatch ---------------------------------------------------------------------------------
case $1 in
  seed)
    [ -d "$CACHE/clone/.git" ] || die "no clone on the PVC"
    mkdir -p "$WORK" || die "could not create the checkout directory"
    cp -a "$CACHE/clone/." "$WORK/" || die "could not copy the clone"
    ;;
  seed-probe)
    ;;
  probe)
    probe
    ;;
  *)
    resolve_key "$1"
    [ ! -e "$WITNESS" ] && [ ! -L "$WITNESS" ] || die "$WITNESS already exists: no row ran"
    if [ "$SOURCE_PROOF" = 1 ]; then
      /usr/bin/python3 -I /usr/local/lib/verify-runner/source_proof.py --check-clone "$WORK" "$SOURCE_SHA" \
        || die "execution source proof failed: no row ran"
    fi
    admission
    # An explicit protected comparison is selected by the host receipt.
    # No new pod input, script or external history path is accepted.
    baseline=()
    if [ "$1" = graph-execution/41 ]; then
      # The host binds the two approved links. Only the pinned GE/41 pair
      # may reach verifyrun, which checks the full receipt and history.
      [ "$SOURCE_PROOF" = 1 ] && [ -z "$DELIVERY_SHA$DELIVERY_BASE" ] || die "journal comparison requires source proof without delivery overrides"
      parent=802417f24038d39f96854886bfaf1fa852e76304
      delivery=c390a492abceafc7b6d8ac993296216cbf3ca8c5
      /usr/bin/jq -es --arg source "$SOURCE_SHA" --arg delivery "$delivery" --arg parent "$parent" '
        length == 1 and (.[0] |
          .acceptance.source == $source and
          (.acceptance.source_record | type == "string" and length > 0) and
          .acceptance.delivery == $delivery and
          .acceptance.delivery_parent == $parent and
          .module_cache.base == $parent)' "$RECEIPT" >/dev/null || die "unbound journal comparison"
      baseline=(--fail-first --base "$parent" --delivering-commit "$delivery" --base-log /tmp/verify-parent-output)
    elif [ "$1" = forge-neutral/39 ]; then
      parent=$(/usr/bin/jq -er 'if .acceptance.source_record != null and .module_cache.base != null then .module_cache.base else "none" end' "$RECEIPT") || die "invalid source receipt"
      if [ "$parent" != none ]; then
        [ "$SOURCE_PROOF" = 1 ] && [ "$parent" = 933e3cbb552db7f8ebc1245312c553e221a32362 ] || die "unbound comparison"
        baseline=(--fail-first --base "$parent" --delivering-commit 322a0f6d7cc67497d89ddae29557d4a039462f2b --base-log /tmp/verify-parent-output)
      fi
    fi
    [ -z "$DELIVERY_SHA" ] || export ASSAY_DELIVERY_SHA="$DELIVERY_SHA"
    [ -z "$DELIVERY_BASE" ] || export ASSAY_DELIVERY_BASE_SHA="$DELIVERY_BASE"
    # statusgen's output goes to the log as it comes and is kept in this shell's memory, never
    # in a file a row could also write
    exec 3>&1
    out=$(netns_run statusgen verifyrun --sandbox container-netns --brief "$BRIEF" --root "$WORK" \
      --admission-receipt "$RECEIPT" --container-image-digest "$DIGEST" --witness "$WITNESS" --service-lane witness-job ${baseline[@]+"${baseline[@]}"} \
      | { while IFS= read -r l || [ -n "$l" ]; do printf '%s\n' "$l" >&3; printf '%s\n' "$l"; done; }
      exit "${PIPESTATUS[0]}")
    rc=$?
    exec 3>&-
    # statusgen's own last line for a witness it wrote (it creates the file itself or refuses);
    # the same words earlier in its output are not that report
    wrote="witness written to $WITNESS; close the bracket on the host with --close-bracket"
    if [ "${out##*$'\n'}" = "$wrote" ] && [ -f "$WITNESS" ] && [ ! -L "$WITNESS" ]; then
      printf 'vr-witness %s\n' "$(base64 < "$WITNESS" | tr -d '\n')"
    elif [ -e "$WITNESS" ] || [ -L "$WITNESS" ]; then
      printf 'witness: statusgen did not report writing %s: nothing is handed off\n' "$WITNESS" >&2
    fi
    exit "$rc"
    ;;
esac
