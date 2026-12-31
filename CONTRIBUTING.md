# Contributing

Thanks for your interest. A few expectations up front, so nobody is surprised:

- **Issues are the contribution surface.** Open an issue before investing in a change. The
  maintainers decide what enters the repository; an unrequested pull request may be closed
  undiscussed if it is not aligned with the direction. A linked issue is how that alignment
  is shown.
- **The maintainer merges.** Pull requests are reviewed at maintainer discretion; there is
  no SLA. Small, well-scoped changes with a clear problem statement (and a linking issue)
  fare best. Reviews may be assisted by automation, but a human maintainer is the merge
  authority.
- **Automation acts only on maintainer-approved items.** The maintainers run automated
  tooling over this repository. That tooling deliberately ignores issues, pull requests, and
  comments from outside contributors until a maintainer has engaged with them. If your item
  has not been picked up, it is waiting for a human maintainer — commenting more will not
  summon the bots.
- **CI for pull requests from forks requires maintainer approval** before it runs. This is
  intentional, and matches the fork-PR approval policy recorded for this repository.
- **A pull request carries a changelog fragment.** A required check fails without one. It is
  one file with one line; see [Changelog fragment](#changelog-fragment) below.
- **Consumers pin versions; this repo does not promise a moving main.** This repository is
  consumed by tag or commit SHA. `main` is the development tip and may shift; a release tag
  is the supported artifact. Anything you build against this work should pin a tag, and
  re-pin deliberately when you want a change.
- **Security problems** must never be a public issue. See [SECURITY.md](SECURITY.md).

## Inbound pull-request policy

The aim of these two guidelines is to **filter, not to deter** — they keep the review queue
honest without turning away a genuine contributor.

- **Issue-first.** A pull request from an author who is not already a maintainer should
  **link an open issue**. Open the issue, let a maintainer confirm the change fits the
  direction, then send the pull request linking it (a closing keyword such as `Fixes #123`,
  or just a `#123` reference, is enough). A pull request with no linked issue gets a friendly
  advisory comment and a `needs-issue-link` label; it is **not** closed for that reason today.
  If a grace-window auto-close is ever switched on, this page and the comment will say so
  plainly first.
- **A guideline on concurrent pull requests.** Please keep the number of pull requests you
  have open here at once **small** (the current guideline is three). Ten open pull requests
  from one author in a minute is not ten contributions; it is one prompt and a review burden.
  Going over the guideline earns an advisory comment and a `too-many-open-prs` label, not a
  closed pull request. Fewer, well-scoped changes land faster.

Both guidelines are **advisory** unless this page says otherwise: the automation comments and
labels, and a human maintainer decides. Maintainers, collaborators, and repository bots are
exempt from both.

## What must not appear in an issue or pull request

The same "filter, not deter" spirit applies to what a submission carries. A few things should
never end up in an issue, a pull request, a comment, or a commit here, not because we
distrust you, but because once they are published in a public repository they are hard to take
back:

- **Secrets and tokens of any kind:** API keys, access tokens, passwords, private keys,
  session cookies. If it authenticates something, it does not belong in a submission.
- **Personal data:** a real name beyond the display name on your own account, email
  addresses, operating-system usernames, home-directory or absolute local paths, hostnames,
  and machine or session identifiers. None of it helps a reviewer read the change, and all of
  it is hard to unpublish.
- **Private references the reader cannot open:** links or names of private trackers, private
  repositories, or internal project names. If someone reading your pull request cannot follow
  the reference, leave it out or describe the thing in the open instead.
- **Unsanitised transcripts, logs, and screenshots.** Paste them only after you have removed
  the categories above; a raw terminal capture or console log usually carries a path, a
  hostname, or a token you did not notice.
- **Anything captured from a system the reader cannot see.** If it came off a machine or a
  service that is not part of this public project, sanitise it first or leave it out.

This applies equally to a human contributor and to an AI agent acting for one. An agent's
output is not exempt: check it against this list before you post it. The agent's own
confidence that it is clean is not a check.

If something on this list does get pushed, a follow-up commit on the same branch does **not**
fix it: the history still carries it, and so does anything that already cloned or mirrored the
branch. Close the pull request, open a fresh branch with clean history, and tell a maintainer
so the exposure can be handled properly. [SECURITY.md](SECURITY.md) says how.

This project's own tooling scans for these classes before it posts, so its automated
submissions get a machine check. A contributor working with plain `git` and a forge CLI has no
such scan, so the check is yours to do by hand before you open the item.

## The trust bar

The guidelines above are the half of the bar you see as rules. The other half is what the
project's automation does with a submission from an account it does not recognise, and that is
written down here too — so the bar is a policy you can read and meet, not something that
simply happens to you. Nothing in this section changes anything above: the guidelines stay
advisory, and a human maintainer still decides everything that matters.

- **A submission from an unrecognised account may be measured.** There is tooling that gathers
  a fixed list of mechanical facts about such a submission and posts them as a short
  **provenance card** — a comment on the pull request. The facts are about the submission's
  shape and timing, never about you as a person: how old the account is against when it first
  did anything, how long the fork existed before the pull request was opened, how many
  pull requests the author opened across repositories in a day, what proportion of the
  author's earlier submissions were merged, whether the description is nearly identical in
  shape to another of the author's recent submissions, whether the commits are signed, and
  whether the diff touches the files that control what the build executes. The card states
  each fact with the ordinary innocent
  explanation beside it (a new account is how everybody starts; a fast fork-to-pull-request is
  what a prepared patch looks like), renders no score and no verdict, and closes with the same
  statement every time: it is not a judgement of the change, and the change is reviewed on its
  merits. A fact that could not be gathered is shown as *could not check*, never as silence.
  What the card measures, and what it deliberately never measures — no profile text, no
  follower counts, no employer, no location — is published in full in
  [docs/contributor-provenance.md](docs/contributor-provenance.md). The tooling never fetches,
  builds or executes your branch; every fact comes from public metadata.
- **There are four trust tiers, and only one of their effects is built.** The tiers are
  `unknown`, `blessed-once`, `contributor` and `maintainer`, and the model is published in
  [docs/contributor-trust.md](docs/contributor-trust.md).
  - *Built: how deep the review goes.* A pull request from an `unknown` or `blessed-once`
    author gets the deeper review: each claim in the description is checked against the diff,
    and the problem is reproduced before the change and shown fixed after it. A `contributor`
    or `maintainer` gets the standard review.
  - *Planned, not built:* continuous integration without a manual approve, automation acting
    on your items without a maintainer's comment on each one, and a fork changelog arrangement
    that depends on the tier. Today none of these reads a tier, and the changelog
    arrangement below is open to every fork pull request.
  - *Also planned:* the tool with which a maintainer records a tier. An outside account with
    no record is `unknown`.

  A tier never merges anything and never stands in for a maintainer's judgement. **Who holds
  which tier is not published** — the model is public, the records are not, because a public
  list of trust judgements about named people would be a reputation register that serves nobody.
- **How an item is admitted.** As above, automation ignores items from outside contributors
  until a maintainer engages. A maintainer's comment on your item admits that one item — and
  if new content is added after that comment, the admission lapses until a maintainer looks
  again, so an edit does not ride in on an earlier approval. Continuous integration on a pull
  request from a first-time fork also needs a maintainer's approve-and-run click. Moving an
  account between tiers is a recorded human act with a reason: no amount of merged changes
  promotes anybody automatically, and a good record is deliberately not allowed to predict
  anything on its own.

The aim of all of it is the one stated above: to filter, not to deter. And the one thing that
is never filed in public is a security problem — see [SECURITY.md](SECURITY.md).

## Pull-request template

Every pull request opens against a short template with two prompts: which factual claims the
description makes and how you checked each one, and whether the change was produced with the
help of an AI coding tool or agent. Neither is checkable by any tool here — the point is that
an honest answer costs you nothing and a false one is a specific statement a reviewer can
point at. Fill it in; it is deliberately short. The template also carries a short reminder
of the changelog fragment described next.

## Changelog fragment

A required check named `changelog` fails a pull request that adds no changelog fragment. A
fragment is one small file, added by the pull request itself:

```
changelog/<your-branch-name>.md
```

It holds at least one line that starts with `- ` and says what changed for a user:

```markdown
### Fixed
- `widget` no longer drops the last frame.
```

- **The heading is optional, the `- ` line is not.** Use `### Added`, `### Fixed` or
  `### Changed`; a file with no `- ` line is rejected.
- **Name it after the last part of your branch name.** A branch `fix/widget-frame-drop` gets
  `changelog/widget-frame-drop.md`. The file sits directly in `changelog/`, never in a folder
  under it.
- **Do not edit `CHANGELOG.md`.** The release workflow writes it from these files.
- **`changelog:skip` is a maintainer's label**, for a change not worth a line in the release
  notes, such as a typo fix. You cannot apply it yourself. If you think your change
  qualifies, say so in the pull request and leave the fragment out.
- **You do not write your name in the file.** An outside contributor is thanked in the
  release notes by GitHub login. "Credit in the release notes" in `changelog/README.md` says
  how to opt out.

If the check fails, its error message names the exact file to create. The full rules are in
`changelog/README.md`.

### If your pull request comes from a fork

Add the fragment yourself, as above: it is one file on your own branch, and you choose the
wording. If you do not, a red `changelog` check on a fork pull request is not something you
need to fix. Maintainers cannot push to your branch, so a maintainer adds the fragment on the
base branch on your pull request's behalf and re-runs the check, which then passes.

## Go implementation choices

Read [Go engineering and library choices](docs/go-engineering.md) before implementing
shared infrastructure. Use the selected library or existing adapter for the capability;
evaluate established OSS before writing a custom replacement. Record concrete exceptions
in the PR and keep version-specific dependency admission separate from catalogue selection.

## Practical notes

- License: Apache-2.0. By contributing you agree your contribution is licensed the same.
  The [NOTICE](NOTICE) file carries the attribution that conventionally accompanies that
  license.
- Keep changes focused. A pull request that does one thing, with a linking issue, is
  reviewable; a pull request that refactors adjacent code while doing something else forces
  the maintainer to review the unrelated change under time pressure.
