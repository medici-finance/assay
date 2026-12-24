package main

const usage = `deskclaim — flock-backed claimable-action lock (dispatch/route/file/close/verify).

USAGE:
  deskclaim acquire --kind K --item I [--branch B] [--owner O] [--repo R]
  deskclaim release --item I
  deskclaim list
  deskclaim stale   --item I [--repo R]
  deskclaim --version

acquire — atomically claim <item>. Exits 0 acquired (fresh or a stale reclaim), 5 if a live
          holder already owns it (do NOT proceed), 6 if the lock could not be held or the
          claim could not be read/written (fail closed — never "assume free", #146). --kind
          is one of dispatch|route|file|close|verify. --owner defaults to the session id
          ($CLAUDE_SESSION_ID / $DESK_SESSION). --branch, when set, protects the claim from
          age-only reclaim while that branch has live work; --repo names the git repo whose
          worktrees prove that liveness (default: cwd if it is a git repo). stdout says
          'reclaimed' (not 'acquired') when it took over a stale claim.

release — remove <item>'s claim (hand the slot back). A missing claim is a no-op (exit 0).

list    — print every claim in the claims dir, read tolerantly so claims written by any
          writer (this CLI, loopengine, the legacy roster/bash idiom) all appear.

stale   — READ-ONLY: report whether <item>'s claim is reclaimable, WITHOUT touching it.
          Exits 0 stale (reclaimable), 5 live (do NOT reclaim), 6 unreadable or missing (a
          missing claim is not stale — nothing to reclaim). Prints one line:
          item=<I> age=<m>m ttl=<m>m branch=<B|-> holder=<owner> verdict=<stale|live|unreadable>
          because=<age-under-ttl|branch-checked-out:<path>|beacon-live|no-repo-cannot-prove|old-no-live-signal>.
          A hand-delete of a claim file bypasses the flock and is NEVER the remedy for a
          stuck --branch claim; run 'stale' then 'acquire' instead.

Exit: 0 ok/noop/stale · 3 disabled · 5 refused (already claimed / live) · 6 unverifiable.`
