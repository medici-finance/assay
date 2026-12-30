# Forge change library

Import `github.com/medici-finance/assay/tools/desk/forgechange` to build a GitHub PR or GitLab MR tool. Construct a client with the forge name, canonical HTTPS project URL, repository slug and credential. The project URL binds GitHub to github.com and GitLab to its configured HTTPS installation. Use `OpenChanges`, `OpenChangeRows`, `Comments`, `Change` and `ChangedFiles` for reads. `Change` reports the change author and draft flag. `OpenChangeRows` returns the open changes newest first with number, author, draft flag, state, head, base and URL in one listing read, with no per-change or pipeline reads; it reports when the listing stopped at its cap. `ChangesUpdatedSince` returns changes updated at or after a bound, with draft flags. Its coverage says whether the read was complete. An incomplete read leaves `ObservedUpTo` zero, so keep the previous watermark. `MintGitHubToken` exchanges an App private key for an installation token restricted to one repository.

`PublishComment` posts an ordinary conversation comment. Supply the reviewed head, the operator-authorized repository visibility and any publication scan inputs. The library checks current visibility and head before writing or accepting an already-posted receipt. Callers own credential caching, retries and the publication receipt store. The library trims whitespace and normalizes case in publication lists. For private repositories, it checks both full slugs and short references such as `name#4`. Use the `PublicationNotice` callback to collect sanitized scan notices, including when no withheld identifiers are supplied.

`AddReaction` reacts to a change with one of these GitHub reaction values: `laugh`, `confused`, `heart`, `hooray`, `rocket` or `eyes`. GitLab receives the matching award emoji. `+1` and `-1` are refused, because a thumbs-up from an App account on a change reads as an approval. It checks the head and visibility the same way `PublishComment` does, but only at the moment of writing: a reaction is attached to the change, not to a head, and it does not record the head it was given at. It stays on the change after later pushes, and a repeat at a new head returns the existing reaction as success. On GitHub the credential needs write access to issues or pull requests, the same as `PublishComment`.

`AddCommentReaction` reacts to one conversation comment on a change, named by the `DatabaseID` that `Comments` returns. It admits the same reactions as `AddReaction`, refuses `+1` and `-1` before any request, and runs the same head and visibility checks. On GitHub it first reads the comment and refuses one that is not on this change, because the comment reactions endpoint is scoped to the repository; a 201 or a 200 with the existing reaction is success. Diff review comments are not covered. On GitLab it awards the emoji on the merge request note. GitLab answers a repeat award on a note with 404, the same status as a missing note, so a 404 counts as success only when a read of the note's awards shows this account's award of that name. Each call leaves one `comment-reaction` audit record carrying the comment id.

`PublishReviewComments` places up to 50 comments on head-side lines of a change's diff. Every body passes the same visibility and content checks as `PublishComment` before the first write, and the change must still be open at the reviewed head before each write. It returns one outcome per comment, in input order: `posted`, `already-present` or `unplaceable`. Each posted body ends with a hidden marker carrying `InlineCommentKey(head, comment)`. A comment counts as already present when the caller holds a receipt for that key (`AlreadyPosted`), or when a comment by the publishing account already carries the marker. A repeat run, including one after a run that stopped partway, therefore writes only the comments still missing. A line the forge refuses to place is reported `unplaceable` and costs the other comments nothing. On GitHub, pass the publishing account's numeric id as `AuthorID`. The library cannot check it before writing, because an installation token cannot read its own account. A wrong id stops the run after the first review lands: every comment in it is recorded `failed`, with the id GitHub gave the review. A rerun with the same wrong id does not see its own markers and posts the comments again, so fix the id before rerunning. The comments go up as one `COMMENT` review at the reviewed head. If GitHub refuses that review with HTTP 422, each comment is posted as a review of its own, and a comment refused on its own is the unplaceable one. Any other refusal, a 400 included, stops the run. On GitLab the account comes from `GET /user`. The library builds each diff position from the merge request's diff refs and file list: the path before a rename, `new_line` alone on an added line, and both lines on an unchanged one. A path that is not in a complete file list, or a deleted file, is unplaceable without a write. On an error, the outcomes cover the comments settled before it.

