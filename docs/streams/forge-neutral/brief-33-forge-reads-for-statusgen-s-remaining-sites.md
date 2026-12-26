---
brief: assay:assay:forge-neutral:33
title: Forge reads for statusgen's remaining sites — four operations and their result fields, each consumed by a deskread kind
why: >-
  statusgen still runs `gh` at 32 places, and forge-neutral/18 cannot finish because some of
  them ask the forge something the seam has no way to ask: a closed issue's closer, a change's
  own commits, its merge commit, its author, whether it came from a fork. Until those reads exist
  on the seam, with a GitLab mapping and a refusal where GitLab cannot answer, those statusgen
  checks only work on GitHub, and only through an ambient CLI login. Adding exactly these reads,
  and nothing more general, is what lets 18 move the remaining sites without narrowing its own
  completion test.
wave: 1
depends: []
unblocks: ["forge-neutral/18", "forge-neutral/35", "forge-neutral/37"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
outcome: none
id: 51454ffd-9b06-442d-ae92-42909529649d
authored: 2026-10-06 by forge-neutral authoring session (the #2025 routing)
sources:
  - "#2025 comment 5945992401: the precheck of forge-neutral/18's remaining slices. It stopped before building because at least five of the 31 sites need a read the frozen surface lacks (change commits, change author, cross-repo head, all-state issues with timestamps), and it named the `gh auth token` site as a credential and not a read"
  - "#2025 comment 5946009835: the routing this brief implements. The default was that 18's goal stands and a separate brief adds the missing reads, with 18's row 3 depending on it and not narrowed. That brief is authoring work that arrives as its own draft PR, where the choice can be declined at merge"
  - "#2025 comment 6013927144: 18's progress note (#2312 meets row 13 and removes one site, 31 → 30). It lists the reads still missing: closed-state lists with closedAt, merge-commit SHA, PR commits, file patches, timeline events, check rollup and closed_by. This brief re-checks that list against code; check rollup is already served (see Context)"
  - "#2253 and its comment 6013956713: the CI read-identity question (which credential the CI-only statusgen modes read under). It is a SEPARATE decision, ruled (option a, comment 6014356117) after this brief was drafted; the CI-transport brief in #2314 carries that ruling's work. This brief neither decides it nor depends on it; see Context, 'Why this brief is independent of #2253'"
  - "#2312 (draft): forge-neutral/18's in-flight PR. It deletes the `doratiming.go` repo-view fallback and leaves every site this brief serves untouched"
  - "docs/streams/forge-neutral/brief-18-statusgen-off-gh-one-read-verb.md: its ground rule 'Add no operation to `Forge` … a later call site that genuinely needs one … is a separate brief under the freeze rule' (this is that brief), its Verify row 3 (zero non-comment `\"gh\"` literals in non-test statusgen) and its row 15 (`TestForgeSurfaceUnchangedByDeskread`)"
  - "docs/streams/forge-neutral/README.md, 'Shared conventions the briefs inherit': refusal not fallback; the surface stays closed and a new operation joins the frozen inventory with its consuming verb; negative-path rows are mandatory; no hand-built API call is evidence"
  - "docs/streams/forge-gitlab/inventory.md: the frozen method-set table (55 method rows numbered 1–54 at the freshness base, because number 27 is used twice: `IssueContentEvents` at `:78` and `ListRecentCommits` at `:96`; the new rows are 55–58) that `TestForgeGitlabCoverage` reconciles the seam against (`tools/desk/internal/deskkit/forge_gitlab_test.go:2605-2672`, discovery of `docs/streams/*/inventory.md`)"
  - "tools/desk/internal/deskkit/forge.go: the `Forge` interface (`:1370`), `Account` (`:65`), `PullRequest` (`:86`), `Issue` (`:286`), `ChangedFile` (`:330`), `ChangeRef` (`:853`), `IssueSummary` (`:890`)"
  - "tools/desk/cmd/deskread/main.go: the closed `readKinds` set (`:74`), `perIssueKinds` (`:81`), envelope schema 1, and the minted-App-role identity (`ciEligible=false`)"
  - "freshness-checked 2026-10-06 @ 11228951d (origin/main): 32 forge-CLI launch sites in non-test statusgen: 31 `exec.Command(\"gh\"` matches across 16 files plus one `exec.CommandContext(ctx, \"gh\", …)` at `autonomy.go:539`; forge-neutral/18 row 3's widened grep counts all 32. `allowedInvocationCeiling = 6` (`tools/desk/internal/forgeban/allowlist.go:94`). The Forge interface has 55 methods (`forge.go:1370`, `PushTransportHint` included), matching the inventory's 55 rows. `forgeMaxIssuePages = 100` × `forgeIssuePerPage = 100` (`forge_github.go:667-672`); `forgeListChangesMaxPages = 5` × 100 (`:680-681`); `gitlabMaxIssuePage = 25` (`forge_gitlab.go:450`)"
exec-tier: strong
exec-tier-why: >-
  Question (c), silent failure toward a pass. Almost every field added here has an "absent"
  value that a careless mapping turns into a confident wrong answer: an empty actor type that
  reads as a human, a test-merge SHA on an open change that reads as its merge commit, a 250-commit
  page that reads as the whole branch, a missing patch that reads as an empty change, a page-capped
  issue list that reads as the population. Each one passes a happy-path golden.
domain: complicated
consumers:
  - "tools/desk/internal/deskkit/forge.go: follow-up forge-neutral/33 (this brief's implementation: the four operations and the result fields of Task 1–2)"
  - "tools/desk/internal/deskkit/forge_github.go, tools/desk/internal/deskkit/forge_gitlab.go: follow-up forge-neutral/33 (this brief's implementation: both backends of every addition)"
  - "tools/desk/internal/deskkit/forge_github_golden_test.go, tools/desk/internal/deskkit/forge_gitlab_test.go, tools/desk/internal/deskkit/testdata/: follow-up forge-neutral/33 (this brief's implementation: golden cases on both backends)"
  - "tools/desk/internal/deskkit/forge_surface_deskread_test.go: follow-up forge-neutral/33 (this brief's implementation: its `want` list gains exactly the four new names, in this change, as the test's own failure message directs)"
  - "tools/desk/cmd/deskread: follow-up forge-neutral/33 (this brief's implementation: the new read kinds that consume each addition, and the existing `comments` kind's new fields and its change target, `--change owner/name#N`, which reads `ListCommentsTyped(…, TargetChange)`)"
  - "docs/streams/forge-gitlab/inventory.md: follow-up forge-neutral/33 (this brief's implementation: inventory rows 55–58 and an 'added by' note)"
  - "docs/streams/forge-neutral/brief-18-statusgen-off-gh-one-read-verb.md: fixed-here (its `depends:` gains this brief, so the edge the #2025 routing promised is in the graph; its `forge.go` consumers entry and its 'Add no operation' ground rule name this brief as the source of the new reads; Verify row 3 becomes a count of non-comment `\"gh\"` literals, which also counts the `exec.CommandContext` launch, and its Expect is re-measured to 31 (32 less the `decisionruling.go` site the path filter below excludes); row 15's Expect moves from 7 to 6 to match `allowedInvocationCeiling`; §6 gains a re-measure note pointing at this census; row 3 excludes `statusgen/decisionruling.go` by path, because the ruling resolver and its `gh auth token` fallback at `:643` move in forge-neutral/35, and its completion Expect is `2`, the lines in `transcribescan.go`'s `ghCommentResolver` and `transcribeverdict.go`'s `ghVerdictIssueResolver` that new rows 19 and 20 pin and 35 also moves; 18's risk note, ground rules, Task 6 and Review name both resolvers and the verdict-issue read as 35's, and Task 6 gains a table of the control-feeding reads 18 moves with each one's old and new signal source; 18 adds `issue` to `deskread`'s CI-transport kind set)"
  - "docs/streams/forge-neutral/brief-35-ruling-resolver-onto-the-read-verb.md: fixed-here (new brief, split from 18 on review: it moves both human-ruling resolvers onto the read verb. The ruling resolver's two reads move onto the `comments` and `issue` kinds this brief adds, and `rulingForgeClient` goes with its `gh auth token` fallback at `:643`, with no replacement credential. The transcribe lanes' sign-off resolver, `ghCommentResolver` in `transcribescan.go`, moves onto the `comments` kind's new fields and its change target, so a sign-off posted on a pull request keeps arming. The verdict-issue read, `ghVerdictIssueResolver` in `transcribeverdict.go`, moves onto the `issue` and `trust` kinds; its old source never set the edit flag, so that move turns the edited-issue refusals on. It is human-gated because each move rewrites the inputs of a control)"
  - "statusgen/autoflip.go, statusgen/autonomy.go, statusgen/briefdecision.go, statusgen/briefflowreview.go, statusgen/claimdecay.go, statusgen/corroborate.go, statusgen/decisiongateanchor.go, statusgen/issues.go, statusgen/selfimprovement.go, statusgen/transcribescan.go, statusgen/transcribeverdict.go: follow-up forge-neutral/18 (moving each site onto `deskread` is 18's Task and Verify row 3; this brief adds the reads and touches no statusgen file. `transcribescan.go`'s `ghCommentResolver`, `transcribeverdict.go`'s `ghVerdictIssueResolver` and the call at `corroborate.go:1481` are forge-neutral/35's)"
  - "statusgen/decisionruling.go: follow-up forge-neutral/35 (the ruling resolver reads one issue comment by id at `:262` and one issue by number at `:354` through statusgen's own HTTP client, whose token comes from the environment or, failing that, from `gh auth token` at `:643`. 35 moves both reads onto `deskread`'s `comments` and `issue` kinds and deletes `rulingForgeClient` and its fallback with no replacement, so `:643` disappears with the move. This brief adds the comment fields those reads consume, Task 2.8 and Task 3, and touches no statusgen file)"
  - "statusgen/transcribescan.go `ghCommentResolver`: follow-up forge-neutral/35 (the transcribe lanes' sign-off resolver at `:109` reads one comment by URL; 35 moves it onto `deskread comments`, selecting by `databaseId`, with the `databaseId` and `authorType` fields this brief adds to the kind in Task 3, and with the issue or change target the URL's path names, through the change target this brief also adds in Task 3. This brief touches no statusgen file)"
  - "statusgen/transcribeverdict.go `ghVerdictIssueResolver`: follow-up forge-neutral/35 (the verdict-issue read at `:506` feeds the verdict and scan-delta lanes' author pins and edited-issue refusals; 35 moves it onto `deskread issue`, with the author type this brief adds, and `deskread trust` for the edit time, and owns every mapping of those values to an outcome. This brief touches no statusgen file)"
  - "statusgen/ghfetch.go: out-of-scope (statusgen's own native HTTP client, which row 3's grep does not see; it is not a forge-CLI site and is not in this brief's census)"
  - ".github/workflows/assay-statusgen.yml: out-of-scope (the CI read identity, which is #2253's decision)"
files:
    - tools/desk/internal/deskkit/forge.go
    - tools/desk/internal/deskkit/forge_github.go
    - tools/desk/internal/deskkit/forge_gitlab.go
    - tools/desk/internal/deskkit/forge_github_golden_test.go
    - tools/desk/internal/deskkit/forge_gitlab_test.go
    - tools/desk/internal/deskkit/testdata/forge_golden/
    - tools/desk/internal/deskkit/testdata/forge_gitlab_golden/
    - tools/desk/internal/deskkit/forge_surface_deskread_test.go
    - tools/desk/cmd/deskread/main.go
    - tools/desk/cmd/deskread/forge.go
    - docs/streams/forge-gitlab/inventory.md
checks:
  - id: "1"
    class: ci
    run: cd tools/desk && go build ./... && go test ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    tags: [dereference]
    run: cd tools/desk && GOWORK=off go test -count=1 -v -run '^(TestForgeGithubGolden|TestForgeGitlabCoverage|TestForgeGitlabGolden)$' ./internal/deskkit/
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabCoverage ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGithubGolden/issue_state_events ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGithubGolden/list_change_commits ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGithubGolden/list_issues ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGithubGolden/repo_default_branch ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGithubGolden/repo_default_branch_empty_refuses ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGithubGolden/get_issue_closed_by ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGithubGolden/get_pull_request_merged_commit_sha ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabGolden/issue_state_events ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabGolden/list_change_commits ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabGolden/list_issues ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabGolden/repo_default_branch ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabGolden/repo_default_branch_empty_refuses ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabGolden/get_issue_closed_by ('}
      - {kind: stdout, op: contains, value: '--- PASS: TestForgeGitlabGolden/get_pull_request_merged_commit_sha ('}
    text: each `--- PASS:` line printed. Both backends' wire is pinned for ops 55–58 and every Task 2 field, and coverage reconciles the seam against inventory rows 55–58
  - id: "3"
    class: ci
    run: 'o=$(mktemp) && cd tools/desk && GOWORK=off go test -count=1 -v -run ''^(TestForgeNoPassthrough|TestNoForgeCLIShellout|TestForgeSingleConstructionSite)$'' ./internal/deskkit/ > "$o" 2>&1; s=$?; grep -e ''^ok'' -e FAIL -e ''^--- '' "$o"; test $s -eq 0 && grep -q -F -e "--- PASS: TestNoForgeCLIShellout (" "$o" && grep -q -F -e "--- PASS: TestForgeNoPassthrough (" "$o" && grep -q -F -e "--- PASS: TestForgeSingleConstructionSite (" "$o" && for m in ListIssues IssueStateEvents ListChangeCommits RepoDefaultBranch; do grep -q -E -e "^[[:space:]]+$m\(" internal/deskkit/forge.go || { echo "missing $m"; exit 1; }; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: each `--- PASS:` line printed. The seam grows four typed reads and stays closed
  - id: "4"
    class: ci
    tags: [dereference]
    run: 't=internal/deskkit/forge_surface_deskread_test.go; (cd tools/desk && for m in ListIssues IssueStateEvents ListChangeCommits RepoDefaultBranch; do grep -q -e "\"$m\"" $t || { echo "missing $m"; exit 1; }; done) && o=$(mktemp) && cd tools/desk && GOWORK=off go test -count=1 -v -run ''^(TestForgeSurfaceUnchangedByDeskread)$'' ./internal/deskkit/ > "$o" 2>&1; s=$?; grep -e ''^ok'' -e FAIL -e ''^--- '' "$o"; test $s -eq 0 && grep -q -F -e "--- PASS: TestForgeSurfaceUnchangedByDeskread (" "$o"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. The pinned method set is the base''s names plus exactly `ListIssues`, `IssueStateEvents`, `ListChangeCommits` and `RepoDefaultBranch`. The base held 55 names at the freshness read and 56 when the implementation landed (an unrelated addition, #2239), so the pinned list holds 60 names'
  - id: "5"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestListIssuesIncompleteIsNotAbsence$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r5.out" 2>&1 && grep -F -e ''--- PASS: TestListIssuesIncompleteIsNotAbsence'' "${TMPDIR:-/tmp}/b33-r5.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestListIssuesIncompleteIsNotAbsence \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestListIssuesIncompleteIsNotAbsence/github_page_ceiling \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestListIssuesIncompleteIsNotAbsence/gitlab_page_ceiling \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestListIssuesIncompleteIsNotAbsence/comma_label_refused_with_zero_calls \('}
    text: 'negative path**: a population beyond the page ceiling (GitHub 100 pages of 100, GitLab 25 pages of 100) returns `Incomplete=true` with `PageCap` set on both backends, never a short list presented as the whole. A label containing a comma is refused with zero forge calls'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: Incomplete and PageCap set on both backends; a label with a comma refused with zero calls.'
  - id: "6"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestListChangeCommitsOverCapIsIncomplete$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r6.out" 2>&1 && grep -F -e ''--- PASS: TestListChangeCommitsOverCapIsIncomplete'' "${TMPDIR:-/tmp}/b33-r6.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestListChangeCommitsOverCapIsIncomplete \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestListChangeCommitsOverCapIsIncomplete/github_250_of_300 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestListChangeCommitsOverCapIsIncomplete/gitlab_page_ceiling \('}
    text: 'negative path**: a GitHub change whose `commits` count (300) exceeds the listed 250 returns `Complete=false`. GitLab at the page ceiling does the same'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: Complete=false for 300 against 250 listed, and on GitLab at the page ceiling.'
  - id: "7"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestMergeCommitSHAEmptyUnlessMerged$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r7.out" 2>&1 && grep -F -e ''--- PASS: TestMergeCommitSHAEmptyUnlessMerged'' "${TMPDIR:-/tmp}/b33-r7.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMergeCommitSHAEmptyUnlessMerged \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMergeCommitSHAEmptyUnlessMerged/github_open_test_merge_sha \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestMergeCommitSHAEmptyUnlessMerged/gitlab_fast_forward_no_sha \('}
    text: 'negative path**: an OPEN GitHub change whose fixture carries a test-merge `merge_commit_sha` reads back `MergeCommitSHA == ""`. A GitLab fast-forward merge with no merge or squash SHA reads back empty'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: an open change and a fast-forward merge both read back empty.'
  - id: "8"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestAccountTypeUnresolvedStaysEmpty$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r8.out" 2>&1 && grep -F -e ''--- PASS: TestAccountTypeUnresolvedStaysEmpty'' "${TMPDIR:-/tmp}/b33-r8.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAccountTypeUnresolvedStaysEmpty \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestAccountTypeUnresolvedStaysEmpty/gitlab_get_issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestAccountTypeUnresolvedStaysEmpty/gitlab_change_ref_author \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestAccountTypeUnresolvedStaysEmpty/gitlab_issue_state_events \('}
    text: 'negative path**: a GitLab author whose users-API read fails keeps `Type == ""` on `GetIssue`, `ChangeRef.Author` and op 56, never `"User"`'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the type stays empty on all three reads, never User.'
  - id: "9"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestRepoDefaultBranchEmptyRefuses$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r9a.out" 2>&1 && grep -F -e ''--- PASS: TestRepoDefaultBranchEmptyRefuses'' "${TMPDIR:-/tmp}/b33-r9a.out" && go test ./internal/deskkit/ -run ''^TestIssueStateEventsOverflowIsIncomplete$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r9b.out" 2>&1 && grep -F -e ''--- PASS: TestIssueStateEventsOverflowIsIncomplete'' "${TMPDIR:-/tmp}/b33-r9b.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestRepoDefaultBranchEmptyRefuses \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestIssueStateEventsOverflowIsIncomplete \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsOverflowIsIncomplete/github_timeline_overflow \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsOverflowIsIncomplete/github_closing_refs_overflow \('}
    text: 'negative path**: an empty `default_branch` is a could-not-check error (`deskkit.Unverifiable`), never `"main"`. A timeline or closing-reference connection with `hasNextPage` returns `Complete=false`'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the could-not-check error and Complete=false.'
  - id: "10"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestChangedFilePatchAbsentIsStated$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r10.out" 2>&1 && grep -F -e ''--- PASS: TestChangedFilePatchAbsentIsStated'' "${TMPDIR:-/tmp}/b33-r10.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestChangedFilePatchAbsentIsStated \('}
    text: 'negative path**: a GitHub entry with no `patch` key, and GitLab entries with `too_large`/`collapsed`, read back `PatchAbsent=true`, never an empty `Patch` with `PatchAbsent=false`'
    unmatched:
      - 'Only inside the test, not in its output: PatchAbsent=true for the listed cases.'
  - id: "11"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/deskread/ -run ''^TestDeskreadNewKindsRoundTrip$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r11.out" 2>&1 && grep -F -e ''--- PASS: TestDeskreadNewKindsRoundTrip'' "${TMPDIR:-/tmp}/b33-r11.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. Each of the eight new kinds runs through the recording fake `Forge`, emits schema 1, carries the new fields, and reports an unreadable item in `partial` with exit 0'
  - id: "12"
    class: ci
    run: 'cd tools/desk && go test ./cmd/deskread/ -run ''^TestDeskreadNewKindsAddressingRefusals$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r12a.out" 2>&1 && grep -F -e ''--- PASS: TestDeskreadNewKindsAddressingRefusals'' "${TMPDIR:-/tmp}/b33-r12a.out" && go test ./cmd/deskread/ -run ''^TestDeskreadRefusesUnknownKindAndFlags$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r12b.out" 2>&1 && grep -F -e ''--- PASS: TestDeskreadRefusesUnknownKindAndFlags'' "${TMPDIR:-/tmp}/b33-r12b.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskreadNewKindsAddressingRefusals \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskreadRefusesUnknownKindAndFlags \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/issue-list_with_--issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/changes_with_--change \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/default-branch_with_--issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/issue_with_--change \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/issue-states_with_--change \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/change_with_--issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/change-commits_with_--issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/change-files_with_--repo \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/issue-list_unknown_--state \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/changes_unknown_--state \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/--path_is_not_a_flag \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/--query_is_not_a_flag \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadNewKindsAddressingRefusals/--endpoint_is_not_a_flag \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadRefusesUnknownKindAndFlags/unknown_kind \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadRefusesUnknownKindAndFlags/unknown_flag \('}
    text: 'negative path**: each new kind given another kind''s address flag, an unknown `--state`, or any address-shaped flag outside the closed set exits 5 with zero forge calls'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: exit 5 with zero forge calls for each bad address, state or flag.'
  - id: "13"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestListChangeCommitsOverCapIsIncomplete$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r13.out" 2>&1 && grep -F -e ''--- PASS: TestListChangeCommitsOverCapIsIncomplete'' "${TMPDIR:-/tmp}/b33-r13.out" && m=$(mktemp) && printf ''%s'' ''{"test": "go test ./internal/deskkit/ -run \u0027^TestListChangeCommitsOverCapIsIncomplete$/^github_250_of_300$\u0027 -count=1", "control": {"name": "row 13: count reconciliation dropped", "file": "internal/deskkit/forge_github.go", "old": "\tout.Complete = !more && pr.Commits != nil && *pr.Commits == len(out.SHAs)", "new": "\tout.Complete = true"}, "mutations": [{"name": "row 13: count reconciliation dropped", "file": "internal/deskkit/forge_github.go", "old": "\tout.Complete = !more && pr.Commits != nil && *pr.Commits == len(out.SHAs)", "new": "\tout.Complete = true"}]}'' > "$m" && go run ./cmd/muhar -spec "$m" && git diff --exit-code -- internal/deskkit/forge_github.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestListChangeCommitsOverCapIsIncomplete \('}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 1 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
    text: |-
      `cd tools/desk && go test ./internal/deskkit/ -run '^TestListChangeCommitsOverCapIsIncomplete$' -count=1 -v > "${TMPDIR:-/tmp}/b33-r13.out" 2>&1 && grep -F -e '--- PASS: TestListChangeCommitsOverCapIsIncomplete' "${TMPDIR:-/tmp}/b33-r13.out"`. **Mutation:** in the GitHub `ListChangeCommits`, drop the count reconciliation so `Complete` is always true, run the command, then restore the file and re-run
      unmutated. Exit **1** on the mutant (no `--- PASS:` line), with the test naming the 250-of-300 case
  - id: "14"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestMergeCommitSHAEmptyUnlessMerged$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r14.out" 2>&1 && grep -F -e ''--- PASS: TestMergeCommitSHAEmptyUnlessMerged'' "${TMPDIR:-/tmp}/b33-r14.out" && m=$(mktemp) && printf ''%s'' ''{"test": "go test ./internal/deskkit/ -run \u0027^TestMergeCommitSHAEmptyUnlessMerged$\u0027 -count=1", "control": {"name": "row 14: merge_commit_sha filled unconditionally", "file": "internal/deskkit/forge_github.go", "old": "\tif !w.Merged {\n\t\treturn \"\"\n\t}\n\treturn w.MergeCommitSHA", "new": "\treturn w.MergeCommitSHA"}, "mutations": [{"name": "row 14: merge_commit_sha filled unconditionally", "file": "internal/deskkit/forge_github.go", "old": "\tif !w.Merged {\n\t\treturn \"\"\n\t}\n\treturn w.MergeCommitSHA", "new": "\treturn w.MergeCommitSHA"}]}'' > "$m" && go run ./cmd/muhar -spec "$m" && git diff --exit-code -- internal/deskkit/forge_github.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestMergeCommitSHAEmptyUnlessMerged \('}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 1 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
    text: |-
      `cd tools/desk && go test ./internal/deskkit/ -run '^TestMergeCommitSHAEmptyUnlessMerged$' -count=1 -v > "${TMPDIR:-/tmp}/b33-r14.out" 2>&1 && grep -F -e '--- PASS: TestMergeCommitSHAEmptyUnlessMerged' "${TMPDIR:-/tmp}/b33-r14.out"`. **Mutation:** in the GitHub `GetPullRequest` mapping, fill `MergeCommitSHA` from `merge_commit_sha` unconditionally, run the command, then restore the file and re-run
      unmutated. Exit **1** on the mutant (no `--- PASS:` line)
  - id: "15"
    class: host
    tags: [dereference]
    run: grep -c -E '^[|] 5[5-8] [|]' docs/streams/forge-gitlab/inventory.md
    expect:
      - {kind: stdout, op: ==, value: "4"}
    text: Rows 55–58 exist in the inventory the coverage test discovers
  - id: "16"
    class: host
    run: cd tools/desk && test "$(grep -o 'allowedInvocationCeiling = [0-9]*' internal/forgeban/allowlist.go | grep -o '[0-9]*$')" -le 6 && GOWORK=off go test ./internal/forgeban/ -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: a value ≤ `6`. No forge-CLI permit was added
  - id: "17"
    class: host
    run: test -z "$(git diff --name-only 0925e2b99108071248f3e665fb335943d65d95c6~1 0925e2b99108071248f3e665fb335943d65d95c6 -- statusgen/ .github/workflows/)" && test -n "$(git diff --name-only 0925e2b99108071248f3e665fb335943d65d95c6~1 0925e2b99108071248f3e665fb335943d65d95c6 -- tools/desk/internal/deskkit/)" && echo NO-STATUSGEN-OR-WORKFLOW-CHANGE
    expect:
      - {kind: stdout, op: contains, value: NO-STATUSGEN-OR-WORKFLOW-CHANGE}
      - {kind: exit, op: ==, value: "0"}
    text: 'No statusgen site and no workflow moved in the implementation commit (the squash of #2363, named in full so the row means the same thing before or after any later change to main); both are 18''s and #2253''s. The second test makes the row non-vacuous: the same commit did change `deskkit`'
  - id: "18"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
      - {kind: exit, op: ==, value: "0"}
    text: '`LINT: PASS`, rc 0'
  - id: "19"
    class: host
    tags: [dereference]
    run: 'd=$(mktemp -d) && git clone -q --shared --no-checkout . "$d/c" && git -C "$d/c" checkout -q --detach 0925e2b99108071248f3e665fb335943d65d95c6 && { statusgen --root "$d/c" --consumers --brief forge-neutral/33 --base 551a403df1769c6fec57a9836db6c75ebbd5c3e2 > "$d/o" 2>&1; s=$?; } && grep -e ''^summary'' -e DISPROVED "$d/o"; test $s -eq 0 && grep -q -e ''^summary: 12 corroborated, 0 disproved, 2 unchecked'' "$d/o"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and a `summary:` line with a nonzero corroborated count and `0 disproved` (at the recorded commit: `12 corroborated, 0 disproved, 2 unchecked`). Every `consumers:` claim is corroborated against the diff. The tip is the implementation commit (the squash of #2363) in a throwaway local clone, and the base is the parent of this brief''s authoring commit, so the brief is in the diff however far main has moved; a base taken from merged main puts no brief in the diff, and `--consumers` then exits 2. Exit 0 alone is not enough, because a run that corroborates nothing also exits 0, so the row asserts on the summary line. The two `unchecked` entries are the reviewer''s call, not a pass'
  - id: "21"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestListIssuesServesIssuePopulation$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r21.out" 2>&1 && grep -F -e ''--- PASS: TestListIssuesServesIssuePopulation'' "${TMPDIR:-/tmp}/b33-r21.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--- PASS:` printed. A GitHub fixture of 1,200 issues across 12 pages, on a repository whose fixture also holds 1,500 changes, returns all 1,200 issues with `Incomplete=false` and no change in the list, and the recorded request is the GraphQL `issues` connection, never REST `/issues`. A GitLab fixture of 1,200 issues returns all of them with `Incomplete=false`. Each issue carries `State`, `CreatedAt`, `ClosedAt` (empty while open), author login and numeric `ID`, labels and title: every field `issues.go:577` reads'
  - id: "22"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestChangeRefCrossRepoUnreadableStaysEmpty$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r22.out" 2>&1 && grep -F -e ''--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty'' "${TMPDIR:-/tmp}/b33-r22.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty/github_null_fork \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty/github_deleted_fork \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty/gitlab_fork \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty/gitlab_missing_id \('}
    text: 'negative path**: a GitHub change whose fixture carries `isCrossRepository: null` and `headRepository: null` (a deleted fork) reads back `CrossRepo == ""` and `HeadRepo == ""`, never `CrossRepoSame` or the base repository. A GitHub change whose fixture carries `isCrossRepository: true` and `headRepository: null` (the realistic deleted fork) reads back `CrossRepo == CrossRepoFork` and `HeadRepo == ""`. A GitLab merge request whose `source_project_id` differs from `target_project_id` reads back `CrossRepo == CrossRepoFork` and `HeadRepo == ""`, and one with either id missing reads back both empty'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the four deleted-fork and project-id cases.'
  - id: "23"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestClosedByEmptyUnlessClosed$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r23.out" 2>&1 && grep -F -e ''--- PASS: TestClosedByEmptyUnlessClosed'' "${TMPDIR:-/tmp}/b33-r23.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestClosedByEmptyUnlessClosed \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestClosedByEmptyUnlessClosed/github_reopened_issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestClosedByEmptyUnlessClosed/gitlab_reopened_issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestClosedByEmptyUnlessClosed/github_closed_null_closer \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestClosedByEmptyUnlessClosed/gitlab_closed_null_closer \('}
    text: 'negative path**: an OPEN issue (closed, then reopened) whose fixture still carries a `closed_by` account reads back a zero `ClosedBy` on both backends. A closed issue whose `closed_by` is `null` reads back a zero `ClosedBy`, never the issue''s author'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: a reopened issue and a null closer both read back a zero closer.'
  - id: "24"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestClosedByEmptyUnlessClosed$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r24.out" 2>&1 && grep -F -e ''--- PASS: TestClosedByEmptyUnlessClosed'' "${TMPDIR:-/tmp}/b33-r24.out" && m=$(mktemp) && printf ''%s'' ''{"test": "go test ./internal/deskkit/ -run \u0027^TestClosedByEmptyUnlessClosed$/_reopened_issue$\u0027 -count=1", "control": {"name": "row 24: GitHub ClosedBy regardless of state", "file": "internal/deskkit/forge_github.go", "old": "\tif w.State == \"closed\" && w.ClosedBy != nil {", "new": "\tif w.ClosedBy != nil {"}, "mutations": [{"name": "row 24: GitHub ClosedBy regardless of state", "file": "internal/deskkit/forge_github.go", "old": "\tif w.State == \"closed\" && w.ClosedBy != nil {", "new": "\tif w.ClosedBy != nil {"}, {"name": "row 24: GitLab ClosedBy regardless of state", "file": "internal/deskkit/forge_gitlab.go", "old": "\tif iss.State == \"closed\" && iss.ClosedBy != nil {", "new": "\tif iss.ClosedBy != nil {"}]}'' > "$m" && go run ./cmd/muhar -spec "$m" && git diff --exit-code -- internal/deskkit/forge_github.go internal/deskkit/forge_gitlab.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestClosedByEmptyUnlessClosed \('}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
    text: |-
      `cd tools/desk && go test ./internal/deskkit/ -run '^TestClosedByEmptyUnlessClosed$' -count=1 -v > "${TMPDIR:-/tmp}/b33-r24.out" 2>&1 && grep -F -e '--- PASS: TestClosedByEmptyUnlessClosed' "${TMPDIR:-/tmp}/b33-r24.out"`. **Mutation:** in the GitHub `GetIssue` mapping, and then separately in the GitLab one, fill `ClosedBy` from `closed_by` regardless of state; run the command after each, then restore the file and re-run
      unmutated. Exit **1** on each mutant (no `--- PASS:` line), with the test naming the reopened-issue case
  - id: "25"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestChangeRefCrossRepoUnreadableStaysEmpty$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r25.out" 2>&1 && grep -F -e ''--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty'' "${TMPDIR:-/tmp}/b33-r25.out" && m=$(mktemp) && printf ''%s'' ''{"test": "go test ./internal/deskkit/ -run \u0027^TestChangeRefCrossRepoUnreadableStaysEmpty$/^(github_null_fork|github_deleted_fork|gitlab_fork)$\u0027 -count=1", "control": {"name": "row 25: null isCrossRepository read as false", "file": "internal/deskkit/forge_github.go", "old": "\t\tif n.IsCrossRepository != nil {\n\t\t\tif *n.IsCrossRepository {", "new": "\t\t{\n\t\t\tif n.IsCrossRepository != nil && *n.IsCrossRepository {"}, "mutations": [{"name": "row 25: null isCrossRepository read as false", "file": "internal/deskkit/forge_github.go", "old": "\t\tif n.IsCrossRepository != nil {\n\t\t\tif *n.IsCrossRepository {", "new": "\t\t{\n\t\t\tif n.IsCrossRepository != nil && *n.IsCrossRepository {"}, {"name": "row 25: GitLab HeadRepo filled with the target path", "file": "internal/deskkit/forge_gitlab.go", "old": "\t\treturn CrossRepoFork, \"\"", "new": "\t\treturn CrossRepoFork, repo.Slug()"}, {"name": "row 25: null headRepository filled with the base repository", "file": "internal/deskkit/forge_github.go", "old": "\t\t\tref.HeadRepo = n.HeadRepository.NameWithOwner\n\t\t}", "new": "\t\t\tref.HeadRepo = n.HeadRepository.NameWithOwner\n\t\t} else {\n\t\t\tref.HeadRepo = repo.Slug()\n\t\t}"}]}'' > "$m" && go run ./cmd/muhar -spec "$m" && git diff --exit-code -- internal/deskkit/forge_github.go internal/deskkit/forge_gitlab.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty \('}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 3 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
    text: |-
      `cd tools/desk && go test ./internal/deskkit/ -run '^TestChangeRefCrossRepoUnreadableStaysEmpty$' -count=1 -v > "${TMPDIR:-/tmp}/b33-r25.out" 2>&1 && grep -F -e '--- PASS: TestChangeRefCrossRepoUnreadableStaysEmpty' "${TMPDIR:-/tmp}/b33-r25.out"`. **Mutation:** in the GitHub `ListChanges` mapping, read a `null` `isCrossRepository` as `false` (so it maps to `CrossRepoSame`); separately, in the GitLab mapping, fill `HeadRepo` with the target path when the project ids differ; separately, in the GitHub mapping, fill a `null` `headRepository` with the base repository; run the command after each, then restore the file and re-run
      unmutated. Exit **1** on each mutant (no `--- PASS:` line), with the test naming the null-fork case
  - id: "26"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestCommentUpdatedAtUnreadableStaysEmpty$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r26a.out" 2>&1 && grep -F -e ''--- PASS: TestCommentUpdatedAtUnreadableStaysEmpty'' "${TMPDIR:-/tmp}/b33-r26a.out" && go test ./cmd/deskread/ -run ''^TestDeskreadCommentsCarryIdentityFields$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r26b.out" 2>&1 && grep -F -e ''--- PASS: TestDeskreadCommentsCarryIdentityFields'' "${TMPDIR:-/tmp}/b33-r26b.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestCommentUpdatedAtUnreadableStaysEmpty \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskreadCommentsCarryIdentityFields \('}
    text: 'negative path**: a GitHub comment whose fixture carries no `updatedAt`, and a GitLab note with no `updated_at`, read back `UpdatedAt == ""` with `CreatedAt` set, never `UpdatedAt == CreatedAt`. An edited comment reads back the two times as they differ. `deskread comments` emits `databaseId`, `authorType`, `url` and `updatedAt` when the seam has them and omits each when empty, so a comment with none of the four reads byte-identical to the pre-change output'
    unmatched:
      - 'Only inside the test, not in its output: the update-time cases and the byte-identical output when none of the four fields is set.'
  - id: "27"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestIssueStateEventsMergedUnreadableIsIncomplete$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r27.out" 2>&1 && grep -F -e ''--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete'' "${TMPDIR:-/tmp}/b33-r27.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete/github_null_merged \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete/github_merged_false_state_merged \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete/github_no_state \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete/github_merged_closer \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete/gitlab_state_<nil> \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete/gitlab_state_weird \('}
    text: 'negative path**: a GitHub closing change whose fixture carries `merged: null`, one with `merged: false` and `state: MERGED`, and one with no `state`, each return `Complete=false`, never `Merged=false` with `Complete=true`. A GitLab closing merge request with a missing or unknown `state` does the same. A merged closer reads back with its `Number`, `Repo` and author'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: each unreadable merged state gives Complete=false.'
  - id: "28"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestCommentUpdatedAtUnreadableStaysEmpty$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r28a.out" 2>&1 && grep -F -e ''--- PASS: TestCommentUpdatedAtUnreadableStaysEmpty'' "${TMPDIR:-/tmp}/b33-r28a.out" && go test ./internal/deskkit/ -run ''^TestIssueStateEventsMergedUnreadableIsIncomplete$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r28b.out" 2>&1 && grep -F -e ''--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete'' "${TMPDIR:-/tmp}/b33-r28b.out" && m=$(mktemp) && printf ''%s'' ''{"test": "go test ./internal/deskkit/ -run \u0027^(TestCommentUpdatedAtUnreadableStaysEmpty|TestIssueStateEventsMergedUnreadableIsIncomplete)$/^github_null_merged$\u0027 -count=1", "control": {"name": "row 28: absent updatedAt filled from createdAt", "file": "internal/deskkit/forge_github.go", "old": "\t\t\tUpdatedAt:  n.UpdatedAt,\n\t\t})", "new": "\t\t\tUpdatedAt:  map[bool]string{true: n.CreatedAt, false: n.UpdatedAt}[n.UpdatedAt == \"\"],\n\t\t})"}, "mutations": [{"name": "row 28: absent updatedAt filled from createdAt", "file": "internal/deskkit/forge_github.go", "old": "\t\t\tUpdatedAt:  n.UpdatedAt,\n\t\t})", "new": "\t\t\tUpdatedAt:  map[bool]string{true: n.CreatedAt, false: n.UpdatedAt}[n.UpdatedAt == \"\"],\n\t\t})"}, {"name": "row 28: null merged read as false, Complete untouched", "file": "internal/deskkit/forge_github.go", "old": "\tif merged == nil {\n\t\treturn false, false\n\t}", "new": "\tif merged == nil {\n\t\treturn false, true\n\t}"}]}'' > "$m" && go run ./cmd/muhar -spec "$m" && git diff --exit-code -- internal/deskkit/forge_github.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestCommentUpdatedAtUnreadableStaysEmpty \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete \('}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
    text: |-
      `cd tools/desk && go test ./internal/deskkit/ -run '^TestCommentUpdatedAtUnreadableStaysEmpty$' -count=1 -v > "${TMPDIR:-/tmp}/b33-r28a.out" 2>&1 && grep -F -e '--- PASS: TestCommentUpdatedAtUnreadableStaysEmpty' "${TMPDIR:-/tmp}/b33-r28a.out" && go test ./internal/deskkit/ -run '^TestIssueStateEventsMergedUnreadableIsIncomplete$' -count=1 -v > "${TMPDIR:-/tmp}/b33-r28b.out" 2>&1 && grep -F -e '--- PASS: TestIssueStateEventsMergedUnreadableIsIncomplete' "${TMPDIR:-/tmp}/b33-r28b.out"`. **Mutation:** in the GitHub comment mapping, fill an absent `updatedAt` from `createdAt`; separately, in the GitHub `IssueStateEvents` mapping, read a `null` `merged` as `false` without touching `Complete`; run the command after each, then restore the file and re-run
      unmutated. Exit **1** on each mutant (a `--- PASS:` line missing), with the test naming the absent-update-time or null-merged case
    unmatched:
      - 'That the comment test fails on its absent-update-time case: it has no cases, and the mutation tool does not print the test''s own output.'
  - id: "29"
    class: ci
    tags: [flow, dereference]
    run: 'cd tools/desk && go test ./cmd/deskread/ -run ''^TestDeskreadCommentsChangeTarget$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r29a.out" 2>&1 && grep -F -e ''--- PASS: TestDeskreadCommentsChangeTarget'' "${TMPDIR:-/tmp}/b33-r29a.out" && go test ./internal/deskkit/ -run ''^TestCommentFieldsOnChangeTarget$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r29b.out" 2>&1 && grep -F -e ''--- PASS: TestCommentFieldsOnChangeTarget'' "${TMPDIR:-/tmp}/b33-r29b.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskreadCommentsChangeTarget \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestCommentFieldsOnChangeTarget \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadCommentsChangeTarget/--change_reads_TargetChange_once \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadCommentsChangeTarget/--issue_reads_TargetIssue_once \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadCommentsChangeTarget/refusals_make_zero_calls \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadCommentsChangeTarget/a_seam_refusal_is_partial_and_never_retried_as_an_issue \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestDeskreadCommentsChangeTarget/a_lone_refused_change_is_exit_6 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCommentFieldsOnChangeTarget/github_pull_request_thread \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCommentFieldsOnChangeTarget/github_change_target_at_issue_number \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCommentFieldsOnChangeTarget/gitlab_merge_request_thread \('}
    text: 'positive and negative path.** The `deskread` leg, on the recording fake `Forge`: `comments --change o/n#7` records exactly one `ListCommentsTyped` call at 7 with `TargetChange`, and `comments --issue o/n#7` exactly one with `TargetIssue`. Both emit schema 1 with the same item shape and the four Task 3 fields. Both flags, neither flag, or `--change` on `trust` exits 5 with zero forge calls. A refusal or not-found from the seam lands in `partial` and is never retried under the other target. The exit is 0 when another item in the set was read, and 6 for a lone target, since `deskread` exits 6 only when nothing in the set could be read (`tools/desk/cmd/deskread/main.go`, the `partial` contract in its usage text). The deskkit leg, on recorded fixtures for BOTH real backends: a GitHub pull-request conversation thread and a GitLab merge-request note thread each read back under `TargetChange`, every comment carrying `DatabaseID`, `URL`, `UpdatedAt` and the author `Type` (empty where unresolved), and GitHub `TargetChange` at an issue number returns `deskkit.Unverifiable`, never an empty thread. The fake leg shows only that the kind passes the stated target. The deskkit leg is what shows the real backends serve a change thread with these fields, and forge-neutral/35''s sign-off move depends on it'
    unmatched:
      - 'What each case asserts is in the test''s code; its PASS line shows only that the case ran and passed: the recorded calls and targets, exit 5 and exit 6 cases, and the comment fields on both real backends.'
  - id: "30"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskread/ -run ''^TestDeskreadCommentsChangeTarget$'' -count=1 -v > "${TMPDIR:-/tmp}/b33-r30.out" 2>&1 && grep -F -e ''--- PASS: TestDeskreadCommentsChangeTarget'' "${TMPDIR:-/tmp}/b33-r30.out" && m=$(mktemp) && printf ''%s'' ''{"test": "go test ./cmd/deskread/ -run \u0027^TestDeskreadCommentsChangeTarget$/^(--change_reads_TargetChange_once|a_seam_refusal_is_partial_and_never_retried_as_an_issue)$\u0027 -count=1", "control": {"name": "row 30: TargetIssue whatever the flag", "file": "cmd/deskread/main.go", "old": "f.ListCommentsTyped(fr, tgt.Number, target)", "new": "f.ListCommentsTyped(fr, tgt.Number, deskkit.TargetIssue)"}, "mutations": [{"name": "row 30: TargetIssue whatever the flag", "file": "cmd/deskread/main.go", "old": "f.ListCommentsTyped(fr, tgt.Number, target)", "new": "f.ListCommentsTyped(fr, tgt.Number, deskkit.TargetIssue)"}, {"name": "row 30: change refusal retried as an issue read", "file": "cmd/deskread/main.go", "old": "\t\tcs, cerr := f.ListCommentsTyped(fr, tgt.Number, target)\n", "new": "\t\tcs, cerr := f.ListCommentsTyped(fr, tgt.Number, target)\n\t\tif cerr != nil && target == deskkit.TargetChange {\n\t\t\tcs, cerr = f.ListCommentsTyped(fr, tgt.Number, deskkit.TargetIssue)\n\t\t}\n"}]}'' > "$m" && go run ./cmd/muhar -spec "$m" && git diff --exit-code -- cmd/deskread/main.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskreadCommentsChangeTarget \('}
      - {kind: stdout, op: contains, value: positive control CAUGHT}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
    text: |-
      `cd tools/desk && go test ./cmd/deskread/ -run '^TestDeskreadCommentsChangeTarget$' -count=1 -v > "${TMPDIR:-/tmp}/b33-r30.out" 2>&1 && grep -F -e '--- PASS: TestDeskreadCommentsChangeTarget' "${TMPDIR:-/tmp}/b33-r30.out"`. **Mutation:** in `deskread`'s `comments` case, pass `TargetIssue` whatever the flag; separately, retry a seam refusal under `--change` as a `TargetIssue` read; run the command after each, then restore the file and re-run
      unmutated. Exit **1** on each mutant (no `--- PASS:` line), with the test naming the change-target case
---

# Brief 33 — Forge reads for statusgen's remaining sites

## Context

forge-neutral/18 moves statusgen off `gh` and onto `deskread`, the seam's read half packaged
as a process. Its ground rule is that **18 adds no operation to `Forge`**: every read it moves
must already exist on the seam with both backends. 18's precheck on #2025 found that this is
false for part of the remaining work. Some sites ask for a read, or a result field, that the
frozen surface does not carry, so 18's Verify row 3 (zero forge-CLI launches, `exec.Command` or
`exec.CommandContext`, in non-test statusgen) cannot reach 0 under 18's own rules. The routing on #2025 kept 18's goal, did not
narrow row 3, and made the missing reads a separate brief. This is that brief.

That routing is a **reversible default, not a ruling**: widening the surface was chosen over
narrowing 18's row 3 to the sites the existing surface serves. It is declared in this PR's
`## Desk-decided` block, with the alternative and the cost of reversing it, so it can be
declined at merge.

The brief **adds the reads and stops**. It adds the operations and fields to `deskkit`, gives
each a GitLab mapping (or a stated could-not-check), pins both backends with goldens, records
the operations in the frozen inventory, and exposes each addition through a new `deskread`
kind, which is the consuming call site the freeze rule requires. It moves no statusgen site;
that stays 18's job.

files:
- `tools/desk/internal/deskkit/forge.go`: the `Forge` interface (`:1370`) and the result types named in Task 1–2.
- `tools/desk/internal/deskkit/forge_github.go`, `tools/desk/internal/deskkit/forge_gitlab.go`: both backends of every addition.
- `tools/desk/internal/deskkit/forge_github_golden_test.go`, `tools/desk/internal/deskkit/forge_gitlab_test.go`, `tools/desk/internal/deskkit/testdata/forge_golden/`, `tools/desk/internal/deskkit/testdata/forge_gitlab_golden/`: golden cases on recorded fixtures.
- `tools/desk/internal/deskkit/forge_surface_deskread_test.go`: the method-set `want` list.
- `tools/desk/cmd/deskread/main.go`, `tools/desk/cmd/deskread/forge.go` — and the deskread tests: the new kinds.
- `docs/streams/forge-gitlab/inventory.md`: rows 55–58.

facts:
- The seam had 55 methods at the freshness read (56 when the implementation landed). Among the reads statusgen's sites need, these already exist:
  - `GetPullRequest` (base ref, changed-file count, head, state, merged time);
  - `ListChanges(states)` (bounded, `Incomplete` on overflow);
  - `ListOpenIssues` (open only);
  - `ReviewsAtHead`, `ChecksAtHead(sha)` and `ListChangedFiles` (names and renames, no patch);
  - `ListCommentsTyped` (with the author type from GraphQL `__typename`);
  - `IssueTrustEvents` and `PRTrustEvents` (with `BodyEdited`);
  - `ListCommitChanges(sha)` (change numbers only) and `ChangeDiff` (GitHub `pr diff`).
- Missing:
  - any read of a closed or all-state issue list, of an issue's closer, or of its close/reopen
    timeline;
  - a change's own commit list;
  - a repository's default branch;
  - a change's merge-commit SHA;
  - `ChangeRef`'s author, base and fork facts;
  - per-file patches;
  - the issue author's type on GitHub `GetIssue` (`forge_github.go:549` builds
    `Account{Login, ID}` and leaves `Type` empty);
  - a comment's last-update time. `Comment` (`forge.go:552`) carries `CreatedAt` but no
    update time, and the GitHub comment query does not select `updatedAt`. The ruling
    resolver (`decisionruling.go:296-307`) refuses an edited ruling comment by comparing the
    two;
  - on `deskread comments`, the comment's `databaseId`, author type and URL. `CommentJSON`
    (`deskread/main.go:432-437`) emits only author login and id, `createdAt` and body, so the
    sites that select one comment by id or read the author type (`transcribescan.go:109`,
    `scanissues.go:953`, `decisionruling.go:262`) cannot be served by the kind as it stands;
  - on `deskread comments`, a change's conversation thread. The kind reads the issue target
    only (`deskread/main.go:15`, `:526`), so a comment posted on a pull request cannot be read
    through it, although `ListCommentsTyped` already takes `TargetChange` on both backends
    (`forge.go:989-990`).
- No `Forge` method reads one comment by id. The house pattern is `ListCommentsTyped` on the
  comment's issue, selecting by `DatabaseID`: that read returns the whole thread or an error,
  so an id that is not in a complete thread is an observed absence, not a could-not-check.
- `ChangeDiff` is NOT a substitute for per-file patches. `corroborate.go:1144-1148` records
  that GitHub's `pr diff` fails with 406 above 300 files, while the paginated file list
  reaches 3000. Serving `corroborate.go:1149` from `ChangeDiff` would turn a 301-file change
  into a could-not-check that is green today.
- `deskread` takes only the kinds in its closed `readKinds` map (`main.go:74`). It
  authenticates only as a minted App role (`ciEligible=false`). Its envelope is schema 1, and
  a pinned consumer refuses an unrecognised schema. Adding a kind is not a schema change.
- `TestForgeSurfaceUnchangedByDeskread` (`forge_surface_deskread_test.go:35`) pins the method
  set by name. Its own failure message says a legitimate surface change updates `want` "in
  THAT change". This brief is that change; 18's own diff still must not move it.

### Why the risk answers are all "no" although the paths are under `deskkit`

`tools/desk/internal/deskkit/` is a security-path trigger, so the four answers were checked
against the paths and not just copied from 18:
- Every addition is a **read** of forge metadata that the reading identity can already see.
- No addition mints, stores, forwards or widens a credential, and none writes to a forge.
- No addition touches a payment, customer record or irreversible action.

That is the same answer as the stream's other read briefs (06, 12, and 18, which moves
statusgen's other sites onto these reads, each keeping the signal its control reads, and
leaves both human-ruling resolvers to forge-neutral/35). Several fields feed
controls once a consumer reads them: actor type in trust and transcription, merge commit and
branch commits in the auto-flip, cross-repo and head repository in claim decay (the fork-spoof
guard, `claimdecay.go:126-170`, which treats a missing signal as unattributed), the issue closer
in the decision-gate anchor (`decisiongateanchor.go:157`, `:226-245`), the closing change's merge
state in self-improvement's human-touch count (`selfimprovement.go:492-501`), and a comment's
update time and author type in the ruling resolver (`decisionruling.go:296-313`). That is why
their **absent** values are specified, and why Verify rows 5–10 and 21–29 test the negative
path for each.

Three consumers' moves rewrite a control's inputs, and forge-neutral/35 makes all three; it
is human-gated (`sensitive-data: yes`) for them. In the ruling resolver, the deleted comment, the
comment-to-issue binding, the edit check and the bot check all change source. The transcribe
lanes' sign-off resolver (`transcribescan.go:109`), which both enactment gates read their
sign-off check from, goes from one comment read by id to a thread read selected by
`databaseId`, and its author type comes from the kind's new field; the URL's path names the
issue or change target it reads, through the change target Task 3 adds. The verdict-issue read
(`transcribeverdict.go:506`), behind the verdict and scan-delta lanes' author pins and
edited-issue refusals, never set its edit flag from its old source, so its move turns those
refusals on. This brief stays
model-gated because it changes no consumer: it adds reads and specifies what each absent value
means, and the decision about how a control uses them sits with the brief that wires it. This brief adds
transport only: kinds, targets and envelope fields. Every mapping of an author type or an edit
flag to an accept-or-refuse outcome stays in forge-neutral/35. If a
reviewer reads any of these fields as a control change in itself rather than a read, the right
move is to flip `sensitive-data` and gate this brief on a human, not to drop the rows.

### Why this brief is independent of #2253

#2253 asks which credential statusgen's CI-only modes should read under: the workflow token
or an App identity. Those modes are `--corroborate`, `--auto-flip-model` and the transcribe
lanes. This brief **does not decide that and does not depend on it**:

- It changes no workflow file.
- It does not change `deskread`'s identity resolution or its `ciEligible` stance.
- It mints nothing.

Every read it adds is the same forge-neutral read under any answer:

- **(a)** an opt-in workflow-token transport for `deskread`, or **(b)** an App token in CI:
  the new kinds are exactly what those CI modes then call.
- **(c)** row 3 narrowed to exclude CI-only modes: the reads still serve every non-CI site in
  the table below (claim decay, the issue metrics, decision latency, autonomy authorship,
  brief-flow review, self-improvement). They also remain the only route for the CI modes to
  run on a GitLab forge at all.

The table's last column says which sites #2253 names, so a reviewer who wants to decline
part of the brief at merge can see where the line falls.

### Site census at the freshness base (`11228951d`)

There are 32 forge-CLI launch sites in non-test statusgen. Each row says what the site reads
and which seam read serves it after this brief. **New** marks this brief's additions;
**exists** means 18 can move the site today with a kind of its own.

| Site | What it reads | Served by | CI mode per #2253 |
|---|---|---|---|
| `doratiming.go:631` | repo name fallback | none (deleted by #2312) | — |
| `transcribescan.go:77` | issue author login/id/**type** | `GetIssueTyped` + **new** author type on GitHub (Task 2.6) | transcribe |
| `transcribescan.go:109` | one comment by URL: author + type + body | owned by forge-neutral/35 (it is the transcribe lanes' sign-off resolver, `ghCommentResolver`, split from 18 with the ruling resolver because both enactment gates read their sign-off check from it): exists: `ListCommentsTyped` on the URL's number, on the issue or change target the URL's path names, select by `DatabaseID`, with the `comments` kind's **new** id and type fields and its **new** change target (Task 3) | transcribe |
| `issues.go:577` | **all-state** issues: number, state, createdAt, **closedAt**, author, labels, title | **new** `ListIssues` (op 55), which lists issues only (Task 1, op 55) so its ceiling is spent on issues. Today's `--limit 1000` truncates silently; the new read serves up to 10,000 and says `Incomplete` beyond that | — |
| `claimdecay.go:63` | all-state changes: head ref, state, **cross-repo, head repository** | `ListChanges` + **new** `ChangeRef.CrossRepo`/`HeadRepo`. `ListChanges` walks at most 500 changes (`forgeListChangesMaxPages` × 100) and reports `Incomplete` beyond; this repository is past that, so 18 must treat the overflow as could-not-check (a follow-up for 18, not this brief) | — (plain `--lint`) |
| `decisiongateanchor.go:229` | issue state, body, **closed_by** | `GetIssueTyped` + **new** `Issue.ClosedBy` | `--corroborate` |
| `corroborate.go:863` | base ref | exists: `GetPullRequest.BaseRef` | `--corroborate` |
| `corroborate.go:1149` | file list **with patches** | `ListChangedFiles` + **new** `ChangedFile.Patch` | `--corroborate` |
| `corroborate.go:1173` | changed-file count | exists: `GetPullRequest.ChangedFiles` | `--corroborate` |
| `corroborate.go:1195` | reviews + comments | exists: `ReviewsAtHead` + `ListCommentsTyped` | `--corroborate` |
| `briefdecision.go:41` | label-filtered issues by state, with createdAt, **closedAt** | **new** `ListIssues` (op 55) | — |
| `autonomy.go:491` | merged changes with **author + bot flag** | `ListChanges` + **new** `ChangeRef.Author` | — |
| `autonomy.go:539` (an `exec.CommandContext` launch, counted by row 3's widened grep) | merged changes in a date window, then each one's check rollup | exists: `ListChanges(Merged)` filtered on `MergedAt` (`Incomplete` is could-not-check), then `ChecksAtHead(HeadSHA)` | — |
| `trustgate.go:208` | issue trust events | exists: `IssueTrustEvents` (`deskread trust`) | transcribe |
| `briefflowreview.go:72` | closed changes **into main** with body, merged_at | `ListChanges(Merged)` + **new** `ChangeRef.BaseRef` | — |
| `briefflowreview.go:103` | reviews | exists: `ReviewsAtHead` | — |
| `citationcorroborate.go:435` | issue comments + existence | exists: `GetIssue` (existence and kind) + `ListCommentsTyped` (the full thread) | — |
| `citationcorroborate.go:461` | change reviews | exists: `ReviewsAtHead` | — |
| `scanissues.go:116` | open issues | exists: `ListOpenIssues` (`deskread issues`) | transcribe |
| `scanissues.go:953` | issue comments with author id/type | exists: `ListCommentsTyped` (`deskread comments`) | transcribe |
| `transcribeverdict.go:506` | issue author login/id/**type**, body, edited | owned by forge-neutral/35 (the verdict-issue read, `ghVerdictIssueResolver`: its old source never set the edit flag, so the move turns the edited-issue refusals on): `GetIssueTyped` (`deskread issue`) + **new** author type, then edited from `IssueTrustEvents.BodyEdited` (`deskread trust`), read after the issue | transcribe |
| `transcribeverdict.go:579` | open issues with createdAt | exists: `ListOpenIssues` | transcribe |
| `autoflip.go:1197` | changes behind a commit with **merge-commit SHA** and head | `ListCommitChanges` + `GetPullRequest` + **new** `PullRequest.MergeCommitSHA` | `--auto-flip-model` |
| `autoflip.go:1277` | a change's **own commits** | **new** `ListChangeCommits` (op 57) | `--auto-flip-model` |
| `autoflip.go:1330` | body, changed files, base ref, **repo default branch** | `GetPullRequest` + **new** `RepoDefaultBranch` (op 58) | `--auto-flip-model` |
| `autoflip.go:1341` | file names + renames | exists: `ListChangedFiles` | `--auto-flip-model` |
| `autoflip.go:1389` | merged changes whose body names a brief | exists: `ListChanges(Merged)` + body filter (`Incomplete` is could-not-check). Same 500-change window as `claimdecay.go:63`, so on this repository it reads `Incomplete` (a follow-up for 18) | `--auto-flip-model` |
| `autoflip.go:1415` | body last-edited time | exists: `PRTrustEvents.BodyEdited` | `--auto-flip-model` |
| `autoflip.go:1488` | head, state, merged time | exists: `GetPullRequest` | `--auto-flip-model` |
| `autoflip.go:1498` | reviews with commit id | exists: `ReviewsAtHead` | `--auto-flip-model` |
| `selfimprovement.go:400` | comment authors + types; **close/reopen actors; closing changes (merged, author)** | `ListCommentsTyped` + **new** `IssueStateEvents` (op 56) | — |
| `decisionruling.go:643` | `gh auth token`, the token fallback for the ruling resolver's two reads (one comment by id at `:262`, one issue by number at `:354`) | owned by forge-neutral/35 (split from 18 because the move rewrites the ruling control's inputs): both reads move onto `deskread comments` (with **new** `Comment.UpdatedAt` and the kind's id, type and URL fields, Task 2.8 and Task 3) and `deskread issue`, and the fallback is deleted with no replacement, so this line disappears with the move | `--corroborate` |

**This corrects the list in 18's progress note:** "check rollup" is already served by
`ChecksAtHead` and is not missing.

## Ground rules

- NEVER git push, trigger workflows or run mutating commands against any forge. Commit only
  per the task instructions.
- Stop at `implemented`. You do not set verified or done; a different, non-implementing
  identity does.
- If anything is unclear or contradicts repo state, report NEEDS_CONTEXT. Don't guess.
- **Touch no file under `statusgen/` and no workflow file.** Moving the sites is
  forge-neutral/18's Task, and forge-neutral/35's for `decisionruling.go`,
  `transcribescan.go`'s `ghCommentResolver` and `transcribeverdict.go`'s
  `ghVerdictIssueResolver`. The CI read identity
  is #2253's decision.
- **Do not change `deskread`'s identity.** `ciEligible` stays `false`, there is no
  environment-token path, and there is no ambient-CLI fallback.
- **The surface stays closed.** Each addition is a typed read with a fixed endpoint per
  backend. There is no `--query`/`--path`/`--endpoint` flag, no raw-document return, and no
  generic method. `TestForgeNoPassthrough`, `TestNoForgeCLIShellout` and
  `TestForgeSingleConstructionSite` stay green, and `allowedInvocationCeiling` does not rise.
- **Absent is never a value.** Each field below names its empty meaning. A backend leaves the
  field empty, or returns could-not-check, rather than filling a plausible default. That means
  no "User" for an unknown actor, no "main" for an unknown branch, and no test-merge SHA for an
  unmerged change.
- **Recorded fixtures only.** No live GitHub or GitLab call in the suite, and no `curl`
  evidence.
- **Transport only; no outcome mapping.** This brief adds kinds, targets and envelope fields.
  It maps no author type and no edit flag into an accept or refuse outcome, and no kind or
  field it adds carries a verdict. Every such mapping, such as the Bot pin, the edited-issue
  refusal and the sign-off author check, stays in forge-neutral/35.

## Task

1. **Add four operations to `Forge`** (inventory rows 55–58). Each lands with its `deskread`
   kind (Task 3) as its consuming call site, and its doc comment names that consumer and
   forge-neutral/18 as the statusgen consumer to come.
   - **55 `ListIssues(repo, in IssueListQuery) (*IssueList, error)`**
     - Query: `IssueListQuery{State: open|closed|all, Label: string (optional, one label)}`.
       An unknown state is refused.
     - A `Label` containing a comma is refused: both backends read a comma as a list of
       labels, so it would silently widen the filter. The label is sent as one encoded query
       value (GraphQL variable on GitHub, URL-encoded `labels` parameter on GitLab), never
       spliced into a path or query string by hand.
     - Result: `IssueList{Issues []IssueSummary, Incomplete bool, PageCap int}`.
       `Incomplete=true` when the page ceiling is hit with the forge still paginating.
     - **The ceiling is spent on issues only.** The REST `GET /repos/{o}/{r}/issues` endpoint
       is NOT used: it returns changes as well, so on a repository with more changes than
       issues a page ceiling is consumed by entries the read then drops, and `issues.go:577`
       would become a permanent could-not-check. Each backend below excludes changes on the
       server side.
     - `IssueSummary` gains `State` (`open`/`closed`) and `ClosedAt` (RFC3339, empty while
       open), both `omitempty` so existing goldens stay byte-identical.
     - GitHub: the GraphQL `repository.issues(states:[OPEN|CLOSED], labels:[…], first:100,
       after:…, orderBy:{field:CREATED_AT, direction:DESC})` connection, which lists issues
       and never pull requests. Fields: `number title state createdAt closedAt url
       labels(first:100){nodes{name} pageInfo{hasNextPage}}` and `author{login __typename ... on User{databaseId}
       ... on Bot{databaseId}}`. Ceiling: `forgeMaxIssuePages` (100) pages of 100, so 10,000
       issues, the same ceiling the open-issue walk already uses. A `labels` connection with
       `hasNextPage` on any issue also sets `Incomplete`.
     - GitLab: `GET /projects/:id/issues?state=opened|closed|all&labels=…&per_page=100`,
       which lists issues only (merge requests have their own endpoint), with `opened`
       normalised to `open`. Ceiling: `gitlabMaxIssuePage` (25) pages of 100, so 2,500 issues,
       the same ceiling the GitLab open-issue walk uses. The two ceilings differ and each is
       reported in `PageCap`.
     - Author `ID` is the forge's numeric account id (GraphQL `databaseId`, GitLab
       `author.id`). An author the forge does not report (a deleted account, GitHub's
       `ghost`) keeps `ID == 0` and `Type == ""`, which is could-not-check, never a match.
   - **56 `IssueStateEvents(repo, number) (*IssueStateHistory, error)`**
     - Result: `IssueStateHistory{Events []IssueStateEvent{Kind closed|reopened, Actor Account,
       CreatedAt}, ClosingChanges []ClosingChange{Repo, Number, Merged bool, Author Account},
       Complete bool}`. `Repo` is the closing change's own `owner/name`: a change in another
       repository can close the issue, and a bare number would then name the wrong change.
     - GitHub: one GraphQL read of the issue, with every connection sized:
       - `timelineItems(first:100, itemTypes:[CLOSED_EVENT,REOPENED_EVENT]){pageInfo{hasNextPage}
         nodes{__typename ... on ClosedEvent{createdAt actor{login __typename ... on
         User{databaseId} ... on Bot{databaseId}}} ... on ReopenedEvent{createdAt actor{login
         __typename ... on User{databaseId} ... on Bot{databaseId}}}}}`. The `Actor` interface
         carries no `databaseId`, so the id is read through the concrete-type fragments.
       - `closedByPullRequestsReferences(first:100, includeClosedPrs:true){pageInfo{hasNextPage}
         nodes{number state merged repository{nameWithOwner} author{login __typename ... on
         User{databaseId} ... on Bot{databaseId}}}}`. Each closing change carries its own
         `number`, `repository{nameWithOwner}` for `Repo`, `merged`, `state` and `author`.
     - **What today's query reads.** `selfimprovement.go:382-388` already sends both
       connections and already reads `merged` and `author{login __typename}` on each closing
       change and `actor{login __typename}` on each event, with `closedByPullRequestsReferences`
       sized `first:10` and `timelineItems` `first:100`, neither with `pageInfo`. New here: the
       id fragments, the closing change's `number`, `state` and `repository{nameWithOwner}`,
       the event `createdAt`, `pageInfo` on both connections, and `first:100` on the closing
       references.
     - **`merged` is read explicitly and fails closed.** `selfimprovement.go:492-501` skips
       every closer whose `merged` is false and counts the close as manual when no merged
       closer remains, so a merged closer misread as unmerged inflates the human-touch count.
       `Merged` is therefore never derived by default. It is `true` only when the node's
       `merged` is `true` and its `state` is `MERGED`, and `false` only when `merged` is
       `false` and `state` is `OPEN` or `CLOSED`. A `null` or missing `merged`, a missing
       `state`, or a `merged` that disagrees with `state` sets `Complete=false` for the whole
       result, so the consumer reads the issue as could-not-check, never as "closed by no
       merged change".
     - `Complete=false` when either connection reports `hasNextPage`.
     - GitLab: `GET /projects/:id/issues/:iid/resource_state_events` (state `closed`/`reopened`,
       `user`, `created_at`) and `GET /projects/:id/issues/:iid/closed_by` (the merge requests
       that close it, with `iid` for `Number`, `state`, `author` and `project_id`, resolved to
       the project path for `Repo`; an unresolvable project leaves `Repo` empty). `Merged` is
       `true` only for `state == merged` and `false` only for `opened`, `closed` or `locked`;
       a missing or unknown `state` sets `Complete=false`, as on GitHub.
     - Actor and author `Type` follow Task 2.6.
   - **57 `ListChangeCommits(repo, number) (*ChangeCommits, error)`**
     - Result: `ChangeCommits{SHAs []string, Complete bool}`. These are the commits the change
       introduced, in the forge's order. Consumers use membership, not order.
     - GitHub: `GET /repos/{o}/{r}/pulls/{n}/commits?per_page=100`, paginated. The endpoint
       stops at 250 commits, so `Complete` is true only when the listed count equals the change's
       own `commits` count from `GET /pulls/{n}`.
     - GitLab: `GET /projects/:id/merge_requests/:iid/commits`, paginated. `Complete=false` on
       hitting the page ceiling (`gitlabMaxChangeCommitPage`, 25 pages of 100, so 2,500 commits). The 25 is not derived from GitLab, which sets no cap on this list: it is the same 25-page ceiling as `gitlabMaxChangesPage`, `gitlabMaxIssuePage` and `gitlabMaxCIPage`. Not every GitLab list walk uses 25: the labels and merge-request diff walks run to `gitlabMaxFilePage` (40, matching the GitHub backend's `forgeMaxFilePages`), and the protected-branch and protected-tag walk runs to `gitlabMaxHardeningPage` (10), where reaching the ceiling is a refusal rather than an incomplete result. It fails toward an incomplete result, never a short list read as the whole. The two GitLab reads of op 56 (`resource_state_events` and `closed_by`) reuse the existing `gitlabMaxNotePage`, also 25 pages of 100, on the same footing and with the same failure direction (`Complete=false`).
   - **58 `RepoDefaultBranch(repo) (string, error)`**
     - GitHub: `GET /repos/{o}/{r}` `.default_branch`.
     - GitLab: `GET /projects/:id` `.default_branch`.
     - An empty value is a could-not-check error, never `"main"`.
     - This is its own operation rather than a `PullRequest` field so that GitLab's
       `GetPullRequest` does not gain a project read on every call.
2. **Add the result fields.** Fields are not methods, so each lands with its `deskread` kind as
   call site. Each is `omitempty`.
   1. **`PullRequest.MergeCommitSHA`**
      - GitHub: `merge_commit_sha`, filled **only when `merged` is true**. GitHub also reports
        a test-merge SHA on open changes, and that must not leak through.
      - GitLab: filled **only when `state == merged`**: `merge_commit_sha`, else
        `squash_commit_sha` when the merge request was squashed. Empty otherwise, for example
        on a fast-forward merge or on any merge request not yet merged.
      - Empty means could-not-check.
   2. **`ChangeRef.Author`** (`Account`, with `Type` per 2.6):
      - GitHub: GraphQL `author{login __typename ... on User{databaseId} ... on
        Bot{databaseId}}` in `ListChanges`' existing query, so `ID` is the numeric account
        id. An author the forge does not report keeps `ID == 0`, which is could-not-check.
      - GitLab: the merge request's `author`.
   3. **`ChangeRef.BaseRef`**:
      - GitHub: `baseRefName`.
      - GitLab: `target_branch`.
   4. **`ChangeRef.CrossRepo` and `ChangeRef.HeadRepo`**:
      - `CrossRepo` uses the same `CrossRepoSame`/`CrossRepoFork` vocabulary as
        `PullRequest.CrossRepo` (`forge.go:175-183`), empty meaning could-not-check.
      - `HeadRepo` is `owner/name`, empty when unreadable, for example a deleted fork.
      - GitHub: `isCrossRepository` + `headRepository{nameWithOwner}`.
      - GitHub null handling: a `null` `isCrossRepository` leaves `CrossRepo` empty, and a
        `null` `headRepository` leaves `HeadRepo` empty. Neither is ever filled as
        `CrossRepoSame` or as the base repository. `isCrossRepository` is non-null in
        GitHub's schema, so the realistic deleted fork is `isCrossRepository: true` with
        `headRepository: null`: `CrossRepo` = `CrossRepoFork`, `HeadRepo` empty. The null
        `isCrossRepository` branch stays as the defensive case.
      - GitLab: `source_project_id` vs `target_project_id`. Equal gives `CrossRepoSame` and
        `HeadRepo` = the target path. Different gives `CrossRepoFork` and `HeadRepo` empty
        (the source project's path is not read). Either id missing leaves both empty.
      - On GitLab the two fields come from **one** signal, the project-id comparison, while on
        GitHub they are two independent fields. `claimdecay.go:126-170` treats them as two
        signals; the doc comment on `ChangeRef.HeadRepo` states that on GitLab they are one,
        so 18 does not count agreement between them as corroboration.
   5. **`ChangedFile.Patch` and `ChangedFile.PatchAbsent`**:
      - GitHub: the file entry's `patch`. `PatchAbsent=true` when the entry has no `patch` key
        (binary or oversized).
      - GitLab: the diff entry's `diff`. `PatchAbsent=true` when `too_large` or `collapsed`
        is set.
      - An absent patch is stated, never rendered as an empty change.
   6. **The author or actor `Type` where this brief reads one**: `GetIssue`/`GetIssueTyped`'s
      `Issue.Author`, the new `Issue.ClosedBy`, `ChangeRef.Author`, and op 56's actors and
      authors.
      - GitHub: REST `user.type` or GraphQL `__typename`, with the vocabulary unchanged
        ("User", "Bot", …).
      - GitLab: resolve human/bot the way op 6 (`IssueReactions`) already does, from the
        users API, once per distinct account id per call.
      - An account that cannot be resolved keeps `Type` empty, which the `Account` doc
        already defines as could-not-check (`forge.go:68-73`).
   7. **`Issue.ClosedBy`** (`Account`), filled **only when the issue's state is closed**.
      The decision-gate anchor (`decisiongateanchor.go:157`) reads the closer as the anchor's
      authority, so a closer reported on an issue that is open again (closed, then reopened)
      must not survive into the result:
      - GitHub: `closed_by`, ignored unless `state == closed`.
      - GitLab: `closed_by`, ignored unless `state == closed`.
      - An unreadable or `null` closer on a closed issue leaves `ClosedBy` zero-valued, which
        is could-not-check, never the issue's author.
   8. **`Comment.UpdatedAt`** (RFC3339). The ruling resolver refuses a ruling comment edited
      after it was posted by comparing creation and update times (`decisionruling.go:296-307`),
      so forge-neutral/35 cannot move that read without it:
      - GitHub: `updatedAt` in every comment query `ListCommentsTyped` walks.
      - GitLab: the note's `updated_at`.
      - An unreadable update time leaves `UpdatedAt` empty, which is could-not-check. It is
        never filled from `CreatedAt`: that would present every comment as unedited.
3. **Add the consuming `deskread` kinds** to `readKinds` (`main.go:74`), each with its own
   addressing flag. Each kind refuses the other addressing flags, exactly as the existing kinds
   do. The envelope stays schema 1, and partial-is-a-result semantics apply unchanged.
   - `issue-list --repo … [--state open|closed|all] [--label <name>]` → op 55.
   - `issue --issue owner/name#N` → `GetIssueTyped` (issue kind), carrying the body, state,
     `ClosedBy` and the author `Type`. A number that names a change is a kind mismatch and
     lands in `partial`, never an item.
   - The existing `comments` kind gains `databaseId`, `authorType`, `url` and `updatedAt`
     (2.8) on each comment, all `omitempty`, so existing consumers and goldens are unchanged
     and the envelope stays schema 1. An empty `authorType` or `updatedAt` is
     could-not-check for the consumer, never "User" or "unedited". These are the fields the
     `transcribescan.go:109`, `scanissues.go:953` and `decisionruling.go:262` sites read.
   - The existing `comments` kind gains a change target. `comments --issue owner/name#N`
     keeps reading `ListCommentsTyped(…, TargetIssue)`, and `comments --change owner/name#N`
     reads `ListCommentsTyped(…, TargetChange)`, a pull or merge request's conversation
     thread. The caller names the target. The kind never guesses it, never infers it from the
     number, and never retries under the other target. Both flags, or neither, exit 5 with zero
     forge calls. The envelope, the item shape and the fields are the same as for the issue
     target. A number of the other kind gets the seam's own answer, unchanged: on GitHub a
     `TargetChange` read of an issue number is `deskkit.Unverifiable` and lands in `partial`,
     never an empty thread; on GitLab, where issue and merge-request numbers are separate
     sequences, the same number names a different thread under each target, which is why the
     caller must name it. `trust` stays issue-only. No `Forge` operation is added:
     `TargetChange` is already on the seam.
   - `issue-states --issue owner/name#N` → op 56.
   - `changes --repo … --state merged|closed|all` → `ListChanges`, carrying 2.2–2.4.
   - `change --change owner/name#N` → `GetPullRequest`, carrying `MergeCommitSHA`.
   - `change-commits --change owner/name#N` → op 57.
   - `change-files --change owner/name#N` → `ListChangedFiles`, carrying 2.5.
   - `default-branch --repo …` → op 58.

   Also amend `main.go`'s header and `usage` to fit:
   - Replace "IT ADDS NO OPERATION TO Forge" with the accurate statement: the verb's
     migrations add none, and ops 55–58 were added under the freeze rule by forge-neutral/33
     with these kinds as their consumers.
   - Replace "`comments` is deskkit.Forge.ListCommentsTyped on an ISSUE, and nothing else"
     with: `comments` is `ListCommentsTyped` on the issue or change target its address flag
     names. Amend "TWO ADDRESSING SHAPES" so `comments` takes exactly one of `--issue` and
     `--change`.
   - Name forge-neutral/18 as the statusgen consumer that each new kind is waiting for, and
     forge-neutral/35 as the consumer of `issue` and the new `comments` fields in the ruling
     resolver, of the new `comments` fields and change target in the transcribe lanes' sign-off
     resolver, and of `issue` and `trust` in the verdict-issue read.
4. **Register the surface change.**
   - Add inventory rows 55–58 to `docs/streams/forge-gitlab/inventory.md`, in its existing
     column shape, all `implemented`, plus one "added by forge-neutral brief 33" note naming
     the `deskread` kinds as consumers.
   - Add the four names to `TestForgeSurfaceUnchangedByDeskread`'s `want` list, with a
     one-line comment citing this brief.
   - Do not change `allowedInvocationCeiling`.
5. **Goldens on both backends** for every operation and every field, on recorded fixtures,
   including the negative cases Verify rows 5–10 and 21–29 name.

## Verify (executable — no prose-only DoD items)

The Class column uses the stream's convention:
- `check:ci` runs in CI.
- `check` is a local or grep-level assertion.
- `+dereference` resolves a claim instead of counting presence.
- `+flow` exercises verb → `ForgeFor` → backend.
- `+mutation` is a mutation demonstration.

Test names are this brief's planned deliverables:
- `TestListIssuesIncompleteIsNotAbsence` (planned)
- `TestListChangeCommitsOverCapIsIncomplete` (planned)
- `TestMergeCommitSHAEmptyUnlessMerged` (planned)
- `TestAccountTypeUnresolvedStaysEmpty` (planned)
- `TestRepoDefaultBranchEmptyRefuses` (planned)
- `TestChangedFilePatchAbsentIsStated` (planned)
- `TestIssueStateEventsOverflowIsIncomplete` (planned)
- `TestDeskreadNewKindsRoundTrip` (planned)
- `TestDeskreadNewKindsAddressingRefusals` (planned)
- `TestListIssuesServesIssuePopulation` (planned)
- `TestChangeRefCrossRepoUnreadableStaysEmpty` (planned)
- `TestClosedByEmptyUnlessClosed` (planned)
- `TestCommentUpdatedAtUnreadableStaysEmpty` (planned)
- `TestDeskreadCommentsCarryIdentityFields` (planned)
- `TestIssueStateEventsMergedUnreadableIsIncomplete` (planned)
- `TestDeskreadCommentsChangeTarget` (planned)
- `TestCommentFieldsOnChangeTarget` (planned)


**Row 20 (withdrawn).** The slot is left empty so that rows 21–30 keep the numbers the mutations and the pre-mortem map cite. It was a GitLab live row, could-not-check by design: this repository has no CI-reachable GitLab project, and a row with no command can never be witnessed, so it kept `--check-verified` from passing. It is a note, not a check. Rows 2, 5–10 and 21–29 pin the GitLab mapping against recorded fixtures; a live read is the GitLab conformance work's job, not this brief's.

## Named mutations

- **M1**, row 13: `ListChangeCommits` always reports complete. This is the 250-commit cap read
  as the whole branch, which would let the auto-flip owner check credit a change for a commit
  that lies beyond the page.
- **M2**, row 14: `MergeCommitSHA` filled on an open change. A test-merge SHA would then match
  a commit no merge produced.
- **M3**, row 24: `ClosedBy` filled regardless of state. A reopened issue would then still
  present its former closer to the decision-gate anchor as the authority that closed it.
- **M4**, row 25: an unreadable fork read as same-repository, or a fork's head credited to the
  base repository. Row 25 mutates it three ways: the GitHub null `isCrossRepository`, the
  GitLab differing project ids, and the GitHub null `headRepository` filled as the base. Claim decay would then attribute a fork's branch to this repository.
- **M5**, row 28: an absent comment update time filled from the creation time, or an
  unreadable closing-change merge state read as unmerged. The first would present an edited
  ruling comment as unedited to the ruling resolver; the second would count a fixed issue's
  close as a manual human touch in self-improvement.
- **M6**, row 30: the change target read as the issue target, or a refused change read retried
  as an issue read. On GitLab the issue with the same number is a different thread, so a
  sign-off posted on a merge request would be looked up on an unrelated issue. On GitHub a
  sign-off posted on a pull request would refuse where it should arm.

## Pre-mortem → detection map

*"This shipped and was wrong. What went wrong?"*

| Failure mode of the work | Caught by |
|---|---|
| A GitLab account the users API cannot resolve reads as `"User"`, so a bot's closing action or comment counts as a human's | row 8 |
| GitHub's test-merge SHA on an open change is returned as its merge commit | rows 7, 14 |
| The 250-commit cap or a page-capped list reads as the whole population | rows 5, 6, 13 |
| A binary or oversized file's missing patch reads as "no change in this file" | row 10 |
| An unknown default branch defaults to `main`, so a change into a non-default branch is credited | row 9 |
| The `ListIssues` GitHub mapping keeps pull requests in the issue list, inflating issue metrics | rows 2, 21 (the read is the issues-only connection, and the fixture's changes must not appear) |
| `ListIssues` spends its page ceiling on changes it then drops, so `issues.go:577` is a permanent could-not-check on a repository with more changes than issues | row 21 (1,200 issues beside 1,500 changes come back whole) |
| A deleted fork's `null` cross-repo or head-repository field reads as same-repository, so claim decay attributes a fork's branch to this repository | rows 22, 25 |
| A reopened issue keeps its former closer in `ClosedBy`, so the decision-gate anchor credits a close that no longer stands | rows 23, 24 |
| A label with a comma silently widens `ListIssues`' filter to several labels | row 5 |
| A comment's unreadable update time is filled from its creation time, so an edited ruling comment passes the ruling resolver's unedited check | rows 26, 28 |
| `deskread comments` still lacks the id, author type or URL, so 18 cannot select a comment by id or tell a bot's comment from a human's | row 26 |
| A closing change whose `merged` is `null` or disagrees with its `state` reads as unmerged, so self-improvement counts a fixed issue's close as manual | rows 27, 28 |
| `comments` reads only the issue target, so a sign-off posted on a pull request cannot be read and forge-neutral/35's move either refuses it or falls back to another read | rows 29, 30 |
| The change target is shown only against the recording fake, so no test shows the real backends serve a change thread with the four fields | row 29's deskkit leg, on both backends' recorded fixtures |
| This brief maps an author type or an edit flag into an outcome (a bot or edited verdict on the envelope), moving a control decision under a model gate | ground rule "Transport only; no outcome mapping"; Review reads the envelope diff |
| A new kind grows a generic `--query`/`--path` flag, reopening the passthrough | rows 3, 12 |
| This brief quietly starts moving statusgen sites or edits a workflow, pre-deciding #2253 | row 17; Review reads the diff |
| `TestForgeSurfaceUnchangedByDeskread` is weakened (`want` loosened, or the test skipped) instead of extended by four names | row 4; Review reads the test diff |
| The inventory is not updated, so coverage reconciles against the interface only | rows 2, 15 |
| A live forge call is made during implementation or verification | **no row**. That is a ground-rules violation, caught only by review of the commands actually run |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

### Non-implementer verifier run — 2026-10-08 assay-verifier-app[bot] @ 009ecb9d935a (claude-opus-5-5) (on-behalf-of human:ian)

Run on merged main at 009ecb9d935a. The implementation is commit 0925e2b99108, the squash of #2363; the runner took no part in it. 28 of 30 rows pass by hand. Rows 19 and 20 are could-not-check, so the result is BLOCKED and the board row stays `implemented`. No row failed on the implementation. #2389 asks the brief author for the row changes.

- **Row 1 ran twice.** The first execution exited 1: 9 packages and 21 tests failed. The cause was the verifier's own scratch placement (temp, home and build cache inside the verify worktree), which broke unix-socket tests on path length, tests that need a directory outside any repository, and one test that keys on the worktree's directory name. None of the failing tests is in code the implementation changed. The second execution, with the scratch directories outside the worktree and nothing else changed, exited 0: 103 packages ok, 0 FAIL. The table records the second.
- **Row 19 is could-not-check (check-definition).** Its base expression resolves to HEAD on merged main, and the tool exits 2. Against the parent of the brief's authoring commit the same check is clean (12 corroborated, 0 disproved, 2 unchecked).
- **Row 20 is could-not-check by design.** It carries no command and nothing was executed.
- **Row 17 is vacuous as written on merged main** for the same reason as row 19. The supplementary run over the implementation commit against its parent is also empty.
- **Row 4's Expect prose is stale.** It says 59 names; the pinned list holds 60 and the test passes. The base was 56, not 55, when the implementation landed (an unrelated addition, #2239), and the implementation added exactly four.
- **Mutation rows 13, 14, 24, 25, 28 and 30:** 11 mutants in all, each killed by a failure of the named test and none by a compile error. Each was reversed and the tree confirmed clean before the next.

In the table, "as written" in the Command cell means the row's own command from the Verify table, run unchanged from the repository root. The full command text for every row is in the execution witness table below.


Risk-bearing literal values the implementation introduces or reuses. Every one bounds a read; none gates a write, a credential or a destructive action.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxChangeCommitPage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:4572. New. The brief says only that GitLab at the page ceiling reads Complete=false and names no number. It matches the sibling GitLab ceilings (25 pages of 100) by convention. Reversible; hitting it clears Complete.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxNotePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:435, an existing constant given a new use as the ceiling for both GitLab IssueStateEvents walks. The brief names no GitLab ceiling for these reads. Reversible; hitting it clears Complete.

RISK-VALUE: DERIVED — forgeChangeCommitsMaxPages = 3 @ tools/desk/internal/deskkit/forge_github.go:3308. New. Derived from the brief's 250-commit cap on GitHub's pull-commits list (3 pages of 100 covers it), and completeness is decided by reconciling the listed count against the change's own commit count, so the bound cannot produce a false Complete (mutation M1 proves the reconciliation is load-bearing).

RISK-VALUE: DERIVED — reused existing bounds the brief states for ListIssues: forgeMaxIssuePages = 100 @ forge_github.go:703, forgeIssuePerPage = 100 @ forge_github.go:698, gitlabMaxIssuePage = 25 @ forge_gitlab.go:450, gitlabPerPage = 100 @ forge_gitlab.go:432 (row 5: GitHub 100 pages of 100, GitLab 25 pages of 100). forgeFilePerPage = 100 @ forge_github.go:500 is reused as the page size of the commits walk.

RISK-VALUE: DERIVED — GraphQL connection sizes first:100 in the issue-list and issue-state-events queries @ forge_github.go:3195 and the list query beside it; each connection is read with pageInfo and an overflow clears completeness (rows 5 and 9).

RISK-VALUE: N/A — no timeout, host, endpoint, file mode, permission or credential-handling literal is introduced. The only URLs, tokens and ids in the diff are test fixtures on example hosts. deskread's parallelism default (6) predates the implementation.

VERIFY: BLOCKED — 28 of 30 rows pass at 009ecb9d935a with no implementation defect; rows 19 and 20 are could-not-check and cannot pass on merged main as written (#2389).

Execution witness, written by `statusgen verifyrun` (v1.0.32) on a darwin host at the same commit. It proves rows 15 to 18 only. The 24 `check:ci` rows are recorded could-not-run because the host has no network-off sandbox (#1800), row 19 fails with the exit 2 described above, and row 20 has no command to execute. The `+dirty` in the Runner cell is the verifier's untracked scratch directory.


### Non-implementer verifier run — 2026-10-11 assay-verifier-app[bot] @ 1235e830437a (claude-opus-5-5) (on-behalf-of human:ian)

Run on merged main at 1235e830437a (detached, admitted by deskdispatch --check-verifier, issue #2596). The implementation is commit 0925e2b99108, the squash of #2363, and the runner took no part in it. Since the 2026-10-08 run, #2547 (issue #2389) pinned rows 17 and 19 to full SHAs, withdrew row 20 and corrected row 4's Expect to 60 names. Host: darwin/arm64, go1.27.1, git 2.56.0, statusgen v1.0.37, KUBECONFIG=/dev/null, no cluster contact. All 29 Verify rows were run by hand from the repository root, exactly as written. Each Go test row was then run a second time as a diagnostic with GIT_CONFIG_GLOBAL=/dev/null and GIT_CONFIG_NOSYSTEM=1. Both results are recorded. No sibling checkout was needed. Row 19 makes and removes its own throwaway local clone under TMPDIR.

- **Row 1 as written exited 1 on this host. With the host git config neutralised it exited 0.** The as-written run (12:21:10Z to 12:31:13Z) printed 103 ok package lines and 3 FAIL packages: deskkit, gitcore and gittest. Two causes, both outside the brief's diff:
  - **Golden SHA mismatches.** Five tests failed: TestGoldenResolveHead and TestGoldenDiffAfterChange in gitcore, and TestGoldenReadHead, TestGoldenDiffAfterChange and TestGoldenCommitAdvancesHead in gittest. The host's global git config turns on commit signing for some checkout paths, so the fixture commits are signed and their SHAs differ on every run. Two runs printed different values (a34a9cd7… and fdef8141…) against the wanted d394df7f….
  - **A timing flake.** TestGuardStopFlags/HEARTBEAT_exactly_at_boundary_→_not_stale failed at killswitch_test.go:213 with "HEARTBEAT stale (age 24h0m1s > 24h0m0s)", one second over the boundary on a host loaded by sibling verifiers.
  - **Diagnostic rerun** with GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 (12:35:19Z to 12:39:42Z): exit 0, 106 ok, 0 FAIL, 5 packages with no test files. It printed ok …/internal/deskkit 193.030s, ok …/internal/gitcore 57.987s, ok …/internal/gittest 0.686s and ok …/cmd/deskread 2.405s.
  - None of the failing tests is in a file the implementation commit changed. The golden fixtures depending on the ambient git config is a test-hermeticity defect, handed to the desk to file.
- **Every other Go test row passed both ways.** Rows 2 to 14 and 21 to 30 exited 0 as written and exited 0 again in the diagnostic rerun.
- **Mutation rows 13, 14, 24, 25, 28 and 30.** There were 11 mutants in all, applied in the home one at a time. Each was killed by a FAIL of the named subtest, never by a compile error. After each, the file was restored from a copy, git diff --quiet and git status confirmed a clean tree, and the row was re-run to exit 0. The tree is clean at hand-back.
- **Row 20 is withdrawn in the Verify table** by #2547 and has no row here. The slot keeps rows 21 to 30 at their cited numbers.
- **Row 4's Expect now matches.** The pinned want list holds 60 names, and the four new names (ListIssues, IssueStateEvents, ListChangeCommits, RepoDefaultBranch) appear once each.


Risk-bearing literal values. The diff touches deskkit, a risk-classed path, so the procedure runs even though the frontmatter's risk answers are all no. Enumeration covered the implementation commit's diff over tools/desk/internal/deskkit and tools/desk/cmd/deskread, plus the values the Deliverables name. Ranked by irreversibility, every entry bounds a read: wrong values shorten a walk or clear Complete, and an edit plus a re-release undoes them. None gates a write, a credential or a destructive act.

RISK-VALUE: DERIVED — forgeChangeCommitsMaxPages = 3 @ tools/desk/internal/deskkit/forge_github.go:3294 — GitHub's pull-request commits list stops at 250 commits, which is 3 pages of 100, so no fourth page exists. Completeness comes from reconciling the listed count with the change's own commit count, not from this bound, so the bound cannot produce a false Complete. Mutation M1 shows the reconciliation is load-bearing.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxChangeCommitPage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:4576 — New. Its own comment says it is the house's 25-page convention (25 × gitlabPerPage 100 = 2500 commits), "not a figure derived from GitLab". The brief requires only that GitLab at the ceiling reads Complete=false (row 6, gitlab_page_ceiling), and it does. No GitLab limit is stated to derive it from. Reversible.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxNotePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:449 — An existing constant, given a new use bounding both GitLab IssueStateEvents walks. It is the same 25-page convention, the brief names no ceiling for these reads, and overflow clears Complete (row 9). Reversible.

RISK-VALUE: DERIVED — forgeMaxIssuePages = 100 @ tools/desk/internal/deskkit/forge_github.go:712, forgeIssuePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:707, gitlabMaxIssuePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:464, gitlabPerPage = 100 @ tools/desk/internal/deskkit/forge_gitlab.go:439 — These are the ListIssues bounds the brief states: GitHub 100 pages of 100, GitLab 25 pages of 100. Reaching either ceiling reads Incomplete, never absence (rows 5 and 21). forgeFilePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:509 is reused as the commits page size, GitHub's maximum per_page.

RISK-VALUE: DERIVED — GraphQL first:100 in ghListIssuesQuery labels(first:100) @ tools/desk/internal/deskkit/forge_github.go:3072 and in ghIssueStateEventsQuery timelineItems(first:100) and closedByPullRequestsReferences(first:100) @ tools/desk/internal/deskkit/forge_github.go:3181 — 100 is GitHub's GraphQL connection maximum. Each connection is read with pageInfo.hasNextPage, and an overflow clears Complete (rows 5 and 9).

RISK-VALUE: DERIVED — allowedInvocationCeiling = 6 @ tools/desk/internal/forgeban/allowlist.go:94 — Unchanged by the implementation. Row 16 pins it at 6 or less, so no forge-CLI permit was added.

No timeout, host, endpoint, file mode or credential literal was introduced. The only URLs and ids in the diff are test fixtures.

Verification-Attestation: medici-finance/assay#2596 run=4ce82ff7fba6c7014c26a76c033161ce7464e529518c5b6a130c83dd46a12c56 source=1235e830437adfaf08c69f93a4d894df85426f4e brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=any

**VERIFY: PASS** — all 29 Verify rows pass at 1235e830437a, and all 11 mutants are killed by their named tests. Qualifier: row 1 as written exited 1 on this host, from 5 golden-SHA fixtures broken by the host's commit signing plus 1 heartbeat-boundary timing flake. None of these is in code the implementation touched. With the host git config neutralised, row 1 exited 0 (106 ok, 0 FAIL).

Execution witness, written by statusgen verifyrun (v1.0.37) on this darwin host at 1235e830437a. It exited 2. Rows 15 to 19 show pass exit=0. The 24 check:ci rows (1 to 14 and 21 to 30) are could-not-run because the network-off sandbox needs unshare --net, which is Linux-only, and this host is darwin. Those rows were run by hand above.


Verification-Attestation: medici-finance/assay#2596 run=4ce82ff7fba6c7014c26a76c033161ce7464e529518c5b6a130c83dd46a12c56 source=1235e830437adfaf08c69f93a4d894df85426f4e brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=any

### Non-implementer verifier run — 2026-10-15 assay-verifier-app[bot] @ bbf8e3516245 (claude-opus-5-5)

This is an input-changed re-verify on merged main at bbf8e3516245 (detached, admitted by deskdispatch --check-verifier, issue #3041). The last verdict was PASS at 1235e830437a. The implementation is still commit 0925e2b99108, the squash of #2363, and the runner took no part in it. Since the last run, the deskkit commits that landed are a local perf record (#2853), conditional reads in deskboard (#2720) and deskclose (#2426). Host: darwin/arm64, go1.27.2, git 2.56.0, statusgen v1.0.42.

- **How the check:ci rows ran.** statusgen verifyrun ran first, on the clean tree. Its witness is below: rows 15 to 19 pass, and the 24 check:ci rows are could-not-run because its network sandbox is Linux-only. The 24 rows were then run by hand, as written, under macOS sandbox-exec with a profile that denies all outbound network except loopback. The deny was proved inside the sandbox before the runs: a DNS lookup failed with curl exit 6, a direct connect to a public IP failed with curl exit 7, and a loopback connect succeeded. The same request outside the sandbox returned HTTP 200. Each row ran with a throwaway HOME, the real Go module and build caches, and a scratch TMPDIR.
- **Row 1 as written exited 1 in the sandbox. Every failure is in a package outside the brief's diff, and every one is caused by the sandbox or the host path, not the code.** The run (14:31:54Z to 14:44:48Z) printed 109 ok package lines and 3 FAIL packages:
  - cmd/cellctl: 8 tests failed and internal/cellstop: 3 tests failed. The failures are "cannot inspect process ownership: fork/exec /bin/ps: operation not permitted", because the sandbox refuses to exec ps. One more is "commsgw: cannot bind socket … bind: invalid argument", because the scratch TMPDIR made the unix-socket path longer than the 104-byte limit.
  - cmd/deskwt: hit the 10-minute go test timeout while the whole suite ran in parallel; the stack showed a git subprocess wait in a fixture. Rerun alone in the same sandbox with a short scratch TMPDIR: ok 282.387s, exit 0.
  - Every package the implementation touched passed in the same run: ok …/internal/deskkit 313.602s, ok …/cmd/deskread 2.880s, ok …/internal/forgeban 2.023s, ok …/internal/gitcore 86.706s, ok …/internal/gittest 0.784s. The golden-SHA failures from the last run's host did not recur.
  - **Diagnostic reruns** of the three packages ran outside the sandbox, with a throwaway HOME and a short scratch TMPDIR. cmd/cellctl gave ok 148.503s, internal/cellstop gave ok 7.046s, and cmd/deskwt gave ok 260.827s. No test in them failed.
  - deskwt was first rerun with GIT_CONFIG_GLOBAL=/dev/null. That rerun failed 6 tests that write global git config ("could not lock config file /dev/null"), an artefact of the override. With the throwaway HOME only, deskwt exited 0.
  - None of the three packages is in a file the implementation commit 0925e2b99108 changed.
- **Mutations** were applied one at a time to the tree, run through the row's own command in the sandbox, then restored. After each restore, git diff over tools/ was empty and the row re-ran exit 0. All 11 mutants were killed: M1, M2, M3 (2), M4 (3), M5 (2), M6 (2).
- **Row 20 is withdrawn** in the Verify table and has no row here.


Risk-bearing literal values at bbf8e3516245. The diff touches deskkit, a risk-classed path, so the procedure runs even though the frontmatter's risk answers are all no. The values below were re-read at this commit. Each value is unchanged since the last run; only line numbers moved. Every entry bounds a read. A wrong value shortens a walk or clears Complete, and an edit plus a re-release undoes it. None gates a write, a credential or a destructive act.

RISK-VALUE: DERIVED — forgeChangeCommitsMaxPages = 3 @ tools/desk/internal/deskkit/forge_github.go:3298 — GitHub's pull-request commits list stops at 250 commits, which is 3 pages of 100. Completeness comes from reconciling the listed count with the change's own commit count, not from this bound. Mutation M1 shows that reconciliation is load-bearing.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxChangeCommitPage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:4580 — It follows the house's 25-page convention (25 × gitlabPerPage 100 = 2500 commits) and is not derived from any GitLab limit. The brief requires only that GitLab at the ceiling reads Complete=false (row 6, gitlab_page_ceiling), and it does. Reversible.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxNotePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:450 — The same 25-page convention, bounding both GitLab IssueStateEvents walks. The brief names no ceiling for these reads, and overflow clears Complete (row 9). Reversible.

RISK-VALUE: DERIVED — forgeMaxIssuePages = 100 @ tools/desk/internal/deskkit/forge_github.go:714, forgeIssuePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:709, gitlabMaxIssuePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:465, gitlabPerPage = 100 @ tools/desk/internal/deskkit/forge_gitlab.go:440 — These are the ListIssues bounds the brief states: GitHub 100 pages of 100, GitLab 25 pages of 100. Reaching either ceiling reads Incomplete, never absence (rows 5 and 21). forgeFilePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:510 is reused as the commits page size, which is GitHub's maximum per_page.

RISK-VALUE: DERIVED — GraphQL first:100 in ghListIssuesQuery @ tools/desk/internal/deskkit/forge_github.go:3076 and in ghIssueStateEventsQuery @ tools/desk/internal/deskkit/forge_github.go:3185 — 100 is GitHub's GraphQL connection maximum. Each connection is read with pageInfo.hasNextPage, and an overflow clears Complete (rows 5 and 9).

RISK-VALUE: DERIVED — allowedInvocationCeiling = 6 @ tools/desk/internal/forgeban/allowlist.go:94 — Unchanged. Row 16 pins it at 6 or less, so no forge-CLI permit was added.

No timeout, host, endpoint, file mode or credential literal was introduced. The only URLs and ids in the diff are test fixtures.

Verification-Attestation: medici-finance/assay#3041 run=93f668a3e2cdb1a7d26e618b275ece6ffb05188d541241474cbb3e47400d07ea source=bbf8e351624538c2a03159cd5a58116fb97fc293 brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=any

**VERIFY: PASS** — all 29 Verify rows pass at bbf8e3516245, and all 11 mutants are killed by their named tests. Qualifier: row 1 as written exited 1 in the network-off sandbox. The failures were in cmd/cellctl, internal/cellstop and cmd/deskwt: the sandbox refused to exec ps, one unix-socket path was too long, and deskwt hit the test timeout under full-suite load (alone in the same sandbox it passes). None of these packages is in the implementation's diff. Every touched package passed in that run, and the three packages pass outside the sandbox with a throwaway HOME.

Execution witness, written by statusgen verifyrun (v1.0.42) on this darwin host at bbf8e3516245, on the clean tree before the hand runs above. It exited 2. Rows 15 to 19 show pass exit=0. The 24 check:ci rows are could-not-run because its network sandbox is Linux-only. They are hand-run above.

Verification-Attestation: medici-finance/assay#3041 run=93f668a3e2cdb1a7d26e618b275ece6ffb05188d541241474cbb3e47400d07ea source=bbf8e351624538c2a03159cd5a58116fb97fc293 brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=any

### Non-implementer verifier run — 2026-10-21 assay-verifier-app[bot] @ 844b7807847c (claude-opus-5-5)

An input-changed re-verify on merged main at 844b7807847c (detached home, admitted by deskdispatch --check-verifier, issue #3898). The last verdict was PASS at bbf8e3516245. The implementation is still commit 0925e2b99108, the squash of #2363; the runner took no part in it. Prior Evidence sections above are left as they were.

- **How the rows ran.** Every row ran by its exact command from the Verify table, through /bin/bash under macOS sandbox-exec with a profile that denies all outbound network except loopback and unix sockets (proved first: curl to an outside host inside the sandbox exited 7, "Couldn't connect"). KUBECONFIG=/dev/null; scratch TMPDIR outside the home. Host load average was about 40 on 16 cores throughout.
- **Row 1** exited 1 in the sandbox. The four failing packages (cmd/cellctl, internal/cellstop, cmd/deskwt, cmd/muhar) are outside the implementation diff, and each failure names the sandbox (exec of /bin/ps refused) or the symlinked scratch path. All four passed in supplemental reruns outside the sandbox with a throwaway HOME and a real-path scratch TMPDIR. These reruns are diagnostic only: they discharge no row by themselves.
- **Mutations** were applied one at a time to the home, run through the row's own command in the sandbox, then restored from the saved bytes. After each restore, git status over tools/ was empty and the row re-ran exit 0. All 11 mutants were killed: M1, M2, M3 (2), M4 (3), M5 (2), M6 (2).
- **Row 20** is withdrawn in the Verify table and has no row here.


Risk-bearing literal values at 844b7807847c. The frontmatter risk answers are all no, but the diff touches deskkit, a risk-classed path, so the procedure runs. Enumeration covered the non-test diff of 0925e2b99108 under tools/desk plus the brief's Deliverables. Each value was re-read at this commit; every one is unchanged since the last run and only line numbers moved. Every entry bounds a read: a wrong value shortens a walk or clears Complete, and an edit plus a re-release undoes it.

RISK-VALUE: DERIVED — forgeChangeCommitsMaxPages = 3 @ tools/desk/internal/deskkit/forge_github.go:3560 — GitHub's pull-request commits list stops at 250 commits; with forgeFilePerPage = 100 (forge_github.go:532) that is 3 pages. Completeness comes from reconciling the listed count with the change's own commit count, not from this bound, and mutation M1 shows that reconciliation is load-bearing.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxChangeCommitPage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:4649 — follows the house 25-page convention (25 × gitlabPerPage 100 = 2500 commits) and comes from no GitLab limit. The brief requires only that GitLab at the ceiling reads Complete=false (row 6, gitlab_page_ceiling), and it does. Reversible. Question filed: #4012

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxNotePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:453 — the same 25-page convention, bounding both GitLab IssueStateEvents walks. The brief names no ceiling for these reads, and overflow clears Complete (row 9). Reversible. Question filed: #4012

RISK-VALUE: DERIVED — forgeMaxIssuePages = 100 @ tools/desk/internal/deskkit/forge_github.go:745, forgeIssuePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:740, gitlabMaxIssuePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:468, gitlabPerPage = 100 @ tools/desk/internal/deskkit/forge_gitlab.go:443 — these are the ListIssues bounds the brief states (GitHub 100 pages of 100, GitLab 25 pages of 100), and 100 is each forge's page-size maximum. A population past the ceiling reads Incomplete=true with PageCap set (row 5), and 1,200 issues come back whole (row 21).

RISK-VALUE: DERIVED — GraphQL first:100 in ghListIssuesQuery (labels connection) @ tools/desk/internal/deskkit/forge_github.go:3338 and in ghIssueStateEventsQuery (timelineItems and closedByPullRequestsReferences) @ tools/desk/internal/deskkit/forge_github.go:3447 — 100 is GitHub's GraphQL connection maximum. Each connection is read with pageInfo.hasNextPage, and an overflow clears Complete (rows 5 and 9).

RISK-VALUE: DERIVED — allowedInvocationCeiling = 6 @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged; row 16 pins it at 6 or less, so no forge-CLI permit was added.

No timeout, host, endpoint, file mode or credential literal was introduced. The only URLs and ids in the diff are test fixtures.

Verification-Attestation: medici-finance/assay#3898 run=8aafdd4d426db101a9db522e9b46a075297832e92ea88db4d92d2ebf93c7a02d source=844b7807847c25e5c96979e10dd85fccb08dcbf1 brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — 28 of 29 rows pass at 844b7807847c, and all 11 mutants are killed. Row 1 is could-not-check: the full `go test ./...` exited 1 in the network-off sandbox. The four failing packages are all outside the implementation diff, and the cause is environmental (ps exec denied, symlinked scratch TMPDIR). Diagnostic reruns outside the sandbox pass, but they are not acceptance credit. Row 1 needs a qualified Linux runner (blocker: #4010).

### Non-implementer verifier run — 2026-10-24 assay-verifier-app[bot] @ 385cb29e5682 (claude-opus-5-5)

A whole-table re-verify on merged main at 385cb29e5682 (detached home, admitted by deskdispatch --check-verifier, issue #4305), on the pinned verify-runner v1.0.59 image. Prior attempts: 2026-10-08, 2026-10-11 and 2026-10-15 were PASS (the last at bbf8e3516245), and 2026-10-21 at 844b7807847c was BLOCKED on row 1 only (the old sandbox instrument, #4010, since closed). No prior pass carries over here; every row ran again. The implementation is still commit 0925e2b99108, the squash of #2363, and the runner took no part in it. Prior Evidence sections above are left as they were.

- **How the rows ran.** Rows 1 to 14 and 21 to 30 are check:ci rows. They ran inside one closed admission bracket: the host opened the bracket, then statusgen v1.0.59 ran those rows with --sandbox=container-netns in a --network none container of the pinned image (digest on the Container-Image line below), with the home mounted read-only and the receipt mounted read-only, and then the host closed the bracket. The witness bytes below are the closed witness file, unedited; statusgen verifyrun --bracket-digest reports verdict=match for it. Rows 15 to 19 are host rows (git history, repo files, the board lint). They ran on the host through statusgen verifyrun --rows 15,16,17,18,19 while the home was still clean, before the bracket opened, and their table follows the bracket. Row outputs, as read by hand: row 15 printed 4; row 16 printed allowedInvocationCeiling = 6; row 17 printed NO-STATUSGEN-OR-WORKFLOW-CHANGE; row 18 printed LINT: PASS; row 19 printed summary: 12 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing. KUBECONFIG=/dev/null throughout, and every scratch file lived outside the home.
- **Uncredited envelope steps, disclosed.** Before the bracket opened, one offline container run of the same image warmed a Go build cache (go build ./... and a compile-only go test -run '^$' ./... in tools/desk, exit 0, about 16 minutes). No Verify row ran in it. After the bracket closed, one diagnostic rerun of row 1's command ran in the same container setup to read the per-package failures. Neither run is acceptance credit.
- **Row 1** exited 1 in the container (witness hash sha256:cdb36c1bbcb3). The diagnostic rerun showed 104 ok package lines and 14 FAIL packages: cmd/cellctl, cmd/deskboard, cmd/deskdispatch, cmd/deskevidence, cmd/deskgit, cmd/deskmerge, cmd/deskpr, cmd/deskpreflight, cmd/deskwt, cmd/muhar, cmd/scanloop, internal/deskkit, internal/regression and internal/reviewtest. cmd/deskread and internal/forgeban are ok. Three environment causes account for the failures. (a) The container sees the home as a linked worktree whose gitdir is not mounted (by design), so tests that run git against the source tree fail with "fatal: gitfile does not point to a valid repository: /work/.git" (23 occurrences). (b) The lane injects the verifier commit identity into git's environment, so fixtures that pin their own roster identity refuse: "Evidence attribution rejected: address <verifier-noreply-address> roster pins the verifier role to id 300000005" (7 occurrences), and "publish-identity: commit … is authored by assay-verifier-app[bot] … but role "worker" publishes as …" (10 occurrences). (c) Ten packages hit "panic: test timed out after 10m0s" under amd64 emulation on an overloaded host; internal/deskkit timed out as TestPushTransportRefusesPushInsteadOfRewrittenToSSH started. Every failing test in internal/deskkit (TestCredHelperChainRealGit, TestCredChainGitParity, TestCredChainHostlessMatchesGit, TestPubRange*, TestPubSourceSnapshot, TestDefaultPublishCommitsReadsRange) lives in a test file the implementation commit did not touch. Every test the implementation commit added or changed that a Verify row selects passed in this same container through rows 2 to 14 and 21 to 30. Five such tests are selected by no row, all in internal/deskkit. Two were added: TestIssueStateEventsRepoUnresolvedIsIncomplete and TestGitHubGraphQLErrorIsUnverifiable. Three were changed: TestForgeGitlabTypedReadRoutesOnKind, TestOutboundForgeWrapsEveryWriteMethod (through its obClass map) and TestVerifierAttestationGitLabIssueContract. Their only container run was row 1, where internal/deskkit timed out first, so these five have no container result. Main CI at 385cb29e5682 tests every tools/desk package once across `build-test-shard (desk-1|desk-2|desk-3|rest)`, and all four succeeded (run 40111602660); that is corroboration, not a witness. (This sentence was corrected by the verify desk after review; the verifier's first wording overclaimed coverage.) The host's 1-minute load average was about 97 on 16 cores during the bracket (the coordinator's reading), and 39.13 and 38.56 just before the mutation runs. Row 1 is therefore could-not-check on this instrument, not a failure of the deliverable.
- **Mutations** were applied one at a time to a scratch export of 385cb29e5682 outside the home, by an exact single-occurrence replacement. Each mutant ran through its row's own test command in a --network none container of the same image, and then the file was restored. After each restore the file's sha256 matched the original, and the row re-ran exit 0. The runs started at 19:06:57Z, once the 1-minute load had fallen to 31.21. All 11 mutants were killed, and each with exit 1 against an unmutated exit 0. M1 (row 13) was killed on the 250-of-300 case: "got Complete=true with 250 SHAs". M2 (row 14) was killed on the open change's test-merge sha: got "eee888". M3a and M3b (row 24) were killed on the reopened-issue case, GitHub and GitLab. M4a, M4b and M4c (row 25) were killed on the null-fork case: CrossRepo="same", the GitLab fork read as the base, and the deleted fork read as the base. M5a (row 28) was killed on the absent-update-time case, and M5b on the null-merged case. M6a and M6b (row 30) were killed on the change-target case: the issue target was read, and a refused change was retried as an issue read.
- **Row 20** is withdrawn in the Verify table and has no row here.

Tree-Digest: sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104
Container-Image: sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e
Verification-Attestation: medici-finance/assay#4305 run=ccce1107e837db148d751ca923f0680dbed38d896c17b1fdfb473cb79924b8a3 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ccce1107e837db148d751ca923f0680dbed38d896c17b1fdfb473cb79924b8a3 source=385cb29e5682dcb9a886b298076f722b4823ec1b tree=sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104 witness=sha256:719b7547803379bb9f50e1b16ef10ad1b6fd8b51e4e8a7b3d328660db22ff083 opened=2026-10-24T17:54:49Z closed=2026-10-24T18:34:14Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#4305 run=ccce1107e837db148d751ca923f0680dbed38d896c17b1fdfb473cb79924b8a3 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=strong

Risk-bearing literal values at 385cb29e5682. The frontmatter risk answers are all no, but the diff touches deskkit, which is a risk-classed path, so the procedure runs. The enumeration covered the non-test diff of 0925e2b99108 under tools/desk plus the brief's Deliverables. Each value was re-read at this commit. Every one is unchanged since the last run; only line numbers moved. Every entry bounds a read; none is a timeout, host, mode or credential.

RISK-VALUE: DERIVED — forgeChangeCommitsMaxPages = 3 @ tools/desk/internal/deskkit/forge_github.go:3740 — GitHub's pull-request commits list stops at 250 commits, and with forgeFilePerPage = 100 (forge_github.go:534) that is 3 pages. Completeness comes from reconciling the listed count with the change's own commit count, not from this bound. Mutation M1 shows that the reconciliation is load-bearing.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxChangeCommitPage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:4817 — follows the house 25-page convention (25 × gitlabPerPage 100 = 2500 commits) and comes from no GitLab limit. The brief requires only that GitLab at the ceiling reads Complete=false (row 6, gitlab_page_ceiling), and it does. Reversible. Question filed: #4012

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxNotePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:475 — the same 25-page convention, bounding both GitLab IssueStateEvents walks. The brief names no ceiling for these reads, and an overflow clears Complete (row 9). Reversible. Question filed: #4012

RISK-VALUE: DERIVED — forgeMaxIssuePages = 100 @ tools/desk/internal/deskkit/forge_github.go:751, forgeIssuePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:746, gitlabMaxIssuePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:490, gitlabPerPage = 100 @ tools/desk/internal/deskkit/forge_gitlab.go:465 — the ListIssues bounds the brief states (GitHub: 100 pages of 100; GitLab: 25 pages of 100). Reaching either ceiling clears Complete (row 5, github_page_ceiling and gitlab_page_ceiling).

RISK-VALUE: DERIVED — GraphQL first:100 in ghListIssuesQuery (labels connection) @ tools/desk/internal/deskkit/forge_github.go:3518 and in ghIssueStateEventsQuery (timelineItems and closedByPullRequestsReferences) @ tools/desk/internal/deskkit/forge_github.go:3627 — 100 is GitHub's GraphQL connection maximum. Each connection is read with pageInfo.hasNextPage, and an overflow clears Complete (rows 5 and 9).

RISK-VALUE: DERIVED — allowedInvocationCeiling = 6 @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged; row 16 pins it at 6 or less, so no forge-CLI permit was added.

No timeout, host, endpoint, file mode or credential literal was introduced. The only URLs and ids in the diff are test fixtures.

**VERIFY: BLOCKED** — 28 of 29 rows pass at 385cb29e5682 on the pinned v1.0.59 container lane, and all 11 mutants are killed. Row 1 is could-not-check: the full go test ./... exited 1 in the container. All 14 failing packages fail for environment reasons: the worktree gitdir is not mounted, the lane injects the verifier identity against the fixtures' pinned roster ids, and packages hit 10-minute timeouts under amd64 emulation at a host load of about 97 on 16 cores. None of the failing tests is in a file the implementation commit changed. Row 1 needs an instrument that can run the whole tools/desk suite (blockers: #4327, #4322, #4338, #4323).
### Non-implementer verifier run — 2026-10-30 assay-verifier-app[bot] @ 7b0fa99b57c3 (claude-opus-5-5)

A whole-table re-verify on merged main at 7b0fa99b57c3 (detached home, admitted by deskdispatch --check-verifier, issue #4927). The runner took no part in the implementation. Prior Evidence sections above are left as they were.

- **How the rows ran.** Rows 1 to 14 and 21 to 30 are check:ci rows. They ran inside one closed admission bracket: the host opened the bracket at 00:49:28Z, then statusgen v1.0.66 ran those rows with --sandbox=container-netns in a --network none container of the pinned verify-runner image for linux/arm64 (digest on the Container-Image line below). The home, the repository's git directory and the receipt were mounted read-only, the witness directory and a Go build cache were the only writable mounts, and the environment carried KUBECONFIG=/dev/null and GOPROXY=off and no forge token. The host closed the bracket at 01:09:08Z. A first container start inside the bracket was stopped within a minute, before it wrote any witness, because its environment carried a Go module flag that the pinned image does not set; the run was restarted once, with the same receipt and a fresh witness path. The witness bytes below are the closed witness file, unedited, and statusgen verifyrun --bracket-digest reports verdict=match for it. Rows 15 to 19 are host rows (git history, repo files, the board lint). They ran on the host through statusgen verifyrun --rows 15,16,17,18,19 while the home was still clean, before the bracket opened, and their table follows the bracket. Row outputs, as read by hand: row 15 printed 4; row 16 printed allowedInvocationCeiling = 6; row 17 printed NO-STATUSGEN-OR-WORKFLOW-CHANGE; row 18 printed LINT: FAIL 1 problem(s); row 19 printed a summary line matching its corroborated, 0 disproved assertion. Every scratch file lived outside the home.
- **Uncredited envelope steps, disclosed.** Before the bracket opened, one offline container run of the same image warmed the Go build cache (go build ./... and a compile-only go test -run '^$' ./... in tools/desk, exit 0, 00:45:51Z to 00:48:50Z). No Verify row ran in it. The mutation runs below ran in separate containers on a scratch export outside the home while the bracket was open (00:50:56Z to 00:56:18Z); they never touched the home or the witness. After the bracket closed, one diagnostic rerun of row 1's command ran in the same image with --network none and the home read-only, to read the per-package failures. None of these runs is acceptance credit.
- **Row 1** exited 1 in the container (witness hash sha256:ffd1c236f33c). The diagnostic rerun showed 111 ok package lines and 11 FAIL packages: cmd/deskdispatch, cmd/deskfile, cmd/deskinbox, cmd/deskperf, cmd/deskpreflight, cmd/desksourceguard, cmd/desktoken, cmd/deskwt, cmd/scanloop, internal/cellcache and internal/deskkit. cmd/deskread and internal/forgeban are ok. The failures are environmental. (a) The container runs as root, so fixtures that make a directory or file unreadable or unwritable cannot: cmd/desktoken (TestGitLabRotateRefusesBeforeRotatingWhenCustodyDirIsUnwritable, TestGitLabWriteFailureLockout), cmd/scanloop (TestClassify_UnreadableLocalStateRoutesToJudgment), internal/cellcache (TestCacheAdmitTakesLock/unreadable_report, TestAdmitRecordedLockedPath) and internal/deskkit, where the only failing test is TestReviewCallerRollback: its pr-monitor shell suite reported 128 passed and 1 failed, the failing case being the one that expects a surviving prior artifact in an unwritable directory to be rejected. (b) The image lacks tools or platforms the tests assume: cmd/deskinbox (TestParityWalk and TestParityHTMLLoginShapes run a jq program that uses scan/2, which the image's jq does not define), and cmd/desksourceguard (TestDefaultPlatform: linux-arm64 is not a published platform, related to #4784). (c) Tests reach outside the hermetic lane: cmd/deskperf (TestV4ReadReportFlow builds a binary and tries a module download with the network off) and cmd/deskpreflight (TestRealFixtures and TestRealRepo_GitStorageIsOutOfScope run a nested statusgen --lint that refuses its configuration without the ambient roster, the #4322 class). (d) cmd/deskdispatch, cmd/deskfile and cmd/deskwt hit "panic: test timed out after 10m0s" at a host 1-minute load average of about 25 to 38. No failing test lives in a file the implementation commit 0925e2b99108 changed, and every test a Verify row selects passed in this same container through rows 2 to 14 and 21 to 30. Row 1 is therefore could-not-check on this instrument, not a failure of the deliverable.
- **Row 18** exited 1. The board lint reports exactly one PROBLEM, and it belongs to another brief: "desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required". No PROBLEM names forge-neutral/33. Main's lint is red on that brief for every verifier until #4823 is resolved, so row 18 is could-not-check here, not a failure of this deliverable.
- **Mutations** were applied one at a time to a scratch export of 7b0fa99b57c3 outside the home, by an exact single-occurrence replacement. Each mutant ran through its row's own test command in a --network none container of the same image. The unmutated rows 13, 14, 24, 25, 28 and 30 each exited 0 first. After each mutant the file was restored, its sha256 matched the original, and the row re-ran exit 0. All 11 mutants were killed, each with exit 1. M1 (row 13) was killed on the 250-of-300 case: "got Complete=true with 250 SHAs". M2 (row 14) was killed on the open change's test-merge sha: got "eee888". M3a and M3b (row 24) were killed on the reopened-issue case, GitHub and GitLab. M4a, M4b and M4c (row 25) were killed on the null-fork case: CrossRepo="same", the GitLab fork read as the base repository, and the deleted fork. M5a (row 28) was killed on the absent-update-time case, and M5b on the null-merged case. M6a and M6b (row 30) were killed on the change-target case: the issue target was read, and a refused change was retried as an issue read.
- **Row 20** is withdrawn in the Verify table and has no row here.

Tree-Digest: sha256:4d935a8ba03ccc9483f5f95ca1c84bfe140f0f4aaf8ac9035bb21ad4487e91f0
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#4927 run=78bf956f590ff91576a3b54da7d65d8f49d3a6841729899078536fa61fd47b2d source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=78bf956f590ff91576a3b54da7d65d8f49d3a6841729899078536fa61fd47b2d source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 tree=sha256:4d935a8ba03ccc9483f5f95ca1c84bfe140f0f4aaf8ac9035bb21ad4487e91f0 witness=sha256:892a797810bfb46bb8ae7b2a3711ebdba40e0e0ab3a59500353aec44e876c373 opened=2026-10-30T00:49:28Z closed=2026-10-30T01:09:08Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#4927 run=78bf956f590ff91576a3b54da7d65d8f49d3a6841729899078536fa61fd47b2d source=7b0fa99b57c3866c6d12d1cb2cebe0247e12ff09 brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=strong

Risk-bearing literal values at 7b0fa99b57c3. The frontmatter risk answers are all no, but the diff touches deskkit, which is a risk-classed path, so the procedure runs. The enumeration covered the non-test diff of 0925e2b99108 under tools/desk plus the brief's Deliverables. Each value was re-read at this commit. Every one is unchanged since the last run; only line numbers moved. Every entry bounds a read; none is a timeout, host, mode or credential.

RISK-VALUE: DERIVED — forgeChangeCommitsMaxPages = 3 @ tools/desk/internal/deskkit/forge_github.go:3746 — GitHub's pull-request commits list stops at 250 commits, and with forgeFilePerPage = 100 (forge_github.go:544) that is 3 pages. Completeness comes from reconciling the listed count with the change's own commit count, not from this bound. Mutation M1 shows that the reconciliation is load-bearing.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxChangeCommitPage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:4817 — follows the house 25-page convention (25 × gitlabPerPage 100 = 2500 commits) and comes from no GitLab limit. The brief requires only that GitLab at the ceiling reads Complete=false (row 6, gitlab_page_ceiling), and it does. Reversible. Question filed: #4012

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxNotePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:475 — the same 25-page convention, bounding both GitLab IssueStateEvents walks. The brief names no ceiling for these reads, and an overflow clears Complete (row 9). Reversible. Question filed: #4012

RISK-VALUE: DERIVED — forgeMaxIssuePages = 100 @ tools/desk/internal/deskkit/forge_github.go:761, forgeIssuePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:756, gitlabMaxIssuePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:490, gitlabPerPage = 100 @ tools/desk/internal/deskkit/forge_gitlab.go:465 — the ListIssues bounds the brief states (GitHub: 100 pages of 100; GitLab: 25 pages of 100). Reaching either ceiling clears Complete (row 5, github_page_ceiling and gitlab_page_ceiling).

RISK-VALUE: DERIVED — GraphQL first:100 in ghListIssuesQuery (labels connection) @ tools/desk/internal/deskkit/forge_github.go:3524 and in ghIssueStateEventsQuery (timelineItems and closedByPullRequestsReferences) @ tools/desk/internal/deskkit/forge_github.go:3633 — 100 is GitHub's GraphQL connection maximum. Each connection is read with pageInfo.hasNextPage, and an overflow clears Complete (rows 5 and 9).

RISK-VALUE: DERIVED — allowedInvocationCeiling = 6 @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged; row 16 pins it at 6 or less, so no forge-CLI permit was added.

No timeout, host, endpoint, file mode or credential literal was introduced. The only URLs and ids in the diff are test fixtures.

**VERIFY: BLOCKED** — 27 of 29 rows pass at 7b0fa99b57c3 on the pinned v1.0.66 linux/arm64 container lane, and all 11 mutants are killed. Row 1 is could-not-check: the full go test ./... exited 1 in the container, and all 11 failing packages fail for environment reasons (the container runs as root and defeats permission fixtures, the image lacks a jq with scan/2 and linux-arm64 is not a published platform, two tests reach for the network or the ambient roster, and three packages hit 10-minute timeouts on a loaded host). None of the failing tests is in a file the implementation commit changed. Row 18 is could-not-check: main's board lint is red on one PROBLEM in another brief, desktools-v2/65, and none names this brief. Blockers: #4322 for row 1 and #4823 for row 18.
### Non-implementer verifier run — 2026-11-13 assay-verifier-app[bot] @ f9c836b11e51 (claude-opus-5-5)

A whole-table re-verify on merged main at f9c836b11e51 (detached home, admitted by deskdispatch --check-verifier, issue #6374). The runner took no part in the implementation. The Verify table re-derives from base to 29 rows with none author-added. Since the 2026-10-30 run the brief changed only by that run's Evidence, and two test files this brief's rows select changed: forge_brief33_test.go gained cases with forge-neutral/18, and deskread_brief33_test.go had a comment reworded. Prior Evidence sections above are left as they were.

- **How the rows ran.** Rows 1 to 14 and 21 to 30 are check:ci rows. They ran inside one closed admission bracket: the host opened the bracket at 04:15:36Z, then statusgen v1.0.83 ran those rows with --sandbox=container-netns in a --network none container of the pinned verify-runner image for linux/arm64 (digest on the Container-Image line below), 04:15:36Z to 04:22:14Z. The home, the repository's git directory, the receipt and the Go module cache were mounted read-only (module cache digest on the Module-Cache line below); the witness directory and a tmpfs for /tmp were the only writable mounts. The environment carried KUBECONFIG=/dev/null, GOPROXY=off, no forge credential, and a global git config file copied into the container's own home through GIT_CONFIG_GLOBAL. The host closed the bracket at 04:22:17Z. The witness bytes below are the closed witness file, unedited, and statusgen verifyrun --bracket-digest reports verdict=match for it. Rows 15 to 19 are host rows (git history, repo files, the board lint). They ran on the host through statusgen verifyrun --rows 15,16,17,18,19, offline and with a minimal PATH, while the home was still clean, before the bracket opened (04:13:48Z to 04:14:58Z), and their table follows the bracket. Row outputs, as read by hand: row 15 printed 4; row 16 printed allowedInvocationCeiling = 6; row 17 printed NO-STATUSGEN-OR-WORKFLOW-CHANGE; row 18 printed LINT: FAIL 3 problem(s); row 19 printed "summary: 12 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". Every scratch file lived outside the home, and the home's git status was empty after the bracket.
- **Uncredited envelope steps, disclosed.** The mutation runs below ran on the host against a scratch export outside the home while the bracket was open (04:20:09Z to 04:22:02Z), offline (GOPROXY=off) with a minimal PATH and a separate module cache; they never touched the home or the witness. After the bracket closed, two diagnostic reruns of row 1's command ran in the same image with --network none and the home read-only, to read the per-package failures: the first with the bracket's environment unchanged (04:22:44Z to 04:28:59Z), the second identical except that GIT_CONFIG_GLOBAL was unset (04:29:48Z to 04:36:54Z). None of these runs is acceptance credit.
- **Row 1** exited 1 in the container (witness hash sha256:c0ef3ae24eeb). The first diagnostic rerun, in the bracket's environment, showed 113 ok package lines and 14 FAIL packages: cmd/cellctl, cmd/deskevidence, cmd/deskinbox, cmd/deskperf, cmd/deskpushguard, cmd/desksourceguard, cmd/deskwt, cmd/writeguard, internal/deskkit, internal/gitexec, internal/gitmaintenance, internal/gitquiet, internal/hotspot and internal/loopengine. Most of them are one lane artifact: cmd/deskwt's TestMaintenanceHookPolicy/configured-global runs git config --global to set core.hooksPath to a temporary fixture. The test isolates HOME, but GIT_CONFIG_GLOBAL takes precedence over HOME, so the write lands in the lane's shared global config file, and every later git init, fetch or clone in other packages fails with exit 128 on the missing hook directory. Two failing tests in internal/deskkit sit in files the implementation commit 0925e2b99108 touched, TestOutboundConformance and TestWorkerAttestationGitLabIssueContract, and both fail this way. The second diagnostic rerun, with GIT_CONFIG_GLOBAL unset, showed 124 ok package lines and 3 FAIL packages, all environmental: cmd/deskinbox (TestParityWalk and TestParityHTMLLoginShapes run a jq program that uses scan/2, which the image's jq-1.6 does not define), cmd/deskperf (TestV4ReadReportFlow builds a binary that needs a module download, refused under GOPROXY=off) and cmd/desksourceguard (TestDefaultPlatform: linux-arm64 is not a published platform, related to #4784). internal/deskkit and cmd/deskread are ok in that run. No test in a file the implementation commit changed fails there, and every test a Verify row selects passed in the credited container through rows 2 to 14 and 21 to 30. Row 1 is therefore could-not-check on this instrument, not a failure of the deliverable (the #4683 lane class).
- **Row 18** exited 1. The board lint reports three PROBLEMs, and each belongs to another brief: desk-tools/37, desktools-v2/65 and forge-neutral/54, each "protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required". No PROBLEM names forge-neutral/33. Main's lint is red on those briefs for every verifier until #4823 is resolved, so row 18 is could-not-check here, not a failure of this deliverable.
- **Mutations** were applied one at a time to a scratch export of f9c836b11e51 outside the home, by an exact single-occurrence replacement. Each mutant ran through its row's own test command. The unmutated rows 13, 14, 24, 25, 28 and 30 each exited 0 first. After each mutant the file was restored, it compared byte-identical to the original, and the row re-ran exit 0. All 11 mutants were killed, each with exit 1. M1 (row 13) was killed on the 250-of-300 case: "got Complete=true with 250 SHAs". M2 (row 14) was killed on the open change's test-merge sha: got "eee888". M3a and M3b (row 24) were killed on the reopened-issue case, GitHub and GitLab. M4a, M4b and M4c (row 25) were killed on the null-fork case: CrossRepo="same", the GitLab fork read as the base repository, and the deleted fork's head repository filled in. M5a (row 28) was killed on the absent-update-time case, and M5b on the null-merged case. M6a and M6b (row 30) were killed on the change-target case: the issue target was read, and a refused change was retried as an issue read.
- **Row 20** is withdrawn in the Verify table and has no row here.

Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6374 run=4e3529326f8cee6c3aa28647747531263c045ed023a55fb637db82ca3c9f2bac source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4e3529326f8cee6c3aa28647747531263c045ed023a55fb637db82ca3c9f2bac source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:6700d8c6cbf27f19d735409d8a648356c14125666b9d9c5cbb4594d93d69a9dc opened=2026-11-13T04:15:36Z closed=2026-11-13T04:22:17Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#6374 run=4e3529326f8cee6c3aa28647747531263c045ed023a55fb637db82ca3c9f2bac source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/forge-neutral/brief-33-forge-reads-for-statusgen-s-remaining-sites.md model=claude-opus-5-5 tier=strong

Risk-bearing literal values at f9c836b11e51. The frontmatter risk answers are all no, but the diff touches deskkit, which is a risk-classed path, so the procedure runs. The enumeration covered the non-test diff of 0925e2b99108 under tools/desk plus the brief's Deliverables. Each value was re-read at this commit. Every one is unchanged since the last run; only line numbers moved. Every entry bounds a read; none is a timeout, host, mode or credential.

RISK-VALUE: DERIVED — forgeChangeCommitsMaxPages = 3 @ tools/desk/internal/deskkit/forge_github.go:4044 — GitHub's pull-request commits list stops at 250 commits, and with forgeFilePerPage = 100 (forge_github.go:582) that is 3 pages. Completeness comes from reconciling the listed count with the change's own commit count, not from this bound. Mutation M1 shows that the reconciliation is load-bearing.

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxChangeCommitPage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:5021 — follows the house 25-page convention (25 × gitlabPerPage 100 = 2500 commits) and comes from no GitLab limit. The brief requires only that GitLab at the ceiling reads Complete=false (row 6, gitlab_page_ceiling), and it does. Reversible. Question filed: #4012

RISK-VALUE: NAMED, NOT DERIVED — gitlabMaxNotePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:475 — the same 25-page convention, bounding both GitLab IssueStateEvents walks. The brief names no ceiling for these reads, and an overflow clears Complete (row 9). Reversible. Question filed: #4012

RISK-VALUE: DERIVED — forgeMaxIssuePages = 100 @ tools/desk/internal/deskkit/forge_github.go:810, forgeIssuePerPage = 100 @ tools/desk/internal/deskkit/forge_github.go:797, gitlabMaxIssuePage = 25 @ tools/desk/internal/deskkit/forge_gitlab.go:490, gitlabPerPage = 100 @ tools/desk/internal/deskkit/forge_gitlab.go:465 — the ListIssues bounds the brief states (GitHub: 100 pages of 100; GitLab: 25 pages of 100). Reaching either ceiling clears Complete (row 5, github_page_ceiling and gitlab_page_ceiling).

RISK-VALUE: DERIVED — GraphQL first:100 in ghListIssuesQuery (labels connection) @ tools/desk/internal/deskkit/forge_github.go:3822 and in ghIssueStateEventsQuery (timelineItems and closedByPullRequestsReferences) @ tools/desk/internal/deskkit/forge_github.go:3931 — 100 is GitHub's GraphQL connection maximum. Each connection is read with pageInfo.hasNextPage, and an overflow clears Complete (rows 5 and 9).

RISK-VALUE: DERIVED — allowedInvocationCeiling = 6 @ tools/desk/internal/forgeban/allowlist.go:94 — unchanged; row 16 pins it at 6 or less, so no forge-CLI permit was added.

No timeout, host, endpoint, file mode or credential literal was introduced. The only URLs and ids in the diff are test fixtures.

**VERIFY: BLOCKED** — 27 of 29 rows pass at f9c836b11e51 on the pinned v1.0.83 linux/arm64 container lane, and all 11 mutants are killed. Row 1 is could-not-check: the full go test ./... exited 1 in the container; in the bracket's environment one deskwt test writes the lane's shared global git config and breaks git fixtures in later packages, and with that variable unset only three packages fail, all for environment reasons (the image's jq lacks scan/2, one test needs a module download with the network off, and linux-arm64 is not a published platform). None of the failing tests in that run is in a file the implementation commit changed. Row 18 is could-not-check: main's board lint is red on three PROBLEMs in other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54), and none names this brief. Blockers: #4683 for row 1 and #4823 for row 18.

## Review
Gate: model (from frontmatter; all four risk answers no). The reviewer records the verdict
and date in the stream README table. The reviewer also confirms three things from the diff:
- no file under `statusgen/` or `.github/workflows/` changed;
- `deskread`'s identity resolution is untouched;
- no kind or field maps an author type or an edit flag into an accept or refuse outcome, and
  the change target only selects which thread is read.

The first two keep this brief independent of #2253. The third keeps every control decision in
forge-neutral/35, under its human gate.
