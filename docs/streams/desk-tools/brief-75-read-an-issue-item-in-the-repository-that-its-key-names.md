---
brief: assay:assay:desk-tools:75
title: Read an issue item in the repository that its key names
why: >-
  An issue can sit in one repository while its fix lands in another. The dispatcher then looks the number up
  in the wrong one. It stops after it has already claimed the work, or it sends a worker to an unrelated issue
  that has the same number. Such work goes out today without a record of which issue it answers.
wave: 2
depends: ["desk-tools/68"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [6274]
regression-of: d922c9b1bd244b1fe87a2ccd13321a69df56c4f5
exec-tier: strong
exec-tier-why: "(b) six sites and one stored record must agree on the repository of a number, and (c) a wrong one reads a real but unrelated issue, so nothing fails"
domain: complicated
consumers:
  - "tools/desk/cmd/deskdispatch/prompt.go: follow-up desk-tools/75 (this brief; the link line and the reply line of the worker prompt)"
  - "tools/desk/cmd/deskdispatch/workerkind.go: follow-up desk-tools/75 (this brief; the reply line of the resume prompt)"
  - "tools/desk/cmd/deskdispatch/packet_worker.go: follow-up desk-tools/75 (this brief; the issue text in the work packet)"
  - "tools/desk/cmd/deskdispatch/rolesecret.go: follow-up desk-tools/75 (this brief; the admission read)"
  - "tools/desk/cmd/deskdispatch/workerattestation.go: follow-up desk-tools/75 (this brief; the source issue of the record)"
  - "tools/desk/internal/deskkit/workerattestation.go: follow-up desk-tools/75 (this brief; the optional field of the record)"
  - "tools/desk/internal/deskkit/stampage.go: out-of-scope (it writes the claim key form, which stays as it is)"
  - "statusgen/workref/trailers/trailers.go: out-of-scope (deferred to an unauthored brief: a link line that names an issue elsewhere and does not close it)"
files:
  - tools/desk/cmd/deskdispatch/issuetarget.go
  - tools/desk/cmd/deskdispatch/issuetarget_test.go
  - tools/desk/cmd/deskdispatch/testdata/issuetarget/
  - tools/desk/cmd/deskdispatch/dispatch.go
  - tools/desk/cmd/deskdispatch/prompt.go
  - tools/desk/cmd/deskdispatch/workerkind.go
  - tools/desk/cmd/deskdispatch/packet_worker.go
  - tools/desk/cmd/deskdispatch/rolesecret.go
  - tools/desk/cmd/deskdispatch/workerattestation.go
  - tools/desk/cmd/deskdispatch/workerattestation_test.go
  - tools/desk/cmd/deskdispatch/workerassignment_test.go
  - tools/desk/internal/deskkit/itemrepos.go
  - tools/desk/internal/deskkit/itemrepos_test.go
  - tools/desk/internal/deskkit/workerattestation.go
  - tools/desk/internal/deskkit/workerattestation_test.go
  - docs/desk-tools/deskdispatch.md
  - changelog/desk-tools-75-issue-item-target.md
schema: brief-v2
version: 1
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestIssueTargetForms TestIssueTargetRefusesFirst TestIssueTargetAllReaders; do go test ./cmd/deskdispatch/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestIssueTargetForms '' "$L" && grep -F -e ''--- PASS: TestIssueTargetRefusesFirst '' "$L" && grep -F -e ''--- PASS: TestIssueTargetAllReaders '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'three named PASS lines: the four key forms resolve as the table in Task 1 says; a key that does not resolve leaves no claim and no worktree; and one dispatch, in which both repositories have an issue with the same number, shows only the text of the tracking issue in the packet, the prompt and the record. Mutation: hand the deliverable repository to the packet reader, and `TestIssueTargetAllReaders` must fail. Red at base: the tests do not exist'
  - id: "2"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestBindingIssueRepoOptional TestBindingIssueRepoHidden; do go test ./internal/deskkit/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestBindingIssueRepoOptional '' "$L" && grep -F -e ''--- PASS: TestBindingIssueRepoHidden '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a record written before this change (a committed fixture) still reads back byte for byte and still verifies, and a record for an unpublished tracking repository holds its alias and never its owner or name. Mutation: drop `omitempty` from the new field, and `TestBindingIssueRepoOptional` must fail. Red at base: neither test exists'
  - id: "3"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestIssueNumberReaders TestIssueNumberReadersFlagsPlant; do go test ./cmd/deskdispatch/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestIssueNumberReaders '' "$L" && grep -F -e ''--- PASS: TestIssueNumberReadersFlagsPlant '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the class guard: only the resolver turns an item key into a bare issue number, and the same matcher reports the planted reader in `testdata/issuetarget/`. Mutation, shown before the fix lands: a second planted reader in another file of the command turns `TestIssueNumberReaders` red. Red at base: neither test exists'
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestIssuePromptPublished TestIssuePromptUnpublished; do go test ./cmd/deskdispatch/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestIssuePromptPublished '' "$L" && grep -F -e ''--- PASS: TestIssuePromptUnpublished '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'worker and resume prompt name a published tracking issue in the link form that `deskpr create` accepts (the test runs its parser over the line), and for an unpublished one hold neither its name nor `Issue:` with its number. Mutation: print the bare number again, and both tests must fail. Red at base: neither test exists'
  - id: "5"
    class: ci
    tags: [neighbour]
    run: cd tools/desk && go vet ./cmd/deskdispatch/ ./internal/deskkit/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/deskdispatch/ ./cmd/deskpr/ ./cmd/verifyloop/ -count=1 -timeout 1200s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: vet is clean, all tests of the dispatcher pass, and so do those of deskpr and verifyloop, which this brief does not change
  - id: Q1
    class: model
    target: Does every place in deskdispatch that reads, prints or records an issue number take the repository from the one resolver, and does every path on which that repository is unknown stop before the claim? A good answer lists each place, the value it uses, and the test for it.
authored: 2026-12-31 by the intake desk, for the class of issue 6274
sources:
  - "medici-finance/assay#6274: the error class (a verb reads one of the two repositories of a cross-repository item where it needs the other), labelled design-owed"
  - "report of a dispatch that failed under release v1.0.101, relayed by the intake desk: 'the source issue resolves in the repo the key''s alias names, or the dispatch refuses before claim and worktree with that reason'"
  - "medici-finance/assay#9041: no second record is written for work that was dispatched without one"
  - freshness-checked 2026-12-31 @ 366072b4f6 (origin/main)
outcome: none
---

# Brief 75 — Read an issue item in the repository that its key names

## Context
facts (all read at 366072b4f6, 2026-12-31; paths under `tools/desk/cmd/deskdispatch/` unless given):
- class: **a bare issue number travels without its repository, so the reader supplies one, and it supplies
  the deliverable.** The tracking repository holds the issue; the deliverable repository takes the pull
  request (`ItemRepos` in `tools/desk/internal/deskkit/itemrepos.go`, desk-tools/68).
- an issue item is written `issue-<N>`, `<alias>:issue-<N>`, `<owner>/<name>:issue-<N>`, or as a claim key
  `<label>--issue-<N>`, where `<label>` is `RepoShortLabel` of its repository
  (`tools/desk/internal/deskkit/stampage.go` writes that form).
- `dispatch.go` splits an alias off (`splitItemAlias`). A claim key carries none, so `resolveDeliverable`
  (`deliverable.go`) reports "not cross-repository", and `claimKeyFor` returns the key unchanged. Nothing
  then knows the tracking repository.
- `issueNumFromItem` (`prompt.go`) returns only the number. It has six callers outside tests, and each pairs
  the number with the deliverable repository: the link and reply lines of the worker prompt (`prompt.go`),
  the reply line of the resume prompt (`workerkind.go`), the issue text of the packet (`packet_worker.go`),
  the admission read (`rolesecret.go`, two) and the record (`workerattestation.go`).
- seen under v1.0.101: "cannot read the worker's source issue: could-not-check: <deliverable>#N is a pull
  request, not an issue". The claim was released and the worktree stayed, so the next dispatch refused too.
  Inferred, not seen: where the number is an issue in both repositories, the worker gets the wrong text and
  the record binds it.
- the order in `dispatch()`: `validateCallerPreconditions`, then `roleSecretAdmission`, then the claim, then
  the worktree, then the record.
- the record: `WorkerBinding` (`tools/desk/internal/deskkit/workerattestation.go`, `Version` 1) holds `SourceIssue` and
  the digest of its body, and no repository for it. On read-back the JSON is computed again and compared
  byte for byte. The record is a comment in the deliverable repository, which can be public.
- `decisionTarget` (`deliverable.go`) is the pattern to copy: a typed value that only the resolver builds,
  a refusal (5) for a repository off the roster, could-not-check (6) for an alias without a published
  mapping, and never a fall back to the deliverable. `trackingLabel` (`prompt.go`) prints an unpublished
  repository only as its alias.
- link lines that `deskpr create` accepts: `Issue: #N` (same repository only) and `Fixes: [owner/repo]#N`,
  which closes the issue at the merge. No accepted line names an issue elsewhere without closing it.

layering: no new component. The rule "whose number is this" is one pure function in the dispatcher over the
key, the roster and the alias registry; the forge reads take its result. `ItemRepos.IssueRepo()` states which
of the two repositories holds the issue. Check 1 covers the rule, check 3 keeps other readers out.

design-fit:
  owner: tools/desk/internal/deskkit/itemrepos.go
  contract: none — the target is internal to the dispatcher; the record gets one optional field
  retires: [the bare-number helper as something six callers use]
  weight: {verbs: 0, flags: 0, refusals: 1, rule-text lines: 0}
  why-add: >-
    The refusal replaces a failure that comes later, after the claim and the worktree. Leaving the repository
    out of the record was considered: then its digest cannot be checked again, because the reader would not
    know which issue it is of.

single point of failure: the resolver. The second layer is the record: it reads the issue itself through the
forge of the resolved repository and refuses a pull request or a missing issue. The third is the read-back,
which compares the digest of the body.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented`: whoever builds a brief never verifies it.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- An unpublished repository is never spelled out in a prompt, a record, an error that is posted, a test or
  the docs. Use invented names in fixtures.

## Task
1. **One resolver.** Add `IssueRepo()` to `ItemRepos` (it returns `Tracking`), and in the new
   `issuetarget.go` a type `issueTarget` with the number, the repository, and the name it may be printed
   under. Only `resolveIssueTarget` builds one.

   | Item key | Repository of the issue |
   |---|---|
   | `issue-<N>` | the tracking repository if the dispatch declares one, else `--repo` |
   | `<alias>:issue-<N>` | the one that the alias registry maps the alias to |
   | `<owner>/<name>:issue-<N>` | that one; `rolesecret.go` refuses one other than the target today, and that stays |
   | `<label>--issue-<N>` | `--repo` if the label is its short label, else the one roster repository with that label |

   No match, or two repositories with one label: could-not-check (6). Off the roster: refuse (5). A key and a
   declared alias that name different repositories: refuse (5). Never fall back to the deliverable.
2. **Resolve before the claim.** Call it in `validateCallerPreconditions`, keep the result in the plan, and
   take it from there everywhere. A dry run prints it. The claim key itself does not change.
3. **All six callers** take the target. The admission and the packet read the issue, its labels and its
   comments through the forge of that repository, and the issue text stays marked as untrusted.
4. **The record.** `WorkerBindingInput` takes the target. The issue is read in its repository, with that
   repository's own forge handle. Add one field to `WorkerBinding` for the repository of the source issue,
   with `omitempty`, and set it only when it differs from `Repo`, so that every old record still computes to
   the same bytes. It holds owner and name when the registry publishes the repository, else the alias. When
   an unpublished repository has no alias, refuse (5) before the claim. The receipt line names it the same
   way. Commit an old record as a fixture first.
5. **The prompts**, when the issue is in another repository:
   - published: the link line is `Fixes: <owner>/<name>#<N>`. Say that it closes the issue at the merge, and
     that a pull request which only does a part must link an issue of its own repository instead. The reply
     line names the tracking repository;
   - unpublished: say that the issue is in the tracking repository, by its alias, and that nothing in the
     pull request may name it. The link line then needs an issue in the deliverable repository: the worker
     uses the one it was given, or files one that describes the defect in public words;
   - never print `Issue: #<N>` with a number of another repository.
6. **Class guard.** Make the bare-number helper private to the resolver. A structural test over the non-test
   Go files of the command lists who may call it or take a number out of an item key by another way (the
   text `issue-` cut from an item), and fails on any other. The same matcher runs over
   `testdata/issuetarget/` and must report the reader planted there. Before the fix, plant a second one in
   another file and record the red run in the pull request.
7. **Docs.** `docs/desk-tools/deskdispatch.md` gets the table of Task 1 and the link lines of Task 5. Add the
   changelog fragment.

## Not in this brief
- A link line that names an issue elsewhere and leaves it open. It needs a change of the trailer grammar in
  `statusgen/workref/trailers/trailers.go` and of its readers.
- `verifyloop plan` printing a dispatch line for same-repository items (medici-finance/assay#8948).
- A second record for work that was already dispatched without one (medici-finance/assay#9041).
- Finding a checkout of a repository without a board: desk-tools/74.
