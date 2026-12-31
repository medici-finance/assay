---
brief: assay:assay:desk-supervision:01
title: Observable probes + the `desksupervise` observer — liveness that bites
why: >-
  The engine's liveness taxonomy (schedule-to-start, heartbeat gap, per-tier wall cap)
  is fully coded and completely inert: no consumer supplies an ObservableProbe, so a
  worker that wedges holds its claim until the 120-minute stale-claim backstop, and a
  human notices first. Wedged reviewers and verifiers sitting 30–40 minutes with a frozen
  transcript are a recorded failure class. Supplying the probes and one read-mostly
  observer loop turns "wedged" into a logged, minutes-scale reclaim with no human in it.
wave: 0
depends: []
unblocks: ["desk-supervision/02", "desk-supervision/03", "desk-supervision/04", "desk-supervision/07"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-02 by desk-supervision authoring session
sources:
  - "OpenAI Symphony SPEC.md §8.5 (active-run reconciliation: stall detection per tick) and §8.4 (retry + backoff) — https://github.com/openai/symphony/blob/main/SPEC.md"
  - "tools/desk/internal/loopengine/liveness.go — LivenessPolicy, DefaultLivenessPolicy (10m / 20–90m / 20m), the three-state ObservableProbe contract, conservative reclaim through deskkit.ReleaseMatching"
  - "tools/desk/internal/loopengine/engine.go ~line 220 — `Observe *ObservableProbes` is consumer-supplied; 'with Observe nil, liveness is therefore inert'"
  - "measured 2026-09-02: `grep -rln ObservableProbe tools/desk/cmd` returns zero files — no consumer supplies probes; fanoutloop and verifyloop expose only `plan`"
  - "freshness-checked 2026-09-02 @ 30c9934 — no observer verb exists under tools/desk/cmd"
exec-tier: strong
exec-tier-why: >-
  (b) and (c): correctness is cross-artifact (audit stream, forge refs, PR state read
  against claim records) and a probe that reads could-not-check as no-life double-dispatches
  live work — the exact failure the conservative-reclaim rules exist to prevent.
consumers:
  - "tools/desk/internal/loopengine/engine.go Config.Observe: out-of-scope (the probes this brief ships are the value a future driver cutover plugs into Config.Observe unchanged — no engine edit)"
  - "plugins/assay/skills/worker-desk/SKILL.md §Sources of work row 9 (queue suppressors): follow-up desk-supervision/07 (the observer's snapshot becomes the instrument that reads expired claims; the skill row is rewritten when the snapshot verb lands)"
version: 1
id: 2070ddc5-4810-472d-9b27-2fb154f30907
files:
    - tools/desk/internal/loopengine/probes.go
    - tools/desk/internal/loopengine/probes_test.go
    - tools/desk/cmd/desksupervise/main.go
    - tools/desk/cmd/desksupervise/testdata/
    - tools/desk/README.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/loopengine/ -run 'Probe' -count=1
    expect:
      - {kind: stdout, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `ok`
  - id: "2"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/desksupervise && ./desksupervise --help
    expect:
      - {kind: stdout, op: contains, value: tick}
      - {kind: stdout, op: contains, value: run --interval}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `tick` and `run --interval`
  - id: "3"
    class: host
    run: cd tools/desk && ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/dead-worker.json --observations-fixture cmd/desksupervise/testdata/dead-worker-obs.json
    expect:
      - {kind: stdout, op: contains, value: HEARTBEAT-EXPIRED}
      - {kind: stdout, op: contains, value: action=RECLAIM-ELIGIBLE}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `HEARTBEAT-EXPIRED` and `action=RECLAIM-ELIGIBLE`
  - id: "4"
    class: host
    run: |-
      cd tools/desk && GOWORK=off go build -o desksupervise ./cmd/desksupervise || exit 3
      ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/alive-worker.json --observations-fixture cmd/desksupervise/testdata/alive-worker-obs.json
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: output, op: contains, value: ALIVE}
      - {kind: output, op: contains, value: action=none}
      - {kind: output, op: excludes, value: RECLAIM}
    text: exit 0; output contains `ALIVE` and `action=none`; output does not contain `RECLAIM`
  - id: "5"
    class: host
    run: |-
      cd tools/desk && GOWORK=off go build -o desksupervise ./cmd/desksupervise || exit 3
      ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/dead-worker.json --observations-fixture cmd/desksupervise/testdata/blind-obs.json; echo rc=$?
    expect:
      - {kind: lines, op: contains, value: rc=6}
      - {kind: output, op: contains, value: COULD-NOT-CHECK}
      - {kind: output, op: contains, value: action=BLIND}
      - {kind: output, op: excludes, value: RECLAIM}
    text: output contains `COULD-NOT-CHECK` and `action=BLIND` and `rc=6`; output does not contain `RECLAIM`
  - id: "6"
    class: host
    run: cd tools/desk && ./desksupervise tick --dry-run --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/never-started.json --observations-fixture cmd/desksupervise/testdata/none-obs.json
    expect:
      - {kind: stdout, op: contains, value: NEVER-STARTED}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `NEVER-STARTED`
  - id: "7"
    class: host
    run: |-
      cd tools/desk && GOWORK=off go build -o desksupervise ./cmd/desksupervise || exit 3
      ./desksupervise tick --dry-run --now 2026-09-02T14:00:00Z --claims-fixture cmd/desksupervise/testdata/long-runner.json --observations-fixture cmd/desksupervise/testdata/long-runner-obs.json
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: output, op: contains, value: OVER-WALL-CAP}
      - {kind: output, op: contains, value: action=BLOCKED-TIMEOUT}
      - {kind: output, op: excludes, value: RECLAIM}
    text: exit 0; output contains `OVER-WALL-CAP` and `action=BLOCKED-TIMEOUT`; output does not contain `RECLAIM`
  - id: "8"
    class: host
    run: grep -rln ObservableProbe tools/desk/cmd tools/desk/internal/loopengine/probes.go | wc -l
    expect:
      - {kind: stdout, op: '>=', value: "2"}
    text: output is `2` or more (positive control for the measured zero)
  - id: "9"
    class: host
    run: grep -c 'desksupervise' tools/desk/README.md
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: output is `1` or more
  - id: "10"
    class: host
    run: |-
      D=bc77fd5f2c5bb20c1109f50cb4c7f20bda1aaf3f
      P=docs/streams/desk-supervision/brief-01-observable-probes-and-observer.md
      git cat-file -e "$D^{commit}" || exit 3
      T=$(mktemp -d) || exit 3
      trap 'rm -rf "$T"' 0
      git clone -q --shared --no-checkout . "$T/r" && git -C "$T/r" checkout -q --detach "$D" && cp "$P" "$T/r/$P" || exit 3
      git -C "$T/r" -c user.name=check -c user.email=check@example.invalid -c commit.gpgsign=false commit -q --amend --no-edit "$P" || exit 3
      statusgen --root "$T/r" --consumers --brief desk-supervision/01 --delivery "$(git -C "$T/r" rev-parse HEAD)"
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: exit, op: unknown, value: '2'}
      - {kind: exit, op: unknown, value: '3'}
      - {kind: lines, op: contains, value: 'summary: 1 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing'}
      - {kind: output, op: excludes, value: DISPROVED}
    text: 'exit 0; output does not contain `DISPROVED` (run on the implementing branch: corroborates the `consumers:` routing against the diff)'
    unmatched: ['That `Config.Observe` of `loopengine/engine.go` is rightly out of scope (reviewer).']
