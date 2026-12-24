package main

const usage = `deskreconcile — flip merged briefs' board Status cells and carry the result as one draft PR.

USAGE:
  deskreconcile [--root DIR] --worktree DIR [--branch board/reconcile] [--issue N] [--dry-run]
  deskreconcile --version

It fetches origin/main of the target checkout into an ISOLATED worktree, runs
` + "`statusgen reconcile --backfill --apply`" + ` (the command that flips a stream README Status
cell todo|in-progress -> implemented, real merged-PR witness only), and — when a stream README
changed — commits ONLY those README files as ONE commit (chore(board): reconcile <date>)
on the fixed branch board/reconcile, then opens or UPDATES exactly one draft PR titled
"chore(board): reconcile". It never opens a second PR, and it changes nothing when there is
nothing to flip.

  --root DIR       the target repo checkout to reconcile (default: current directory).
  --worktree DIR   the isolated linked worktree to run in — an ABSOLUTE path OUTSIDE --root
                   (required).
  --branch NAME    the fixed carry branch (default: board/reconcile).
  --issue N        the tracking issue the fresh-create PR body carries as its Issue: #<N>
                   trailer (required for a real run; unused on --dry-run and on a
                   follow-up push to an already-open PR).
  --dry-run        fetch and reconcile against origin/main, print the rows it WOULD flip,
                   then discard the worktree. Commits nothing, pushes nothing, opens no PR.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`
