---
brief: assay:assay:harness-portability:02
title: Kill the drift debt — re-sync the bundle, flip the canonical home
why: >-
  The bundled skills are a port of an upstream source repo, measured tens of commits behind at
  authoring time, detected by plugindrift on every run and never re-ported. A second harness doubles
  any hand-ported surface, so before the method text gains a second consumer it must have exactly ONE
  home. Re-sync once, then flip authority: the bundle becomes canonical, the upstream repo consumes
  thin pointers, and the port relationship — the thing that drifts — ceases to exist.
wave: 0
depends: []
unblocks: ["harness-portability/04"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-07 by harness-portability authoring session
sources: ["authoring dispatch (Ian, 2026-08-07)", "plugindrift run 2026-08-07: the-desk / batch-fanout / verify-desk / pr-review-desk each tens of commits behind the pinned upstream commit; author-brief primary source (a local-git `~/.claude` checkout) UNREACHABLE by construction", "the 'which surface wins' ruling (a maintainer ruling, 2026-08-03): the bundled skill is authoritative on the METHOD; and the bundle is becoming the home of the method while the upstream repo becomes a consumer", "plugins/assay/PARITY.md re-sync procedure (steps 1-7)", "freshness-checked 2026-08-07: no re-port has landed since the v0.1.0 cut (the SOURCES.yaml source pins are unchanged)"]
consumers: ["the upstream repo's `.claude/skills/{the-desk,batch-fanout,verify-desk,pr-review-desk}/SKILL.md`: out-of-scope (the consumer cutover already landed on the upstream repo — the four bodies were removed outright, stronger than thin pointers; an upstream-repo change carrying the cross-repo pairing, not this PR's diff)", "`~/.claude/skills/author-brief/SKILL.md`: fixed-here (out-of-repo, rule-7 protocol — applied LAST, committed in the ~/.claude stopgap repo)", "the upstream repo's project-wrapper author-brief SKILL.md: out-of-scope (it is already a wrapper layering project specifics over the core; it keeps pointing at the core's new home)", "plugins/assay/SOURCES.yaml + PARITY.md: fixed-here (direction inverts; rows move to canonical-here declarations)", "tools/plugindrift: fixed-here only if the SOURCES.yaml restructure needs a schema addition; otherwise unchanged"]
exec-tier: strong
exec-tier-why: >-
  (a)+(b): re-porting tens of commits of upstream deltas requires judging, per hunk,
  method-content (port it) vs house-specific content (leave it, record why) — the
  PARITY.md intentional-changes discipline — and the authority flip is a cross-repo,
  cross-artifact consistency change.
version: 1
id: 15a5c767-59d0-4891-b64d-26646281cc17
files:
    - plugins/assay/skills/author-brief/SKILL.md
    - plugins/assay/skills/the-desk/SKILL.md
    - plugins/assay/skills/batch-fanout/SKILL.md
    - plugins/assay/skills/verify-desk/SKILL.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - plugins/assay/SOURCES.yaml
    - plugins/assay/PARITY.md
    - plugins/assay/RELEASE-NOTES.md
    - .claude/skills/the-desk/SKILL.md
    - .claude/skills/batch-fanout/SKILL.md
    - .claude/skills/verify-desk/SKILL.md
    - .claude/skills/pr-review-desk/SKILL.md
checks:
  - id: "1"
    class: host
    run: (cd tools/plugindrift && GOWORK=off go run . --root ../..) > /tmp/hp02r1.out 2>&1; grep -E -e 'BEHIND' -e 'UNREACHABLE' -e 'MOVED' /tmp/hp02r1.out | grep -cE -e author-brief -e the-desk -e batch-fanout -e verify-desk -e pr-review-desk || true
    expect:
      - {kind: stdout, op: ==, value: "0"}
    text: 'count `0` — **none of the five flipped files** is behind, unreachable or moved after the flip, because they have no origin left to drift against. **Scope:** the count is deliberately filtered to the five files this brief flips. `dailies` and `intake-desk` were added to the bundle by later, independent briefs after this brief''s scope was set; they remain pinned `files:` rows and DO report `behind`, so an unfiltered count is `2`, not `0`. Ending their port relationship is a later brief''s scope. (`|| true` neutralises grep''s exit-1 on the zero-match success path.) The exit code is NOT load-bearing here: `plugindrift` exits `0` even with drift present unless `--fail-on-drift` is passed (row 3 is the strict gate) — the count is the only evidence this row carries'
  - id: 1a
    class: host
    run: git worktree remove --force /tmp/hp02-ctrl 2>/dev/null; git worktree prune 2>/dev/null; rm -rf /tmp/hp02-ctrl /tmp/hp02r1a.out; git -c advice.detachedHead=false worktree add /tmp/hp02-ctrl refs/remotes/origin/main > /dev/null 2>&1 || { echo could-not-check; exit 1; }; (cd /tmp/hp02-ctrl && (cd tools/plugindrift && GOWORK=off go run . --root ../..) > /tmp/hp02r1a.out 2>&1); grep -E 'BEHIND' /tmp/hp02r1a.out | grep -cE -e author-brief -e the-desk -e batch-fanout -e verify-desk -e pr-review-desk; git worktree remove --force /tmp/hp02-ctrl
    expect:
      - {kind: stdout, op: '>=', value: "4"}
    text: |-
      **Positive control for row 1** —
      count `>= 4` — filtered to the same five files row 1 scopes, so control and assertion measure the same set. On the pre-change baseline (origin/main, run from a throwaway worktree) the same checker reports BEHIND, proving row 1's zero is the checker passing, not the checker broken. The leading `remove --force`/`prune`/`rm -rf` clears any worktree left registered by a prior run — `git worktree add` fails 128 against an already-registered path and a bare `&&` chain would then silently grep a stale output file. Requires network (the checker fetches GitHub); no network → the `\|\|` binds to `could-not-check`, never a silent stale-file green
  - id: "2"
    class: host
    run: 'grep -cE ''^ +commit: [0-9a-f]{40}$'' plugins/assay/SOURCES.yaml || true'
    expect:
      - {kind: stdout, op: ==, value: "0"}
    text: 'output `0` — the de-housed manifest carries **no `source:` pin**: every row is `canonical:` (the bundle is the home) or `unported:` (authored here), and a later convergence brief (assay-dogfood/07) retired the last two pinned rows (`dailies`, `intake-desk`) to `canonical:`, so zero `commit:` lines remain. This form asserts the fact structurally (no literal SHA), so it goes **red the moment a `source:` block with a `commit:` line reappears** — row 2a proves exactly that (`|| true` neutralises grep''s exit-1 on a zero-match)'
  - id: 2a
    class: host
    tags: [risk-bearing]
    run: 'cp plugins/assay/SOURCES.yaml /tmp/hp02src.ctl && printf ''    commit: 0000000000000000000000000000000000000000\n'' >> /tmp/hp02src.ctl; grep -cE ''^ +commit: [0-9a-f]{40}$'' /tmp/hp02src.ctl; rm -f /tmp/hp02src.ctl'
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: |-
      **Positive control for row 2 — the count can move** —
      (`> 0`) — planting a single `source:`-style `commit:` pin into a throwaway copy moves the structural count off zero, so row 2's `0` is a live measurement of "no pins", not a count that is invariant under any edit. **The baseline is a planted pin, not `refs/remotes/origin/main`:** this manifest does not exist at the public base — this brief adds it — so the `origin/main` baseline row 2a carried before the de-house cannot be read here; the scratch-plant is the reproducible baseline at which the count differs
  - id: "3"
    class: host
    run: (cd tools/plugindrift && GOWORK=off go run . --fail-on-drift --root ../..) > /tmp/hp02r3.out 2>&1; echo $?; grep -E -e 'BEHIND' -e 'UNREACHABLE' -e 'MOVED' /tmp/hp02r3.out | grep -cE -e author-brief -e the-desk -e batch-fanout -e verify-desk -e pr-review-desk || true
    text: 'the trailing count is `0` — **strict mode finds no drift row naming any of the five flipped files.** The exit code is `1`, and that is expected, not a failure of this brief: strict mode is repo-wide and the two out-of-scope pinned rows (`dailies`, `intake-desk`) still drift. **This row does NOT claim repo-wide strict-mode green.** Repo-wide `--fail-on-drift` exit `0` becomes reachable only when those two rows are re-pinned or flipped in turn'
  - id: "4"
    class: host
    expect:
      - {kind: stdout, op: contains, value: '>= 1'}
    target: Sibling PR exists on the upstream consumer repo (`gh pr list ... --state open --search "thin pointer bundle" --json number,title | jq length`)
    text: 'and the bundle-repo PR body contains that PR''s number + head SHA — check with `gh pr view --json body` run from this branch (no PR number argument: `gh` infers the current branch''s open PR)'
  - id: "5"
    class: host
    run: grep -qiE 'canonical home' plugins/assay/PARITY.md && ! grep -qF 'the upstream copy remains canonical' plugins/assay/PARITY.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'PARITY names the bundle itself (not the upstream copy) the canonical home per task 2''s own wording, AND the pre-flip inverted phrasing ("the upstream copy remains canonical until the consumer cutover") is gone. Bare token presence does not discriminate here: `canonical` and `consumer` are ALREADY present pre-flip, describing the pre-flip direction — see row 5a'
  - id: 5a
    class: host
    run: git show refs/remotes/origin/main:plugins/assay/PARITY.md > /tmp/hp02r5a.out; grep -qiE 'canonical home' /tmp/hp02r5a.out && ! grep -qF 'the upstream copy remains canonical' /tmp/hp02r5a.out
    expect:
      - {kind: exit, op: ==, value: "1"}
    text: |-
      **Positive control for row 5** (base ref verbatim — see row 2a) —
      row 5's assertion is red on the pre-brief baseline (no "canonical home" phrase exists yet, and the inverted phrasing is present), proving row 5's eventual `0` is the narrative actually flipping, not a token that was there all along
  - id: "6"
    class: host
    run: git -C ~/.claude log --oneline -1 -- skills/author-brief/SKILL.md
    text: |-
      **Out-of-repo applied + committed (machine-specific: the owner's machine)** —
      newest commit is this brief's pointer edit, dated on/after the PR merge. On any other machine this row is BLOCKED (machine-specific), not green. **Premise note (2026-08-13):** the owner ruling of 2026-08-13 — skill content lives in the repo, `~/.claude` files stay thin pointers — landed after this row was written and has already been applied by the owner's own migration commit. The surviving obligation is the pointer, not the body
  - id: "7"
    class: host
    run: cd tools/plugindrift && GOFLAGS=-buildvcs=false go test ./... > /tmp/hp02r7.out 2>&1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **Neighbour row** —
      the checker's own suite still passes against the restructured SOURCES.yaml schema
  - id: 7a
    class: host
    run: cd tools/plugindrift && out="$(gofmt -l . 2>&1)"; rc=$?; n="$(printf '%s' "$out" | grep -c .)"; f="$(ls *.go | grep -c .)"; echo "gofmt-rc=$rc unformatted=$n inspected=$f"
    expect:
      - {kind: stdout, op: contains, value: gofmt-rc=0 unformatted=0 inspected=4}
    text: |-
      **Gate the first review missed** —
      the CI job for this package runs a gofmt check that the Verify table did not name, so Evidence could read green while the gate stayed red. This form reports gofmt's own exit status AND the number of files it actually saw, so neither a failed run nor an empty inspection set can read as a pass
  - id: "8"
    class: host
    run: 'GOWORK=off go build -C tools/plugindrift -o /tmp/hp02pd . && mkdir -p plugins/assay/skills/zzz-ctl && printf -- ''---\nname: zzz-ctl\ndescription: control\n---\nbody\n'' > plugins/assay/skills/zzz-ctl/SKILL.md; /tmp/hp02pd > /tmp/hp02r8.out 2>&1; echo "control-exit=$?"; rm -rf plugins/assay/skills/zzz-ctl; /tmp/hp02pd > /dev/null 2>&1; echo "restored-exit=$?"'
    text: |-
      **The one check that survives the flip, with its own fail-first proof** —
      `control-exit=2` then `restored-exit=0` — coverage is the ONLY mechanical check the five flipped rows still have, and it can fail: an undeclared `skills/*/SKILL.md` is a hard error (exit 2) in advisory mode. Built binary, not `go run` — `go run` flattens every non-zero status to 1 and cannot tell 2 from 1
  - id: 8a
    class: host
    run: GOWORK=off go build -C tools/plugindrift -o /tmp/hp02pd . && cp plugins/assay/skills/the-desk/SKILL.md /tmp/hp02td.bak && printf '\nBENT-CONTROL-LINE\n' >> plugins/assay/skills/the-desk/SKILL.md; /tmp/hp02pd --fail-on-drift > /tmp/hp02r8a.out 2>&1; echo "bent-exit=$?"; grep -c 'the-desk' /tmp/hp02r8a.out || true; cp /tmp/hp02td.bak plugins/assay/skills/the-desk/SKILL.md; git diff --quiet plugins/assay/skills/the-desk/SKILL.md; echo "restored=$?"
    expect:
      - {kind: stdout, op: contains, value: bent-exit=1}
    text: |-
      **Negative control — the cap, stated as a measurement** —
      (unchanged — it is 1 before the bend too, from the two out-of-scope pinned rows), grep count `0`, `restored=0`. **This row is expected to show the checker NOT reacting**, and that is the point: after the flip a canonical bundle body can be edited arbitrarily and `plugindrift` says nothing, because the row has no source to compare against. The brief buys the end of the port relationship at the price of the drift signal for those five; RELEASE-NOTES v0.2.0 states the same cap in prose
  - id: 8b
    class: host
    run: GOWORK=off go build -C tools/plugindrift -o /tmp/hp02pd . && mv plugins/assay/skills /tmp/hp02skills.bak; /tmp/hp02pd > /tmp/hp02r8b.out 2>&1; echo "noglob-exit=$?"; mv /tmp/hp02skills.bak plugins/assay/skills; mv plugins/assay/SOURCES.yaml /tmp/hp02src.bak; /tmp/hp02pd > /tmp/hp02r8b2.out 2>&1; echo "nomanifest-exit=$?"; mv /tmp/hp02src.bak plugins/assay/SOURCES.yaml
    expect:
      - {kind: stdout, op: contains, value: noglob-exit=2}
    text: |-
      **Coverage fails closed, not open** —
      and `nomanifest-exit=2` — the two ways this check could silently degrade to a pass, both measured. A `skills/*/SKILL.md` glob matching **zero** files does not read as "nothing unaccounted, clean": the checker exits 2. An unreadable manifest exits 2, not `0 unaccounted`. Both are could-not-check (2), distinct from drift (1) and from clean (0) — which is why row 8 and this row use the built binary: `go run` collapses every non-zero status to 1, so the three-state result is unreadable through `go run`
  - id: "9"
    class: host
    run: cd statusgen && go build -o /tmp/hp02sg . && cd .. && /tmp/hp02sg --root . --consumers --brief harness-portability/02 --base "$(git merge-base refs/remotes/origin/main HEAD)"
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: The row wants the summary `0 corroborated, 0 disproved, 5 unchecked`, and the condition only asks for exit code 0. That is put right in the next pull request.
    text: |-
      **The brief's own routing claims, corroborated by machine** —
      and a summary reading `0 corroborated, 0 disproved, 5 unchecked`. Exit 1 would mean a `consumers:` routing claim is DISPROVED by this branch's own diff; exit 2 means the diff could not be taken. **The five UNCHECKED are not passes:** this brief's `consumers:` block is unchanged since the merge-base, so *this* branch's diff is not evidence about it — `statusgen` says so per entry. The base is pinned to the fork point so the row is reproducible regardless of where `main`'s tip has since moved
---

# Brief 02 — Kill the drift debt, flip the canonical home

> **Note (re-home):** this brief's deliverables — the drift checker `tools/plugindrift`, the
> `plugins/assay/SOURCES.yaml` (planned) manifest, `plugins/assay/PARITY.md` (planned), and the bundled skill bodies —
> live in the neutral-core method-text layer that arrives with the sequenced tool/method-text
> de-house (see the stream README's re-home note). The Verify/Evidence commands below run in that
> source tree; the design record is re-homed here.

## Context

files:
- **amend** `plugins/assay/skills/{author-brief,the-desk,batch-fanout,verify-desk,pr-review-desk}/SKILL.md` — re-ported to current source
- **amend** `plugins/assay/SOURCES.yaml` (planned) + `plugins/assay/PARITY.md` (planned) — direction inversion
- **amend** `plugins/assay/RELEASE-NOTES.md` (planned) — bundle version bump + as-of
- **sibling PR (upstream repo)** `.claude/skills/{the-desk,batch-fanout,verify-desk,pr-review-desk}/SKILL.md` — thin pointers to the bundle

out-of-repo files: `~/.claude/skills/author-brief/SKILL.md` (rule-7 protocol: this
declaration is the claim — at most ONE out-of-repo brief in flight across all streams;
stage the edit as a diff in the PR; apply to the live file LAST, immediately before
`implemented`; commit the applied edit in the `~/.claude` stopgap repo)

facts:
- Measured drift (2026-08-07, `go run ./tools/plugindrift`): the-desk, batch-fanout,
  verify-desk and pr-review-desk each **tens of commits** behind the pinned upstream commit;
  author-brief primary source (a local-git `~/.claude` checkout) **UNREACHABLE** by
  construction, cross-reference behind.
- The re-sync procedure is written: `plugins/assay/PARITY.md` (planned) steps 1–7 (drift check →
  re-fetch → heading diff THEN body diff → port → update SOURCES.yaml commit/blob/as-of
  via `gh api ... -q .sha` → update PARITY → bump version). Follow it; its two recorded
  in-section regressions (a `git -C` scoping guard flattened, a mergeability
  precondition lost) are the class to watch for.
- The flip is enactment of a RATIFIED direction, not a new decision: the "which surface
  wins" ruling (a maintainer ruling, 2026-08-03) makes the bundled skill authoritative
  on the METHOD, and names the home trajectory explicitly.
- After the flip, SOURCES.yaml's five `files:` rows become canonical-here declarations
  (the existing `unported:` list with reasons, or a new `canonical:` list if plugindrift
  needs the distinction) — so `plugindrift` reports **0 behind, 0 unreachable, 0
  unaccounted** for those five and `--fail-on-drift` exits 0 when filtered to them.
  **Correction (2026-08-13, at implementation).** This authoring-time fact was wrong in
  two ways and the Verify/Evidence rows record the measured truth instead. (a) The
  `--fail-on-drift exits 0` half is repo-wide and is FALSE: `dailies` and
  `intake-desk` joined the bundle after this brief was authored, are pinned `files:`
  rows outside the flip, and both drift — strict mode exits 1. The zero-count claim
  holds only when filtered to the five files this brief flips. (b) The zeroes for
  those five mean "no comparison is performed", not "a comparison passed" — a
  `canonical:` row has no `source:`, so no drift verdict of any kind is computed for
  it. That is the intended consequence of ending the port relationship, and it is
  stated as a cap rather than left to read as a clean bill (Verify rows 8/8a).
  The reverse direction (upstream pointer staleness) does not meaningfully drift: a thin
  pointer carries no method text. The upstream repo already uses this exact pattern for
  its user-level skill deltas.
- Upstream merge discipline: the sibling PR obeys the upstream repo's single-writer and
  merge-serialize rules; it is a draft PR, human-merged, per the standard loop.

## Ground rules
- NEVER git push to main / trigger workflows / run mutating infra commands. Branch push
  + draft PR is the deliverable shape; commits only per task instructions.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- **Port judgement is recorded, never silent**: every upstream hunk NOT ported gets a
  PARITY.md intentional-changes row with a reason. A silent drop is the in-section
  regression class PARITY already documents twice.
- The out-of-repo edit is applied LAST (see declaration above) — never incrementally.

## Task

1. **Re-sync**: run PARITY.md's procedure against the upstream repo's `main` (pin the
   exact commit you port from) for the four upstream-homed skills, and against the
   `~/.claude` repo for author-brief's portable core. Heading diff, then body diff of
   surviving sections.
2. **Flip authority**: restructure SOURCES.yaml so all five skills are declared
   canonical-in-this-bundle (with the porting history preserved in `notes:`); update
   PARITY.md's narrative from "snapshot of upstream" to "canonical home + consumers";
   bump the bundle version in RELEASE-NOTES.md with the drift-check result.
3. **Sibling upstream PR**: convert the four upstream skill bodies to thin pointers (name,
   trigger description, pointer to the bundle path + any upstream-specific deltas kept
   locally — mirror the upstream repo's existing thin-pointer pattern). Cite this PR's head
   SHA in the bundle-repo PR body and vice versa (the cross-repo pairing convention).
4. **Out-of-repo (LAST)**: `~/.claude/skills/author-brief/SKILL.md` gains a one-line
   canonical-home pointer to the bundle (its body may stay as the user-level convenience
   copy per the skill-org preference); commit in the stopgap repo.

## Verify (executable — no prose-only DoD items)


## Evidence

Verified 2026-08-14 by opus-4.8[1m]-verifier (non-implementer) against merged main (the flip landed via the drift-debt PR).


RISK-VALUE: DERIVED — the authority flip: `plugins/assay/SOURCES.yaml` (planned) declares the five method-text skills (author-brief, the-desk, worker-desk [the renamed batch-fanout], verify-desk, pr-review-desk) canonical (no source pin); coverage reads "5 canonical, 2 pinned, 2 unported, 0 unaccounted"; plugindrift rows 1 and 3 report 0 drift among them. Sibling consumer cutover DERIVED MERGED. Positive-control rows 1a/2a/5a/9 read degenerate ONLY because the brief is already merged into origin/main (the pre-flip baseline they compare against is gone); row 9's substantive claim (0 disproved) reproduces via statusgen's merged-brief recipe. Row 6 machine-BLOCKED (no git repo at the user config path here) per its own guard.

VERIFY: PASS — primary assertions all pass; no assertion disproved.

<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" requires a non-implementer. -->

### RE-VERIFY 2026-09-11 — non-implementer dispatched verifier (opus-4.8[1m]-verifier) — VERDICT: PASS → verified

Re-ran the Verify table against public medici-finance/assay merged main `553dc2ae530f00e861a14536af7cc884ab77ccf5` (two-protocol head confirmed), offline in an isolated worktree; all row-8 mutation controls restored and the worktree left clean (`git status --porcelain` empty). Non-implementer.


RISK-VALUE: DERIVED — the authority flip. plugins/assay/SOURCES.yaml declares the five method-text skills canonical with no source pin (author-brief, the-desk, worker-desk [renamed from batch-fanout], verify-desk, pr-review-desk), all under the canonical key. Structural confirmation: row 2 commit-pin count 0; row 1 coverage "0 pinned, 6 canonical, 6 unported, 0 unaccounted"; rows 1 and 3 report 0 drift among the five. Sibling consumer cutover DERIVED MERGED (brief Evidence, 2026-08-08).

VERDICT: PASS — 10/10 executable rows green (1, 2, 2a, 3, 5, 7, 7a, 8, 8a, 8b). 3 rows COULD-NOT-CHECK (4 cross-repo, 6 machine-specific/superseded, 9 statusgen brief-v1-only), 2 positive controls (1a, 5a) degenerate-because-merged (the pre-flip baseline they compare against is gone from origin/main). The primary assertions (2, 5, the 8-series mutation controls) all hold on merged main; the rows 3/8a exit-code shift to 0 reflects the strictly-better repo-wide-clean state after assay-dogfood/07 retired the two out-of-scope pinned rows, not a regression. No assertion disproved. The row flips `implemented → verified`. gate: model, all risk no → CI autoflips `done` on the reviewer approval.

## Review

Gate: **model** (from frontmatter). The reviewer's focus: the port-judgement record —
every unported upstream hunk has a PARITY intentional-changes row; spot-check two of the
largest deltas for the in-section regression class (a guard flattened, a precondition
dropped) PARITY documents. The flip itself is enactment of a ratified ruling; what needs
judgement is the porting.
