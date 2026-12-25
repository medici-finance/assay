---
brief: assay:assay:desk-supervision:31
title: Persist CI check results the desk tools already read
why: >-
  The desk tools read every pull request's CI results many times a day to decide what to flip,
  review or report, then throw them away. So no one can later ask "which checks flake, how often,
  and how long do they take?" or "did a PR that went red twice also fail verify?". Keeping one
  small local line per finished check run, taken from reads the tools already make, answers those
  questions at no extra forge cost.
wave: 0
depends: []
unblocks: ["desk-supervision/35"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 2
authored: 2026-10-06 by an ad-hoc authoring session for the driver (pipeline analysis records)
exec-tier: strong
exec-tier-why: >-
  (b) one decorator change reaches every desk tool that reads CI, and the attempt key must agree
  between two different forge read shapes (REST check-runs and the GraphQL rollup); (c) the
  recorder sits on the read path of flip and board decisions, so a recorder that blocks, panics or
  alters the returned value would change a gate verdict while every happy-path test stays green.
domain: complicated
outcome: none
sources:
  - "docs/streams/desk-supervision/README.md — the records-for-later-analysis set (desk-supervision/28–35); this brief is the CI-check-history record"
  - "research note (driver-held, 2026-10-06): an independent review of the pipeline's records found CI results are read but never kept, so per-check flake rate and duration cannot be computed, and CI history cannot be joined to review rounds or verify outcomes"
  - "docs/streams/desk-supervision/brief-27-verify-outcome-join-keys.md — the join-key convention (repo + PR + head SHA) this record shares"
  - "freshness-checked 2026-10-06 @ 1fbf1153f (origin/main): no CI-result persistence exists — every check read in tools/desk goes through deskkit Forge.ChecksAtHead (tools/desk/internal/deskkit/forge.go:1499) or the rollup carried on ListOpenChanges / ReviewQueueSnapshot (forge.go:724-760, forge_github.go:692, :719, :827-858), and the results are only reduced to in-memory verdicts"
consumers:
  - "tools/desk/internal/deskkit/cicheckhistory.go (record type, writer, reader): fixed-here (added, with cicheckhistory_test.go and cicheckhistory-mutations.json)"
  - "tools/desk/internal/deskkit/outboundforge.go (the single Forge decorator gains three recording read overrides; header classification comment): fixed-here"
  - "tools/desk/internal/deskkit/forge.go (RollupNode gains ID): fixed-here"
  - "tools/desk/internal/deskkit/forge_github.go (both rollup queries select databaseId; ghOpenChange maps it): fixed-here (the review-queue golden fixture re-pins the query string)"
  - "tools/desk/internal/deskkit/outbound_test.go (obClass table, if it must name the overridden reads): out-of-scope (obClass already classifies ChecksAtHead, ListOpenChanges and ReviewQueueSnapshot as reads, and no write method is added, so the table needs no edit)"
  - "tools/desk/internal/deskkit/ci-check-v1.md (canonical record schema; homed beside the code, not in this stream, because the shipped tools/desk tree may name no withheld stream path and the row-7 test reads the doc): fixed-here (added)"
  - "tools/desk/README.md (a short 'CI check history' paragraph linking the schema): fixed-here (a Runtime state bullet)"
  - "docs/records-and-retention.md (lists the new record): follow-up desk-supervision/35"
  - "tools/desk/cmd/deskflip, deskboard, deskpost, deskautolane, deskmonitor, deskroster, deskdisposition (the CI readers): out-of-scope (they read through the Forge that ResolveForge returns, so they gain recording without a code change; their returned values are unchanged — Verify row 5 proves it)"
  - "tools/desk/internal/deskkit/forge_gitlab.go: out-of-scope (its ChecksAtHead and rollup already populate the fields the record needs; a GitLab CheckRun with no ID falls back to the timestamp attempt key defined in Task 2; its head-pipeline status keeps the pipeline's creation stamp across a retry, which the conclusion in the dedupe key covers — see ci-check-v1.md, Attempt key)"
  - "statusgen/autonomy.go (shells out to `gh pr view --json statusCheckRollup` over merged PRs): out-of-scope (a separate binary outside the desk Forge seam, reading a retrospective window; adding a second writer there would split the record — deferred to an unauthored follow-up if its window proves useful)"
---

# Brief 31 — Persist CI check results the desk tools already read

## Context
files:
- **add** `tools/desk/internal/deskkit/cicheckhistory.go` (planned) + `cicheckhistory_test.go` (planned) — the `CICheckRecord` type, the writer `recordCIChecks`, the reader `LoadCIChecks`.
- **edit** `tools/desk/internal/deskkit/outboundforge.go` — `*outboundForge` overrides `ChecksAtHead`, `ListOpenChanges`, `ReviewQueueSnapshot`: delegate, then record on success. Update the header's classification comment.
- **edit** `tools/desk/internal/deskkit/forge.go` — `RollupNode` gains `ID string` (same meaning and rendering as `CheckRun.ID`, via `checkRunID`).
- **edit** `tools/desk/internal/deskkit/forge_github.go` — add `databaseId` to the `...on CheckRun{…}` selection of `ghOpenChangesQuery` and `ghReviewQueueQuery`; decode and map it in `ghOpenChange`.
- **edit** `tools/desk/internal/deskkit/outbound_test.go` — only if `obClass` must name an overridden read.
- **add** `tools/desk/internal/deskkit/ci-check-v1.md` (planned) — the canonical record schema. Homed beside the code rather than in this stream: the shipped tools/desk tree may not name a withheld stream path (the corpus guard), and the row-7 test and the README both reference the doc.
- **edit** `tools/desk/README.md` — one paragraph: what is recorded, where, and the schema link.
- **add** `changelog/desk-supervision-31.md` (planned).

facts:
- One construction site: `deskkit.ResolveForge` (`tools/desk/internal/deskkit/forgeresolve.go:743-775`) returns every backend wrapped by `OutboundChecked` (`outboundforge.go:39`); `TestForgeSingleConstructionSite` (`forgeresolve_test.go:285`) pins it and the forgeban rule stops cmd packages from building a backend. The decorator is therefore the ONE choke point every desk reader passes through.
- CI reads in the desk tools, all through that Forge (checked 2026-10-06 @ 1fbf1153f):
  `ChecksAtHead` — deskflip `checksAtHeadOnce` (`tools/desk/cmd/deskflip/flip.go:1761`), deskpost `combinedStatusAt`/`checkRunsAt` (`tools/desk/cmd/deskpost/forgeclient.go:257-288`), deskautolane (`tools/desk/cmd/deskautolane/lane.go:373`, `:885`), deskboard health and zero-CI (`tools/desk/cmd/deskboard/health.go:171`, `zeroci.go:239`);
  rollup on `ListOpenChanges` / `ReviewQueueSnapshot` — deskboard (`board.go:207`, `:282`), deskmonitor (`pr.go:100`), deskroster (`roster.go:304`), deskdisposition (`verbs.go:257`).
- Shapes: `ChecksAtHead` (`forge.go:388`) carries `Statuses []StatusContext` (`forge.go:343`: State, Context, CreatedAt) AND `CheckRuns []CheckRun` (`forge.go:355`: ID, Name, Status, Conclusion, StartedAt, CompletedAt). `RollupNode` (`forge.go:724`) unions both (Typename `CheckRun` | `StatusContext`) and today has NO ID; `OpenChange` (`forge.go:744`) carries Number and HeadSHA for the rollup.
- A commit-status gate (any CI that posts a commit status rather than a check run — e.g. a required external scanner) arrives ONLY as a `StatusContext`; a record that keeps check runs alone misses it.
- `CheckRun.ID` is per EXECUTION: a re-run of the same named check is a new ID (`forge.go:356-364`). GitHub's combined-status endpoint returns the latest status per context, so for a status the only handle is `CreatedAt` — and it identifies the status OBJECT, not one execution: GitLab's head-pipeline status keeps the pipeline's stamp when a job inside it is retried, so the dedupe key also carries the conclusion (review finding B1).
- Local state dir: `deskDir()` (`tools/desk/internal/deskkit/killswitch.go:65`) = `~/.config/assay/` (or the test override); the audit log is `audit.jsonl` there with daily rotation `rotateIfNeeded` (`audit.go:172`) and `segmentPattern` (`audit.go:101`) matching only `audit.jsonl.<date>` — a new `ci-checks.jsonl` cannot be swept into audit segments.
- `dispatch_ref` as defined by desk-supervision/28 is NOT known at a CI read; this record joins by `repo` + `head_sha` (+ `pr` when the read carried one).
- single-point-of-failure: the decorator override — if a future change returns a Forge that bypasses `OutboundChecked`, recording silently stops. Backed by `TestForgeSingleConstructionSite` (an independent static test of the construction site) and by Verify row 6 (a real tool run must leave records).

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Schema doc** `ci-check-v1.md`: one JSON object per line, fields exactly —
   `schema` (`"ci-check-v1"`), `observed_at` (RFC3339 UTC, when the tool read it), `tool`
   (`CanonicalToolKeyOr` of the running binary), `repo` (`owner/name`), `head_sha`, `pr` (int,
   omitted when the read carried no PR), `kind` (`check-run` | `status`), `name` (check name or
   status context), `attempt`, `conclusion` (lowercased forge value), `started_at`,
   `completed_at` (RFC3339 or omitted), `duration_s` (int, check-run only, omitted when either
   stamp is missing). State the dedupe key `(repo, head_sha, kind, name, attempt, conclusion)`, the
   never-collected list (step 6), retention (step 5) and that it is local operational state, never
   committed.
2. **Attempt key.** check-run: `CheckRun.ID` / `RollupNode.ID` when non-empty, else
   `t:<started_at>`; status: `t:<created_at>`. An entry with no usable key is not recorded. Add
   `databaseId` to the CheckRun fragment of both GraphQL rollup queries and map it through
   `checkRunID` into `RollupNode.ID`, so the REST and GraphQL reads of one run produce the SAME key.
   This adds a field to an existing request, never a request.
3. **Only terminal results.** Record a check-run only when `status == completed`; a status only
   when `state` is `success`, `failure` or `error`. Pending/queued/expected entries and the GitLab
   `GitLabRollupUnmapped` sentinel are skipped (they would later conflict with the same key).
4. **Recorder in the decorator.** `*outboundForge` overrides `ChecksAtHead(repo, sha)`,
   `ListOpenChanges(repo)` and `ReviewQueueSnapshot(repo)`: call the inner method, and ONLY when
   it returns no error, hand the entries to `recordCIChecks` (head SHA = `sha` for ChecksAtHead,
   `OpenChange.HeadSHA` + `Number` for rollups). The overrides return the inner result and error
   UNCHANGED — the same pointer, never a copy — and recording is best-effort: a write failure,
   lock timeout or panic inside the recorder (recovered) never changes the return value or adds
   latency beyond a bounded lock wait (≤ 2 s, then the batch is dropped with one stderr line per
   process). The recorder makes NO forge call.
5. **Writer + dedupe (two layers).** `recordCIChecks` appends to `<deskDir>/ci-checks.jsonl`
   (dir 0700, file 0600) under its own lock file `ci-checks.lock`; it skips keys already written by
   this process (in-memory set) or present in the live file (read under the lock), and rotates the
   live file daily to `ci-checks.jsonl.<YYYY-MM-DD>` by the same rule as `rotateIfNeeded`. The tools
   never delete segments (retention = the adopter's; say so in the schema doc). `LoadCIChecks`
   reads all segments and dedupes again on the key, so a cross-day or cross-process duplicate on
   disk never reaches an analysis.
6. **Never collected** (enforced by the record type having no such field): check output, title,
   summary, annotations, log text, details/target URLs, the actor or app that posted it, any
   session transcript; no per-person field at all. Names and conclusions only.
7. **Docs + changelog.** `tools/desk/README.md` paragraph; changelog fragment (bullets: the record,
   its location, that it costs no extra forge reads).

## Verify (executable — no prose-only DoD items)
| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | exit 0 | check:ci |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | exit 0; a fake inner Forge serves one completed check run, one queued check run, one `success` status context and one `pending` status at one head; exactly two records land, one `kind:"check-run"` with `duration_s` and one `kind:"status"` | check:ci |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | exit 0; subtests: the same run read twice by ChecksAtHead → one line; read once by ChecksAtHead and once via the ListOpenChanges rollup → one line (same attempt key); a re-run (new ID, same name) → two lines; a duplicate written across a day rotation → `LoadCIChecks` returns one | check:ci +mutation |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | exit 0; a `GitHubForge` against an `httptest` server is called through `OutboundChecked` for ChecksAtHead, ListOpenChanges and ReviewQueueSnapshot; the server's request count is identical with the recorder enabled and with the state dir unwritable, and records land in the enabled case | check:ci +mutation |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | exit 0; subtests: unwritable state dir, held lock, recorder panic → each override returns the inner result pointer and error unchanged; an inner read error → no record and the same error returned | check:ci +mutation |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | exit 0; a deskflip run whose Forge comes from the production construction path (`OutboundChecked` over a fake inner backend, state dir overridden) leaves records for the head it evaluated, and its verdict equals the verdict with recording disabled | check:ci +flow |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | exit 0; reflection over `CICheckRecord`'s JSON tags equals exactly the field list in `ci-check-v1.md` (the test reads the doc's field table), so adding an output/URL/actor field fails | check:ci +mutation |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | exit 0 (the choke point the recorder relies on is still the only construction site) | check:ci +neighbour |
| 9 | `o=$(mktemp) && statusgen --root . --consumers --brief desk-supervision/31 --delivery ccc4318c397d7f7ca1a07f1bab445285a04a5a97 --base 69ca08c699a1fec7d76dace08859578d262b4ec0 > "$o" 2>&1; s=$?; grep -e '^summary: ' -e DISPROVED -e COULD-NOT "$o"; test $s -eq 0 && grep -q -E -e '^summary: [1-9][0-9]* corroborated, 0 disproved' "$o"` | exit 0; the summary line reads at least one corroborated and 0 disproved. Claim, as first written: (every `consumers:` routing above is corroborated by the implementation diff) | check:ci |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` (on a desk machine after one `deskboard` run on the built binary) | at least one line; for one printed `<repo> <attempt> <conclusion>` triple, `gh api repos/<repo>/check-runs/<attempt> --jq .conclusion` prints that same conclusion and `--jq .head_sha` equals the record's `head_sha` | gate:model +dereference |

Pre-mortem → detection map:

| Failure mode | Caught by |
|---|---|
| Commit-status gates are silently dropped (only check runs recorded) | row 2 |
| REST and GraphQL reads of one run produce different keys, doubling every record | row 3 (cross-shape subtest) |
| A pending run is recorded, then its completed result is deduped away | row 2 (pending skipped) + row 3 |
| Recording adds a forge call (e.g. fetching run details to fill duration) | row 4 |
| A full disk or held lock makes a flip/board verdict fail or change | row 5 + row 6 |
| A reader path bypasses the decorator, so nothing is ever recorded | row 6 (real flip path) + row 8 |
| Someone later adds a URL, output or actor field | row 7 |
| Records claim a conclusion the forge never reported | row 10 |
| A recorded check name itself carries sensitive text | review-only — names are repo CI configuration, already visible to anyone who can read the PR; the file is local 0600 |

## Acceptance amendment — 2026-12-25 (version 2)

Version 2 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 9 (Command+Expect).** Pinned to the delivery commit and its parent, because without them the tool compares with a moving base; it attests the delivery itself so it cannot fail on the old code.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
### Non-implementer verification — 2026-10-11

**VERIFY: BLOCKED** — no complete Verify row satisfied. Rows 1–9 are explicitly unrun because the required Linux network-off sandbox is unavailable on Darwin. Row 10's local command exited 0, but its prescribed deskboard prerequisite and forge conclusion/head-SHA dereference were not executed under the offline envelope; its Expect is therefore could-not-check. Status remains implemented. Environment action: [assay#2665](https://github.com/medici-finance/assay/issues/2665).

The execution witness below is preserved verbatim. Its row-10 `pass exit=0` reports only the local command's exit status, not satisfaction of the prose Expect. This verifier does not promote that partial witness to a row PASS.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:7b738072b6d5 | 2026-10-11 | assay-verifier-app[bot] @ 18d752a4c931 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#2661 run=73fde6bd3efe63e15f88ac990329822b65f6c21bfa5bf85a52700f2dda451a35 source=18d752a4c9318e27bcfd49fa44f9cfb62923b691 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=gpt-6.1-sol tier=any

Grounded expectations from the brief and pre-implementation base: preserve 13 fields only; terminal run/status records; shared REST/GraphQL attempts; unchanged decorator results/errors; no extra forge reads; best-effort bounded recording; private modes; two-layer write dedupe and all-segment read dedupe; daily UTC rotation without deletion. The merged specification adds conclusion to the base dedupe key to retain a GitLab status object's changed terminal result.

Rows 2–3, 4–5 and 6–8 received independent sub-verifications grounded only in their assigned brief/rows. Their tests and mutations remain explicitly unrun on this host. Static coverage is supporting review, not execution evidence.

Static check-definition finding for row 3: its rerun fixture changes both ID and conclusion; because the key includes conclusion, the selected case cannot isolate distinct-ID dedupe. Filed [assay#2667](https://github.com/medici-finance/assay/issues/2667). No mutation result or implementation failure is inferred. Row 5's held-lock test overrides the wait to 100 ms; after the first override times out, the other two exercise the recorder's disabled latch. Those limitations do not establish production timing from this unrun pass.

Risk enumeration covered every changed Go literal occurrence in delivering commit ccc4318c397d7f7ca1a07f1bab445285a04a5a97, including test fixtures, plus the Task's schema/kind/attempt/terminal-state/file/mode/time literals. Runtime values include CICheckSchema="ci-check-v1" (line 47), kinds="check-run"/"status" (52–53), files="ci-checks.jsonl"/"ci-checks.lock" (55–56), ciMaxWriteLine=64<<10 (61), ciMaxReadLine=1<<20 (64), key separator="\x1f" (97), ciLockWait=2*time.Second (104), ciRecorderEnabled=true (106), terminal status="completed" (202), attempt prefix="t:" (210,231), terminal states="success"/"failure"/"error" (228), absent PR=0 (252), rollup tags="StatusContext"/"CheckRun" (281,283), modes=0o700/0o600 (375,426,470), permission mask=0o077 (449), lock polling=10*time.Millisecond (488), exact segment regex (494), date format="2006-01-02" (505), suffix start=1 (507), reader buffer=64*1024 (528), 13 JSON field tags (71–86), and the GraphQL databaseId selection/mapping. Locations without a path refer to tools/desk/internal/deskkit/cicheckhistory.go.

Ranking: privacy modes and removal of other-user permission bits rank first because disclosure cannot be undone. Schema, kind, attempt and delimiter values rank next as analysis-integrity identifiers; the Task defines their vocabulary and shared attempt meaning. Size bounds, 2-second lock wait and 10-ms polling are reversible operational knobs and rank last; their exact tuning needs no irreversible-value derivation. Test vectors and formatting literals do not authorize an external act.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 requires 0700; owner alone can list/write/traverse the operational record directory.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 requires 0600; owner alone can read/write records, with the same 0o600 creation mode on the lock at line 470.
RISK-VALUE: DERIVED — other-user permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 selects all group/other permission bits; clearing it at line 450 removes those readers without granting new owner permissions.

### Non-implementer verification — 2026-10-15

Dispatched non-implementer verifier, detached at merged main source 8efe5579d9253813835db650d45180eea76cf33e; execution window 2026-10-15 03:55Z to 04:46Z UTC; darwin/arm64, go 1.27.2, offline (KUBECONFIG=/dev/null, GOPROXY=off, GOFLAGS=-mod=readonly); HOME, GOCACHE and TMPDIR pointed at scratch directories outside the verified tree. Delivering change: medici-finance/assay#2423, squash-merged as ccc4318c397d7f7ca1a07f1bab445285a04a5a97 (parent 69ca08c699a1). Expectations were written from the brief text before any diff or test was read; rows 2–8 each ran as an isolated single-row invocation.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | exit 0 | exit 1 on all three runs. Final uncontended run (04:30Z–04:41Z): 68 packages ok, 3 without tests, one failure — internal/deskkit TestGuardStopFlags, subtest "HEARTBEAT exactly at boundary → not stale" (1.10s): "HEARTBEAT stale (age 24h0m0s > 24h0m0s), want nil". That test was last changed 2026-09-24 and its files are outside the delivering diff; it leaves 1s of wall-clock headroom, Guard() takes about 0.3s alone and over 1s under full-suite parallel load; the same test passed 5 of 5 with -count=5 alone. Earlier runs also failed on Unix-socket bind (scratch TMPDIR path beyond the darwin socket-path limit; all pass with a short TMPDIR) and once on cmd/deskwt hitting the default 10m package timeout under load (it passes alone in 489s and in the final run in 498s). cmd/deskflip ok. | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | exit 0; 2 records from 4 entries (completed run with duration_s, success status) | exit 0; "--- PASS: TestCICheckHistory_RecordsBothKinds (0.00s)"; the fixture serves a completed run, a queued run, a success status and a pending status, and asserts exactly 2 records, run duration_s = 90 (10:00:00 to 10:01:30) and no duration_s on the status | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | exit 0; four dedupe subtests | exit 0; "--- PASS: TestCICheckHistory_Dedupe (0.01s)" with subtests same run read twice is one line, REST and GraphQL reads of one run share a key, a re-run is a new attempt, a duplicate across a day rotation loads once — all PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | exit 0; equal request counts for the three reads | exit 0; "--- PASS: TestCICheckHistory_NoExtraForgeReads (0.01s)" with subtests ChecksAtHead, ListOpenChanges, ReviewQueueSnapshot all PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | exit 0; four failure subtests | exit 0; "--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure (0.11s)" with subtests unwritable state dir, held lock (0.11s), recorder panic, inner read error all PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | exit 0; records left, verdict equal with recording off | exit 0; "--- PASS: TestFlip_LeavesCICheckRecords (3.18s)" with green head flips and red head is refused, each in recording and not recording variants, all PASS | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | exit 0; JSON tags equal the schema doc field table | exit 0; "--- PASS: TestCICheckRecord_NoFreeTextFields (0.00s)"; the record type carries exactly the 13 Task-1 tags (schema, observed_at, tool, repo, head_sha, pr, kind, name, attempt, conclusion, started_at, completed_at, duration_s) | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | exit 0 | exit 0; "--- PASS: TestForgeSingleConstructionSite (0.45s)" | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 9 | `statusgen --consumers --root .` | exit 0; consumers routings corroborated | exit 0 (statusgen v1.0.42); "consumers: no brief files in the diff against 8efe5579d925 — nothing to corroborate", so on merged main the row is vacuous. Supporting run with --base set to the delivering commit's parent and --brief desk-supervision/31: 6 CORROBORATED (every fixed-here entry), 4 UNCHECKED (out-of-scope and follow-up judgements), 1 DISPROVED (forge_gitlab.go out-of-scope), exit 1. The DISPROVED entry comes from three later commits in that range; the delivering commit's own 13 paths do not include forge_gitlab.go, so its out-of-scope claim holds for the delivering change. | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` (on a desk machine after one `deskboard` run on the built binary) | at least one line; forge dereference matches conclusion and head_sha | could-not-check: unrun. The prerequisite deskboard run and the check-runs dereference both read the live forge, which the offline verifier envelope forbids, and a read-only probe of the local record file was refused by this session's permission layer. Re-run on a desk machine with forge read access: run deskboard once on the built binary, run the row's jq command, then for one printed triple run gh api repos/REPO/check-runs/ATTEMPT --jq .conclusion and --jq .head_sha and compare. | 2026-10-15 | assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk) (on-behalf-of human:ian) |

Supporting mutation check (rows 2–7, class +mutation): the shipped manifest's test command was run against an archived copy of the verified source outside the verified tree. Baseline exit 0; the CONTROL mutation (recorder never runs) was killed; 31 of 31 mutations were killed, 0 survived, and every one applied exactly once.

Risk enumeration covered the literals in the record writer at the verified source; that file is unchanged since the delivering commit. Values: CICheckSchema = "ci-check-v1" (line 47); kinds "check-run" / "status" (52–53); files "ci-checks.jsonl" / "ci-checks.lock" (55–56); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); dedupe key (repo, head_sha, kind, name, attempt, conclusion) joined by "\x1f" (97); ciLockWait = 2 * time.Second (104); ciRecorderEnabled = true (106); terminal run status "completed" (202); attempt prefix "t:" (210, 231); terminal states "success" / "failure" / "error" (228); modes 0o700 (375), 0o600 (426, 470), mask 0o077 (449–450); lock poll 10 * time.Millisecond (488); segment regex (494); date layout "2006-01-02" (505); reader buffer 64 * 1024 (528). The GraphQL CheckRun selection adds databaseId to both rollup queries in forge_github.go (lines 738 and 768) and maps it through checkRunID at line 902. Locations without a file name are in tools/desk/internal/deskkit/cicheckhistory.go. Ranking: the file and directory modes rank first, because a record disclosed to other local users cannot be recalled. Schema, kind, attempt and key values rank next: they protect analysis integrity and are reversible by a schema bump. The size caps, the 2s lock wait (within the brief's 2s ceiling) and the poll interval are reversible operational knobs and rank last.

**VERIFY: BLOCKED** — 8 of 10 rows satisfied (2–9). Row 1 checked-failed on a timing-sensitive killswitch test outside the delivering diff, which fails under full-suite load on this host (check-definition / environment, not a brief-31 defect). Row 10 is could-not-check under the offline envelope and needs a forge-connected desk run (human-action). Status remains implemented.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file is created with the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file back to owner-only without adding owner bits.

Verification-Attestation: medici-finance/assay#3006 run=a912ced47edc5f53bb73ea9c7c8698ee3562cec2997aafe32c0fd1ed9562bb36 source=8efe5579d9253813835db650d45180eea76cf33e brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=any

### Non-implementer verification — 2026-10-21

Dispatched non-implementer verifier, detached at merged main source c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a; execution window 2026-10-21 20:18Z to 20:32Z UTC. Rows 1–9 ran network-off in the local container assay-verify:go1.27-py (linux/arm64, go 1.27.2, git 2.47.3, uid 0) with --network none, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, the verified tree, its git dir and the module cache mounted read-only, and HOME, GOCACHE and TMPDIR on a container tmpfs. Rows 2–8 each ran as an isolated single-row invocation of the exact Command. Row 9 used statusgen built offline from the verified tree's own statusgen module. Delivering change: ccc4318c397d7f7ca1a07f1bab445285a04a5a97; the record writer file is unchanged since it.

| # | Command | Expect | Observed | Date | Runner |
|---|---------|--------|----------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | exit 0 | exit 1. 64 packages ok, 3 without tests, 6 FAIL: cmd/cellctl, cmd/deskmerge, cmd/desksourceguard, cmd/desktoken, cmd/deskwt, cmd/scanloop. (Correction after review: the 2026-10-21 text listed 5 FAIL and no cmd/scanloop. At c82a8c5f807b the two trees hold 73 packages, 3 of them without tests, so 64 ok + 3 + 5 left one package unaccounted for. That sixth is cmd/scanloop, whose TestClassify_UnreadableLocalStateRoutesToJudgment cannot pass as uid 0, as the scanloop lane named below says. This was derived read-only from the source tree and the recorded counts; row 1 was not re-run.) internal/deskkit ok (590.6s) and every CI-reader package ok (deskflip, deskboard, deskpost, deskautolane, deskmonitor, deskroster, deskdisposition). Every failure is outside the delivering diff and traces to the container instrument: git 2.47.3 lacks the hook list subcommand ("verify maintenance hook inventory (native git hook list required) — git said: error: unknown subcommand: list", deskwt and deskmerge maintenance tests); uid 0 defeats unwritable-dir fixtures (desktoken "rotation reported success with an unwritable custody directory", scanloop unreadable-state lane); "derived platform linux-arm64 is not one desk-tools publishes" (desksourceguard); cellctl storage floor of 10737418240 bytes against 5065191424 available on the tmpfs, plus a cache trim-report parity case. Blocker: #4010. | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | exit 0; two records from four entries | exit 0; "--- PASS: TestCICheckHistory_RecordsBothKinds (0.00s)" | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | exit 0; four dedupe subtests | exit 0; "--- PASS: TestCICheckHistory_Dedupe (0.01s)"; subtests same run read twice is one line, REST and GraphQL reads of one run share a key, a re-run is a new attempt, a duplicate across a day rotation loads once — all PASS | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | exit 0; equal request counts for the three reads | exit 0; "--- PASS: TestCICheckHistory_NoExtraForgeReads (0.02s)"; subtests ChecksAtHead, ListOpenChanges, ReviewQueueSnapshot all PASS | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | exit 0; four failure subtests | exit 0; "--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure (0.10s)"; subtests unwritable state dir, held lock (0.10s), recorder panic, inner read error all PASS | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | exit 0; records left, verdict equal with recording off | exit 0; "--- PASS: TestFlip_LeavesCICheckRecords (0.02s)"; subtests green head flips and red head is refused, each with recording and not recording variants, all PASS | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | exit 0; JSON tags equal the schema doc field table | exit 0; "--- PASS: TestCICheckRecord_NoFreeTextFields (0.02s)" | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | exit 0 | exit 0; "--- PASS: TestForgeSingleConstructionSite (0.82s)" | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 9 | `statusgen --consumers --root .` | exit 0; consumers routings corroborated | exit 0; "consumers: no brief files in the diff against c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a — nothing to corroborate", so on merged main the row is vacuous. Supporting probe with --base set to the delivering commit's parent and --brief desk-supervision/31: 6 CORROBORATED (every fixed-here entry), 3 UNCHECKED, 2 DISPROVED (outbound_test.go and forge_gitlab.go out-of-scope); the delivering commit's own 13 paths include neither file, so both DISPROVED lines come from later commits in that range. | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` (on a desk machine after one `deskboard` run on the built binary) | at least one line; forge dereference matches conclusion and head_sha | could-not-check: the local half ran on the desk machine (exit 0, 6132 lines across 7 repos, first line a decks check run with conclusion success; every record carries only Task-1 field names), but the gh api check-runs dereference of conclusion and head_sha reads the live forge, which the offline verifier envelope forbids. Needs a forge-connected run: for one printed triple, gh api repos/REPO/check-runs/ATTEMPT --jq .conclusion and --jq .head_sha, compared to the record. (blocker: #4010) | 2026-10-21 | assay-verifier-app[bot] @ c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a (claude-opus-5-5 verifier) (on-behalf-of human:ian) |

Risk enumeration covered the literals in the record writer at the verified source (unchanged since the delivering commit): CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); dedupe key (repo, head_sha, kind, name, attempt, conclusion) joined by "\x1f" (97); ciLockWait = 2 * time.Second (104); terminal run status "completed" (202); attempt prefix "t:" (210, 231); terminal states "success" / "failure" / "error" (228); modes 0o700 (375), 0o600 (426, 470), mask 0o077 (449–450); lock poll 10 * time.Millisecond (488). The GraphQL CheckRun selection carries databaseId in both rollup queries in forge_github.go (lines 771 and 801). Locations without a file name are in tools/desk/internal/deskkit/cicheckhistory.go. Ranking: file and directory modes first (a record disclosed to other local users cannot be recalled); schema, kind, attempt and key values next (analysis integrity, reversible by a schema bump); size caps, the 2s lock wait (at the brief's 2s ceiling) and the poll interval last as reversible operational knobs.

**VERIFY: BLOCKED** — 8 of 10 rows satisfied (2–9). Row 1 exited 1 in the network-off container on six packages outside the delivering diff, each failure traced to the container instrument (git 2.47.3 without hook list, uid 0, linux-arm64 platform, tmpfs storage floor); internal/deskkit and every CI-reader package passed. Row 10 is could-not-check on its forge dereference under the offline envelope. Status remains implemented. Blockers: row 1 container causes (blocker: #4010); row 10 forge dereference, a human-action lane (blocker: #4010).

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner bits.

Verification-Attestation: medici-finance/assay#3961 run=ab868f1f83ae04cc281825f83fe191d226d472b0a7f32e95db94065dad58ec3d source=c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

### Non-implementer verification — 2026-10-24

Prior attempts on 2026-10-11, 2026-10-15 and 2026-10-21 were BLOCKED (no Linux network-off sandbox on darwin; a killswitch timing flake; container-instrument failures in row 1 plus an offline row-10 forge dereference). This re-run used the pinned verify-runner v1.0.59 image (sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e; linux/amd64, run under amd64 emulation on an arm64 host; statusgen v1.0.59, go 1.27.2, git 2.56.0, uid 1000, GOTOOLCHAIN=local, GOPROXY=off, GOFLAGS=-mod=readonly), with --network none, a read-only root, all capabilities dropped and HOME, GOCACHE and TMPDIR on a tmpfs. The verified tree was mounted read-only at /work and its git dir read-only beside it; a scratch gitfile pointing at that git dir was bound over /work/.git, so the tree's own files were never touched. The tree digest inside the container matched the admitted one. Rows 1–9 ran in the container under the admission bracket; row 10 ran on the desk host before the bracket closed, with its output kept outside the tree.

Row 1 exited 1 in the container. A supplemental diagnostic re-run of the same command (same image and mounts, no credit) separated the failures into four groups, none in a file the delivering change touched. (a) Ten packages hit go test's default 10-minute per-package timeout: internal/deskkit, cmd/cellctl, cmd/deskdispatch, cmd/deskevidence, cmd/deskgit, cmd/deskmerge, cmd/deskpr, cmd/deskpushguard, cmd/deskwt and cmd/muhar. The tests running at each timeout were ordinary git- and process-heavy tests (internal/deskkit was in TestEncryptedExemptionsDoNotWidenFalseNegatives, not a CI-history test). The image is amd64 emulated on an arm64 host, and the host was overloaded: at 18:56Z the load average read { 35.26 55.07 59.71 } on 16 cores, and the 15-minute figure was still 56 at 18:59Z. Under the desk's overload rule these timeouts are could-not-check, not FAIL. (b) cmd/writeguard TestWriteHookParity failed because a child test process hit its own 45-second timeout under the same load. (c) cmd/deskpreflight TestRealFixtures/clean and TestRealRepo_GitStorageIsOutOfScope failed with "statusgen --lint exited 5 … LINT: REFUSED configuration; trust-dependent checks could-not-check". The container HOME carries no trust configuration. (d) Run alone, internal/deskkit got past the timeout (481.5s) but panicked in TestOverrideIdentityResolvesRosterLogin (scanoverride_identity_test.go:105, nil pointer dereference). The image's uid 1000 has no passwd entry (`id` prints only numbers), so user.Current() returns an error, and the test reads u.Username before it checks that error. That test file was last changed on 2026-10-11 and is outside the delivering diff. 59 packages passed, including every CI-reader package: cmd/deskflip, cmd/deskboard, cmd/deskread, cmd/reviewloop, cmd/scanloop and cmd/verifyloop. The CI-history tests in internal/deskkit passed on their own in rows 2–5, 7 and 8. Row 1 is therefore could-not-check on this instrument, and no failure is attributable to the deliverable.

Row 10's local command ran on the desk host (exit 0). The record file held 5045 numeric-attempt check-run lines across 6 repositories, 3785 of them for medici-finance/assay, written by a deskboard run at 17:36Z on 2026-10-24. The forge dereference that earlier attempts could not do was done this time with the verifier identity's read-only check-runs access. Record attempt 120939409266 (build-test, conclusion success, head db747bfbe852f84939274ca692618fcd13236e7c): `repos/medici-finance/assay/check-runs/120939409266` returned conclusion success and head_sha db747bfbe852f84939274ca692618fcd13236e7c, both matching. Two skipped records, attempts 120711950077 and 120708074326, also matched the forge on conclusion and head_sha. Row 10's Expect is satisfied.

Container witness, rows 1–9, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:bb9b482211df | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:816ff25abd59 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:8eb0acebcde3 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:76c623a295ff | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:d0fd91c1c155 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:7ed9d223f4f4 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:853fba66c812 | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:ccb34a4882da | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104
Container-Image: sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e
Verification-Attestation: medici-finance/assay#4303 run=04663da8cf2647472b664096da39bfdc0487220da9451db66692cbe490190d28 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=04663da8cf2647472b664096da39bfdc0487220da9451db66692cbe490190d28 source=385cb29e5682dcb9a886b298076f722b4823ec1b tree=sha256:98685d6717c495aecd71bc3b8cb782aa9cc7dc0ac1332b029f60eb2c3a1c1104 witness=sha256:8d03d25e501ce14ec57205b5de931b23396cd8bd7764a8ddc2fcfff381cdcfcd opened=2026-10-24T17:33:51Z closed=2026-10-24T18:11:51Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:339519d8e2cd | 2026-10-24 | assay-verifier-app[bot] @ 385cb29e5682 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4303 run=04663da8cf2647472b664096da39bfdc0487220da9451db66692cbe490190d28 source=385cb29e5682dcb9a886b298076f722b4823ec1b brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: the record writer, its test and the schema doc are unchanged since the 2026-10-21 source. outboundforge.go changed only a comment. The literals stand at the same places: CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); key separator "\x1f" (97); ciLockWait = 2 * time.Second (104); directory mode 0o700 (375); file and lock mode 0o600 (426, 470); group/other mask 0o077 (449–450); lock poll 10 * time.Millisecond (488).

**VERIFY: BLOCKED** — 9 of 10 rows satisfied (2–10). Row 10's forge dereference now matches conclusion and head_sha. Row 1 is could-not-check: on the v1.0.59 runner image, run amd64-emulated on an overloaded host, ten packages hit the 10-minute test timeout, and three more failures came from the instrument (a child timeout, a container with no trust configuration, and a uid with no passwd entry that trips a test defect outside the diff). internal/deskkit's CI-history tests and every CI-reader package passed. Next actor: verify-desk, to re-run row 1 on a native-architecture runner at normal load. Status remains implemented.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner bits.
### Non-implementer verification — 2026-10-26

Prior attempts on 2026-10-11, 2026-10-15, 2026-10-21 and 2026-10-24 were BLOCKED. The 2026-10-24 attempt satisfied rows 2–10 and left row 1 could-not-check on its instrument. This re-run is at source f2e232039c99 (delivery: squash ccc4318c397d, #2423; parent 69ca08c699a1). Since the 2026-10-24 source 385cb29e5682, the only change to a delivering file is in forge.go: commit e3606a75d extracted the role-credential provider, touching a comment and the API-base constant. The record writer, its tests, the schema doc and the deskflip flow test are byte-identical.

Runner class: container-netns. The pinned verify-runner v1.0.63 image (sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8; linux/amd64, run under amd64 emulation on an arm64 host with 16 cores; statusgen v1.0.63, go 1.27.2, git 2.56.0, GOTOOLCHAIN=local, GOPROXY=off, GOFLAGS=-mod=readonly) ran with --network none, a read-only root, all capabilities dropped, no-new-privileges, uid 1000, and HOME, GOCACHE and TMPDIR on tmpfs. The verified tree and its git dir were mounted read-only, and the tree digest inside the container matched the admitted one. Three instrument inputs were added, and none of them touches the tree. (1) A read-only Go module cache, seeded offline from a git-archive copy of the source with `go mod verify` reporting "all modules verified"; the image's own cache predates dependency bumps on main. (2) passwd and group files naming uid 1000, so that user.Current() succeeds; this avoids the test defect tracked in #4329. (3) A principal-only trust roster, so that the statusgen trust gate loads. Rows 1–10 ran in the container under the admission bracket (opened 23:52:16Z, closed 00:12:22Z; the bracket digest reports verdict=match). Row 10 also ran on the desk host inside that window (23:55Z).

Row 1 exited 1 in the container. A supplemental diagnostic re-run of the same command in the same image and envelope, outside the bracket and not for credit, passed 64 packages and failed 7. The failures fall into four instrument groups, and none is in a file the delivering change touched. (a) internal/deskkit and cmd/deskwt hit go test's default 10-minute per-package timeout under emulation (#4323). The tests in flight at the timeout were TestAttestSourceClosure and TestRoleInitEveryRoleEverySpelling, neither a CI-history test. (b) cmd/deskdispatch, cmd/deskevidence and cmd/deskperf build the separate statusgen module, or a fresh deskperf, inside their tests. That build needs module versions the seeded cache did not carry, and it stopped on "read-only file system" or "module lookup disabled by GOPROXY=off", so no test assertion ran (#4098, the missing module cache). (c) cmd/deskpreflight (TestRealFixtures/clean, TestRealRepo_GitStorageIsOutOfScope) and cmd/cellctl's roster-reading cases failed because the read-only roster bind created its parent directory owned by uid 0, and the roster loader refuses a configuration directory the invoking user does not own ("LINT: REFUSED configuration"). cmd/cellctl's storage cases also saw a /tmp tmpfs below cellctl's 10 GiB free-space floor ("storage-deferred"). (d) internal/reviewtest, run through cmd/reviewloop's caller tests, stopped on "pr-monitor: jq not found"; the image ships no jq. Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskread, cmd/reviewloop's own package, cmd/scanloop and cmd/verifyloop. The internal/deskkit CI-history tests passed on their own in rows 2–5, 7 and 8. Row 1 is therefore could-not-check on this instrument, and no failure is attributable to the deliverable. Host load during the diagnostic was moderate, with a load average of 7.76 / 9.53 / 11.42 at 00:29Z.

Row 10's local command ran on the desk host (exit 0). The record file held 6023 numeric-attempt check-run lines across 6 repositories, 4721 of them for medici-finance/assay, written by a deskboard run at 23:51:39Z on 2026-10-26. The forge dereference was done with the verifier identity's read-only check-runs access. Record attempt 121915047196 (desk-platform-compile, conclusion success, head b33b781b7721c239f91243e91f87bfe4502c97ad, from #4553): the check-runs endpoint returned conclusion success and head_sha b33b781b7721c239f91243e91f87bfe4502c97ad, both matching. Record attempt 121918306461 (build-test, conclusion failure) also matched the forge on conclusion and head_sha. Row 10's Expect is satisfied. In the container, row 10 is could-not-run (exit 127, no jq). The host witness below is the authoritative row 10 result and is placed last.

Container witness, rows 1–10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:783cde12413c | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:6854cbdcefbf | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:35db0148e920 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:366989aef674 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:dd7229cca661 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:58acb3c2fdda | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:71aefdac3fcb | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:8a5cf04d0bb7 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | could-not-run exit=127 sandbox=container-netns — the shell could not execute the command (exit 127) | sha256:dbecfe666a56 | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:1806a4c7c139c5cfb774c1c1583d621fbff2c448bfc91d072623359555b4dc97
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4557 run=bece3287feed6e8a33afe0966d04c791b4d5be276abbae3e1436883741d6ac99 source=f2e232039c99455b0b9a7dacfe639f9f68b164d2 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bece3287feed6e8a33afe0966d04c791b4d5be276abbae3e1436883741d6ac99 source=f2e232039c99455b0b9a7dacfe639f9f68b164d2 tree=sha256:1806a4c7c139c5cfb774c1c1583d621fbff2c448bfc91d072623359555b4dc97 witness=sha256:3c1a5b12bd3f5af1a1a62704f02031187064751b2e259d84d8da7cff3e21da4f opened=2026-10-26T23:52:16Z closed=2026-10-27T00:12:22Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:434cefd2374c | 2026-10-26 | assay-verifier-app[bot] @ f2e232039c99 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4557 run=bece3287feed6e8a33afe0966d04c791b4d5be276abbae3e1436883741d6ac99 source=f2e232039c99455b0b9a7dacfe639f9f68b164d2 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: every risk literal is unchanged since the 2026-10-24 source and stands at the same place in cicheckhistory.go: CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); key separator "\x1f" (97); ciLockWait = 2 * time.Second (104); directory mode 0o700 (375); file and lock mode 0o600 (426, 470); group/other mask 0o077 (449–450); lock poll 10 * time.Millisecond (488). Ranking: the privacy modes and the mask come first, because disclosure cannot be undone; the bounded lock wait is next, because it bounds latency on the flip and board read paths; the schema, key and size literals are analysis-integrity identifiers whose vocabulary the Task defines.

**VERIFY: BLOCKED** — 9 of 10 rows satisfied (2–10). Row 10's host witness passes, and its forge dereference matches on conclusion and head_sha for two attempts. Row 1 is could-not-check. On the v1.0.63 runner image under amd64 emulation, two packages hit the 10-minute test timeout (#4323). Five more failures came from the instrument: a module cache without the statusgen module's dependencies (#4098), a root-owned roster directory from the read-only bind, a tmpfs below cellctl's storage floor, and no jq in the image. internal/deskkit's CI-history tests and every CI-reader package passed. Next actor: verify-desk, to re-run row 1 on a native-architecture runner with a complete module cache and jq. Status remains implemented.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner bits.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a held lock adds at most 2 s to a flip or board read.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner bits.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a held lock adds at most 2 s to a flip or board read.

### Non-implementer verification — 2026-10-29

Prior attempts on 2026-10-11, 2026-10-15, 2026-10-21, 2026-10-24 and 2026-10-26 were BLOCKED. The last two satisfied rows 2–10 and left row 1 could-not-check on its instrument. This re-run is at source 711d8740e8ca (delivery: squash ccc4318c397d, #2423; parent 69ca08c699a1). Since the 2026-10-26 source f2e232039c99, the only delivering file that changed is forge_github.go: commit facc077f0 paginates the deskboard reads and commit d6bccf9c9 batches the issueboard reads. The CheckRun databaseId selections that feed the attempt key are still in both GraphQL queries. The record writer, its tests, the schema doc and the deskflip flow test are byte-identical.

Runner class: container-netns. The pinned verify-runner v1.0.65 image (index sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f) ran by its linux/arm64 manifest digest, natively, with no emulation (statusgen v1.0.65, go 1.27.3, git 2.56.0, jq present, GOTOOLCHAIN=local, GOPROXY=off, GOFLAGS=-mod=readonly). The container had --network none, a read-only root, all capabilities dropped, no-new-privileges and uid 65534, with HOME, GOCACHE and TMPDIR on tmpfs. The verified tree and its git dir were mounted read-only, and the tree digest inside the container matched the admitted one. No instrument input was added: no seeded module cache, no passwd file and no trust roster. Rows 1–9 ran in the container under the admission bracket (opened 20:28:02Z, closed 20:46:06Z; the bracket digest reports verdict=match). Row 10 reads the desk host's own record file, so it ran on the host after the bracket closed.

Row 1 exited 1 in the container. A supplemental diagnostic re-run of the same command in the same image and envelope, outside the bracket and not for credit (20:46Z to 21:03Z), passed 65 packages and failed 6. The failures fall into five instrument groups, and none is in a file the delivering change touched. (a) internal/deskkit and cmd/deskevidence hit go test's default 10-minute per-package timeout on a contended runner: 6 CPUs shared with other verifier containers, at a host load average of about 23 to 28. This is the same class as #4391. The tests in flight at the deadline were TestNewDeskCommandsAppendPerformance and TestLandingCommitReceipt, neither a CI-history test. (b) cmd/deskinbox's TestParityWalk and TestParityHTMLLoginShapes stopped on "jq: error: scan/2 is not defined"; the image's jq predates the two-argument scan. (c) cmd/deskperf's TestV4ReadReportFlow builds a fresh deskperf, which needs module versions the image's cache does not carry ("module lookup disabled by GOPROXY=off"; #4683). (d) cmd/deskpreflight's TestRealFixtures/clean and TestRealRepo_GitStorageIsOutOfScope stopped on "LINT: REFUSED configuration", because the container HOME has no trust configuration. (e) cmd/desksourceguard's TestDefaultPlatform refuses the derived platform "linux-arm64" as one desk-tools does not publish, which is an artefact of the arm64 lane. Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. The internal/deskkit CI-history tests passed on their own in rows 2–5, 7 and 8. Row 1 is therefore could-not-check on this instrument, and no failure is attributable to the deliverable.

Row 10's local command ran on the desk host. Before the run, the record file held 4744 lines, 4612 of them numeric-attempt check-run lines, written by deskboard (4334), deskdispatch (383) and deskflip (27); the newest observed_at was 2026-10-29T20:28:33Z. The forge dereference used the verifier identity's read-only check-runs access. Record attempt 123708035872 (medici-finance/assay, build-test-shard (rest), conclusion success, head 9ded17ff6e3f5185ddd788303b465d8b77ab554a): the check-runs endpoint returned conclusion success and head_sha 9ded17ff6e3f5185ddd788303b465d8b77ab554a, both matching. Record attempt 123666051424 (changelog, conclusion failure, head 0d82c475472cc1364278f3bb466f58d137722ea0, from #4840) also matched the forge on conclusion and head_sha. Row 10's Expect is satisfied.

Container witness, rows 1–9, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:687b634337fe | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:751a04cb7776 | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:a7afb9ff11ef | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:62f4a53823fb | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:45048e6d098f | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:5a13ee747e97 | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:394fd5e7b5ad | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:6becf45565b3507f2a6d7a9bace7779b5382ebc55eaf8ac5e6e9ad08f2a4ef9c
Container-Image: sha256:55083b1293c9c57d20e5701ac41237445b4a93b9c5a7f9100f97477423f80053
Verification-Attestation: medici-finance/assay#4877 run=2b74efa744a3a14f29892fbc6bfe51709e66b698b37114fab8e33ceb1b214ad8 source=711d8740e8caf8aa561113ec54c97fc06c021784 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2b74efa744a3a14f29892fbc6bfe51709e66b698b37114fab8e33ceb1b214ad8 source=711d8740e8caf8aa561113ec54c97fc06c021784 tree=sha256:6becf45565b3507f2a6d7a9bace7779b5382ebc55eaf8ac5e6e9ad08f2a4ef9c witness=sha256:000c5042b295ab4ff18dea3a5d687b13543d84457f772fb56679b4c45cd63083 opened=2026-10-29T20:28:02Z closed=2026-10-29T20:46:06Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:07f271dd3e8a | 2026-10-29 | assay-verifier-app[bot] @ 711d8740e8ca (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4877 run=2b74efa744a3a14f29892fbc6bfe51709e66b698b37114fab8e33ceb1b214ad8 source=711d8740e8caf8aa561113ec54c97fc06c021784 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: every risk literal is unchanged since the 2026-10-26 source and stands at the same place in cicheckhistory.go: CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); key separator "\x1f" (97); ciLockWait = 2 * time.Second (104); directory mode 0o700 (375); file and lock mode 0o600 (426, 470); group/other mask 0o077 (449–450); lock poll 10 * time.Millisecond (488). Ranking: the privacy modes and the mask come first, because disclosure cannot be undone. The bounded lock wait comes next, because it bounds latency on the flip and board read paths. The schema, key and size literals are analysis-integrity identifiers whose vocabulary the Task defines.

**VERIFY: BLOCKED** — 9 of 10 rows satisfied (2–10). Rows 2–9 pass in the closed container bracket. Row 10's host witness passes, and its forge dereference matches on conclusion and head_sha for two attempts. Row 1 is could-not-check. Its exact command, the row 1 Command in the container witness above, exited 1 on the native-arm64 v1.0.65 runner image. Two packages hit the default 10-minute test timeout on a contended runner (same class as #4391). Four more failures came from the instrument: the image's jq lacks scan/2, its module cache lacks the modules a fresh deskperf build needs (#4683), the container HOME has no trust configuration, and the platform derived from the arm64 lane is linux-arm64. internal/deskkit's CI-history tests and every CI-reader package passed. Next actor: verify-desk, to re-run row 1 on an uncontended runner whose image carries a current jq, a module cache matching main, and a trust configuration, on a published platform. Status remains implemented.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.

### Non-implementer verification — 2026-10-30

Prior attempts on 2026-10-11, 2026-10-15, 2026-10-21, 2026-10-24, 2026-10-26 and 2026-10-29 were BLOCKED. The last three satisfied rows 2–10 and left row 1 could-not-check on its instrument. This re-run is at source 011f14965ef2 (delivery: squash ccc4318c397d, #2423). Since the 2026-10-29 source 711d8740e8ca, the record writer, its tests, its mutation manifest and the deskflip flow test are byte-identical. Among the delivering files, only the README, forge.go and forge_github.go changed. The CheckRun databaseId selections that feed the attempt key are still in both GraphQL queries.

Runner class: container-netns. The pinned verify-runner v1.0.67 image ran by its linux/arm64 manifest digest, natively, with no emulation (statusgen v1.0.67, go 1.27.3, git 2.56.0, jq 1.6). The container had --network none, a read-only root, all capabilities dropped and no-new-privileges, with HOME, GOCACHE and TMPDIR on tmpfs. The verified tree and its git dir were mounted read-only. Three instrument inputs were added for this run and are disclosed here: a read-only module cache at the image's GOMODCACHE path, a passwd entry for the runner uid, and a copy of the desk's trust configuration in the throwaway HOME. These cleared the 2026-10-29 module-resolution and trust-configuration failures, except as noted for deskperf below. Rows 1–9 ran under the admission bracket (opened 23:03:44Z, closed 23:08:04Z; the bracket digest reports verdict=match). Row 10 reads the desk host's own record file, so it ran on the host.

Row 1 exited 1 in the container. A supplemental diagnostic re-run of the same command in the same image and envelope, outside the bracket and for no credit, passed 70 packages and failed 4 tests in 3 packages. Neither package timed out this time: internal/deskkit passed in 482 s. No failing test is in a file the delivering change touched. (a) cmd/deskinbox's TestParityWalk and TestParityHTMLLoginShapes stopped on "jq: error: scan/2 is not defined"; the image pins jq 1.6, which has no two-argument scan. (b) cmd/desksourceguard's TestDefaultPlatform refuses the derived platform "linux-arm64", which is an artefact of the arm64 lane. (c) cmd/deskperf's TestV4ReadReportFlow builds a fresh deskperf after resolving the module cache with GOMODCACHE and GOPATH dropped from its environment, so it reads an empty cache under HOME and stops on "module lookup disabled by GOPROXY=off". Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. Row 1 is therefore could-not-check on this instrument, and no failure is attributable to the deliverable. Blocker attached to #4683.

Two further supplemental observations earn no row credit. The forge reports build-test and its four shards green at this source. A run of the row 1 command on an archived copy of the source on the darwin-arm64 host, with a throwaway HOME, also exited 1, and it does not discharge row 1. That copy has no git remote and the host was under heavy load (load average above 40). It failed tests in seven packages, among them an internal/deskkit timeout at the 10-minute default, plus TestV4ReadReportFlow with the same cause as (c). That run proves nothing about the deliverable either way, and its failures were triaged only as far as this paragraph states.

Supporting mutation check (rows 2–7, class +mutation; no row credit): the shipped manifest ran on an archived copy of the verified source outside the verified tree. Baseline was green, the positive control was caught, and 31 of 31 mutations were caught, none uncaught and none could-not-mutate. #2667 stays open: row 3's selected rerun fixture changes both ID and conclusion, so that case alone cannot isolate the attempt key. The attempt-key mutation is caught by the manifest's wider TestCI selection. Row 3's Expect as written (a re-run with a new ID and the same name gives two lines) is met.

Row 10's local command ran on the desk host. At 23:04Z the record file held 6200 numeric-attempt check-run lines, and the newest observed_at was 2026-10-30T23:00:19Z; the writers present were deskboard, deskdispatch, deskdisposition and deskflip. The forge dereference used the verifier identity's read-only check-runs access. Record attempt 124357129510 (medici-finance/assay, changelog, conclusion success, head 8b387b0b3105d08d8063b0379e092a95fadd489a): the check-runs endpoint returned conclusion success and that head_sha, both matching. Record attempt 124322590159 (build-test, conclusion failure, head 00ce99f521c92bffe6c49864f657ee4068bf5fdf) also matched the forge on conclusion and head_sha. Row 10's Expect is satisfied.

Container witness, rows 1–9, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:db4c19d3c450 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:c14d30247d7d | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:cb20a2435756 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:62f4a53823fb | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:839a8e328c01 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:2dade2fa254b | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:6bedfa12b0a7 | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:8efeda67ba2e48ea5955b3b46beac792fba116f581ab6029ab97c0c654ca294d
Container-Image: sha256:5fa242b9d02a5f769fe9d541f5a8ad33ae291e418a735617faf4812ef21e8629
Verification-Attestation: medici-finance/assay#5061 run=eed8f029b8609e2a599a4b6c0da638820b6631cafe2239a50bae19873a861c0d source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=eed8f029b8609e2a599a4b6c0da638820b6631cafe2239a50bae19873a861c0d source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae tree=sha256:8efeda67ba2e48ea5955b3b46beac792fba116f581ab6029ab97c0c654ca294d witness=sha256:84dd95520c036d8512cc8dc03eef10c03aebf35a8045633066af49533e4b07a8 opened=2026-10-30T23:03:44Z closed=2026-10-30T23:08:04Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:99da548c830c | 2026-10-30 | assay-verifier-app[bot] @ 011f14965ef2 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5061 run=eed8f029b8609e2a599a4b6c0da638820b6631cafe2239a50bae19873a861c0d source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: every risk literal is unchanged since the 2026-10-29 source and stands at the same place in cicheckhistory.go: CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); key separator "\x1f" (97); ciLockWait = 2 * time.Second (104); directory mode 0o700 (375); file and lock mode 0o600 (426, 470); group/other mask 0o077 (449–450); lock poll 10 * time.Millisecond (488). Ranking: the privacy modes and the mask come first, because disclosure cannot be undone. The bounded lock wait comes next, because it bounds latency on the flip and board read paths. The schema, key and size literals are analysis-integrity identifiers whose vocabulary the Task defines, and the poll interval comes last.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a held lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 9 of 10 rows satisfied (2–10). Rows 2–9 pass in the closed container bracket. Row 10's host witness passes, and its forge dereference matches on conclusion and head_sha for two attempts. Row 1 is could-not-check: its exact command, the row 1 Command in the container witness above, exited 1 on the native-arm64 v1.0.67 runner image, on the three instrument causes above (#4683). Next actor: worker-desk or the image owner, to give the image a jq with scan/2, settle whether linux-arm64 is an admitted lane for TestDefaultPlatform, and pass the caller's GOMODCACHE and GOPATH through in the deskperf test helper; then verify-desk re-runs row 1. Status remains implemented.

### Non-implementer verification — 2026-11-06

Prior attempts from 2026-10-11 through 2026-10-30 were BLOCKED; the last four satisfied rows 2–10 and left row 1 not run to a pass on its instrument. This re-run is at source 75c8d54da108 (delivery: squash ccc4318c397d, #2423). Since the 2026-10-30 source 011f14965ef2, the record writer, its tests, its mutation manifest, outboundforge.go, forge_github.go and the ci-check-v1 schema doc are byte-identical. forge.go only adds the ChangesUpdatedSince and IssuesUpdatedSince interface methods; the deskflip changes do not touch the recorder. The CheckRun databaseId selections that feed the attempt key are still in both rollup queries (forge_github.go:787, :818).

Runner class: container-netns. The pinned verify-runner v1.0.75 image (index sha256:732786a33ebf…, the ci/acceptance-activation/release.json pin) ran by its linux/arm64 member digest, natively (statusgen v1.0.75, go 1.27.3, git 2.56.0, jq 1.6). The container had --network none, a read-only root, all capabilities dropped and no-new-privileges, ran as uid 501, and had HOME, GOCACHE and TMPDIR on tmpfs, with GOPROXY=off and GOFLAGS=-mod=readonly. The verified tree and its git dir were mounted read-only; the only added input was a read-only copy of the desk's roster file in HOME. No module cache or passwd entry was added this time. Rows 1–9 ran under the admission bracket (opened 16:39:10Z, closed 16:48:43Z; the bracket digest reports verdict=match). Row 10 reads the desk host's own record file, so it ran on the host.

Row 1 exited 1 in the container. A supplemental re-run of the same command in the same image and envelope, outside the bracket and for no credit, passed 67 packages and failed 6. No failing test is in a file the delivering change touched, and every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. (a) internal/deskkit: TestOverrideIdentityResolvesRosterLogin panics with a nil pointer at scanoverride_identity_test.go:105. With no passwd entry for the runner uid, user.Current() returns a nil user and an error, and the Skipf message then dereferences u.Username. That is a test defect in the skip path, outside this deliverable. (b) cmd/cellctl: TestResetRetentionUsesFilesystemIdentity stops on the 10 GiB free-space floor (the tmpfs had 10544357376 bytes). (c) cmd/deskinbox: TestParityWalk and TestParityHTMLLoginShapes stop on "jq: error: scan/2 is not defined" (jq 1.6). (d) cmd/deskperf: TestV4ReadReportFlow stops on "module lookup disabled by GOPROXY=off"; the image's module cache is incomplete. (e) cmd/deskpreflight: two tests stop on "statusgen --lint exited 5 … LINT: REFUSED configuration"; the roster copy alone does not satisfy the lint's trust configuration. (f) cmd/desksourceguard: TestDefaultPlatform refuses the derived platform "linux-arm64". Row 1 is therefore not run to a pass on this instrument, and no failure is attributable to the deliverable. Blocker attached to #4683.

The supporting mutation check (rows 2–7, class +mutation) was not run this time: the writer, its tests and its manifest are byte-identical to the 2026-10-30 source, where 31 of 31 mutations were caught. #2667 stays open for row 3's rerun fixture.

Row 10's local command ran on the desk host. The record file grew from 3557 lines at the first read to 3622 when verifyrun ran row 10, and both dereferenced attempts are in it. At the first read, numeric-attempt check-run records came from deskboard (3156), deskdispatch (241), deskroster (10) and deskflip (8), and the newest observed_at was 2026-11-06T16:39:40Z. The forge dereference read the public check-runs endpoint without credentials. Record attempt 128016798939 (medici-finance/assay, build-test, conclusion success, head 7ba8b081b8e16a2d07e3b9147b6cca56c0f9771e) matched the forge on conclusion and head_sha. Record attempt 128006847703 (build-test-shard (desk-1), conclusion failure, head 4d1e55cd2b8f1ba2390df471d30d762987403706) also matched on both. Row 10's Expect is satisfied.

Container witness, rows 1–9, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:0a8476a3e20c | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:99e7d76cef72 | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:934d5afc7a4c | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:62f4a53823fb | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:f33a18764f6d | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:c5fb4f99cde0 | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:a1c9e5711a19 | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:926ed845203f0c8d3f003a640060f788c08bb1479f53c5da88469c9b334ed2cb
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5597 run=a9aab8428024599b6b6c4ebba2cecc14bff57ce95f3fc99c6d47218a07136604 source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a9aab8428024599b6b6c4ebba2cecc14bff57ce95f3fc99c6d47218a07136604 source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 tree=sha256:926ed845203f0c8d3f003a640060f788c08bb1479f53c5da88469c9b334ed2cb witness=sha256:8fb398fedf98b8e1b82c76b5132426b6859f3e62630b4ebcc7c4a42d83a42470 opened=2026-11-06T16:39:10Z closed=2026-11-06T16:48:43Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:32ddfa094d64 | 2026-11-06 | assay-verifier-app[bot] @ 75c8d54da108 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5597 run=a9aab8428024599b6b6c4ebba2cecc14bff57ce95f3fc99c6d47218a07136604 source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong


Risk enumeration: every risk literal is unchanged since the 2026-10-30 source and sits at the same line of cicheckhistory.go: CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); key separator "\x1f" (97); ciLockWait = 2 * time.Second (104); directory mode 0o700 (375); file and lock mode 0o600 (426, 470); group/other mask 0o077 (449–450); lock poll 10 * time.Millisecond (488). The privacy modes and the mask rank first, because disclosure cannot be undone; the bounded lock wait next, because it bounds latency on the flip and board read paths; the schema, key and size literals are analysis-integrity identifiers whose vocabulary the Task defines; the poll interval is last. The brief's risk block is all "no" and no row's Command or Expect carries a risk-bearing keyword, so statusgen names no fail-first rows; no fail-first witness was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 9 of 10 rows satisfied (2–10). Rows 2–9 pass in the closed container bracket. Row 10's host witness passes, and its forge dereference matches on conclusion and head_sha for two attempts. Row 1 is not run to a pass: its exact command, the row 1 Command in the container witness above, exited 1 on the native-arm64 v1.0.75 runner image, on the six causes above, none in the deliverable (#4683). Next actor: worker-desk or the image owner, to fix the nil-user skip path in TestOverrideIdentityResolvesRosterLogin, give the image a jq with scan/2 and a complete module cache, settle whether linux-arm64 is an admitted lane for TestDefaultPlatform, and size the runner's scratch above the cellctl free-space floor; then verify-desk re-runs row 1. Status remains implemented.

### Non-implementer verification — 2026-11-08

Earlier attempts from 2026-10-11 through 2026-11-06 did not advance the item; the last five satisfied rows 2–10 and left row 1 not run to a pass on its instrument. This re-run is at source ac53f30aad5e (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.78. Since the 2026-11-06 source 75c8d54da108, the record writer, its tests, its mutation manifest, outboundforge.go, outbound_test.go, the ci-check-v1 schema doc, the README, the changelog fragment and the deskflip flow test are byte-identical. forge.go and forge_github.go changed in one commit (0f530bb92, #3096), which pages the open-PR read: forge.go changes only comments on the truncation fields, and both rollup queries gain paging arguments. The CheckRun databaseId selections that feed the attempt key are still in both rollup queries (forge_github.go:797, :829), and ghOpenChange still maps them through checkRunID (:1048).

Runner class: container-netns. The pinned verify-runner v1.0.78 image (index sha256:c56e458da79c…) ran by its linux/arm64 member digest, natively (statusgen v1.0.78, go 1.27.3, git 2.56.0, jq 1.6). The container had --network none, a read-only root, all capabilities dropped, no-new-privileges and private IPC, and ran as uid 501. A 20 GiB tmpfs at /tmp carried HOME, GOCACHE and TMPDIR, with GOPROXY=off and GOFLAGS=-mod=readonly. The verified tree and its git dir were mounted read-only, with a read-only copy of the desk's roster file in HOME. verifyrun ran with a 30-minute row timeout (default 10 minutes).

Two attempts ran. Attempt 1 (bracket opened 01:00:46Z, not closed and not landed) used only the image's own module cache. verifyrun reported that the image module cache does not match go.sum for 13 modules (for example github.com/jackc/pgx/v5 v5.12.0 is absent): tools/desk's go.mod changed after the v1.0.78 release, and no release yet contains that change. Row 1 was recorded could-not-run on that cause. Rows 2–8 were recorded exit 1 with empty output. A supplemental probe of row 2's go test in that envelope, for no credit, stopped at "[setup failed]" on module resolution before any test ran. So those exits came from the instrument, not the deliverable. Attempt 1 is discarded as an environment fault. Attempt 2 added one input, disclosed here: the desk host's Go module cache, mounted read-only at the image's GOMODCACHE path. Rows 1–9 ran under the admission bracket (opened 01:02:02Z, closed 01:07:56Z; the bracket digest reports verdict=match). Row 10 reads the desk host's own record file, so it ran on the host.

A note on the instrument: for rows 2–8, which send go test output to a file, verifyrun's module-cache check recorded a plain failure instead of could-not-run, because the module error never reached the row's captured output.

Row 1 exited 1 in the container. A supplemental re-run of the same command in the same image and envelope, outside the bracket and for no credit, passed 64 packages and failed 9. No failing test is in a file the delivering change touched, and every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. One package the delivery touched did fail: internal/deskkit, which holds cicheckhistory.go, cicheckhistory_test.go, forge.go, forge_github.go and outboundforge.go, failed on the panic in cause (a), in a test file the delivery did not touch. go test runs a package's tests in source-file name order, so the CI-history tests in cicheckhistory_test.go ran before that panic, and the log shows no failure ahead of it. The run was not verbose, so it does not name the passing tests. Rows 2–7 run the CI-history tests directly and pass in the bracket. The causes: (a) internal/deskkit: TestOverrideIdentityResolvesRosterLogin still panics with a nil pointer at scanoverride_identity_test.go:105, because its skip path dereferences the nil user that user.Current() returns when the runner uid has no passwd entry; the panic also stops the rest of that package's tests. (b) cmd/deskinbox: TestParityWalk and TestParityHTMLLoginShapes stop on "jq: error: scan/2 is not defined" (jq 1.6). (c) cmd/desksourceguard: TestDefaultPlatform refuses the derived platform "linux-arm64". (d) cmd/deskpreflight: two tests stop on "statusgen --lint exited 5 … LINT: REFUSED configuration". (e) cmd/deskperf: TestV4ReadReportFlow cannot create its build cache under HOME (its mkdir of the build cache under HOME failed with "permission denied"), an artefact of the roster bind under HOME. (f) cmd/cellctl TestReconcileHandClosedWindows ("orphan … still running") and cmd/muhar TestInterruptKillsSuite ("the suite's child … is still running after muhar exited on SIGINT"): the container ran with no init process to reap orphaned children. (g) cmd/deskwt: TestLegacyDeadlineTree reports "confirmed deadline cleanup retained marker". (h) cmd/deskevidence: TestLandedApprovalContext reports "remote-url origin: no URL configured". Causes (g) and (h) were traced only as far as stated here. Row 1 is therefore not run to a pass on this instrument, and no traced failure is attributable to the deliverable. Blocker attached to #4683.

The supporting mutation check (rows 2–7, class +mutation) was not run this time: the writer, its tests and its manifest are byte-identical to the 2026-10-30 source, where 31 of 31 mutations were caught. #2667 stays open for row 3's rerun fixture.

Row 10's local command ran on the desk host. The record file grew from 2298 lines at the first read to 2381 when verifyrun ran row 10. At the second read, numeric-attempt check-run records came from deskboard (2178), deskdispatch (75) and deskflip (16). At the first read, the newest observed_at was 2026-11-08T00:59:07Z. This verifier did not run the forge dereference half of row 10's Expect, because under this dispatch the desk performs every forge read. Two attempts are named for that read: 128581147757 (medici-finance/assay, build-test-shard (desk-2), conclusion success, head b72323e93ba3e0b52e555f9bb0855a0a61902d9f) and 128580563022 (medici-finance/assay, corroborate, conclusion failure, head 82a2e9a0ad3ca94e430f41dfb5d0a54b2414108d). Row 10's local command exits 0 and prints records.

Desk dereference for row 10, 2026-11-08T04:41Z: the desk read both named attempts from the forge as the verifier App, with `gh api repos/medici-finance/assay/check-runs/<attempt>`. Attempt 128581147757 is build-test-shard (desk-2), conclusion success, head_sha b72323e93ba3e0b52e555f9bb0855a0a61902d9f. Attempt 128580563022 is corroborate, conclusion failure, head_sha 82a2e9a0ad3ca94e430f41dfb5d0a54b2414108d. Both conclusions and both head_sha values equal the record's, so both halves of row 10's Expect are met.

Container witness, rows 1–9, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:40cef3ad98b2 | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:c14d30247d7d | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:cb20a2435756 | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:2f2c3af0c7b9 | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:d38dfe014c15 | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:d29320b10c8f | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:7ad196985492 | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:140de362d04dafa6fc5821dad725698fcc739d49aa854b2aaaf80c0e9293d19a
Container-Image: sha256:3cb0014a71faf50db03e13189af8e2505a310473e41111c24c559e5dee2a519b
Verification-Attestation: medici-finance/assay#5729 run=7bc82fd32200b1c6a48de792695e939b49e986ee5e8659229a2132126552c7f2 source=ac53f30aad5e91b717cb9790efef8c4a8917e661 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=7bc82fd32200b1c6a48de792695e939b49e986ee5e8659229a2132126552c7f2 source=ac53f30aad5e91b717cb9790efef8c4a8917e661 tree=sha256:140de362d04dafa6fc5821dad725698fcc739d49aa854b2aaaf80c0e9293d19a witness=sha256:20ebced2d269e8cc374070e288ff2d3df6bfd4f6bd6f6f90f1a7dae97736a02c opened=2026-11-08T01:02:02Z closed=2026-11-08T01:07:56Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:4aea1e226f40 | 2026-11-08 | assay-verifier-app[bot] @ ac53f30aad5e (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5729 run=7bc82fd32200b1c6a48de792695e939b49e986ee5e8659229a2132126552c7f2 source=ac53f30aad5e91b717cb9790efef8c4a8917e661 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: every risk literal is unchanged since the 2026-10-30 source and still sits at the same line of cicheckhistory.go: CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); key separator "\x1f" (97); ciLockWait = 2 * time.Second (104); directory mode 0o700 (375); file and lock mode 0o600 (426, 470); group/other mask 0o077 (449–450); lock poll 10 * time.Millisecond (488). The ranking is unchanged. The privacy modes and the mask come first, because a disclosure cannot be undone. The bounded lock wait comes next, because it bounds latency on the flip and board read paths. The schema, key and size literals follow; they are analysis-integrity identifiers whose vocabulary the Task defines. The poll interval comes last. The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword, so statusgen names no fail-first rows. No fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 9 of 10 rows pass the witness (2–10). Rows 2–9 pass in the closed container bracket, and row 10's local command passes on the host. Row 1 is not run to a pass. Its exact command, the row 1 Command in the container witness above, exited 1 on the native-arm64 v1.0.78 runner image for causes (a)–(h) above, none of them in the deliverable (#4683). Row 10's forge dereference was read by the desk at 04:41Z for both named attempts, and both match the record. Next actor: worker-desk or the image owner. The open fixes are the nil-user skip path in TestOverrideIdentityResolvesRosterLogin, a jq with scan/2 in the image, an image module cache matching the current go.sum, whether linux-arm64 is an admitted lane for TestDefaultPlatform, and an init process for the runner so orphaned children are reaped. After those, verify-desk re-runs row 1. Status remains implemented.
### Non-implementer verification — 2026-11-10

Earlier attempts from 2026-10-11 through 2026-11-08 did not advance the item; the last six satisfied rows 2–10 and left row 1 not run to a pass on its instrument. This re-run is at source 612750a12406 (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.81. Since the 2026-11-08 source ac53f30aad5e, the record writer, its tests, its mutation manifest, outboundforge.go, outbound_test.go, forge.go, forge_github.go, forgeresolve.go, the ci-check-v1 schema doc, the changelog fragment and the deskflip package are byte-identical. tools/desk/README.md gained one unrelated paragraph on the deskevidence outcome-record dry run (#4554); its CI check history paragraph is unchanged. The CheckRun databaseId selections that feed the attempt key are still in both rollup queries (forge_github.go:797, :829), and ghOpenChange still maps them through checkRunID (:1048).

Runner class: container-netns. The pinned verify-runner v1.0.81 image (index sha256:03a2949dfe48…, the house image.lock pin copied from the published v1.0.81 verify-runner-image.txt) ran by its linux/arm64 member digest, natively (statusgen v1.0.81, go 1.27.3, git 2.56.0, jq 1.6). The container had --network none, a read-only root, all capabilities dropped, no-new-privileges, private IPC and an init process, and ran as uid 501. A 20 GiB tmpfs at /tmp carried TMPDIR and GOCACHE, with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. The module cache was the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below). The verified tree and its git dir were mounted read-only. Three inputs were added and are disclosed here: a read-only /etc/passwd and /etc/group (the image's own files plus one entry for uid 501), and a writable scratch HOME outside the home holding a copy of the desk's roster file. Rows 1–9 ran under the admission bracket (opened 06:32:54Z, closed 06:47:11Z; the bracket digest reports verdict=match). Row 10 reads the desk host's own record file, so it ran on the host through verifyrun --rows 10.

Row 1 exited 1 in the container. A supplemental re-run of the same command in the same image and envelope, outside the bracket and for no credit, passed 69 packages and failed 4 (73 tested). Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. With the uid 501 passwd entry and the init process, four earlier causes no longer appear: the nil-user panic in TestOverrideIdentityResolvesRosterLogin (it now passes), and the cellctl, muhar, deskwt, deskevidence and deskpreflight failures. The four failures: (a) internal/deskkit, which holds the delivered code, was stopped by go test's default 10-minute package timeout ("panic: test timed out after 10m0s") while TestVerifierCrossRepoTampering had been running for 3 s. No test in it failed an assertion. A second supplemental probe ran that package alone in the same envelope, verbose and with -timeout 30m, again for no credit: it passed in 247.8 s with 1949 PASS and 22 SKIP lines and no FAIL. TestCICheckHistory_RecordsBothKinds, TestCICheckHistory_Dedupe, TestCICheckHistory_NoExtraForgeReads, TestCICheckHistory_ReadUnchangedOnRecorderFailure, TestCICheckRecord_NoFreeTextFields, TestOverrideIdentityResolvesRosterLogin and TestVerifierCrossRepoTampering all passed. So the timeout comes from running all 73 packages at once on a 6-CPU runner. It is a capacity limit of this instrument, not a defect in the deliverable. (b) cmd/deskinbox: TestParityWalk and TestParityHTMLLoginShapes stop on "jq: error: scan/2 is not defined" (the image ships jq 1.6). (c) cmd/deskperf: TestV4ReadReportFlow's child build of deskperf stops on "module lookup disabled by GOPROXY=off", so that child build does not resolve modules from the mounted cache. (d) cmd/desksourceguard: TestDefaultPlatform refuses the derived platform "linux-arm64". No failing test is in a file the delivering change touched. Row 1 is therefore not run to a pass on this instrument, and no failure is attributable to the deliverable. Blocker attached to #4683.

The supporting mutation check (rows 2–7, class +mutation) was not run this time: the writer, its tests and its manifest are byte-identical to the 2026-10-30 source, where 31 of 31 mutations were caught. #2667 stays open for row 3's rerun fixture.

Row 10's local command ran on the desk host and exited 0 with records printed. At this verifier's read just before verifyrun ran row 10, the record file held 3151 lines, 2505 of them numeric-attempt check-run records for medici-finance/assay. Those medici-finance/assay records came from deskboard (2004), deskmonitor (399), deskdispatch (78), deskflip (18) and deskroster (6), and the newest observed_at was 2026-11-10T06:34:15Z. This verifier did not complete the forge dereference half of row 10's Expect: its read of the check-runs endpoint as the verifier App was refused by the session's write guard (an ambient-credential rule), and per that refusal it was not retried. Two attempts are named for the desk's dereference: 129672793303 (medici-finance/assay, build-test, conclusion success, head 336e43f512b270d81cbeffc66291a330023b15fb) and 129657082520 (medici-finance/assay, build-test, conclusion failure, head 30744b1a6431b2f6924acb1ac00bb82bde159e20).

Container witness, rows 1–9, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:8a960d51c90a | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:80890170167e | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:934d5afc7a4c | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:dd8b06f8f412 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:839a8e328c01 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:46f18df04c29 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:c12f9e464b06 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:41ac76c853fbb5b5feebd9b1f302de531d879080e9dafe10b086691751de6f74
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5975 run=1f4ecdb3dfddb767a3328e8e9012f67feaa9490475218aa0946c41061ef69014 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1f4ecdb3dfddb767a3328e8e9012f67feaa9490475218aa0946c41061ef69014 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:3227d1054ec206ca90554d692f40af63c0b3a6237f7f8811ba1ff674156c9081 opened=2026-11-10T06:32:54Z closed=2026-11-10T06:47:11Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:92e41caacea0 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#5975 run=1f4ecdb3dfddb767a3328e8e9012f67feaa9490475218aa0946c41061ef69014 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: every risk literal is unchanged since the 2026-10-30 source and still sits at the same line of cicheckhistory.go: CICheckSchema = "ci-check-v1" (line 47); ciMaxWriteLine = 64 << 10 (61); ciMaxReadLine = 1 << 20 (64); key separator "\x1f" (97); ciLockWait = 2 * time.Second (104); directory mode 0o700 (375); file and lock mode 0o600 (426, 470); group/other mask 0o077 (449–450); lock poll 10 * time.Millisecond (488). The ranking is unchanged. The privacy modes and the mask come first, because a disclosure cannot be undone. The bounded lock wait comes next, because it bounds latency on the flip and board read paths. The schema, key and size literals follow; they are analysis-integrity identifiers whose vocabulary the Task defines. The poll interval comes last. The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword, so no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 9 of 10 rows pass the witness (2–10). Rows 2–9 pass in the closed container bracket, and row 10's local command passes on the host. Row 10's forge dereference is owed to the desk for the two named attempts. Row 1 is not run to a pass. Its exact command, the row 1 Command in the container witness above, exited 1 on the native-arm64 v1.0.81 runner image for causes (a)–(d) above, none of them in the deliverable (#4683). Next actor: worker-desk or the image owner. The open fixes are runner capacity or a longer package timeout so internal/deskkit finishes inside a whole-tree run, a jq with scan/2 in the image, deskperf's child build resolving modules offline from the mounted cache, and whether linux-arm64 is an admitted lane for TestDefaultPlatform. The image should also carry a passwd entry for its runner uid and an init process, which this run supplied. After those, verify-desk re-runs row 1. Status remains implemented.

### Non-implementer verification — 2026-11-12

Earlier attempts from 2026-10-11 through 2026-11-10 did not advance the item. The last seven satisfied rows 2–10 and left row 1 not run to a pass on its instrument. This re-run is at source 680102a08777 (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.83. Since the 2026-11-10 source 612750a12406, the delivered files are byte-identical: the record writer, its tests, its mutation manifest, outboundforge.go, forgeresolve.go and its test, the ci-check-v1 schema doc and the changelog fragment. The README's CI check history paragraph is also unchanged. Some neighbours changed. forge.go adds CheckSuitesAtHead and DecisionGateLegacy (#6234), outbound_test.go classes CheckSuitesAtHead as a read, and deskflip gains a check-suites hold. The CheckRun databaseId selections that feed the attempt key are still in both rollup queries (forge_github.go:812, :844), and the rollup mapping still routes them through checkRunID (:1063).

Runner class: container-netns. The pinned verify-runner v1.0.83 image (sha256:472a3fce50e1…, the house image.lock pin) ran natively on linux/arm64 with statusgen v1.0.83, go 1.27.3, git 2.56.0 and jq 1.6. The container ran with these settings:

- network: --network none
- filesystem: read-only root, with a 20 GiB tmpfs at /tmp carrying TMPDIR and GOCACHE
- privileges: all capabilities dropped, no-new-privileges, private IPC, an init process, uid 501
- Go: GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly
- module cache: the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below)
- mounts: the verified tree and its git dir, read-only

The run added these inputs, disclosed here:

- a read-only /etc/passwd and /etc/group: the image's own files plus one entry for uid 501
- a writable scratch HOME outside the home, holding a copy of the desk's roster file
- one command-priority git config entry (GIT_CONFIG_COUNT=1, safe.directory=*) so git accepts the read-only mounted tree

Rows 1–9 ran under the admission bracket, opened 20:24:05Z and closed 20:29:43Z; the bracket digest reports verdict=match. Row 10 reads the desk host's own record file, so it ran on the host through verifyrun --rows 10.

Row 1 exited 1 in the container, about 5 minutes into the bracket, so this time it did not hit go test's package timeout. A supplemental re-run of the same command in the same image and envelope, outside the bracket and for no credit, passed 70 packages and failed 4. Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. internal/deskkit, which holds the delivered code, passed whole in 215.5 s, so cause (a) of 2026-11-10 (the package timeout) no longer appears.

The four failures:

- **(a) cmd/deskevidence:** TestLandedApprovalContext failed with "closure … lost repository authority: origin=\"\" err=gitcore: remote-url origin: no URL configured". gitcore deliberately refuses an origin lookup while command-priority git config is injected (OriginConfigInjected), and the safe.directory entry listed above is such an injection. A second probe for no credit ran in the same envelope without that entry and ran only this test. It passed. So this failure comes from the instrument's git configuration, not from a defect.
- **(b) cmd/deskinbox:** TestParityWalk and TestParityHTMLLoginShapes stop on "jq: error: scan/2 is not defined". The image ships jq 1.6.
- **(c) cmd/deskperf:** TestV4ReadReportFlow's child build of deskperf stops on "module lookup disabled by GOPROXY=off". That child build does not resolve modules from the mounted cache.
- **(d) cmd/desksourceguard:** TestDefaultPlatform refuses the derived platform "linux-arm64".

No failing test is in a file the delivering change touched. Row 1 is therefore not run to a pass on this instrument, and no failure is attributable to the deliverable. Blocker attached to #4683.

The supporting mutation check (rows 2–7, class +mutation) was not run this time. The writer, its tests and its manifest are byte-identical to the 2026-10-30 source, where 31 of 31 mutations were caught. #2667 stays open for row 3's rerun fixture.

Row 10's local command ran on the desk host (20:33:04Z–20:33:07Z) and exited 0 with records printed. Just before verifyrun ran row 10, this verifier read the record file. It held 6108 lines, and the newest observed_at was 2026-11-12T20:32:48Z. 5842 of the lines were numeric-attempt check-run records.

- by tool: deskmonitor 4071, deskboard 1376, deskdispatch 367, deskflip 25, deskroster 2, deskdisposition 1
- by repository: medici-finance/assay 4064, five other repositories 1778

The forge dereference half of row 10's Expect was completed this time. This verifier read the check-runs endpoint of medici-finance/assay as the verifier App at 20:33:16Z for two recorded attempts:

- 131471704857: recorded by deskboard as lint, success, at head 4d0043afa1909301f9b76aaf106a935a29155c98. The forge returned lint, success, same head.
- 131457240255: recorded by deskmonitor as build-test, failure, at head f89e33981ba9b9fc5b3fd2e5288816c4797cd35c. The forge returned build-test, failure, same head.

Both attempts dereference to the recorded conclusion and head.

Container witness, rows 1–9, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:cbdfbf8a4e50 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:99e7d76cef72 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:abfb1211696b | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:62f4a53823fb | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:c802cf2a0cd5 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:6b45ebae9883 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:73c08ec8f327 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:f248930a0b58b0881b8dd4d1a4ee31e42201ff3a11b9e2dcc2f255b3264942b9
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6289 run=9228ad1dfa76378caaa26c6ef95ec4e6a5d0ed57626d32be38965c84c2214f5b source=680102a0877755feab9ef85dc4e1d3f52a137a54 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=9228ad1dfa76378caaa26c6ef95ec4e6a5d0ed57626d32be38965c84c2214f5b source=680102a0877755feab9ef85dc4e1d3f52a137a54 tree=sha256:f248930a0b58b0881b8dd4d1a4ee31e42201ff3a11b9e2dcc2f255b3264942b9 witness=sha256:490cb9ad786f52a61c74764873b32c087635042671413514fcddd25ce19689a6 opened=2026-11-12T20:24:05Z closed=2026-11-12T20:29:43Z before=receipt after=check-verifier

Host witness, row 10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:c0f94566c467 | 2026-11-12 | assay-verifier-app[bot] @ 680102a08777 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6289 run=9228ad1dfa76378caaa26c6ef95ec4e6a5d0ed57626d32be38965c84c2214f5b source=680102a0877755feab9ef85dc4e1d3f52a137a54 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: every risk literal is unchanged since the 2026-10-30 source and still sits on the same line of cicheckhistory.go.

- CICheckSchema = "ci-check-v1" (line 47)
- ciMaxWriteLine = 64 << 10 (61)
- ciMaxReadLine = 1 << 20 (64)
- key separator "\x1f" (97)
- ciLockWait = 2 * time.Second (104)
- directory mode 0o700 (375)
- file mode 0o600 (426) and lock-file mode 0o600 (470)
- group/other mask 0o077 (449–450)
- lock poll 10 * time.Millisecond (488)

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 9 of 10 rows pass the witness (2–10). Rows 2–9 pass in the closed container bracket. Row 10's local command passes on the host, and its forge dereference matches for both named attempts. Row 1 is not run to a pass: its exact command, the row 1 Command in the container witness above, exited 1 on the native-arm64 v1.0.83 runner image. The causes are (a)–(d) above, none of them in the deliverable (#4683).

Next actor: worker-desk or the image owner. Four fixes are open:

- a way for git to accept the mounted tree without command-priority config, such as the runner uid owning the tree or a repository-scoped safe.directory in the image
- a jq with scan/2 in the image
- deskperf's child build resolving modules offline from the mounted cache
- a decision on whether linux-arm64 is an admitted lane for TestDefaultPlatform

The image should also carry a passwd entry for its runner uid and an init process, which this run supplied. After those fixes, verify-desk re-runs row 1. Status remains implemented.

### Non-implementer verification — 2026-11-14

This re-run is at merged main 876ca4bca37c (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.84 with a fresh admission (attestation #6469). The verify-runner image named for it is ghcr.io/medici-finance/verify-runner:v1.0.84 (sha256:a0d6bbd15f1e…). Between the 2026-11-14 v1.0.83 draft source 48e6fddbec36 and this source, only docs, STATUS.md and verify-outcome records changed, so nothing under tools/desk changed. Since the 2026-11-12 source 680102a08777, the delivered record writer, its tests, its mutation manifest, forgeresolve.go, the ci-check-v1 schema doc and deskflip's cicheck_test.go are all byte-identical. Neighbours forge.go, forge_github.go, outboundforge.go and one forge golden file changed. The databaseId selections the record's attempt field reads are still at forge_github.go:836 and :868, and checkRunID still maps from them at :1089.

Rows 1–9 (all check:ci) did not run, because no admission bracket opened. Four opens of the container-netns bracket ran against this home with a new empty module cache each time. All four refused in the open step, and no receipt was written, so no container row ran and no attempt is credited. They started at 02:22:15Z, 02:35:57Z, 02:49:11Z and 03:19:07Z. The third set GODEBUG=http2client=0 to force HTTP/1.1 and failed the same way. The fourth opened after row 10's host run had appended its witness below. Each refusal was a transient HTTP/2 stream error from the public Go module proxy during the open step's `go mod download`. The failing modules varied between attempts (golang.org/x/image, golang.org/x/text, golang.org/x/crypto, github.com/pjbgf/sha1cd, google.golang.org/protobuf, k8s.io/api, k8s.io/client-go, k8s.io/kube-openapi). The fourth refusal, verbatim up to its first module:

```
statusgen verifyrun --open-bracket: refused, no receipt written: could-not-check — `go mod download` for tools/desk failed (exit status 1): go: golang.org/x/image@v0.47.0: read "https://proxy.golang.org/golang.org/x/image/@v/v0.47.0.zip": stream error: stream ID 495; INTERNAL_ERROR; received from peer
```

Other verifiers' open steps were downloading into their own caches at the same time. The open step downloads at all because the image's baked cache predates main's go.mod (#4683). No row 1–9 result from an earlier source carries over to this one.

Row 10's local command ran on the desk host (03:18:24Z–03:18:28Z) and exited 0 with records printed. Just before verifyrun ran row 10, this verifier read the record file. It held 3668 lines, and the newest observed_at was 2026-11-14T02:52:01Z. 3490 of the lines were numeric-attempt check-run records.

- by tool: deskboard 2451, deskmonitor 1009, deskdispatch 27, deskflip 3
- by repository: medici-finance/assay 2579, five other repositories 911

This verifier completed the forge dereference half of row 10's Expect. It read the check-runs endpoint of medici-finance/assay as the verifier App at 03:18:54Z for the newest recorded attempt from each of the two main recording tools:

- 132302430675: recorded by deskboard as close, skipped, at head 876ca4bca37c465d80158bc8c11a5f9346736ef0. The forge returned close, skipped, same head.
- 132305042178: recorded by deskmonitor as build-test, success, at head fe5d63a2a714417192c43a804fd53b154ab2ea07. The forge returned build-test, success, same head.

Both attempts dereference to the recorded conclusion and head.

Host witness, row 10, verbatim:
| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | pass exit=0 | sha256:4ac68d960d8d | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6469 run=05dc0732af25d0e9cef8a8ccf9f8700288e20751671391fb4734a227fbe2fa58 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Risk enumeration: cicheckhistory.go was last changed by the delivery (ccc4318c3), so every risk literal is unchanged and on the same line as on 2026-10-30.

- CICheckSchema = "ci-check-v1" (line 47)
- ciMaxWriteLine = 64 << 10 (61)
- ciMaxReadLine = 1 << 20 (64)
- key separator "\x1f" (97)
- ciLockWait = 2 * time.Second (104)
- directory mode 0o700 (375)
- file mode 0o600 (426) and lock-file mode 0o600 (470)
- group/other mask 0o077 (449–450)
- lock poll 10 * time.Millisecond (488)

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 1 of 10 rows passes the witness (10). Row 10's local command passes on the host, and its forge dereference matches for both named attempts. Rows 1–9 could not run on this source: every open of the v1.0.84 container-netns admission bracket refused in its module download, as quoted above, so no bracket witness exists. No acceptance obligation was observed failing in the deliverable. Blocker attached to #4683.

Next actor: verify-desk. Re-run rows 1–9 in a container-netns bracket once an open step completes its module download, either when proxy load is lower or once the image's cache covers main's go.mod (#4683). Row 1's image causes (b)–(d) of 2026-11-12 are still open in #4683 as well. Status remains implemented.

### Non-implementer verification — 2026-11-18

This re-run is at merged main 9c845402c8c0 (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.87 with a fresh admission (attestation #6956). Since the 2026-11-14 source 876ca4bca37c, the delivered record writer, its tests, its mutation manifest, outboundforge.go, the ci-check-v1 schema doc, deskflip's cicheck_test.go and the changelog fragment are byte-identical, as is the forge golden snapshot. Three delivered files did change: forge.go (+39/−9), forge_github.go (+134/−81) and tools/desk/README.md (+178/−47), from later merges including #6766 and #6754. No added or removed line in the forge.go or forge_github.go diffs touches the databaseId selections, RollupNode or checkRunID, and the README's CI check history paragraph is unchanged. Outside the delivery, the neighbouring forgeresolve.go and its test also changed (forge-host normalisation and redacted remote-parse refusals, #6754), with no change to ResolveForge's single construction site. The databaseId selections the attempt key reads are still in both rollup queries (forge_github.go:858, :890), and the rollup mapping still routes them through checkRunID (:1119).

Runner class: container-netns. The pinned verify-runner v1.0.87 image (sha256:c67baa7a3c8b…, the image.lock pin) ran natively on linux/arm64 with statusgen v1.0.87, go 1.27.4, git 2.56.1 and jq 1.6. The container ran with these settings:

- network: --network none
- filesystem: read-only root, with a 20 GiB tmpfs at /tmp carrying TMPDIR and GOCACHE
- privileges: all capabilities dropped, no-new-privileges, private IPC, an init process, uid 501
- Go: GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly
- module cache: the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below)
- mounts: the verified tree and its git dir, read-only

The run added these inputs, disclosed here:

- a read-only /etc/passwd and /etc/group: the image's own files plus one entry for uid 501
- a writable scratch HOME outside the home, holding a copy of the desk's roster file

No git configuration was injected. The container runs as the uid that owns the mounted tree, so git accepts it without a safe.directory entry.

The open step's module download completed this time, on its first try. The bracket opened at 17:09:56Z and closed at 17:28:36Z, and the bracket digest reports verdict=match. The container run covered the whole table, rows 1–10, in one attempt (17:17:40Z–17:28:08Z).

- Rows 2–9 pass in the container.
- Row 1 reached verifyrun's default 10-minute row limit and is could-not-run. No verdict was produced.
- Row 10 in the container exited 2. It reads the desk host's own record file, which the container does not hold, so that cell reflects the instrument, not the deliverable. The host run of row 10 below is its later witness.

Container witness, rows 1–10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | could-not-run exit=- sandbox=container-netns — timed out after 10m0s — no verdict was produced | sha256:e3b0c44298fc | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:c14d30247d7d | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:934d5afc7a4c | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:8e43614e6a50 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:665ad72ae4fc | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:4c684aab7a9d | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:be257d45aef2 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | fail exit=2 sandbox=container-netns | sha256:e81bc9cd3039 | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:2ded1bc2b15c8ec9dd8a3fa08a545caa03889f4360b13d60c31e628b8a9b2715
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6956 run=a45e59a5c62ed65acacf00c1e98ed5d4fbad31c0382014a818fb525408a2ddc6 source=9c845402c8c00d7c14bda75cd5222fff907fd05d brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=a45e59a5c62ed65acacf00c1e98ed5d4fbad31c0382014a818fb525408a2ddc6 source=9c845402c8c00d7c14bda75cd5222fff907fd05d tree=sha256:2ded1bc2b15c8ec9dd8a3fa08a545caa03889f4360b13d60c31e628b8a9b2715 witness=sha256:259cb9885cde46d43deca12a4eefb44b8da3f672499ea935e5b23be4c1707e82 opened=2026-11-18T17:09:56Z closed=2026-11-18T17:28:36Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | fail exit=2 | sha256:16b42c4db76a | 2026-11-18 | assay-verifier-app[bot] @ 9c845402c8c0 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6956 run=a45e59a5c62ed65acacf00c1e98ed5d4fbad31c0382014a818fb525408a2ddc6 source=9c845402c8c00d7c14bda75cd5222fff907fd05d brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

The host witness of row 10 above is from the same admitted attempt (17:29:38Z–17:29:42Z). It ran after the bracket closed, from the home's root, under the desk host's own account. It also exited 2, and the cause is the instrument again, not the deliverable. Since #6773 (statusgen v1.0.87), every admitted row gets its own fresh, empty HOME and TMPDIR. Row 10's Command reads its input from `~/.config/assay/ci-checks.jsonl`. Under the row's own HOME that path does not exist, so jq stops before it reads a record. The desk host's record file was live while the row ran: it held 5371 records, 5227 of them check-runs with a numeric attempt, from all four recording tools, and the newest was observed at 17:29:15Z. The verifier did not change the row's environment to point it at that file. The forge dereference in row 10's Expect was not run, because no admitted read of the record file exists to compare against. Row 10 is therefore could-not-run on this source. Making it runnable takes either a Verify-row amendment that names the record file through an input the admitted environment carries, or a sanctioned lane for host-state rows. Both are outside this verifier's remit.

Risk literals: tools/desk/internal/deskkit/cicheckhistory.go is byte-identical to 876ca4bca37c, so the enumeration of 2026-11-14 stands unchanged:

- CICheckSchema = "ci-check-v1" (line 47)
- ciMaxWriteLine = 64 << 10 (61)
- ciMaxReadLine = 1 << 20 (64)
- key separator "\x1f" (97)
- ciLockWait = 2 * time.Second (104)
- directory mode 0o700 (375)
- file mode 0o600 (426) and lock-file mode 0o600 (470)
- group/other mask 0o077 (449–450)
- lock poll 10 * time.Millisecond (488)

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 8 of 10 rows pass the container-netns bracket witness (2–9), and the bracket digest matches. Row 1 could not run: it reached verifyrun's 10-minute row limit in the container, and no verdict was produced. Row 10 could not run: its Command reads a path under HOME, and v1.0.87's admitted rows get their own empty HOME (#6773), so the row never read the record file, in the container or on the host. No acceptance obligation was observed failing in the deliverable. Blocker attached to #4683.

Next actor: verify-desk. Re-run row 1 in a container-netns bracket on a less-loaded host, or once the runner's row limit fits the full tools/desk suite (#4683). Row 10 needs a driver-approved Verify-row amendment or a sanctioned lane for host-state rows before it can run under admission. Status remains implemented.
### Correction note: 2026-11-18, verifier App (claude-opus-5-5 verifier, strong tier), merged main c5df2f7f09bb355c9fcd4aad94994a781112c191

This note re-issues the blocked outcome of the 2026-11-18 pass above. No Verify row was re-run for it, and that pass's per-row results, tally and verdict stand unchanged.

- Why: the Evidence edit at 290fd9d11e40 corrected that pass's inventory sentence after its outcome record was written. The record's brief input therefore hashed the brief as it stood before that edit, not as it lands (review finding F2 on #6990). This note exists only so the same blocked outcome can be recorded again as the last write of this landing.
- The re-issued record carries the same outcome (blocked), rows (1 and 10), row results, attempt and blocker (#4683) as the original. It supersedes the outcome record stamped 2026-11-18T17:31:55Z (receipt vw1-552bf9effb96835f), which is removed in this change.
- The declared deliverables are byte-identical between the observed source 9c845402c8c0 and this note's admitted source c5df2f7f09bb, so the record's deliverable inputs are unchanged.

Verification-Attestation: medici-finance/assay#7054 run=c1b642bab4274685ac3d352f1eff871ca0aa697a3fca2bd9ad4c3aa1b232278a source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — 8 of 10 rows pass (2–9); rows 1 and 10 could-not-run (unchanged from the 2026-11-18 pass above).

### Non-implementer verification — 2026-11-19

This re-run is at merged main ebe1601c784b (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.89 with a fresh admission (attestation #7240). Since the 2026-11-18 source 9c845402c8c0, the delivered record writer, its tests, its mutation manifest, the ci-check-v1 schema doc, deskflip's cicheck_test.go, tools/desk/README.md, the changelog fragment, forgeresolve.go and its test are byte-identical. Three delivered neighbours changed, all from #7234 (adb3f979a8, deskevidence lands a read-set file with its witness row): forge.go adds WriteFileInput.Companions and CompanionFile (+13), forge_github.go routes companions to a paired write (+4/−1), and outboundforge.go's WriteFile scans companion fields (+8/−2). None of those lines touches the three recording read overrides, RollupNode, the databaseId selections or checkRunID. The databaseId selections the attempt key reads are still in both rollup queries (forge_github.go:858, :890), and the rollup mapping still routes them through checkRunID (:1119).

Runner class: container-netns. The verify-runner v1.0.89 image (ghcr.io/medici-finance/verify-runner:v1.0.89@sha256:9e1c42a6c8a8…, the reference in the v1.0.89 release's verify-runner-image.txt, checksum-verified against that release's checksums.txt) ran natively on linux/arm64 with statusgen v1.0.89, go 1.27.4, git 2.56.1 and jq 1.6. The container ran with these settings:

- network: --network none
- filesystem: read-only root, with a 20 GiB tmpfs at /tmp carrying TMPDIR and GOCACHE
- privileges: all capabilities dropped, no-new-privileges, private IPC, an init process, uid 501
- Go: GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly
- module cache: the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below)
- roster: the open step's --roster-copy, mounted read-only at /run/assay-roster/roster.env
- mounts: the verified tree and its git dir, read-only
- git: GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0 (the declared verifier Git environment); no git configuration entry was injected

The run added a read-only /etc/passwd and /etc/group (the image's own files plus one entry for uid 501), disclosed here. The container run passed --timeout 40m to verifyrun, raising its per-row wall-clock limit from the 10-minute default that row 1 reached on 2026-11-18; no row Command, filter or sandbox setting changed.

The open step's module download completed on its first try. The bracket opened at 20:23:39Z and closed at 20:32:22Z, and the bracket digest reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The container run covered the whole table, rows 1–10, in one attempt (20:24:01Z–20:32:09Z).

Container witness, rows 1–10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:8661eeb05c23 | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:99e7d76cef72 | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:cb20a2435756 | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:65a645fec4fb | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:f99eb1e0d71c | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:26180ac5cf64 | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:4f4159c7da13 | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | fail exit=2 sandbox=container-netns | sha256:5a563f3b392c | 2026-11-19 | assay-verifier-app[bot] @ ebe1601c784b (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:a04de6435dde967254bbea1ddaf40fb12d67dcbfdb6a3c2291c8b82efdea4664
Container-Image: sha256:9e1c42a6c8a894ff2e81915f3247ce300f7d7ee0f436321c4c4880ce9b0b3c4f
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7240 run=33223d7ce5de5cc456715c7591be95f207575a9d412ff0f56e81dbb2fffdcc7d source=ebe1601c784b5e412590e7c6b814854a0f8ef791 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=33223d7ce5de5cc456715c7591be95f207575a9d412ff0f56e81dbb2fffdcc7d source=ebe1601c784b5e412590e7c6b814854a0f8ef791 tree=sha256:a04de6435dde967254bbea1ddaf40fb12d67dcbfdb6a3c2291c8b82efdea4664 witness=sha256:1f0c70c77e206dbea39ab3dc483480deffbd40a7d2c1b25d032da25dc0d78887 opened=2026-11-19T20:23:39Z closed=2026-11-19T20:32:22Z before=receipt after=check-verifier

Row results, one class per row:

- Rows 2–8 pass in the container.
- Row 1 could not run to a verdict on this instrument (the witness cell reads fail exit=1). It finished inside the raised limit this time. A supplemental re-run of the same command in the same image and envelope, outside the bracket and for no credit (20:32:32Z–20:43:40Z), passed 69 packages and failed 5. Every CI-reader package passed (cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster, cmd/deskdisposition), as did cmd/deskevidence and internal/deskkit, which holds the delivered code (496.3 s). Three failures are the open runner gaps of #6547: cmd/deskinbox (TestParityWalk, TestParityHTMLLoginShapes: "jq: error: scan/2 is not defined", the image ships jq 1.6), cmd/deskperf (TestV4ReadReportFlow: its child build of deskperf tries to download modules offline) and cmd/desksourceguard (TestDefaultPlatform: derived platform "linux-arm64" is not one desk-tools publishes). The other two, cmd/deskpreflight and cmd/deskwt, came from that probe's own envelope (no roster in HOME; git --global writes refused against GIT_CONFIG_GLOBAL=/dev/null): a second supplemental probe of just those two packages, with the roster copy in HOME and no GIT_CONFIG variables (20:44:20Z–20:45:33Z), exited 0 with both ok. No failing test is in a file the delivering change touched. The probes carry no acceptance credit and do not prove which tests failed inside the admitted row.
- Row 9 could not run (check-definition; the witness cell reads pass exit=0). On merged main the command has no delivery diff to judge: a supplemental host run at this source printed "consumers: no brief files in the diff against ebe1601c784b… — nothing to corroborate" and exited 0, so the routing property is never observed (#5346). Per driver ruling (a) on medici-finance/assay#4560, the next actor is #3481.
- Row 10 could not run (the witness cell reads fail exit=2). Its Command reads `~/.config/assay/ci-checks.jsonl`, and admitted rows get their own fresh, empty HOME (#6773), so jq stops on the missing file before it reads a record; the container holds no desk-host state at all. The forge dereference half of its Expect was not run, because no admitted read of the record file exists to compare against. The row is routed in #6991 (needs-decision).

statusgen verifyrun --check on this brief reports 8 pass and 2 fail (exit 1), because it reads the witness cells as written: row 9's pass exit=0 and rows 1 and 10's fail cells. The classification above is the standing one for those three rows (a row stopped before its property is observed is could-not-run; a consumers row with nothing to corroborate earns no credit), so this pass counts 7 pass and 3 could-not-run.

Credit: statusgen verifyrun --bracket-digest --credit on the closed witness file printed credit=could-not-check (the file sits outside a git work tree), so the attempt is recorded uncredited (credit-unchecked) until landing.

Risk literals: tools/desk/internal/deskkit/cicheckhistory.go is byte-identical to 9c845402c8c0, and each literal was re-read at this source on the same line:

- CICheckSchema = "ci-check-v1" (line 47)
- ciMaxWriteLine = 64 << 10 (61)
- ciMaxReadLine = 1 << 20 (64)
- key separator "\x1f" (97)
- ciLockWait = 2 * time.Second (104)
- directory mode 0o700 (375)
- file mode 0o600 (426) and lock-file mode 0o600 (470)
- group/other mask 0o077 (449–450)
- lock poll 10 * time.Millisecond (488)

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

Post-edit checks, run in the home after this subsection was written:

- `deskdispatch --check-verifier --root <home> --brief docs/streams/desk-supervision/brief-31-ci-check-history.md` exited 0. It printed "Issue":7240 with Run 33223d7ce5de…, Source ebe1601c784b…, Model claude-opus-5-5, Tier strong and capability verifier-attestation=checked-clean, tool v1.0.89.
- `statusgen verifyrun --bracket-digest --witness docs/streams/desk-supervision/brief-31-ci-check-history.md` exited 0. Its line for this subsection reads "bracket=L859 header=L843 witness=sha256:1f0c70c77e206dbea39ab3dc483480deffbd40a7d2c1b25d032da25dc0d78887 recorded=sha256:1f0c70c77e206dbea39ab3dc483480deffbd40a7d2c1b25d032da25dc0d78887 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1".

**VERIFY: BLOCKED** — 7 of 10 rows pass the container-netns bracket witness (2–8), and the bracket digest matches. Rows 1, 9 and 10 could not run: row 1 stops on the runner gaps of #6547 outside the delivered code, row 9's command has nothing to corroborate on merged main (next actor #3481, per ruling (a) on medici-finance/assay#4560), and row 10 reads a path under HOME that admitted rows never carry (#6991). No acceptance obligation was observed failing in the deliverable.

Next actor: #6547 for row 1 (runner image: jq 1.7 or later, offline deskperf child build, linux-arm64 platform), #3481 for row 9, and the driver decision on #6991 for row 10. Status remains implemented.

### Non-implementer verification — 2026-11-24

This re-run is at merged main f7e97e6a9e47 (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.92 with a fresh admission (attestation #7575). Since the 2026-11-19 source ebe1601c784b, the delivered record writer, its tests, its mutation manifest, the ci-check-v1 schema doc, deskflip's cicheck_test.go, the changelog fragment, forgeresolve.go and its test are byte-identical. Four delivered files changed through later merges. In outboundforge.go only backendOf changed: it now also unwraps the evidence-landing read scope (#5913). The three recording read overrides (ChecksAtHead, ListOpenChanges and ReviewQueueSnapshot, lines 257, 269 and 285) are unchanged. In forge.go and forge_github.go, the REST ChecksAtHead read now also fills CheckRun.URL, RunID and JobID. CICheckRecord has no such field and cicheckhistory.go is byte-identical, so none of them reaches a record. No changed line touches RollupNode or the databaseId selections. The databaseId selections the attempt key reads are still in both rollup queries (forge_github.go:865, :897), and the rollup mapping still routes them through checkRunID (:1126). The README's CI check history paragraph is unchanged.

Runner class: container-netns. The verify-runner v1.0.92 image (sha256:d3d958719dea…) ran natively on linux/arm64 with statusgen v1.0.92, go 1.27.4, git 2.56.1 and jq 1.6. The container ran with these settings:

- network: --network none
- filesystem: read-only root, with a 20 GiB exec tmpfs at /tmp carrying HOME, TMPDIR and GOCACHE
- privileges: all capabilities dropped, no-new-privileges, private IPC, an init process, uid 501
- Go: GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly
- module cache: the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below)
- roster: the open step's --roster-copy (sha256:8ae054f4fdd1), mounted read-only at /run/assay-roster/roster.env
- mounts: the verified tree and its git dir, read-only
- git: GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0 (the declared verifier Git environment); no git configuration entry was injected

The run added a read-only /etc/passwd and /etc/group (the image's own files plus one entry for uid 501), disclosed here. The container run passed --timeout 40m to verifyrun. No row Command, filter or sandbox setting changed.

The open step's module download completed on its first try. The bracket opened at 17:37:14Z and closed at 17:56:12Z, and the bracket digest reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The container run covered the whole table, rows 1–10, in one attempt (17:37:34Z–17:55:37Z).

Container witness, rows 1–10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:6143079ab691 | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:80890170167e | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:d2e188ad6869 | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:2f2c3af0c7b9 | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:28d9feefc3d8 | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:0986d7574381 | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:3658caacc7e7 | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | fail exit=2 sandbox=container-netns | sha256:84f3b04d10ed | 2026-11-24 | assay-verifier-app[bot] @ f7e97e6a9e47 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:4658ba1b5b06e4f45dbbc88207aa95ac62c12d294cd5bccdb02b9cb2937c3324
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7575 run=b162fd91fcc4ab821af9c892b6d664d71ee8ad07312b60a8a470271b99ce8f51 source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b162fd91fcc4ab821af9c892b6d664d71ee8ad07312b60a8a470271b99ce8f51 source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 tree=sha256:4658ba1b5b06e4f45dbbc88207aa95ac62c12d294cd5bccdb02b9cb2937c3324 witness=sha256:394a9585ec198e7b357976968484a8d08201fee58c20b333165642ce21deebbb opened=2026-11-24T17:37:14Z closed=2026-11-24T17:56:12Z before=receipt after=check-verifier

Row results, one class per row:

- Rows 2–8 pass in the container.
- Row 1 could not run to a verdict on this instrument (the witness cell reads fail exit=1). Three supplemental re-runs of its scope ran afterwards in the same image and envelope, outside the bracket and for no credit:
  - The full command (17:56:26Z–18:11:12Z) passed 67 packages and failed 7. Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition, as did cmd/deskevidence.
  - Three of the failures are the open runner gaps of #6547. cmd/deskinbox fails TestParityWalk, TestParityHTMLLoginShapes and TestShowScreenOracle with "jq: error: scan/2 is not defined", because the image still ships jq 1.6. cmd/deskperf fails TestV4ReadReportFlow because its child build of deskperf tries to download modules offline. cmd/desksourceguard fails TestDefaultPlatform: derived platform "linux-arm64" is not one desk-tools publishes.
  - internal/deskkit, which holds the delivered code, hit go test's default 10-minute package limit. The test running at the time was TestReviewCallerRollback, which builds and runs a nested go test of internal/reviewtest. A second probe of internal/deskkit alone with -timeout 40m (18:11:50Z–18:20:21Z) exited 0: ok in 466.9 s. The 2026-11-19 probe took 496.3 s for the same package. The limit is reached only when the package shares the container with the rest of the suite.
  - cmd/cellctl (TestScrubbedCellShellSuite/env-scrub) and cmd/deskpreflight (TestRealFixtures, TestRealRepo_GitStorageIsOutOfScope: "LINT: REFUSED configuration") failed because the probe's own envelope has no roster in HOME. The admitted row carries the cause of the cmd/deskwt failure too. Admitted rows keep the declared verifier Git pin GIT_CONFIG_GLOBAL=/dev/null, and six deskwt tests either write global git config during fixture setup ("could not lock config file /dev/null") or depend on a $HOME/.gitconfig that git never reads under the pin (medici-finance/assay#7322). A third probe of just those three packages (18:20:38Z–18:26:34Z), with the roster copy in HOME and no GIT_CONFIG variables, exited 0 with all three ok. That probe lifted the pin, so it does not clear cmd/deskwt for row 1. A later scratch re-run of cmd/deskwt alone at this source, on a darwin host with an empty HOME (22:26:26Z–22:33:54Z, no credit), failed TestMaintenanceHookPolicy, TestRoleInitPartialProvision, TestRoleInitBadTransport, TestRoleFetchCredentialIsolation, TestRoleFetchTLSPathContext and TestAddRoleRefusesWhenGitResolvesAnotherTransport with the declared verifier Git variables set, and passed with none set.
  - No failing or timed-out test is in a file the delivering change touched. The probes carry no acceptance credit and do not prove which packages failed inside the admitted row.
- Row 9 could not run (check-definition; the witness cell reads pass exit=0). On merged main the command has no delivery diff to judge. A supplemental host run at this source (17:56:29Z) printed "consumers: no brief files in the diff against f7e97e6a9e47… — nothing to corroborate" and exited 0, so the routing property is never observed. medici-finance/assay#5346 names this brief's bare --consumers row among the rows that pass without judging anything once the brief has merged. The next actor is medici-finance/assay#3481, whose open second case is that --delivery is not bound to the brief's delivering change.
- Row 10 could not run (the witness cell reads fail exit=2). Its Command reads the record file under HOME, and admitted rows get their own fresh, empty HOME (#6773), so jq stops on the missing file before it reads a record. The container also holds no desk-host state. The forge dereference half of its Expect has no admitted read to compare against. The row is routed in #6991 (needs-decision). As a supplemental host observation (no credit), the desk host's record file at 17:37Z held 4251 records written by deskboard, deskdispatch, deskflip, deskmonitor and deskroster, and the row's jq filter printed 4104 lines from it.

statusgen verifyrun --check on this subsection's table reads the witness cells as written: row 9 as pass exit=0 and rows 1 and 10 as fail. The classification above is the standing one for those three rows: a row stopped before its property is observed is could-not-run, and a consumers row with nothing to corroborate earns no credit. This pass therefore counts 7 pass and 3 could-not-run.

Credit: statusgen verifyrun --bracket-digest --credit on the scratch witness file printed credit=could-not-check, because that file sits outside a git work tree. The outcome record lists the attempt as uncredited (credit-unchecked).

Risk literals: tools/desk/internal/deskkit/cicheckhistory.go is byte-identical to ebe1601c784b, and each literal was re-read at this source on the same line:

- CICheckSchema = "ci-check-v1" (line 47)
- ciMaxWriteLine = 64 << 10 (61)
- ciMaxReadLine = 1 << 20 (64)
- key separator "\x1f" (97)
- ciLockWait = 2 * time.Second (104)
- directory mode 0o700 (375)
- file mode 0o600 (426) and lock-file mode 0o600 (470)
- group/other mask 0o077 (449–450)
- lock poll 10 * time.Millisecond (488)

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 7 of 10 rows pass the container-netns bracket witness (2–8), and the bracket digest matches. Rows 1, 9 and 10 could not run. Row 1 stops on the runner gaps of medici-finance/assay#6547, on the declared verifier Git pin that admitted rows keep (cmd/deskwt, medici-finance/assay#7322), and on its package time limit under whole-suite load, all outside the delivered code. Row 9's command has nothing to corroborate on merged main (medici-finance/assay#5346; next actor medici-finance/assay#3481). Row 10 reads a path under HOME that admitted rows never carry (medici-finance/assay#6991). No acceptance obligation was observed failing in the deliverable.

Next actor: medici-finance/assay#6547 for row 1 (runner image: jq 1.7 or later, offline deskperf child build, linux-arm64 platform), and medici-finance/assay#7322 for row 1's cmd/deskwt tests under the admitted GIT_CONFIG_GLOBAL=/dev/null pin; row 1 also needs a runner on which internal/deskkit finishes inside go test's 10-minute package limit under whole-suite load. medici-finance/assay#3481 for row 9, and the driver decision on medici-finance/assay#6991 for row 10. Status remains implemented.

### Non-implementer verification — 2026-11-25

This re-run is at merged main 77ff0f2222a2 (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.94 with a fresh admission (attestation #7675). Since the 2026-11-24 source f7e97e6a9e47, the only delivered paths that changed are this brief (its Evidence landing) and tools/desk/README.md. The README changes are four hunks outside its CI check history paragraph, which is unchanged. The record writer, its tests, its mutation manifest, the ci-check-v1 schema doc, outboundforge.go, forge.go, forge_github.go, deskflip's cicheck_test.go, its golden fixture, forgeresolve.go and its test are byte-identical. The changelog fragment, changelog/desk-supervision-31.md, is absent at both sources; the v1.0.39 changelog aggregation cleared it. The databaseId selections the attempt key reads are still in both rollup queries (forge_github.go:865, :897), and the rollup mapping still routes them through checkRunID (:1126).

Runner class: container-netns. The verify-runner v1.0.94 image (sha256:79e23ec185b1…, the digest the house release pin names) ran natively on linux/arm64 with statusgen v1.0.94, go 1.27.4, git 2.56.1 and jq 1.6. The container ran with these settings:

- network: --network none
- filesystem: read-only root, with a 20 GiB exec tmpfs at /tmp carrying HOME, TMPDIR and GOCACHE
- privileges: all capabilities dropped, no-new-privileges, private IPC, an init process, uid 501
- Go: GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly
- module cache: the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below)
- roster: the open step's --roster-copy (sha256:8ae054f4fdd1), mounted read-only at /run/assay-roster/roster.env
- mounts: the verified tree and its git dir, read-only
- git: GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0 (the declared verifier Git environment); no git configuration entry was injected

The run added a read-only /etc/passwd and /etc/group (the image's own files plus one entry for uid 501), disclosed here. The container run passed --timeout 40m to verifyrun. No row Command, filter or sandbox setting changed.

The open step's module download completed on its first try. The bracket opened at 03:55:51Z and closed at 04:01:34Z, and the bracket digest reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. The container run covered the whole table, rows 1–10, in one attempt (03:56:01Z–04:01:18Z).

Container witness, rows 1–10, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:adaefd30d0ba | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:c14d30247d7d | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:abfb1211696b | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:98264bacd569 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:34ab899c6784 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:85b0285f6c4a | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:178c9ae83e9a | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | fail exit=2 sandbox=container-netns | sha256:999024fcb921 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7675 run=9087c0a8acb4da0af5563cb43ef87c5456a6040691255c7d9f30ab4b63f09d1f source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=9087c0a8acb4da0af5563cb43ef87c5456a6040691255c7d9f30ab4b63f09d1f source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:ad39339af4cb8ef71b0617a781b7cf8ce76d5a451ad84abdc5247256a16f2ee5 opened=2026-11-25T03:55:51Z closed=2026-11-25T04:01:34Z before=receipt after=check-verifier

Row results, one class per row:

- Rows 2–8 pass in the container.
- Row 1 could not run to a verdict on this instrument (the witness cell reads fail exit=1). A supplemental re-run of the full command ran afterwards in the same image and envelope, without the roster mount, outside the bracket and for no credit (04:01:46Z–04:08:06Z, exit 1):
  - It passed 68 packages and failed 6. Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition, as did cmd/deskevidence. internal/deskkit, which holds the delivered code, passed inside go test's default package limit this time (ok in 308.8 s).
  - Three of the failures are the open runner gaps of medici-finance/assay#6547. cmd/deskinbox fails TestParityHTMLLoginShapes, TestShowScreenOracle and its parity tests with "jq: error: scan/2 is not defined", because the image still ships jq 1.6. cmd/deskperf fails TestV4ReadReportFlow because its child build of deskperf tries to look modules up with GOPROXY=off. cmd/desksourceguard fails TestDefaultPlatform: derived platform "linux-arm64" is not one desk-tools publishes.
  - cmd/deskwt fails its role-init and maintenance fixture tests under the declared verifier Git pin, which admitted rows keep (fixture setup "git config --global ...: exit status 255"; medici-finance/assay#7322).
  - cmd/deskpreflight (TestRealFixtures, TestRealRepo_GitStorageIsOutOfScope) and cmd/cellctl (TestScrubbedCellShellSuite/check-roster) fail where the probe's own envelope has no roster in HOME. cmd/cellctl's binary tests also fail building cellctl with "error obtaining VCS status: exit status 128". A plain go build of cmd/cellctl in the same image, mounts and Git environment (no credit) exited 0, and git status and git log read the tree there. The cause is not isolated and is tracked in #7788. cmd/cellctl is outside the delivered code.
  - No failing test is in a file the delivering change touched. The probe carries no acceptance credit and does not prove which packages failed inside the admitted row.
- Row 9 could not run (check-definition; the witness cell reads pass exit=0). On merged main the command has no delivery diff to judge. A supplemental host run at this source (04:01:54Z) printed "consumers: no brief files in the diff against 77ff0f2222a28df926c38ad30fea4a368173712e — nothing to corroborate" and exited 0, so the routing property is never observed. medici-finance/assay#5346 names this brief's bare --consumers row among the rows that pass without judging anything once the brief has merged. The next actor is medici-finance/assay#3481, whose open second case is that --delivery is not bound to the brief's delivering change.
- Row 10 could not run (the witness cell reads fail exit=2). Its Command reads the record file under HOME, and admitted rows get their own fresh, empty HOME (#6773), so jq stops on the missing file before it reads a record. The container also holds no desk-host state. The forge dereference half of its Expect has no admitted read to compare against. The row is routed in medici-finance/assay#6991 (needs-decision, no driver ruling yet). As a supplemental host observation (no credit), the desk host's record file at 04:01Z held 3855 records written by deskboard, deskmonitor, deskdispatch, deskflip, deskdisposition and deskroster, and the row's jq filter printed 3685 lines from it. The forge dereference was not run.

statusgen verifyrun --check on this subsection's table reads the witness cells as written: row 9 as pass exit=0 and rows 1 and 10 as fail. The classification above is the standing one for those three rows: a row stopped before its property is observed is could-not-run, and a consumers row with nothing to corroborate earns no credit. This pass therefore counts 7 pass and 3 could-not-run.

Credit: statusgen verifyrun --bracket-digest --credit on the scratch witness file printed credit=could-not-check, because that file sits outside a git work tree. After this Evidence landed, the same check on the landed brief with --source 77ff0f2222a2 printed verdict=match credit=credited for this subsection's bracket (opened 03:55:51Z, closed 04:01:34Z). Attempt 1 (03:56:01Z–04:01:18Z) is the only attempt inside it, so the outcome record lists that attempt as credited.

Risk literals: tools/desk/internal/deskkit/cicheckhistory.go is byte-identical to f7e97e6a9e47, and each literal was re-read at this source on the same line:

- CICheckSchema = "ci-check-v1" (line 47)
- ciMaxWriteLine = 64 << 10 (61)
- ciMaxReadLine = 1 << 20 (64)
- key separator "\x1f" (97)
- ciLockWait = 2 * time.Second (104)
- directory mode 0o700 (375)
- file mode 0o600 (426) and lock-file mode 0o600 (470)
- group/other mask 0o077 (449–450)
- lock poll 10 * time.Millisecond (488)

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 7 of 10 rows pass the container-netns bracket witness (2–8), and the bracket digest matches. Rows 1, 9 and 10 could not run. Row 1 stops on the runner gaps of medici-finance/assay#6547 and on the declared verifier Git pin that admitted rows keep (cmd/deskwt, medici-finance/assay#7322), and on a cmd/cellctl test build that cannot read VCS status (#7788), all outside the delivered code. Row 9's command has nothing to corroborate on merged main (medici-finance/assay#5346; next actor medici-finance/assay#3481). Row 10 reads a path under HOME that admitted rows never carry (medici-finance/assay#6991). No acceptance obligation was observed failing in the deliverable.

Next actor: medici-finance/assay#6547 for row 1 (runner image: jq 1.7 or later, offline deskperf child build, linux-arm64 platform), and medici-finance/assay#7322 for row 1's cmd/deskwt tests under the admitted GIT_CONFIG_GLOBAL=/dev/null pin; #7788 for row 1's cmd/cellctl VCS-status build failure. medici-finance/assay#3481 for row 9, and the driver decision on medici-finance/assay#6991 for row 10. Status remains implemented.

### Non-implementer verification — 2026-12-03

This re-run is at merged main d78ad5a18857 (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.97 with a fresh admission (attestation medici-finance/assay#8267). Since the 2026-11-25 source 77ff0f2222a2, five delivered paths changed:

- this brief: its Evidence landing.
- the stream index: another brief's status cell.
- tools/desk/README.md: hunks outside its CI check history paragraph, which is unchanged.
- tools/desk/internal/deskkit/forge.go: new Issue and Comment fields.
- tools/desk/internal/deskkit/forge_github.go: a new open-change rows query that requests no status rollup, an author numeric-id mapping, and an oversize-file blob read.

The record writer, its tests, its mutation manifest, the ci-check-v1 schema doc, outboundforge.go, deskflip's cicheck_test.go and its golden fixture are byte-identical. No change since the 2026-11-25 source touches a check-run or status read, and both rollup queries still select the check-run id. Row 4 is the rows' own guard on extra forge reads. The changelog fragment, changelog/desk-supervision-31.md, is still absent: the v1.0.39 release aggregation consumed it.

Runner class: container-netns. The verify-runner v1.0.97 image (sha256:06f160b2470a…, the digest the release pin names) ran natively on linux/arm64 with statusgen v1.0.97, go 1.27.4, git 2.56.1 and jq 1.6. The container ran with these settings:

- network: --network none
- filesystem: read-only root, with a 20 GiB exec tmpfs at /tmp carrying HOME, TMPDIR and GOCACHE
- privileges: all capabilities dropped, no-new-privileges, private IPC, an init process, uid 501
- Go: GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly
- module cache: the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below)
- roster: the open step's --roster-copy (sha256:f95257488efc), mounted read-only at /run/assay-roster/roster.env
- mounts: the verified tree and its git dir, read-only
- git: GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0 (the declared verifier Git environment); no git configuration entry was injected

The run added a read-only /etc/passwd and /etc/group, disclosed here: the image's own files plus one entry for uid 501. The container run passed --timeout 40m to verifyrun. No row's Command, filter or sandbox setting changed.

The open step's module download completed on its first try. The bracket opened at 16:58:05Z and closed at 17:12:35Z. The bracket digest reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1.

The rows are split into two disjoint selections:

- The container bracket ran rows 1–8 in one attempt (16:58:39Z–17:10:58Z).
- Rows 9 and 10 ran on the host as a --rows 9,10 selection (17:13:09Z–17:13:34Z). Row 9 needs the repository's diff history, and row 10 reads desk-host state.

Container witness, rows 1–8, verbatim:

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:80e21470bdd6 | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:99e7d76cef72 | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:a7afb9ff11ef | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:62f4a53823fb | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:4ed0fbef9957 | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:45c5e59f506a | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:86aa8e022f83ca98c8f920a5b263a57422d6931127686fdd0233dda5adf16dea
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8267 run=29f9ed9005fbd1aef6a887afffe156d77679336c6a54295bc427a0c6e031bf5e source=d78ad5a18857a78fb9aee62c7f746e8f02b564f1 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=29f9ed9005fbd1aef6a887afffe156d77679336c6a54295bc427a0c6e031bf5e source=d78ad5a18857a78fb9aee62c7f746e8f02b564f1 tree=sha256:86aa8e022f83ca98c8f920a5b263a57422d6931127686fdd0233dda5adf16dea witness=sha256:3e134a2de5ef38d2d6323d2d47dd5ecd94f5a7127a7869cef0d5db35b5f47a51 opened=2026-12-03T16:58:05Z closed=2026-12-03T17:12:35Z before=receipt after=check-verifier

Host witness, rows 9–10, verbatim (statusgen verifyrun --rows 9,10 on the darwin host, exit 2):

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 9 | `statusgen --consumers --root .` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (on-behalf-of human:ian) (forge-identity) |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | fail exit=2 | sha256:8871fb894c23 | 2026-12-03 | assay-verifier-app[bot] @ d78ad5a18857 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8267 run=29f9ed9005fbd1aef6a887afffe156d77679336c6a54295bc427a0c6e031bf5e source=d78ad5a18857a78fb9aee62c7f746e8f02b564f1 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Row results, one class per row:

- Rows 2–8 pass in the container.
- Row 1 could not run to a verdict on this instrument; the witness cell reads fail exit=1. A supplemental re-run of the full command ran afterwards in the same image and envelope, outside the bracket and for no credit (17:13:03Z–17:25:01Z, exit 1). It passed 69 packages and failed 5:
  - The delivered code's package passed: internal/deskkit (ok in 493.2 s).
  - Every CI-reader package passed: cmd/deskflip, cmd/deskboard, cmd/deskdispatch, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. So did cmd/deskevidence.
  - cmd/cellctl passed this time, so the VCS-status build failure of medici-finance/assay#7788 was not observed.
  - Three failures are the open runner gaps of medici-finance/assay#6547:
    - cmd/deskinbox fails its parity, show and risk-veto tests with "jq: error: scan/2 is not defined", because the image still ships jq 1.6.
    - cmd/deskperf fails TestV4ReadReportFlow because its child build of deskperf tries to download modules under GOPROXY=off.
    - cmd/desksourceguard fails TestDefaultPlatform with: derived platform "linux-arm64" is not one desk-tools publishes.
  - cmd/deskwt fails its maintenance-hook and role-init fixture tests under the declared verifier Git pin, which admitted rows keep (medici-finance/assay#7322). The fixture setup fails with "git config --global ...: exit status 255" and "error: could not lock config file /dev/null: Permission denied".
  - cmd/deskpreflight fails TestRealFixtures and TestRealRepo_GitStorageIsOutOfScope with "statusgen --lint exited 5 ... LINT: REFUSED configuration", because the probe's own envelope has no roster in HOME.
  - No failing test is in a file the delivering change touched. The probe carries no acceptance credit and does not prove which packages failed inside the admitted row.
- Row 9 could not run. The host witness cell carries the sandbox refusal verbatim: darwin has no unshare --net network-off sandbox. Even where the row can run, on merged main the command has no delivery diff to judge (check-definition). A supplemental host run at this source (17:13:53Z, no credit) printed "consumers: no brief files in the diff against d78ad5a18857a78fb9aee62c7f746e8f02b564f1 — nothing to corroborate" and exited 0, so the routing property is never observed. medici-finance/assay#5346 names this brief's bare --consumers row among the rows that pass without judging anything once the brief has merged. The next actor is medici-finance/assay#3481, whose open second case is that --delivery is not bound to the brief's delivering change.
- Row 10 could not run; the host witness cell reads fail exit=2. Exit 2 is jq's could-not-open status. Its Command reads the record file under HOME, and admitted rows run with their own fresh, empty HOME (medici-finance/assay#6773), so jq stops before it reads a record. The forge-dereference half of its Expect has no admitted read to compare against. The row is routed in medici-finance/assay#6991, which is needs-decision with no driver ruling yet.

  A supplemental host observation (17:13:59Z, no credit) read the desk host's record file:
  - it held 7726 ci-check-v1 records: 7459 check-run and 267 status;
  - deskboard wrote 5240 of them, deskmonitor 2267, deskdispatch 193, deskroster 19 and deskflip 7;
  - the row's jq filter exited 0 and printed 7459 lines.

  No forge dereference was run.

statusgen verifyrun --check reads these witness cells as written: rows 1 and 10 as fail, and row 9 as could-not-run. The classification above is the standing one for those three rows: a row stopped before its property is observed is could-not-run, and a consumers row with nothing to corroborate earns no credit. This pass therefore counts 7 pass and 3 could-not-run.

Credit: statusgen verifyrun --bracket-digest --credit on the scratch witness file printed credit=could-not-check, because that file sits outside a git work tree. Attempt 1, the container run of rows 1–8 (16:58:39Z–17:10:58Z), is the only attempt inside the bracket, which opened at 16:58:05Z and closed at 17:12:35Z. Attempt 2, the host run of rows 9–10 (17:13:09Z–17:13:34Z), is outside the bracket and earns no credit.

Risk literals: tools/desk/internal/deskkit/cicheckhistory.go is byte-identical to 77ff0f2222a2, and each literal was re-read at this source on the same line:

- CICheckSchema = "ci-check-v1" @ tools/desk/internal/deskkit/cicheckhistory.go:47
- ciMaxWriteLine = 64 << 10 @ tools/desk/internal/deskkit/cicheckhistory.go:61
- ciMaxReadLine = 1 << 20 @ tools/desk/internal/deskkit/cicheckhistory.go:64
- record key separator = "\x1f" @ tools/desk/internal/deskkit/cicheckhistory.go:97
- ciLockWait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104
- directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375
- file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426
- group/other mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 (cleared at 450)
- lock-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:470
- lock poll = 10 * time.Millisecond @ tools/desk/internal/deskkit/cicheckhistory.go:488

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and none was run.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 7 of 10 rows pass the container-netns bracket witness (2–8), and the bracket digest matches. Rows 1, 9 and 10 could not run:

- Row 1 stops on the runner gaps of medici-finance/assay#6547, on the declared verifier Git pin that admitted rows keep (cmd/deskwt, medici-finance/assay#7322), and on a probe-envelope roster refusal in cmd/deskpreflight, all outside the delivered code.
- Row 9 has no network-off sandbox on the darwin host, and its command has nothing to corroborate on merged main (medici-finance/assay#5346; next actor medici-finance/assay#3481).
- Row 10 reads a path under HOME that admitted rows never carry (medici-finance/assay#6991).

No acceptance obligation was observed failing in the deliverable.

Next actors:

- Row 1: medici-finance/assay#6547 (runner image: jq 1.7 or later, an offline deskperf child build, the linux-arm64 platform), and medici-finance/assay#7322 for the cmd/deskwt tests under the admitted GIT_CONFIG_GLOBAL=/dev/null pin.
- Row 9: medici-finance/assay#3481.
- Row 10: the driver decision on medici-finance/assay#6991.

Status remains implemented.

### Non-implementer verification — 2026-12-05

This re-run is at merged main 9354d68a5d0c (delivery: squash ccc4318c397d, #2423), under desk tools v1.0.98 with a fresh admission (attestation medici-finance/assay#8439). Since the 2026-12-03 source d78ad5a18857, four delivered paths changed:

- this brief: its 2026-12-03 Evidence landing.
- tools/desk/README.md: hunks outside its CI check history paragraph, which is unchanged.
- tools/desk/internal/deskkit/forge.go: a new open-only option on the issue search input.
- tools/desk/internal/deskkit/forge_github.go: issue search gains open-only scoping and refuses an incomplete result set.

The record writer, its tests, its mutation manifest, the ci-check-v1 schema doc, outboundforge.go, deskflip's cicheck_test.go, its golden fixture and the stream index are byte-identical. No change since the 2026-12-03 source touches a check-run or status read, and both rollup queries still select the check-run id. Row 4 is the rows' own guard on extra forge reads. The changelog fragment, changelog/desk-supervision-31.md, is still absent: the v1.0.39 release aggregation consumed it.

Runner class: container-netns. The verify-runner v1.0.98 image (sha256:0355cf391177…, the digest the release pin names) ran natively on linux/arm64 with statusgen v1.0.98, go 1.27.4, git 2.56.1 and jq 1.6. The container ran with these settings:

- network: --network none
- filesystem: read-only root, with a 20 GiB exec tmpfs at /tmp carrying HOME, TMPDIR and GOCACHE
- privileges: all capabilities dropped, no-new-privileges, private IPC, an init process, and the uid:gid the open step printed (501:20)
- Go: GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly
- module cache: the fresh one the open step downloaded against the home's go.sum for every listed module root, mounted read-only at /go/pkg/mod (Module-Cache line below)
- roster: the open step's --roster-copy (sha256:f95257488efc), mounted read-only at /run/assay-roster/roster.env
- mounts: the verified tree read-only; the open step's --git-history directory (digest sha256:18e16de90b92), read-only at the path the home's .git file names; the admission receipt and the fail-first history pack, read-only
- git: GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0 (the declared verifier Git environment); no git configuration entry was injected

The run added a read-only /etc/passwd and /etc/group, disclosed here: the image's own files plus one passwd entry for uid 501 (gid 20 already exists in the image). The container run passed --timeout 40m to verifyrun. No row's Command, filter or sandbox setting changed.

The open step's module download completed on its first try. The bracket opened at 00:55:05Z and closed at 01:21:55Z. The bracket digest reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1.

The rows are split into two disjoint selections:

- The container bracket ran rows 1–8 in one attempt (01:06:10Z–01:21:42Z), with --fail-first against the delivering commit.
- Rows 9 and 10 ran on the host as a --rows 9,10 --fail-first selection (01:22:07Z–01:22:12Z). Row 9 needs the repository's diff history, and row 10 reads desk-host state.

Container witness, rows 1–8, verbatim:

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:f4170863c032 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:99e7d76cef72 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:cb20a2435756 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:62f4a53823fb | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:f33a18764f6d | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:b9d1af72fe30 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Tree-Digest: sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8439 run=44b0643d694ae3c51711c05dcf3038b86959800e3b2e29be9541041712a2c6be source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=44b0643d694ae3c51711c05dcf3038b86959800e3b2e29be9541041712a2c6be source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 tree=sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e witness=sha256:83bfa621a61bb50e5dcd9f8652cf311fa52d8ee81286106cdd5ba5472273a402 opened=2026-12-05T00:55:05Z closed=2026-12-05T01:21:55Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Host witness, rows 9–10, verbatim (statusgen verifyrun --rows 9,10 --fail-first on the darwin host, exit 2):

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 9 | `statusgen --consumers --root .` | could-not-run exit=- sandbox=unshare — check:ci hermetic execution requires a network-off sandbox, unavailable on this host: the network sandbox uses `unshare --net`, a Linux facility, and this host is darwin. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net` | sha256:e3b0c44298fc | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
| 10 | `jq -r 'select(.kind=="check-run" and (.attempt\|test("^[0-9]+$"))) \| "\(.repo) \(.attempt) \(.conclusion)"' ~/.config/assay/ci-checks.jsonl` | fail exit=2 | sha256:252407f1fee1 | 2026-12-05 | assay-verifier-app[bot] @ 9354d68a5d0c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=- not-selected · head=9354d68a5d0c |
Verification-Attestation: medici-finance/assay#8439 run=44b0643d694ae3c51711c05dcf3038b86959800e3b2e29be9541041712a2c6be source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Row results, one class per row:

- Rows 2–8 pass in the container.
- Row 1 could not run to a verdict on this instrument; the witness cell reads fail exit=1. A supplemental re-run of the full command ran afterwards in the same image and envelope, outside the bracket and for no credit (01:22:28Z–01:33:36Z, exit 1). It passed 65 packages and failed 9:
  - The delivered code's package failed one test, TestSharedReadLowerScope, which is not in a delivered file. It stops with "cannot resolve which forge serves example-org/own: no ASSAY_REPO_FORGES entry names it, and the origin remote's host is absent".
  - The same forge-resolution refusal fails cmd/deskboard (TestNonProbingVerbs_OmitMainHealth, TestDispatch_VerbInventory, TestDetectNonCommitResolution), the cmd/deskdispatch model-stamp and stamp-only tests (exit 6), and four cmd/scanloop TestRun cases whose trust read refuses on it. The v1.0.98 open step builds the container's git history from the admitted source only, and that directory carries no remotes, so tests that resolve the forge from the checkout's origin remote now fail in this lane. On the 2026-12-03 v1.0.97 lane, which mounted the real git directory, internal/deskkit, cmd/deskboard and cmd/deskdispatch passed. This is the non-hermetic test class of medici-finance/assay#4322; this pass added the new shape there as a comment.
  - cmd/deskpreflight fails TestRealFixtures and TestRealRepo_GitStorageIsOutOfScope with lint exit 5 (REFUSED configuration), because the probe's envelope has no roster in HOME (also medici-finance/assay#4322).
  - Three failures are the open runner gaps of medici-finance/assay#6547: cmd/deskinbox ("jq: error: scan/2 is not defined" under jq 1.6), cmd/deskperf TestV4ReadReportFlow (its child build tries to download modules under GOPROXY=off), and cmd/desksourceguard TestDefaultPlatform (derived platform "linux-arm64" is not one desk-tools publishes).
  - cmd/deskwt fails its maintenance-hook, review-retirement and role-init fixture tests under the declared verifier Git pin, which admitted rows keep (medici-finance/assay#7322): "error: could not lock config file /dev/null: Permission denied".
  - Every other CI-reader package passed: cmd/deskflip, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition. So did cmd/deskevidence and cmd/cellctl.
  - No failing test is in a file the delivering change touched. The probe carries no acceptance credit and does not prove which packages failed inside the admitted row.
- Row 9 could not run. The host witness cell carries the sandbox refusal verbatim: darwin has no unshare --net network-off sandbox. Even where the row can run, on merged main the command has no delivery diff to judge (check-definition). A supplemental host run at this source (01:22:29Z, no credit) printed "consumers: no brief files in the diff against 9354d68a5d0cb8e26811f9d399d1569fce5c2370 — nothing to corroborate" and exited 0, so the routing property is never observed. medici-finance/assay#5346 names this brief's bare --consumers row among the rows that pass without judging anything once the brief has merged. The next actor is medici-finance/assay#3481, whose open second case is that --delivery is not bound to the brief's delivering change.
- Row 10 could not run; the host witness cell reads fail exit=2. Exit 2 is jq's could-not-open status. Its Command reads the record file under HOME, and admitted rows run with their own fresh, empty HOME (medici-finance/assay#6773), so jq stops before it reads a record. The row is routed in medici-finance/assay#6991, which is needs-decision with no driver ruling yet.

  A supplemental host observation (01:22:30Z, no credit) read the desk host's record file:
  - it held 2320 ci-check-v1 records: 2237 check-run and 83 status;
  - deskboard wrote 2107 of them, deskmonitor 188, deskdispatch 13, deskflip 10 and deskdisposition 2;
  - the row's jq filter exited 0 and printed 2237 lines.

  A supplemental forge dereference (01:22:33Z, verifier App, no credit) read two recorded medici-finance/assay check-run attempts back from the forge. Attempt 145473980355 returned conclusion failure at head 505effad2d52, and attempt 145483133107 returned skipped at head 9354d68a5d0c. Both match their records' conclusion and head.

statusgen verifyrun --check reads these witness cells as written: rows 1 and 10 as fail, and row 9 as could-not-run. The classification above is the standing one for those three rows: a row stopped before its property is observed is could-not-run, and a consumers row with nothing to corroborate earns no credit. This pass therefore counts 7 pass and 3 could-not-run.

Fail-first: both selections ran with --fail-first against ccc4318c397d. No selected row is risk-bearing, so every Base cell reads base=- not-selected and no base result was produced.

Credit: statusgen verifyrun --bracket-digest --credit on the scratch witness file printed credit=could-not-check, because that file sits outside a git work tree. Attempt 1, the container run of rows 1–8 (01:06:10Z–01:21:42Z), is the only attempt inside the bracket, which opened at 00:55:05Z and closed at 01:21:55Z. Attempt 2, the host run of rows 9–10 (01:22:07Z–01:22:12Z), is outside the bracket and earns no credit.

Risk literals: tools/desk/internal/deskkit/cicheckhistory.go is byte-identical to d78ad5a18857, and each literal was re-read at this source on the same line:

- CICheckSchema = "ci-check-v1" @ tools/desk/internal/deskkit/cicheckhistory.go:47
- ciMaxWriteLine = 64 << 10 @ tools/desk/internal/deskkit/cicheckhistory.go:61
- ciMaxReadLine = 1 << 20 @ tools/desk/internal/deskkit/cicheckhistory.go:64
- record key separator = "\x1f" @ tools/desk/internal/deskkit/cicheckhistory.go:97
- ciLockWait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104
- directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375
- file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426
- group/other mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 (cleared at 450)
- lock-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:470
- lock poll = 10 * time.Millisecond @ tools/desk/internal/deskkit/cicheckhistory.go:488

The ranking is unchanged:

1. The privacy modes and the mask, because a disclosure cannot be undone.
2. The bounded lock wait, because it bounds latency on the flip and board read paths.
3. The schema, key and size literals. These are analysis-integrity identifiers whose vocabulary the Task defines.
4. The poll interval.

The brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed.

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: BLOCKED** — 7 of 10 rows pass the container-netns bracket witness (2–8), and the bracket digest matches. Rows 1, 9 and 10 could not run:

- Row 1 stops on tests that resolve the forge from the checkout's origin remote or read the ambient roster, which the v1.0.98 lane's remote-free git history and roster-free HOME do not carry (medici-finance/assay#4322); on the runner gaps of medici-finance/assay#6547; and on the declared verifier Git pin that admitted rows keep (cmd/deskwt, medici-finance/assay#7322). All are outside the delivered code.
- Row 9 has no network-off sandbox on the darwin host, and its command has nothing to corroborate on merged main (medici-finance/assay#5346; next actor medici-finance/assay#3481).
- Row 10 reads a path under HOME that admitted rows never carry (medici-finance/assay#6991).

No acceptance obligation was observed failing in the deliverable.

Next actors:

- Row 1: medici-finance/assay#4322 (test-owned forge, roster and configuration fixtures), medici-finance/assay#6547 (runner image: jq 1.7 or later, an offline deskperf child build, the linux-arm64 platform), and medici-finance/assay#7322 for the cmd/deskwt tests under the admitted GIT_CONFIG_GLOBAL=/dev/null pin.
- Row 9: medici-finance/assay#3481.
- Row 10: the driver decision on medici-finance/assay#6991.

Status remains implemented.

### Non-implementer verification — 2026-12-18

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd tools/desk && go test ./internal/deskkit/... ./cmd/...` | fail exit=1 sandbox=container-netns | sha256:7894ca844700 | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_RecordsBothKinds$' -v > "${TMPDIR:-/tmp}/b31-kinds.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_RecordsBothKinds' "${TMPDIR:-/tmp}/b31-kinds.out"` | pass exit=0 sandbox=container-netns | sha256:82ff82e2c8dc | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_Dedupe$' -v > "${TMPDIR:-/tmp}/b31-dedupe.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_Dedupe' "${TMPDIR:-/tmp}/b31-dedupe.out"` | pass exit=0 sandbox=container-netns | sha256:99e7d76cef72 | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_NoExtraForgeReads$' -v > "${TMPDIR:-/tmp}/b31-reads.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_NoExtraForgeReads' "${TMPDIR:-/tmp}/b31-reads.out"` | pass exit=0 sandbox=container-netns | sha256:a7afb9ff11ef | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckHistory_ReadUnchangedOnRecorderFailure$' -v > "${TMPDIR:-/tmp}/b31-fail.out" 2>&1 && grep -F -e '--- PASS: TestCICheckHistory_ReadUnchangedOnRecorderFailure' "${TMPDIR:-/tmp}/b31-fail.out"` | pass exit=0 sandbox=container-netns | sha256:2f2c3af0c7b9 | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/desk && go test ./cmd/deskflip/ -run '^TestFlip_LeavesCICheckRecords$' -v > "${TMPDIR:-/tmp}/b31-flow.out" 2>&1 && grep -F -e '--- PASS: TestFlip_LeavesCICheckRecords' "${TMPDIR:-/tmp}/b31-flow.out"` | pass exit=0 sandbox=container-netns | sha256:59b5f44be704 | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 7 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestCICheckRecord_NoFreeTextFields$' -v > "${TMPDIR:-/tmp}/b31-fields.out" 2>&1 && grep -F -e '--- PASS: TestCICheckRecord_NoFreeTextFields' "${TMPDIR:-/tmp}/b31-fields.out"` | pass exit=0 sandbox=container-netns | sha256:dfedeac01d9e | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd tools/desk && go test ./internal/deskkit/ -run '^TestForgeSingleConstructionSite$' -v > "${TMPDIR:-/tmp}/b31-site.out" 2>&1 && grep -F -e '--- PASS: TestForgeSingleConstructionSite' "${TMPDIR:-/tmp}/b31-site.out"` | pass exit=0 sandbox=container-netns | sha256:03f84dbfea24 | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `statusgen --consumers --root .` | pass exit=0 sandbox=container-netns | sha256:90df476f6d0a | 2026-12-18 | assay-verifier-app[bot] @ 6c9b2bdfe7d7 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9234 run=c4984421eb33d5fa560fec8e2a4ac01a5bbd812888f7832199be7b4e1adaea22 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe brief=docs/streams/desk-supervision/brief-31-ci-check-history.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=c4984421eb33d5fa560fec8e2a4ac01a5bbd812888f7832199be7b4e1adaea22 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe tree=sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af witness=sha256:bf8429d1e93c776bb8673175618c9e40b8ea2bde1d7ae4b3d4bdfe0d16607281 opened=2026-12-18T19:10:08Z closed=2026-12-18T19:31:14Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Source 6c9b2bdfe7d7 on merged main, desk tools v1.0.104, verifier attestation medici-finance/assay#9234 (model claude-opus-5-5, tier strong). deskdispatch --check-verifier admitted the home before any row ran.

The bracket opened at 19:10:08Z and closed at 19:31:14Z, and the bracket digest reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. One attempt ran inside it (19:18:45Z–19:30:59Z, container exit 1). The container used the pinned verify-runner image with --pull never, --network none and --read-only, every flag the open step printed, --tmpfs /tmp:exec, HOME=/tmp and GOCACHE=/tmp/go-build. The run selected --rows 1,2,3,4,5,6,7,8,9 and set --timeout 40m. Row 10 was not selected, because its command reads the desk host's record file under HOME and dereferences through the forge, and neither is reachable in the container.

Row results, one class per row, as the witness grades them:

- Rows 2–8 pass. These are the delivered behaviour tests: both record kinds, dedupe, no extra forge reads, the read unchanged when the recorder fails, the flip leaving records, no free-text fields, and the single forge construction site.
- Row 1 fails (exit 1). The witness grade binds. The witness keeps only a digest of the output, so the failing packages inside the admitted row are not known from it. A supplemental diagnostic re-run of the same command ran afterwards in the same image and envelope, outside the bracket and for no credit (19:31:28Z–19:52:31Z, exit 1). It lacked verifyrun's per-row HOME and roster, so it suggests causes but does not prove them. It passed 63 packages and failed 13:
  - Four packages hit Go's 10-minute per-package test deadline: internal/deskkit (running TestMPTCPOffInEveryWorkload), cmd/cellctl, cmd/deskevidence and cmd/muhar. cmd/writeguard's TestWriteHookParity also failed when its child fixture hit a 45-second deadline. The test deadline is one of the open runner-lane gaps of medici-finance/assay#6547. On the 2026-12-05 run of the same lane, internal/deskkit failed only on the forge-resolution class below, and cmd/cellctl and cmd/deskevidence passed. That comparison does not settle the cause. Between the two sources, internal/deskkit, cmd/cellctl and cmd/deskevidence all changed (cmd/muhar did not), and so did two files the delivery edited, internal/deskkit/forge.go and internal/deskkit/forge_github.go. Runner load and growth of those suites both remain possible.
  - cmd/deskboard, cmd/deskdispatch (the stamp-only and model-stamp tests, exit 6) and four cmd/scanloop TestRun cases fail. Each stops on "cannot resolve which forge serves …: no ASSAY_REPO_FORGES entry names it, and the origin remote's host is absent". The container's git history carries no remotes, so this is the non-hermetic test class of medici-finance/assay#4322. cmd/deskpreflight's TestRealFixtures and TestRealRepo_GitStorageIsOutOfScope also fail there, because the envelope has no roster.
  - cmd/deskinbox fails on "jq: error: scan/2 is not defined" under jq 1.6. cmd/deskperf TestV4ReadReportFlow fails because its child build cannot download modules offline. cmd/desksourceguard TestDefaultPlatform fails on the linux-arm64 platform. All three are medici-finance/assay#6547.
  - cmd/deskwt fails its maintenance-hook, review-retirement, role-init and role-fetch fixture tests under the declared verifier Git pin (medici-finance/assay#7322).
  - Every CI-reader package the delivering change wired passed: cmd/deskflip, cmd/deskpost, cmd/deskautolane, cmd/deskmonitor, cmd/deskroster and cmd/deskdisposition.
  - No failing test is in a file the delivering change touched. The suspected cause is the runner lane, not the deliverable. That is context for the fail, and it does not regrade it.
- Row 9 passes (exit 0). The witness grade binds. A supplemental host run at this source (19:31:32Z, no credit) printed "consumers: no brief files in the diff against 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe — nothing to corroborate" and exited 0. On merged main the command therefore judges nothing. This pass requests a Verify-row amendment for row 9, so that it is bound to the brief's delivering change. medici-finance/assay#5346 names this row, and medici-finance/assay#3481 is the next actor.
- Row 10 could not run, because no witness produced a verdict for it. The row was not selected in the container, and its command reads a path under HOME that admitted rows never carry (medici-finance/assay#6773). It is routed in medici-finance/assay#6991, which is needs-decision with no driver ruling yet.

statusgen verifyrun --check reads 8 pass, 1 fail and 1 could-not-run, which matches the classes above. This pass has no row 10 cell, so --check falls back to the 2026-12-05 host witness cell for row 10. It reads that cell as could-not-run, because the recorded command no longer matches the row.

Fail-first: the brief's risk block is all "no", and no row's Command or Expect carries a risk-bearing keyword. So no fail-first witness is owed, and no row ran at the base commit.

Credit: statusgen verifyrun --bracket-digest --credit on the scratch witness file printed credit=could-not-check, because that file sits outside a git work tree. Attempt 1 is the only attempt inside the bracket. After landing, the same check on this brief with --source 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe printed credit=credited for this bracket, so the attempt is credited.

Delivered code: cicheckhistory.go and its test, the mutation manifest, the ci-check-v1 spec, outboundforge.go and the deskflip CI-check test are byte-identical to the 2026-12-05 source, 9354d68a5d0c. Both rollup queries still select the CheckRun databaseId.

Risk literals: each was re-read at this source on the same line:

- CICheckSchema = "ci-check-v1" @ tools/desk/internal/deskkit/cicheckhistory.go:47
- ciMaxWriteLine = 64 << 10 @ tools/desk/internal/deskkit/cicheckhistory.go:61
- ciMaxReadLine = 1 << 20 @ tools/desk/internal/deskkit/cicheckhistory.go:64
- record key separator = "\x1f" @ tools/desk/internal/deskkit/cicheckhistory.go:97
- ciLockWait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104
- directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375
- file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426
- group/other mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 (cleared at 450)
- lock-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:470
- lock poll = 10 * time.Millisecond @ tools/desk/internal/deskkit/cicheckhistory.go:488

RISK-VALUE: DERIVED — state-directory mode = 0o700 @ tools/desk/internal/deskkit/cicheckhistory.go:375 — Task 5 fixes the directory at 0700, so only the owning account can list, create or traverse record files.
RISK-VALUE: DERIVED — record-file mode = 0o600 @ tools/desk/internal/deskkit/cicheckhistory.go:426 — Task 5 fixes the file at 0600, so only the owner can read or append records; the lock file uses the same 0o600 at line 470.
RISK-VALUE: DERIVED — group/other permission mask = 0o077 @ tools/desk/internal/deskkit/cicheckhistory.go:449 — octal 077 is exactly the group and other rwx bits; clearing them at line 450 narrows a pre-existing wider file to owner-only without adding owner permissions.
RISK-VALUE: DERIVED — recorder lock wait = 2 * time.Second @ tools/desk/internal/deskkit/cicheckhistory.go:104 — Task 4 bounds the lock wait at ≤ 2 s before the batch is dropped, so a busy lock adds at most 2 s to a flip or board read.

**VERIFY: FAIL** — 8 of 10 rows pass in the container-netns bracket witness (2–9), and the bracket digest matches. Row 1 fails. Its suspected causes are in the runner lane: package test deadlines and the jq, offline-build and platform gaps (medici-finance/assay#6547), tests that resolve the forge or roster from ambient state (medici-finance/assay#4322), and cmd/deskwt under the verifier Git pin (medici-finance/assay#7322). Row 10 could not run (medici-finance/assay#6991). Row 9 passes, with a Verify-row amendment request (medici-finance/assay#5346, medici-finance/assay#3481).

Next actors:

- Row 1: medici-finance/assay#6547 and medici-finance/assay#4322. The cmd/deskwt cause, medici-finance/assay#7322, closed on 2026-12-18 after this run; the next run shows whether that clears it.
- Row 9 amendment: medici-finance/assay#3481.
- Row 10: the driver decision on medici-finance/assay#6991.

Status remains implemented.

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
