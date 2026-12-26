---
brief: assay:assay:desk-tools:27
title: "`deskboard`'s last serial repo loops onto the pool, `throughput` from one root resolution, `deskflip`'s cheapest gate first, and refusals that name the offline check"
why: >-
  Every board-wide verb was meant to move onto the bounded worker pool `sweep.go` was written
  for, and three did not. `actions` and `health` sweep the roster six-wide; `prs`,
  `stalled` and the always-on policy-drift probe still walk it one repo at a time — and the
  drift probe is the worst of the three because it rides INSIDE `actions`, so the hottest verb
  in the suite (8,328 of 9,614 recorded `deskboard` invocations on one operating desk host)
  carries a ten-deep serial chain of forge reads beside a pool that is idle while it runs.
  `throughput` pays a different tax: it derives four stage depths by re-running three whole
  verbs, resolving and pinning every configured root twice over, for two integers. The same
  shape appears in two other places: `deskflip` evaluates `checks-green` sixth, behind the
  reviews read and the model-floor read, though `checks-green` is the single largest refusal
  condition it reports (651 of 1,185 condition-named non-OK outcomes measured on the same
  host), so the commonest refusal is also the most expensive one to reach; and the drift
  self-check resolves only the bare `desk-tools` pin name, so an adopter who pins the
  per-platform `desk-tools-<os>-<arch>` line the distribution contract tells them to pin gets
  a permanent could-not-check reported as STALE. Last, the refusal ERGONOMICS: two thirds of
  `deskpost`'s refusals are body-schema refusals that `--dry-run` would have caught for free,
  and not one of them names `--dry-run`; `deskpr` has no offline check at all; and 1,043
  recorded audit rows are nothing but somebody typing `--help`, each one a `refused` row in an
  append-only ledger that the write budget counts. This brief is one pass over all six: the
  same pool, one read where there were three, the cheapest gate first, the pin name the
  contract actually specifies, a refusal that tells you how to rehearse it, and a help screen
  that is not a refusal.
wave: 2
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-14 by a worker-desk authoring session, from a desk-tools performance review
  recorded 2026-09-14 and a same-day read of every surface named below
sources:
  - "Desk-tools performance review, 2026-09-14: a boot-and-per-tick usage inventory of the desk binaries, and a performance reading of the high-use ones."
  - "freshness-checked 2026-09-14 @ e428134c (origin/main) — every source fact below re-read against the tree at that commit, and every measurement below taken on one operating desk host on 2026-09-14."
  - "The pool that already exists and is already used by two verbs: `tools/desk/cmd/deskboard/sweep.go` § `sweepConcurrency` (= 6) / `sweepConcurrent` / `sweepRepos`, with its three stated invariants (no forge CLI, fail-closed on the LOWEST-INDEX error, exactly `limit` worker goroutines). Its callers today are `cmdActions` (board.go, per-repo and again per-PR) and `assessBranchHealth` (health.go)."
  - "The three serial loops: `tools/desk/cmd/deskboard/board.go` § `cmdPRs` (a plain `for … range deskkit.AllowedRepos()`) and § `assessPolicyDrift` (a plain `for … range deskkit.AllowedRepos()`, one `RepoVisibility` read each, called unconditionally from `cmdActions`); `tools/desk/cmd/deskboard/stalled.go` § `cmdStalled` (serial over repos AND, inside each, serial over that repo's PRs with up to four reads per candidate)."
  - "The per-root serial loops: `tools/desk/cmd/deskboard/dispatch.go` § `cmdDispatch` (one `nextUpForRoot` — a `statusgen --next-up` subprocess — per resolved root, in order) and `tools/desk/cmd/deskboard/nextup.go` § `cmdAwaiting` (one `gateScoresForRoot` — a `statusgen --gate-scores` subprocess — per resolved root, in order), each preceded by its own identical root-resolution, pin-resolution and `statusgen` version probe."
  - "The triple re-run: `tools/desk/cmd/deskboard/throughput.go` § `cmdThroughput` calls `cmdDispatch`, `cmdActions` and `cmdAwaiting` in full and reads one integer out of each, plus `dv.Roots`. It is also the file that states the rule this brief must not break: BLIND IS NEVER GREEN — a stage whose depth could not be read is could-not-check and is EXCLUDED from bottleneck selection, never counted as zero."
  - "The drift self-check: `tools/desk/cmd/deskboard/main.go` § `staleState` / `deskToolsPinReal`, which looks up exactly one artifact name, `desk-tools`, via `deskkit.ArtifactPin`."
  - "The pin contract that makes the bare name insufficient: `tools/desk/internal/deskkit/pins.go` § `ArtifactPin` — a TRAILING-SPACE PREFIX MATCH, so `desk-tools ` deliberately never matches `desk-tools-linux-amd64 `; and `docs/distribution.md` § Report packs, which tells an adopter to `pin a <artifact>-<platform> line`. `tools/desk/cmd/deskinstall/install.go` § `detectPlatform` spells the platform token `runtime.GOOS + \"-\" + runtime.GOARCH`."
  - "The flip gate: `tools/desk/cmd/deskflip/flip.go` § `flipConditions` (the ordered, test-pinned condition list) and the gate body, where `pr-open-draft` reads the PR document, `model-floor` and `reviewer-approved` read next, and `checks-green` reads the rollup sixth."
  - "The duplicated flip read: `tools/desk/cmd/deskflip/flip.go` § `readChecks` and § `checkRunsAtHeadReader` — two functions, each calling `fg.ChecksAtHead(fr, head)` for the same head in the same run, deliberately separate so a refusal names the right condition."
  - "The offline check that exists and is never advertised: `tools/desk/cmd/deskpost/writeflow.go` § `dryRun` / `deskkit.ResultDryRun` and `tools/desk/cmd/deskpost/main.go`'s usage block; `tools/desk/cmd/deskreply/deskreply.go`, whose `--dry-run` refuses unless `--workpad` is also given; and `tools/desk/cmd/deskpr/`, which has no offline check of any kind."
  - "The help-as-refusal path: every verb's subcommand builds a `flag.FlagSet` with `flag.ContinueOnError` and turns any parse error, `flag.ErrHelp` included, into `deskkit.Refused(\"bad flags: \" + …)` — e.g. `tools/desk/cmd/deskpr/deskpr.go` § `cmdCreate`, whose `defer ac.finalize(err)` is armed BEFORE `fs.Parse` runs, so the audit row is written for a help screen. The top-level `-h` in `tools/desk/cmd/deskpr/main.go` § `run` already returns before `deskkit.Guard()` and writes no row; the SUBCOMMAND form does not."
  - "The ledger the help rows land in: `tools/desk/internal/deskkit/audit.go` § `Log` (append-only, never rotated) and `ratelimit.go`, which counts its rows per canonical tool key for the write budget and the circuit breaker."
exec-tier: strong
exec-tier-why: >-
  (b) this moves three fail-closed read paths onto concurrency and REORDERS a security-adjacent
  gate. Both hazards are silent on the happy path. A concurrency conversion that drops the
  fail-closed rule turns one repo's unreadable state into a board that reads clean — and a
  green suite looks identical either way unless a row forces a repo to fail and asserts the
  whole run fails with it, naming that repo. The flip reorder is the sharper one: the gate's
  conditions are individually necessary and a reorder can only change WHICH refusal is
  reported first — unless a reorder accidentally moves a condition ahead of the read that
  supplies its input, at which point the condition evaluates against a zero value and passes
  vacuously. That is a fail-OPEN on a ready-flip, and only a row that drives each condition to
  refuse from its new position distinguishes it from a correct reorder.
consumers:
  - "`tools/desk/cmd/deskboard/sweep.go`: out-of-scope (read, NOT changed — `sweepConcurrent`, `sweepRepos` and `sweepConcurrency` keep their exact shape and semantics; this brief adds CALLERS to the existing pool and writes no second one)."
  - "`tools/desk/cmd/deskboard/board.go`, `stalled.go`, `dispatch.go`, `nextup.go`, `throughput.go`, `main.go`: fixed-here (each a bounded change named under `files:` — three loops re-expressed as pool callers, one shared per-root pool, one report-to-depth refactor, one pin-name fallback)."
  - "`tools/desk/cmd/deskboard/delta.go`: out-of-scope (read, NOT changed — the snapshot schema, the fail-to-FULL-output rule and the advance-only-on-a-rendered-read rule are untouched; a cursor-based delta is named as follow-up and implemented nowhere here, because a cursor that advances on a read the desk did not render is exactly the blindness that file's doc comment refuses)."
  - "`tools/desk/cmd/deskflip/flip.go`: fixed-here (the condition ORDER and one memoized rollup read; no condition is added, removed, or weakened, and every one still has to hold)."
  - "`tools/desk/internal/deskkit/`: fixed-here, additively (one help-request helper and one offline-check-hint helper, both new; `audit.go`, `ratelimit.go` and `pins.go` are read-only references — in particular `ArtifactPin`'s trailing-space prefix match is NOT relaxed, and Verify row 11 asserts a mutation that relaxes it is caught)."
  - "`tools/desk/cmd/deskpost/`, `cmd/deskpr/`, `cmd/deskreply/`, `cmd/deskwt/`, `cmd/deskfile/`, `cmd/desktoken/`: fixed-here (the six verbs retrofitted with the help helper; `deskpost`, `deskpr` and `deskreply` additionally with the offline-check hint and, for `deskpr`, one new `--check` flag)."
  - "Every OTHER desk verb: out-of-scope (a verb not retrofitted keeps today's behaviour exactly, so the help retrofit is additive and per-verb; widening it past the six named here is untracked follow-up, not a gap this brief leaves open)."
  - "`statusgen`: out-of-scope (invoked, never changed — the per-root concurrency runs only its READ-only query modes, `--next-up` and `--gate-scores`, against DISTINCT roots; no write mode is ever run concurrently and no flag of its is added)."
version: 2
id: 0505fb4e-15b5-4898-8bdc-7e3c2488cc37
---

# Brief 27 — `deskboard` on the pool, `throughput` from one read, `deskflip`'s cheapest gate first, refusals that name the offline check

## Dependencies
None typed, and the reason is recorded rather than left to be rediscovered.

The dispatch note for this brief asked for `depends: ["desk-tools/25"]`, **for the timing
numbers only**. Checked against the tree (worker-kit clause 7): there is no brief 25 on this
stream's board at `e428134c`, so a typed edge to it does not resolve —
`statusgen --lint` reports `depends "desk-tools/25" references unknown brief "25" in stream
desk-tools`, a PROBLEM that would redden the board for every reader, not just this brief. The
edge is therefore NOT encoded, and the relationship is stated here instead.

What that relationship actually is: nothing in this brief reads a perf record, and no
deliverable or Verify row below needs one. The before/after wall-clock rows are measured with
the shell's own timer on the same repo set in the same window — which is exactly how the
baselines in the `facts` section were taken. What a per-invocation timing record would add is
that the improvement keeps being visible AFTER this branch merges, instead of living in one PR
body. That is a nice-to-have on a brief that is otherwise self-contained, which is why losing
the typed edge costs this brief nothing. When a timing-record brief is on the board, the edge
can be encoded then — on that brief's `unblocks:`, or here — and it will resolve.

<!-- graph: not-a-gate -->

## Context

single-point-of-failure: **`sweepConcurrent`'s fail-closed rule — that any item's error fails
the WHOLE call, deterministically, with the LOWEST-INDEX item's error.** Three read paths that
today fail closed in a plain `for` loop start depending on it at once. Behind it are three
layers, each tripping on a different signal in a different component: (1) the rule is
ALREADY-WRITTEN and already load-bearing for two verbs — this brief adds callers to it and
writes no second implementation, so a regression in it reddens `actions` and `health` as well
as the three new callers, in tests that already exist (row 12); (2) each converted caller keeps
its OWN per-repo error wrapping, so the propagated error still NAMES the repo and the condition
it came from, and rows 1 and 2 drive a repo to fail and assert both the non-zero exit and the
repo's name in the message; (3) the partial-result discipline — each worker returns its own
value and touches no shared state, and the merge happens after the sweep in roster order — is
what makes a lost error impossible to hide behind a plausible board, and row 3 asserts the
concurrent output is BYTE-IDENTICAL to the serial one on a fixture where every repo succeeds.
The three are independent: a broken fail-closed rule is caught by (1)'s existing tests even if
the new callers are perfect; a caller that swallows its own error is caught by (2) even if the
pool is perfect; and a merge that reorders or drops a row is caught by (3) even if both of the
others hold.

risk note — all four risk answers are `no`, and the change touches a ready-flip gate. The
answers stand because no condition is added, removed, weakened or made conditional: the same
nine conditions must all hold, the reorder changes only which refusal is reported FIRST when
more than one would fire, and the shared rollup read returns the same bytes to the same two
consumers, each still wrapping it in its own condition's message. A reviewer who finds a
condition that can now be reached before the read supplying its input, a condition that can be
skipped, or a refusal whose condition name changed, flips `irreversible` to yes and takes the
human gate.

The `risk-files-crossread` lint NOTICE fires here and is answered rather than ignored: the
declared paths include `tools/desk/internal/deskkit/` and `tools/desk/cmd/deskflip/`, both
security-path triggers for this repo, and all four risk answers are `no`. The answers stand
because the `deskkit` changes are two NEW files carrying two pure helpers that read no
configuration, write nothing, and are called only from verb `main()`s; no trust gate, budget,
scan, exit code or refusal predicate is read or written by either. The `deskflip` change moves
existing evaluations and de-duplicates one read; it deletes no check. Rows 8, 9, 10 and 12 are
the mechanical evidence, and a reviewer who finds otherwise flips the answer.

files:
- `tools/desk/cmd/deskboard/board.go` (existing) — `cmdPRs` re-expressed as a `sweepRepos` caller over a new per-repo partial (the out-of-installation carve-out moves INSIDE the worker as a field on that partial); `assessPolicyDrift` likewise.
- `tools/desk/cmd/deskboard/stalled.go` (existing) — `cmdStalled` re-expressed as a `sweepRepos` caller, with its per-PR stage as a nested `sweepConcurrent` exactly as `cmdActions` already nests one.
- `tools/desk/cmd/deskboard/roots.go` (planned) (new, same package) — `rootConcurrency`, the shared per-root resolution (`resolveRootsOnce`) and the concurrent per-root runner both `cmdDispatch` and `cmdAwaiting` call.
- `tools/desk/cmd/deskboard/dispatch.go` and `tools/desk/cmd/deskboard/nextup.go` (existing) — each loses its private root-resolution/pin/version preamble and its serial per-root loop to the shared pair above; neither changes its report shape, its population note, or its fail-closed behaviour.
- `tools/desk/cmd/deskboard/throughput.go` (existing) — `cmdThroughput` resolves roots once and reads depths through the depth-only halves instead of re-running three whole verbs.
- `tools/desk/cmd/deskboard/main.go` (existing) — `deskToolsPinReal` gains the per-platform fallback lookup. No other change to `staleState`'s order or its could-not-check arm.
- `tools/desk/cmd/deskboard/concurrency_test.go` (planned), `tools/desk/cmd/deskboard/roots_test.go` (planned), `tools/desk/cmd/deskboard/throughput_depth_test.go` (planned), `tools/desk/cmd/deskboard/staleplatform_test.go` (planned) — all new.
- `tools/desk/cmd/deskboard/mutations.json` (planned) (new) — the mutation spec for row 11.
- `tools/desk/cmd/deskflip/flip.go` (existing) — the reordered `flipConditions` and gate body, and one memoized raw rollup reader behind `readChecks` and `checkRunsAtHeadReader`.
- `tools/desk/cmd/deskflip/mutations.json` (existing) — entries added for the reorder and the shared read; existing entries re-anchored where this diff moves their anchor text.
- `tools/desk/internal/deskkit/helprequest.go` (planned) (new) — `HelpOnly`, `ErrHelpRequested`, `IsHelpRequest`.
- `tools/desk/internal/deskkit/offlinecheck.go` (planned) (new) — `OfflineCheckHint`.
- `tools/desk/internal/deskkit/helprequest_test.go` (planned) and `tools/desk/internal/deskkit/offlinecheck_test.go` (planned) — new.
- `tools/desk/cmd/deskpost/`, `tools/desk/cmd/deskpr/`, `tools/desk/cmd/deskreply/`, `tools/desk/cmd/deskwt/`, `tools/desk/cmd/deskfile/`, `tools/desk/cmd/desktoken/` (existing) — the six-verb help retrofit; `deskpost`/`deskpr`/`deskreply` additionally route their body/schema refusals through the hint; `deskpr` gains `--check`.
- `tools/desk/README.md` (existing) — a short section on `deskpr --check` and on what `--dry-run` covers in the two verbs that already have it.
- `changelog/perf-desk-tools--27-09141630.md` (planned) (new).

facts (read at `e428134c`, 2026-09-14; measurements taken the same day on one operating desk host with a ten-repo roster and four configured stream roots):

- **The pool exists, is documented, and has two callers.** `sweep.go` states its own purpose in
  its header — every board-wide verb "used to walk `deskkit.AllowedRepos()` in a plain serial
  `for` loop", and a measured `actions` run "spent ~3.5s of CPU across ~98s of wall clock — 96%
  of it waiting on the forge". It names `actions / prs / queue / health / stalled / policydrift`
  as the verbs that shape applies to. `sweepRepos` and `sweepConcurrent` are called from exactly
  two places today: `cmdActions` (per-repo, and again per-PR) and `assessBranchHealth`. The
  other four never moved.
- **`cmdPRs` is a plain serial loop.** It walks `deskkit.AllowedRepos()`, calls `fetchOpenPRs`
  per repo, and inside that repo walks the returned PRs — running `prBlessed` (a forge read) for
  every untrusted author and `probeZeroCI` (another) for every zero rollup. Measured: **20.10 s
  wall, 9.87 s user** over ten repos.
- **`cmdStalled` is serial twice over.** It walks the roster serially and, inside each repo,
  walks that repo's PRs serially, spending up to four forge reads on each candidate
  (`fetchReviews`, `fetchHeadCommit`, `fetchLastAuthorComment`, `fetchBehindMain`). Measured:
  **58.48 s wall, 27.64 s user**.
- **`assessPolicyDrift` is a serial loop INSIDE the hottest verb.** `cmdActions` calls it
  unconditionally, before the pooled PR sweep, and it walks the whole roster one repo at a time
  issuing one `RepoVisibility` read each — ten serial round trips on a ten-repo roster, with the
  six-wide pool idle beside it. `actions` measured **70.79 s wall, 60.11 s user**, and is
  **8,328 of 9,614** recorded `deskboard` invocations on this host — 86.6 %. Every one of them
  pays this chain. `assessBranchHealth`, which rides the same verb for the same reason, is
  already pooled; the drift probe is the one that was missed.
- **`throughput` re-runs three whole verbs for four integers.** `cmdThroughput` calls
  `cmdDispatch`, `cmdActions` and `cmdAwaiting` in full. `cmdDispatch` and `cmdAwaiting` EACH
  begin with the same four steps — `deskkit.ConfiguredRoots()`, `resolveStatusgen()`, a
  `deskkit.ResolveRoot` loop over every configured root, `resolveStatusgenPin(resolved)` and
  `statusgenVersionOf(bin)` — and then run one `statusgen` subprocess per root, serially. So a
  single `throughput` run resolves and pins every root twice and spawns 2N `statusgen`
  subprocesses in a serial chain. Measured: **82.82 s wall**, of which the `actions` call alone
  accounts for ~70.8 s; the two report re-runs are the remaining ~12 s, and `throughput` reads
  exactly two integers and one `Roots` slice out of them.
- **The two gate-score reads are NOT the same read, and must not be merged.**
  `execGateScores` (used by `actions` and `stalled`) runs `statusgen --gate-scores` against
  `findRepoRoot()` — the ONE root the process is standing in. `gateScoresForRoot` (used by
  `awaiting`) runs it against each CONFIGURED root. Folding one into the other would silently
  change `actions`' scope from single-root to multi-root, which is a behaviour change wearing a
  performance change's clothes. It is named here and left alone.
