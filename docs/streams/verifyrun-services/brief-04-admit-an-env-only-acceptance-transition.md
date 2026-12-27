---
brief: assay:assay:verifyrun-services:04
title: Admit an Env-only acceptance transition for delivered briefs
why: "D7 moves each held row onto the disposable-PostgreSQL lane through its own acceptance transition, but the transition machinery refuses any change except a Command or an Expect. Without this, a delivered brief such as graph-execution/41 can never gain the Env tag, and graph-execution/42 stays waiting on it."
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Widens what a human-approved acceptance transition may change on a delivered row: the Env cell decides which inherited values and which generated credential a row receives. The human confirms the new column is approved only by name, changes nothing else on the row, and grants no credit to earlier results."
decision-trigger: creation
decision-issue: 9778
ruling: "https://github.com/medici-finance/assay/issues/9778#issuecomment-8069910413"
design: DR-verifyrun-pg-lane
issues: []
outcome: none
schema: brief-v3
withdrawn-date: "2026-12-25"
superseded-by: []
withdrawn-reason: "In the rebuilt statusgen (medici-finance/assay#9769) a change of only the settings that a check declares is an ordinary change of that check and needs the same approval, so the separate Env-only transition no longer exists; decision D7 of DR-verifyrun-pg-lane stands."
version: 2
authored: 2026-12-03 by the-desk (assay:author-brief)
sources:
  - docs/streams/verifyrun-services/README.md (stream spec)
  - docs/proposals/verifyrun-disposable-postgres/README.md (Implementation stages, stage 4)
  - "D7 ruling: https://github.com/medici-finance/assay/issues/8271#issuecomment-7387492669"
  - "D1 amendment: https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987"
  - docs/protected-paths.md (Explicit human-approved acceptance transitions)
  - freshness-checked 2026-12-03 @ 99918498be (origin/main)
exec-tier: strong
exec-tier-why: "Extends a protected-acceptance control; the approval binding, the table layout check and the no-new-credit rule need adversarial review."
domain: complicated
consumers:
  - "statusgen/acceptancetransition.go (row change classification, approval columns, effective-table rewrite, layout): fixed-here"
  - "docs/protected-paths.md (the transition section, the v2 payload's column tokens): fixed-here"
  - "plugins/assay/skills/verify-desk/SKILL.md (the transition paragraph), plus the generated Cursor mirror: fixed-here"
  - "the transitions themselves: follow-up verifyrun-services/05"
files:
    - statusgen/acceptancetransition.go
    - docs/protected-paths.md
    - plugins/assay/skills/verify-desk/SKILL.md
    - statusgen/
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestEnvOnlyTransition$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestEnvOnlyTransition '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. With a fake forge, a v2 approval naming `rows=1:Env` on a delivered brief whose amendment changes only row 1''s Env cell (and bumps `version:` once) yields an effective table with row 1''s new Env and every other cell unchanged; the run executes every original row; mutation: rewrite the Env cell of an unnamed row too, and the named test must fail'
  - id: "2"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestEnvTransitionRefusals$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestEnvTransitionRefusals '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. Each refuses: an Env change not named in `rows=`; `:Env` in a v1 approval; an Env change together with a Command or Expect change on the same row in one link; an Env amendment that also edits class, shell or obligations; a header change other than the recommended Env-column addition; mutation: accept an unnamed Env change, and the named test must fail'
  - id: "3"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=$(mktemp) && trap ''rm -f "$out"'' 0 && go test -run ''^TestEnvColumnAdded$'' -count=1 -v . > "$out" 2>&1 && grep -q -- ''--- PASS: TestEnvColumnAdded '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. A `| # | Class | Command | Expect |` table gains an Env column in an approved Env transition; named rows take the new value, unnamed rows an empty cell; a non-empty Env on an unnamed row refuses; mutation: allow a non-empty Env on an unnamed row, and the named test must fail'
  - id: "4"
    class: ci
    run: '(cd statusgen && grep -q ''^func TestEnvOnlyTransition('' envtransition_test.go && out=$(mktemp) && trap ''rm -f "$out"'' 0 && for t in TestAcceptanceTransition TestTransitionExecution TestTransitionCISkip TestTransitionRootPaths TestSnapshotApprovalContext TestTransitionRelativeBrief; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: each existing transition test is run alone and prints its own named PASS; Command, Expect, Command+Expect and PlainCommand transitions are unchanged
  - id: "5"
    class: host
    run: git merge-base --is-ancestor e7a80bf61bff20d655b99902293ff85128076466 HEAD && git diff --exit-code 679fd8db469442dcf4b515015e35214b41caaae5 e7a80bf61bff20d655b99902293ff85128076466 -- statusgen/acceptancetransition_test.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the delivery did not edit the existing transition tests, so row 4's tests held the rules already in force then; later edits on main are outside this row
  - id: "6"
    class: ci
    tags: [dereference]
    run: (for f in docs/protected-paths.md plugins/assay/skills/verify-desk/SKILL.md; do if ! grep -q -- ':Env' "$f"; then exit 1; fi; done)
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'fail-first: neither file names the `:Env` token at the base. Both document the Env column token'
  - id: "7"
    class: ci
    run: grep -q -- ':Env' .cursor/skills/verify-desk/SKILL.md && cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no Cursor-mirror drift
  - id: "8"
    class: ci
    run: '(grep -q ''^func TestEnvOnlyTransition('' statusgen/envtransition_test.go && out=$(mktemp) && trap ''rm -f "$out"'' 0 && statusgen --root . --consumers --brief verifyrun-services/04 --delivery e7a80bf61bff20d655b99902293ff85128076466 --base 679fd8db469442dcf4b515015e35214b41caaae5 > "$out" && grep -F ''summary: 4 corroborated, 0 disproved, 0 unchecked,'' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and the printed summary `4 corroborated, 0 disproved, 0 unchecked`; every declared site or follow-up reference corroborates; completeness is not proved
  - id: "9"
    class: host
    run: '(grep -Fx ''ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427432669"'' docs/streams/verifyrun-services/brief-04-admit-an-env-only-acceptance-transition.md && m=e7a80bf61bff20d655b99902293ff85128076466 && git merge-base --is-ancestor "$m" HEAD && base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && trap ''rm -rf "$d"'' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m^2" && git -C "$d/src" update-ref refs/remotes/origin/main "$m^1" && statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1 && grep -E ''^diff-lint: [0-9]+ base-side problem[(]s[)] demoted to NOTICE, 0 diff-introduced problem[(]s[)]$'' "$d/log" && grep -F ''diff-lint: notice-ratchet: 0 new actionable notice(s)'' "$d/log")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and `0 diff-introduced problem(s)` when the lint of the delivered branch is replayed