---

# Brief 01 — Observable probes + the `desksupervise` observer

## Context

files:
- `tools/desk/internal/loopengine/probes.go` (new) — the three house probes, each implementing the existing `ObservableProbe` contract in `liveness.go`.
- `tools/desk/internal/loopengine/probes_test.go` (new) — three-state tests per probe.
- `tools/desk/cmd/desksupervise/main.go` (new) — the observer verb: `tick`, `run --interval`, `--dry-run`, and the fixture flags the Verify rows use.
- `tools/desk/cmd/desksupervise/testdata/` (new) — claim + observation fixtures.
- `tools/desk/README.md` — add the `desksupervise` row to the tool reference table.

single-point-of-failure: the claim record (`refs/dispatch/*`, tagger date stamped by the
forge) is the one thing every decision hangs off — the layers behind it are the three
independent probes (audit stream, branch SHA movement, PR activity), any one of which alone
proves life, and the lock-guarded single-winner release that makes a wrong reclaim a
re-claim race rather than a second dispatch.

facts:
- **The policy exists; the probes do not** (measured 2026-09-02 @ `30c9934`).
  `liveness.go` defines `ObservableProbe` as three-state: `(obs, nil)` checked with `obs.At`
  the latest sign of life or zero for none; `(_, err)` could-not-check, NEVER read as no
  life. `DefaultLivenessPolicy()` is ScheduleToStart 10m, StartToClose local 20m / cheap
  90m / session 90m, HeartbeatGap 20m. `engine.go` `Config.Observe` is nil in every
  consumer, so the whole taxonomy is inert today.
- **Three observable sources, all already produced by workers** (`liveness.go` header):
  audit lines attributable to the dispatch (`~/.config/assay/audit.jsonl`, deskkit
  `Entry` fields `ts`, `tool`, `verb`, `repo`, `pr`, `headSHA`, `sessionTag`); the claim's
  recorded branch gaining commits (`git ls-remote` SHA movement); PR creation/updates on
  the recorded PR.
- **Claims are forge refs with two states**: `state=claimed` (TTL 20m) and
  `state=dispatched` (TTL 120m), enumerated with `git ls-remote origin 'refs/dispatch/*'`;
  the message carries owner, state and branch. The observer reads them; it never steals.
- **Reclaim is release-only.** Expiry frees the claim through `deskkit.ReleaseMatching`
  (compare-and-delete under the claims lock); re-dispatch still races through the ordinary
  claim path. Wall-cap expiry does NOT free the claim — it lands the item blocked-timeout
  (file-and-continue), per `liveness.go`.
