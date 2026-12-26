---
brief: assay:assay:desk-tools:03
title: Published-tree residual-identity scrub — drive the cold-read to an independent CLEAN
why: >-
  When a tree is published from a private origin, a tokens-only leak-sweep passing over it does
  not make it identity-clean: doc-comments, write-indicator rules, and test fixtures can still
  read as the origin's product long after the risk-path config is genericized. checked-clean is
  necessary, never sufficient. This brief owns the mechanical genericization of the residual
  origin-identity in the published `tools/desk` tree, ratchets the residue class into the
  leak-sweep token set so it cannot regress silently, and gates "done" on a FRESH independent
  cold-read of the committed tree returning CLEAN — the mechanical sweep is not self-certifying,
  and that is the whole lesson.
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-12 by Fable session; re-homed to the desk-tools board 2026-08-26
sources:
  - "A multi-pass independent cold-read of the staged desk-tools tree returned HAS-BLOCKERS: the tree still read as its private origin's product in compiled-source doc-comments, a write-indicator rule, and test fixtures that the prose and config passes had not touched. A tokens-only leak-sweep passed over that same tree, re-proving that checked-clean is not identity-clean."
  - "The leak-sweep tool and its three-state interface (checked-clean / checked-failed / could-not-check), and the token-file floor rules that bind an ADD-only ratchet."
exec-tier: strong
exec-tier-why: >-
  The fixture half is safety plumbing where a subtle error survives green tests: the classifier
  fixtures encode token-SHAPE cases (case segmentation, path-segment shape, digit placement); a
  replacement that changes the shape quietly stops exercising the branch it pinned while the
  suite stays green.
gate-why: >-
  The human gate carries the anti-self-certification lesson: they confirm (1) the FRESH cold-read
  was run by an INDEPENDENT session — not the implementer, not this brief's author — against the
  COMMITTED tree, and returned CLEAN; and (2) fixture replacements preserved classifier-relevant
  token SHAPES so the detection tests still exercise the branches they pinned (a weakened fixture
  is a silent detection regression no green suite reports). `sensitive-data: no` here: this
  re-homed brief carries the mechanism only — the enumerated residue set was the withheld value
  and is not restated on a public surface.
version: 3
id: 81a0f56b-2959-4b38-8c31-13e58b440b28
---

# Brief 03 — Published-tree residual-identity scrub — drive the cold-read to an independent CLEAN

The published `tools/desk` tree is a fresh, history-free copy of source developed from a private
origin. This brief mutates SOURCE content (comments, examples, fixtures) so the tree stops
reading as the origin's product. It certifies nothing and publishes nothing on its own: the
mechanical scrub feeds the standing security-review gate and the human public-copy gate, and
replaces neither.

> **Withheld value.** The concrete residue set — the exact origin-specific tokens, the file:line
> locations, and the product vocabulary the cold-read found — is the withheld value of this scrub
> and is NOT restated here. The mechanism is public; the enumerated targeting aid stays out of
> any public surface. An implementer works the residue from the private cold-read record, never
> from a public restatement.

## Dependencies
The risk-path / taxonomy / grouping briefs this originally depended on (which genericize the
compiled origin-map before the cold-read can return CLEAN) have landed outside this stream, so no
typed `depends:` edge remains. The mechanical scrub may be prepared in parallel, but the terminal
Verify rows run against a tree with all of those landed.

## Context
files:
- `tools/desk/` — the residual-scrub edit surface across `tools/desk` compiled-source doc-comments and test fixtures (worked from the private cold-read record — the greps are the contract, not restated here), plus the leak-sweep token set (ADD-only ratchet).

facts:
- `leaksweep run --tree DIR` is three-state and TOKENS-ONLY, case-sensitive — which is exactly
  why the terminal gate is a fresh independent cold-read, not the sweep. Checked-clean is
  necessary, never sufficient.
- The staging step materialised the tree for the copy disposition and had to report STAGED (exit 0);
  INCOMPLETE/REFUSED was a STOP routed to the publication owner, never worked around here. The
  tree is now published in this repository as its end state, so the committed tree is the swept
  surface and row 7 asserts that topology instead.
- token-SHAPE preservation rule: a fixture replacement must preserve the classifier-relevant
  shape of what it replaces — length class, case pattern, digit placement, separator/segment
  structure. Same-shape is what keeps the detection tests exercising the same branches.
- the module path and repo self-references for the public home are ACCEPTED (a kept
  self-reference); the residue greps are scoped so they do not flag it.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity
  does).
- Never touch the risk-path compiled base or the live write-indicator rule — those belong to the
  briefs that own them, behind their own ordering guards; scrubbing them here would silently
  weaken a guard. This brief owns only the PROSE and fixture residue those briefs leave behind.
- The token set is ADD-only here: no entry removed, no `match:`/`control:` weakened, no
  directory-prefix `allow:` — a widening ratchet only.
- Replacements preserve classifier-relevant token SHAPE — never swap a fixture for a token of a
  different shape class.
- Stream grep conventions apply: no `\b`, no `\|` alternation inside `-E`, every negative grep
  carries a positive control, capture to a file and test `$?`.
