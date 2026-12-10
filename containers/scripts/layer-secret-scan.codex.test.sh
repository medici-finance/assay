#!/bin/sh
# The two qualified Codex executable matches (#8644, #8646). A local docker
# stand-in serves real layer tars; no daemon, downloads, or credentials are
# needed. The key prefixes are split so this source contains no complete
# key-shaped string.
#
# The scan qualifies each match only when the image path, the file's sha256 and
# the whole matched span are all exact. A fixture file cannot have the pinned
# executable's digest, so each case runs a copy of the scan whose one pinned
# digest line is replaced with the digest the case names. Only that line
# changes, and the copy must differ from the scan. The full layer scan of the
# built image is the check against the real executable.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
SCAN=${LAYER_SECRET_SCAN:-$HERE/layer-secret-scan.sh}
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"
cat > "$WORK/bin/docker" <<'SH'
#!/bin/sh
case "$1" in
  history) printf '%s\n' "$CODEX_HISTORY" ;;
  inspect) printf '[{"Config":{"Labels":{"fixture":"%s"}}}]\n' "$CODEX_CONFIG" ;;
  save)
    while [ $# -gt 0 ]; do
      [ "$1" = -o ] && exec cp "$CODEX_ARCHIVE" "$2"
      shift
    done
    exit 1 ;;
  *) exit 1 ;;
esac
SH
chmod 755 "$WORK/bin/docker"
export CODEX_ARCHIVE="$WORK/image.tar"
export PATH="$WORK/bin:$PATH"

# The site #8644 and #8646 qualify, recorded here independently of the scan.
SITE=opt/assay/codex/node_modules/@openai/codex-linux-x64/vendor/x86_64-unknown-linux-musl/bin/codex
PINNED=b76a027d6b210f9a8da7aaf321dd235c700f0ef7a794d4a5314b9af6c134f0f0
PAT_SPAN="github_pat_"GITHUB_TOKENGH_ENTERPRISE_TOKENGITHUB_ENTERPRISE_TOKENsk
ANT_SPAN="sk-"ant-sk-or-event
KEY="sk-"FAKE000000000000000000000000000TESTONLY
fail=0

pass() { echo "PASS codex: $1"; }
bad() { echo "FAIL codex: $1" >&2; fail=1; }

sha() {
  if command -v sha256sum >/dev/null 2>&1; then
    _s=$(sha256sum < "$1")
  else
    _s=$(shasum -a 256 < "$1")
  fi
  printf '%s\n' "${_s%% *}"
}

# rekey <sha256>: $WORK/scan.sh is the scan with its pinned digest replaced.
rekey() {
  NEW="$1" awk '
    index($0, "CODEX_SHA256=") == 1 && length($0) == 77 {
      print "CODEX_SHA256=" ENVIRON["NEW"]; hits++; next
    }
    { print }
    END { if (hits != 1) exit 3 }
  ' "$SCAN" > "$WORK/scan.sh" || {
    echo "COULD-NOT-CHECK: the scan has no single pinned CODEX_SHA256 line" >&2
    exit 2
  }
  if [ "$1" != "$PINNED" ] && cmp -s "$SCAN" "$WORK/scan.sh"; then
    echo "COULD-NOT-CHECK: the rekeyed scan is unchanged" >&2
    exit 2
  fi
}