- **`deskflip` reaches its commonest refusal last but one among the reading conditions.**
  `flipConditions` is ordered `caller-role, app-token, pr-open-draft, model-floor,
  reviewer-approved, checks-green, mergeable, security-verdict, head-stable`. Measured over
  2,704 recorded `deskflip` invocations (1,514 OK, 621 unverifiable, 569 refused): of the 1,185
  non-OK outcomes that name a condition, **`checks-green` names 651 — 54.9 %**, more than twice
  the next (`reviewer-approved`, 224) and more than `security-verdict` (148), `mergeable` (99),
  `pr-open-draft` (43) and `model-floor` (16) combined. Every one of those 651 paid the PR read,
  the model-floor read and the reviews read before learning a check was red.
  **Correction to the dispatch note, recorded rather than dropped** (worker-kit clause 7): that
  note put `checks-green` at "~70 % of refusals" and called it the SEVENTH condition. Measured,
  it is 54.9 %, and it is the SIXTH entry in `flipConditions`. The conclusion the figure
  supports — that it is by a wide margin the largest single refusal condition and the last of
  the reading conditions to be reached — is unchanged; the figure and the ordinal are corrected
  here rather than repeated.
- **`mergeable` is NOT re-read — the dispatch note's second claim does not hold.** Checked
  against the primary artifact (worker-kit clause 7): the `mergeable` arm of the gate reads
  `pr.Mergeable`, a field `readPR` already populated from the single `GetPullRequest` call in
  `pr-open-draft`. It issues no forge call of its own. So `mergeable` is a ZERO-READ condition
  sitting SEVENTH, behind three conditions that each cost at least one read — which makes it a
  larger and simpler ordering win than the one the note described, not a smaller one, and it is
  taken below on that basis instead.
- **The real duplicated read in `deskflip` is the check rollup.** `readChecks` calls
  `fg.ChecksAtHead(fr, head)`; `checkRunsAtHeadReader` calls `fg.ChecksAtHead(fr, head)` for the
  SAME head in the same run, for `reviewer-approved`'s check-only exemption. Its doc comment
  states why they are separate and it is a good reason — "a refusal has to name the condition it
  belongs to or it sends the operator to the wrong gate" — but that reason argues for two
  WRAPPERS, not two round trips. Both already reconcile the forge's asserted total against what
  it served; both fail closed on a short read; neither inspects anything the other does not.
- **The drift self-check resolves one pin name and the contract specifies two.**
  `deskToolsPinReal` calls `deskkit.ArtifactPin(dir, "desk-tools")` and nothing else.
  `ArtifactPin` selects by a TRAILING-SPACE PREFIX MATCH, and pins.go's header states plainly
  that this is why `desk-tools ` "never matches `desk-tools-linux-amd64`, and vice versa" —
  a deliberate, load-bearing disambiguation. But `docs/distribution.md` tells an adopter to
  "pin a `<artifact>-<platform>` line", and `deskinstall` spells that platform token
  `runtime.GOOS + "-" + runtime.GOARCH`. So a consumer whose pin file carries
  `desk-tools-darwin-arm64` and no bare `desk-tools` line hits `found=false`, falls through the
  channel-D arm (no `desk-tools-source` line either) to the in-tree fallback, finds no
  `tools/desk` path in its own checkout, and lands on the could-not-check arm — which reports
  `stale: true` BY DESIGN, because an unverifiable drift check is not evidence of freshness.
  The verdict is right for what it observed; the observation is the bug.
- **`--help` is charged as a refusal, and the top-level form already proves it need not be.**
  `tools/desk/cmd/deskpr/main.go`'s `run` handles a bare `-h`/`--help`/`help` before `deskkit.Guard()`,
  prints usage, returns `ExitOK`, and writes no audit row — the comment says so in as many
  words. The SUBCOMMAND form does not: `cmdCreate` arms `defer ac.finalize(err)` and only then
  calls `fs.Parse`, so `deskpr create --help` turns `flag.ErrHelp` into
  `Refused("refused: bad flags: flag: help requested")`, exits 5, and appends a `refused` row.
  Measured: **1,043** such rows on this host — `deskpr` 538 (12.1 % of its 4,446 rows),
  `deskwt` 373 (6.7 % of 5,608), `deskfile` 110, `desktoken` 20, two others 1 each. They land in
  a ledger that `ratelimit.go` counts rows of for the write budget and the circuit breaker, and
  that `audit.go` never rotates.
- **The offline check exists in two verbs, is absent from a third, and is advertised by none of
  the refusals it would have prevented.** `deskpost --dry-run` runs every check and stops before
  the write, exit 0, audited `dryrun` — "a result class NEITHER meter counts". 261 `dryrun` rows
  were recorded, against 1,611 `deskpost` refusals of which **1,065 (66.1 %)** are two
  body-schema classes: a review body with no verdict line (602) and a review body with no `## `
  heading (463). Neither refusal names `--dry-run`. `deskreply`'s `--dry-run` refuses outright
  unless `--workpad` is also given, so the plain reply path has no rehearsal at all; its own
  largest refusal class is the workpad marker (196 of 589). `deskpr` has no offline check of any
  kind, and after the 538 help rows its largest refusal classes are a body with no `Brief:` /
  `Issue:` trailer (306) and a missing `--title` (84) — both decidable with no network at all.

facts — the design:

- **The pool is reused, never re-implemented.** All five converted loops call the existing
  `sweepRepos` / `sweepConcurrent` at the existing `sweepConcurrency` of 6. No new pool, no
  second implementation of the ordering rule, no change to `sweep.go`. Reuse-ladder rung 2.
- **Per-repo partials, merged after.** Each converted loop's body becomes a function returning
  ONE repo's own partial result — rows, quarantine rows, unreadable-repo entries, open ids,
  truncation flag — touching no state another goroutine can see. The merge runs after the sweep
  in roster order, and each report's existing final `sort` still imposes a total order, so the
  output is byte-identical to the serial version regardless of finish order. This is exactly the
  structure `cmdActions` already uses and `sweep.go` already documents.
- **`cmdPRs`' out-of-installation carve-out moves INSIDE the worker.** Today the `continue` on
  `outOfInstallation(err)` is what keeps a watched-but-uninstalled repo from failing the whole
  sweep. In the pooled form a worker cannot `continue` a loop it is not running, so the carve-out
  becomes: the worker returns `(partial{unreadable: …}, nil)` for that case and a real error for
  every other, and the merge appends the unreadable entries in roster order. The predicate is
  unchanged and the classification decision stays in one place.
- **`cmdStalled` nests, at the same bound `actions` already nests at.** Repos under
  `sweepRepos(…, sweepConcurrency, …)`; each repo's PRs under a nested
  `sweepConcurrent(prs, sweepConcurrency, …)`, which is the pairing `cmdActions` already runs.
  Concurrent forge reads are therefore bounded by the product, 36 — the same bound the suite
  already operates at, not a new one. The per-PR worker returns one of three outcomes (skip,
  unassessable row, stalled row) and the merge appends them in input order; no row is dropped
  and none is reclassified.
- **`assessPolicyDrift` keeps its never-fail contract.** Its worker returns
  `(visibilityObservation{repo, vis, observed bool}, nil)` — ALWAYS a nil error, because the
  whole point of the always-on probe is that an unreadable repo is left out of the `observed`
  map and reported NOT OBSERVED by `VisibilityDrift`, never a killed board. Fail-closed does not
  apply to this one caller and the code says so at the call site; the other four are fail-closed.
- **Per-root concurrency is its own bound, and a different KIND of work.** `rootConcurrency = 4`
  in the new `roots.go`, deliberately separate from `sweepConcurrency`: the per-root work is a
  LOCAL `statusgen` subprocess against a distinct directory, not a forge read, so it is bounded
  by CPU and disk rather than by a forge's secondary rate limit, and raising or lowering one must
  not silently move the other. Roots are few (four on this host); 4 is one wave.
- **Only `statusgen`'s READ modes run concurrently, and only against distinct roots.**
  `--next-up` and `--gate-scores` are query modes that write nothing. No write mode of
  `statusgen` is ever run under the pool, and a Verify row asserts each root's parsed rows are
  identical to a serial run's on the same roots.
- **One root resolution, shared.** `resolveRootsOnce()` in `roots.go` performs
  `ConfiguredRoots` → `resolveStatusgen` → the `ResolveRoot` loop → `resolveStatusgenPin` →
  `statusgenVersionOf` exactly once and returns the resolved set plus the pin/version facts.
  `cmdDispatch` and `cmdAwaiting` each call it (so their standalone behaviour is unchanged);
  `cmdThroughput` calls it ONCE and hands the result to both depth readers.
- **`throughput` reads depths, not reports.** `cmdDispatch` and `cmdAwaiting` are each split into
  a depth-producing half that takes an already-resolved root set and a rendering half. The verbs
  keep their exact current output; `throughput` calls only the depth halves, plus `cmdActions`
  exactly once, as it does today.
- **Blind stays blind, and a shared read that fails blinds BOTH stages it fed.** The existing
  `appendBlind` contract is unchanged: a stage whose depth could not be read reports
  could-not-check with the reason, is excluded from bottleneck selection, and is NEVER counted
  as zero. The one new obligation the sharing creates is stated rather than discovered: when the
  shared root resolution fails, the dispatch AND verify stages both go blind, each with a note
  naming the shared resolution as the thing that failed — so a reader is never left thinking one
  stage's depth is real because the other's was.
- **The drift fallback is a SECOND LOOKUP, not a looser match.** `deskToolsPinReal` tries
  `ArtifactPin(dir, "desk-tools")` first (today's behaviour, unchanged, and it still WINS when
  both lines are present), and only on a miss tries
  `ArtifactPin(dir, "desk-tools-"+runtime.GOOS+"-"+runtime.GOARCH)`. `ArtifactPin`'s
  trailing-space prefix match is not touched: the disambiguation that keeps `desk-tools ` from
  matching a per-platform line is the control, and this brief supplies the exact name instead of
  relaxing the matcher. A run whose verdict came from the fallback SAYS so in its detail line,
  naming the artifact it matched, so the two sources are distinguishable in the banner.
- **The flip condition order becomes cost-ordered — as far as a RECORDED RULE allows.**
  New order: `caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green,
  model-floor, security-verdict, head-stable`. The reasoning, per condition: `caller-role` and
  `app-token` stay first because they are the no-network and credential gates and nothing may
  precede the credential one; `pr-open-draft` stays third because it performs the ONE read every
  condition after it consumes; `mergeable` moves UP from seventh to fourth because it costs
  NOTHING — it reads a field already in hand; `model-floor` moves DOWN from fourth to seventh
  because it is the condition that made every earlier refusal expensive (it buys a PAGINATED
  label-event timeline); `security-verdict` keeps its place before the end because it walks a
  paginated changed-file list; and `head-stable` stays LAST because its whole purpose is to be
  the final thing checked before the mutation. The `flipConditions` list is test-pinned, so the
  reorder is a deliberate, reviewed edit of both the list and the test — not a silent drift.
- **`reviewer-approved` KEEPS its place ahead of `checks-green`, and the reason outranks cost.**
  Cost alone would put `checks-green` fourth. It does not go there, because
  `tools/desk/cmd/deskflip/checkonlycr_test.go` records the opposite rule in two tests with their reasoning
  written out: when a standing CHANGES_REQUESTED claims the check-only exemption, the exemption
  must decide FIRST, "or an operator sent to the CI gate for a rejection that was never about CI
  goes looking in the wrong place". Moving `checks-green` ahead of it reddens both tests — one
  of them because a still-running cited run would then be reported as a pending rollup (exit 6)
  instead of as a rejected exemption claim (exit 5). Neither outcome flips a PR that should not
  flip, so this is a DIAGNOSTIC regression rather than a safety one, but it is a deliberate
  recorded decision and a performance brief does not get to overturn it quietly. The cost
  argument for swapping them has largely evaporated anyway: both conditions read the SAME rollup,
  and it is now read once, so the second of the two is free. Whether the exemption's precedence
  should be revisited is a design question with a named owner, not a worker's judgement — it is
  recorded here and left open.
- **What a REFUSAL costs after the reorder, in forge reads.** A `mergeable` refusal costs ONE —
  the PR document — down from four. A `checks-green` refusal costs THREE (the PR document, the
  reviews list, the rollup), down from four; the one dropped is the paginated timeline.
  **Correction to the dispatch note** (worker-kit clause 7): that note asked for a red-check
  refusal costing "exactly one forge read", which is not reachable — the head the rollup is
  addressed by comes from the PR document, so a rollup read is always preceded by a PR read —
  and with `reviewer-approved` correctly staying ahead it is three, not two. The rows below
  assert the reachable bounds and name what each read is.
- **One rollup read, two wrappers.** A memoized `checksAtHeadOnce(fg, fr, head)` performs
  `fg.ChecksAtHead` at most once per run and caches the RAW result and the RAW error.
  `readChecks` wraps it in `condChecksGreen`'s message (including its short-read reconcile) and
  `checkRunsAtHeadReader` wraps the same raw outcome in `condReviewerApproved`'s message
  (including its own, differently-worded short-read reconcile). The property the existing doc
  comment protects — a refusal names the condition it belongs to — is preserved exactly; what is
  removed is the second round trip, not the second message.
- **The help helper is two tiers, and the first cannot false-positive.** `deskkit.HelpOnly(args)`
  returns true only when the arguments after the leading subcommand token are EXACTLY one token
  and that token is exactly `-h`, `-help` or `--help`. A lone token cannot be another flag's
  value, so there is no argument shape it can misread; it is called at the top of each verb's
  `run`, BEFORE `deskkit.Guard()`, and prints usage and returns `ExitOK` with no audit row.
  Everything else falls through to normal parsing, where `flag.ErrHelp` is recognised by
  `deskkit.IsHelpRequest(err)`: the verb prints its subcommand usage, returns `ExitOK`, and its
  `auditCtx.finalize` writes NO row for it. Tier two runs after `Guard`, which is deliberate —
  a kill-switched session still records its own `disabled` row, which is the one row about a
  help screen that is worth having.
- **The hint is one string, produced in one place.** `deskkit.OfflineCheckHint(tool, flag)`
  returns a fixed template naming the tool and the flag and nothing else — no caller-supplied
  free text reaches it. Every body/schema refusal in `deskpost`, `deskpr` and `deskreply` is
  routed through one per-verb constructor that appends it, and a golden test drives the measured
  top refusal shapes through the real code paths and asserts the hint is present in each.
- **`deskpr --check` is offline by construction and three-state about what it could not check.**
  It runs every LOCAL gate the write path runs — flag validity, branch state, the `Brief:` /
  `Issue:` trailer, the secret scan, the public-repo self-containment scan, the push-transport
  gate — and STOPS before the push and before any forge write. It mints no token and opens no
  connection. Exit 0 only when every local gate passed; a failing gate returns its OWN refusal
  with its own exit code, so `--check` is a gate run early, never a preview that disagrees with
  the real thing. The categories it cannot decide offline — chiefly the bare-`#N` notice, which
  needs a reference number from the forge — are REPORTED as not checked, by name, rather than
  passing silently. It is audited `dryrun`, reusing `deskkit.ResultDryRun`; no new result class.
- **What is deliberately NOT here: a cursor-based `--delta`.** `delta.go` states its own
  fail-dangerous direction — "a delta mode that wrongly diffs against a stale/corrupt snapshot
  silently HIDES a new actionable row, and the tests pass while the desk goes blind" — and it is
  built so that the snapshot advances ONLY on a successful read that also RENDERED the rows. A
  cursor is precisely the mechanism that breaks that: it advances on a read, and a row the desk
  never rendered is then never shown again. Making it safe needs its own flag, its own
  reset-on-any-doubt rule, and its own row proving a row skipped by the cursor still surfaces.
  That is a brief, not a bullet in this one.

## Ground rules
- **The pool is reused, never re-implemented.** No second worker pool, no second ordering rule,
  no change to `sweep.go`'s three invariants. A diff that edits `sweepConcurrent` is out of scope
  and is a finding.
- **Fail-closed stays fail-closed.** Every converted loop that fails the whole run today still
  fails the whole run, still names the repo, and still exits non-zero. The ONE exception is
  `assessPolicyDrift`, which never failed and still never fails — and that is stated at its call
  site, not inferred.
- **Byte-identical output.** Every converted verb's stdout and JSON must be byte-identical to the
  serial version on a fixture where every repo succeeds. A change to a row, a column, an order or
  a count is a finding, not an improvement.
- **No condition is added, removed, weakened or made conditional in `deskflip`.** The reorder
  changes evaluation ORDER only. A condition that can be skipped, short-circuited, or reached
  before the read supplying its input is a finding.
- **No refusal's condition NAME changes.** Callers key on them. `checks-green` failing must still
  say `condition checks-green`, whatever position it is evaluated from.
- **`ArtifactPin`'s trailing-space prefix match is not relaxed.** The fallback is a second
  lookup with an exact name. A diff that changes the matcher is a finding.
- **The hint carries no free text.** `OfflineCheckHint` takes a tool name and a flag name and
  returns a fixed template. A variant that interpolates a body, a path or an error message is out
  of scope.
- **`--help` must not become a way past a gate.** Tier one returns before `Guard` for the
  single-token shape ONLY; it performs no work, opens nothing, and reads no configuration beyond
  the usage string compiled into the binary.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, do not guess.

## Deliverables

1. **`prs`, `stalled` and the drift probe onto the existing pool — `board.go`, `stalled.go`.**
   - `cmdPRs`: a `prsPartial` type (rows, external rows, open ids, truncated flag, unreadable
     entries) and a `sweepPRsRepo(repo, now) (prsPartial, error)` worker; `cmdPRs` becomes a
     `sweepRepos(repos, sweepConcurrency, …)` call plus a roster-order merge. The
     `outOfInstallation` carve-out becomes an `unreadable` entry on the partial.
   - `cmdStalled`: a `stalledPartial` and a `sweepStalledRepo` worker; inside it, the per-PR
     stage becomes a nested `sweepConcurrent(prs, sweepConcurrency, …)` returning a three-way
     per-PR outcome, merged in input order.
   - `assessPolicyDrift`: a `sweepRepos` call whose worker returns
     `(visibilityObservation, nil)` unconditionally; the merge builds `observed` in roster order.
   - No change to any report shape, sort, count, coverage line or audit detail.
2. **Shared root resolution + per-root concurrency — `roots.go` (new), `dispatch.go`,
   `nextup.go`.**
   - `const rootConcurrency = 4`, with a doc comment stating why it is separate from
     `sweepConcurrency` (local subprocesses, not forge reads).
   - `resolveRootsOnce() (rootSet, error)` carrying the resolved roots, the statusgen binary
     path, the pinned tag, the pin repo and the running version — performing each step exactly
     once, fail-closed, in today's order.
   - `runPerRoot[T](rs rootSet, work func(deskkit.RootConfig) (T, error)) ([]T, error)` — a thin
     `sweepConcurrent` wrapper at `rootConcurrency`, results in root order, fail-closed on the
     lowest-index root's error.
   - `cmdDispatch` and `cmdAwaiting` each call `resolveRootsOnce` then `runPerRoot`; their
     reports, populations, degraded-claim lines and fail-closed behaviour are unchanged.
3. **`throughput` from one resolution and one `actions` — `throughput.go`.**
   - `cmdDispatch` and `cmdAwaiting` each split into `…Depth(rs rootSet)` and the existing
     report-building entry point, so the verbs are unchanged and `throughput` can call the
     depth half.
   - `cmdThroughput` calls `resolveRootsOnce` ONCE, then the two depth halves, then `cmdActions`
     once (as today). `dv.Roots` is taken from the shared resolution.
   - The blind contract is unchanged and EXTENDED to the shared read: a failed shared resolution
     blinds both the dispatch and verify stages, each with a note naming it. No stage is ever
     counted as zero because a read failed.
