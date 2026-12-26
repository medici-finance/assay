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

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +flow +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestEnvOnlyTransition$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestEnvOnlyTransition ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. With a fake forge, a v2 approval naming `rows=1:Env` on a delivered brief whose amendment changes only row 1's Env cell (and bumps `version:` once) yields an effective table with row 1's new Env and every other cell unchanged; the run executes every original row; mutation: rewrite the Env cell of an unnamed row too, and the named test must fail |
| 2 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestEnvTransitionRefusals$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestEnvTransitionRefusals ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. Each refuses: an Env change not named in `rows=`; `:Env` in a v1 approval; an Env change together with a Command or Expect change on the same row in one link; an Env amendment that also edits class, shell or obligations; a header change other than the recommended Env-column addition; mutation: accept an unnamed Env change, and the named test must fail |
| 3 | check:ci +mutation | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestEnvColumnAdded$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestEnvColumnAdded ' "$out")` | exit 0 and named PASS; fail-first: absent at the base. A `| # | Class | Command | Expect |` table gains an Env column in an approved Env transition; named rows take the new value, unnamed rows an empty cell; a non-empty Env on an unnamed row refuses; mutation: allow a non-empty Env on an unnamed row, and the named test must fail |
| 4 | check:ci | `(cd statusgen && grep -q '^func TestEnvOnlyTransition(' envtransition_test.go && out=$(mktemp) && trap 'rm -f "$out"' 0 && for t in TestAcceptanceTransition TestTransitionExecution TestTransitionCISkip TestTransitionRootPaths TestSnapshotApprovalContext TestTransitionRelativeBrief; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)` | exit 0; each existing transition test is run alone and prints its own named PASS; Command, Expect, Command+Expect and PlainCommand transitions are unchanged |
| 5 | check | `git merge-base --is-ancestor e7a80bf61bff20d655b99902293ff85128076466 HEAD && git diff --exit-code 679fd8db469442dcf4b515015e35214b41caaae5 e7a80bf61bff20d655b99902293ff85128076466 -- statusgen/acceptancetransition_test.go` | exit 0; the delivery did not edit the existing transition tests, so row 4's tests held the rules already in force then; later edits on main are outside this row |
| 6 | check:ci +dereference | `(for f in docs/protected-paths.md plugins/assay/skills/verify-desk/SKILL.md; do if ! grep -q -- ':Env' "$f"; then exit 1; fi; done)` | exit 0; fail-first: neither file names the `:Env` token at the base. Both document the Env column token |
| 7 | check:ci | `grep -q -- ':Env' .cursor/skills/verify-desk/SKILL.md && cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | exit 0; no Cursor-mirror drift |
| 8 | check:ci | `(grep -q '^func TestEnvOnlyTransition(' statusgen/envtransition_test.go && out=$(mktemp) && trap 'rm -f "$out"' 0 && statusgen --root . --consumers --brief verifyrun-services/04 --delivery e7a80bf61bff20d655b99902293ff85128076466 --base 679fd8db469442dcf4b515015e35214b41caaae5 > "$out" && grep -F 'summary: 4 corroborated, 0 disproved, 0 unchecked,' "$out")` | exit 0 and the printed summary `4 corroborated, 0 disproved, 0 unchecked`; every declared site or follow-up reference corroborates; completeness is not proved |
| 9 | check | `(grep -Fx 'ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7427432669"' docs/streams/verifyrun-services/brief-04-admit-an-env-only-acceptance-transition.md && m=e7a80bf61bff20d655b99902293ff85128076466 && git merge-base --is-ancestor "$m" HEAD && base=$(git merge-base "$m^1" "$m^2") && d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && trap 'rm -rf "$d"' 0 && git clone --quiet --shared --no-checkout . "$d/src" && git -C "$d/src" checkout --quiet --detach "$m^2" && git -C "$d/src" update-ref refs/remotes/origin/main "$m^1" && statusgen --root "$d/src" --lint --diff-base "$base" > "$d/log" 2>&1 && grep -E '^diff-lint: [0-9]+ base-side problem[(]s[)] demoted to NOTICE, 0 diff-introduced problem[(]s[)]$' "$d/log" && grep -F 'diff-lint: notice-ratchet: 0 new actionable notice(s)' "$d/log")` | exit 0 and `0 diff-introduced problem(s)` when the lint of the delivered branch is replayed |

Pre-mortem (threat model):
- A transition quietly gives a row a service tag the human did not approve. Rows 1 and 2
  catch it (named-only; unnamed rewrite mutation).
- An Env change rides along with a Command change. Row 2 catches it.
- Adding the column smuggles a non-empty Env onto other rows. Row 3 catches it.
- Existing transition behaviour drifts. Rows 4 and 5 catch it.

The implementation must create the exact named tests. An empty go-test match is not a PASS.

## Evidence

<!-- Independent verifier appends one row per Verify command after implementation. -->

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestEnvOnlyTransition$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestEnvOnlyTransition ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 red rc=1 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000001.log |
| 2 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestEnvTransitionRefusals$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestEnvTransitionRefusals ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 red rc=1 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000002.log |
| 3 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && go test -run '^TestEnvColumnAdded$' -count=1 -v . > "$out" 2>&1 && grep -q -- '--- PASS: TestEnvColumnAdded ' "$out")` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 red rc=1 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000003.log |
| 4 | `(cd statusgen && out=$(mktemp) && trap 'rm -f "$out"' 0 && for t in TestAcceptanceTransition TestTransitionExecution TestTransitionCISkip TestTransitionRootPaths TestSnapshotApprovalContext TestTransitionRelativeBrief; do if ! go test -run "^$t\$" -count=1 -v . > "$out" 2>&1; then exit 1; fi; if ! grep -q -- "--- PASS: $t " "$out"; then exit 1; fi; done)` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 green rc=0 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000004.log |
| 5 | `git diff --exit-code $(git merge-base refs/remotes/origin/main HEAD) -- statusgen/acceptancetransition_test.go` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 green rc=0 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000005.log |
| 6 | `(for f in docs/protected-paths.md plugins/assay/skills/verify-desk/SKILL.md; do if ! grep -q -- ':Env' "$f"; then exit 1; fi; done)` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 red rc=1 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 log=row-000006.log |
| 7 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:98da5fa0f615 | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 green rc=0 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:28d89ee7b28cf3d6d2901f8ea6dce98c99c1dc6afc3bf60908dc6012678dd229 log=row-000007.log |
| 8 | `statusgen --consumers --brief verifyrun-services/04 --base $(git merge-base origin/main HEAD)` | fail exit=2 sandbox=container-netns | sha256:29323740704f | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 red rc=2 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:e55eafc823abbca6d3fc5d1a6ea0ee55dee42ec76a0d91d1c849252d66cb2dad log=row-000008.log |
| 9 | `statusgen --root . --lint --diff-base $(git merge-base refs/remotes/origin/main HEAD)` | fail exit=5 sandbox=container-netns | sha256:6fc051870aad | 2026-12-18 | assay-verifier-app[bot] @ 772b0027af4c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=679fd8db4694 red rc=5 · head=772b0027af4c · delivering=e7a80bf61bff output=sha256:c242eea9134977706e120f6bc2ce9b524cf464bb2e25657b750f4ae8ad611d7e log=row-000009.log |
Tree-Digest: sha256:8d0d2c6ef414504c4a377828893c058a021105f4f1e02fd8e0edb86bd7cf9fdb
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9178 run=1c5727a0b1ab571c081a3ce7bec94bbd1bcc146bc071145b2d22d529195a888e source=772b0027af4c19f42b9bb5f2458ca2ecfdb5578f brief=docs/streams/verifyrun-services/brief-04-admit-an-env-only-acceptance-transition.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1c5727a0b1ab571c081a3ce7bec94bbd1bcc146bc071145b2d22d529195a888e source=772b0027af4c19f42b9bb5f2458ca2ecfdb5578f tree=sha256:8d0d2c6ef414504c4a377828893c058a021105f4f1e02fd8e0edb86bd7cf9fdb witness=sha256:7103976e3c5ed9fc4c9a5a00f80cc02d5518618270df97f3a32d24c73a645ff1 opened=2026-12-18T16:14:33Z closed=2026-12-18T16:35:59Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Runner: assay-verifier-app[bot], model claude-opus-5-5, admitted tier strong; a fresh non-implementer context. Observed source: merged main 772b0027af4c19f42b9bb5f2458ca2ecfdb5578f, detached. Admission: medici-finance/assay#9178, run 1c5727a0b1ab571c081a3ce7bec94bbd1bcc146bc071145b2d22d529195a888e; `deskdispatch --check-verifier` exited 0 before the rows and again after this Evidence edit.