fresh() {
  rm -rf "$WORK/l1" "$WORK/l2" "$WORK/archive"
  mkdir -p "$WORK/l1" "$WORK/l2" "$WORK/archive"
  CODEX_HISTORY='COPY fixture /' CODEX_CONFIG=clean
  export CODEX_HISTORY CODEX_CONFIG
}
put() { # <layer> <relative image path> <string>...
  dest="$WORK/$1/$2"
  shift 2
  mkdir -p "$(dirname "$dest")"
  printf 'ELF-fixture\000' > "$dest"
  printf '%s\000' "$@" >> "$dest"
}
check() { # <name> <expected exit> <scan> [required output]
  layers=
  for l in l1 l2; do
    [ -n "$(ls -A "$WORK/$l")" ] || continue
    COPYFILE_DISABLE=1 tar -cf "$WORK/archive/$l.tar" -C "$WORK/$l" .
    layers="$layers${layers:+,}\"$l.tar\""
  done
  printf '[{"Config":"config.json","Layers":[%s]}]\n' "$layers" > "$WORK/archive/manifest.json"
  printf '{}\n' > "$WORK/archive/config.json"
  COPYFILE_DISABLE=1 tar -cf "$CODEX_ARCHIVE" -C "$WORK/archive" .
  rc=0
  sh "$3" codex-fixture > "$WORK/out" 2>&1 || rc=$?
  if [ "$rc" -eq "$2" ] && { [ $# -lt 4 ] || grep -qF "$4" "$WORK/out"; }; then
    pass "$1"
  else
    bad "$1 (expected $2, got $rc)"
    cat "$WORK/out" >&2
  fi
}

# The scan keys the same digest this test records.
if grep -qx "CODEX_SHA256=$PINNED" "$SCAN"; then
  pass 'scan keys the pinned digest'
else
  bad 'scan keys the pinned digest'
fi

# site_cases <tag> <span>: the positive case and every negative case for one
# qualified span. Each case name starts with the tag.
site_cases() {
  t=$1 SPAN=$2

  # The qualified site, all three keys exact.
  fresh
  put l1 "$SITE" "$SPAN"
  rekey "$(sha "$WORK/l1/$SITE")"
  check "$t: exact qualified site" 0 "$WORK/scan.sh" 'clean:'
  # The same fixture against the real scan: its digest is not the pinned one.
  check "$t: fixture digest not pinned" 1 "$SCAN" "/$SITE"

  # (a) a different match in the same file, under that file's own digest.
  for case in after before changed extended pem; do
    fresh
    case "$case" in
      after) put l1 "$SITE" "$SPAN" "$KEY" ;;
      before) put l1 "$SITE" "$KEY" "$SPAN" ;;
      changed) put l1 "$SITE" "${SPAN%?}Z" ;;
      extended) put l1 "$SITE" "${SPAN}X" ;;
      pem) put l1 "$SITE" "$SPAN" "BEGIN TESTING FAKE PRIVATE"' KEY' ;;
    esac
    rekey "$(sha "$WORK/l1/$SITE")"
    check "$t: different match: $case" 1 "$WORK/scan.sh" "/$SITE"
  done

  # (b) the same match in different content: the digest no longer agrees.
  fresh
  put l1 "$SITE" "$SPAN"
  rekey "$(sha "$WORK/l1/$SITE")"
  printf 'changed' >> "$WORK/l1/$SITE"
  check "$t: different content" 1 "$WORK/scan.sh" "/$SITE"

  # (c) the same bytes at another path.
  for other in usr/local/bin/codex \
    opt/assay/codex/node_modules/@openai/codex-linux-x64/vendor/x86_64-unknown-linux-musl/bin/codex-code-mode-host \
    "$SITE.bak"; do
    fresh
    put l1 "$other" "$SPAN"
    rekey "$(sha "$WORK/l1/$other")"
    check "$t: different path: /$other" 1 "$WORK/scan.sh" "/$other"
  done

  # (d) the match in image history: build history, the image config, and an
  # earlier layer that a later layer replaces with the qualified file.
  fresh
  put l1 "$SITE" "$SPAN"
  rekey "$(sha "$WORK/l1/$SITE")"
  CODEX_HISTORY="RUN echo $SPAN"
  check "$t: image history: build history" 1 "$WORK/scan.sh" 'build history'
  fresh
  put l1 "$SITE" "$SPAN"
  rekey "$(sha "$WORK/l1/$SITE")"
  CODEX_CONFIG=$SPAN
  check "$t: image history: image config" 1 "$WORK/scan.sh" 'image config'
  fresh
  put l1 "$SITE" "$SPAN" older-build
  put l2 "$SITE" "$SPAN"
  rekey "$(sha "$WORK/l2/$SITE")"
  check "$t: image history: earlier layer" 1 "$WORK/scan.sh" 'layer blob: l1.tar'

  # The qualified site does not finish the scan of other files.
  fresh
  put l1 "$SITE" "$SPAN"
  put l1 opt/app/other "$KEY"
  rekey "$(sha "$WORK/l1/$SITE")"
  check "$t: other file still scanned" 1 "$WORK/scan.sh" '/opt/app/other'
}

# regression: #8644 — the token-prefix span.
site_cases pat "$PAT_SPAN"
# regression: #8646 — the ignored model-key prefix span.
site_cases ant "$ANT_SPAN"

# The pinned executable carries both spans; together they pass, and a third
# match beside them still fails.
fresh
put l1 "$SITE" "$PAT_SPAN" "$ANT_SPAN"
rekey "$(sha "$WORK/l1/$SITE")"
check 'both spans: exact qualified site' 0 "$WORK/scan.sh" 'clean:'
fresh
put l1 "$SITE" "$PAT_SPAN" "$ANT_SPAN" "$KEY"
rekey "$(sha "$WORK/l1/$SITE")"
check 'both spans: third match' 1 "$WORK/scan.sh" "/$SITE"

exit "$fail"
