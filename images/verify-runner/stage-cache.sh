#!/bin/bash -p
# shellcheck shell=bash
# stage-cache.sh: the stage Job's container `cache`, after the init container `source` has
# exited. Baked into the verify-runner image at /usr/local/bin/stage-cache.sh, root-owned and
# mode 0755; the Job runs it as its single-element command. It mounts NO Secret, has no
# credential helper and inherits no token: it reads the clone the source phase left on the PVC
# (the whole claim is mounted at /cache) and fills the module cache at /cache/mod from the public
# proxy. No target code is executed: `go mod download` runs none.
#
#   stage-cache.sh --repo=<owner/repo> --sha=<40-hex sha>   fill /cache/mod for /cache/clone
#   stage-cache.sh --probe                                  make the probe directories, print
#                                                           this process's confinement
#
# With no argument, or any other argument list, it prints its usage on stderr and exits 2
# before it reads or writes anything.
#
# Prints `stage-done <sha>` only after the clone is verified AND every module is cached, except
# a module named on a `stage-skip` line: one that requires a module declared in this clone by
# version, with no directory replacement, which is never downloaded.
# Anything it cannot fetch from the public proxy under the approved public set is
# could-not-check (`stage-cnc ...`, exit 3), never a reason to look for a credential.
#
# The clone must record the origin of --repo. The download runs with GOPRIVATE naming that
# repository's owner, so no module under the owner is asked of the public proxy, however the
# module graph reaches it; with GOVCS=*:off such a module is not fetched at all.
#
# bash -p (privileged mode): this shell reads no BASH_ENV or ENV startup file and imports no
# function from the environment, which the unsets below would be too late for. The rest of the
# environment (PATH, the loader variables, the VR_* hook) rests on the Job's env allowlist.
set -u

usage() {
  printf 'usage: stage-cache.sh --repo=<owner/repo> --sha=<40-hex sha>\n       stage-cache.sh --probe\n' >&2
  exit 2
}
die() { printf 'stage-cache: %s\n' "$*" >&2; exit 1; }
cnc() { printf 'stage-cnc %s\n' "$*"; exit 3; }

