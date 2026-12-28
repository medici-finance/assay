#!/usr/bin/env bash
# assay-install.test.sh — the proof that assay-install.sh acquires a pinned binary with NO forge
# CLI, verifies it against the pin file, and refuses in every way the digest can fail.
#
#   H  HTTPS-ONLY (the #1554 ruling) — a download whose redirect lands on http:// is REFUSED
#      (exit 5) with nothing written to --dest; a file:// URL is refused; a cross-host HTTPS
#      redirect (the shape GitHub's release-asset links take) is followed and still verified.
#   A  ACQUIRE — the happy path installs the verified bytes; it runs under a PATH that has no
#      `gh` and no `glab` at all, and again under a PATH whose `gh`/`glab` are tripwires that
#      record any call (none may happen).
#   N  NEGATIVE — every one of these installs NOTHING (the --dest binary must be absent):
#      a digest MISMATCH (exit 5); the platform's pin line REMOVED (exit 5 — the "expected
#      digest could not be read" failure, distinct from a mismatch); a placeholder, truncated or
#      upper-cased digest; a placeholder or floating tag; two competing lines; an absent pin
#      file; a line for another platform only; a failed fetch (exit 6); a non-https URL; and a
#      host with no sha256 tool (exit 6 — could-not-check is never a pass).
#   D  DESK-TOOLS — the tarball arm: verified tarball installs its binaries; a mismatch
#      installs none.
#   P  PIN — manifest → pin file: absent line appended; identical line untouched; scaffold
#      placeholder replaced; a DIFFERENT real line refused with the file byte-identical; the
#      bare `statusgen` line filled from the manifest's linux-amd64 line by name (any
#      --platform), and refused when the manifest has none; a write with no `assay` line
#      records `assay <tag>` before the first data line when the tag is a bare vX.Y.Z and every
#      line pins it, and never on a non-bare tag, an off-tag line, an existing umbrella line,
#      or an untouched file.
#   C  CLASSIFY — fresh / partial / adopted; adopted refuses (the refuse-not-clobber property).
#   R  REHEARSE — the whole flow against a GitLab-remote target with no forge CLI on PATH,
#      using a stub statusgen: exit 0, the real target untouched; an adopted target refuses
#      before anything is fetched; a binary whose --version does not name the pinned tag fails
#      the proof even though its digest matched (the second, independent layer).
#
# REAL (opt-in: `bash assay-install.test.sh --real`, needs the Go toolchain) — builds the real
# statusgen from this checkout stamped with a fixture tag and rehearses the flow end to end:
# `statusgen init` must scaffold `.gitlab-ci.yml` for the GitLab-remote target. The default run
# (CI's plugin-shell-suites job, which has no Go toolchain) does not select it and SAYS so on
# its last line; it is never counted as passed there.
#
# Hermetic: the "release" is served by a LOCAL HTTPS fixture server (127.0.0.1, a throwaway
# self-signed certificate trusted via CURL_CA_BUNDLE for these runs only) — no network, no
# token, no forge. Needs python3 + openssl to stand the fixture up; if either is missing the
# suite FAILS naming it (could-not-check is never a pass).
set -uo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
SCRIPT="$HERE/assay-install.sh"
REPO=$(cd "$HERE/../../.." && pwd)
REAL=0
[ "${1:-}" = "--real" ] && REAL=1

pass=0
fail=0
ok() { printf '  ok   %s\n' "$1"; pass=$((pass + 1)); }
no() { printf '  FAIL %s\n     %s\n' "$1" "$2"; fail=$((fail + 1)); }

TMP=$(mktemp -d "${TMPDIR:-/tmp}/assay-install-test.XXXXXX") || exit 1

HOME_REPO="example-org/example-repo"
TAG="v0.0.0-fixture"

plat=$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/^x86_64$/amd64/; s/^aarch64$/arm64/')
case "$plat" in windows-*) SG_ASSET="statusgen-$plat.exe" ;; *) SG_ASSET="statusgen-$plat" ;; esac
DT_ASSET="desk-tools-$plat.tar.gz"

sha() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}