Delivery: the work landed in the merge of medici-finance/assay#8559 (e7a80bf61bff20d655b99902293ff85128076466, first parent 679fd8db469442dcf4b515015e35214b41caaae5). The fail-first base is that first parent.

Runner class: local container, `--network none --read-only`, started by digest from the pinned verify-runner image sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5. The darwin host has no `unshare --net`, so all nine rows ran in one closed admission bracket with `--fail-first --delivering-commit e7a80bf61bff20d655b99902293ff85128076466`. The open step took a fresh module cache, a history pack and a git-history directory. `statusgen verifyrun --bracket-digest` on the closed witness reported `verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`. With `--credit --source 772b0027af4c19f42b9bb5f2458ca2ecfdb5578f` it reported `credit=could-not-check`, because the witness file sat outside a git work tree before landing.

Row accounting, 9 rows, as `statusgen verifyrun --check` grades this witness: 7 pass (4 pass fail-first, 3 pass non-discriminating), 2 fail, 0 could-not-run. Per docs/brief-rules.md §37 the witness grade binds. The basis given for each row is context and does not change its grade.

- Rows 1, 2, 3 and 6 pass. Each was red at the base 679fd8db4694 and green at head. The named tests TestEnvOnlyTransition, TestEnvTransitionRefusals and TestEnvColumnAdded are absent at the base, and neither doc names the `:Env` token there.
- Rows 4 and 7 pass, non-discriminating (green at base). The witness passes both, green at the base 679fd8db4694 (rc=0) and green at head. Basis: the brief's risk line carries `sensitive-data: yes`, so every row owes a fail-first witness. Row 4 re-runs the existing transition tests and row 7 checks Cursor-mirror drift. Each passes with or without the delivered change, so neither row discriminates the delivery. The code is not shown wrong.
- Row 5 passes, non-discriminating (green at base). The witness passes it, green at the base (rc=0) and green at head. Basis: check-definition. Its Expect scopes it "pre-merge, on the implementation branch". On merged main, `git merge-base refs/remotes/origin/main HEAD` is HEAD itself, so the diff is empty by construction. A supplemental reading of the delivery diff from 679fd8db4694 to e7a80bf61bff lists no change to statusgen/acceptancetransition_test.go. That reading is only a diagnostic.
- Row 8 fails: the witness records `fail exit=2` at head, red at the base (rc=2). Basis: exit 2 is the consumers gate's COULD-NOT-CHECK refusal class (medici-finance/assay#6099). The base log shows two causes. The first is environment: the container row HOME holds no roster, so the configuration is refused. The second is check-definition: the tool reports that the brief "is not in the diff against" the base, because on merged main the row's `git merge-base origin/main HEAD` names HEAD. The tool itself names the merged form (`--delivery <full-sha> --base <its first parent>`). The witness keeps only a digest of the head output, so the head reason is read from the base log and the identical exit.
- Row 9 fails: the witness records `fail exit=5` at head, red at the base (rc=5). Basis: pre-merge scope and check-definition, because its Expect scopes it "pre-merge, on the implementation branch" and its diff base is HEAD on merged main. Environment adds a further cause: the base log shows `LINT: REFUSED configuration; trust-dependent checks could-not-check` with no roster in the container row HOME, because this bracket took no roster copy. Brief rule 51 lint credit comes only from a pinned tool witness, and none is claimed here.

