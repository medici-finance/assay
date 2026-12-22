#!/usr/bin/env bash
# Offline, network-free unit test for the release-time aggregation (aggregate.py).
# Builds throwaway fragment directories + CHANGELOG files under a temp dir. No
# cluster, no GitHub.
#
# Default impl is ../aggregate.py. Point AGG_IMPL at testdata/old-aggregate.py to
# see the fragment cases fail against the retired (Unreleased-only) engine — the
# committed fail-first evidence:
#   AGG_IMPL=testdata/old-aggregate.py ./aggregate_test.sh   # RED on A1..A4, C1..C5
#   ./aggregate_test.sh                                       # all green
#
# The C cases are external-contributor credit (contributor-trust/09). They are
# red against the retired engine because it has no `credits` subcommand and no
# `--credits` option at all. Note the diagnostics say `rc: N`, never `rc=N` —
# a caller greps this output for its own `echo rc=$?`, and a failure message
# carrying that token would answer the wrong question.
set -uo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AGG="${AGG_IMPL:-$here/aggregate.py}"
case "$AGG" in /*) ;; *) AGG="$here/$AGG" ;; esac

pass=0; fail=0
ok()  { echo "ok   - $1"; pass=$((pass+1)); }
bad() { echo "FAIL - $1"; fail=$((fail+1)); }

# T1 (checked at the end): the suite writes nothing under its own directory.
# A verify bracket refuses any row that changes the checkout, git-ignored files
# included, so every scratch file this suite makes must live under TMPDIR. The
# marker sits outside the tree; anything under $here newer than it was written
# by this run.
T1_MARK="$(mktemp "${TMPDIR:-/tmp}/clagg-mark-XXXXXX")"
sleep 1

# Empty Unreleased so only fragments feed the aggregate (except where a case
# writes a residual bullet in).
CL_EMPTY=$'# Changelog\n\n## Unreleased\n\n## v0.1.0 — 2026-01-01\n\n### Added\n- seed\n'

newcase() {
  D="$(mktemp -d "${TMPDIR:-/tmp}/clagg-XXXXXX")"
  mkdir -p "$D/changelog"
  printf '%s' "$CL_EMPTY" > "$D/CHANGELOG.md"
}

# A1: fragments aggregate into highlights (new). Retired engine refuses (exit 2)
#     because it never reads changelog/ and Unreleased is empty.
newcase
echo '- `alpha` added.' > "$D/changelog/a.md"
echo '- `bravo` added.' > "$D/changelog/b.md"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" 2>/dev/null)"; rc=$?
if [ "$rc" = 0 ] && grep -q 'alpha' <<<"$out" && grep -q 'bravo' <<<"$out"; then
  ok "A1 fragments aggregate into highlights"
else
  bad "A1 fragments aggregate into highlights (rc: $rc)"
fi

# A2: sorted + de-duped within a bucket.
newcase
printf '### Added\n- zeta.\n- alpha.\n' > "$D/changelog/one.md"
printf '### Added\n- alpha.\n- mid.\n' > "$D/changelog/two.md"   # 'alpha.' duplicated
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" 2>/dev/null)"; rc=$?
# expect exactly one 'alpha.' and order alpha < mid < zeta
n_alpha="$(grep -c -- '- alpha\.' <<<"$out")"
order="$(grep -E '^- ' <<<"$out" | tr -d ' ')"
if [ "$rc" = 0 ] && [ "$n_alpha" = 1 ] && [ "$order" = $'-alpha.\n-mid.\n-zeta.' ]; then
  ok "A2 sorted + de-duped"
else
  bad "A2 sorted + de-duped (rc: $rc n_alpha=$n_alpha)"; printf '%s\n' "$out"
fi

# A3: buckets separated + emitted in Added/Fixed/Changed order; unbucketed → Changed.
newcase
printf '### Fixed\n- a bug.\n' > "$D/changelog/fix.md"
printf '%s\n' '- no bucket here.' > "$D/changelog/plain.md"   # defaults to Changed
printf '### Added\n- a feature.\n' > "$D/changelog/add.md"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" 2>/dev/null)"; rc=$?
seq="$(grep -E '^### ' <<<"$out" | tr '\n' ',')"
if [ "$rc" = 0 ] && [ "$seq" = "### Added,### Fixed,### Changed," ] && grep -q 'no bucket here' <<<"$out"; then
  ok "A3 bucket separation + order + default-Changed"
else
  bad "A3 bucket separation (rc: $rc seq=$seq)"; printf '%s\n' "$out"
fi

# A4: the cutover fold — a residual Unreleased bullet is aggregated alongside
#     fragments (new). Retired engine would emit ONLY the residual, dropping the
#     fragment.
newcase
printf '# Changelog\n\n## Unreleased\n\n### Changed\n- residual cutover bullet.\n\n## v0.1.0 — 2026-01-01\n\n### Added\n- seed\n' > "$D/CHANGELOG.md"
echo '- `charlie` from a fragment.' > "$D/changelog/c.md"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" 2>/dev/null)"; rc=$?
if [ "$rc" = 0 ] && grep -q 'residual cutover bullet' <<<"$out" && grep -q 'charlie' <<<"$out"; then
  ok "A4 cutover fold (residual Unreleased + fragment)"
else
  bad "A4 cutover fold (rc: $rc)"; printf '%s\n' "$out"
fi

# A5: empty — no fragments and empty Unreleased → REFUSE (exit 2). Same for new
#     and retired; asserts the empty-fragments refusal is preserved.
newcase
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" 2>/dev/null)"; rc=$?
if [ "$rc" = 2 ]; then ok "A5 empty refuses (exit 2)"; else bad "A5 empty refuses (got rc: $rc)"; fi

# A6: roll rewrites CHANGELOG.md — Unreleased emptied to the pointer, dated
#     section inserted with the aggregate. (roll is new-engine only.)
if [ "$(basename "$AGG")" = "aggregate.py" ]; then
  newcase
  echo '- `delta` shipped.' > "$D/changelog/d.md"
  python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 >/dev/null 2>&1; rc=$?
  body="$(cat "$D/CHANGELOG.md")"
  if [ "$rc" = 0 ] \
     && grep -q '## v0.2.0 — 2026-02-02' <<<"$body" \
     && grep -q 'delta' <<<"$body" \
     && grep -q 'one-file-per-PR fragments' <<<"$body" \
     && ! awk '/^## Unreleased/{f=1;next} f&&/^## /{exit} f&&/^[[:space:]]*- /{print}' <<<"$body" | grep -q .; then
    ok "A6 roll: Unreleased emptied, dated section inserted"
  else
    bad "A6 roll (rc: $rc)"; printf '%s\n' "$body"
  fi
else
  echo "ok   - A6 roll (skipped for retired impl)"; pass=$((pass+1))
fi

# ---------------------------------------------------------------------------
# CREDIT CASES (contributor-trust/09). The release notes name the external
# author a fork change came from. The git half (fragment -> adding commit ->
# merge commit -> PR number) is `aggregate.py credits`; the forge half (PR ->
# author login -> external? opted out?) is the workflow step, whose identity
# and opt-out decisions are `credit-identity.sh`. `highlights`/`roll` only ever
# READ the resulting map, so these cases stay offline and network-free.
#
# All four aggregate cases assert rc=0 from `highlights` over a FRAGMENT set,
# which the retired engine refuses (exit 2) — so they are red under
# AGG_IMPL=testdata/old-aggregate.py, the committed fail-first evidence.
# ---------------------------------------------------------------------------
IDENT="$here/credit-identity.sh"

# C1: an external-authored fragment carries the credit suffix on its bullet.
newcase
printf '### Fixed\n- `widget` no longer drops the last frame.\n' > "$D/changelog/pr-1234-widget.md"
printf 'pr-1234-widget.md\t@octocat-example\n' > "$D/credits.map"
ident="$(ASSAY_TRUSTED_LOGINS='maintainer-example:11' \
         ASSAY_HUMAN_LOGIN_MAP='driver:driver-example' \
         ASSAY_TRUSTED_BOT_SLUGS='worker=worker-app-example:22' \
         bash "$IDENT" classify octocat-example /dev/null 2>/dev/null)"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" --credits "$D/credits.map" 2>/dev/null)"; rc=$?
if [ "$rc" = 0 ] \
   && [ "$ident" = "credit" ] \
   && grep -q 'no longer drops the last frame' <<<"$out" \
   && grep -q 'thanks @octocat-example' <<<"$out"; then
  ok "C1 external-authored fragment: bullets carry the 'thanks @<login>' credit"
else
  bad "C1 external-authored fragment: no 'thanks @<login>' credit (rc: $rc ident=$ident)"; printf '%s\n' "$out"
fi

# C2: NEGATIVE CONTROL — a roster-authored fragment is credited to nobody. The
#     forge half classifies the author as roster-known and therefore writes no
#     map line; the aggregate appends nothing.
newcase
printf '### Added\n- roster-authored change.\n' > "$D/changelog/roster.md"
printf '### Added\n- outside change.\n' > "$D/changelog/outside.md"
printf 'outside.md\t@octocat-example\n' > "$D/credits.map"
ident="$(ASSAY_TRUSTED_LOGINS='maintainer-example:11' \
         ASSAY_HUMAN_LOGIN_MAP='driver:driver-example' \
         ASSAY_TRUSTED_BOT_SLUGS='worker=worker-app-example:22' \
         bash "$IDENT" classify maintainer-example /dev/null 2>/dev/null)"
ident_bot="$(ASSAY_TRUSTED_LOGINS='maintainer-example:11' \
             ASSAY_HUMAN_LOGIN_MAP='driver:driver-example' \
             ASSAY_TRUSTED_BOT_SLUGS='worker=worker-app-example:22' \
             bash "$IDENT" classify 'worker-app-example[bot]' /dev/null 2>/dev/null)"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" --credits "$D/credits.map" 2>/dev/null)"; rc=$?
roster_line="$(grep -- '- roster-authored change\.' <<<"$out" || true)"
if [ "$rc" = 0 ] \
   && [ "$ident" = "skip:roster" ] && [ "$ident_bot" = "skip:bot" ] \
   && [ -n "$roster_line" ] \
   && ! grep -q 'thanks' <<<"$roster_line" \
   && grep -q 'outside change\..*thanks @octocat-example' <<<"$out"; then
  ok "C2 roster-authored fragment is NOT credited (negative control)"
else
  bad "C2 roster-authored not credited (rc: $rc ident=$ident ident_bot=$ident_bot)"; printf '%s\n' "$out"
fi

# C2b: a `[bot]` login is skipped even when the bot roster does NOT list it —
#      the dry-run of the v1.0.7 release ran against a repo variable carrying
#      only one of six house Apps and credited the other five as external.
ident_unlisted="$(ASSAY_TRUSTED_LOGINS='maintainer-example:11' \
                  ASSAY_TRUSTED_BOT_SLUGS='reviewer=reviewer-app-example:33' \
                  bash "$IDENT" classify 'worker-app-example[bot]' /dev/null 2>/dev/null)"
if [ "$ident_unlisted" = "skip:bot" ]; then
  ok "C2b an unlisted [bot] login is never credited"
else
  bad "C2b unlisted [bot] login classified as '$ident_unlisted', expected skip:bot"
fi

# C3: the documented opt-out marker in the PR body suppresses the credit. The
#     forge half records the opt-out explicitly in the map (never an omission),
#     and the aggregate appends nothing for it.
newcase
printf '### Fixed\n- opted-out change.\n' > "$D/changelog/optout.md"
printf 'A change from a fork.\n\n<!-- changelog-credit: no -->\n' > "$D/body.md"
ident="$(ASSAY_TRUSTED_LOGINS='maintainer-example:11' \
         ASSAY_HUMAN_LOGIN_MAP='driver:driver-example' \
         ASSAY_TRUSTED_BOT_SLUGS='worker=worker-app-example:22' \
         bash "$IDENT" classify octocat-example "$D/body.md" 2>/dev/null)"
printf 'optout.md\topt-out\n' > "$D/credits.map"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" --credits "$D/credits.map" 2>/dev/null)"; rc=$?
if [ "$rc" = 0 ] \
   && [ "$ident" = "skip:opt-out" ] \
   && grep -q 'opted-out change' <<<"$out" \
   && ! grep -q 'thanks' <<<"$out"; then
  ok "C3 the opt-out marker suppresses the credit"
else
  bad "C3 opt-out suppresses the credit (rc: $rc ident=$ident)"; printf '%s\n' "$out"
fi

# C4: an UNRESOLVABLE fragment aggregates uncredited and the run still exits 0 —
#     a credit never fails a cut. Covers all three unresolved map values and a
#     map naming a fragment that no longer exists.
newcase
printf '### Changed\n- unresolvable change.\n' > "$D/changelog/orphan.md"
printf '# credits map\norphan.md\tunresolved\ngone.md\t@octocat-example\n' > "$D/credits.map"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" --credits "$D/credits.map" 2>/dev/null)"; rc=$?
out2="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" --credits "$D/nonexistent.map" 2>/dev/null)"; rc2=$?
# Byte-identical to the uncredited run: a map that credits nothing changes nothing.
plain="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" 2>/dev/null)"; rc3=$?
if [ "$rc" = 0 ] && [ "$rc2" = 0 ] && [ "$rc3" = 0 ] \
   && grep -q 'unresolvable change' <<<"$out" \
   && ! grep -q 'thanks' <<<"$out" \
   && [ "$out" = "$plain" ] && [ "$out2" = "$plain" ]; then
  ok "C4 unresolvable fragment aggregates uncredited, exit 0"
else
  bad "C4 unresolvable aggregates uncredited (rc: $rc rc2: $rc2 rc3: $rc3)"; printf '%s\n' "$out"
fi

# C5: `credits` resolves fragment -> PR number over a real fixture repository
#     with a real merge commit, and reports an EXPLICIT unresolved marker (never
#     an omission) for a fragment it cannot map. The fixture is built here,
#     under TMPDIR and never inside the checkout (see T1).
FIX="$(mktemp -d "${TMPDIR:-/tmp}/clagg-XXXXXX")/credits-fixture-repo"
bash "$here/testdata/make-credits-fixture.sh" "$FIX" >/dev/null 2>&1 || true
out="$(python3 "$AGG" credits "$FIX/changelog" 2>/dev/null)"; rc=$?
if [ "$rc" = 0 ] \
   && grep -q '^merged-via-merge-commit\.md	4242$' <<<"$out" \
   && grep -q '^merged-via-squash\.md	4343$' <<<"$out" \
   && grep -q '^never-merged\.md	unresolved$' <<<"$out"; then
  ok "C5 credits resolves the PR number from git alone, unresolved marked explicitly"
else
  bad "C5 credits resolution (rc: $rc)"; printf '%s\n' "$out"
fi

# C6: a SQUASH-landed fragment is credited to the pull request named in its own
#     adding commit's subject — NOT to an unrelated pull request that merged
#     above it afterwards. This is the v1.0.7 dry-run defect
#     (medici-finance/assay run 34729832126): reading the ancestry-path merges
#     before the adding commit's own subject collapsed unrelated fragments onto
#     whatever recent merge happened to sit above them.
if [ "$rc" = 0 ] \
   && grep -q '^squash-then-unrelated-merge\.md	5151$' <<<"$out" \
   && ! grep -q '^squash-then-unrelated-merge\.md	9999$' <<<"$out"; then
  ok "C6 squash landing credits its own (#N), never the unrelated later merge"
else
  bad "C6 squash landing vs later unrelated merge (rc: $rc)"; printf '%s\n' "$out"
fi

# C7: the unrelated later merge does not launder a credit onto a fragment it
#     never carried. `never-merged.md` now has a merge commit above it on the
#     ancestry path; its SECOND parent does not contain the adding commit, so
#     the fragment stays explicitly unresolved.
if [ "$rc" = 0 ] \
   && grep -q '^never-merged\.md	unresolved$' <<<"$out" \
   && ! grep -q '^never-merged\.md	9999$' <<<"$out" \
   && grep -q '^merged-via-merge-commit\.md	4242$' <<<"$out"; then
  ok "C7 a later unrelated merge credits nobody; the true merge landing still resolves"
else
  bad "C7 later-merge containment test (rc: $rc)"; printf '%s\n' "$out"
fi

# F1/F2: the FLAT-FRAGMENT contract (assay#4186). The aggregator reads exactly the
#     top-level changelog/*.md — the layout check.sh enforces. F1: every top-level
#     fragment (including slugs that look like branch paths once flattened) is
#     read. F2: a fragment in a subdirectory is NOT read, which is precisely why
#     check.sh refuses to let a PR add one.
newcase
echo '- `topone` shipped.' > "$D/changelog/topone.md"
echo '- `toptwo` shipped.' > "$D/changelog/issue-4186.md"
echo '- `topthree` shipped.' > "$D/changelog/assay--issue-4186-flat.md"
mkdir -p "$D/changelog/feat"
echo '- `nestedone` shipped.' > "$D/changelog/feat/nested.md"
out="$(python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" 2>/dev/null)"; rc=$?
if [ "$rc" = 0 ] && grep -q 'topone' <<<"$out" && grep -q 'toptwo' <<<"$out" && grep -q 'topthree' <<<"$out"; then
  ok "F1 every top-level fragment is aggregated"
else
  bad "F1 every top-level fragment is aggregated (rc: $rc)"; printf '%s\n' "$out"
fi
if ! grep -q 'nestedone' <<<"$out"; then
  ok "F2 a nested fragment is not aggregated (hence refused at the gate)"
else
  bad "F2 a nested fragment is not aggregated"
fi

# R1..R6: `roll --at-ref` / `--clear` / duplicate-tag refusal (assay#2605).
#     The roll used to aggregate every fragment in the working tree and the
#     caller then deleted every one, so a fragment that merged AFTER the tag was
#     filed under the wrong version and lost. These cases run in a throwaway git
#     repo (git is local, so the test stays offline). They are new-engine only:
#     the retired engine (testdata/old-aggregate.py) is skipped, like A6; point
#     AGG_IMPL at a pre-fix copy NAMED aggregate.py to see R1..R5 go red.
rollrepo() {
  # A repo with README + two fragments committed and tagged v0.2.0, then one
  # more fragment committed AFTER the tag (the late arrival).
  newcase
  git -C "$D" init -q
  printf 'readme\n' > "$D/changelog/README.md"
  echo '- `early-one` shipped.' > "$D/changelog/early-one.md"
  printf '### Fixed\n- `early-two` fixed.\n' > "$D/changelog/early-two.md"
  git -C "$D" add -A
  git -C "$D" -c user.name=t -c user.email=t@example.invalid commit -q -m seed
  git -C "$D" tag v0.2.0
  echo '- `late-one` shipped after the tag.' > "$D/changelog/late-one.md"
  git -C "$D" add -A
  git -C "$D" -c user.name=t -c user.email=t@example.invalid commit -q -m late
}
if [ "$(basename "$AGG")" = "aggregate.py" ]; then
  # R1: a fragment present at the ref is rolled AND cleared; README is kept.
  rollrepo
  out="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 --clear 2>&1)"; rc=$?
  sec="$(awk '/^## v0.2.0/{f=1;next} /^## /{f=0} f' "$D/CHANGELOG.md")"
  if [ "$rc" = 0 ] && grep -q 'early-one' <<<"$sec" && grep -q 'early-two' <<<"$sec" \
     && [ ! -e "$D/changelog/early-one.md" ] && [ ! -e "$D/changelog/early-two.md" ] \
     && [ -e "$D/changelog/README.md" ] \
     && grep -q 'removed .*early-one.md' <<<"$out" && grep -q 'removed .*early-two.md' <<<"$out" \
     && ! grep -q 'removed .*README.md' <<<"$out"; then
    ok "R1 fragment present at the ref is rolled and cleared (README kept)"
  else
    bad "R1 at-ref roll + clear (rc: $rc)"; printf '%s\n' "$out"; printf '%s\n' "$sec"
  fi

  # R2: a post-ref fragment stays on disk, out of the section and unlisted,
  #     while the at-ref fragments ARE rolled — a no-op roll cannot satisfy this.
  rollrepo
  out="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 --clear 2>&1)"; rc=$?
  sec="$(awk '/^## v0.2.0/{f=1;next} /^## /{f=0} f' "$D/CHANGELOG.md")"
  if [ "$rc" = 0 ] && grep -q 'early-one' <<<"$sec" && ! grep -q 'late-one' "$D/CHANGELOG.md" \
     && [ -e "$D/changelog/late-one.md" ] && [ ! -e "$D/changelog/early-one.md" ] \
     && ! grep -q 'removed .*late-one' <<<"$out"; then
    ok "R2 post-ref fragment stays on disk and out of the section"
  else
    bad "R2 post-ref fragment untouched (rc: $rc)"; ls "$D/changelog"
  fi

  # R3: an unresolvable ref fails closed (exit 4), nothing changed, no fallback.
  rollrepo
  before="$(cd "$D" && cat CHANGELOG.md && ls changelog)"
  out="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v9.9.9 --clear 2>&1)"; rc=$?
  after="$(cd "$D" && cat CHANGELOG.md && ls changelog)"
  if [ "$rc" = 4 ] && [ "$before" = "$after" ] && grep -q 'v9.9.9' <<<"$out"; then
    ok "R3 unresolvable ref fails closed (rc 4, files unchanged)"
  else
    bad "R3 unresolvable ref (rc: $rc)"; printf '%s\n' "$out"
  fi

  # R3b: a fragment dir outside any git work tree also fails closed.
  newcase
  echo '- `loose` shipped.' > "$D/changelog/loose.md"
  out="$(GIT_CEILING_DIRECTORIES="$(dirname "$D")" python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 2>&1)"; rc=$?
  if [ "$rc" = 4 ] && [ -e "$D/changelog/loose.md" ] && ! grep -q 'v0.2.0' "$D/CHANGELOG.md"; then
    ok "R3b not a git work tree fails closed (rc 4)"
  else
    bad "R3b outside a work tree (rc: $rc)"; printf '%s\n' "$out"
  fi

  # R3c: an option-shaped ref is refused, never handed to git.
  rollrepo
  out="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref=--all 2>&1)"; rc=$?
  if [ "$rc" = 4 ] && [ -e "$D/changelog/early-one.md" ]; then
    ok "R3c option-shaped ref refused (rc 4)"
  else
    bad "R3c option-shaped ref (rc: $rc)"; printf '%s\n' "$out"
  fi

  # R3d: a ref carrying shell metacharacters is quoted, never interpreted: git
  #      cannot resolve it (rc 4) and the injected command does not run.
  rollrepo
  evil="v0.2.0';touch $D/pwned;'"
  out="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref "$evil" 2>&1)"; rc=$?
  evil2='$(touch '"$D"'/pwned2)'
  out2="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref "$evil2" 2>&1)"; rc2=$?
  if [ "$rc" = 4 ] && [ "$rc2" = 4 ] && [ ! -e "$D/pwned" ] && [ ! -e "$D/pwned2" ] \
     && [ -e "$D/changelog/early-one.md" ]; then
    ok "R3d shell-shaped ref is quoted, not run (rc 4, no side effect)"
  else
    bad "R3d shell-shaped ref (rc: $rc rc2: $rc2)"; printf '%s\n%s\n' "$out" "$out2"; ls "$D"
  fi

  # R3e: git that cannot be run fails closed (rc 4, files unchanged) AND is
  #      reported as "cannot run git": the shell's exit 127 must not pass for
  #      "not a work tree" or "cannot resolve the ref". Both git calls are
  #      covered: (a) no git on PATH, so rev-parse gets 127; (b) a stand-in git
  #      that answers rev-parse but exits 127 on ls-tree.
  rollrepo
  py="$(command -v python3)"; realgit="$(command -v git)"
  out="$(PATH=/nonexistent "$py" "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 --clear 2>&1)"; rc=$?
  fake="$(mktemp -d "${TMPDIR:-/tmp}/clagg-XXXXXX")"
  printf '#!/bin/sh\ncase " $* " in *" ls-tree "*) exit 127;; esac\nexec "%s" "$@"\n' "$realgit" > "$fake/git"
  chmod +x "$fake/git"
  outb="$(PATH="$fake:$PATH" python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 --clear 2>&1)"; rcb=$?
  if [ "$rc" = 4 ] && grep -q 'cannot run git' <<<"$out" \
     && [ "$rcb" = 4 ] && grep -q 'cannot run git' <<<"$outb" \
     && [ -e "$D/changelog/early-one.md" ] && ! grep -q 'v0.2.0' "$D/CHANGELOG.md"; then
    ok "R3e git not runnable fails closed as 'cannot run git' (rc 4, files unchanged)"
  else
    bad "R3e git not runnable (rc: $rc rcb: $rcb)"; printf '%s\n%s\n' "$out" "$outb"
  fi

  # R3f: a work tree whose path holds a space and a single quote still
  #      resolves: every path handed to git is quoted, so the roll succeeds.
  rollrepo
  odd="$(mktemp -d "${TMPDIR:-/tmp}/clagg-XXXXXX")/it's a dir"
  mv "$D" "$odd"; D="$odd"
  out="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 2>&1)"; rc=$?
  if [ "$rc" = 0 ] && grep -q 'early-one' "$D/CHANGELOG.md" && ! grep -q 'late-one' "$D/CHANGELOG.md"; then
    ok "R3f quoted work-tree path resolves at the ref"
  else
    bad "R3f odd work-tree path (rc: $rc)"; printf '%s\n' "$out"
  fi

  # R3g: a fragment dir whose name holds a single quote and a dollar sign is
  #      quoted as the ls-tree path spec: the roll reads it at the ref and the
  #      text in the name never runs.
  newcase
  fd="$D/frag's \$(touch pwned3)"
  mkdir -p "$fd"
  echo '- `spec-early` shipped.' > "$fd/spec-early.md"
  git -C "$D" init -q
  git -C "$D" add -A
  git -C "$D" -c user.name=t -c user.email=t@example.invalid commit -q -m seed
  git -C "$D" tag v0.2.0
  echo '- `spec-late` shipped after the tag.' > "$fd/spec-late.md"
  out="$(cd "$D" && python3 "$AGG" roll "$fd" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 2>&1)"; rc=$?
  if [ "$rc" = 0 ] && grep -q 'spec-early' "$D/CHANGELOG.md" && ! grep -q 'spec-late' "$D/CHANGELOG.md" \
     && [ ! -e "$D/pwned3" ]; then
    ok "R3g quoted fragment-dir path spec resolves at the ref"
  else
    bad "R3g odd fragment-dir name (rc: $rc)"; printf '%s\n' "$out"
  fi

  # R4: a duplicate `## <tag>` section is refused (exit 3), every file unchanged.
  rollrepo
  python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 --at-ref v0.2.0 >/dev/null 2>&1
  before="$(cd "$D" && cat CHANGELOG.md && ls changelog)"
  out="$(python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-03 --at-ref v0.2.0 --clear 2>&1)"; rc=$?
  after="$(cd "$D" && cat CHANGELOG.md && ls changelog)"
  n="$(grep -c '^## v0.2.0' "$D/CHANGELOG.md")"
  if [ "$rc" = 3 ] && [ "$before" = "$after" ] && [ "$n" = 1 ]; then
    ok "R4 duplicate tag section refused (rc 3, files unchanged)"
  else
    bad "R4 duplicate tag (rc: $rc n=$n)"; printf '%s\n' "$out"
  fi

  # R4b: the duplicate refusal needs no ref and no flags — it is the no-flag path too.
  newcase
  echo '- `dup` shipped.' > "$D/changelog/dup.md"
  python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-02 >/dev/null 2>&1
  before="$(cat "$D/CHANGELOG.md")"
  python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-03 >/dev/null 2>&1; rc=$?
  if [ "$rc" = 3 ] && [ "$before" = "$(cat "$D/CHANGELOG.md")" ] && [ -e "$D/changelog/dup.md" ]; then
    ok "R4b duplicate tag refused on the no-flag path"
  else
    bad "R4b duplicate tag, no flags (rc: $rc)"
  fi

  # R4d: tag section present AND nothing to aggregate -> rc 2 (not 3), files
  #      unchanged. A retry after a concurrent roll must read 2.
  newcase
  printf '# Changelog\n\n## Unreleased\n\n## v0.2.0 — 2026-02-02\n\n### Added\n- rolled\n\n## v0.1.0 — 2026-01-01\n' > "$D/CHANGELOG.md"
  printf 'readme\n' > "$D/changelog/README.md"
  before="$(cat "$D/CHANGELOG.md")"
  python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.0 2026-02-03 >/dev/null 2>&1; rc1=$?
  if [ "$rc1" = 2 ] && [ "$before" = "$(cat "$D/CHANGELOG.md")" ] && [ -e "$D/changelog/README.md" ]; then
    ok "R4d duplicate tag with no fragments reads rc 2, files unchanged"
  else
    bad "R4d empty set + existing section (rc: $rc1)"
  fi

  # R4c: a tag that merely PREFIXES an existing heading is not a duplicate.
  newcase
  printf '# Changelog\n\n## Unreleased\n\n## v0.2.10 — 2026-01-05\n\n### Added\n- seed\n' > "$D/CHANGELOG.md"
  echo '- `pfx` shipped.' > "$D/changelog/pfx.md"
  python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.2.1 2026-02-02 >/dev/null 2>&1; rc=$?
  if [ "$rc" = 0 ] && grep -q '^## v0.2.1 ' "$D/CHANGELOG.md"; then
    ok "R4c a prefix of an existing tag is not a duplicate"
  else
    bad "R4c prefix tag (rc: $rc)"
  fi

  # R5: the new flags are refused on the other subcommands.
  newcase
  echo '- `x` shipped.' > "$D/changelog/x.md"
  python3 "$AGG" highlights "$D/changelog" "$D/CHANGELOG.md" --clear >/dev/null 2>&1; rc1=$?
  python3 "$AGG" credits "$D/changelog" --at-ref HEAD >/dev/null 2>&1; rc2=$?
  if [ "$rc1" = 2 ] && [ "$rc2" = 2 ] && [ -e "$D/changelog/x.md" ]; then
    ok "R5 --clear/--at-ref refused outside roll"
  else
    bad "R5 flags outside roll (rc: $rc1 rc2: $rc2)"
  fi
else
  echo "ok   - R1..R5 at-ref/clear/duplicate (skipped for retired impl)"; pass=$((pass+1))
fi

# R6: with neither new flag, roll keeps its old behaviour — every fragment is
#     aggregated, none is removed (the caller still owns the delete), exit 0.
rollrepo
python3 "$AGG" roll "$D/changelog" "$D/CHANGELOG.md" v0.3.0 2026-03-03 >/dev/null 2>&1; rc=$?
sec="$(awk '/^## v0.3.0/{f=1;next} /^## /{f=0} f' "$D/CHANGELOG.md")"
if [ "$rc" = 0 ] && grep -q 'early-one' <<<"$sec" && grep -q 'late-one' <<<"$sec" \
   && [ -e "$D/changelog/early-one.md" ] && [ -e "$D/changelog/late-one.md" ]; then
  ok "R6 no-flag roll aggregates everything and removes nothing"
else
  bad "R6 no-flag roll (rc: $rc)"; printf '%s\n' "$sec"
fi

# B1/B2: the fixture builder writes only where it is safe to. B1: a
#     caller-supplied path inside this checkout is refused (exit 2) and nothing
#     is created there. B2: a caller-supplied directory that holds anything but
#     an earlier fixture is refused (exit 2) and left as it was — the builder
#     rebuilds by deleting its target, so it must never delete a stranger's.
#     B3: rebuilding over its own earlier fixture at a caller path succeeds.
MK="$here/testdata/make-credits-fixture.sh"
top="$(git -C "$here" rev-parse --show-toplevel 2>/dev/null)"
if [ -n "$top" ]; then
  b1="$here/testdata/b1-in-tree-fixture"
  bash "$MK" "$b1" >/dev/null 2>&1; rc=$?
  if [ "$rc" = 2 ] && [ ! -e "$b1" ]; then
    ok "B1 builder refuses a path inside the checkout (rc 2, nothing made)"
  else
    bad "B1 builder in-tree path (rc: $rc)"; rm -rf "$b1"
  fi
else
  bad "B1 could-not-check: $here is not in a git work tree"
fi
b2="$(mktemp -d "${TMPDIR:-/tmp}/clagg-XXXXXX")"
printf 'keep\n' > "$b2/keep.txt"
bash "$MK" "$b2" >/dev/null 2>&1; rc=$?
if [ "$rc" = 2 ] && [ "$(cat "$b2/keep.txt" 2>/dev/null)" = keep ] && [ ! -e "$b2/.git" ]; then
  ok "B2 builder refuses a non-fixture directory and leaves it intact"
else
  bad "B2 builder foreign directory (rc: $rc)"
fi
b3="$(mktemp -d "${TMPDIR:-/tmp}/clagg-XXXXXX")/fx"
bash "$MK" "$b3" >/dev/null 2>&1; rc=$?
printed="$(bash "$MK" "$b3" 2>/dev/null)"; rc2=$?
if [ "$rc" = 0 ] && [ "$rc2" = 0 ] && [ -f "$b3/changelog/never-merged.md" ] \
   && [ "$printed" = "$(cd "$(dirname "$b3")" && pwd -P)/fx" ]; then
  ok "B3 builder rebuilds its own fixture at a caller path and prints it"
else
  bad "B3 builder rebuild at caller path (rc: $rc rc2: $rc2)"
fi

# T1: see the marker at the top.
written="$(find "$here" -newer "$T1_MARK" -print 2>/dev/null)"
if [ -z "$written" ]; then
  ok "T1 the suite wrote nothing under its own directory"
else
  bad "T1 the suite wrote under its own directory:"; printf '%s\n' "$written" | head -5
fi

echo "---"
echo "aggregate_test: $pass passed, $fail failed (impl: $AGG)"
[ "$fail" = 0 ]