4. **Per-platform drift pin — `main.go`.** `deskToolsPinReal` tries the bare `desk-tools` name
   first and, only on a miss, `desk-tools-<GOOS>-<GOARCH>`. The returned detail names which
   artifact line the verdict came from. `staleState`'s arms, order and could-not-check text are
   otherwise unchanged.
5. **Cost-ordered flip gate + one rollup read — `flip.go`.**
   - `flipConditions` reordered to `caller-role, app-token, pr-open-draft, mergeable,
     reviewer-approved, checks-green, model-floor, security-verdict, head-stable`, with the gate
     body moved to match and a doc comment stating the cost reasoning, the measured distribution
     behind it, and why `reviewer-approved` keeps its place ahead of `checks-green`.
   - `checksAtHeadOnce(fg, fr, head)` — a memoized RAW reader; `readChecks` and
     `checkRunsAtHeadReader` become wrappers over it, each keeping its own condition-named
     message and its own short-read reconcile.
   - `mutations.json`: entries for the reorder (moving a condition ahead of the read that feeds
     it must be CAUGHT) and for the shared read (a wrapper returning the other condition's name
     must be CAUGHT); existing entries re-anchored where this diff moves their anchor text.
6. **Refusals name the offline check — `deskkit/offlinecheck.go` (new), `deskpost`, `deskpr`,
   `deskreply`.**
   - `OfflineCheckHint(tool, flag string) string` — one fixed template, no free text.
   - `deskpost`: every body/schema refusal routed through one constructor that appends the hint
     naming `--dry-run`.
   - `deskreply`: `--dry-run` widened to the plain reply path (report what would be posted, post
     nothing); every schema refusal names it.
   - `deskpr`: a new `--check` on `create`, `update` and `edit` as specified above, plus the hint
     on every body/schema refusal.
   - `README.md`: one short section covering all three.
7. **`--help` writes no audit row — `deskkit/helprequest.go` (new) + six verbs.**
   - `HelpOnly(args []string) bool`, `ErrHelpRequested`, `IsHelpRequest(err error) bool`.
   - Retrofitted into `deskpr`, `deskwt`, `deskfile`, `desktoken`, `deskpost`, `deskreply`: the
     tier-one call at the top of `run`, and the tier-two `flag.ErrHelp` recognition in each
     subcommand's parse, with `finalize` writing no row for it. Every other verb is untouched.
8. **Changelog fragment** under `changelog/` (one `### Changed` bullet and one `### Fixed`).
9. **Nothing else.** No cursor-based delta, no new pool, no `sweep.go` change, no `statusgen`
   change, no gate-score read merged across root sets, no retrofit past the six named verbs.

## Definition of done

- `prs`, `stalled` and the drift probe run under `sweepRepos` at `sweepConcurrency`, and each
  verb's stdout and `--json` are byte-identical to the serial version on an all-succeed fixture.
- A repo that fails still fails the whole run for `prs` and `stalled`, non-zero, with that repo
  named in the message; the drift probe still never fails a run.
- `dispatch` and `awaiting` resolve roots once each through `resolveRootsOnce` and read their
  roots under `runPerRoot`; `throughput` resolves roots exactly once for the whole run.
- A stage `throughput` could not read is reported blind with a reason and excluded from
  bottleneck selection; no stage is ever rendered as a zero it did not measure.
- A pin file carrying only `desk-tools-<GOOS>-<GOARCH>` yields an in-sync (or a drift) verdict
  naming that artifact, not could-not-check; a file carrying both still uses the bare line.
- A `deskflip` run refused on a CONFLICTING PR performs exactly ONE forge read — the PR document
  — and names `condition mergeable`; a run refused on a red check performs three (the PR
  document, the reviews list, the rollup) and names `condition checks-green`; and a run that
  reaches both rollup consumers performs the rollup read exactly once across them.
- Every measured top body/schema refusal class in `deskpost`, `deskpr` and `deskreply` carries
  the offline-check hint; `deskpr --check` runs every local gate, opens no connection, and exits
  0 only when they all pass.
- `deskpr create --help` (and the equivalent in the other five retrofitted verbs) prints usage,
  exits 0, and appends no audit row.
- Measured wall-clock for `prs`, `stalled`, `actions` and `throughput` on the same repo set
  before and after, cited from the run's own output.
- `cd tools/desk && go build ./... && go vet ./...` clean, `gofmt -l` clean on every touched
  file, and `statusgen --root .. --lint` reports `LINT: PASS`.
- The brief's board row is `implemented` and the changelog fragment is present.

## Verify

| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check:ci | `cd tools/desk && go build ./... && go vet ./...` | exit 0 — every converted caller, the new `roots.go`, the two new deskkit files and the six retrofitted verbs compile with no call-site churn beyond the files named under `files:` |
| 2 | check:ci | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | exit 0 with six `--- PASS` subtests — the SPOF row, negative control: with a stub forge in which one repo's open-PR read fails (with an error that does not itself carry the repo name, so the verb's own wrap must name it), `prs` and `stalled` each exit 6, print no board, and name THAT repo; run with the failing repo first in roster order, last in roster order, and with both failing (the first one slowed so it finishes last), where the lowest-index repo is named and the higher one is not |
| 3 | check:ci | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | exit 0 with `prs`, `stalled` and `policydrift` subtests PASS — over a fixture whose per-repo finish order is scrambled differently on every repeat (two out-of-installation repos, a repo at the listing cap, two failed visibility reads, a stalled close-candidate), `prs`, `stalled` and the drift probe at the production pool width produce output byte-identical to a `limit=1` run of the same fixture — the rendered table, the JSON and the audit detail — over 20 repeats so a finish-order dependence cannot pass by luck; the test first asserts the serial output actually carries each of those features, so the comparison is not vacuous |
| 4 | check:ci | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | exit 0 with each named test's `--- PASS` line — an out-of-installation repo still lands in the coverage `unreadable` list and does NOT fail the `prs` sweep, while any other error on the same repo still does; and a repo whose visibility read fails is absent from `observed` and reported NOT OBSERVED, with the run still exiting 0 |
| 5 | check:ci | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | exit 0 with each named test's `--- PASS` line — `dispatch` and `awaiting` under `runPerRoot` over five roots (the first slowed so it finishes last) produce output byte-identical to a `rootPoolLimit=1` run over the same roots; a root whose `statusgen` invocation fails aborts the whole verb, non-zero, naming that root; and with two roots failing (the lower one slowed so it finishes last) the lower-index root is named and the higher one is not |
| 6 | check:ci | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | exit 0 with both `--- PASS` lines — a counting shim in front of `statusgen` records exactly ONE `--version` probe for a whole two-root `throughput` run (and one `--next-up` and one `--gate-scores` per root), against the two probes the same counter records for `dispatch` then `awaiting` run separately (the control that the counter is live); and a source-level check that the roster read, the pin walk and the version probe each have exactly one call site, inside `resolveRootsOnce`, which `cmdThroughput` calls exactly once |
| 7 | check:ci | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | exit 0 with each named test's `--- PASS` line — the blind row: with the shared root resolution forced to fail, the dispatch AND verify stages are both reported could-not-check with a reason naming the shared resolution, both are excluded from bottleneck selection, neither renders as `0` (both show `n/a`), and the report and table state `read 1 of 4 stages`; separately, with only the `actions` call failing, the review stage alone goes blind (`n/a`), dispatch and verify still report a depth, and `read 2 of 4 stages` |
| 8 | check:ci | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | exit 0 — a fixture pin file carrying ONLY `desk-tools-<GOOS>-<GOARCH>` yields in-sync or drift (never could-not-check) and the detail names that artifact; a file carrying both lines still resolves through the bare one; a file carrying only some OTHER platform's line still falls through to could-not-check; and `ArtifactPin` is called with two exact names, never with a relaxed prefix |
| 9 | check:ci | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | exit 0 — `flipConditions` equals the pinned list exactly — ten entries since a later brief added the `desk-decided` condition between checks-green and model-floor; the nine conditions this brief ordered keep their order (the pinned list, edited deliberately, with the reason recorded on the test); and the gate's whole existing suite — every condition's own refusal test, both check-only-exemption precedence tests included — still passes from the new positions, which is the vacuous-pass control for the reorder |
| 10 | check:ci | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | exit 0 — a counting fake forge records EXACTLY one read for a flip refused as CONFLICTING (the PR document, and no rollup, reviews, timeline or file list), and the refusal names `condition mergeable`; on a run that reaches `reviewer-approved`'s check-only exemption the rollup endpoint is hit exactly once; and a forced rollup failure still produces `condition checks-green` from one consumer and `condition reviewer-approved` from the other, on both the short-read and the unreadable branch |
| 11 | check +mutation | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | exit 0 — baseline GREEN, positive control CAUGHT, and every mutation CAUGHT: the pool's fail-closed rule turned into a per-repo skip; a converted worker swallowing its own error; the per-root pool's error dropped; a blind stage rendered as a counted zero; `ArtifactPin`'s trailing-space prefix relaxed to a bare prefix; the per-platform fallback made to win over the bare line; a flip condition moved ahead of the read that supplies its input; the shared rollup wrapper made to return the other condition's name; and, closing the gaps the first verify pass found, the `prs` merge taken in finish order (row 3), the per-root pool's results taken in finish order (row 5), a second root resolution inside `throughput` (row 6), a blind stage counted as read (row 7), the failing repo's name dropped from the open-PR read error (row 2), and the pool's error loop reversed so the highest-index failure wins (rows 2 and 5) |
| 12 | check:ci | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | exit 0 — every EXISTING test of the two changed binaries, unchanged: `sweep_test.go`'s pool invariants, the empty-scope guard, the truncation/coverage rows and the flip gate's own suite all still hold |
| 13 | check:ci | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | exit 0 — `HelpOnly` returns true for the single-token `-h` / `-help` / `--help` shapes and FALSE for every shape where the token could be a value or is not alone: `--title --help`, `--body-file --help`, `-- --help`, `--help extra`, `create --help --json`, and an empty argument list |
| 14 | check:ci | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | exit 0 with a `--- PASS` line for each named test in each of the six packages — in each of the six retrofitted verbs, a subcommand help request prints usage, exits 0, and leaves the audit file byte-identical to what it was before the run (deskwt and deskfile cover both the single-token tier-one shape and the tier-two shapes that reach the subcommand's own parse; desktoken, deskpost and deskreply cover the tier-two shapes); a genuinely bad flag in the same position is still rejected — exit 5 with its audit row written, except `deskpost`, whose bad flag is a usage error (exit 2) that posts nothing |
| 15 | check:ci | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | exit 0 with a `--- PASS` line from each of the three packages — the golden row: each measured top refusal class is driven through the real code path and its rendered text contains the hint naming the right flag (`--dry-run` for two verbs, `--check` for the third); and a source-level assertion that the hint template literal occurs exactly ONCE in the tree, so a second copy cannot drift from the first |
| 16 | check:ci +flow | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | exit 0 — `deskpr create --check` against a forge stub that FAILS every call and a git stub that refuses any push: it still exits 0 on a well-formed body (no connection attempted, nothing pushed), exits 5 with the identical refusal text on a body with no trailer, and its output names the bare-`#N` category as not checked rather than passing it silently |
| 17 | check | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | exit 0 |
| 18 | check | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four `real` lines, each recorded and cited in the Evidence row with the baseline it is compared against (20.10 s / 58.48 s / 70.79 s / 82.82 s, measured 2026-09-14 on a ten-repo roster and four roots). The row PASSES on the numbers being recorded, not on a threshold — a run on a different roster, a different network or a warm cache is a different measurement, and inventing a pass/fail bar for it would be a claim the instrument cannot support. A measured REGRESSION on any verb is a finding |
| 19 | check:ci | `statusgen --root . --lint` | exit 0 |
| 20 | check:ci +dereference | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | 0 — the routing claims in `consumers:` are RESOLVED against this branch's own diff: every entry marked `fixed-here` is touched by the diff and every `out-of-scope` one is not. Exit 2 is COULD-NOT-CHECK (no diff to take — a fully merged tree), reported AS ITSELF and never as a pass |

Pre-mortem → detection map:

| Failure mode of the work | Caught by |
|---|---|
| A concurrency conversion downgrades one repo's hard error into a partial board that reads clean | row 2 (failing repo first AND last in roster order) + row 11's fail-closed mutations |
| A converted worker swallows its own error and returns an empty partial | row 2 (the message must name the repo) + row 11 |
| Output changes — a row reordered, a count off, a coverage line dropped — because the merge is not deterministic | row 3 (byte-identical over 20 repeats) + row 12 (the existing coverage/truncation tests) |
| The out-of-installation carve-out is lost in the conversion, so a watched-but-uninstalled repo kills the board | row 4 |
| The drift probe is converted fail-closed, turning an unreadable repo's metadata into a dead `actions` | row 4 (the run must still exit 0) |
| The per-root pool drops a root's failure, so `dispatch` reports a queue missing a whole root | row 5 + row 11 |
| `throughput` still resolves roots twice and the refactor changed nothing measurable | row 6 (a counting seam, not a timing claim) |
| A stage that could not be read is rendered as a zero, steering the desk to widen the wrong loop | row 7 + row 11's blind-stage mutation |
| The shared resolution fails and only ONE of the two stages it fed is reported blind | row 7 (both stages asserted blind, each with a reason) |
| The pin fallback is implemented by loosening `ArtifactPin`'s prefix match, collapsing the bare and per-platform lines | row 8 (two exact names asserted) + row 11's relaxed-prefix mutation |
| The per-platform fallback wins over a bare line that is present, silently changing an existing consumer's verdict | row 8 (both-lines case) + row 11's precedence mutation |
| A reordered flip condition is now evaluated before the read that supplies its input, and passes vacuously | row 9 (each of the nine driven to refuse from its new position) + row 11's move-ahead-of-the-read mutation |
| A refusal's condition NAME changes with its position, breaking every caller that keys on it | rows 9 and 10 (the names asserted in the refusal text) |
| The shared rollup read returns the wrong condition's message, sending an operator to the wrong gate | row 10 (a forced failure must produce both names, from their own consumers) |
| The rollup is memoized but still read twice because one consumer bypasses the memo | row 10 (the endpoint hit exactly once) |
| `HelpOnly` matches a `--help` that was a flag's VALUE, and a real invocation silently becomes a help screen | row 13 (six negative shapes) |
| `--help` stops writing a row but a genuine bad flag stops writing one too, hiding real misuse | row 14 (the bad-flag control in the same position) |
| The hint is added in some refusals and not others, or copied and allowed to drift | row 15 (the measured classes driven through the real paths + the single-occurrence assertion) |
| `deskpr --check` opens a connection or pushes something, so the "offline" claim is false | row 16 (a forge stub that fails every call and a git stub that refuses any push) |
| `--check` passes something the real write path would refuse, making it a preview rather than a gate | row 16 (identical refusal text on the no-trailer body) |
| The whole change is neutral or a regression in wall clock | row 18 (four before/after measurements, a regression on any is a finding) |
| The cost-ordering is taken at the expense of a deliberately-recorded diagnostic rule | row 9 (the gate's existing suite, including both check-only-exemption precedence tests, must pass from the new positions) |
| A mutation spec entry is silently disarmed because this diff moved its anchor text | row 11 (baseline GREEN and positive control CAUGHT are both asserted before any mutation runs) |
| A second worker pool or a second root resolver is written instead of the existing one being reused | review-only — the reuse ladder; the absence of a new pool and the single `resolveRootsOnce` are a diff-shape check |
| The two gate-score reads are merged across root sets, silently changing `actions`' scope | review-only — the reviewer confirms `execGateScores` still reads `findRepoRoot()` and `gateScoresForRoot` still reads configured roots, and that no call site crosses them |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong, except the
whole-board scan, which CI runs.

- **Row 19 (Command+Expect).** Only the whole-board scan; written in the plain form the one scan ruling covers.

## Evidence
<!-- appended at implementation time: one witness row per Verify row —
     (command, exit code, output line(s), date, runner). -->

| # | Exit | Key observed output |
|---|------|---------------------|
| — | — | not yet run — this brief is authored, not implemented |
### 2026-10-06 non-implementer verify-desk run on merged main 1fbf1153f — VERIFY: FAIL (check-definition: six rows name tests absent on main; rows 3 and 6 uncovered) — tracked in #2293

Offline container (go1.25.14 linux/arm64, network none, GOPROXY=off, KUBECONFIG=/dev/null), module mode. Every `go test` row re-run with `-v` added so a `-run` that matches nothing is visible: such a row exits 0 with "[no tests to run]" and is recorded here as vacuous, never as a pass. Row 11 ran on a `git archive` export (muhar mutates sources in place). The delivered code is sound: every test that exists passes, mutations included; the FAIL is the Verify table's contract with the tests.

| # | Command | Exit | Output | Date | Runner |
|---|---------|------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | 0 | clean, no output | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 2 | row 2 as written, with -v | 0 | VACUOUS — "testing: warning: no tests to run"; TestPooledSweepsFailClosedNamingTheRepo absent on main | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 3 | row 3 as written, with -v | 0 | VACUOUS — "[no tests to run]"; TestPooledSweepsAreByteIdenticalToSerial absent; no covering test under any name | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 4 | row 4 as written, with -v | 0 | first half VACUOUS (TestPRsOutOfInstallCarveOut absent; renamed coverage TestOutOfInstallationRepoIsCouldNotCheck); second half "--- PASS: TestPolicyDriftNeverFailsTheRun" | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 5 | row 5 as written, with -v | 0 | VACUOUS — TestPerRootPoolMatchesSerialAndFailsClosed absent; TestPerRootPoolFailsClosed exists but has no serial-equality case | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 6 | row 6 as written, with -v | 0 | VACUOUS — TestThroughputResolvesRootsExactlyOnce absent; no counting-seam test anywhere | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 7 | row 7 as written, with -v | 0 | VACUOUS — TestThroughputBlindStageIsNeverACountedZero absent; partial coverage TestThroughputSharedRootFailureBlindsBothStages | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 8 | row 8 as written, with -v | 0 | "--- PASS: TestStalePinResolvesPerPlatformArtifact" | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 9 | row 9 as written, with -v | 0 | "--- PASS: TestConditionListIsTheDocumentedContract"; full deskflip suite ok 39.6s. Note: flipConditions on main has ten entries (a later desk-decided condition); this brief's nine keep their order | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 10 | row 10 as written, with -v | 0 | all three named tests print their own --- PASS line | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 11 | row 11 as written (archive export) | 0 | both harnesses baseline GREEN + positive control CAUGHT; deskboard 30 caught / 0 NOT CAUGHT; deskflip 31 caught / 0 NOT CAUGHT | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 12 | row 12 as written | 0 | ok deskboard 103.2s; ok deskflip 31.8s | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 13 | row 13 as written, with -v | 0 | "--- PASS: TestHelpOnlyHasNoFalsePositive" | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 14 | row 14 as written, with -v | 0 | deskpr "--- PASS: TestHelpWritesNoAuditRow"; the other five packages VACUOUS (the test lives as TestTierTwoHelpNoRow in three of them; deskwt and deskfile have only a static source scan) | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 15 | row 15 as written, with -v | 0 | deskpr and deskreply PASS; the deskpost package VACUOUS (same-named test lives in its internal bodycheck subpackage) | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 16 | row 16 as written, with -v | 0 | "--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews" | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 17 | row 17 as written | 0 | gofmt output file empty | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 18 | row 18 (live deskboard timings) | n/a | could-not-check — needs live forge reads under App credentials; an offline verify pass contacts no endpoint; no timing recorded or invented | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | 0 | LINT: PASS | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | 2 | could-not-check — "not in the diff against" the merged tree (structural, #1281 class); a manual comparison of the two delivery commits against the consumers list found no mis-routing (supplementary, not the row) | 2026-10-06 | assay-verifier-app[bot] (on-behalf-of human:ian) |

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, head-stable] @ tools/desk/cmd/deskflip/flip.go:85-96 — every condition is individually necessary, so order selects only which refusal fires first; mergeable reads the PR document pr-open-draft already fetched, so it cannot precede its own read; mutation-backed (row 11).
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of what Go's flag package treats as ErrHelp, matched only as the sole token after a subcommand; a miss falls through to normal parsing (the safe direction, never skipping a Guard).
rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:41 — reversible operational knob, ranked last, no derivation required.

**VERIFY: FAIL** — check-definition: re-point rows 2, 4, 5, 7, 14, 15 to the real test names/packages (a Verify-row change by PR, never an Evidence rewording) and add tests for rows 3 and 6; then re-verify. Status is `in-progress` and this record does not move it: the delivery PR (#1062) took the board row from `todo` to `in-progress` and never to `implemented`, so the Definition-of-done item "The brief's board row is `implemented`" is unmet. Bug: #2293.

### 2026-10-21 non-implementer verify-desk run on merged main 65a6418cd — VERIFY: BLOCKED (rows 18 and 20 could-not-check; 18 of 20 rows passed, none failed)

Verification-Attestation: medici-finance/assay#3878 run=cec7b187b4185dfc6f180121bf0820cf610c72922c1fb1ec8e66fe27116cca8c source=65a6418cd90c921153db509370212b1cdcd4f5e1 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong

Host go1.27.2 darwin/arm64, git 2.56.0, KUBECONFIG=/dev/null, detached home at the source commit. Every command below is the Verify row's own command, run as written from the repository root; row 11 ran on a git archive export of the same commit. The six check-definition defects the 2026-10-06 pass recorded are closed: every named test now exists and prints its own PASS line.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | exit 0 | exit 0 — build and vet clean, no output | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | exit 0 with the named PASS lines | exit 0 — --- PASS: TestPooledSweepNamesFailingRepo with six PASS subtests (prs/first, prs/last, prs/both, stalled/first, stalled/last, stalled/both) | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | exit 0 with the named PASS lines | exit 0 — --- PASS: TestPooledOutputMatchesSerial; subtests prs, stalled, policydrift PASS | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | exit 0 with the named PASS lines | exit 0 — PASS lines for TestOutOfInstallationRepoIsCouldNotCheck, TestOtherReadErrorsStillFailTheRunClosed, TestOutOfInstallationMatcherIsLive, TestPolicyDriftNeverFailsTheRun | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | exit 0 with the named PASS lines | exit 0 — PASS lines for TestPerRootPoolFailsClosed, TestPerRootPoolMatchesSerial, TestPerRootPoolLowestIndexErr (dispatch and awaiting subtests each) | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | exit 0 with the named PASS lines | exit 0 — PASS lines for TestThroughputResolvesOnce and TestRootProbesOnlyInResolver | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | exit 0 with the named PASS lines | exit 0 — PASS lines for TestThroughputSharedRootFailureBlindsBothStages, TestThroughputSharedBlindCount, TestThroughputActionsOnlyBlind | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | exit 0 with the named PASS lines | exit 0 — --- PASS: TestStalePinResolvesPerPlatformArtifact; five subtests PASS (per-platform only, per-platform drift, bare wins when both, other platform does not answer, no usable line stays could-not-check) | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | exit 0 with the named PASS lines | exit 0 — --- PASS: TestConditionListIsTheDocumentedContract; full deskflip suite ok 3.608s | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | exit 0 with the named PASS lines | exit 0 — PASS lines for TestMergeableRefusalCostsOneForgeRead, TestRollupIsReadOnceAcrossBothConsumers, TestSharedRollupFailureKeepsEachConditionsOwnName | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | exit 0, baseline GREEN, positive control CAUGHT, every mutation CAUGHT | exit 0 — run from a git archive export of the source commit (muhar mutates sources; the admitted home stays pristine). deskboard: Harness healthy: baseline GREEN, positive control CAUGHT; Totals: 38 caught, 0 NOT CAUGHT, 0 could-not-mutate. deskflip: Harness healthy: baseline GREEN, positive control CAUGHT; Totals: 35 caught, 0 NOT CAUGHT, 0 could-not-mutate | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | exit 0 | exit 0 — ok deskboard 41.708s; ok deskflip 4.075s | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | exit 0 with the named PASS lines | exit 0 — --- PASS: TestHelpOnlyHasNoFalsePositive | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | exit 0 with the named PASS lines | exit 0 — all six greps matched: TestHelpWritesNoAuditRow PASS in deskpr, deskwt, deskfile; TestTierTwoHelpNoRow PASS in desktoken, deskpost, deskreply (bad-flag control subtests PASS) | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | exit 0 with the named PASS lines | exit 0 — TestSchemaRefusalNamesTheOfflineCheck PASS in deskpost bodycheck (no_H2_heading, no_verdict_line), deskpr (no_trailer, missing_--title) and deskreply | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | exit 0 with the named PASS lines | exit 0 — --- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews; three subtests PASS (no connection/nothing pushed exit 0; identical no-trailer refusal; bare #N named as not checked) | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | exit 0 | exit 0 — gofmt output file empty | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline | could-not-check: live deskboard timings need forge reads under App credentials, outside this verifier's offline envelope (common clause C3); no timing recorded or invented; baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s stands uncompared | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | 0 | exit 0 — LINT: PASS; echo printed 0 | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | 0 | could-not-check: statusgen printed COULD-NOT-CHECK — the brief is not in the diff against the source commit and the delivery could not be derived (no Verification-Table marker naming it); statusgen exit status 2, go run exited 1 (echo printed 1). Supplemental probe, discharges no row: the same command with --delivery ea99e24abe001f24b9b3c7ffe6dc4934a0c088ba --base a864af265482b155f2d605b181c0ce4126c341bb exited 0 with 4 corroborated, 0 disproved, 4 out-of-scope entries left to reviewer judgement | 2026-10-21 | assay-verifier-app[bot] @ 65a6418cd90c921153db509370212b1cdcd4f5e1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Risk-bearing values (enumerated over the delivery diffs ea99e24ab and d7d052f9d plus the Deliverables; the brief carries risk metadata with every answer no and irreversible: no):

- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:43 — introduced; reversible operational knob (pool width), ranked last, no derivation required.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59 — pre-existing, reused unchanged; reversible knob.
- DeskToolsArtifact = "desk-tools" @ tools/desk/internal/deskkit/desktoolspin.go:20 and deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:795 — the two exact pin names; reversible (a wrong name yields a could-not-check drift banner, no write).
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34 — message text; reversible.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, head-stable] @ tools/desk/cmd/deskflip/flip.go:85-96 — every condition must hold for the flip, so the order chooses only which refusal fires first; mergeable reads the PR document pr-open-draft already fetched, so no condition precedes the read that supplies its input (row 10's one-read refusal, row 11's move-ahead-of-the-read mutation CAUGHT).
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of the tokens Go's flag package maps to ErrHelp, matched only as the sole token after a subcommand; a miss falls through to normal parsing and its audit row, the safe direction (row 13's six negative shapes).

