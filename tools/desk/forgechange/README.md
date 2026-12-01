# Forge change library

Import `github.com/medici-finance/assay/tools/desk/forgechange` to build a GitHub PR or GitLab MR tool. Construct a client with the forge name, canonical HTTPS project URL, repository slug and credential. The project URL binds GitHub to github.com and GitLab to its configured HTTPS installation. Use `OpenChanges`, `OpenChangeRows`, `Comments`, `Change` and `ChangedFiles` for reads. `Change` reports the change author and draft flag. `OpenChangeRows` returns the open changes newest first with number, author, draft flag, state, head, base and URL in one listing read, with no per-change or pipeline reads; it reports when the listing stopped at its cap. `ChangesUpdatedSince` returns changes updated at or after a bound, with draft flags. Its coverage says whether the read was complete. An incomplete read leaves `ObservedUpTo` zero, so keep the previous watermark. `MintGitHubToken` exchanges an App private key for an installation token restricted to one repository.

`PublishComment` posts an ordinary conversation comment. Supply the reviewed head, the operator-authorized repository visibility and any publication scan inputs. The library checks current visibility and head before writing or accepting an already-posted receipt. Callers own credential caching, retries and the publication receipt store. The library trims whitespace and normalizes case in publication lists. For private repositories, it checks both full slugs and short references such as `name#4`. Use the `PublicationNotice` callback to collect sanitized scan notices, including when no withheld identifiers are supplied.

`AddReaction` reacts to a change with one of these GitHub reaction values: `laugh`, `confused`, `heart`, `hooray`, `rocket` or `eyes`. GitLab receives the matching award emoji. `+1` and `-1` are refused, because a thumbs-up from an App account on a change reads as an approval. It checks the head and visibility the same way `PublishComment` does, but only at the moment of writing: a reaction is attached to the change, not to a head, and it does not record the head it was given at. It stays on the change after later pushes, and a repeat at a new head returns the existing reaction as success. On GitHub the credential needs write access to issues or pull requests, the same as `PublishComment`.

`PublishReviewComments` places up to 50 comments on head-side lines of a change's diff. Every body passes the same visibility and content checks as `PublishComment` before the first write, and the change must still be open at the reviewed head before each write. It returns one outcome per comment, in input order: `posted`, `already-present` or `unplaceable`. Each posted body ends with a hidden marker carrying `InlineCommentKey(head, comment)`. A comment counts as already present when the caller holds a receipt for that key (`AlreadyPosted`), or when a comment by the publishing account already carries the marker. A repeat run, including one after a run that stopped partway, therefore writes only the comments still missing. A line the forge refuses to place is reported `unplaceable` and costs the other comments nothing. On GitHub, pass the publishing account's numeric id as `AuthorID`. The library cannot check it before writing, because an installation token cannot read its own account. A wrong id stops the run after the first review lands: every comment in it is recorded `failed`, with the id GitHub gave the review. A rerun with the same wrong id does not see its own markers and posts the comments again, so fix the id before rerunning. The comments go up as one `COMMENT` review at the reviewed head. If GitHub refuses that review with HTTP 422, each comment is posted as a review of its own, and a comment refused on its own is the unplaceable one. Any other refusal, a 400 included, stops the run. On GitLab the account comes from `GET /user`. The library builds each diff position from the merge request's diff refs and file list: the path before a rename, `new_line` alone on an added line, and both lines on an unchanged one. A path that is not in a complete file list, or a deleted file, is unplaceable without a write. On an error, the outcomes cover the comments settled before it.

The `ForgeID` on an outcome is not always the same kind of id. For `already-present` it is the id of the existing inline comment that carries the marker, or zero when only the caller's receipt matched. For `posted` on GitHub it is the id of the review the comment went up in, so all comments of one batch review share it. For `posted` on GitLab it is the id of the comment's own diff note. A `failed` audit record carries an id only when the forge answered a write the library could not confirm.

Set `Config.Audit` to receive one `AuditRecord` per outcome: the time, operation, repository, change, head, result, the forge id of what was written and, for inline comments, the path, line and key. A refusal before any write is recorded as `refused`, and a write that failed or never ran because the run stopped as `failed`. `PublishComment` and `AddReaction` record when a sink is set. `PublishReviewComments` refuses to run without one. The library keeps no audit file of its own, and a record never quotes a body.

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
