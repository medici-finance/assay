---
stream: desk-tools
repo: medici-finance/assay
serves: assay
status: active
priority: P2
track: platform
board: generated
---

# desk-tools Stream

The planning board for the `tools/desk/` desk-tools suite — the desk binaries
(`deskboard`, `deskpost`, `deskpr`, `deskwt`, `verifyloop`, the loop engine, and the
`deskkit` internal library) that drive the process desks. The desk-tools source lives in
this repo (`tools/desk/`), so its planning lives here too, alongside the code it plans.

Briefs are self-contained `brief-NN-*.md` files; each carries its own scope, rules, task,
and an executable Verify table that runs in an assay checkout (`tools/desk/`, `statusgen/`).
This opening set re-homes the open desk-tools-source planning briefs onto the public board
where their code now lives: the `.assay-versions` binary-channel contract, the drain-engine
batch-fanout consumer, the published-tree residual-identity scrub, the deterministic verdict
runner, and the escape-valve `Decide()` primitive.

Brief 07 joins them by the same route. `clusterguard` was planned on a private board, on the
reasoning that a security control's mechanism is a targeting aid; a disposition review found
nothing in it specific to any one deployment — it is the same generic guard-family shape as
`writeguard`, reading a documented opt-in — so the brief lives here with the code it plans.

Briefs 08–16 come from a different source: a 24-hour sweep of fifteen desk-role and worker
session transcripts, tallied per session, looking for the verbs sessions kept re-implementing
by hand. Each was checked against the source on main first; two reported gaps (long Go test
names and `sha256:` digest pins tripping the body scan) were already clean and are not
authored. What remains is one brief per verb: an authenticated `deskgit` transport, an
installation-coverage listing for `desktoken`, a stale-claim probe with branch liveness for
`deskclaim`, a prunable-holder reading for `deskwt add`, a key-to-brief resolver in
`statusgen`, a paced PR monitor script, three measured body-scan false-positive classes with
an `--explain`, an operator-supplied home on `deskdispatch --dry-run`, and a block-level
no-op in `deskevidence`.

Brief 21 comes from an operator request recorded 2026-09-09: more descriptive errors out of
the desk tools, a debug/trace option, and the actual error message instead of a swallowed one.
Reading the four verbs it names turned up one defect and two corrections. The defect is real and
widespread — a desk tool's FIRST stderr line is its config echo, so every step report built from
`firstLine(stderr)` printed the echo and never the diagnosis — and one call site in the same file
already carried the strip that fixes it. The corrections are recorded in the brief rather than
quietly dropped: two of the five reported symptoms did not reproduce as described, and what was
actually missing in both was the STRUCTURED half (a command line, a child exit status) that a
trace needs, not the text. The brief also declines one thing the request floated: a
`--print-token` flag on `desktoken` would defeat a posture that tool states in its own source,
and changing it is a human ruling rather than a worker's judgement.