Risk-bearing values. Enumeration over the delivery diff from 679fd8db4694 to e7a80bf61bff in statusgen/acceptancetransition.go and docs/protected-paths.md found four literals. Nothing here is irreversible: every value can be reverted by an edit and a release. The sensitive-data risk is which credential a row receives through its Env cell.

- RISK-VALUE: DERIVED — envApproval = "Env" @ statusgen/acceptancetransition.go:840 — it must equal the header name the Verify compiler reads as the Env column (the `case "env":` arm at statusgen/briefdoc/verification.go:741) and the token the brief's ground rules fix (`rows=<id>:Env`). docs/protected-paths.md:492 documents the same token.
- RISK-VALUE: DERIVED — envColumnIndex header literal "env", case-folded, @ statusgen/acceptancetransition.go:857 — it matches the compiler's own lower-cased header match at statusgen/briefdoc/verification.go:741. A repeated Env header returns -1 and fails closed.
- RISK-VALUE: DERIVED — envColumnAdded width bound `len(after) != len(before)+1` @ statusgen/acceptancetransition.go:874 — exactly one added column is the only layout change that D7 option (a) admits (medici-finance/assay#8271), and any other width refuses.
- The separator cell "---" @ statusgen/acceptancetransition.go:915 is table formatting only and ranks last. It needs no derivation.

Gate: this brief is `gate: human`. Even on a full pass, a model could not sign it off.

**VERIFY: FAIL** — rows 8 and 9 fail (exit 2 and exit 5, red at base 679fd8db4694; basis: pre-merge-scoped command forms on merged main and no roster in the container row HOME); rows 1, 2, 3 and 6 pass fail-first; rows 4, 5 and 7 pass, non-discriminating (green at base and at head under `sensitive-data: yes`); 7 pass, 2 fail, 0 could-not-run of 9

## Review

Security review owes: the approval-name binding of `Env`, the single-column rule, the
layout check, and the no-new-credit rule.