# The argument list is checked before anything is read or written.
MODE=
case $# in
  1) [ "$1" = --probe ] || usage; MODE=probe ;;
  2)
    case $1 in --repo=*) ;; *) usage ;; esac
    case $2 in --sha=*) ;; *) usage ;; esac
    MODE=run; REPO=${1#--repo=}; SHA=${2#--sha=}
    [[ $REPO =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] || usage
    case /$REPO/ in */./*|*/../*) usage ;; esac
    [[ $SHA =~ ^[0-9a-f]{40}$ ]] || usage
    ;;
  *) usage ;;
esac

# VR_CACHE_DIR is a test hook; the Job's env allowlist never sets it
CACHE=${VR_CACHE_DIR:-/cache}
CLONE=$CACHE/clone

if [ "$MODE" = probe ]; then
  # the probe variant: the directories the witness probe's sub-path mounts need, and one line
  mkdir -p "$CLONE" "$CACHE/mod" 2>/dev/null
  seccomp=$(awk '$1 == "Seccomp:" { print $2; exit }' /proc/self/status 2>/dev/null)
  apparmor=
  if read -r first _ < /proc/self/attr/current 2>/dev/null; then apparmor=$first; fi
  printf 'stage seccomp=%s apparmor=%s\n' "${seccomp:-unknown}" "${apparmor:-unknown}"
  exit 0
fi
OWNER=${REPO%%/*}

# --- the same Go environment the Job template pins, restated so a missing value is loud ------
for v in GOVCS GOPROXY GOSUMDB GOTOOLCHAIN GOMODCACHE GOCACHE; do
  [ -n "${!v:-}" ] || die "$v is not set"
done
[ "$GOVCS" = '*:off' ] || die "GOVCS is not *:off"
[ "$GOPROXY" = https://proxy.golang.org ] || die "GOPROXY is not the public proxy alone"
[ "$GOSUMDB" = sum.golang.org ] || die "GOSUMDB is not sum.golang.org"
[ "$GOTOOLCHAIN" = local ] || die "GOTOOLCHAIN is not local"
for v in GOPRIVATE GONOPROXY GONOSUMDB GONOSUMCHECK GOINSECURE GOFLAGS GIT_ASKPASS; do
  [ -z "${!v:-}" ] || die "$v must be empty here"
done
# a go.work in the clone, or one named by GOWORK, would bring in its own replacements: off
export GOWORK=off
# no Go environment file: every setting is one of the variables checked above or set here
export GOENV=off
while IFS= read -r v; do
  case $v in GIT_*) unset "$v" ;; esac
done < <(compgen -e)
unset SSH_ASKPASS BASH_ENV ENV \
  http_proxy https_proxy HTTP_PROXY HTTPS_PROXY all_proxy ALL_PROXY no_proxy NO_PROXY
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TERMINAL_PROMPT=0

# --- the clone must be the exact commit, with the pinned origin/main -------------------------
[ -d "$CLONE/.git" ] || die "no clone at $CLONE"
HEAD_SHA=$(git -c safe.directory="$CLONE" -C "$CLONE" rev-parse --verify 'HEAD^{commit}' 2>/dev/null) || die "the clone has no HEAD"
PIN_SHA=$(git -c safe.directory="$CLONE" -C "$CLONE" rev-parse --verify 'refs/remotes/origin/main^{commit}' 2>/dev/null) || die "refs/remotes/origin/main is not pinned"
[ "$HEAD_SHA" = "$SHA" ] || die "the clone is at a different commit"
[ "$PIN_SHA" = "$SHA" ] || die "refs/remotes/origin/main is not the selected commit"
# the owner screened and kept off the proxy below is --repo's: the clone must be that repository
ORIGIN=$(git -c safe.directory="$CLONE" -C "$CLONE" config --local --get-all remote.origin.url 2>/dev/null) || die "the clone records no origin"
[ "$ORIGIN" = "https://github.com/$REPO.git" ] || die "the clone's origin is not the selected repository"

# A host-selected comparison uses the released native screener for both
# revisions. A partial mount or refused cache must never fall back to HEAD.
if [ -e /run/verify-baseline ] || [ -L /run/verify-baseline ]; then
  [ "$REPO" = medici-finance/assay ] && [ "$CACHE" = /cache ] || die "wrong protected stage target"
  /usr/local/bin/statusgen __verifyrun-contract-stage --allow-public-module-downloads "$SHA" || cnc "protected comparison could not prepare the admitted cache"
  printf 'stage-done %s\n' "$SHA"
  exit 0
fi

# --- the module set: every declared module path, before any proxy request -------------------
# Approved: the module is declared in this clone (a workspace-local module), or its path is on
# a public vanity host from the list below, or is a github.com path outside the target repo's
# own owner. Anything else, or any path under the owner of the target repo (private by
# default), is could-not-check and is never sent to the public proxy.
APPROVED='^(golang[.]org/x|google[.]golang[.]org|gopkg[.]in|go[.]uber[.]org|go[.]opentelemetry[.]io|go[.]etcd[.]io|go[.]yaml[.]in|honnef[.]co|gotest[.]tools|sigs[.]k8s[.]io|k8s[.]io|cloud[.]google[.]com|modernc[.]org|rsc[.]io|lukechampine[.]com|filippo[.]io|dario[.]cat|gitlab[.]com/gitlab-org/api)/'
GHPUB='^github[.]com/[A-Za-z0-9_.-]+/'
OWNER_LC=$(printf '%s' "$OWNER" | tr '[:upper:]' '[:lower:]')

GOMODS=$(find "$CLONE" \( -name .git -o -name vendor -o -name testdata \) -prune -o -name go.mod -type f -print | sort)
[ -n "$GOMODS" ] || cnc "no go.mod in the clone: nothing to prefetch"

# Each go.mod is read by Go's own parser (`go mod edit -json`, which runs no target code and
# makes no request), never by a line pattern: every require and every replacement that names a
# module version is declared. A replacement by a directory is not a module request, but the
# go.mod in that directory adds its own requirements, so it must be one of those screened here
# (not one under vendor/ or testdata/, or outside the clone). A go.mod that does not parse, or
# a directory replacement that leads to an unscreened one, is could-not-check.
MODDIR=$(mktemp -d) || die "no scratch directory"
OWN=
DECLARED=
UNSCREENED=
n=0
while IFS= read -r m; do
  n=$((n + 1))
  MODJSON=$MODDIR/$n.json
  go mod edit -json "$m" > "$MODJSON" 2>/dev/null \
    || cnc "${m#"$CLONE"/} does not parse as a go.mod, nothing was sent to the proxy"
  out=$(python3 -I -c '
import json, os, sys
m = json.load(open(sys.argv[1]))
screened = {os.path.realpath(g) for g in sys.argv[3].split("\n")}
own = (m.get("Module") or {}).get("Path") or ""
if not own:
    sys.exit(1)
print("own", own)
for r in m.get("Require") or []:
    print("dep", r["Path"])
for r in m.get("Replace") or []:
    new = r["New"]
    if new.get("Version"):
        print("dep", new["Path"])
        continue
    # Go joins the directory to the module root lexically, then opens it
    target = os.path.normpath(os.path.join(os.path.dirname(sys.argv[2]), new["Path"], "go.mod"))
    if os.path.realpath(target) not in screened:
        print("unscreened", json.dumps(new["Path"]))
' "$MODJSON" "$m" "$GOMODS") || cnc "${m#"$CLONE"/} names no module, nothing was sent to the proxy"
  OWN=$OWN$(printf '%s\n' "$out" | sed -n 's/^own //p')$'\n'
  DECLARED=$DECLARED$(printf '%s\n' "$out" | sed -n 's/^dep //p')$'\n'
  UNSCREENED=$UNSCREENED$(printf '%s\n' "$out" | sed -n 's/^unscreened / /p')
done <<< "$GOMODS"
[ -z "$UNSCREENED" ] || cnc "a directory replacement leads to a go.mod that was not screened, nothing was sent to the proxy:$UNSCREENED"
DECLARED=$(printf '%s' "$DECLARED" | sort -u)

BAD=
for p in $DECLARED; do
  if printf '%s\n' "$OWN" | grep -q -x -F -e "$p"; then continue; fi
  lc=$(printf '%s' "$p" | tr '[:upper:]' '[:lower:]')
  case $lc in "github.com/$OWNER_LC/"*) BAD="$BAD $p"; continue ;; esac
  if printf '%s' "$p" | grep -q -E -e "$APPROVED"; then continue; fi
  if printf '%s' "$p" | grep -q -E -e "$GHPUB"; then continue; fi
  BAD="$BAD $p"
done
[ -z "$BAD" ] || cnc "module paths outside the approved public set, nothing was sent to the proxy:$BAD"

# --- in-clone modules resolve from the clone only through a directory replacement ------------
# The screen above passes a module declared in this clone. `go mod download` resolves it from the
# clone only where the module being downloaded (the main module, whose replacements alone apply)
# replaces it by a directory; otherwise Go asks for it by version, and under the owner GOVCS=*:off
# refuses it. Follow each module's requirements through its own directory replacements; a module
# that reaches an in-clone module by version alone is skipped, never downloaded, so it sends
# nothing. Its requirements were screened above all the same. It is named on a `stage-skip` line,
# and a row that needs it finds no module in the cache.
SKIP=$(python3 -I -c '
import json, os, sys
gomods = sys.argv[1].split("\n")
mods = {}
for i, g in enumerate(gomods, 1):
    with open(os.path.join(sys.argv[2], "%d.json" % i)) as f:
        mods[os.path.realpath(g)] = json.load(f)
own = {(m.get("Module") or {}).get("Path") for m in mods.values()}
for g in gomods:
    reps = {}
    for r in mods[os.path.realpath(g)].get("Replace") or []:
        if r["New"].get("Version"):
            continue
        target = os.path.normpath(os.path.join(os.path.dirname(g), r["New"]["Path"], "go.mod"))
        reps[(r["Old"]["Path"], r["Old"].get("Version") or "")] = os.path.realpath(target)
    seen, todo, byversion = set(), [os.path.realpath(g)], set()
    while todo:
        cur = todo.pop()
        if cur in seen:
            continue
        seen.add(cur)
        for r in mods[cur].get("Require") or []:
            t = reps.get((r["Path"], r["Version"])) or reps.get((r["Path"], ""))
            if t:
                todo.append(t)
            elif r["Path"] in own:
                byversion.add(r["Path"])
    if byversion:
        print(g + "\t" + " ".join(sorted(byversion)))
' "$GOMODS" "$MODDIR") || cnc "the in-clone requirement check did not run, nothing was sent to the proxy"
rm -rf "$MODDIR"

# --- prefetch: the module cache on the PVC, no target code -----------------------------------
# The screen reads the go.mod files; the module graph can still name more. GOPRIVATE (which
# GONOPROXY and GONOSUMDB, required empty above, default to) keeps every path under the owner,
# in any letter case, off the public proxy and checksum database.
OWNER_GLOB=$(python3 -I -c '
import sys
print("".join("[%s%s]" % (c.lower(), c.upper()) if c.isalpha() else c for c in sys.argv[1]))
' "$OWNER") && [ -n "$OWNER_GLOB" ] || die "could not build the owner pattern"
export GOPRIVATE="github.com/$OWNER_GLOB"
mkdir -p "$GOMODCACHE" "$GOCACHE" || die "no module cache directory"
TODO=
while IFS= read -r m; do
  why=$(printf '%s\n' "$SKIP" | M=$m awk -F '\t' '$1 == ENVIRON["M"] { print $2; exit }')
  if [ -n "$why" ]; then
    printf 'stage-skip %s: requires %s by version with no directory replacement; not provisioned\n' \
      "$(dirname "${m#"$CLONE"/}")" "$why"
    continue
  fi
  TODO=$TODO$m$'\n'
done <<< "$GOMODS"
[ -n "$TODO" ] || cnc "no module of this clone can be provisioned, nothing was sent to the proxy"
printf '%s' "$TODO" | while IFS= read -r m; do
  d=$(dirname "$m")
  ( cd "$d" && go mod download ) || exit 1
done || cnc "go mod download did not complete in a module of this clone"

printf 'stage-done %s\n' "$SHA"