---

# Brief 04 — Admit an Env-only acceptance transition for delivered briefs

> **Withdrawn 2026-12-25.** In the rebuilt statusgen (medici-finance/assay#9769) a change of only
> the settings that a check declares is an ordinary change of that check and needs the same
> approval, so the separate Env-only transition no longer exists; decision D7 of
> DR-verifyrun-pg-lane stands. Not executable.
>
> The question to the driver was: may the briefs whose subject the rebuilt statusgen no longer has
> be withdrawn? The driver's merge of the change that adds this note is the decision. Evidence and
> stamps below stay as they are.

## Context

files: statusgen/acceptancetransition.go, docs/protected-paths.md, plugins/assay/skills/verify-desk/SKILL.md, statusgen/ (new test files only)

facts:
- A transition refuses any original-row change other than Command-only or Expect-only:
  "only command-only or Expect-only original-row changes are supported"
  (`statusgen/acceptancetransition.go:384`).
- The approval column tokens are `Expect` (`:344`), `Command+Expect` (`:363`), `Command`
  and `PlainCommand` (`:368`-`:370`). The effective table rewrites only the Command and Expect
  cells (`:628`-`:642`), and every other column of an unselected row must match the original
  (`:663`-`:665`, "effective table changed an unchanged obligation or command context").
- `transitionLayout` (`:781`-`:792`) binds the header row. The delivered D7 targets
  graph-execution/41 (`| # | Class | Command | Expect |`) and forge-neutral/54 (the same)
  have no Env column. cell-api/11 already has one (`| # | Class | Env | Command | Expect |`).
- The v2 payload names `rows=<id>:<Command|Expect|Command+Expect|PlainCommand>`
  (`docs/protected-paths.md:362`-`:372`); `PlainCommand` requires every other cell,
  environment included, to agree (`:383`-`:392`).
- Env is a parsed field of a Verify row (`statusgen/rowclass.go:216`).

Design-fit: D7 ruled that each held brief gains the tag through its own acceptance
transition. That is a human approval of a specific immutable amendment, which is the right
authority for a change that decides what a row receives. The transition rules stay as they
are; this brief adds one approval column, `Env`, and the one layout change it needs.

## Human decision

D7 is ruled. One choice inside it is the implementer's to propose and the driver's to
accept at review, and it is recorded here so it is not taken silently:

- **Adding an Env column to a table that has none.** (a) Allow an `Env` transition to add
  the column, with every row not named in `rows=` taking an empty Env cell, and refuse any
  other layout change. (b) Require a separate, approved layout-only amendment first. The
  desk recommends (a): an empty Env cell is today's meaning for every unnamed row, so the
  column carries no new obligation, and (b) adds a second approval for no added control.

## Ground rules

- `Env` is approved by name only (`rows=<id>:Env`), in a v2 approval. A v1 approval never
  carries it.
- An `Env` row changes its Env cell only. Command, Expect, class, shell and obligations stay
  byte-identical, and a row cannot change Env together with another column in one link.
- No earlier result gains credit. Every original row still needs a fresh witness at or
  after the amendment.
- Unnamed rows: their Env cell must equal the original (empty when the column is added).

## Task

1. Classify an Env-only change as column `Env`, required to be named in the approval.
2. Accept `rows=<id>:Env` in v2 approvals only; refuse it in v1, and refuse `Env` combined
   with any other column for one row in one link.
3. Rewrite only the Env cell of named rows in the effective table. Apply the layout choice
   from "Human decision" (recommended (a)) and refuse any other header change.
4. Document the `Env` token and the layout rule in `docs/protected-paths.md` and the
   verify-desk skill, and regenerate the Cursor mirror.

## Verify


Pre-mortem (threat model):
- A transition quietly gives a row a service tag the human did not approve. Rows 1 and 2
  catch it (named-only; unnamed rewrite mutation).
- An Env change rides along with a Command change. Row 2 catches it.
- Adding the column smuggles a non-empty Env onto other rows. Row 3 catches it.
- Existing transition behaviour drifts. Rows 4 and 5 catch it.

The implementation must create the exact named tests. An empty go-test match is not a PASS.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

## Review

Security review owes: the approval-name binding of `Env`, the single-column rule, the
layout check, and the no-new-credit rule.
