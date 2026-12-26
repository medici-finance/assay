---
brief: assay:assay:contributor-trust:04
title: "Review depth by tier — an unknown author's pull request gets a claims-versus-diff fact check and a fail-first reproduction"
why: >-
  The one thing that was provably wrong in the first unsolicited arrivals here was a body
  claim: "fixed, all tests pass", asserted without being checked, on a pull request whose diff
  did not support it. Review today reads an unknown author's description with the same
  credence as a maintainer's, which is exactly the assumption those arrivals disproved. Making
  depth a function of tier costs a known contributor nothing and puts the cheapest possible
  control — read each claim, check it against the diff, say which ones you could not confirm —
  in front of the submissions where claims are least likely to have been verified.
wave: 1
depends: ["contributor-trust/02"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-12 by a contributor-trust authoring session
sources:
  - "docs/streams/contributor-trust/spec.md §1 — 'at least one body claim provably false' is the observed defect this lane is designed against, and §3's third consequence (review depth does not vary)."
  - "docs/streams/contributor-trust/brief-02-trust-tiers-and-ledger.md — the tier vocabulary and the per-tier capability table this brief reads; review-lane depth is one of the four capabilities defined there."
  - "plugins/assay/skills/pr-review-desk/SKILL.md — the existing review dispatch: the standing reviewer pool, the correctness and security lanes running in parallel, and the verdict as a real forge review."
  - "freshness-checked 2026-09-12 @ e96b7f6d (origin/main) — review dispatch reads no author property at all; every pull request gets the same lane set regardless of who opened it."
exec-tier: strong
exec-tier-why: >-
  (b) correctness is a cross-artifact argument: which lanes fire for which tier, read against
  the dispatcher's existing lane selection and against the verdict shape the review gate
  already expects.
consumers:
  - "tools/desk/cmd/deskdispatch/references/review-lanes.md: fixed-here (the per-tier lane sets, the fact-check output contract and the fail-first reproduction's two required records land in this reference)"
  - "tools/desk/internal/deskkit/reviewlanes.go: fixed-here (the tier-to-lane table with LanesFor, the dispatch selection path ReviewLanesForAuthor, and the claims-extraction helper land in this file)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md: fixed-here (one neutral paragraph: lane depth is tier-keyed, the tier source resolved from the project layer, never inlined)"
  - "tools/desk/internal/deskkit/trusttier.go: out-of-scope (defined by contributor-trust/02; this brief is a consumer of that reader and adds nothing to it)"
version: 2
files:
    - tools/desk/internal/deskkit/reviewlanes.go
    - tools/desk/internal/deskkit/reviewlanes_test.go
    - tools/desk/cmd/deskdispatch/references/review-lanes.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - changelog/contributor-trust-review-depth.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'ReviewLanes' -count=1
    expect:
      - {kind: stdout, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `ok`
  - id: "2"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'ReviewLanesUnknownTier' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: fact-check}
      - {kind: stdout, op: contains, value: fail-first}
      - {kind: stdout, op: contains, value: security}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `fact-check`; output contains `fail-first`; output contains `security`
  - id: "3"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'ReviewLanesContributorTier' -count=1 -v
    expect:
      - {kind: stdout, op: excludes, value: fail-first}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output does not contain `fail-first` (negative control: a known contributor keeps the standard path)'
  - id: "4"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'ClaimStateUnverifiedIsRepresentable' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: PASS}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `PASS` (an unverifiable claim has its own state and is never rounded to confirmed)
  - id: "5"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'ClaimEveryClaimCarriesAState' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: PASS}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `PASS`
  - id: "6"
    class: host
    run: grep -n 'unverified' tools/desk/cmd/deskdispatch/references/review-lanes.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line
  - id: "7"
    class: host
    run: grep -n 'merge base' tools/desk/cmd/deskdispatch/references/review-lanes.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line (the fail-first reproduction names both records)
  - id: "8"
    class: ci
    run: cd tools/desk && GOWORK=off go build ./... && GOWORK=off go vet ./internal/deskkit/
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "9"
    class: ci
    tags: [neighbour]
    run: cd tools/skillslint && go run . --root ../..; echo rc=$?
    expect:
      - {kind: stdout, op: contains, value: rc=0}
    text: output contains `rc=0` (the skill-body edit keeps the parity and unresolved-house-value checks green)
  - id: "10"
    class: host
    tags: [dereference]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'ReviewLanesReferenceMatchesTable' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: PASS}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `PASS` (the test parses the per-tier lane sets out of the dispatch reference and compares them to `LanesFor`, so a reference document that describes a lane set the dispatcher does not select fails)
  - id: "11"
    class: host
    tags: [flow]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'ReviewLanesDispatchEndToEnd' -count=1 -v
    expect:
      - {kind: stdout, op: contains, value: PASS}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `PASS` (tier in, lane set out, through the dispatcher's own selection path rather than through `LanesFor` alone)
  - id: "12"
    class: host
    run: d=; d=$(mktemp -d "${TMPDIR:-/tmp}/ct04-consumers.XXXXXX") && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach 2083064fdeb279d886f4b40e5761b3e958961c61 && statusgen --consumers --root "$d" --brief assay:assay:contributor-trust:04 --base cabdc0b8455aa532fcb9267946c0e8da2e93bb5f; s=$?; test -n "$d" && rm -rf "$d"; exit $s
    expect:
      - {kind: stdout, op: contains, value: 'summary: 3 corroborated, 0 disproved, 1 unchecked'}
      - {kind: stdout, op: excludes, value: DISPROVED}
      - {kind: stdout, op: excludes, value: COULD-NOT-CHECK}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `summary: 3 corroborated, 0 disproved, 1 unchecked`; output does not contain `DISPROVED`; output does not contain `COULD-NOT-CHECK` (the `consumers:` claims are judged against the change that delivered them: a throwaway shared clone, made in owned scratch outside the checkout and removed afterwards, checked out at 2083064fdeb2, the squash that implemented this brief, with the base pinned to its parent cabdc0b8455a, so the diff it reads is exactly the implementing change, never main''s later commits and never the runner''s own working tree. The three `fixed-here` entries are corroborated by that diff; the one UNCHECKED entry is the `out-of-scope` trusttier.go line, which that diff does not touch by design and which stays the reviewer''s call per brief-rule 9, never a pass. Row re-authored 2026-10-14: the earlier unpinned form ran against the runner''s own head, where a merged brief is no longer in the diff, so it could only ever answer COULD-NOT-CHECK with exit 2 after the merge; the pinned form gives the same answer before and after the merge)'
---

# Brief 04 — Review depth by tier

## Context

files:
- `tools/desk/internal/deskkit/reviewlanes.go` (new) — `LanesFor(tier) []Lane`, pure, table- driven from the per-tier capability table, plus the claims-extraction helper the fact-check lane is dispatched with.
- `tools/desk/internal/deskkit/reviewlanes_test.go` (new).
- `tools/desk/cmd/deskdispatch/references/review-lanes.md` (new) — the lane set per tier and the fact-check lane's output contract, as a dispatch reference.
- `plugins/assay/skills/pr-review-desk/SKILL.md` — one paragraph: lane depth is tier-keyed; the tier source is a project-layer value the neutral body resolves, not a value inlined here.
- `changelog/contributor-trust-review-depth.md` (new).

facts:
- Lane set by tier. `unknown` and `blessed-once`: correctness at strong tier, the security
  lane, a claims-versus-diff fact check, and a mandatory fail-first reproduction. `contributor`
  and `maintainer`: the standard path, unchanged from today.
- The claims-versus-diff fact check enumerates every assertion the pull-request body makes and
  returns, per claim, one of `confirmed` (the diff or a run supports it), `contradicted` (the
  diff or a run disproves it), or `unverified` (it could not be checked from the change
  alone). Every claim gets exactly one, and `unverified` is a legitimate, expected outcome —
  it is not a failure and must never be rounded to `confirmed`.
- The fail-first reproduction requires the reviewer to demonstrate the reported problem before
  the change: run the failing case at the merge base and record it failing, then at the head
  and record it passing. A change whose problem cannot be reproduced at the base is reported
  as such, not merged around.
- A `contradicted` claim is a review finding on its own, independent of whether the diff is
  correct. The claim, not only the code, is what the reviewer answers.
- Lane selection is the only thing that varies. The verdict shape, the reviewer identity, the
  ready flip and the merge authority are unchanged.
- Risk answers, against the declared paths: `tools/desk/internal/deskkit/` is a security-trigger
  path, and all four answers are nevertheless `no`. The reason is that this brief only ADDS
  lanes for the lowest tiers and changes no predicate that admits, authorizes or writes — the
  tier it reads is produced by `contributor-trust/02`, which carries the human gate for the
  authority question. The failure direction here is a review that is too shallow for a known
  contributor, which the review gate itself catches; it cannot widen what anyone may do.
- This brief is inert until a ledger exists: with no ledger every external identity is
  `unknown`, so external pull requests get the deep lane and internal ones are unaffected.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Never build, test or execute an unblessed pull-request head as part of this work, including
  in a fixture. The fail-first reproduction is a lane the reviewer runs under the existing
  blessing rules; this brief defines it and does not run it.

## Task

1. `reviewlanes.go`: the tier-to-lane table and `LanesFor`. Table-driven, so the whole policy
   is readable in one place.
2. The claims-extraction helper and the three-state per-claim result type, with the invariant
   that every extracted claim carries exactly one state and `unverified` is representable.
3. The dispatch reference: the lane set per tier, the fact-check output contract, and the
   fail-first reproduction's two required records (base failing, head passing).
4. One paragraph in the review-desk skill body, written neutrally so it carries no house
   value.
5. The changelog fragment.

## Verify (executable — no prose-only DoD items)

Pre-mortem to detection map. "Every tier silently gets the deep lane, so the change is a
blanket slowdown nobody asked for" is caught by row 3, the negative control. "A claim the
reviewer could not check is recorded as confirmed, which is the exact failure the lane exists
to prevent" is caught by rows 4 and 5. "The fail-first reproduction is described as 'reproduce
the bug' with no requirement to record the base run, so a reviewer records only the head
passing" is caught by row 7. "The skill-body paragraph inlines a house value into a neutral
body" is caught by row 9. "The fact-check lane enumerates claims badly — it finds three of a
body's seven assertions" — no row; extraction quality is a review-gate judgement, and the
contract only requires that every claim it does extract carries a state.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->


Verifier observations, 2026-09-27, claude-opus-5-5 (dispatched non-implementer verifier), against merged
main 9585b4b6cc2ea8d35d367fb912e7c8216a765ba3; implementing change: squash commit 2083064fd
(medici-finance/assay#1367). Offline envelope. The witness table above is the per-row record; the key
output line behind each row:

- Row 1: exit 0, `ok  github.com/medici-finance/assay/tools/desk/internal/deskkit`.
- Row 2: exit 0, `--- PASS: TestReviewLanesUnknownTierGetsTheDeepSet`; logged lanes security, fact-check, fail-first.
- Row 3: exit 0, `--- PASS: TestReviewLanesContributorTierKeepsTheStandardPath`; lanes correctness and security only, zero fail-first. Mutation probe (contributor row given LaneFailFirst): exit 1, `LanesFor(contributor) = [correctness security fail-first], want the standard path` — mutant killed, source restored.
- Row 4: exit 0, `--- PASS: TestClaimStateUnverifiedIsRepresentable`. Mutation probe (extraction seeds ClaimConfirmed): exit 1, `extracted at state confirmed — extraction must start every claim unverified, never confirm it` — mutant killed, source restored.
- Row 5: exit 0, `--- PASS: TestClaimEveryClaimCarriesAState` (6 claims extracted from the sample body).
- Row 6: exit 0, 4 matching lines in the dispatch reference, first at line 63.
- Row 7: exit 0, 2 matching lines, line 93 `Base, failing. Run the reported failing case at the merge base`.
- Row 8: the witness's hermetic network-off re-execution needs a Linux runner (this host is darwin); the same command executed directly on the host: exit 0, no output. Hermetic re-execution belongs to CI.
- Row 9: as row 8 for the witness; executed directly on the host: `rc=0`, `HOUSE-VALUES: PASS — 39 markdown file(s) under plugins/`.
- Row 10: exit 0, `--- PASS: TestReviewLanesReferenceMatchesTable`.
- Row 11: exit 0, `--- PASS: TestReviewLanesDispatchEndToEnd`; absent ledger resolves tier=unknown with lanes [correctness security fact-check fail-first]; roster identity resolves tier=maintainer with lanes [correctness security].
- Row 12: exit 2 (statusgen v1.0.27), `COULD-NOT-CHECK: assay:assay:contributor-trust:04 is not in the diff against 9585b4b6…`. This is the known post-merge `--consumers` class tracked at medici-finance/assay#1281: on merged main the brief's own diff is empty, so this command form cannot corroborate. Supporting evidence — the same corroboration re-run at the implementing commit (head 2083064fd, base its parent cabdc0b84): exit 0, `summary: 3 corroborated, 0 disproved, 1 unchecked`; the one unchecked entry is the out-of-scope trusttier.go consumer, unchanged by design.

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — matches the brief's "Lane set by tier" fact verbatim (deep set for the two lowest tiers, today's standard path for known tiers); only adds review for low tiers, reversible by edit + redeploy.
RISK-VALUE: DERIVED — out-of-range tier fallback `set = laneTable[TierUnknown]` @ tools/desk/internal/deskkit/reviewlanes.go:137 — fail-closed to the deepest set, consistent with the brief's "inert until a ledger exists: every external identity is unknown" and the spec's more-scrutiny-on-doubt direction; an empty set would dispatch no review.
RISK-VALUE: DERIVED — ExecTier = "strong" @ tools/desk/internal/deskkit/reviewlanes.go:80, :88, :96, :105 — the brief pins "correctness at strong tier" for the deep set and the security lane is unchanged from existing strong-tier dispatch; reversible knob.
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — extraction recall is explicitly a review-gate judgement per the brief's pre-mortem; every extracted claim starts unverified, so a miss narrows the starting list but never confirms a claim. Reversible.

**Open question (claimMarkerRe).** The assertion-marker word list is named but not derived: no spec
or brief fixes which verbs mark a body sentence as a claim, and no row measures extraction recall.
Whether the list is sufficient is left to the review gate / a human reader, and is routed, not closed,
by this verification.

VERIFY: FAIL — row 12 only, and stale-shaped (check-definition): the row's command runs corroboration against merged main, where the brief is not in the diff, so it structurally returns COULD-NOT-CHECK exit 2 (the post-merge `--consumers` class, medici-finance/assay#1281). The substantive consumers claim corroborates at the implementing diff (3 corroborated, 0 disproved, 1 out-of-scope unchecked). All other rows pass on merged main; two mutation probes killed.

### Non-implementer verifier re-run: 2026-10-02 21:26 (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main 5a108baba705c5f9b458501065fc52a12557c969

Re-run triggered by a changed declared input (the pr-review-desk skill body) since the 2026-09-27 verify-fail. Every row executed by hand on the host (darwin/arm64, go1.27.1, statusgen v1.0.31), offline envelope; the Go test rows ran under a throwaway HOME.


**Execution witness** (`statusgen verifyrun --brief`, v1.0.31, exit 2): 9 of 12 rows pass (1–7, 10, 11). Rows 8 and 9: could-not-run — the witness re-executes check:ci rows network-off via `unshare --net`, a Linux facility, and this host is darwin; both pass by direct host execution above, and the hermetic re-execution belongs to a Linux runner. Row 12: fail exit=2, expected 0. The witness table was captured and its write to this brief discarded.

**Findings.**

- The verdict is unchanged from 2026-09-27. The only previously failing row, row 12, still fails with the same shape: on merged main the brief is not in the diff, so the command as authored structurally answers COULD-NOT-CHECK and exits 2. statusgen moved v1.0.27 → v1.0.31 between the two runs; the behaviour of this command form on a merged brief did not change. #1281 is still OPEN.
- The input change that woke this re-run does not bear on row 12. Between the two verified heads the pr-review-desk skill body changed (unrelated review-desk edits) and this brief gained its Evidence; the lane table source, its test and the dispatch reference are byte-unchanged. The skill body still carries the tier-keyed paragraph (line 354) and row 9's skill lint stays green over the edited body.
- Supporting evidence for the substantive consumers claim, not a substitute for the row: the same corroboration at the implementing commit 2083064fd against its parent cabdc0b84 exits 0 with `summary: 3 corroborated, 0 disproved, 1 unchecked`; the one unchecked entry is the declared out-of-scope trusttier.go consumer, unchanged by design.
- Row 12 will keep failing on merged main until either the row is re-baselined to a form that can run post-merge (pinning the implementing commit and its base) or #1281 changes what the command does for a merged brief. This is a check-definition blocker, not an implementation defect.
- No mutation probes were re-run in this pass (read-only pass; the 2026-09-27 probes for rows 3 and 4 stand against an unchanged source file).

Risk-bearing values: the source file holding them is byte-unchanged since the 2026-09-27 pass, so the enumeration there stands and was re-read at this head:

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — matches the brief's "Lane set by tier" fact verbatim; only adds review for the two lowest tiers; reversible by edit and redeploy.
RISK-VALUE: DERIVED — out-of-range tier fallback set = laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fail-closed to the deepest set, consistent with "with no ledger every external identity is unknown".
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — no spec or brief fixes which verbs mark a sentence as a claim and no row measures extraction recall; the brief's pre-mortem leaves extraction quality to the review gate. Every extracted claim starts unverified, so a miss narrows the list but never confirms a claim. Reversible. Still an open question, routed not closed.

VERIFY: FAIL — row 12 only (check-definition): `statusgen --consumers --brief` on merged main returns COULD-NOT-CHECK exit 2 because the brief is not in the diff (#1281, open). Rows 1–11 pass on merged main 5a108baba705 by direct execution; rows 8–9 lack a hermetic witness on this host. Status stays implemented.
### Non-implementer verifier re-run: 2026-10-07 (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main 91f04b81ba064394aa121a4940cf11a138b55402

Re-run triggered by changed inputs since the 2026-10-02 verify-fail (six pr-review-desk skill-body commits; statusgen v1.0.31 to v1.0.32 on this host). Every row executed by hand on the host (darwin/arm64, statusgen v1.0.32), offline envelope; the Go test rows ran under a throwaway HOME. The lane table source, its test file and the dispatch reference are byte-unchanged since 5a108baba705.


**Execution witness** (`statusgen verifyrun --brief`, v1.0.32, exit 2): 9 of 12 rows pass (1–7, 10, 11). Rows 8 and 9: could-not-run — the witness re-executes check:ci rows network-off via `unshare --net`, a Linux facility, and this host is darwin; both pass by direct host execution above, and the hermetic re-execution belongs to a Linux runner. Row 12: fail exit=2, expected 0. The witness table was captured and its write to this brief discarded.

**Findings.**

- The failure still reproduces. Row 12 fails with the identical shape on merged main 91f04b81ba06: the brief is not in the diff against HEAD, so the command as authored structurally answers COULD-NOT-CHECK and exits 2. statusgen moved v1.0.31 to v1.0.32; the only behavioural change visible for this command form is a new remediation hint ("To corroborate a MERGED brief, re-run against the diff that made the claims: check out the branch head and pass its own merge-base"). medici-finance/assay#1281 is still OPEN (read 2026-10-07).
- The changed inputs do not bear on row 12. Six pr-review-desk skill-body commits landed since 5a108baba705 (#2059, #2062, #2126, #2141, #2226, #2231); the tier-keyed paragraph is still present ("Lane depth is tier-keyed for external authors", SKILL.md line 361) and row 9's skill lint stays green over the edited body.
- Supporting evidence for the substantive consumers claim, not a substitute for the row: following the v1.0.32 hint, the same corroboration at the implementing commit 2083064fdeb2 with base its parent cabdc0b8455a exits 0, `summary: 3 corroborated, 0 disproved, 1 unchecked`; the one unchecked entry is the declared out-of-scope trusttier.go consumer, unchanged by design.
- Row 12 will keep failing on merged main until the row is re-baselined to a post-merge-runnable form (pin the implementing commit 2083064fdeb2 and pass base cabdc0b8455a, as the tool's own hint now spells out) or #1281 changes what the command does for a merged brief. Check-definition blocker, not an implementation defect.
- The changelog fragment named in the brief's files list is absent at its path on main because the fragment aggregation commit 36da06d3 cleared changelog/ — the normal fragment lifecycle; no Verify row covers it.
- No mutation probes re-run (read-only pass; the 2026-09-27 probes for rows 3 and 4 stand against a byte-unchanged source file).

Risk-bearing values (risk frontmatter present, all four `no`, irreversible: no — enumeration re-read at this head; reviewlanes.go byte-unchanged since the prior passes):

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — matches the brief's "Lane set by tier" fact verbatim; only adds review for the two lowest tiers; reversible by edit and redeploy.
RISK-VALUE: DERIVED — out-of-range tier fallback set = laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fail-closed to the deepest set, consistent with "with no ledger every external identity is unknown".
RISK-VALUE: DERIVED — ExecTier = "strong" @ tools/desk/internal/deskkit/reviewlanes.go:80, :88, :96, :105 — the brief pins correctness at strong tier for the deep set; reversible knob.
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — no spec or brief fixes which verbs mark a sentence as a claim and no row measures extraction recall; the brief's pre-mortem leaves extraction quality to the review gate. Every extracted claim starts unverified, so a miss narrows the list but never confirms a claim. Reversible. Open question, routed not closed.

VERIFY: FAIL — row 12 only (check-definition): `statusgen --consumers --brief` on merged main 91f04b81ba06 still returns COULD-NOT-CHECK exit 2 because the brief is not in the diff (#1281, open). Rows 1–11 pass on merged main by direct execution; rows 8–9 lack a hermetic witness on this host. Status stays implemented.

Blocker re-confirmed and attached: https://github.com/medici-finance/assay/issues/1281#issuecomment-6037650539. The NAMED, NOT DERIVED value (claimMarkerRe at reviewlanes.go:232) is recorded on that issue.

### Non-implementer verifier re-run: 2026-10-11 (UTC), assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian), merged main bfef0dab238ad5aad468f736d78daa8c4c236dd7

Verification-Attestation: medici-finance/assay#2557 run=f94fe30c1723798e00a3b3ccab29a0c0f6a34742a09da83d215126e90e9570a6 source=bfef0dab238ad5aad468f736d78daa8c4c236dd7 brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=any

Re-run on changed inputs since the 2026-10-07 verify-fail at 91f04b81ba06: seven pr-review-desk skill-body commits, one new test in reviewlanes_test.go (TestEveryTierLaneSetIncludesCorrectness, from #2445), and statusgen v1.0.32 to v1.0.37 on this host. reviewlanes.go and the dispatch reference are byte-unchanged since 91f04b81ba06. Admission: `deskdispatch --check-verifier` exit 0 at source bfef0dab238a. Every row ran by hand on the host (darwin/arm64, go1.27.1, GOPROXY=off, statusgen v1.0.37), offline envelope, home clean before and after.


**Execution witness** (`statusgen verifyrun --brief`, v1.0.37, `--dry-run`, exit 2): 9 of 12 rows pass (1–7, 10, 11), with output hashes for rows 6 and 7 identical to the 2026-09-27 and 2026-10-07 witnesses. Rows 8 and 9: could-not-run, `sandbox=unshare`. The witness re-executes check:ci rows network-off via `unshare --net`, which is Linux-only, and this host is darwin. Both rows pass by direct host execution above; the hermetic re-execution belongs to a Linux runner. Row 12: fail exit=2, expected 0. The dry run printed the witness table without writing it into this brief.

**Findings.**

- The failure still reproduces. Row 12 fails with the same shape on merged main bfef0dab238a: the brief is not in the diff against HEAD, so the command as authored structurally answers COULD-NOT-CHECK and exits 2. statusgen moved v1.0.32 to v1.0.37; this command form still answers the same way for a merged brief, and its remediation hint is unchanged. medici-finance/assay#1281 is still OPEN (read 2026-10-11, last updated 2026-10-09).
- The changed inputs do not affect row 12. The pr-review-desk skill body changed in seven commits since 91f04b81ba06 (#2272, #2431, #2440/#2441, #2366, #2445, #2454, #2474). The tier-keyed paragraph is still present ("Lane depth is tier-keyed for external authors", SKILL.md line 401), and row 9's skill lint stays green over the edited body. The one new test, TestEveryTierLaneSetIncludesCorrectness, is not selected by any row's -run pattern; it ran separately and passed (exit 0, `--- PASS: TestEveryTierLaneSetIncludesCorrectness`).
- Supporting evidence for the consumers claim, which does not replace row 12: in a fresh local clone in the verifier scratchpad (ct-04-impl), the same corroboration at the implementing commit 2083064fdeb2 with base cabdc0b8455a (its parent) exits 0: `summary: 3 corroborated, 0 disproved, 1 unchecked`. The one unchecked entry is the declared out-of-scope trusttier.go consumer, unchanged by design.
- Row 12 will keep failing on merged main until one of two things happens: the row is re-baselined to a form that runs after merge (pin commit 2083064fdeb2 and pass base cabdc0b8455a), or #1281 changes what the command does for a merged brief. Check-definition blocker, not an implementation defect.

Risk-bearing values (risk frontmatter present, all four `no`, irreversible: no; enumeration re-read at this head; reviewlanes.go byte-unchanged since 91f04b81ba06):

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — matches the brief's "Lane set by tier" fact word for word. It only adds review for the two lowest tiers, and an edit plus redeploy reverses it. Both directions killed by mutation this pass (row 3).
RISK-VALUE: DERIVED — out-of-range tier fallback set = laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fail-closed to the deepest set, consistent with "with no ledger every external identity is unknown". An empty set would dispatch no review.
RISK-VALUE: DERIVED — ExecTier = "strong" @ tools/desk/internal/deskkit/reviewlanes.go:80, :88, :96, :105 — the brief pins correctness at strong tier for the deep set; reversible knob.
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — no spec or brief fixes which verbs mark a sentence as a claim, and no row measures extraction recall; the brief's pre-mortem leaves extraction quality to the review gate. Every extracted claim starts unverified (mutation-checked, row 4), so a miss shortens the list but never confirms a claim. Reversible. Open question, routed not closed.

**VERIFY: FAIL** — row 12 only (check-definition): `statusgen --consumers --brief` on merged main bfef0dab238a still returns COULD-NOT-CHECK exit 2 because the brief is not in the diff (#1281, open). Rows 1–11 pass on merged main by direct execution, with the two mutation probes killed. Rows 8–9 have no hermetic witness on this host. Status stays implemented.
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at c690023a864b (rows 1–11 pass, row 12 still COULD-NOT-CHECK exit 2 post-merge)

Verification-Attestation: medici-finance/assay#2926 run=b59e23808fc348b4da0ed28ff17902003657e2cfaa6d7d849762fccba7737f41 source=c690023a864b1c1cfdd55c0a28e19d22e572048d brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong

Re-run on merged main c690023a864b, 145 commits after the 2026-10-11 verify at bfef0dab238a. Since then the review code, its tests, the dispatch reference and the trust-tier reader have not changed a byte. The one relevant input that moved is the pr-review-desk skill body (+23/-8 lines, from #2548, #2598 and #2795). Its tier-keyed paragraph is still at SKILL.md line 401, and row 9 lints it green. Admission: `deskdispatch --check-verifier` exit 0 at source c690023a864b, run b59e2380…7f41, model claude-opus-5-5, tier strong. Every row ran by hand on the host (darwin/arm64, go1.27.2, statusgen v1.0.42) with KUBECONFIG=/dev/null. The home was clean before and after. Mutation probes and the supporting consumers check ran in separate scratch clones, not in the home. The changelog fragment from the implementing commit 2083064fdeb2 is no longer in changelog/ because the v1.0.16 aggregation folded it into CHANGELOG.md (36da06d35). Its three bullets are present there.


**Findings.**

- Row 12 fails the same way it did on 10-02, 10-07 and 10-11. The command runs against merged main, and the brief is not in that diff, so for a merged brief it can only answer COULD-NOT-CHECK with exit 2. statusgen moving from v1.0.37 to v1.0.42 did not change this. This is a check-definition blocker, not an implementation defect. It is tracked by medici-finance/assay#1915 (open, updated 2026-10-14), which covers Verify rows that run `statusgen --consumers --brief` after merge without a --base, and by medici-finance/assay#1281 (open), which covers the command's structural limit.
- Supporting evidence that does not replace row 12: in a separate scratch clone at the implementing commit 2083064fdeb2, running the same corroboration with --base cabdc0b8455a (its parent) exits 0 with `summary: 3 corroborated, 0 disproved, 1 unchecked`. The one unchecked entry is the trusttier.go consumer, which the brief declares out of scope and leaves unchanged by design.
- Neighbour tests that no row's -run pattern selects were run separately and pass: Test Every Tier Lane Set Includes Correctness, Test Review Lanes Blessed Once Tier Gets The Deep Set, Test Review Lanes Maintainer Tier Keeps The Standard Path, and Test Review Lanes Reference Path Stays Inside The Module (exit 0).
- Row 12 would pass if it were re-baselined to a form that works after merge: run at commit 2083064fdeb2 with base cabdc0b8455a. Changing the row is a brief-authoring decision, not a verifier's.

Risk-bearing values. The risk frontmatter is present with all four answers `no`, and irreversible is `no`. The trigger still fires because the diff touches tools/desk/internal/deskkit/, a security-trigger path. Enumeration covered the implementing diff 2083064fdeb2 (reviewlanes.go, the dispatch reference, mutations.json) and was re-read at c690023a864b. It found these literals: lane names "correctness", "security", "fact-check" and "fail-first" (lines 71, 78, 86, 94); ExecTier "strong" (lines 80, 88, 96, 105); the laneTable rows (lines 119–122); the out-of-range fallback (line 137); the ClaimState strings (lines 182–184); and claimMarkerRe (line 232). Ranked by irreversibility, every one can be undone with an edit and a redeploy. The lane table and its fallback rank first because they decide how much review an external author gets.

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — this is the brief's "Lane set by tier" fact, one for one. It only adds lanes for the two lowest tiers and widens no permission. Mutations in both directions were killed this run (rows 3 and 10).
RISK-VALUE: DERIVED — out-of-range tier fallback = laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — this fails closed to the deepest set, matching the brief's "with no ledger every external identity is unknown". The alternative, an empty set, would dispatch no review at all.
RISK-VALUE: DERIVED — ExecTier = "strong" @ tools/desk/internal/deskkit/reviewlanes.go:80, :88, :96, :105 — the brief pins correctness at strong tier for the deep set (line 105), and the security, fact-check and fail-first lanes are strong-tier per the review desk's existing risk-keyed rule. This is a reversible dispatch knob.
RISK-VALUE: DERIVED — ClaimConfirmed/ClaimContradicted/ClaimUnverified = "confirmed"/"contradicted"/"unverified" @ tools/desk/internal/deskkit/reviewlanes.go:182-184 — these are the three-state vocabulary named in the brief's facts. That the states are distinct, and that no claim starts confirmed, was mutation-checked (row 4).
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (the assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — neither the spec nor the brief fixes which verbs mark a sentence as a claim, and no row measures extraction recall. The brief's pre-mortem leaves extraction quality to the review gate. Every extracted claim starts unverified, so a miss shortens the list but never confirms a claim. This is reversible and stays routed on medici-finance/assay#1916 (open).

**VERIFY: FAIL** — row 12 only (check-definition): on merged main c690023a864b, `statusgen --consumers --brief` returns COULD-NOT-CHECK exit 2 because the brief is not in the diff (medici-finance/assay#1915, medici-finance/assay#1281, both open). Rows 1–11 pass on merged main by direct execution, and all four mutation probes were killed. Status stays implemented.

### Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at 446ceaa76f9f (rows 1–12 pass)

Verification-Attestation: medici-finance/assay#3124 run=96084351840c0c63e4c089182e7c676dae9df7ef6e2bfaa1d66a91d11d77bf41 source=446ceaa76f9fc6abcc6135b98743e00da8aa99be brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=any

Run on merged main 446ceaa76f9f, 161 commits after the 2026-10-14 run at c690023a864b. Over that span the review code, its tests, the dispatch reference and the trust-tier reader are byte-identical. Two relevant inputs moved: this brief (row 12 re-authored to the pinned form) and the pr-review-desk skill body (+13/-5 lines), whose tier-keyed paragraph now sits at SKILL.md line 409 and which row 9 lints green. Admission: `deskdispatch --check-verifier` exit 0 at source 446ceaa76f9f, run 96084351…bf41, model claude-opus-5-5, tier any. Expected outcomes were written from the brief text before the implementing diff was read; row 12's expected 3/0/1 split was re-derived from the diff of 2083064fdeb2 against its parent cabdc0b8455a, which touches all three fixed-here paths and leaves trusttier.go alone. Every row ran by hand on the host (darwin/arm64, go1.27.2, statusgen v1.0.45) with KUBECONFIG=/dev/null and a throwaway HOME/TMPDIR outside the home. The home was clean before and after. Mutation probes ran in a separate scratch clone.


Risk-bearing values. The risk frontmatter is present with all four answers `no`, and irreversible is `no`. The trigger still fires because the implementing diff touches tools/desk/internal/deskkit/, a security-trigger path. Enumeration covered the implementing diff 2083064fdeb2 (reviewlanes.go, the dispatch reference, mutations.json), re-read at 446ceaa76f9f where reviewlanes.go is unchanged. Literals found: lane names "correctness", "security", "fact-check", "fail-first" (reviewlanes.go lines 71, 78, 86, 94); ExecTier "strong" (lines 80, 88, 96, 105); the laneTable rows (lines 119–122); the out-of-range fallback (line 137); the ClaimState strings (lines 182–184); claimMarkerRe (line 232). No numeric constant exists. Every entry is undone by an edit and a redeploy; the lane table and its fallback rank first because they decide how much review an external author gets.

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — one for one with the brief's "Lane set by tier" fact; the standard set equals the pre-change dispatch (correctness and security lanes, pr-review-desk SKILL.md line 255 at cabdc0b8455a), so known contributors are unchanged and only the two lowest tiers gain lanes. Mutation to the contributor row killed this run (row 3).
RISK-VALUE: DERIVED — out-of-range tier fallback = laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fails closed to the deepest set, consistent with the brief's "with no ledger every external identity is unknown"; the alternative, an empty set, would dispatch no review at all.
RISK-VALUE: DERIVED — ExecTier = "strong" @ tools/desk/internal/deskkit/reviewlanes.go:80, :88, :96, :105 — the brief pins correctness at strong tier on the deep set (line 105, applied by strongTier); security, fact-check and fail-first are strong-tier per the review desk's existing risk-keyed rule. A reversible dispatch knob.
RISK-VALUE: DERIVED — ClaimConfirmed/ClaimContradicted/ClaimUnverified = "confirmed"/"contradicted"/"unverified" @ tools/desk/internal/deskkit/reviewlanes.go:182-184 — verbatim the three-state vocabulary in the brief's facts; extraction starts every claim unverified, mutation-checked this run (row 4).
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (the assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — neither the spec nor the brief fixes which verbs mark a sentence as a claim, and no row measures extraction recall; the brief's pre-mortem leaves extraction quality to the review gate. Every extracted claim starts unverified, so a miss shortens the list but never confirms a claim. Reversible; remains routed on medici-finance/assay#1916.

**VERIFY: PASS** — 12/12 rows pass on merged main 446ceaa76f9f by direct execution; row 12 in its re-authored pinned form exits 0 with 3 corroborated, 0 disproved, 1 unchecked (the out-of-scope entry); both mutation probes killed. Gate is model; risk all no.

### Execution witness — 2026-10-19 claude-opus-5-5 verifier at 2f44050f8a70 (12/12 rows pass in a network-off container)

Verification-Attestation: medici-finance/assay#3565 run=88eca35830f1c9bc29460e425ec6cb923a240408acb5db28c2739116408509e3 source=2f44050f8a706d0865e1a95ca3cd8709abe1bd2f brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong

This is a mechanical execution witness on merged main 2f44050f8a70, not a fresh review, recorded under the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). Runner class: a local docker container, image assay-verify:go1.27 (built FROM golang:1.27.2-trixie, git 2.47), started with `--network none`, GOPROXY=off, GOTOOLCHAIN=local, the engine's default seccomp profile, with statusgen and the desk tools built from the attested tree inside the container; `statusgen verifyrun --sandbox container-netns` ran every Verify row in a throwaway clone at the attested source and wrote the table below. Admission: `deskdispatch --check-verifier` exit 0 at source 2f44050f8a70 before the witness, under the attestation above.


The substance is the existing by-hand Evidence block of 2026-10-16 on merged main 446ceaa76f9f above, where all 12 rows passed with 0 fail, both mutation probes were killed and the risk-bearing values were enumerated; this witness adds only the execution record on a network-off runner.

**VERIFY: PASS** — 12/12 rows pass with 0 fail in the network-off container witness at 2f44050f8a70 (sandbox=container-netns), matching the 2026-10-16 by-hand pass; gate is model and every risk answer is no.

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 116a2f1494fc (12/12 rows pass in a network-off container)

Verification-Attestation: medici-finance/assay#3934 run=7b8cae8fe43fd21fd4bef479c5f2a4defba9e2a91ba7a0446506fdac0daa374b source=116a2f1494fca6c97209f10883861467f729216d brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong

Run on merged main 116a2f1494fc. Admission: `deskdispatch --check-verifier` exit 0 at that source before any row. Runner class: every row ran in a local docker container, image assay-verify:go1.27-py (go1.27.2 linux/arm64, git 2.47.3), started with `--network none`, GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, a pre-populated module cache mounted read-only, and a fresh clone of the attested source mounted read-only; statusgen for row 12 was built inside the container from that tree. Each Command cell ran verbatim from the clone root. reviewlanes.go is unchanged since the implementing squash 2083064fdeb2. Both mutation probes ran in separate scratch clones in the same network-off container. The home was left with only this Evidence edit.


Risk-bearing values. The risk frontmatter is present with all four answers `no` and irreversible `no`; the trigger fires because the implementing diff touches tools/desk/internal/deskkit/, a security-trigger path. Enumeration covered the implementing diff 2083064fdeb2 against cabdc0b8455a (reviewlanes.go, the dispatch reference), re-read at 116a2f1494fc where reviewlanes.go is byte-identical. Literals: ExecTier "strong" (reviewlanes.go lines 80, 88, 96, 105); the laneTable rows (lines 119-122); the out-of-range fallback (line 137); the ClaimState strings (lines 182-184); claimMarkerRe (line 232); the per-claim seed State ClaimUnverified (lines 270, 277). No numeric constant exists. Every entry is undone by an edit and a redeploy; the lane table and its fallback rank first because they decide how much review an external author gets.

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — one for one with the brief's "Lane set by tier" fact (deep set for the two lowest tiers, standard correctness-plus-security path unchanged for known contributors); the contributor-row mutation was killed this run (row 3).
RISK-VALUE: DERIVED — out-of-range tier fallback = laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fails closed to the deepest set, consistent with the brief's "with no ledger every external identity is unknown"; an empty set would dispatch no review at all.
RISK-VALUE: DERIVED — ExecTier = "strong" @ tools/desk/internal/deskkit/reviewlanes.go:105 (and :80, :88, :96) — the brief pins correctness at strong tier on the deep set; a reversible dispatch knob.
RISK-VALUE: DERIVED — ClaimConfirmed/ClaimContradicted/ClaimUnverified = "confirmed"/"contradicted"/"unverified" @ tools/desk/internal/deskkit/reviewlanes.go:182-184 — verbatim the brief's three-state vocabulary; extraction seeds every claim at ClaimUnverified (lines 270, 277), and the seed-at-confirmed mutation was killed this run (row 4).
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (the assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — neither the spec nor the brief fixes which words mark a sentence as a claim and no row measures extraction recall; the brief's pre-mortem leaves extraction quality to the review gate. A miss shortens the claim list but never confirms a claim. Reversible; previously routed on medici-finance/assay#1916.

**VERIFY: PASS** — 12/12 rows pass on merged main 116a2f1494fc in a network-off container (check:ci rows 8 and 9 included); both mutation probes killed. Gate is model; risk all no.

### Non-implementer verifier run — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (10 rows witnessed pass, check:ci rows 8 and 9 hand-run pass in a network-off container)

Run on merged main 05dc9fbc88f2. Admission: `deskdispatch --check-verifier` exit 0 at that source before any row, under the Verification-Attestation line below. The table below is the `statusgen verifyrun` execution witness, written by the tool in write mode from the admitted home on a clean tree at the attested source; its rows, stamps and attestation line are as the tool wrote them.

Verification-Attestation: medici-finance/assay#4037 run=99ebd76b0392867f8e82ef9961a3069dcb04b320bb9769c2b1453af22eda987e source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong

Which rows rest on what. Rows 1–7 and 10–12 rest on the witness above (pass exit=0, on the darwin host at the attested source). Rows 8 and 9 are check:ci rows; the witness records them could-not-run because the host is darwin and has no `unshare --net`. They were then run by hand, verbatim, from the root of a fresh scratch clone of the attested source 05dc9fbc88f2 (clean tree), in a local docker container, image assay-verify:go1.27-py (go1.27.2 linux/arm64, git 2.47.3), started with `--network none` (only loopback and a down tunnel interface present), GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, the source mounted read-only and a module cache pre-populated on the host mounted read-only. Hand-run observations, recorded here as prose only: row 8 exit 0 with no output; row 9 printed `rc=0` with SKILLSLINT PASS (17 skill files), `HOUSE-VALUES: PASS — 46 markdown file(s) under plugins/`, ENFORCEMENT-BLOCK PASS, and HIDDEN-CHARS, GUARDRAILS, ACT-BLOCK, AMBIENT-AUTH and POSIX-TOKEN PASS (advisory budget NOTICE lines only). A first container attempt of row 9 printed ENFORCEMENT-BLOCK COULD-NOT-CHECK because the module cache lacked one linux-only dependency of statusgen; after that dependency was added to the host-side cache the row was re-run on a clean clone and passed as above. Rows 8 and 9 therefore rest on this hand run only, not on the witness.

Mutation probes (rows 3 and 4, both +mutation), each in its own scratch clone of the attested source on the host: giving the contributor row of the lane table the deep set made row 3's test exit 1 (`LanesFor(contributor) = [correctness security fact-check fail-first], want the standard path [correctness security]`), mutant killed; seeding prose-sentence extraction at confirmed made row 4's test exit 1 (claim extracted at state confirmed, "extraction must start every claim unverified"), mutant killed. reviewlanes.go and the dispatch reference are byte-identical to the implementing squash 2083064fdeb2; only reviewlanes_test.go has changed since (two added tests and an in-module reference path).

Risk-bearing values. The risk frontmatter is present, all four answers `no`, irreversible `no`; the trigger fires because the implementing diff touches tools/desk/internal/deskkit/, a security-trigger path. Enumeration covered the implementing diff 2083064fdeb2 against cabdc0b8455a (reviewlanes.go and the dispatch reference), re-read at 05dc9fbc88f2. Literals: ExecTier "strong" (reviewlanes.go lines 80, 88, 96, 105); the laneTable rows (lines 119-122); the out-of-range fallback (line 137); the ClaimState strings (lines 182-184); claimMarkerRe (line 232); the per-claim seed State ClaimUnverified (lines 270, 277). No numeric constant exists. Every entry is undone by an edit and a redeploy; the lane table and its fallback rank first because they decide how much review an external author gets.

RISK-VALUE: DERIVED — laneTable TierUnknown/TierBlessedOnce = {strongTier(LaneCorrectness), LaneSecurity, LaneFactCheck, LaneFailFirst}; TierContributor/TierMaintainer = {LaneCorrectness, LaneSecurity} @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — one for one with the brief's "Lane set by tier" fact (deep set for the two lowest tiers, the standard correctness-plus-security path unchanged for known contributors); the contributor-row mutation was killed this run (row 3).
RISK-VALUE: DERIVED — out-of-range tier fallback = laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fails closed to the deepest set, consistent with the brief's "with no ledger every external identity is unknown"; an empty set would dispatch no review at all.
RISK-VALUE: DERIVED — ExecTier = "strong" @ tools/desk/internal/deskkit/reviewlanes.go:105 (and :80, :88, :96) — the brief pins correctness at strong tier on the deep set; a reversible dispatch knob.
RISK-VALUE: DERIVED — ClaimConfirmed/ClaimContradicted/ClaimUnverified = "confirmed"/"contradicted"/"unverified" @ tools/desk/internal/deskkit/reviewlanes.go:182-184 — verbatim the brief's three-state vocabulary; extraction seeds every claim at ClaimUnverified (lines 270, 277), and the seed-at-confirmed mutation was killed this run (row 4).
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe (the assertion-marker word list) @ tools/desk/internal/deskkit/reviewlanes.go:232 — neither the spec nor the brief fixes which words mark a sentence as a claim, and no row measures extraction recall; the brief's pre-mortem leaves extraction quality to the review gate. A miss shortens the claim list but never confirms a claim. Reversible; previously routed on medici-finance/assay#1916.

**VERIFY: PASS** — 12/12 rows pass on merged main 05dc9fbc88f2: rows 1–7 and 10–12 on the statusgen verifyrun witness; check:ci rows 8 and 9 on a by-hand run in a network-off container (the witness records them could-not-run on this darwin host). Both mutation probes killed. Gate is model; risk all no.

### Addendum — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (check:ci rows 8 and 9 now witnessed in a network-off container; supersedes the rows 8 and 9 tally above)

This addendum supersedes how the section above accounts for rows 8 and 9. That section's witness records both rows could-not-run on the darwin host (no `unshare --net`; the open host gap is medici-finance/assay#3216), and its hand run of them in a container is prose, not a witness. Nothing above is edited.

Admission: `deskdispatch --check-verifier` exit 0 on the admitted home before and after this run, with the binding unchanged (medici-finance/assay#4037, run 99ebd76b0392, source 05dc9fbc88f2, model claude-opus-5-5, tier strong; the Verification-Attestation line above). Runner class: a local docker container, image assay-verify:go1.27-py (go1.27.2 linux/arm64, git 2.47.3), started with `--network none` (only loopback up; a down tunnel interface present), GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, the engine's default seccomp profile. statusgen was built inside that container from the source of the pinned release v1.0.54 (0f6d392aad13). The rows ran in a throwaway clone of the home, checked out detached at the attested source 05dc9fbc88f2 with a clean tree. `statusgen verifyrun --sandbox container-netns` ran every Verify row there and wrote the table below; `statusgen verifyrun --check` on that tree then reported 12 pass, 0 fail, 0 could-not-run (of 12 Verify rows). The clone carries no admission record, so the tool wrote no attestation line under this table; admission is the host check above. The module cache was filled before the witness by `go mod download` in a separate, networked container and mounted read-only into the network-off one; no row had network access. The table is as the tool wrote it.


Rows 8 and 9 now rest on this witness. Row 8: pass exit=0, sandbox=container-netns, output hash sha256:e3b0c44298fc (empty output). Row 9: pass exit=0, sandbox=container-netns, output hash sha256:e87980e61acd. The row 9 command ends in `echo rc=$?`, so its exit status alone cannot show `rc=0`. As a labelled supplemental capture (no acceptance credit of its own), the same command ran again in the same kind of network-off container on the same clean clone. Its combined output hashed to the same sha256:e87980e61acd and contained `rc=0`, SKILLSLINT PASS (17 skill files), `HOUSE-VALUES: PASS — 46 markdown file(s) under plugins/`, ENFORCEMENT-BLOCK PASS, and HIDDEN-CHARS, GUARDRAILS, ACT-BLOCK, AMBIENT-AUTH and POSIX-TOKEN PASS. Rows 1–7 and 10–12 passed again under this witness, as they did under the witness above. The mutation probes for rows 3 and 4 (both killed) and the risk-bearing values are as recorded in the section above; this run changes neither.

What changed since the implementing squash 2083064fdeb2, stated precisely. reviewlanes.go and the dispatch reference review-lanes.md are byte-identical between 2083064fdeb2 and 05dc9fbc88f2. reviewlanes_test.go changed (+78/−2: two added tests and an in-module reference path). The changelog fragment contributor-trust-review-depth.md was removed when release fragments were aggregated into CHANGELOG.md. The fixed-here skill body plugins/assay/skills/pr-review-desk/SKILL.md has changed heavily (+572/−91 lines net, over 49 commits). Its tier-keyed paragraph from 2083064fdeb2 ("Lane depth is tier-keyed for external authors", 13 lines) is still present verbatim, starting at line 417 of 05dc9fbc88f2. No Verify row depends on the other changes to that file.

**VERIFY: PASS** — 12/12 rows pass on merged main 05dc9fbc88f2 under the statusgen verifyrun witness with sandbox=container-netns, check:ci rows 8 and 9 included; 0 fail, 0 could-not-run. Both mutation probes killed. Gate is model; risk all no.

### Correction — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (check:ci rows 8 and 9 withdrawn to could-not-check; 10 met, 0 fail, 2 could-not-check)

This correction is append-only; nothing above it is edited. It supersedes and withdraws two things in the two 2026-10-22 sections at 05dc9fbc88f2 above, the section headed "Non-implementer verifier run — 2026-10-22 … (10 rows witnessed pass, check:ci rows 8 and 9 hand-run pass in a network-off container)" and the section headed "Addendum — 2026-10-22 … (check:ci rows 8 and 9 now witnessed in a network-off container; supersedes the rows 8 and 9 tally above)": (a) the credit each gives check:ci rows 8 and 9, and (b) the bold pass verdict line closing each, both reading "12/12 rows pass on merged main 05dc9fbc88f2". Neither of those verdict lines is the verdict of this run.

Why. Neither source of the rows 8 and 9 credit is an admitted witness. The first section's container run is prose, written by hand, and a prose hand run credits no row. The second section's `verifyrun --sandbox container-netns` table was written in a throwaway clone of the admitted home that carries no admission record, so no Verification-Attestation line binds it; a host-side admission check before and after does not attest a table written in a different tree. That table is not credited, for any row. No human ruling admits that runner route, and this correction does not run it again.

Rows 8 and 9: could-not-check. The admitted host is darwin and has no `unshare --net` network sandbox, so the admitted-home witness records both as could-not-run (sandbox=unshare); no admitted container or Linux network-off witness exists. Both open issues cover exactly this gap: #3216 (this brief's check:ci rows 8 and 9 need a Linux network-off sandbox, unavailable on darwin; it asks for an independently admitted Linux verifier and forbids relabelling direct execution as network-off) and #2665 (check:ci sandbox unavailable on macOS; it asks for an admitted Linux runner and forbids relaxing the sandbox). Both were read open on 2026-10-22.

Rows 1–7 and 10–12 stay credited, from the admitted-home tool witness only: the table in the first 2026-10-22 section above, as `statusgen verifyrun` wrote it, every one of those rows pass exit=0 at 05dc9fbc88f2, under its Verification-Attestation line (medici-finance/assay#4037, run 99ebd76b0392, source 05dc9fbc88f2, model claude-opus-5-5, tier strong). That binding matches the admission check for this correction. Nothing was run again for this correction.

Admission: `deskdispatch --check-verifier` exit 0 on the admitted home before and after this correction, with the binding unchanged (run 99ebd76b0392, source 05dc9fbc88f2).

Mutation probes and risk-bearing values: as recorded in the first 2026-10-22 section above (both mutants killed; the RISK-VALUE lines there stand). This correction's read finds no change to them.

Tally: 10 met, 0 fail, 2 could-not-check (rows 8 and 9), of 12 Verify rows. Gate is model; risk all no.

**VERIFY: BLOCKED** — rows_passed 10 / rows_total 12 at 05dc9fbc88f2

### Correction addendum — 2026-10-22 claude-opus-5-5 verifier (earlier credit for check:ci rows 8 and 9 withdrawn; 10 met, 0 fail, 2 could-not-check at 05dc9fbc88f2)

This addendum is append-only; nothing above it is edited. It extends the correction above to every earlier part of this Evidence that still credits check:ci rows 8 and 9: the 2026-10-21 and 2026-10-19 container sections, and the opening unheaded block plus the 2026-10-02, 2026-10-07, 2026-10-11, 2026-10-14 and 2026-10-16 sections, which credit both rows by direct host execution. A full sweep of the Evidence found no other credit for either row.

Withdrawn, section headed "Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 116a2f1494fc (12/12 rows pass in a network-off container)": (a) its credit for rows 8 and 9, and (b) its bold pass verdict line, "12/12 rows pass on merged main 116a2f1494fc in a network-off container (check:ci rows 8 and 9 included)". Why: that section's table was not written by a tool. Its columns are Expect and Observed, not the Result and Output hash columns the execution witness writes. Its observed cells are prose transcriptions ("exit 0; no output (network-off container)" for row 8; "exit 0; `rc=0`; SKILLSLINT PASS …" for row 9). Its runner prose says every row ran in a local docker container, each Command cell run verbatim from the clone root, which describes a hand run. The Verification-Attestation line at the head of that section binds an admission at 116a2f1494fc; it does not bind a tool-written witness table, because there is none. A hand-run, hand-transcribed container table credits no row.

Withdrawn, section headed "Execution witness — 2026-10-19 claude-opus-5-5 verifier at 2f44050f8a70 (12/12 rows pass in a network-off container)": (a) its credit for rows 8 and 9, and (b) its bold pass verdict line, "12/12 rows pass with 0 fail in the network-off container witness at 2f44050f8a70". Why: its table has the tool's shape, but its own prose says `statusgen verifyrun --sandbox container-netns` wrote it in a throwaway clone at the attested source, inside a locally started docker container, with admission checked on the host before the witness. This is the same defect the correction above found in the 2026-10-22 addendum. A throwaway clone carries no admission record, so no Verification-Attestation line binds a table written there. The line at the head of that section was placed above the prose by hand; the tool did not write it under the table. A host-side admission check does not attest a table written in a different tree.

Withdrawn, the rows 8 and 9 credit by direct host execution in each of these six parts:
- the opening unheaded block (the 2026-09-27 witness table at 9585b4b6cc2e and its row notes), whose notes for rows 8 and 9 report the commands "executed directly on the host";
- the section headed "Non-implementer verifier re-run: 2026-10-02 … merged main 5a108baba705…", whose rows 8 and 9 read "direct host execution";
- the section headed "Non-implementer verifier re-run: 2026-10-07 … merged main 91f04b81ba06…", the same;
- the section headed "Non-implementer verifier re-run: 2026-10-11 … merged main bfef0dab238a…", the same;
- the section headed "Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at c690023a864b (rows 1–11 pass, row 12 still COULD-NOT-CHECK exit 2 post-merge)", whose rows 8 and 9 read "pass exit=0" with "(direct host execution)" and whose runner text says every row ran by hand on the host;
- the section headed "Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at 446ceaa76f9f (rows 1–12 pass)", whose runner text says every row ran by hand on the darwin host.

Why: direct host execution is not network-off. #3216 records that direct host build/vet and skillslint runs exit 0 but "do not supply the hermetic witness", and it forbids relabelling direct execution as network-off. The 2026-10-16 section's bold pass verdict line, "12/12 rows pass on merged main 446ceaa76f9f by direct execution", is withdrawn. The verdict lines of the 2026-10-14, 2026-10-11, 2026-10-07 and 2026-10-02 sections and of the opening block stand only as row 12 results; their "rows 1–11 pass" and "all other rows pass" wording no longer credits rows 8 and 9. The 2026-10-19 witness named its basis as the 2026-10-16 block, which gives a further reason for its withdrawal above.

Rows 8 and 9: could-not-check. No admitted-home witness for either row exists at any source in this Evidence. Both open issues still cover this gap, and both were read open on 2026-10-22. #3216 asks for an independently admitted Linux verifier with a working `unshare --net` for this brief's check:ci rows 8 and 9, and forbids relabelling direct execution as network-off. #2665 asks for an admitted Linux runner for check:ci rows on macOS hosts, and forbids relaxing the sandbox. Nothing was run for this addendum. The pinned offline runner image is not loaded on this host, so the admitted offline runner was not started.

Rows 1–7 and 10–12 keep the credit the correction above gives them, from the admitted-home tool witness in the first 2026-10-22 section at 05dc9fbc88f2 only. Mutation probes and risk-bearing values stand as recorded there.

Admission: `deskdispatch --check-verifier` exit 0 on the admitted home before and after this addendum.

Tally: 10 met, 0 fail, 2 could-not-check (rows 8 and 9), of 12 Verify rows, at 05dc9fbc88f2; unchanged from the correction above. Gate is model; risk all no.

**VERIFY: BLOCKED** — rows_passed 10 / rows_total 12 at 05dc9fbc88f2
### Non-implementer verifier run — 2026-10-27 claude-opus-5-5 verifier at b1d3c0a44a01 (12/12 rows pass; check:ci rows 8 and 9 under an admission-bracketed network-off container witness)

This section is append-only; nothing above it is edited. It is a fresh run at the attested source b1d3c0a44a01, and it supplies the admitted-home witness for check:ci rows 8 and 9 that the 2026-10-22 correction and its addendum found missing.

Admission: `deskdispatch --check-verifier` exit 0 on the admitted home before any row ran, before the evidence was assembled, and again as the close of the container bracket. Binding: medici-finance/assay#4637, run 301a1b1f3ee6, source b1d3c0a44a01, model claude-opus-5-5, tier strong, desk tools v1.0.63. Both tables below carry the tool-written Verification-Attestation line for that binding.

Disclosed attempt with no rows run: the first host run of `statusgen verifyrun` used a throwaway HOME. It was refused at pre-work verifier admission (exit 5) because the throwaway HOME holds no App credentials, and no Verify rows executed. The run was repeated with the operator's own HOME, which is the only change. The Go module and build caches were the real ones in both attempts, and the tests use in-memory seams (no roster, a fake trust ledger).

Host witness (table directly below): `statusgen verifyrun --rows 1,2,3,4,5,6,7,10,11,12` on the darwin host, in the admitted home, at b1d3c0a44a01. All ten selected rows pass exit 0. Rows 8 and 9 were not selected on the host. This host has no `unshare --net`, so they cannot run network-off here.

Container witness (second table below): rows 8 and 9 ran through the statusgen verifyrun admission bracket. The bracket was opened with `--open-bracket` against the admission receipt. The rows then ran with `--sandbox=container-netns` and `--admission-receipt`, and the bracket was closed with `--close-bracket` after a fresh `deskdispatch --check-verifier`. The runner is the release-pinned verify-runner image v1.0.63 (linux/amd64, digest on the Container-Image line). It ran with `--network none`, GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null, with the admitted home mounted read-only and the host module cache mounted read-only. The gitdir was not mounted separately and no identity was injected. The Tree-Digest, Container-Image, Verification-Attestation and Admission-Bracket lines are the tool's. `statusgen verifyrun --bracket-digest` on this brief reports verdict=match. The host and container row selections are disjoint, and together they cover all 12 Verify rows.

Supplemental captures (no acceptance credit of their own):
- Row 2's verbose output logs the deep lane set (correctness, security, fact-check, fail-first) and `--- PASS: TestReviewLanesUnknownTierGetsTheDeepSet`.
- Row 3 logs only correctness and security for the contributor tier, with no fail-first lane.
- Row 11 logs the following resolutions:
  - absent ledger: tier unknown (provenance default-absent), deep set
  - contributor ledger row: [correctness security]
  - blessed-once row: deep set
  - unreadable ledger: tier unknown (provenance default-unreadable), deep set
  - roster identity: maintainer (roster), [correctness security]
- Row 12 reports `summary: 3 corroborated, 0 disproved, 1 unchecked`. The one unchecked entry is the out-of-scope trust-tier source line, as in earlier runs.
- Row 9's command ends in `echo rc=$?`, so its exit status alone cannot show the lint's own result. The same command was run again in the same pinned image, network-off, on the same tree. Its output contained `rc=0`, `SKILLSLINT: PASS — 18 skill file(s)` and `HOUSE-VALUES: PASS — 49 markdown file(s) under plugins/`. That re-run's output hashed to sha256:0f166995750e, not to the witnessed sha256:eee17459bd5d. The row's output is not byte-stable from run to run, so the re-run is disclosed but takes no credit. Row 9's credit rests on the witness alone.

Mutation probes, both killed, run in a scratch clone at b1d3c0a44a01 that was restored and left clean afterwards:
- Row 3: adding LaneFailFirst to the contributor-tier lane set made row 3's test exit 1 with "LanesFor(contributor) = [correctness security fail-first], want the standard path [correctness security]".
- Row 4: seeding the extracted claim at ClaimConfirmed instead of ClaimUnverified made row 4's test exit 1 with "extracted at state confirmed — extraction must start every claim unverified, never confirm it".

Fail-first: no row is risk-bearing. The brief-wide risk answers are all no, and no Command or Expect cell carries a risk tag. No fail-first witness is required. The base for the probes would be cabdc0b8455a, the parent of the delivering squash 2083064fdeb2 (#1367).

Drift since the implementing squash 2083064fdeb2:
- reviewlanes.go and the dispatch reference review-lanes.md are byte-identical between 2083064fdeb2 and b1d3c0a44a01.
- reviewlanes_test.go changed (+78/−2: two added tests and an in-module reference path).
- The skill body plugins/assay/skills/pr-review-desk/SKILL.md has changed heavily over 67 commits. Its tier-keyed paragraph ("Lane depth is tier-keyed for external authors") is still present, starting at line 479 of b1d3c0a44a01.
- No Verify row depends on the other changes to that file.

Verification-Attestation: medici-finance/assay#4637 run=301a1b1f3ee6de758534e5ef74567db85b99ad715aaa3e872de27f101605be6e source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:5af4c9a39564d9634cb1089d5ad22ee79687d28690cd5905982c88f2b4a0b8ed
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4637 run=301a1b1f3ee6de758534e5ef74567db85b99ad715aaa3e872de27f101605be6e source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=301a1b1f3ee6de758534e5ef74567db85b99ad715aaa3e872de27f101605be6e source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 tree=sha256:5af4c9a39564d9634cb1089d5ad22ee79687d28690cd5905982c88f2b4a0b8ed witness=sha256:0dad9a4080942d1b01f31873cd4eefccc63674bd6f792dd716d0eabedce1c26b opened=2026-10-27T20:39:14Z closed=2026-10-27T20:43:10Z before=receipt after=check-verifier

Risk-bearing values, enumerated over the implementing diff 2083064fdeb2 against cabdc0b8455a and re-read at b1d3c0a44a01. The diff has no numeric constants. In rank order:

RISK-VALUE: DERIVED — laneTable rows (unknown and blessed-once get strong correctness, security, fact-check and fail-first; contributor and maintainer get correctness and security) @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — matches the brief's lane-set-by-tier fact; the contributor-row mutation was killed by row 3
RISK-VALUE: DERIVED — out-of-range tier falls back to laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fails closed to the deepest set, per the brief's unknown-tier rule; row 2 and row 11 exercise it
RISK-VALUE: DERIVED — strong ExecTier on the deep-set correctness lane @ tools/desk/internal/deskkit/reviewlanes.go:105 (with the same tier at :80, :88, :96) — matches the brief's strong-tier fact for the deep set
RISK-VALUE: DERIVED — ClaimState strings confirmed, contradicted, unverified @ tools/desk/internal/deskkit/reviewlanes.go:182-184, with extraction seeding ClaimUnverified @ :270 and :277 — matches the brief's every-claim-starts-unverified rule; the seed mutation was killed by row 4
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe claim-marker pattern @ tools/desk/internal/deskkit/reviewlanes.go:232 — extraction recall is a review-gate judgement per the brief's pre-mortem, previously routed on medici-finance/assay#1916; no Verify row asserts recall

Tally: 12 met, 0 fail, 0 not run, of 12 Verify rows, at b1d3c0a44a01. Rows 1–7 and 10–12 are on the host witness, and rows 8 and 9 are on the bracketed container witness. Both mutation probes were killed. Gate is model; risk all no.

**VERIFY: PASS** — 12/12 rows pass at b1d3c0a44a01: rows 1–7 and 10–12 on the admitted host witness, check:ci rows 8 and 9 on the admission-bracketed container-netns witness; 0 fail, 0 could-not-run. Both mutation probes killed. Gate is model; risk all no.

Verification-Attestation: medici-finance/assay#5241 run=3d16ed539a81d06af7f77b2363a2f72bba47faed93c89271ce0e7ee7982e9c93 source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:abe7ab86639d6b1b63009dfdd618b21f1e1a993fd259362ec0cd646671ce1611
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5241 run=3d16ed539a81d06af7f77b2363a2f72bba47faed93c89271ce0e7ee7982e9c93 source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/contributor-trust/brief-04-review-depth-by-tier.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3d16ed539a81d06af7f77b2363a2f72bba47faed93c89271ce0e7ee7982e9c93 source=2c6c21336a606e64df057294f21177f16db7b9f8 tree=sha256:abe7ab86639d6b1b63009dfdd618b21f1e1a993fd259362ec0cd646671ce1611 witness=sha256:f7289d0847484bc903049c5e3d004c73e406fe7a52ec5b9f4df8e522cf525933 opened=2026-11-02T00:22:00Z closed=2026-11-02T00:27:35Z before=receipt after=check-verifier

Risk-bearing values, enumerated over the implementing diff 2083064fdeb2 against cabdc0b8455a; reviewlanes.go is unchanged between 2083064fdeb2 and 2c6c21336a60. The diff has no numeric constants. In rank order:

RISK-VALUE: DERIVED — laneTable rows (unknown and blessed-once get strong correctness, security, fact-check and fail-first; contributor and maintainer get correctness and security) @ tools/desk/internal/deskkit/reviewlanes.go:119-122 — matches the brief's lane-set-by-tier contract; row 3 is the negative control for the contributor row
RISK-VALUE: DERIVED — out-of-range tier falls back to laneTable[TierUnknown] @ tools/desk/internal/deskkit/reviewlanes.go:137 — fails closed to the deepest set, per the brief's unknown-tier rule; rows 2 and 11 exercise it
RISK-VALUE: DERIVED — ExecTier = "strong" on the deep-set correctness lane @ tools/desk/internal/deskkit/reviewlanes.go:105 (with the same literal at :80, :88, :96) — matches the brief's strong-tier requirement for the deep set
RISK-VALUE: DERIVED — ClaimState strings "confirmed", "contradicted", "unverified" @ tools/desk/internal/deskkit/reviewlanes.go:182-184, with extraction seeding ClaimUnverified @ :270 and :277 — matches the brief's every-claim-starts-unverified rule; row 4 pins it
RISK-VALUE: NAMED, NOT DERIVED — claimMarkerRe claim-marker pattern @ tools/desk/internal/deskkit/reviewlanes.go:232 — extraction recall is a review-gate judgement per the brief's pre-mortem; no Verify row asserts recall

Tally: 12 met, 0 fail, 0 could-not-run, of 12 Verify rows, at 2c6c21336a60 (batch re-witness pin). Rows 1–7 and 10–12 are on the admitted host witness; check:ci rows 8 and 9 are on the admission-bracketed container-netns witness (OrbStack engine behind the default docker context, image pinned by digest, network none). Row 9's exit is that of its trailing echo; a separately labelled host probe (no acceptance credit) produced output with the same sha256 prefix c501f3246bef, ending in rc=0. deskpathguard rederive: 12 rows, 0 author-added. Gate is model; risk all no.

**VERIFY: PASS** — 12/12 rows pass at 2c6c21336a60: rows 1–7 and 10–12 on the admitted host witness, check:ci rows 8 and 9 on the admission-bracketed container-netns witness; 0 fail, 0 could-not-run.


## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
