---
brief: assay:assay:desktools-v2:84
title: Bind the cross-repository fail-first base to a delivery anchor
why: "A brief tracked in one repository and delivered in another can only be admitted for verification after its delivering change has merged, and at that point the exact merge-base rule for its fail-first base always refuses. Its risk-bearing rows can never get a fail-first witness, so the brief can never close. Recording the delivering change's merge commit in the receipt, as the forge records it, gives both the runner and the closure gate a base they can derive and check without trusting the run."
wave: 2
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: "It changes how a verification control picks the tree where risk-bearing rows must fail. A defect here would credit a fail-first witness run against a tree that already holds the change, or against a change that is not the one the brief describes, and a brief would close on rows that prove nothing. The driver ratifies the design record before work starts and accepts the change at done."
decision-issue: 8940
ruling: "https://github.com/medici-finance/assay/issues/8940#issuecomment-7722525440"
design: DR-delivery-anchor
issues: [5544, 2721]
schema: brief-v2
version: 1
authored: 2026-12-14 by worker-desk (authoring for #5544)
sources:
  - "#5544 — the issue: cross-repository fail-first refused on both lanes; the driver's direction comment (https://github.com/medici-finance/assay/issues/5544#issuecomment-7702575603) asks for a delivery anchor in the version 2 receipt, brief and spec first"
  - "#5550 — merged under ruling A on #5544: the exact deliverable merge-base rule this brief keeps for pre-merge runs"
  - "#2721 (open) — fail-first base: identify the delivering change, not just an ancestor of the merge-base"
  - "docs/streams/decisions/DR-delivery-anchor.md — the design record this brief cites; added in the same pull request and ratified as drafted on #8940"
  - "docs/streams/desktools-v2/brief-83-admit-acceptance-transitions-for-cross-repository-briefs.md and docs/streams/decisions/DR-crossrepo-transition.md — the version 2 binding fields and the accepted residual that the tracking delivery coordinate is not related to a deliverable commit"
  - docs/verify-row-strength.md (the cross-repository paragraph and the Base cell rules)
  - docs/container-baseline-history.md (the version 2 history-pack paragraph)
  - "plugins/assay/skills/verify-desk/SKILL.md (Name the delivering commit)"
  - freshness-checked 2026-12-17 @ 89333ffb35 (origin/main)
exec-tier: strong
exec-tier-why: "It moves a verification control's trust from a run-supplied value to a forge record across the cross-repository admission boundary; the issuer, the runner and the closure gate each need adversarial review of their fail-closed paths, and a mistake credits a witness that proves nothing."
domain: complicated
outcome: none
consumers:
  - "tools/desk/internal/deskkit/verifiercrossrepo.go (`prepareVerifierCrossRepo`, `verifierCrossRepoCheck`), tools/desk/cmd/deskdispatch/verifierattestation.go (the delivering-change flag) and deskcore/attestation (the binding and attestation-line fields): follow-up desktools-v2/84"
  - "statusgen/failfirst.go (`failFirstCrossRepoBaseRev`), statusgen/verifyrun.go (the version 2 `--delivering-commit` refusal and the base selection), statusgen/containerbracket.go (the open step's fail-first base selection in `runOpenAcceptance`), statusgen/verifieradmission.go and statusgen/witnessgate.go (`failFirstCrossAnchor`, `crossRepoBaseExact`): follow-up desktools-v2/84"
  - "tools/desk/internal/deskkit/verifieranchor_test.go and statusgen/failfirst_anchor_test.go (new files): follow-up desktools-v2/84"
  - "docs/verify-row-strength.md, docs/container-baseline-history.md, plugins/assay/skills/verify-desk/SKILL.md and the generated Cursor mirror: follow-up desktools-v2/84"
  - "pre-merge version 2 base selection (the exact merge-base rule), same-repository `--delivering-commit`, and history-pack import: out-of-scope (unchanged, because DR-delivery-anchor keeps each of them as it is and row 7 pins the pre-merge rule; this brief adds only the post-merge anchor path)"
  - "squash and rebase merges (a one-parent anchor): out-of-scope (stay refused, because a rebase merge's first parent can carry part of the change and no check here proves it does not; admitting them needs a later design record)"
---

# Brief 84 — Bind the cross-repository fail-first base to a delivery anchor

## Context

files: tools/desk/internal/deskkit/verifiercrossrepo.go, tools/desk/cmd/deskdispatch/verifierattestation.go, deskcore/attestation (binding and line), statusgen/failfirst.go, statusgen/verifyrun.go, statusgen/containerbracket.go, statusgen/verifieradmission.go, statusgen/witnessgate.go, tools/desk/internal/deskkit/verifieranchor_test.go (new), statusgen/failfirst_anchor_test.go (new), docs/verify-row-strength.md, docs/container-baseline-history.md, plugins/assay/skills/verify-desk/SKILL.md, .cursor/skills/verify-desk/SKILL.md (generated mirror).

facts (main `89333ffb35`):
- One issuer mints the version 2 receipt. `prepareVerifierCrossRepo` (`tools/desk/internal/deskkit/verifiercrossrepo.go:149`) is the only `Version: 2` binding construction outside tests. It refuses unless the deliverable home's HEAD equals its fetched `refs/remotes/origin/main` (`:196`-`:203`, "verifier source is not fetched origin/main"), and records that commit as `Source: head` (`:265`).
- The check side requires the attested commit. `verifierCrossRepoCheck` (`:358`) refuses unless HEAD equals `source=` and is detached (`:410`).
- Pre-merge admission is same-repository only. `PrepareVerifierHeadAttestationAt` (`tools/desk/internal/deskkit/verifierattestation.go:314`) refuses a cross-repository brief (`:318`-`:320`). So a version 2 receipt exists only once the deliverable's origin/main holds the change.
- Two lanes consume the receipt. The host lane reads it through `verifierAdmissionReceipt` (`statusgen/verifieradmission.go:73`); the container lane through the bracket's check binding (`checkBinding`, `statusgen/containerbracket.go:379`), which `statusgen/verifyrun.go` reads (`:3642`-`:3648`, where a version 2 binding marks the run cross-repository).
- The runner's base rule. `failFirstCrossRepoBaseRev` (`statusgen/failfirst.go:489`) accepts only the exact merge-base of HEAD and origin/main, and refuses when that merge-base is HEAD (`:501`-`:503`). `statusgen/verifyrun.go:3672` refuses `--delivering-commit` on a version 2 run outright.
- The runner picks the version 2 base in two places. Besides the run (`statusgen/verifyrun.go:3667`-`:3675`), the container bracket's open step picks it too: with `--fail-first` and `--module-cache`, `runOpenAcceptance` (`statusgen/containerbracket.go:830`) resolves the base for a version 2 binding at `:994`-`:1006`, refusing `--delivering-commit` (`:999`-`:1000`) and calling `failFirstCrossRepoBaseRev` (`:1001`-`:1002`), then records that base in the receipt's module cache. A container fail-first run whose resolved base differs from the recorded one refuses before any row runs (`containerBaseCacheProblem`, `:598`, called at `statusgen/verifyrun.go:3686`; #8409).
- The gate's base rule. `failFirstCrossAnchor` (`statusgen/witnessgate.go:486`) reports could-not-check when the merge-base of the attested source and origin/main is the source itself (`:521`-`:523`); `crossRepoBaseExact` (`:416`) accepts only that merge-base.
- Together: a version 2 run's source is origin/main at preparation, so its merge-base is itself, and every post-merge risk-bearing fail-first run is refused (#5544).
- The forge already records the merge. `PullRequest.MergeCommitSHA` (`tools/desk/internal/deskkit/forge.go`) is set only for a merged change; GitHub's test-merge commit on an open change is dropped, and GitLab fills it from the merge or squash commit (a fast-forward reports none). `PullRequest.HeadSHA` carries the change's head.
- The issuer can read it. `ResolveVerifierHeadForge` (`tools/desk/internal/deskkit/verifierhead.go:311`) resolves the forge under the dispatcher role, and pre-merge admission already reads change heads through `GetPullRequest` with it.
- A delivering change names its tracking brief with a `Cross-repo-brief:` trailer in its body (`docs/lifecycle-preflight.md`).

Design-fit: this is the post-merge counterpart of ruling A on #5544. The pre-merge rule stays exactly as #5550 built it. After a merge the base comes from a forge record bound into the receipt at preparation and re-checked by each consumer, which is the same split DR-transition-netns and DR-crossrepo-transition use: forge reads happen on the dispatch host and their results are bound into the receipt, never supplied by the run.

single-point-of-failure: the anchor check at the issuer. If it accepted a commit that is not the delivering change's merge (an open change's test-merge commit, a commit off main, a rebase merge's last commit, or a change of another repository), both consumers would derive a base from it and could credit a witness run on a tree that already holds the change. It is backed by the runner and the gate each re-checking the anchor's ancestry and shape on their own checkout, so a wrong anchor that the git facts can expose refuses at two more points. The forge facts (merged, base branch, head, trailer) are checked once, at the issuer; the runner and the gate do not read the forge. `DR-delivery-anchor` states the same split; the ruling on #8940 ratified it as drafted and did not adopt a consumer-side forge re-read, so Tasks 3 and 4 and Verify rows 4 and 5 stand as written.

## Human decision

Decide before work starts: how a post-merge cross-repository fail-first run finds its base.

1. **Recommended: a forge-recorded delivery anchor in the receipt.** The issuer reads the delivering change's merge record and binds its merge commit into the version 2 receipt. The runner and the closure gate derive the base as the anchor's first parent and fail closed when the anchor is absent or unresolvable. This is the direction on #5544 (https://github.com/medici-finance/assay/issues/5544#issuecomment-7702575603).
2. **A run-supplied delivering commit.** Accept `--delivering-commit` on a version 2 run with an ancestry check. Smaller, but the value comes from the run and nothing ties it to the brief's change.
3. **No change.** Keep the exact merge-base rule. Post-merge cross-repository fail-first stays refused and such briefs never close.

The direction comment on #5544 chose option 1. It does not name this brief or the design record, so it is not this brief's `ruling:`; the ruling is the driver's comment on #8940 (see Design approval required).

### Design approval required

Option 1 requires the design record `DR-delivery-anchor`, added in the pull request that adds this brief, and the driver's ratification of its content before this brief moves to `in-progress`. The driver ratified it as drafted on #8940.

- **What the record states.** The anchor field and its source of truth; how runner and gate derive the base; the fail-closed cases; that `--delivering-commit` on a version 2 run must equal the anchor; that the pre-merge exact merge-base rule is unchanged; and that a version 2 receipt without the anchor is refused for risk-bearing rows.
- **How it is approved.** The decision issue is #8940 (`decision-issue:` above). Its body carries the record's marker, `<!-- decision-gate: DR-delivery-anchor -->`; the decision-gate hold reads this brief's own ruling only from a comment on that issue, and only when the body also carries this brief's marker, `<!-- decision-gate: desktools-v2/84 -->`. The driver comments from the driver's own account on #8940, naming `DR-delivery-anchor` and `desktools-v2/84`. The record's `ruling:` and this brief's `ruling:` then link that comment, and `decided-by` names the driver.
- **Who may not approve it.** The implementer, a desk, or any App identity.
- **When it is checked.** Before dispatch (rule 48) and at verify time by `statusgen --corroborate --ruling-record`.

## Ground rules

Normal worker admission, one isolated worktree, one draft PR. Do not start until `design: DR-delivery-anchor` is ratified as above. Tests use git fixtures and a fake forge; no network and no container engine. Do not relax any existing refusal: the issuer's fetched-origin/main check, the check side's attested detached source, the pre-merge cross-repository refusal, the tracking-tree and brief-digest checks, the exact merge-base rule for pre-merge runs, and the same-repository `--delivering-commit` rules all stay. The existing tests in `statusgen/failfirst_crossrepo_test.go` and `tools/desk/internal/deskkit/verifiercrossrepo_test.go` keep passing; if one must change, the PR says why and the change never removes a refusal assertion. The implementation PR takes the security lane.

## Task

Written for option 1.

1. Design record. Confirm `DR-delivery-anchor` is ratified and cited in `design:`. If it is not, stop. Build to the record.
2. Issuer. `deskdispatch` takes the delivering change's number for a cross-repository brief (one new flag). `prepareVerifierCrossRepo` reads that change from `binding.SourceRepo` through the dispatcher-role forge and binds `delivery-change=<N>` and `delivery-anchor=<MergeCommitSHA>` into the version 2 binding and its attestation line. It refuses, minting nothing, when: no change number is given; the forge read fails; the change is not merged or reports no merge commit; its base branch is not the default branch; the anchor is not on the first-parent chain of origin/main or not an ancestor of, or equal to, `source=`; the anchor is not a two-parent commit whose second parent is the change's `HeadSHA`; or the change's `Cross-repo-brief:` trailer does not name the tracking brief the binding attests.
3. Runner. For a version 2 risk-bearing fail-first run whose binding carries an anchor, the base is the anchor's first parent, derived in the deliverable home after re-checking that the anchor is a two-parent commit on origin/main's first-parent chain and an ancestor of, or equal to, HEAD. A `--base` naming any other commit refuses. `--delivering-commit` is accepted only when it equals the anchor. A version 2 binding with no anchor keeps today's behaviour: the exact merge-base rule, the post-merge refusal, and the outright `--delivering-commit` refusal. A version 2 receipt with no anchor is refused for a risk-bearing post-merge run; it never falls back to another base. The container bracket's open step (`runOpenAcceptance` in `statusgen/containerbracket.go`, `--fail-first` with `--module-cache`) resolves the base for a version 2 binding exactly as the run does, through the same function: with an anchor, the anchor's first parent after the same checks, the same `--base` and `--delivering-commit` rules, and that base recorded in the receipt's module cache; with no anchor, today's behaviour. So an anchored container run resolves the base the open step recorded and the module-cache base check passes.
4. Closure gate. `failFirstCrossAnchor` reads the anchor from the selected run's attestation line, re-derives the base as its first parent in the configured deliverable checkout with the same ancestry and shape checks, and accepts a witness Base cell only when it names that commit. A post-merge attestation with no anchor stays could-not-check with a remedy naming the anchor. A pre-merge witness keeps `crossRepoBaseExact`.
5. Docs. Amend the cross-repository paragraphs of `docs/verify-row-strength.md` and `docs/container-baseline-history.md`, and the "Name the delivering commit" paragraph of the verify-desk skill. Each uses the exact phrase "delivery anchor", names the attestation-line field `delivery-anchor=` that carries it, and states where the anchor comes from, that the base is the "anchor's first parent" (that exact phrase, which none of the three documents carries today), and that a receipt without it is refused for risk-bearing rows. Regenerate the Cursor mirror.
6. Tests. Put the issuer tests in `tools/desk/internal/deskkit/verifieranchor_test.go` (planned) and the runner and gate tests in `statusgen/failfirst_anchor_test.go` (planned), with the exact names the Verify table uses.

## Verify

| # | Class | Env | Command | Expect |
|---|---|---|---|---|
| 1 | check:ci +mutation | tree | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifierAnchorMinted$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifierAnchorMinted ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. A fake forge reports a merged change into the default branch whose two-parent merge commit is on origin/main's first-parent chain under `source=` and whose trailer names the tracking brief; the receipt and attestation line carry `delivery-change=` and `delivery-anchor=` equal to the forge's merge commit. Mutation: taking the anchor from any value but the forge record fails the test |
| 2 | check:ci +mutation | tree | `(cd tools/desk && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test ./internal/deskkit/ -run '^TestVerifierAnchorRefusals$' -count=1 -v > "$out" 2>&1 && grep -q -- '--- PASS: TestVerifierAnchorRefusals ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. Each subtest refuses and mints nothing: no change number (anchor absent); forge read error (unresolvable); change open, with GitHub's test-merge commit reported; merged with no merge commit; base branch not the default; anchor not on origin/main's first-parent chain; anchor not an ancestor of `source=`; one-parent anchor; second parent not the change's head; change in a repository other than `binding.SourceRepo`; trailer naming another tracking brief |
| 3 | check:ci +flow +mutation | tree | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestAnchorBaseIsFirstParent$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestAnchorBaseIsFirstParent ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. A post-merge version 2 risk-bearing run whose binding carries an anchor derives the base as the anchor's first parent on the runner, the container bracket's open step records that same commit as the base in the receipt's module cache (so the container run's base check passes), and the closure gate accepts a witness Base cell naming that commit. Mutation: deriving from the merge-base, the source's first parent or origin/main, on the run or at the open step, fails the test |
| 4 | check:ci +mutation | tree | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestAnchorRunnerRefusals$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestAnchorRunnerRefusals ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. Each subtest refuses before any row runs: version 2 receipt with no anchor on a risk-bearing post-merge run; anchor not a commit in the deliverable home; anchor not on origin/main's first-parent chain; anchor not an ancestor of HEAD; one-parent anchor; `--base` naming a commit other than the anchor's first parent; `--delivering-commit` not equal to the anchor. The container bracket's open step (`--fail-first` with `--module-cache`) refuses the same cases before it downloads any module. One subtest shows `--delivering-commit` equal to the anchor is accepted, on the run and at the open step |
| 5 | check:ci +mutation | tree | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestAnchorGateRefusals$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestAnchorGateRefusals ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. The closure gate blocks or reports could-not-check, and never passes, for: a post-merge attestation with no `delivery-anchor=`; an anchor the configured deliverable checkout does not hold; an anchor off origin/main's first-parent chain or not under `source=`; a one-parent anchor; a Base cell naming any commit but the anchor's first parent |
| 6 | check:ci +mutation | tree | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestAnchorBaseStableAfterLaterMerge$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestAnchorBaseStableAfterLaterMerge ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. The fixture merges an unrelated change onto the deliverable's main after the anchor and moves `source=` to the new tip; the runner and the gate both derive the same base as before the later merge, and that base is the anchor's first parent, not the new tip's |
| 7 | check:ci +mutation | tree | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestAnchorPreMergeUnchanged$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestAnchorPreMergeUnchanged ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. A pre-merge version 2 run with no anchor still takes exactly the merge-base of HEAD and origin/main, refuses any other `--base`, refuses a merge-base equal to HEAD, and refuses `--delivering-commit`, with today's messages |
| 8 | check:ci | tree | `(for f in docs/verify-row-strength.md docs/container-baseline-history.md plugins/assay/skills/verify-desk/SKILL.md; do if ! grep -q -- 'delivery anchor' "$f"; then exit 1; fi; done)` | exit 0; fail-first: at the base none of the three files contains the phrase, so the row exits 1 there |
| 9 | check | host | `(out=$(mktemp) && trap 'rm -f "$out"' 0 && statusgen --root . --consumers --brief desktools-v2/84 --base $(git merge-base refs/remotes/origin/main HEAD) > "$out" 2>&1 && grep -Eq '^summary: [4-9] corroborated, 0 disproved' "$out")` | pre-merge, on the implementation branch: exit 0; the four `follow-up desktools-v2/84` entries corroborate against the diff and none is disproved; the two out-of-scope entries stay UNCHECKED and reviewer-owned. Fail-first: at the base the diff touches none of the declared sites, so the summary reads `0 corroborated` and the row exits 1 |
| 10 | check:ci +dereference | tree | `(grep -rq --include='*.go' --exclude='*_test.go' -- 'delivery-anchor=' deskcore/attestation && for f in docs/verify-row-strength.md docs/container-baseline-history.md plugins/assay/skills/verify-desk/SKILL.md; do if ! grep -q -- 'delivery-anchor=' "$f"; then exit 1; fi; if ! grep -q -- "anchor's first parent" "$f"; then exit 1; fi; done)` | exit 0; the field name each doc gives for the anchor resolves to the field the attestation code emits, and each doc states the base is the anchor's first parent in that exact phrase. Test files do not count as the emitting code. Fail-first: at the base neither the non-test code nor the docs carry `delivery-anchor=` or the phrase "anchor's first parent", so the row exits 1 there; the docs already say "first parent" in other contexts, so the row matches the longer phrase |

Pre-mortem (threat model):
- The anchor comes from the run, the dispatcher's typing or the current origin/main tip instead of the forge record. Row 1 catches it (mutation).
- An open change's test-merge commit is taken as the anchor. Row 2 catches it.
- A rebase merge's last commit is taken as the anchor, so the base carries part of the change. Rows 2, 4 and 5 catch it (one-parent refusal; a two-parent commit whose second parent is not the change's head is refused by row 2).
- A real merged change of another repository, or one linked to another brief, is bound. Row 2 catches it.
- The runner or the gate falls back to another base when the anchor is missing, so an old receipt passes. Rows 4 and 5 catch it.
- A later merge on the deliverable's main moves the derived base onto a tree that holds the change. Row 6 catches it.
- The pre-merge exact merge-base rule loosens while the post-merge path is added. Row 7 catches it.
- `--delivering-commit` is accepted on a version 2 run without matching the anchor. Row 4 catches it.
- The container bracket's open step keeps the exact merge-base rule while the run takes the anchor, so the open step refuses a post-merge run or records a base the anchored run then refuses. Rows 3 and 4 catch it.
- A reader of the attestation line is missed, so the new fields are dropped or ignored somewhere. Row 9 corroborates the declared sites; a reader no one declared is review-only.
- The docs name a field the non-test code does not emit, or do not state that the base is the anchor's first parent. Row 10 catches it.
- A body edit after the merge repoints the trailer at another brief. No row; review-only. It is the record's accepted residual: ancestry and the merge record still bind the base.
- The record's fail-closed list is incomplete. No row; review-only (the driver's ratification of the record and the security lane).

The implementation must create the exact named tests. An empty go-test match is not a PASS.

## Evidence

<!-- Independent postmerge verifier records actual commands, source and outcomes here. -->

## Review

Gate: human. The implementation PR takes the security lane: `Security-Review: pass` is required before it is ready. Human acceptance is recorded here at done.
