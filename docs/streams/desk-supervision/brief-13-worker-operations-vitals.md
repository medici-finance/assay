---
brief: assay:assay:desk-supervision:13
title: Worker-operations vitals — the self-report resource block
why: >-
  The observer built by briefs 01-07 reclaims a DEAD or STALLED worker from artifacts it
  never has to trust the worker for. It has no reading at all on the other way a healthy
  worker fails: it fills up. Context exhaustion, a long-lived session and a growing subagent
  fan-out are things ONLY the session itself can see, and the snapshot leaves the one field
  that would carry them (`tokens`) a reserved could-not-check stub. Filling that stub with a
  small self-reported resource block turns "the worker degraded silently until its answers got
  worse" into a measured signal a consumer can act on before the worker dies — which is what
  the recycle trigger (desk-supervision/14) needs to exist at all.
wave: 2
depends: ["desk-supervision/07"]
unblocks: ["desk-supervision/14", "desk-supervision/15"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [351]
schema: brief-v2
authored: 2026-09-17 by desk-supervision authoring session
sources:
  - "OpenAI Symphony SPEC.md §13.5 (session metrics and token accounting as part of the runtime interface) — https://github.com/openai/symphony/blob/main/SPEC.md"
  - "desk-supervision/07 — the runtime snapshot and schemas/desksupervise-status-v1.json, whose per-claim `tokens` field is `const: could-not-check` and documented as 'present so a future harness binding can fill it'. This brief is that binding."
  - "tools/desk/internal/deskkit/ackbeacon.go — the field-preserving read-modify-write onto <StateDir>/roster/<session>.json (deskroster and deskack co-own fields on one beacon; each merges and preserves the other's keys). The vitals write reuses exactly this pattern."
  - "tools/desk/internal/loopengine/liveness.go — the DERIVED plane: 'derive liveness from artifacts, add NO worker-side protocol'. The two-planes framing (below) reconciles this brief's self-report with that invariant."
  - "docs/three-state-instrument-rule.md — measured / could-not-check / null, never a fabricated zero."
  - "freshness-checked 2026-09-17 @ daaa4b9c — schemas/desksupervise-status-v1.json still carries the reserved `tokens` stub; no `resource` block exists; `grep -rn resource_pct tools/desk` is empty."
exec-tier: strong
exec-tier-why: >-
  (b): correctness is cross-artifact — the schema, the self-report emit path, and the
  `desksupervise status` renderer must agree on one contract a private console consumes, and
  the three-state discipline (never a fabricated 0) has to hold identically in all three.
consumers:
  - "schemas/desksupervise-status-v1.json: fixed-here (the reserved `tokens` stub is promoted into a `resource` block and filled; this is the documented intended evolution of the stub, so the schema id stays v1)"
  - "tools/desk/cmd/desksupervise/status.go: fixed-here (the status/JSON renderer surfaces the resource block, joining a claim's holder session to that session's beacon vitals)"
  - "tools/desk/cmd/deskroster/roster.go (the beacon `set` write): fixed-here (gains optional vitals flags; unset ⇒ the field is written null, never 0)"
  - "tools/desk/internal/deskkit/vitals.go (beacon write pattern): fixed-here (a sibling field-preserving merge writes `resource`; it must not drop `acks`/`open_work`)"
  - "an operator console consuming the JSON (deskd's repo): out-of-scope (a private consumer; the versioned schema is the contract it reads. Because `tokens` moves from a claim-level const into `resource`, the console's reader is updated in its own repo when this lands — noted, not owned here)"
version: 3
id: f167b9b6-ec90-4766-87de-da21aa47ee2b
files:
    - schemas/desksupervise-status-v1.json
    - tools/desk/internal/deskkit/vitals.go
    - tools/desk/internal/deskkit/vitals_test.go
    - tools/desk/cmd/deskroster/sets.go
    - tools/desk/cmd/desksupervise/status.go
    - tools/desk/cmd/desksupervise/testdata/
    - tools/desk/README.md
checks:
  - id: "1"
    class: host
    run: 'cd tools/desk && (o=$(mktemp); GOWORK=off go test ./internal/deskkit/ -run ''^TestMergeResourceVitals'' -v -count=1 -timeout 300s > "$o" 2>&1; r=$?; cat "$o"; test "$r" -eq 0 && grep -q ''^--- PASS: TestMergeResourceVitalsPreservesAcks '' "$o" && grep -q ''^--- PASS: TestMergeResourceVitalsMalformedBeaconFailsClosed '' "$o")'
    expect:
      - {kind: stdout, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `ok`
  - id: "2"
    class: host
    run: 'cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run ''^TestMergeResourceVitalsPreservesAcks$'' -v -count=1 -timeout 300s | grep -F -e ''--- PASS: TestMergeResourceVitalsPreservesAcks ('''
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestMergeResourceVitalsPreservesAcks'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestMergeResourceVitalsPreservesAcks`'
  - id: "3"
    class: host
    run: 'cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run ''^TestUnsetVitalIsNullNotZero$'' -v -count=1 -timeout 300s | grep -F -e ''--- PASS: TestUnsetVitalIsNullNotZero ('''
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestUnsetVitalIsNullNotZero'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestUnsetVitalIsNullNotZero`'
  - id: "4"
    class: host
    run: 'cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run ''^TestMeasuredZeroSubagentsRoundTrips$'' -v -count=1 -timeout 300s | grep -F -e ''--- PASS: TestMeasuredZeroSubagentsRoundTrips ('''
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestMeasuredZeroSubagentsRoundTrips'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestMeasuredZeroSubagentsRoundTrips`'
  - id: "5"
    class: host
    tags: [flow]
    run: h=$(mktemp -d) && mkdir -p -m 700 "$h/.config/assay" && printf '%s\n' ASSAY_BLESS_LOGIN=ada:2001 ASSAY_TRUSTED_LOGINS=ada:2001 ASSAY_ALLOWED_REPOS=example-org/tracker:ci:private > "$h/.config/assay/roster.env" && chmod 600 "$h/.config/assay/roster.env" && (cd tools/desk && GOWORK=off go build -o "$h/ds" ./cmd/desksupervise) && cd tools/desk && { HOME="$h" "$h/ds" status --json --now 2026-09-17T12:00:00Z --claims-fixture cmd/desksupervise/testdata/vitals.json --observations-fixture cmd/desksupervise/testdata/vitals-obs.json --beacons-fixture cmd/desksupervise/testdata/vitals-beacons.json > "$h/o" 2> "$h/e"; s=$?; tail -n 3 "$h/e"; test $s -eq 0; } && jq -e -r '.claims[0].resource | "\(.context_pct_used) \(.subagents_spawned) \(.model)"' "$h/o" | grep -Fx '60 0 example-model'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output is `60 0 example-model`
  - id: "6"
    class: host
    tags: [dereference]
    run: h=$(mktemp -d) && mkdir -p -m 700 "$h/.config/assay" && printf '%s\n' ASSAY_BLESS_LOGIN=ada:2001 ASSAY_TRUSTED_LOGINS=ada:2001 ASSAY_ALLOWED_REPOS=example-org/tracker:ci:private > "$h/.config/assay/roster.env" && chmod 600 "$h/.config/assay/roster.env" && (cd tools/desk && GOWORK=off go build -o "$h/ds" ./cmd/desksupervise) && cd tools/desk && { HOME="$h" "$h/ds" status --json --now 2026-09-17T12:00:00Z --claims-fixture cmd/desksupervise/testdata/vitals.json --observations-fixture cmd/desksupervise/testdata/vitals-obs.json --beacons-fixture cmd/desksupervise/testdata/no-beacon.json > "$h/o" 2> "$h/e"; s=$?; tail -n 3 "$h/e"; test $s -eq 0; } && jq -e -r '.claims[0].resource.tokens' "$h/o" | grep -Fx could-not-check
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output is `could-not-check` (an absent beacon is blind, never 0)
  - id: "7"
    class: host
    run: 'cd tools/desk && GOWORK=off go test ./cmd/desksupervise/ -run ''^TestStatusJSONValidatesAgainstSchema$'' -v -count=1 -timeout 300s | grep -F -e ''--- PASS: TestStatusJSONValidatesAgainstSchema ('' && python3 -c ''import json; item=json.load(open("../../schemas/desksupervise-status-v1.json"))["properties"]["claims"]["items"]; assert "resource" in item["required"], "schema does not require resource"'''
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestStatusJSONValidatesAgainstSchema'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestStatusJSONValidatesAgainstSchema`'
  - id: "8"
    class: host
    run: python3 -c 'import json; s=json.load(open("schemas/desksupervise-status-v1.json")); item=s["properties"]["claims"]["items"]; assert "resource" in item["properties"], "no resource block"; assert "resource" in item["required"], "resource not required"; print("ok")'
    expect:
      - {kind: lines, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output is `ok`
  - id: "9"
    class: host
    run: grep -c 'could-not-check' schemas/desksupervise-status-v1.json
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "4"}
    text: count ≥ `4` (the pre-delivery schema already carried 3 `could-not-check` lines, so only the delivered `resource` fields' sentinel alternatives lift the count past 3)
  - id: "10"
    class: host
    run: 'o=$(mktemp -d) && git merge-base --is-ancestor d8552d943f3c0a64d035abd6c80d9b53e93b8d27 HEAD && { statusgen consumers --brief desk-supervision/13 --delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 > "$o/c" 2>&1; s=$?; cat "$o/c"; test $s -eq 1; } && grep -Fxq ''summary: 2 corroborated, 2 disproved, 1 unchecked, 0 brief(s) claiming nothing'' "$o/c" && sed -nE ''s/^  (CORROBORATED|DISPROVED|UNCHECKED) +([^ :]+).*/\1 \2/p'' "$o/c" > "$o/got" && printf ''%s\n'' ''CORROBORATED schemas/desksupervise-status-v1.json'' ''CORROBORATED tools/desk/cmd/desksupervise/status.go'' ''DISPROVED tools/desk/cmd/deskroster/sets.go'' ''DISPROVED tools/desk/internal/deskkit/ackbeacon.go'' ''UNCHECKED an'' > "$o/want" && diff "$o/want" "$o/got" && git diff --name-only f4cb66a3444e9bc8519990847e3e634ecd446b6e d8552d943f3c0a64d035abd6c80d9b53e93b8d27 > "$o/d" && for p in schemas/desksupervise-status-v1.json tools/desk/cmd/desksupervise/status.go tools/desk/cmd/deskroster/roster.go tools/desk/internal/deskkit/vitals.go; do grep -Fx "$p" "$o/d" || { echo "not in the delivery: $p"; exit 1; }; done'
    expect:
      - {kind: stdout, op: contains, value: 'summary: 2 corroborated, 2 disproved, 1 unchecked'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `summary: 2 corroborated, 2 disproved, 1 unchecked` (the recorded result, asserted exactly. The `consumers:` list as delivered named two files that the delivery did not touch, `sets.go` and `ackbeacon.go`: those are the two disproved entries, and no other entry may be disproved. The delivery changed `roster.go` and `vitals.go` in their place, as the list says since its correction; the last part requires all four files of the corrected list in the delivery. The unchecked entry, an operator console in another repository, is not a pass: whether it is out of scope is for the reviewer)'
  - id: "11"
    class: host
    run: 'cd tools/desk && GOWORK=off go test ./cmd/deskroster/ -run ''^TestSetRefusesMultiSegmentSessionName$'' -v -count=1 -timeout 300s | grep -F -e ''--- PASS: TestSetRefusesMultiSegmentSessionName ('''
    expect:
      - {kind: stdout, op: contains, value: '--- PASS: TestSetRefusesMultiSegmentSessionName'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output contains `--- PASS: TestSetRefusesMultiSegmentSessionName` (a `--session` value containing `/` or `..` is refused, exit 5, never joined into the beacon path)'
  - id: Q1
    class: model
    target: Is a context_pct_used outside 0 to 100 refused? The flag takes any number, for example -5 or 250, and the schema allows it. A good answer names the check in the parser and the minimum and maximum in the schema, before any code uses the value as a limit.
---

# Brief 13 — Worker-operations vitals: the self-report resource block

## The framing principle — two orthogonal planes (governs briefs 13, 14, 15)

This delta and the machinery it sits on are **two orthogonal planes**, and keeping them
separate is what makes the delta safe.

- **The DERIVED plane — desk-supervision as already built (briefs 01-09).** Liveness is
  *reclaimed from artifacts* the worker cannot fake: audit lines, branch-SHA movement, PR
  updates, claim refs. It never asks the worker how it is doing, and `liveness.go` says so
  outright — "derive liveness from artifacts, add NO worker-side protocol." Its subject is a
  **dead or stalled** worker; its action is **reclaim**; its trigger is the absence of any
  observable sign of life.

- **The WORKER-OPERATIONS plane — this delta (briefs 13-15).** Some facts are *only* knowable
  to the session itself: how much of its context window is spent, how many tokens it has
  burned, how long it has been alive, how many subagents it has spawned, which model it runs.
  These are **self-reported vitals**. Their subject is a **healthy-but-full** worker; the
  consuming action (brief 14) is **recycle before it dies**; the trigger is a budget threshold,
  not silence.

**Why they do not collide with the "never self-report" invariant.** That invariant is a
*work-plane / derived-liveness* rule: a worker must never be the source of truth about *the
work* — whether its item is done, whether it is still alive, whether its claim should hold.
This plane never touches that. A session reporting "I have used 60% of my context window"
makes **no claim about the work**: it cannot mark an item done, cannot refute a reclaim, cannot
authorise anything. It is a vital sign about the *session as a process*, consumed only to
retire that process gracefully. Different subject (dead vs full), different source (derived vs
self-report), different trigger (silence vs budget) — so the derived plane keeps deriving
liveness the moment this vital is stale or absent, and nothing this brief adds can be used to
suppress a reclaim. That last property is the load-bearing one, and the three-state discipline
below is what enforces it.

## Context

files:
- `schemas/desksupervise-status-v1.json` — promote the per-claim `tokens` stub into a `resource` object and fill it.
- `tools/desk/internal/deskkit/vitals.go` (new) — `ResourceVitals` type + a field-preserving merge writer onto `<StateDir>/roster/<session>.json`, mirroring `ackbeacon.go`'s `AppendAck` exactly (load raw keys, touch only `resource`+`session`, round-trip every other key untouched).
- `tools/desk/internal/deskkit/vitals_test.go` (new).
- `tools/desk/cmd/deskroster/sets.go` — `set` gains optional vitals flags (the per-tick emit path the desk session already calls).
- `tools/desk/cmd/desksupervise/status.go` — the renderer joins each claim's holder session to that session's beacon `resource` and emits it (table + JSON).
- `tools/desk/cmd/desksupervise/testdata/` — a beacon fixture carrying a `resource` block.
- `tools/desk/README.md` — note the new `deskroster set` vitals flags.

single-point-of-failure: the three-state discipline is the one control this design depends on —
a missing or unreadable vital must render `null` / `could-not-check`, **never a fabricated 0**.
The layer behind it is on the consumer side and independent: brief 14's recycle evaluator treats
`null`/`could-not-check` as "no recycle signal", never as "0% used ⇒ safe to keep", so even if
the emit path regressed to writing 0 the consumer still would not act on a bare 0 without a
`measured` marker. The two fail for different reasons in different components: the emitter's
"never write 0 for unknown", and the consumer's "never recycle-or-hold on an unmarked value."

facts:
- **The reserved stub.** `schemas/desksupervise-status-v1.json` today carries per claim
  `"tokens": { "const": "could-not-check" }`, described as "present so a future harness binding
  can fill it." This brief supplies that binding: `tokens` moves into a new `resource` object
  and becomes three-state.
- **The beacon is the emit surface.** `<StateDir>/roster/<session>.json` is a shared,
  field-preserving object — `deskroster` owns `session/role/updated/open_work`, `deskack` owns
  `acks`, and `ackbeacon.go` shows the merge pattern (load raw `map[string]RawMessage`, write
  only your key, preserve the rest, fail closed on a parse error rather than blank another
  writer's fields). Vitals become one more such co-owned key, `resource`.
- **The desk session is the only writer of its own vitals.** The per-tick emit is a
  `deskroster set` call the desk window already makes each cadence tick; it gains the optional
  vitals flags. The cadence IS the tick (tunable via the loop's existing interval); no new
  timer is introduced.
- **The `resource` block fields**, each three-state (`measured value` | the string
  `could-not-check` | `null`):
  - `tokens` — cumulative tokens the session has consumed (integer when measured).
  - `context_pct_used` — percent of the context window in use, 0–100 (number when measured).
  - `session_age_seconds` — wall seconds since the session booted (integer when measured).
  - `subagents_spawned` — count of subagents this session has launched (integer when measured).
  - `model` — the model id the session runs (string when measured).
- **Three-state, restated because it is the safety property:** a flag not passed ⇒ the field is
  written `null` (not collected this tick); a flag whose source read failed ⇒ `could-not-check`;
  a real reading ⇒ the value. `0` is a legitimate MEASURED value (e.g. `subagents_spawned: 0`)
  and therefore may NEVER be used to mean "unknown."
- **This is the only strictly-new collection in a vitals report.** Everything else an operator
  would want in a "how is this worker doing" view is already derivable from existing instruments
  — liveness from the observer (brief 01), activity from the roster beacon and metrics-harvest,
  aggregates from opmetrics, decisions/concerns from filed issues (deskfile). This brief adds the
  one plane none of them can see: the session's own resource state.
- Verb contract unchanged: deskkit kill switch first, one audit line per invocation, exit
  0 · 3 · 5 · 6, fail closed. The status renderer stays read-mostly (brief 07's property).
- **The beacon's trust boundary, stated explicitly (security review finding S-1).** Nothing in
  `deskroster set` today binds a beacon to the session it names: the caller passes an optional
  `--session NAME`, or the name resolves from the session environment, and either way it is a
  caller-chosen string joined unvalidated into `roster/<session>.json`. Once desk-supervision/14
  makes a GRACE/HARD-RECYCLE reading on this beacon trigger an involuntary stop, that write
  becomes a control input, not just a status display, so the boundary has to be named rather than
  left implicit. **The intended boundary is: same uid, same host, all desk sessions on that host
  mutually trusted** — a house-cell operator's own windows, not a multi-tenant surface — mirroring
  the trust domain the rest of this tree already runs under (ambient config home, shared roster).
  Given that boundary, `deskroster set` does not need to authenticate a beacon write beyond that
  domain; it does, however, need to fail predictably outside it: a session-name argument that does
  not resolve to a single path segment (no `/`, no `..`, no empty string) is refused (exit 5),
  never silently joined. A read of a malformed or unreadable beacon renders every vital
  `could-not-check`, never `measured` — an absent or corrupt binding is a blind reading, not a
  trusted one, so it can arm a recycle GRACE/HARD-RECYCLE decision under desk-supervision/14 no
  more than a missing vital can (that brief's own three-state rule already covers this case; this
  bullet is what makes the input to that rule well-defined).

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. **`ResourceVitals` + writer** (`vitals.go`). Define the five-field type (each field a
   pointer / optional so "unset" is distinguishable from a measured 0). `MergeResourceVitals(session, v)`
   loads the beacon as raw keys, sets only `resource` (marshalling unset fields as JSON `null`,
   never `0`) and `session`, preserves every other key, and fails closed on a parse error —
   the `AppendAck` shape. A field whose source the caller could not read is written as the
   string `could-not-check`, distinct from `null`.
2. **Emit flags** (`deskroster set`). Add `--tokens`, `--context-pct`, `--session-age-seconds`,
   `--subagents`, `--model`, each optional; a flag present with the sentinel value `unknown`
   writes `could-not-check`; a flag absent leaves the field `null`. `set` continues to preserve
   `acks`/`open_work` (regression test). **Session-name shape check** (security review finding
   S-1, worth-fixing-here): `--session`/the resolved session id must resolve to a single path
   segment (no `/`, no `..`, non-empty) before it is joined into the beacon path; a name that
   fails the check is refused (exit 5), never silently joined — this brief is what makes the
   session-keyed path newly writable with control-bearing fields, so it is the moment to close it,
   even though the unvalidated join itself pre-dates this brief.
3. **Schema** (`desksupervise-status-v1.json`). Replace the `tokens` const with a required
   `resource` object on each claim item (`additionalProperties: false`), each field
   `oneOf` [its measured type, `{const: could-not-check}`, `null`]. Keep the schema id
   `desksupervise-status-v1` (filling the reserved stub is the documented intended evolution) and
   update the top-of-file description to say `tokens` now lives in `resource` and is fillable.
4. **Renderer** (`status.go`). For each claim, resolve the holder session's beacon, read its
   `resource`, and emit it in the table and the JSON. A claim whose holder session has no beacon,
   or an unreadable beacon, renders every resource field `could-not-check` (never `null`, never 0)
   — an absent reading is a blind reading, not a zero.
5. **Tests**: writer preserves `acks`; unset field serialises `null` not `0`; a measured
   `subagents_spawned: 0` round-trips as `0` and reads back as measured; the JSON validates
   against the updated schema; the flow row below.
6. **README**: the new `deskroster set` vitals flags.

## Verify (executable — no prose-only DoD items)

Pre-mortem → detection: "an unset or unreadable vital renders 0 and a consumer reads it as
'plenty of headroom'" → rows 3, 6 (unset ⇒ null; absent beacon ⇒ could-not-check; never 0);
"a measured 0 (no subagents) is mistaken for 'unknown' and dropped" → row 4; "the vitals write
clobbers the ack/open_work fields the beacon co-owns" → row 2; "the JSON drifts from the schema
the console reads" → rows 7, 8; "tokens stays a dead const stub" → row 8; "a malformed session
name is joined into the beacon path unvalidated" (security review finding S-1) → row 11.
Review-only: whether the chosen field set is the right vitals to collect (a knob for brief 14 to
consume, not a defect here).

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

### Non-implementer verifier run — VERIFY: BLOCKED (rows 1-8 and 11 checked-clean; row 9 meets its stated expectation; row 10 could-not-check) — 2026-09-27 opus-5.5[1m]-verifier (verify-desk dispatch), merged main `9585b4b`
Runner ≠ implementer. Isolated detached worktree off origin/main at the merged head. Offline (KUBECONFIG=/dev/null, GOWORK=off); desk rows module-scoped from tools/desk. `gate: model`, all risk `no`, `irreversible: no`. Impl commit `d8552d9` (#1350, squash; parent `f4cb66a`). The witness table below was written by `statusgen verifyrun` (v1.0.27); observed output per row follows it.


Observed output per row (2026-09-27 opus-5.5[1m]-verifier):
- Row 1: exit 0 — "ok github.com/medici-finance/assay/tools/desk/internal/deskkit".
- Rows 2, 3, 4: exit 0 — "--- PASS: TestMergeResourceVitalsPreservesAcks", "--- PASS: TestUnsetVitalIsNullNotZero", "--- PASS: TestMeasuredZeroSubagentsRoundTrips".
- Row 5: exit 0 on both pipe stages — "60 0 example-model".
- Row 6: exit 0 — "could-not-check"; all five resource fields read could-not-check for the absent beacon (none null, none 0).
- Row 7: exit 0 — "--- PASS: TestStatusJSONValidatesAgainstSchema".
- Row 8: exit 0 — "ok".
- Row 9: exit 0 — real output "7", which meets the Expect "1 or more". The witness `fail` is a matcher artifact: verifyrun reads the Expect prose as the literal line "1" ("no output line equals 1"). Not a product defect.
- Row 10: could-not-check, exit 2 — "COULD-NOT-CHECK: … is not in the diff against 9585b4b…, so this run carries no evidence about its claims — no entry was corroborated and none was disproved". Re-run on the implementing commit d8552d9 with --base f4cb66a (its parent, also the PR head's merge-base with main): same COULD-NOT-CHECK, exit 2. The implementing diff never touched this brief, which is the post-merge `--consumers` class tracked at medici-finance/assay#1281. No DISPROVED anywhere. Manual comparison of the consumers block against the d8552d9 diff: the schema and cmd/desksupervise/status.go are in the diff as declared; the `deskroster set` vitals flags landed in cmd/deskroster/roster.go, not the declared cmd/deskroster/sets.go (untouched); the resource merge landed as the new sibling internal/deskkit/vitals.go, and the declared internal/deskkit/ackbeacon.go is untouched, which matches that entry's own "a sibling field-preserving merge" wording. So two `fixed-here` entries name the wrong file (brief-text drift, not a code defect).
- Row 11: exit 0 — "--- PASS: TestSetRefusesMultiSegmentSessionName".

Risk-bearing values (trigger FIRED on the path clause: risk metadata is all `no` and `irreversible: no`, but the diff adds tools/desk/internal/deskkit/vitals.go, which matches this repo's security-path trigger for tools/desk/internal/deskkit/ — `statusgen --lint` reports it as a risk-files-crossread NOTICE on this brief. Enumerated over the d8552d9 diff to the status schema, internal/deskkit/vitals.go and cmd/deskroster/roster.go):
- `RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:94-100 — these are exactly the names that make a filepath.Join under the roster directory collapse onto or escape that directory (empty, self, parent, a separator on either OS); the blanket ".." substring reject is strictly more conservative. Row 11 exercises the refusal (exit 5). Reversible.`
- `RISK-VALUE: DERIVED — beacon file mode 0o600 / dir mode 0o700 @ tools/desk/internal/deskkit/vitals.go:147 and :140 — the brief's stated trust boundary is same-uid, same-host; owner-only read/write is that boundary expressed as a mode, and it matches deskroster's own beacon write (roster.go:161 / :149). Reversible.`
- `RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:291, :307, :325 — the brief's Task 2 names this exact sentinel; a numeric flag that fails to parse is refused rather than coerced to could-not-check, so a typo cannot hide a real reading. Reversible.`
- Observation (no literal, so not a risk-value entry): context_pct_used is described as 0-100 (schema line 95, flag help roster.go:357) but neither the parser nor the schema enforces the range, and strconv.ParseFloat also accepts NaN/Inf. Outside this Verify table; a review note for desk-supervision/14, which reads this field as a recycle threshold.

**VERIFY: BLOCKED** — rows 1-8 and 11 checked-clean; row 9 meets its Expect (7 ≥ 1) and its witness fail is a matcher artifact; row 10 could-not-check (medici-finance/assay#1281), nothing disproved. The item stays `implemented` until the desk rules on row 10 or the brief is amended so rows 9 and 10 are machine-checkable after merge. Because the diff touches a security-path trigger while the brief answers every risk question `no`, whether a model may sign this item off (versus routing it to the human gate) is also the desk's call.

### Non-implementer verifier re-run: 2026-10-02T21:45:18Z (UTC), assay-verifier-app[bot] (claude-opus-5-5[1m]) (on-behalf-of human:ian), merged main cf31c32418ba49f93c679913813768542db1c072

Runner is not the implementer. Isolated detached worktree at the merged head. Offline (KUBECONFIG=/dev/null, GOWORK=off). Every `go test` / `go build` row under tools/desk ran with a throwaway HOME and a scratch TMPDIR (the real Go build and module caches kept), so nothing was written to a live audit log or to the system temp directory. Rows 5 and 6 need a configured roster: under an empty throwaway HOME `desksupervise status` refuses (exit 6, "could-not-check: assay/desk-tools inactive") and the pipe exits 1; with a read-only copy of the roster placed in the throwaway HOME both rows run as authored. The results below are from that configuration.

Re-run reason: the prior record (2026-09-27, blocked, #1281) woke on a changed declared input. Of the thirteen declared input files, twelve are byte-identical to the recorded hashes (the brief, the status schema, the vitals and roster sources and tests, the status renderer and its test, all four fixtures); only the tools/desk README changed, and it is not exercised by any Verify row. Tool version moved v1.0.27 to v1.0.31.


Execution witness (`statusgen verifyrun --brief <this brief> --dry-run`, v1.0.31, nothing written to the brief): 9 of 11 pass. Rows 1-8 and 11 pass (exit 0). Row 9: fail, exit 0, "no output line equals "1"". Row 10: fail, "exit 2, expected 0". The witness stamped the tree "+dirty" because row 5's own `go build` leaves the built desksupervise binary untracked in tools/desk; no tracked file was modified.

Findings — has the verdict changed since 2026-09-27? No.
- Row 10 (previously could-not-check): still could-not-check, same exit 2, same message. Nothing landed that changes it: #1281 is still OPEN (last updated 2026-09-30), the brief text is byte-identical to the 2026-09-27 input hash, and on merged main the brief is by construction not in the diff against the head it is checked out at. The row's own Expect says it is meant for the implementing branch; the prior pass already showed it is could-not-check there too (the implementing diff never touched the brief). No DISPROVED was observed anywhere. The prior pass's manual comparison still stands, since the same files are unchanged: two `fixed-here` consumers entries name files the implementation did not touch (the vitals flags landed in the deskroster roster source, not the declared sets source; the merge landed as a new sibling vitals source, not in the declared ackbeacon source).
- Row 9 (previously a witness fail): by hand it still meets its Expect (7 is 1 or more). The witness still fails it for the same reason — the matcher reads the Expect prose as the literal line "1". A check-definition artifact, not a product defect; it needs an Expect the matcher can evaluate.
- Rows 1-8 and 11: checked-clean, as before.
- New observation: rows 5 and 6 are environment-sensitive — `desksupervise status` with fixture flags still requires a configured roster and refuses without one, so on a host with no roster these two fixture-only rows exit 1. Not counted against the item (they pass as authored on a configured host), but it is a portability gap in the row definitions.

Risk-bearing values (trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the implementing diff adds a file under the tools/desk deskkit path, a security-path trigger). Enumerated over the implementing diff to the status schema, the deskkit vitals source and the deskroster roster source; all three files are byte-identical to the 2026-09-27 inputs, and the literals were re-read at the cited lines in this pass:
- `RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:93-100 — exactly the names that make a path join under the roster directory collapse onto or escape that directory (empty, self, parent, a separator on either OS); the blanket ".." substring reject is strictly more conservative. Row 11 exercises the refusal. Reversible.`
- `RISK-VALUE: DERIVED — beacon directory mode 0o700 / file mode 0o600 @ tools/desk/internal/deskkit/vitals.go:140 and :147 — the brief's stated trust boundary is same-uid, same-host; owner-only access is that boundary expressed as a mode, and it matches deskroster's own beacon write (roster.go:149 / :161). Reversible.`
- `RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:291, :307, :325 — the brief's Task 2 names this exact sentinel; a numeric flag that fails to parse is refused rather than coerced, so a typo cannot hide a real reading. Reversible.`
- Carried observation (no literal, so not a risk-value entry): context_pct_used is described as 0-100 but neither the parser nor the schema enforces the range. Outside this Verify table; a review note for desk-supervision/14.

VERIFY: BLOCKED — rows 1-8 and 11 checked-clean; row 9 meets its Expect by hand (7 ≥ 1) but the witness cannot evaluate its prose Expect; row 10 is could-not-check on merged main (#1281, still open), nothing disproved. Blocker kind: check-definition. Unchanged from 2026-09-27: the item stays `implemented` until rows 9 and 10 are amended to be machine-checkable after merge or the desk rules on row 10; and because the diff touches a security-path trigger while the brief answers every risk question `no`, sign-off routing is the desk's call.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-04 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5[1m], on-behalf-of human:ian), verify-desk dispatch, run 2026-10-04T09:12Z (UTC). It ran in an isolated detached worktree at merged main ade741f44372ccdc0986c2b0973f621745fbced7, offline (KUBECONFIG=/dev/null, GOWORK=off). Desk rows are module-scoped from tools/desk, and every `go test` uses a targeted `-run` with `-timeout 300s`. The hand-run rows used the session's own HOME. All `go test` rows set HOME to a t.TempDir, but rows 5 and 6 (`desksupervise status`) each appended one `result=ok` line to the operator's desk-tools audit log at 2026-10-04T09:10:49Z. That append is the verb's normal one-line-per-invocation behaviour, with no forge or cluster contact. The witness run below used a throwaway HOME holding a read-only copy of the roster, with the real Go caches and a scratch TMPDIR.

Why this re-run: the 2026-10-02 receipt (BLOCKED at cf31c3241, assay#1281) went stale because five declared inputs changed under tools/desk. Four commits touched them, and only one touches vitals behaviour: medici-finance/assay#2155 (704711ad3, "Serialize and atomically publish roster beacon updates").
- That PR moves `MergeResourceVitals` (internal/deskkit/vitals.go) off its own read/merge/WriteFile code and onto a new shared `MutateRosterBeacon` transaction (internal/deskkit/rosterbeacon.go). The transaction takes a cross-process lock file, reads the raw keys, and replaces the beacon atomically through a same-directory temp file.
- The same PR moves deskroster's role/work writes (cmd/deskroster/roster.go `mutateBeacon`) onto that transaction. They now copy back only `session`/`role`/`updated`/`open_work` and preserve every other key, `resource` included.
- `drop` now deletes a beacon only when every key on it belongs to deskroster. Before, a beacon holding only `resource` with no work, role or acks would have been deleted, losing its vitals.
- The beacon parse is now stricter. It rejects a non-object, duplicate keys and trailing data, and fails closed ("refusing to overwrite it or treat corruption as missing state").
- The session-path check is also stricter: `AckBeaconPath` → `validRosterSession` adds Windows-reserved characters, trailing dot or space, control characters and device names on top of `ValidSessionSegment`.
- The vitals_test.go change only adds `t.Setenv("USERPROFILE", home)`, a Windows-portability fix with no change to any assertion.
- The cmd/deskroster/sets.go change adds a `repos --scope roots` printer, unrelated to vitals. The README gains a "Roster beacon writes and recovery" section, and its `deskroster set` vitals-flags bullet is still present.

Net effect on the brief's claims: field preservation (Task 1, row 2), null-not-zero and measured-zero (rows 3 and 4), fail-closed on a malformed beacon, and the exit-5 refusal of a multi-segment session name (row 11) all still hold, and the refactored write path enforces them more strictly. The renderer (cmd/desksupervise), its fixtures and the status schema are byte-identical to cf31c3241. Nothing in the change weakens the three-state discipline. Supplementary targeted tests on the new transaction all pass at ade741f44 (13 in internal/deskkit and 17 in cmd/deskroster, all `--- PASS`, both packages `ok`). They cover concurrent-process field preservation, a killed writer leaving committed JSON and releasing the lock, malformed state preserved, lock timeout not running the callback, portable session names, `TestRosterMutationsPreserveForeignFields`, `TestSetVitalsPreservesRoleAndOpenWork` and `TestSetVitalsUnknownSentinelIsCouldNotCheck`.

Expectations were derived from the brief's Task and Verify text before the prior Evidence was read: rows 1-9 and 11 checked-clean, and row 10 could-not-check on merged main because its own Expect scopes it to the implementing branch.


Execution witness, written by `statusgen verifyrun --brief <this brief> --timeout 300s` (v1.0.31) into this worktree's copy of the brief. The run exited 1 and nothing was committed.


`statusgen verifyrun --check --brief <this brief>` (v1.0.31), exit 1, summary line: "docs/streams/desk-supervision/brief-13-worker-operations-vitals.md: 9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows)". Rows 1-8 and 11: "witness matches the row and passed". Rows 9 and 10: "the witness records a failure".

Risk-bearing values. The trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the implementing diff adds a file under the tools/desk deskkit security path. I enumerated over the implementing diff plus the #2155 refactor of the vitals write path (internal/deskkit/vitals.go, internal/deskkit/rosterbeacon.go, cmd/deskroster/roster.go). The prior pass cited the beacon modes in vitals.go:140/:147, but those literals moved into rosterbeacon.go, so they are re-located below.
- `RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — these are exactly the names that make a path join under the roster directory collapse onto or escape it (empty, self, parent, a separator on either OS). The blanket ".." substring reject is stricter still. It is called at cmd/deskroster/roster.go:459 (exit 5, row 11) and again inside the path builder. Reversible.`
- `RISK-VALUE: DERIVED — validRosterSession additionally rejects the characters <>:"|?*, a trailing "." or " ", any rune < 32, and the device names CON/PRN/AUX/NUL/CONIN$/CONOUT$/COM1-9/LPT1-9 @ tools/desk/internal/deskkit/rosterbeacon.go:30-52 — these are the Windows filename rules under which a name could alias another file, an alternate data stream or a device. It is a strict superset of the brief's S-1 single-segment rule, and TestBeaconStorePortableSessionNames passes. Reversible.`
- `RISK-VALUE: DERIVED — roster dir mode 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:135; lock file mode 0o600 @ :138; beacon file 0600 via os.CreateTemp + atomic replace @ :195 (CreateTemp's documented mode; the replace also narrows an old over-broad mode) — the brief's stated trust boundary is same uid, same host, and owner-only access is that boundary expressed as a mode. Reversible.`
- `RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:325, :341, :359 — Task 2 names this exact sentinel. A numeric flag that fails to parse is refused rather than coerced (TestSetVitalsRejectsUnparseableNumber passes), so a typo cannot hide a real reading. Reversible.`
- Ranked last, no derivation needed (reversible operational knobs): rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26; lock poll 10 * time.Millisecond @ :155.
- Carried observation (no literal, so not a risk-value entry): context_pct_used is described as 0-100, but neither the parser nor the schema enforces the range. This is outside the Verify table and is a review note for desk-supervision/14.
- Minor, not counted: the cmdSet comment at cmd/deskroster/roster.go:486-489 still says "see vitals.go for why a second, dedicated writer is the safer property", but #2155 removed that rationale from the vitals.go header. The comment is stale and the code is unaffected.

Has the verdict changed since 2026-10-02? No. The real code change (#2155) leaves every vitals property this brief verifies intact or stricter. Row 10 is unchanged: it is could-not-check on merged main by construction, and the prior pass showed it is could-not-check on the implementing commit d8552d9 too. Row 9 is unchanged: it meets its Expect by hand, but the witness cannot evaluate the prose Expect.

VERIFY: BLOCKED — rows 1-8 and 11 checked-clean at ade741f44. Row 9 meets its Expect by hand (7 ≥ 1), but the witness records a matcher-artifact fail. Row 10 is could-not-check (exit 2), with nothing disproved. Blocker: medici-finance/assay#1281 (OPEN, last updated 2026-09-30T02:27:52Z), kind check-definition. The item stays `implemented` until rows 9 and 10 are amended to be machine-checkable after merge or the desk rules on row 10. Because the diff touches a security-path trigger while the brief answers every risk question `no`, sign-off routing stays the desk's call.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-04 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5[1m], on-behalf-of human:ian), verify-desk dispatch, run 2026-10-04T10:40Z (UTC). Brief frontmatter: `gate: model`; `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. Every row ran in a fresh throwaway clone detached at merged main afe5fe94c0e16ec8753c1b7095681ffdcfcbd0d4, with the clone's origin/main pinned to that same sha. It ran offline (KUBECONFIG=/dev/null, GOWORK=off) under a throwaway HOME that held only a read-only copy of the roster, with a scratch TMPDIR and the real Go build and module caches. Nothing was appended to the operator's audit log. Desk rows are module-scoped from tools/desk, and every `go test` used a targeted `-run` with `-timeout 300s`. No row is classed check:ci, so the Linux container recipe was not needed: the witness was written on the darwin host and no docker command was run. The clone's own local git config carries the verifier identity (assay-verifier-app[bot], the noreply address keyed to its user id). Without it the witness attributed every row to the driver, which would be a misattribution for a model run. That clone is a standalone repo, not a linked worktree.

Why this re-run: the 2026-10-04T09:17Z receipt (BLOCKED at ade741f44, 10/11 rows by hand, assay#1281) went stale because four declared inputs changed on main between ade741f44 and afe5fe94c. The brief hash is unchanged as landed (41471f1e…), and so are the schema, both vitals sources and tests, the four fixtures and the deskroster sets source.
- tools/desk/README.md (the expected wake) changed in medici-finance/assay#2162 (09212ca13). The change is a new "Beacon file boundary and retention" section, which says the supervisor's resource join now uses the strict beacon reader and that malformed or duplicate-key state yields `could-not-check` vitals. The same diff range also carries #2135's deskpr usage edits. The `deskroster set` vitals-flags bullet (README line 1460) is still present. No Verify row runs or cites the README.
- tools/desk/cmd/desksupervise/status.go also changed in #2162, and this change does touch what the brief verifies. `liveResourceSource` dropped its own `ValidSessionSegment` check plus `os.ReadFile`, and now calls `deskkit.ReadRosterBeacon`. That call validates the holder through `AckBeaconPath` → `validRosterSession`, a strict superset of the S-1 single-segment rule. It also opens with O_NOFOLLOW|O_NONBLOCK, accepts only a regular file, and rejects duplicate keys, trailing data and non-objects. Every failure, including a missing or null `resource`, still returns `blindResource()` (all five fields `could-not-check`). Task 4's "absent or unreadable beacon is blind, never null, never 0" therefore still holds and is now stricter. Rows 5 and 6 and the supplementary tests below confirm it.
- tools/desk/cmd/desksupervise/status_test.go changed in #2162. It adds `TestLiveResourceSourceStrictBeaconBoundary` and a `USERPROFILE` setenv. The schema-validation test behind row 7 is untouched.
- tools/desk/cmd/deskroster/roster.go changed in #2162, but only in `cmdList`. An unreadable beacon or a failed prune is now collected and reported (exit 6, "ownership unverified"). Before, the read error was skipped silently and the prune error aborted the command. The `set` vitals flags, the "unknown" sentinel parse and the exit-5 session refusal are untouched.
- One undeclared supporting file changed too: internal/deskkit/rosterbeacon.go plus its new unix and windows variants (`openRosterBeaconFile`). This is the read and lock path that the vitals writer and the renderer both go through.

Net: nothing in the change weakens the three-state discipline or S-1. The read side of S-1 moved from an inline guard in status.go into the shared reader and became stricter.

Expectations were derived from the brief's Task and Verify text before the prior Evidence was read. Rows 1-9 and 11 should be checked-clean. Row 10 should be could-not-check on merged main, because its own Expect scopes it to the implementing branch.


Supplementary checks on the changed read path, not Verify rows. All were targeted runs at afe5fe94c with exit 0:
- In cmd/desksupervise, `-run TestLiveResourceSource`: TestLiveResourceSourceRejectsHolderTraversal and TestLiveResourceSourceStrictBeaconBoundary both `--- PASS`.
- In internal/deskkit, `-run 'Beacon|RosterBeacon'`: "ok" (11.8s).
- In cmd/deskroster, `-run 'Vitals|Beacon|Roster'`: "ok".

`statusgen verifyrun --check --brief <this brief>` (v1.0.31), exit 1, summary line: "docs/streams/desk-supervision/brief-13-worker-operations-vitals.md: 9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows)". Rows 1-8 and 11 read "witness matches the row and passed". Rows 9 and 10 read "the witness records a failure".

Execution witness, written by `statusgen verifyrun --brief <this brief> --timeout 300s` (v1.0.31, darwin host) into the throwaway clone's copy of the brief. The run exited 1 and nothing was committed. The table is copied byte-for-byte from the tool's output:


Risk-bearing values. The trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the implementing diff adds a file under the tools/desk deskkit security path, and #2162 changed the beacon read and lock path under it. I enumerated over the implementing diff plus the vitals read and write path as it stands at afe5fe94c: internal/deskkit/vitals.go, rosterbeacon.go and rosterbeacon_unix.go, cmd/deskroster/roster.go, and cmd/desksupervise/status.go. Every literal was re-read at the cited line in this pass.
- `RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — these are exactly the names that make a path join under the roster directory collapse onto or escape it (empty, self, parent, a separator on either OS). The blanket ".." substring reject is stricter still. It is called at cmd/deskroster/roster.go:460 (exit 5, row 11). Reversible.`
- `RISK-VALUE: DERIVED — validRosterSession additionally rejects the characters <>:"|?*, a trailing "." or " ", any rune < 32, and the device names CON/PRN/AUX/NUL/CONIN$/CONOUT$/COM1-9/LPT1-9 @ tools/desk/internal/deskkit/rosterbeacon.go:30-52 — these are the Windows filename rules under which a name could alias another file, an alternate data stream or a device. It is a strict superset of S-1. Since #2162 it is also the renderer's read-side holder check, through ReadRosterBeacon → AckBeaconPath (ackbeacon.go:43), and TestLiveResourceSourceStrictBeaconBoundary exercises it on COM1, "holder.", "holder " and "holder:stream". Reversible.`
- `RISK-VALUE: DERIVED — roster dir mode 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140; lock file mode 0600 with O_NOFOLLOW|O_NONBLOCK|O_CLOEXEC @ tools/desk/internal/deskkit/rosterbeacon_unix.go:15-18; beacon file 0600 via os.CreateTemp + atomic replace @ rosterbeacon.go:200 — the brief's stated trust boundary is same uid, same host. Owner-only access is that boundary expressed as a mode. Refusing to follow a leaf symlink and refusing a non-regular file keep a same-host substitution from redirecting a control-bearing write or read, and the #2162 README section states plainly that this does not defend against parent-directory replacement or hard links. Reversible.`
- `RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — Task 2 names this exact sentinel. A numeric flag that fails to parse is refused rather than coerced, so a typo cannot hide a real reading. Reversible.`
- Ranked last because they are reversible operational knobs, so no derivation is needed: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26; lock poll 10 * time.Millisecond @ :160.
- Carried observation (no literal, so not a risk-value entry): context_pct_used is described as 0-100, but neither the parser nor the schema enforces the range. This is outside the Verify table and is a review note for desk-supervision/14.

Has the verdict changed since the 09:17Z receipt? No. #2162 hardens the beacon boundary that the vitals read and write share, and every vitals property this brief verifies still holds. Row 10 is unchanged: it is could-not-check on merged main by construction, and an earlier pass showed it is could-not-check on the implementing commit d8552d9 too. Row 9 is unchanged: it meets its Expect by hand, but the witness cannot evaluate the prose Expect.

VERIFY: BLOCKED. Rows 1-8 and 11 are checked-clean at afe5fe94c. Row 9 meets its Expect by hand (7 ≥ 1), but the witness records a matcher-artifact fail. Row 10 is could-not-check (exit 2), with nothing disproved. Blocker: medici-finance/assay#1281 (OPEN, last updated 2026-09-30T02:27:52Z), kind check-definition. The item stays `implemented` until rows 9 and 10 are amended to be machine-checkable after merge or the desk rules on row 10. Because the diff touches a security-path trigger while the brief answers every risk question `no`, sign-off routing stays the desk's call.
### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-07 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5[1m], on-behalf-of human:ian), verify-desk dispatch, run 2026-10-07T12:10-12:17Z (UTC). Isolated detached worktree at merged main 91f04b81ba064394aa121a4940cf11a138b55402, offline (KUBECONFIG=/dev/null, GOWORK=off), session HOME (no roster copy made). Brief frontmatter: `gate: model`; `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. Expectations were written down from the brief's Task and Verify text and file existence on main before any diff, test body or prior Evidence was read.

Why this re-run: the 2026-10-04 receipt (BLOCKED at afe5fe94c, assay#1281) went stale on changed declared inputs. Between afe5fe94c and 91f04b81 the brief changed only by that receipt's own Evidence append (#2190); the schema, vitals.go, the deskkit vitals test, status.go, sets.go and the four fixtures are unchanged in what the rows exercise.
- The deskroster vitals test changed in medici-finance/assay#2252 (395d196d): TestSetRefusesMultiSegmentSessionName now also asserts the refusal message is deskroster's own session-shape check ("refusing to join it into the beacon path"), so the test no longer stays green if that layer is deleted and the lower AckBeaconPath check catches the name instead. This makes row 11 stricter. It passes.
- The same PR re-anchored this brief's fail-first mutation spec (failfirst-desk-supervision-13.muhar.json) onto the post-#2155/#2162 code: the S-1 read guard now sits in ackbeacon.go (validRosterSession), and the field-preserving merge now sits in rosterbeacon.go.
- tools/desk README changed (+442 lines, unrelated sections). The `deskroster set` vitals-flags bullet is still at README line 1460. No Verify row runs or cites the README.


Row 10 supplementary checks (not Verify rows; same statusgen v1.0.32, worktree checked out detached at each commit and then returned to 91f04b81):
- At the implementing commit d8552d943f3c (#1350, squash), with base f4cb66a3444e (its parent): exit 2, the same COULD-NOT-CHECK ("not in the diff against f4cb66a…"). The implementing diff never touched the brief, so re-pinning row 10 to the implementing commit would NOT clear it. This differs from contributor-trust/04, where that re-pin works.
- At d8552d943f3c with base 21ab5d6cab8f (the parent of the brief-authoring commit 7846208813, #1254; a 140-commit span that contains both the brief and the implementation): exit 1. "summary: 2 corroborated, 2 disproved, 1 unchecked". CORROBORATED for the status schema and cmd/desksupervise/status.go. DISPROVED for tools/desk/cmd/deskroster/sets.go and tools/desk/internal/deskkit/ackbeacon.go, both "claims fixed-here but fails the diff-lookup check … none of those path(s) appear in the diff". UNCHECKED for the out-of-scope console entry. A wider span can only add paths to the diff, so these two DISPROVED results are robust. They match the 2026-09-27 manual finding: the vitals flags landed in the deskroster roster source, not the sets source, and the merge landed in the new vitals source, not the ackbeacon source. So once row 10 is made runnable, it fails on brief-text drift in the consumers block, not on a code defect.

Execution witness, written by `statusgen verifyrun --brief <this brief> --timeout 300s --root <worktree>` (v1.0.32, darwin host, a clean tree at 91f04b81, with PATH resolving statusgen to the installed binary and no shim). The run exited 1, and the worktree was restored afterwards. The table is copied byte-for-byte from the tool's output into witness-table.md. Per row: 1-8 and 11 pass exit=0; 9 fail exit=0 ("no output line equals \"1\""); 10 fail exit=2 ("exit 2, expected 0"). `statusgen verifyrun --check` exit 1: "9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows)".

Risk-bearing values. The trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the implementing diff adds a file under the tools/desk deskkit security path. I enumerated over the vitals read and write path at 91f04b81: internal/deskkit/vitals.go, rosterbeacon.go and rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go. Every literal was re-read at the cited line in this pass, and the line numbers are unchanged from afe5fe94c.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — these are exactly the names that make a path join under the roster directory collapse onto or escape it. It is called at cmd/deskroster/roster.go:460 (exit 5, row 11), and the refusal message at :463 is now pinned by the row-11 test. Reversible.
- RISK-VALUE: DERIVED — validRosterSession (Windows-reserved characters, trailing dot or space, control runes, device names) @ tools/desk/internal/deskkit/rosterbeacon.go:30 — a strict superset of S-1 on the shared read and write path. Reversible.
- RISK-VALUE: DERIVED — roster dir mode 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140; lock file mode 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18; beacon 0600 via os.CreateTemp + atomic replace @ rosterbeacon.go:200 — owner-only access is the brief's stated same-uid, same-host trust boundary expressed as a mode. Reversible.
- RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — Task 2 names this exact sentinel. An unparseable number is refused rather than coerced. Reversible.
- Ranked last because they are reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ rosterbeacon.go:26; lock poll 10 * time.Millisecond @ :160.
- Carried observation (no literal, so not a risk-value entry): context_pct_used is described as 0-100, but neither the parser nor the schema enforces the range. This is a review note for desk-supervision/14.

Has the verdict changed since 2026-10-04? No. Rows 1-8 and 11 are checked-clean, and row 11 is stricter after #2252. Row 9 meets its Expect by hand but is a matcher-artifact fail in the witness. Row 10 still reproduces the assay#1281 blocker (OPEN, last updated 2026-10-07T12:13:00Z): exit 2, could-not-check on merged main. New in this pass: the row is could-not-check at the implementing commit too, and a diff that does contain the brief DISPROVES two consumers entries.

VERIFY: BLOCKED. Rows 1-8 and 11 are checked-clean at 91f04b81ba06, and row 9 meets its Expect by hand (7 ≥ 1). Row 10 is could-not-check (exit 2, medici-finance/assay#1281, kind check-definition). Clearing it needs a brief amendment: re-pin row 10 to a base that contains the brief, AND correct the two consumers entries (sets.go → cmd/deskroster/roster.go, ackbeacon.go → internal/deskkit/vitals.go). Re-pinning alone would turn the row into a DISPROVED fail. Because the diff touches a security-path trigger while the brief answers every risk question `no`, sign-off routing stays the desk's call.

Blocker re-confirmed and attached: https://github.com/medici-finance/assay/issues/1281#issuecomment-6037850553. That comment also records the new row 10 finding: two consumers entries are disproved over a diff that contains the brief.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-11 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5, on-behalf-of human:ian), verify-desk dispatch, run 2026-10-11T10:07-10:09Z (UTC). Admitted by `deskdispatch --check-verifier` (exit 0, run c358d1b4…, source 251e9473, tier any) before any row ran. Isolated detached worktree at merged main 251e9473928e6e8c8c5ffbd331833900331043f1, offline (KUBECONFIG=/dev/null, GOWORK=off), go1.27.1 darwin/arm64, statusgen v1.0.37. Brief frontmatter: `gate: model`; `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. All 11 rows are class `check` (none is check:ci), so no row needed the network-off sandbox that Darwin lacks.

Why this re-run: the 2026-10-07 receipt (BLOCKED at 91f04b81) is stale against main. Between 91f04b81 and 251e9473 (165 commits) the brief changed only by that receipt's own Evidence append (#2332). Of the files the rows exercise, only the desksupervise status source changed (#2517, +10/-3): a claim with an unknown owner or a future dispatch time is now marked blind before its observation probe runs. The vitals source, the roster-beacon sources, the deskroster command, the schema and the four fixtures are unchanged.


Row 10 supplementary checks (not Verify rows). Run with statusgen v1.0.37 in a separate local clone made for this pass in the session scratch directory (shared objects with the dispatch checkout, detached at the implementing commit), so the home stayed at 251e9473:
- At the implementing commit d8552d943f3c (#1350, squash), with base its parent f4cb66a3444e: exit 2, the same COULD-NOT-CHECK ("not in the diff against f4cb66a3444e…"). Re-pinning row 10 to the implementing commit alone would not clear it.
- At d8552d943f3c with base 21ab5d6cab8f (the parent of the brief-authoring commit 7846208813, #1254; the brief commit is an ancestor of d8552d9): exit 1, "summary: 2 corroborated, 2 disproved, 1 unchecked". CORROBORATED for the status schema and the desksupervise status source. DISPROVED for tools/desk/cmd/deskroster/sets.go and tools/desk/internal/deskkit/ackbeacon.go ("claims fixed-here but fails the diff-lookup check … none of those path(s) appear in the diff"). UNCHECKED for the out-of-scope console entry. Unchanged from 2026-10-07: once row 10 is runnable it fails on consumers-block drift in the brief text, not on a code defect.

Execution witness, written by `statusgen verifyrun --brief <this brief> --timeout 300s --root <home>` (v1.0.37, darwin host, a clean tree at 251e9473). The run exited 1. The table below is the tool's own append, left byte-for-byte. The row-5 build output was removed afterwards and the home holds no other file.

Verification-Attestation: medici-finance/assay#2565 run=c358d1b408350c96e7ff17be30b0567d08d6ea181003c5b1825f32049f3498af source=251e9473928e6e8c8c5ffbd331833900331043f1 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=any

Witness per row: 1-8 and 11 pass exit=0. Row 9 fail exit=0 ("no output line equals \"1\""; a matcher artifact, 7 by hand). Row 10 fail exit=2 ("exit 2, expected 0"; the could-not-check above). `statusgen verifyrun --check` exit 1: "9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows)".

Risk-bearing values. The trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the implementing diff adds a file under the tools/desk deskkit security path. I enumerated over the vitals read and write path at 251e9473: internal/deskkit/vitals.go, rosterbeacon.go and rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go. The first four are byte-identical to 91f04b81, and every literal was re-read at the cited line in this pass. The status source change (#2517) adds no literal on the vitals path.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — these are exactly the names that make a path join under the roster directory collapse onto or escape it. It is called at cmd/deskroster/roster.go:460 (exit 5, row 11), and the row-11 test pins the refusal message at :463. Reversible.
- RISK-VALUE: DERIVED — validRosterSession (Windows-reserved characters, trailing dot or space, control runes, device names) @ tools/desk/internal/deskkit/rosterbeacon.go:30 — a strict superset of S-1 on the shared read and write path. Reversible.
- RISK-VALUE: DERIVED — roster dir mode 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140; lock file mode 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18; beacon written via os.CreateTemp plus atomic replace @ rosterbeacon.go:200 — owner-only access is the brief's stated same-uid, same-host trust boundary expressed as a mode. Reversible.
- RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — Task 2 names this exact sentinel. Reversible.
- Ranked last because they are reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ rosterbeacon.go:26; lock poll 10 * time.Millisecond @ :160.
- Carried observation (no literal, so not a risk-value entry): context_pct_used is described as 0-100, but neither the parser nor the schema enforces the range. Review note for desk-supervision/14.

Has the verdict changed since 2026-10-07? No. Rows 1-8 and 11 are checked-clean at 251e9473. Row 9 meets its Expect by hand but is a matcher-artifact fail in the witness. Row 10 still reproduces the medici-finance/assay#1281 blocker (OPEN, last updated 2026-10-09T17:53:23Z): exit 2, could-not-check on merged main, and over a diff that contains the brief two consumers entries are disproved.

**VERIFY: BLOCKED** — rows 1-8 and 11 checked-clean at 251e9473928e; row 9 meets its Expect by hand (7 ≥ 1); row 10 could-not-check (exit 2, medici-finance/assay#1281, kind check-definition). Clearing it needs a brief amendment: re-pin row 10 to a base that contains the brief, AND correct the two consumers entries (sets.go → cmd/deskroster/roster.go, ackbeacon.go → internal/deskkit/vitals.go). Re-pinning alone would turn the row into a DISPROVED fail. Status stays where it is.

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-15 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk), verify-desk dispatch, run 2026-10-15T03:42-03:50Z (UTC). Admitted by `deskdispatch --check-verifier` (exit 0, run 240fec3a…, source 44054ca3, tier any) before any row ran. Isolated detached worktree at merged main 44054ca3756857c34eb818601a4ddcb19a7b4da5, offline (KUBECONFIG=/dev/null, GOWORK=off, GOPROXY=off), go1.27.2 darwin/arm64, statusgen v1.0.42. Every row ran with a throwaway HOME, config dir, GOCACHE and TMPDIR outside the worktree; rows 5 and 6 read a read-only copy of the roster placed in that throwaway HOME. Brief frontmatter: `gate: model`; `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. Expectations were written down from the brief's Task and Verify text before any test body or earlier Evidence was read.

Delivering change: medici-finance/assay#1350, squash commit d8552d943f3c0a64d035abd6c80d9b53e93b8d27 (parent f4cb66a3444e). Later changes to exercised files: #2155, #2162 (roster beacon hardening) and #2517 (status source). Why this re-run: the 2026-10-11 receipt (BLOCKED at 251e9473) is stale against main. Between 251e9473 and 44054ca3 (183 commits) the brief changed only by that receipt's own Evidence append (#2582); the vitals, roster-beacon, deskroster and desksupervise sources, their tests, the schema and the four fixtures are byte-identical.


Row 10 supplementary checks (not Verify rows), run with statusgen v1.0.42 in a separate shared-object clone outside the worktree, detached at the delivering commit d8552d943f3c, so the worktree stayed at 44054ca3:
- Base f4cb66a3444e (the delivering commit's parent): exit 2, the same COULD-NOT-CHECK. Re-pinning row 10 to the delivering commit alone would not clear it.
- Base 21ab5d6cab8f (the parent of the brief-authoring commit 7846208813, #1254): exit 1, "summary: 2 corroborated, 2 disproved, 1 unchecked". CORROBORATED for the status schema and the desksupervise status source. DISPROVED for tools/desk/cmd/deskroster/sets.go and tools/desk/internal/deskkit/ackbeacon.go ("claims fixed-here but fails the diff-lookup check … none of those path(s) appear in the diff"). UNCHECKED for the out-of-scope console entry. Unchanged from 2026-10-11: the vitals flags landed in the deskroster roster source and the merge in the new vitals source, so once row 10 is runnable it fails on consumers-block drift in the brief text, not on a code defect.

Risk-bearing values. The trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. Enumerated over the vitals read and write path at 44054ca3: internal/deskkit/vitals.go, rosterbeacon.go and rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go; every literal was re-read at the cited line in this pass.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — exactly the names that make a path join under the roster directory collapse onto or escape it. Called at cmd/deskroster/roster.go:460 (exit 5, row 11); the row-11 test pins the refusal message at :463. Reversible.
- RISK-VALUE: DERIVED — validRosterSession (Windows-reserved characters, trailing dot or space, control runes, device names) @ tools/desk/internal/deskkit/rosterbeacon.go:30 — a strict superset of the S-1 check on the shared read and write path. Reversible.
- RISK-VALUE: DERIVED — roster dir mode 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140; lock file mode 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18; beacon written via os.CreateTemp (0600) plus atomic replace @ rosterbeacon.go:200 — owner-only access is the brief's stated same-uid, same-host trust boundary expressed as a mode. Reversible.
- RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — Task 2 names this exact sentinel. Reversible.
- Ranked last because they are reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ rosterbeacon.go:26; lock poll 10 * time.Millisecond @ :160.
- Carried observation (no literal, so not a risk-value entry): context_pct_used is described as 0-100, but neither the parser nor the schema enforces the range. Review note for desk-supervision/14.

Has the verdict changed since 2026-10-11? No. Rows 1-9 and 11 meet their Expect at 44054ca3. Row 10 still reproduces the medici-finance/assay#1281 blocker (its forge state was not re-read in this offline pass): exit 2, could-not-check on merged main, and over a diff that contains the brief two consumers entries are disproved.

**VERIFY: BLOCKED** — rows 1-9 and 11 checked-clean at 44054ca37568; row 10 could-not-check (exit 2, medici-finance/assay#1281, kind check-definition). Clearing it needs a brief amendment: re-pin row 10 to a base that contains the brief, AND correct the two consumers entries (sets.go → cmd/deskroster/roster.go, ackbeacon.go → internal/deskkit/vitals.go). Re-pinning alone would turn the row into a DISPROVED fail. Status stays where it is.

RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / "/" / "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — the exact set of names that let a roster path join collapse onto or escape the roster directory.
RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30 — strict superset of the S-1 check on the shared beacon path.
RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon CreateTemp 0600 @ rosterbeacon.go:200 — owner-only matches the same-uid, same-host trust boundary.
RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — the sentinel Task 2 names.
Verification-Attestation: medici-finance/assay#2997 run=240fec3adbf5fda3d4f6b1bcaea07fbea6b5037552e89047b141cc199dd62b74 source=44054ca3756857c34eb818601a4ddcb19a7b4da5 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=any



Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk), verify-desk dispatch, run 2026-10-19T22:20-22:35Z (UTC), detached at merged main 8eb028b49bc5e7d45e470cc25dc8b4f531605238. Admitted by `deskdispatch --check-verifier` (exit 0, run c2e35ea1…, source 8eb028b4, tier strong) before any row ran, and again before this Evidence was written. The witness table directly above is the mechanical re-run of all eleven rows, by `statusgen verifyrun --sandbox container-netns` (tree-built statusgen and desk tools), in a local docker container: image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie@sha256:47667934874913a449b96faa7ef4777fa285d9ec29126ee80ed61c45b7cccf0e, git 2.47.3, Python 3.13.5, go1.27.2 linux/arm64), `--network none`, GOPROXY=off, sandbox=container-netns, default seccomp, per the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). Every row was also run by hand in a throwaway clone at the same sha (go1.27.2 darwin/arm64, GOPROXY=off, KUBECONFIG=/dev/null, pipefail), with the same result per row: rows 1-8 and 11 exit 0 with their expected output, row 9 printed 7, row 10 exit 2.

Prior Evidence: 2026-10-15 at 44054ca37568, verdict BLOCKED, row 10 could-not-check (medici-finance/assay#1281). Between the two runs, medici-finance/assay#3428 rewrote row 10 and medici-finance/assay#3508 (merged 2026-10-19T22:17:59Z) restored it, so the Verify section at 8eb028b4 is byte-identical to the one the delivering commit d8552d943f3c carried, and `statusgen verifyrun --check` no longer refuses this table as changed after delivery. The exercised code changed only by a tightening of the schema's `model` branch (a string equal to could-not-check no longer matches two oneOf branches) and a partial-claims-listing change in deskroster that does not touch the vitals path; the risk-bearing literals below sit at the same lines.

Row 9, witness fail: harness matcher defect, not a deliverable defect. The witness records exit 0 with "no output line equals 1"; its matcher reads the Expect "output is `1` or more" as an exact line. The command printed 7 (by hand and in the container), and 7 is 1 or more, so the row meets the Expect as written. The witness cannot evaluate that prose Expect.

Row 10, witness fail exit 2: stale row on merged main, kind check-definition. The tree-built statusgen and the pinned v1.0.51 both report "COULD-NOT-CHECK: assay:assay:desk-supervision:13 is not in the diff against 8eb028b49bc5…, … no entry was corroborated and none was disproved." The row says it is meant for the implementing branch, so on merged main it carries no evidence either way (medici-finance/assay#1281 and medici-finance/assay#1915, both open on 2026-10-19). A supplementary run, not a Verify row: `statusgen --consumers --brief desk-supervision/13 --delivery d8552d943f3c --base f4cb66a3444e` exits 1, "summary: 2 corroborated, 2 disproved, 1 unchecked". The status schema and the desksupervise status source are CORROBORATED; the deskroster sets.go and deskkit ackbeacon.go routes are DISPROVED, because the delivered brief named files the change did not touch (the vitals flags landed in the deskroster roster source and the merge in the new deskkit vitals source; the current consumers block already names those). So once row 10 can run against the delivery, it fails on consumers-block drift in the delivered brief text, not on a code defect.

Risk-bearing values. The trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. Enumerated over internal/deskkit/vitals.go, rosterbeacon.go, rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go at 8eb028b4; every literal was re-read at the cited line.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — exactly the names that make a path join under the roster directory collapse onto or escape it; called at cmd/deskroster/roster.go:460 (exit 5, row 11). Reversible.
- RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30 — a strict superset of the S-1 check on the shared beacon path. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon via os.CreateTemp (0600) @ rosterbeacon.go:200 — owner-only access is the brief's same-uid, same-host trust boundary expressed as a mode. Reversible.
- RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — the sentinel Task 2 names. Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ rosterbeacon.go:26; lock poll 10 * time.Millisecond @ rosterbeacon.go:160.

**VERIFY: BLOCKED** — rows 1-8 and 11 pass in the witness and by hand at 8eb028b49bc5; row 9 meets its Expect (7) but the witness matcher cannot evaluate its prose Expect; row 10 is could-not-check on merged main (exit 2, medici-finance/assay#1281, kind check-definition), and against the delivery it would report two DISPROVED routes. Status stays where it is.

Verification-Attestation: medici-finance/assay#3546 run=c2e35ea18d56331852f37a91b398b1168bf50625de61b8c22d1d2d24dba6c5bc source=8eb028b49bc5e7d45e470cc25dc8b4f531605238 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-21 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier), verify-desk dispatch, run 2026-10-21T19:47-19:52Z (UTC), against merged main 5d7f06fb957f7691fdac55c7ecb667165fb9556f. Admitted by `deskdispatch --check-verifier` (exit 0, run c6a693c2…, source 5d7f06fb, model claude-opus-5-5, tier strong) before any row ran, and again before this Evidence was written. Brief frontmatter: `gate: model`; `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

Environment: every row ran in one local docker container, image assay-verify:go1.27-py (id sha256:9951b77a257f; go1.27.2 linux/arm64, Python 3.13.5), `--network none`, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null, each command under `bash -o pipefail`. The tree was a no-hardlinks clone detached at 5d7f06fb, with its origin/main ref set to that same sha so the clone matches the admitted home; the module cache was pre-filled before the run and mounted read-only; statusgen was built from the tree at that sha (reports `dev`). Rows 5 and 6 read a read-only copy of the desk roster in a throwaway HOME (without one, the status verb refuses before it renders). `git status` in the clone was empty before and after the run.

What changed since the 2026-10-19 receipt (BLOCKED at 8eb028b4, 756 commits earlier): the brief changed only by that receipt's Evidence append and by re-flowing four Context `files:` bullets onto single lines; its Verify section is unchanged. The vitals writer, roster beacon, deskroster source, the status renderer, the schema and the four fixtures are byte-identical; desksupervise changed only in its live claim reader (ALIAS-HELD lines dropped from the owner read), which the fixture-driven rows do not reach.


Row 10 supplementary check (not a Verify row, earns no credit), same container, same tree-built statusgen: `statusgen --root . --consumers --brief desk-supervision/13 --delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` (the delivering commit of medici-finance/assay#1350 and its first parent) exits 1, "summary: 2 corroborated, 2 disproved, 1 unchecked". The status schema and the desksupervise status source are CORROBORATED; the deskroster sets.go and deskkit ackbeacon.go entries are DISPROVED, because the brief text as delivered named files the change did not touch (the vitals flags landed in the deskroster roster source and the merge in the new deskkit vitals source; the consumers block at 5d7f06fb already names those two). Unchanged from 2026-10-15 and 2026-10-19: once row 10 can run against the delivery, it fails on consumers-block drift in the delivered brief text, not on a code defect.

Risk-bearing values. The trigger fires on the path clause: all risk metadata reads `no` and `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. Enumerated over internal/deskkit/vitals.go, rosterbeacon.go, rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go at 5d7f06fb; every literal was re-read at the cited line in this pass.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — exactly the names that make a path join under the roster directory collapse onto or escape it; called at cmd/deskroster/roster.go:460 (exit 5, row 11). Reversible.
- RISK-VALUE: DERIVED — validRosterSession (adds Windows-reserved characters, trailing dot or space) @ tools/desk/internal/deskkit/rosterbeacon.go:30 — a strict superset of the S-1 check on the shared beacon path. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon via os.CreateTemp (0600) @ tools/desk/internal/deskkit/rosterbeacon.go:200 — owner-only access is the brief's same-uid, same-host trust boundary expressed as a mode. Reversible.
- RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — the sentinel Task 2 names. Reversible.
- Ranked last as reversible operational knobs (no derivation needed): rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26; lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.

Has the verdict changed since 2026-10-19? No. Rows 1-9 and 11 meet their Expect at 5d7f06fb; row 10 still reproduces the medici-finance/assay#1281 blocker (forge state not re-read in this offline pass).

**VERIFY: BLOCKED** — rows 1-9 and 11 checked-clean at 5d7f06fb957f (10 of 11); row 10 could-not-check (exit 2 on merged main, medici-finance/assay#1281, kind check-definition), and against the delivery it would report two DISPROVED routes. Status stays where it is.

Verification-Attestation: medici-finance/assay#3944 run=c6a693c230eca53e00a1e6b69820b8467e7990ec6ede608d26f30a3bc12c4e50 source=5d7f06fb957f7691fdac55c7ecb667165fb9556f brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier re-run — VERIFY: BLOCKED — 2026-10-21 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, on behalf of verify-desk), verify-desk dispatch, run 2026-10-21T23:00-23:10Z (UTC), merged main e1952464ea12e220e9c8cf8c02000e2b4b50f9f2. Admitted by `deskdispatch --check-verifier` (exit 0, run f65a429e…, source e1952464, model claude-opus-5-5, tier strong) before any row ran, and again before this Evidence was written. The home stayed detached at its source and was not written. Rows 1-9 and 11 ran in a bounded tracked snapshot (git archive of e1952464) outside the home. Row 10 ran in a no-hardlinks scratch clone detached at the same sha. All rows ran offline (KUBECONFIG=/dev/null, GOWORK=off), go1.27.2 darwin/arm64, statusgen v1.0.54. Brief frontmatter: `gate: model`; `risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

Delivering change: medici-finance/assay#1350, squash commit d8552d943f3c0a64d035abd6c80d9b53e93b8d27 (first parent f4cb66a3444e9bc8519990847e3e634ecd446b6e). Ancestry: `git merge-base --is-ancestor d8552d943f3c e1952464ea12` exits 0, so e1952464 contains the delivery. The span d8552d94..e1952464 is 2603 commits (1694 first-parent). The delivery touched 16 paths. Their first-parent changes in that span:
- Three fixtures (no-beacon, vitals-beacons, vitals-obs) and the vitals claims fixture: unchanged.
- deskkit vitals.go and vitals_test.go: 704711ad3 (#2155, serialize and atomically publish roster beacon updates).
- deskroster roster.go: 704711ad3 (#2155), 09212ca13 (#2162, roster beacon file-boundary hardening) and c2e377eef (#3261, incomplete local claim listings).
- deskroster vitals_test.go and the desk-supervision-13 muhar fail-first spec: 395d196d7 (#2252, mutation-spec re-anchor).
- desksupervise status.go: 09212ca13 (#2162) and 05b8cbb2f (#2517, supervisor claim retirement).
- desksupervise status_test.go: 09212ca13 (#2162) and c00f9f2c6 (#3238).
- desksupervise main.go: 05b8cbb2f (#2517) and b17e8b14f (#3051, perf instrumentation).
- Status schema: c00f9f2c6 (#3238, the overlapping `model` oneOf branch fix).
- The tools/desk README, the stream README and the changelog fragment: documentation churn only (the fragment was aggregated away).
- The brief itself:
  - Its Verify section is byte-identical to the delivered one. The diff hunks touch only the frontmatter consumers block, the Context files list and the appended Evidence.
  - The consumers block was corrected in cb931e896 (#3165): the deskroster sets.go entry became roster.go and the deskkit ackbeacon.go entry became vitals.go.
  - The wrapped Context files lines were joined in 3db95cec5 (#3703).
  - Earlier Evidence was appended, the latest in 89c3c7f74 (#3578).

Why this re-run: the 2026-10-19 receipt (BLOCKED at 8eb028b49bc5) is stale against main. Between 8eb028b4 and e1952464, the exercised vitals, roster-beacon, deskroster and status sources, the schema and the four fixtures are byte-identical. desksupervise changed only in its live and reconcile sources, which are not on the vitals path. The brief changed by 89c3c7f74 (Evidence) and 3db95cec5 (Context files join).


Row 10 supplementary probes (diagnostic only, not Verify rows, no acceptance credit), statusgen v1.0.54 in the scratch clone:
- First invocation, before origin/main was pinned: the scratch clone's origin/main had been copied from a stale local ref (352d5f26cf7e, 2026-10-17), so the diff range was 352d5f26..e1952464, which contains only Evidence appends to the brief. Result exit 1, "1 corroborated, 1 disproved, 3 unchecked". The deskroster roster source was CORROBORATED because it changed in that range. The deskkit vitals source was DISPROVED because it did not. This is an artefact of the base and carries no evidence about the delivery. With origin/main pinned to e1952464, the result is the exit 2 recorded in the row above.
- `statusgen --root . --consumers --brief desk-supervision/13 --delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e`: exit 1, "summary: 2 corroborated, 2 disproved, 1 unchecked" (immutable delivered snapshot). The status schema and the desksupervise status source are CORROBORATED. The deskroster sets.go and deskkit ackbeacon.go routes are DISPROVED ("claims fixed-here but fails the diff-lookup check"), because the brief as delivered named files the change did not touch. The current consumers block already names the deskroster roster source and the deskkit vitals source instead. The out-of-scope console entry is UNCHECKED. This matches the 2026-10-15 and 2026-10-19 receipts: row 10 fails on consumers-block drift in the delivered brief text, not on a code defect.
- Forge state, read 2026-10-21 with the verifier App token: medici-finance/assay#1281 OPEN and medici-finance/assay#1915 OPEN (both bug), the check-definition blockers for this row. medici-finance/assay#1922 OPEN (bug) also applies. Its desk-supervision/13 section records the same drift: the vitals flags landed in cmd/deskroster/roster.go, not the declared sets.go, and the merge landed in internal/deskkit/vitals.go, not ackbeacon.go. That matches the two DISPROVED routes above, so #1922 is cited with the other two.

Risk-bearing values. The trigger fires on the path clause. All risk metadata reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. Enumerated over internal/deskkit/vitals.go, rosterbeacon.go, rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go at e1952464. Every literal was re-read at the cited line in this pass, and every line is unchanged since 8eb028b4.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — these are exactly the names that make a path join under the roster directory collapse onto it or escape it. Called at cmd/deskroster/roster.go:460 (exit 5, row 11), and the refusal message is at :463. Reversible.
- RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30 — a strict superset of the S-1 check on the shared beacon read and write path. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon via os.CreateTemp (0600) plus atomic replace @ rosterbeacon.go:200 — owner-only access expresses the brief's same-uid, same-host trust boundary as a file mode. Reversible.
- RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — this is the sentinel that Task 2 names. Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ rosterbeacon.go:26; lock poll 10 * time.Millisecond @ rosterbeacon.go:160.
- Carried observation (no literal, so not a risk-value entry): context_pct_used is documented as 0-100, but neither the parser nor the schema enforces the range. This is a review note for desk-supervision/14.

Has the verdict changed since 2026-10-19? No. Rows 1-9 and 11 meet their Expect at e1952464. Row 10 is still could-not-check on merged main (exit 2), and against the delivery it reports two DISPROVED routes from the brief text as delivered.

**VERIFY: BLOCKED** — rows 1-9 and 11 checked-clean at e1952464ea12; row 10 could-not-check (exit 2, kind check-definition, medici-finance/assay#1281, medici-finance/assay#1915 and medici-finance/assay#1922 open). To clear it, the brief needs an amendment that pins row 10 to the delivery (`--delivery d8552d943f3c… --base f4cb66a3444e…`) and settles the delivered consumers-block drift (sets.go → roster.go, ackbeacon.go → vitals.go), or a sanctioned acceptance-transition for that drift. Re-pinning alone would turn the row into an observed DISPROVED. Status stays where it is.

RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / "/" / "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — the exact set of names that let a roster path join collapse onto or escape the roster directory.
RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30 — strict superset of the S-1 check on the shared beacon path.
RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon CreateTemp 0600 @ rosterbeacon.go:200 — owner-only matches the same-uid, same-host trust boundary.
RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — the sentinel Task 2 names.

Verification-Attestation: medici-finance/assay#4002 run=f65a429e393df0bd1749a1b3ccc928158742ca4802f9aec20a3893e1916e3a80 source=e1952464ea12e220e9c8cf8c02000e2b4b50f9f2 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

### Corrective re-pass (witnessed re-run at e1952464) — 2026-10-22 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier), verify-desk dispatch, corrective re-pass started 2026-10-22T01:17Z (UTC) against merged main e1952464ea12e220e9c8cf8c02000e2b4b50f9f2, the same source and the same admission (run f65a429e…, medici-finance/assay#4002) as the section directly above. `deskdispatch --check-verifier` exited 0 with that binding before any row ran. This addendum supersedes three things in that section: its hand-written row table, its statusgen build, and three of its prose statements. Nothing above this heading was edited.

Tools. Every tool a row invokes was built from the e1952464 tree with go1.27.2 darwin/arm64 (GOFLAGS=-trimpath, GOWORK=off, GOPROXY=off, GOTOOLCHAIN=local) into a scratch bin directory outside the home. That directory was put first on PATH, so row 10's `statusgen` resolves to the tree build.
- statusgen, which is also the verifyrun witness: `cd statusgen && go build -o <scratch>/bin/statusgen .` (it reports `dev`, an unstamped tree build, not a release).
- deskdispatch, which verifyrun calls for its admission check: `cd tools/desk && go build -o <scratch>/bin/deskdispatch ./cmd/deskdispatch`. It returned the same binding as above, exit 0.
- desksupervise is built by row 5's own command.

Witness. The table below is `statusgen verifyrun --brief docs/streams/desk-supervision/brief-13-worker-operations-vitals.md` in write mode, run in the admitted home on the host. It is the tool's own output, appended by the tool. Nothing in it was typed by hand. The run was offline (KUBECONFIG=/dev/null, GOPROXY=off, GOFLAGS=-trimpath -mod=readonly). The network was not cut at the OS level: these rows are classed `check`, not `check:ci`, so verifyrun puts no sandbox around them.

Verification-Attestation: medici-finance/assay#4002 run=f65a429e393df0bd1749a1b3ccc928158742ca4802f9aec20a3893e1916e3a80 source=e1952464ea12e220e9c8cf8c02000e2b4b50f9f2 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness. The Runner cells, including the `+dirty` suffix and the stamps, were written by verifyrun and are left exactly as it wrote them. `+dirty` is accurate: while the rows ran, the home carried this addendum's opening paragraphs as an uncommitted Evidence edit.
- Rows 1-8 and 11: pass, exit 0. Key output lines, read by hand in the same home right after the witness run: row 5 printed "60 0 example-model" and row 6 printed "could-not-check".
- Row 9: the witness records "fail exit=0", with verifyrun's reason "no output line equals "1"". The command printed 7, and 7 is 1 or more, so the row meets its Expect as written. The witness matcher reads the prose Expect "output is `1` or more" as one exact line. This is the same matcher limit recorded in the 2026-10-19 witness at 8eb028b4. It is not a deliverable defect.
- Row 10: the witness records "pass exit=0", but that pass is not acceptance evidence. The run printed "base e1952464ea12e220e9c8cf8c02000e2b4b50f9f2 (committed diff + uncommitted working tree)" and "summary: 0 corroborated, 0 disproved, 5 unchecked". Each entry says "unchanged since the merge-base", and statusgen adds "UNCHECKED entries are NOT passes". The brief was in the diff only because of this addendum's uncommitted edit. No routing claim was checked, so the row is could-not-check in substance.
- Row 10, clean-tree reproduction (diagnostic only, no acceptance credit). It ran in a no-hardlinks scratch clone detached at e1952464, whose own origin/main was set to e1952464, using the same tree-built statusgen; `git status` was empty. Result: exit 2, "COULD-NOT-CHECK: assay:assay:desk-supervision:13 is not in the diff against e1952464ea12e220e9c8cf8c02000e2b4b50f9f2, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." This matches the v1.0.54 result above word for word.
- Row 10, delivery-pinned probe (diagnostic only), same clone and same tree build: `statusgen --root . --consumers --brief desk-supervision/13 --delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` exits 1 with "summary: 2 corroborated, 2 disproved, 1 unchecked". The status schema and the desksupervise status source are CORROBORATED. The routes the delivered brief named, deskroster sets.go and deskkit ackbeacon.go, are DISPROVED. The console entry is UNCHECKED. This is the same as the v1.0.54 probe above.

Corrections to the section directly above. Each one quotes the line it supersedes, by its line number in this file at e1952464 with that section appended.
- Line 623, "run 2026-10-21T23:00-23:10Z (UTC)". The start time is wrong. The admitting attestation issue medici-finance/assay#4002 was created at 2026-10-21T23:05:00Z (its created_at, read with the verifier App token on 2026-10-22), and the run's dispatch packet was built at 23:05:06Z. An admitted run cannot start before its admission exists. Correction: the run window started at 23:05Z or later. Its 23:10Z end was not re-observed here.
- Line 623, "statusgen v1.0.54", and lines 654 and 657-660, where row 10 and its probes ran with that release. These are superseded by the tree build at e1952464 recorded here. On a clean tree, both builds give the same exit codes and summaries (above).
- Lines 643-655, the hand-written row table. It is superseded by the verifyrun witness above, which is now this item's execution witness at e1952464.
- Line 641, "Why this re-run: the 2026-10-19 receipt (BLOCKED at 8eb028b49bc5) is stale against main." The same omission is in line 670, "Has the verdict changed since 2026-10-19?". Both skip the first 2026-10-21 section (heading at line 584, BLOCKED at 5d7f06fb957f, attestation medici-finance/assay#3944 at line 619). Correction: the newest earlier receipt was that 5d7f06fb run, also BLOCKED with the same row 10 disposition. Between 5d7f06fb and e1952464 (80 commits), the vitals, roster-beacon, deskroster and desksupervise sources, the status schema and the brief are byte-identical (`git diff --stat 5d7f06fb957f e1952464ea12` over those paths is empty). The verdict has not changed since that receipt either.
- Lines 674-677 repeat the four RISK-VALUE entries at lines 663-666 with different wording. They are duplicates, not four further values. The single set for e1952464 is the one below.

Risk-bearing values. The trigger fires on the path clause. All risk metadata reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. Enumerated over internal/deskkit/vitals.go, rosterbeacon.go, rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go at e1952464, and every literal was re-read at the cited line in this pass.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95 — these are exactly the names that let a path join under the roster directory collapse onto it or escape it. Called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11, message at :463). Reversible.
- RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30 — a strict superset of the S-1 check on the shared beacon read and write path. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon via os.CreateTemp (0600) plus atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200 — owner-only access expresses the brief's same-uid, same-host trust boundary as a file mode. Reversible.
- RISK-VALUE: DERIVED — sentinel "unknown" ⇒ could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342, :360 — this is the sentinel Task 2 names. Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26; lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.

**VERIFY: BLOCKED** — witnessed at e1952464ea12 with a tree-built statusgen. Rows 1-8 and 11 pass in the witness. Row 9 meets its Expect (7) but fails in the witness on a matcher limit. Row 10 is could-not-check: on a clean tree it exits 2 (kind check-definition; medici-finance/assay#1281, medici-finance/assay#1915 and medici-finance/assay#1922 are OPEN as of 2026-10-22). The witness's exit 0 for row 10 is a dirty-tree artefact in which all five entries are UNCHECKED. Against the delivery, row 10 reports two DISPROVED routes from the brief text as delivered. Status stays where it is.

### Non-implementer verifier re-run (installed statusgen, container bracket + host rows) — VERIFY: BLOCKED — 2026-10-24 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 33dcf8a3f86eb5f2f3a6a67ceac22c9e7bb11cd0. `deskdispatch --check-verifier` exited 0 with the binding below before any row ran, and both bracket steps re-ran it. Prior attempts, all BLOCKED on row 10 with rows 1-8 and 11 passing: 2026-10-19 at 8eb028b4, 2026-10-21 at 5d7f06fb and at e1952464, and the 2026-10-22 corrective re-pass at e1952464 with a tree-built statusgen. This pass replaces that tree build. Every row ran under the installed statusgen v1.0.59 release. Between e1952464 and 33dcf8a3, the delivered sources are unchanged: vitals, roster beacon, deskroster, desksupervise and the status schema. The only exceptions are a test-helper import in the deskroster fixture test and the tools/desk go.mod statusgen replace.

Lanes. No row is classed `check:ci`. Rows 1, 2, 3, 4, 7, 8, 9 and 11 ran as one container-netns admission bracket: host `--open-bracket`, then the pinned verify-runner v1.0.59 image (linux/amd64 under emulation, `--network none`, home mounted read-only), then host `--close-bracket`. Rows 5, 6 and 10 ran as a host `statusgen verifyrun --rows 5,6,10` write-mode run, after the bracket closed. Row 5 builds its binary inside the home, which would change the bracket's tree digest, and row 6 reads that binary. Row 10 needs git history, which the container does not see. The two selections are disjoint and cover all 11 rows. The home stayed clean through the open step, the container run, the close step and the start of the host run, so every Runner cell reads @33dcf8a3f86e with no +dirty. Environment for both lanes: KUBECONFIG=/dev/null, GOPROXY=off, GOFLAGS=-mod=readonly (container also GOCACHE in its tmpfs). The coordinator held new runs until the host's 1-minute load fell under 32. It read 28.55 when the container started (18:59:35Z) and 39.17 when the host run started (19:05Z). No row timed out. The tables below are the tools' own output: the host table was appended by verifyrun, and the container table is the closed witness file's bytes.

Verification-Attestation: medici-finance/assay#4325 run=f6df4ef3c11edd1901a531d9844a7d52ded62f23c631ad56eb51ce37854f2db6 source=33dcf8a3f86eb5f2f3a6a67ceac22c9e7bb11cd0 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:a5daabea6bffe1755eb63b72f59d7bcb22de09369a12cb88bf84ffcbfecbba97
Container-Image: sha256:c2e32c7ff99f67951174e8ff835d928d8999b1bb2ecdc7c63d3775528178640e
Verification-Attestation: medici-finance/assay#4325 run=f6df4ef3c11edd1901a531d9844a7d52ded62f23c631ad56eb51ce37854f2db6 source=33dcf8a3f86eb5f2f3a6a67ceac22c9e7bb11cd0 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=f6df4ef3c11edd1901a531d9844a7d52ded62f23c631ad56eb51ce37854f2db6 source=33dcf8a3f86eb5f2f3a6a67ceac22c9e7bb11cd0 tree=sha256:a5daabea6bffe1755eb63b72f59d7bcb22de09369a12cb88bf84ffcbfecbba97 witness=sha256:df38bf82e62699f3baf4991f9980da216fd325ecc9188b9b081b8fa996dc437d opened=2026-10-24T18:59:18Z closed=2026-10-24T19:04:42Z before=receipt after=check-verifier

Reading the witnesses.
- Rows 1-8 and 11: pass, exit 0. Key output lines read by hand in the home right after the host run, with the row-5 binary still present: row 5 printed "60 0 example-model" and row 6 printed "could-not-check". The binary was then removed, and the home holds no file other than this Evidence edit.
- Row 9: the container witness records "fail exit=0" with verifyrun's reason "no output line equals "1"". By hand the command prints 7, which is "1 or more", so the row meets its Expect as written. The installed v1.0.59 matcher still reads the prose Expect as the one exact line "1". This is a check-definition limit, not a deliverable defect.
- Row 10: the host witness records "fail exit=2". A diagnostic reproduction in a clean scratch clone at 33dcf8a3, using the same installed statusgen, gives no acceptance credit. It exits 2 with: "COULD-NOT-CHECK: assay:assay:desk-supervision:13 is not in the diff against 33dcf8a3f86eb5f2f3a6a67ceac22c9e7bb11cd0, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." This is could-not-check, kind check-definition: medici-finance/assay#1281, medici-finance/assay#1915 and medici-finance/assay#1922 are all OPEN as of 2026-10-24.
- Row 10, delivery-pinned probe (diagnostic only, same clone and binary): `--delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` exits 1 with "summary: 2 corroborated, 2 disproved, 1 unchecked". The status schema and desksupervise status.go are CORROBORATED. The delivered brief's deskroster sets.go and deskkit ackbeacon.go routes are DISPROVED. The console entry is UNCHECKED. Unchanged from the 2026-10-22 pass.

Risk-bearing values. The trigger fires on the path clause. Every risk field reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. The enumeration covered internal/deskkit/vitals.go, rosterbeacon.go, rosterbeacon_unix.go, cmd/deskroster/roster.go and cmd/desksupervise/status.go at 33dcf8a3. Each literal was re-read at the cited line in this pass.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it. It is called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11). Reversible.
- RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30. It is a strict superset of the S-1 check on the shared beacon read and write path. Reversible.
- RISK-VALUE: DERIVED — the roster dir is created 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, the lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, and the beacon is written via os.CreateTemp (0600) with an atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only access expresses the brief's same-uid, same-host trust boundary as a file mode. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342 and :360. This is the sentinel Task 2 names. Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.

**VERIFY: BLOCKED** — witnessed at 33dcf8a3f86e with the installed statusgen v1.0.59. Rows 1-8 and 11 pass: 1-4, 7, 8 and 11 in a closed container-netns bracket, and 5 and 6 on the host. Row 9 meets its Expect (7) but fails in the witness on a matcher limit. Row 10 is could-not-check: exit 2, kind check-definition, medici-finance/assay#1281, medici-finance/assay#1915 and medici-finance/assay#1922 OPEN. Against the delivery, row 10 reports two DISPROVED routes from the brief text as delivered. Clearing it needs a brief amendment that pins row 10 to the delivery and settles that consumers drift, or a sanctioned acceptance transition. Status stays where it is.
### Non-implementer verifier re-run (installed statusgen v1.0.63, host, fail-first) — VERIFY: BLOCKED — 2026-10-27 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main dda6c8c67d3bbdb185c16428609e6e11678ca63a. `deskdispatch --check-verifier` exited 0 with the binding below before any row ran, and `statusgen verifyrun` re-ran admission itself. The delivery is medici-finance/assay#1350, merged as d8552d943f3c0a64d035abd6c80d9b53e93b8d27, whose only parent is f4cb66a3444e9bc8519990847e3e634ecd446b6e; both were read from the forge in this pass. The fail-first run used that parent as its base.

Lane. No row is classed `check:ci`, so every row ran on the host in one write-mode `statusgen verifyrun --fail-first --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` run of the installed v1.0.63. Environment: KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath -mod=readonly, the real Go build and module caches, and no GH_TOKEN in the row environment. The home was clean when the run started, so every Runner cell reads @dda6c8c67d3b with no +dirty. Every selected Go test sets its own temporary HOME (t.Setenv), and the deskkit and deskroster test binaries also install a fixture roster in TestMain. The table below is verifyrun's own output.
Fail-first: verifyrun reported "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base". The brief answers every risk field `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag, so no row has a base obligation. Every Base cell reads `base=- not-selected`.

Verification-Attestation: medici-finance/assay#4652 run=b85d14a4ec826ddbd8331d13d6c469465abf963108a164ba47ea67b01a802f73 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness.
- Rows 1-8 and 11: pass, exit 0. Key output lines, read by hand right after the run (tests under a throwaway HOME, row 5's binary still present): row 1 "ok" for the deskkit package (TestMergeResourceVitalsPreservesAcks and TestMergeResourceVitalsMalformedBeaconFailsClosed PASS); row 2 "--- PASS: TestMergeResourceVitalsPreservesAcks"; row 3 "--- PASS: TestUnsetVitalIsNullNotZero"; row 4 "--- PASS: TestMeasuredZeroSubagentsRoundTrips"; row 5 "60 0 example-model"; row 6 "could-not-check"; row 7 "--- PASS: TestStatusJSONValidatesAgainstSchema"; row 8 "ok"; row 11 "--- PASS: TestSetRefusesMultiSegmentSessionName". Then the row-5 binary was removed, and the home holds no file other than this Evidence edit.
- Row 9: the witness records "fail exit=0", and verifyrun gives the reason "no output line equals "1"". By hand the command prints 7, which is "1 or more", so the row meets its Expect as written. The installed v1.0.63 matcher still reads the prose Expect as the exact line "1". This is a limit in the check definition, not a defect in the deliverable.
- Row 10: the witness records "fail exit=2". A diagnostic reproduction in a clean scratch clone at dda6c8c6, using the same installed statusgen, gets no acceptance credit. It exits 2 with: "COULD-NOT-CHECK: assay:assay:desk-supervision:13 is not in the diff against dda6c8c67d3bbdb185c16428609e6e11678ca63a, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." This is could-not-check, kind check-definition. medici-finance/assay#1281 and medici-finance/assay#1922 are OPEN as of 2026-10-27, and medici-finance/assay#1915 is now closed. A hand run in the home after the witness was appended exits 0, with all five entries UNCHECKED. That result is an artefact of the modified brief and gives no credit.
- Row 10, delivery-pinned probe (diagnostic only, same clone and binary): `--delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` exits 1 with "summary: 2 corroborated, 2 disproved, 1 unchecked". The status schema and desksupervise status.go are CORROBORATED. The routes in the delivered brief for deskroster sets.go and deskkit ackbeacon.go are DISPROVED, because the delivery changed cmd/deskroster/roster.go and internal/deskkit/vitals.go instead. The console entry is UNCHECKED. This is unchanged from the 2026-10-24 pass.
- Observation, no Verify obligation: the brief describes context_pct_used as 0–100, but neither the schema nor the --context-pct parser enforces a range. Any float is accepted as measured. This is noted for desk-supervision/14, which consumes the value.

Risk-bearing values. The trigger fires on the path clause. Every risk field reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. The enumeration covered the delivery's diff (f4cb66a3..d8552d94) as it now stands at dda6c8c6: internal/deskkit/vitals.go, rosterbeacon.go, rosterbeacon_unix.go, cmd/deskroster/roster.go, cmd/desksupervise/status.go and the status schema. The schema adds no numeric minimum or maximum. Each literal below was re-read at the cited line in this pass.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, and the brief's S-1 boundary (one path segment, no "/", no "..", non-empty) asks for exactly this. It is called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11). Reversible.
- RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30. It is the same S-1 shape check on the shared beacon read and write path, one layer below deskroster. Reversible.
- RISK-VALUE: DERIVED — the roster dir is created 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, the lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, and the beacon is written via os.CreateTemp (0600) with an atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only access is the brief's same-uid, same-host trust boundary, written as a file mode. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342 and :360, and the could-not-check marshal string is set @ tools/desk/internal/deskkit/vitals.go:45. This is the sentinel Task 2 names and the three-state string the schema pins (rows 3, 4, 6). Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.

**VERIFY: BLOCKED** — witnessed at dda6c8c67d3b with the installed statusgen v1.0.63, all 11 rows on the host. Rows 1-8 and 11 pass. Row 9 meets its Expect (7), but the witness marks it failed because of a matcher limit. Row 10 is could-not-check: exit 2, kind check-definition, with medici-finance/assay#1281 and medici-finance/assay#1922 OPEN. Against the delivery, row 10 reports two DISPROVED routes from the brief text as delivered. Clearing it needs a brief amendment that pins row 10 to the delivery and settles that consumers drift, or a sanctioned acceptance transition. Status stays where it is.
### Non-implementer verifier re-run (installed statusgen v1.0.65, host, fail-first) — VERIFY: BLOCKED — 2026-10-29 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 4e09db53bd02a7c964b7f692fc99063b259a65f7. `deskdispatch --check-verifier` (v1.0.65) exited 0 with the binding below before any row ran, and `statusgen verifyrun` re-ran admission itself. `deskpathguard rederive` reported 11 rows, 0 author-added, every row from-base, so the table below covers the whole original row inventory. The delivery is medici-finance/assay#1350, merged as d8552d943f3c0a64d035abd6c80d9b53e93b8d27, whose only parent is f4cb66a3444e9bc8519990847e3e634ecd446b6e; the merge was read from the forge and the parent from git in this pass. Between the 2026-10-27 receipt at dda6c8c6 and 4e09db53, the delivered vitals, roster-beacon, deskroster and desksupervise status sources and the status schema are byte-identical; the only changes in the touched packages are a one-line gitcore import move in six other desksupervise files and new requires in the tools/desk go.mod.

Lane. No row is classed `check:ci`, so every row ran on the host in one write-mode `statusgen verifyrun --fail-first --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` run of the installed v1.0.65, 2026-10-29T20:02:38Z to 20:02:55Z (UTC). Environment: KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath -mod=readonly, go1.27.2 darwin/arm64, and no GH_TOKEN in the row environment. The home was clean when the run started, so every Runner cell reads @4e09db53bd02 with no +dirty. The table below is verifyrun's own output.
Fail-first: verifyrun reported "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base". The brief answers every risk field `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag, so no row has a base obligation.

Verification-Attestation: medici-finance/assay#4872 run=038eac843912e17f60890b52de9bb7a6f3a481715ff1236a6afd02587d7d2754 source=4e09db53bd02a7c964b7f692fc99063b259a65f7 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness.
- Rows 1-8 and 11: pass, exit 0. Key output lines, read by hand in the home right after the run with row 5's binary still present: row 1 "ok" for the deskkit package (TestMergeResourceVitalsPreservesAcks and TestMergeResourceVitalsMalformedBeaconFailsClosed PASS); row 2 "--- PASS: TestMergeResourceVitalsPreservesAcks"; row 3 "--- PASS: TestUnsetVitalIsNullNotZero"; row 4 "--- PASS: TestMeasuredZeroSubagentsRoundTrips"; row 5 "60 0 example-model"; row 6 "could-not-check"; row 7 "--- PASS: TestStatusJSONValidatesAgainstSchema"; row 8 "ok"; row 11 "--- PASS: TestSetRefusesMultiSegmentSessionName". The row-5 binary was then removed, and the home holds no file other than this Evidence edit.
- Row 9: the witness records "fail exit=0", and verifyrun gives the reason "no output line equals "1"". By hand the command prints 7, which is "1 or more", so the row meets its Expect as written. The installed v1.0.65 matcher still reads the prose Expect as the exact line "1". This is a limit in the check definition, not a defect in the deliverable.
- Row 10: the witness records "fail exit=2". A diagnostic reproduction in a clean no-hardlinks scratch clone detached at 4e09db53, with its own origin/main set to 4e09db53 and an empty `git status`, using the same installed statusgen, gets no acceptance credit. It exits 2 with: "COULD-NOT-CHECK: assay:assay:desk-supervision:13 is not in the diff against 4e09db53bd02a7c964b7f692fc99063b259a65f7, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." This is could-not-check, kind check-definition. medici-finance/assay#1281 and medici-finance/assay#1922 are OPEN as of 2026-10-29 (read from the forge in this pass).
- Row 10, delivery-pinned probe (diagnostic only, same clone and binary): `--delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` exits 1 with "summary: 2 corroborated, 2 disproved, 1 unchecked". The status schema and desksupervise status.go are CORROBORATED. The routes in the delivered brief for deskroster sets.go and deskkit ackbeacon.go are DISPROVED, because the delivery changed cmd/deskroster/roster.go and internal/deskkit/vitals.go instead. The console entry is UNCHECKED. This is unchanged from the 2026-10-27 pass.

Risk-bearing values. The trigger fires on the path clause. Every risk field reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. The enumeration covered the delivery's diff (f4cb66a3..d8552d94) as it now stands at 4e09db53: internal/deskkit/vitals.go, rosterbeacon.go, rosterbeacon_unix.go, cmd/deskroster/roster.go, cmd/desksupervise/status.go and the status schema. The schema adds no numeric minimum or maximum. Each literal below was re-read at the cited line in this pass.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, and the brief's S-1 boundary (one path segment, no "/", no "..", non-empty) asks for exactly this. It is called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11, message at :463). Reversible.
- RISK-VALUE: DERIVED — validRosterSession @ tools/desk/internal/deskkit/rosterbeacon.go:30. It is the same S-1 shape check on the shared beacon read and write path, one layer below deskroster. Reversible.
- RISK-VALUE: DERIVED — the roster dir is created 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, the lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, and the beacon is written via os.CreateTemp (0600) with an atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only access is the brief's same-uid, same-host trust boundary, written as a file mode. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342 and :360, and the could-not-check marshal string is set @ tools/desk/internal/deskkit/vitals.go:45. This is the sentinel Task 2 names and the three-state string the schema pins (rows 3, 4, 6). Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.

**VERIFY: BLOCKED** — witnessed at 4e09db53bd02 with the installed statusgen v1.0.65, all 11 rows on the host. Rows 1-8 and 11 pass. Row 9 meets its Expect (7), but the witness marks it failed because of a matcher limit. Row 10 is could-not-check: exit 2, kind check-definition, with medici-finance/assay#1281 and medici-finance/assay#1922 OPEN. Against the delivery, row 10 reports two DISPROVED routes from the brief text as delivered. Clearing it needs a brief amendment that pins row 10 to the delivery and settles that consumers drift, or a sanctioned acceptance transition. Status stays where it is.

### Non-implementer verifier re-run (installed statusgen v1.0.67, host, fail-first) — VERIFY: BLOCKED — 2026-10-30 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 4fe70c513eb27cc69c6ab7ccfba700bbbcb2805f. `deskdispatch --check-verifier` (v1.0.67) exited 0 with the binding below before any row ran, and `statusgen verifyrun` ran its own admission too. `deskpathguard rederive` reported 11 rows, 0 author-added, every row from-base, so the table below covers the whole original row inventory. The delivery is medici-finance/assay#1350, merged as d8552d943f3c0a64d035abd6c80d9b53e93b8d27, whose only parent is f4cb66a3444e9bc8519990847e3e634ecd446b6e; the merge was read from the forge and the parent from git in this pass. Between the 2026-10-29 receipt at 4e09db53 and 4fe70c51, `git diff --stat` is empty for the delivered vitals, roster-beacon, deskroster and desksupervise status sources, the status schema and the tools/desk go.mod.

Lane. No row is classed `check:ci`, so every row ran on the host in one write-mode `statusgen verifyrun --fail-first --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` run of the installed v1.0.67, 2026-10-30T22:48:03Z to 22:48:46Z (UTC). Environment: KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath -mod=readonly, go1.27.2 darwin/arm64, and no GH_TOKEN in the row environment. The home was clean when the run started, so every Runner cell reads @4fe70c513eb2 with no +dirty. The table below is verifyrun's own output.
Fail-first: verifyrun reported "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base". The brief answers every risk field `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag, so no row has a base obligation.

Verification-Attestation: medici-finance/assay#5057 run=1cdab355a4a554ae13b8c61b1debe7bbdb4e518645d9fc66b205c3eaa4829d42 source=4fe70c513eb27cc69c6ab7ccfba700bbbcb2805f brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness.
- Rows 1-8 and 11: pass, exit 0. Key output lines, read by hand in the home right after the run with row 5's binary still present, and diagnostic only: row 1 "ok" for the deskkit package (with -v added, TestMergeResourceVitalsPreservesAcks and TestMergeResourceVitalsMalformedBeaconFailsClosed PASS); row 2 "--- PASS: TestMergeResourceVitalsPreservesAcks"; row 3 "--- PASS: TestUnsetVitalIsNullNotZero"; row 4 "--- PASS: TestMeasuredZeroSubagentsRoundTrips"; row 5 "60 0 example-model"; row 6 "could-not-check"; row 7 "--- PASS: TestStatusJSONValidatesAgainstSchema"; row 8 "ok"; row 11 "--- PASS: TestSetRefusesMultiSegmentSessionName". The row-5 binary was then removed, and the home holds no file other than this Evidence edit.
- Row 9: the witness records "fail exit=0", and verifyrun gives the reason "no output line equals "1"". By hand the command prints 7, which is "1 or more", so the row meets its Expect as written. The installed v1.0.67 matcher still reads the prose Expect as the exact line "1". This is a limit in the check definition, not a defect in the deliverable.
- Row 10: the witness records "fail exit=2". A diagnostic reproduction in a clean no-hardlinks scratch clone detached at 4fe70c51, with its own origin/main set to 4fe70c51 and an empty `git status`, using the same installed statusgen, gets no acceptance credit. It exits 2 with: "COULD-NOT-CHECK: assay:assay:desk-supervision:13 is not in the diff against 4fe70c513eb27cc69c6ab7ccfba700bbbcb2805f, and the brief's delivery could not be derived: the committed Evidence has no Verification-Table marker naming the delivery. No routing claim was corroborated and none was disproved." This is could-not-check, kind check-definition. medici-finance/assay#1281 and medici-finance/assay#1922 are OPEN as of 2026-10-30 (read from the forge in this pass).
- Row 10, delivery-pinned probe (diagnostic only, same clone and binary): `--delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` exits 1 with "summary: 2 corroborated, 2 disproved, 1 unchecked". The status schema and desksupervise status.go are CORROBORATED. The routes in the delivered snapshot for deskroster sets.go and deskkit ackbeacon.go are DISPROVED, because the delivery changed cmd/deskroster/roster.go and internal/deskkit/vitals.go instead. The brief's `consumers:` at 4fe70c51 already names those two delivered files, but the probe reads the delivered snapshot. The console entry is UNCHECKED. This is unchanged from the 2026-10-29 pass.

Risk-bearing values. The trigger fires on the path clause. Every risk field reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. The enumeration covered the added lines of the delivery's diff (f4cb66a3..d8552d94) in internal/deskkit/vitals.go, cmd/deskroster/roster.go, cmd/desksupervise/status.go, cmd/desksupervise/main.go and the status schema, plus the lines those literals live on now at 4fe70c51. The file modes the delivery wrote in vitals.go now live in rosterbeacon.go and rosterbeacon_unix.go, which medici-finance/assay#2162 added after the delivery, so those two files are cited as the current home and are not part of the delivery's diff. The schema has no numeric minimum or maximum, in the delivery's added lines or at 4fe70c51. Each literal below was re-read at the cited line in this pass.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, and the brief's S-1 boundary (one path segment, no "/", no "..", non-empty) asks for exactly this. It is called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11, message at :462). Reversible.
- RISK-VALUE: DERIVED — validRosterSession calls ValidSessionSegment and also rejects the characters <>:"|?*, a trailing "." or space, and control characters @ tools/desk/internal/deskkit/rosterbeacon.go:30-36. It applies the same S-1 shape check on the shared beacon path one layer below deskroster, and the added rejections keep the name a single portable filename, as the comment above it states. Reversible.
- RISK-VALUE: DERIVED — the roster dir is created 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, the lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, and the beacon is written via os.CreateTemp (0600) with an atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only access is the brief's same-uid, same-host trust boundary, written as a file mode. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to could-not-check @ tools/desk/cmd/deskroster/roster.go:326, :342 and :360, and the could-not-check marshal string is set @ tools/desk/internal/deskkit/vitals.go:45. This is the sentinel Task 2 names and the three-state string the schema pins (rows 3, 4, 6). Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.
- Observation with no Verify row, so it does not affect the verdict: the brief's 0-100 range for `context_pct_used` has no literal behind it. By code reading, parseVitalNumericFloat @ tools/desk/cmd/deskroster/roster.go:338-352 has no range check and the schema has no bound. Attached to medici-finance/assay#1922 (https://github.com/medici-finance/assay/issues/1922#issuecomment-6535186158), because the verifier session's new-issue budget was exhausted.

**VERIFY: BLOCKED** — witnessed at 4fe70c513eb2 with the installed statusgen v1.0.67, all 11 rows on the host. Rows 1-8 and 11 pass. Row 9 meets its Expect (7), but the witness marks it failed because of a matcher limit. Row 10 is could-not-check: exit 2, kind check-definition, with medici-finance/assay#1281 and medici-finance/assay#1922 OPEN. Against the delivery, row 10 reports two DISPROVED routes from the brief text as delivered. Clearing it needs a brief amendment that pins row 10 to the delivery and settles that consumers drift, or a sanctioned acceptance transition. Status stays where it is.

### Non-implementer verifier re-run (installed statusgen v1.0.75, host, fail-first) — VERIFY: PASS — 2026-11-06 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main e9410e9e13540d3f9565de9d986334ea4b644bce, which carries the version-3 Verify table from fd794ae93a8f. `deskdispatch --check-verifier` (v1.0.75) exited 0 with the binding below before any row ran. `deskpathguard rederive` reported 11 rows, 0 author-added, base e9410e9e1354, so the table covers the whole row inventory. The delivery is medici-finance/assay#1350, merged as d8552d943f3c0a64d035abd6c80d9b53e93b8d27 with sole parent f4cb66a3444e9bc8519990847e3e634ecd446b6e (read from git). Between the 2026-10-30 pass at 4fe70c51 and e9410e9e, `git diff --stat` is empty for the vitals, roster-beacon, deskroster and desksupervise sources, the status schema and the tools/desk go.mod.

Lane. No row is classed `check:ci`, so all 11 rows ran on the host in one write-mode `statusgen verifyrun --fail-first --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` run of the installed v1.0.75, 2026-11-06T16:19:16Z to 16:19:28Z (UTC), under the normal HOME with no GH_TOKEN set; KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, go1.27.2 darwin/arm64. The home was clean when the run started. The table below is verifyrun's own output.
Fail-first: verifyrun reported "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base". Every risk field reads `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag.

Verification-Attestation: medici-finance/assay#5591 run=a219adf8f1033a6516ed280aae0f089c9ad42ea12a76a61ff14a9274fd5374c8 source=e9410e9e13540d3f9565de9d986334ea4b644bce brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness. `statusgen verifyrun --check` exits 0: "11 pass, 0 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added". Key output lines were read by hand afterwards in a clean scratch clone detached at e9410e9e, outside the home (diagnostic only, no acceptance credit):
- Row 1: "--- PASS: TestMergeResourceVitalsPreservesAcks", "--- PASS: TestMergeResourceVitalsMalformedBeaconFailsClosed", then "ok" for the deskkit package. Rows 2, 3, 4, 7 and 11 each print their named "--- PASS:" line. Row 5 prints "60 0 example-model". Row 6 prints the blind-reading sentinel string its Expect names. Row 8 prints "ok". Row 9 prints 7, which meets its amended Expect of 4 or more.
- Row 10 exits 0 with "summary: 2 corroborated, 0 disproved, 3 unchecked". The roster.go and vitals.go routes are CORROBORATED. The schema, status.go and console entries are UNCHECKED as "unchanged since the merge-base", because those consumers lines predate the pinned base. No DISPROVED line appears, so the row meets its Expect as written. The delivery's own diff (f4cb66a3..d8552d94) changes the schema and status.go, so those two entries agree with the delivered change by reading.
- Supplemental base probe (no acceptance credit): the same commands in the scratch clone at f4cb66a3. Rows 1, 2, 3, 4, 7, 8 and 11 exit 1 (row 1 "no tests to run", row 7 "schema does not require resource", row 8 "no resource block"), and row 9 prints 3, below its Expect of 4. The version-3 rows therefore discriminate the delivery. Rows 5, 6 and 10 were not probed at base.

Risk-bearing values. The trigger fires on the path clause: every risk field reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. The enumeration covered the delivery's added lines in internal/deskkit/vitals.go, cmd/deskroster/roster.go, cmd/desksupervise/status.go, cmd/desksupervise/main.go and the status schema, plus where those literals live now (the file modes moved to rosterbeacon.go and rosterbeacon_unix.go after the delivery). The schema has no numeric bound. Each literal was re-read at the cited line at e9410e9e.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the brief's S-1 boundary (one path segment, no "/", no "..", non-empty). It is called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11, message at :462). Reversible.
- RISK-VALUE: DERIVED — validRosterSession adds rejections of <>:"|?*, a trailing "." or space, and control characters @ tools/desk/internal/deskkit/rosterbeacon.go:30-36, keeping the beacon name a single portable filename one layer below deskroster. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon via os.CreateTemp (0600) and atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only access is the brief's same-uid, same-host trust boundary written as a file mode. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to the blind-reading marker @ tools/desk/cmd/deskroster/roster.go:326, :342 and :360, and that marker's marshal string is set @ tools/desk/internal/deskkit/vitals.go:45. This is the sentinel Task 2 names and the three-state string the schema pins (rows 3, 4, 6). Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.
- Observation with no Verify row, unchanged from the 2026-10-30 pass, no effect on the verdict: the brief's 0-100 range for context_pct_used has no literal behind it. parseVitalNumericFloat @ tools/desk/cmd/deskroster/roster.go:338-352 has no range check and the schema has no bound. It was attached to medici-finance/assay#1922 in that pass; this pass did not re-read the forge.
- Routing: because the delivering diff touches a security path while the brief answers every risk question `no`, whether a model may sign this item off or it routes to the human gate is the desk's call.

**VERIFY: PASS** — all 11 rows pass in the installed statusgen v1.0.75 witness at e9410e9e1354, on the host, and `verifyrun --check` reads 11 of 11. Row 9 prints 7 against its amended Expect of 4 or more, and row 10 exits 0 with 0 disproved.

### Non-implementer verifier re-run (installed statusgen v1.0.78, host, fail-first) — 2026-11-08 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main d725ec020dd66d4ff160ff8c02abbab6bb117631. A change to the item's inputs woke this re-run. Between the 2026-11-06 pass at e9410e9e and d725ec02, the delivered surface changed only in tools/desk/go.mod and go.sum (dependency version bumps and two new local replace targets, from a794cc99), besides the brief's own Evidence landing. `git diff --stat` over that range is empty for internal/deskkit vitals.go, vitals_test.go, rosterbeacon.go and rosterbeacon_unix.go, for cmd/deskroster and cmd/desksupervise, and for the status schema. `deskdispatch --check-verifier` (v1.0.78) exited 0 with the binding below before any row ran. `deskpathguard rederive` reported 11 rows, 0 author-added, base d725ec020dd6, so the table covers the whole row inventory. The delivery is medici-finance/assay#1350, merged as d8552d943f3c0a64d035abd6c80d9b53e93b8d27 with sole parent f4cb66a3444e9bc8519990847e3e634ecd446b6e. Both were read from git, and the merge is an ancestor of d725ec02.

Lane. No row is classed `check:ci`, so all 11 rows ran on the host in one write-mode `statusgen verifyrun --fail-first --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` run of the installed v1.0.78, 2026-11-08T00:25:50Z to 00:26:14Z (UTC). It ran under the normal HOME with no forge access variable set; KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath -mod=readonly, go1.27.2 darwin/arm64. Every module the new go.mod needs for these packages resolved from the local module cache with the proxy off. The home was clean when the run started. The table below is verifyrun's own output.
Fail-first: verifyrun reported "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base". Every risk field reads `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag.

Verification-Attestation: medici-finance/assay#5717 run=7c384b28445c2e387016a82de136e0c271c87c3893a750b429c9d7ae50927d34 source=d725ec020dd66d4ff160ff8c02abbab6bb117631 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness. `statusgen verifyrun --check` exits 0: "11 pass, 0 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit". Rows 3 to 11 record the same output digests as the 2026-11-06 witness at e9410e9e. Rows 1 and 2 differ, which is expected because their `go test -v` output carries timings. Key output lines were read by hand afterwards in a clean scratch clone detached at d725ec02, outside the home (diagnostic only, no acceptance credit):
- Row 1: "--- PASS: TestMergeResourceVitalsPreservesAcks", "--- PASS: TestMergeResourceVitalsMalformedBeaconFailsClosed", then "ok" for the deskkit package. Rows 2, 3, 4, 7 and 11 each print their named "--- PASS:" line. Row 5 prints "60 0 example-model". On row 6's no-beacon fixture, the whole resource object carries the blind-reading sentinel string in all five fields, never 0 and never null. Row 8 prints "ok". Row 9 prints 7, which meets its Expect of 4 or more.
- Row 10: its witness digest sha256:cd14111973f0 is identical to the 2026-11-06 witness, whose hand reading was "summary: 2 corroborated, 0 disproved, 3 unchecked". It exits 0, which meets its Expect. No separate hand reading of row 10 was taken in this pass.

Risk-bearing values. The trigger fires on the path clause: every risk field reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. The enumeration covered the delivery's added lines in internal/deskkit/vitals.go, cmd/deskroster/roster.go, cmd/desksupervise/status.go, cmd/desksupervise/main.go and the status schema, plus where those literals live now (the file modes moved to rosterbeacon.go and rosterbeacon_unix.go after the delivery). The go.mod and go.sum change adds no literal of this kind. The schema has no numeric bound. Each literal was re-read at the cited line at d725ec02.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the brief's S-1 boundary (one path segment, no "/", no "..", non-empty). It is called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11, message at :462). Reversible.
- RISK-VALUE: DERIVED — validRosterSession adds rejections of <>:"|?*, a trailing "." or space, and control characters @ tools/desk/internal/deskkit/rosterbeacon.go:30-36, keeping the beacon name a single portable filename one layer below deskroster. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon via os.CreateTemp (0600) and atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only access is the brief's same-uid, same-host trust boundary written as a file mode. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to the blind-reading marker @ tools/desk/cmd/deskroster/roster.go:326, :342 and :360, and that marker's marshal string is set @ tools/desk/internal/deskkit/vitals.go:45. This is the sentinel Task 2 names and the three-state string the schema pins (rows 3, 4, 6). Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.
- Observation with no Verify row, unchanged from the 2026-10-30 pass, no effect on the verdict: the brief's 0-100 range for context_pct_used has no literal behind it. parseVitalNumericFloat @ tools/desk/cmd/deskroster/roster.go:338-352 has no range check and the schema has no bound. It was attached to medici-finance/assay#1922 in that pass; this pass did not read the forge.
- Routing: because the delivering diff touches a security path while the brief answers every risk question `no`, whether a model may sign this item off or it routes to the human gate is the desk's call.

**VERIFY: PASS** — all 11 rows pass in the installed statusgen v1.0.78 witness at d725ec020dd6, on the host, and `verifyrun --check` reads 11 of 11. The go.mod and go.sum change that woke this re-run leaves every row's result unchanged.

### Non-implementer verifier re-run (installed statusgen v1.0.78, host, fail-first, merged main 6a590685) — 2026-11-08 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 6a5906851eb0b9dbc640d15aa35f10b70f7bc7a8. A change to the item's inputs woke this re-run. d725ec02 (the previous pass) is an ancestor of 6a590685, and across that range of 47 commits `git diff --stat` is empty for all of tools/desk (go.mod and go.sum included) and for the status schema. The only change to the item's inputs is the brief's own 2026-11-08 Evidence landing (37 added lines). `deskdispatch --check-verifier` (v1.0.78) exited 0 with the binding below before any row ran. `deskpathguard rederive` reported 11 rows, 0 author-added, base 6a5906851eb0, so the table covers the whole row inventory. The delivery is medici-finance/assay#1350, merged as d8552d943f3c0a64d035abd6c80d9b53e93b8d27 with sole parent f4cb66a3444e9bc8519990847e3e634ecd446b6e, as recorded in the earlier passes from git.

Lane. No row is classed `check:ci`, so all 11 rows ran on the host in one write-mode `statusgen verifyrun --fail-first --base f4cb66a3444e9bc8519990847e3e634ecd446b6e` run of the installed v1.0.78, 2026-11-08T02:08:38Z to 02:08:53Z (UTC). It ran under the normal HOME with no forge access variable set; KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-trimpath, go1.27.3 darwin/arm64. The home was clean when the run started. The table below is verifyrun's own output.
Fail-first: verifyrun reported "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base". Every risk field reads `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag.

Verification-Attestation: medici-finance/assay#5746 run=046ab9be90f41e385fca1da7740f97960c38fca3c596c097a0f4e480035af56d source=6a5906851eb0b9dbc640d15aa35f10b70f7bc7a8 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness. `statusgen verifyrun --check` exits 0: "11 pass, 0 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit". Rows 3, 4 and 6 to 11 record the same output digests as the earlier 2026-11-08 witness at d725ec02. Rows 1 and 2 differ, which is expected because their `go test -v` output carries timings (row 2 here matches the 2026-11-06 witness). Row 5 also differs (sha256:0b66df97b2df here, sha256:f7822945e045 in both earlier witnesses) with no source change under tools/desk. The cause was not determined in this pass. The Go toolchain moved from go1.27.2 to go1.27.3 between the runs, and row 5 is the first row to build the desksupervise binary, so output from an uncached build is a likely candidate. Its exit code and its printed reading meet the Expect, so the row stands as a pass. Key output lines were read by hand afterwards in a clean scratch clone detached at 6a590685, outside the home (diagnostic only, no acceptance credit):
- Row 1: "--- PASS: TestMergeResourceVitalsPreservesAcks", "--- PASS: TestMergeResourceVitalsMalformedBeaconFailsClosed", then "ok" for the deskkit package. Rows 2, 3, 4, 7 and 11 each print their named "--- PASS:" line, each package then printing "ok". Row 5 prints "60 0 example-model"; its full resource object is tokens 12345, context_pct_used 60, session_age_seconds 900, subagents_spawned 0, model example-model. On row 6's no-beacon fixture, the whole resource object carries the blind-reading sentinel string in all five fields, never 0 and never null. Row 8 prints "ok". Row 9 prints 7, which meets its Expect of 4 or more.
- Row 10 exits 0 with "summary: 2 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing". The roster.go and vitals.go routes are CORROBORATED. The schema, status.go and console entries are UNCHECKED as "unchanged since the merge-base", because those consumers lines predate the pinned base. No DISPROVED line appears, so the row meets its Expect as written. The delivery's own diff (f4cb66a3..d8552d94) changes the schema and status.go, so those two entries agree with the delivered change by reading, as in the earlier passes.

Risk-bearing values. The trigger fires on the path clause: every risk field reads `no`, including `irreversible: no`, but the delivering diff adds a file under the tools/desk deskkit security path. The enumeration covered the delivery's added lines in internal/deskkit/vitals.go, cmd/deskroster/roster.go, cmd/desksupervise/status.go, cmd/desksupervise/main.go and the status schema, plus where those literals live now (rosterbeacon.go and rosterbeacon_unix.go). Nothing under tools/desk changed since the previous pass, and each literal was re-read at the cited line at 6a590685. The schema has no numeric bound.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the brief's S-1 boundary (one path segment, no "/", no "..", non-empty). It is called at cmd/deskroster/roster.go:460, which refuses with exit 5 (row 11, message at :462). Reversible.
- RISK-VALUE: DERIVED — validRosterSession adds rejections of <>:"|?*, a trailing "." or space, and control characters @ tools/desk/internal/deskkit/rosterbeacon.go:30-36, keeping the beacon name a single portable filename one layer below deskroster. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon via os.CreateTemp (0600) and atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only access is the brief's same-uid, same-host trust boundary written as a file mode. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to the blind-reading marker @ tools/desk/cmd/deskroster/roster.go:326, :342 and :360, and that marker's marshal string is set @ tools/desk/internal/deskkit/vitals.go:45. This is the sentinel Task 2 names and the three-state string the schema pins (rows 3, 4, 6). Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.
- Observation with no Verify row, unchanged from the 2026-10-30 pass, no effect on the verdict: the brief's 0-100 range for context_pct_used has no literal behind it. parseVitalNumericFloat @ tools/desk/cmd/deskroster/roster.go:338-352 has no range check and the schema has no bound. It was attached to medici-finance/assay#1922 in that pass; this pass did not read the forge.
- Routing: because the delivering diff touches a security path while the brief answers every risk question `no`, whether a model may sign this item off or it routes to the human gate is the desk's call.

**VERIFY: PASS** — all 11 rows pass in the installed statusgen v1.0.78 witness at 6a5906851eb0, on the host, and `verifyrun --check` reads 11 of 11. Row 9 prints 7 against its Expect of 4 or more, and row 10 exits 0 with 0 disproved.

### Non-implementer verifier re-run (installed statusgen v1.0.85, host, fail-first, merged main d3d28ba9) — 2026-11-15 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main d3d28ba9e1f067043edd8f8ece5362bca6020ad5. This is a fresh re-verify at current source and reuses no earlier witness. `deskdispatch --check-verifier` (v1.0.85) exited 0 before any row, with the binding carried in the Verification-Attestation line below.

Prior runs, each resolved from the forge or git on 2026-11-15:
- The last landed witness is the section above at merged main 6a5906851eb0. Commit 6f25cf21 added it and 53be9e3f corrected one sentence; both reached main through medici-finance/assay#5751, MERGED 2026-11-08T03:26:36Z, whose body names 6a5906851eb0.
- medici-finance/assay#5960 is CLOSED unmerged (merged_at null). Its body names merged main 612750a12406, so it carried a different run from the 2026-11-08 one, and its rows never landed.
- medici-finance/assay#6549 is OPEN and unmerged. It carries a v1.0.84 run at merged main 096b1313e3cb, and this run supersedes it.
- The latest outcome record for this brief on main, 13-20261030T234233Z-a0ef21dc0019.json, reads `blocked` (kind check-definition, medici-finance/assay#1922) at source 4fe70c513eb2, with row 9 fail and row 10 could-not-run. The 2026-11-06 and 2026-11-08 passes landed Evidence only, so no later record exists.

Inputs changed since the last landed witness. 6a5906851eb0 is an ancestor of d3d28ba9e1f0, 1513 commits back. `git diff --stat 6a5906851eb0 d3d28ba9e1f0`, restricted to the declared inputs (the brief, the status schema, tools/desk/README.md, cmd/deskroster/sets.go, cmd/desksupervise/status.go, cmd/desksupervise/testdata/, internal/deskkit/vitals.go and vitals_test.go), lists two files: the brief (+37/-0, the 2026-11-08 Evidence landing) and tools/desk/README.md (+125/-23). No README hunk touches its deskroster vitals-flags note. Outside the declared list, on the code these rows exercise, the same range adds tools/desk/internal/deskkit/session.go (new, +31) and changes cmd/deskroster/roster.go (+7/-12) so that an explicit --session wins over $DESK_SESSION and $CLAUDE_SESSION_ID. It also changes cmd/deskroster main.go, width.go, roster_test.go and vitals_test.go, cmd/desksupervise claimitem.go and workpayload_test.go, and go.mod (toolchain go1.27.4, a loopadmin module). That second list is partial: it covers only cmd/deskroster, cmd/desksupervise, session.go, rosterbeacon and go.mod, and the range changes 733 files under tools/desk. None of those paths, and none of the declared inputs, changed between d3d28ba9 and main at landing (9b401b38, 17 commits later).

Lane. No row is classed `check:ci`, so all 11 rows ran on the host in one write-mode `statusgen verifyrun --fail-first` run of the installed v1.0.85, 2026-11-15T22:08:38Z to 22:08:50Z (UTC), go1.27.4 darwin/arm64, GOFLAGS=-trimpath, KUBECONFIG=/dev/null. The home was clean when the run started. Every Go row runs one named test, so neither the TestDecisionChild PATH fault (medici-finance/assay#6279) nor the whole-module global-git-config fault (medici-finance/assay#6389) can reach it. The table below is verifyrun's own output.
Fail-first: verifyrun reported "--fail-first: no risk-bearing row in this table; every row is recorded not-selected at base". Every risk field reads `no`, and no row carries a risk-bearing, live, mutating or end-to-end tag.

Verification-Attestation: medici-finance/assay#6559 run=8dcc5ba3e74348aecac4130f80d182a7a022e1f9661946e206f6b63bce2f39b1 source=d3d28ba9e1f067043edd8f8ece5362bca6020ad5 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness. `statusgen verifyrun --check` exits 0: "11 pass, 0 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit". To check each Expect against real output, a supplemental read-out re-ran every row command from the home with output kept outside it, 2026-11-15T22:09:06Z to 22:09:15Z, same runner. It earns no acceptance credit.
- Row 1 prints "--- PASS: TestMergeResourceVitalsPreservesAcks", "--- PASS: TestMergeResourceVitalsMalformedBeaconFailsClosed", then "ok" for the deskkit package. Rows 2, 3, 4, 7 and 11 each print their named "--- PASS:" line. Row 5 prints "60 0 example-model". Row 6 prints the blind-reading sentinel string, never 0 and never null. Row 8 prints "ok". Row 9 prints 7, which meets its Expect of 4 or more.
- Row 10 exits 0 with "summary: 2 corroborated, 0 disproved, 3 unchecked, 0 brief(s) claiming nothing". The roster.go and vitals.go routes are CORROBORATED. The schema, status.go and console entries are UNCHECKED as unchanged since the merge-base. No DISPROVED line appears, so the row meets its Expect as written.

Risk-bearing values. The trigger fires on the path clause. Every risk field reads `no`, but the delivering diff (medici-finance/assay#1350, merge d8552d943f3c) adds files under the tools/desk deskkit security path. The enumeration covered the delivery's literals in internal/deskkit/vitals.go, cmd/deskroster/roster.go, cmd/desksupervise/status.go and the status schema, plus where they live now (rosterbeacon.go, rosterbeacon_unix.go) and the new session order in session.go. Each literal was re-read at its cited line at d3d28ba9.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the S-1 boundary (one path segment, no "/", no "..", non-empty). It is called at cmd/deskroster/roster.go:455, which refuses with exit 5 (row 11). Reversible.
- RISK-VALUE: DERIVED — validRosterSession adds rejections of <>:"|?*, a trailing "." or space, and characters below 32 @ tools/desk/internal/deskkit/rosterbeacon.go:30-36, so the beacon name stays a single portable filename. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon through os.CreateTemp (0600) and atomic replace @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only modes are the brief's same-uid, same-host trust boundary. Reversible.
- RISK-VALUE: DERIVED — the sentinel "unknown" maps to the blind-reading marker @ tools/desk/cmd/deskroster/roster.go:321, :337 and :355, and the marker's marshal string is set @ tools/desk/internal/deskkit/vitals.go:45. This is the sentinel Task 2 names and the three-state string the schema pins (rows 3, 4, 6). Reversible.
- RISK-VALUE: DERIVED — session precedence: explicit flag, then $DESK_SESSION, then $CLAUDE_SESSION_ID @ tools/desk/internal/deskkit/session.go:23-31 (new since 6a590685; roster.go:106 delegates to it). Inside the brief's trust boundary, the caller's explicit name is the most specific statement of which beacon to write. The S-1 check at roster.go:455 still runs on the resolved name whatever its source, so the new order adds no path that check does not see. Reversible.
- Ranked last as reversible operational knobs: rosterBeaconLockWait = 10 * time.Second @ tools/desk/internal/deskkit/rosterbeacon.go:26, and the lock poll 10 * time.Millisecond @ tools/desk/internal/deskkit/rosterbeacon.go:160.
- Observation with no Verify row and no effect on the verdict: the brief's 0-100 range for context_pct_used still has no literal behind it. parseVitalNumericFloat @ tools/desk/cmd/deskroster/roster.go:333-347 has no range check, and the schema sets no bound. It was attached to medici-finance/assay#1922 in the 2026-10-30 pass, and this pass did not re-read that issue.
- Routing: because the delivering diff touches a security path while the brief answers every risk question `no`, whether a model may sign this item off or it routes to the human gate is the desk's call. The brief stays `implemented`.

**VERIFY: PASS** — all 11 rows pass in the installed statusgen v1.0.85 witness at d3d28ba9e1f0, on the host, and `verifyrun --check` reads 11 of 11. Row 9 prints 7 against its Expect of 4 or more, and row 10 exits 0 with 0 disproved.
### Verify run — 2026-11-16 (dispatched non-implementer verifier, merged main 0240956217eb)

Witness: statusgen verifyrun v1.0.85, host darwin-arm64. All 11 rows are class check (no check:ci row, so the container bracket does not apply). No row is risk-bearing (brief risk all no, no row tag), so there is no --fail-first base run. The table below is the verifyrun output verbatim.

Verification-Attestation: medici-finance/assay#6650 run=ec079fcc10f91da7b2bd2e9635930cb6128d80ba29177d01d8e8dc25260a0b58 source=0240956217eb1a624609e37d675d2beaf443dfe9 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Key observed output against each Expect cell (supplemental host observation of the same commands at the same commit; no acceptance credit; the witness above is the record):


Risk-bearing value. The trigger did not fire: risk metadata is present and all no, irreversible is no, and the delivered paths sit under tools/desk and schemas, outside the configured risk-path triggers. Enumeration covered the delivered vitals writer, the deskroster vitals flags and session-name check, and the schema resource block:

- RISK-VALUE: DERIVED — could-not-check sentinel = "could-not-check" @ tools/desk/internal/deskkit/vitals.go:45 — the three-state rule's blind-reading marker, identical to the schema's const alternative on every resource field; a distinct string cannot be confused with a measured 0 (row 6 observes it).
- RISK-VALUE: DERIVED — flag sentinel = "unknown" @ tools/desk/cmd/deskroster/roster.go:321 — the value brief Task 2 names; non-numeric, so it cannot collide with a measured 0; it maps to could-not-check, never 0.
- RISK-VALUE: DERIVED — session segment refusal = ".." @ tools/desk/internal/deskkit/vitals.go:88 — brief S-1 requires refusing empty, slash and .. names before the beacon-path join; the guard also refuses backslash and any embedded "..", which is stricter than specified and reversible.

All three are reversible by an edit and a redeploy.

**VERIFY: PASS** — 11/11 rows witnessed pass exit=0 at 0240956217eb; every row ran.
### Non-implementer verifier re-run (installed statusgen v1.0.87, host, merged main 62a6169d) — VERIFY: BLOCKED — 2026-11-19 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 62a6169dc364b3d2968b0ab3144c70eac9743778. `deskdispatch --check-verifier` (v1.0.87) exited 0 before any row; its binding is the Verification-Attestation line below.

Inputs changed since the last landed witness (merged main 0240956217eb, the section above). 0240956217eb is an ancestor of 62a6169dc364, 932 commits back. Restricted to the declared inputs plus the session and beacon files the earlier passes enumerated, the diff lists the brief (+44, the 2026-11-16 Evidence landing), tools/desk/README.md, tools/desk/cmd/deskroster/roster.go and a new tools/desk/cmd/deskroster/forge_test.go. The roster.go change rewrites the `list` and `mine` beacon-repo resolution (legacy short-name aliases). It does not touch the vitals flags, the "unknown" sentinel handling or the session-segment refusal. Nothing under cmd/desksupervise, internal/deskkit/vitals.go or the status schema changed.

Lane. No row is classed `check:ci`, so all 11 rows ran on the host in one write-mode `statusgen verifyrun` run of the installed v1.0.87, 2026-11-19T00:55:04Z to 00:55:28Z (UTC), go1.27.4 darwin/arm64, KUBECONFIG=/dev/null. The home was clean when the run started. Every risk field reads `no` and no row carries a risk-bearing, live, mutating or end-to-end tag, so there is no fail-first base run. The table below is verifyrun's own output.

Verification-Attestation: medici-finance/assay#7100 run=690be19a86e926aa8bde5fe1a7063e4a6c27f9036553a7221e3184ba203f9cbf source=62a6169dc364b3d2968b0ab3144c70eac9743778 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness. `statusgen verifyrun --check` exits 1: "9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit". Rows 2, 3, 4, 7, 8, 9, 10 and 11 carry the same output digests as the 2026-11-16 passing witness at 0240956217eb.

Why rows 5 and 6 exit 1. Since v1.0.87 an admitted run gives each row a fresh, empty HOME and TMPDIR and drops every ASSAY_* variable (commits e16dec1890 and 90e99f8c7c, "each admitted row gets its own HOME and TMPDIR"). Rows 5 and 6 build desksupervise from source and run `desksupervise status`, a desk tool that reads its roster only from the config home. In the row's empty HOME there is none, so the tool refuses and prints nothing on stdout. The python3 reader then raises JSONDecodeError and, under the row shell's pipefail, the row exits 1. A supplemental reproduction (no acceptance credit), 2026-11-19 by the same runner, ran the row 5 and row 6 commands under bash -o pipefail with a fresh empty HOME and TMPDIR and with the ASSAY_*, GH_*, GIT_* and XDG_CONFIG_HOME variables removed. desksupervise exited 6 with "assay-config: REFUSED — no roster configured: <row HOME>/.config/assay/roster.env does not exist" and "could-not-check: assay/desk-tools inactive — assay.roster.trust unset or malformed", stdout was 0 bytes, python3 raised "json.decoder.JSONDecodeError: Expecting value: line 1 column 1 (char 0)", and the commands exited 1, the same as the witness. A second supplemental read-out (no acceptance credit), 2026-11-19T00:57:56Z to 00:57:58Z, same runner, ran the same two commands under bash -o pipefail in the operator's own environment, with its roster: row 5 printed "60 0 example-model" and row 6 printed "could-not-check", both exit 0, which is what each Expect cell asks for.

So the failure comes from the runner environment, not from the delivered code. Nothing under cmd/desksupervise, internal/deskkit/vitals.go or the schema changed since the passing witness. What changed is the installed verifyrun. The roster copy that statusgen gained on 2026-11-18 (commit 337e8e1b65, for medici-finance/assay#6904, first tagged v1.0.88) reaches only container-netns rows that run under a roster receipt. The installed v1.0.87 has no --roster-copy flag, and a host admitted row gets no roster on any version on main. So no sanctioned lane gives rows 5 and 6 the roster that the delivered tool needs before it will produce a reading. Rows 5 and 6 are therefore uncovered obligations, with blocker kind environment. The route is either a verifyrun change that gives host admitted rows a read-only roster (the counterpart of the #6904 container copy) or a reviewed check-definition repair that gives these two rows a fixture roster without an ASSAY_* variable. Either one needs a fresh dispatch afterwards.

Risk-bearing values. Every risk field reads `no`. Earlier passes disagreed on whether the path clause fires for tools/desk/internal/deskkit, so this pass enumerates anyway. It covers the delivered literals in internal/deskkit/vitals.go, cmd/deskroster/roster.go, internal/deskkit/rosterbeacon.go and rosterbeacon_unix.go, each re-read at 62a6169dc364.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the S-1 boundary (one path segment, no "/", no "..", non-empty). The call is at tools/desk/cmd/deskroster/roster.go:444, which refuses with exit 5 (row 11). Reversible.
- RISK-VALUE: DERIVED — the blind-reading marker "could-not-check" @ tools/desk/internal/deskkit/vitals.go:45, and the flag sentinel "unknown" maps to it @ tools/desk/cmd/deskroster/roster.go:310, :326 and :344. That is the sentinel Task 2 names. It is non-numeric, so it cannot collide with a measured 0. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon written through os.CreateTemp (0600) @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only modes match the brief's same-uid, same-host trust boundary. Reversible.
- The brief's 0-100 range for context_pct_used still has no literal behind it (no range check on the parsed flag, no schema bound), as the 2026-11-15 pass noted against medici-finance/assay#1922. It has no Verify row and does not change this verdict.

**VERIFY: BLOCKED** — rows 1-4 and 7-11 pass in the installed statusgen v1.0.87 host witness at 62a6169dc364. Rows 5 and 6 record exit 1 because the v1.0.87 admitted-row HOME carries no roster, so desksupervise refuses (exit 6, empty stdout). No acceptance obligation failed on the delivered code, and with no sanctioned roster lane for host rows those two obligations stay uncovered.

### Non-implementer verifier re-run (installed statusgen v1.0.92, host, merged main 034614a8) — VERIFY: BLOCKED — 2026-11-24 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 034614a8c462b094fa7ec9396c4d70f6e6595a80. `deskdispatch --check-verifier` (v1.0.92) exited 0 before any row; its binding is the Verification-Attestation line below.

Inputs changed since the last landed witness (merged main 62a6169dc364, the section above). 62a6169dc364 is an ancestor of 034614a8c462, 951 commits back. Restricted to the declared inputs (the vitals writer and its tests, the deskroster sets and roster sources, the desksupervise status renderer and its testdata, the status schema and the tools/desk README), only tools/desk/README.md changed. Nothing under cmd/desksupervise/status.go, cmd/desksupervise/testdata, internal/deskkit/vitals.go or the status schema changed. Release v1.0.91 (commit b28cfb487f) added a host roster for the pinned rule-51 companion only; its own comment says authored host rows keep an empty HOME.

Lane. No row is classed `check:ci`, so all 11 rows ran on the host in one write-mode `statusgen verifyrun` run of the installed v1.0.92, 2026-11-24T17:13:45Z to 17:14:04Z (UTC), go1.27.4 darwin/arm64, KUBECONFIG=/dev/null, with the verifier Git environment declared in the assignment. The home was clean when the run started. Every risk field reads `no` and no row carries a risk-bearing, live, mutating or end-to-end tag, so there is no fail-first base run. The table below is verifyrun's own output.

Verification-Attestation: medici-finance/assay#7571 run=b9bf124f1c1fbf4bb28c0fac40764219908b659897f6497f9f817d56f04d1a98 source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Reading the witness. `statusgen verifyrun --check` exits 1: "9 pass, 2 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit". Rows 2, 3, 7, 8, 9, 10 and 11 carry the same output digests as earlier passing witnesses (rows 2 and 3 match the 2026-11-16 witness at 0240956217eb; rows 7 to 11 match the 2026-11-19 witness at 62a6169dc364). Rows 1 and 4 pass with new digests, which is expected for verbose go test output that carries timings.

Why rows 5 and 6 exit 1. The cause is the one the 2026-11-19 pass recorded under medici-finance/assay#7103, and v1.0.92 has not changed it. Each admitted host row gets a fresh, empty HOME and TMPDIR with no ASSAY_* variables. Rows 5 and 6 build desksupervise from source and run `desksupervise status`, which reads its roster only from the config home, so it refuses and prints nothing on stdout. The python3 reader then raises JSONDecodeError, and under the row shell's pipefail the row exits 1.

Supplemental observations (no acceptance credit), 2026-11-24, same runner, same commit:
- Empty-HOME reproduction, 17:14:13Z. The row 5 and row 6 commands ran under bash -o pipefail with a fresh empty HOME and TMPDIR and a cleared environment (env -i, PATH and the Go cache variables kept). desksupervise printed "assay-config: REFUSED — no roster configured: <probe HOME>/.config/assay/roster.env does not exist" and "could-not-check: assay/desk-tools inactive — assay.roster.trust unset or malformed". python3 raised "json.decoder.JSONDecodeError: Expecting value: line 1 column 1 (char 0)", and both commands exited 1, the same as the witness.
- Operator-environment read-out, 17:14:19Z to 17:14:21Z. The same two commands ran under bash -o pipefail in the operator's own environment, with its roster. Row 5 printed "60 0 example-model" and row 6 printed "could-not-check", both exit 0, which is what each Expect cell asks for.
- Container lane, tried and set aside. Before the host run, rows 5 and 6 ran in a closed container-netns admission bracket: open 17:11:51Z with --module-cache and --roster-copy, the verify-runner v1.0.92 image sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380 (linux/arm64, --network none, home mounted read-only), rows 17:12:11Z to 17:12:28Z, close 17:13:39Z, and --bracket-digest verdict=match. Both rows recorded fail exit=1 sandbox=container-netns. A probe in the same image with the roster copy installed in HOME showed the build succeeds, but desksupervise exits 6 with "could-not-check: verb activation cannot be determined — the working tree's .git is not a usable repository: gitcore: toplevel <home>/tools/desk: gitdir target is not a repository". The linked worktree's git directory is not mounted in the container, so these rows need the host lane. That witness is kept outside the home and is not part of this landing. The host table above supersedes it for rows 5 and 6.

So rows 5 and 6 cannot pass in either sanctioned lane at this commit. The host lane gives the rows no roster, and the container lane gives them a roster but no repository. The delivered code is unchanged from the 2026-11-16 passing witness, and the operator read-out still meets both Expect cells. Rows 5 and 6 therefore remain uncovered obligations, blocker kind environment, medici-finance/assay#7103. One of two changes would clear them: a verifyrun change that gives authored host rows a read-only roster (the host counterpart of the medici-finance/assay#6904 container copy), or a reviewed check-definition repair that lets these two rows run without the config-home roster. Either one needs a fresh dispatch afterwards.

Risk-bearing values. Every risk field reads `no`. Earlier passes disagreed on whether the path clause fires for tools/desk/internal/deskkit, so this pass enumerates anyway. It covers the delivered literals in internal/deskkit/vitals.go and cmd/deskroster/roster.go, re-read at 034614a8c462. internal/deskkit/rosterbeacon.go and rosterbeacon_unix.go have no change since 62a6169dc364.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the S-1 boundary (one path segment, no "/", no "..", non-empty). The call is at tools/desk/cmd/deskroster/roster.go:444, which refuses with exit 5 (row 11). Reversible.
- RISK-VALUE: DERIVED — the blind-reading marker "could-not-check" @ tools/desk/internal/deskkit/vitals.go:45, and the flag sentinel "unknown" maps to it @ tools/desk/cmd/deskroster/roster.go:310, :326 and :344. That is the sentinel Task 2 names. It is non-numeric, so it cannot collide with a measured 0. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon written through os.CreateTemp (0600) @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only modes match the brief's same-uid, same-host trust boundary. Reversible.
- The brief's 0-100 range for context_pct_used still has no literal behind it (no range check on the parsed flag, no schema bound), as earlier passes noted against medici-finance/assay#1922. It has no Verify row and does not change this verdict.

**VERIFY: BLOCKED** — rows 1-4 and 7-11 pass in the installed statusgen v1.0.92 host witness at 034614a8c462. Rows 5 and 6 record exit 1 because the admitted-row HOME carries no roster, so desksupervise refuses (empty stdout). No acceptance obligation failed on the delivered code. With no sanctioned lane that gives these two rows both a roster and a repository, those two obligations stay uncovered.

### Non-implementer verifier re-run (installed statusgen v1.0.97, container bracket + host row, merged main 8d4c6d50) — VERIFY: BLOCKED — 2026-12-03 claude-opus-5-5-verifier

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb. `deskdispatch --check-verifier` (v1.0.97) exited 0 before any row ran, and both bracket steps re-ran it; its binding is the Verification-Attestation line below.

Inputs changed since the last landed witness (merged main 034614a8c462). Restricted to the declared inputs, only tools/desk/README.md and cmd/desksupervise/status.go changed. The status.go change (df3010013e, #7921) touches only the live-mode repo set when --repo is absent; the fixture path rows 5 and 6 drive is unchanged. medici-finance/assay#7103 (admitted host rows get an empty HOME) was OPEN when read from the forge on 2026-12-03.

Lane. No row is classed `check:ci`. Rows 1-9 and 11 ran in one closed container-netns admission bracket: open on the host 14:24:01Z with --module-cache and --roster-copy, the verify-runner v1.0.97 image (linux/arm64 manifest, --network none, --read-only, home mounted read-only), close 14:26:15Z, and `--bracket-digest` reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. Row 10 needs the repository's git history, which the container does not mount, so it ran on the host in one `statusgen verifyrun --rows 10` run of the installed v1.0.97, 14:26:26Z to 14:26:31Z (UTC), go1.27.4 darwin/arm64. The two selections are disjoint and together cover all 11 rows. KUBECONFIG=/dev/null and the verifier Git environment declared in the assignment applied to every step; the home was clean before and after. Every risk field reads `no` and no row carries a risk-bearing, live, mutating or end-to-end tag, so there is no fail-first base run. The two tables below are verifyrun's own output.

Tree-Digest: sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6
Container-Image: sha256:4fb5caeee10f1c289d315dffd3b2e0fb62b169c25439ac4b614418a5d547a42b
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8247 run=8c8a17b149392a5c4b608c47641b7158cb8afd937276578a03913c64aa6803a4 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8c8a17b149392a5c4b608c47641b7158cb8afd937276578a03913c64aa6803a4 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb tree=sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6 witness=sha256:9535e905a036a8364fcd061270272d223c359849470c88c486e38ebc8122b4f4 opened=2026-12-03T14:24:01Z closed=2026-12-03T14:26:15Z before=receipt after=check-verifier

Verification-Attestation: medici-finance/assay#8247 run=8c8a17b149392a5c4b608c47641b7158cb8afd937276578a03913c64aa6803a4 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong

Why rows 5 and 6 exit 1. In the container both rows build desksupervise and run `desksupervise status`, which checks verb activation first. The home is a linked worktree whose git directory is not mounted in the container, so desksupervise prints "could-not-check: verb activation cannot be determined — the working tree's .git is not a usable repository: gitcore: toplevel /work/tools/desk: gitdir target is not a repository" and exits 6 with empty stdout. The python3 reader then raises JSONDecodeError and the row exits 1 under pipefail. On the host the admitted row HOME is empty, so desksupervise refuses for want of a roster (medici-finance/assay#7103). This is the same environment cause the 2026-11-24 pass recorded.

Supplemental observations (no acceptance credit), 2026-12-03, same runner, same commit:
- Container probe, same image and mounts, with the roster copy installed in a fresh HOME: the row 5 command printed the verb-activation line quoted above and desksupervise exited 6.
- Empty-HOME host probe, before the bracket opened: the row 5 command under a cleared environment and an empty HOME printed "assay-config: REFUSED — no roster configured" and "could-not-check: assay/desk-tools inactive — assay.roster.trust unset or malformed", exit 6.
- Operator-environment read-out, 14:27:07Z: the row 5 and row 6 commands under bash -o pipefail in the operator's own environment, with its roster, printed "60 0 example-model" and "could-not-check", both exit 0, which is what each Expect cell asks for.
- Row 10 by hand: exit 0, "summary: 2 corroborated, 0 disproved, 3 unchecked"; DISPROVED does not appear in the output.

Risk-bearing values. Every risk field reads `no`; this pass enumerates anyway over the delivered literals in internal/deskkit/vitals.go, cmd/deskroster/roster.go and internal/deskkit/rosterbeacon.go plus rosterbeacon_unix.go, re-read at 8d4c6d5088dd.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the S-1 boundary (one path segment, no "/", no "..", non-empty). The call is at tools/desk/cmd/deskroster/roster.go:444, which refuses with exit 5 (row 11). Reversible.
- RISK-VALUE: DERIVED — the blind-reading marker "could-not-check" @ tools/desk/internal/deskkit/vitals.go:45, and the flag sentinel "unknown" maps to it @ tools/desk/cmd/deskroster/roster.go:310, :326 and :344. That is the sentinel Task 2 names. It is non-numeric, so it cannot collide with a measured 0. Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon written through os.CreateTemp (0600) @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only modes match the brief's same-uid, same-host trust boundary. Reversible.
- The brief's 0-100 range for context_pct_used still has no literal behind it (no range check on the parsed flag, no schema minimum or maximum), as earlier passes noted. It has no Verify row and does not change this verdict.

**VERIFY: BLOCKED** — rows 1-4, 7-9 and 11 pass in the closed container-netns bracket and row 10 passes in the host witness, both at 8d4c6d5088dd with the installed statusgen v1.0.97 (9 of 11). Rows 5 and 6 record exit 1 in the container because the linked worktree's git directory is not mounted, and they would fail on the host because the admitted row HOME has no roster (medici-finance/assay#7103, OPEN). No acceptance obligation failed on the delivered code; those two obligations stay uncovered until a lane gives these rows both a roster and a usable repository, or a reviewed check-definition repair lands.

Tree-Digest: sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9221 run=ab962063fc728c4dcf68da5c6a3fd57f2aad9f687874df9550deedc73d80b7a7 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe brief=docs/streams/desk-supervision/brief-13-worker-operations-vitals.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ab962063fc728c4dcf68da5c6a3fd57f2aad9f687874df9550deedc73d80b7a7 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe tree=sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af witness=sha256:5936bd5c4e1dcf398ed6e1421acf4fd2de5529f51afc879785705af2e2b897f1 opened=2026-12-18T18:41:20Z closed=2026-12-18T18:53:02Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Runner is not the implementer: assay-verifier-app[bot] (claude-opus-5-5 verifier, strong tier), verify-desk dispatch, against merged main 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe. `deskdispatch --check-verifier` (v1.0.104) exited 0 before any row ran, and both bracket steps re-ran it; its binding is the Verification-Attestation line above (medici-finance/assay#9221).

Lane. No row is classed `check:ci`. All 11 rows ran in one closed container-netns admission bracket with the installed statusgen v1.0.104. The host open step (18:41:20Z) took a new module cache, a roster copy and a git-history export of the admitted source. The container run (18:50:39Z to 18:52:11Z) used the pinned verify-runner image by digest with --pull never, --network none and --read-only, every flag the open step printed (module cache, roster copy and git history mounted read-only, GOPROXY=off, GOTOOLCHAIN=local, --user of the host user), the home mounted read-only, and an exec tmpfs scratch mount holding HOME and GOCACHE (medici-finance/assay#8422). The host close step ran at 18:53:02Z, and `--bracket-digest` on the closed witness reports verdict=match with span-lines=tree-digest:1,container-image:1,attestation:1. KUBECONFIG=/dev/null and the declared verifier Git environment applied to the host steps; the home was clean before and after. Every risk field reads `no`, irreversible is no, and verifyrun marked no row risk-bearing, so there is no fail-first base run. The table above is verifyrun's own output.

This is the first pass that covers rows 5 and 6 in an admitted witness since the 2026-11-16 host pass. The 2026-12-03 pass recorded them exit 1 because the container had no git directory for the linked worktree and the host row HOME had no roster. This bracket supplied both through the sanctioned open-step flags (--git-history and --roster-copy), so desksupervise passed verb activation and both rows printed what their Expect cells ask for. Row 10 also ran inside the bracket this time, against the exported history, rather than in a separate host witness.

Inputs changed since the last landed witness (merged main 8d4c6d5088dd, an ancestor of this source). Restricted to the declared inputs and the beacon and session files earlier passes enumerated, the diff touches the brief (the 2026-12-03 Evidence), tools/desk/README.md, cmd/deskroster (roster.go, forge.go, width.go and their tests) and cmd/desksupervise (actions.go and a new timeout_test.go). The roster.go change makes the open-change list report truncation and escapes PR titles; forge.go and width.go are of the same kind; actions.go changes the reclaim and blocked-timeout paths. None touches internal/deskkit/vitals.go, the vitals flags, the "unknown" sentinel, the session-segment check, status.go or the status schema.

Attempts. One attempt, one table run, 18:50:39Z to 18:52:11Z, all 11 rows. Two earlier open-bracket steps in this dispatch ran no row. The first omitted --git-history and the second omitted --roster-copy, so both receipts were set aside before any container run.

Risk-bearing values. Every risk field reads `no`. This pass enumerates anyway over the delivered literals in internal/deskkit/vitals.go, cmd/deskroster/roster.go and internal/deskkit/rosterbeacon.go plus rosterbeacon_unix.go, re-read at 6c9b2bdfe7d7.
- RISK-VALUE: DERIVED — ValidSessionSegment rejects "" / "." / ".." / any "/" or "\" / any ".." substring @ tools/desk/internal/deskkit/vitals.go:87-95. These are exactly the names that would let a join under the roster directory collapse onto it or escape it, which is the S-1 boundary (one path segment, no "/", no "..", non-empty). The call is at tools/desk/cmd/deskroster/roster.go:456, which refuses with exit 5 (row 11). Reversible.
- RISK-VALUE: DERIVED — blind-reading marker = "could-not-check" @ tools/desk/internal/deskkit/vitals.go:45, and the flag sentinel "unknown" maps to it @ tools/desk/cmd/deskroster/roster.go:322, :338 and :356. That is the sentinel Task 2 names. It is non-numeric, so it cannot collide with a measured 0 (row 6 observes the marker for an absent beacon). Reversible.
- RISK-VALUE: DERIVED — roster dir 0o700 @ tools/desk/internal/deskkit/rosterbeacon.go:140, lock file 0600 @ tools/desk/internal/deskkit/rosterbeacon_unix.go:18, beacon written through os.CreateTemp (0600) @ tools/desk/internal/deskkit/rosterbeacon.go:200. Owner-only modes match the brief's same-uid, same-host trust boundary. Reversible.
- The brief's 0-100 range for context_pct_used still has no literal behind it (no range check on the parsed flag, no schema minimum or maximum), as earlier passes noted. It has no Verify row and does not change this verdict.

Closure. The closure gate does not allow advancement. `statusgen --root . --lint` (v1.0.104) names `Verify row 10 [consumer-delivery-range]` for this brief, and the verified outcome write refuses at the same rule. Row 10's command pins `--base` but no `--delivery`, so its pass is not admissible evidence for its obligation: consumer routing corroborated against the delivery. Uncovered, carried to the next run:

- Row 10 (`statusgen --root . --consumers --brief desk-supervision/13 --base f4cb66a3444e9bc8519990847e3e634ecd446b6e`): could-not-run as an admissible closure row, while the witness grade stays `pass exit=0`. Reason: the row has no immutable delivery pin. It can count once the row pins `--delivery d8552d943f3c0a64d035abd6c80d9b53e93b8d27` with its first-parent `--base`. That Verify-row amendment is a driver act, tracked on medici-finance/assay#9256. Once the Command changes, row 10 must run again before any PASS.

**VERIFY: BLOCKED** — rows 1-11 witnessed pass exit=0 sandbox=container-netns in one closed admission bracket at 6c9b2bdfe7d7 (bracket-digest verdict=match), but row 10 fails the closure lint's consumer-delivery-range rule, so its obligation is uncovered (medici-finance/assay#9256). No obligation was checked and failed.

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