# farm <dir> [tool...] — a PATH directory holding ONLY symlinks to the named tools. No gh, no
# glab: `command -v gh` in a shell on this PATH prints nothing.
BASE_TOOLS="bash sh awk grep sed tr uname mktemp rm rmdir mv mkdir cp cat install tar gzip curl basename dirname chmod env head git ls"
SHA_TOOLS="sha256sum shasum openssl perl"
farm() {
  local dir="$1" t p; shift
  mkdir -p "$dir"
  for t in "$@"; do
    p=$(command -v "$t" 2>/dev/null) || continue
    case "$p" in /*) ln -sf "$p" "$dir/$t" ;; esac
  done
}
NOCLI="$TMP/farm-nocli"
farm "$NOCLI" $BASE_TOOLS $SHA_TOOLS
NOSHA="$TMP/farm-nosha"
farm "$NOSHA" $BASE_TOOLS

# stub_statusgen <file> <version> — a tiny stand-in binary: --version prints <version>,
# `init --root R` scaffolds a GitLab CI file + a stream README, --lint exits 0.
stub_statusgen() {
  cat > "$1" <<EOF
#!/bin/sh
case "\$1" in
  --version) echo "$2" ;;
  init) shift; r=""
        while [ \$# -gt 0 ]; do case "\$1" in --root) r="\$2"; shift 2 ;; *) shift ;; esac; done
        : > "\$r/.gitlab-ci.yml"; mkdir -p "\$r/docs/streams/example"; echo stub > "\$r/docs/streams/example/README.md" ;;
  *) exit 0 ;;
esac
EOF
  chmod 0755 "$1"
}

# release <root> <src> <asset> — lay <src> out as <asset> of $TAG under a release tree <root>
# (a directory under the fixture server's document root).
release() {
  mkdir -p "$1/$HOME_REPO/releases/download/$TAG"
  cp "$2" "$1/$HOME_REPO/releases/download/$TAG/$3"
}

# runp <path-dir> <out-prefix> args... — run the script under a PATH of exactly <path-dir>.
# CURL_CA_BUNDLE trusts ONLY the fixture's throwaway certificate, for these runs only.
runp() {
  local pathdir="$1" pfx="$2"; shift 2
  env -i HOME="$TMP" TMPDIR="$TMP" PATH="$pathdir" CURL_CA_BUNDLE="$TMP/tls/cert.pem" \
    bash "$SCRIPT" "$@" >"$pfx.out" 2>"$pfx.err"
}

# ------------------------------------------------------------------ HTTPS fixture server
# Serves $TMP/srv over TLS on 127.0.0.1. Two redirect prefixes: /redir-http/<p> answers 302 to
# http://127.0.0.1:<plain-port>/<p> — a second, plain-HTTP server over the same root, so the
# downgrade target really serves the asset (a downgrade the script must refuse) and /redir-https/<p> answers
# 302 to https://localhost:<port>/<p> (a cross-host HTTPS hop the script must follow).
SRV="$TMP/srv"; mkdir -p "$SRV" "$TMP/tls"
SERVER_PID=""
start_server() {
  command -v python3 >/dev/null 2>&1 || { no "HTTPS fixture" "could-not-check: python3 not on PATH"; return 1; }
  command -v openssl >/dev/null 2>&1 || { no "HTTPS fixture" "could-not-check: openssl not on PATH"; return 1; }
  printf '[req]\ndistinguished_name=dn\nx509_extensions=ext\nprompt=no\n[dn]\nCN=localhost\n[ext]\nsubjectAltName=IP:127.0.0.1,DNS:localhost\nbasicConstraints=critical,CA:TRUE\n' > "$TMP/tls/openssl.cnf"
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -keyout "$TMP/tls/key.pem" -out "$TMP/tls/cert.pem" \
    -config "$TMP/tls/openssl.cnf" >/dev/null 2>&1 || { no "HTTPS fixture" "could-not-check: openssl could not mint the fixture certificate"; return 1; }
  cat > "$TMP/tls/server.py" <<'PY'
import http.server, ssl, sys, threading
root, cert, key, portfile = sys.argv[1:5]
class H(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *a, **k):
        super().__init__(*a, directory=root, **k)
    def log_message(self, *a):
        pass
    def do_GET(self):
        for prefix, scheme, host, port in (("/redir-http/", "http", "127.0.0.1", PLAIN), ("/redir-https/", "https", "localhost", PORT)):
            if self.path.startswith(prefix):
                self.send_response(302)
                self.send_header("Location", "%s://%s:%d/%s" % (scheme, host, port, self.path[len(prefix):]))
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
        return super().do_GET()
# A REAL plain-HTTP server over the same document root: the downgrade target serves the good
# asset, so a script that followed the http:// hop would install it — the refusal is the only
# thing that keeps --dest empty.
plain = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
PLAIN = plain.server_address[1]
threading.Thread(target=plain.serve_forever, daemon=True).start()
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
PORT = srv.server_address[1]
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.load_cert_chain(cert, key)
srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
open(portfile, "w").write(str(PORT))
srv.serve_forever()
PY
  python3 "$TMP/tls/server.py" "$SRV" "$TMP/tls/cert.pem" "$TMP/tls/key.pem" "$TMP/tls/port" >/dev/null 2>&1 &
  SERVER_PID=$!
  local i
  for i in $(seq 1 50); do [ -s "$TMP/tls/port" ] && break; sleep 0.1; done
  [ -s "$TMP/tls/port" ] || { no "HTTPS fixture" "could-not-check: the fixture server did not start"; return 1; }
  PORT=$(cat "$TMP/tls/port")
}
trap '[ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null; rm -rf "$TMP"' EXIT
start_server || { printf '\n%d passed, %d failed\n' "$pass" "$fail"; exit 1; }

printf 'assay-install.test.sh\n'

# ------------------------------------------------------------------ fixture release
REL="$SRV/rel"
SRC="$TMP/statusgen-src"
stub_statusgen "$SRC" "$TAG"
release "$REL" "$SRC" "$SG_ASSET"
GOOD=$(sha "$SRC")
BASE="https://127.0.0.1:$PORT/rel"

pins() { printf '# fixture pins\n%s\n' "$1" > "$2"; }

# ------------------------------------------------------------------ A acquire
case_dir() { local d="$TMP/case-$1"; mkdir -p "$d"; printf '%s' "$d"; }

d=$(case_dir A1)
pins "$SG_ASSET $TAG $GOOD" "$d/pins"
if [ -n "$(env -i PATH="$NOCLI" bash -c 'command -v gh; command -v glab')" ]; then
  no "A0 the no-CLI PATH really has no gh/glab" "command -v found one"
else
  ok "A0 the no-CLI PATH really has no gh/glab"
fi
runp "$NOCLI" "$d/r" acquire --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "$BASE"; rc=$?
if [ "$rc" -eq 0 ] && [ -x "$d/bin/statusgen" ] && [ "$("$d/bin/statusgen" --version)" = "$TAG" ] && grep -q "verified: sha256 $GOOD" "$d/r.out"; then
  ok "A1 acquire with no gh/glab on PATH installs the verified binary"
else
  no "A1 acquire with no gh/glab on PATH installs the verified binary" "rc=$rc out=$(tr '\n' '|' < "$d/r.out") err=$(tr '\n' '|' < "$d/r.err")"
fi

d=$(case_dir A2)
pins "$SG_ASSET $TAG $GOOD" "$d/pins"
TRIP="$TMP/farm-trip"; farm "$TRIP" $BASE_TOOLS $SHA_TOOLS
for c in gh glab; do printf '#!/bin/sh\necho "$0 $*" >> "%s/cli-called"\nexit 1\n' "$d" > "$TRIP/$c"; chmod +x "$TRIP/$c"; done
runp "$TRIP" "$d/r" acquire --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "$BASE"; rc=$?
if [ "$rc" -eq 0 ] && [ ! -e "$d/cli-called" ]; then
  ok "A2 acquire never invokes gh or glab even when they are on PATH"
else
  no "A2 acquire never invokes gh or glab even when they are on PATH" "rc=$rc calls=$(cat "$d/cli-called" 2>/dev/null)"
fi

# A bindir that the script makes is for its owner alone, whatever the umask; one that everybody can
# write, or that a link leads to, gets nothing.
d=$(case_dir A3)
pins "$SG_ASSET $TAG $GOOD" "$d/pins"
( umask 000; runp "$NOCLI" "$d/r" acquire --pins "$d/pins" --dest "$d/new/bin" --release-home "$HOME_REPO" --base-url "$BASE" ); rc=$?
if [ "$rc" -eq 0 ] && [ -x "$d/new/bin/statusgen" ] && [ -z "$(find "$d/new" -perm -0002)$(find "$d/new" -perm -0020)" ]; then
  ok "A3 a bindir the script makes cannot be written by others"
else
  no "A3 a bindir the script makes cannot be written by others" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi
mkdir "$d/open"; chmod 0777 "$d/open"; ln -s "$d/open" "$d/link"
for to in open link; do
  runp "$NOCLI" "$d/r" acquire --pins "$d/pins" --dest "$d/$to" --release-home "$HOME_REPO" --base-url "$BASE"; rc=$?
  if [ "$rc" -eq 5 ] && [ -z "$(ls -A "$d/open")" ] && grep -q "chmod go-w" "$d/r.err"; then
    ok "A4 a bindir everybody can write is refused ($to)"
  else
    no "A4 a bindir everybody can write is refused ($to)" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
  fi
done

# ------------------------------------------------------------------ N negative paths
# neg <label> <want-rc> <grep-in-stderr> <pins-content|@absent> [extra args...]
neg() {
  local label="$1" want="$2" pat="$3" content="$4" pathdir="$NOCLI"; shift 4
  local d; d=$(case_dir "$(printf '%s' "$label" | cut -d' ' -f1)")
  if [ "$content" != "@absent" ]; then printf '%s\n' "$content" > "$d/pins"; fi
  local args=(acquire --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "$BASE")
  if [ "${1:-}" = "--path" ]; then pathdir="$2"; shift 2; fi
  runp "$pathdir" "$d/r" "${args[@]}" "$@"; local rc=$?
  if [ "$rc" -eq "$want" ] && [ ! -e "$d/bin/statusgen" ] && grep -q -- "$pat" "$d/r.err"; then
    ok "$label"
  else
    no "$label" "want rc=$want + '$pat' + no binary; got rc=$rc bin=$(ls "$d/bin" 2>/dev/null) err=$(tr '\n' '|' < "$d/r.err")"
  fi
}

BAD=$(printf '%s' "$GOOD" | sed 's/^./0/; s/^00/11/')
[ "$BAD" = "$GOOD" ] && BAD=$(printf '%064d' 7)
neg "N1 a digest MISMATCH refuses and installs nothing"            5 "MISMATCH"                 "$SG_ASSET $TAG $BAD"
neg "N2 the platform's pin line REMOVED refuses (digest unreadable)" 5 "no pin line for $SG_ASSET" "# nothing for this platform"
neg "N3 a placeholder digest refuses"                              5 "could not be read"        "$SG_ASSET $TAG REPLACE_WITH_SHA256_FROM_RELEASE_CHECKSUMS"
neg "N4 a truncated digest refuses"                                5 "could not be read"        "$SG_ASSET $TAG ${GOOD:0:40}"
neg "N5 an upper-cased digest refuses"                             5 "could not be read"        "$SG_ASSET $TAG $(printf '%s' "$GOOD" | tr a-f A-F)"
neg "N6 the digest field missing entirely refuses"                 5 "could not be read"        "$SG_ASSET $TAG"
neg "N7 a placeholder tag refuses"                                 5 "not a pin"                "$SG_ASSET REPLACE_WITH_TAG $GOOD"
neg "N8 a floating 'latest' tag refuses"                           5 "not a pin"                "$SG_ASSET latest $GOOD"
neg "N9 two competing pin lines refuse"                            5 "competing"                "$(printf '%s %s %s\n%s %s %s' "$SG_ASSET" "$TAG" "$GOOD" "$SG_ASSET" "$TAG" "$BAD")"
neg "N10 an absent pin file refuses"                               5 "absent or unreadable"     "@absent"
neg "N11 a pin for another platform only refuses"                  5 "no pin line"              "statusgen-plan9-mips $TAG $GOOD"
neg "N12 a fetch that fails is could-not-check"                    6 "fetch failed"             "$SG_ASSET v9.9.9 $GOOD"
neg "N13 a non-https URL refuses"                                  5 "only https"               "$SG_ASSET $TAG $GOOD" --path "$NOCLI" --base-url "http://example.invalid"
neg "N14 no sha256 tool on PATH is could-not-check"                6 "no sha256 tool"           "$SG_ASSET $TAG $GOOD" --path "$NOSHA"
neg "N15 a path-traversal tag refuses"                             5 "unusable tag"             "$SG_ASSET ../../x $GOOD"

# ------------------------------------------------------------------ H https-only (#1554 ruling)
# The redirect fixture serves the SAME good asset, so a pass here can only be the scheme check:
# the digest would have matched.
mkdir -p "$SRV/redir-http" "$SRV/redir-https"
neg "H1 a redirect to http:// is REFUSED, nothing written"         5 "non-HTTPS"                "$SG_ASSET $TAG $GOOD" --base-url "https://127.0.0.1:$PORT/redir-http/rel"
neg "H2 a file:// URL is REFUSED"                                  5 "only https"               "$SG_ASSET $TAG $GOOD" --base-url "file://$REL"
d=$(case_dir H3)
pins "$SG_ASSET $TAG $GOOD" "$d/pins"
runp "$NOCLI" "$d/r" acquire --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "https://127.0.0.1:$PORT/redir-https/rel"; rc=$?
if [ "$rc" -eq 0 ] && [ -x "$d/bin/statusgen" ] && grep -q "verified: sha256 $GOOD" "$d/r.out"; then
  ok "H3 a cross-host HTTPS redirect is followed and the asset still verified"
else
  no "H3 a cross-host HTTPS redirect is followed" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi
d=$(case_dir H4)
pins "$SG_ASSET $TAG $BAD" "$d/pins"
runp "$NOCLI" "$d/r" acquire --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "https://127.0.0.1:$PORT/redir-https/rel"; rc=$?
if [ "$rc" -eq 5 ] && [ ! -e "$d/bin/statusgen" ] && grep -q MISMATCH "$d/r.err"; then
  ok "H4 HTTPS is not a substitute for the digest: an https-served mismatch still refuses"
else
  no "H4 https-served mismatch still refuses" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi

# ------------------------------------------------------------------ T TLS verification
# T1: without the fixture's CA bundle the server's certificate is untrusted — the fetch must be
# could-not-check (exit 6) with nothing installed; a `-k` on the curl call would pass it.
# T2: the same, with a HOME curl config that turns verification off — the script must not read
# the invoking user's curl config (curl -q), so the result is unchanged.
tls_case() {
  local label="$1" curlrc="$2" d
  d=$(case_dir "$(printf '%s' "$label" | cut -d' ' -f1)"); mkdir -p "$d/home"
  pins "$SG_ASSET $TAG $GOOD" "$d/pins"
  [ -n "$curlrc" ] && printf '%s\n' "$curlrc" > "$d/home/.curlrc"
  env -i HOME="$d/home" TMPDIR="$TMP" PATH="$NOCLI" bash "$SCRIPT" acquire --pins "$d/pins" --dest "$d/bin" \
    --release-home "$HOME_REPO" --base-url "$BASE" >"$d/r.out" 2>"$d/r.err"; local rc=$?
  if [ "$rc" -eq 6 ] && [ ! -e "$d/bin/statusgen" ]; then ok "$label"
  else no "$label" "want rc=6 + no binary; got rc=$rc bin=$(ls "$d/bin" 2>/dev/null) err=$(tr '\n' '|' < "$d/r.err")"; fi
}
tls_case "T1 an untrusted server certificate is could-not-check, nothing installed" ""
tls_case "T2 a user curl config that disables verification is ignored (curl -q)" "insecure"

# ------------------------------------------------------------------ D desk-tools tarball
d=$(case_dir D1)
mkdir -p "$d/stage/hooks"
printf '#!/bin/sh\necho deskboard\n' > "$d/stage/deskboard"; printf '#!/bin/sh\necho deskpr\n' > "$d/stage/deskpr"
printf '#!/bin/sh\n' > "$d/stage/hooks/pre-push"
tar -C "$d/stage" -czf "$d/$DT_ASSET" .
release "$REL" "$d/$DT_ASSET" "$DT_ASSET"
DT_SHA=$(sha "$d/$DT_ASSET")
pins "$DT_ASSET $TAG $DT_SHA" "$d/pins"
runp "$NOCLI" "$d/r" acquire --kind desk-tools --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "$BASE"; rc=$?
if [ "$rc" -eq 0 ] && [ -x "$d/bin/deskboard" ] && [ -x "$d/bin/deskpr" ]; then
  ok "D1 a verified desk-tools tarball installs its binaries"
else
  no "D1 a verified desk-tools tarball installs its binaries" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi
d=$(case_dir D2)
pins "$DT_ASSET $TAG $BAD" "$d/pins"
runp "$NOCLI" "$d/r" acquire --kind desk-tools --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "$BASE"; rc=$?
if [ "$rc" -eq 5 ] && [ -z "$(ls "$d/bin" 2>/dev/null)" ]; then
  ok "D2 a desk-tools digest mismatch installs nothing"
else
  no "D2 a desk-tools digest mismatch installs nothing" "rc=$rc bin=$(ls "$d/bin" 2>/dev/null)"
fi

d=$(case_dir D3)
# D3: a local install-copy failure part-way leaves --dest exactly as it was — the verified set is
# staged whole before anything moves into place. Simulated by an `install` that fails on deskpr.
# The folder never holds a link to the real one: the stub written below would go through it.
FAILFARM="$TMP/farm-failinstall"; farm "$FAILFARM" $(printf '%s\n' $BASE_TOOLS | grep -vx install) $SHA_TOOLS
[ ! -e "$FAILFARM/install" ] && [ ! -L "$FAILFARM/install" ] || { echo "FAIL: $FAILFARM/install is there already"; exit 1; }
REALINSTALL=$(command -v install)
printf '#!/bin/sh\nfor a in "$@"; do case "$a" in */deskpr) exit 1 ;; esac; done\nexec %s "$@"\n' "$REALINSTALL" > "$FAILFARM/install"; chmod +x "$FAILFARM/install"
pins "$DT_ASSET $TAG $DT_SHA" "$d/pins"
mkdir -p "$d/bin"; printf 'old\n' > "$d/bin/deskboard"; ( cd "$d/bin" && ls -la ) > "$d/before"
runp "$FAILFARM" "$d/r" acquire --kind desk-tools --pins "$d/pins" --dest "$d/bin" --release-home "$HOME_REPO" --base-url "$BASE"; rc=$?
( cd "$d/bin" && ls -la ) > "$d/after"
if [ "$rc" -eq 6 ] && [ "$(cat "$d/bin/deskboard")" = old ] && [ ! -e "$d/bin/deskpr" ] && [ -z "$(ls -A "$d/bin" | grep -v '^deskboard$')" ]; then
  ok "D3 a part-way install-copy failure leaves --dest untouched (no mixed set)"
