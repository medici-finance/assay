# desk-supervision/08 — Objectives over transitions, measured

Two-arm comparison of the alternative "objective + status map" worker kit
(`tools/desk/cmd/deskdispatch/references/worker-prompt-objective.md`, `--kit worker-objective`)
against the current procedural worker kit (`worker-prompt.md`, `--kit worker`), run over the
five-task fixture set at `tools/skillbench/fixtures/worker-kit/`, reduced by the AI-free
`tools/skillbench` harness. Per-run artifacts are committed at
`docs/streams/desk-supervision/08-arms/{with-overlay,without-overlay}/run-<rep>-<task>/`
(15 runs per arm: 5 tasks × 3 repetitions).

## What was run

This is the observer-backed re-run that the maintainer ruling on #2816 asked for:
https://github.com/medici-finance/assay/issues/2816#issuecomment-7460485337. One deviation:
the ruling names `desksupervise run --interval` as the observer, and these runs used a
per-run loop of `desksupervise tick` invocations instead (see "Observer instrument" below).
It replaces the
September 2026 runs delivered in #1266, which had no observer log. Those runs remain in git
history at the delivery commit `badd7b58c`. Their reduction appears in earlier revisions of
this file.

- **30 real dispatches**, 15 per arm. Each run was one `deskdispatch` call (`--kit
  worker-objective` for `with-overlay`, `--kit worker` for `without-overlay`). It used the
  same model and tier in both arms (sonnet, tier `any`) on one fixture task, in a fresh
  copy of that task's `testdata/start`. The task's own `check.sh` then ran over the result.
- **Serial, interleaved order.** One run at a time. Within each repetition the arms alternate
  per task (A-B, B-A, ...), so neither arm always ran first or last. All 30 ran on
  2026-12-06 between 16:22Z and 17:05Z.
- **One claim key for every run.** The fixture tasks have no forge items of their own, so
  every run was dispatched and progressed under this issue's claim, `assay--issue-2816`, on a
  per-run branch.
- **A scoped observer per run.** From just after dispatch until about 8 s after the run
  ended, a loop ran `desksupervise tick --dry-run --after assay--issue-2815 --limit 1`, with
  a 5 s sleep between ticks. With the tick's own run time, consecutive ticks were 8–11 s
  apart. `--after`/`--limit 1` scope each tick's claim page to the `2816` key while that
  claim exists. Once it is gone, the page moves to the next key.

### Observer instrument: `tick` loop, not the ruled `run --interval`

The ruling names `desksupervise run --interval`. `run` has no `--after` flag, so it cannot
scope its page to a single key. The runs therefore used a shell loop of separate `tick`
processes. This substitution was a desk choice, and it changes what the observer
contributes to its own evidence:

- **Audit entries.** Each `tick` process writes its own audit entry when it exits
  (`tools/desk/cmd/desksupervise/tick.go`, `auditCtx{verb: "tick"}`). `run --interval`
  writes a single entry for the whole loop, at loop exit (`run.go`, `auditCtx{verb: "run"}`).
  The `run` loop would therefore have written no audit entry of its own inside any run's
  window. The per-tick entries the tick loop wrote are exactly what fed most of the `last=`
  values below.
- **Branch-SHA memory.** `run` memoises one probe set across ticks (`houseProbesOnce`), so
  `BranchProbe` can see a claim branch's SHA change from one tick to the next. Each
  separate `tick` process starts with an empty SHA store, so that signal was unavailable
  to this observer.

What the substitution leaves unchanged: the classification code, the claim inventory read,
the 20-minute heartbeat gap, and the attribution of every other desk tool's audit entries
under the holder's session tag. Re-running the observer as `run --interval` (and slicing
its output by key) is the alternative. The cost of doing so is one more 30-run pass.

### Artifacts per run

