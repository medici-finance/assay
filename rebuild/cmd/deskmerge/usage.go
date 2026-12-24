package main

const usage = `deskmerge — desk-side merge-currency: report it, or (once R-5 is signed) fix it.

USAGE:
  deskmerge check -R <owner/repo> <pr> [--probe] [--json] [--repo-root <dir>]
  deskmerge merge -R <owner/repo> <pr> [--dry-run] [--probe] [--repo-root <dir>]
                                       [--rulings <path>]
  deskmerge --version

check   READ-ONLY. Fetches, trials the merge in a detached temp worktree, and reports
        every dimension in three states — checked-clean / checked-failed /
        could-not-check. Writes nothing anywhere; needs no ruling. Exit 0 when the
        branch is mergeable by deskmerge (clean or regenerable-only, current or not),
        5 when it is CONFLICTED or a --probe build failed (that is worker work),
        6 when any dimension could not be examined.

merge   Merges origin's default branch INTO the PR branch and pushes the PR branch.
        Refuses unless R-5 in docs/streams/issue-flow/rulings.md carries a Sign-off URL
        that resolves to a comment authored by the roster-pinned blessing authority.
        R-5 is UNSIGNED today: this verb exits 5 and merges nothing. --dry-run runs the
        whole determination and stops before the write (clean/regenerable-only -> 0,
        conflicted -> 5) — and, being a read, is NOT ruling-gated.

--probe  Additionally BUILD the merged tree with the repo's compiled-in probe and report
         the result. This is the only detector deskmerge has for a semantic collision
         that produces no textual conflict (#912/#913). Without it,
         semantic validity is reported as NOT CHECKED, never as clean.

WHAT DESKMERGE NEVER DOES: push to a default branch, call ` + "`gh pr merge`" + `, rebase, squash,
produce a single-parent "merge", resolve a conflict outside the compiled-in regenerable
list, or run on a PR already flipped ready-for-review.

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused/checked-failed ·
      6 unverifiable/could-not-check.`
