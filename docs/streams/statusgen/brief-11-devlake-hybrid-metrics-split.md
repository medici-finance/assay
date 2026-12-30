---
brief: assay:assay:statusgen:11
title: DORA/insights hybrid — Apache DevLake for commodity metrics, our methodology metrics retained
wave: 1
depends: []
unblocks: []
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-26 (re-authored clean for the statusgen board)
sources:
  - "OPERATOR DIRECTION (Ian, 2026-08-12): use DevLake where it can serve, and provide DevLake + our own metrics — a hybrid, not a deletion; deployment target is the platform k8s cluster"
  - "A simplification review (2026-08-11) §4: statusgen's dora/trend/roadmap/bottleneck/codeefficiency surfaces are commodity DORA/insights territory — split out of the binary or delete; protect the lint/board spine (bottleneck is RETAINED as ours, not split out)"
  - "The same review §9: the commodity-DORA call is validated by an open non-build — a weekly DORA artifact never built while the raw DORA output went unasked-for"
  - "The consolidated-collector work (prior) — the harvest shape this brief's mapping is drawn against"
  - "freshness-checked 2026-08-12: statusgen commodity surfaces measured — dora.go 1,265 + roadmap.go 954 + codeefficiency.go 710 + trend.go 298 = 3,227 non-test lines to split out; bottleneck.go 391 retained; tests double the mass. NUANCE FOUND: trend.go carries the awaiting-verification backlog curve (trend.go:12, :245) — a RETAINED methodology metric living inside a split-out file, so the curve is rehomed before the file goes; verification-debt lives in emit.go debtCounts, board spine, untouched"
exec-tier: strong
exec-tier-why: >-
  the split is cross-component reasoning end to end: which computation is commodity vs
  methodology is decided per metric, one retained curve lives inside a split-out file, and
  consumers span the tool plus a k8s deployment.
why: >-
  statusgen carries ~3,200 non-test lines computing commodity engineering metrics (lead
  time, deploy frequency, throughput, roadmap rollups) that Apache DevLake computes for
  any GitHub org off the shelf — while the metrics only this methodology can express
  (factory-floor WIP×dwell, verification-debt, ‡-derived coverage counts) are fenced
  into the same binary. Splitting commodity metrics out to DevLake and retaining ours
  shrinks the binary to its differentiated spine and gives org-wide DORA that no per-repo
  Go tool was ever going to provide.
version: 1
id: 4b88697a-8ba8-48b9-8ca9-a69169deef31
files:
    - statusgen/
    - statusgen/codeefficiency.go
    - statusgen/trend.go
    - statusgen/dora.go
    - statusgen/roadmap.go
    - statusgen/roadmap_streampage.go
    - statusgen/roadmapdora.go
    - statusgen/bottleneck.go
    - statusgen/emit.go
    - statusgen/unrun.go
    - docs/streams/statusgen/devlake/
    - docs/streams/statusgen/metric-map-11.md
