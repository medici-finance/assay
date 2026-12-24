package main

const usage = `deskperf — read the local perf history (opt-in: ASSAY_TELEMETRY=1).

usage:
  deskperf report [--days N] [--tool X] [--role R] [--top N] [--json] [--by-day]
      [--perf-profile workflow] [--group-by tool|work|session|agent|deskRole|role]
      [--session-id ID] [--agent-id ID] [--desk-role ROLE] [--assigned-role ROLE] [--work JSON]
      command overview first: tool + command, count, summed invocation wall,
      p50 / p90 / max, outcomes, measured CPU and HTTP with coverage. Largest
      command costs appear first. Timing cohorts remain separate rows and shares
      use only their own cohort; nested/concurrent invocation work is not unique
      elapsed time. JSON adds commands without moving the existing fields.
      Then per tool: count, p50 / p90 / max wall ms, total wall ms, share of total wall,
      refusal ratio (refused + unwritten + unverifiable over count); then the top-N
      slowest invocations (default 10) as ts / tool / verb / wallMs. Legacy
      records (the original schema) and perf-v2 records are reported as SEPARATE
      groups, never summed: the perf-v2 group adds its boundary and CPU coverage,
      the measured-CPU distribution, per-counter measured/unavailable coverage and
      per-phase distributions. A forge-calls section follows, per tool and per
      release build (sourceSHA; labelled "<tag> (<sha>)" when that build's records
      name one release tag, "<sha> (tag conflict)" when they name more than one,
      the sha alone when they name none): runs, unavailable runs, total forge calls, calls
      per run p50 / p90 / max, share of all forge calls, the busiest UTC hour's
      calls and that hour and the p90 run as a share of the 5000/hour App budget
      floor (pooled over every tool and installation: a gauge, not a bound).
      It pools legacy forgeCalls and the perf-v2 http counter (one budget); a run
      whose counter is unavailable prints as unavailable, never as zero.
      A perf-v3 requests-by-tool section closes the report: per tool, request
      attempts by protocol/resource class, request-latency p50 / p90 ESTIMATED
      from the durationBins histogram, and rate-limit points summed where their
      coverage is measured
      --by-day reports the same window as a TIMESERIES instead of the pooled
      tables: one row per tool × UTC day with invocation count, wall p50 / p90 /
      max per schema group (legacy, perf-v2 and perf-v3 walls are never mixed),
      the forge count pooled over every schema (legacy forgeCalls + the
      perf-v2/perf-v3 http counter), and the day's perf-v3 request rollup per
      tool. Rows are tool × day, so --by-day takes no --group-by other than
      tool (refused). Every perf-v3 figure comes from one window-wide selection
      (replays counted once, conflicting identities excluded); a workflow filter
      leaves out legacy/perf-v2 records, which carry no attribution
  deskperf boot [--days N] [--role R] [--json]
      deskboot's per-step p50 / p90 / max and the summed boot cost, per role
  deskperf reruns --root <repo> [--brief <stream>/<NN>] [--days N] [--json]
      verification re-runs as waste, from the verify-outcome register under --root
      (every record, re-validated; a record that fails is listed invalid, never
      counted). With --brief: "<stream>/<NN>: <runs> verification runs, <U>
      uncredited, <D> discarded, <R> unrecorded", then a cost block joining each
      attempt window to workflow perf rows (role verify, work ref kind brief, repo
      = the root's origin, brief = the brief file's qualified id): the total, the
      uncredited-plus-discarded part and its share. A pruned, missing or ambiguous
      measure prints could-not-check or ambiguous with its reason, never 0.
      Without --brief: one count line per brief, most runs first
  deskperf --version      print the build stamp
  deskperf -h | --help    this text

--days defaults to 7 and is capped at 7: the history keeps 7 UTC days and no more, so a
longer window is refused rather than silently answered with 7.

The history lives in <state dir>/perf/YYYY-MM-DD.jsonl (state dir: ~/.config/assay). It is
written only when ASSAY_TELEMETRY is exactly 1. v1/v2 and v3 tool records contain no
workflow identifiers. v3 workflow records contain bounded local work and opaque agent/session
IDs; grouping/filtering those requires explicit workflow permission. No argv or free text
is recorded, and nothing leaves the machine. deskperf only reads it.

exit: 0 ok · 3 disabled (kill switch/stop flag) · 5 refused (bad flags, or no record
matches the filter) · 6 unverifiable (no perf history to read; for reruns: no register
record for --brief, a missing brief file or unmappable brief id, or no readable origin)`
