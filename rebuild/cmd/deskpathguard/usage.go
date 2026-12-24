package main

const usage = `deskpathguard — protected-verifier-paths check (verify-integrity/01).

USAGE:
  deskpathguard check <owner/repo> <number> [--kind mr] [--dry-run]
  deskpathguard rederive --root <path> --brief <path-to-brief.md> [--main <ref>]
  deskpathguard --version

check      Reads the PR's changed files, author identity and labels. A worker (or any
           non-desk, non-verifier) PR that touches a protected path (see
           docs/protected-paths.md) alongside at least one non-brief, non-fixture file is
           labelled wrote-to-the-test and prints a "gate-forced: wrote-to-the-test" line
           the status transition reads. Exempt: the desk/verifier identity, a PR carrying
           a regen: label, or a diff touching only brief/fixture paths. A diff that could
           not be read is could-not-check (exit 6) — NEVER clean.
           --kind mr (pr is an alias of mr) forces the object kind for <number> when
           GitLab's separate issue/MR sequences both have a match at it: without it the
           read refuses could-not-check (exit 6); with it only the merge request is read
           and evaluated, never the issue. On GitHub it is accepted and changes nothing.
           --kind issue is refused (exit 5): an issue has no diff to check.

rederive   verify-desk's pre-change re-read: reports every Verify-table row present at
           HEAD but absent (by its "#" cell) at the merge-base with origin/main as
           author-added, and prints every other row's BASE command/expect (never the
           head's — an existing row's command may have been edited to always pass).

--dry-run  (check only) resolves the verdict and prints it, but never writes the label.
--main     (rederive only) the ref to merge-base HEAD against; default origin/main.

Exit: 0 ok/clean · 3 disabled · 4 rate-limited · 5 refused · 6 could-not-check.

RESULT (check): the state= line is the result, never the exit code alone. state=checked-failed,
printed with "gate-forced: wrote-to-the-test", is the labelled case: it exits 0 under
--dry-run, and without --dry-run once the "applied:" line is printed. Without --dry-run, a
label write that fails after the state line exits 5 (refused) or 6 (could-not-check) and
prints no "applied:" line — the label is NOT on the PR, whatever the state line said. A
non-zero exit with no state= line means the check did not run: could-not-check.`