**VERIFY: BLOCKED** — 18 of 20 rows passed, 0 failed. Row 18 needs live forge timings, which an offline verifier cannot take (next actor: a desk or the driver running row 18 on a host with App credentials). Row 20 is the structural merged-tree could-not-check: the row's command cannot find the delivery on its own. Supplying it needs a Verification-Table marker naming the delivery, or a Verify-row change by PR adding --delivery/--base. Status stays where it is.

### 2026-10-25 non-implementer verify-desk run on merged main 61eb62a4a — admitted container witness; outcome blocked (rows 18 and 20 could-not-check; 18 of 20 rows passed; no acceptance obligation failed)

This run replaces the hand-run table of the 2026-10-21 run above with an admitted `statusgen verifyrun` execution witness. The earlier run stays as dated history.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row (`unshare --net` is Linux-only). The rows therefore ran inside a closed admission bracket, in three steps:
  1. `statusgen verifyrun --open-bracket` on the host.
  2. `statusgen verifyrun --sandbox=container-netns` in a `--network none` container with the engine's default seccomp profile, using the release verify-runner image named on the Container-Image line. That image carries statusgen v1.0.59 and go1.27.2.
  3. `statusgen verifyrun --close-bracket` on the host.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for the Admission-Bracket line below.
- The container saw the detached home at the source commit, mounted at its own path, with the repository's git directory mounted read-only. The environment set GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null.
- Row 11's mutation harness ran in place. It mutates and restores sources, and the close step re-digested the home's tree unchanged.
- The run selected `--rows 1-17,19,20`. Row 18 was left out by that `--rows` filter and is recorded below.

The witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:b46f95a4d8c2 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:29ab67e1fa38 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:2394e192b4e7 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:52b9ed066e49 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:2194b7b6ddec | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:cb13bf49614a | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:25a4bdb46b2d | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:cf7c9a9f764b | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:0610d443e371 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:ae9ebf0b1265 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:b87e717196b1 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:5e65b1f7ad9d | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:0270b4704e2a | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:f38af41af114 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:8a98c18c7f17 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:523da12364a7 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9
Container-Image: sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e
Verification-Attestation: medici-finance/assay#4376 run=02def75102c3b261f9d6fa096abb9389447537383dc747bedf88b3bd9a2e5a91 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=02def75102c3b261f9d6fa096abb9389447537383dc747bedf88b3bd9a2e5a91 source=61eb62a4a61bce0f2e0c69b98f1906de80400316 tree=sha256:e24b2cf936ec7be8af97daf9fb0cc0cc29fc93e9f3d69d4d4954ed564d950de9 witness=sha256:473cc095d66e06f2b0b82f895f892a43e2deb31e0f4df42fab82cefd3c328e3d opened=2026-10-25T13:47:12Z closed=2026-10-25T14:39:46Z before=receipt after=check-verifier

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: excluded from the witness by its --rows filter because the four timings need live forge reads under App credentials, outside the offline, network-off verifier envelope. A network-off container would time only failing reads, so no timing is recorded or invented. Blocker filed: medici-finance/assay#4119 | 2026-10-25 | assay-verifier-app[bot] @ 61eb62a4a61b (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row 20 is could-not-check, never a pass and not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is mechanical: the command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores that exit against the Expect cell's "Exit 2". The verifyrun lint gap for rows like this is medici-finance/assay#1906.
- What the command printed, from a separately labelled supplemental re-run in the same image with the home read-only (this re-run earns no row credit): `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:desk-tools:27 is not in the diff against 61eb62a4a61bce0f2e0c69b98f1906de80400316, and the brief's delivery could not be derived`, then `exit status 2`, then echo printed `1`.
- The row's own Expect cell says exit 2 is COULD-NOT-CHECK, "reported AS ITSELF and never as a pass". This is the structural merged-tree case of medici-finance/assay#1281; the command shape is tracked in medici-finance/assay#1915.
- The 2026-10-21 run's supplemental probe pinned to the delivery range found 0 disproved routing claims. That probe also discharges no row.

The six check-definition gaps of the 2026-10-06 run (medici-finance/assay#2293) stay closed at this source. Every test that rows 2-16 name ran and printed its own PASS line inside the witness.

Risk-bearing values, re-checked at 61eb62a4a (the brief carries risk metadata with every answer no, and irreversible: no):

- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:43 — the pool width introduced here. It is a reversible operational knob, ranked last, and needs no derivation.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59 — pre-existing and reused unchanged. It is a reversible knob.
- The two exact pin names. A wrong name yields a could-not-check drift banner and no write, so both are reversible:
  - DeskToolsArtifact = "desk-tools" @ tools/desk/internal/deskkit/desktoolspin.go:20
  - deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:821 (it moved from line 795 since the 2026-10-21 run)
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34 — message text, reversible.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, head-stable] @ tools/desk/cmd/deskflip/flip.go:85-96 — every condition must hold for the flip, so the order only chooses which refusal fires first. mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input. Rows 9, 10 and 11 pass in the witness.
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of the tokens Go's flag package maps to ErrHelp, matched only as the sole token after a subcommand. A miss falls through to normal parsing and its audit row, which is the safe direction. Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 18 of 20 rows passed in the admitted witness, and no acceptance obligation failed. `statusgen verifyrun --check` tallies 18 pass, 1 fail and 1 could-not-run; that one fail is row 20's scoring artefact, explained above. Row 18 could-not-run: its live forge timings need a credentialed, network-on lane, filed as medici-finance/assay#4119. Row 20 is the structural merged-tree could-not-check of medici-finance/assay#1281. Status stays where it is.
### 2026-10-27 non-implementer verify-desk run on merged main d2b1d5810 — admitted container witness; outcome blocked (rows 18 and 20 could-not-check; 18 of 20 rows passed; no acceptance obligation failed)

This run re-verifies the brief at a newer source, d2b1d5810cd92767d15d157fd7912f5246d3f86f, with statusgen v1.0.63. The earlier runs stay as dated history.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row. Every witnessed row therefore ran inside a closed admission bracket: `statusgen verifyrun --open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container from the release verify-runner image named on each Container-Image line (statusgen v1.0.63), then `statusgen verifyrun --close-bracket` on the host.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for both Admission-Bracket lines below.
- The container saw the detached home at the source commit, with the repository's git directory mounted read-only. The environment set GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null. Row 11's mutation harness ran in place, and the close step re-digested the home's tree unchanged (the same Tree-Digest in both brackets).
- Bracket 1 selected `--rows 1-17,19,20`. Row 18 was left out by that filter and is recorded below.
- Disclosure: bracket 1's row 19 is NOT credited. That container had no trust roster in its HOME, so the lint printed `LINT: REFUSED configuration; trust-dependent checks could-not-check` and exited 5. Because the row's command ends in `; echo $?`, its shell exited 0 and verifyrun scored the cell `pass`. That pass is mechanical, not a lint pass. Bracket 2 re-ran rows 19 and 20 in the same image with a copy of the trust roster file (and no credentials) in the container HOME. Under `statusgen verifyrun --check` the later witness wins for each row, so bracket 2 supersedes bracket 1 for rows 19 and 20.

Bracket 1 witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:edb2f814b951 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:c360dc92df00 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:58fad577a835 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:78563c014ca1 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:7ccb141c1600 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:f60aea623409 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:25a4bdb46b2d | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:2377a9338da7 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:32b1bd0c92e1 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:25fdd67d7ec1 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:7f2fa6ec8cdf | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:21121fc5ab9c | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:cf314de82563 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:ed6b21de10ed | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:94b1ee9a4b80 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:b99c1e4a867f | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:49e44c3a1c9cee50eaa151da9a50d67f72dab625108296ed1a4723be8aa4800a
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4670 run=bc544780897ab626ab35d7f9bb52fc2d681cb174bee5ab9f4039dbb42a1ff4b2 source=d2b1d5810cd92767d15d157fd7912f5246d3f86f brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bc544780897ab626ab35d7f9bb52fc2d681cb174bee5ab9f4039dbb42a1ff4b2 source=d2b1d5810cd92767d15d157fd7912f5246d3f86f tree=sha256:49e44c3a1c9cee50eaa151da9a50d67f72dab625108296ed1a4723be8aa4800a witness=sha256:f82c0ee7a58a77717a12fd2ae1d0a5ad1b9b7f7158b55c235db5d1c1cdfb7ab5 opened=2026-10-27T21:53:04Z closed=2026-10-27T22:30:18Z before=receipt after=check-verifier

Bracket 2 witness bytes (rows 19 and 20), exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:35430e4fb2d4 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:321bc8d50bd0 | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:49e44c3a1c9cee50eaa151da9a50d67f72dab625108296ed1a4723be8aa4800a
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4670 run=bc544780897ab626ab35d7f9bb52fc2d681cb174bee5ab9f4039dbb42a1ff4b2 source=d2b1d5810cd92767d15d157fd7912f5246d3f86f brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bc544780897ab626ab35d7f9bb52fc2d681cb174bee5ab9f4039dbb42a1ff4b2 source=d2b1d5810cd92767d15d157fd7912f5246d3f86f tree=sha256:49e44c3a1c9cee50eaa151da9a50d67f72dab625108296ed1a4723be8aa4800a witness=sha256:f4a9a1debabc0df5437cce9cb4343bd292bd8bdb6acbd50cea5c60b6f6490ea4 opened=2026-10-27T22:32:46Z closed=2026-10-27T22:36:33Z before=receipt after=check-verifier

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: excluded from both witnesses by the --rows filter because the four timings need live forge reads under App credentials, outside the offline, network-off verifier envelope. A network-off container would time only failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 (open) | 2026-10-27 | assay-verifier-app[bot] @ d2b1d5810cd9 (on-behalf-of human:ian) |

Row 19 in bracket 2: a separately labelled supplemental re-run in the same image, with the trust roster copy and the home read-only, printed `LINT: PASS` and then echo printed `0`. That re-run earns no row credit. Its output hash differs from the witness cell (the lint's notice lines are not byte-stable run to run), so it corroborates the outcome but does not reproduce the witness bytes.

Row 20 is could-not-check, never a pass and not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is mechanical: the command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores that exit against the Expect cell. The lint gap for rows like this is medici-finance/assay#1906.
- What the command printed, from the same supplemental re-run (its output hash matches the bracket 2 witness cell, 321bc8d50bd0): `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:desk-tools:27 is not in the diff against d2b1d5810cd92767d15d157fd7912f5246d3f86f, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery`, then `exit status 2`, then echo printed `1`.
- The row's own Expect cell says exit 2 is COULD-NOT-CHECK, reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281; the command shape is tracked in medici-finance/assay#1915.

Risk-bearing values, re-checked at d2b1d5810 (the brief carries risk metadata with every answer no, and irreversible: no; no Verify row is risk-bearing, so no fail-first witness is owed):

- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:43 — the pool width introduced here. It is a reversible operational knob, ranked last.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59 — pre-existing and reused unchanged. It is a reversible knob.
- The two exact pin names. A wrong name yields a could-not-check drift banner and no write, so both are reversible:
  - DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") @ tools/desk/internal/deskkit/desktoolspin.go:26 (it moved from line 20 since the 2026-10-25 run; the value is unchanged)
  - deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:852 (it moved from line 821 since the 2026-10-25 run)
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34 — message text, reversible.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, head-stable] @ tools/desk/cmd/deskflip/flip.go:85-96 — every condition must hold for the flip, so the order only chooses which refusal fires first. mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input. Rows 9, 10 and 11 pass in the witness.
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of the tokens Go's flag package maps to ErrHelp, matched only as the sole token after a subcommand. A miss falls through to normal parsing and its audit row, which is the safe direction. Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 18 of 20 rows passed in the admitted witnesses, and no acceptance obligation failed. Row 18 could-not-run: its live forge timings need a credentialed, network-on lane (medici-finance/assay#4119). Row 20 is the structural merged-tree could-not-check of medici-finance/assay#1281; its `fail` cell is the `; echo $?` scoring artefact explained above. Status stays where it is.
### 2026-10-30 non-implementer verify-desk run on merged main 40925e823 — admitted container witness; outcome blocked (rows 18, 19 and 20 could-not-check; 17 of 20 rows passed; no acceptance obligation failed)

This run re-verifies the brief at a newer source, 40925e8233c8a63d70682e77ca333e665f1f955e, with statusgen v1.0.66. The earlier runs stay as dated history.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row. Every witnessed row therefore ran inside a closed admission bracket: `statusgen verifyrun --open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container from the release verify-runner image named on each Container-Image line (statusgen v1.0.66, linux/amd64 emulated), then `statusgen verifyrun --close-bracket` on the host.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for both Admission-Bracket lines below.
- The container saw the detached home at the source commit, with the repository's git directory mounted read-only. The environment set GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null, carried no forge token, and had a copy of the trust roster file (no credentials) in its HOME.
- Bracket 1 selected rows 1-10, 12-17, 19 and 20 with the home mounted read-only. Bracket 2 selected row 11 alone, with the home writable because the mutation harness edits files in place; the close step re-digested the home's tree unchanged (the same Tree-Digest in both brackets). Row 18 was left out by both filters and is recorded below.