Briefs 17–19 are the three trust-gate rulings recorded 2026-09-06. Two of them RELAX a control
and one TIGHTENS one, and they are authored together because they answer one question between
them — where the human belongs in a public-repo loop. 17 and 18 move the human decision off the
per-item path (the board's author bar, the per-write `+1`) and onto the two surfaces that were
always the real controls: the configured trust roster, and the human merge. 19 moves in the
opposite direction, closing a fail-OPEN in `verifyloop plan` where the most serious risk answer
a brief can carry — `irreversible` — routed it to a dispatchable tier while its milder siblings
were correctly held back. Each carries a single-point-of-failure note naming the one control it
leaves standing and the layers behind it; each Verify table carries a negative control, because
a relaxation verified only on the cases it means to admit has verified nothing.

Brief 22 comes from an issue filed against the trust gate itself (#933): `TrustedAuthor` and
`TrustedHumanAuthor` match a configured login as a pure string/id comparison, with nothing ever
asking whether the GitHub account behind that login still exists, was renamed, or was reclaimed
by someone else. The brief adds a read-only, fail-closed liveness read surfaced as a
`deskroster liveness` NOTICE only — it does not wire into any `Trusted*`/`Blessed` verdict, and
it stays outside the frozen `Forge` interface (a plain method on `*GitHubForge` alone, GitLab
out of scope) precisely so it adds a sibling monitoring surface rather than touching the gate
it watches. Auto-revocation is named as separate, explicitly human-gated follow-up.

Brief 23 comes from an operator request recorded 2026-09-14: when telemetry is on, log non-PII
tool usage and execution times, and keep a short history a later run can read performance
information from. The tools already record WHAT they did — one audit row per invocation — but
that ledger carries no duration, no exit code and no child-process count, and it cannot grow
one: it is load-bearing state for the write budget and the idempotency store, so it is
append-only and never rotated (measured on one operating desk host: 108 MB across 204,252 rows
in 32 days). So the brief adds a SEPARATE, opt-in, local-only perf record written by the shared
substrate at one place, kept for 7 UTC days and pruned on write, with a closed field set and no
free-text field at all — and one read verb, `deskperf`, for per-tool percentiles and boot-step
cost. It inherits `docs/telemetry.md`'s promise and its exact `ASSAY_TELEMETRY` switch. A remote
sink is explicitly NOT in it: nothing here opens a socket, and only the on-disk shape is fixed,
so a later sender reads it unchanged. It is the stream's first wave-2 brief — the child timings
attach to brief 21's one subprocess runner rather than to a second measurement.

Brief 24 comes from issue #1035, filed against the same ledger brief 23 declined to extend, and
acts on the cost of reading it. `deskkit.Guard()` — the mandatory first call of every desk verb —
ends by asking whether the LAST audit line was a `disabled` line, and answers it by parsing the
whole file: ~0.6 s per invocation against a 105 MB ledger, on read-only verbs too, three times over
on a write path, two of those inside the audit flock. The brief makes each read proportional to its
ANSWER rather than to the file — a bounded tail read for the last entry, and for the rate limiter a
bounded reverse read whose stop conditions are the meters' own termination conditions, falling back
to the full parse whenever its answer is not yet determined, so no budget, breaker or idempotency
verdict can change. It stops `desktoken` writing an audit row for a cache reuse that performed no
act (the ledger's largest single contributor of rows), and rotates the ledger into daily
`audit.jsonl.<date>` segments — deleting nothing, and carrying the counter and the idempotency store
forward by making every reader, `deskaudit recover` included, read across the segment boundary. It
also gives the ledger the read verb it never had, `deskaudit tail`. One correction it records rather
than drops: only two of the three full parses on a write path are last-entry reads; the third feeds
the idempotency predicates, which are whole-ledger by contract, so it keeps its full parse and
bounding it is named as separate follow-up.

Brief 25 comes from the same 2026-09-14 performance review, filed as #1036: the path that turns
a role and an account into an App installation token has no memo at any layer, so a board read
that touches ten repositories forks the `desktoken` binary 140 times a tick for a credential
that has not changed — and underneath it the minter resolves the installation id, signing a JWT
and calling the installations endpoint, BEFORE it consults the token cache, because the cache
path is keyed by that id. So every "reuse cached token" is still a round trip. The brief fixes
both ends of one path: a per-process memo keyed (role, owner) in front of the minter, bounded
under the minter's own 50-minute reuse window; and a cache-first resolution order in
`desktoken`, with an owner sidecar that proves which App and which account a cached file belongs
to and a 24-hour install-id cache behind it. Every fast path is gated on a positive identity
match and falls through to authoritative resolution on absence, ambiguity or a malformed name;
no custody check is moved or relaxed, and the environment override stays first. It is
independent of every other brief in the stream, including the separately filed brief on the
shared substrate's per-invocation audit parse (#1035) — that one makes each invocation cheaper,
this one makes there be fewer of them.

Brief 26 comes from issue #1037, a measurement rather than a request: five desk windows booting
inside one minute each ran the `deskwt prune` boot step against one checkout carrying ~657
registered worktrees over a 5,779-commit `origin/main`, and all five sat at ~100 % CPU for 8–12
minutes. Enumeration is not the cost (~1.2 ms per worktree); ~97 % of it is three in-process
go-git walks repeated PER CANDIDATE, and most of that is work no gate reads — a full history
walk to render a commit COUNT inside a skip string nothing parses, an unmemoized ancestor walk
that runs to exhaustion for the 19-in-20 candidates that are genuinely unmerged, and a full
`Status()` over ~4,100 files run BEFORE the merge gate that would have held the worktree anyway.
This is the same defect the stream's own [pre-lift containment reader](https://github.com/medici-finance/assay/blob/ee2b42102c5f57e7737379bc88dc5902f0624f83/tools/desk/internal/gitcore/contains.go) header
already diagnoses and fixes for a different caller, so the brief takes the same shape: ONE walk
per sweep into an
ancestor-hash set, the merge gate ahead of `Status()`, one shared object cache, and the count
dropped from the skip string. It closes three structural defects found alongside — prune takes
no lock of any kind, each removal runs its own prune plus a full worktree listing (a quadratic
term the measured sweep never paid only because it removed nothing), and `--dry-run` is not
read-only — and adds a prune singleton whose lock fails CLOSED while its TTL debounce fails
OPEN, so the stale-lock class it exists to avoid cannot be recreated. Every gate is preserved:
the brief changes the ORDER and the SHARING of the work, never which worktrees are eligible for
removal, and its Verify table compares removal SETS rather than timings for exactly that reason.

Brief 27 comes from a desk-tools performance review recorded 2026-09-14 — a boot-and-per-tick
usage inventory of the binaries, then a reading of the high-use ones against their own source.
Its finding is not a missing optimisation but an unfinished one: `sweep.go` was written to put
every board-wide verb on a bounded worker pool, and two of six got there. `prs`, `stalled` and
the always-on policy-drift probe still walk the roster one repo at a time — and the drift probe
is the one that matters most, because it rides inside `actions`, which is 86.6% of recorded
`deskboard` invocations, so the hottest verb in the suite carries a ten-deep serial chain of
forge reads beside a pool that is idle while it runs. Four smaller findings travel with it, each
the same shape of work already paid for twice: `throughput` re-runs three whole verbs and
resolves every configured root twice to read four integers; `deskflip` evaluates `checks-green`
sixth although it is by a wide margin the largest refusal condition it reports, and reads the
same check rollup twice under two different names; the drift self-check resolves only the bare
`desk-tools` pin name, so an adopter who pins the per-platform line the distribution contract
tells them to pin gets a permanent could-not-check reported as STALE; and two thirds of
`deskpost`'s refusals are body-schema refusals that its own `--dry-run` would have caught, not
one of which names `--dry-run`, while `deskpr` has no offline check at all and 1,043 recorded
audit rows are nothing but somebody typing `--help`. Two of the dispatch note's own claims did
not survive the read and are corrected in the brief rather than repeated — `mergeable` is not
re-read (it comes from the PR payload already, which makes it a better reordering win, not a
worse one), and `checks-green` is 54.9% of condition-named refusals, not ~70%. A cursor-based
`--delta` is explicitly NOT in it: a cursor advances on a read, and a row the desk never
rendered would then never be shown again, which is exactly the blindness `delta.go` is built to
refuse — that needs its own brief and its own reset rule.

Brief 30 is the public half of a downstream house's ruled cutover of its verify desk's landing
path. The `verify-desk` skill still tells every adopter's verify desk to commit Evidence and
status flips straight to `main` through `deskevidence`, with a pointer saying a signed-issue lane
"would replace" that path. The lane is in this repo's code — `verifyloop verdict` signs (or, if
desk-tools/29 lands first, composes and the host signs) and `statusgen --transcribe-verdict`
transcribes — so the brief rewrites the skill's `## Landing` to name it, demotes `deskevidence` to
documented break-glass (plus a residual pull-request route for the classes the lane refuses),
rewrites the one push-policy sentence the five desk skills share (at its guardrail source,
regenerated into the five copies), and annotates the rate-limit carve-out without changing its
value. It is `gate: human` with a creation-time decision, and its precondition — a lane armed on a
real repo with a real verdict transcribed onto `main` — is a forge fact the human attests, not a
typed edge. Two gaps the read found are recorded rather than closed: no public tool files the
signed verdict issue yet, and the lane's enactment gate cannot arm on this repo as it stands.

## Briefs

<!-- statusgen:briefs:begin -->
| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [Binary channel sealed — publish the `.assay-versions` contract, validate it, stamp desk-tools with its release tag](brief-01-binary-channel-and-pin-contract.md) | 1 | M | implemented | — | — |
| 02 | [Generalize — batch-fanout as the second drain-engine consumer (contract validation)](brief-02-generalize-batch-fanout.md) | 1 | M | implemented | — | — |
| 03 | [Published-tree residual-identity scrub — drive the cold-read to an independent CLEAN](brief-03-published-tree-residual-scrub.md) | 1 | M | implemented | — | — |
| 04 | [Deterministic runner: execute rows, batch ~5 min, sign, file verdict issues](brief-04-runner-verdict-batching.md) | 1 | M | done | 2026-09-01 opus-4.8[1m]-verifier | 2026-09-02 assay-reviewer-app[bot] (approved PR #306 @ 4f37b243efb70e1b1d3e726bc4019967ad64ad99) |
| 05 | [Escape-valve `Decide()` primitive in deskkit — enum-bounded agent consults for deterministic loops](brief-05-escape-valve-decide.md) | 1 | M | done | 2026-08-26 opus-4.8[1m]-verifier | 2026-09-02 assay-reviewer-app[bot] (approved PR #156 @ 112b206fee74b470016be325dc7c2dfeff670931) |
| 06 | [Roster from deployment — resolve trust / role-binding config from the cell registry + mounted secrets, not a machine-local `roster.env` (design direction)](brief-06-roster-from-deployment.md) | 1 | M | done | 2026-09-01 opus-4.8[1m]-verifier | 2026-09-02 assay-reviewer-app[bot] (approved PR #318 @ 6ab8de53a40c1a4f71fa6c0a0ddccb4b27a000c8) |
| 07 | [`clusterguard` — exec-boundary shim for cluster CLIs, operator opt-in](brief-07-clusterguard-exec-shim.md) | 1 | M | implemented | — | — |
| 08 | [`deskgit push` / `deskgit fetch --as <role>` — authenticated transport from the role's token file](brief-08-deskgit-authenticated-push-fetch.md) | 1 | M | done | 2026-09-16 verify-desk (desk-tools/08 dispatched verifier; 11/11 rows PASS; risk-values all DERIVED) | 2026-09-17 assay-reviewer-app[bot] (approved PR #1221 @ 4eb96c84e85cdac42891bc45323e583736bee93d) |
| 09 | [`desktoken coverage <role>` — list the repositories a role's App installations can see](brief-09-desktoken-coverage.md) | 1 | M | done | 2026-09-16 verify-desk (desk-tools/09 dispatched verifier; 9/9 rows PASS; prior FAIL row-7 no longer reproduces; risk-value DERIVED on page-size) | 2026-09-19 assay-reviewer-app[bot] (approved PR #1222 @ fd30697fefb01f78553db8e174a07a3ed68c6a57) |
| 10 | [`deskclaim stale` + branch-liveness on `acquire` — reclaim a dead session's claim through the tool, not by hand](brief-10-deskclaim-stale-probe-and-branch-liveness.md) | 1 | M | done | 2026-09-16 verify-desk (desk-tools/10 dispatched verifier; 11/11 rows PASS incl. 2 previously-HELD rows now resolved; risk-value DERIVED on beaconFreshWindow) | 2026-09-17 assay-reviewer-app[bot] (approved PR #1236 @ 55f5c35989cad8de01d21ab052e06275b2c162e0) |
| 11 | [`deskwt add` — a worktree whose directory is gone does not hold its branch](brief-11-deskwt-add-prunable-holder.md) | 1 | S | blocked | — | — |
| 12 | [`statusgen brief <stream/NN>` — resolve an item key to its file, frontmatter and board row, as JSON](brief-12-statusgen-brief-subcommand.md) | 1 | M | done | 2026-09-16 verify-desk (desk-tools/12 dispatched verifier; 9/9 rows PASS, corrects a prior over-broad row-8 HELD; risk-value DERIVED on exit-code contract) | 2026-09-17 assay-reviewer-app[bot] (approved PR #1237 @ 27030b470e5c4381915c3a25da4f9602c6ab771c) |
| 13 | [`pr-monitor.sh` — a paced, per-repo head-sha / draft-state PR monitor shipped in the plugin tree](brief-13-paced-pr-monitor.md) | 1 | M | done | 2026-09-15 sonnet-5-verifier (8/8 rows PASS incl. a negative-control call-count assertion; risk-value DERIVED) | 2026-09-15 assay-reviewer-app[bot] (approved PR #1118 @ d7af8a7ba30d4aa86e3d1b64d956b22396fd6cf8) |
| 14 | [bodycheck — three measured false-positive classes into the negative corpus, plus `--explain`](brief-14-bodycheck-negative-classes-and-explain.md) | 1 | M | done | 2026-09-07 opus-4.8[1m]-verifier | 2026-09-07 assay-reviewer-app[bot] (approved PR #609 @ f82d0db3ffafb37fb16d262a52b5f2988981869d) |
| 15 | [`deskdispatch --dry-run --worktree <path>` — render the prompt against an operator-supplied home](brief-15-deskdispatch-dryrun-worktree.md) | 1 | S | verified | 2026-10-19 assay-verifier-app[bot] @ 810a5edf064b (claude-opus-5-5) | — |
| 16 | [`deskevidence` — an Evidence block equivalent to one already standing is a no-op, not a second block](brief-16-deskevidence-block-equivalence-noop.md) | 1 | S | done | 2026-09-15 sonnet-5-verifier (7/7 rows PASS incl. a negative-control equivalence test; risk-value DERIVED) | 2026-09-15 assay-reviewer-app[bot] (approved PR #736 @ 95a31a5698e3943ae16efb01cb642d08d573da57) |
| 17 | [One trust bar for public-repo authors — `deskboard` classifies on the same predicate `deskpost` gates on](brief-17-one-trust-bar-public-authors.md) | 1 | M | implemented | — | — |
| 18 | [Public-repo write gate — an allowed-repos entry tagged `:public` authorizes outward writes, replacing the per-item `+1` reaction check](brief-18-allowed-public-repos-write-gate.md) | 1 | M | implemented | — | — |
| 19 | [`verifyloop plan` fails safe on risk — any risk answer `yes` routes to ROUTE-HUMAN, and the Evidence-only lane says so](brief-19-verifyloop-risk-fail-safe-routing.md) | 1 | M | implemented | — | — |
| 20 | [Cross-repo triage/verify evidence binds to the remote — a sibling checkout must be cross-checked, not trusted as-is](brief-20-cross-repo-remote-verify.md) | 1 | S | done | 2026-09-06 opus-4.8[1m]-verifier | 2026-09-07 assay-reviewer-app[bot] (approved PR #556 @ b3294437716536ad815cf13b2b80490e7bf4a4df) |
| 21 | [`DESK_TRACE` and cause-carrying errors — one subprocess runner, and a swallowed child's message reaches the operator on the first read](brief-21-desk-trace-and-cause-carrying-errors.md) | 1 | M | implemented | — | — |
| 22 | [Trust-gate account-liveness NOTICE — `deskroster liveness` reads what GitHub currently says about a trusted login, without touching `TrustedAuthor`'s verdict](brief-22-trust-gate-account-liveness-notice.md) | 1 | M | done | 2026-09-16 verify-desk (desk-tools/22 dispatched verifier; 13/13 rows PASS; risk-values DERIVED x2, NAMED-NOT-DERIVED x2 filed assay#1242) | 2026-09-17 assay-reviewer-app[bot] (approved PR #1243 @ d156ff7d8e6cff02d849b652a9bb5075fd964cdf) |
| 23 | [Opt-in local usage + timing telemetry — a per-invocation perf record with a 7-day history, and `deskperf` to read it](brief-23-usage-and-timing-telemetry.md) | 2 | M | verified | 2026-10-19 assay-verifier-app[bot] @ 4b15482af5c6 (claude-opus-5-5) | — |
| 24 | [Audit ledger — bounded tail read in `Guard`, no `desktoken` cache-reuse rows, daily rotation, and a `deskaudit tail` read verb](brief-24-audit-ledger-tail-read-and-rotation.md) | 2 | M | done | 2026-09-17 sonnet-5-verifier (14/14 rows PASS incl. SPOF equivalence + 10/10 mutation-caught; found+filed unrelated statusgen consumers bug assay#1296; risk-values DERIVED) | 2026-09-18 assay-reviewer-app[bot] (approved PR #1297 @ 08829451c27fb6a8f943349b8e9b78e8965e1541) |
| 25 | [One token lookup per owner per process — a memo in front of the minter, and `desktoken` consulting its cache BEFORE it resolves the install id](brief-25-token-memo-and-cache-before-install-id.md) | 2 | M | done | 2026-09-18 sonnet-5-verifier (desk-tools/25 dispatched verifier; 18/19 rows checked-clean direct, 1 pre-existing unrelated drift filed separately; risk-values DERIVED) | 2026-09-19 assay-reviewer-app[bot] (approved PR #1315 @ 7d1c1e09e432ce88ced8b65151708d06702c1e8f) |
| 26 | [`deskwt prune` — one origin/main walk per sweep, the merge gate before `Status()`, batched removal, a read-only `--dry-run`, and a prune singleton](brief-26-deskwt-prune-one-walk-and-a-lock.md) | 2 | M | implemented | — | — |
| 27 | [`deskboard`'s last serial repo loops onto the pool, `throughput` from one root resolution, `deskflip`'s cheapest gate first, and refusals that name the offline check](brief-27-deskboard-concurrency-and-refusal-ergonomics.md) | 2 | M | implemented | — | — |
| 28 | [Role-keyed verdict signing (deskverdict --key) + the R-7 clause-4 cross-repo scan-delta verify path](brief-28-deskverdict-role-keys-and-scan-delta-verify.md) | 1 | M | verified | 2026-12-18 assay-verifier-app[bot] @ 5e66e739c452 (forge-identity) | — |
| 29 | [`verifyloop verdict --unsigned-out <file>` — compose the verdict-v1 payload with no key, so a fenced runner composes and the host signs](brief-29-verifyloop-unsigned-compose.md) | 1 | L | implemented | — | — |
| 30 | [verify-desk lands verdicts through the verdict-transcription lane; `deskevidence` demoted to break-glass](brief-30-verify-desk-landing-by-verdict-issue.md) | 1 | M | implemented | — | — |
| 31 | [The correctness lane carries a coverage contract — a named bug-class register every class of which is accounted in the verdict body (finding, checked-clean, n/a with a reason, or could-not-check)](brief-31-correctness-lane-coverage-contract.md) | 1 | M | implemented | — | — |
| 33 | [An author's explicit disposition on a finding is final for the reviewer — accept it or escalate it once, never spend a round re-stating it](brief-33-author-disposition-finality.md) | 1 | S | implemented | — | — |
| 34 | [Pinned golangci-lint across every Go module](brief-34-pinned-golangci-lint-across-every-go-module.md) | 1 | M | implemented | — | — |
| 35 | [Go security analysis with gosec and govulncheck](brief-35-go-security-analysis-with-gosec-and-govulncheck.md) | 2 | L | todo | — | — |
| 36 | [The scheduled board reconcile's PR class becomes generated output — auto-approve lane (default) or direct-CI single-writer, per the driver's ruling on #2688](brief-36-reconcile-generated-class.md) | 1 | S | implemented | — | — |
| 37 | [Review workflow semantic oracle and matched cost baseline](brief-37-review-workflow-semantic-oracle-and-matched-cost-baseline.md) | 1 | M | verified | 2026-11-19 assay-verifier-app[bot] @ 62a6169dc364 (claude-opus-5-5) | — |
| 38 | [Correct desk performance attribution and counter coverage](brief-38-correct-desk-performance-attribution-and-counter-coverage.md) | 2 | M | implemented | — | — |
| 39 | [Extract shared review observation and pure planning contracts](brief-39-extract-shared-review-observation-and-pure-planning-contracts.md) | 2 | M | done | 2026-11-19 assay-verifier-app[bot] @ 5649360b6fa405a9239de442136db48e21bc1eee (reads could-not-check: a system call from another ABI) (on-behalf-of human:ian) (forge-identity) | 2026-11-27 human:reviewer |
| 40 | [Deliver one review queue observation and offline planning bridge](brief-40-deliver-one-review-queue-observation-and-offline-planning-bridge.md) | 3 | M | implemented | — | — |
| 41 | [Share exact-source review preparation context](brief-41-share-exact-source-review-preparation-context.md) | 3 | M | implemented | — | — |
| 42 | [Narrow issue discovery projections before enrichment](brief-42-narrow-issue-discovery-projections-before-enrichment.md) | 3 | M | implemented | — | — |
| 43 | [Migrate review callers with qualified versions and rollback](brief-43-migrate-review-callers-with-qualified-versions-and-rollback.md) | 4 | M | todo | — | — |
| 44 | [Qualify complete workflow cost and last-consumer retirement](brief-44-qualify-complete-workflow-cost-and-last-consumer-retirement.md) | 5 | M | todo | — | — |
| 45 | [Expose the canonical verification queue to its consumers](brief-45-expose-the-canonical-verification-queue-to-its-consumers.md) | 1 | M | implemented | — | — |
| 46 | [Reuse accepted verification inputs to stop repeated PASS dispatch](brief-46-reuse-accepted-verification-inputs-to-stop-repeated-pass-dispatch.md) | 3 | M | todo | — | — |
| 47 | [Resume interrupted Evidence landing through the existing sanctioned paths](brief-47-resume-interrupted-evidence-landing-through-the-existing-sanctioned-paths.md) | 4 | M | todo | — | — |
| 48 | [Report remaining landing capacity from the enforced budget owners](brief-48-report-remaining-landing-capacity-from-the-enforced-budget-owners.md) | 2 | M | implemented | — | — |
| 49 | [Deduplicate verifier filings by their canonical work identity](brief-49-deduplicate-verifier-filings-by-their-canonical-work-identity.md) | 1 | M | todo | — | — |
| 50 | [Bind verifier environment evidence to the run admission](brief-50-bind-verifier-environment-evidence-to-the-run-admission.md) | 1 | M | implemented | — | — |
| 51 | [Drive the verifier skill from the current queue and landing contract](brief-51-drive-the-verifier-skill-from-the-current-queue-and-landing-contract.md) | 5 | M | todo | — | — |
| 52 | [Link decision and verification cards without conflating their authority](brief-52-link-decision-and-verification-cards-without-conflating-their-authority.md) | 1 | M | todo | — | — |
| 53 | [Rename pr-review-desk to review-desk without breaking live windows or adopters](brief-53-rename-pr-review-desk-to-review-desk.md) | 1 | L | implemented | — | — |
| 54 | [Ship one normalised claim-sweep helper and make a claim-gone verdict paste its command](brief-54-claim-sweep-helper.md) | 1 | M | todo | — | — |
| 55 | [Adopt parity-checked prune mutation selection](brief-55-adopt-parity-checked-prune-mutation-selection.md) | 1 | M | implemented | — | — |
| 56 | [Make mutation reports resumable and measurable](brief-56-make-mutation-reports-resumable-and-measurable.md) | 1 | M | implemented | — | — |
| 57 | [Budget concurrent mutation work across the host](brief-57-budget-concurrent-mutation-work-across-the-host.md) | 1 | M | implemented | — | — |
| 58 | [Benchmark compile-once mutation execution](brief-58-benchmark-compile-once-mutation-execution.md) | 1 | M | done | 2026-12-04 assay-verifier-app[bot] @ 76a42880d740 (forge-identity) | 2026-12-05 assay-reviewer-app[bot] (approved PR #8013 @ 6dc96d10a1cddabd883bbc56ab0c77eb5a2714c9) |
| 59 | [Remove incidental prune mutation fixture work](brief-59-remove-incidental-prune-mutation-fixture-work.md) | 1 | M | implemented | — | — |
| 60 | [Operate is human, and the gate ladder — what an agent fleet owns, what a human owns, and the written condition under which a human gate may ever widen (every threshold recorded as not set)](brief-60-operate-is-human-and-the-gate-ladder.md) | 1 | S | todo | — | — |
| 61 | [Declare the secret scan's benign shapes in one registry, each entry bounded by a refusal it must keep](brief-61-benign-shape-registry.md) | 1 | L | implemented | — | — |
| 62 | [Name the file, line and side of a branch-diff secret-scan refusal, not its line in the stripped diff](brief-62-diff-finding-file-line.md) | 1 | M | implemented | — | — |
| 63 | [Admit the open false-positive shapes as registry entries, each with the refusals that bound it, and cap word-shaped admission](brief-63-registry-acceptance-shapes.md) | 2 | L | todo | — | — |
| 64 | [Decide which lines of a branch diff the secret scan reads, and pin the answer](brief-64-diff-scan-scope.md) | 2 | M | todo | — | — |
| 65 | [Read each Verify row's disposition from a field the verifier tooling writes, not from Evidence prose](brief-65-structured-verify-disposition.md) | 1 | L | withdrawn | — | — |
| 66 | [Let the coordinator desk waive the changelog check on briefs-only PRs, and make the gate read who applied the label](brief-66-changelog-skip-labeler-allow-list.md) | 1 | M | todo | — | — |
| 67 | [Pin the verdict transcriber's trust anchors in a committed file](brief-67-pin-the-verdict-transcriber-s-trust-anchors-in-a-committed-file.md) | 1 | M | todo | — | — |
| 68 | [One tracking/deliverable resolver for desk verbs](brief-68-one-tracking-deliverable-resolver-for-desk-verbs.md) | 1 | L | verified | 2026-12-18 assay-verifier-app[bot] @ 5e66e739c452 (forge-identity) | — |
| 69 | [Shared release-attestation verifier for upgrade-assay's fetched checksums](brief-69-shared-release-attestation-verifier-for-upgrade-assay-s-fetched-checksums.md) | 1 | M | verified | 2026-12-23 assay-verifier-app[bot] @ 2054e15d43e1 (forge-identity) | — |
| 70 | [deskboot binary-pin warning tells an install ahead of the pin from one behind](brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md) | 1 | S | implemented | — | — |
| 71 | [upgrade-assay --to-installed: catch-up re-pin to the installed release](brief-71-upgrade-assay-to-installed-catch-up-re-pin-to-the-installed-release.md) | 2 | L | todo | — | — |
| 72 | [upgrade-assay --check-catchup: mechanical check of a pin-only catch-up PR](brief-72-upgrade-assay-check-catchup-mechanical-check-of-a-pin-only-catch-up-pr.md) | 3 | M | todo | — | — |
| 73 | [cellctl status reports desk sessions holding an older plugin bundle](brief-73-cellctl-status-reports-desk-sessions-holding-an-older-plugin-bundle.md) | 1 | M | todo | — | — |
<!-- statusgen:briefs:end -->

## Critical path
desk-tools/21 → desk-tools/23. The original chain's dependency is: brief 23's per-child
timing attaches to the ONE subprocess runner brief 21 delivers, so a second measurement is
never written. desk-tools/27 carries none: its dispatch note asked for a prerequisite on a
timing-record brief, and its Dependencies section records why that edge is not encoded —
nothing in 27 reads a perf record and every one of its Verify rows is provable with the shell's
own timer, which is how its baselines were taken. Every other brief is
independent and self-contained except the analysis rollout below. The soft ordering their
source streams carried (a version-scheme brief ahead of 01, the drain engine ahead of 02, a set
of risk-path briefs ahead of 03, the verdict payload/row-classes ahead of 04) is satisfied by
work already landed outside this stream; see each brief's Dependencies note.

The Go analysis rollout is **desk-tools/34 → desk-tools/35**: first land verified tool
acquisition, discovery and correctness lint; then reuse that runner for gosec/govulncheck and qualgen reporting. Both gates ratchet over
reviewed finding-level debt; old code is not subject to a wholesale cleanup before rollout.
The first step is proving the pinned acquisition route works on CI's runner, whose documented
network constraints rule out assuming a GitHub release-asset download. Each implementation
includes a human-applied workflow commit; a local pass does not satisfy deployed CI evidence.
These new briefs carry the scope left by closed-unmerged PR #2535 and the selections merged
in PR #2620. They do not mark desk-tools/32 implemented or resurrect its closed branch.

The secret-scan class work runs **desk-tools/61 → desk-tools/63**, with **desk-tools/62 →
desk-tools/63** and **desk-tools/62 → desk-tools/64** beside it. 63's entries need 61's registry
and 62's diff line index; 64's narrowed scope is a side filter over that same index. 61 and 64
are each `gate: human` with a decision at creation. 62 is `gate: human` at start, because it
extends the diff reader the outbound push check uses. All four decisions were ruled on #4284 on
10 November 2026. 61's admission ruling and 63's entry ruling are recorded in DR-scan-admission,
62's in DR-scan-diff-reader, and 64's in DR-secret-scan-scope. Each brief cites its record with
`design:`, so the head of this chain is now 61's and 62's code. 63 waits on both, and 64 on 62.
See "Secret-scan class — 10 November 2026" below.

The catch-up re-pin runs **desk-tools/69 → desk-tools/71 → desk-tools/72**. 69's shared
attestation verifier is the head: 71's re-pin verb and 72's review check both call it. 71 also
takes 70's release-tag order, and 73 is independent. See "Catch-up re-pin — 21 December 2026"
below.

## Dependency waves
- **Wave 1** — desk-tools/01, /02, /03, /04, /05, /06, /07, /08, /09, /10, /11, /12, /13, /14,
  /15, /16, /17, /18, /19, /20, /21, /22, /28, /29, /30, /31, /33, /34, /54, /55, /56, /57, /58, /59, /60, /61, /62, /66, /67, /69, /70, /73 (all independent; parallelizable). desk-tools/06
  is a design-direction brief: it records the direction and names a follow-on implementation
  brief-set, implementing none of it.
- **Wave 2** — desk-tools/35 (depends on desk-tools/34), desk-tools/23 (depends on desk-tools/21's one subprocess runner, which is
  present in the tree; the brief is dispatchable now), desk-tools/24 (no typed dependency —
  it is wave 2 because it reshapes the same ledger brief 23 reads the growth figures from, and
  the two are cleaner landed in sequence than in parallel), desk-tools/25 (no `depends:` edge
  at all — it is wave 2 because it is a performance change to an existing credential path
  rather than an independent feature), desk-tools/26 (no typed
  dependency — wave 2 by sequencing, not by blocking: it rewrites the gate ORDER of a
  destructive verb in `cmd/deskwt`, so it is kept out of the first wave's parallel band rather
  than made to wait on anything), and desk-tools/27 (no typed prerequisite — every deliverable
  and every Verify row in 27 is implementable and provable with the shell's own timer, which is
  how its baselines were taken). Legacy briefs 23–27 are dispatchable now; brief 35 waits for 34.
  desk-tools/63 (depends on desk-tools/61 and desk-tools/62) and desk-tools/64 (depends on
  desk-tools/62) are the secret-scan class's second wave.
  desk-tools/71 (depends on desk-tools/69 and desk-tools/70) is the catch-up re-pin's second wave.
- **Wave 3** — desk-tools/72 (depends on desk-tools/69 and desk-tools/71).
  <!-- graph: not-a-gate -->

## Design notes
- [superseded-confirmation.md](superseded-confirmation.md) — the two-role `deskclose superseded`
  lane (worker proposes, reviewer confirms or disputes, role read from the token's roster binding)
  and the brief-level semantics of "superseded" (recommendation: a brief is superseded only by a
  dated re-baseline of itself; the word stays reserved for artifacts).

## Conventions
- Verify rows must be able to fail: exit status is the assertion, counts are captured and
  gated with `[ … ]`, and `\|` is never used as a regex alternation inside a GFM table cell
  (a basic grep reads the rendered bare pipe as a literal). Use `grep -e A -e B` for
  alternation.
- The desk-tools binaries are consumed as pinned release binaries via `.assay-versions`;
  desk-tools source changes are authored here under `tools/desk/`.

## Review-efficiency follow-ons

Approved source: [workflow-efficiency spec](../../desk-workflow-efficiency-spec.md),
with [consolidation and active-work checkpoints](../../desk-workflow-efficiency-change-map.md#authored-delivery-routing).
The maintainer confirmed merge of #3322 as approval on 17 October 2026. Briefs 37–44
are implementation contracts, not delivery claims. Preserve /23–27 implementation/Evidence.

Critical path: `37 -> (38 and 39) -> (40 and 41) -> 43 -> 44`.
The smallest unblocking move is /37's independent semantic/cost fixture; the missing
complete observation and attribution were checked against current source. Building the
whole mirror, a persistent cache, or the future runtime first does not resolve this blocker.

- Wave 1: 37 (no new prerequisite).
- Wave 2: 38 and 39 after 37.
- Wave 3: 40 and 41 after 38+39; 42 after 38 runs independently.
- Wave 4: 43 after 40+41; review migration does not wait for issue projection 42.
- Wave 5: 44 after 41+42+43.

The richer phase schema, adapters and tool panel amend performance-collection/01, /02,
/07. Future serving amends forge-neutral/37–45; only its /39
public contract mapping waits for desk-tools/39 and /45 qualification for desk-tools/43–44.
The early lane has no reverse service/DB dependency. Active parser ports #3248/#3302,
proposed supervision #3325 and generic improvement #3305 are pickup checkpoints, not
assumptions of shipped behavior. Read-only release, installed caller adoption, writer
handover and control retirement are separate claims with their existing gates.


## Verification flow refresh — 2026-10-17

Checked source: 8f1206fe5eb4b4ab19f5f2f7266c515aa71f8eae. This plan authors
remaining source work; it claims no implementation, activation or rollout.

### What exists and what remains

The current owned-queue classifier is bucketAwaiting/placeAwaiting, not the old
blockerSegment/classifyAwaiting design. The board already distinguishes human gate,
implementer rework, environment-blocked, runner-pending, desk-actionable and unknown
states, with separate paused/parked handling. runGateScores still drops those facts
from its JSON rows, and throughput still counts every implemented brief as verify
depth. Export and consume the canonical meaning rather than add a second taxonomy.

The planner already suppresses unchanged failed/blocked wake receipts, preserves
partial-row holds, routes stuck flips and supports Evidence-only human work.
The remaining successful-run gap is matching accepted PASS provenance to the actual
current Verify definition and declared input revisions. A nonempty Evidence section
or a display SHA alone is insufficient.

deskevidence flip already makes a derived, lint-checked branch commit. It refuses
human/risk-bearing briefs and delegates the strict source/runner/provenance checks
to statusgen verifyflip. Preserve those checks. The remaining need is resumable
coordination after interruption, through existing authorized landing profiles.
Do not activate the default dry-run durable sink or duplicate desk-tools/30's
separate verdict-transcription migration.

Budget policies, bounded audit reads, width limits, operating-envelope preflight
and verifier admission already exist. Extend their read models and run binding;
do not reproduce old fixed throughput numbers, introduce another limiter or replace
admission with a prose assertion. Title dedupe also exists; exact verification-case
identity must complement it without suppressing genuinely distinct failures.

### Required contracts

- One versioned queue meaning is exported through the current supported command
  seam. Existing fields remain compatible. Text, JSON, board counts and consumer
  advice agree on the same classified input. Missing roots or fields stay unknown.
- Existing receipt ownership carries successful-run input identity. Reuse requires
  an accepted independent run and current table/declared-file/tool inputs. Scheduling
  reuse does not grant a lifecycle transition. The approved table-only legacy fallback
  remains explicitly incomplete rather than pretending full input coverage.
- Continuations reconcile completed effects and accepted commit/run receipts before
  retry. Keep human acceptance, Reviewed stamps, risk exclusions, publication guards
  and existing per-repository channel authority unchanged. A denied channel stops.
- Capacity is derived from current enforced meters and remaining operation cost,
  with observation time and scope. Local ledger headroom is not account-wide or
  cross-host capacity. Unknown provider evidence cannot justify widening.
- Exact case lookup reuses existing repair identity and the typed forge boundary.
  Failed or incomplete lookup creates nothing. Legacy title matching remains.
- Run prerequisites extend current preflight/admission and are checked again on
  landing. Source, declared sibling or applicable tool drift invalidates reuse.
  No implicit cluster/production probe or credential scope expansion is allowed.
- Decision purpose and final verification purpose remain distinct by default.
  Link cards and canonical IDs; never treat an earlier design ruling as final
  acceptance. A human stamp requires the existing exact authorized close path.

### Source briefs

| Brief | Remaining delivery | Wave |
|---|---|---|
| desk-tools/45 | [Expose the canonical verification queue to its consumers](brief-45-expose-the-canonical-verification-queue-to-its-consumers.md) | 1 |
| desk-tools/46 | [Reuse accepted verification inputs to stop repeated PASS dispatch](brief-46-reuse-accepted-verification-inputs-to-stop-repeated-pass-dispatch.md) | 2 |
| desk-tools/47 | [Resume interrupted Evidence landing through the existing sanctioned paths](brief-47-resume-interrupted-evidence-landing-through-the-existing-sanctioned-paths.md) | 3 |
| desk-tools/48 | [Report remaining landing capacity from the enforced budget owners](brief-48-report-remaining-landing-capacity-from-the-enforced-budget-owners.md) | 2 |
| desk-tools/49 | [Deduplicate verifier filings by their canonical work identity](brief-49-deduplicate-verifier-filings-by-their-canonical-work-identity.md) | 1 |
| desk-tools/50 | [Bind verifier environment evidence to the run admission](brief-50-bind-verifier-environment-evidence-to-the-run-admission.md) | 1 |
| desk-tools/51 | [Drive the verifier skill from the current queue and landing contract](brief-51-drive-the-verifier-skill-from-the-current-queue-and-landing-contract.md) | 4 |
| desk-tools/52 | [Link decision and verification cards without conflating their authority](brief-52-link-decision-and-verification-cards-without-conflating-their-authority.md) | 1 |

### Critical path and dependency waves

The verified head is desk-tools/45: canonical board classification and the command
seam already exist, but the seam discards ownership. Exporting it is unblocked;
there is no need to invent a framework or assume package main is importable.
Use an existing importable API only after proving caller/module compatibility.

Wave 1: /45 queue contract, /49 filing identity, /50 environment binding and /52
card purpose. Wave 2: /46 accepted PASS inputs and /48 capacity after /45.
Wave 3: /47 continuation after /46. Wave 4: /51 skill/action integration after
/45–50 and /52. Critical path: /45 → /46 → /47 → /51.

The skill is last because its actions must describe real implemented commands.
Rewriting the skill first would leave the original repeated inference problem.
Source merge is followed by a verified paired tool/skill release and separate
consumer pin adoption. Consumer workflow promotion and real human recovery acts
are outside these source PRs; no release number or activation is invented here.

### Existing ownership and acceptance

desk-tools/30 remains the separately gated verdict-transcription migration. This
plan does not activate it or replace its scope. The current branch flip and its
strict human/risk refusal remain the baseline. The closer already accepting legacy
and canonical v2 IDs is not re-authored as a missing parser feature.

The consumer qualification must cover one fresh run, an accepted unchanged PASS,
a changed declared input, interrupted/ambiguous landing, human/Evidence-only work,
an unreadable root and an exhausted budget. Each case must agree across plan text,
JSON, board and supported action. Plant a second stale-input or foreign-card case
to prove the lower guard rejects it with the planner bypassed. Record exact source,
binary/skill versions, hashes, fixture outputs and all remaining human acts.
Old dispatch and stranded-card counts are historical measurements, not current
acceptance evidence. Tests must demonstrate named PASS output so a zero-test match
cannot satisfy a Verify row. Authoring supplies these contracts; implementers and
independent verifiers supply their execution evidence later.

## Review-desk rename — 2026-10-18

Brief 53 renames the `pr-review-desk` role to `review-desk`, the same way the two earlier
role renames went: register the successor first, and keep the old name as an accepted alias
forever. The alias covers stop flags, `DESK_LOOP`, cellctl role arguments, the comms lane
list, spec role sets, worktrees and claims. The issue label values (`to:reviewer`,
`raised-by:reviewer`) do not change. Readers additionally accept the loop spellings. For at
least one release, a thin deprecated `pr-review-desk` skill redirects to `review-desk`, and a
skillslint gate fails on any new bare use of the old name. The matching change to the
maintainers' house layer is a separate brief there.

## Candidate-plus-priority planner reuse — requested 23 October 2026

See the [single contract and ranked provider-cost model](../../desk-workflow-efficiency-spec.md#21-candidate-plus-priority-planner--requested-amendment-23-october-2026)
and [owner map](../../desk-workflow-efficiency-change-map.md#candidate-plus-priority-ownership-reconciliation--23-october-2026).
Extend existing /39–40 pure observation/planning, /43 caller and /44 parity/cost work;
/42 retains issue projection ownership and /45,/51 retain verification queue/skill ownership.
No new brief IDs or generated status changes. Both prose and discrete clients consume the
same role-qualified plan; graph-execution/27 composes all five existing role evaluators.

Critical path stays /37 -> /39 -> /40 -> /43 -> /44 for the review bridge. All-five-role
runtime parity in graph-execution/27 also waits on /42, /45 and the actual prose adapter
from /43. Those edges are reciprocal. From 16 November 2026 /51 is an ordering notice there,
not a hold: verify-role parity is reported unavailable until /51’s prose adapter lands; R6
cross-window reuse follows its own route.
Completed Evidence remains intact. A modified active assignment is rebound only through its
owner checkpoint; authoring this amendment does not replace its current contract.

## Operate is human, and the gate ladder — 27 October 2026

Brief 60 is the public half of a downstream house's plan item. Its house-side check (a site-copy
rule that refuses a page claiming a gate relaxation no ladder rung backs) has already landed
downstream. What remains lives here: a short normative subsection in `spec/lifecycle-v1.md`
§9 stating what an agent fleet may own and what stays human, a gate ladder with every
threshold recorded as `not set`, and a review finding class, "claims a relaxation", that blocks
a change asserting a widening the ladder does not back. The rung row is a fixed contract
because downstream tools parse it. It is `gate: human` with a creation-time decision, and
nothing in it changes any gate's behaviour.

## Fixed-delivery completion amendment — 2026-10-27

Use the [controlling proposal and owner map](../../proposals/fixed-delivery-verification/README.md#ownership-assignments-made-in-this-pr).
The earlier flow-refresh waves are the 2026-10-17 snapshot; current typed dependencies
include statusgen's admitted fixed-delivery contract. /45, /49 and /50 are already in
v1.0.63 source ancestry and owe their existing independent acceptance/integration rather
than duplicate implementation. /46, /47 and /51 remain unfinished and are amended here.

```text
statusgen/36 -> /37 -> desk-tools/46 -> desk-tools/47 -> desk-tools/51
statusgen/36 -> /37 -> /29 ------------------------> desk-tools/51
statusgen/37 -> /38 -------------------------------> desk-tools/51 -> handoff/06
```

/46 also retains /45; /51 retains /45–50 and /52. /46 is wave 3 after /37, /47 wave 4,
and /51 wave 5 after its actual tool/context dependencies. /48 capacity and /52 card
purpose remain declared prerequisites; no second limiter or approval meaning is added.
/47 also unblocks handoff/02's durable recovery and statusgen/35's historical corpus;
/46 unblocks handoff/05's exact-subject recheck. /51's tools/skill version qualification
feeds handoff/06 rather than an additional qualification stage.

/46 owns accepted D/A/run scheduling identity, /47 remaining sanctioned effects, and
/51 the released context-versus-tests lane/action contract. The ready-flip code and
authoring integration belong to amended statusgen/29 and existing PR 4139. Review owns
context readiness; Verify accepts the admitted delivery; existing CI owns main health.
Human/risk, custody and activation limits remain. No actual implementation or dispatch
occurs here, and original Verify tables and Evidence remain unchanged.

## Secret-scan class — 10 November 2026

Seeded by the error-class issue #4284: the shared secret scan clears benign shapes by enumerated
exception. The high-entropy loop refuses every run of 32 or more base64-alphabet characters, then
admits a run when one of 14 hand-ordered predicates, 3 whole-artifact grammars or 7 closed word
lists recognises it. The record holds ten widenings since August (#750, #883, #966, #1161, #1643,
#2036, #4077 among them), and three narrowings that had to follow (one after #1643 admitted eight
synthetic credentials at its head). Eight false-positive issues are still open: #929, #1642,
#2321, #3196, #4723, #5257, #5825 and #5974. A second mechanism sits beside the first: the
whole-artifact grammars (go.sum, SRI, sops) only work on a whole document, and a diff fragment is
never one, which is #5257. The literal credential arms (#5332, #5348, #5320 are recent ones) are
not exemptions and stay outside every change below.

| Brief | What it does | Gate |
|---|---|---|
| [61](brief-61-benign-shape-registry.md) | Moves every existing admission, unchanged, into one declared registry, where each entry names its bounding refusals. A recorded-verdict golden, run on the old and new trees, proves nothing changed. | human, at creation; ruled option 1: https://github.com/medici-finance/assay/issues/4284#issuecomment-6774184501 |
| [62](brief-62-diff-finding-file-line.md) | Reports a branch-diff refusal as file, line and side, not its line in the stripped diff (#3196 part 2; the deskevidence precedent is #3283, closed by #3300). No verdict changes. | human, at start; ruled option 1: https://github.com/medici-finance/assay/issues/4284#issuecomment-6774271356 |
| [63](brief-63-registry-acceptance-shapes.md) | Adds the open shapes as entries, each with paired refusals: go build-info hashes (#4723), platform-suffixed digest assignments (#2321), sops armor anchored to its file (#5257), Kubernetes qualified keys and `+`-joined identifiers (#1642, #2009). It adds an entropy cap to word-shaped admission (#4097) and keeps labelled 32-hex digests refused per the ruling on #3280 (#3196 part 1, guidance on #5156). The ruling adopts no vendor-example allowlist (#929 part 2). | human, at start; ruled option 1: https://github.com/medici-finance/assay/issues/4284#issuecomment-6774321215 |
| [64](brief-64-diff-scan-scope.md) | Pins which diff lines the scan reads (#929 part 1, #1642): added and removed lines, with unchanged context skipped only when the diff's base is proven to be on the remote, and scanned in full otherwise. | human, at creation; ruled option 2: https://github.com/medici-finance/assay/issues/4284#issuecomment-6774347835 |

Builds on, without duplicating: desk-tools/14 (corpus and `--explain`), desktools-v2/10 (one
outbound check that moves existing scans and drops none), desktools-v2/14 (the regression
floor), and build-less-brittle/07 and /10 (one implementation per meaning; the scan's ceiling
stays 1). #6062 (closing #6060) documented the remote check's full-diff breadth, which 64's ruling keeps.
#6063 (closing #6059) fixed the override form the refusal names. The worker change for the
`KEY=<value>` shape (#1642's latest occurrence, #5825, #5974) is not duplicated: it becomes one
registry entry. The sibling class fix for a different scanner (#5142, draft #3350) is cited and
not folded in.

## Structured Verify disposition — 16 November 2026

Brief 65 was withdrawn on 2026-12-22 (#9609) and will not be built. This section records why it was
written.

On 16 November 2026 the implemented-to-verified flip (`statusgen verifyflip`, and the reconcile fold
through the same reader) refused when the credited run's Evidence read HELD or could-not-check on a
row not marked deferred. It found those words in free prose, behind six exclusion rules in
`statusgen/heldscope.go`. #6638, merged that day, added a seventh for quoted output and named the
residual it left: a prose count such as "Could-not-check (3)". The source was the driver's ruling on
the originating house issue, which asked the gate to read a structured disposition instead of prose.
`statusgen/49` later moved the flip to the Result cell, and #9656 completed that reading
(#9653).

| Brief | What it does | Gate |
|---|---|---|
| [65](brief-65-structured-verify-disposition.md) | Proposed: `verifyrun` writes a `disp=` field into each witness Result cell (pass, fail, held, could-not-check, or deferred with an issue reference), and the flip reads that field. A missing, unknown or contradictory field refuses as could-not-check. Runs without the field keep the prose rules until 2027-01-31, then refuse. | withdrawn 2026-12-22: `statusgen/49` made the flip read the Result cell (completed by #9656), and `statusgen/52` moves the other readers |

Close-verify, the card emitter and autoflip keep the prose rules until `statusgen/52` lands.

## Pinned verdict-transcriber trust anchors — 22 November 2026

The verdict transcriber (`statusgen --transcribe-verdict`) decides whom to believe from three
values it reads out of the repository's Actions configuration: the blessing login, the verifier
role binding and the verifier public key. Anyone who can write that configuration can change all
three in one step, and the change shows in neither the tree nor a review. desk-tools/30 recorded
that as an accepted residual and named the pin as the follow-up. #2354 asks for it.

| Brief | What it does | Gate |
|---|---|---|
| [67](brief-67-pin-the-verdict-transcriber-s-trust-anchors-in-a-committed-file.md) | Adds a committed file on main holding the three anchors. The transcriber reads it first and refuses, naming the anchor, when the Actions copy is set and differs. The Actions read stays as the fallback for an installation with no file, and the report says which source was used. The path, where the equality check runs and whether the file needs an owner rule are the open questions. The trusted-login list and the other bot slugs stay Actions configuration | human, decision at creation: it changes where a trust control reads its anchors from |

This brief narrows one residual and does not claim to remove the trust boundary. It moves it from
"write access to Actions configuration" to "a merged pull request that edits the file".

## Cross-repository item resolver — 23 November 2026

A brief can be tracked in one repository and deliver into another. Each desk verb chose between
the two on its own, so every fix aligned one verb while the next still read the other repository.
#6274 records the class: a decision hold that read the deliverable, a verifier association and
wake reader that could not find a deliverable with no streams, and an outcome record that could
not read its own Evidence commit (fixed separately by #7492).

| Brief | What it does | Gate |
|---|---|---|
| [68](brief-68-one-tracking-deliverable-resolver-for-desk-verbs.md) | Adds `ItemRepos`, which names the tracking and deliverable repository for each role, and `CheckoutForRepo`, which finds a repository's checkout from `DESK_ROOTS`, then `DESK_CHECKOUTS`, then the sibling directory, and proves it by origin. Moves the decision hold, the verifier association and the wake reader onto it. The remaining verbs are listed as follow-ups F1 to F7 in the brief | model: it changes which repository a verb reads and weakens no control |

## Catch-up re-pin — 21 December 2026

Several cells can run on one machine and share one desk-tools install. When a second cell on the
same machine installs a newer release, this cell's desks already run it, but this cell's repo
still pins the old one. #9460 proposed four pieces of work, and this set scopes them against the
code on main. `upgrade-assay` already re-pins `.assay-versions` to a named umbrella with digests
taken from `checksums.txt`, so no hash is typed on that path today. `cellctl cycle` already
drains, syncs and restarts a role. The briefs add what is missing on top of those two verbs.

| Brief | What it does | Gate |
|---|---|---|
| [69](brief-69-shared-release-attestation-verifier-for-upgrade-assay-s-fetched-checksums.md) | Moves deskinstall's Sigstore verifier into a shared package and runs it on every `checksums.txt` that upgrade-assay fetches, bound to the requested tag (new exit 11) | model: no control is weakened; a check is added |
| [70](brief-70-deskboot-binary-pin-warning-tells-an-install-ahead-of-the-pin-from-one-behind.md) | Adds `deskkit.CompareReleaseTags`; deskboot's binary-pin WARN says whether the install is ahead of or behind the pin and names the right remedy for each | human: customer: yes; the change reaches deskkit, the gate package |
| [71](brief-71-upgrade-assay-to-installed-catch-up-re-pin-to-the-installed-release.md) | `upgrade-assay --to-installed --fetch`: takes the target from the binary's release stamp, refuses dev, hotfix, behind and a span with a migration (exit 12), rewrites the pin lines and the committed plugin ref, runs the pin check, and writes a receipt for the PR body. The verb opens no PR; the skill opens a draft with `deskpr` | human: customer: yes; the change reaches deskkit, the gate package |
| [72](brief-72-upgrade-assay-check-catchup-mechanical-check-of-a-pin-only-catch-up-pr.md) | `upgrade-assay --check-catchup`: the reviewer recomputes the PR's two files from its base and the attested `checksums.txt` for the reviewer's own tag and compares bytes. Any other file, or a span with a migration, is exit 13 (ordinary review). The review-desk skill gains a subsection. The merge stays human | model |
| [73](brief-73-cellctl-status-reports-desk-sessions-holding-an-older-plugin-bundle.md) | Records the plugin bundle each desk session loads at launch, and `cellctl status` reports running roles whose bundle is behind the pin, naming `cellctl cycle <cell> <role>`, or ahead of it | model |

**Reshaped from the proposal.** Item 1 is split. The attestation check is its own brief (69),
because the only verifier sits in deskinstall's `package main` and cannot be imported. The verb
also does not open the PR: upgrade-assay's skill records that the verb "deliberately never pushes
or opens a PR", so the skill step opens it with `deskpr`. Item 4 is reshaped: `cellctl cycle`
already relaunches a role at the pin, and the gap is only the launch-time record and the report.

**Critical path: 69 → 71 → 72.** I verified that desk-tools/69 is the real head by reading
deskinstall's `attest.go`, before 69 moved it to `tools/desk/internal/releaseattest/attest.go`. Its
first line was `package main`, and its header said "There is no flag that skips this check". That
showed the one verifier that the catch-up verb must call was in a package no other command could
import. Brief 71 cannot carry its mandatory
attestation check until 69 lands. 70 and 73 are independent; 71 also takes 70's comparator.

- Wave 1: 69, 70, 73.
- Wave 2: 71, after 69 and 70.
- Wave 3: 72, after 69 and 71.
