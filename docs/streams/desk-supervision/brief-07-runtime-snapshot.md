---
brief: assay:assay:desk-supervision:07
title: Runtime snapshot — `desksupervise status` for operators and the console
why: >-
  Desks expose nothing but filed issues. "What is running, how long has it been silent,
  which timer is closest to firing, which stops are armed" has no reader, so a stale board
  and a dead desk look the same as a quiet one. Symphony's runtime snapshot answers those
  questions per session as one structured record. The observer (brief 01) already holds
  that state each tick; rendering it as a table and a JSON document makes it the instrument
  the worker desk's suppressor sweep and the console read instead of guessing.
wave: 1
depends: ["desk-supervision/01"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-02 by desk-supervision authoring session
sources:
  - "OpenAI Symphony SPEC.md §13.3 (runtime snapshot / monitoring interface), §13.5 (session metrics and token accounting), §13.7 (optional HTTP server) — https://github.com/openai/symphony/blob/main/SPEC.md"
  - "tools/desk/cmd/opmetrics — the house's aggregates-only, three-state, could-not-check-never-zero collector; the snapshot follows the same discipline"
  - "plugins/assay/skills/worker-desk/SKILL.md §Sources of work row 9 — queue suppressors are read today by `git ls-remote origin 'refs/dispatch/*'` plus the claim helper's list/show verbs"
  - "docs/three-state-instrument-rule.md — the rule every instrument here follows"
  - "desk-supervision/02 — deferred the pr-review-desk and verify-desk cadence reads of armed stops to this brief; they land here"
  - "freshness-checked 2026-09-02 @ 30c9934"
consumers:
  - "tools/desk/cmd/desksupervise/main.go: fixed-here (`status` renders the observer's per-claim state)"
  - "schemas/desksupervise-status-v1.json: fixed-here (the JSON shape is a published schema so a console can consume it without reading Go)"
  - "plugins/assay/skills/worker-desk/SKILL.md §Sources of work row 9 and §HARD GATE: fixed-here (row 9's instrument becomes `desksupervise status`; the raw ls-remote stays as the fallback)"
  - "plugins/assay/skills/pr-review-desk/SKILL.md and verify-desk/SKILL.md: fixed-here (each cadence sweep gains the same one-line read, so all three windows see armed stops — closes the follow-up brief 02 deferred)"
  - "an operator console rendering the JSON: out-of-scope (a private consumer; the schema is the contract it reads)"
version: 2
id: d4b9a526-24ee-45f7-a449-ad3903bd0416
files:
    - tools/desk/cmd/desksupervise/main.go
    - tools/desk/cmd/desksupervise/status.go
    - schemas/desksupervise-status-v1.json
    - tools/desk/cmd/desksupervise/testdata/
    - plugins/assay/skills/worker-desk/SKILL.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - plugins/assay/skills/verify-desk/SKILL.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/desksupervise/ -run 'Status|Snapshot' -count=1
    expect:
      - {kind: stdout, op: contains, value: ok}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output contains `ok`
  - id: "2"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/desksupervise && ./desksupervise status --json --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/mixed.json --observations-fixture cmd/desksupervise/testdata/mixed-obs.json | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["schema"], len(d["claims"]), d["claims"][0]["tokens"])'
    expect:
      - {kind: lines, op: contains, value: desksupervise-status-v1 3 could-not-check}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output is `desksupervise-status-v1 3 could-not-check`
  - id: "3"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/desksupervise/ -run TestStatusJSONValidatesAgainstSchema -v -count=1
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestStatusJSONValidatesAgainstSchema \('}
      - {kind: exit, op: ==, value: '0'}
    text: 'exit 0; output contains `--- PASS: TestStatusJSONValidatesAgainstSchema`'
  - id: "4"
    class: host
    run: cd tools/desk && ./desksupervise status --now 2026-09-02T12:00:00Z --claims-fixture cmd/desksupervise/testdata/mixed.json --observations-fixture cmd/desksupervise/testdata/blind-obs.json; echo rc=$?
    text: output contains `blind_sources` or `BLIND`, contains `could-not-check`, does not contain ` 0s` as a remaining timer for the blind claim, and contains `rc=6`
  - id: "5"
    class: host
    run: |-
      T=$(mktemp -d) || exit 3
      trap 'rm -rf "$T"' 0
      r() { n=$1; shift; "$@" > "$T/o" 2>&1; echo "$n rc=$?"; sed "s/^/$n: /" "$T/o"; }
      cd tools/desk && GOWORK=off go build -o "$T/ds" ./cmd/desksupervise || exit 3
      F=cmd/desksupervise/testdata
      r status "$T/ds" status --stops --now 2026-09-02T12:00:00Z --claims-fixture "$F/mixed.json" --observations-fixture "$F/mixed-obs.json" --stops-fixture "$F/stops.json"
      sed -n 's/^\([^ ]*\)  \[.*/\1/p' "$T/o" | sort > "$T/got"
      jq -r 'keys[]' "$F/stops.json" | sort > "$T/want"
      test -s "$T/want" && diff "$T/want" "$T/got" && echo "the same keys"
      jq -r '.. | objects | .key? // empty' "$F/mixed.json" | sort -u | grep -vxFf "$T/want" > "$T/others"
      test -s "$T/others" && { grep -Ff "$T/others" "$T/o"; echo "other keys rc=$?"; }
    expect:
      - {kind: lines, op: contains, value: status rc=0}
      - {kind: lines, op: contains, value: the same keys}
      - {kind: lines, op: contains, value: other keys rc=1}
    text: output contains exactly the keys in `stops.json` and no other claim key
  - id: "6"
    class: host
    run: test -f schemas/desksupervise-status-v1.json && grep -c '"tokens"' schemas/desksupervise-status-v1.json
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    text: output is `1` or more
  - id: "7"
    class: host
    run: n=$(grep -l 'desksupervise status' plugins/assay/skills/worker-desk/SKILL.md plugins/assay/skills/review-desk/SKILL.md plugins/assay/skills/verify-desk/SKILL.md | wc -l); echo $n; test $n -eq 3
    expect:
      - {kind: lines, op: contains, value: "3"}
    text: output is `3`
  - id: "8"
    class: host
    run: statusgen --root . --consumers --brief desk-supervision/07 --delivery 18eb672dfd982832c0f432b97ad8b96921081ab8
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: exit, op: unknown, value: '2'}
      - {kind: lines, op: contains, value: 'summary: 4 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing'}
      - {kind: output, op: excludes, value: DISPROVED}
    text: 'exit 0; output does not contain `DISPROVED` (run on the implementing branch: corroborates the `consumers:` routing against the diff)'
    unmatched: [That an operator console that shows the JSON is rightly out of scope (reviewer).]