The `ForgeID` on an outcome is not always the same kind of id. For `already-present` it is the id of the existing inline comment that carries the marker, or zero when only the caller's receipt matched. For `posted` on GitHub it is the id of the review the comment went up in, so all comments of one batch review share it. For `posted` on GitLab it is the id of the comment's own diff note. A `failed` audit record carries an id only when the forge answered a write the library could not confirm.

Set `Config.Audit` to receive one `AuditRecord` per outcome: the time, operation, repository, change, head, result, the forge id of what was written and, for inline comments, the path, line and key. A refusal before any write is recorded as `refused`, and a write that failed or never ran because the run stopped as `failed`. `PublishComment`, `AddReaction` and `AddCommentReaction` record when a sink is set. `PublishReviewComments` refuses to run without one. The library keeps no audit file of its own, and a record never quotes a body.

## Review threads

`ReviewThreads` lists a change's review threads: diff threads on GitHub, resolvable diff discussions on GitLab. The change must be open at the reviewed head before and after the read. Each thread carries its id, resolved flag, path, line, its first comment (id, author id, body, created time) and every visible reply with its id, author id, body and created time. GitLab system notes and internal notes are left out, and so are GitHub comments still pending in an unsubmitted review. On GitHub, `Outdated` marks a thread whose line has moved; GitLab reports no such flag. The listing reads at most 10 pages of 100 threads and 100 comments per thread on GitHub, and at most 25 pages of 100 discussions on GitLab. A change or thread past those bounds is listed in part, with `Complete` false on the listing and on the thread. An incomplete listing is never evidence that a thread or reply is absent.

`ReplyToThread` posts a reply in a thread whose first comment the publishing account wrote. Before writing, or before accepting an already-posted receipt, the library checks that the body with its marker is 1 to 16 KiB, the live repository visibility is inside `MaxVisibility`, the body passes the same publication scans as `PublishComment`, the change is open at the reviewed head, and a fresh read of the thread shows it on this change and opened by the publishing account. A thread opened by anyone else is refused. Key the caller's receipt store on `ThreadReplyKey(number, threadID, head, body)` and set `AlreadyPosted` when it holds one. The posted body ends with a hidden marker carrying that key, so a reply by the publishing account that already carries it is reported `already-present` even when the receipt was lost. On GitHub the reply goes to the thread's first comment through the REST replies endpoint. On GitLab it is a note added to the discussion.

`ResolveThread` resolves a thread the publishing account opened. It makes the same visibility, head and ownership checks, then re-reads the thread immediately before resolving. Pass the ids of the replies the caller read as `SeenReplies`. A visible reply by anyone else that is not in the list refuses the resolve, so a human's late visible answer is never resolved away. A thread read in part is refused for the same reason. GitLab internal notes are not read, so a late internal note does not refuse a resolve. The returned outcome is one of:

| Outcome | Meaning |
|---|---|
| `resolved` | The forge confirmed the thread resolved. |
| `already-resolved` | The thread was already resolved. Nothing was sent. |
| `refused` | The library refused, or the forge answered with a client-error status, such as a GitLab Reporter's 403 or a GitHub permission error. The thread is unchanged. |
| `failed-before-send` | A read the checks need failed, so the resolve was never sent. The thread is unchanged. |
| `ambiguous` | The resolve was sent and not confirmed: a server error, a cut connection, or an answer that did not show the thread resolved. It may have landed, so read the thread again. |

On GitHub, pass the publishing account's numeric id as `AuthorID`, as for `PublishReviewComments`. The ownership check on reply and resolve is only as good as that id: the library cannot confirm it before writing, a reply's answer is checked afterwards, and a resolve's actor is not checked. On GitLab the account comes from `GET /user`, and an `AuthorID` that differs from it is refused. Audit records have operation `thread-reply` or `thread-resolve` and carry the thread id. A reply's record also carries its key. A `failed` resolve record's reason starts with its outcome.

Review-thread permissions:

