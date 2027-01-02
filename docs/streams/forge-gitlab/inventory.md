# forge-gitlab/01 — forge-operation inventory

The op → tool → call-site inventory the `Forge` interface (`tools/desk/internal/deskkit/forge.go`)
is defined FROM (brief-01 task 1). Two facts drive the shape of the seam:

1. **Two transports reach the forge today.** The App/service-identity tools
   (`deskpost`, `deskevidence`, `deskrelease`, `desktoken`, `deskadvisory`) construct GitHub
   REST/GraphQL requests directly over `net/http`. The coordination tools (`deskpr`,
   `deskfile`, `deskclose`, `deskboard`, `deskdigest`, …) shell out to the `gh` CLI. The
   brief's Verify item 2 (`grep api.github.com tools/desk/cmd == 0`) targets the FIRST group —
   the direct host-literal construction — so the extraction lifts the host literal into the
   forge module (`deskkit.GitHubAPIBase`) and the operation behavior into the `github`
   implementation (`forge_github.go`), pinned by goldens.
2. **Token minting and the wrappers stay OUT of the interface.** App-JWT / PAT minting is the
   identity layer (spec §2, §5) — a `Forge` receives an already-minted token. Budgets, rate
   limiting, breakers, and body/secret checks WRAP the interface (spec §6) and never move into
   an implementation.

## The `Forge` interface — method set (frozen)

One row per method of `deskkit.Forge`. This table is the dereference target for Verify item 4
(`go doc ./tools/desk/internal/deskkit Forge` must match these rows). Concept mapping to
GitLab (spec §6) is recorded per row for brief 02.

The `gitlab impl` column is the brief-02 tick: `implemented` means `forge_gitlab.go` covers the
operation AND `forge_gitlab_test.go` carries at least one golden-pinned contract case for it —
a pairing `TestForgeGitlabCoverage` reconciles against this very table, so a row cannot be
ticked without a case behind it.

