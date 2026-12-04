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

Build against a pinned Assay source checkout. Add your module and Assay's `tools/desk` module to a temporary Go workspace. The workspace uses the Assay module's sibling replacements.

```sh
go work init /path/to/your/module /path/to/assay/tools/desk
go -C /path/to/your/module build .
```

At runtime the tool uses the supplied credentials and policy. It can run with an empty home directory.