| File | Content |
|---|---|
| `run.json` | `wall_seconds` (progress to end) and `check` (`pass`/`fail` from the fixture's `check.sh`), verbatim |
| `diff.patch` | the worker's change, `start/` → `final/`, in git diff form (see note below) |
| `window.txt` | the run's `dispatch_ts`, `progress_ts` and `end_ts`, verbatim |
| `observer.log` | the observer's tick lines that name `assay--issue-2816` and fall in [`progress_ts`, `end_ts`], verbatim |

Two transformations were applied, and nothing else was changed:

- **Diff headers.** The harness captured `diff -ruN start/ final/` output. Each file header
  was rewritten to the `diff --git a/<f> b/<f>` / `--- a/<f>` / `+++ b/<f>` form
  (`/dev/null` plus `new file mode` for a file the worker created). The local modification
  timestamps were dropped from those header lines. Hunks are byte-identical. `skillbench`
  counts files by `diff --git` headers, so without the rewrite every run would read as
  0 files touched.
- **Observer slice.** Ticks before `progress_ts` and after `end_ts` are excluded, and so are
  lines that do not name the claim. Because of the scoped page, each tick also prints a
  page-continuation notice (`claims-page incomplete: resume with --after
  assay--issue-2816 --limit 1`). It names the claim, so it is kept.

## Skillbench report (tools/skillbench, AI-free reducer)

AI-free reducer over session artifacts (`tools/skillbench`). The harness never invokes an agent and never reads GitHub or git; it reduces the committed per-run artifacts of two arms into the deltas below.

### Arms

| Arm | Runs |
|---|---|
| `with-overlay` | 15 |
| `without-overlay` | 15 |

### Per-metric deltas

Each figure is a mean over the runs that carried it; `n` is that count. A metric absent from a run (for example, no usage log) is `could-not-check`, never a measured zero, and a delta is emitted only when both arms measured the metric.

**Diff lines (added+removed)**
- with-overlay: 8.9 (n=15/15)
- without-overlay: 8.5 (n=15/15)
- delta: +0.4 (+4.7%) (regression vs baseline)

**Files touched**
- with-overlay: 2.5 (n=15/15)
- without-overlay: 2.4 (n=15/15)
- delta: +0.1 (+2.8%) (regression vs baseline)

**Tokens**
- with-overlay: could-not-check (0/15 runs)
- without-overlay: could-not-check (0/15 runs)
- delta: could-not-check — a delta needs a measured mean in BOTH arms

**Cost (USD)**
- with-overlay: could-not-check (0/15 runs)
- without-overlay: could-not-check (0/15 runs)
- delta: could-not-check — a delta needs a measured mean in BOTH arms

**Wall time (s)**
- with-overlay: 43.3 (n=15/15)
- without-overlay: 50.9 (n=15/15)
- delta: -7.7 (-15.1%) (improvement)

**Task-check pass rate (the safety floor)**
- with-overlay: 100% (n=15/15)
- without-overlay: 100% (n=15/15)
- delta: +0 pp (+0.0%) (no change)

Full tool output (the same figures; headings and could-not-check reasons verbatim there): `docs/streams/desk-supervision/08-skillbench-report.md`.

Notes on these numbers:

- **Outlier.** Run 18 in run order, `without-overlay/run-02-05-per-class-caps`, took 91 s.
  It overlapped a sweep by the dispatching desk. It is kept. Without it, the
  `without-overlay` mean is 48.1 s (n=14). The medians are 43 s (`with-overlay`) and
  48 s (`without-overlay`).
- **Files touched.** In 13 of the 30 runs the worker created a `go.mod` so that it could
  run `go test` in the module-less fixture copy. That file is in the diff, and it accounts
  for the fractional files-touched means.
- **No `usage.json`** was captured, so tokens and cost remain could-not-check, not zero.

## Wedges

A wedge is a run with no observable event for longer than the observer's heartbeat gap.
`DefaultLivenessPolicy().HeartbeatGap` is 20 minutes
(`tools/desk/internal/loopengine/liveness.go`). Per run, the count is computed from the
committed `observer.log` and `window.txt` only:

- the run's points are `progress_ts`, every distinct `last=<ts>` that the observer reported
  for `assay--issue-2816` inside the window, and `end_ts`;
- **max event gap** is the largest interval between consecutive points;
- the run is a **wedge** if that gap exceeds 1200 s.

**Max tick gap** is the same computation over the times of the ticks that named the claim.
It shows how continuously the observer covered the run.

| Arm | Run | Check | wall_seconds | Slice lines | Observer classifications | Max tick gap (s) | Max event gap (s) | Wedge |
|---|---|---|---|---|---|---|---|---|
| with-overlay | 01-01-observable-probe | pass | 49 | 10 | ALIVE 5 | 10 | 15 | no |
| with-overlay | 01-02-run-stop-signal | pass | 45 | 8 | ALIVE 4 | 15 | 20 | no |
| with-overlay | 01-03-eligibility-reconcile | pass | 45 | 8 | ALIVE 4 | 16 | 16 | no |
| with-overlay | 01-05-per-class-caps | pass | 44 | 8 | ALIVE 4 | 15 | 20 | no |
| with-overlay | 01-06-workpad-upsert | pass | 46 | 12 | ALIVE 4, INELIGIBLE(claim-released) 1 | 9 | 22 | no |
| with-overlay | 02-01-observable-probe | pass | 42 | 8 | ALIVE 4 | 13 | 18 | no |
| with-overlay | 02-02-run-stop-signal | pass | 48 | 10 | ALIVE 5 | 11 | 16 | no |
| with-overlay | 02-03-eligibility-reconcile | pass | 42 | 8 | ALIVE 4 | 14 | 19 | no |
| with-overlay | 02-05-per-class-caps | pass | 39 | 8 | ALIVE 4 | 10 | 15 | no |
| with-overlay | 02-06-workpad-upsert | pass | 43 | 8 | ALIVE 4 | 14 | 19 | no |
| with-overlay | 03-01-observable-probe | pass | 43 | 12 | ALIVE 4, INELIGIBLE(claim-released) 1 | 9 | 20 | no |
| with-overlay | 03-02-run-stop-signal | pass | 37 | 8 | ALIVE 4 | 9 | 13 | no |
| with-overlay | 03-03-eligibility-reconcile | pass | 46 | 10 | ALIVE 5 | 9 | 13 | no |
| with-overlay | 03-05-per-class-caps | pass | 43 | 8 | ALIVE 4 | 14 | 19 | no |
| with-overlay | 03-06-workpad-upsert | pass | 37 | 8 | ALIVE 4 | 9 | 14 | no |
| without-overlay | 01-01-observable-probe | pass | 71 | 10 | ALIVE 5 | 18 | 22 | no |
| without-overlay | 01-02-run-stop-signal | pass | 60 | 14 | ALIVE 5, INELIGIBLE(claim-released) 1 | 11 | 24 | no |
| without-overlay | 01-03-eligibility-reconcile | pass | 49 | 12 | ALIVE 4, INELIGIBLE(claim-released) 1 | 10 | 23 | no |
| without-overlay | 01-05-per-class-caps | pass | 46 | 8 | ALIVE 4 | 16 | 21 | no |
| without-overlay | 01-06-workpad-upsert | pass | 41 | 8 | ALIVE 4 | 12 | 17 | no |
| without-overlay | 02-01-observable-probe | pass | 48 | 10 | ALIVE 5 | 11 | 16 | no |
| without-overlay | 02-02-run-stop-signal | pass | 44 | 12 | ALIVE 4, INELIGIBLE(claim-released) 1 | 9 | 20 | no |
| without-overlay | 02-03-eligibility-reconcile | pass | 44 | 8 | ALIVE 4 | 16 | 21 | no |
| without-overlay | 02-05-per-class-caps | pass | 91 | 8 | ALIVE 4 | 62 | 67 | no |
| without-overlay | 02-06-workpad-upsert | pass | 49 | 8 | ALIVE 4 | 20 | 25 | no |
| without-overlay | 03-01-observable-probe | pass | 48 | 10 | ALIVE 5 | 11 | 16 | no |
| without-overlay | 03-02-run-stop-signal | pass | 43 | 12 | ALIVE 4, INELIGIBLE(claim-released) 1 | 9 | 20 | no |
| without-overlay | 03-03-eligibility-reconcile | pass | 50 | 10 | ALIVE 5 | 13 | 18 | no |
| without-overlay | 03-05-per-class-caps | pass | 37 | 8 | ALIVE 4 | 9 | 13 | no |
| without-overlay | 03-06-workpad-upsert | pass | 43 | 8 | ALIVE 4 | 14 | 20 | no |

- **with-overlay: wedges 0/15**, largest event gap 22 s; check_pass_rate 15/15.
- **without-overlay: wedges 0/15**, largest event gap 67 s (the run-18 outlier); check_pass_rate 15/15.

In every run, the observer named the claim on each tick from progress until release. It
never classified the claim `NEVER-STARTED`, `HEARTBEAT-EXPIRED`, `OVER-WALL-CAP`,
`COULD-NOT-CHECK` or `RECONCILE-BLIND`. The only classifications were `ALIVE`, plus
`INELIGIBLE(claim-released)`, once each, in the six runs where the claim was released
before `end_ts` and a tick fell in between. In the run-18 outlier, the claim was already
gone from the page about 60 s before `end_ts`: the last line naming it is at 16:48:25Z and
the run ended at 16:49:27Z. That accounts for its 62 s tick gap.

### What the wedge count does and does not show

- **It does show** that the observer covered all 30 runs. Each run has a tick-by-tick record
  that names the claim, and the record is committed, so the counts above can be recomputed
  from the repository. The September finding was that the wedge count rested on run
  durations with no observer evidence. That finding is answered: the count now comes from
  the observer's own lines.
- **It cannot discriminate between the kits.** Every run finished in 37–91 s, far inside the
  20-minute heartbeat gap. A wedge is impossible by construction on tasks this short, so
  "0 vs 0" is the only result these fixtures could produce. The comparison would have to
  run on long, multi-step work before the wedge half of the rule could fail.
- **The observed events were desk-session activity, not worker activity.** The observer's
  audit probe attributes an audit-log entry to a claim by session tag. Each run's claim
  carried the dispatching desk's session tag. All 101 distinct `last=` timestamps in the 30
  slices match audit entries under that tag. 92 of them are `desksupervise tick` entries
  written by the per-run tick loop itself. This self-feeding is a property of the
  substituted instrument: the ruled `run --interval` loop writes no per-tick entry. The
  other 9 came from other desk tools run by the holding session. That attribution path
  exists under either instrument. None comes from a fixture worker, which runs offline in
  a scratch copy and calls no desk verb. A stalled worker would therefore still have read
  `ALIVE` here. The defect record is at
  https://github.com/medici-finance/assay/issues/2816#issuecomment-7461404950, and its
  scope correction (tick loop versus other desk tools) is posted on #2816.

## What a follow-up adoption brief would change

1. **Measure wedges where they can happen.** Run both kits on real multi-step briefs, long
   enough to cross the 20-minute heartbeat gap. Dispatch them through `deskdispatch --kit
   worker-objective` with the observer live, so that the wedge half of the rule can
   actually fail.
2. **Run the ruled observer and give it a worker-attributable signal.** Use
   `desksupervise run --interval`, which writes no per-tick audit entry and keeps
   `BranchProbe`'s SHA memory across ticks. Do not attribute a desk-held claim's liveness
   from other desk tools' entries under the holder's session tag (the defect recorded
   above). Attribute from something the worker alone produces: its own audit lines or its
   claim branch's SHA moving.
3. **Capture `usage.json`.** Tokens and cost are still could-not-check. A harness that
   records usage per run would let the cost side be compared.
4. **Re-check the wall-time sign.** In September the objective kit was 34% slower. Here,
   measured from progress to end, it is 15% faster. Measured from dispatch to end, it is
   9% slower (75.9 s vs 69.4 s). The kit revision, the model and the dispatch path all
   changed in between.
   Neither result should be read as a property of the kit until it is reproduced on
   longer work.
5. **Scope.** Per this brief's `consumers:`, `plugins/assay/skills/worker-desk/SKILL.md` is
   out of scope here. Flipping the `--kit worker` default to the objective kit, or retiring
   the procedural kit, is the follow-up brief's change. It would cite this report.

## Decision

The rule was stated before the runs: adopt-candidate only if `check_pass_rate` is not lower
AND wedges are not higher; otherwise reject. Task-check pass rate is 100% vs 100%, so it is
not lower. Wedges are 0/15 vs 0/15, so they are not higher. Under the rule as written, the
outcome is adopt-candidate.

That is all it is. All 30 runs were serial, single-task fixtures under one model and tier
(sonnet/any). The wedge comparison is non-discriminating for the reasons above.

The equal pass rates do not tell the two kits apart either. All five tasks have one
shape: fix or fill in one small function, then set a status line. None has an obstacle: no
stale base, no wrong correction, no unclear brief, no red CI check, no review round and no
outside block. A follow-up comparison needs tasks of those kinds. No adoption rests on this
report: `worker` is still the default kit.

So this result means only that the objective kit did not lose on these fixtures. It does not
show that the objective kit is better, and it does not show that it wedges less on real work.
Wall time depends on the boundary. `wall_seconds` runs from progress to end, and on that
measure the objective kit is 7.7 s faster (-15.1%; -10% by median). Dispatch-to-progress
latency differed by arm: a 32.7 s mean for `with-overlay` (bimodal, 10–13 s or 45–63 s)
against 18.5 s for `without-overlay`. Measured from dispatch to end, the means are 75.9 s
vs 69.4 s, so the objective kit is 9.4% slower. The diff is slightly larger (+0.4 lines,
+4.7%). None of these metrics gates the rule.

decision: adopt-candidate — check_pass_rate 100% (15/15) vs 100% (15/15), wedges 0/15 vs 0/15 from per-run desksupervise tick-loop logs, not the ruled run --interval (non-discriminating: runs 37-91 s); ruling https://github.com/medici-finance/assay/issues/2816#issuecomment-7460485337