- This brief certifies nothing and publishes nothing; the copy is the human's act behind the
  security-review gate and the human copy gate.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Re-grep every residue item at pickup from the private cold-read record (line numbers drift;
   the greps are the contract). Report any item already fixed or newly moved as an annotation,
   not silence.
2. Apply the residual-genericization mechanically, shape-preserving. Confirm-and-keep any
   methodology-native vocabulary (the register directory names, etc.), recording the
   confirmation rather than editing it.
3. ADD the ratchet token entries for the residue class (all `ci: true`, each with a valid
   `match:` + `control:`), under the token-file floors — case-folding included, so a
   camel-cased survivor of a rename is still caught.
4. Build/test/format green (Verify rows 1–2); residue greps empty with positive controls
   (rows 3–5); fixture-coverage neighbour check (row 6) shows no coverage thinned.
5. Sweep the committed tree: the published tree is present (row 7), leaksweep certificate on a
   fresh export with zero could-not-check (row 8), ratchet mutation red (row 9), token-file
   floors hold (row 10).
6. Dispatch the FRESH INDEPENDENT COLD-READ of the committed `tools/desk` tree to a session that
   neither implemented nor authored this brief; its verbatim verdict goes in Evidence (row 11),
   headed by one line `- Cold-read verdict: <CLEAN or HAS-BLOCKERS>; runner: <identity>; tree: <commit>`.
   CLEAN is the terminal condition; HAS-BLOCKERS re-opens the residue set.
7. Do not run the copy.

## Verify (executable — no prose-only DoD items)
Rows 7–11 require the dependency briefs landed — run them against a tree with all in; recording
them earlier is BLOCKED, never PASS. Row 11 is a PRESENCE gate on the independent verdict
existing and naming its runner; its quality/independence is the human review gate's item.

Rows 3–10 read the withheld values from a private witness kit, never from this file. Each row's
command is the literal `cmd:` span; it runs from the root of a checkout of this repository at the
commit under verification and FAILS CLOSED (non-zero) when an input it needs is unset or
unreadable, so a missing kit is a red row, never a vacuous pass. The inputs, all absolute paths:

- `DT03_KIT` — a directory holding the private record's residue patterns, one fixed string per
  line: `r3-sub.txt` (case-insensitive substrings), `r3-word.txt` (case-insensitive words),
  `r4.txt` (origin names and paths), `r4a.txt` (origin infrastructure layout), `r5.txt`
  (operating record: real commit ids, provenance ids, dated refs), `r5-re.txt` (operating-record
  extended regular expressions), plus `base.txt` (the pre-scrub baseline revision in the private
  origin, for the positive controls) and `probe.txt` (one line carrying a residue-class token).
- `DT03_ORIGIN` — a checkout of the private origin that contains the `base.txt` revision.
- `DT03_SWEEP` — the `leaksweep` binary; `DT03_TOKENS` — the private token set;
  `DT03_TOKENS_BASE` — that token set as it stood before this brief's ratchet.
- `DT03_SHAPE_ALLOW` — the sweep owner's reviewed shape-allow file, read from the owner's trusted
  checkout and never from the swept tree. Each entry permits exact values in one named file.
  The runner takes its SHA-256 with `shasum -a 256` and writes it in the Observed cell of row 8's
  Evidence, because the sweep does not print it.

