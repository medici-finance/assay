---
brief: assay:assay:statusgen:40
title: Chain approved acceptance transitions, and let one approval correct a row's Command and Expect
why: "A protected Verify table can take only one approved change after delivery, and an approved row may change its Command or its Expect but not both. A table amended twice, or a row whose check needs both cells corrected, has no route to acceptance, so its brief cannot be verified."
wave: 1
depends: []
unblocks: ["desk-containers/17", "statusgen/36"]
effort: M
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: "It relaxes a verification control that every adopter's protected tables rely on: after this lands, a delivered table may carry more than one approved change and one approved row may change both of its cells. A defect here would credit a row against text no human approved. The driver confirms the open questions below before work starts, and accepts the change at done."
decision-trigger: start
decision-issue: 6064
ruling: "https://github.com/medici-finance/assay/issues/6064#issuecomment-6810709991"
design: DR-transition-chain
issues: [6064, 5211]
schema: brief-v3
withdrawn-date: "2026-12-25"
superseded-by: []
withdrawn-reason: "In the rebuilt statusgen (medici-finance/assay#9769) each change of a check is one record with its own approval, so there is no transition file left to chain; the ruling behind DR-transition-chain, any number of changes and each one approved, stands and is met that way."
version: 2
authored: 2026-11-10 by worker-desk (authoring for #6064)
sources:
  - "the driver's own comment https://github.com/medici-finance/assay/issues/5211#issuecomment-6771619511 (2026-11-10): option B, approved transitions may chain and one row may correct Command and Expect together; a relaxation of a verification control, so its own brief and a security review"
  - "docs/streams/decisions/DR-transition-chain.md — the design-decision record for the driver's answers to Q1 to Q3"
  - "#6064 — the scoping issue filed for that ruling: what refuses today, what the change needs, refusals that must stay"
  - "#5684 and docs/proposals/statusgen-36-acceptance/README.md — the held statusgen/36 correction; its 'Successor-chain support needed in the resolver' invariants and order-of-work step 1"
  - "#3470 — the original command-only transition; its Expect-only follow-up in the same owner"
  - docs/protected-paths.md (§Explicit human-approved acceptance transitions)
  - docs/contracts.md (R-original-table-closure)
  - "docs/streams/desktools-v2/brief-81-run-acceptance-transition-rows-inside-a-closed-container-netns-bracket.md — reads the same plan output; coordination only"
  - "docs/streams/statusgen/brief-37-content-bound-witness-schema-v2-writers.md — its I-2 slice re-routes the transition audit; coordination only"
  - "freshness-checked 2026-11-10 @ 7cbf8a06b330e9f2313fbe6ee187865ba3470c4e (origin/main)"
exec-tier: strong
exec-tier-why: "It changes an approval-bound security control: the chain walk, the per-link payload binding and the effective-table merge each need adversarial review, and a mistake credits unapproved acceptance."
domain: complicated
outcome: none
consumers:
  - "statusgen/acceptancetransition.go, statusgen/protectedclosure.go, statusgen/verifyrun.go (the `--acceptance-record` descriptor check only): follow-up statusgen/40"
  - "statusgen/transitionchain_test.go and statusgen/transitionchain-mutations.json (new files): follow-up statusgen/40"
  - "statusgen/acceptance-mutations.json: follow-up statusgen/40 (anchor text only; every existing mutant name is kept, see Verify row 12)"
  - "statusgen/git-launches.json: follow-up statusgen/40 (shared resolver read inventory; native-call ceilings stay unchanged)"
  - "docs/protected-paths.md (§Explicit human-approved acceptance transitions) and docs/contracts.md (R-original-table-closure): follow-up statusgen/40"
  - "plugins/assay/skills/verify-desk/SKILL.md (the `--acceptance-record` paragraph), .cursor/skills/verify-desk/SKILL.md and .cursor/assay-managed.json (the generated Cursor mirror): follow-up statusgen/40"
  - "desk-containers/17 (delivered at v1, amended to v2 and v3 after delivery): out-of-scope (its table and Evidence are not edited; once this ships and is pinned, the driver approves its v2 and v3 links and verify-desk re-verifies it)"
  - "the held statusgen/36 version-3 correction: out-of-scope (that proposal's steps 2 to 5 stay with it; this brief is its step 1)"
  - "row retirement, class changes, shell changes, row add/delete/renumber, supplemental-row promotion and table-layout migration: out-of-scope (stay refused)"
files:
    - statusgen/acceptancetransition.go
    - statusgen/protectedclosure.go
    - statusgen/verifyrun.go
    - statusgen/transitionchain_test.go
    - statusgen/transitionchain-mutations.json
    - statusgen/acceptance-mutations.json
    - statusgen/git-launches.json
    - docs/protected-paths.md
    - docs/contracts.md
    - plugins/assay/skills/verify-desk/SKILL.md
    - .cursor/skills/verify-desk/SKILL.md
    - .cursor/assay-managed.json
checks:
  - id: "1"
    class: ci
    tags: [flow]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r1.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestTransitionChain$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestTransitionChain '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base, so the grep fails. A two-link chain record over the desk-containers/17-shaped fixture (link 1 Command-only on five rows, link 2 `Command+Expect` on a `check` row and a prose `gate:model` row) is credited: the effective table holds link 1''s Commands and link 2''s two rewritten rows, `revisions` names the last link per row, and `Acceptance-Changes:` reads `1=Command,2=Command,3=Command,4=Command,5=Command+Expect,6=Command,7=Command+Expect`; over the statusgen/36-shaped fixture, a v1 first link plus a chain link is credited, row 15''s link-1 correction keeps its credit, and row 12, whose Command link 1 changed, is changed again at link 2 and credited: `revisions` names link 2''s amendment for row 12, and `Acceptance-Changes:` gives row 12''s net change against the original delivered row'
  - id: "2"
    class: ci
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r2.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestTransitionCombinedColumns$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestTransitionCombinedColumns '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. A one-link chain record approving `Command+Expect` on one row is credited with both cells rewritten. The same table under a one-line record still refuses with "only command-only or Expect-only original-row changes are supported". Naming that row `Command` alone, or `Expect` alone, refuses; a class change, a shell change, an added row and a supplemental row each refuse inside a chain link'
  - id: "3"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r3.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestChainRefusesForgedApproval$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestChainRefusesForgedApproval '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. Threat: forged approval. For link 2 of a valid chain, each of these refuses with `acceptance transition: link 2: ` and the chain gets no credit: the payload posted by a bot account (a desk drafting it), by an unmapped login, an edited comment, a comment on an issue without the brief''s marker, a comment on another repository''s issue, and a payload differing in any one field; with the forge unreachable the result is could-not-check naming link 2'
  - id: "4"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r4.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestChainRefusesReplayedApproval$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestChainRefusesReplayedApproval '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. Threats: replayed approval and approval naming the wrong table. Each refuses naming the link: link 1''s approval cited for link 2; one URL cited by two links (refused before any forge read); an approval of the same link but another amendment; an approval whose `predecessor=` names another commit; another brief''s approval; a v1 approval cited for link 2'
  - id: "5"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r5.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestChainRefusesSkippedLink$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestChainRefusesSkippedLink '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. Threats: skipped link and unapproved edit. Each refuses before any approval read: a record naming only links 1 and 3 of three Verify edits (`link 2 missing at <12-hex>`); an unapproved first-parent Verify edit between two approved links; one after the final link; a `version:` bump with no link; a link whose version rises by two; a two-parent amendment whose merge base carries a different table'
  - id: "6"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r6.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestChainRefusesReorderedChain$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestChainRefusesReorderedChain '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. Threat: reordered chain. Each refuses before any approval read, naming the link: link lines out of order; link numbers in order but amendments swapped; a link amendment that is not a first-parent descendant of the previous one; a branch commit (not on the first-parent chain) as an amendment; a record mixing one-line and chain markers'
  - id: "7"
    class: ci
    tags: [mutation]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r7.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestChainRefusesEditAfterApproval$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestChainRefusesEditAfterApproval '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. Threat: table edited after approval. Each refuses: a current Verify that differs from the final link''s amendment by one byte; a link amendment that changes Evidence; current Evidence that drops delivered history; an unnamed Command change at a link (`link <k>: ` and the row ID); a row changed at link 1 and changed again at link 2 without being named at link 2 (`link 2: ` and the row ID); an unnamed Expect drift is not credited as approved and the row keeps its prior Expect'
  - id: "8"
    class: ci
    tags: [flow, dereference]
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; out=$(mktemp "${TMPDIR:-/tmp}/sg40-r8.XXXXXX") && GOWORK=off go test -count=1 -v -run ''^TestChainExecution$'' . > "$out" 2>&1 && grep -F -- ''--- PASS: TestChainExecution '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and named PASS; fail-first: absent at the base. `verifyrun --acceptance-record` with a two-link descriptor and the fake forge runs the effective table, not the current one, and writes one `Acceptance-Changes:` line; a descriptor with an extra or reordered line refuses with the descriptor message; the lint audit refuses a witness made after link 1 but before link 2, and prints one `reading approval` line per link'
  - id: "9"
    class: ci
    run: '(cd statusgen && out=; trap ''test -n "$out" && rm -f "$out"'' EXIT; if ! out=$(mktemp "${TMPDIR:-/tmp}/sg40-r9.XXXXXX"); then exit 1; fi; for t in TestTransitionV1Unchanged TestAcceptanceTransition TestTransitionExecution TestTransitionCISkip TestTransitionContext TestContextExecution TestProtectedRecordRun TestProtectedRecordRefusal TestProtectedRecordCredit TestExpectOnlyTransition TestExpectTransitionExecution TestExpectTransitionRefusals TestExpectScopeExecution TestTransitionDeliveredPlaceholder TestTransitionRootPaths TestSnapshotApprovalContext TestSnapshotOriginFailures TestSnapshotInjectedOrigin TestSnapshotRewriteFallback TestAuthorityNeutralIncludes TestGlobalIncludeApproval; do if ! GOWORK=off go test -count=1 -v -run "^$t\$" . > "$out" 2>&1; then exit 1; fi; if ! grep -q -F -- "--- PASS: $t " "$out"; then exit 1; fi; done)'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each of the 21 tests is run alone and prints its own named PASS; fail-first: `TestTransitionV1Unchanged` (planned) is absent at the base. It asserts that one-line records over the desk-containers/17-shaped fixture still get today''s three refusals, one per candidate amendment, with today''s exact text; the 20 existing transition and approval-reader tests are unchanged and still pass, so the reader the Ground rules protect is part of acceptance'
  - id: "10"
    class: ci
    tags: [mutation]
    run: 'd=; trap ''test -n "$d" && rm -rf "$d"'' EXIT; d=$(mktemp -d "${TMPDIR:-/tmp}/sg40-muhar.XXXXXX") && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && for m in transitionchain-mutations.json acceptance-mutations.json; do if ! (cd statusgen && "$d/muhar" -spec "$m" -j 4 > "$d/out" 2>&1); then exit 1; fi; tail -1 "$d/out"; if ! grep -qE ''^Totals: [1-9][0-9]* caught, 0 NOT CAUGHT, 0 could-not-mutate'' "$d/out"; then exit 1; fi; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'for both manifests the last line reads `Totals: <n> caught, 0 NOT CAUGHT, 0 could-not-mutate`; fail-first: the new manifest is absent at the base, so muhar fails there. The control and every Task 7 mutant are caught, and every existing transition mutant is still caught'
  - id: "11"
    class: ci
    run: 'grep -q -F -- ''Approve acceptance-transition v2'' docs/protected-paths.md && grep -q -F -- ''Acceptance-Transition: link='' docs/protected-paths.md && grep -q -F -- ''Acceptance-Transition: link='' plugins/assay/skills/verify-desk/SKILL.md && ! awk ''BEGIN { RS = "\001" } /Chained[[:space:]]+transitions/ { f = 1 } END { exit !f }'' docs/protected-paths.md && ! awk ''BEGIN { RS = "\001" } /combined[[:space:]]+command-and-Expect[[:space:]]+changes/ { f = 1 } END { exit !f }'' docs/protected-paths.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'fail-first: at the base neither file names the chain form and protected-paths still lists both limits as unsupported, so the row exits 1 there. The two negative checks read the whole file as one record and match any run of whitespace, line breaks included, between the words, so a phrase wrapped across a line still counts as present'
  - id: "12"
    class: host
    run: b=$(git merge-base refs/remotes/origin/main HEAD) && git diff --exit-code "$b" -- statusgen/acceptancetransition_test.go statusgen/expecttransition_test.go statusgen/protectedrecord_test.go statusgen/transitioncontext_test.go statusgen/transitionhistory_test.go && d=$(mktemp -d "${TMPDIR:-/tmp}/sg40-r12.XXXXXX") && git show "$b:statusgen/acceptance-mutations.json" > "$d/base" && grep -F '"name":' "$d/base" > "$d/a" && grep -F '"name":' statusgen/acceptance-mutations.json > "$d/b" && sort -o "$d/a" "$d/a" && sort -o "$d/b" "$d/b" && test -z "$(comm -23 "$d/a" "$d/b")"; rc=$?; rm -rf "$d"; exit $rc
    text: 'pre-merge, on the implementation branch: exit 0; the five existing transition test files are not edited, so row 9 tests today''s rules, and every mutant name in the existing manifest at the base is still present'
  - id: "13"
    class: ci
    run: cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no Cursor-mirror drift after the verify-desk edit
  - id: "14"
    class: host
    run: statusgen --root . --consumers --brief statusgen/40 --base $(git merge-base refs/remotes/origin/main HEAD)
    text: 'pre-merge, on the implementation branch: exit 0; the declared implementation sites corroborate; out-of-scope judgments stay UNCHECKED and reviewer-owned'
  - id: "15"
    class: host
    run: statusgen --root . --lint --diff-base $(git merge-base refs/remotes/origin/main HEAD)
    text: 'pre-merge, on the implementation branch: exit 0; it reports `0 diff-introduced problem(s)` and promotes no notice to PROBLEM'
---

# Brief 40 — Chain approved acceptance transitions, and let one approval correct a row's Command and Expect

> **Withdrawn 2026-12-25.** In the rebuilt statusgen (medici-finance/assay#9769) each change of a
> check is one record with its own approval, so there is no transition file left to chain; the
> ruling behind DR-transition-chain, any number of changes and each one approved, stands and is
> met that way. Not executable.
>
> The question to the driver was: may the briefs whose subject the rebuilt statusgen no longer has
> be withdrawn? The driver's merge of the change that adds this note is the decision. Evidence and
> stamps below stay as they are.

## Context

files: statusgen/acceptancetransition.go, statusgen/protectedclosure.go, statusgen/verifyrun.go (descriptor check only), statusgen/transitionchain_test.go (new), statusgen/transitionchain-mutations.json (new), statusgen/acceptance-mutations.json (anchor text only), statusgen/git-launches.json (shared resolver read inventory; ceilings unchanged), docs/protected-paths.md, docs/contracts.md (the R-original-table-closure row only), plugins/assay/skills/verify-desk/SKILL.md, .cursor/skills/verify-desk/SKILL.md (generated mirror), .cursor/assay-managed.json (generated mirror digest)

facts:
- The resolver is `acceptanceTransition` (`statusgen/acceptancetransition.go:44`). Its only production caller is the protected plan (`statusgen/protectedclosure.go:195`; the one test caller is `statusgen/transitioncontext_test.go:114`), which feeds both `verifyrun --acceptance-record` and the lint audit. It requires exactly one literal `Acceptance-Transition: amendment=<sha> approval=<url>` marker (`:46`-`:53`).
- One link only. The amendment must be on `rev-list --first-parent HEAD ^delivery` (`:70`), its first parent's Verify must equal the delivered Verify (`:78`, "acceptance changed between delivery and amendment"), and the current Verify must equal the amendment's (`:92`, "current Verify differs from the approved amendment"). The version must be the delivered version plus one, and current must equal the amendment's (`:159`, `:163`).
- One column only. Per original row: an Expect-only change is a candidate (`:116`); a Command change needs one unambiguous code span with identical surrounding context (`:128`); a change to both refuses with "only command-only or Expect-only original-row changes are supported" (`:135`). Supplemental rows, row add/delete/renumber and class changes refuse.
- The approval is a non-bot, roster-mapped human's unedited comment on a same-repository issue carrying `<!-- acceptance-transition: <brief path> -->`, read through `resolveRulingOn` with `--acceptance-forge` (`:252`-`:264`). Its body must be exactly `Approve acceptance-transition v1` then `repo=`, `brief=`, `delivery=`, `base=`, `original=`, `amendment=`, `rows=` (`:250`), CRLF normalised. Every changed Command row must be named (`:279`). Unnamed Expect drift keeps its original obligation (`:289`).
- The result is the original table with only the approved columns rewritten, plus a `revisions` map (row ID to amendment, `:358`). Every original row needs a fresh witness at or after the amendment (`:201`). `acceptanceChanges` emits `ID=Command` or `ID=Expect` (`protectedclosure.go:388`); verifyrun prints it as `Acceptance-Changes:` (`verifyrun.go:2791`).
- `acceptanceRecordKind` accepts exactly one Verification-Table line, optionally followed by one Acceptance-Transition line (`protectedclosure.go:268`-`:276`). Forge-enabled lint prints `acceptance transition: reading approval <url>` once per approval read (`acceptancetransition.go:254`; docs/brief-rules.md rule 51).
- docs/protected-paths.md (its last paragraph) lists "Chained transitions" and "combined command-and-Expect changes in one row" as unsupported.
- First consumer, desk-containers/17. It was delivered at version 1 (delivery ea4d3339cc4b, base 40523f81d6a0, original 716a74574ffe). Its first-parent chain then carries two Verify edits, both merges, with no other Verify edit between them. The #5209 merge (ba57f6e07329) made version 2: rows 1, 2, 3, 4 and 6 are Command-only edits, one code span each, same context, so they fit today's column rule. The #5255 merge (e5b9e7ad95fe) made version 3: row 5 (`check`) and row 7 (`gate:model +flow +dereference`, a prose hand-run Command) each change their Expect, and their Command goes from 3 code spans to 1 and from 3 to 10, so neither fits the one-span rule; their class is unchanged. The verifier's probe got the three single-link refusals above, one per candidate amendment. Its 2026-11-10 hand run met all 10 rows.
- Second consumer, statusgen/36. It has one approved link, #5689 (amendment 37872cfb9961, rows 12 and 15, a v1 payload). Its held version-3 correction cannot land until a second link is supported (`docs/proposals/statusgen-36-acceptance/README.md` §"Successor-chain support needed in the resolver"; order of work, step 1).

Design-fit: The plan for this control is already written: the held statusgen/36 proposal names "successor-chain support in the shared resolver, reviewed" as step 1 and lists its minimum invariants. **This brief builds on** today's single-link resolver (the #3470 command transitions and the Expect-only follow-up in the same owner). It extends that one function and the one protected plan, adding no second resolver, verb or flag. **It folds in** step 1 of the held statusgen/36 proposal: it adopts that proposal's invariants, except that ruling B supersedes the invariant "allow only one corrected column per approved row". **It replaces** nothing. A record in today's one-line form keeps today's rules exactly, so every existing record and test keeps its verdict.

Sequencing against open work:
- statusgen/37's I-2 slice will route the protected closure and transition audit through admitted delivery inputs, and its Task says to keep command-only amendment limits. This brief amends that sentence (statusgen/37 version 3) so the limits it keeps are the ones defined here, and records the order as an ordering feather on statusgen/37: a notice, not a hold.
- desktools-v2/81 writes the planned transition table into a container receipt. This brief keeps the output shape that brief reads: one effective table, a `revisions` map and an `Acceptance-Changes:` value. Whichever lands second adapts the descriptor check and the one new `Command+Expect` token. That is a coordination point, not an edge.

design-fit:
  owner: statusgen/acceptancetransition.go (acceptanceTransition), consumed through statusgen/protectedclosure.go
  contract: none — no S- row owns acceptance transitions; R-original-table-closure is amended in place
  retires: ["the docs/protected-paths.md 'unsupported' entries for chained transitions and combined command-and-Expect changes", "'only command-only or Expect-only original-row changes are supported' for chain (v2) records; it stays for one-line (v1) records"]
  weight: "verbs 0, flags 0; refusals +6 to +8 (per-link chain refusals, each naming the link); rule-text lines about +25 in docs/protected-paths.md and +4 in verify-desk"
  why-add: "The chain checks must live in the one resolver every consumer already reads; anything outside it would be a second evaluator. Removal considered: re-derive the table at a new delivery instead of chaining, which the #5211 ruling chose against for these tables."

single-point-of-failure: the chain walk. If the resolver missed one first-parent commit that changed the Verify table, that unapproved edit would ride into the effective table under the next link's approval. The walk enumerates every first-parent Verify change from delivery to HEAD and requires each to be exactly one link's amendment, in order (Verify row 5; mutant in row 10).

## Human decision

What is decided: how far the driver's ruling to let approved acceptance changes chain and to let one approved row correct both its Command and its Expect reaches, on the points the ruling left open.

Today a delivered protected Verify table may take one approved change, and an approved row may change one cell. The ruling lifts both limits. Three points are still open.

Q1. How wide a combined correction may be. Today a Command change must keep one code span and its surrounding text. The first table waiting on this change needs two rows whose Command cells are rewritten whole (one from three code spans to one, one prose hand-run step from three to ten) while their Expect also changes.
1. **Recommended:** a row approved for both cells may replace its whole Command cell. Its row ID, order, class and shell stay fixed, and the approval names that row with the token `Command+Expect`. A row approved for Command alone keeps today's one-span rule.
2. Keep the one-span rule for combined rows too. The first waiting table's two rows still refuse, and that brief must be re-derived at a new delivery instead.

Q2. Whether an approval already given in today's one-link format can serve as the first link of a chain. One table has such an approval and needs a second link.
1. **Recommended:** yes. The first link may cite an existing one-link approval. It is judged under today's one-link rules, with no combined cells, and every later link uses the new chain format.
2. No. Every link of every chain needs a new approval in the chain format, so that existing approval is requested again.

Q3. Whether a chain has a maximum length.
1. **Recommended:** no cap. Each link needs its own human approval, which already bounds it.
2. A fixed cap, which makes a longer chain re-derive at a new delivery.

Default if no answer: none — blocks until answered

Silence cannot settle this: Q1's recommended answer goes past the letter of the ruling, and Q1's alternative fails the first table waiting on it. Before `in-progress` (rule 48), the driver approves a design-decision record that records the answer to each question.

**Ruling (2026-11-11): option 1.** The driver bound option 1 for Q1, Q2 and Q3 to statusgen/40 in [DR-transition-chain](../decisions/DR-transition-chain.md).

Answered 2026-11-10 by the driver, each from the driver's own account, each choosing option 1 (the recommended option; the comments call it "A"). The record is [DR-transition-chain](../decisions/DR-transition-chain.md), cited by `design:` above; the driver approved it on #6064: https://github.com/medici-finance/assay/issues/6064#issuecomment-6773695768
- Q1: option 1, a `Command+Expect` row may replace its whole Command cell with row ID, order, class and shell fixed: https://github.com/medici-finance/assay/issues/6064#issuecomment-6773099410
- Q2: option 1, a one-link approval may serve as link 1, judged under the one-link rules with no combined cells: https://github.com/medici-finance/assay/issues/6064#issuecomment-6773126747
- Q3: option 1, no chain-length cap, each link with its own human approval: https://github.com/medici-finance/assay/issues/6064#issuecomment-6773147331

These answers do not stand in for the driver's acceptance at done; `gate: human` stays. The chain format, the per-link binding and the refusals in Task are design and are not open. Nothing here decides row retirement, class changes, table-layout migration, or the held statusgen/36 proposal's reuse questions. Those stay unsupported or with their owners.

## Ground rules

Normal worker admission, one isolated worktree, one draft PR. The Context `files:` list is the whole scope: no other statusgen file, and nothing under tools/desk/. Tests use git fixtures built in a temporary directory and a fake forge client through `transitionClient`. No network, no live forge, no container engine. Do not edit desk-containers/17, statusgen/36 or any other brief's table or Evidence; the fixtures model their shapes. Do not relax the approval reader (`resolveRulingOn`, the issue marker, the github.com origin binding, the non-bot mapped-human rule, the unedited check). Do not relax the Evidence preservation, the version-increment rule or the fresh-witness audit. Keep every one-line (v1) record verdict byte-for-byte. The implementation PR changes a verification control: it takes the security lane and needs `Security-Review: pass` before ready. Stop at implemented.

## Task

1. **Record forms.** Keep the one-line form `Acceptance-Transition: amendment=<sha> approval=<url>` and its v1 rules unchanged. Add the chain form: one line per link, `Acceptance-Transition: link=<k> amendment=<sha> approval=<url>`, with k = 1..n, contiguous and in table order of lines. A record never mixes the two forms. `acceptanceRecordKind` accepts one Verification-Table line followed by either one one-line marker or n ≥ 1 chain lines, and nothing else. A malformed, duplicated, gapped or out-of-order link line, or a URL cited by two links, refuses before any git or forge read.
2. **Chain walk.** Set link 0's amendment to the delivery. For each link k: its amendment is on `rev-list --first-parent HEAD ^<link k-1 amendment>`; its first parent's Verify equals link k-1's Verify; a two-parent amendment has a unique merge base whose Verify equals link k-1's Verify; its version is exactly link k-1's plus one; it does not change Evidence, and delivered Evidence history is preserved (the #4563 placeholder exception unchanged). Enumerate every first-parent commit from the delivery to HEAD that changes the brief's Verify table or `version:`. That set must equal the set of link amendments, so any other such commit is an unapproved edit and refuses. The current Verify and version must equal the final link's.
3. **Per-link columns.** Each link's row rules are today's, applied to link k against link k-1's effective row (link 0 is the original delivered row), never against the original row: Expect-only detection, the one-span context rule and the "complete prior definition" check (today's `reflect.DeepEqual(source, old)` at `statusgen/acceptancetransition.go:137`) all take link k-1's effective row as their source. So a row corrected at link 1 may be corrected again at link 2 when link 2 names it. There is one change for a chain record only. A row whose Command and Expect both change at that link is a candidate for `Command+Expect`, under Q1's recorded answer (recommended: whole-cell Command replacement, with ID, order, class and shell fixed). Class or shell changes, row add/delete/renumber, supplemental amendment or promotion, and table-layout changes stay refused at every link. Command-only and Expect-only rows keep today's rules.
4. **Per-link approval.** A chain link's approval body is exactly:
   ```text
   Approve acceptance-transition v2
   repo=<owner/repo>
   brief=<brief path>
   delivery=<sha>
   base=<sha>
   original=<sha>
   link=<k>
   predecessor=<link k-1 amendment, the delivery for link 1>
   amendment=<sha>
   rows=<id>:<Command|Expect|Command+Expect>,...
   ```
   `rows=` names that link's candidates in table order, each with its exact column token. A changed Command must be named; an Expect-only row may be left out and keeps its prior obligation. Under Q2's recorded answer (recommended: yes), link 1 alone may instead cite an existing v1 approval, judged by today's v1 payload and column rules. The approval reader, issue marker, origin binding and author rules are reused unchanged. Lint prints one `acceptance transition: reading approval <url>` line per link.
5. **Effective table and audit.** Start from the original table. Apply links in order, rewriting only each link's approved columns of each named row; an unnamed Expect drift keeps the prior effective Expect. `revisions` maps each changed row to the last link amendment that named it. `acceptanceChanges` emits `ID=Command`, `ID=Expect` or `ID=Command+Expect` for the net change against the original. Every original row needs a fresh witness at or after the final link's amendment.
6. **Refusal text.** Every chain refusal starts `acceptance transition: link <k>: `, and names the link that is missing, unapproved or wrong. An unapproved Verify edit names its commit as `link <k> missing at <12-hex>`, where k is the position it would take. Structural refusals (Tasks 1 to 3) are returned before any approval read; an unreachable forge is could-not-check naming the link.
7. **Tests and mutants.** Create the named tests in Verify in the new statusgen/transitionchain_test.go, using git fixtures that model desk-containers/17's shape (one Command-only link, then a link with a whole-cell `Command+Expect` change on a `check` row and on a prose `gate:model` row) and statusgen/36's (a v1 first link, then a chain link). Create statusgen/transitionchain-mutations.json with a control (drop the per-link payload binding) and these mutants: skip the unapproved-edit enumeration; drop `predecessor=` from the payload check; accept another link's approval; skip the first-parent order check between links; let a one-line record accept a combined change; check fresh witnesses against link 1 instead of the final link; accept a link-number gap; let one approval URL serve two links; judge each link's rows against the original delivered row instead of link k-1's effective row. Its test selector covers the existing transition tests and the new ones. In statusgen/acceptance-mutations.json, update `old`/`new` anchor text only where the refactor moved it; keep every mutant name.
8. **Docs.** In docs/protected-paths.md, document the chain form, the v2 payload, the per-link rules and refusals, and remove "Chained transitions" and "combined command-and-Expect changes in one row" from the unsupported list; the rest of that list stays. Amend the R-original-table-closure row in docs/contracts.md to name the chain. In verify-desk's `--acceptance-record` paragraph, describe the chain descriptor and that verify-desk drafts each link's payload for the driver but never posts an approval. Regenerate the Cursor mirror.

## Verify

Every behaviour row (1 to 11) fails first: the named tests and the new manifest do not exist at the base, and the base docs still list both limits as unsupported. Rows 12 to 15 are pre-merge guards on the implementation branch. Each refusal row (3 to 7) also requires that structural refusals never reach the approval read: the fake forge client fails the test if it is called.


Pre-mortem (threat model):
- **Forged approval.** A comment that looks like an approval but is not a mapped human's unedited comment on the right issue. A desk that drafts the payload for the driver could post it itself. Row 3 catches each form, and the reader is reused unchanged (Ground rules). The mutant that drops the per-link payload binding (row 10 control) must be caught.
- **Replayed approval.** A real approval reused for a link or table it never named: another link, another amendment, another predecessor, another brief, or one URL for two links. Row 4 catches it, because `link=` and `predecessor=` bind each approval to one position in one chain, and the mutants "drop `predecessor=`", "accept another link's approval" and "one URL serves two links" (row 10) must be caught.
- **Skipped link.** An unapproved Verify or version edit between links, before the first or after the last, ridden in under a later approval. Row 5 catches it; this is the single point of failure, and the mutant "skip the unapproved-edit enumeration" (row 10) must be caught.
- **Reordered chain.** Links in the wrong order, or a link that is not a first-parent descendant of its predecessor, so an approval is judged against the wrong pre-image. Row 6 catches it, with the mutant "skip the first-parent order check between links".
- **Table edited after approval.** The current table, Evidence or an unnamed cell differs from what the final link approved. Row 7 catches it, and row 8 shows execution runs the effective table, not the current text.
- **Stale witness.** A pass recorded against an earlier link's table credited after a later link changed it. Row 8 and the mutant "check fresh witnesses against link 1" catch it.
- **Silent widening of the one-line form.** A change meant for chains loosens today's records. Rows 2, 9 and 12 and the mutant "let a one-line record accept a combined change" catch it.
- **Over-wide combined correction.** A `Command+Expect` row used to change its class, shell or row identity. Row 2 catches it. Whether the whole Command cell may be replaced is Q1, decided by the driver; review checks the implementation follows the recorded answer.
- **Downstream reader drift.** desktools-v2/81 or statusgen/37 reads a plan shape this brief changed. No row; review-only: the effective table, `revisions` map and `Acceptance-Changes:` stay the one output, and the new token is called out in docs (row 11).

The implementation must create the exact named tests. An empty go-test match is not a PASS.

## Unblocks

| Brief | Rows | What it needs from this brief |
|---|---|---|
| desk-containers/17 (first consumer) | 1-7 | Delivered at version 1 and amended to version 2 (Command-only, rows 1 to 4 and 6) and version 3 (`Command+Expect` on rows 5 and 7). Once this ships and is pinned, the driver approves its v2 and v3 links (verify-desk drafts both payloads, never posts them) and verify-desk re-verifies it under a two-link record. |
| statusgen/36 | 12, 23 | Has one approved v1 link (#5689). Its held version-3 correction needs a second link, with the v1 approval kept as link 1 (Q2). This brief is that proposal's step 1; its steps 2 to 5 stay with it. |
| statusgen/37 (coordination, ordering feather) | — | Its I-2 slice re-routes the transition audit. It keeps the limits this brief defines, not today's one-link, one-column limits. |

## Evidence

<!-- Independent postmerge verifier records actual commands, source and outcomes here. -->

### Verification — 2026-11-13 (non-implementer, claude-opus-5-5, tier strong)

Source: merged main 48e6fddbec36 (delivery PR #6235, merge 968f879b2483; delivery head 59951d893960). No first-parent change to the delivered files since that merge.

Verification-Attestation: medici-finance/assay#6451 run=83915834f523adc05f90d98e856291baa87ac220b48fd4d02e972b0e0082214f source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/statusgen/brief-40-chain-approved-acceptance-transitions.md model=claude-opus-5-5 tier=strong

Bracket witness (rows 1-9, 11 and 13; network-off linux/arm64 verify-runner container, fresh read-only module cache, closed admission bracket):

Tree-Digest: sha256:7d04515fc1312b886caf67a8c15a983515f2798b2db96a0d9af223653ad34265
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6451 run=83915834f523adc05f90d98e856291baa87ac220b48fd4d02e972b0e0082214f source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/statusgen/brief-40-chain-approved-acceptance-transitions.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=83915834f523adc05f90d98e856291baa87ac220b48fd4d02e972b0e0082214f source=48e6fddbec36ccf2e2b9e5da720244c450796021 tree=sha256:7d04515fc1312b886caf67a8c15a983515f2798b2db96a0d9af223653ad34265 witness=sha256:be4958ed103ec97a78a20189883ea0bf3420ee86a9e175797b6f34274e8d372a opened=2026-11-13T23:32:17Z closed=2026-11-13T23:35:37Z before=receipt after=check-verifier

Host witness (rows 10, 12, 14 and 15; verifyrun --rows on the host):

Verification-Attestation: medici-finance/assay#6451 run=83915834f523adc05f90d98e856291baa87ac220b48fd4d02e972b0e0082214f source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/statusgen/brief-40-chain-approved-acceptance-transitions.md model=claude-opus-5-5 tier=strong

Rows 1 to 4 and 7 to 9 FAIL in the admitted lane: each exits 1 inside the bracket. The cause is the test fixtures' inheritance of verifyrun's admitted row environment. That environment adds GIT_CONFIG_COUNT and its GIT_CONFIG_KEY/VALUE pairs (statusgen/verifieradmission.go:146). The repository-authority check these tests exercise refuses any injected Git configuration ("could-not-check repository authority: injected Git configuration is unsupported"), and the new chain tests do not build their own Git environment. Reproduced in the same image: TestTransitionChain passes with no GIT_* variables and fails with exactly the admitted set. This is the open class medici-finance/assay#2715 (statusgen instance medici-finance/assay#6298, umbrella medici-finance/assay#6300), so no new issue is filed. Rows 5 and 6 refuse before any approval read, so they never reach that check and pass. The supplemental runs below show the chain behaviour itself passing once the environment is plain.

Row 10 could not run in an admitted lane. It is check:ci, and the host is darwin, which has no unshare --net. In the container the home is mounted read-only and muhar edits sources in place. Its suites also hit the same injected-configuration refusal, so the muhar baseline is red ("HARNESS BROKEN — run discarded").

Rows 12, 14 and 15 are pre-merge rows. On merged main the merge-base is HEAD itself, so their diff is empty. Row 12 still meets its Expect (exit 0, no edits, no dropped mutant name). Row 14 exits 2 with COULD-NOT-CHECK: "assay:assay:statusgen:40 is not in the diff against 48e6fddbec36, so this run carries no evidence about its claims". Row 15 exits 1 on three PROBLEMs, all on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54: "acceptance transition: could-not-check human authority: --acceptance-forge is required"). It reports none on statusgen/40, and the base-vs-diff comparison is unavailable because the base resolves to HEAD.

Two pre-row admission refusals ran no row and are not attempts. The first was a container mount that did not expose the home ("the home lists no Go module roots"). The second was a host PATH without deskdispatch.

Fail-first: the behaviour rows carry a fail-first obligation, and the brief is customer-risk. No fail-first witness was run, because rows 1-4 and 7-10 do not pass under the admitted environment at merged main. The obligation stays open with this failure.


Supplemental observations (no acceptance credit). These ran in the same verify-runner image and module cache, network off, with no GIT_* variables in the environment. They ran on a scratch clone of 48e6fddbec36, or for the pre-merge rows on the delivery head 59951d893960 against its own merge-base 3fb389ef2915.


Risk-bearing values: the risk line is customer: yes, not irreversible. The literals enumerated cover the delivered chain reader in statusgen/acceptancetransition.go and the combined-column emit in statusgen/protectedclosure.go. They are ranked by what a wrong value would let through: an approval credited for a table it never named.

RISK-VALUE: DERIVED — v2 approval payload prefix = "Approve acceptance-transition v2\nrepo=…\nbrief=…\ndelivery=…\nbase=…\noriginal=…\nlink=%d\npredecessor=%s\namendment=…\nrows=" @ statusgen/acceptancetransition.go:491 — link= and predecessor= bind each approval to one position after one named pre-image. A real approval therefore cannot be replayed for another link, another predecessor or another brief. This is the replay threat in the pre-mortem.
RISK-VALUE: DERIVED — chain marker shape = 4 fields with link=k, k = position+1 @ statusgen/acceptancetransition.go:70 — link numbers must be contiguous from 1. A gap or reorder is refused before any forge read, so no skipped link can ride in under a later approval.
RISK-VALUE: DERIVED — version step = predecessor version + 1 @ statusgen/acceptancetransition.go:353 — each link is exactly one acceptance amendment, so the version moves by exactly one per approved link. A larger step would hide an unapproved amendment.
RISK-VALUE: DERIVED — one approval URL per link, keyed by lowercase repo and comment id @ statusgen/acceptancetransition.go:83 — the key is case-folded because forge repo names are case-insensitive, so one comment cannot authorize two links.
RISK-VALUE: DERIVED — v1 approvals limited to link 1, and never for Command+Expect @ statusgen/acceptancetransition.go:479-485 — a v1 payload names no link or predecessor, so it is unambiguous only as the first link. It predates combined columns and cannot have approved one.
RISK-VALUE: DERIVED — first-parent enumeration "link %d missing at %.12s" @ statusgen/acceptancetransition.go:149 — every Verify or version change on the first-parent path must be a named link. This is the single point of failure the brief names for the skipped-link threat.
RISK-VALUE: NAMED, NOT DERIVED — approval origin host = "github.com" @ statusgen/acceptancetransition.go:451 — the reader authenticates approvals only on github.com. Whether another forge host should ever be admitted is a scope decision outside this brief, and I could not derive it here.
There is no chain-length literal to enumerate. DR-transition-chain (Q3) chose no cap by design.

**VERIFY: FAIL** — rows 5, 6, 11, 12 and 13 pass. Rows 1-4 and 7-9 fail in the admitted lane because the fixtures inherit the injected Git configuration (medici-finance/assay#2715). Row 10 is could-not-run: no network-off sandbox on darwin, and a red muhar baseline in the container. Pre-merge rows 14 and 15 are deferred on merged main. Supplemental plain-environment runs, with no credit, show every named test passing and every mutant caught.

### Verification — 2026-11-14 (non-implementer, claude-opus-5-5, tier strong)

Source: merged main 876ca4bca37c (delivery PR #6235, merge 968f879b2483; delivery head 59951d893960; merge-base 3fb389ef2915). This block supersedes the Source line of the 2026-11-13 block above. That line said there was no first-parent change to the delivered files since the merge, and that was wrong. `git log --first-parent 968f879b2483..876ca4bca37c` over the 16 files #6235 delivered (its diff against 3fb389ef2915) lists 8 commits touching 5 of them:

- `.cursor/assay-managed.json`: 48e6fddbec36 (changelog aggregate, plugin manifest stamp), a65885f51 (#6179), 0201e1cc1 (#6317), 9a8e90624 (#6271)
- `changelog/feat-statusgen-40-chain-approved-transitions.md`: removed by 48e6fddbec36 when the fragments were aggregated under v1.0.84
- `docs/contracts.md`: 5d0fa120d (#6316), b066c7ac5 (#6263)
- `statusgen/git-launches.json`: 20f863872 (#6200)
- `docs/streams/statusgen/README.md`: 9a904a65f (#6204, brief 21's row)

None of the 8 touches the code or tests under verification. statusgen/acceptancetransition.go, protectedclosure.go, verifyrun.go, transitionchain_test.go, both mutation manifests, docs/protected-paths.md, both verify-desk skill copies, the DR and this brief are byte-identical to the merge. Later PRs did change other files in the statusgen package that #6235 did not deliver (forgeread.go and main.go among them). None of them changed between 48e6fddbec36, where the earlier block ran, and 876ca4bca37c: nothing under statusgen/ or tools/desk/ differs between the two. Every row below was re-run at 876ca4bca37c under a fresh admission.
Verification-Attestation: medici-finance/assay#6474 run=7b3af04e4058aac29b0a418a3aa64d97207522a27cb53c17ed105991df4c2019 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-40-chain-approved-acceptance-transitions.md model=claude-opus-5-5 tier=strong

Bracket witness (rows 1-9, 11 and 13; network-off linux/arm64 verify-runner container, fresh read-only module cache, closed admission bracket):

Tree-Digest: sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0
Container-Image: sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6474 run=7b3af04e4058aac29b0a418a3aa64d97207522a27cb53c17ed105991df4c2019 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-40-chain-approved-acceptance-transitions.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=7b3af04e4058aac29b0a418a3aa64d97207522a27cb53c17ed105991df4c2019 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 tree=sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0 witness=sha256:d482dae9030f780577e2c1734e64312883af83a51d289eb5e6f84bcd8da86a03 opened=2026-11-14T04:35:55Z closed=2026-11-14T04:36:31Z before=receipt after=check-verifier

Host witness (rows 10, 12, 14 and 15; verifyrun --rows on the host):

Verification-Attestation: medici-finance/assay#6474 run=7b3af04e4058aac29b0a418a3aa64d97207522a27cb53c17ed105991df4c2019 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-40-chain-approved-acceptance-transitions.md model=claude-opus-5-5 tier=strong

Rows 1 to 4 and 7 to 9 FAIL again in the admitted lane, each with exit 1 inside the bracket. The cause is the same as in the earlier block. verifyrun's admitted row environment appends GIT_CONFIG_COUNT=2 and two GIT_CONFIG_KEY/VALUE pairs (statusgen/verifieradmission.go:146-169). The repository-authority check the chain tests exercise refuses any injected Git configuration ("could-not-check repository authority: injected Git configuration is unsupported", statusgen/acceptancetransition.go:443), and the chain tests do not build their own Git environment. I reproduced this at 876ca4bca37c in the same image, network off, on a scratch clone: TestTransitionChain exits 0 with no GIT_* variables and exits 1 with exactly the admitted set, printing that refusal. This is the open class medici-finance/assay#2715 (statusgen instance medici-finance/assay#6298, umbrella medici-finance/assay#6300), all three still open, so no new issue is filed. Rows 5 and 6 refuse before any approval read, never reach that check, and pass.

Row 10 could not run in an admitted lane. It is check:ci, and the darwin host has no unshare --net. The container mounts the home read-only and muhar edits sources in place, and its suites would hit the same injected-configuration refusal, so it was not placed in the bracket.

Rows 12, 14 and 15 are pre-merge rows. On merged main the merge-base is HEAD itself (876ca4bca37c), so each diff is empty and no row carries evidence about this brief's change. All three are recorded as deferred. Row 12 is counted as deferred this time, not as a pass, so the tally treats the three pre-merge rows alike. It exits 0 here, but that is vacuous on an empty diff. Row 14 exits 2 with COULD-NOT-CHECK: "assay:assay:statusgen:40 is not in the diff against 876ca4bca37c465d80158bc8c11a5f9346736ef0, so this run carries no evidence about its claims". Row 15 exits 1 on three PROBLEMs, all on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54: "acceptance transition: could-not-check human authority: --acceptance-forge is required"). It reports none on statusgen/40, and the base-vs-diff comparison is unavailable because the base resolves to HEAD.

Five open-bracket refusals ran no row and wrote no receipt, so they are not attempts. Each failed in the open step's `go mod download` for tools/desk, on HTTP/2 stream resets from the public module proxy ("stream error: … INTERNAL_ERROR; received from peer"). The sixth open succeeded at 04:35:55Z with the module-cache digest the earlier block recorded.

Fail-first: the behaviour rows carry a fail-first obligation, and the brief is customer-risk. No fail-first witness was run, because rows 1-4 and 7-10 do not pass under the admitted environment at merged main. The obligation stays open with this failure.


Supplemental observations (no acceptance credit). S1 and S2 ran in the same verify-runner image, network off, with no GIT_* variables in the environment, on a scratch clone of 876ca4bca37c. S3 to S5 re-ran the pre-merge rows on the host with statusgen v1.0.84, on the delivery head 59951d893960 against its own merge-base 3fb389ef2915.


Risk-bearing values: the risk line is customer: yes, not irreversible. I re-read each literal at 876ca4bca37c, and the lines are unchanged from the merge. They cover the chain reader in statusgen/acceptancetransition.go and are ranked by what a wrong value would let through: an approval credited for a table it never named.

RISK-VALUE: DERIVED — v2 approval payload prefix = "Approve acceptance-transition v2\nrepo=…\nbrief=…\ndelivery=…\nbase=…\noriginal=…\nlink=%d\npredecessor=%s\namendment=…\nrows=" @ statusgen/acceptancetransition.go:491 — link= and predecessor= bind each approval to one position after one named pre-image, so a real approval cannot be replayed for another link, predecessor or brief.
RISK-VALUE: DERIVED — chain marker shape = 4 fields with link=k, k = position+1 @ statusgen/acceptancetransition.go:70 — link numbers must run contiguously from 1, so a gap or reorder is refused before any forge read.
RISK-VALUE: DERIVED — version step = predecessor version + 1 @ statusgen/acceptancetransition.go:353 — each link is exactly one acceptance amendment, and a larger step would hide an unapproved amendment.
RISK-VALUE: DERIVED — one approval URL per link, keyed by lowercase repo and comment id @ statusgen/acceptancetransition.go:81-83 — forge repo names are case-insensitive, so the key is case-folded and one comment cannot authorize two links.
RISK-VALUE: DERIVED — v1 approvals limited to link 1, and never for Command+Expect @ statusgen/acceptancetransition.go:479-485 — a v1 payload names no link or predecessor, so it is unambiguous only as the first link, and it predates combined columns.
RISK-VALUE: DERIVED — first-parent enumeration "link %d missing at %.12s" @ statusgen/acceptancetransition.go:149 — every Verify or version change on the first-parent path must be a named link; this is the single point of failure the brief names for the skipped-link threat.
RISK-VALUE: NAMED, NOT DERIVED — approval origin host = "github.com" @ statusgen/acceptancetransition.go:451 — approvals authenticate only on github.com; whether another forge host should ever be admitted is a scope decision outside this brief.
There is no chain-length literal to enumerate. DR-transition-chain (Q3) chose no cap by design.

**VERIFY: FAIL** — at 876ca4bca37c, rows 5, 6, 11 and 13 pass. Rows 1-4 and 7-9 fail in the admitted lane because the fixtures inherit the injected Git configuration (medici-finance/assay#2715). Row 10 is could-not-run: there is no network-off sandbox on darwin, and the container home is read-only. Pre-merge rows 12, 14 and 15 are deferred on merged main. Supplemental plain-environment runs, with no credit, show every named test passing and every mutant caught.

## Review

Gate: human. The implementation PR takes the security lane: `Security-Review: pass` is required before it is ready. Before `in-progress`, the driver approves a design-decision record answering Q1 to Q3. Human acceptance of the chain and combined-correction change is recorded here at done.