| Forge | List (`ReviewThreads`) | Reply (`ReplyToThread`) | Resolve (`ResolveThread`) |
|---|---|---|---|
| GitHub App installation credential | Pull requests: read, Metadata: read (inferred, see below) | Pull requests: write | Pull requests: write (unverified, see below) |
| GitLab credential | `read_api` | `api`, held by a member who may comment on merge requests | `api`, held by a Developer or above, or by the merge request's author |

GitHub's table of permissions required for Apps lists the REST reply endpoint (`POST /repos/{owner}/{repo}/pulls/{pull_number}/comments/{comment_id}/replies`) under pull request write access. The list, the thread read before each reply or resolve, and the resolve itself use GraphQL (`reviewThreads` and `resolveReviewThread`), and GitHub's documentation does not map GraphQL fields or mutations to App permissions. It tells App authors to test them, and says a request made with an installation credential depends only on the App's permissions. The only documented rule for resolving is the web one: the pull request's author, or anyone with write access, can resolve a conversation. Pull requests: write for `resolveReviewThread` is therefore inferred, not established. If GitHub answers a resolve with a permission error, the library reports `refused`. GitLab's documentation requires the Developer, Maintainer or Owner role, or authorship of the merge request, to resolve a thread. GitLab refuses a Reporter's resolve with a client-error status, 403 in the tests here, and the library reports any client-error answer as `refused`.

## Issues

`Issue` reads one issue: number, state (`open` or `closed`), title, body, author, created and updated times, URL, GitLab's confidential flag and `Digest`, which is `IssueDigest(title, body)`. A pull request or merge request number is refused. On GitHub the read reports which kind the number is; on GitLab only the issue endpoint is asked, and issue and merge request numbers are separate sequences.

`IssuesUpdatedSince` returns issues updated at or after a bound, in every state, with pull and merge requests left out. Coverage works as for `ChangesUpdatedSince`: an incomplete read leaves `ObservedUpTo` zero, so keep the previous watermark. A listed record carries no confidential flag and no comments, so read the issue with `Issue` before acting on it.

`IssueComments` reads an issue's whole conversation, oldest first. The number is first read as an issue, so a change number is refused. GitLab system notes and internal notes are left out.

`PublishIssueComment` posts a comment on an issue. Pass the `Digest` from the `Issue` read the comment answers. Before writing, or before accepting an already-posted receipt, the library checks that the body is 1 to 16 KiB, the live repository visibility is inside `MaxVisibility`, the body passes the same publication scans as `PublishComment`, and a fresh read shows the issue open, not confidential and still at that digest. An edit to the title or body after the caller's read is refused. Key the caller's receipt store on `IssueCommentKey(number, digest, body)` and set `AlreadyPosted` when it holds one; a replay then records `already-present` and does not write. The audit record has operation `issue-comment` and carries the digest. Labelling, closing, assigning and editing issues are not offered.

Issue permissions:

| Forge | Read (`Issue`, `IssuesUpdatedSince`, `IssueComments`) | Comment (`PublishIssueComment`) |
|---|---|---|
| GitHub App installation token | Issues: read, Metadata: read | Issues: write |
| GitLab token | `read_api` | `api`, held by a project member of Reporter rank or above |

The visibility check reads the repository (GitHub Metadata: read, GitLab `read_api`). GitLab returns a confidential issue only to members who can see it; the library refuses to comment on one, whatever the token can read. Internal notes are dropped from `IssueComments` even when the token can read them.

`ChangedFiles` brackets the file list with change reads and returns the observed head. Compare it with any earlier head before using their data together.

The GitLab conversation list carries comment text and identifiers. System notes and internal notes are left out of it, as they are from `IssueComments`. For command discovery, fetch the individual MR note using GitLab's notes API for its visibility, author type and unrounded edit timestamps.

## Landing

`NewLanding` gives a client to a service that opens, approves and lands changes by itself. It is bound to one repository on GitHub or on GitLab and to one account, and any number of goroutines may use it. Pushing and fetching stay with the service's own git.