A row's capture files under `/tmp` and every sweep report can name withheld tokens: they stay on
the verifying machine and never enter a public surface. Every negative grep has a positive
control at the pre-scrub baseline, so a row cannot pass on a broken grep. In rows 4 and 5 the
controls run in the same command as the checks they guard. Row 3's controls are row 3a, a
separate row that must also pass: row 3 is green only together with row 3a.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check | `cd tools/desk && go build ./... && go test ./...` | exit 0 |
| 2 | check | `test -f tools/desk/go.mod && o=$(gofmt -l tools/desk) && test -z "$o"` | exit 0 — claim, as first written: no unformatted file. `TestGofmtClean` in `tools/desk` holds the same line in CI |
| 3 | check | `cmd: test -r "$DT03_KIT/r3-sub.txt" && test -r "$DT03_KIT/r3-word.txt" && { git grep -nIiF -f "$DT03_KIT/r3-sub.txt" -- tools/desk > /tmp/dt03r3.txt; test $? -eq 1; } && { git grep -nIiwF -f "$DT03_KIT/r3-word.txt" -- tools/desk > /tmp/dt03r3b.txt; test $? -eq 1; }` | exit 0 — both greps find nothing (git grep exits 1 on no match, so an error exit is red): no origin-product residue anywhere in `tools/desk` |
| 3a | check | `cmd: test -r "$DT03_KIT/base.txt" && git -C "$DT03_ORIGIN" grep -qIiF -f "$DT03_KIT/r3-sub.txt" "$(cat "$DT03_KIT/base.txt")" -- tools/desk && git -C "$DT03_ORIGIN" grep -qIiwF -f "$DT03_KIT/r3-word.txt" "$(cat "$DT03_KIT/base.txt")" -- tools/desk` | exit 0 — the same grep shapes hit at the pre-scrub baseline, so row 3's empty means absent, not broken |
| 4 | check | `cmd: test -r "$DT03_KIT/r4.txt" && test -r "$DT03_KIT/r4a.txt" && { git grep -nIF -f "$DT03_KIT/r4.txt" -- tools/desk > /tmp/dt03r4.txt; test $? -eq 1; } && { git grep -nIF -f "$DT03_KIT/r4a.txt" -- tools/desk ':!tools/desk/internal/deskkit/riskpath*.go' > /tmp/dt03r4a.txt; test $? -eq 1; } && git grep -qF -e medici-finance/assay -- tools/desk/go.mod && git -C "$DT03_ORIGIN" grep -qIF -f "$DT03_KIT/r4.txt" "$(cat "$DT03_KIT/base.txt")" -- tools/desk && git -C "$DT03_ORIGIN" grep -qIF -f "$DT03_KIT/r4a.txt" "$(cat "$DT03_KIT/base.txt")" -- tools/desk` | exit 0 — both greps empty (case-sensitive fixed strings; the risk-path base and its ratified tests are excluded, being another brief's surface), the public module self-reference is still in `go.mod`, and both pattern sets hit at the baseline |
| 5 | check | `cmd: test -r "$DT03_KIT/r5.txt" && test -r "$DT03_KIT/r5-re.txt" && { git grep -nIF -f "$DT03_KIT/r5.txt" -- tools/desk > /tmp/dt03r5.txt; test $? -eq 1; } && { git grep -nIE -f "$DT03_KIT/r5-re.txt" -- tools/desk > /tmp/dt03r5b.txt; test $? -eq 1; } && git -C "$DT03_ORIGIN" grep -qIF -f "$DT03_KIT/r5.txt" "$(cat "$DT03_KIT/base.txt")" -- tools/desk && git -C "$DT03_ORIGIN" grep -qIE -f "$DT03_KIT/r5-re.txt" "$(cat "$DT03_KIT/base.txt")" -- tools/desk` | exit 0 — the operating record is gone (no real origin commit id, provenance id, dated ref or private-tracker alias), and both pattern sets, the fixed strings and the extended regular expressions, hit at the baseline, so neither empty grep passes on a pattern that cannot match |
| 6 | check | `cmd: rm -rf /tmp/dt03base && git worktree prune && git worktree add --detach /tmp/dt03base 61eb62a4a61b && (cd /tmp/dt03base/tools/desk && go test ./internal/deskkit/ -v -count=1 -timeout 900s 2>&1) \| sed -n 's/^=== RUN *//p' \| sort -u > /tmp/dt03names-base.txt && (cd tools/desk && go test ./internal/deskkit/ -v -count=1 -timeout 900s 2>&1) \| sed -n 's/^=== RUN *//p' \| sort -u > /tmp/dt03names-head.txt && test -s /tmp/dt03names-base.txt && comm -23 /tmp/dt03names-base.txt /tmp/dt03names-head.txt > /tmp/dt03lost.txt && test ! -s /tmp/dt03lost.txt` | exit 0 — no deskkit test or subtest that ran at the pre-rework commit `61eb62a4a61b` is missing at HEAD (a rename must be justified 1:1 in the PR body); the base list is non-empty, so an empty diff is not two failed builds |
| 7 | check | `git cat-file -e HEAD:tools/desk/README.md && git cat-file -e HEAD:tools/desk/go.mod && test -s tools/desk/README.md && grep -x 'module github.com/medici-finance/assay/tools/desk' tools/desk/go.mod` | exit 0 — claim, as first written: the published tree is present in this repository. This repository has no staging step: the tree is published here as its end state, so the committed tree IS the swept surface for rows 8 and 9, exported fresh by each |
| 8 | check | `cmd: test -x "$DT03_SWEEP" && test -r "$DT03_SHAPE_ALLOW" && test -r "$DT03_TOKENS" && rm -rf /tmp/dt03tree && mkdir /tmp/dt03tree && git archive HEAD tools/desk \| tar -x -C /tmp/dt03tree && "$DT03_SWEEP" run --tree /tmp/dt03tree --tokens "$DT03_TOKENS" --shape-allow "$DT03_SHAPE_ALLOW" --engines legacy > /tmp/dt03r8.out 2>&1 && test "$(grep -cF could-not-check /tmp/dt03r8.out)" -eq 0 && grep -qF checked-clean /tmp/dt03r8.out` | exit 0 — the sweep runs with `--engines legacy`, the merge gate's pinned engine set (driver ruling; the stock-detector engines are advisory for this row), exits 0 with zero `could-not-check` and a positive `checked-clean` count. It reads the sweep owner's reviewed shape-allow file, so clean means clean apart from the exact values that file permits; the Evidence names the file's SHA-256. NECESSARY, NOT SUFFICIENT; row 11 is the gate |
| 9 | check +mutation | `cmd: test -x "$DT03_SWEEP" && test -r "$DT03_SHAPE_ALLOW" && test -r "$DT03_KIT/probe.txt" && rm -rf /tmp/dt03probe && mkdir /tmp/dt03probe && git archive HEAD tools/desk \| tar -x -C /tmp/dt03probe && cp "$DT03_KIT/probe.txt" /tmp/dt03probe/tools/desk/PROBE.md && { "$DT03_SWEEP" run --tree /tmp/dt03probe --tokens "$DT03_TOKENS" --shape-allow "$DT03_SHAPE_ALLOW" --engines legacy > /tmp/dt03r9.out 2>&1; test $? -ne 0; } && grep -qF checked-failed /tmp/dt03r9.out && grep -qF PROBE.md /tmp/dt03r9.out && rm /tmp/dt03probe/tools/desk/PROBE.md && "$DT03_SWEEP" run --tree /tmp/dt03probe --tokens "$DT03_TOKENS" --shape-allow "$DT03_SHAPE_ALLOW" --engines legacy > /tmp/dt03r9b.out 2>&1` | exit 0 — on the same engine set and shape-allow file as row 8 (`--engines legacy`), with the probe in an export (never a real checkout) the sweep exits non-zero and reports `checked-failed` naming the probe file; with the probe removed the same export sweeps clean again |
| 10 | check | `cmd: test -r "$DT03_TOKENS" && test -r "$DT03_TOKENS_BASE" && yq eval '.tokens[].allow[]?.path' "$DT03_TOKENS" > /tmp/dt03allow.txt && { grep -e '/$' /tmp/dt03allow.txt > /tmp/dt03prefix.txt; test $? -eq 1; } && yq eval '.tokens[].token' "$DT03_TOKENS_BASE" \| sort > /tmp/dt03tokbase.txt && yq eval '.tokens[].token' "$DT03_TOKENS" \| sort > /tmp/dt03tokhead.txt && test -s /tmp/dt03tokbase.txt && comm -23 /tmp/dt03tokbase.txt /tmp/dt03tokhead.txt > /tmp/dt03tokgone.txt && test ! -s /tmp/dt03tokgone.txt && yq eval '.tokens[] \| .token + "::" + .match + "::" + .control' "$DT03_TOKENS_BASE" \| sort > /tmp/dt03tupbase.txt && yq eval '.tokens[] \| .token + "::" + .match + "::" + .control' "$DT03_TOKENS" \| sort > /tmp/dt03tuphead.txt && comm -23 /tmp/dt03tupbase.txt /tmp/dt03tuphead.txt > /tmp/dt03tupgone.txt && test ! -s /tmp/dt03tupgone.txt` | exit 0 — the token-file floors hold: no `allow:` path ends in a slash (no directory-prefix allow), every base token is still present, and every base (token, match, control) tuple is still present (ADD-only) |
| 11 | check | `cmd: grep -nE '^- Cold-read verdict: CLEAN; runner: .+; tree: [0-9a-f]{12,40}$' docs/streams/desk-tools/brief-03-published-tree-residual-scrub.md` | exit 0 — the Evidence section carries the FRESH INDEPENDENT COLD-READ verdict line: an independent session (NOT the implementer, NOT this brief's author) cold-read the committed `tools/desk` end-to-end for origin/product identity and its verbatim verdict, runner identity and the tree's commit are recorded. PRESENCE gate only; its quality and independence are the human review gate's item. HAS-BLOCKERS re-opens the residue set, and the sweep's green (row 8) does not overrule it |
| 12 | check | `cd statusgen && go run . --root .. --lint; echo $?` | `0` |

## Acceptance amendment — 2026-12-25 (version 3)

Version 3 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 2 (Command+Expect).** It ignored a formatter error and a missing folder; both now fail the row. The old tree was formatted too, so a planted unformatted line proves it.
- **Row 7 (Command+Expect).** The tree was already published before; the row now also checks the module carries its public name, and renaming the module turns it red.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     Row 11's cell carries the independent cold-read verdict VERBATIM plus the runner identity;
     the terminal rows (7 through 11) are recorded BLOCKED (never PASS) until the dependency
     briefs have landed. The
     "verified" status requires this section filled by someone who did NOT implement. -->

### Verification — 2026-09-25 (assay-verifier-app[bot] @ 893cd6114b03, claude-opus-5-5[1m], on-behalf-of human:ian) — VERIFY: FAIL

Execution witness (`statusgen verifyrun --brief`, statusgen built from this tree, verbatim):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` | could-not-run exit=- — timed out after 10m0s — no verdict was produced | sha256:42dd641b0cfd | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 2 | `gofmt -l tools/desk > /tmp/dt03fmt.txt; test ! -s /tmp/dt03fmt.txt; echo $?` | pass exit=0 | sha256:4355a46b19d3 | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 3 | `test ! -s` | fail exit=1 | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 3a | `test -s` | pass exit=0 | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 4 | `-e` | fail exit=1 | sha256:fa916b3e66f6 | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 5 | `test ! -s` | fail exit=1 | sha256:e3b0c44298fc | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 6 | `test ! -s /tmp/dt03lost.txt; echo $?` | pass exit=0 | sha256:9a271f2a916b | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 7 | `echo $?` | pass exit=0 | sha256:9a271f2a916b | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 8 | `could-not-check` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:273baddc86ad | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 9 | `ratchet mutation: drop a probe file carrying a residue token into the staged tree, re-sweep` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:2da8cf147470 | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 10 | `token-file floors: run the token-file floor checks verbatim against this branch` | could-not-run exit=127 — the shell could not execute the command (exit 127) | sha256:051f6881cdbe | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 11 | `tools/desk` | could-not-run exit=126 — the shell could not execute the command (exit 126) | sha256:c6ef28401ddf | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 | sha256:9b9e71858974 | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (on-behalf-of human:ian) (forge-identity) |

Hand-written rows for the same pass. The witness table above is the verbatim output of `statusgen verifyrun` built from this tree. For rows 3 to 11 the Verify table's Command cell is prose rather than a runnable command. The witness therefore ran whatever backticked fragment it found in each cell (`test ! -s`, `-e`, `echo $?`, `tools/desk`, and so on), and those witness verdicts measure the fragment, not the check. The witness passes for rows 3a, 6 and 7 are vacuous for that reason. The witness pass for row 2 is the exit status of the trailing `echo $?`, and the value that command printed was `1`. The rows below record what was actually measured. The row 3 to 5 grep patterns live in the private cold-read record and are not restated here, per this brief's withheld-value rule. Merged main is 893cd6114b0382a1f71e6ef763c6601a5e19d270, run on darwin/arm64 with go1.26.5, offline.

| # | Command | Expected | Observed (exit + key output) | Date | Runner |
|---|---------|----------|------------------------------|------|--------|
| 1 | tools/desk go build and go test, run directly with no per-row wall clock (the witness hit its 10m default) | exit 0 | exit 1 on the full run: go build ./... clean, 83 packages ok, 2 FAIL (cmd/commsloop, 1 test; internal/loopengine, 7 tests), every failure a 5s-deadline timing assertion (5.00-5.01s) while the host ran ~50 concurrent test binaries from other sessions. Isolated re-run of just those two packages (go test -count=1): exit 0, both ok (8.3s, 12.2s). Load-sensitive timing tests, outside this scrub's surface (loopengine is the repo's known load flake, #612); recorded as observed, not as a pass of the row as written | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 2 | gofmt -l over tools/desk, then test ! -s on the capture, then echo $? | prints 0 | FAIL as written: printed 1, and 7 files were flagged. All 7 were last touched by other briefs between 2026-09-06 and 2026-09-23, so none is on this scrub's surface. The one diff inspected is comment-alignment whitespace; the module declares go 1.25.0 and the local toolchain is go1.26.5, so gofmt version skew is possible and was not ruled out | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 3 | the private record's origin-product residue greps (a case-insensitive substring grep plus a word grep), run against origin/main -- tools/desk, then test ! -s | 0 | 0 and 0: both captures empty | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 3a | positive control: the same row 3 grep at the pre-scrub baseline of the private origin, then test -s | 0 | 0: 203 hits at the baseline, so the empty row 3 result means the residue is absent and the grep still works | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 4 | the private record's origin names/paths greps (separate -e patterns) plus its infra-layout grep (risk-path files excluded), against origin/main -- tools/desk | 0 | 0 and 0: both empty. Positive controls at the baseline were non-empty for both grep sets | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 5 | the private record's operating-record grep (real SHA, provenance ids, dated ref) against origin/main -- tools/desk | 0, with the baseline control non-empty | 0: empty. The baseline control was non-empty | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 6 | NEIGHBOUR row: diff of the deskkit top-level Test function name set, pre-scrub baseline vs origin/main. This is a static name diff, because the row's branch merge-base does not exist here: the implementation landed in the private origin and the home-handoff, not as a public branch | no base name missing at HEAD | could-not-check as written: no merge-base exists. The static diff gives 208 base names and 1076 at HEAD, with 7 base names missing. 1 is the scrub's own 1:1 rename to TestTrustGoldenRoster. 5 were removed by desk-tools/18 (#812, the per-item approval gate retirement). 1 is a risk-path test that is absent from the public tree since its first commit and belongs to the risk-path briefs. None of the 7 is a coverage loss from this scrub | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 7 | staging step | STAGED, exit 0 | could-not-check: this repo has no staging step; the public tree is the end state. A git archive export of origin/main tools/desk (1688 files) stood in as the swept surface for rows 8 and 9 | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 8 | leaksweep certificate over the tools/desk export, gitleaks and trufflehog both present, private token set (80 entries) | exit 0, zero could-not-check, checked-clean over 0 | FAIL, NOT CERTIFIED: exit 2, entries=80 clean=78 failed=2 unchecked=0 files-swept=1688. (a) One identity-token entry fired on one test file. Every case-insensitive occurrence of its token in that file is the sanctioned public org self-reference, and the hit does not reproduce when the identical bytes are swept at another path, so this is likely a sweep-side false positive for the sweep owner to confirm. (b) trufflehog's own GitLab/URI detectors fired on 18 files of forge-client code and test fixtures; that is not this brief's residue class, and the files were not triaged one by one in this pass | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 9 | ratchet mutation: a probe file carrying a residue-class token placed in the export, then a re-sweep, then the probe removed and the sweep re-run | non-zero, checked-failed naming the token and the probe file, then back to the row 8 baseline | PASS: exit 2, and the residue entry reports checked-failed naming PROBE.md. After removal the re-sweep is back to the row 8 baseline (failed=2, the same two entries), which is not a clean certificate because row 8 is red | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 10 | token-file floors (no directory-prefix allow, token set ADD-only, (token, match, control) tuple set ADD-only) on the private token set at its main | 0, 0, 0 | 0, 0, 0 against the base of the last residue-class ratchet (77 tokens to 79, 19 allow paths, none ending in /). Against the pre-scrub baseline F6/F7 print 1: one token left the set. That removal is a separate, recorded human public-ruling de-registration, not this brief's ratchet | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 11 | FRESH INDEPENDENT COLD-READ verdict, present with its runner | verdict CLEAN | could-not-check: this brief's Evidence carries no independent CLEAN verdict, so the presence gate is unmet. The latest independent cold-read in the private record (2026-09-20, a non-implementer verifier) returned HAS-BLOCKERS with two findings. At 893cd6114b03, one of the two is no longer present in tools/desk and is now covered by an ADD-only ratchet; the other is still present and waits on the human security call. This pass ran targeted probes only, not an end-to-end read, so it issues no verdict | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |
| 12 | cd statusgen, go run . --root .. --lint | 0 | PASS: 0, matching the witness row | 2026-09-25 | assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian) |

RISK-VALUE (kit §4). No public diff exists for this brief, because the implementation landed in the private origin and the public home-handoff. The enumeration covers this brief's Deliverables: the fixture replacements in tools/desk, and the residue-class ratchet block (6 entries) in the private token set. Tokens are withheld; only fields and line numbers are cited.
- RISK-VALUE: DERIVED — goodCommit = "c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00" @ tools/desk/cmd/desksourceguard/verify_test.go:169 — this is the top rank, because publishing a real internal SHA to public history cannot be undone. The classifier it feeds is fullSHA = ^[0-9a-f]{40}$ @ tools/desk/cmd/desksourceguard/verify.go:64. The synthetic value is 40 lowercase hex characters, which is exactly that shape class, so the test still exercises the full-SHA branch. The row 5 grep confirms the real value is gone.
- RISK-VALUE: NAMED, NOT DERIVED — match = word on two of the six ratchet entries @ private token set:1082 and :1094 — OPEN QUESTION: Task 3 requires case-folding "so a camel-cased survivor of a rename is still caught", but word matching does not fire on camel-case compounds. Measured with probes: `<token>Repo` and `foo<Token>()` produce no hit, while the bare, all-caps and dotted forms do. The private record names such a compound as a residue shape. The entry's own stated reason ("word-matched so it cannot bleed into a larger token") conflicts with Task 3, and choosing between them is an owner call that this verifier cannot derive. Today's greps (row 3) show no such compound in the tree, so this is a regression-control gap, not live residue.
- RISK-VALUE: DERIVED — ci = true on all six ratchet entries @ private token set:1083, :1095, :1105, :1115, :1129, :1146 — Task 3 of this brief requires case-folding for the residue class, and all six carry it.
- RISK-VALUE: DERIVED (low rank, reversible) — control = assay on all six entries — the control string must be present in the swept tree for a rule to count as live, and it is present across the public tree. The row 8 output reports every entry's control present.

VERIFY: FAIL. Row 1's full-suite run is red on two load-sensitive timing packages, which pass when re-run in isolation. Row 2 fails as written (7 unformatted files, none on this scrub's surface). Row 8 is NOT CERTIFIED (failed=2). The terminal row 11 has no independent CLEAN, and the last recorded cold-read was HAS-BLOCKERS with one finding still present. Rows 3 to 11 of this Verify table cannot be executed as written (check-definition), so the witness verdicts for those rows measure fragments. The mechanical residue greps (rows 3 to 5, with their controls firing) are clean, and the ratchet fires (row 9). gate: human. Status stays implemented. Evidence only, with no flip.

### Verification — 2026-12-15 (assay-verifier-app[bot] @ 052dd0ac2efc, claude-opus-5-5, on-behalf-of human:ian) — VERIFY: FAIL

Fresh full pass of the Verify table on merged main 052dd0ac2efc61cc94e2dcfc20d4ef7997e55417, run by a non-implementer verifier on darwin/arm64 with go1.27.4, offline, in the declared verifier Git environment (global and system Git config pinned off). Every row is class `check`, so every row is a host hand row and no container bracket applies. Nothing below is carried over from the 2026-09-25 pass. Withheld values (kit patterns, token strings, sweep reports) stayed on the verifying machine; the private sweep inputs are the private sweep owner's revision, recorded privately (its leaksweep source, built locally, and its token set of 99 entries). Labelled supplementals earn no credit; they only attribute a red.

| # | Command | Expected | Observed (exit + key output) | Date | Runner |
|---|---------|----------|------------------------------|------|--------|
| 1 | `cd tools/desk && go build ./... && go test ./...` (GOFLAGS -count=1, -timeout 1500s) | exit 0 | checked-failed: exit 1 (06:06:51Z to 06:20:41Z). go build clean; 131 packages ok, 11 without tests, 2 FAIL. cmd/cellctl: TestOracleShellcheckClean, where the host shellcheck 0.12.0 flags two SC2337 warnings in the cellctl shell oracle testdata (CI does not install shellcheck, so CI skips this test; outside this scrub's surface). cmd/deskwt: 7 tests, every one failing where the test writes global Git config, which the declared verifier Git environment pins to an unwritable file. Supplemental, no credit: the whole cmd/deskwt package with a private empty HOME and no global-config pin, exit 0, ok. So the deskwt red comes from the verifier environment; the cellctl red is a real finding on a host with shellcheck | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 2 | `gofmt -l tools/desk > /tmp/dt03fmt.txt && test ! -s /tmp/dt03fmt.txt` | exit 0 | checked-clean: exit 0, 0 files listed (gofmt from go1.27.4) | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 3 | row 3 as written (residue substring and word greps from the private kit) | exit 0 | could-not-check: exit 1 at the row's first input test. The private witness kit (DT03_KIT) was not supplied to this run and no copy exists on the verifying host, so the row fails closed as designed. No residue verdict is drawn from it | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 3a | row 3a as written (baseline positive controls) | exit 0 | could-not-check: exit 1, same cause (DT03_KIT and DT03_ORIGIN not supplied) | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 4 | row 4 as written (origin names, paths and infrastructure layout, with controls) | exit 0 | could-not-check: exit 1, kit not supplied. The one kit-free clause, the go.mod public module self-reference, holds on its own (exit 0) | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 5 | row 5 as written (operating-record fixed strings and regular expressions, with controls) | exit 0 | could-not-check: exit 1, kit not supplied. Row 11's read found operating-record residue of this class anyway (finding 4 below), so this row would be red if run | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 6 | row 6 as written (deskkit test-name neighbour diff against 61eb62a4a61b) | exit 0 | checked-failed: exit 1 (06:24:25Z to 06:37:05Z). The base list is not empty: 5717 test and subtest names at the base, 7630 at HEAD. Exactly one base name is missing at HEAD, a claim-store conformance subtest about release semantics. A later claim-store change (2026-11-21, after the base commit) renamed it to a stricter exact-revision release case, and the parent test and its other subtests still run. That change is outside this scrub's surface and is not a fixture replacement by this brief, so no coverage was thinned by this scrub; the rename did drop the subtest's absent-claim assertion, recorded in medici-finance/assay#9022. Recorded as observed, because the row as written is red | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 7 | `git cat-file -e HEAD:tools/desk/go.mod && git cat-file -e HEAD:tools/desk/README.md` | exit 0 | checked-clean: exit 0, both present | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 8 | row 8 as written, `--engines legacy`, private sweep and token set from the private sweep owner's revision, recorded privately | exit 0, zero unchecked, a checked-clean count | checked-failed, NOT CERTIFIED: exit 2 (06:07:10Z to 06:07:46Z). Token stage: entries=99 clean=99 failed=0 unchecked=0, files-swept=4318. Shape stage: classes=4 clean=0 failed=4 (home-path 62 hits, noreply-id-email 35, ssh-host-alias 124, tilde-root 6; 227 in all). The sweep reports that no shape-allow file was read: the row runs from this repository's root, where the sweep's default allow-file location does not exist, and the row passes no allow file, so every shape hit fails. Unchecked count in the output is 0. Supplemental, no credit: the same export with the sweep owner's own trusted shape-allow file passed explicitly gives exit 0 and a certificate, shape classes 4/4 clean with all 227 hits allowed, entries 99/99 clean. The same export at a second path without the allow file gives the identical red and the identical content hash, so the result does not depend on the export path. Owner: no token entry failed, so nothing here is this brief's residue; the red is the row's check definition together with the sweep owner's allow-file placement | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 9 | row 9 as written (ratchet mutation with the kit probe) | exit 0 | could-not-check: exit 1, the kit's probe file was not supplied. Supplemental, no credit: a synthetic probe line carrying one residue-class ratchet entry's value, placed in a fresh export and swept with `--engines legacy` and the owner's shape-allow file, gives exit 2, one checked-failed entry naming PROBE.md (entries 98/99 clean); with the probe removed the same export gives exit 0 and a certificate. As written, the row's final clean re-sweep would also go red for the row 8 shape reason | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 10 | row 10 as written (token-file floors) | exit 0 | could-not-check: the pre-ratchet base set (DT03_TOKENS_BASE) is a kit input and was not supplied. Supplemental, no credit, with the base derived from the sweep owner's history. Against the parent of the last residue-class ratchet commit: exit 0, base 77 entries, head 99, none removed, no (entry, match, control) tuple removed, 19 allow paths with none ending in `/`. Against the parent of the first ratchet commit (pre-scrub): exit 1, base 60, head 99, one entry gone. That entry was retired by a separate recorded human public-ruling de-registration, not by this brief's ratchet | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 11 | `grep -nE '^- Cold-read verdict: CLEAN; runner: .+; tree: [0-9a-f]{12,40}$'` on this brief | exit 0 | checked-failed: exit 1 before this block was written, and exit 1 after it. This pass's independent cold-read (below) returned HAS-BLOCKERS, so no CLEAN line exists | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |
| 12 | `cd statusgen && go run . --root .. --lint; echo $?` | `0` | could-not-check: printed 1. LINT FAIL with 6 problems, each the same kind: an acceptance transition on another stream's protected table (none of them desk-tools/03) whose human authority needs forge corroboration (`--acceptance-forge`), which an offline run cannot give. No problem is about this brief. The lint ran from an unstamped local build, and the tool notes that a stale local build can red a board the pinned binary passes | 2026-12-15 | assay-verifier-app[bot] @ 052dd0ac2efc (claude-opus-5-5) (on-behalf-of human:ian) |

Independent cold-read for row 11. The runner is a session that neither implemented nor authored this brief; it read the committed `tools/desk` at the source commit for origin and product identity.

- Cold-read verdict: HAS-BLOCKERS; runner: assay-verifier-app[bot]; tree: 052dd0ac2efc61cc94e2dcfc20d4ef7997e55417

Coverage: the tree is 4318 files and about 890K lines, so it was not read line by line end to end. What was covered: every file was swept with lexical identity probes (the roster's withheld identifiers, logins, numeric ids, aliases and repository names; host and SSH aliases; origin path stems; private-tracker alias shapes; product-domain vocabulary), and every hit cluster was read in context and traced through history. That coverage is enough to establish blockers and is not enough to support a CLEAN. Per this brief's withheld-value rule, findings are given by class, and their exact locations stay in the private cold-read record.
1. A real numeric forge account ID of a trusted human identity is used as a test-fixture value: one deskkit test file, two lines. It was added after this scrub, and the private token set does not register it.
2. An origin identity stem survives a rename in a test-fixture repository slug, with the owner made generic and the stem kept: one deskkit test file, one line. The token set registers only the compound form, so a stem survivor gets past it.
3. Origin product-domain vocabulary is used as a fixture repository name: two askassay test files, about 20 lines. It was added after this scrub.
4. Dated incident citations of a private origin tracker, in the bare alias#N form (row 5's operating-record class): one deskboard test file and two deskpost files, four lines.
Advisory, not counted as a blocker: several thousand bare `#N` references carried over from the origin's issue numbering were not checked one by one. The following were read and cleared as methodology-native or public self-reference: house-layer vocabulary, the roster file name, the public org's self-references, two neutralised origin product names, the example-org decks fixtures, the public App slugs and generic host words.

RISK-VALUE (kit §4). Tokens are withheld; fields and line numbers only.
- RISK-VALUE: DERIVED — goodCommit = "c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00" @ tools/desk/cmd/desksourceguard/verify_test.go:169, feeding fullSHA = ^[0-9a-f]{40}$ @ tools/desk/cmd/desksourceguard/verify.go:64: 40 lowercase hex characters, the same shape class, so the full-SHA branch is still exercised.
- RISK-VALUE: DERIVED — ci = true and control = assay on all six residue-class ratchet entries @ private token set:1106/1107, :1118/1119, :1128/1129, :1138/1139, :1152/1153, :1169/1170 (the private sweep owner's revision, recorded privately); row 8's token stage reports every control present.
- RISK-VALUE: NAMED, NOT DERIVED — match = word on two of the six entries @ private token set:1105 and :1117. A word match does not fire on a camel-cased compound, and Task 3 asks for case-folding so that such a survivor is still caught. This question is still open with the sweep owner. Cold-read finding 2 is the same gap seen from the stem side.

VERIFY: FAIL. Row 1 is red: one real host-shellcheck finding outside this surface, plus Git-environment interference that the supplemental attributes. Row 6 is red as written on one later out-of-surface subtest rename, with no coverage thinned by this scrub. Row 8 is NOT CERTIFIED. No token entry failed; the shape stage is red only because the row passes no allow file. That is the row definition and the sweep owner's to fix, not this brief's residue. Row 11 is checked-failed: the independent cold-read returned HAS-BLOCKERS with four findings, which re-opens the residue set. Rows 3 to 5, 9 and 10 could not be checked as written because the private kit was not supplied. Row 12 could not be checked offline and raises no problem about this brief. gate: human. Status stays implemented. Evidence only, no flip.

Verification-Attestation: medici-finance/assay#9013 run=32f3d5060c5a3fe09698a5000c10c8ab8b22ecde64242b2e10ce1b537583e476 source=052dd0ac2efc61cc94e2dcfc20d4ef7997e55417 brief=docs/streams/desk-tools/brief-03-published-tree-residual-scrub.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

## Review
Gate: human. The reviewer confirms: (1) row 11's cold-read was run by a genuinely independent
session against the COMMITTED tree and returned CLEAN — a green row 8 with row 11 unevidenced is
indistinguishable from the failure mode this brief exists to close; (2) fixture replacements are
shape-preserving and row 6 shows no coverage thinned; (3) the token-file diff is ADD-only under
the floors; (4) the risk-path base and the live write-indicator were not touched; and (5) the
standing gates — security-review and the human public-copy gate — are still in front of the copy:
this brief's CLEAN feeds them and replaces neither. The enumerated residue set is never restated
on a public surface.