| # | Method | Frozen op (spec §6) | GitHub impl (extracted from) | GitLab mapping (brief 02) | gitlab impl |
|---|--------|--------------------|------------------------------|---------------------------|-------------|
| 1 | `GetPullRequest(repo, number)` | read change (supports flip + checks) | `deskpost` `getPR` (`GET /repos/{o}/{r}/pulls/{n}`) | `GET /projects/:id/merge_requests/:iid`; `changes_count` → `ChangedFiles` (a truncated `N+` reports `N+1`, so it can only fail closed) | implemented |
| 2 | `GetIssue(repo, number)` | resolve number kind | `deskpost` `getIssue` / `deskclose` `fetchItem` (`GET /issues/{n}`) | `GET /projects/:id/issues/:iid` AND `…/merge_requests/:iid` — separate IID sequences make a bare number ambiguous, so both are probed and a both-resolve is refused | implemented |
| 3 | `ReviewsAtHead(repo, number)` | read reviews at head | `deskpost` `listReviews` (`GET /pulls/{n}/reviews`, paginated, chronological) | MR approvals + notes. The head-pin comes from `reset_approvals_on_push` (approvals) and the diff-version timestamp (notes), and is left unset where neither establishes it. A note's review STATE is its verdict line reduced by `VerdictNoteState` — **both** lanes, since two of the three verdicts `deskpost` submits are REQUEST_CHANGES: `Verdict: request-changes` AND `Security-Review: fail` are CHANGES_REQUESTED, `Verdict: approve` is APPROVED, and `Security-Review: pass` stays COMMENTED (it is submitted as COMMENT so a security all-clear cannot erase a standing correctness rejection). The notes walk is pinned newest-first so the page cap drops the OLDEST, and the result is returned in **ascending submitted order**, approvals interleaved — the order the interface promises and every last-wins reduction depends on (#1124) | implemented |
| 4 | `ListChangedFiles(repo, number)` | read change files (risk gate) | `deskpost` `listFiles` (`GET /pulls/{n}/files`, paginated, rename-aware) | `GET /merge_requests/:iid/diffs` (paginated; `changes` is the deprecated single-shot form) | implemented |
| 5 | `ChecksAtHead(repo, sha)` | read checks at head | `deskpost` `combinedStatusAt` + `checkRunsAt` (both rollups, paginated) | commit `status` → combined state; `/statuses` → statuses PLUS the head pipeline itself as the `pipeline` status context (the name op 20 requires, from one shared constant — issue #1125); last pipeline's JOBS → check-runs, an `allow_failure: true` job's failure mapped to the neutral conclusion so it cannot contradict the green pipeline it belongs to. A pipeline stamped with another SHA is not mapped (could-not-check, never a borrowed pass). External status checks are MR-scoped and stay for the Ultimate lane | implemented |
| 6 | `IssueReactions(repo, number)` | read reactions/awards | `deskpost` `IssueReactions` / `deskkit.HTTPRepoInfoFetcher` (squirrel-girl, single page) | award emoji, with names mapped to GitHub's reaction vocabulary and the human/bot discriminator resolved from the users API (never defaulted) | implemented |
| 7 | `RepoVisibility(repo)` | repo visibility gate | `deskpost` `RepoVisibility` / `deskkit.HTTPRepoInfoFetcher` (`GET /repos/{o}/{r}`) | `GET /projects/:id` `.visibility` (`internal` passes through) | implemented |
| 8 | `CreateDraftChange(repo, in)` | create draft change | `deskpr` `gh pr create --draft` → REST `POST /pulls` `draft:true` | `Draft:` MR (`POST /merge_requests`), refused if it does not come back marked draft | implemented |
| 9 | `PostComment(repo, number, body)` | comment | `deskpost` `postComment` (`POST /issues/{n}/comments`) | MR/issue note, routed by the same kind resolution as op 2 | implemented |
| 10 | `PostReview(repo, number, in)` | approve/review | `deskpost` `postReview` (`POST /pulls/{n}/reviews`, head-pinned) | note first, then `POST /approve` with `sha` (server-validated); REQUEST_CHANGES = note + unapprove. The NOTE is the verdict object on both events — GitLab has no native request-changes object, and its unapprove only revokes a grant, so the standing rejection is the reviewer's newest verdict note, which op 3 must read back as CHANGES_REQUESTED (#1124) | implemented |
| 11 | `MarkReadyForReview(nodeID)` | flip draft | `deskpost` `markReadyForReview` (GraphQL mutation) | clear the `Draft:` prefix via `PUT`; the node id is the backend-minted `gitlab:<owner>/<name>!<iid>` | implemented |
| 12 | `FileIssue(repo, in)` | file issue | `deskfile` `gh issue create` → REST `POST /issues` | `POST /projects/:id/issues` | implemented |
| 13 | `CloseIssue(repo, number, reason)` | close issue | `deskclose`/`deskfile` `gh issue close` → REST `PATCH /issues/{n}` `state:closed` | `PUT /issues/:iid` `state_event:close`; the reason has no GitLab field and is recorded as a note | implemented |
| 14 | `PushTransportHint(repo)` | push-transport hints | `x-access-token` https + inline credential.helper (no token-in-URL) | `oauth2` username + inline credential.helper, host from the configured instance | implemented |
| 15 | `DeleteRef(repo, ref)` | delete one git ref | `DELETE /repos/{o}/{r}/git/refs/{ref}` (git-data refs) — replaces `fanoutloop`'s `gh api -X DELETE repos/…/git/refs/dispatch/…` | `DELETE /projects/:id/repository/branches/:branch` (Branches API, **Tier: Free**). GitLab CE exposes NO general ref-delete endpoint, so only the `heads/<branch>` namespace maps; every other namespace is a could-not-check REFUSAL naming the gap, never a silent success | implemented |

| 16 | `ListLabelEvents(repo, number)` | read label applications/removals with their actor | `deskpost` `listLabelEvents` / `deskflip` `readLabelEvents` (`GET /issues/{n}/timeline`, paginated, `labeled` and `unlabeled` events) | `GET /merge_requests/:iid/resource_label_events`, `action:add` and `action:remove`; an event whose label was since deleted comes back unnamed and is dropped (a stamp nobody can name attests to nothing) | implemented |
| 17 | `ListComments(repo, number)` | read comments (identity + marker + hidden state) | `deskreply` `--workpad` comment list (GraphQL `comments(first:100)` — REST carries no `isMinimized`) | `GET /merge_requests/:iid/notes` ordered `created_at asc`; SYSTEM notes dropped (GitLab lists its own activity beside human comments); `Minimized` is false because GitLab has no minimise feature — exact, not defaulted; `URL` is empty because GitLab publishes no per-note permalink | implemented |
| 18 | `EditComment(repo, commentID, body)` | edit ONE existing comment | `deskreply` `--workpad` edit (GraphQL `updateIssueComment`, node id) | `PUT /merge_requests/:iid/notes/:id`; the opaque id is the backend-minted `gitlab:<owner>/<name>!<iid>#note<id>`, and a foreign or project-mismatched id is REFUSED rather than resolved | implemented |
| 19 | `ApplyLabels(repo, number, change)` | reconcile the labels of ONE issue or change in one operation (`change.Target` states the kind; `desklabel add|rm` is the role-keyed one-label consumer — brief 15 of the forge-neutral series, no second op) | `deskpost` `ensureLabel`+`listLabels`+`addLabels`+`removeLabel` (4 hand-built requests) / `deskflip` `ensureLabelSwap` (`gh pr edit --add-label/--remove-label`) | `POST /projects/:id/labels` to ensure (409/400 "already taken" = the ensure's post-condition already holds), then ONE `PUT /merge_requests/:iid` carrying `add_labels`+`remove_labels` — atomic, where the GitHub backend issues one DELETE per removal. Colors travel as bare hex and each backend renders its own form (GitHub forbids a leading `#`, GitLab requires one) | implemented |
| 20 | `RequiredStatusChecks(repo, branch)` | read the status checks branch protection REQUIRES on a branch | `deskflip` `readRequiredChecks` (`GET /repos/{o}/{r}/branches/{branch}/protection/required_status_checks`; 404 = no protection / none required = empty set, every other non-2xx = could-not-check) — union of the legacy `contexts` and the newer `checks[].context` | `GET /projects/:id` `only_allow_merge_if_pipeline_succeeds` — the all-tier pipeline-gating setting; ON → the `pipeline` context (a check IS required) — the SAME `GitLabPipelineContext` constant op 5 publishes the head pipeline under, so the gate requires a verdict this backend actually serves; before #1125 the name matched no rollup entry and every GitLab flip refused could-not-check. OFF → empty. External status checks stay in the Ultimate/MR-scoped lane (op 5) | implemented |

| 21 | `WriteFile(repo, in)` | write a file's whole content on a branch (Evidence landing) | `deskevidence` `commitFile` (`PUT /repos/{o}/{r}/contents/{path}`, base64, branch) | `POST`/`PUT /projects/:id/repository/files/:path` (Repository Files API); `start_branch` creates the side branch inline; the default branch is protected (pilot D-8) so a direct write to it returns the `DefaultBranchNotWritable` sentinel — nothing written, no write call | implemented |
| 22 | `ReadFile(repo, in)` | read a file's content at a ref (Evidence merge) | `deskevidence` `fetchRemoteFile` (`GET /repos/{o}/{r}/contents/{path}?ref=`) | `GET /projects/:id/repository/files/:path?ref=`; `last_commit_id` → the opaque `FileContent.SHA` an update cites; a 404 propagates as a could-not-check the caller tests with `IsForgeNotFound`; the response names no entry type, so `FileContent.Kind` is set from content hashing to `blob_id` plus the parent directory's `GET /projects/:id/repository/tree?path=&ref=` entry mode for that blob (#6163) | implemented |

**Ops 21–22 were added by brief `forge-neutral/04` under the same freeze rule**, with `deskevidence` as
the consuming call site in the same change: it routes its Evidence write through `WriteFile` and its
`--brief-path` Evidence-section merge (read → transform → write) through `ReadFile`, and drops its
hand-rolled JWT/installation exchange + `apiBaseURL` — the mint moves to the resolver's custody binding
(`ForgeFor(fr, "verifier")`). `WriteFile` is deliberately FAT: it folds the idempotency read (returning a
`Changed` flag), the append-only shrink guard (`AppendOnly`/`AllowShrink` passed in, the backend refuses
post-fetch), and the default-branch writability probe + inline branch-creation fallback, so the Evidence
lane needs no separate `CreateRef` op on the frozen interface. The ratchet ceiling is UNCHANGED at 16:
the forge-method count is not the ratchet, and no `deskevidence` permit row exists to remove (it reaches
the forge over `net/http`, never a forge CLI). The `deskpr`/`deskfile`/`deskclose` gh-migration those
tools' permit rows still gate is the FOLLOW-ON brief (`forge-neutral/04b`), which first adds the
enumerated ops each still needs (branch→change lookup, PR body/title fields, an issue-search op, a
label-list op) — see #509's ruling for why a code-aware rescope, not a ratchet-number correction, is
what that work needs.

| # | Operation | Purpose | GitHub source | GitLab mapping | Status |
|---|-----------|---------|---------------|----------------|--------|
| 23 | `ListOpenChanges(repo)` | bulk open-PR read + CI rollup (board) | `deskboard` `fetchOpenPRs` and `deskdisposition` `sweep` (#1123: the orphan sweep's pre-dispatch index read, which classifies on number/title/labels only, so the GitLab degraded shape serves it in full) (one `gh api graphql`, `pullRequests(states:OPEN,first:100)` with the rollup CONTEXTS but not the `actions:read`-gated `checkSuite/workflowRun` sub-field) | **degraded (issue #686).** Serves each open MR (`GET /projects/:id/merge_requests?state=opened`, capped at 100 like the GitHub read) with the metadata the board's NEEDS-REVIEW/RE-REVIEW trigger needs — number, title (draft prefix stripped), body, draft, author, labels, head/base refs, created-at — while marking the two fields with no 1:1 GitLab mapping **could-not-check PER CHANGE**: `mergeStateStatus` left EMPTY (the board's own `mergeVerdictUnknown` → MERGE-NOW withheld) and — only where the head has NO pipeline to read — the CI rollup a single `GitLabRollupUnmapped` entry (`ciState` reads it as `ciUnknown` → CI-green, and thus MERGE-NOW/FLIP, withheld). Where GitLab DID run a pipeline at the change's head SHA (`GET /projects/:id/pipelines?sha=`, one bounded extra read per change), it is mapped for real through the same mapping op 5 uses, so the board and `deskflip`'s checks-green gate cannot read one pipeline two ways (issue #1125: the board classified every GitLab MR CI-UNKNOWN, green pipeline or not). `LastEditedAt` is EMPTY too (GitLab exposes no title/body-edit timestamp; `updated_at` moves on unrelated events). The `mergeStateStatus` mapping (GitHub-only) remains deferred to the forge-gitlab board-read brief — nothing is approximated, the unmappable field is named unreadable | degraded |
| 24 | `ListOpenIssues(repo)` | bulk open-issue read (issue board) | `issueboard` `fetchOpenIssues` (`gh issue list --state open`, issues only) | **implemented (issue #1033).** `GET /projects/:id/issues?state=opened`, paginated. Every summary field is served for real — IID as the number, title, labels, created-at (the escalation clock's baseline), web URL, and the author as the numeric user id the trust gate pins on plus its login. The login stays the **BARE** username: `<slug>[bot]` is a GitHub-only rendering and a GitLab service account is recognised by its bare username, which is also what op 26's reader produces — decorating it here would make the summary and its paired trust payload disagree about the author. "Issues only" holds by the endpoint's own shape (GitLab numbers issues and MRs in separate sequences on separate endpoints), so no PR filter is invented; no work-item type is dropped. Pagination walks the `X-Next-Page` chain to exhaustion and **REFUSES** at the page ceiling instead of truncating — `IssueSummary` carries no truncation field and `issueboard` reads an issue's absence from this list as CLOSED (a RETIRE row), so a short read would retire placeholders for still-open issues. Previously withheld on the ground that the summary is consumed only paired with op 26; that premise expired when brief 10 served op 26. Since forge-neutral/36 the paging, mapping and refuse-at-the-ceiling behaviour live once in `forgeread/adapters/gitlab` (GitHub's twin in `forgeread/adapters/github`), and this method delegates to it over its own authenticated transport; the behaviour described here is unchanged | implemented |
| 25 | `PRTrustEvents(repo, number)` | PR trust-gate content events | `deskboard` `prBlessed` (`gh api graphql`, `deskkit.PRTrustQuery`) | ONE bounded GitLab GraphQL read (`POST /api/graphql`, `gitlabTrustQuery`, Free tier): the MR's non-system notes (`notes(filter: ONLY_COMMENTS, first: 100)`) become the content events — numeric id parsed from the `gid://gitlab/User/<n>` global id, BARE username as the rendered login (a GitLab service account has no `[bot]` decoration; its pinned id resolves off the forge-qualified roster entry), `createdAt`, and `lastEditedAt` (a Note field that moves on a body edit only, 1:1 with GitHub's). The item BODY's content-edit time is the LATEST `changed the description` system note among the activity notes (`notes(filter: ONLY_ACTIVITY, last: 100)`) — MergeRequest/Issue carry no `lastEditedAt` and their `updatedAt` moves on labels/assignees (the spurious re-quarantine hole), so it is never read. `Complete` = comments page not overflowed AND (a description-change note was seen OR the activity page did not overflow). Parsed events go through the SAME `collectEvents` reader as GitHub. Three-state: transport/tier/GraphQL-error/invisible project → could-not-check; no notes → real empty payload | implemented (brief 10) |
| 26 | `IssueTrustEvents(repo, number)` | issue trust-gate content events | `deskboard` `issueBlessed` / `issueboard` trust gate / `scanloop` queueing gate (`gh api graphql`, `deskkit.IssueTrustQuery`) | The issue twin of op 25 — the same query over the `issue(iid:)` noteable, same mapping, same three-state surface | implemented (brief 10) |
| 27 | `IssueContentEvents(repo, number)` | issue escalation-clock content events (WHOLE thread) | `issueboard` `fetchIssueEvents` (the escalation clock: last-human-response age) | The escalation-clock twin of op 26, DELIBERATELY distinct: op 26 reads ONE bounded page and fails closed to quarantine (the safe default for an unreadable external thread), but the escalation clock runs only on issues already past the trust gate and needs the WHOLE thread — a decision-owed issue with a long thread must still yield an escalation verdict rather than take the board down (the old single-page read failed the whole board with exit 6 the moment one thread overflowed a page). GitHub paginates a cursor'd comment query to a hard page cap (`deskkit.IssueEventsQuery`); GitLab REUSES `listNotes` (the same paginated `GET /projects/:id/issues/:iid/notes` walk, oldest-first, system notes dropped, that every other GitLab note consumer shares). `Complete=false` (GitHub, at the cap) signals the read could not reach the end of the thread — the caller then degrades that ONE row conservatively (escalate, could-not-check) and renders the rest of the board; an overflowed thread is never read as "no escalation owed" | implemented (issue #2844) |

**Ops 23–26 were added by brief `forge-neutral/06`** under the freeze rule, each with its consuming call
site migrated in the same change: `deskboard`'s two hand-authored GraphQL reads (open-PR + trust) route
through ops 23/25/26; `issueboard` migrates FULLY onto ops 24/26 (+ `GetIssue` for a RETIRE-row title,
which gains an `Issue.Title` field); `scanloop` migrates FULLY (its trust probe onto `GetIssue`+op 26, its
title/body refresh onto the sanctioned `deskpr edit` verb, and its `RealExec` seam onto literal-argv
dispatch so it leaves the unresolved-argv ledger). The three retired permit rows (issueboard's `ghRun`,
scanloop's `lane.go` and `trust.go` gh sites) drop the forge-CLI ceiling 16 → 13; `deskboard`'s row is
NARROWED (its five peripheral read categories stay on `ghRun`) with `forge-neutral/12` as its exit. On
GitLab all four ops landed could-not-check-with-gap under the original ruling; three have since been
served. The trust reads (ops 25/26) became real bounded GraphQL reads under brief 10, and the issue-board
list (op 24) followed under issue #1033 once its paired gate existed — so the ISSUE LANE now runs on
GitLab end to end. Only op 23's CI-rollup and `mergeStateStatus` fields remain unmapped, which is why it
stays degraded rather than served.

| # | Operation | Purpose | GitHub source | GitLab mapping | Status |
|---|-----------|---------|---------------|----------------|--------|
| 27 | `ListRecentCommits(repo, limit)` | commit-history listing (branch health) | `deskboard` `fetchRecentCommits` (`GET /repos/{o}/{r}/commits?per_page=N`, default branch) | `GET /projects/:id/repository/commits` — 1:1: the sha (`id`) and `committed_date` are the fields the probe reads (only the sha). An EMPTY project answers 404 (GitHub 409), surfaced as the `IsForgeEmptyRepo` known-state | implemented |
| 28 | `GetCommit(repo, sha)` | single-commit read (stall clock) | `deskboard` `fetchHeadCommit` (`GET /repos/{o}/{r}/commits/{sha}`) | `GET /projects/:id/repository/commits/:sha` — `committed_date` is 1:1. The commit carries raw git author/committer name+email, so since brief 10 each address is resolved to an instance account by `GET /users?search=<addr>` (Free tier; candidates only) + an EXACT public/primary-email match (detail read `GET /users/:id` when the list shape carries no email), memoised per backend value. A field is filled only when exactly one account matches; no match, a fuzzy name hit, an ambiguous pair, a service-account noreply address, or a users-route failure leave it EMPTY — per-field could-not-check (UNKNOWN attribution, the ReviewsAtHead-CommitID posture), never a login built from the address, and never a failure of the commit read the stall clock needs | implemented |
| 29 | `CompareRefs(repo, base, head)` | ref comparison (benign-merge + behind-by) | `deskboard` `changedFilesBetween` + `fetchBehindMain` (`GET /repos/{o}/{r}/compare/{base}...{head}` — files + `behind_by` + `status`) | **could-not-check.** GitLab's compare reports neither the divergence STATUS word (identical/ahead/behind/diverged) nor a `behind_by` count — the two facts the consumers key on; behind_by needs a separate inverted compare and the status vocabulary has no analog. Deferred to the forge-gitlab compare brief, never approximated | github-only |
| 30 | `SearchOpenChanges(owner)` | owner-wide open-change search (scope reconcile) | `deskboard` `searchOpenPRs` (`gh search prs --owner <o> --state open` → `GET /search/issues?q=is:pr+is:open+user:<o>`) | **could-not-check.** GitHub's owner-wide PR search has no 1:1 GitLab analog — GitLab search is group/project-scoped and paginated differently. Deferred to the forge-gitlab search brief; an under/over-reported scope reconciliation is worse than a stated could-not-check | github-only |
| 31 | `ListWorkflowFiles(repo, ref)` | workflow-directory listing (zero-CI probe) | `deskboard` `listWorkflowFiles` (`GET /repos/{o}/{r}/contents/.github/workflows?ref=`) | **could-not-check.** GitHub-Actions-specific: GitLab CI config is a single `.gitlab-ci.yml`, not a per-workflow-file directory, so there is no 1:1 listing. Deferred to the forge-gitlab CI brief | github-only |
| 32 | `ChangeDiff(repo, number)` | raw unified-diff document | `deskboard` `cmdDiff` (`gh pr diff` → `GET /repos/{o}/{r}/pulls/{n}` with the `.v3.diff` media type) | `GET /projects/:id/merge_requests/:iid/raw_diffs` (GitLab 17.9 or later) is 1:1: plain text. An older GitLab answers 404, returned as that error. GitLab answers 200 before it reads the diff, so the text is held against op 4: one that is no diff, or lacks a listed file, is could-not-check. So is one when the length of that list is not the `changes_count` of op 1, since GitLab can cut both on a very large change, and one in which the hunks of a file are neither those of op 4 nor lead to the content id that the diff names; for an edited file that takes `GET /projects/:id/repository/blobs/:sha/raw`. `deskpathguard check` and the `deskdispatch` packets read it too | implemented |

| # | Method | Frozen op (spec §6) | GitHub impl | GitLab mapping | gitlab impl |
|---|--------|--------------------|-------------|----------------|-------------|
| 33 | `OpenChangeForBranch(repo, branch)` | resolve the single OPEN change for a SOURCE-branch name | `deskpr` existing-PR check + `warnIfConflicting` (`GET /repos/{o}/{r}/pulls?head={owner}:{branch}&state=open`) | `GET /projects/:id/merge_requests?source_branch=…&state=opened`; more than one open change on one source branch is a could-not-check REFUSAL (ambiguous), never a silent first-match; NONE → (nil, nil) | implemented |
| 34 | `EditChange(repo, number, in)` | replace a change's own title/body text | `deskpr edit` body replace (`PATCH /repos/{o}/{r}/pulls/{n}`) | `PUT /projects/:id/merge_requests/:iid`; an empty field is not sent (a body-only edit leaves the `Draft:` title prefix untouched); changing neither is a could-not-check refusal | implemented |
| 35 | `SearchIssues(repo, in)` | free-text dedupe search over a repo's ISSUES | `deskfile` dedupe (`GET /search/issues?q=repo:o/r is:issue …`) — number, title, state, labels, URL | `GET /projects/:id/issues?search=…`; issues and MRs are separate sequences so a project issue search returns issues only. `GetIssue` (op 2) gains the shared `URL` field here too (#691) | implemented |
| 36 | `ListLabels(repo)` | the repo's labels by name, READS ONLY (never creates) | `deskfile` label-existence probe (`GET /repos/{o}/{r}/labels`) | `GET /projects/:id/labels`; the deliberate opposite of `ApplyLabels`'s ensure step — a missing label makes `deskfile` file UNSTAMPED rather than mint one | implemented |

**Ops 33–36 were added by brief `forge-neutral/13`** (the `04b` follow-on #509 named) under the same
freeze rule, each with its consuming call site re-seated onto the resolver in the SAME change: 33 by
`deskpr`'s existing-PR-for-branch check and `warnIfConflicting`; 34 by `deskpr edit`'s body replace; 35
and 36 by `deskfile`'s file-time dedupe and its label-existence probe. The two search/list reads are the
enumerated ops `deskpr`/`deskfile`/`deskclose` still lacked, which is why #509 ruled their gh-migration a
code-aware rescope rather than a ratchet-number correction. With the four ops added and the three verbs
routed through `ForgeFor`, their three permit rows (`cmd/deskclose/exec.go::runGH::gh`,
`cmd/deskfile/exec.go::gh::gh`, `cmd/deskpr/exec.go::gh::gh`) are removed and the forge-CLI ceiling falls
12 → 9. `deskclose` needed no new op/method (its reads/writes all mapped to existing ops; its `viewer{login}`
whoami is replaced by the minted role's known login, an identity-layer change, not a forge op). It
did extend three existing result shapes, each with `deskclose`/`deskfile`/`deskpr` as the in-change
consumer under the freeze rule (which binds methods, not fields): `Issue` gained `URL` (#691),
`Labels` and `Body` (its decision-label gate and PR-ref extraction read one `GetIssue`);
`PullRequest` gained `Title` (`deskpr edit`'s idempotency); and `ListComments`' comment author now
carries its numeric id (the blessing-authority strict id-pin `deskclose`'s authority read compares —
the GitHub GraphQL query gained the `databaseId` inline-fragment selection, GitLab already carried
it). The App/Bot exclusion in `deskclose`'s authority gate moves from the REST `type` field (absent
from the seam) to the seam's canonical `<slug>[bot]`/`app/<slug>` rendered-login discriminator; the
strict id-pin is unchanged, so the two-layer defense is preserved.
`SearchIssues` returns ISSUES only on both backends (GitHub filters PRs out with `is:issue`; GitLab's
project issue search is issue-only by the endpoint's own shape). On GitLab all four map 1:1 — none is a
could-not-check-with-gap — because each is a concrete project-scoped REST read/write with a direct analog.

**Ops 27–32 were added by brief `forge-neutral/12`** under the freeze rule, each with its consuming
`deskboard` call site migrated in the same change — the five PERIPHERAL read categories `forge-neutral/06`
left on the NARROWED `ghRun` permit row, plus the reads that already had an enumerated op and only stayed
on `ghRun` for historical reasons (`fetchReviews`→`ReviewsAtHead`, `fetchChangedFiles`→`GetPullRequest`+
`ListChangedFiles`, `fetchCheckRuns`+`fetchCombinedStatusTotal`→`ChecksAtHead`, `fetchWorkflowContent`+
`cmdFiles`→`ReadFile`, `fetchLabelEvents`→`ListLabelEvents`, `fetchLastAuthorComment`→`ListComments`,
`fetchPRState`→`GetPullRequest` gaining a `MergedAt` field, `cmdQueue`→`ListOpenIssues` gaining a `URL`
field, the policy-drift metadata reads→`RepoVisibility`). The combined-status TOTAL folded into
`ChecksAtHead`'s existing `StatusTotalCount` rather than growing a redundant op. With `deskboard`'s last
`ghRun` caller gone, its `cmd/deskboard/board.go::ghRun::gh` permit row is removed and the forge-CLI
ceiling falls 13 → 12. Ops 27–28 map 1:1 on GitLab (commit reads); ops 29–31 are could-not-check-with-gap
(a genuine non-1:1 each, named above) per the same ruling `forge-neutral/06` landed under.

**Ops 16–19 were added by brief `forge-neutral/03` under the same freeze rule**, each with its consuming
call sites converted in the same change: 16 by `deskflip`'s model-capability-floor read and `deskpost`'s
sibling; 17 and 18 by `deskreply`'s `--workpad` upsert; 19 by `deskflip`'s queue-label swap and
`deskpost`'s mechanical verdict labels. `ApplyLabels` is declarative rather than a set of primitives
(create / list / add / remove) precisely so the seam grows ONE method where the tools consume one
intent — and so a caller never needs a label-LISTING operation of its own: it names the label-name
FAMILIES it owns this run and the backend drops their stale members. A family the caller has no
definite value for is simply not named, so nothing in it is touched.

**Op 20 (`RequiredStatusChecks`) was added under the same freeze rule** with its one consuming call
site converted in the same change: `deskflip`'s checks-green condition. It exists because an ABSENT
CI rollup has two very different meanings — "nothing is required to merge" (green) and "the required
checks have not reported yet" (could-not-verify) — and the coarse roster ci-tag cannot tell them
apart, so a repo that runs CI without REQUIRING any check on App-authored PRs was unflippable
forever. The read keys the gate on what the forge actually enforces: an empty required set makes an
absent rollup green, a non-empty one keeps it could-not-verify, and a required-set that cannot be
read stays could-not-check (fail closed). It is a READ only; nothing about the gate's non-empty-rollup
behaviour changed.

`PostComment` (op 9) also gained a return value in that brief — a `CommentRef` carrying the created
comment's opaque id, numeric id and (where the forge publishes one) URL — so a write is answerable
without a follow-up read, the same way `CreateDraftChange` returns a `PullRef`.

**Op 15 was added by brief 08 under the spec §6 freeze rule** — with its consuming callsite converted in
the same change (`fanoutloop`'s dispatch-claim sink), not speculatively. It is the one op whose argument
is path-shaped, which is exactly the shape an arbitrary-endpoint escape hatch takes, so it carries a
validator: `deskkit.ValidateRefPath` (`forge_refpath.go`) refuses an un-namespaced ref, a traversal
(`..`), a URL-significant character (`? # %`), and git's own forbidden ref characters BEFORE a request
exists. The golden `delete_ref_refuses_namespace_escape` pins that a ref aimed at
`…/branches/main/protection` emits **zero** requests.

| # | Method | Frozen op (spec §6) | GitHub impl | GitLab mapping | gitlab impl |
|---|--------|--------------------|-------------|----------------|-------------|
| 37 | `RefExists(repo, ref)` | ref-existence read (model-capability-floor stamp age-out) | `GET /repos/{o}/{r}/git/ref/{ref}` (SINGULAR single-reference read, distinct from the plural `git/refs/` `DeleteRef` targets) — the logic extracted from `deskpost`'s hand-rolled `refExists`; a 404 is the ANSWER "absent" (false, nil), every other non-2xx is could-not-check | `GET /projects/:id/repository/branches/:branch` (Branches API, **Tier: Free**) — `DeleteRef`'s read twin, reaching exactly as far: GitLab CE exposes NO general ref-existence endpoint, so only the `heads/<branch>` namespace maps and every other namespace is a could-not-check REFUSAL naming the gap. The dispatch claim ref (`refs/heads/dispatch/<key>`) is INSIDE that namespace, so the live read round-trips here. A 404 → absent (false, nil); a 403 → could-not-check, never a guessed release | implemented |
| 38 | `GetIssueTyped(repo, number, kind)` | typed read of ONE stated kind (issue ↔ change) at a number | `GET /repos/{o}/{r}/issues/{n}` — the same single read as op 2, with the stated kind VALIDATED against the `pull_request` discriminator: a mismatch is could-not-check naming both kinds, never the other object handed back | `GET /projects/:id/issues/:iid` OR `…/merge_requests/:iid` — exactly the ONE endpoint the stated kind names; the other sequence's object at the same number is irrelevant once the kind is stated (the case op 2 refuses). A 404 from that one probe is the answer for THAT kind | implemented |
| 39 | `PostCommentTyped(repo, number, kind, body)` | comment on the object of ONE stated kind | `POST /repos/{o}/{r}/issues/{n}/comments` — issues and PRs share the endpoint, so the kind selects nothing (it is not re-validated: op 38 precedes it in every consumer) | `POST /projects/:id/issues/:iid/notes` OR `…/merge_requests/:iid/notes`, routed by the caller's kind alone with NO resolving read — op 9 routes through op 2 and so inherits its both-kinds refusal | implemented |
| 40 | `RepoHardeningRead(repo, kind)` | repo-hardening read (guard-read custody, `repohardenguard`) | ONE closed kind enum, validated by `ValidateHardeningReadKind` before any request exists — never a path, so this cannot become the passthrough it replaces. `repo` → `GET /repos/{o}/{r}` (`.visibility`, `.security_and_analysis.*`, admin-visible only); `rulesets` → `GET …/rulesets` then `GET …/rulesets/{id}` per entry, returning the ARRAY of detail documents (`bypass_actors` present only for a caller with write access to the ruleset); `actions-workflow-permissions` → `GET …/actions/permissions/workflow`; `actions-fork-pr-approval` → `GET …/actions/permissions/fork-pr-contributor-approval`; `actions-private-fork-pr` → `GET …/actions/permissions/fork-pr-workflows-private-repos`; `vulnerability-reporting` → `GET …/private-vulnerability-reporting` (all four admin-gated). A GitLab kind is refused BY NAME with zero requests (`could-not-check: github serves no hardening read of kind %q — it is a gitlab kind; …`) | The SAME closed enum, its GitLab half (forge-gitlab/12) — one fixed endpoint literal per kind, returning GitLab's OWN document unparsed, never a synthesised GitHub-shaped view: `project` → `GET /projects/:id` (`.visibility`, `.only_allow_merge_if_pipeline_succeeds`, `.only_allow_merge_if_all_discussions_are_resolved`, `.ci_config_path`; `.ci_allow_fork_pipelines_to_run_in_parent_project` is Owner-visible only; `.secret_push_protection_enabled` is Ultimate; also the GitLab PREFLIGHT document, read off the resolution as `ForgeResolution.HardeningRepoDocumentKind()` — no exported deskkit function takes a `ForgeKind`); `protected-branches` → `GET /projects/:id/protected_branches` walked page by page (per_page=100, 10-page ceiling → REFUSAL, never a partial array) and returned as ONE array so `[name=main].push_access_levels.0.access_level` resolves inside it (`0` = No one, the CE-level analogue of an empty bypass list; `user_id`/`group_id` entries are Premium); `protected-tags` → `GET /projects/:id/protected_tags`, same walk; `push-rules` → `GET /projects/:id/push_rule` (PREMIUM: on Community Edition the route answers 404/403, which arrives as a could-not-check carrying the `*ForgeAPIError` and naming the tier — never an empty document; a Premium project with no rule answers the literal `null`, handed back as-is); `approvals` → `GET /projects/:id/approvals` (200 on gitlab.com Free, 404 on some self-managed CE → could-not-check naming the tier; enforcement is Premium, so the CE checklist's Required cell records the advisory meaning). A GitHub kind is refused BY NAME with zero requests (`could-not-check: gitlab serves no hardening read of kind %q — it is a github kind; …`). Goldens: `hardening_read_{project,protected_branches,protected_branches_two_pages,protected_branches_ceiling_refuses,protected_tags,push_rules_premium,push_rules_unconfigured_null,approvals,approvals_ce_404,github_kind_refused,unknown_kind}`, `push_rules_premium_gated`, `push_rules_ce_not_found` | implemented |

**Op 40 (`RepoHardeningRead`) closes forge-gitlab/08's row 3 to zero (forge-gitlab/11).** It is the
guard-read-custody brief's enumerated replacement for `repohardenguard`'s former arbitrary
`gh api <endpoint>` reads, and lands WITH its consumer in the same change (spec §6 freeze rule):
`cmd/repohardenguard`'s `Checker` now resolves a `Forge` via `deskkit.ForgeFor(fr, "auditor")` — a
FIXED role, never `$DESK_LOOP` (the guard runs outside any desk window) — and the checklist's
`Read` cell grammar moves from `gh api <endpoint>` to `read <kind>` / `read file <path>` (the
latter routes through the existing `ReadFile`, op 22; a `gh api` cell is now a parse-time REFUSAL
naming the vocabulary). The `auditor` role is a new, READ-ONLY `desktoken` identity (#857's ruling:
option 1) with no write permission of any kind on GitHub and a `read_api`-scoped Reporter PAT on
GitLab — the forge-side grant is the single point of failure the brief's Verify row 8 proves by
attempting a settings write with the guard's own token and observing the forge itself refuse it
with 403, the LOWER layer catching the fault with the enumerated-surface UPPER layer bypassed
entirely. The three-state rule (#127) is unchanged in meaning; only the SOURCE of the status moves
from regexing `gh`'s stderr to `*deskkit.ForgeAPIError.Status` / `IsForgeNotFound`.

**Renumbered from op 38 to op 40 on the `feat/assay--forge-gitlab--11` merge with `main`
(2026-09-14):** `medici-finance/assay#1087` merged `GetIssueTyped`/`PostCommentTyped` as ops
38–39 from the same op-37 base this brief branched from, so both streams independently claimed
op 38. `RepoHardeningRead` takes the next free number, 40; nothing about its behavior, kind
vocabulary, or consumer wiring changed — only the numeral in this table and its own code
comments/docs.

**Op 37 (`RefExists`) was added by brief `forge-gitlab/09` under the same freeze rule**, with its one
consuming call site converted in the same change: `deskpost`'s `claimLiveness` — the model-capability
floor's stamp age-out — which read the claim ref through a hand-rolled REST call and now reads it through
this typed op (the GitHub backend, constructed with the token that path already minted; `deskpost`'s
verdict/comment/flip preconditions stay GitHub-only, `newGHClient` having already refused a
GitLab-resolved repo before any verb reaches `claimLiveness`). It is the second path-shaped-argument op
after `DeleteRef` and carries the same `deskkit.ValidateRefPath` bound, so it cannot address an arbitrary
endpoint; the goldens `ref_exists_present`/`ref_exists_absent`/`ref_exists_refuses_namespace_escape`
(GitHub) and `ref_exists_present`/`ref_exists_absent`/`ref_exists_non_branch_namespace_refused` (GitLab)
pin the present/absent/refused shapes, the last two emitting **zero** requests. Only a positive ABSENT
ages a stamp out; every uncertain path is could-not-check, which changes nothing. The
`GitLabRepoInfoFetcher` adapter (below, delta note) landed in the same brief so the public-repo gate can
run on a GitLab-resolved repo; it is not a `Forge` method (the gate takes the string-signature
`RepoInfoFetcher`), so it is not a row here.

**Ops 38–39 (`GetIssueTyped`, `PostCommentTyped`) were added for `deskfile attach --kind` under the same
freeze rule** (medici-finance/assay#1087). They are the typed pair op 2's both-kinds refusal points at: a
GitLab adopter cell found every low number its project carried in BOTH sequences un-attachable, because
`attach` read the target through op 2 (refused) and had no way to state which kind it meant. `attach`
now takes `--kind issue|mr` (default `issue`), and the kind drives both the state read (op 38) and the
note's endpoint (op 39). The goldens `get_issue_typed_issue_both_kinds` / `get_issue_typed_change_both_kinds`
/ `get_issue_typed_issue_missing` and `post_comment_typed_issue_both_kinds` /
`post_comment_typed_change_both_kinds` pin that each typed op emits exactly ONE request, at the stated
kind's endpoint, with the other kind present at the same number (since forge-neutral brief 33 a GitLab op 38
also reads the users API for the author's kind; those reads name no noteable). Ops 2 and 9 keep their behaviour for
every caller not yet converted.

| # | Method | Frozen op (spec §6) | GitHub impl | GitLab mapping | gitlab impl |
|---|--------|--------------------|-------------|----------------|-------------|
| 41 | `ReadMergeHold(repo, number)` | read a change's merge-hold marker thread | typed not-applicable (`MergeHoldNotApplicable`) — the twin control is server-side branch protection, already stronger | `GET /projects/:id/merge_requests/:iid/discussions`, paginated; finds the desk's own thread by the FIXED first line of its marker note. Absent is a real answer (`MergeHoldAbsent`), never an error | implemented |
| 42 | `OpenMergeHold(repo, number)` | open the merge-hold marker thread on a new change | typed not-applicable (`ErrMergeHoldNotApplicable`) | `POST /projects/:id/merge_requests/:iid/discussions`; refuses (could-not-check) if the thread comes back not `resolvable` — a plain note would never block the merge button | implemented |
| 43 | `SetMergeHold(repo, number, in)` | release (resolved, at head) or re-arm (unresolved, with reason) a merge-hold | typed not-applicable (`ErrMergeHoldNotApplicable`) | release: `POST …/discussions/:id/notes` (the `released`+`Head:` reply) then `PUT …/discussions/:id?resolved=true`; re-arm: the same PUT with `resolved=false` FIRST, then the `re-armed` reply note — the order in each direction is the one that fails safe (see the backend's own doc comment) | implemented |
| 44 | `ListCommentsTyped(repo, number, kind)` | read the comment thread of ONE stated kind | `POST /graphql` with `issue(number:)` or `pullRequest(number:)` — the two noteables are separate GraphQL selections, so one query cannot serve both; the node selection is identical, and a noteable that resolves NULL is could-not-check, never an empty thread | `GET /projects/:id/issues/:iid/notes` OR `…/merge_requests/:iid/notes` — op 17 walks the merge-request endpoint only, so an issue's thread reads as another object's notes at the same number without the kind. Same system-note drop, same requested `created_at asc` order, same page bound, but a thread still advertising a next page at the bound is could-not-check rather than truncated; an ISSUE note carries no opaque id (the opaque id addresses merge-request notes) | implemented |
| 45 | `CloseIssueTyped(repo, number, kind, reason)` | close the object of ONE stated kind | `PATCH /repos/{o}/{r}/issues/{n}` — one sequence, one state endpoint for both kinds, so the kind selects no different request and makes the intent explicit at the seam instead | `PUT /projects/:id/issues/:iid` OR `…/merge_requests/:iid` with `state_event:close`. Op 13 addresses the ISSUE endpoint only, so on a project carrying both kinds at one number it closes the OTHER object — a wrong write, not a failed one. A state reason is recorded as a note for an issue (as op 13 does) and REFUSED for a change, since no forge records one there | implemented |
| 46 | `ReopenIssue(repo, number)` | reopen ONE closed issue — `CloseIssue`'s inverse, minus the state reason (a close-time field on GitHub, absent on GitLab; reopening clears it on both) | `PATCH /repos/{o}/{r}/issues/{n}` `state:open` — ONE request, no `state_reason` | `PUT /projects/:id/issues/:iid` `state_event:reopen` — ONE request on the ISSUE sequence, no note. Untyped by design: its only consumer (`deskclose verify-gate-refire`, forge-neutral brief 16) acts on issues carrying `verify-gate` and refuses a change before any write, and the reopen is always paired with a close in the same invocation — never a free-standing reopen capability | implemented |
| 48 | `MatchingRefs(repo, refPrefix)` | prefix-list the refs under `refPrefix` — the review-claim FAMILY read (`refs/dispatch/<short>--pr-<N>[--<suffix>]`) behind the model-capability-floor stamp age-out for a review verdict / ready-flip; `RefExists`'s family twin (an exact key cannot name a family whose re-dispatch suffix a later reader does not know) | `GET /repos/{o}/{r}/git/matching-refs/{ref}` — the matching-refs read (every ref beginning with the path), validated by `deskkit.ValidateRefPath`; an empty match is the endpoint's 200 `[]` (the ANSWER "no such refs"), a 404 likewise no-match, every other non-2xx is could-not-check | **could-not-check** — GitLab CE exposes NO general ref-listing endpoint (only the Branches/Tags APIs list, not the `refs/dispatch/*` custom namespace), so a prefix listing there has no CE equivalent and is a REFUSAL naming the gap, never a guessed empty family. Its one consumer (`deskpost`'s review-lane `claimLiveness`) resolves that to `ClaimLivenessUnknown` (stamp stands), and `deskpost` refuses a GitLab-resolved repo before that path in any case | implemented |
| 47 | `ListChanges(repo, states)` | read a repo's changes in the requested lifecycle STATES (open/merged/closed), distinguishing MERGED from CLOSED, for the already-represented / phantom check | `POST /graphql` `pullRequests(states:$states, orderBy:{field:UPDATED_AT,direction:DESC})` — a cursor-paginated walk bounded to a hard page-count ceiling (5×100), carrying per change the number, state, head oid, source branch, title, body (with its `Brief:` trailer) and mergedAt, and NO rollup (so it needs no actions:read/checks:read scope, unlike op 23). `states` is a `[PullRequestState!]` variable built from the requested set; a states-less request is REFUSED before any request. A read that hits the ceiling with the forge still paginating comes back `ChangeList.Incomplete=true` — a truncated read stated as truncated, never a silent partial | `GET /projects/:id/merge_requests?state=all&order_by=updated_at&sort=desc`, paginated (per_page=100, `gitlabMaxChangesPage` ceiling → `Incomplete`), narrowed CLIENT-SIDE to exactly the requested states (GitLab's list takes one state per query, so it over-requests `all` and filters — a state not asked for is dropped). `merged`→MERGED and `closed`→CLOSED are kept DISTINCT (op 23's `gitlabState` collapses both), the draft prefix is stripped from the title, and `merged_at` is served for a merged MR | implemented |
| 49 | `RunWorkflow(repo, in)` | start ONE run of a workflow on a ref and return the run it created (`deskrun <repo> <workflow> --ref`) | `POST /repos/{o}/{r}/actions/workflows/{workflow}/dispatches` (204, NO run id), then `GET …/actions/workflows/{workflow}/runs?event=workflow_dispatch&branch=&actor=&created=>=<floor>` — the floor is taken BEFORE the dispatch; exactly one match is the run, two or more is a could-not-check refusal naming the ambiguity (never newest-first), none after a bounded 5 reads is could-not-check naming the accepted dispatch. The workflow is a file name or numeric id, validated before any request. `repository_dispatch` is NOT used (it fires with `contents: write`) | `POST /projects/:id/trigger/pipeline` authenticated by the PIPELINE TRIGGER TOKEN in the request's own `token` field (no `PRIVATE-TOKEN` header), inputs as `variables[k]`; the pipeline comes back in the response, so no correlation. The broader `POST /projects/:id/pipeline` (project/user token) is documented, not adopted. A GitHub-shaped workflow name is refused by name — a project has one pipeline definition | implemented |
| 50 | `ApproveGate(repo, run, in)` | clear ONE named deployment gate on a run, of a STATED shape (`deskrun approve`) | `GET …/actions/runs/{id}/pending_deployments`, resolve the named gate to its environment id (no match is a could-not-check refusal naming the run and the gate; a match the credential may not approve is refused before the write), then `POST …/pending_deployments` with that one id, `state: approved`. One shape (`environment`); `manual-job` is refused by name with zero requests. The approval needs `Deployments: write` and is limited to the environment's required reviewers (users or teams), so under an App credential the forge reports `current_user_can_approve: false` and the op is could-not-check with no POST (golden `approve_gate_credential_cannot_approve`) | dispatches on the stated shape, never the other: `manual-job` reads `GET /projects/:id/pipelines/:id/jobs?scope[]=manual` and plays the one named job (`POST /projects/:id/jobs/:job_id/play`); `environment` reads `GET /projects/:id/deployments?environment=&status=blocked`, narrows to this pipeline, and approves that deployment (`POST /projects/:id/deployments/:deployment_id/approval`, Premium+). An unstated shape, or a read that finds nothing for the stated one, is could-not-check | implemented |
| 51 | `RunStatus(repo, run)` | read ONE run's lifecycle in the forge-neutral vocabulary — queued / in_progress / waiting / completed + conclusion (`deskrun status`) | `GET /repos/{o}/{r}/actions/runs/{id}`; `queued`/`requested`/`pending` → queued, `waiting`/`action_required` → waiting; an unknown status is could-not-check | `GET /projects/:id/pipelines/:id`; `created`/`waiting_for_resource`/`preparing`/`pending`/`scheduled` → queued, `running`/`canceling` → in_progress, `manual` → waiting, terminal states → completed with success/failure/cancelled/skipped; an unknown status is could-not-check | implemented |
| 52 | `ListFileCommits(repo, ref, file, limit)` | ONE page (limit in [1, 100]) of the commits reachable from `ref` that touched `file`, newest first — the auto-approve lane's walk of the rulings register's history to find the latest change to a ruling's text; a page of exactly `limit` may be truncated, and the consumer reads it so | `GET /repos/{o}/{r}/commits?sha=<ref>&path=<file>&per_page=<limit>` | `GET /projects/:id/repository/commits?ref_name=<ref>&path=<file>&per_page=<limit>` — 1:1 on the sha and `committed_date` (only the sha is load-bearing; a commit date is never a merge time); no account is resolved | implemented |
| 53 | `ListCommitChanges(repo, sha)` | the numbers of the changes the forge associates with one commit, in any state — the lane's time check then reads each with `GetPullRequest` for its merged state, merge time and base; an empty list is the answer "no change behind this commit" | `GET /repos/{o}/{r}/commits/{sha}/pulls?per_page=100` | `GET /projects/:id/repository/commits/:sha/merge_requests` — the MR `iid`s (never the instance-wide id) | implemented |
| 54 | `ReviewQueueSnapshot(repo)` | the board's review-queue ACCESS PATTERN as one op — op 23's open changes plus every change's op 3 reviews, read at one consistent point, so the head a change is classified at and the verdicts reduced against it cannot come from two different moments (desktools-v2 brief 09). A change whose reviews the snapshot does not carry in full is marked `ReviewsComplete=false` with no reviews — never an empty set — and the consumer reads that one change per-item | `deskboard` `sweepActionsRepo` (one `POST /graphql`: op 23's `pullRequests(states:OPEN,first:100)` document plus a `reviews(first:100)` connection per change carrying the REST review fields — database id, author login/kind/id, state, commit oid, body, submittedAt — so 1+N reads become 1; a change with more than 100 reviews reports `hasNextPage` and falls back to op 3. Each change also carries its changed files, `FilesComplete` only when the list is whole and has no rename or copy; the others are read with ops 1 and 4. The first request adds an index of the queue, so that later pages are asked for together, and the newest commits of the default branch) | **degraded** — op 23's population with every change `ReviewsComplete=false`, so the consumer reads each MR with op 3 exactly as before (same reads, same output). GitLab's head-pinned review answer reconciles the reset-approvals-on-push setting, diff-version arrival, approval system notes and verdict notes (op 3), which is not one GraphQL document without a new, unproven approximation | degraded |
| 55 | `ListIssues(repo, in)` | list a repo's ISSUES (never changes) in one stated state (`open`/`closed`/`all`), optionally narrowed to one label, newest first, each with number, title, state, created/closed time, labels and the author's login and numeric id; a read that stops at the page ceiling with the forge still paginating is `Incomplete=true`, never a short population | `POST /graphql` `repository.issues(states:, labels:, first:100, after:, orderBy:{CREATED_AT,DESC})` — the issues connection lists no pull requests, so 1,500 changes beside 1,200 issues cost nothing; `forgeMaxIssuePages` (100×100) ceiling, and a `labels(first:100)` connection with `hasNextPage` on any issue also sets `Incomplete`. An unknown state, or a label carrying a comma, is refused before any request | `GET /projects/:id/issues?state=opened\|closed\|all&labels=&order_by=created_at&sort=desc`, paginated (per_page=100, `gitlabMaxIssuePage` ceiling → `Incomplete`); `opened` normalised to `open`. Each ceiling is reported in `PageCap` | implemented |
| 56 | `IssueStateEvents(repo, number)` | ONE issue's close/reopen history with each actor, plus the changes that closed it — each with its own `owner/name`, number, author and a `Merged` flag that is never derived by default (a missing or disagreeing `merged`/`state` makes the whole result `Complete=false`, could-not-check, never "closed by no merged change") | `POST /graphql` `issue{timelineItems(first:100, itemTypes:[CLOSED_EVENT,REOPENED_EVENT]) closedByPullRequestsReferences(first:100, includeClosedPrs:true)}` — every connection carries `pageInfo`, and `hasNextPage` on either is `Complete=false`; ids are read through the concrete-type fragments | `GET /projects/:id/issues/:iid/resource_state_events` and `…/issues/:iid/closed_by`, both paginated under `gitlabMaxNotePage`; `Merged` only for `state == merged`, false only for `opened`/`closed`/`locked`; a closer's `project_id` resolved to its path once per call (an unresolvable project leaves `Repo` empty); actor kinds from the users API as op 6 does | implemented |
| 57 | `ListChangeCommits(repo, number)` | the commit SHAs ONE change introduced, in the forge's order (consumers use membership) | `GET /repos/{o}/{r}/pulls/{n}` (its `commits` count) then `GET …/pulls/{n}/commits?per_page=100`, paginated; the endpoint stops at 250 commits, so `Complete` is true only when the listed count equals the change's own count | `GET /projects/:id/merge_requests/:iid/commits`, paginated; `Complete=false` on hitting the page ceiling with a next page still advertised | implemented |
| 58 | `RepoDefaultBranch(repo)` | the repository's default branch name; an empty value is could-not-check, never `main`. Its own op rather than a `PullRequest` field so GitLab's op 1 gains no project read on every call | `GET /repos/{o}/{r}` `.default_branch` | `GET /projects/:id` `.default_branch` | implemented |

**Ops 55–58 (`ListIssues`, `IssueStateEvents`, `ListChangeCommits`, `RepoDefaultBranch`) were added by
forge-neutral brief 33** under the same freeze rule, with their consuming call sites in the same change: the
`deskread` kinds `issue-list` (op 55), `issue-states` (op 56), `change-commits` (op 57) and `default-branch`
(op 58), which carry them to statusgen's remaining forge reads (forge-neutral brief 18 moves those sites onto the
kinds). The same brief adds result fields to existing ops — `PullRequest.MergeCommitSHA`, `Issue.ClosedBy`,
`ChangeRef.Author`/`BaseRef`/`CrossRepo`/`HeadRepo`, `ChangedFile.Patch`/`PatchAbsent`, `Comment.UpdatedAt` and
the author `Type` on ops 2, 38, 47 and 56 — each empty when unreadable, which is could-not-check. On GitLab,
ops 2 and 38 now resolve the author's and closer's kind from the users API (one read per distinct account),
so their goldens carry those reads. The goldens on both backends pin each op and field on recorded fixtures.

**Ops 49–51 (`RunWorkflow`, `ApproveGate`, `RunStatus`) were added by forge-neutral brief 14** under the same
freeze rule, with their consuming call site in the same change: `deskrun` (dispatch, `approve`, `status`),
which runs them ONLY under the per-repo run credential the roster binds (`ASSAY_RUN_CREDENTIALS`) and refuses a
`human:<name>` binding before any mint. (The brief named these rows 38-40; rows 38-48 were taken by later briefs
before it landed.) The goldens `run_workflow`, `approve_gate*` and `run_status*` on both backends pin the wire
against recorded fixtures; no live run or pipeline is exercised.

**Op 46 (`ReopenIssue`) was added by forge-neutral brief 16** (`deskclose` widened lanes) under the same
freeze rule, with its consuming call site in the same change: `deskclose verify-gate-refire` reopens a
closed `verify-gate` card through op 46, comments, and closes it again through op 45 — the seam's first
and only reopen, scoped by that lane's role+label gate. The goldens `reopen_issue` on both backends pin
one request, the issue endpoint, and no state reason.

**Ops 44–45 (`ListCommentsTyped`, `CloseIssueTyped`) were added for `deskclose`'s typed item
references** (`medici-finance/assay#1109`), under the same freeze rule and with their consuming
call sites in the same change: `deskclose`'s two-role superseded lane reads the proposal thread
through op 44 and every lane closes through op 45. They complete the typed family ops 38–39
opened: a verb that can now READ and COMMENT on the kind it means could still, before this, only
close the issue sequence and only read the change sequence's thread.

**Ops 41–43 (the merge-hold op set) were added by brief `forge-gitlab/17`**, immediately following
op 40 (`RepoHardeningRead`, `forge-gitlab/11`) under the same freeze rule, with three consuming
call sites in the same change: `deskpr create` (op 42, opening the hold
right after `CreateDraftChange` on a GitLab-resolved repo — task 2), `deskpost review` (op 43,
releasing on an approve at head and re-arming on a request-changes or a stale-head resolve — task
3), and `deskflip`'s `reviewer-approved` condition (op 41, and op 43 for its own stale-head
re-arm — task 4a). They exist because neither half of GitHub's server-side verdict-before-merge
gate exists on GitLab Free (the `Draft:` prefix is a title string any Developer can strip; required
approvals are Premium), and the field found on 2026-09-14 that the desk's TOOL-SIDE half was also
missing on gitlab.com Free: the review-state read consults the Premium approval-configuration
route first, which answers 403 there (not the 404 the tree degrades on), failing the whole read
closed (issue #1091). GitLab enforces `only_allow_merge_if_all_discussions_are_resolved` on every
tier as a plain project setting; this op set turns a resolvable discussion thread into the desk's
own merge hold — opened with the change, released only by the reviewer's approve at the current
head, re-armed by a request-changes verdict or a new head — and `deskflip`'s `reviewer-approved`
condition on GitLab now keys ENTIRELY on this thread's own state (who resolved it, and at which
head), never on the project approval-configuration route; the correctness note/approval-based
lane (op 3/op 10) stays the whole gate on every OTHER forge, unchanged. `PullRequest` also gained
a `GitLabMergeStatus` field in the same change (a field, not a method, so it carries no row here)
holding GitLab's raw `detailed_merge_status` string — the one `deskflip`'s `mergeable` condition
reads to tell the two named policy holds this brief's hold is about to release (`draft_status`,
`discussions_not_resolved`) apart from a genuine not-yet-computed state, without touching the
shared `gitlabMergeableState` mapping (which stays exactly as it was — Verify row 7).

## Per-tool call-site inventory (current state)

### Direct-HTTP tools (the `api.github.com` construction Verify item 2 targets)

| Tool | File | Operation(s) | Now → after brief 01 |
|------|------|--------------|----------------------|
| `deskpost` | `tools/desk/cmd/deskpost/github.go` | getPR, getIssue, listReviews, listFiles, combinedStatusAt, checkRunsAt, postReview, postComment, markReadyForReview, RepoVisibility, IssueReactions, trust GraphQL | host literal → `deskkit.GitHubAPIBase`; behavior extracted verbatim into `forge_github.go` (goldens) |
| `deskevidence` | `tools/desk/cmd/deskevidence/github.go` | fetchRemoteFile, commitFile (Contents API) | host literal → `deskkit.GitHubAPIBase`. Contents-API commit is Evidence-landing, NOT a frozen forge op (see delta D3) |
| `deskrelease` | `tools/desk/cmd/deskrelease/github.go` | getRef, createTagRef (git-data refs) | host literal → `deskkit.GitHubAPIBase`. Tag/ref ops are release-integrity, NOT a frozen forge op (delta D3) |
| `desktoken` | `tools/desk/cmd/desktoken/desktoken.go` | list installations, exchange JWT | host literal → `deskkit.GitHubAPIBase`. Token mint is the identity layer, OUT of the interface (delta D2) |
| `deskadvisory` | `tools/desk/cmd/deskadvisory/advisory.go` | ghAPI GET (security advisories) | host literal → `deskkit.GitHubAPIBase`. Advisory read is not a frozen forge op (delta D3) |
| `deskkit` | `tools/desk/internal/deskkit/repovis.go` | HTTPRepoInfoFetcher: RepoVisibility, IssueReactions | already deskkit-level; default base aligned to `deskkit.GitHubAPIBase` |

### `gh`-CLI tools (reach the forge without a host literal)

| Tool | File | Operation(s) | Interface method |
|------|------|--------------|------------------|
| `deskpr` | `tools/desk/cmd/deskpr/deskpr.go` | `gh pr create --draft`, `gh pr view/list` | `CreateDraftChange` (+ reads via `GetPullRequest`) |
| `deskfile` | `tools/desk/cmd/deskfile/deskfile.go` | `gh issue create`, `gh issue comment`, `gh issue view` | `FileIssue`, `PostComment`, `CloseIssue` |
| `deskclose` | `tools/desk/cmd/deskclose/exec.go` | `gh issue/pr view`, `gh issue/pr comment/close` | `GetIssue`, `GetIssueTyped`, `GetPullRequest`, `PostCommentTyped`, `ListCommentsTyped`, `CloseIssueTyped`, `ReopenIssue` (verify-gate-refire only) |
| `deskreply` | `tools/desk/cmd/deskreply/deskreply.go` | `gh pr/issue comment` | `PostComment` |
| `deskflip` | `tools/desk/cmd/deskflip/flip.go` | `gh pr ready` | `MarkReadyForReview` |

These are NOT rewired in brief 01 — see delta D1.

## Residual forge-CLI call sites (brief 08 task 1)

Brief 08 makes the closed surface an enforced fact. The machine-readable half of this section is
`tools/desk/internal/forgeban/allowlist.go`, which the gate (`TestNoForgeCLIShellout`) reads; this
table is the human-readable map, and the two are reconciled by the gate's stale-row detection — a
permit that no longer matches a call site fails CI, so neither can rot silently.

**Measured at landing: 25 forge-CLI call sites across 23 declarations, plus 14 exec sites whose
argv[0] is not a compile-time constant.** One call site was RETIRED by this brief:

| Retired | Was | Now |
|---------|-----|-----|
| `fanoutloop` dispatch-claim sink | `gh api -X DELETE repos/<o>/<r>/git/refs/dispatch/<key>` — the stream's live passthrough: an argv carrying a whole REST path, so the reach was every endpoint by every method | `DeleteRef(repo, "dispatch/<key>")` (op 15), ref-validated inside the repo's namespace before a request exists |

**Follow-up (issue #834): two more reads retired.** The verify FAIL on Verify row 3 (issue #834)
noted the ban half shipped as a ratchet rather than closure-to-zero. Two of the three residual
`exec.Command("gh", …)` naive-grep hits were display-only reads whose stated blockers had gone
stale — the ops they needed had landed since brief 08:

| Retired | Was | Now |
|---------|-----|-----|
| `deskroster` `ghViewPR` | `gh pr view --json state,isDraft,title` (listed under **identity**/no-op — blocked on a `title` field `GetPullRequest` lacked) | `GetPullRequest` (op 1), which gained `Title` with its `deskpr edit` consumer; the merged/closed display state is derived from `State`+`Merged` |
| `deskroster` `ghListOpenPRs` | `gh pr list --state open --json number,title,isDraft` (listed under **no enumerated op**) | `ListOpenChanges` (op 23), which landed with `deskboard`'s `fetchOpenPRs` |

Both are READ-only display annotations under the session's own minted App token (not a write), so
no token-custody ruling gated them. The forge-CLI ceiling came down 9 → 7.

**forge-gitlab/11 closes the last naive-grep hit.** `repohardenguard`'s `ghRun` — the guard's
arbitrary `gh api <endpoint>` reads — is retired onto op 40 `RepoHardeningRead` under a dedicated
read-only `auditor` identity (#857's ruling: option 1). fg/08's Verify row 3 (the whole-tree grep)
closes to **0**; its `forgeban` permit row is removed and the ceiling comes down 7 → 6.

| Retired | Was | Now |
|---------|-----|-----|
| `repohardenguard` `ghRun`/`ghGet` | `gh api <endpoint>` — arbitrary GET parsed out of a checklist document (rulesets, branch protection, App permissions, `repos/<repo>` preflight, `/user` identity) | `RepoHardeningRead(repo, kind)` (op 40) under the `auditor` role, over a closed kind vocabulary; the identity line reads the role's known `[bot]` login instead of `/user` (an App token cannot read it) |

The rest are classified, not migrated. Every one is blocked on a decision this brief does not own:

| Class | Call sites | What blocks the migration |
|-------|-----------|---------------------------|
| **identity** | `deskclose`, `deskdigest`, `deskfile`, `deskflip` (7 sites), `deskreply`, `deskpr`, `deskboard`, `deskmerge`, `deskdisposition`, `issueboard`, `scanloop` | Each reaches the forge under the caller's AMBIENT CLI credential BY DOCUMENTED DESIGN ("gates WHETHER and WHAT, never WHO … mints no App token on any path"). Both backends REFUSE to build a client without an explicitly minted token — deliberately (brief 07's posture, mirroring #562/#563). Routing these through the seam therefore changes WHO performs each write. That is a **token-custody ruling**, not a transport change, and it is the single decision gating ~20 of the 25 sites. (`deskroster` was here — its two reads migrated under #834; see the follow-up table above.) |
| **no enumerated op** | labels (`deskdispatch`, `deskflip`, `deskdisposition`, `scanloop`), branch→PR resolution (`deskpushguard`), issue listing + GraphQL counts (`issueboard`, `deskboard`), merge-authority read (`deskmerge`), trust-association read (`scanloop`) | Spec §6's freeze rule forbids adding a method without converting its consuming call site in the same change. Each of these is a real op set with a real GitLab mapping question (project-scoped labels, MR source-branch lookup, issue IID sequences) and needs its own brief rather than a speculative method. (`deskroster`'s `pr list` was here — migrated onto the now-landed `ListOpenChanges` under #834; `deskdisposition sweep`'s `pr list` followed it onto the same op under #1123, which is what made that verb readable on a GitLab project instead of reporting the queue UNKNOWN.) |
| **not a forge op at all** | `deskadvisory` (`gh auth token`) | The identity layer (delta D2) — `gh auth token` READS the ambient CLI credential rather than performing a forge operation, and there is no Forge method it could move to. (`repohardenguard`'s hardening reads were here; forge-gitlab/11 gave them their own enumerated op, op 40, so this class is down to one site.) |

The 14 unresolved-argv sites are a **could-not-check ledger, not a permit**: each runs a resolved
`statusgen`/`desktoken`/callout binary or a caller-supplied argv, none launches a forge CLI on any
path the checker can reach, and none can be PROVEN not to — so they are recorded as what they are.
`askassay`'s entry carries a correction to the brief's own premise: the brief describes its `gh`
entry as a vestigial binary-present probe that can simply be dropped, and the tree does not agree —
`readOnlyBinaries["gh"]` backs two live registry questions through a default-deny read-only guard,
so dropping it removes two answers rather than a dead check. Re-sourcing those answers through the
interface is a brief of its own.

## Reconciliation deltas vs spec §6

- **D1 — call-site migration is staged, not wholesale (task 4 scope).** Brief 01 delivers the
  seam and its golden safety-net, and neutralises the direct host-literal construction so
  Verify item 2 is 0. The `gh`-CLI call sites and the bespoke per-tool REST clients are NOT
  ripped through the interface in this change: each carries tool-specific error mapping (e.g.
  `deskrelease`'s 422→Refused tag guard, `deskpost`'s 403 App-permission diagnosis and 401
  re-mint) whose wholesale relocation is exactly the "subtle behavior change survives per-tool
  tests" hazard the brief's exec-tier note names. Zero behavior change is the deliverable, so
  each tool migrates behind the goldens in its own follow-on change (freeze rule: a consuming
  tool per addition). The `github` implementation captures the behavior verbatim so a migrating
  tool has a pinned contract to stay equal to.
- **D2 — token minting is excluded from the interface.** Spec §6 lists the operation set; App-
  JWT / PAT minting is the identity layer (spec §2, §5) and stays in each tool. A `Forge`
  receives an already-minted token (the `GitHubForge.Token` field). `PushTransportHint` (op 14)
  carries the transport SHAPE only — no secret.
- **D3 — three direct-HTTP operations are NOT frozen forge ops.** `deskevidence`'s Contents-API
  Evidence commit, `deskrelease`'s git-data ref read/tag create, and `deskadvisory`'s advisory
  read each construct `api.github.com` but are not in the spec §6 frozen list (Evidence landing,
  release integrity, and advisory intake are distinct concerns). Brief 01 relocates their host
  literal into `deskkit.GitHubAPIBase` (so Verify item 2 is 0) but does NOT add them to the
  `Forge` method set — that would violate the freeze rule (no consuming reframe in this change).
  If a second forge needs them, each is added with its consuming tool.
- **D4 — reads added beyond the bare spec list.** `GetPullRequest`, `GetIssue`,
  `ListChangedFiles`, and `RepoVisibility` are consumed by shipping tools (`deskpost`'s
  flip/review/risk/public-repo gates) and are therefore in the frozen set even though spec §6's
  prose enumerates the mutations and the two "read … at head" rollups. They are not additions
  beyond what a shipping tool consumes — they are the reconciliation the brief's task 2 asks for.

## Golden corpus

### gitlab (brief 02)

`forge_gitlab_test.go` (`TestForgeGitlabGolden`) pins the GitLab backend the same way — request
method, ESCAPED path, query, write bodies, `X-Next-Page` pagination, result mapping and error
classification, one golden per scenario. `TestForgeGitlabCoverage` is the reconciliation: it
measures the corpus against the frozen `Forge` interface (by reflection) AND against this
document's method-set table, and fails naming any operation with no case. `TestForgeGitlabTierErrors`
holds the three-state surface — 401/403/404 each arrive as a `could-not-check` refusal carrying a
`ForgeAPIError`, never as an empty result. `forge-gitlab-mutations.json` is the re-runnable
`muhar` spec for the mappings that would otherwise fail silently (`go run ./cmd/muhar -j 0 -spec
internal/deskkit/forge-gitlab-mutations.json` from `tools/desk`).

### github (brief 01)

`forge_github_golden_test.go` (`TestForgeGithubGolden`) pins one case per operation (plus the
`read_file` / `write_file_*` cases added with the file ops) — request
method/path/query, write bodies, pagination (`per_page=100`, multi-page walk, short-page stop),
result mapping, and error classification (404 → `IsForgeNotFound`; 403 → `ForgeAPIError`).
`TestForgeGithubGoldenCount` guards the floor (≥ 10). Regenerate on an INTENTIONAL change with
`-update`; an unintentional wire change shows as a golden diff — the single-point-of-failure
control the brief names, independent of the per-tool tests.

| 61 | `ListIssueLabelEvents(repo, number)` | read typed issue stamp provenance for pre-work verifier admission | `GET /issues/{n}/timeline`, bounded, ordered label applications and removals | `GET /projects/:id/issues/:iid/resource_label_events`, bounded add/remove history with user; never the MR endpoint | implemented |
| 64 | `IssueLabelHistory(repo, number)` | ONE issue's whole label history for the label-removal hold: every label application and removal with its actor's login and numeric id, INCLUDING an event whose label the forge no longer names (kept, with an empty name); `Complete=false` when a pagination bound was hit, never an error and never a short history. Consumers: the `label-events` kind of `deskread` (the statusgen scanner's hold) and the issue board's read | `GET /repos/{o}/{r}/issues/{n}/timeline?per_page=100`, paginated (40 pages); `labeled`/`unlabeled` entries only, actor login and id; page bound reached with a next page → `Complete=false` | `GET /projects/:id/issues/:iid/resource_label_events?per_page=100`, paginated (25 pages); an event whose label was deleted is kept with an empty name; page bound → `Complete=false`; never the MR endpoint | implemented |

The pre-work verifier reader consumes this issue-specific operation with the existing
`ApplyLabels(TargetIssue)` writer and model-stamp reader. Hitting a pagination bound is
could-not-check, never a successful partial provenance read.

| 62 | `RunLog(repo, run)` | read the log of ONE run as one part per job, each over-cap job keeping its true tail (`deskrun log`) | `GET /repos/{o}/{r}/actions/runs/{id}/logs` (`actions: read`); the redirect to the archive is followed under a download cap, and each top-level whole-job file is one part, and a job directory with no whole-job file of the same job is one part of its step files joined, under a job-count bound; an archive with no log file is could-not-check | `GET /projects/:id/pipelines/:id/jobs` (every page, under a page and job-count bound), then `GET /projects/:id/jobs/:job_id/trace` for EVERY job, streamed (`read_api`); a pipeline with no jobs is could-not-check | implemented |
| 63 | `RetryRun(repo, run)` | retry only the FAILED jobs of ONE run (`deskrun retry`) | `POST /repos/{o}/{r}/actions/runs/{id}/rerun-failed-jobs` (`actions: write`), never the whole-run rerun | `GET /projects/:id/pipelines/:id/jobs`, then `POST /projects/:id/jobs/:job_id/retry` for each failed job only (`api`); no failed job is could-not-check and nothing is written | implemented |

**Ops 62-63 (`RunLog`, `RetryRun`) were added by forge-neutral brief 17** under the same freeze rule, with
their consuming call sites in the same change: `deskrun log` and `deskrun retry`. `retry` inherits brief 14's
identity rule (a repo whose run credential resolves to a human is refused before any mint or request); `log`
does not need the release-runner credential and reads under the calling worker or reviewer role's own token,
because a log read must never require the capability that can cancel or delete runs. Log text is stripped of
terminal control sequences before it is printed. The goldens `run_log*` and `retry_run*` on both backends pin
the wire against recorded fixtures, including a multi-job GitLab pipeline whose every job trace is read and a
retry that touches only failed jobs; no live run or pipeline is exercised.


| 65 | `ChangesUpdatedSince(ctx, repo, query)` | Bounded all-state changes updated at or after an inclusive bound; consumed by the admitted `MirrorReadSource` | `GET /repos/{o}/{r}/pulls?state=all&sort=updated&direction=desc`, bounded descending walk/filter; the endpoint has no server-side since filter, reported explicitly | `GET /projects/:id/merge_requests?state=all&updated_after=…&order_by=updated_at&sort=desc`, bounded pages; MR identities and explicit merge state preserved | implemented |
| 66 | `IssuesUpdatedSince(ctx, repo, query)` | Bounded issues-only incremental observations; consumed by the admitted `MirrorReadSource` | `GET /repos/{o}/{r}/issues?state=all&since=…&sort=updated&direction=desc`, PR entries excluded | `GET /projects/:id/issues?state=all&updated_after=…&order_by=updated_at&sort=desc`, issue numbering retained | implemented |
| 67 | `CheckSuitesAtHead(repo, sha)` | the check SUITES at a commit with their asserted total — the container whose zero-run, unconcluded state the check-run rollup cannot show (#6234). Consumers: `deskflip` checks-green, `deskautolane` merge checks-green and `deskpost ready` precondition (c') | `GET /repos/{o}/{r}/commits/{sha}/check-suites?per_page=100`, paginated (25 pages); suite id, app slug, status, conclusion (null → empty), `latest_check_runs_count`, `created_at`; a short walk is returned short so the caller fails closed. Under `checks: read` only | no check-suite container: the EMPTY set, no request — a pipeline's pending jobs already appear in `ChecksAtHead` | implemented |

The incremental source reads use existing admitted transports and explicit read-only wrappers.
A ceiling is `Incomplete`, a failed page returns no successful population, and the conditional
capability is explicitly unsupported in this baseline. They grant no mirror retention,
scheduling, persistence, review/check completeness or service activation.

| 68 | `ConvertToDraft(nodeID)` | return a just-flipped change to draft; its ONE caller is the post-flip backstop (`deskkit.ReadyBackstop`, used by `deskflip` and `deskpost ready`), which reverts the flip when the forge reports the change `DIRTY`, or `BLOCKED` with a merge requirement unmet or unreadable (op 69; [#6508](https://github.com/medici-finance/assay/issues/6508)). Never a verb of its own ([ruling](https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155)) | GraphQL `convertPullRequestToDraft` | read the current title, then put the `Draft:` prefix back via `PUT`; an MR already a draft is not written | implemented |
| 69 | `MergeRequirements(repo, number)` | the merge requirements every reader sees alike: the conflict verdict, the review decision, and each required check (classic protection, rulesets, and the rollup's `isRequired`) with its latest result at the head. `mergeStateStatus` is computed for the reader, so an App that may not merge reads `BLOCKED` on a mergeable change; the post-flip backstop reads this on a `BLOCKED` read and reverts on any unmet or unreadable requirement, and on any base-branch rule the read sees but does not evaluate ([#6508](https://github.com/medici-finance/assay/issues/6508)). Consumers: `deskflip` and `deskpost ready` | GraphQL `pullRequest{mergeable reviewDecision baseRef{branchProtectionRule rules} commits(last:1){statusCheckRollup}}` | none: GitLab never serves `BLOCKED`, so the read is Unverifiable and issues no request | implemented |

The backstop reads the merge verdict from `PullRequest.MergeStateStatus` (GitHub's REST `mergeable_state`,
upper-cased). GitLab serves none yet, so on GitLab the backstop reports could-not-check and leaves the change
ready. The goldens `convert_to_draft*` on both backends pin the wire; `merge_requirements*` pin op 69.
