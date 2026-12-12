---
brief: assay:assay:derived-board:12
title: A docs-only pull request is not delivery of a code brief
why: "The reconcile credits a merged pull request that names a brief as that brief's delivery. Two rules already set aside a pull request that only authored or only revised the brief, but a pull request that rewrites several briefs, a stream board, a design record or another planning document passes both and is credited as delivery. On 2026-11-25 one of the fifteen held rows (graph-execution/27) was credited to such a pull request although its code was never built. A second (desktools-v2/30) cited a newer documentation pull request, #4410, in place of its real delivery, #3155; that row's outcome was right but its witness was not. This brief adds the missing rule: for a brief whose deliverables include code, a pull request that changed only documentation is not its delivery."
wave: 0
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [8008]
schema: brief-v2
version: 1
authored: 2026-12-01 by statusgen newbrief
sources:
  - "medici-finance/assay#8008, ask 3: tighten the delivery witness"
  - "statusgen/briefauthoring.go at c08f450727: briefAuthoringOnly, briefRevisionOnly (medici-finance/assay#6091) and the nonDelivery seam both reconcile readers take"
  - "the 2026-11-25 scheduled reconcile commit on main (f05d6c3283): graph-execution/27 credited to PR #3370 and desktools-v2/30 credited to PR #4410, both held on the section 4.4 design gate"
  - "PR #3155 (merged fe52a4fa8c, 2026-10-16, trailer Brief: desktools-v2/30): added tools/desk/cmd/deskgitlab/, the code desktools-v2/30 plans"
  - "git diff --name-only of the two merges on main (207e928 for #3370, 1095a3a for #4410), read 2026-12-01"
  - freshness-checked 2026-12-01 @ c08f450727 (origin/main)
exec-tier: any
exec-tier-why: "One more classifier beside two existing ones, behind the same seam, with recorded fixtures."
domain: clear
outcome: none
consumers:
  - "statusgen/briefevidence.go (notImplementation, reached through nonDelivery in statusgen/briefauthoring.go, which the reconcile Brief: trailer fold and the --backfill match both read): fixed-here"
  - "the Delivered, record owed section (statusgen/46), which flags a docs-only witness for the brief owner: out-of-scope (unchanged; it sees fewer such rows)"
  - "deskdispatch's BriefAuthoringOnly and the shared brief_authoring_vectors.json: out-of-scope (unchanged; this rule is reconcile-only, like the revision rule)"
---

# Brief 12 — A docs-only pull request is not delivery of a code brief

## Context

files: `statusgen/briefevidence.go`, `statusgen/briefauthoring.go`, `statusgen/briefauthoring_test.go` (planned), `statusgen/testdata/docs_only_witness/` (planned), `changelog/derived-board-docs-only-witness.md` (planned)

facts (c08f450727, 1 December 2026):
- `nonDelivery` (briefauthoring.go) is the one seam both reconcile readers take; it calls
  `notImplementation` (briefevidence.go), which holds the per-pull-request rules. Together they set aside a
  declared partial delivery, an authoring-only pull request (it adds the brief's file and
  touches only boards, briefs and changelog fragments), a revision-only pull request (it touches
  only the brief's own file, its own board and changelog fragments) and an Evidence-only one.
  Anything else stays a witness. An unreadable file list derives unknown and refuses `--apply`.
- PR #3370 (merged 207e928, 2026-10-19) is credited as delivery of graph-execution/27. Its nine
  changed paths are a changelog fragment, the graph-execution board, briefs 22, 26 and 27 in that stream,
  three desk-tools briefs and `docs/streams/graph-execution/task-workflow-program.md`. The brief
  plans a loop-admin Go file under tools/desk/internal/loopengine, which does not exist on main.
- PR #4410 (merged 1095a3a, 2026-10-25) is credited as delivery of desktools-v2/30. Its two
  changed paths are `docs/streams/decisions/DR-gitlab-fleet.md` (added) and the brief's own file.
  The brief's code was already delivered: PR #3155 (merged fe52a4fa8c, 2026-10-16, trailer
  `Brief: desktools-v2/30`) added `tools/desk/cmd/deskgitlab/`, the Go command the brief plans.
  So #4410 is a newer documentation pull request that displaced the older real delivery as the
  cited witness. Once #4410 is set aside the reconcile credits #3155, the row still moves to
  implemented and is still held on the section 4.4 design gate; only the cited witness changes.
