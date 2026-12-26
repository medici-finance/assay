---
brief: assay:assay:build-less-brittle:11
title: "Regression tests are a ratchet: every fix ships a tagged bug-reproducing test, a tagged test leaves only with a Retires-test: trailer, and a report lists what left untagged for review to judge"
why: >-
  Every fix already has to show its test failing first (worker kit §9, review kit §4, the
  fail-first review lane), and every check needs a mutation row (brief-rules 16). Those prove
  the test can fail on the day it lands. Nothing holds the test in place afterwards. Between
  2026-09-17 and 2026-09-24 five test functions were deleted from the public tree and none of
  the four commits names the function it removed or says why; and when a migration renamed two
  tests, the Verify row that cited them kept passing with "no tests to run" (#1306). A tag that
  says what a test pins, a trailer that says why a tagged test leaves, and a report that lists
  every departure without one, make the regression suite ratchet instead of leak. The report
  never blocks: it is a rubric for the reviewer, not a ruling (spec §4.11; proposed, ratified by the merge that lands this stream).
wave: 4
depends: ["build-less-brittle/05", "build-less-brittle/06", "build-less-brittle/07"]
unblocks: ["build-less-brittle/12"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 4
authored: "2026-09-24 by the build-less-brittle authoring session (read-only; author-brief format; third-pass amendment)"
sources:
  - "medici-finance/assay#2789; scratch-isolation amendment, freshness-checked 2026-10-13 @ 53c536312"
  - "docs/streams/build-less-brittle/spec.md §3 row 13, §4.11, §11"
  - "tools/desk/cmd/deskdispatch/references/worker-prompt.md §9 (fail-first evidence, line 175 at f7bde6bfa) and §14 (defect class, line 315); worker-prompt-objective.md carries §9 verbatim (line 247)"
  - "tools/desk/cmd/deskdispatch/references/review-prompt.md §4 (line 51) and review-lanes.md §'The fail-first reproduction's two required records' (line 87): the fail-first lane every unknown or blessed-once author gets"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: the finding-class register (`test-evidence (fail-first / mutation) | blocking`, line 524) and the fail-first paragraph (line 735)"
  - "docs/brief-rules.md rule 16 (a brief that adds a check carries a mutation-test row); the committed mutation maps (`tools/desk/internal/deskkit/mutations.json` and 10 siblings)"
  - "#1581 (proposal: a TestRegression_ prefix, a count-can't-drop CI gate, a vacuous-selector gate) — this brief takes the tag and the report and declines both gates; #1580 (fix the class, regression-of:); #1306 (renamed tests leave a Verify row running zero tests); #1657 (the vacuous-row class); #1343 (a deleted Verify row is invisible to the integrity gate: the sibling class, not this brief's)"
  - "git evidence at origin/main 3f2c4505c: `git log --since=2026-09-17 -p -- '*_test.go' | grep '^-func Test'` lists 5 deletions in 4 commits (7af5d2b6c ×2, 96d26fa1c, c16e2dc55, 1cd46a954); no commit body names a deleted function; one (c16e2dc55) says a test was 'inverted'"
  - "freshness-checked 2026-09-24 @ f7bde6bfa: no `// regression:` tag convention, no Retires-test: trailer, no report of deleted or renamed test functions; 315 test files already cite an issue number in a comment, informally"
exec-tier: strong
exec-tier-why: "(b) one convention lands in two implementer kits, the review kit, a skill and the register, and the report must agree with git about what was deleted and what was renamed; (a) the tag-versus-prefix choice is a judgement the brief must settle with reasons."
domain: complicated
consumers:
  - "tools/desk/cmd/deskdispatch/references/worker-prompt.md §9: fixed-here"
  - "tools/desk/cmd/deskdispatch/references/worker-prompt-objective.md §Fail-first evidence: fixed-here"
  - "tools/desk/cmd/deskdispatch/references/review-prompt.md §4: fixed-here"
  - "plugins/assay/skills/pr-review-desk/SKILL.md fail-first paragraph: fixed-here"
  - "docs/contracts.md §Rule register row R-retires-test: fixed-here (the register exists from 07)"
  - "build-less-brittle/12 (the oracle's failure-mode section reads the tags): follow-up build-less-brittle/12"
  - "the statusgen Verify-row test-name lint (a `go test -run <name>` that matches no test; authored in the project layer, not yet landed): out-of-scope (it catches the effect in Verify rows; this brief reports the cause in the test tree, and the rename trailer names the new name so the row is re-pointed in the same PR)"
  - "installed deskdispatch binaries (kits are embedded): out-of-scope (reach consumers on the next desk-tools release and pin bump)"
files:
    - tools/desk/cmd/deskdispatch/references/worker-prompt.md
    - tools/desk/cmd/deskdispatch/references/worker-prompt-objective.md
    - tools/desk/cmd/deskdispatch/references/review-prompt.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - tools/desk/internal/testledger/ledger.go
    - tools/desk/internal/testledger/ledger_test.go
    - tools/desk/internal/testledger/testdata/base/
    - tools/desk/internal/testledger/testdata/head/
    - docs/contracts.md
    - changelog/build-less-brittle-11.md
checks:
  - id: "1"
    class: ci
    run: cd tools/desk && go test ./internal/testledger/ -count=1
    expect:
      - {kind: stdout, op: contains, value: ok}
  - id: "2"
    class: ci
    run: 'cd tools/desk && { go test ./internal/testledger/ -run TestLedgerFixture -count=1 -v; go test ./internal/testledger/ -run TestTrailerGrammar -count=1 -v; } | grep -c -e ''^--- PASS: TestLedgerFixture '' -e ''^--- PASS: TestTrailerGrammar '''
    expect:
      - {kind: stdout, op: ==, value: "2"}
    text: (each top-level test passes once; subtests are not counted)
  - id: "3"
    class: ci
    tags: [mutation]
    run: 'd=$(mktemp -d) && cp -R . "$d/tree" && t=$(git grep -l ''^// regression: #'' -- ''*_test.go'' | sed -n 1p) && n=$(grep -A1 ''^// regression: #'' "$t" | grep -oE ''func (Test[A-Za-z0-9_]+)'' | sed -n 1p | cut -d'' '' -f2) && rm "$d/tree/$t" && cd tools/desk && go test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base="$(git rev-parse --show-toplevel)" -head="$d/tree" | grep -c "retired-untrailed: .*$n \[regression"'
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: (a planted deletion of a tagged test is reported with its tag; the file's other tests are reported too, without the bracket)
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'd=$(mktemp -d) && cp -R . "$d/tree" && t=$(git grep -l ''^// regression: #'' -- ''*_test.go'' | sed -n 1p) && n=$(grep -A1 ''^// regression: #'' "$t" | grep -oE ''func (Test[A-Za-z0-9_]+)'' | sed -n 1p | cut -d'' '' -f2) && sed "s/func $n(/func ${n}Renamed(/" "$t" > "$d/tree/$t" && cd tools/desk && go test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base="$(git rev-parse --show-toplevel)" -head="$d/tree" | grep -c "renamed-untrailed: .*$n → ${n}Renamed"'
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: (a planted rename with an identical body is reported as a rename, not a deletion plus an addition)
  - id: "5"
    class: host
    run: 'cd tools/desk && go test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=c16e2dc55~1 -head=c16e2dc55 | grep -c ''retired-untrailed: .*TestRoleInitWiresWorktreeScopedCredentialHelper'''
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: '(dereference: a real untrailed deletion from the evidence window is reported)'
  - id: "6"
    class: host
    run: 'cd tools/desk && go test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=7af5d2b6c~1 -head=7af5d2b6c | grep -c ''retired-untrailed: .*TestClaimLivenessIsUnknown'''
    expect:
      - {kind: stdout, op: ==, value: "2"}
    text: '(both deletions in #1498''s commit)'
  - id: "7"
    class: host
    run: cd tools/desk && go test ./internal/testledger/ -run TestReportTestLedger -count=1 -args -base=7af5d2b6c~1 -head=7af5d2b6c > /tmp/bl11-r7.out 2>&1; echo "exit=$?"
    expect:
      - {kind: lines, op: contains, value: exit=0}
    text: 'output is `exit=0` (the report passes with two findings: it never blocks by itself). Expect re-written 2026-10-03 (#1862).'
  - id: "8"
    class: host
    run: 'cd tools/desk && go test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=b7a82c025~1 -head=b7a82c025 | grep -c ''verify-rows-naming: TestDedupeSearchOutageNamesTheAPIStatus → docs/streams/desk-tools/brief-21'''
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: '(dereference: the #1306 rename names the Verify row that went vacuous. In b7a82c025 the old test''s body also changed and no tags existed yet, so the ledger sees a deletion, not a rename: `RowsNaming` fires on every untrailed departure, deletions as well as renames, and this row depends on that)'
  - id: "9"
    class: ci
    run: cd tools/desk && go test ./internal/testledger/ -run TestReportTestLedger -count=1 -v -args -base=deadbeefdeadbeef -head=HEAD | grep -c 'could-not-check'
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: (an unresolvable base is could-not-check, never `clean`)
  - id: "10"
    class: ci
    run: 'n=$(git grep -c ''^// regression: #'' -- ''*_test.go'' | awk -F: ''{s+=$2} END{print s+0}''); test "$n" -ge 5 && echo "tags=$n"'
    expect:
      - {kind: stdout, op: '>=', value: "5"}
    text: '`tags=` ≥ 5 (seeded, so rows 3–4 cannot pass vacuously)'
  - id: "11"
    class: ci
    run: 'for f in tools/desk/cmd/deskdispatch/references/worker-prompt.md tools/desk/cmd/deskdispatch/references/worker-prompt-objective.md; do grep -c ''regression: #'' "$f"; done | grep -c ''^[1-9]'''
    expect:
      - {kind: stdout, op: ==, value: "2"}
    text: (both kits carry the tag rule)
  - id: "12"
    class: ci
    run: grep -c 'Retires-test' tools/desk/cmd/deskdispatch/references/review-prompt.md && grep -c 'testledger' plugins/assay/skills/pr-review-desk/SKILL.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: two counts, each ≥ `1`
  - id: "13"
    class: host
    run: 'impl=$(git log --first-parent --format=%H --grep=''^Brief: build-less-brittle/11$'' refs/remotes/origin/main -- . '':!docs/streams'' '':!changelog'' | tail -1); base=${impl:+$impl~1}; base=${base:-$(git merge-base refs/remotes/origin/main HEAD)}; tip=${impl:-HEAD}; test "$(git rev-parse "$base")" != "$(git rev-parse "$tip")" && test "$(git show "$tip:tools/desk/cmd/deskdispatch/references/worker-prompt.md" | wc -l)" -le "$(git show "$base:tools/desk/cmd/deskdispatch/references/worker-prompt.md" | wc -l)" && test "$(git show "$tip:tools/desk/cmd/deskdispatch/references/worker-prompt-objective.md" | wc -l)" -le "$(git show "$base:tools/desk/cmd/deskdispatch/references/worker-prompt-objective.md" | wc -l)" && echo NET-OK'
    expect:
      - {kind: stdout, op: contains, value: NET-OK}
  - id: "14"
    class: host
    run: 'impl=$(git log --first-parent --format=%H --grep=''^Brief: build-less-brittle/11$'' refs/remotes/origin/main -- . '':!docs/streams'' '':!changelog'' | tail -1); base=${impl:+$impl~1}; base=${base:-$(git merge-base refs/remotes/origin/main HEAD)}; tip=${impl:-HEAD}; test "$(git rev-parse "$base")" != "$(git rev-parse "$tip")" && test "$(git show "$tip:tools/desk/cmd/deskdispatch/references/review-prompt.md" | wc -l)" -le "$(git show "$base:tools/desk/cmd/deskdispatch/references/review-prompt.md" | wc -l)" && test "$(git show "$tip:plugins/assay/skills/pr-review-desk/SKILL.md" | wc -l)" -le "$(git show "$base:plugins/assay/skills/pr-review-desk/SKILL.md" | wc -l)" && echo NET-OK'
    expect:
      - {kind: stdout, op: contains, value: NET-OK}
  - id: "15"
    class: ci
    run: grep -cE '^[|] *R-retires-test .*S-review-verdict' docs/contracts.md && grep -c 'TestLedgerFixture' docs/contracts.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '\A1\n[1-9][0-9]*\n?\z'}
    text: '`1`, then ≥ `1` (registered, serving an existing S- row, with a catch source that can fire)'
    unmatched:
      - 'That the catch source can really fire: only its name in the contract table is counted here.'
  - id: "16"
    class: host
    run: 'impl=$(git log --first-parent --format=%H --grep=''^Brief: build-less-brittle/11$'' refs/remotes/origin/main -- . '':!docs/streams'' '':!changelog'' | tail -1); base=${impl:+$impl~1}; base=${base:-$(git merge-base refs/remotes/origin/main HEAD)}; tip=${impl:-HEAD}; test "$(git rev-parse "$base")" != "$(git rev-parse "$tip")" && test "$(git diff --name-only "$base" "$tip" -- tools/desk/cmd | grep -v _test.go | grep -v ''/references/'' | wc -l | tr -d '' '')" = 0 && echo NO-CMD-CHANGE'
    expect:
      - {kind: stdout, op: contains, value: NO-CMD-CHANGE}
    text: (no shipped verb or flag changed; kit text under `references/` is the one allowed edit; base derived, never `HEAD~1`)
  - id: "17"
    class: host
    run: 'd=; impl=$(git log --first-parent --format=%H --grep=''^Brief: build-less-brittle/11$'' refs/remotes/origin/main -- . '':!docs/streams'' '':!changelog'' | tail -1); base=${impl:+$impl~1}; base=${base:-$(git merge-base refs/remotes/origin/main HEAD)}; tip=${impl:-HEAD}; b=$(git rev-parse "$base") && t=$(git rev-parse "$tip") && test "$b" != "$t" && d=$(mktemp -d "${TMPDIR:-/tmp}/bl11-consumers.XXXXXX") && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach "$t" && statusgen --consumers --root "$d" --brief build-less-brittle/11 --base "$b"; s=$?; test -n "$d" && rm -rf "$d"; exit $s'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '(no `consumers:` routing claim is disproved: the `consumers:` claims are judged against the delivering change itself, in a throwaway clone: after the merge, the first-parent commit on main carrying the `Brief: build-less-brittle/11` trailer (the net-weight rows resolve the same commit) diffed against its parent; before the merge, the PR head diffed against its merge-base; the implementer replaces each self-routed entry with `fixed-here` in the same change). A disproved claim fails the row and names the claim; an unresolvable delivering change fails the row rather than passing on an empty diff. Row re-authored 2026-10-06 (#1915): the unpinned form ran against merged main, where the brief is no longer in the diff, and reported COULD-NOT-CHECK; this form runs the same way before and after the merge (the #1908 pattern). Expect first re-written 2026-10-03 (#1862).'
  - id: Q1
    class: model
    target: Is TestRepoTagsReadAsWritten repaired? It reads the live tree and fails on any test file there that does not parse, although its comment says that no test file can turn it red. A good answer shows could-not-check for that case and a corrected comment.
---

# Brief 11 — Regression tests are a ratchet

## Context

files:
- `tools/desk/cmd/deskdispatch/references/worker-prompt.md`: §9, the tag rule and the trailer (≤ 6 lines, offset).
- `tools/desk/cmd/deskdispatch/references/worker-prompt-objective.md`: its verbatim copy of §9.
- `tools/desk/cmd/deskdispatch/references/review-prompt.md`: §4, the three rubric questions for a reported line (≤ 4 lines, offset).
- `plugins/assay/skills/pr-review-desk/SKILL.md`: the fail-first paragraph, the report command and the rubric pointer (≤ 2 lines, offset).
- `tools/desk/internal/testledger/ledger.go` (planned): NEW. Pure functions: `Tests(fsys) []TestFunc` (name, package, tag, body hash) via `go/parser`; `Diff(base, head) Report` (deleted, renamed, added); `ParseTrailers(msgs) []Retirement`; `RowsNaming(fsys, name) []Row` over `docs/streams/**/brief-*.md`.
- `tools/desk/internal/testledger/ledger_test.go` (planned): NEW. `TestLedgerFixture` (planned), `TestTrailerGrammar` (planned), `TestReportTestLedger` (planned) (test-only flags `-base`, `-head`: a revision via `git archive`, or a directory), `TestUnresolvableBaseIsCouldNotCheck` (planned).
- `tools/desk/internal/testledger/testdata/base/`, `tools/desk/internal/testledger/testdata/head/` (planned): NEW. Two fixture trees and a `log.txt` of commit messages.
- `docs/contracts.md`: the tag convention (2 lines under "How a brief cites this") and one register row.
- **Seeded tags** — ≥ 5 existing tests whose comment already names the issue they pin.
- `changelog/build-less-brittle-11.md` (planned)

facts:
- **What already exists, and where.** Fail-first is the worker's obligation in kit §9 ("show
  the check failing before you claim it passes", quoted verbatim from review kit §4) and the
  class version in §14.3 ("show the class guard failing against a PLANTED SECOND instance").
  It is the reviewer's rule in review kit §4, a lane (`fail-first`) for every unknown or
  blessed-once author in `review-lanes.md`, and the `test-evidence` finding class in the
  pr-review-desk register, status `blocking`. Mutation rows are brief-rules rule 16, and 11
  committed mutation maps exist. This brief adds nothing to any of that. It adds what happens
  to the test **after** it lands.
- **The tag: a comment, not a name.** A regression test carries, directly above its
  declaration, `// regression: #<N>[, #<M>…]` (a public issue on the repository; a findings
  id `F-<slug>` or a class issue `class #<N>` are also legal). The alternative, the
  `TestRegression_<repo>_<issue>` prefix proposed in #1581, is declined for four reasons:
  1. Names describe behaviour (`TestClaimLivenessIsUnknownForAMalformedTrailer`). Moving to a
     prefix is a mass rename, and a rename is exactly the defect in #1306: the Verify rows
     that cite the old name keep passing with "no tests to run". 315 test files already cite
     issues in comments, so the tag formalises existing practice instead of replacing names.
  2. One test can pin several incidents; a comment lists them, a name holds one.
  3. `go/parser` reads a doc comment the same way brief 10 reads `// semantic:` markers: one
     marker shape, one parser, no regexes over source.
  4. The prefix's one advantage is a `-run 'TestRegression_'` selector for a count gate. This
     stream declines the gate (a rubric, not a ruling; spec §4.11), so the advantage does not apply.
  The cost is stated: a comment is invisible in `go test -v` output. The report is where the
  tags are made visible, at review, which is where they are needed.
- **The trailer.** A commit that deletes or renames a test function carries one trailer per
  function: `Retires-test: <TestName> — <why>`; for a rename, `Retires-test: <Old> — renamed
  <New>; <why>`. `git interpret-trailers --parse` reads it as-is (checked). A rename's trailer
  names the new name so the same PR re-points every Verify row that named the old one; the
  report lists those rows.
- **The report, never a gate.** `TestReportTestLedger` (planned) logs, for the range `-base..-head`:
  `retired-untrailed: <pkg>.<Test> [regression #N] deleted in <commit>`,
  `renamed-untrailed: <pkg>.<Old> → <New> (body identical|same tag) in <commit>`, and
  `verify-rows-naming: <Old> → docs/streams/<s>/brief-<NN>.md:<row>`. It passes whatever it
  finds. It fails only on its own fixtures, and it skips with `could-not-check (<reason>)` when
  a revision cannot be resolved, never passing silently. CI runs it with the rest of
  `go test ./...` and shows nothing on a pass; the reviewer runs it with `-v` against the
  PR's merge-base and quotes it. A trailed retirement is not reported; a retirement of an
  untagged test is reported without the bracket, so the reviewer weighs a tagged one harder.
- **What the reviewer does with a line** (review kit §4, three questions): is the behaviour
  it pinned still pinned, and by which test; did the reason land as a trailer; if renamed,
  are the Verify rows re-pointed. A departure the reviewer judges unjustified is a
  `test-evidence` finding, the existing blocking class. No new basis, no new class, no new
  gate. A justified departure with a trailer is accepted as written.
- **Mutation specs guard the fix; the tag guards the test.** The mutation entry (kit §9 form
  2, rule 16) proves the test can go red when the fix is reverted, at the PR that lands it.
  The tag and trailer hold the test afterwards: a later PR that removes or renames it must say
  why, and the report puts that in front of the reviewer. One control per time-scale, and
  neither substitutes: a test with a mutation entry and no tag can vanish silently (the five
  deletions), and a tagged test with no mutation entry can be green for the wrong reason (the
  shapes review kit §4 lists). The oracle (12) consumes the tag: each failure mode maps to
  its regression test by `git grep 'regression: .*#<N>'`.
- **Self-referential base.** `git merge-base origin/main HEAD` is `HEAD` on a merged
  checkout (#1657), so the report takes an explicit `-base`, and every Verify row below pins
  one. There is no default range.
- **Three-state.** A `-base` that does not resolve, or a tree with no `_test.go`, is
  `could-not-check` with the reason; a tree with tests and nothing deleted reports `clean`.
- Line counts at f7bde6bfa (for scale; the net ≤ 0 rows derive their own base): worker-prompt.md 358, worker-prompt-objective.md 509,
  review-prompt.md 324, pr-review-desk 968. Briefs 05 and 06 edit the same files earlier in
  the chain; each brief, this one included, offsets its own lines.

design-fit:
  owner: tools/desk/internal/testledger (new; no existing owner reads test functions across two trees)
  contract: S-review-verdict (the rubric lands in the review kit; the register row R-retires-test serves it)
  retires: []
  weight: verbs 0, flags 0, refusals 0, rule-text lines ≤ 0 in each of the four files; one register row
  why-add: n/a (no ratcheted growth); ~250 lines of pure parsing reported under golines. The alternative, #1581's count-can't-drop CI job, needs a workflow scope the worker App lacks and is the gate this stream declines (spec §4.11).

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- No new verb and no new flag on any shipped binary. The report is a test package; its flags live in `_test.go`.
- The report NEVER fails on what it finds. A `t.Fatal` on a reported line is a finding against this brief.
- Kit wording that appears in both implementer kits changes in both in the same commit.
- Each edited file is net ≤ 0 lines. Tighten §9's two worked forms rather than dropping either.

## Task

1. `ledger.go`: `Tests` (planned) over an `fs.FS` (every `*_test.go`; `func Test*`, `Fuzz*`, `Benchmark*`
   with package path, doc-comment tag, and a hash of the normalised body); `Diff` (deleted =
   in base not head; renamed = a deleted whose body hash or tag matches an added in the same
   package; added); `ParseTrailers` over `git log --format='%H%n%(trailers:key=Retires-test,valueonly)%n--'`
   text; `RowsNaming` over `docs/streams/**/brief-*.md` Verify tables (a `-run` selector or a
   bare test name containing `<Old>`), run for every untrailed departure, deleted as well as
   renamed.
2. Fixture trees: base holds 6 tests (2 tagged); head deletes one tagged and one untagged,
   renames one (identical body) and one (same tag, changed body), keeps two, adds one; `log.txt`
   carries one `Retires-test:` trailer covering exactly one of the deletions. `TestLedgerFixture` (planned)
   asserts the exact report: 1 `retired-untrailed` with bracket, 0 for the trailed one, 2
   `renamed-untrailed`, and the decoy (a non-test `func Test…` helper in a `.go` file) ignored.
3. `TestReportTestLedger` (planned): `-base`/`-head` as a revision (`git archive` into a temp dir, 03's
   pattern) or a directory; logs the lines above or `clean`; `t.Skip("could-not-check (…)")`
   on an unresolvable revision. `TestTrailerGrammar` (planned) over the grammar in facts, including the
   rename form.
4. Seed `// regression:` tags on ≥ 5 existing tests whose comment already names the issue
   (candidates: `statusgen/boardhonesty_test.go` `TestBoardHonestyDehousedRowScoped` → #1516;
   `statusgen/attribution_test.go` `TestVerifierFloorHumanTokenIsNotASuppressor`; the
   `claimliveness_test.go` and `modelfloor_test.go` tests added by #1498). Tag only, no other
   edit to those files.
5. Kit §9 (both kits, ≤ 6 lines, offset): the tag on every fail-first test; the trailer on
   every deletion or rename; re-point Verify rows named by the report in the same PR; paste a
   non-empty report under `## Tests retired` in the PR body. Review kit §3 (≤ 4 lines): run the
   report against the merge-base with `-v`; the three questions; an unjustified departure is
   `test-evidence`. Skill (≤ 2 lines): the command and the pointer.
6. `docs/contracts.md`: the tag convention beside 10's marker note; register row
   `R-retires-test` (serves `S-review-verdict`; catch source `TestLedgerFixture` (planned); justifying
   issues #1306, #1581).
7. Changelog fragment.

## Verify (executable — no prose-only DoD items)

Run consumer checks with `TMPDIR` pointing at owned scratch outside the admitted source checkout.
This scratch-location amendment (#2789) preserves the revision selection and assertions;
historical Evidence does not verify the revised row, which needs fresh verifier admission.

Rows run from the root of `medici-finance/assay`. Rows 3–4 are the mutation rows (a planted
deletion and a planted rename must appear in the report). Rows 5–6 dereference the report
against the real deletions this brief cites. Row 7 proves the report cannot block. Rows 11–14
are net ≤ 0 rows.


## Evidence
<!-- appended at implementation time: one row per Verify item — (command, exit code,
     output line(s) or hash, date, runner). "verified" requires a NON-implementer. -->


Verification-Attestation: medici-finance/assay#2526 run=40cbc80d0918789e628633ac5fb4c3f5844f00b8d7fb4766cd966cbfed727c66 source=a4bc0c0cfe0634bef4a4c52c1b7078f1b3f7fd3c brief=docs/streams/build-less-brittle/brief-11-regression-test-ratchet.md model=claude-opus-5-5 tier=any

### Verifier pass — 2026-10-11, assay-verifier-app[bot] (verify-desk, non-implementer), merged main a4bc0c0cf

Delivering change: 0333e8e14 (the first-parent commit on main carrying the `Brief: build-less-brittle/11` trailer). Host: darwin, go1.27.1, git 2.56.0, statusgen v1.0.37, GOFLAGS=-count=1.

The witness table above records rows 1, 2, 3, 4, 9, 10, 11, 12 and 15 (the check:ci rows) as could-not-run: statusgen's network-off sandbox is `unshare --net`, which this darwin host lacks, and the pinned harness image carries no Go toolchain, so `--in-container` cannot execute the Go rows either. Each of those nine rows was therefore also executed by hand from the repo root under macOS `sandbox-exec` with all IP network traffic denied and GOPROXY=off (a curl probe to github.com inside the same profile failed with exit 7, confirming the denial). The observed cells below are from those runs; rows 5–8, 13, 14, 16 and 17 are the witness's own pass rows, cross-checked by a hand run.


Review-section check: TestReportTestLedger's body calls only t.Log and t.Skip/t.Skipf, with no t.Fatal or t.Error, so the report cannot fail on what it finds. Rename pairing in pair() requires exactly one deletion and one addition sharing a key per package, so two tests that share a tag are not collapsed into one rename. Spot-checked seeded tags (#1111, #1939, #1490): each sits directly above the test whose comment describes that issue's fix.

Risk-bearing value: the item carries risk metadata (all `no`, irreversible: no), touches no risk-classed path, and changes no hard-pinned value. Enumerated over the delivering diff (ledger.go literals; the kit and register text): TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64; body-hash truncation `[:16]` (16 hex chars = 64 bits) @ ledger.go:277; rename pairing `len(ds) == 1 && len(as) == 1` @ ledger.go:344; trailer scanner buffer `64*1024` initial / `1024*1024` max @ ledger.go:370; commit abbreviation `12` @ ledger.go:544. Ranked: all are reversible by an edit to a test-only package that never gates a merge. The top two are derived below; the buffer and abbreviation width are operational knobs.

- RISK-VALUE: DERIVED — TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64 — it is the tag convention exactly as the brief's facts specify (`// regression: #<N>[, #<M>…]`) and as docs/contracts.md registers it; the 7 seeded tags and row 10's git grep use the same prefix, so parser, convention and selector agree.
- RISK-VALUE: DERIVED — body-hash width = 16 hex chars (64 bits) @ tools/desk/internal/testledger/ledger.go:277 — a false rename needs two different test bodies in the same package with colliding 64-bit hashes; the birthday bound is about 2^32 tests per package, far beyond any real package, and pair() also requires a one-to-one match, so a collision could at worst mislabel one report line, never block.

**VERIFY: PASS** — 17/17 rows observed passing at a4bc0c0cf; the 9 check:ci rows carry could-not-run in the statusgen witness (no `unshare` on darwin) and were observed passing by hand with the network denied.
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at c690023a864b (17/17 Verify rows pass on merged main)

Verification-Attestation: medici-finance/assay#2923 run=9b28e3e303ee25134788217604de4f2887cce995f783d728ce18b8a205b608a6 source=c690023a864b1c1cfdd55c0a28e19d22e572048d brief=docs/streams/build-less-brittle/brief-11-regression-test-ratchet.md model=claude-opus-5-5 tier=strong

Fresh non-implementer pass on merged main c690023a864b, admitted by `deskdispatch --check-verifier` (rc 0, binding as above). Delivering change: 0333e8e14, the one first-parent commit on main carrying the `Brief: build-less-brittle/11` trailer; the testledger package is unchanged since it. Host: darwin, go1.27.2, git 2.56.0, statusgen v1.0.42, KUBECONFIG=/dev/null. Every row was run by hand under bash from the repo root of the attested home, except row 17, which was run from a throwaway full clone of it at the same commit because the row creates its scratch under the working directory (medici-finance/assay#2789). Rows 3 and 4 copy the tree into a fresh temp dir outside the home. The changelog fragment named in Task 7 was folded into the aggregated changelog by a later release commit (44f60c618), so it is absent from changelog/ at this commit, as expected. Review-section checks: the TestReportTestLedger body calls only t.Log, t.Skip and t.Skipf, so the report cannot fail on what it finds; rename pairing (ledger.go:344) pairs only when exactly one deletion and one addition share a key in a package, and the shared-tag unit case (ledger_test.go:128-142) asserts two tests sharing a tag stay a deletion pair, not one rename; the seeded tag #1516 sits directly above Test Board Honesty Dehoused Row Scoped, whose comment names that issue.


Risk-bearing value: frontmatter risk is all `no` (irreversible: no); the diff touches no risk-classed path and changes no hard-pinned value. Enumerated over the delivering diff (ledger.go literals, kit and register text): TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64; body-hash width `[:16]` @ ledger.go:277; rename pairing `len(ds) == 1 && len(as) == 1` @ ledger.go:344; excluded directory names "testdata", "vendor", "node_modules" @ ledger.go:140 (reversible scan scope, ranked last, no derivation needed). Every entry is reversible by an edit and a release; none can move money, data or authority.

- RISK-VALUE: DERIVED — TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64 — it is the tag shape the brief's facts fix (`// regression: #<N>[, #<M>…]`) and the convention docs/contracts.md:194 registers; Verify rows 3, 4 and 10 select on the same prefix, so parser, convention and selector agree.
- RISK-VALUE: DERIVED — body-hash width = 16 hex chars (64 bits) @ tools/desk/internal/testledger/ledger.go:277 — a false rename needs two different bodies in one package to collide in 64 bits; the birthday bound is about 2^32 tests per package, far past any real package, and pairing must also be one-to-one, so a collision could at worst mislabel one report line in a report that never blocks.
- RISK-VALUE: DERIVED — rename pairing requires len(ds) == 1 && len(as) == 1 @ tools/desk/internal/testledger/ledger.go:344 — the brief's Review section requires that two different tests sharing a tag are two lines, not one rename; a one-to-one key match is the smallest rule that meets it, and an ambiguous key falls back to separate deleted and added lines, which the reviewer still sees.

**VERIFY: PASS** — 17/17 rows observed passing at c690023a864b; gate: model.
Verification-Attestation: medici-finance/assay#3036 run=b8e553cf790ee3ab6c4a7cfd13856a02f9a67236fdda071965bd7fd7a4b3db50 source=bbf8e351624538c2a03159cd5a58116fb97fc293 brief=docs/streams/build-less-brittle/brief-11-regression-test-ratchet.md model=claude-opus-5-5 tier=any

### Verifier pass — 2026-10-15, assay-verifier-app[bot] (verify-desk, non-implementer), merged main bbf8e3516

Input-changed re-verify after the scratch-location amendment (#2789): row 17 now makes its throwaway clone under `TMPDIR`, and the Verify preamble asks for `TMPDIR` outside the admitted checkout. Every row ran with `TMPDIR` set to verifier scratch outside the source checkout. Delivering change: 0333e8e14 (the first-parent commit on main carrying the `Brief: build-less-brittle/11` trailer). No later commit touches the testledger package. Host: darwin, go1.27.2, git 2.56.0, statusgen v1.0.42.

The witness table above records rows 1, 2, 3, 4, 9, 10, 11, 12 and 15 (the check:ci rows) as could-not-run, because statusgen's network-off sandbox is `unshare --net` and this darwin host has no `unshare`. I also ran each of those nine rows by hand from the repo root under macOS `sandbox-exec`, with all IP network traffic denied and GOPROXY=off. A curl probe to github.com inside the same profile failed with exit 7, which confirms the denial. The observed cells below come from those runs. Rows 5–8, 13, 14, 16 and 17 pass in the witness itself, and I checked each again by hand.


Review-section check, run again at bbf8e3516: TestReportTestLedger's body calls only t.Log, t.Skip and t.Skipf. It has no t.Fatal or t.Error, so the report cannot fail on what it finds.

Risk-bearing value: the item carries risk metadata (all `no`, irreversible: no), touches no risk-classed path and changes no hard-pinned value. The amendment under re-verify changes only where scratch lands and adds no literal. Enumerated over the delivering diff (the ledger.go literals plus the kit and register text), unchanged at bbf8e3516: TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64; body-hash truncation `[:16]` @ ledger.go:277; rename pairing `len(ds) == 1 && len(as) == 1` @ ledger.go:344; trailer scanner buffer `64*1024` initial / `1024*1024` max @ ledger.go:370; commit abbreviation `12` @ ledger.go:544. Ranked: an edit to a test-only package that never gates a merge can undo any of them. The top two are derived below. The buffer size and abbreviation width are operational knobs.

- RISK-VALUE: DERIVED — TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64 — this is the tag convention exactly as the brief's facts specify (`// regression: #<N>[, #<M>…]`) and as docs/contracts.md registers it. The 326 tags in the tree and row 10's git grep use the same prefix, so parser, convention and selector agree.
- RISK-VALUE: DERIVED — body-hash width = 16 hex chars (64 bits) @ tools/desk/internal/testledger/ledger.go:277 — a false rename needs two different test bodies in one package whose 64-bit hashes collide. The birthday bound is about 2^32 tests per package, far beyond any real package. pair() also requires a one-to-one match, so a collision could at worst mislabel one report line and could never block.

**VERIFY: PASS** — 17/17 rows observed passing at bbf8e3516. The 9 check:ci rows are could-not-run in the statusgen witness (no `unshare` on darwin) and were observed passing by hand with the network denied.


Verification-Attestation: medici-finance/assay#3535 run=1fb7676a3985f1c9387b8e9413577c3b630278747478a713d848d4bbd1d12a67 source=ecb8c74a4ae8462e4f9388e43dfbbb745d8b36be brief=docs/streams/build-less-brittle/brief-11-regression-test-ratchet.md model=claude-opus-5-5 tier=strong

### Verifier pass — 2026-10-19, assay-verifier-app[bot] (verify-desk, non-implementer), merged main ecb8c74a4

Re-wake verify at merged main ecb8c74a4ae8, admitted by the dispatcher attestation medici-finance/assay#3535 (run 1fb7676a3985, tier strong). The witness table above is a Linux execution witness: `statusgen verifyrun --sandbox container-netns` ran non-dry in a local docker container on image assay-verify:go1.27-py (id sha256:9951b77a257f; assay-verify:go1.27, built FROM golang:1.27.2-trixie, git 2.47, plus python3-yaml, python3-jsonschema and gh), started with `--network none`, GOPROXY=off, the engine's default seccomp profile, and statusgen and the desk tools built from this tree. It recorded 17 pass, 0 fail, 0 could-not-run of 17 Verify rows (verifyrun rc 0; `verifyrun --check` rc 0). The runner choice follows the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). I also ran every row by hand on the darwin host (go1.27.2, git 2.56.0) from the repo root with `TMPDIR` set to verifier scratch outside the checkout; every by-hand result matches the Expect cell, and row 17 passes with both the installed statusgen v1.0.51 and a statusgen built from this tree.

The prior Evidence verdict was PASS on 2026-10-15 at bbf8e3516. Since then medici-finance/assay#3512 (d1f306505) changed only the first-match selection in rows 3 and 4 from `head -1` to `sed -n 1p` so they cannot exit 141 under pipefail (version 3 → 4; assertion and Expect unchanged), and statusgen's consumer check now pins post-merge deliveries (c24f792be). No commit after bbf8e3516 touches the testledger package.


Review-section check, run again at ecb8c74a4: TestReportTestLedger's body calls only t.Log, t.Skip and t.Skipf. It has no t.Fatal or t.Error, so the report cannot fail on what it finds.

Risk-bearing value: the item carries risk metadata (all `no`, irreversible: no), touches no risk-classed path and changes no hard-pinned value. The change under re-verify (medici-finance/assay#3512) edits only Verify-row shell text and adds no literal. Enumerated over the delivering diff (the ledger.go literals plus the kit and register text), unchanged at ecb8c74a4: TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64; body-hash truncation `[:16]` @ ledger.go:277; rename pairing `len(ds) == 1 && len(as) == 1` @ ledger.go:344; trailer scanner buffer `64*1024` initial / `1024*1024` max @ ledger.go:370; commit abbreviation `12` @ ledger.go:544. Ranked: an edit to a test-only package that never gates a merge can undo any of them. The top two are derived below. The buffer size and abbreviation width are operational knobs.

- RISK-VALUE: DERIVED — TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64 — this is the tag convention exactly as the brief's facts specify (`// regression: #<N>[, #<M>…]`) and as docs/contracts.md registers it. The 747 tags in the tree and row 10's git grep use the same prefix, so parser, convention and selector agree.
- RISK-VALUE: DERIVED — body-hash width = 16 hex chars (64 bits) @ tools/desk/internal/testledger/ledger.go:277 — a false rename needs two different test bodies in one package whose 64-bit hashes collide. The birthday bound is about 2^32 tests per package, far beyond any real package. pair() also requires a one-to-one match, so a collision could at worst mislabel one report line and could never block.

**VERIFY: PASS** — 17/17 Verify rows pass with 0 fail in the Linux container-netns witness at ecb8c74a4 and by hand; gate: model, no risk yes.


Verification-Attestation: medici-finance/assay#3638 run=ae91e6458f818069134569f56e7e7b6b0648551ffc86dbeb7d31c4aa79d4871f source=b73d90d774fca8aec8974ef410da63ebcb10eece brief=docs/streams/build-less-brittle/brief-11-regression-test-ratchet.md model=claude-opus-5-5 tier=strong

### Verifier pass — 2026-10-20, assay-verifier-app[bot] (verify-desk, non-implementer), merged main b73d90d77

This is a receipt-bearing re-pass at merged main b73d90d774fc, admitted by the dispatcher attestation medici-finance/assay#3638 (run ae91e6458f81, tier strong). The witness table above is a Linux execution witness. `statusgen verifyrun --sandbox container-netns` ran non-dry in a local docker container on image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie, git 2.47). The container was started with `--network none`, GOPROXY=off and the engine's default seccomp profile, and statusgen and the desk tools were built from this tree. It recorded 17 pass, 0 fail and 0 could-not-run of 17 Verify rows, with verifyrun rc 0 and `verifyrun --check` rc 0. The runner choice follows the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). The pass exists because the earlier outcome receipt could not be derived from the old source: the stream README changed after it (medici-finance/assay#3602).

The substance is the latest prior Evidence on main: the 2026-10-19 verifier pass at ecb8c74a4ae8, landed by medici-finance/assay#3538. There, all 17 rows passed by hand and in the container witness, with 0 fail. Between ecb8c74a4 and b73d90d77, nothing changed in the testledger package, the brief's Verify table or the delivering commit 0333e8e14 that rows 13, 14, 16 and 17 pin. The other commits in that range added text to docs/contracts.md and the two worker kits for other briefs.

Risk-bearing value: the item carries risk metadata (all `no`, irreversible: no), and the source under re-pass adds no literal. The enumerated literals are unchanged at b73d90d77: TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64; body-hash truncation `[:16]` @ ledger.go:277; rename pairing `len(ds) == 1 && len(as) == 1` @ ledger.go:344; trailer scanner buffer `64*1024` / `1024*1024` @ ledger.go:370; commit abbreviation `12` @ ledger.go:544.

- RISK-VALUE: DERIVED — TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:64 — this is the tag convention exactly as the brief's facts specify (`// regression: #<N>[, #<M>…]`) and as docs/contracts.md registers it. Row 10's git grep selects on the same prefix.
- RISK-VALUE: DERIVED — body-hash width = 16 hex chars (64 bits) @ tools/desk/internal/testledger/ledger.go:277 — a false rename needs two different test bodies in one package with colliding 64-bit hashes. The birthday bound is about 2^32 tests per package. pair() also requires a one-to-one match, so a collision could at worst mislabel one report line and could never block.

**VERIFY: PASS** — 17/17 Verify rows pass with 0 fail in the Linux container-netns witness at b73d90d77, on top of the 17/17 by-hand substance at ecb8c74a4; gate: model, no risk yes.

### Re-witness — 2026-11-02 (merged main 2c6c21336a60)

Source 2c6c21336a606e64df057294f21177f16db7b9f8, admitted by the dispatcher attestation medici-finance/assay#5239 (run 618439196cd0). Non-implementer verifier claude-opus-5-5, tier strong. Batch re-witness per medici-finance/assay#2026. The eight `check` rows (5, 6, 7, 8, 13, 14, 16, 17) ran on the darwin host in the table directly below. The nine `check:ci` rows (1, 2, 3, 4, 9, 10, 11, 12, 15) ran in the closed admission bracket in the second table, inside the release-pinned runner image verify-runner v1.0.67 (go1.27.3 linux/amd64, GOPROXY=off, GOTOOLCHAIN=local, docker --network none, sandbox=container-netns).

Verification-Attestation: medici-finance/assay#5239 run=618439196cd0d847b1a62e25db937bd610351311ccfe5b1d03c91f60858797ca source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/build-less-brittle/brief-11-regression-test-ratchet.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:ddf14768e4b78f02e94f6fae4c310c08dc06e0a8db50a2fb68244111759cd68c
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5239 run=618439196cd0d847b1a62e25db937bd610351311ccfe5b1d03c91f60858797ca source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/build-less-brittle/brief-11-regression-test-ratchet.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=618439196cd0d847b1a62e25db937bd610351311ccfe5b1d03c91f60858797ca source=2c6c21336a606e64df057294f21177f16db7b9f8 tree=sha256:ddf14768e4b78f02e94f6fae4c310c08dc06e0a8db50a2fb68244111759cd68c witness=sha256:975f2072090154a6d9a79cdb143b7e7d105a63b8973d52e859ca87d3decf5cac opened=2026-11-02T00:23:19Z closed=2026-11-02T00:25:39Z before=receipt after=check-verifier

The Expect cells were also read against the printed output, in supplemental host re-runs of the same commands at 2c6c21336a60 with output kept outside the home (no acceptance credit). Row 2 printed 2, rows 3, 4, 5, 8 and 9 printed 1, row 6 printed 2, row 7 printed exit=0, row 10 printed tags=1680, row 11 printed 2, rows 12 and 15 printed 1 then 1, rows 13 and 14 printed NET-OK, row 16 printed NO-CMD-CHANGE. Row 17's consumers summary was 5 corroborated, 0 disproved, 3 unchecked. Row 9's skip line read could-not-check ("deadbeefdeadbeef" is neither a directory nor a revision …). The witness output hashes agree: the 1-count rows share one hash, and the 2-count rows share another.

Risk-bearing value: the trigger does not fire (risk metadata present, all `no`; gate: model). Enumerated literals at 2c6c21336a60 over tools/desk/internal/testledger/ledger.go: TagPrefix = "// regression: " @ ledger.go:70; body-hash width `[:16]` @ ledger.go:312; rename pairing `len(ds) == 1 && len(as) == 1` @ ledger.go:379; trailer scanner buffer `64*1024` / `1024*1024` @ ledger.go:405. All of them are reversible by an edit, and the report never blocks.

- RISK-VALUE: DERIVED — TagPrefix = "// regression: " @ tools/desk/internal/testledger/ledger.go:70 — matches the tag convention the brief's facts specify (`// regression: #<N>[, #<M>…]`); row 10's git grep selects on the same prefix.

**VERIFY: PASS** — 17/17 Verify rows pass at 2c6c21336a60 (8 host, 9 in the container-netns bracket); gate: model.


## Review
Gate: model (from frontmatter). The reviewer confirms the report has no failing path other
than its fixtures (grep the package for `t.Fatal`/`t.Error` outside `TestLedgerFixture` (planned) and
`TestTrailerGrammar` (planned)): a report that can block is a gate the driver did not rule. The reviewer
also checks that the rename detector does not over-match (two different tests that happen to
share a tag are two lines, not one rename) and that each seeded tag sits on the test that
pins the cited issue, not on a neighbour in the same file.