else
  no "D3 a part-way install-copy failure leaves --dest untouched" "rc=$rc dest=$(ls -A "$d/bin" | tr '\n' ' ') deskboard=$(head -c 20 "$d/bin/deskboard")"
fi

# ------------------------------------------------------------------ P pin
MAN="$TMP/manifest.yaml"
cat > "$MAN" <<EOF
schema: paired-versions-v1
plugin: "0.0.0"
statusgen:
  release_home: $HOME_REPO
  tag: $TAG
  platforms:
    $plat: $SG_ASSET $TAG $GOOD
desk-tools:
  release_home: $HOME_REPO
  tag: $TAG
  platforms:
    $plat: $DT_ASSET $TAG $DT_SHA
EOF
d=$(case_dir P1)
runp "$NOCLI" "$d/r" pin --manifest "$MAN" --pins "$d/pins"; rc=$?
if [ "$rc" -eq 0 ] && grep -qx "$SG_ASSET $TAG $GOOD" "$d/pins"; then ok "P1 an absent pin line is written from the manifest"
else no "P1 an absent pin line is written from the manifest" "rc=$rc pins=$(cat "$d/pins" 2>/dev/null)"; fi
cp "$d/pins" "$d/pins.before"
runp "$NOCLI" "$d/r2" pin --manifest "$MAN" --pins "$d/pins"; rc=$?
if [ "$rc" -eq 0 ] && cmp -s "$d/pins" "$d/pins.before" && grep -q "left untouched" "$d/r2.out"; then ok "P2 an identical pin line is left untouched"
else no "P2 an identical pin line is left untouched" "rc=$rc"; fi
d=$(case_dir P3)
printf '# scaffold\n%s  REPLACE_WITH_TAG  REPLACE_WITH_SHA256_FROM_RELEASE_CHECKSUMS\n' "$SG_ASSET" > "$d/pins"
runp "$NOCLI" "$d/r" pin --manifest "$MAN" --pins "$d/pins"; rc=$?
if [ "$rc" -eq 0 ] && grep -qx "$SG_ASSET $TAG $GOOD" "$d/pins" && ! grep -q REPLACE_WITH "$d/pins"; then ok "P3 a scaffold placeholder line is replaced"
else no "P3 a scaffold placeholder line is replaced" "rc=$rc pins=$(tr '\n' '|' < "$d/pins")"; fi
d=$(case_dir P4)
printf '%s v0.0.1 %s\n' "$SG_ASSET" "$BAD" > "$d/pins"; cp "$d/pins" "$d/pins.before"
runp "$NOCLI" "$d/r" pin --manifest "$MAN" --pins "$d/pins"; rc=$?
if [ "$rc" -eq 5 ] && cmp -s "$d/pins" "$d/pins.before"; then ok "P4 a differing real pin line is refused, file untouched"
else no "P4 a differing real pin line is refused, file untouched" "rc=$rc"; fi

