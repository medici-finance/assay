package main

const usage = `deskmonitor — the desk roles' stateful inbound pollers.

usage:
  deskmonitor inbound [--token-file OWNER=PATH ...] [owner/repo ...]
      open-issue poll (the intake desk's inbound surface; scanloop arms it).
  deskmonitor pr [owner/repo ...]
      open-PR poll (the review desk's queue monitor).
  deskmonitor <inbound|pr> --help    the poller's own contract.
  deskmonitor --version              source SHA / build time.

Both print MONITOR-ARMED on a seed cycle, their event lines after it, and
MONITOR-DEGRADED for any repo whose read could not be trusted — a degraded repo
keeps its previous baseline, so an outage is absorbed rather than replayed.

Exit codes: 0 clean · 1 precondition failure · 2 at least one repo DEGRADED.
`

const inboundUsage = `Usage: deskmonitor inbound [--token-file OWNER=PATH ...] [owner/repo ...]

Stateful open-issue monitor across the given repos (or ./.assay/repos.txt, or the
current repo's origin remote). Meant to be re-run on a cadence behind the harness
Monitor tool or armed by scanloop. On the first run it SEEDS (prints
MONITOR-ARMED: <total>); on every run after that it prints one
INBOUND: <slug>#<num> <updatedAt> per newly seen or updated issue.

It never silently goes blind:
  · it never polls as an inherited token (GH_TOKEN/GITHUB_TOKEN are unset): a
    repo whose owner was given --token-file is read as that file's token, every
    other repo as this session's App token (resolved from $DESK_LOOP);
  · a repo whose read fails, or which returns zero when it previously had issues,
    RETAINS its previous state and prints MONITOR-DEGRADED: <slug> ...;
  · the read walks pages until the open set is exhausted; a repo holding MORE
    than the --limit ceiling is TRUNCATED, so it is treated as could-not-check:
    retain + go loud (a set of exactly the ceiling is the whole set);
  · a listing that fills the forge client's page guard (GitHub: 100 pages of
    100 rows, open pull requests included; GitLab: 25 pages of 100 issues) is
    refused by the client and handled as a failed read, whatever the ceiling;
  · a read that collapses below the retain floor of its previous count is a
    partial read: retain + go loud, so the recovery cycle absorbs it;
  · a burst of more than the cap new items for one repo collapses to a single
    INBOUND-BURST: <slug> N over <cap> — listing suppressed line.

Options:
  --token-file OWNER=PATH     read OWNER's repos as the installation token held in
                              PATH (an owner-only file, read and never copied).
                              Repeatable, one per owner. An unusable file is a
                              precondition failure (exit 1), never a fallback.

Environment:
  INBOUND_MONITOR_STATE_DIR    per-repo state (default <temp dir>/assay-inbound-monitor).
  INBOUND_MONITOR_LIMIT        per-repo read ceiling (default 2000, below the forge
                               client's page guard, so a set of exactly the ceiling
                               and one past it are both read whole).
  INBOUND_MONITOR_BURST_CAP    new-items-per-repo-per-cycle listing cap (default 25).
  INBOUND_MONITOR_RETAIN_FLOOR percent-of-previous below which a read is partial
                               (retain + degrade); 0 disables (default 50).
  ASSAY_MONITOR_PACE_SECONDS   seconds slept between repo reads (default 2).

Exit codes:
  0  every repo polled cleanly (armed, quiet, or emitted INBOUND lines)
  1  precondition failure — no repos resolvable, unusable state dir, bad knob,
     malformed or unusable --token-file
     Repo-set refusals first print MONITOR-DEGRADED on stdout.
  2  at least one repo went DEGRADED (read failed, truncated, collapsed or
     rate-limited) — state RETAINED
`

const prUsage = `Usage: deskmonitor pr [--from-review OBSERVATION FEEDBACK] [owner/repo ...]

Stateful open-PR monitor across the given repos (or ./.assay/repos.txt, or the
current repo's origin remote). Meant to be re-run on a cadence behind the harness
Monitor tool. On the first run it SEEDS each repo silently (prints
MONITOR-ARMED: <n> repos (pace <p>s, cap <c>)); on every run after that it
prints one line per change:

  PR-EVENT: <slug>#<num> <kind> <old> -> <new>
    kind ∈ opened | pushed | draft-flip | state | merge-state | closed | review | checks

A review or changed set of terminal check results at the same head is a wake hint.
A rerun can remove an earlier terminal result before publishing its replacement. Read the current revision's
findings and checks before acting. Incomplete dimensions retain the last known
baseline. --from-review consumes one qualified collection and makes no forge call.

It never silently goes blind:
  · it never polls as an inherited token (GH_TOKEN/GITHUB_TOKEN are unset); it
    reads as this session's App token (resolved from $DESK_LOOP);
  · a repo whose read fails RETAINS its previous state and prints
    MONITOR-DEGRADED: <slug> ...;
  · a read that comes back AT the --limit is TRUNCATED: retain + go loud.

It never floods the forge:
  · ASSAY_MONITOR_PACE_SECONDS is slept between consecutive repo reads;
  · ASSAY_MONITOR_MAX_REPOS_PER_CYCLE caps a cycle and carries a cursor forward;
  · a rate-limit answer ends the cycle without further reads, marking every
    remaining repo MONITOR-DEGRADED: <slug> rate-limited, skipped.

Environment:
  PR_MONITOR_STATE_DIR               per-repo state (default <temp dir>/assay-pr-monitor).
  PR_MONITOR_LIMIT                   per-repo read cap (default 100).
  ASSAY_MONITOR_PACE_SECONDS         seconds slept between repo reads (default 2).
  ASSAY_MONITOR_MAX_REPOS_PER_CYCLE  repos read per cycle, 0 = all (default 0).

Exit codes:
  0  every repo read cleanly (armed, quiet, or emitted PR-EVENT lines)
  1  precondition failure — no repos resolvable, unusable state dir, bad knob
     Repo-set refusals first print MONITOR-DEGRADED on stdout.
  2  at least one repo went DEGRADED (read failed, truncated, or rate-limited) — state RETAINED
`