checks:
  - id: "1"
    class: host
    run: test -f docs/streams/statusgen/metric-map-11.md && grep -c -e 'DevLake' -e 'ours' -e 'dropped' docs/streams/statusgen/metric-map-11.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "10"}
    text: and a count ≥ 10 — the mapping page exists and classifies every metric into the three columns
  - id: "2"
    class: host
    run: ls statusgen/dora.go statusgen/codeefficiency.go statusgen/trend.go 2>&1
    expect:
      - {kind: exit, op: '>=', value: "1"}
    waits: The check passes as soon as one of the three files is missing, and it says nothing about the two files that were to stay; these have been replaced since. It has to test each file, in the place where it is now. That is put right in the next pull request.
    text: non-zero — `dora.go` (standalone commodity surface removed, core rehomed to `roadmapdora.go`), `codeefficiency.go`, `trend.go` are gone (tests too). **`roadmap.go` + `roadmap_streampage.go` are RETAINED** (`ls` them → exit 0).
  - id: 2b
    class: host
    run: grep -rn 'func computeDoraGrouped' statusgen/*.go | head -1 && cd statusgen && go run . --root .. --roadmap >/dev/null 2>&1; echo $?
    text: grouped-DORA core present in a retained file AND `--roadmap` still builds+runs — the roadmap subsystem DevLake feeds into is intact
  - id: "3"
    class: host
    run: ls statusgen/bottleneck.go && grep -rn 'awaiting-verification backlog' statusgen/*.go | head -2
    text: '`bottleneck.go` present AND the backlog curve found in a retained file — the trend.go trap did not drop it'
  - id: "4"
    class: host
    run: cd statusgen && GOFLAGS=-buildvcs=false go test ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the shrunk binary is green
  - id: "5"
    class: host
    run: cd statusgen && go run . --root .. --lint 2>&1 | tail -1
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
    text: the spine is intact
  - id: "6"
    class: host
    run: cd statusgen && go run . --root .. --bottleneck > /tmp/sg11r6.out 2>&1; echo $?; head -3 /tmp/sg11r6.out
    expect:
      - {kind: stdout, op: ==, value: "0"}
    text: and the factory-floor per-stage WIP×dwell table renders — the retained mode is untouched
  - id: "7"
    class: host
    run: ls docs/streams/statusgen/devlake/ && grep -rln 'k8s' docs/streams/statusgen/devlake/ | head -2
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "1"}
    text: with ≥ 1 file listed — the deployment spec + runbook are staged at `docs/streams/statusgen/devlake/` naming the target cluster, cross-linked from the mapping page
  - id: "8"
    class: host
    run: cd statusgen && go run . --root .. --consumers --brief statusgen/11
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the consumers: routing claims are corroborated against this branch''s own diff'
---

# Brief 11 — DORA/insights hybrid: Apache DevLake + our methodology metrics

> ## Settled direction (Ian, 2026-08-18): DevLake FEEDS INTO the retained internal roadmap pages
>
> An earlier framing split the roadmap rollups OUT to DevLake and tombstoned the internal
> roadmap pages. **Ian inverted that (2026-08-18):** the internal roadmap pages are PREFERRED —
> they gather other methodology metrics alongside DORA, and **DevLake feeds/merges INTO those
> html pages, not the reverse.** Consequently:
>
> - **`roadmap.go` + `roadmap_streampage.go` (and their tests) are RETAINED**, not deleted. The
>   per-stream roadmap-page subsystem (`--roadmap`, `renderAllStreamPages`, the per-stream DORA
>   tile) stays. The regenerated roadmap page is NOT tombstoned — it is still regenerated by
>   `--roadmap`.
> - The **grouped-DORA computation the roadmap pages consume** (`computeDoraGrouped` + its
>   `DoraGroup`/`DoraGroupedReport` types and brief-history helpers) is RETAINED — it is the
>   in-Go source the roadmap DORA tiles read today and that DevLake will later feed. It is
>   rehomed out of `dora.go` into a retained file (`roadmapdora.go`) so `dora.go`'s **standalone
>   commodity `--dora` CLI surface** can still be removed. `medianDur` + `p90Duration` move with
>   that core (issues.go needs them).
> - **Still cleanly removed:** `codeefficiency.go`, `trend.go` (its awaiting-verification backlog
>   curve already rehomed), and `dora.go`'s standalone commodity surface
>   (`--dora`/`--dora-series`/`--dora-grouped`).
> - **Newer modes retained** (added independently of this split): `--autonomy`, `--issues`, `--cynefin`.
>
> Read the Context/Task/Verify below under this direction: wherever older text implies "remove
> roadmap", the settled intent is "retain roadmap, and have DevLake feed into it."

## Context

files:
- **remove from `statusgen/` (with their tests):** statusgen/codeefficiency.go (710), statusgen/trend.go (298), statusgen/dora.go — `trend.go` only after rehoming trend.go's awaiting-verification backlog curve (see facts); and from `dora.go`, its **standalone commodity `--dora` CLI surface** (org-wide DORA report + git/gh gathering + series renderers). The `dora.go` file is removed, but its grouped-DORA core is rehomed, not deleted (next bullet).
- **retain in `statusgen/`:** `statusgen/roadmap.go`, `statusgen/roadmap_streampage.go`, `statusgen/roadmapdora.go`, `statusgen/bottleneck.go`, `statusgen/emit.go`, `statusgen/unrun.go` — `roadmap.go` + `roadmap_streampage.go` (the internal roadmap-page subsystem DevLake feeds INTO); the grouped-DORA core the roadmap consumes (`computeDoraGrouped` + `DoraGroup`/`DoraGroupedReport` + brief-history helpers + `medianDur`/`p90Duration`), rehomed from `dora.go` into `roadmapdora.go`; the newer `--autonomy`/`--issues`/`--cynefin` modes; `bottleneck.go` (391 — factory-floor WIP×dwell), `emit.go` debtCounts (verification-debt), `unrun.go` (‡ derivation), the board/lint/registers spine — untouched
- **create** `docs/streams/statusgen/devlake/` — DevLake deployment spec for the platform k8s cluster (helm values / manifest set + connection config for the configured GitHub orgs) — staged here, applied platform-side (cross-repo follow-up)
- **create the one-page mapping doc** `docs/streams/statusgen/metric-map-11.md` (planned) — every current metric → DevLake | ours | dropped (the retained curve is rehomed to `statusgen/methmetrics.go` (planned) as the `--verif-backlog` mode)

facts:
- **Operator direction (Ian, 2026-08-12) is the charter: hybrid, NOT deletion.** DevLake serves the
  commodity half; the methodology half stays ours, first-class.
- **The split line, per metric:** OUT to DevLake — lead time, deploy frequency, PR throughput,
  change failure rate, velocity/trend curves, roadmap rollups, code-efficiency ratios. RETAINED as
  ours — factory-floor WIP×dwell bottleneck, verification-debt (awaiting-verification counts),
  ‡-derived coverage counts, issue-loop net-delta, gate-queue age. DevLake cannot express the
  retained set: they are derived from brief/Evidence semantics DevLake has no model of.
- **The trend.go trap (found at freshness check):** `trend.go` is on the OUT list but carries the
  awaiting-verification backlog curve (trend.go:12, :245) — a RETAINED metric. Rehome that curve
  into a retained surface (`methmetrics.go`) BEFORE deleting the file; a straight file deletion
  silently drops a methodology metric, the exact anti-hybrid failure.
- **DevLake facts:** Apache-2.0, self-hosted; ingests GitHub via connection + scope config;
  deployment target is the **platform k8s cluster** (operator-named); the GitHub orgs to ingest are
  named in the connection config. GitHub App/PAT provisioning for ingestion and the k8s apply are
  human/platform acts — this brief stages config and runbook, it does not deploy.
- **The consolidated collector is the mapping upstream:** the metric map is drawn against the
  consolidated collector's output set (the prior collector-consolidation work), so every harvest view gets
  exactly one home — DevLake, ours, or dropped — with no metric mapped twice.
- **The board/lint spine is out of bounds** — the review's "protect the lint/board spine" caveat
  survives untouched.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Feature branch + draft PR only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- No k8s apply, no DevLake install run by this brief — manifests + runbook are staged for the
  platform side.
- The retained-metric set is fixed by operator direction; moving a retained metric to "dropped" is
  a NEEDS_CONTEXT stop, never a judgment call.
- statusgen's CLI surface for retained modes (`--bottleneck`, board/lint) must not change flags or
  output shape.

## Task
1. **Write the metric map first** (`metric-map-11.md`): enumerate every metric statusgen's commodity
   files and the consolidated harvest emit today; assign each to DevLake | ours | dropped, one line
   of reason each. The map is the one-page deliverable the operator reviews; the code change follows it.
2. **Rehome the awaiting-verification backlog curve** out of trend.go into `methmetrics.go`, tests
   moving with it, board output byte-identical.
3. **Delete the commodity files** (codeefficiency.go, trend.go + tests) and their CLI modes
   (`--code`, `--trend`); remove `dora.go`'s standalone commodity `--dora`/`--dora-series`/
   `--dora-grouped` surface, rehoming its grouped-DORA core (`computeDoraGrouped` + types +
   brief-history helpers + `medianDur`/`p90Duration`) into `roadmapdora.go` so
   `roadmap.go`/`roadmap_streampage.go`/`issues.go` still build. **RETAIN `roadmap.go` +
   `roadmap_streampage.go`** and the `--autonomy`/`--issues`/`--cynefin` modes; leave `--bottleneck`
   and the spine untouched. Do NOT tombstone the roadmap page — it stays regenerated by `--roadmap`.
4. **Stage the DevLake deployment:** helm values/manifests targeting the platform cluster, GitHub
   connection config for the configured orgs, and the dashboard set covering the four commodity DORA
   metrics; plus a runbook naming the human/platform steps (App/PAT provisioning, apply, first
   ingestion). Hand off as the platform follow-up.
5. **Prove the retained set still works:** board and lint output over the repo are unchanged except
   for the removed commodity sections.

## Verify (executable — no prose-only DoD items)


## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     Filled by someone who did NOT implement. -->

### Non-implementer verifier run — VERIFY: FAIL (two doc deliverables absent) — 2026-09-01 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `3287ec1`

Runner ≠ implementer. Own temp worktree off `origin/main`, offline (`KUBECONFIG=/dev/null`); rows run from inside `statusgen/`. **The code half PASSES; two required DOC deliverables (Task 1, Task 4) are entirely absent — the brief does NOT advance.** (deskfile budget exhausted this session — #274/#305/#315; this FAIL is recorded here durably and surfaced to the desk to file a tracking bug.)


`RISK-VALUE: N/A` — commodity-metrics split, all risk axes `no`, gate `model`; no guard carries a risk-bearing literal.

**VERIFY: FAIL** — rows 1 and 7 checked-failed: the Task-1 mapping page `docs/streams/statusgen/metric-map-11.md` (planned) and the Task-4 DevLake spec+runbook `docs/streams/statusgen/devlake/` (planned) are unfulfilled in this repo. The code half (rows 2/2b/3/4/5/6) is sound. **Status stays `implemented`** — the two doc deliverables must land, then re-verify rows 1 and 7. Fix owner: the brief's implementer/worker.

### RE-VERIFY 2026-09-11 — non-implementer dispatched verifier (opus-4.8[1m]-verifier) — VERDICT: PASS → verified (SUPERSEDES the 2026-09-01 FAIL above)

The FAIL above (rows 1 & 7, docs deliverables absent) ran against `3287ec1`, BEFORE the docs landed. Both docs deliverables merged in `#574` (merge `d8dd0648`, "docs(statusgen/11): metric map + staged DevLake spec/runbook"), an ancestor of the re-verify head. Re-verified against current merged main `553dc2ae5` (two-protocol confirmed), offline, isolated worktree; statusgen built from source.


**Rehoming (the derived correctness property):** the grouped-DORA core (`computeDoraGrouped`) survived deletion of `dora.go` by moving to retained `roadmapdora.go` (row 2b), and the awaiting-verification backlog curve survived deletion of `trend.go` (retained in `main.go`; row 3) — nothing methodology-owned was dropped with the removed commodity files. `RISK-VALUE: N/A — commodity-metrics split + docs map; all risk axes no, no guard carries a risk-bearing literal.`

**VERDICT: PASS** — rows 1/2/2b/3/4/5/6/7 PASS on merged main `553dc2ae5`; row 8 expected COULD-NOT-CHECK (brief-v2). Rows 1 & 7 (the prior FAIL) now genuinely pass — the docs landed via #574. The 2026-09-01 FAIL is superseded. gate: model, risk all=no → row flips **implemented → verified**; tracker `#855` closes citing #574.

## Review
Gate: model. Reviewer records verdict + date in the stream README table, checking specifically:
the mapping page covers every removed computation (nothing vanished unmapped), the rehomed backlog
curve (row 3), and that no retained metric moved to "dropped" without an operator stop.