# init_placeholder <file> — the .assay-versions `statusgen init` writes, copied from the template
# init itself uses, so the fixture cannot drift from it and needs no Go toolchain to produce.
init_placeholder() { cp "$REPO/statusgen/scaffold/files/versions.tmpl" "$1"; }
# A manifest carrying every platform init's placeholder names, plus this host's.
MAN3="$TMP/manifest3.yaml"
{
  printf 'statusgen:\n  release_home: %s\n  tag: %s\n  platforms:\n' "$HOME_REPO" "$TAG"
  for p3 in darwin-arm64 darwin-amd64 linux-amd64; do
    [ "$p3" = "$plat" ] && continue
    printf '    %s: statusgen-%s %s %064d\n' "$p3" "$p3" "$TAG" 3
  done
  printf '    %s: %s %s %s\n' "$plat" "$SG_ASSET" "$TAG" "$GOOD"
  printf 'desk-tools:\n  platforms:\n    linux-amd64: desk-tools-linux-amd64.tar.gz %s %064d\n' "$TAG" 4
} > "$MAN3"
# The bare `statusgen` line takes the manifest's linux-amd64 digest by name, never this host's.
if [ "$plat" = linux-amd64 ]; then LSHA=$GOOD; else LSHA=$(printf '%064d' 3); fi
d=$(case_dir P5)
init_placeholder "$d/pins"
if ! grep -q '^statusgen  *REPLACE_WITH_TAG' "$d/pins"; then
  no "P5 fixture is init's real placeholder" "statusgen/scaffold/files/versions.tmpl holds no placeholder"
