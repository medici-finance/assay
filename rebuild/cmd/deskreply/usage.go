package main

const usage = `deskreply — post a plain reply comment, or upsert a workpad comment, on YOUR OWN
open pull request.

USAGE:
  deskreply <owner/repo> <pr> --body-file F [--kind mr] [--dry-run]
  deskreply <owner/repo> <pr> --workpad --body-file F [--kind mr] [--dry-run]
  deskreply --version

deskreply posts as the worker App, never as the reviewer App. One exception: under the
verify-desk loop, on a PR the verifier App opened, it posts as the verifier App. In that
loop it refuses (exit 6) when the PR's author cannot be read. It has
TWO verbs, both scoped to YOUR OWN open PR: a plain reply (always a new comment), and
--workpad (find the newest unresolved comment authored by the posting identity that
carries the workpad marker and edit it in place, or create the first one — never a
second). Neither verb reviews, verdicts, readies, or merges. Before writing, it
checks that the PR is OPEN and its head is in the same repository. This checkout must
match the head branch or the exact head commit. A fork is refused (exit 5). An
unconfirmed head repository is unverifiable (exit 6).

--dry-run runs every check the real call runs — including the forge reads (the PR's
open/head-branch state, and with --workpad, the candidate comment list) — and stops
immediately before the one mutating call, exit 0, writing nothing. On the plain path it
prints "DRY-RUN: would post on PR #<n>"; with --workpad it prints "WORKPAD: would edit
#<id>" or "WORKPAD: would create". It is a REHEARSAL, not an offline check: it still
opens a connection to the forge, so a network outage a real reply would hit, this hits
too — rehearse the shape, not the reachability.

--kind mr (pr is accepted as an alias of mr) forces the object kind for <pr>. It matters
when GitLab's separate issue/MR sequences both have a match at this number: without it
the post refuses with could-not-check (exit 6); with it the note goes to the merge
request's thread only, never the issue's. On GitHub it is accepted and changes nothing.
--kind issue is refused (exit 5): deskreply only replies on your own PR; comment on an
issue with deskfile attach --kind issue. Any other value is refused as the sibling verbs
refuse it.

The body is read from --body-file only (no stdin / inline body), is capped at 16 KiB, and
is secret-scanned; there is no override flag.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.

WORKPAD BODY — supported with installed binaries (no source checkout needed).
Exactly one <!-- assay:workpad --> marker must be on its own line, outside a code
fence. Use the four sections below in order. The optional stamp must be safe for
the PR's audience; omit machine paths, session identifiers and scratch names.
Set REPO and PR to your own open PR, then replace the example section content:

WORKPAD=$(mktemp "${TMPDIR:-/tmp}/workpad.XXXXXX")
cat > "$WORKPAD" <<'WORKPAD_BODY'
<!-- assay:workpad -->
example@abc1234

## Plan
- Describe the next step.

## Acceptance criteria
- Copy the item's acceptance criteria.

## Validation
_none yet_

## Notes
_none yet_
WORKPAD_BODY
export DESK_LOOP=worker-desk
deskreply "$REPO" "$PR" --workpad --body-file "$WORKPAD" --dry-run

Only after the rehearsal succeeds, run the same command without --dry-run to
upsert your one workpad. Dry-run performs forge reads but posts nothing; it is
not an offline command. A template is body data, never posting authorization.

OPTIONAL Go renderer — requires a source checkout of medici-finance/assay and Go.
It calls the real internal deskkit.Render library; it is not an installed command
or an API import available to consumer modules. From that checkout's root:

go -C tools/desk run ./examples/workpad-render > "$WORKPAD" <<'WORKPAD_JSON'
{"Stamp":"example@abc1234","Plan":"- Describe the next step.","Acceptance":"- Copy the item's acceptance criteria.","Validation":"_none yet_","Notes":"_none yet_"}
WORKPAD_JSON

The source renderer only formats stdin JSON. Its output still goes through the
same deskreply --workpad --body-file and --dry-run checks above; neither example
changes exact-marker validation, PR ownership, identity, scanning or budgets.`
