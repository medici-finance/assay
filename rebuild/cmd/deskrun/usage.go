package main

const usage = `deskrun — start a workflow run, or clear a deployment gate, under the repo's roster-bound run credential.

USAGE:
  deskrun <owner/repo> <workflow> --ref <ref> [-f key=value ...] [--dry-run]
  deskrun approve <owner/repo> <run-id> --gate <name> [--dry-run]
  deskrun status  <owner/repo> <run-id>
  deskrun retry   <owner/repo> <run-id> [--dry-run]
  deskrun log     <owner/repo> <run-id>
  deskrun --version

dispatch — starts ONE run of <workflow> (GitHub: the workflow file name, e.g. release.yml;
           GitLab: .gitlab-ci.yml or "-" — a project has one pipeline definition) on --ref,
           with each -f key=value as an input/variable, and prints the run it created.
approve  — approves the ONE deployment gate named --gate that run <run-id> is waiting on.
           The gate shape (GitHub: environment; GitLab: environment or manual-job) comes from
           the repo's run-credential binding, never a flag. On GitHub a required-reviewer gate
           cannot be approved by an App (reviewers are users or teams): could-not-check.
status   — prints the run's lifecycle: queued | in_progress | waiting | completed (+ conclusion).
retry    — re-runs the FAILED work of run <run-id> (GitHub: rerun-failed-jobs; GitLab: each failed
           job). Needs the write scope (actions: write / api), so it takes the dispatch identity
           rule: the repo's run-credential binding, human-bound refused (exit 5), unbound exit 6.
log      — prints run <run-id>'s log, one section per job. READ-ONLY (actions: read / read_api),
           so it runs under the calling session's OWN worker or reviewer credential and has no
           roster binding; any other session role is refused.

WHO ACTS: the credential is chosen by ASSAY_RUN_CREDENTIALS in the roster, per repo:
  <owner/name>=release-runner[+environment|+manual-job]  the dedicated release-runner credential
  <owner/name>=human:<name>                              refused (exit 5) — a human action today
  (no entry)                                             could-not-check (exit 6)
The binding is read before anything is minted; no ambient gh/glab credential is ever read.

--dry-run resolves the binding and the budget and prints what would happen, minting nothing.

Exit: 0 ok · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`