else
  runp "$NOCLI" "$d/r" pin --manifest "$MAN3" --pins "$d/pins"; rc=$?
  ntags=$(awk '$0 !~ /^[[:space:]]*#/ && NF {print $2}' "$d/pins" | sort -u | wc -l | tr -d ' ')
  if [ "$rc" -eq 0 ] && [ "$(grep -v '^[[:space:]]*#' "$d/pins" | grep -c REPLACE_WITH)" = 0 ] \
     && grep -qx "statusgen $TAG $LSHA" "$d/pins" && grep -qx "$SG_ASSET $TAG $GOOD" "$d/pins" \
     && grep -qx "desk-tools-linux-amd64.tar.gz $TAG $(printf '%064d' 4)" "$d/pins" && [ "$ntags" = 1 ]; then
    ok "P5 init's placeholder is filled whole (every platform line, the bare line from linux-amd64 and the desk-tools line, one tag)"
  else
    no "P5 init's placeholder is filled whole" "rc=$rc tags=$ntags pins=$(grep -v '^#' "$d/pins" | tr '\n' '|') err=$(tr '\n' '|' < "$d/r.err")"
  fi
fi
d=$(case_dir P6)
printf '%s REPLACE_WITH_TAG REPLACE_WITH_SHA256\nstatusgen-plan9-mips REPLACE_WITH_TAG REPLACE_WITH_SHA256\n' "$SG_ASSET" > "$d/pins"; cp "$d/pins" "$d/pins.before"
runp "$NOCLI" "$d/r" pin --manifest "$MAN3" --pins "$d/pins"; rc=$?
if [ "$rc" -eq 5 ] && cmp -s "$d/pins" "$d/pins.before" && grep -q 'statusgen-plan9-mips' "$d/r.err"; then
  ok "P6 a placeholder the manifest cannot fill refuses, naming it, file untouched"
else
  no "P6 an unfillable placeholder refuses" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi

# P6b — the desk-tools line of init's placeholder follows the same rule: a manifest without it refuses.
d=$(case_dir P6b)
init_placeholder "$d/pins"; cp "$d/pins" "$d/pins.before"
grep -v desk-tools "$MAN3" > "$d/manifest.yaml"
runp "$NOCLI" "$d/r" pin --manifest "$d/manifest.yaml" --pins "$d/pins"; rc=$?
if [ "$rc" -eq 5 ] && cmp -s "$d/pins" "$d/pins.before" && grep -q 'desk-tools-linux-amd64.tar.gz' "$d/r.err"; then
  ok "P6b a manifest without the desk-tools line refuses init's placeholder, naming it, file untouched"