- Neither pull request is authoring-only or revision-only: #3370 touches other briefs and a
  planning document, #4410 adds a design record.
- A re-homing pull request moves brief files and board rows between streams. It too touches
  only files under `docs/`.

layering: no new component. One more rule behind the existing `nonDelivery` seam.

design-fit:
  owner: statusgen (reconcile witness readers)
  contract: "a pull request is set aside only when the brief is a code brief and every file the pull request touched is documentation; everything else keeps today's answer"
  retires: []
  weight: "verbs 0, flags 0, refusals 0, rule-text lines about 6"
  why-add: "the two existing rules key on the brief's own file and miss a wider documentation change"

## Read first

- `statusgen/briefauthoring.go` (header comment, `briefRevisionOnly`, `nonDelivery`),
  `statusgen/briefevidence.go` (`notImplementation`) and `statusgen/reconcilebackfill.go`
  `applyReconcileBackfillWith`.
- `statusgen/brieffile.go` `extractContextDeclaredPaths` and `BriefFile.DeclaredPaths`: the
  existing reader of a brief's Context `files:` paths, inline or as a list.
- `statusgen/testdata/brief_authoring_vectors.json`: the shared vector this rule must not change.

## Ground rules

- The rule can only remove a witness. It never makes a pull request a witness that is not one
  today, and it never writes a README row.
- Reconcile-only, like the revision rule. Do not change deskkit's `BriefAuthoringOnly` or the
  shared vector file.
- Three-state: an unreadable pull-request file list stays unknown, as today. A brief file that
  cannot be read or parsed is not classified as a code brief, so the pull request keeps today's
  answer.
- Isolated branch and draft PR. Stop at `implemented`; a different identity verifies.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Task

1. **Classify the brief.** A brief is a code brief when its Context `files:` paths or its
   `## Deliverables` section name at least one path outside documentation. Read the `files:`
   paths through the existing reader, `BriefFile.DeclaredPaths` (`extractContextDeclaredPaths`),
   which takes both the inline form and the multi-line list form (desktools-v2/30 uses the
   list); do not write a second, line-only parser. In `## Deliverables` prose, a path is a
   code span with no spaces that contains `/` or ends in a file extension. A documentation path
   is one under `docs/` or `changelog/`, or any path ending `.md`. A brief that names no path,
   or names only documentation paths, is not a code brief.
2. **Classify the pull request.** A pull request is documentation-only when its file list is
   non-empty and every path, including both halves of a rename, is a documentation path.
3. **Set it aside.** In `notImplementation` (`statusgen/briefevidence.go`), which `nonDelivery`
   calls, after the existing rules, report non-delivery for a
   documentation-only pull request of a code brief, with a reconcile NOTICE naming the pull
   request, the brief and the rule, in the style of the existing notices.
4. **Fixtures.** Record the two file lists from Context in `testdata/docs_only_witness/`, each
   with the brief's `files:` paths as of c08f450727, and assert both are set aside. Record
   #3155's file list beside #4410's and assert that, with both credited to desktools-v2/30,
   the newer documentation-only #4410 no longer displaces the older #3155: #3155 is the
   witness. Add two counter-fixtures that must stay witnesses: a documentation brief delivered
   by a documentation-only pull request, and a code brief delivered by a pull request that also
   changes one Go file.
5. Add the changelog fragment.

## Deliverables