---

# Brief 07 — Runtime snapshot

## Context

files:
- `tools/desk/cmd/desksupervise/main.go` (planned) — `status [--json] [--stops] [--repo O/N]`.
- `tools/desk/cmd/desksupervise/status.go` (new) — the snapshot type, table renderer, JSON renderer.
- `schemas/desksupervise-status-v1.json` (new) — JSON schema (the `schemas/` directory already holds published schemas).
- `tools/desk/cmd/desksupervise/testdata/` — snapshot fixtures.
- **Skill bodies** `plugins/assay/skills/worker-desk/SKILL.md`, `plugins/assay/skills/pr-review-desk/SKILL.md`, `plugins/assay/skills/verify-desk/SKILL.md` — the three cadence sections (one line each).

facts:
- Per in-flight claim the snapshot carries: `key`, `repo`, `item`, `state`
  (`claimed|dispatched`), `holder`, `claimed_at`, `dispatched_at`, `last_observed_at`,
  `observed_via`, `liveness` (`ALIVE|NEVER-STARTED|HEARTBEAT-EXPIRED|OVER-WALL-CAP|
  COULD-NOT-CHECK`), `timers` (`schedule_to_start_remaining`, `heartbeat_remaining`,
  `wall_cap_remaining`, each a duration or `n/a`), `stop` (`armed_at`, `reason`, or null),
  `tokens` (`could-not-check` — see next fact).
- **Token accounting is could-not-check by design** at this layer: a dispatched worker's
  usage is held by the harness, not by desk tools, and no read path exists. The field is
  present so a future harness binding can fill it; it is never rendered as zero. The
  three-state rule applies to every field: an unreadable source renders
  `could-not-check`, never a default.
- Aggregates: counts per liveness class, per state, armed stops, and `blind_sources`
  (the list of probe sources that could not be read this tick).
- `--json` output validates against the schema; the table is for humans and is not a
  contract.
- No HTTP server (Symphony §13.7 is optional and this house's service layer is elsewhere);
  `run --interval` may additionally write the JSON to `<StateDir>/supervise/status.json`
  atomically each tick for a local reader.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. `status.go`: build the snapshot from one observer evaluation (reuse `tick`'s
   classification without acting); table + JSON renderers; `--stops` filters to armed stops.
2. Schema file; a test validates the fixture output against it.
3. `run --interval` writes `status.json` atomically (temp + rename) each tick.
4. Skill edits: worker-desk row 9 instrument; pr-review-desk and verify-desk cadence
   lines; capability vocabulary only.

## Verify (executable — no prose-only DoD items)

Pre-mortem → detection: "tokens render as 0 and someone reads it as free" → row 2; "a blind
tick prints a clean-looking table with exit 0" → row 4; "the JSON drifts from the schema
the console reads" → row 3; "only the worker desk reads stops" → row 7.

## Evidence
### Non-implementer verifier run — VERIFY: PASS (8/8 rows) — 2026-09-06 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `5d20ff9`
Runner ≠ implementer. Isolated worktree off origin/main. Offline (`KUBECONFIG=/dev/null`, `GOWORK=off`); desk rows module-scoped from `tools/desk`. `gate: model`, all risk `no`, `irreversible: no`. Impl commit `cb920f2`.


`RISK-VALUE: DERIVED — statusSchemaID = "desksupervise-status-v1" @ tools/desk/cmd/desksupervise/status.go:40 — equals the published schema's own const (schemas/desksupervise-status-v1.json:17) and the deliverable filename; row 2 asserted the emitted JSON schema field equals it, so producer/contract/consumer agree by construction. The liveness thresholds it renders come from loopengine.LivenessPolicy (brief 01), not introduced here; blind exit 6 is the house deskkit.Unverifiable convention. Reversible.`
**VERIFY: PASS** — rows 1-7 PASS; row 8 re-run clean with a current-source statusgen (its earlier could-not-check was the #557 stale-oracle pinned binary). `gate: model`, all risk `no` — advances `implemented → verified`.

<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