else
  no "P6b an unfillable desk-tools placeholder refuses" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi

# P7 — the bare line is chosen by NAME, whatever --platform is: every platform carries a
# distinct digest, the pin runs as darwin-arm64, and the bare line must still be the
# statusgen-linux-amd64 digest (never darwin-arm64's, the platform being pinned).
MAN7="$TMP/manifest7.yaml"
D1=$(printf '1%.0s' $(seq 64)); D2=$(printf '2%.0s' $(seq 64)); D4=$(printf '4%.0s' $(seq 64)); D6=$(printf '6%.0s' $(seq 64))
printf 'statusgen:\n  release_home: %s\n  tag: %s\n  platforms:\n    darwin-arm64: statusgen-darwin-arm64 %s %s\n    darwin-amd64: statusgen-darwin-amd64 %s %s\n    linux-amd64: statusgen-linux-amd64 %s %s\n' \
  "$HOME_REPO" "$TAG" "$TAG" "$D1" "$TAG" "$D2" "$TAG" "$D6" > "$MAN7"
printf 'desk-tools:\n  platforms:\n    linux-amd64: desk-tools-linux-amd64.tar.gz %s %s\n' "$TAG" "$D4" >> "$MAN7"
d=$(case_dir P7)
init_placeholder "$d/pins"
runp "$NOCLI" "$d/r" pin --manifest "$MAN7" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 0 ] && grep -qx "statusgen $TAG $D6" "$d/pins" && grep -qx "statusgen-darwin-arm64 $TAG $D1" "$d/pins" \
   && ! grep -qx "statusgen $TAG $D1" "$d/pins"; then
  ok "P7 the bare line takes the statusgen-linux-amd64 digest by name, not the pinned platform's"
else
  no "P7 the bare line takes the linux-amd64 digest by name" "rc=$rc pins=$(grep -v '^#' "$d/pins" | tr '\n' '|') err=$(tr '\n' '|' < "$d/r.err")"
fi
# P8 — a manifest with no statusgen-linux-amd64 line cannot fill the bare line: the pin refuses
# naming it, the file stays byte-identical, and no other platform's digest is borrowed.
MAN8="$TMP/manifest8.yaml"
printf 'statusgen:\n  release_home: %s\n  tag: %s\n  platforms:\n    darwin-arm64: statusgen-darwin-arm64 %s %s\n' \
  "$HOME_REPO" "$TAG" "$TAG" "$D1" > "$MAN8"
d=$(case_dir P8)
printf 'statusgen-darwin-arm64  REPLACE_WITH_TAG  REPLACE_WITH_SHA256\nstatusgen  REPLACE_WITH_TAG  REPLACE_WITH_SHA256\n' > "$d/pins"; cp "$d/pins" "$d/pins.before"
runp "$NOCLI" "$d/r" pin --manifest "$MAN8" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 5 ] && cmp -s "$d/pins" "$d/pins.before" && grep -q 'statusgen-linux-amd64' "$d/r.err"; then
  ok "P8 no statusgen-linux-amd64 in the manifest: the bare line refuses, naming it, file untouched"
else
  no "P8 a bare line without a linux-amd64 manifest line refuses" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi

# P9-P15 — the umbrella line. A write into a file with no `assay` line records the release
# the pins come from, so the version marker reads known instead of could-not-determine.
MAN9="$TMP/manifest9.yaml"; UTAG="v9.9.9"
printf 'statusgen:\n  release_home: %s\n  tag: %s\n  platforms:\n    darwin-arm64: statusgen-darwin-arm64 %s %s\n    darwin-amd64: statusgen-darwin-amd64 %s %s\n    linux-amd64: statusgen-linux-amd64 %s %s\n' \
  "$HOME_REPO" "$UTAG" "$UTAG" "$D1" "$UTAG" "$D2" "$UTAG" "$D6" > "$MAN9"
printf 'desk-tools:\n  platforms:\n    linux-amd64: desk-tools-linux-amd64.tar.gz %s %s\n' "$UTAG" "$D4" >> "$MAN9"
first_data() { awk '$0 !~ /^[[:space:]]*(#|$)/ {print; exit}' "$1"; }
d=$(case_dir P9)
runp "$NOCLI" "$d/r" pin --manifest "$MAN9" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 0 ] && [ "$(first_data "$d/pins")" = "assay $UTAG" ] && [ "$(grep -c '^assay ' "$d/pins")" = 1 ] \
   && grep -qx "statusgen-darwin-arm64 $UTAG $D1" "$d/pins" && grep -q "recorded the umbrella line: assay $UTAG" "$d/r.out"; then
  ok "P9 a fresh pin on a bare-tag manifest records the umbrella line"
else
  no "P9 a fresh pin records the umbrella line" "rc=$rc pins=$(tr '\n' '|' < "$d/pins" 2>/dev/null) out=$(tr '\n' '|' < "$d/r.out")"
fi
d=$(case_dir P10)
init_placeholder "$d/pins"
runp "$NOCLI" "$d/r" pin --manifest "$MAN9" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 0 ] && [ "$(first_data "$d/pins")" = "assay $UTAG" ] && [ "$(grep -c '^assay ' "$d/pins")" = 1 ] \
   && grep -qx "statusgen $UTAG $D6" "$d/pins" && [ "$(grep -v '^[[:space:]]*#' "$d/pins" | grep -c REPLACE_WITH)" = 0 ]; then
  ok "P10 init's placeholder filled on a bare tag gains the umbrella line before its first data line"
else
  no "P10 init's placeholder gains the umbrella line" "rc=$rc pins=$(grep -v '^#' "$d/pins" | tr '\n' '|') err=$(tr '\n' '|' < "$d/r.err")"
fi
d=$(case_dir P11)
printf 'assay v9.9.8\nstatusgen-darwin-arm64 REPLACE_WITH_TAG REPLACE_WITH_SHA256\n' > "$d/pins"
runp "$NOCLI" "$d/r" pin --manifest "$MAN9" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 0 ] && [ "$(grep -c '^assay ' "$d/pins")" = 1 ] && grep -qx 'assay v9.9.8' "$d/pins" \
   && grep -qx "statusgen-darwin-arm64 $UTAG $D1" "$d/pins"; then
  ok "P11 an existing umbrella line is left untouched on a write"