- The rule and its NOTICE in `notImplementation`, `statusgen/briefevidence.go`.
- Tests in `statusgen/briefauthoring_test.go` (planned) and fixtures in `statusgen/testdata/docs_only_witness/`.
- `changelog/derived-board-docs-only-witness.md` (planned).

## Verify

Commands run from this repository root. Each row greps the exact PASS line, so a selector that
matches nothing fails the row.

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci +dereference | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessFixtures$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessFixtures " "$out")` | exit 0; PASS line printed. The #3370 file list against graph-execution/27 and the #4410 file list against desktools-v2/30 are each reported as non-delivery with the NOTICE; #3155's file list against desktools-v2/30 is still a delivery |
| 2 | check:ci +neighbour | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessKeepsRealDelivery$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessKeepsRealDelivery " "$out")` | exit 0; PASS line printed. A documentation brief delivered by a documentation-only pull request, a code brief delivered by a pull request with one Go file, an unreadable brief file and an empty file list each keep today's answer |
| 3 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessMutation$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessMutation " "$out")` | exit 0; PASS line printed. With the new rule switched off through its test seam, the #3370 fixture is a witness again, and the test asserts that it is |
| 4 | check:ci +flow | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessBackfill$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessBackfill " "$out")` | exit 0; PASS line printed. Through `applyReconcileBackfillWith`, a documentation-only match for a code brief leaves the row at todo, and the trailer fold gives the same answer. With an older real delivery and a newer documentation-only pull request both credited to one code brief (the #3155 and #4410 fixtures for desktools-v2/30), both readers cite the older real delivery and the row still moves to implemented |
| 5 | check:ci +neighbour | `(cd statusgen && GOWORK=off go test -count=1 -timeout 900s -run 'Authoring\|Revision\|Backfill\|Reconcile' .)` | exit 0; the authoring, revision, backfill and reconcile tests still pass, including the shared-vector coupling test |
| 6 | check | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-db12" .) && (out=$(mktemp) && trap 'rm -f "$out"' 0 && { "${TMPDIR:-/tmp}/sg-db12" --root . --lint > "$out" 2>&1; grep -E '^LINT: ' "$out" && ! grep -e '^PROBLEM: derived-board/12:' -e '^PROBLEM: docs/streams/derived-board/brief-12' "$out"; })` | exit 0: a LINT summary line is printed and no PROBLEM line names this brief. The summary is not the assertion: offline, without `--acceptance-forge`, pre-existing "acceptance transition: could-not-check repository authority" PROBLEMs on other briefs can make it `LINT: FAIL`; CI's run with that flag is the whole-corpus gate |
| 7 | check | `statusgen --root . --consumers --brief assay:assay:derived-board:12 --base c08f45072754e77a6979a59113904b16a7c31cd1` | pre-merge, on the authoring branch: exit 0; summary 0 corroborated, 0 disproved, 3 unchecked. The delivery PR re-routes each `follow-up derived-board/12` entry to `fixed-here` and pins this row to `--delivery` (its merge commit) and `--base` (that commit's first parent); it then expects every code path named here to be corroborated, none disproved |

## DoD

- Every Verify row passes on the merged head.
- A dry-run reconcile on main no longer credits PR #3370 to graph-execution/27; that row stays
  at todo.
- The same dry-run credits PR #3155, not PR #4410, to desktools-v2/30; that row still moves to
  implemented and is still held on the section 4.4 design gate, as before.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-db12" .) && (out=$(mktemp) && trap 'rm -f "$out"' 0 && { "${TMPDIR:-/tmp}/sg-db12" --root . --lint > "$out" 2>&1; grep -E '^LINT: ' "$out" && ! grep -e '^PROBLEM: derived-board/12:' -e '^PROBLEM: docs/streams/derived-board/brief-12' "$out"; })` | pass exit=0 | sha256:72176dd84c60 | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 7 | `statusgen --root . --consumers --brief assay:assay:derived-board:12 --base c08f45072754e77a6979a59113904b16a7c31cd1` | pass exit=0 | sha256:c8a61e4e5b15 | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8383 run=2abb4f7786a21564b5d7a85cccabba41a27b6d58ea09e7282368434d8308c3d4 source=f76229fe6e1c59cbef47548fcbde6c13be02440e brief=docs/streams/derived-board/brief-12-a-docs-only-pull-request-is-not-delivery-of-a-code-brief.md model=claude-opus-5-5 tier=any


| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessFixtures$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessFixtures " "$out")` | pass exit=0 sandbox=container-netns | sha256:fbbddbfb0f70 | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessKeepsRealDelivery$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessKeepsRealDelivery " "$out")` | pass exit=0 sandbox=container-netns | sha256:56af47af0062 | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessMutation$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessMutation " "$out")` | pass exit=0 sandbox=container-netns | sha256:5553ae84b797 | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessBackfill$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessBackfill " "$out")` | pass exit=0 sandbox=container-netns | sha256:39aaf69f7c2a | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `(cd statusgen && GOWORK=off go test -count=1 -timeout 900s -run 'Authoring\|Revision\|Backfill\|Reconcile' .)` | pass exit=0 sandbox=container-netns | sha256:cba6ef52e125 | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-db12" .) && (out=$(mktemp) && trap 'rm -f "$out"' 0 && { "${TMPDIR:-/tmp}/sg-db12" --root . --lint > "$out" 2>&1; grep -E '^LINT: ' "$out" && ! grep -e '^PROBLEM: derived-board/12:' -e '^PROBLEM: docs/streams/derived-board/brief-12' "$out"; })` | pass exit=0 sandbox=container-netns | sha256:78bc3dbe3d17 | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `statusgen --root . --consumers --brief assay:assay:derived-board:12 --base c08f45072754e77a6979a59113904b16a7c31cd1` | pass exit=0 sandbox=container-netns | sha256:03909e0238fd | 2026-12-04 | assay-verifier-app[bot] @ f76229fe6e1c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:35d6fec10f0f2c13efdd867bd3ebc8f3b760dd8403ef0a080e7d9f974ca978ec
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8383 run=2abb4f7786a21564b5d7a85cccabba41a27b6d58ea09e7282368434d8308c3d4 source=f76229fe6e1c59cbef47548fcbde6c13be02440e brief=docs/streams/derived-board/brief-12-a-docs-only-pull-request-is-not-delivery-of-a-code-brief.md model=claude-opus-5-5 tier=any
Admission-Bracket: run=2abb4f7786a21564b5d7a85cccabba41a27b6d58ea09e7282368434d8308c3d4 source=f76229fe6e1c59cbef47548fcbde6c13be02440e tree=sha256:35d6fec10f0f2c13efdd867bd3ebc8f3b760dd8403ef0a080e7d9f974ca978ec witness=sha256:03c40a9c177277f18bc9229b974f7f28ae2b5de3148f58b6ca87ec569cc3a51b opened=2026-12-04T11:35:49Z closed=2026-12-04T11:39:34Z before=receipt after=check-verifier

Verifier pass on merged main f76229fe6e1c59cbef47548fcbde6c13be02440e (delivery PR #8357, merge 7265ef335ba409b95af53ffca211b37d3979f82b). Rows 1 to 7 ran in the pinned verify-runner image under `--network none`, inside the closed admission bracket above; `statusgen verifyrun --bracket-digest` reported verdict=match. Rows 6 and 7 also carry the earlier admitted host witness above; the bracket rows are the later witness for both.

Supplemental observations — diagnostics only, no acceptance credit for any row; the verifier ran each by hand on the host. Same commit, pinned statusgen v1.0.97, fresh HOME holding a roster copy, no forge credential.

- S1 (2026-12-04), row 6's lint step, full output read: exit 1 from the lint itself; LINT: FAIL 6 problem(s), all six the offline acceptance-transition human-authority PROBLEM the Expect anticipates, on agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16; no PROBLEM line names this brief.
- S2 (2026-12-04), row 7's exact command, full output read: exit 0; summary: 1 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing. CORROBORATED is the statusgen briefevidence.go consumer (fixed-here); the two UNCHECKED entries are the two out-of-scope consumers. The Expect's 0/0/3 summary is the pre-merge authoring-branch reading; the row was not re-pinned to a delivery form, and on merged main every fixed-here code path is corroborated and none is disproved, which is the post-merge expectation.
- S3 (2026-12-04), test bodies for rows 1 to 4, read at the observed source: row 1 asserts #3370 and #4410 set aside with a NOTICE naming PR, brief and rule, #3155 kept, and #3155 chosen by both the trailer fold and the backfill match; row 3 flips the rule seam off and asserts #3370 is a witness again.

Check-definition note (no delivery defect): row 6's negative grep keys on "PROBLEM: derived-board/12:" and the brief path, but the Evidence-actor lint names this brief as "derived-board/brief-12:", which neither pattern matches. A discarded probe observed that form while an unstamped host witness sat in the working tree.

Risk-bearing values (brief risk all no, reversible by edit; enumeration covered the code diff of PR #8357: statusgen briefevidence.go and briefauthoring.go):

- RISK-VALUE: DERIVED — isDocPath prefixes and suffix = "docs/", "changelog/", ".md" @ statusgen/briefevidence.go:117 — the brief's Task 1 defines a documentation path as exactly these three.
- RISK-VALUE: DERIVED — docsOnlyWitnessRule = true @ statusgen/briefevidence.go:108 — the production setting turns the rule on; row 3 shows false restores the #3370 witness, as the brief's mutation row requires.
- RISK-VALUE: NAMED, NOT DERIVED — deliverableExtRe = `\.[a-z0-9]{1,5}$` @ statusgen/briefevidence.go:135 — the brief says only "ends in a file extension"; the one-to-five lowercase bound has no stated source. A version-like code span in Deliverables (for example v1.0) would match and classify a brief as code. Reversible, and it can only set aside a documentation-only pull request.

**VERIFY: PASS** — 7/7 rows pass in the closed container bracket at f76229fe6e1c.

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessFixtures$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessFixtures " "$out")` | pass exit=0 sandbox=container-netns | sha256:fbbddbfb0f70 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessKeepsRealDelivery$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessKeepsRealDelivery " "$out")` | pass exit=0 sandbox=container-netns | sha256:56af47af0062 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessMutation$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessMutation " "$out")` | pass exit=0 sandbox=container-netns | sha256:5553ae84b797 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 4 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -timeout 900s -v -run '^TestDocsOnlyWitnessBackfill$' . > "$out" && grep -F -- "--- PASS: TestDocsOnlyWitnessBackfill " "$out")` | pass exit=0 sandbox=container-netns | sha256:39aaf69f7c2a | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 5 | `(cd statusgen && GOWORK=off go test -count=1 -timeout 900s -run 'Authoring\|Revision\|Backfill\|Reconcile' .)` | pass exit=0 sandbox=container-netns | sha256:bdeea938077b | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 6 | `(cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg-db12" .) && (out=$(mktemp) && trap 'rm -f "$out"' 0 && { "${TMPDIR:-/tmp}/sg-db12" --root . --lint > "$out" 2>&1; grep -E '^LINT: ' "$out" && ! grep -e '^PROBLEM: derived-board/12:' -e '^PROBLEM: docs/streams/derived-board/brief-12' "$out"; })` | pass exit=0 sandbox=container-netns | sha256:78bc3dbe3d17 | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
| 7 | `statusgen --root . --consumers --brief assay:assay:derived-board:12 --base c08f45072754e77a6979a59113904b16a7c31cd1` | pass exit=0 sandbox=container-netns | sha256:924e22c104aa | 2026-12-05 | assay-verifier-app[bot] @ 76a42880d740 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=76a42880d740 |
Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8428 run=31af1fd65ca5992d863c819d7215ec919f5e8a8c696cb7e6efd9a189c70e7f34 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/derived-board/brief-12-a-docs-only-pull-request-is-not-delivery-of-a-code-brief.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=31af1fd65ca5992d863c819d7215ec919f5e8a8c696cb7e6efd9a189c70e7f34 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:3be562fcc9f9f3e11fddc2563685e5bea208f6d92e17186f3ab6d271fd275e50 opened=2026-12-05T00:24:27Z closed=2026-12-05T00:40:46Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Verifier pass on merged main 76a42880d7402753e595157fde2d17fc79b3b292 (delivery PR #8357, merge 7265ef335ba409b95af53ffca211b37d3979f82b, an ancestor of that head). Rows 1 to 7 ran in the pinned verify-runner v1.0.98 image (by digest, as the Container-Image line records) under `--network none`, inside the closed admission bracket above, with the open step's module cache, roster copy and git history mounted read-only; `statusgen verifyrun --bracket-digest` on the closed witness reported verdict=match with span-lines tree-digest:1, container-image:1, attestation:1. The run used `--fail-first --delivering-commit 7265ef335ba4` with an exported history pack; the brief answers all four risk questions no and tags no row risk-bearing, live, mutating or end-to-end, so the runner reported no risk-bearing row and every Base cell reads not-selected. Base results: none established (no base run was owed or made); this is not a red or green baseline.

Supplemental observations — diagnostics only, no acceptance credit for any row; the verifier ran each on the host at the same commit with the pinned statusgen v1.0.98, a fresh HOME holding the roster copy and no forge credential.

- S1 (2026-12-05), row 7's exact command, full output read: exit 0; summary: 1 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing. CORROBORATED is the statusgen briefevidence.go consumer (fixed-here); the two UNCHECKED entries are the two out-of-scope consumers. The Expect's 0/0/3 is the pre-merge authoring-branch reading; on merged main every fixed-here code path is corroborated and none is disproved, which is the post-merge expectation the same cell states.
- S2 (2026-12-05), repo-wide lint with the pinned binary (row 6 builds its own), full output read: exit 1; LINT: FAIL 6 problem(s), all six the offline acceptance-transition human-authority PROBLEM the Expect anticipates (agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54, graph-execution/16); no PROBLEM or NOTICE line names derived-board/12 or its brief file.

Risk-bearing values (brief risk all no, reversible by edit and redeploy; enumeration covered the code diff of PR #8357: statusgen briefevidence.go and briefauthoring.go; the briefauthoring.go change adds a field and a call, no literal):

- RISK-VALUE: DERIVED — isDocPath prefixes and suffix = "docs/", "changelog/", ".md" @ statusgen/briefevidence.go:117 — the brief's Task 1 defines a documentation path as exactly these three.
- RISK-VALUE: DERIVED — docsOnlyWitnessRule = true @ statusgen/briefevidence.go:108 — production turns the rule on; row 3 shows false restores the #3370 witness, as the mutation row requires.
- RISK-VALUE: NAMED, NOT DERIVED — deliverableExtRe = `\.[a-z0-9]{1,5}$` @ statusgen/briefevidence.go:135 — the brief says only "ends in a file extension"; the one-to-five lowercase bound has no stated source. Reversible, and it can only set aside a documentation-only pull request.
- RISK-VALUE: DERIVED — URL exclusion "://" @ statusgen/briefevidence.go:151 — a URL in Deliverables prose is not a repository path, so it must not make a brief a code brief; it can only keep a witness.

**VERIFY: PASS** — 7/7 rows pass in the closed container bracket at 76a42880d740.

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