Bracket 1 witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:b454679a853b | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:9b9a853fa20b | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:58fad577a835 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:4c40124d5f3b | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:a9f801d16dd8 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:64493315dda0 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:281611032b92 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:92edc70813f1 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:938902941c2c | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:63b0f9514552 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:c7252d1f0bc6 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:34081ef9db9d | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:7e578d8a03d9 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:6c54d7c0b7d8 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:41246fe73509 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4965 run=dead58f19f05421dec4f9c53acc0de54106662c39fa2e0e533b0f6b2583363cc source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=dead58f19f05421dec4f9c53acc0de54106662c39fa2e0e533b0f6b2583363cc source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:6d77ff141500f817cdd58e37049d65841e8085de6d88d403e5dae2a2c7c2d82e opened=2026-10-30T02:46:38Z closed=2026-10-30T02:52:41Z before=receipt after=check-verifier

Bracket 2 witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:e9a883c05046 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:29494cbeca300a29295a2eeed7398500675cb63c7911d660a08c899e8584d175
Verification-Attestation: medici-finance/assay#4965 run=dead58f19f05421dec4f9c53acc0de54106662c39fa2e0e533b0f6b2583363cc source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=dead58f19f05421dec4f9c53acc0de54106662c39fa2e0e533b0f6b2583363cc source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:97dccd89712386274d61436ba418bff437215bf3319f09d86287bfe326435459 opened=2026-10-30T02:52:44Z closed=2026-10-30T03:25:31Z before=receipt after=check-verifier

Rows the witness does not settle:

- **Row 18** (2026-10-30): `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` — expected four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s; observed could-not-run: excluded from both witnesses by the row filter, because the four timings need live forge reads under App credentials, outside the offline, network-off verifier envelope. A network-off container would time only failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 (open).

Row 19 is could-not-check. The witness `pass` is not a lint pass:

- The command ends in `; echo $?`, so its shell always exits 0 and verifyrun scores the cell `pass` whatever the lint printed. That lint gap is medici-finance/assay#1906.
- A separately labelled supplemental re-run of the same command, in the same image with the home read-only and outside any bracket, earns no row credit. It printed `LINT: FAIL 1 problem(s)`, then `exit status 1`, then echo printed `1`. Its output hash (ee418a0bbb4b) differs from the witness cell, because the lint's notice lines are not byte-stable run to run.
- The single PROBLEM is not this brief's: `PROBLEM: desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`. No PROBLEM line names desk-tools/27. The whole-board lint is red on main for a neighbour brief, tracked in medici-finance/assay#4823 (open), so row 19 cannot be settled either way at this source.