else
  no "P11 an existing umbrella line is left untouched" "rc=$rc pins=$(tr '\n' '|' < "$d/pins")"
fi
d=$(case_dir P12)
printf 'statusgen-darwin-arm64 %s %s\n' "$UTAG" "$D1" > "$d/pins"; cp "$d/pins" "$d/pins.before"
runp "$NOCLI" "$d/r" pin --manifest "$MAN9" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 0 ] && cmp -s "$d/pins" "$d/pins.before" && grep -q "already pinned, left untouched" "$d/r.out"; then
  ok "P12 nothing to change: the file stays byte-identical (no umbrella line added)"
else
  no "P12 an untouched file stays byte-identical" "rc=$rc pins=$(tr '\n' '|' < "$d/pins")"
fi
d=$(case_dir P13)
printf 'desk-tools-linux-amd64 v9.9.8 %s\n' "$DT_SHA" > "$d/pins"
runp "$NOCLI" "$d/r" pin --manifest "$MAN9" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 0 ] && ! grep -q '^assay ' "$d/pins" && grep -qx "statusgen-darwin-arm64 $UTAG $D1" "$d/pins" \
   && grep -q "no umbrella line recorded: desk-tools-linux-amd64" "$d/r.out"; then
  ok "P13 a line on another tag blocks the umbrella line, and the reason is printed"
else
  no "P13 an off-tag line blocks the umbrella line" "rc=$rc pins=$(tr '\n' '|' < "$d/pins") out=$(tr '\n' '|' < "$d/r.out")"
fi
if ! grep -q '^assay ' "$TMP/case-P1/pins" && ! grep -q '^assay ' "$TMP/case-P3/pins"; then
  ok "P14 a non-bare manifest tag ($TAG) never records an umbrella line"
else
  no "P14 a non-bare tag records no umbrella line" "P1=$(tr '\n' '|' < "$TMP/case-P1/pins")"
fi
# P15 — the common re-install: the umbrella line is already on the manifest's tag, so the
# insert's guard is the only thing standing between a write and a duplicate `assay` line.
d=$(case_dir P15)
printf 'assay %s\nstatusgen-darwin-arm64 REPLACE_WITH_TAG REPLACE_WITH_SHA256\n' "$UTAG" > "$d/pins"
runp "$NOCLI" "$d/r" pin --manifest "$MAN9" --pins "$d/pins" --platform darwin-arm64; rc=$?
if [ "$rc" -eq 0 ] && [ "$(grep -c '^assay ' "$d/pins")" = 1 ] && grep -qx "assay $UTAG" "$d/pins" \
   && grep -qx "statusgen-darwin-arm64 $UTAG $D1" "$d/pins"; then
  ok "P15 an existing umbrella line on the manifest's tag stays the only one after a write"
else
  no "P15 an on-tag umbrella line is not duplicated" "rc=$rc pins=$(tr '\n' '|' < "$d/pins")"
fi

# ------------------------------------------------------------------ C classify
mkrepo() { mkdir -p "$1"; git -C "$1" init -q; git -C "$1" remote add origin "https://gitlab.example.com/example-org/example-repo.git"; }
d=$(case_dir C1); mkrepo "$d/repo"
runp "$NOCLI" "$d/r" classify --root "$d/repo"; rc=$?
[ "$rc" -eq 0 ] && grep -q '^assay-install: fresh' "$d/r.out" && ok "C1 an empty repo classifies fresh" || no "C1 an empty repo classifies fresh" "rc=$rc"
mkdir -p "$d/repo/docs/streams/svc"; echo x > "$d/repo/docs/streams/svc/README.md"
runp "$NOCLI" "$d/r2" classify --root "$d/repo"; rc=$?
[ "$rc" -eq 0 ] && grep -q '^assay-install: partial' "$d/r2.out" && ok "C2 streams without a pin classifies partial" || no "C2 streams without a pin classifies partial" "rc=$rc"
printf 'statusgen-linux-amd64  REPLACE_WITH_TAG  REPLACE_WITH_SHA256_FROM_RELEASE_CHECKSUMS\n' > "$d/repo/.assay-versions"
runp "$NOCLI" "$d/r3" classify --root "$d/repo"; rc=$?
[ "$rc" -eq 0 ] && grep -q '^assay-install: partial' "$d/r3.out" && ok "C3 a placeholder pin is not an adoption (partial)" || no "C3 a placeholder pin is not an adoption (partial)" "rc=$rc"
printf 'statusgen-linux-amd64 v1.2.3 %s\n' "$GOOD" > "$d/repo/.assay-versions"
runp "$NOCLI" "$d/r4" classify --root "$d/repo"; rc=$?
[ "$rc" -eq 5 ] && grep -q 'already adopted' "$d/r4.err" && ok "C4 streams + a real pin classifies adopted and REFUSES" || no "C4 streams + a real pin classifies adopted and REFUSES" "rc=$rc err=$(tr '\n' '|' < "$d/r4.err")"

# ------------------------------------------------------------------ R rehearse (stub statusgen)
d=$(case_dir R1); mkrepo "$d/repo"; echo "# example" > "$d/repo/README.md"
( cd "$d/repo" && find . -path ./.git -prune -o -type f -print | sort ) > "$d/before"
runp "$NOCLI" "$d/r" rehearse --target "$d/repo" --manifest "$MAN" --base-url "$BASE" --workdir "$d/work"; rc=$?
( cd "$d/repo" && find . -path ./.git -prune -o -type f -print | sort ) > "$d/after"
if [ "$rc" -eq 0 ] \
   && grep -q 'command -v gh   -> (absent)' "$d/r.out" && grep -q 'command -v glab -> (absent)' "$d/r.out" \
   && grep -q "verified: sha256 $GOOD" "$d/r.out" && grep -q 'scaffolded: .gitlab-ci.yml' "$d/r.out" \
   && grep -q 'rehearsal PROVEN' "$d/r.out" && cmp -s "$d/before" "$d/after" && [ -d "$d/work/repo" ]; then
  ok "R1 rehearse: GitLab-remote target, no forge CLI, acquired + verified + scaffolded + proven; real target untouched"