- **Loop-wide kill switch is separate.** `killswitch.go`'s `HEARTBEAT` dead-man lease
  (24h, stop-all) is about the desk-tools installation, not a run; do not reuse it.
- **Roster beacons are the wrong signal** for a run: per-session, self-declared at
  `deskroster set`, fresh for 60 minutes. A wedged worker under a live desk reads alive.
- Verb contract: deskkit kill switch first, one audit line per invocation, exit 0 · 3 ·
  5 · 6, `deskkit.SetToolClass(deskkit.ClassForTool(false))`, `EchoEffectiveConfig`.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. **Probes** (`probes.go`). Implement `AuditProbe`, `BranchProbe`, `PRProbe`, each
   satisfying the `ObservableProbe` signature in `liveness.go` and each three-state:
   - `AuditProbe`: newest audit line since `since` whose `sessionTag` / `repo`+`pr` /
     `headSHA` attributes it to the dispatch. Unreadable file ⇒ error (could-not-check).
   - `BranchProbe`: `git ls-remote` on the claim's recorded branch; SHA changed since the
     last tick ⇒ observation now. Network failure ⇒ error.
   - `PRProbe`: the recorded PR's `updatedAt` via the forge read path in deskkit. 404 on a
     PR that was recorded ⇒ error, never no-life.
   Export `HouseProbes() *ObservableProbes` composing the three, so a future driver sets
   `Config.Observe = HouseProbes()` and nothing else changes.
2. **Observer verb** (`desksupervise`).
   - `desksupervise tick [--root DIR] [--repo OWNER/NAME] [--dry-run] [--now RFC3339]
     [--claims-fixture FILE] [--observations-fixture FILE]`: enumerate `state=dispatched`
     claims, run the probes, evaluate `DefaultLivenessPolicy()` (or the policy in
     `<StateDir>/liveness.json` when present), print one line per claim:
     `<key>  <ALIVE|NEVER-STARTED|HEARTBEAT-EXPIRED|OVER-WALL-CAP|COULD-NOT-CHECK>
     last=<ts|none> via=<source|->  action=<none|RECLAIM-ELIGIBLE|BLOCKED-TIMEOUT|BLIND>`.
   - Actions, when not `--dry-run`: `RECLAIM-ELIGIBLE` ⇒ `deskkit.ReleaseMatching` +
     journal event; `BLOCKED-TIMEOUT` ⇒ journal event + `deskfile` a `help wanted` issue
     naming the run (once per key, idempotent by marker); `BLIND` ⇒ no action, exit 6 for
     the tick, the line names the unreachable source.
   - `desksupervise run --interval 5m`: loop forever honouring the kill switch between
     ticks, exit 0 on SIGTERM (mirror `deskwt prune --interval`).
   - Fixture flags bypass the forge and audit file so the Verify rows run offline.
3. **Tests**: per-probe three-state tests; observer classification table test; the
   negative control that a could-not-check on one probe with a clean sign of life on
   another yields `ALIVE`; the negative control that all-probes-could-not-check yields
   `BLIND` and releases nothing.
4. **README row** in `tools/desk/README.md` (read-mostly; writes: claim release, journal,
   one filed issue).

## Verify (executable — no prose-only DoD items)

Pre-mortem → detection: "reclaims a live worker whose only activity was git pushes" → row 4
(branch observation alone reads ALIVE); "treats an unreachable forge as a dead worker" →
row 5; "frees a claim on wall-cap expiry and re-dispatches the same budget-blower" → row 7;
"probe code lands but no verb reads it" → rows 2, 8. Review-only: whether the shipped
default policy numbers suit this house — a knob, not a defect.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->


Also run (not a Verify row, full-suite regression check): `cd tools/desk && GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go test ./... -count=1` — every package `ok` (2026-09-02); `tools/desk/internal/deskkit`'s `TestNoForgeCLIShellout` required registering `tools/desk/cmd/desksupervise/live.go`'s runtime-resolved exec of the consumer repo's own dispatch-claim script in `tools/desk/internal/forgeban/allowlist.go`'s `UnresolvedArgv` ledger (same shape as the existing deskboard/deskpreflight runtime-resolved-binary entries) — fixed in a follow-up commit on this branch.
### Non-implementer verifier run — VERIFY: PASS — 2026-09-04 opus-4.8[1m]-verifier (verify-desk dispatch), merged main 4e500df

Runner != implementer. Offline (KUBECONFIG=/dev/null). gate: model, risk {all no}, irreversible: no. Landed via merge bc77fd5.


**VERIFY: PASS** — all 10 rows ran; every pre-mortem detection row (branch-only=ALIVE, unreachable-forge=BLIND-not-dead, wall-cap=BLOCKED-not-reclaimed) behaves correctly.

**RISK-VALUE: N/A** — enumeration over the diff found no literal constant/threshold/timeout introduced or changed; all liveness-policy numbers pre-exist in untouched liveness.go and are reversible operational timeouts; the observer defers to the pre-existing DefaultLivenessPolicy; no irreversible act (its only writes are a claim release, a journal line, one idempotent filed issue).

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
