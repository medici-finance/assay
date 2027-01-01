---
brief: assay:assay:desk-tools:74
title: Finding and reading a repository that is not a stream root
why: >-
  A brief can be tracked in one repository and delivered in another. Three desk verbs still look for the
  second one only among the repositories that carry a board, so they say "no checkout" about a checkout that
  is there, leave its list of protected paths unread, or refuse to preview a stale check at all. A person
  then does by hand what the verb is for.
wave: 2
depends: ["desk-tools/68"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [6274, 8795]
regression-of: d922c9b1bd244b1fe87a2ccd13321a69df56c4f5
exec-tier: strong
exec-tier-why: "(b) three verbs must agree on which checkout is which repository, and (c) a mistake reads or writes the wrong tree while the tests of each verb stay green"
domain: complicated
consumers:
  - "tools/desk/cmd/deskrebaseline/brief.go: follow-up desk-tools/74 (this brief; the preview proves the brief in its own checkout)"
  - "tools/desk/cmd/deskmerge/currency.go: follow-up desk-tools/74 (this brief; the root comes from CheckoutForRepo)"
  - "tools/desk/cmd/deskinbox/merge.go: follow-up desk-tools/74 (this brief; the local list of protected paths comes from CheckoutForRepo)"
  - "tools/desk/cmd/deskinbox/show_gate.go: out-of-scope (reads the acceptance record of a stream, which only a stream root has)"
  - "tools/desk/internal/deskkit/briefrisk.go: out-of-scope (resolves the id of a brief, which only a stream root has)"
  - "tools/desk/cmd/deskdispatch/deliverable.go: out-of-scope (deferred to an unauthored brief: follow-up F1 of desk-tools/68)"
files:
  - tools/desk/cmd/deskrebaseline/main.go
  - tools/desk/cmd/deskrebaseline/brief.go
  - tools/desk/cmd/deskrebaseline/facts.go
  - tools/desk/cmd/deskrebaseline/count.go
  - tools/desk/cmd/deskrebaseline/open.go
  - tools/desk/cmd/deskrebaseline/crossrepo_test.go
  - tools/desk/cmd/deskmerge/currency.go
  - tools/desk/cmd/deskmerge/streamless_test.go
  - tools/desk/cmd/deskinbox/merge.go
  - tools/desk/cmd/deskinbox/merge_test.go
  - tools/desk/internal/deskkit/rootcallers_test.go
  - tools/desk/internal/deskkit/testdata/rootcallers/
  - docs/rebaseline.md
  - tools/desk/README.md
  - changelog/desk-tools-74-streamless-checkouts.md
schema: brief-v2
version: 1
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestPreviewCrossRepoBrief TestPreviewBriefRootRefusals TestOpenRefusesTwoRoots TestOpenRefusesBriefOutsideRoot; do go test ./cmd/deskrebaseline/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestPreviewCrossRepoBrief '' "$L" && grep -F -e ''--- PASS: TestPreviewBriefRootRefusals '' "$L" && grep -F -e ''--- PASS: TestOpenRefusesTwoRoots '' "$L" && grep -F -e ''--- PASS: TestOpenRefusesBriefOutsideRoot '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'four named PASS lines: a check of a brief in checkout A is classified against checkout B, each refusal of Task 1 fires, and `--open` still writes only inside `--root`. Mutation: skip the comparison of the two roots in the `--open` path, and `TestOpenRefusesTwoRoots` must fail. Red at base: the first three tests do not exist'
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestResolveRepoRootStreamless TestResolveRepoRootGatesOnGitsFetchURL TestResolveRepoRootRefusesMultiOrigin; do go test ./cmd/deskmerge/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestResolveRepoRootStreamless '' "$L" && grep -F -e ''--- PASS: TestResolveRepoRootGatesOnGitsFetchURL '' "$L" && grep -F -e ''--- PASS: TestResolveRepoRootRefusesMultiOrigin '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'deskmerge finds a checkout without `docs/streams` that `DESK_CHECKOUTS` names, refuses (5) one with another origin and answers could-not-check (6) when nothing is configured; its own two origin refusals still hold. Mutation: put `RootForRepo` back, and `TestResolveRepoRootStreamless` must fail. Red at base: that test does not exist'
  - id: "3"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestSurfacesStreamlessClone TestSurfacesWrongCloneIsUnread; do go test ./cmd/deskinbox/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestSurfacesStreamlessClone '' "$L" && grep -F -e ''--- PASS: TestSurfacesWrongCloneIsUnread '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a path that only the local `.assay-surfaces` of a clone without a board protects marks the pull request as risky, and a clone that cannot be proved leaves the list unread, which marks it too. Mutation: drop the error of the lookup, and `TestSurfacesWrongCloneIsUnread` must fail. Red at base: neither test exists'
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestRootForRepoCallers TestRootForRepoCallersFlagsPlant; do go test ./internal/deskkit/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestRootForRepoCallers '' "$L" && grep -F -e ''--- PASS: TestRootForRepoCallersFlagsPlant '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the class guard: every non-test use of `RootForRepo` under `tools/desk` is on the committed list, and the same matcher reports the planted use in `testdata/rootcallers/`. Mutation, shown before the fix lands: a second planted use in a verb that this brief does not touch turns `TestRootForRepoCallers` red. Red at base: neither test exists'
  - id: "5"
    class: ci
    tags: [neighbour]
    run: cd tools/desk && go vet ./cmd/deskrebaseline/ ./cmd/deskmerge/ ./cmd/deskinbox/ ./internal/deskkit/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskrebaseline/ ./cmd/deskmerge/ ./cmd/deskinbox/ ./cmd/verifyloop/ -count=1 -timeout 1200s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: vet is clean, the three changed commands pass in full, and so does verifyloop, which already reads through the same lookup
  - id: "6"
    class: ci
    tags: [dereference]
    run: 'grep -F -e ''--brief-root'' docs/rebaseline.md && cd tools/desk && H=$(go run ./cmd/deskrebaseline --help 2>&1) && printf ''%s\n'' "$H" | grep -F -e ''--brief-root'''
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the flag that the guide describes is one that the built verb declares. Red at base: neither names it'
authored: 2026-12-31 by the intake desk, for the class of issue 6274
sources:
  - "medici-finance/assay#6274: the error class (a verb reads one of the two repositories of a cross-repository item where it needs the other), labelled design-owed"
  - "medici-finance/assay#8795: 'Give the verb a deliverable-root input separate from the brief''s location, as `verifyrun --root` and `--brief` already are. Containment should be checked against the root the rows run in, not the root that holds the brief. Keep the containment check for `--open`, which writes.'"
  - "desk-tools/68, follow-up F2: deskrebaseline, deskinbox and deskmerge move onto the resolver"
  - freshness-checked 2026-12-31 @ 366072b4f6 (origin/main)
outcome: none
---

# Brief 74 — Finding and reading a repository that is not a stream root

## Context
facts (all read at 366072b4f6, 2026-12-31):
- class: **a verb looks for a repository among the stream roots, when what it needs is only a checkout.**
  `RootForRepo` (`tools/desk/internal/deskkit/roots.go`) knows the repositories that carry `docs/streams`
  and returns `""` for any other. `CheckoutForRepo(repo, near)` (`tools/desk/internal/deskkit/itemrepos.go`,
  desk-tools/68) looks in `DESK_ROOTS` and the compiled roots, then in `DESK_CHECKOUTS`, then beside
  `near`. It proves the first candidate that exists by its own origin: another origin refuses (5), nothing
  found is could-not-check (6) and names both variables.
- deskrebaseline: `loadBrief` (`tools/desk/cmd/deskrebaseline/brief.go`) takes one root. The brief must lie inside
  `--root`, HEAD must be the fetched base, and the file must be clean, tracked and equal to its blob there.
  Commit 6582c92cf3 (2026-12-12) made that hold for the preview too, because "Both preview and publication
  execute the row". So a brief in A whose checks run in B gets "brief resolves outside --root" for
  `--root B`, and is classified against the wrong tree for `--root A`. `count.go` (`countAdditionsOnly`,
  `tablePass`, `recordedPass`) reads the history of the brief and that of the targets through the same root.
- deskrebaseline `--open` writes one row in the checkout of `--root`. Its guard
  (F-sec-open-write-outside-root, medici-finance/assay#1511) refuses a brief outside that checkout.
- deskmerge: `resolveRepoRoot` (`tools/desk/cmd/deskmerge/currency.go`) falls back to `RootForRepo` and says "no local
  checkout is configured" (6). After that it runs its own origin check, with a refusal (5) for several fetch
  URLs.
- deskinbox: `surfaces` (`tools/desk/cmd/deskinbox/merge.go`) adds the `.assay-surfaces` of the local clone to the list
  of main. It finds the clone with `RootForRepo` and drops the read error. `known == false` marks a pull
  request as risky.
- other uses of `RootForRepo` outside tests: `readOrders` (`tools/desk/cmd/deskinbox/merge.go`), `readAcceptance`
  (`tools/desk/cmd/deskinbox/show_gate.go`), `BriefRiskFromBody` (`tools/desk/internal/deskkit/briefrisk.go`) and the id fallback
  of `resolveBriefPath` (`tools/desk/cmd/deskrebaseline/brief.go`). All four want a file under `docs/streams`, so they
  are right as they are.

layering: no new component. The verbs call the one lookup in `deskkit`; nothing in `cmd/` maps a repository
to a path itself. Checks 1 to 3 run the calls, check 4 keeps new ones out.

design-fit:
  owner: tools/desk/internal/deskkit/itemrepos.go
  contract: none — the lookup is internal to the desk tools
  retires: [the stream-root lookup in deskmerge, the stream-root lookup in the deskinbox list of protected paths]
  weight: {verbs: 0, flags: 1, refusals: 1, rule-text lines: 0}
  why-add: >-
    `--brief-root` cannot live in the resolver: which checkout holds the brief is a fact of the call. Letting
    `--root` mean two things was considered and dropped, because `--open` writes there. The refusal of
    `--open` with two roots keeps that write guard.

single point of failure: the origin proof in `CheckoutForRepo`. The second layer is in the verbs, for another
reason: deskmerge compares the URL that git would fetch, and deskrebaseline compares `--root` with the
repository that the brief itself declares.

before you change a path, read on fresh main whether it still reads as above. If a site is already moved,
say so in the pull request and leave it.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented`: whoever builds a brief never verifies it.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- No answer gets weaker: what refuses (5) or is could-not-check (6) today for a good reason still does.

## Task
1. **deskrebaseline, preview of a cross-repository brief.** Add the optional flag `--brief-root <dir>`: the
   checkout that holds the brief. Without it nothing changes. With it:
   - the brief is resolved and proved in THAT checkout, by the rules that `loadBrief` has now (inside it,
     regular file, HEAD at the fetched base, clean, tracked, equal to its blob);
   - its repository is the one that git resolves for the origin of that checkout. It must be on the roster,
     and the origin must be one URL;
   - `ResolveItemRepos` reads the deliverable repository from the brief at that revision. The origin of
     `--root`, and `--repo` where it is given, must be that repository, else refuse (5) and name both;
   - HEAD of `--root` must be its own fetched base too, else refuse (5): the row runs there;
   - the row, the pinned paths and the rename hops are read in `--root`. The history of the brief (which
     commit wrote the row, which one recorded the pass) is read in `--brief-root`. A question that compares
     commits of the two repositories has no answer: classify the row as not provable, never as intact.
2. **deskrebaseline `--open`.** When `--brief-root` names another checkout than `--root`, refuse (5) before
   anything is written, and say that the row is changed by a pull request in the repository of the brief.
   Compare the canonical paths. `openRebaselinePR` keeps its own containment check as it is.
3. **deskmerge.** `resolveRepoRoot` asks `CheckoutForRepo` in place of `RootForRepo`. An explicit
   `--repo-root` still wins. Its origin check and its refusal of several URLs stay after the lookup. The
   message for "nothing found" names `DESK_ROOTS`, `DESK_CHECKOUTS` and `--repo-root`.
4. **deskinbox.** `surfaces` finds the clone with `CheckoutForRepo`.
   - Nothing found: the list of main stands, as today.
   - A clone that refuses, or a `.assay-surfaces` that is there and cannot be read: `known` is false.
   - No `.assay-surfaces` in the clone: nothing to add.
5. **Class guard.** `rootcallers_test.go` parses every non-test Go file under `tools/desk` and compares the
   uses of `RootForRepo` (called or passed as a value) with a committed list of file and function: the four
   of the facts above, plus uses inside `deskkit`'s own lookup. A use that is not listed fails, and so does
   a listed one that is gone. Write one line of reason per entry: which file under `docs/streams` it wants.
   The same matcher runs over `testdata/rootcallers/` and must report the use planted there. Before the fix,
   plant a second use in a verb that this brief does not touch and record the red run in the pull request.
6. **Docs.** `docs/rebaseline.md` gets the two-checkout form with one example. The roots inventory in
   `tools/desk/README.md` says which verbs read `DESK_CHECKOUTS`. Add the changelog fragment.

## Not in this brief
- An issue item whose number is read in the wrong repository: desk-tools/75.
- `resolveDeliverable` in deskdispatch, the verifier prompt, the Evidence-commit fetch and the end-to-end
  fixture that closes the class: follow-ups F1, F3, F7 and F6 of desk-tools/68.