else
  no "R1 rehearse end to end" "rc=$rc out=$(tr '\n' '|' < "$d/r.out") err=$(tr '\n' '|' < "$d/r.err")"
fi

d=$(case_dir R2); mkrepo "$d/repo"
mkdir -p "$d/repo/docs/streams/svc"; echo x > "$d/repo/docs/streams/svc/README.md"
printf '%s %s %s\n' "$SG_ASSET" "$TAG" "$GOOD" > "$d/repo/.assay-versions"
runp "$NOCLI" "$d/r" rehearse --target "$d/repo" --manifest "$MAN" --base-url "$BASE" --workdir "$d/work"; rc=$?
if [ "$rc" -eq 5 ] && grep -q 'already adopted' "$d/r.err" && [ ! -e "$d/work/.assay-bin/statusgen" ]; then
  ok "R2 rehearse on an already-adopted repo REFUSES before acquiring anything"
else
  no "R2 rehearse on an already-adopted repo REFUSES" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
fi

d=$(case_dir R3); mkrepo "$d/repo"
LIAR="$TMP/statusgen-liar"; stub_statusgen "$LIAR" "v6.6.6"
REL2="$SRV/rel2"; release "$REL2" "$LIAR" "$SG_ASSET"
LIAR_SHA=$(sha "$LIAR")
sed "s/$GOOD/$LIAR_SHA/" "$MAN" > "$d/manifest.yaml"
runp "$NOCLI" "$d/r" rehearse --target "$d/repo" --manifest "$d/manifest.yaml" --base-url "https://127.0.0.1:$PORT/rel2" --workdir "$d/work"; rc=$?
if [ "$rc" -eq 5 ] && grep -q "verified: sha256 $LIAR_SHA" "$d/r.out" && grep -q 'NOT proven' "$d/r.err"; then
  ok "R3 a digest-verified binary that does not name the pinned tag fails the proof (second layer)"
else
  no "R3 second-layer proof" "rc=$rc out=$(tr '\n' '|' < "$d/r.out") err=$(tr '\n' '|' < "$d/r.err")"
fi

# ------------------------------------------------------------------ REAL (opt-in)
if [ "$REAL" -eq 1 ]; then
  d=$(case_dir REAL)
  REALTAG="v0.0.0-rehearsal"
  if ! command -v go >/dev/null 2>&1; then
    no "REAL rehearse with the real statusgen" "could-not-check: no Go toolchain on PATH to build statusgen"
  elif ! (cd "$REPO/statusgen" && go build -ldflags "-X main.statusgenVersion=$REALTAG" -o "$d/statusgen-real" .); then
    no "REAL rehearse with the real statusgen" "could-not-check: go build of statusgen failed"
  else
    RR="$SRV/real"; mkdir -p "$RR/$HOME_REPO/releases/download/$REALTAG"
    cp "$d/statusgen-real" "$RR/$HOME_REPO/releases/download/$REALTAG/$SG_ASSET"
    RSHA=$(sha "$d/statusgen-real")
    printf 'statusgen:\n  release_home: %s\n  tag: %s\n  platforms:\n    %s: %s %s %s\n' \
      "$HOME_REPO" "$REALTAG" "$plat" "$SG_ASSET" "$REALTAG" "$RSHA" > "$d/manifest.yaml"
    mkrepo "$d/repo"
    runp "$NOCLI" "$d/r" rehearse --target "$d/repo" --manifest "$d/manifest.yaml" --base-url "https://127.0.0.1:$PORT/real" --workdir "$d/work"; rc=$?
    cat "$d/r.out"
    if [ "$rc" -eq 0 ] && [ -f "$d/work/repo/.gitlab-ci.yml" ] && [ -d "$d/work/repo/docs/streams/repo" ] && grep -q "statusgen --version -> $REALTAG" "$d/r.out"; then
      ok "REAL rehearse: real statusgen acquired + verified, init scaffolded .gitlab-ci.yml, --version == $REALTAG, --lint == 0"
    else
      no "REAL rehearse with the real statusgen" "rc=$rc err=$(tr '\n' '|' < "$d/r.err")"
    fi
    # REAL2 — the PARTIAL path: a target `statusgen init` already scaffolded (its four-line
    # placeholder .assay-versions included). The rehearsal must fill the placeholder whole and
    # PROVE — a half-filled pin file trips --lint's same-tag check.
    d2=$(case_dir REAL2); mkrepo "$d2/repo"
    "$d/statusgen-real" init --root "$d2/repo" >/dev/null 2>&1
    {
      printf 'statusgen:\n  release_home: %s\n  tag: %s\n  platforms:\n' "$HOME_REPO" "$REALTAG"
      for p3 in darwin-arm64 darwin-amd64 linux-amd64; do
        [ "$p3" = "$plat" ] && continue
        printf '    %s: statusgen-%s %s %064d\n' "$p3" "$p3" "$REALTAG" 3
      done
      printf '    %s: %s %s %s\n' "$plat" "$SG_ASSET" "$REALTAG" "$RSHA"
    } > "$d2/manifest.yaml"
    runp "$NOCLI" "$d2/r" rehearse --target "$d2/repo" --manifest "$d2/manifest.yaml" --base-url "https://127.0.0.1:$PORT/real" --workdir "$d2/work"; rc=$?
    if [ "$rc" -eq 0 ] && grep -q '^assay-install: partial' "$d2/r.out" && grep -q 'rehearsal PROVEN' "$d2/r.out"; then
      ok "REAL2 rehearse on an init-scaffolded (partial) target fills the placeholder whole and is PROVEN"
    else
      no "REAL2 partial-path rehearse" "rc=$rc err=$(tr '\n' '|' < "$d2/r.err" | cut -c1-600)"
    fi
  fi
fi

printf '\n%d passed, %d failed\n' "$pass" "$fail"
[ "$REAL" -eq 1 ] || printf 'REAL case not selected (default run) — run with --real for the real-statusgen rehearsal\n'
[ "$fail" -eq 0 ]