```go
c, err := forgechange.NewLanding(forgechange.LandingConfig{
	Forge: "gitlab", URL: "https://git.example.com:8443/lab", Repository: "group/subgroup/service",
	Tokens: forgechange.TokenFunc(readMountedToken), HTTPClient: withOwnAuthority,
})
```

On GitHub, `URL` is the root of the REST API, `https://api.github.com`. On GitLab it is the address of the server, with its port and path.

`AllowHTTP` is off by default, and then only an `https://` address is taken. When it is on, an `http://` address is taken for any host, not only for a local one, and the credential goes there unencrypted. A proxy on the way, also one from the environment, then sees the credential. For an `https://` address it sees only the tunnel.

**Texts are not checked.** The other writers in this package check the repository's visibility and scan a text before they post it. `OpenPR` and `Approve` do neither: they send the title and the body that they are given. A service that uses them has to make sure itself that a text may be seen by everybody who can see the repository.

| Call | Meaning |
|---|---|
| `Ref(branch)` | The commit of a branch. `""` when it is absent, and only if the account can see the repository. |
| `FindPR(branch)` | The branch's change in any state: the open one first, else the newest. 0 when there is none. Changes from forks don't count. |
| `OpenPR(branch, title, body)` | Opens a draft against `main`, or returns the one that is open already. |
| `ClosePR(n)`, `IsOpen(n)` | Closing a closed or merged change succeeds and changes nothing. |
| `Approve(n, sha, body)` | Approves exactly this commit, if the change is at it. It doesn't look whether the change is open, comes from a fork or goes to `main`: the caller checks that. |
| `Approved(n, sha, login)` | Whether this account's approval of exactly this commit is there. One that was taken back doesn't count: on GitHub, a later review of the account that asks for changes, is dismissed or has an unknown state cancels it until the account approves again. In doubt false. Like `Approve` it doesn't look at the change's state, origin or target. |
| `OpenPRs()` | Number and text of every open change of the repository's own branches, or an error: for 5000 or more, and when the list keeps moving while it is read. A list of several pages, so 100 changes or more with those from forks, is read until two readings in a row name the same changes, at most four times. Changes that are closed and opened again at the right moments can still hide one. The list also lacks a merge request that GitLab is merging at that moment (`locked`), though `IsOpen` says yes for it. So a missing entry is no closed change: ask `IsOpen`. |
| `Who()` | Login and number of the account, and when its credential ends, if the forge says. On GitHub only for a user's token: the token of an App is refused. |