Row 20 is could-not-check, never a pass and not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is the same `; echo $?` scoring artefact (medici-finance/assay#1906).
- What the command printed, from the same supplemental re-run (its output hash matches the bracket 1 witness cell, 41246fe73509): `statusgen: --consumers: COULD-NOT-CHECK: assay:assay:desk-tools:27 is not in the diff against 40925e8233c8a63d70682e77ca333e665f1f955e, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery`, then `exit status 2`, then echo printed `1`.
- The row's own Expect cell says exit 2 is COULD-NOT-CHECK, reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281 (open).

Risk-bearing values, re-checked at 40925e823 (the brief carries risk metadata with every answer no, and irreversible: no; no Verify row is risk-bearing, so no fail-first witness is owed):

- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:44 (moved from line 43 since the 2026-10-27 run; the value is unchanged), used as rootPoolLimit @ roots.go:50 — the pool width introduced here. It is a reversible operational knob, ranked last.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59 — pre-existing and reused unchanged. It is a reversible knob.
- The two exact pin names. A wrong name yields a could-not-check drift banner and no write, so both are reversible:
  - DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") @ tools/desk/internal/deskkit/desktoolspin.go:26 (unchanged)
  - deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:855 (moved from line 852 since the 2026-10-27 run)
  - Since the 2026-10-27 run, later work (medici-finance/assay#4848, not this brief) added deskToolsTarballSuffix = ".tar.gz" @ desktoolspin.go:71 and DeskToolsPlatformArtifacts, a third per-platform spelling. Every name is still matched in full and the bare line still wins, so lookup stays exact-name. The mutation specs were re-anchored to match, and row 11 passes in bracket 2.
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34 — message text, reversible.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, head-stable] @ tools/desk/cmd/deskflip/flip.go:85-96 — every condition must hold for the flip, so the order only chooses which refusal fires first. mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input. Rows 9, 10 and 11 pass in the witnesses.
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of the tokens Go's flag package maps to ErrHelp, matched only as the sole token after a subcommand. A miss falls through to normal parsing and its audit row, which is the safe direction. Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 17 of 20 rows passed in the admitted witnesses, and no acceptance obligation failed. Row 18 could-not-run: its live forge timings need a credentialed, network-on lane (medici-finance/assay#4119). Row 19 could-not-check: the whole-board lint is red on main only for neighbour brief desktools-v2/65 (medici-finance/assay#4823), and its witness `pass` is the `; echo $?` artefact. Row 20 is the structural merged-tree could-not-check of medici-finance/assay#1281; its `fail` cell is the same artefact. Status stays where it is.

### 2026-11-06 non-implementer verify-desk run on merged main 8f5bb307 — admitted container witness (17 of 20 rows green; rows 18, 19 and 20 not settled; no acceptance obligation broken)

This run re-verifies the brief at a newer source, 8f5bb307de31c64b7c96e38d631926fec8c69211, with statusgen v1.0.75 (verifier model claude-opus-5-5, tier strong). The earlier runs stay as dated history.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row. Every witnessed row therefore ran inside a closed admission bracket: `statusgen verifyrun --open-bracket` on the host, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container from the release verify-runner image named on each Container-Image line (statusgen v1.0.75, linux/arm64 native), then `statusgen verifyrun --close-bracket` on the host, run from inside the home.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for both Admission-Bracket lines below.
- The container saw the detached home at the source commit, with the repository's git directory mounted read-only. The environment set GOPROXY=off, GOTOOLCHAIN=local and KUBECONFIG=/dev/null, carried no forge secret, and had a copy of the trust roster file (nothing else) in its HOME. GH_TOKEN was unset on the host throughout.
- Bracket 1 selected rows 1-10, 12-17, 19 and 20 with the home mounted read-only. Bracket 2 selected row 11 alone, with the home writable because the mutation harness edits files in place; the close step re-digested the home's tree unchanged (the same Tree-Digest in both brackets). Row 18 was left out by both filters and is recorded below.

Bracket 1 witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:7ff810722ddc | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:7541cfb1fc72 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:308a1cfc993f | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:8ea915931eaf | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:52b85d671be7 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:11912baeb4d4 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:abaac5e0a538 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:59647bed5950 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:153f3986c225 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:6975aad95802 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:1a00d76b0a63 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:df09f64b1b69 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:adeb7a582852 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:cee7fc06673423aacdd6178185b8bf59b910a9e0528dc2d47cc6aa437ab30ed0
Container-Image: sha256:732786a33ebfa6dc1d80d396781df1f31c5331f67a8c0bd97518785f5a72b173
Verification-Attestation: medici-finance/assay#5609 run=4078c872dd76411bb49b58dd4eb95941cea26b9bd68079d8e604e93855e75297 source=8f5bb307de31c64b7c96e38d631926fec8c69211 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4078c872dd76411bb49b58dd4eb95941cea26b9bd68079d8e604e93855e75297 source=8f5bb307de31c64b7c96e38d631926fec8c69211 tree=sha256:cee7fc06673423aacdd6178185b8bf59b910a9e0528dc2d47cc6aa437ab30ed0 witness=sha256:97573f0020498412c62d835e5ebccb2e51bc4bd8d445cc1f7c7d5e597d5b358d opened=2026-11-06T17:19:17Z closed=2026-11-06T17:23:13Z before=receipt after=check-verifier

Bracket 2 (row 11) witness bytes, exactly as verifyrun wrote and closed them. A first row 11 bracket, opened 2026-11-06T17:23:21Z, wrote no witness: the row ran past verifyrun's default 10m per-row limit, the interrupted mutation harness left one mutant applied in tools/desk/internal/deskkit/decidedgate.go (medici-finance/assay#2641), and verifyrun refused to write a witness because the rows changed the mounted home. That one line was put back to the source bytes (`git status` clean, the same Tree-Digest re-attested at open), and this bracket re-ran row 11 with `--timeout 45m`. The row took about 9m41s.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:d5e096913dd7 | 2026-11-06 | assay-verifier-app[bot] @ 8f5bb307de31 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:cee7fc06673423aacdd6178185b8bf59b910a9e0528dc2d47cc6aa437ab30ed0
Container-Image: sha256:732786a33ebfa6dc1d80d396781df1f31c5331f67a8c0bd97518785f5a72b173
Verification-Attestation: medici-finance/assay#5609 run=4078c872dd76411bb49b58dd4eb95941cea26b9bd68079d8e604e93855e75297 source=8f5bb307de31c64b7c96e38d631926fec8c69211 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4078c872dd76411bb49b58dd4eb95941cea26b9bd68079d8e604e93855e75297 source=8f5bb307de31c64b7c96e38d631926fec8c69211 tree=sha256:cee7fc06673423aacdd6178185b8bf59b910a9e0528dc2d47cc6aa437ab30ed0 witness=sha256:e815b16d8c84936b6a5098f71bbeacbcc65cafb3fd1e5ed2a68d67860fa13d50 opened=2026-11-06T17:34:07Z closed=2026-11-06T17:44:09Z before=receipt after=check-verifier

Rows the witnesses do not settle:

- **Row 18** (2026-11-06): `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done`. Expected: four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s. Observed: not run. Both row filters left it out, because the four timings need live forge reads under App identity, outside the offline, network-off verifier envelope. A network-off container would only time failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 (open).

Row 19 is not settled. Its witness `pass` is not a lint pass:

- The command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores the cell `pass` whatever the lint printed. That lint gap is medici-finance/assay#1906 (open).
- A separately labelled supplemental re-run of the same command earns no row credit. It ran in the same image, with the home read-only and outside any bracket, at 2026-11-06T17:44Z. It printed `LINT: FAIL 2 problem(s)`, then `exit status 1`.
- Neither PROBLEM line names desk-tools/27. Both come from neighbour briefs, desk-tools/37 and desktools-v2/65, whose protected-table acceptance transitions need `--acceptance-forge`. The whole-board lint is red on main for neighbours, tracked in medici-finance/assay#4823 (open), so row 19 cannot be settled either way at this source.

Row 20 is not settled. It is not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is the same `; echo $?` scoring artefact (medici-finance/assay#1906).
- The same supplemental re-run shows what the command printed. The consumers verb reported that assay:assay:desk-tools:27 is not in the diff against 8f5bb307de31c64b7c96e38d631926fec8c69211, and that the brief's delivery could not be derived, because the committed Evidence has no Verification-Table marker naming the delivery. Then it printed `exit status 2`.
- The row's own Expect cell says exit 2 is reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281 (open).

Risk-bearing values, re-checked at 8f5bb307. The brief's risk metadata answers no to every question, and irreversible: no. No Verify row is risk-bearing, so no fail-first witness is owed.

- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:46, used as rootPoolLimit @ roots.go:52. It moved from lines 44 and 50 since the 2026-10-30 run; the value is unchanged. This is the pool width introduced here. It is a reversible operational knob, ranked last.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59 — pre-existing and reused unchanged. It is a reversible knob.
- The exact pin names. A wrong name yields a drift banner and no write, so they are reversible:
  - DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") @ tools/desk/internal/deskkit/desktoolspin.go:26 (unchanged)
  - deskToolsTarballSuffix = ".tar.gz" @ desktoolspin.go:71 (unchanged)
  - deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:863 (moved from line 855 since the 2026-10-30 run; the value is unchanged)
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34 — message text, reversible.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, head-stable] @ tools/desk/cmd/deskflip/flip.go:85-96 — every condition must hold for the flip, so the order only chooses which refusal fires first. mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input. Rows 9, 10 and 11 pass in the witnesses.
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of the tokens Go's flag package maps to ErrHelp, matched only as the sole token after a subcommand. A miss falls through to normal parsing and its audit row, which is the safe direction. Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 17 of 20 rows passed in the admitted witnesses, and no acceptance obligation failed. Row 18 was not run: its live forge timings need a network-on lane with App identity (medici-finance/assay#4119). Row 19 is not settled: the whole-board lint is red on main only for neighbour briefs desk-tools/37 and desktools-v2/65 (medici-finance/assay#4823), and its witness `pass` is the `; echo $?` artefact (medici-finance/assay#1906). Row 20 is the structural merged-tree case of medici-finance/assay#1281; its `fail` cell is the same artefact. Status stays where it is.
### 2026-11-10 non-implementer verify-desk run on merged main 612750a1 — admitted container witness (17 of 20 rows green; rows 18, 19 and 20 not settled; no acceptance obligation broken)

This run re-verifies the brief at a newer source, 612750a12406f19a96a83e6ea7687d794f772f9f, with statusgen v1.0.81 (verifier model claude-opus-5-5, tier strong). The earlier runs stay as dated history. Since the 2026-11-06 source, three commits touched the delivered paths: a new deskboard help test for another brief, a re-anchored visibility mutation, and a paged-read cap fix with its comments. None of them changes a risk literal listed below.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row. Every witnessed row therefore ran inside one closed admission bracket: `statusgen verifyrun --open-bracket` on the host with a fresh module cache, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container, then `statusgen verifyrun --close-bracket` on the host, run from inside the home.
- The image is the release verify-runner v1.0.81. It is pinned by its release index sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59 and runs natively as its linux/arm64 manifest, the Container-Image below.
- The container ran with a read-only root, every capability dropped, a non-root user, the fresh module cache (the Module-Cache below) mounted read-only, GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly and KUBECONFIG=/dev/null. It saw the detached home at the source commit, with the repository's git directory mounted read-only. It carried no forge secret, and its HOME held a copy of the trust roster file and nothing else. GH_TOKEN was unset on the host throughout.
- The bracket selected rows 1-17, 19 and 20, with `--timeout 45m` so the row 11 mutation harness could finish. The home was writable because that harness edits files in place. Every mutant was restored: `git status` in the home was clean after the run, and the close step re-digested the same Tree-Digest the open step recorded.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for the Admission-Bracket line below. Row 18 was left out by the row filter and is recorded below.

Witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:5fa2b0bab238 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:90dc3e16b01f | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:55e55add4951 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:ac4f5a04cfd9 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:1efb3f14ab5c | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:67e013717b13 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:6dec4a2405b7 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:aa5deba1a780 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:3a7ae0580ad1 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:2f5a06c9fe18 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:4c53541e062a | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:5a914f8f7cda | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:82fe83abf89b | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:350922861e01 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:41ac76c853fbb5b5feebd9b1f302de531d879080e9dafe10b086691751de6f74
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5991 run=3891875d9427a463288148c3b9d7d6faac5b593a87f6b74fb2ae22afed4aaddd source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3891875d9427a463288148c3b9d7d6faac5b593a87f6b74fb2ae22afed4aaddd source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:c7a561748dde135c539b4a55377bac14ff7183b0ee878190bafcc613398feea5 opened=2026-11-10T07:43:40Z closed=2026-11-10T08:03:02Z before=receipt after=check-verifier

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: excluded from the witness by its --rows filter because the four timings need live forge reads under App credentials, outside the offline, network-off verifier envelope. A network-off container would time only failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 (open) | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row 19 is not settled. Its witness `pass` is not a lint pass:

- The command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores the cell `pass` whatever the lint printed. That lint gap is medici-finance/assay#1906 (open).
- A separately labelled supplemental probe earns no row credit. It ran the same lint and consumers commands without the trailing echo, in the same image, network none, with the home read-only and outside any bracket, at 2026-11-10T08:03Z. The lint printed `LINT: FAIL 3 problem(s)`, then `exit status 1`.
- None of the three PROBLEM lines names desk-tools/27. All three come from neighbour briefs, desk-tools/37, desktools-v2/65 and forge-neutral/54, whose protected-table acceptance transitions need `--acceptance-forge`. The whole-board lint is red on main for neighbours, tracked in medici-finance/assay#4823 (open), so row 19 cannot be settled either way at this source.

Row 20 is not settled. It is not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is the same `; echo $?` scoring artefact (medici-finance/assay#1906).
- The same supplemental probe shows what the command printed. The consumers verb reported COULD-NOT-CHECK: assay:assay:desk-tools:27 is not in the diff against the source commit, and the brief's delivery could not be derived, because the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved. Then it printed `exit status 2`.
- The row's own Expect cell says exit 2 is reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281 (open).

Risk-bearing values, re-checked at 612750a1. The brief's risk metadata answers no to every question, and irreversible: no. No Verify row is risk-bearing, so no fail-first witness is owed. Every literal sits at the same line as in the 2026-11-06 run.

- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:46, used as rootPoolLimit @ roots.go:52. This is the pool width introduced here. It is a reversible operational knob, ranked last.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59 — pre-existing and reused unchanged. It is a reversible knob.
- The exact pin names. A wrong name yields a drift banner and no write, so they are reversible:
  - DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") @ tools/desk/internal/deskkit/desktoolspin.go:26
  - deskToolsTarballSuffix = ".tar.gz" @ desktoolspin.go:71
  - deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:863
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34 — message text, reversible.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, head-stable] @ tools/desk/cmd/deskflip/flip.go:85-96 — every condition must hold for the flip, so the order only chooses which refusal fires first. mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input. Rows 9, 10 and 11 pass in the witness.
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of the tokens Go's flag package maps to ErrHelp, matched only as the sole token after a subcommand. A miss falls through to normal parsing and its audit row, which is the safe direction. Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 17 of 20 rows passed in the admitted witness, and no acceptance obligation failed. Row 18 was not run: its live forge timings need a network-on lane with App identity (medici-finance/assay#4119). Row 19 is not settled: the whole-board lint is red on main only for neighbour briefs desk-tools/37, desktools-v2/65 and forge-neutral/54 (medici-finance/assay#4823), and its witness `pass` is the `; echo $?` artefact (medici-finance/assay#1906). Row 20 is the structural merged-tree case of medici-finance/assay#1281; its `fail` cell is the same artefact. Status stays where it is.
Correction to the 2026-11-10 run above. This is prose only and adds no new verdict. The 2026-11-10 BLOCKED verdict stands as written.

That run said three commits touched the delivered paths since the 2026-11-06 source. That count is wrong, and the sentence is withdrawn. The paths in question are the brief's `files:` list plus the whole deskboard package. `git log --no-merges 8f5bb307de31..612750a12406` over those paths lists five commits:

- 4d1e55cd2b8f1ba2390df471d30d762987403706: the deskboard paged-read cap comments in board.go, plus a review-queue bridge test.
- db9e2715cf9d4d7c3307996294941c431b70b415: re-anchors the deskboard visibility mutation to the paged read.
- 1ab6288650e8f59ae5c81961c07cff64455633b2: a new deskboard help/version no-discovery test for another brief.
- 4fd8de15a1148d7a17c7a72b5f1146c46abaf53d: a note in the desk tools README on `deskevidence --dry-run` with `--outcome-record`. The rest of that commit is under the deskevidence command, which this brief does not deliver. The earlier sentence did not name this commit.
- 99f9a1e82889ffea54fbca2c56a5d9a3fbad6c8d: deskwt test-only changes to prune_test.go, prunesingleton_test.go and prune-mutations.json. The earlier sentence did not name this commit either.

No risk literal changed. Neither of the two added commits touches a file that holds one of the risk-bearing values listed in the 2026-11-10 run. Every one of those literals was read at 612750a1 and sits at the same line as in the 2026-11-06 run. Both RISK-VALUE lines stand unchanged.
### 2026-11-13 non-implementer verify-desk run on merged main 9338d440 — admitted container witness (17 of 20 rows green; rows 18, 19 and 20 not settled; no acceptance obligation broken)

This run re-verifies the brief at a newer source, 9338d440c419f4aee3d238d92ec26bbeef904e1a, with statusgen v1.0.83 (verifier model claude-opus-5-5, tier strong). The earlier runs stay as dated history. Since the 2026-11-10 source, `git log --no-merges 612750a12406..9338d440c419` over the brief's `files:` list plus the whole deskboard package lists 35 commits. Most change deskwt, desktoken, deskpr, deskpost, other desk verbs or the desk tools README for other briefs. Four of them change `tools/desk/cmd/deskflip/flip.go`: 505cd350c (checks-green names each blocking check), fbb289546 (checks-green holds on an unconcluded check suite), c8fcc2c94 (revert a ready flip the forge reports BLOCKED or DIRTY) and 5e4c27ba1 (a new not-reverted condition). 505cd350c also edits the deskflip mutation spec. One, aa41018d7, is the only commit in the deskboard package; it changes deskboard's policy-hold reporting. None of the 35 touches roots.go, sweep.go, desktoolspin.go, deskboard's main.go, offlinecheck.go or helprequest.go.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row. Every witnessed row therefore ran inside one closed admission bracket: `statusgen verifyrun --open-bracket` on the host with a fresh module cache, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container, then `statusgen verifyrun --close-bracket` on the host, run from inside the home.
- The image is the release verify-runner v1.0.83, pinned by digest sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4, the Container-Image below.
- The container ran with a read-only root, every capability dropped, a non-root user, the fresh module cache (the Module-Cache below) mounted read-only, GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly and KUBECONFIG=/dev/null. It saw the detached home at the source commit, with the repository's git directory mounted read-only. It carried no forge secret, and its HOME held a copy of the trust roster file and nothing else.
- The bracket selected rows 1-17, 19 and 20, with `--timeout 45m` so the row 11 mutation harness could finish. The home was writable because that harness edits files in place. Every mutant was restored: `git status` in the home was clean after the run, and the close step re-digested the same Tree-Digest the open step recorded.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for the Admission-Bracket line below. Row 18 was left out by the row filter and is recorded below.

Witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:e3e125eb0157 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:3312d7a25fad | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:2e8440c75735 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:32841ef4558c | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:b81a23578e7f | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:ec2f509a3c13 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:88605bb00e48 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:73d1f88b6f9f | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:e0c91eecfff9 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:9381138be2c8 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:6f1b0094483f | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:48af24ef31d7 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:9c53024b6562 | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:47170ff4afec | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:ae1c9ebff193665e75f27f2f0e0af995630f9f9a719bee5ae5cf0a7277033253
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6334 run=4a8061710ef886f2d176367d80943917948361e0443dcb0e9e044bbd71e7e455 source=9338d440c419f4aee3d238d92ec26bbeef904e1a brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4a8061710ef886f2d176367d80943917948361e0443dcb0e9e044bbd71e7e455 source=9338d440c419f4aee3d238d92ec26bbeef904e1a tree=sha256:ae1c9ebff193665e75f27f2f0e0af995630f9f9a719bee5ae5cf0a7277033253 witness=sha256:35b87e767c5ea1516636d6f6747c82713398c2c6e59468396f9b21f7aef52aa2 opened=2026-11-13T00:29:27Z closed=2026-11-13T00:52:59Z before=receipt after=check-verifier

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: excluded from the witness by its --rows filter because the four timings need live forge reads under App credentials, outside the offline, network-off verifier envelope. A network-off container would time only failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 (open) | 2026-11-13 | assay-verifier-app[bot] @ 9338d440c419 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row 19 is not settled. Its witness `pass` is not a lint pass:

- The command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores the cell `pass` whatever the lint printed. That lint gap is medici-finance/assay#1906 (open).
- A separately labelled supplemental probe earns no row credit. It ran the same lint and consumers commands without the trailing echo, in the same image, network none, with the home read-only and outside any bracket, at 2026-11-13T00:53Z. The lint printed `LINT: FAIL 3 problem(s)`, then `exit status 1`.
- None of the three PROBLEM lines names desk-tools/27. All three come from the same neighbour briefs as the 2026-11-10 run, desk-tools/37, desktools-v2/65 and forge-neutral/54. Each reads `protected table: acceptance transition: could-not-check repository authority: injected Git configuration is unsupported`. The probe container passes a `safe.directory` setting through the environment so git will read the bind-mounted repository, and statusgen v1.0.83 declines to check repository authority under injected Git configuration. That wording differs from the 2026-11-10 probe, but the outcome is the same: the whole-board lint is red on main only for neighbours, tracked in medici-finance/assay#4823 (open), so row 19 cannot be settled either way at this source.

Row 20 is not settled. It is not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is the same `; echo $?` scoring artefact (medici-finance/assay#1906).
- The same supplemental probe shows what the command printed. The consumers verb reported COULD-NOT-CHECK: assay:assay:desk-tools:27 is not in the diff against the source commit, and the brief's delivery could not be derived, because the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved. Then it printed `exit status 2`.
- The row's own Expect cell says exit 2 is reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281 (open).

Row 9's Expect text is out of date, which is check-definition drift and not a failure. It says `flipConditions` has ten entries. At this source it has eleven: 5e4c27ba1 added not-reverted directly before head-stable, and `TestConditionListIsTheDocumentedContract` was edited deliberately to pin all eleven, with the reason (medici-finance/assay#6253 review F2) recorded on the test. The nine conditions this brief ordered keep their relative order, head-stable stays last, and row 9 passes in the witness.

Risk-bearing values, re-checked at 9338d440. The brief's risk metadata answers no to every question, and irreversible: no. No Verify row is risk-bearing, so no fail-first witness is owed. Every literal except `flipConditions` sits at the same line as in the 2026-11-10 run; no commit since that source touches the files that hold them.

- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:46, used as rootPoolLimit @ roots.go:52. This is the pool width introduced here. It is a reversible operational knob, ranked last.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59 — pre-existing and reused unchanged. It is a reversible knob.
- The exact pin names. A wrong name yields a drift banner and no write, so they are reversible:
  - DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") @ tools/desk/internal/deskkit/desktoolspin.go:26
  - deskToolsTarballSuffix = ".tar.gz" @ desktoolspin.go:71
  - deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:863
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34 — message text, reversible.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, not-reverted, head-stable] @ tools/desk/cmd/deskflip/flip.go:92-104 — every condition must hold for the flip, so the order only chooses which refusal fires first. mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input. The added not-reverted condition reads the PR's comments at the head pr-open-draft already resolved. It can only stop the flip (as could-not-check) and never admits anything, and it sits before head-stable, which stays the final re-read. Rows 9, 10 and 11 pass in the witness.
RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54 — a strict subset of the tokens Go's flag package maps to ErrHelp, matched only as the sole token after a subcommand. A miss falls through to normal parsing and its audit row, which is the safe direction. Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 17 of 20 rows passed in the admitted witness, and no acceptance obligation failed. Row 18 was not run: its live forge timings need a network-on lane with App identity (medici-finance/assay#4119). Row 19 is not settled: the whole-board lint is red on main only for neighbour briefs desk-tools/37, desktools-v2/65 and forge-neutral/54 (medici-finance/assay#4823), and its witness `pass` is the `; echo $?` artefact (medici-finance/assay#1906). Row 20 is the structural merged-tree case of medici-finance/assay#1281; its `fail` cell is the same artefact. Status stays where it is.

### 2026-11-19 non-implementer verify-desk run on merged main 44a02f3d — admitted container witness (17 of 20 rows green; rows 18, 19 and 20 not settled; no acceptance obligation broken)

This run re-verifies the brief at a newer source, 44a02f3dc7ab850eec2143981f060769ca9b492c, with statusgen v1.0.88 (verifier model claude-opus-5-5, tier strong). The earlier runs stay as dated history. Since the 2026-11-13 source 9338d440, 15 non-merge commits change the deskboard or deskflip packages. Two are desk-tools/48 (96810e71a, e44143b11: landing capacity in the throughput view). Two more change deskboard reads (f89e33981 batches stalled draft comment reads; 429785860 shares zero-CI observations). c24f37ea0 restores a deskboard mutation anchor. The rest change deskflip's ready backstop, BLOCKED handling, HEARTBEAT lease renewal, URL userinfo redaction and help text. None changes the flipConditions list, roots.go, sweep.go, desktoolspin.go, offlinecheck.go or helprequest.go.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row, so every witnessed row ran inside one closed admission bracket. The bracket was `statusgen verifyrun --open-bracket` on the host with a fresh module cache, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container, then `statusgen verifyrun --close-bracket` on the host. Every step ran from inside the home.
- The image is the release verify-runner v1.0.88, pinned by its index digest sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc (the Container-Image below).
- The container ran with:
  - a read-only root;
  - every capability dropped, with no-new-privileges;
  - a non-root user;
  - the fresh module cache (the Module-Cache below) mounted read-only;
  - GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly and KUBECONFIG=/dev/null.
- The container saw the detached home at the source commit, with the repository's git directory mounted read-only. It carried no forge secret. The trust roster reached it only as the bracket's read-only roster copy.
- The bracket selected rows 1-17, 19 and 20, with `--timeout 45m` so the row 11 mutation harness could finish. The home was writable because that harness edits files in place.
- Every mutant was restored. `git status` in the home was clean after the run, and the close step re-digested the same Tree-Digest that the open step recorded.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for the Admission-Bracket line below. The row filter left row 18 out; it is recorded below.

Witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:e3e125eb0157 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:0c26f0e6f91d | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:3fcad662ef15 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:843ad7695cbf | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:1efb3f14ab5c | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:eb80f702b523 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:a4927615a907 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:50a98147f85b | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:ed2557e118d8 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:c55cbd0090dc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:4c53541e062a | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:5a914f8f7cda | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:69ceff406871 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:fa8ca12ba755 | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:eaacf725b2f3d1ebdc71c4d0e9450a8495567b4b004086ad057e724d82cb6c52
Container-Image: sha256:dd758003b77fc718ec5b9b3e3a34529a422eb87316a605207bdad2560ca169bc
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7159 run=b775a7c4fe1b5358061fc47d5da9c1a74632651e3ab058f614df0cd88ee4ba09 source=44a02f3dc7ab850eec2143981f060769ca9b492c brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b775a7c4fe1b5358061fc47d5da9c1a74632651e3ab058f614df0cd88ee4ba09 source=44a02f3dc7ab850eec2143981f060769ca9b492c tree=sha256:eaacf725b2f3d1ebdc71c4d0e9450a8495567b4b004086ad057e724d82cb6c52 witness=sha256:3e0a2eabf1c6ce53f5f13e024dcd0845f29a4fcf60655942bfae205a0f9d434f opened=2026-11-19T05:24:00Z closed=2026-11-19T05:42:50Z before=receipt after=check-verifier

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: the --rows filter kept this row out of the witness. The four timings need live forge reads under App credentials, which the offline, network-off verifier envelope does not allow. A network-off container would only time failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 (open) | 2026-11-19 | assay-verifier-app[bot] @ 44a02f3dc7ab (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row 19 is not settled. Its witness `pass` is not a lint pass:

- The command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores the cell `pass` whatever the lint printed. medici-finance/assay#1906 (open) tracks that gap in the lint.
- A supplemental probe, labelled separately, earns no row credit. It ran the same lint and consumers commands without the trailing echo. It used the same image with network none and the home read-only, outside any bracket, after the bracket closed, at 2026-11-19T05:43Z. Its HOME held a user-owned copy of the roster. Two earlier probe tries were discarded: they placed the roster where statusgen does not read it, or in a root-owned directory, and statusgen refused the configuration.
- The lint printed `LINT: FAIL 112 problem(s)`, then `exit status 1`. No PROBLEM line names desk-tools/27.
- Three of the 112 come from the same neighbour briefs as in earlier runs: desk-tools/37, desktools-v2/65 and forge-neutral/54. Each reads `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, as tracked in medici-finance/assay#4823 (open).
- The other 109 are new against the 2026-11-13 probe. Each is a `[verify-obligation]` line that says a neighbour brief changed a check-shaped control but declares no `+mutation` row. They span about twenty streams; the largest counts are statusgen, desk-tools, desk-supervision and forge-gitlab.
- The obligation-derivation code did not change since 9338d440. The 109 may therefore come from this container's history read path rather than from main itself; this run cannot tell which. Either way, the whole-board lint is red at this source only for neighbour briefs, so row 19 cannot be settled.

Row 20 is not settled, and it is not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is the same `; echo $?` scoring artefact (medici-finance/assay#1906).
- The supplemental probe shows what the command printed. The consumers verb reported COULD-NOT-CHECK: assay:assay:desk-tools:27 is not in the diff against the source commit, and the brief's delivery could not be derived, because the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved. It then printed `exit status 2`.
- The row's own Expect cell says exit 2 is reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281 (open).

Row 9's Expect text is out of date. This is check-definition drift, not a failure.

- The Expect text says `flipConditions` has ten entries. At this source it still has eleven, because not-reverted sits directly before head-stable.
- `TestConditionListIsTheDocumentedContract` deliberately pins all eleven (medici-finance/assay#6253 review F2).
- The nine conditions this brief ordered keep their relative order, head-stable stays last, and row 9 passes in the witness.

Risk-bearing values, re-checked at 44a02f3d. The brief's risk metadata answers no to every question, including irreversible: no. No Verify row is risk-bearing, so no fail-first witness is owed.

ENUMERATE, with each literal at the same line as in the 2026-11-13 run:

- `flipConditions` @ tools/desk/cmd/deskflip/flip.go:92-104.
- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:46, used as rootPoolLimit @ roots.go:52.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59.
- DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") @ tools/desk/internal/deskkit/desktoolspin.go:26.
- deskToolsTarballSuffix = ".tar.gz" @ desktoolspin.go:71.
- deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:863.
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34.
- The help tokens @ tools/desk/internal/deskkit/helprequest.go:52-54.

RANK. The gate order and the help tokens rank first, because each guards an outward act or an audit row. The pin names and the hint text come next: a wrong value gives a drift banner or a weaker message, and nothing is written. The two pool widths rank last, as reversible operational knobs.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, security-verdict, not-reverted, head-stable] @ tools/desk/cmd/deskflip/flip.go:92-104.
- The flip needs every condition to hold, so the order only chooses which refusal fires first.
- mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input.
- The commits since 9338d440 change what happens after a flip (the backstop, BLOCKED handling, lease renewal and redaction). They do not change this list or its order.
- Rows 9, 10 and 11 pass in the witness.

RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54.
- They are a strict subset of the tokens Go's flag package maps to ErrHelp, and they match only as the sole token after a subcommand.
- A miss falls through to normal parsing and its audit row, which is the safe direction.
- Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 17 of 20 rows passed in the admitted witness, and no acceptance obligation failed.
- Row 18 was not run, because its live forge timings need a network-on lane with App identity (medici-finance/assay#4119).
- Row 19 is not settled, and its witness `pass` is the `; echo $?` artefact (medici-finance/assay#1906). The whole-board lint is red only for neighbour briefs: three from medici-finance/assay#4823, plus 109 new verify-obligation lines, none of which names this brief.
- Row 20 is the structural merged-tree case of medici-finance/assay#1281, and its `fail` cell is the same artefact.

Status stays where it is.

### 2026-11-24 non-implementer verify-desk run on merged main 4c4ac6e5 — admitted container witness (17 of 20 rows green; rows 18, 19 and 20 not settled; no acceptance obligation broken)

This run re-verifies the brief at a newer source, 4c4ac6e5d650ff91ea809e92c4df602e5565ea75, with statusgen v1.0.92 (verifier model claude-opus-5-5, tier strong). The earlier runs stay as dated history. Since the 2026-11-19 source 44a02f3d, 20 non-merge commits change the deskboard or deskflip packages. Three add the authoring-stamp ready condition to deskflip (69594dc878, cbb38ee3b7, 3b71e330a2, medici-finance/assay#6855). 88a5e5f00d and 16b18af6a9 hold FLIP/MERGE-NOW while a desk-decided declaration hold stands. c45f0078a6 adds the milestones verb. 7eaa8ff3b5 and c97c9ab3e0 change GitLab edit reads. The rest classify observed CI results, bound the shepherd review read, wake the PR monitor, refuse an already-reverted head in deskpost ready, or repair go-lint findings. roots.go, sweep.go, desktoolspin.go, offlinecheck.go and helprequest.go are unchanged since 44a02f3d.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row, so every witnessed row ran inside one closed admission bracket. The bracket was `statusgen verifyrun --open-bracket` on the host with a fresh module cache, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container, then `statusgen verifyrun --close-bracket` on the host. Every step ran from inside the home.
- The image is the release verify-runner v1.0.92, pinned by its index digest sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380 (the Container-Image below).
- The container ran with:
  - a read-only root;
  - every capability dropped, with no-new-privileges;
  - a non-root user;
  - the fresh module cache (the Module-Cache below) mounted read-only;
  - an exec-enabled tmpfs at /tmp;
  - GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly and KUBECONFIG=/dev/null.
- The container saw the detached home at the source commit, with the repository's git directory mounted read-only. It carried no forge secret. The trust roster reached it only as the bracket's read-only roster copy.
- The bracket selected rows 1-17, 19 and 20, with `--timeout 45m` so the row 11 mutation harness could finish. The home was writable because that harness edits files in place.
- Every mutant was restored. `git status` in the home was clean after the run, and the close step re-digested the same Tree-Digest that the open step recorded.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for the Admission-Bracket line below. The row filter left row 18 out; it is recorded below.

Witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:5fa2b0bab238 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:a7b0d7ecf572 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:ead8ee814d7f | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:57acad9d2621 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:b81a23578e7f | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:b762683f4ae8 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:a0ae913d2aa4 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:4e084bde0ccb | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:73cfe151107d | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:68bfd012be83 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:6f1b0094483f | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:19005e4bb235 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:8ba6f8eeae75 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:1b917707bd26 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:6153fc9ee484c2e05f59ebb03f39c3831eaaacf83dac67d356a7b679c5472efd
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7597 run=a7fc4293b39598c1e4dddaa99a872108a41bfe31e655ed1fe8c1f6ef8deed52d source=4c4ac6e5d650ff91ea809e92c4df602e5565ea75 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a7fc4293b39598c1e4dddaa99a872108a41bfe31e655ed1fe8c1f6ef8deed52d source=4c4ac6e5d650ff91ea809e92c4df602e5565ea75 tree=sha256:6153fc9ee484c2e05f59ebb03f39c3831eaaacf83dac67d356a7b679c5472efd witness=sha256:337c745b3b3b1250117902b8a6bd885804dc405c0609f9a69cae4483f6285a6f opened=2026-11-24T18:33:55Z closed=2026-11-24T19:13:49Z before=receipt after=check-verifier

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: the --rows filter kept this row out of the witness. The four timings need live forge reads under App credentials, which the offline, network-off verifier envelope does not allow. A network-off container would only time failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 | 2026-11-24 | assay-verifier-app[bot] @ 4c4ac6e5d650 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Row 19 is not settled. Its witness `pass` is not a lint pass:

- The command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores the cell `pass` whatever the lint printed. medici-finance/assay#1906 tracks that gap in the lint.
- A supplemental probe, labelled separately, earns no row credit. It ran the same lint and consumers commands without the trailing echo, from a statusgen built inside the container at the source commit. It used the same image with network none and the home read-only, outside any bracket, after the bracket closed (2026-11-24T19:13:53Z to 19:15:39Z). Its HOME contained a user-owned copy of the roster.
- The lint printed `LINT: FAIL 3 problem(s)` and exited 1. No PROBLEM line names desk-tools/27.
- The three come from the same neighbour briefs as in earlier runs: desk-tools/37, desktools-v2/65 and forge-neutral/54. Each reads `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, as tracked in medici-finance/assay#4823. The probe ran the lint without `--acceptance-forge`, as the row's command does.
- The 109 `[verify-obligation]` problems the 2026-11-19 probe printed do not appear at this source.
- The lint printed one NOTICE that names this brief: `[risk-files-crossread]` says the brief answers all four risk questions no while it declares tools/desk/cmd/deskboard/board.go, which matches the security-path trigger tools/desk/cmd/deskboard/. A NOTICE does not fail the lint. It questions the risk answers, not the deliverable; the Review section below records the model gate and why.
- The whole-board lint is red at this source only for neighbour briefs, so row 19 cannot be settled.

Row 20 is not settled, and it is not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is the same `; echo $?` scoring artefact (medici-finance/assay#1906).
- The supplemental probe shows what the command printed. The consumers verb reported COULD-NOT-CHECK: assay:assay:desk-tools:27 is not in the diff against the source commit, and the delivery could not be derived. The committed Evidence has no Verification-Table marker naming the delivery, and three first-parent commits name `Brief: desk-tools/27` (a4700d2bb73a, ea99e24abe00, 061cf3ea336a), so the instrument does not choose between them. No routing claim was corroborated and none was disproved. It exited 2.
- The row's own Expect cell says exit 2 is reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281.

Row 9's Expect text is out of date. This is check-definition drift, not a failure.

- The Expect text says `flipConditions` has ten entries. At this source it has twelve: not-reverted sits directly before head-stable, and authoring-stamp (medici-finance/assay#6855) sits directly after model-floor.
- `TestConditionListIsTheDocumentedContract` deliberately pins all twelve, with the reason for each addition.
- The nine conditions this brief ordered keep their relative order, head-stable stays last, and row 9 passes in the witness.

Risk-bearing values, re-checked at 4c4ac6e5. The brief's risk metadata answers no to every question, including irreversible: no. No Verify row is risk-bearing, so no fail-first witness is owed.

ENUMERATE:

- `flipConditions` @ tools/desk/cmd/deskflip/flip.go:101-114 (was :92-104).
- rootConcurrency = 4 @ tools/desk/cmd/deskboard/roots.go:46, used as rootPoolLimit @ roots.go:52.
- sweepConcurrency = 6 @ tools/desk/cmd/deskboard/sweep.go:59.
- DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") @ tools/desk/internal/deskkit/desktoolspin.go:26.
- deskToolsTarballSuffix = ".tar.gz" @ desktoolspin.go:71.
- deskPlatform = runtime.GOOS + "-" + runtime.GOARCH @ tools/desk/cmd/deskboard/main.go:895 (was :863).
- offlineHintTemplate @ tools/desk/internal/deskkit/offlinecheck.go:34.
- The help tokens @ tools/desk/internal/deskkit/helprequest.go:52-54.

RANK. The gate order and the help tokens rank first, because each guards an outward act or an audit row. The pin names and the hint text come next: a wrong value gives a drift banner or a weaker message, and nothing is written. The two pool widths rank last, as reversible operational knobs.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, authoring-stamp, security-verdict, not-reverted, head-stable] @ tools/desk/cmd/deskflip/flip.go:101-114.
- The flip needs every condition to hold, so the order only chooses which refusal fires first.
- mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input.
- authoring-stamp sits after model-floor, whose label timeline it shares; head-stable stays last.
- Rows 9, 10 and 11 pass in the witness.

RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54.
- They are a strict subset of the tokens Go's flag package maps to ErrHelp, and they match only as the sole token after a subcommand.
- A miss falls through to normal parsing and its audit row, which is the safe direction.
- Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 17 of 20 rows passed in the admitted witness, and no acceptance obligation failed.
- Row 18 was not run, because its live forge timings need a network-on lane with App identity (medici-finance/assay#4119).
- Row 19 is not settled, and its witness `pass` is the `; echo $?` artefact (medici-finance/assay#1906). The whole-board lint is red only for the three neighbour briefs of medici-finance/assay#4823, none of which is this brief.
- Row 20 is the structural merged-tree case of medici-finance/assay#1281, and its `fail` cell is the same artefact.

Status stays where it is.

### 2026-12-05 non-implementer verify-desk run on merged main 9354d68a — admitted container witness (15 of 20 rows green; rows 11 and 12 red only in the bracket's git environment; rows 18, 19 and 20 not settled)

This run re-verifies the brief at a newer source, 9354d68a5d0cb8e26811f9d399d1569fce5c2370, with statusgen v1.0.98 (verifier model claude-opus-5-5, tier strong). The earlier runs stay as dated history. Since the 2026-11-24 source 4c4ac6e5, six non-merge commits change the deskboard or deskflip packages: cd1dea70fc, da9f2fdd66, fc7cb6c476 (the pr-review-desk role renamed to review-desk), 85a3c8089c (mutation entries for the medici-finance/assay#7096 latch guards), 001fe37fa2 and ec062a0560 (clearing the re-flip latch). Of the files this brief's risk values live in, only the deskflip flip source changed; the roots, sweep, pin, offline-check and help-request sources are unchanged since 4c4ac6e5.

How it ran:

- The host is darwin, where verifyrun cannot sandbox a check:ci row, so every witnessed row ran inside one closed admission bracket. The bracket was `statusgen verifyrun --open-bracket` on the host with a fresh module cache, a roster copy and a git-history copy, then `statusgen verifyrun --sandbox=container-netns` in a `--network none` container, then `statusgen verifyrun --close-bracket` on the host. Every step ran from inside the home.
- The image is the release verify-runner v1.0.98, pinned by its index digest sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503 (the Container-Image below).
- The container ran with:
  - a read-only root;
  - every capability dropped, with no-new-privileges;
  - a non-root user;
  - the fresh module cache (the Module-Cache below) mounted read-only;
  - an exec-enabled tmpfs at /tmp, with HOME and GOCACHE on it (medici-finance/assay#8422);
  - GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly and KUBECONFIG=/dev/null.
- The container saw the detached home at the source commit, with the bracket's git-history copy mounted read-only in place of the worktree's git directory. It carried no forge secret. The trust roster reached it only as the bracket's read-only roster copy.
- The bracket selected rows 1-17, 19 and 20, with `--timeout 45m` so the row 11 mutation harness could finish, and with `--fail-first --delivering-commit ea99e24abe001f24b9b3c7ffe6dc4934a0c088ba`. The home was writable because that harness edits files in place.
- Every mutant was restored. `git status` in the home was clean after the run, and the close step re-digested the same Tree-Digest that the open step recorded.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` for the Admission-Bracket line below. The row filter left row 18 out; it is recorded below.

Witness bytes, exactly as verifyrun wrote and closed them:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:5fa2b0bab238 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:ed86f64ed1e7 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:3218fae0c89e | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:9b22e4368748 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=a864af265482 unproven · head=9354d68a5d0c |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:70a5f38010d1 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:75b9c7808799 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:a0ae913d2aa4 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | fail exit=1 sandbox=container-netns | sha256:ad0f77949acc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | fail exit=1 sandbox=container-netns | sha256:746710f1a524 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:e5b34b2e3270 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:d92b3e5e281f | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:82bcae2a2cdb | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:cbe67240b12e | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | fail exit=0 sandbox=container-netns | sha256:8318dc6d5b61 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Tree-Digest: sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8446 run=b1a86cb702cea25dbf4968a1b964b67df1a4cb0005dacb176cfe409d215664ac source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b1a86cb702cea25dbf4968a1b964b67df1a4cb0005dacb176cfe409d215664ac source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 tree=sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e witness=sha256:8f1ad7e1fdfc69c2ccf49a6476175b846fba576d42492da516cdfaedf29cee83 opened=2026-12-05T01:41:26Z closed=2026-12-05T02:00:57Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: the --rows filter kept this row out of the witness. The four timings need live forge reads under App credentials, which the offline, network-off verifier envelope does not allow. A network-off container would only time failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Fail-first base results. The base is a864af265482, the first parent of the delivering commit ea99e24abe00. Every row reads `base=- not-selected` except row 6, which reads `base=a864af265482 unproven`: the row could not run at the base, so it was never shown to fail there. Unproven is not red. The brief's risk answers are all no, so no fail-first witness is owed.

Rows 11 and 12 are red in the witness. The cause is the bracket's git-history copy, not the deliverable:

- Row 12 exits 1. Three deskboard tests fail: TestNonProbingVerbs_OmitMainHealth, TestDispatch_VerbInventory and TestDetectNonCommitResolution. Each one stops on `cannot resolve which forge serves example-org/...`. The tests take the forge from the checkout's origin remote, and the bracket's git-history copy carries no remote. This is the non-hermetic test class of medici-finance/assay#4322. The deskflip package is ok.
- Row 11 exits 1 for the same reason. The deskboard harness reports its baseline suite RED on pristine source, so it discards the run before any mutant is judged.
- A supplemental control, labelled separately, earns no row credit. It used the same image and envelope with network none, outside any bracket, after the bracket closed (2026-12-05T02:01Z to 02:27Z). It changed one thing: a copy of the git-history directory with an origin URL for the public repository added. With that remote, row 12 printed `ok` for both packages and exited 0. Both row 11 harnesses reported `Harness healthy: baseline GREEN, positive control CAUGHT.` and the chain exited 0. The home was clean afterwards.
- In that control, deskflip reported 38 caught, 0 NOT CAUGHT, and deskboard reported 37 caught, 1 NOT CAUGHT. Every mutation the row 11 Expect names was CAUGHT, including all six dt27 entries.
- The one survivor is the body-edit class entry `assume an edit after the CR instead of the edit time the sweep read`. Its old text now matches two lines in the board source, because a security-fail branch was added on 2026-10-31. muhar mutates the first match, and the guarding test only reaches the second. That is the open spec defect medici-finance/assay#6447. muhar still exits 0 with a survivor, as medici-finance/assay#4383 tracks.
- That entry guards the body-edit class, not this brief's deliverable. Row 11's Expect still says every mutation CAUGHT, so row 11 stays unsettled even after medici-finance/assay#4322 is fixed.

Row 19 is not settled. Its witness `pass` is not a lint pass:

- The command ends in `; echo $?`, so its shell always exits 0, and verifyrun scores the cell `pass` whatever the lint printed. medici-finance/assay#1906 tracks that gap.
- A second supplemental probe, also with no row credit, ran the lint and consumers commands without the trailing echo. It used a statusgen built inside the container at the source commit, the bracket's own git-history copy, the home read-only and network none (2026-12-05T02:28:03Z to 02:29:55Z). Its HOME contained a user-owned copy of the roster.
- The lint printed `LINT: FAIL 6 problem(s)` and exited 1. No PROBLEM line names desk-tools/27.
- All six problems are in neighbour briefs: agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. Each reads `protected table: acceptance transition: could-not-check repository authority: repository origin authority is unavailable: origin has no single fetch URL`. That is the same missing remote, hitting the acceptance check that medici-finance/assay#4823 tracks.
- The lint printed the same `[risk-files-crossread]` NOTICE for this brief as the 2026-11-24 run did. A NOTICE does not fail the lint, and the Review section below records the model gate.

Row 20 is not settled, and it is not a product failure:

- The witness marks row 20 `fail exit=0`. That cell is the same `; echo $?` scoring artefact (medici-finance/assay#1906).
- The second probe shows that the consumers verb printed COULD-NOT-CHECK and exited 2. assay:assay:desk-tools:27 is not in the diff against the source commit, and three first-parent commits name `Brief: desk-tools/27` (a4700d2bb73a, ea99e24abe00, 061cf3ea336a), so the delivery cannot be derived. No routing claim was corroborated and none was disproved.
- The row's own Expect cell says exit 2 is reported as itself and never as a pass. This is the structural merged-tree case of medici-finance/assay#1281.

Row 9's Expect text is out of date. This is check-definition drift, not a failure.

- The Expect text says `flipConditions` has ten entries. At this source it has twelve, as at 4c4ac6e5.
- `TestConditionListIsTheDocumentedContract` pins all twelve. The nine conditions this brief ordered keep their relative order, head-stable stays last, and row 9 passes in the witness.

Risk-bearing values, re-checked at 9354d68a. The brief's risk metadata answers no to every question, including irreversible: no. No Verify row is risk-bearing.

ENUMERATE:

- `flipConditions` in the deskflip flip source, lines 101-114.
- rootConcurrency = 4 in the deskboard roots source, line 46, used as rootPoolLimit at line 52.
- sweepConcurrency = 6 in the deskboard sweep source, line 59.
- DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") in the deskkit pin source, line 26.
- deskToolsTarballSuffix = ".tar.gz" in the deskkit pin source, line 71.
- deskPlatform = runtime.GOOS + "-" + runtime.GOARCH in the deskboard main source, line 895.
- offlineHintTemplate in the deskkit offline-check source, line 34.
- The help tokens in the deskkit help-request source, lines 52-54.

RANK. The gate order and the help tokens rank first, because each guards an outward act or an audit row. The pin names and the hint text come next: a wrong value gives a drift banner or a weaker message, and nothing is written. The two pool widths rank last, as reversible operational knobs.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, authoring-stamp, security-verdict, not-reverted, head-stable] @ tools/desk/cmd/deskflip/flip.go:101-114.
- The flip needs every condition to hold, so the order only chooses which refusal fires first.
- mergeable reads the PR document that pr-open-draft already fetched, so no condition comes before the read that supplies its input.
- head-stable stays last. Rows 9 and 10 pass in the witness. In the no-credit row 11 control, the deskflip harness caught every mutant, including the ordering ones.

RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54.
- They are a strict subset of the tokens Go's flag package maps to ErrHelp, and they match only as the sole token after a subcommand.
- A miss falls through to normal parsing and its audit row, which is the safe direction.
- Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 15 of 20 rows passed in the admitted witness (its sixteenth pass, row 19, is the echo artefact), and no acceptance obligation of this brief's deliverable failed.
- Rows 11 and 12 are red only because the bracket's git-history copy has no origin remote (medici-finance/assay#4322). In the no-credit control with a remote, row 12 passes. Row 11 still has one survivor there: the body-edit entry with the ambiguous anchor (medici-finance/assay#6447). That entry is outside this brief's deliverable, but it does not meet row 11's Expect.
- Row 18 was not run, because its live forge timings need a network-on lane with App identity (medici-finance/assay#4119).
- Row 19 is not settled, and its witness `pass` is the `; echo $?` artefact (medici-finance/assay#1906). The lint is red only for neighbour briefs, on the same missing remote.
- Row 20 is the structural merged-tree case of medici-finance/assay#1281, and its `fail` cell is the same artefact.

Status stays where it is.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:b3afd31bc6a1 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:60b5ec47371b | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:071d103dabdf | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:a1a332e8e57c | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:ea37cdee3e4e | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:cebd875440eb | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:88605bb00e48 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:469800cf6862 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:29a863e0bd1a | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:1ca7102e4c55 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:e2be1cfcdbda | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:4836ba2d3d6d | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:2c1ac70e378e | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | could-not-run exit=0 sandbox=container-netns — expect: names Exit 2 only in prose, not as a leading or marked exit clause, and nothing else in the Expect cell is decidable — the required exit is undecided; lead the cell with the exit the command must return, or quote a code the program under test returns and add an output assertion (#8389) | sha256:c794b3c78971 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:c86405f14682fddcec9ef84c4283ebf000140365719e30120c89b0d92e9f648d
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9258 run=934e1522fb626c14b52492f9809702cdbf66fa8840c7e00065a1bb9c8f087656 source=5e66e739c4529dd7bf911333ccdf8ea378fd5810 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=934e1522fb626c14b52492f9809702cdbf66fa8840c7e00065a1bb9c8f087656 source=5e66e739c4529dd7bf911333ccdf8ea378fd5810 tree=sha256:c86405f14682fddcec9ef84c4283ebf000140365719e30120c89b0d92e9f648d witness=sha256:8a9bcabd9e089988a5c29b2381a03817c58d787022716ded1b13aeae60371072 opened=2026-12-18T22:00:55Z closed=2026-12-18T23:04:31Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

### 2026-12-18 non-implementer verify-desk run on merged main 5e66e739 — admitted container witness (18 of 20 rows pass; rows 18 and 20 could-not-run)

This run re-verifies the brief at source 5e66e739c4529dd7bf911333ccdf8ea378fd5810 with statusgen v1.0.104. The verifier model is claude-opus-5-5, tier strong, under attestation medici-finance/assay#9258. `deskdispatch --check-verifier` exited 0 before any row ran and again after this entry was written.

How it ran:

- The host is darwin, so every check:ci row ran inside one closed admission bracket on the pinned verify-runner image sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5 (the Container-Image line above). The image was started with pull never, network none and a read-only root. Every capability was dropped, no-new-privileges was set, and the container ran as the host user the open step printed.
- The open step took a new, empty module cache (the Module-Cache line above), a git-history copy and a roster copy. The container mounted all three read-only, exactly as the open step printed. HOME and GOCACHE were on an exec-enabled tmpfs at /tmp. GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly and KUBECONFIG=/dev/null were set.
- The bracket selected rows 1-17, 19 and 20. Row 18 was left out by that --rows filter and is recorded below.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1` for the Admission-Bracket line above. The close step re-digested the same Tree-Digest that the open step recorded, and `git status` in the home was clean afterwards.

Attempts. This is the second run of the table in this dispatch. Both runs are disclosed here.

- Attempt 1 (2026-12-18T21:01Z to 21:58Z, discarded, superseded) ran in an earlier bracket on the same tree digest, with `--timeout 45m`. Rows 1-10 finished. Row 11 hit the 45-minute limit while the deskboard mutation harness was still running. Killing the harness left one mutant in the deskboard board source, at line 1979: `|| deskkit.TrustedAuthor(p.Title)` had been appended to the trusted-author check. Row 12 then started against that mutated tree, so the verifier killed the container before any witness was written. No row of attempt 1 is used.
- The verifier restored that one file to the bytes of the source commit. `git status` then showed a clean home. `deskdispatch --check-verifier` exited 0 again with the same home digest, and the second open step recorded the same Tree-Digest as the first.
- Attempt 2 is the witness above. It is the one permitted rerun of a timed-out row with a longer limit: `--timeout 240m`. Row 11 finished inside it.

Grading. The witness grade binds every row it records (rule §37, medici-finance/assay#9230).

- Rows 1-17 and 19 pass in the witness: 18 passes.
- Row 20 is could-not-run in the witness. verifyrun read its Expect cell as naming exit 2 only in prose, so the required exit is undecided. This is a Verify-row amendment request for row 20, not a regrade. The command ends in `; echo $?`, so its shell always exits 0 whatever the consumers verb returned (medici-finance/assay#1906). On a fully merged tree that verb has no diff to take, which is the structural case of medici-finance/assay#1281.
- Row 18 is could-not-run, as recorded in the row below.
- Total: 18 pass, 0 fail, 2 could-not-run, out of 20 rows.

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: the --rows filter kept this row out of the witness. The four timings need live forge reads under App credentials, and the dispatch names no host lane for them. A network-off container would only time failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 | 2026-12-18 | assay-verifier-app[bot] @ 5e66e739c452 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Context for passing rows. None of this changes a grade.

- Row 11 passes on its exit status. muhar still exits 0 when a mutant survives (medici-finance/assay#4383), and the witness keeps only an output digest, so this run cannot show whether a mutant survived. At this source, the old text of the deskboard spec's body-edit entry (three tabs, then `BodyEditedAt: bodyEditedAt,`) is still a substring of two lines in the board source, at lines 925 and 930. The ambiguous-anchor defect medici-finance/assay#6447 is still open, so its known survivor may still be present. That entry guards the body-edit class, not this brief's deliverable.
- Row 12 passes in the bracket. The earlier no-origin red came from the deskboard tests resolving the forge from the checkout's origin remote. Since commit 2a830c0c0d those tests take the forge from fixtures (medici-finance/assay#9152, closed). The wider non-hermetic class, medici-finance/assay#4322, stays open.
- Row 19 passes on its exit status only. Its command ends in `; echo $?`, so the shell always exits 0 (medici-finance/assay#1906). The witness output digest, not the exit, carries the lint result.
- Row 9's Expect text is out of date. It says `flipConditions` has ten entries, but at this source it has fourteen, because hold-until (medici-finance/assay#8391) and lifecycle-preflight were added. `TestConditionListIsTheDocumentedContract` pins all fourteen. The nine conditions this brief ordered keep their relative order, head-stable stays last, and row 9 passes in the witness. This is check-definition drift, and an Expect amendment is requested.

Fail-first. The brief's risk metadata answers no to every question, so no fail-first witness is owed and none was taken.

Risk-bearing values, re-checked at 5e66e739. irreversible is no, and no Verify row is risk-bearing.

ENUMERATE:

- flipConditions in the deskflip flip source, lines 107-122. It has fourteen entries.
- rootConcurrency = 4 in the deskboard roots source, line 46, used as rootPoolLimit at line 52.
- sweepConcurrency = 6 in the deskboard sweep source, line 59.
- DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") in the deskkit pin source, line 26.
- deskToolsTarballSuffix = ".tar.gz" in the deskkit pin source, line 71.
- deskPlatform = runtime.GOOS + "-" + runtime.GOARCH in the deskboard main source, line 915.
- offlineHintTemplate in the deskkit offline-check source, line 34.
- The help tokens in the deskkit help-request source, lines 52-54.

RANK. The gate order and the help tokens rank first, because each guards an outward act or an audit row. The pin names and the hint text come next: a wrong value gives a drift banner or a weaker message, and nothing is written. The two pool widths rank last, as reversible operational knobs.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, hold-until, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, authoring-stamp, security-verdict, lifecycle-preflight, not-reverted, head-stable] @ tools/desk/cmd/deskflip/flip.go:107-122.
- The flip needs every condition to hold, so the order only chooses which refusal fires first.
- hold-until reads the description that pr-open-draft already returned, and mergeable reads the PR document that pr-open-draft fetched. No condition comes before the read that supplies its input.
- The two new conditions can only refuse; neither admits anything. head-stable stays last.
- Rows 9, 10 and 11 pass in the witness.

RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54.
- They are a strict subset of the tokens Go's flag package maps to ErrHelp, and they match only as the sole token after a subcommand.
- A miss falls through to normal parsing and its audit row, which is the safe direction.
- Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 18 of 20 rows passed in the admitted witness, 0 failed, and 2 could not run. No acceptance obligation failed.
- Row 18 could not run: its live forge timings need a network-on lane with App identity (medici-finance/assay#4119).
- Row 20 is could-not-run in the witness because its Expect cell leaves the required exit undecided. That is a Verify-row amendment request. Its `; echo $?` form is medici-finance/assay#1906, and the merged-tree case is medici-finance/assay#1281.

Status stays where it is.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go build ./... && go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledSweepNamesFailingRepo$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r2-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledSweepNamesFailingRepo' "${TMPDIR:-/tmp}/dt27-r2-1.out"` | pass exit=0 sandbox=container-netns | sha256:5fa2b0bab238 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPooledOutputMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r3-1.out" 2>&1 && grep -F -e '--- PASS: TestPooledOutputMatchesSerial' "${TMPDIR:-/tmp}/dt27-r3-1.out"` | pass exit=0 sandbox=container-netns | sha256:405881c2ae74 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestOutOfInstallationRepoIsCouldNotCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-1.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationRepoIsCouldNotCheck' "${TMPDIR:-/tmp}/dt27-r4-1.out" && go test ./cmd/deskboard/ -run '^TestOtherReadErrorsStillFailTheRunClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-2.out" 2>&1 && grep -F -e '--- PASS: TestOtherReadErrorsStillFailTheRunClosed' "${TMPDIR:-/tmp}/dt27-r4-2.out" && go test ./cmd/deskboard/ -run '^TestOutOfInstallationMatcherIsLive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-3.out" 2>&1 && grep -F -e '--- PASS: TestOutOfInstallationMatcherIsLive' "${TMPDIR:-/tmp}/dt27-r4-3.out" && go test ./cmd/deskboard/ -run '^TestPolicyDriftNeverFailsTheRun$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r4-4.out" 2>&1 && grep -F -e '--- PASS: TestPolicyDriftNeverFailsTheRun' "${TMPDIR:-/tmp}/dt27-r4-4.out"` | pass exit=0 sandbox=container-netns | sha256:acaee0246b67 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestPerRootPoolFailsClosed$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-1.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolFailsClosed' "${TMPDIR:-/tmp}/dt27-r5-1.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolMatchesSerial$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-2.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolMatchesSerial' "${TMPDIR:-/tmp}/dt27-r5-2.out" && go test ./cmd/deskboard/ -run '^TestPerRootPoolLowestIndexErr$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r5-3.out" 2>&1 && grep -F -e '--- PASS: TestPerRootPoolLowestIndexErr' "${TMPDIR:-/tmp}/dt27-r5-3.out"` | pass exit=0 sandbox=container-netns | sha256:ca81f78add66 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputResolvesOnce$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputResolvesOnce' "${TMPDIR:-/tmp}/dt27-r6-1.out" && go test ./cmd/deskboard/ -run '^TestRootProbesOnlyInResolver$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r6-2.out" 2>&1 && grep -F -e '--- PASS: TestRootProbesOnlyInResolver' "${TMPDIR:-/tmp}/dt27-r6-2.out"` | pass exit=0 sandbox=container-netns | sha256:843ad7695cbf | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestThroughputSharedRootFailureBlindsBothStages$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-1.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedRootFailureBlindsBothStages' "${TMPDIR:-/tmp}/dt27-r7-1.out" && go test ./cmd/deskboard/ -run '^TestThroughputSharedBlindCount$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-2.out" 2>&1 && grep -F -e '--- PASS: TestThroughputSharedBlindCount' "${TMPDIR:-/tmp}/dt27-r7-2.out" && go test ./cmd/deskboard/ -run '^TestThroughputActionsOnlyBlind$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r7-3.out" 2>&1 && grep -F -e '--- PASS: TestThroughputActionsOnlyBlind' "${TMPDIR:-/tmp}/dt27-r7-3.out"` | pass exit=0 sandbox=container-netns | sha256:70a5f38010d1 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./cmd/deskboard/ -run '^TestStalePinResolvesPerPlatformArtifact$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r8-1.out" 2>&1 && grep -F -e '--- PASS: TestStalePinResolvesPerPlatformArtifact' "${TMPDIR:-/tmp}/dt27-r8-1.out"` | pass exit=0 sandbox=container-netns | sha256:2a1501131b51 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestConditionListIsTheDocumentedContract$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r9-1.out" 2>&1 && grep -F -e '--- PASS: TestConditionListIsTheDocumentedContract' "${TMPDIR:-/tmp}/dt27-r9-1.out" && go test ./cmd/deskflip/ -count=1` | pass exit=0 sandbox=container-netns | sha256:bc17614e9c86 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestMergeableRefusalCostsOneForgeRead$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-1.out" 2>&1 && grep -F -e '--- PASS: TestMergeableRefusalCostsOneForgeRead' "${TMPDIR:-/tmp}/dt27-r10-1.out" && go test ./cmd/deskflip/ -run '^TestRollupIsReadOnceAcrossBothConsumers$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-2.out" 2>&1 && grep -F -e '--- PASS: TestRollupIsReadOnceAcrossBothConsumers' "${TMPDIR:-/tmp}/dt27-r10-2.out" && go test ./cmd/deskflip/ -run '^TestSharedRollupFailureKeepsEachConditionsOwnName$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r10-3.out" 2>&1 && grep -F -e '--- PASS: TestSharedRollupFailureKeepsEachConditionsOwnName' "${TMPDIR:-/tmp}/dt27-r10-3.out"` | pass exit=0 sandbox=container-netns | sha256:88605bb00e48 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 11 | `cd tools/desk && go run ./cmd/muhar -spec cmd/deskboard/mutations.json && go run ./cmd/muhar -spec cmd/deskflip/mutations.json` | pass exit=0 sandbox=container-netns | sha256:f1053c218a39 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 12 | `cd tools/desk && go test -timeout 300s ./cmd/deskboard/... ./cmd/deskflip/... -count=1` | pass exit=0 sandbox=container-netns | sha256:a16179424cd6 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 13 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestHelpOnlyHasNoFalsePositive$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r13-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpOnlyHasNoFalsePositive' "${TMPDIR:-/tmp}/dt27-r13-1.out"` | pass exit=0 sandbox=container-netns | sha256:2555e4d31979 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 14 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-1.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-1.out" && go test ./cmd/deskwt/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-2.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-2.out" && go test ./cmd/deskfile/ -run '^TestHelpWritesNoAuditRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-3.out" 2>&1 && grep -F -e '--- PASS: TestHelpWritesNoAuditRow' "${TMPDIR:-/tmp}/dt27-r14-3.out" && go test ./cmd/desktoken/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-4.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-4.out" && go test ./cmd/deskpost/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-5.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-5.out" && go test ./cmd/deskreply/ -run '^TestTierTwoHelpNoRow$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r14-6.out" 2>&1 && grep -F -e '--- PASS: TestTierTwoHelpNoRow' "${TMPDIR:-/tmp}/dt27-r14-6.out"` | pass exit=0 sandbox=container-netns | sha256:1019e134eaf8 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 15 | `cd tools/desk && go test ./cmd/deskpost/internal/bodycheck/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-1.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-1.out" && go test ./cmd/deskpr/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-2.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-2.out" && go test ./cmd/deskreply/ -run '^TestSchemaRefusalNamesTheOfflineCheck$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r15-3.out" 2>&1 && grep -F -e '--- PASS: TestSchemaRefusalNamesTheOfflineCheck' "${TMPDIR:-/tmp}/dt27-r15-3.out"` | pass exit=0 sandbox=container-netns | sha256:be72309e52a4 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 16 | `cd tools/desk && go test ./cmd/deskpr/ -run '^TestCheckIsOfflineAndGatesRatherThanPreviews$' -v -count=1 > "${TMPDIR:-/tmp}/dt27-r16-1.out" 2>&1 && grep -F -e '--- PASS: TestCheckIsOfflineAndGatesRatherThanPreviews' "${TMPDIR:-/tmp}/dt27-r16-1.out"` | pass exit=0 sandbox=container-netns | sha256:5a914f8f7cda | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 17 | `cd tools/desk && gofmt -l cmd/deskboard cmd/deskflip cmd/deskpost cmd/deskpr cmd/deskreply cmd/deskwt cmd/deskfile cmd/desktoken internal/deskkit > /tmp/dt27-fmt.out; test ! -s /tmp/dt27-fmt.out` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 19 | `cd statusgen && go run . --root .. --lint; echo $?` | pass exit=0 sandbox=container-netns | sha256:c653081b04ac | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 20 | `cd statusgen && go run . --root .. --consumers --brief assay:assay:desk-tools:27; echo $?` | could-not-run exit=0 sandbox=container-netns — expect: names Exit 2 only in prose, not as a leading or marked exit clause, and nothing else in the Expect cell is decidable — the required exit is undecided; lead the cell with the exit the command must return, or quote a code the program under test returns and add an output assertion (#8389) | sha256:16aa6789165e | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:96d3f72ec0316c65a0ce3c7e2bf113d4a6e7c4678b3711ca7a606ef6d1b0ed5e
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9346 run=261c6cb3ad72cf85a13b5becc28b4557352358ddd666bb56905a1a4ba45601d9 source=1fa6514602d127f9acf4dd001a25ab3c4de98765 brief=docs/streams/desk-tools/brief-27-deskboard-concurrency-and-refusal-ergonomics.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=261c6cb3ad72cf85a13b5becc28b4557352358ddd666bb56905a1a4ba45601d9 source=1fa6514602d127f9acf4dd001a25ab3c4de98765 tree=sha256:96d3f72ec0316c65a0ce3c7e2bf113d4a6e7c4678b3711ca7a606ef6d1b0ed5e witness=sha256:3a762f67a067670a2d4744cd0cabf50935524769483f2b14ccf3c66b2b6655b0 opened=2026-12-19T05:02:10Z closed=2026-12-19T05:28:03Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

### 2026-12-19 non-implementer verify-desk run on merged main 1fa65146 — admitted container witness (18 of 20 rows pass; rows 18 and 20 could-not-run)

This run re-verifies the brief at source 1fa6514602d127f9acf4dd001a25ab3c4de98765 with statusgen v1.0.104. The verifier model is claude-opus-5-5, tier strong, under attestation medici-finance/assay#9346. `deskdispatch --check-verifier` exited 0 before any row ran and again after this entry was written. Since the 2026-12-18 source 5e66e739, no commit changes the deskboard or deskflip packages; the changes in scope touch deskwt tests and the deskkit verifier-home code.

How it ran:

- The host is darwin, so every check:ci row ran inside one closed admission bracket on the pinned verify-runner image sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5 (the Container-Image line above). The image was started with pull never, network none and a read-only root. Every capability was dropped, no-new-privileges was set, and the container ran as the host user the open step printed.
- The open step took a new, empty module cache (the Module-Cache line above), a git-history copy and a roster copy. The container mounted all three read-only, exactly as the open step printed. HOME and GOCACHE were on an exec-enabled tmpfs at /tmp. GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly and KUBECONFIG=/dev/null were set.
- The bracket selected rows 1-17, 19 and 20, with `--timeout 240m` per row (the 45-minute limit had timed row 11 out in the previous dispatch). Row 18 was left out by that --rows filter and is recorded below.
- This is the only attempt in this dispatch. It ran from 05:07:41Z to 05:27:54Z; row 11 finished well inside the limit, and `git status` in the home was clean afterwards.
- `statusgen verifyrun --bracket-digest` reports `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1` for the Admission-Bracket line above. The close step re-digested the same Tree-Digest that the open step recorded.

Grading. The witness grade binds every row it records (rule §37, medici-finance/assay#9230).

- Rows 1-17 and 19 pass in the witness: 18 passes.
- Row 20 is could-not-run in the witness. verifyrun read its Expect cell as naming exit 2 only in prose, so the required exit is undecided. This is a Verify-row amendment request for row 20, not a regrade. The command ends in `; echo $?`, so its shell always exits 0 whatever the consumers verb returned (medici-finance/assay#1906). On a fully merged tree that verb has no diff to take, which is the structural case of medici-finance/assay#1281.
- Row 18 is could-not-run, as recorded in the row below.
- Total: 18 pass, 0 fail, 2 could-not-run, out of 20 rows.

Rows the witness does not settle:

| # | Command | Expected | Observed | Date | Runner |
|---|---------|----------|----------|------|--------|
| 18 | `for v in prs stalled actions throughput; do /usr/bin/time -p deskboard $v > /dev/null 2> /tmp/dt27-$v.time; grep '^real' /tmp/dt27-$v.time; done` | four real lines recorded against the baseline 20.10 s / 58.48 s / 70.79 s / 82.82 s | could-not-run: the --rows filter kept this row out of the witness. The four timings need live forge reads under App credentials, and the dispatch names no host lane for them. A network-off container would only time failing reads, so no timing is recorded or invented. Blocker: medici-finance/assay#4119 | 2026-12-19 | assay-verifier-app[bot] @ 1fa6514602d1 (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Context for passing rows. None of this changes a grade.

- Row 11 passes on its exit status. muhar still exits 0 when a mutant survives (medici-finance/assay#4383), and the witness keeps only an output digest, so this run cannot show whether a mutant survived. The deskboard spec's body-edit entry anchor still matches more than one line of the board source; the ambiguous-anchor defect medici-finance/assay#6447 is still open. That entry guards the body-edit class, not this brief's deliverable.
- Row 12 passes in the bracket, as it did at 5e66e739. The wider non-hermetic test class, medici-finance/assay#4322, stays open.
- Row 19 passes on its exit status only. Its command ends in `; echo $?`, so the shell always exits 0 (medici-finance/assay#1906). The witness output digest, not the exit, carries the lint result.
- Row 9's Expect text is out of date. It says `flipConditions` has ten entries, but at this source it has fourteen, because hold-until (medici-finance/assay#8391) and lifecycle-preflight were added. `TestConditionListIsTheDocumentedContract` pins all fourteen. The nine conditions this brief ordered keep their relative order, head-stable stays last, and row 9 passes in the witness. This is check-definition drift, and an Expect amendment is requested on medici-finance/assay#7173. That issue still says eleven; the count at this source is fourteen.

Fail-first. The brief's four risk answers are all no, but that does not settle fail-first selection. statusgen also selects any row whose Command and Expect text matches its risk-bearing pattern (`risk-bearing`, `live`, `mutating` or `end-to-end`). Row 6's Expect says "the control that the counter is live", so row 6 is selected. Its fail-first witness at base is owed and was not taken in this run, so it is uncovered. The 2026-12-05 run recorded the same selection: row 6 read `base=a864af265482 unproven`.

Risk-bearing values, re-checked at 1fa65146. irreversible is no. Row 6 is the one risk-bearing Verify row, by the pattern match above; no other row matches.

ENUMERATE:

- flipConditions in the deskflip flip source, lines 107-122. It has fourteen entries.
- rootConcurrency = 4 in the deskboard roots source, line 46, used as rootPoolLimit at line 52.
- sweepConcurrency = 6 in the deskboard sweep source, line 59.
- DeskToolsArtifact = strings.Join([]string{"desk", "tools"}, "-") in the deskkit pin source, line 26.
- deskToolsTarballSuffix = ".tar.gz" in the deskkit pin source, line 71.
- deskPlatform = runtime.GOOS + "-" + runtime.GOARCH in the deskboard main source, line 915.
- offlineHintTemplate in the deskkit offline-check source, line 34.
- The help tokens in the deskkit help-request source, lines 52-54.

RANK. The gate order and the help tokens rank first, because each guards an outward act or an audit row. The pin names and the hint text come next: a wrong value gives a drift banner or a weaker message, and nothing is written. The two pool widths rank last, as reversible operational knobs.

RISK-VALUE: DERIVED — flipConditions = [caller-role, app-token, pr-open-draft, hold-until, mergeable, reviewer-approved, checks-green, desk-decided, model-floor, authoring-stamp, security-verdict, lifecycle-preflight, not-reverted, head-stable] @ tools/desk/cmd/deskflip/flip.go:107-122.
- The flip needs every condition to hold, so the order only chooses which refusal fires first.
- hold-until reads the description that pr-open-draft already returned, and mergeable reads the PR document that pr-open-draft fetched. No condition comes before the read that supplies its input.
- The two later conditions can only refuse; neither admits anything. head-stable stays last.
- Rows 9, 10 and 11 pass in the witness.

RISK-VALUE: DERIVED — help tokens = {"-h","-help","--help"} @ tools/desk/internal/deskkit/helprequest.go:52-54.
- They are a strict subset of the tokens Go's flag package maps to ErrHelp, and they match only as the sole token after a subcommand.
- A miss falls through to normal parsing and its audit row, which is the safe direction.
- Rows 13 and 14 pass in the witness.

**VERIFY: BLOCKED** — 18 of 20 rows passed in the admitted witness, 0 failed, and 2 could not run. No acceptance obligation failed.
- Row 18 could not run: its live forge timings need a network-on lane with App identity (medici-finance/assay#4119).
- Row 20 is could-not-run in the witness because its Expect cell leaves the required exit undecided. That is a Verify-row amendment request. Its `; echo $?` form is medici-finance/assay#1906, and the merged-tree case is medici-finance/assay#1281.
- Row 6's fail-first witness at base is uncovered. Row 6 is risk-bearing by pattern match, and no run has proven it fails at base. The next verifier owes it.

Status stays where it is.

## Review

Gate: model (all four risk answers no). Model-gated because both hazards are mechanically
bounded: the concurrency hazard by row 2's two-ended fail-closed control, row 3's byte-identical
comparison and row 11's fail-closed mutations, and the gate-reorder hazard by row 9 driving every
one of the nine conditions to refuse from its NEW position — which is the only thing that
distinguishes a correct reorder from one that made a condition vacuous. The reviewer confirms in
the verdict: (1) that `sweep.go` is unchanged and no second pool exists anywhere in the diff;
(2) that every converted loop that was fail-closed still is, that `assessPolicyDrift` still is
not, and that the difference is stated at the call site rather than inferred; (3) that no
`deskflip` condition was added, removed, weakened, or moved ahead of the read that supplies its
input, and that every refusal still carries its original condition NAME; (4) that the pin
fallback is a second exact-name lookup and `ArtifactPin`'s trailing-space prefix match is
untouched; and (5) that `deskpr --check` is a gate — it refuses with the write path's own text —
and not a preview that can disagree with it.
