package main

const helpHead = `deskread — read-only forge reads on the seam, as JSON

addressing: per-repo kinds (issues, issue-list, changes, default-branch, commit-changes) take --repo
<owner/repo>; per-issue kinds (trust, issue, issue-states, label-events) take --issue <owner/repo#N>;
per-change kinds (change, change-commits, change-files, reviews, change-trust) take --change
<owner/repo#N>; comments takes exactly one of --issue and --change. commit-changes also takes
exactly one --sha <40-hex commit SHA>, and no other kind takes --sha. Each address flag repeats, and ONE
invocation serves the whole set, read concurrently (--max-parallel, default 6).
--state: issue-list (open|closed|all, default open) and changes (merged|closed|all,
required); any other word, or --state on another kind, is refused. --label: issue-list
only; ONE label (a comma is refused — the forge reads it as a list).

output: a versioned JSON envelope on stdout

  {"schema": 1, "kind": "issues",
   "repos":   [{"repo": "o/n", "issues": [{"number": …, "state": "open", …}]}],
   "partial": [{"repo": "o/n", "reason": "…"}]}

  per-repo kinds answer under "repos": issue-list adds "incomplete" and "pageCap" beside
  "issues" (each issue also carries "closedAt" once closed); changes answers "changes" with
  "incomplete" and "pageCap" (each change also carries "updatedAt", the forge's last-modified
  time, and the walk is most-recently-updated first, so a window older than every listed
  "updatedAt" is fully covered even when "incomplete" is true); default-branch answers
  "defaultBranch"; commit-changes answers "commitChanges", the change numbers in any state (an
  empty list is the answer "no change is behind this commit").

  {"schema": 1, "kind": "trust",
   "items":   [{"repo": "o/n", "number": 7, "trust": {"bodyEditedAt": "…", "complete": true,
               "bodyHistoryKnown": true,
               "events": [{"authorLogin": …, "authorId": …, "createdAt": …, "editedAt": …}]}}],
   "partial": [{"repo": "o/n", "number": 7, "reason": "…"}]}

  {"schema": 1, "kind": "comments",
   "items":   [{"repo": "o/n", "number": 7, "comments": [{"authorLogin": …, "authorId": …,
               "createdAt": …, "body": …, "databaseId": …, "authorType": …, "url": …,
               "updatedAt": …}]}],
   "partial": [{"repo": "o/n", "number": 7, "reason": "…"}]}

  per-issue and per-change kinds answer under "items", one key per kind: "issue",
  "issueStates", "labelEvents", "change", "changeCommits", "changeFiles", "reviews"; change-trust
  answers "trust", the trust kind's shape read on the change.

  reviews answers a list, [{"authorLogin": …, "authorId": …, "submissionId": …, "url": …, "state": "APPROVED|CHANGES_REQUESTED|
  COMMENTED|DISMISSED|PENDING", "commitId": …, "submittedAt": …, "body": …}], every submission oldest first
  (an empty list is a real answer: nobody has reviewed). It is transport: it carries no verdict.

  label-events answers {"complete": …, "events": [{"label": …, "removed": …, "createdAt": …,
  "actorLogin": …, "actorId": …}]}: the whole history oldest first, an event whose label the
  forge no longer names kept with an empty "label", an absent actor kept as an empty login and
  id 0. "complete": false means a page bound was hit and the history is partial. The kind is
  transport: it carries no verdict about the events.

A repo (or issue, or change) that could not be read lands in "partial" with its reason and is
ABSENT from "repos" ("items"); the exit code is still 0. That is deliberate: a caller must be
able to tell "no open issues" / "no comments" from "could not look". Exit 6 only when NOTHING in
the set could be read. A trust read's "complete": false means the thread overflowed the single
bounded page — the caller fails that issue closed; it is an answer, not a partial. The same holds
for every "complete": false and "incomplete": true the other kinds carry.

Absent is never a value: an empty "authorType", "updatedAt", "closedBy", "mergeCommitSha",
"crossRepo" or "headRepo" is could-not-check for the consumer, never "User", "unedited", "no
closer", "no merge commit" or "same repository". A file with "patchAbsent": true has a patch
the forge did not serve, never an empty one. No kind maps any of these to an outcome.

identity: two transports, named in the envelope's "identity" object and on one stderr line.
  app-custody (the default): reads authenticate as this session's minted App role via the deskkit
  resolver. There is no ambient-credential fallback: a session with no resolvable role is
  refused, never silently degraded onto whatever the local forge CLI happens to hold.
  ci-workflow-token (opt-in): --ci-workflow-token alone selects it. It is CI-only (refused
  outside a CI job and on pull_request_target), read-only (every write method is refused),
  same-repository (only the job's own GITHUB_REPOSITORY is read; another --repo lands in
  "partial" and a --issue/--change in another repository is refused), and limited to these kinds:
  `

const helpTail = `.
  The token is read from DESKREAD_CI_WORKFLOW_TOKEN only and must be
  an installation token (ghs_); without the flag that variable is ignored. A refusal reads
  "deskread: refused [ci-transport:<layer>]: <reason>" and exits 5. The identity object's
  repository and runId are copied from the environment and are NOT verified: CI detection is a
  guard against misuse, not proof of a CI job.
`