Every call takes a context. The credential is asked for every single request, so a new one is used as soon as `Tokens` returns it. No write is ever repeated: one that is given up, cut off or answered oddly is an error, and the caller looks before it tries again. No call merges or pushes. But an approval can release an automatic merge that somebody set on the change before, and closing words in a text (`Closes #1`) take effect when the change lands. Redirects are not followed. The library writes nothing to the disk or the terminal. It reads the environment only for a proxy, and not even that with an `HTTPClient` that has its own transport. (At the start of any program that links it, the desk tools' code checks once whether it is a hotfix build of theirs, and reads the variable for that.)

`forgechange/forgetest` has the cases that a client has to pass, with a fake GitHub and a fake GitLab, for a service that puts its own interface in front. `landing_service_test.go` is an example.

### Outcomes

| Error | Meaning |
|---|---|
| `ErrMoved` | The change isn't at the expected commit. Nothing was written, except as described for `Approve` on GitLab. |
| `ErrRefused` | The forge definitely rejected the request. Nothing was written, except as described for `Approve` on GitLab. |
| `RateLimited{After}` | Nothing was written, with the same exception. Pause before any further write. The pause is the one that the forge names, else a minute. It is at least a second and at most an hour. GitHub's reset time only counts when no requests remain and there is no `Retry-After` that can be read. |
| any other | Unknown: a write may have happened. Look before trying again. |

A server error, a timeout (also a proxy's 499), a 401 and a write that is redirected with a 301, 302 or 303 are unknown. A 401 says that the credential isn't accepted, which every request will find until it is mended. The text of an error has at most the last 1000 characters of the forge's answer, without the credential. It is cut at white space only, so another secret is whole or absent, and a caller can still find it. The errors within carry nothing of the answer. The text is one line, without control, direction or other invisible characters, but its words may still be the forge's or a proxy's, and after a network error it names the address that was dialled. So quote it in a log.

`Approve` reads where the change is before it writes. On GitHub, a push between the two isn't noticed: the approval is then given for the older commit, without an error, and `Approved` says no for the new one. GitLab compares the commit itself. So ask `Approved` for the commit that is about to land, and land exactly that one. After a further push, `Approved` still says yes for the older commit on GitHub, and no on GitLab.

### What is different on GitLab

- **The approval.** GitLab checks the commit that comes with an approval, but doesn't keep it: afterwards it only shows who approves, and an approval can stay through a push. So `Approve` also writes a note with the text and the commit. `Approved` is true only if the merge request and its newest version are at the commit, the account approves now, its approval isn't older than that version, and the account's note for this commit is there. An approval given on the web page therefore doesn't count. One withdrawn there is gone.
- **More than one request.** `Approve` withdraws an older approval of the account first, because GitLab takes no second one. When it stops halfway, `Approved` says false. Calling `Approve` again puts it right and writes no second note. If GitLab takes the approval but refuses the note, the error is `ErrRefused` and says so. A 409 for another reason than the commit is `ErrRefused` with GitLab's words.
- **Some seconds after a push** the merge request still shows the old commit. `Approve` is then unknown, not `ErrMoved`: it asks where the branch is. The same holds right after opening one.
- **The author's own approval.** GitLab Free accepts it. Only two different accounts protect from that, so compare what `Who` says for both.
- **GitLab without approvals.** If it doesn't show the approvals of a merge request to the account, `Approved` and `Approve` give `ErrRefused` with that reason, not "no". GitLab Free lets accounts approve, but has no rules that require it. Whoever lands a change has to ask `Approved`.
- **A branch that isn't there.** GitLab would open a merge request for it. `OpenPR` looks first and opens none.
- **Drafts** are marked by `Draft: ` before the title. Titles are cut to 255 characters.
- **Commands in texts.** GitLab runs lines of a text that start with `/`, as its source says (`lib/gitlab/quick_actions/extractor.rb`, read for 13.12 to 18.7 and the main branch). A carriage return ends a line too. Such a slash gets a backslash in front, which GitLab doesn't show outside of code. That is also done when only white space of any kind or characters that can't be seen come before the slash.
- **Accounts.** There are no Apps. Use two accounts, one that opens and lands and another that approves. A project or group access token brings its own bot account. It needs the scope `api`, and the Developer role. On a protected `main`, the landing account has to be allowed to push.
- **Expiry.** These tokens end at midnight UTC of a set day, at most a year ahead by default. Rotating one keeps its account. `Who` gives the day.
- **Addresses.** An installation under a path or on another port works, and so do subgroups. A proxy in front of GitLab must pass `%2F` in a path on as it is. `Client`, the older type above, takes only `owner/project`.

### What it was checked against

The fake GitLab answers as GitLab 18.7 CE was seen to do, and otherwise follows GitLab's source and documentation. The tests here run against fakes. A caller ran an earlier version of the library against GitLab 18.7 CE, with a project in a subgroup and the server under a path: open, list, approve, push over an approval, approve again, land, close, and `Who` for both accounts. The GitHub side has only run against the fake, never against GitHub itself. Not confirmed on a real GitLab: a version later than 18.7, the pause that a rate-limited GitLab asks for, an instance that hides approvals, an approval that asks for a password, and GitLab before 18.4, which doesn't say since when somebody approves. There the note carries the proof alone.

## Building

Build against a pinned Assay source checkout. Add your module and Assay's `tools/desk` module to a temporary Go workspace. The workspace uses the Assay module's sibling replacements.

```sh
go work init /path/to/your/module /path/to/assay/tools/desk
go -C /path/to/your/module build .
```

At runtime the tool uses the supplied credentials and policy. It can run with an empty home directory.
