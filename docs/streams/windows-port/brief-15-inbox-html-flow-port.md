---
brief: assay:assay:windows-port:15
title: deskinbox html + flow — the self-contained page renderer and the pipeline-flow model (split from windows-port/13)
why: >-
  windows-port/13 ported the oracle's shared engine and its two most-used renderings
  (`table`, `walk` — the `ask-decision` skill's entry point) and split off the remaining two
  renderings as too large for one PR (dispatch's own pre-authorization: "if it's too big for
  one PR, STOP and split ... keeping only the piece you were mid-implementing"). Those two —
  `--html` (the self-contained decision-queue page, PLUS the Flow section) and `--flow`/
  `--flow --html` (the pipeline flow model: statusgen/deskboard readers, a terminal table, and
  an inline-SVG stage diagram) — are a materially different, larger piece of work: a new
  reader (statusgen --bottleneck/--intake-debt/--net-flow, deskboard throughput) and an
  inline-SVG diagram builder, neither of which table/walk touch. windows-port/14's Windows
  leg (`deskinbox flow medici-finance/assay`) depends on THIS brief's deliverable, not
  windows-port/13's.
wave: 5
depends: ["windows-port/13"]
unblocks: ["windows-port/14"]
effort: L
gate: model
decision-issue: 10376
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1435]
schema: brief-v2
authored: 2026-09-22 by a windows-port/13 worker session, on a STOP-and-split (dispatch's own pre-authorization) — driver ask 2026-09-21 (the original brief-13 authoring session)
sources:
  - "plugins/assay/scripts/assay-inbox.sh (assay-inbox.sh:594-1233 — write_html_program, the flow reader collect_flow/write_flow_program, render_flow_text) — the engine for these two modes; its `--help` and plugins/assay/commands/inbox.md are the behavioural spec"
  - "tools/desk/cmd/deskinbox/{query.go,forge.go,format.go,detail.go} (windows-port/13, done) — the shared engine and format builder this brief REUSES rather than re-implements; walk.go is the pattern a html.go follows for card rendering"
  - "tools/desk/cmd/deskinbox/testdata/spec.md (windows-port/13) — the mode/flag contract and the split rationale, written at 13's pickup"
  - "plugins/assay/commands/inbox.md, plugins/assay/skills/ask-decision/SKILL.md (windows-port/13 re-pointed the table/walk invocations; the --html and --flow invocations there still name the bash oracle — this brief re-points those)"
  - "docs/streams/windows-port/brief-14-windows-leg-proves-desk-role-paths.md:56 — the Windows leg step `deskinbox flow medici-finance/assay` this brief's deliverable must satisfy"
  - "freshness-checked 2026-09-22 (this worktree, mid windows-port/13): deskinbox table+walk implemented; no html/flow mode on the verb"
exec-tier: strong
exec-tier-why: >-
  Question (b): the flow model is DERIVED from four separate JSON readers
  (statusgen --bottleneck/--intake-debt/--net-flow, deskboard throughput) whose per-cell and
  fleet-aggregation rules (assay-inbox.sh:857-1231) must be reproduced exactly — including the
  could-not-check-vs-n/a distinction and the fleet-row "AT LEAST" partial-sum flag — and the
  html renderer must produce a self-contained page (no url(), no external asset) that the
  oracle's own test suite already asserts as a property, which this port must keep proving.
domain: complicated
parallel-streams:
  - {name: html, files: ["tools/desk/cmd/deskinbox/html.go", "tools/desk/cmd/deskinbox/html_test.go"]}
  - {name: flow, files: ["tools/desk/cmd/deskinbox/flow.go", "tools/desk/cmd/deskinbox/flow_test.go"]}
consumers:
  - "tools/desk/cmd/deskinbox/{html.go,flow.go} (new modes: html | flow | flow --html): follow-up windows-port/15 (this brief)"
  - "plugins/assay/scripts/assay-inbox.sh: follow-up windows-port/15 (this brief — kept as the parity oracle until windows-port/14 retires it)"
  - "plugins/assay/commands/inbox.md, plugins/assay/skills/ask-decision/SKILL.md (name the verb for html/flow; drop the 'not yet ported' notes windows-port/13 left): follow-up windows-port/15 (this brief)"
version: 2
files:
    - tools/desk/cmd/deskinbox/html.go
    - tools/desk/cmd/deskinbox/flow.go
    - tools/desk/cmd/deskinbox/flow_parity_test.go
    - tools/desk/cmd/deskinbox/html_parity_test.go
    - tools/desk/cmd/deskinbox/testdata/
    - plugins/assay/commands/inbox.md
    - plugins/assay/skills/ask-decision/SKILL.md
    - changelog/windows-port-15-deskinbox-html-flow.md
checks:
  - id: "1"
    class: host
    tags: [risk-bearing]
    run: 'cd tools/desk && go vet ./cmd/deskinbox/ && go test -count=1 -timeout 300s -v ./cmd/deskinbox/ > "${TMPDIR:-/tmp}/wp15-r1.out" 2>&1 && grep -E -e ''^--- PASS: TestRunHTMLEndToEnd '' "${TMPDIR:-/tmp}/wp15-r1.out" && grep -E -e ''^--- PASS: TestRunFlowEndToEnd '' "${TMPDIR:-/tmp}/wp15-r1.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (vet clean, the whole package green, and both delivered end-to-end tests — `html` and `flow` — present and passing; the pre-delivery tree has neither test, so the row exits 1 there)
  - id: "2"
    class: host
    tags: [dereference]
    run: 'cd tools/desk && go test -count=1 -timeout 300s -run ''^TestParityFlow(Text)?$'' -v ./cmd/deskinbox/ > "${TMPDIR:-/tmp}/wp15-r2.out" 2>&1 && grep -c -E -e ''^--- PASS: TestParityFlow(Text)? '' "${TMPDIR:-/tmp}/wp15-r2.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "1"}
    text: |-
      **Parity flow**:
      (prints `2`: `TestParityFlow` and `TestParityFlowText` both PASS; any failure stops the chain at `go test`; needs `jq` on the runner — without it both tests SKIP, no PASS line prints and the row exits 1: could-not-check with reason otherwise)
  - id: "3"
    class: host
    tags: [dereference]
    run: 'command -v jq > /dev/null || exit 3; cd tools/desk && go test -count=1 -timeout 300s -run ''^TestParityHTML$'' -v ./cmd/deskinbox/ > "${TMPDIR:-/tmp}/wp15-r3.out" 2>&1 && grep -E -e ''^ *--- PASS: TestParityHTML[ /]'' "${TMPDIR:-/tmp}/wp15-r3.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestParityHTML \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestParityHTML/single_cell.* \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestParityHTML/two_cells.* \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestParityHTML/throughput_itself_unread.* \('}
      - {kind: exit, op: unknown, value: "3"}
    text: |-
      **Parity html** (timestamp-normalised):
      PASS (exit 0 with the test's own top-level `--- PASS:` line; needs `jq` as row 2)
    unmatched:
      - 'Only inside the test, not in its output: the page equals the script''s page apart from the time stamp.'
  - id: "4"
    class: host
    run: 'cd tools/desk && go test -count=1 -timeout 300s -run ''^TestSelfContainedPage$'' -v ./cmd/deskinbox/ > "${TMPDIR:-/tmp}/wp15-r4a.out" 2>&1 && grep -E -e ''^--- PASS: TestSelfContainedPage '' "${TMPDIR:-/tmp}/wp15-r4a.out" && go test -count=1 -timeout 300s -run ''^TestRunFlowHTML_WritesSelfContainedFile$'' -v ./cmd/deskinbox/ > "${TMPDIR:-/tmp}/wp15-r4c.out" 2>&1 && grep -E -e ''^--- PASS: TestRunFlowHTML_WritesSelfContainedFile '' "${TMPDIR:-/tmp}/wp15-r4c.out" && go test -count=1 -timeout 300s -run ''^TestRunHTMLEndToEnd$'' -v ./cmd/deskinbox/ > "${TMPDIR:-/tmp}/wp15-r4b.out" 2>&1 && grep -E -e ''^--- PASS: TestRunHTMLEndToEnd '' "${TMPDIR:-/tmp}/wp15-r4b.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      Self-contained page, offline:
      (no external ref; any `url(`, `<script`, or ` src=` exits 1 — each of the three tests writes the decision page or the flow-only page through the shipping renderer and fails on any of those substrings; no forge, no installed binary)
  - id: "5"
    class: host
    run: 'cd tools/desk/cmd/deskinbox && grep -rE --include=''*.go'' --exclude=''*_test.go'' -e ''^[[:space:]]*[^/[:space:]].*exec[.]Command'' . > "${TMPDIR:-/tmp}/wp15-r5.sites" && test "$(grep -c . "${TMPDIR:-/tmp}/wp15-r5.sites")" -eq 3 && grep -E -e ''^[.]/flow[.]go:[[:space:]]*cmd := exec[.]Command[(]bin, args[.]{3}[)]( //|$)'' "${TMPDIR:-/tmp}/wp15-r5.sites" && grep -E -e ''^[.]/merge[.]go:[[:space:]]*out, err := exec[.]Command[(]"gh", "auth", "token", "--hostname", "github[.]com"[)][.]Output[(][)]$'' "${TMPDIR:-/tmp}/wp15-r5.sites" && grep -E -e ''^[.]/merge[.]go:[[:space:]]*out, err := exec[.]Command[(]"/bin/ps", "-axwwo", "pid=,ppid=,args="[)][.]Output[(][)]$'' "${TMPDIR:-/tmp}/wp15-r5.sites" && cd ../.. && go test -count=1 -timeout 300s -run ''^(TestResolveFlowBin_OverrideBoundToReaderName|TestMergeIsForTheDriver)$'' -v ./cmd/deskinbox/ > "${TMPDIR:-/tmp}/wp15-r5.out" 2>&1 && grep -E -e ''^--- PASS: TestResolveFlowBin_OverrideBoundToReaderName '' "${TMPDIR:-/tmp}/wp15-r5.out" && grep -E -e ''^--- PASS: TestMergeIsForTheDriver '' "${TMPDIR:-/tmp}/wp15-r5.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      No unscoped shell-outs:
      (exactly three shipping `exec.Command` sites, each named with its file and its arguments; a fourth site, a missing one, or another argument exits 1. In `flow.go`, `exec.Command(bin, args...)` starts the readers, and the resolver test proves that `bin` is statusgen or deskboard and never `gh` or a look-alike. The two in `merge.go` came later, with `deskinbox merge`, and only admit the driver to it: `/bin/ps` lists the processes above, so that a command started by an agent is refused, and `gh` reads the driver's own stored login, for which `internal/forgeban/allowlist.go` holds a permit of its own. The admission test proves that an agent, an unreadable process list, an App and any other person are refused)
  - id: "6"
    class: host
    run: cd tools/desk && GOOS=windows GOARCH=amd64 go build -o "${TMPDIR:-/tmp}/wp15-deskinbox.exe" ./cmd/deskinbox/ && go tool nm "${TMPDIR:-/tmp}/wp15-deskinbox.exe" > "${TMPDIR:-/tmp}/wp15-r6.nm" && grep -E -e ' main[.]runHTML$' "${TMPDIR:-/tmp}/wp15-r6.nm" && grep -E -e ' main[.]runFlow$' "${TMPDIR:-/tmp}/wp15-r6.nm"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      Windows build:
      (the `windows/amd64` binary builds AND carries both delivered entry points, `main.runHTML` and `main.runFlow`; cross-compiled here — running it on native Windows is not this row's claim)
  - id: "7"
    class: host
    run: git cat-file -e 'e70bc86474f94b6e241d12857a10dcbd8136d556^{commit}' 2> /dev/null || exit 3; F1=plugins/assay/commands/inbox.md && F2=plugins/assay/skills/ask-decision/SKILL.md && grep -F -e 'deskinbox html' "$F1" && grep -F -e 'deskinbox flow' "$F1" && grep -F -e 'deskinbox html' "$F2" && grep -F -e 'deskinbox flow' "$F2" && ! grep -i -F -e 'not yet ported' "$F1" "$F2" && for f in "$F1" "$F2"; do o=$(git show "e70bc86474f94b6e241d12857a10dcbd8136d556:$f" | grep -c 'deskinbox'); n=$(grep -c 'deskinbox' "$f"); echo "$f before=$o now=$n"; test "$o" -gt 0 && test "$n" -gt "$o" || exit 1; done && echo more-references
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: more-references}
      - {kind: exit, op: unknown, value: "3"}
    text: |-
      Command + skill re-pointed for html/flow:
      `>=` windows-port/13's own counts (strictly more references, not fewer) — and both files name `deskinbox html` and `deskinbox flow` and neither keeps windows-port/13's "not yet ported" note; any of those missing exits 1
  - id: "8"
    class: host
    tags: [flow, risk-bearing]
    run: T="${TMPDIR:-/tmp}" && (cd tools/desk && go build -o "$T/wp15-deskinbox" ./cmd/deskinbox/) && { "$T/wp15-deskinbox" flow medici-finance/assay > "$T/wp15-r8.go" 2> "$T/wp15-r8.go.err"; bash plugins/assay/scripts/assay-inbox.sh --flow medici-finance/assay > "$T/wp15-r8.sh" 2> "$T/wp15-r8.sh.err"; true; } && awk '/^== /{on=1} on && /^bottleneck /{print; exit} on {print $1, $2, $3, $4, $5, $6}' "$T/wp15-r8.go" > "$T/wp15-r8.go.k" && awk '/^== /{on=1} on && /^bottleneck /{print; exit} on {print $1, $2, $3, $4, $5, $6}' "$T/wp15-r8.sh" > "$T/wp15-r8.sh.k" && grep -E -e '^bottleneck ' "$T/wp15-r8.go.k" && grep -E -e '^bottleneck ' "$T/wp15-r8.sh.k" && diff "$T/wp15-r8.go.k" "$T/wp15-r8.sh.k"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^bottleneck .*\n(?:.*\n)*bottleneck '}
    text: |-
      **Flow — the skill's own example runs**: [command] on the same instant
      the bottleneck line and the per-stage counts agree, modulo the two tools' different exit-code taxonomies (windows-port/13's testdata/spec.md divergence 4) — both runs' exit codes are deliberately not gated (that divergence); the gate is `diff` over the stage block through the bottleneck line, with each stage row cut to its STAGE/COUNT/QUEUE/SLOTS/RATIO/DWELL columns (the free-text NOTE carries each run's own forge-error wording), so any count or bottleneck difference, or a run that printed no bottleneck line, exits 1; needs live statusgen/deskboard binaries and a live minted token — could-not-check with reason otherwise
    unmatched:
      - 'That a missing token counts as could-not-check: the command then ends with 1 like a difference.'
  - id: "9"
    class: host
    run: 'T="${TMPDIR:-/tmp}" && git merge-base --is-ancestor aefb94618ead45dc6a80ce09368e471ce6719d54 HEAD && git diff --quiet e70bc86474f94b6e241d12857a10dcbd8136d556 aefb94618ead45dc6a80ce09368e471ce6719d54 -- plugins/assay/scripts/assay-inbox.sh && statusgen --root . --consumers --brief windows-port/15 --delivery aefb94618ead45dc6a80ce09368e471ce6719d54 --base e70bc86474f94b6e241d12857a10dcbd8136d556 > "$T/wp15-r9.out" 2>&1 && grep -F -e ''summary: 2 corroborated, 0 disproved, 1 unchecked'' "$T/wp15-r9.out" && test "$(grep -c -E -e ''^[[:space:]]+UNCHECKED[[:space:]]'' "$T/wp15-r9.out")" -eq 1 && grep -E -e ''^[[:space:]]+UNCHECKED[[:space:]]+plugins/assay/scripts/assay-inbox[.]sh: follow-up windows-port/15 '' "$T/wp15-r9.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      Consumers routing corroborated:
      `0` (exit 0: the delivery is in this tree's history; the two routing claims the delivery carries — `html.go`/`flow.go` and the command/skill re-point — are CORROBORATED against it; the third claim, the self-route keeping `assay-inbox.sh` as the parity oracle, is UNCHECKED by statusgen's rule for an untouched self-route (brief-rules rule 9), and this row settles it as the reviewer's call: the `git diff --quiet` step proves the delivery left the oracle byte-identical, which is what that claim states. A disproved claim, a summary other than 2/0/1, any second UNCHECKED entry, an UNCHECKED entry that is not the oracle self-route, a delivery that touched the oracle, or a tree without the delivery exits non-zero)
  - id: "10"
    class: ci
    run: h=$(mktemp -d) && mkdir -p -m 700 "$h/.config/assay" && printf '%s\n' ASSAY_BLESS_LOGIN=ada:2001 ASSAY_TRUSTED_LOGINS=ada:2001 ASSAY_ALLOWED_REPOS=medici-finance/assay:ci:public > "$h/.config/assay/roster.env" && chmod 600 "$h/.config/assay/roster.env" && HOME="$h" statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the lint of the whole board passes, so no problem names windows-port/15; the build server judges it
  - id: "11"
    class: host
    tags: [mutation]
    run: command -v jq > /dev/null || exit 3; m=$(mktemp -d)/muhar && cd tools/desk && go build -o "$m" ./cmd/muhar && "$m" -j 1 -spec cmd/deskinbox/mutations.json
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: exit, op: unknown, value: "3"}
    text: |-
      The tests see each planted fault:
      (exit 0 only when every mutation in the file is caught. Four of them bring back sums of arrivals and completions that pass as totals although a cell was not read. Needs `jq` as row 2)
  - id: Q1
    class: model
    target: Do the sums of arrivals and completions say AT LEAST when a cell could not be read? They show the bare sum of the readable cells, and the diagram's arrow shows it as the total. A good answer names the flag on both sums and on the arrow, with a test. No blind reader ends as zero.
---

# Brief 15 — `deskinbox html` + `deskinbox flow` (split from windows-port/13)

## Context
files: `tools/desk/cmd/deskinbox/html.go`, `tools/desk/cmd/deskinbox/flow.go`, `tools/desk/cmd/deskinbox/flow_parity_test.go`, `tools/desk/cmd/deskinbox/html_parity_test.go`, `tools/desk/cmd/deskinbox/testdata/`, `plugins/assay/commands/inbox.md`, `plugins/assay/skills/ask-decision/SKILL.md`, `changelog/windows-port-15-deskinbox-html-flow.md`
facts:
- `html` reuses windows-port/13's fetchQueue + buildRendered for the cards (the SAME format builder walk.go already renders — the oracle shares write_format_program between its own `--walk` and `--html` and this port must keep that property, per windows-port/13's testdata/spec.md), then adds the self-contained-page wrapper (inline CSS, no `<script>`, no `src=`, no `@import`, no `url()`) plus the Flow section
- `flow` is a SEPARATE reader (assay-inbox.sh:857-1233): per-cell `statusgen --bottleneck/--intake-debt/--net-flow --json` (one invocation per root — statusgen refuses multi-root for these) plus ONE fleet-wide `deskboard throughput --json`; a reader that fails leaves its stage `could-not-check`, NEVER `0`
- the stage model (7 stages: intake/todo/in-progress/review/implemented/verified/done), the COUNT-vs-QUEUE distinction, and the fleet-row "AT LEAST" partial-sum flag are DERIVED rules from the oracle's write_flow_program jq (assay-inbox.sh:1017-1232) — port the rules, not just the shape
- `flow --html` renders the SAME flow model as an inline-SVG stage diagram (assay-inbox.sh:598-748) — an equivalent `<table>` must follow it with the same numbers (a diagram a screen reader cannot read is half the audience not served, per the oracle's own comment)
- readers are invoked via `os/exec` on `statusgen`/`deskboard` binaries (the oracle's own `ASSAY_STATUSGEN`/`ASSAY_DESKBOARD` env overrides, default: on PATH) — this is the ONE place in `deskinbox html` and `deskinbox flow` that legitimately shells a subprocess (`deskinbox merge`, added later, has two fixed commands of its own; check 5 names all three), because the flow model's readers are OTHER desk binaries, not `gh`/`jq`/`make`; the no-shell-outs Verify row from windows-port/13 must be re-scoped here to name statusgen/deskboard specifically, not banned outright
single-point-of-failure: the flow-model parity test against the extracted oracle jq program (write_flow_program), run over canned reader-output fixtures (no live statusgen/deskboard call needed for that test, mirroring windows-port/13's format_parity_test.go approach); the independent layer is windows-port/14's live Windows-leg run of `deskinbox flow` against a real repo with real statusgen/deskboard binaries.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task
  instructions.
- Stop at `implemented` — you do not set verified/done.
- Do not delete or edit the script (oracle); do not change the skill PROCEDURE, only the
  command it names.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Read assay-inbox.sh:594-1233 end to end; extend `tools/desk/cmd/deskinbox/testdata/spec.md`
   with the html/flow contract (page structure, the 7-stage model, the reader invocations) —
   checked by the reviewer against the script.
2. Port `html` (reuses windows-port/13's query+format engine; adds the page wrapper + Flow
   section).
3. Port `flow` and `flow --html` (the reader, the stage-model interpreter, the terminal table,
   the inline-SVG diagram).
4. Re-point `plugins/assay/commands/inbox.md` and `plugins/assay/skills/ask-decision/SKILL.md`'s
   remaining `--html`/`--flow` invocations to the verb; drop windows-port/13's "not yet ported"
   notes.
5. Changelog fragment.

## Verify (executable — no prose-only DoD items)

## Verify command amendment — 2026-12-15

Version 2 changes only row 9's Command and Expect against the version-1 table on main, under issue #7770. Version 1 pinned `summary: 3 corroborated, 0 disproved, 0 unchecked`. Since statusgen #4560, a self-route counts as corroborated only where the delivery's diff touches its site, so the `assay-inbox.sh` self-route, which this delivery deliberately leaves untouched (Ground rules: the oracle is not edited), now prints as UNCHECKED and the checker reports `2 corroborated, 0 disproved, 1 unchecked` on the same pinned range (delivery `aefb94618ead45dc6a80ce09368e471ce6719d54`, base `e70bc86474f94b6e241d12857a10dcbd8136d556`). The amended row pins that summary, requires the one UNCHECKED entry to be the oracle self-route and nothing else, and adds a `git diff --quiet` step over the same range that proves the oracle is untouched, so all three routing claims are still checked. Against main's version-1 table, rows 1–8 and 10, the Task, the consumer routes and all historical Evidence are unchanged. This definition repair is not acceptance or independent verification.

That version-1 table is not the delivered one. Merge `3aa7e143a2b3` (#5220, 2026-11-12) rewrote the Command or Expect of all ten rows after delivery `aefb94618ead` and left `version:` at 1. The acceptance-transition walk starts at the delivery, so it opens an unaccounted span at `3aa7e143a2b3` and refuses with `link 1 missing at 3aa7e143a2b3` before it reads any approval. An approval that binds this amendment and row 9 alone therefore cannot admit while the chain starts at `aefb94618ead`. Accounting for the #5220 rewrite is an open obligation of this transition. The driver's ruling on #7869 names this brief among the edits with no version step, to be handled by treating the editing PR (#5220) as the re-baselining delivery: https://github.com/medici-finance/assay/issues/7869#issuecomment-7450466206. A follow-up ruling there has that implemented as a delivery-descriptor tool change and bars crediting an unmarked current-table run meanwhile: https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104. That tool change (#8881) is not on main when this amendment is written. Until it lands and a re-baselining descriptor names `3aa7e143a2b3` for this brief, no fresh run can earn credit through this amendment. After that, the explicit human-approved acceptance-transition route in [Protected verifier paths](../../protected-paths.md#explicit-human-approved-acceptance-transitions) must still bind this landed amendment and row 9, as the one version step after the re-baselined table, before a fresh independent run can earn credit. Whether the #7869 ruling covers this chain as described is the driver's to confirm on #7770; this amendment does not decide it.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
### Non-implementer verifier run — VERIFY: PASS on behaviour, held — 8/10 witness-clear, rows 9–10 held — 2026-09-30 claude-opus-5-5-verifier

Runner is not the implementer. Isolated worktree at merged main `b89b3957225e227e69d5b5ec7949344f580d9966` (HEAD == the forge's `commits/main`, cross-checked), host darwin/arm64, go1.27.1, jq-1.8.2, statusgen v1.0.29; `deskinbox` built from main. Implementing change: #1684 (squash aefb94618), follow-up #1821. `gate: model`, all four risk answers `no`. Status stays `implemented`: row 10 is `check:ci` and its network-off witness cannot run on a darwin host (#1800); row 9's `--consumers` run on merged main corroborates nothing (#1281 class).


RISK-VALUE (enumerate → rank → derive; the diff touches the forgeban exec allowlist, so enumerated despite all-`no` risk):

- RISK-VALUE: DERIVED — `resolveFlowBin` want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 (html.go:170,175) — the brief names these two desk binaries as the flow model's only readers; refusing any other base name (`.exe` stripped, flow.go:95) keeps a forge CLI out of argv[0]; confirmed live (rc=5).
- RISK-VALUE: DERIVED — `stagedefs` = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-473 — matches the oracle's stage list entry for entry.
- RISK-VALUE: DERIVED — page mode `0o600` @ tools/desk/cmd/deskinbox/html.go:189 — owner-only for decision-queue content; the brief pins no value; reversible.

Findings (no defect in scope): `deskinbox html` is documented as the no-bash fallback — `--walk`/`--html` stay on the bash oracle in inbox.md and ask-decision SKILL.md because the screen classifier (attention-budget/15) is not ported; row 5's grep passes on a comment and row 9 passes vacuously once merged (both checked independently above).

### 2026-10-02 desk dispatch — rows 1 to 9 pass by hand, row 10 passes only outside the hermetic witness, row 9 now corroborated at the authoring commit, status held on the row 10 check:ci witness (#1800)

Runner is not the implementer. Detached worktree at merged main `e1d99484ffd9`; host darwin/arm64, go1.27.1, jq-1.8.2, statusgen v1.0.31; `deskinbox` built from this main. Implementing change: #1684, follow-up #1821. `gate: model`, all four risk answers `no`. Go tests ran under a throwaway HOME. Since the 2026-09-30 pass, no input file has changed (brief, html.go, flow.go, both parity tests, the inbox command doc and the ask-decision skill hash identically); only the toolchain moved (statusgen v1.0.29 to v1.0.31). The changelog fragment named in Context was folded into the root CHANGELOG by the v1.0.28 aggregation, so it no longer exists as its own file.


Execution witness (statusgen verifyrun, dry run, throwaway HOME): exit 2, 8 of 10 rows proven. Row 4 exited 6 because the throwaway HOME carries no roster (`could-not-check: assay/desk-tools inactive`), an environment limit; the same row passes by hand with the desk config home. Row 10 could not run because darwin lacks `unshare --net` (#1800). The witness counts row 8 as passed, but that pass proves nothing: the row's trailing `echo rc=$?` returns 0 even when `deskinbox` exits 6.

Vacuity (mutations in a scratch clone only; the merged-main worktree was not touched):
- Row 2 is weaker than its Expect suggests. Forcing the AT LEAST partial-sum flag off fails both TestParityFlow and TestParityFlowText, yet the row still exits 0 with count 4, because `grep -c '--- PASS'` also counts subtests that passed. Row 1 catches this mutation. Before #1684 the row gives count 0 and exit 1.
- Row 3 passes vacuously before #1684 (`[no tests to run]`, exit 0). On this main it does discriminate: changing the Flow section heading in the page makes both html parity tests fail. The page's own summary line is not under parity; changing its wording still passes.
- Row 5 passes vacuously before #1684, when the package has no exec site. On this main it depends on comment text: deleting the trailing comment at flow.go:194 turns it red with no change in behaviour. A planted unscoped `exec.Command("gh")` does turn it red. The real bound is resolveFlowBin, checked live in row 5.
- Rows 1 and 6 do not discriminate: both pass before #1684. Row 7 always exits 0, so its Expect is judged by hand from the counts. Row 9 does not discriminate on merged main.

Risk values (enumerated over the #1684 diff in the exec allowlist, the stage model and the file write):
- RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ deskinbox flow.go:1094,1099 (and html.go:170,175) — the brief names these two desk binaries as the flow model's only readers. Rejecting every other base name (a trailing `.exe` is stripped first, flow.go:95) keeps any forge CLI out of argv[0]; confirmed live, rc=5.
- RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ deskinbox flow.go:465-473 — this matches the oracle's stagedefs (assay-inbox.sh:1394-1402) entry for entry, including labels and throughput keys. The source comment's oracle line citation (1025-1033) is stale; that is cosmetic.
- RISK-VALUE: DERIVED — page mode 0o600 @ deskinbox html.go:189 and flow.go:1111 — decision-queue content is readable by its owner only. The brief pins no value, and the setting is reversible.

VERIFY: BLOCKED — rows 1 to 9 pass by hand, and row 9 is corroborated at the authoring commit. Row 10 is check:ci and its network-off witness cannot run on a darwin host (#1800), so the status stays implemented until a Linux runner produces that witness. The gate is model, all risk answers are no, and no defect was found in scope.
### Non-implementer verifier re-run on merged main 11228951d0a8 — 2026-10-06

Independent non-implementer pass. Forge main SHA cross-checked: git and the API agree at 11228951d0a8. Readers ran with real binaries and no ambient credential, using statusgen/desk-tools v1.0.32 and go1.27.1 darwin/arm64. Expectations were derived from the brief before the diff was read. No Context file has changed since the 2026-10-02 pass at e1d99484ffd9, except this brief's Evidence.


RISK-VALUE: DERIVED. The resolveFlowBin allow-list, "statusgen" / "deskboard" at tools/desk/cmd/deskinbox/flow.go:1094,1099 and html.go:170,175, matches the brief's two named readers. Every other base name is refused after a case-insensitive `.exe` strip, and `gh` and `gh.EXE` both return rc=5 live. The stage model (flow.go:464-472) matches the oracle entry for entry. WriteFile mode 0o600 is owner-only for decision-queue content. Layout constants are reversible and identical to the oracle.

Execution witness, `statusgen verifyrun` (exit 2; rows 1–9 pass, row 10 could-not-run on darwin):



VERIFY: BLOCKED — rows 1–9 pass by hand; row 10 is check:ci, and its network-off witness cannot run on a darwin host (#1800); the execution witness exited 2 on row 10 alone. No deliverable defect found. Row 9 positional-argument authoring defect noted above.

### Non-implementer verifier re-run on merged main 7808e0f17daa — 2026-10-11

Independent non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0). Detached home worktree at merged main 7808e0f17daae18a2b38891c1d2d18147fba9459; host darwin/arm64, go1.27.1, jq-1.8.2, git 2.56.0, statusgen/desk-tools v1.0.39. Rows 4, 5 and 8 used a `deskinbox` built from this main into a scratch dir (the PATH shim runs the installed v1.0.39 binary, sourceSHA 08d194b1). Forge reads used the verifier App token, not an ambient credential. Since the 2026-10-06 pass at 11228951d0a8 the deliverable changed only in comments and docs: #2269 rewrote a query.go comment and a testdata spec note, and #2346 added a paragraph to the ask-decision SKILL.md. Each Go test row ran as written and again as a diagnostic with GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1.

Verification-Attestation: medici-finance/assay#2609 run=a8a20c2f1d73f893dc09adfb9f029269099abb4b2e75a66348fcc65964516a2c source=7808e0f17daae18a2b38891c1d2d18147fba9459 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=any


Risk values, enumerated over the #1684 diff (flow.go, flowhtml.go, html.go, main.go, the forgeban allowlist) and the #1821 follow-up:

- statusgenBinEnv = "ASSAY_STATUSGEN", deskboardBinEnv = "ASSAY_DESKBOARD" @ deskinbox flow.go:48-49; resolveFlowBin want = "statusgen" @ flow.go:1094 and html.go:170, "deskboard" @ flow.go:1099 and html.go:175; the `.exe` strip length 4 @ flow.go:95; the allowlist key `cmd/deskinbox/flow.go::runReaderFn::<unresolved>` @ forgeban allowlist.go:270. Together these bind argv[0] of the package's one exec site. Rank 1: a wrong value could aim a subprocess at a forge CLI. Reversible by an edit and a release.
- os.WriteFile mode 0o600 @ html.go:189 and flow.go:1111. Rank 2: decision-queue content readable by its owner only. Reversible.
- stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ flow.go:465-472. Rank 3: the stage model. Reversible.
- flowBoxW = 116, flowGap = 36, flowPitch = 152, flowBoxH = 66, flowGutter = 132, flowRowH = 96 @ flowhtml.go:58-63, and the stroke clamp m = 24 @ flowhtml.go:94. Layout knobs, last; no derivation needed. They match the oracle's BOXW/GAP/PITCH/BOXH/GUTTER/ROWH (assay-inbox.sh:972) and its 24 clamp (assay-inbox.sh:984).

- RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the flow model's only readers. Every other base name is refused after a case-insensitive `.exe` strip, and this was confirmed live with the main-built binary (gh and gh.EXE, rc=5).
- RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:189 — the page carries the decision queue; owner-only is the least exposure that still serves the reader. The brief pins no value.
- RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — matches the oracle's stagedefs (assay-inbox.sh:1395-1401) entry for entry, including labels and throughput keys. The source comment still cites oracle lines 1025-1033, which is stale and cosmetic.

Vacuity, re-confirmed by reading the rows (no new mutation run): row 2's `grep -c` also counts passing subtests, so a parity failure in one test can still leave the count at 1 or more (row 1 catches it). Row 5 passes on a comment; the real bound is resolveFlowBin, checked live above. Row 7 always exits 0 and is judged from the counts. Row 8's trailing `echo rc=$?` exits 0 even if deskinbox fails, so the comparison carries the row. Row 9 corroborates only at the authoring commit.

Execution witness, `statusgen verifyrun` from the home (GH_TOKEN = verifier App token; DESK_ROOTS = the home plus that scratch clone). Rows 4 and 8 in the witness run the PATH shim, which is the installed v1.0.39 binary, not this main:

Verification-Attestation: medici-finance/assay#2609 run=a8a20c2f1d73f893dc09adfb9f029269099abb4b2e75a66348fcc65964516a2c source=7808e0f17daae18a2b38891c1d2d18147fba9459 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=any

The witness exited 2 on row 10 alone. Its Runner cells read `7808e0f17daa+dirty` because the only change in the home at witness time was this brief's Evidence section (git status showed that one file); the Verify table and every deliverable file were at the attested source. The witness's row 6 left a git-ignored PE32+ build artifact in the home, which was removed afterwards.

**VERIFY: PASS** — rows 1–10 pass by hand at 7808e0f17daa, and the flow and html parity holds against the oracle live (row 8). Row 10 is check:ci: its direct run passes (LINT: PASS, 0 PROBLEMs), but its network-off witness could-not-run on darwin (#1800), so status should stay held until a Linux runner produces that witness. Gate is model, all four risk answers are no, and no deliverable defect was found. Known authoring weaknesses remain in rows 2, 5, 7, 8 and 9 (see Vacuity above).
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at 946fd67330e5 (rows 1–10 pass by hand; row 10 check:ci witness still needs Linux, #1800)

Verification-Attestation: medici-finance/assay#2937 run=610543eec060cedb0b59942788cdeede97319f0755f4c4103a8023de979e91ea source=946fd67330e5bbc6acc0fe3e0bbe9521d7786caa brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, before the rows and again before writing). Detached home at merged main; darwin/arm64, go1.27.2, jq, git 2.56.0, desk tools v1.0.42. Rows 4, 5 and 8 used a `deskinbox` built from this main; forge reads used the verifier App token. Since the 7808e0f17daa pass, #2426 lifted the walk/html Options parse into deskkit (plus a walk parity edge case and a SKILL.md paragraph), and #2719 runs the oracle's readers with ASSAY_CONFIG_ECHO=full. flow.go, flowhtml.go and html.go are unchanged.


Enumerated (flow.go, flowhtml.go, html.go, #2426 lift): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099, html.go:170,175; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip 4 @ flow.go:95; WriteFile 0o600 @ html.go:189, flow.go:1111; stagedefs @ flow.go:465-472; maxDecisionOptions = 4 @ deskkit decisionrecord.go:49; layout 116/36/152/66/132/96 @ flowhtml.go:58-63 (ranked last). All reversible by edit and release.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only readers. Any other base name is refused after a case-insensitive `.exe` strip; gh and gh.EXE were refused rc=5 live.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:189 — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader (observed 0600).
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — matches the oracle's stagedefs (assay-inbox.sh:1396-1403) entry for entry, labels and throughput keys included.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the oracle reads at most four option lines (A–D), and the lifted parse keeps that cap. The walk parity edge case proves a fifth line is never read.

**VERIFY: PASS** — rows 1–10 pass by hand at 946fd67330e5, and live flow parity against the oracle holds (row 8). Row 10 is check:ci: the direct run passes, but its network-off witness still needs a Linux runner (#1800). Gate is model and all four risk answers are no. No deliverable defect found. Rows 2, 5, 7, 8 and 9 keep the authoring weaknesses noted earlier.

Verification-Attestation: medici-finance/assay#3073 run=b93481cbbda313dfd01c3deac611cb96ed5cb65ec9183394cd9a131216341514 source=a39ad90497c10cdc16413695c3ce9b74c2b098d6 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=any

### Non-implementer verifier run — 2026-10-15 claude-opus-5-5 verifier at a39ad90497c1 (rows 1–10 pass by hand; row 10 run network-off under sandbox-exec, Linux witness still #1800)

Verification-Attestation: medici-finance/assay#3073 run=b93481cbbda313dfd01c3deac611cb96ed5cb65ec9183394cd9a131216341514 source=a39ad90497c10cdc16413695c3ce9b74c2b098d6 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=any

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0 before the rows, and again after this section was written). Detached home at merged main a39ad90497c1; darwin/arm64, go1.27.2, jq-1.8.2, git 2.56.0, statusgen v1.0.44. The `statusgen verifyrun` witness above ran first on the clean tree (rows 1–9 pass, row 10 could-not-run: no `unshare --net` on darwin); its go rows ran under the tool shim's cell HOME, so every row was then re-run by hand. Hand go rows used a throwaway HOME with the real build and module caches. Rows 4, 5 and 8 used a `deskinbox` built from this main; forge reads used the verifier App token. Since the 946fd67330e5 pass: #2762 added the Reply-shape `command:` line (html page renders it as a `cmd` paragraph; parity tests extended); #3051 wrapped main in the perf run hook; #3040 fixed the oracle's pipefail. The flow model and flow SVG are unchanged; html.go lines moved by one.


Vacuity probes, on a scratch copy outside the home (restored, then byte-identical to main and green): forcing the fleet AT LEAST flag off (flow.go:784, `CountPartial: countPartial && false`) turns row 2 red (count 4; Test Parity Flow and Test Parity Flow Text fail the two-cell subtest). Changing the Flow h2 text (flowhtml.go:326) turns row 3 red (Test Parity HTML two subtests and Test Parity HTML Login Shapes fail). Authoring weaknesses carried forward: row 2 counts subtests rather than asserting names; row 5 passes the one exec site only through its trailing comment; row 7 exits 0 for any count; row 8's `echo` masks the exit; row 9 is vacuous on merged main.

Enumerated (flow.go, flowhtml.go, html.go, format.go): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099, html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip 4 @ flow.go:95; forgeban allowlist key for the reader exec @ internal/forgeban/allowlist.go:271; WriteFile 0o600 @ html.go:190, flow.go:1111; stagedefs @ flow.go:465-473; layout 116/36/152/66/132/96 @ flowhtml.go:58-63 (oracle assay-inbox.sh:1105); commandNotDerivable @ format.go:77.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only readers. Any other base name is refused after a case-insensitive `.exe` strip (flow.go:95); gh and gh.EXE were refused rc=5 live.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader (observed 0600).
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-473 — matches the oracle's stagedefs (assay-inbox.sh:1530-1538) entry for entry, labels and throughput keys included.
RISK-VALUE: DERIVED — flow layout BOXW/GAP/PITCH/BOXH/GUTTER/ROWH = 116/36/152/66/132/96 @ tools/desk/cmd/deskinbox/flowhtml.go:58-63 — copied from the oracle's SVG constants (assay-inbox.sh:1105); row 3's byte parity holds them.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string chosen by #2762, held only by parity with the oracle's same text; no rule derives it.

**VERIFY: PASS** — rows 1–10 pass by hand at a39ad90497c1. Live flow parity against the oracle holds with a named bottleneck (row 8). Row 10 passes network-off under sandbox-exec; the Linux `unshare --net` witness still could-not-run (#1800). Gate is model and all four risk answers are no. No deliverable defect found. Rows 2, 5, 7, 8 and 9 keep the authoring weaknesses noted above.

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at c82a8c5f807b (rows 1–10 pass; row 10 run network-off in the Linux verify container)

Verification-Attestation: medici-finance/assay#3965 run=6ee2db99e92d24523fbccb9136151bc7038b7a3607b74f893fe8cc7a6fde72a5 source=c82a8c5f807bbaadfc7dd6a0f0f82bc388ab0c0a brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0) before any row. Detached home at merged main c82a8c5f807b; darwin/arm64, go1.27.2, jq-1.8.2, git 2.56.0, statusgen and deskboard v1.0.54. Rows 4, 5 and 8 used a `deskinbox` built from this main into a scratch directory outside the home; forge reads used the verifier App token. Since the a39ad90497c1 pass the package gained the `discovery` subcommand, request observers threaded through html/walk/query, the inbox auto-mode fail-closed change and perf tests; flow.go, flowhtml.go and the flow model are byte-unchanged, and html.go changed only to pass observers through. Every build or page artifact was moved out of the home; `git status --short --ignored` was empty after the rows.


Authoring weaknesses carried forward (no deliverable defect): row 2 counts PASS lines rather than naming tests; row 5 passes the one real exec site only through its trailing comment; row 7 exits 0 for any count; row 8's `echo` masks the exit, and flow takes cells, not repo arguments, so its positional repo is not what selects the cell; row 9 is vacuous on merged main.

Enumerated over flow.go, flowhtml.go, html.go, format.go (all at this main; flow.go and flowhtml.go unchanged since a39ad90497c1): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099, html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190, flow.go:1111; stagedefs @ flow.go:465-473; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only readers; any other base name is refused after a case-insensitive `.exe` strip (flow.go:95); gh refused rc=5 live.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader (observed 0600).
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-473 — the brief's 7-stage model, entry for entry; rows 2 and 3 hold it against the oracle.
RISK-VALUE: DERIVED — flow layout BOXW/GAP/PITCH/BOXH/GUTTER/ROWH = 116/36/152/66/132/96 @ tools/desk/cmd/deskinbox/flowhtml.go:58-63 — the oracle's SVG constants; PITCH = BOXW + GAP holds; row 3's byte parity holds them.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string, held only by parity with the oracle's same text; no rule derives it.

**VERIFY: PASS** — 10/10 rows pass at c82a8c5f807b. Live flow parity against the oracle holds (row 8; review could-not-check in both, the same way). Row 10 passes network-off in the Linux verify container. Gate is model and all four risk answers are no. No deliverable defect found.

### Non-implementer verifier run — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (execution witness: rows 1–9 pass, row 10 check:ci could-not-run)

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, binding run 6b44a1dfc149, source 05dc9fbc88f2) before any row, and again after this section was written. Detached home at merged main 05dc9fbc88f2; darwin/arm64, go1.27.2, jq-1.8.2, statusgen and deskboard v1.0.54. Rows 4 and 8 used a `deskinbox` built from this main into a scratch directory outside the home. The deliverable paths (the deskinbox package, the oracle script, the inbox command and the ask-decision skill) are unchanged since the c82a8c5f807b pass.

The table below is the write-mode `statusgen verifyrun --brief <brief> --root <home>` witness, run from the clean home. It is left as the tool wrote it.

Row 10 (check:ci) container attempt. A linux-amd64 statusgen v1.0.54 release asset (sha256 b6d23e963579, matches the release checksums) with the matching desk-tools deskdispatch ran `statusgen verifyrun --brief docs/streams/windows-port/brief-15-inbox-html-flow-port.md --root <home> --sandbox container-netns` inside `docker run --rm --network none` (image assay-verify:go1.27-py, home mounted at its own path, git dir read-only, GOPROXY=off, GOTOOLCHAIN=local). Only `lo` and a down `tunl0` were present. The run refused at admission before any row, in both dry-run and write mode, exit 2: `pre-work verifier admission failed; no Verify rows executed: exit status 5: … cannot obtain the verifier GitHub App installation token for medici-finance/assay: cannot mint the verifier App installation token for medici-finance (exec: "desktoken": executable file not found in $PATH) … ForgeFor never falls back to an ambient gh-CLI identity`. Admission needs a forge read that a network-off container cannot make, so row 10 has no witnessed result. Cause: medici-finance/assay#3216 and medici-finance/assay#2665 (both open).

Row 8 note: the witness lifts only the first code span (`deskinbox flow medici-finance/assay; echo rc=$?`) and `echo` masks its exit, so its pass is exit-only and does not witness the agreement the Expect asks for. Supplemental, no credit: a back-to-back hand run of both commands from the home differed only in the asOf line and the program name. Both printed the same stage counts (intake 0, todo 254, in-progress 4, review n/a, implemented 115, verified 30, done 107) and the same `bottleneck (largest queue/slots ratio): none named   read 0 of 4 stages` line; both exited rc=0. Row 6's Windows build output was moved out of the home after the run.

Verification-Attestation: medici-finance/assay#4062 run=6b44a1dfc1491b3fec921a0b1f317625f2b85e45b61bdff7a3adc729f18fb53f source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

Enumerated over flow.go, flowhtml.go, html.go and format.go at this main: resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099 and html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190 and flow.go:1111; stagedefs @ flow.go:465-473; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77. Ranked last, with no derivation needed: the layout constants and the commandNotDerivable display string. Both are reversible display values that can be fixed by an edit and a redeploy, and they come from windows-port/13's shared format builder, not from this item's own readers.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers. Any other base name is refused after a case-insensitive `.exe` strip (flow.go:95), which keeps a forge CLI out of argv[0]. Row 5 holds the exec-site scope.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader.
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-473 — this is the brief's 7-stage model and matches the oracle's stagedefs (assay-inbox.sh:1588-1596) entry for entry, labels and throughput keys included. Rows 2 and 3 hold it against the oracle.

**VERIFY: BLOCKED** — 9/10 rows carry a passing execution witness at 05dc9fbc88f2 (row 8's is exit-only, and its agreement is shown only by the supplemental comparison above). Row 10 (check:ci) is could-not-check: the darwin host has no `unshare --net`, and the container-netns run refused at admission (medici-finance/assay#3216, medici-finance/assay#2665). No acceptance obligation was observed to fail. Gate is model, and all four risk answers are no. Next actor: an admitted Linux runner with forge reach and a network-off sandbox re-runs the witness.

### Addendum to the 2026-10-22 pass at 05dc9fbc88f2 — 2026-10-22 claude-opus-5-5 verifier (restated tally: 8 met, 0 fail, 2 could-not-check)

This addendum supersedes the tally, the row 8 credit, the row 10 cause and the risk-value list of the 2026-10-22 section above. That section and its witness table stay as written. No row was re-run; admission by `deskdispatch --check-verifier` gave rc=0 before and after this addendum with the same binding (run 6b44a1dfc149, source 05dc9fbc88f2, attestation issue medici-finance/assay#4062).

Row 8: could-not-check, held. The witness lifts only the first code span, and its trailing `echo` sets the exit, so its pass credits the exit code only. The row's Expect (the bottleneck line and per-stage counts agree between the two tools) has no witness. The supplemental hand comparison earns no credit. Open issue medici-finance/assay#3569 owns this: it states the row 8 witness pass cannot be treated as evidence and holds row 8 until the row is re-authored.

Row 10 (check:ci): could-not-check. Cause: this darwin host has no `unshare --net` network sandbox, which the witness requires for check:ci rows (open issue medici-finance/assay#2665). The container-netns attempt described above is not an admitted verification route; it is not part of this cause and earns no credit.

Risk values: the enumeration above stands. `commandNotDerivable` is restored to NAMED, NOT DERIVED, as the two earlier passes recorded it; the code at format.go:77 is unchanged since c82a8c5f807b and no derivation was made. The three DERIVED lines of the section above stand.

RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string held only by parity with the oracle's same text; no rule derives it. Question filed: medici-finance/assay#4130.

Finding (advisory, no row effect): row 5's command drops every line that mentions statusgen or deskboard anywhere, comments included. The one real exec site (flow.go:194, `exec.Command(bin, args...)`) passes only because of its trailing comment `// statusgen or deskboard only`; the call itself names neither binary, so an unscoped call with the same comment would also pass. The binary-name bound is enforced at runtime by resolveFlowBin (DERIVED above), not by row 5.

**VERIFY: BLOCKED** — rows_passed 8 / rows_total 10 at 05dc9fbc88f2. Met: rows 1–7 and 9 by the execution witness. Could-not-check: row 8 (medici-finance/assay#3569) and row 10 (medici-finance/assay#2665). No acceptance obligation was observed to fail. Next actor: row 8 needs re-authoring per medici-finance/assay#3569; row 10 needs an admitted Linux runner with `unshare --net`.

### Non-implementer verifier run — 2026-10-24 claude-opus-5-5 verifier at 46bb5f099589 (execution witness: rows 1–9 pass, row 8 held, row 10 check:ci could-not-check)

Earlier attempts: 2026-09-30 and 2026-10-02 (held on row 10), 2026-10-06 to 2026-10-15 (rows passed by hand, row 10 still wanting a Linux witness), 2026-10-21 at c82a8c5f807b (PASS by hand) and 2026-10-22 at 05dc9fbc88f2 (BLOCKED, 8 met, rows 8 and 10 could-not-check).

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, binding run edbee0ed6be1, source 46bb5f099589, attestation issue medici-finance/assay#4348) before any row. Detached home at merged main 46bb5f099589; darwin/arm64, go1.27.2, jq-1.8.2, git 2.56.0; installed statusgen, deskboard and deskinbox v1.0.59 (no locally built binary in the run). Forge reads used the verifier App token. Since 05dc9fbc88f2 the deliverable changed only in a test helper (cli_test.go now builds through the quiet-go wrapper) and in the oracle script, which now passes `--review-observation` to `deskboard throughput` when `PR_MONITOR_REVIEW_OBSERVATION` is set; flow.go, flowhtml.go, html.go and format.go are byte-unchanged.

The table below is the write-mode `statusgen verifyrun --brief <brief> --root <home>` witness, run from the clean home. It is left as the tool wrote it. Row 6's Windows build output and row 4's page were moved out of the home and out of /tmp after the run.

Row observations behind the witness: row 2 printed 8 `--- PASS` lines (Test Parity Flow and Test Parity Flow Text, 3 subtests each), no FAIL or SKIP. Row 4 wrote the page with mode 0600; zero hits for `url(`, `<script`, ` src=`, `@import`, `<link`, `<img` and `<iframe`; all 164 hrefs are issue links on the target repo; one inline SVG; the Flow h2 is present. Row 7 counted inbox.md 37 and SKILL.md 11 (11 and 5 at the windows-port/13 commit b3fe2a1c7900, per the earlier passes); "not yet ported" appears in neither file. Row 9's witness ran on the clean home, where it is vacuous on merged main.

Row 8: held, could-not-check (open issue medici-finance/assay#3569). The witness lifts only the first code span and its trailing `echo` sets the exit, so its pass credits the exit code only. Supplemental, no credit: both commands run back to back from the home exited rc=0, and their outputs differ only in the asOf line and the program name. Both show intake 0, todo 283, in-progress 4, review n/a, implemented 115, verified 31, done 107, and the same `bottleneck (largest queue/slots ratio): none named   read 0 of 4 stages` line. The review depth was could-not-check in both, the same way, because the token could not read every configured repository.

Row 10 (check:ci): could-not-check. The host has no `unshare --net` (open issue medici-finance/assay#2665), as the witness row states. A container-netns bracket was opened, run and closed on the pinned verify-runner v1.0.59 image (sha256:c2e32c7ff99f), `--network none`, with only `lo` and a down `tunl0` present. The container run itself did not carry the row: its row 10 exited 5. The same lint run in that container printed `LINT: REFUSED configuration; trust-dependent checks could-not-check` because the roster loader refused the mounted principal file: `refusing to load the roster from /.config/assay/roster.env: roster config /.config/assay is owned by uid 0, not by the invoking user (uid 1000) — refusing to take the trusted-identity list from a file this user does not own`. That is a runner-envelope limit, not a deliverable result. The refusal was not routed around, and that bracket's witness is not landed here.

Verification-Attestation: medici-finance/assay#4348 run=edbee0ed6be10537f693c324b83a3d62f262a0e2d2cbd16d9aeb57ce9962b665 source=46bb5f0995899eb53a5008908ebcb12999ed3404 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

Enumerated over flow.go, flowhtml.go, html.go and format.go at this main (unchanged since 05dc9fbc88f2): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099 and html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190 and flow.go:1111; stagedefs @ flow.go:465-473; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77. Ranked last, with no derivation needed: the layout constants and the display string, both reversible by an edit and a redeploy.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers; any other base name is refused after a case-insensitive `.exe` strip (flow.go:95).
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader (observed 0600 on row 4's page).
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-473 — the brief's 7-stage model, entry for entry; rows 2 and 3 hold it against the oracle.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string held only by parity with the oracle's same text; question open at medici-finance/assay#4130.

Finding (advisory, no row effect): the oracle's new `--review-observation` pass-through has no counterpart in the Go flow reader. It changes only how the throughput read is sourced when a monitor supplies an observation, and the canned-fixture parity tests do not exercise it.

**VERIFY: BLOCKED** — rows_passed 8 / rows_total 10 at 46bb5f099589. Met: rows 1–7 and 9 by the execution witness. Could-not-check: row 8 (medici-finance/assay#3569) and row 10 (medici-finance/assay#2665; the container lane's roster refusal is quoted above). No acceptance obligation was observed to fail. Gate is model and all four risk answers are no. Next actor: row 8 needs re-authoring per medici-finance/assay#3569; row 10 needs an admitted Linux network-off runner whose envelope supplies a roster the lint accepts.
### Non-implementer verifier run — 2026-10-28 claude-opus-5-5 verifier at 558f3e56d95e (row 10 check:ci in a closed container bracket; rows 1–9 host witness)

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, binding run 11cfec09eb2b, source 558f3e56d95e) before any row. Detached home at merged main 558f3e56d95e; host darwin/arm64, git 2.56.0; installed statusgen, deskboard and deskinbox v1.0.63 (no locally built binary in any witnessed run). Row 10 (check:ci) ran in a closed admission bracket on the release-pinned runner image; rows 1 to 9 ran on the host through `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, after the bracket closed.

#### Row 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open at 00:19:45Z, container run with `--rows 10`, host close at 00:20:55Z; `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:41de5877432df82f5fff99bc71b31857c95c935cc0f8fb4a96d16ececb7df570
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4728 run=11cfec09eb2bba080f353bf36d45e92f42fa6b85a10b638ee75deca8a9bad11e source=558f3e56d95e8e105a508a8a5dcb5723340fce81 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=11cfec09eb2bba080f353bf36d45e92f42fa6b85a10b638ee75deca8a9bad11e source=558f3e56d95e8e105a508a8a5dcb5723340fce81 tree=sha256:41de5877432df82f5fff99bc71b31857c95c935cc0f8fb4a96d16ececb7df570 witness=sha256:1397c52d87f052959fefcbb13a41a5017f88267775d8543cc9997d99b98350d2 opened=2026-10-28T00:19:45Z closed=2026-10-28T00:20:55Z before=receipt after=check-verifier

Execution envelope for row 10: image ghcr.io/medici-finance/verify-runner:v1.0.63@sha256:3a3cb3913f13 (the v1.0.63 release's pinned runner; the release's verify-runner-image.txt matches its checksums.txt entry), linux/amd64 under emulation, statusgen v1.0.63, git 2.56.0. Container flags: network none (only `lo`, operstate unknown, and a down `tunl0`; a DNS lookup of the forge failed, rc=2), read-only root filesystem, all capabilities dropped, no-new-privileges, non-root uid matching the host user. Mounts: a full clone of the admitted source, read-only (a linked worktree's git directory is not available inside the container; a recursive comparison excluding the git directory showed the clone byte-identical to the home, and the container's own tree check matched the receipt); the receipt, read-only; a throwaway HOME holding only a copy of the roster file, read-only and owned by the invoking uid (the 2026-10-24 attempt failed because the roster mount point was root-owned); a writable output directory for the witness. Supplemental, no acceptance credit: the same lint rerun in the same container after the bracket closed exited 0, printed `LINT: PASS` and 0 lines starting PROBLEM; its NOTICEs for this brief are the authoring notices earlier passes recorded (rows 1 and 6 no-output-assertion, rows 2 and 3 gotest-run-vacuous, row 4 portability, row 9 consumer-delivery-range).

#### Rows 1 to 9 — host execution witness

Verification-Attestation: medici-finance/assay#4728 run=11cfec09eb2bba080f353bf36d45e92f42fa6b85a10b638ee75deca8a9bad11e source=558f3e56d95e8e105a508a8a5dcb5723340fce81 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

Rows 1 to 9 ran from the clean home under the normal HOME with the real Go build and module caches, forge reads under the verifier App identity, host run 00:21Z to 00:27:47Z. The table above is the tool's own output, left as written. Row 6's Windows build output (PE32+ x86-64 console executable) and row 4's page were moved out of the home and out of /tmp after the run; `git status --short --ignored` then showed only this brief's Evidence edit. Since 46bb5f099589 the deliverable paths (the deskinbox package, the oracle script, the inbox command and the ask-decision skill) are byte-unchanged.

Row observations behind the witness: row 2's output hash is the sha256 of `8` plus a newline (8 `--- PASS` lines), the same hash every earlier pass recorded. Row 4 wrote the page with mode 0600; zero hits for `url(`, `<script`, ` src=`, `@import`, `<link`, `<img` and `<iframe`; all 164 hrefs are issue links on the target repo; one inline SVG; the Flow h2 is present. Row 7 counted inbox.md 37 and SKILL.md 11 (11 and 5 at the windows-port/13 commit b3fe2a1c7900, per the earlier passes); "not yet ported" appears in neither file. Row 9 is vacuous on merged main, as earlier passes recorded.

Row 8: held, could-not-check (open issue medici-finance/assay#3569). The witness lifts only the first code span and its trailing `echo` sets the exit, so its pass credits the exit code only; the row's Expect (bottleneck line and per-stage counts agree between the two tools) has no witness. Supplemental, no credit: both commands run back to back from the home (00:28:13Z to 00:31:05Z) exited rc=0. Both show intake 0, todo 285 (queue 104 / 8 slots = 13), in-progress 4, review n/a, implemented 113 (queue 22 / 6 = 3.67), verified 39, done 109, and the same `bottleneck (largest queue/slots ratio): none named   read 2 of 4 stages` line. The outputs differ only in the asOf line, the program name, the configuration echo line and the transient forge error text on the review depth read, which was could-not-check in both.

Fail-first: not applicable. The brief's four risk answers are all no and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so `statusgen verifyrun --fail-first` selects no row to run at base.

Enumerated over flow.go, flowhtml.go, html.go and format.go at this main (unchanged since 46bb5f099589): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099 and html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190 and flow.go:1111; stagedefs @ flow.go:465-472; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77. Ranked last, with no derivation needed: the layout constants and the display string, both reversible by an edit and a redeploy.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers; any other base name is refused after a case-insensitive `.exe` strip (flow.go:95).
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader (observed 0600 on row 4's page).
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — the brief's 7-stage model, entry for entry; rows 2 and 3 hold it against the oracle.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string held only by parity with the oracle's same text; question open at medici-finance/assay#4130.

**VERIFY: BLOCKED** — rows_passed 9 / rows_total 10 at 558f3e56d95e. Met: rows 1–7 and 9 by the host execution witness, and row 10 (check:ci) by the closed container-netns bracket (verdict=match). Could-not-check: row 8, whose witness credits only the exit code (medici-finance/assay#3569). No acceptance obligation was observed to fail. Gate is model and all four risk answers are no. Next actor: row 8 needs re-authoring per medici-finance/assay#3569.

Outcome record (follow-up, 2026-10-28): no `blocked` outcome record landed for this run. The record for it (`outcome: blocked`, `sha` 9c16f22a6c11269f2dda1451d14491d307817b1a, this run's Evidence commit; `blocker_kind: check-definition`, `blocker_ref: #3569`, `rows: [8]`, `row_results` for all ten rows, `tool_version` v1.0.63) was refused by `deskevidence --outcome-record`, exit 5: `deskevidence: environment changed since admission: tool — the run is invalid; re-admit it before landing`. The installed desk tools moved from v1.0.63 to v1.0.64 after this run was admitted. Row 8's blocker stays #3569. Next actor for row 8: the driver, because re-authoring a Verify command of this delivered brief is an acceptance amendment, not verifier or worker work.
### Non-implementer verifier run — 2026-10-30 claude-opus-5-5 verifier at 5fdae0d07b58 (row 10 check:ci in a closed container bracket; rows 1–9 host witness)

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, binding run 0ee4f3c470ea, source 5fdae0d07b58) before any row. Detached home at merged main 5fdae0d07b58; host darwin/arm64, git 2.56.0; installed statusgen, deskboard, deskdispatch and deskinbox v1.0.67 (no locally built binary in any witnessed run). Since 558f3e56d95e the only deliverable change is one import line in the deskinbox flow.go (the gitcore package moved to the module root); the oracle script, the inbox command and the ask-decision skill are byte-unchanged, and every line number cited below is unchanged. Row 10 (check:ci) ran in a closed admission bracket on the release-pinned runner image; rows 1 to 9 ran on the host through `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,9`, after the bracket closed.

#### Row 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open at 18:15:51Z, container run with `--rows 10`, host close at 18:19:56Z (rc=0); `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:cfdf07f40a2df989e39bf8731b9ab1560820a9f060814e7bcda533b83a0590da
Container-Image: sha256:f073d208c69e1e2f5ce5b680ad536d7a3cef3c80756823b9643cab4f7d1068aa
Verification-Attestation: medici-finance/assay#5010 run=0ee4f3c470ea95be445e8a154f73de91b394cd5d6d024ee757fddb76fafeb97e source=5fdae0d07b58aba9042b112258727ac33862bd93 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=0ee4f3c470ea95be445e8a154f73de91b394cd5d6d024ee757fddb76fafeb97e source=5fdae0d07b58aba9042b112258727ac33862bd93 tree=sha256:cfdf07f40a2df989e39bf8731b9ab1560820a9f060814e7bcda533b83a0590da witness=sha256:375214142b38440d9bf4c0148faa2b669e62de7737289d2b3d1c08a26cb790a2 opened=2026-10-30T18:15:51Z closed=2026-10-30T18:19:56Z before=receipt after=check-verifier

Execution envelope for row 10: image ghcr.io/medici-finance/verify-runner:v1.0.67@sha256:f073d208c69e (the v1.0.67 release's pinned runner; the release's verify-runner-image.txt matches its checksums.txt entry), linux/amd64 under emulation, statusgen v1.0.67. Container flags: network none (only `lo`, operstate unknown, and a down `tunl0`), read-only root filesystem, all capabilities dropped, no-new-privileges, non-root uid matching the host user, a tmpfs /tmp. Mounts: the home and its git directory, both read-only at their host paths (no GIT_DIR or GIT_WORK_TREE set); the receipt, read-only; a throwaway HOME holding only a copy of the roster file, read-only; a writable output directory for the witness. The container's tree check matched the receipt.

Row 10's witness is a real `fail exit=1`, and it is not this brief's defect. A supplemental lint rerun in the same container after the bracket closed (no acceptance credit) printed exactly one PROBLEM line, `PROBLEM: desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, and `LINT: FAIL`, with no PROBLEM naming windows-port/15. The only windows-port/15 lines are two ordering-gate NOTICEs. The whole-tree lint is red at this main on another stream's brief, open at medici-finance/assay#4823, so the row's Expect (`0` PROBLEMs) cannot be met by any run of this brief until that is fixed.

#### Rows 1 to 9 — host execution witness

Verification-Attestation: medici-finance/assay#5010 run=0ee4f3c470ea95be445e8a154f73de91b394cd5d6d024ee757fddb76fafeb97e source=5fdae0d07b58aba9042b112258727ac33862bd93 brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

Envelope for rows 1 to 9: the same home under the normal HOME, with the real Go build and module caches; no GH_TOKEN in the environment; forge reads under the verifier App identity; host run 18:24:07Z to 18:29:36Z. The table above is the tool's own output, left as written; every Runner cell names the roster principal. After the run, row 6's Windows build output (a PE32+ x86-64 console executable) and row 4's page were moved out of the home and out of /tmp, and `git status --porcelain --ignored` then showed only this brief's Evidence edit.

- **Row 2** (2026-10-30): `cd tools/desk && go test -count=1 -run 'TestParityFlow' -v ./cmd/deskinbox/ | grep -c -- '--- PASS'` — expected `>= 1`; observed output hash sha256:aa67a169b0bb, which is the sha256 of `8` plus a newline (8 `--- PASS` lines), the same hash every earlier pass recorded.
- **Row 4** (2026-10-30): `deskinbox html /tmp/inbox-check.html medici-finance/assay && ! grep -q -e 'url(' -e '<script' -e ' src=' /tmp/inbox-check.html` — expected exit 0 with no external reference; observed exit 0, and as supplemental checks the page written with mode 0600, zero hits for `url(`, `<script`, ` src=`, `@import`, `<link`, `<img` and `<iframe`, all 169 hrefs issue links on the target repo, one inline SVG, and the Flow h2 present.
- **Row 7** (2026-10-30): `grep -c 'deskinbox' plugins/assay/commands/inbox.md plugins/assay/skills/ask-decision/SKILL.md` — expected counts `>=` windows-port/13's own (11 and 5 at b3fe2a1c7900, per the earlier passes); observed inbox.md 37 and SKILL.md 11, and "not yet ported" in neither file.
- **Row 9** (2026-10-30): `statusgen --root . --consumers windows-port/15; echo $?` — expected `0`; observed `0`, vacuous on merged main as earlier passes recorded.
- **Row 8** (2026-10-30): `deskinbox flow medici-finance/assay; echo rc=$?` paired with the bash oracle — expected the bottleneck line and per-stage counts to agree between the two tools; observed agreement, but held could-not-check (open issue medici-finance/assay#3569). The witness lifts only the first code span and its trailing `echo` sets the exit, so its pass credits the exit code only. Supplemental, no credit: both commands ran back to back from the home (18:31:25Z to 18:34:51Z) and exited rc=0. Both show intake 0, todo 268 (queue 91 / 8 slots = 11.38), in-progress 3, review n/a, implemented 128 (queue 29 / 6 = 4.83), verified 45 and done 109, and the same `bottleneck (largest queue/slots ratio): none named   read 2 of 4 stages` line. The outputs differ only in the asOf line, the program name and the Go binary's configuration echo; the review depth read was could-not-check in both, with the same forge error text.
- **Row 10** (2026-10-30): `statusgen --root . --lint` — expected `0` PROBLEMs; observed exit 1 in the closed container bracket, with the single PROBLEM on desktools-v2/65 quoted above and none on this brief. Held could-not-run on the whole-tree lint (open issue medici-finance/assay#4823), not a deliverable failure.

Fail-first: not applicable. The brief's four risk answers are all no, and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so `statusgen verifyrun --fail-first` selects no row to run at base.

Enumerated over flow.go, flowhtml.go, html.go and format.go at this main (line numbers unchanged since 558f3e56d95e): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099 and html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190 and flow.go:1111; stagedefs @ flow.go:465-472; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77. Ranked last, with no derivation needed: the layout constants and the display string, both reversible by an edit and a redeploy.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers; any other base name is refused after a case-insensitive `.exe` strip (flow.go:95).
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader (observed 0600 on row 4's page).
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — the brief's 7-stage model, entry for entry; rows 2 and 3 hold it against the oracle.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string held only by parity with the oracle's same text; question open at medici-finance/assay#4130.

**VERIFY: BLOCKED** — rows_passed 8 / rows_total 10 at 5fdae0d07b58. Met: rows 1–7 and 9 by the host execution witness. Could-not-check: row 8, whose witness credits only the exit code (medici-finance/assay#3569), and row 10 (check:ci), whose closed container-netns bracket (verdict=match) records exit 1 from the whole-tree lint, red only on desktools-v2/65 (medici-finance/assay#4823). No acceptance obligation of this brief was observed to fail. Gate is model and all four risk answers are no. Next actors: the driver for row 8 (re-authoring a Verify command is an acceptance amendment, per medici-finance/assay#3569); for row 10, a re-run once medici-finance/assay#4823 clears the lint on main.
### Non-implementer verifier run — 2026-11-13 claude-opus-5-5 verifier at f9c836b11e51 (rows 1–7, 9 and 10 in a closed container bracket; rows 1 and 8 host witness)

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, attestation record medici-finance/assay#6400, binding run 8786850c4a05, source f9c836b11e51) before any row. Detached home at merged main f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e. Host darwin/arm64, go1.27.4, git 2.56.1, jq-1.8.2; installed statusgen v1.0.83. Since 5fdae0d07b58 the Verify table was re-authored (commits de5984ff6, b31a92bb4 and 530e5e0eb): each row now gates on its own output, row 8 diffs the two tools' stage blocks through the bottleneck line (the re-authoring medici-finance/assay#3569 asked for), and row 10 gates only on PROBLEM lines naming this brief. The deliverable changes since then are one call in the deskinbox detail.go (the issue read now names its kind, so a GitLab issue and merge request with the same number stay apart), a wire-shape test, and 22 lines of live-walk notes in the ask-decision skill. flow.go, flowhtml.go, html.go and format.go are byte-unchanged, so every line number cited below is unchanged.

One attempt, credited, 2026-11-13T06:23:29Z to 06:30:29Z. Rows 1–7, 9 and 10 ran through the pinned statusgen v1.0.83 `verifyrun --rows 1,2,3,4,5,6,7,9,10` inside one closed admission bracket, in the published verify-runner v1.0.83 image by digest (linux/arm64, go1.27.3, git 2.56.0, jq-1.6), with `--network none`, a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, a read-only module cache and no GIT_CONFIG_GLOBAL. The home, its git directory, the admission receipt and a copy of the operator roster were mounted read-only; only a scratch output directory was writable. Row 8 was left out of the bracket because it needs live statusgen and deskboard reads of the forge, which a network-off container cannot make. Rows 1 and 8 then ran on the host through `statusgen verifyrun --rows 1,8`, in the same attempt.

#### Rows 1–7, 9 and 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open at 06:23:45Z, container run 06:23:55Z to 06:24:57Z, host close at 06:25:22Z (rc=0); `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6400 run=8786850c4a0585b4ce1981658b435e9298423c0c33213c9c28aef22efbb5725e source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8786850c4a0585b4ce1981658b435e9298423c0c33213c9c28aef22efbb5725e source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:0eaf6e9135861e80078473d61643899265d5e5db51fb26deb28a3da2df1acc71 opened=2026-11-13T06:23:45Z closed=2026-11-13T06:25:22Z before=receipt after=check-verifier

Row 1's container result is a real `fail exit=1` with empty output, and it is an image gap, not a deliverable defect. A diagnosis run in the same image with the same flags after the bracket closed (06:25:31Z to 06:25:45Z, no acceptance credit) ran the row's `go vet` and `go test` without the grep chain: vet was clean, and the package failed only in TestParityWalk (nine subtests) and TestParityHTMLLoginShapes, each with `jq: error: scan/2 is not defined`. The image ships jq-1.6, which lacks the two-argument `scan` the oracle's jq program uses. This gap is already triaged under medici-finance/assay#4683 (see medici-finance/assay#6382). Rows 2 and 3 run the flow and html parity tests in the same container and pass. Row 1 was therefore re-run on the host (jq-1.8.2) in the same attempt as a class check, and that host witness below is the row's last and credited one.

The first `--close-bracket`, issued from outside the home, was refused with a message that named the same brief path twice as a mismatch; the same command issued from inside the home closed the bracket (rc=0). The refusal reads as a working-directory-relative path comparison and changes nothing in the witness.

#### Rows 1 and 8 — host execution witness

Verification-Attestation: medici-finance/assay#6400 run=8786850c4a0585b4ce1981658b435e9298423c0c33213c9c28aef22efbb5725e source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

Envelope for rows 1 and 8: the same home under the normal HOME, with the real Go build and module caches; forge reads under the verifier App identity; host run 06:27:04Z to 06:30:29Z. The table above is the tool's own output, left as written. Every Runner cell names the roster principal. After the run, `git status --porcelain` in the home showed only this brief's Evidence edit.

Hand-run reading of each witnessed row against its Expect (output hashes checked against the printed values):

- **Row 1** (host): expected exit 0 with vet clean, the whole package green, and both end-to-end tests passing; observed exit 0, hash 14a88e387932, the two `--- PASS:` lines for TestRunHTMLEndToEnd and TestRunFlowEndToEnd. The full log has 54 top-level PASS lines, 0 FAIL and `ok`, and includes TestParityWalk and TestParityHTMLLoginShapes. Expect met.
- **Row 2**: expected `>= 1`; observed exit 0, hash 53c234e5e847, which is `2` plus a newline (TestParityFlow and TestParityFlowText). Expect met.
- **Row 3**: expected the TestParityHTML PASS line; observed exit 0, hash 3995238488b3. Expect met.
- **Row 4**: expected exit 0 from the three self-contained-page tests; observed exit 0, hash 9018d6bd4e0d. Expect met.
- **Row 5**: expected exactly one non-comment shipping exec site, `exec.Command(bin, args...)`, and the resolver test passing; observed exit 0, hash ea7588e327f2. The one site is flow.go:194. Expect met.
- **Row 6**: expected a windows/amd64 build carrying `main.runHTML` and `main.runFlow`; observed exit 0, hash e7847b009ace. Expect met.
- **Row 7**: expected counts `>=` windows-port/13's own (11 and 5) with both verbs named and no "not yet ported" note; observed exit 0, hash 58eab5f0e84f, and by hand inbox.md 37 and SKILL.md 11, with "not yet ported" in neither file. Expect met.
- **Row 8** (host): expected the stage block through the bottleneck line to agree between the Go reader and the bash oracle; observed exit 0, hash 919d45e7a5a4. The witness credits the exit status, and in the re-authored row that status is the `diff` of the two stage blocks, so the agreement is now gated, not inferred. By hand both blocks read intake 0, todo 273 (queue 78 / 8 slots = 9.75), in-progress 3, review n/a, implemented 147 (queue 20 / 6 = 3.33), verified 50 and done 117, then `bottleneck (largest queue/slots ratio): none named   read 2 of 4 stages`. The review depth read was could-not-check in both runs with the same forge error (the reviewer queue of one sibling repo is outside this identity's reach). The two reads were 06:27:12Z and 06:30:29Z, not the same instant, and the counts still agree. Expect met.
- **Row 9**: expected `summary: 3 corroborated, 0 disproved, 0 unchecked`; observed exit 0, hash eb83bee2fcf6, the line `summary: 3 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing`, confirmed by a host rerun with no credit. Expect met.
- **Row 10**: expected the whole-tree lint to reach its `LINT:` line with no PROBLEM naming windows-port/15; observed exit 0, hash e94540d2ec8c, `LINT: FAIL 3 problem(s)`. A supplemental host lint at the same commit (06:31:27Z to 06:32:22Z, no credit) printed the same hash. Its three PROBLEMs name desk-tools/37, desktools-v2/65 and forge-neutral/54 (the closure-lint class, medici-finance/assay#4823); windows-port/15 appears only in two ordering-gate NOTICEs from the stream README. Expect met.

Fail-first, by static read only: all eight test functions the rows name (TestRunHTMLEndToEnd, TestRunFlowEndToEnd, TestParityFlow, TestParityFlowText, TestParityHTML, TestSelfContainedPage, TestRunFlowHTML_WritesSelfContainedFile, TestResolveFlowBin_OverrideBoundToReaderName) are absent at the base e70bc86474f9 and present once each at this main, and the base package has no html or flow source. Rows 1–6 therefore exit non-zero at base by construction. No base checkout was executed.

Enumerated over flow.go, flowhtml.go, html.go and format.go at this main (line numbers unchanged since 5fdae0d07b58): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099 and html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190 and flow.go:1111; stagedefs @ flow.go:465-472; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77; the sole exec site @ flow.go:194. Ranked last, with no derivation needed: the layout constants and the display string, both reversible by an edit and a redeploy.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers; any other base name is refused after a case-insensitive `.exe` strip (flow.go:95), and row 5 holds both the single exec site and the resolver test.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader.
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — the brief's 7-stage model, entry for entry; rows 2, 3 and 8 hold it against the oracle.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string held only by parity with the oracle's same text; question open at medici-finance/assay#4130.

Cited issues, read 2026-11-13 as the verifier App: medici-finance/assay#3569, #4823, #4683, #6382 and #4130 are open; #6400 is the closed attestation record. This verifier made no code change and filed no issue. Its only forge writes are the dispatch claim, this Evidence landing, its outcome record and the draft PR that carries them.

**VERIFY: PASS** — rows_passed 10 / rows_total 10 at f9c836b11e51. Rows 2–7, 9 and 10 meet their Expect in one closed, network-off admission bracket (bracket digest verdict=match); rows 1 and 8 meet theirs on the host in the same attempt, row 1 after its container run hit the image's jq-1.6 gap (medici-finance/assay#4683). Row 8's re-authored diff now gates the flow parity that medici-finance/assay#3569 held open. Gate is model and all four risk answers are no; one display string stays NAMED, NOT DERIVED (medici-finance/assay#4130). No deliverable defect found. The verified flip is held while the closure lint is red on other briefs (medici-finance/assay#4823); status stays implemented.
### Non-implementer verifier run — 2026-12-01 claude-opus-5-5 verifier at afc01d2f9a24 (rows 1 and 8 host witness; rows 2–7, 9 and 10 in a closed container bracket)

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, attestation record medici-finance/assay#7938, binding run 274b0a1108ac, source afc01d2f9a24, tier strong) before any row. Detached home at merged main afc01d2f9a2450a9ae6bbafa67fe36e7640178ff. Host darwin/arm64, go1.27.4, git 2.56.1, jq-1.8.2; installed statusgen v1.0.96. Every row was run again here; no result is carried from an earlier run. Since 77ff0f2222a2 the Verify section is byte-identical, and the deliverables (the deskinbox package, `plugins/assay/commands/inbox.md`, the ask-decision skill, `plugins/assay/scripts/assay-inbox.sh` and the changelog) are unchanged, so every line number cited below is unchanged.

Two attempts. Attempt 1, 2026-12-01T01:30:12Z to 01:30:35Z, ran rows 1 and 8 on the host through `statusgen verifyrun --rows 1,8` under the admitted row environment (an empty row HOME, per medici-finance/assay#7103), with the Git environment emptied of global and system config. It has no bracket, so no credit check applies to it: uncredited, credit-unchecked. Attempt 2 ran rows 2–7, 9 and 10 through the pinned statusgen v1.0.96 `verifyrun --sandbox=container-netns --rows 2,3,4,5,6,7,9,10` inside one closed admission bracket (opened 01:35:17Z, closed 01:38:25Z, `--bracket-digest` verdict=match), in the published verify-runner image by digest sha256:5cc2c4576396 (statusgen v1.0.96, linux/arm64, go1.27.4, git 2.56.1, jq-1.6), with `--network none`, a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, the bracket's read-only module cache and roster copy, and no GIT_CONFIG_GLOBAL. The home, its git directory and the admission receipt were mounted read-only; only a scratch output directory was writable. Row 1 is host-only because the image's jq-1.6 lacks the two-argument `scan` the oracle uses (medici-finance/assay#4683); row 8 is host-only because it reads the live forge. `statusgen verifyrun --bracket-digest --witness <this brief, absolute> --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff`, run in the home at 01:45:40Z, after this Evidence was written and before any landing, printed for this bracket `bracket=L639 header=L625 … verdict=match … credit=not-credited` with the reason `provenance: L625 differs from HEAD; an uncommitted line has no author`. Once this Evidence was committed to its Evidence branch, the same check on a clean checkout of the branch tip f6d2c0e34a95 printed for this bracket `bracket=L638 header=L624 … verdict=match … credit=credited`. Attempt 2 is therefore recorded credited, as the tool printed; the same check on the standalone witness file printed `credit=could-not-check` (not in a git work tree). The three older brackets in this section print not-credited because their attestations name other sources.

A first `--open-bracket` at 01:34:28Z was killed from outside (exit 144) before any row ran; its partial module-cache directory refused reuse, and the bracket above was opened in a fresh directory. No row ran under the killed step, so it is not an attempt.

#### Rows 1 and 8 — host execution witness

Verification-Attestation: medici-finance/assay#7938 run=274b0a1108ac4af8cb6de9a2de607fa375572cb518e9b27e54b81fa4f88a90e4 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

#### Rows 2–7, 9 and 10 — container execution witness (closed bracket)

Tree-Digest: sha256:45768eaf443c14704e04bbc0c6ced98b7db4545599df3dd23ce777a71384a09b
Container-Image: sha256:5cc2c4576396265dd709999e3d87a8293a6b2192816ba53d5efc15b1d1092228
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7938 run=274b0a1108ac4af8cb6de9a2de607fa375572cb518e9b27e54b81fa4f88a90e4 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=274b0a1108ac4af8cb6de9a2de607fa375572cb518e9b27e54b81fa4f88a90e4 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff tree=sha256:45768eaf443c14704e04bbc0c6ced98b7db4545599df3dd23ce777a71384a09b witness=sha256:05e4b76fba82485f00796bc91a2d96aed3d43d8d7c7e653c09b410e1d3f87395 opened=2026-12-01T01:35:17Z closed=2026-12-01T01:38:25Z before=receipt after=check-verifier

Envelope: the host table and the container table above are the tool's own output, left as written. Every Runner cell names the roster principal. After both attempts, `git status --porcelain` in the home showed only this brief's Evidence edit. `statusgen verifyrun --check` on this brief prints `8 pass, 2 fail, 0 could-not-run/missing (of 10 Verify rows)` and exits 1: it reads row 8 as fail because its witness records exit 1. A shell exit cannot separate "the reader refused" from "the stage blocks differ" (rule 37 calls could-not-run a lower bound), so the hand reading below grades row 8 could-not-run on the evidence that the Go reader refused before any read.

Hand-run reading of each witnessed row against its Expect (output hashes checked against the printed values where the output is recomputable):

- **Row 1** (host, attempt 1): expected exit 0 with vet clean, the whole package green and both end-to-end tests passing; observed `pass exit=0`, hash 14a88e387932, the two `--- PASS:` lines for TestRunHTMLEndToEnd and TestRunFlowEndToEnd. Expect met. A diagnosis in the image after the bracket closed (01:38:38Z to 01:40:20Z, no credit) failed only TestParityWalk and TestParityHTMLLoginShapes, each with `jq: error: scan/2 is not defined` (jq-1.6, medici-finance/assay#4683), which is why the row runs on the host.
- **Row 2**: expected `>= 1`; observed `pass exit=0`, hash 53c234e5e847, which is `2` plus a newline (TestParityFlow and TestParityFlowText). Expect met.
- **Row 3**: expected the TestParityHTML PASS line; observed `pass exit=0`, hash baccf10f1c88 (the line carries the test's duration, so the hash moves between runs). Expect met.
- **Row 4**: expected exit 0 from the three self-contained-page tests; observed `pass exit=0`, hash 9018d6bd4e0d. Expect met.
- **Row 5**: expected exactly one non-comment shipping exec site and the resolver test passing; observed `pass exit=0`, hash ea7588e327f2. The one site is `cmd := exec.Command(bin, args...)` at flow.go:194. Expect met.
- **Row 6**: expected a windows/amd64 build carrying `main.runHTML` and `main.runFlow`; observed `pass exit=0`, hash 0ef44d114524 (the nm lines carry addresses). Expect met.
- **Row 7**: expected counts `>=` windows-port/13's own (11 and 5) with both verbs named and no "not yet ported" note; observed `pass exit=0`, hash 8fb873a71531, and by hand `deskinbox` occurs on 33 lines of inbox.md and 14 of the ask-decision SKILL.md, with "not yet ported" in neither file. Expect met.
- **Row 8** (host, attempt 1): **could-not-run**. The witness records `fail exit=1` with empty output (e3b0c44298fc). The row's Expect says it needs live statusgen/deskboard binaries and a live minted token, and reads could-not-check with a reason otherwise. The admitted host row runs with an empty HOME and no forge credential. A probe with the same row command in the same environment shape (01:30:49Z to 01:31:08Z, no credit) showed the Go reader refusing before any read: `assay-config: REFUSED — no roster configured`, exit 6, empty stdout, so the awk/diff chain had nothing to compare. No verdict was produced on the parity claim. Cause: environment, tracked at medici-finance/assay#7103 (admitted host rows get an empty HOME, so roster-reading tools refuse). A second probe outside the admitted envelope (01:40:31Z to 01:45:53Z, normal HOME and the verifier App's minted read token, no credit) ran the same command to the end: both tools exited 0, both stage blocks read intake 0, todo 270 (queue 234 / 8 slots = 29.25), in-progress 2, review n/a, implemented 179 (queue 22 / 6 = 3.67), verified 51 and done 122, then `bottleneck (largest queue/slots ratio): none named   read 2 of 4 stages`, and the diff was empty (chain exit 0). That points at working code, but it is not an admitted witness and earns the row nothing.
- **Row 9**: **fail**. Expected `summary: 3 corroborated, 0 disproved, 0 unchecked`, with an unchecked claim exiting non-zero; the witness records `fail exit=1`, empty output (the row prints only on success). A diagnosis in the same image with the same flags (01:38:38Z to 01:40:20Z, no credit) ran the row's two steps apart: the ancestor check exited 0, and `--consumers` printed `summary: 2 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. The UNCHECKED entry is this brief's own self-route for `plugins/assay/scripts/assay-inbox.sh` (kept as the parity oracle until windows-port/14 retires it), which the delivery leaves untouched. Statusgen commit d9083c3a285d (medici-finance/assay#4560) stopped corroborating an untouched self-route after the 2026-11-13 pass. The row ran and contradicted its Expect, so it is `fail` (brief-rules rule 37). Nothing is disproved and the port is unchanged; the cause is the check definition, tracked at medici-finance/assay#7770 (a reviewed re-baseline of row 9's Expect).
- **Row 10**: expected the whole-tree lint to reach its `LINT:` line with no PROBLEM naming windows-port/15; observed `pass exit=0`, hash f8c8d45f8129, which is `LINT: FAIL 5 problem(s)` plus a newline. The diagnosis lint's five PROBLEMs name agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65 and forge-neutral/54, each `--acceptance-forge is required` (the closure-lint class, medici-finance/assay#4823); windows-port/15 appears only in two ordering-gate NOTICEs from the stream README. Expect met. The row asks for one brief's PROBLEMs, not a clean repo-wide lint, so rule 51 does not apply to it.

Fail-first, by static read only: all eight test functions the rows name (TestRunHTMLEndToEnd, TestRunFlowEndToEnd, TestParityFlow, TestParityFlowText, TestParityHTML, TestSelfContainedPage, TestRunFlowHTML_WritesSelfContainedFile, TestResolveFlowBin_OverrideBoundToReaderName) are absent at the base e70bc86474f9 and present once each at this main, and the base package has no html or flow source. Rows 1–6 therefore exit non-zero at base by construction. No base checkout was executed.

Enumerated over flow.go, flowhtml.go, html.go and format.go at this main (each line re-read at afc01d2f9a24): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099 and html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190 and flow.go:1111; stagedefs @ flow.go:465-472; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77; the sole exec site @ flow.go:194. Ranked by consequence: the exec-site scope and binary allow-list first, the page's file mode second, the stage model third; ranked last, with no derivation needed, the layout constants and the display string, both reversible by an edit and a redeploy.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers; any other base name is refused after a case-insensitive `.exe` strip (flow.go:95), and row 5 holds both the single exec site and the resolver test.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader.
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — the brief's 7-stage model, entry for entry; rows 2 and 3 hold it against the oracle.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string held only by parity with the oracle's same text; question open at medici-finance/assay#4130.

Cited issues, read 2026-12-01 as the verifier App: medici-finance/assay#7770, #7103, #4683, #4560, #4823 and #4130 are open; #7938 is the closed attestation record. This verifier made no code change and filed no issue.

**VERIFY: FAIL** — rows_passed 8 / rows_total 10 at afc01d2f9a24. Met: rows 2–7 and 10 in one closed, network-off admission bracket (verdict=match), and row 1 on the host. Failed: row 9, which ran and printed `2 corroborated, 0 disproved, 1 unchecked` against a pinned `3/0/0`; the cause is its check definition after medici-finance/assay#4560, and the re-baseline is tracked at medici-finance/assay#7770. Could-not-run: row 8, because the admitted host row has no roster or forge credential (environment, medici-finance/assay#7103). No deliverable defect found; nothing is disproved. Gate is model and all four risk answers are no; one display string stays NAMED, NOT DERIVED (medici-finance/assay#4130). Status stays implemented.

### Non-implementer verifier run — 2026-12-03 claude-opus-5-5 verifier at 8d4c6d5088dd (rows 1 and 8 host witness; rows 2–7, 9 and 10 in a closed container bracket)

Fresh non-implementer pass, admitted by `deskdispatch --check-verifier` (rc=0, attestation record medici-finance/assay#8250, binding run 88179244c44b, source 8d4c6d5088dd, tier strong) before any row. Detached home at merged main 8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb. Host darwin/arm64, go1.27.4, git 2.56.1, jq-1.8.2; installed statusgen v1.0.97. Every row was run again here; no result is carried from an earlier run. Since afc01d2f9a24 the Verify section is byte-identical. In the deliverables, flow.go, flowhtml.go and format.go are unchanged; html.go, main.go and walk.go changed only their diagnostic print lines (the `fmt.Fprintf` calls now discard the return and route the error through `diagText`); inbox.md and the ask-decision SKILL.md each gained one prose line. Every line number cited below was re-read at this main.

Two attempts. Attempt 1 ran rows 2–7, 9 and 10 through the pinned statusgen v1.0.97 `verifyrun --sandbox=container-netns --rows 2,3,4,5,6,7,9,10` inside one closed admission bracket (opened 14:23:22Z, container step 14:29:34Z to 14:32:27Z, closed 14:32:38Z, `--bracket-digest` verdict=match), in the published verify-runner image by digest sha256:06f160b2470a (statusgen v1.0.97, linux/arm64, go1.27.4, git 2.56.1, jq-1.6). It ran with `--network none`, a read-only root filesystem, all capabilities dropped, no-new-privileges and the host user. It also had GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, the bracket's read-only module cache and roster copy, and the Git environment emptied of global and system config. The home, its git directory and the admission receipt were mounted read-only; only a scratch output directory was writable. Attempt 2, 2026-12-03T14:33:12Z to 14:34:42Z, ran rows 1 and 8 on the host through `statusgen verifyrun --rows 1,8` under the admitted row environment, with the same emptied Git environment. Row 1 is host-only because the image's jq-1.6 lacks the two-argument `scan` the oracle uses (medici-finance/assay#4683); row 8 is host-only because it reads the live forge. Attempt 2 has no bracket, so no credit check applies to it: uncredited, credit-unchecked. Credit for attempt 1 is read by `statusgen verifyrun --bracket-digest --witness <this brief> --credit --source 8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb` after the landing commit; before landing it reads not-credited (the lines are uncommitted), and on the standalone witness file it printed `credit=could-not-check` (not in a git work tree).

#### Rows 1 and 8 — host execution witness

Verification-Attestation: medici-finance/assay#8250 run=88179244c44b920abfe2e83fffe39394100a2f9ee608ae3495d1159ea43256e5 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong

#### Rows 2–7, 9 and 10 — container execution witness (closed bracket)

Tree-Digest: sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8250 run=88179244c44b920abfe2e83fffe39394100a2f9ee608ae3495d1159ea43256e5 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=88179244c44b920abfe2e83fffe39394100a2f9ee608ae3495d1159ea43256e5 source=8d4c6d5088ddf2c1b3763a4e7b7671fcb48c40bb tree=sha256:0bdb76c1fe1b07dea6094cc1c7c8ff609aee3c3c6330fba9a62bfe3dba622ca6 witness=sha256:0137b501ea89b160578b2f417cbec39a566422caec99cec154318251eae8f438 opened=2026-12-03T14:23:22Z closed=2026-12-03T14:32:38Z before=receipt after=check-verifier

Envelope: the host table and the container table above are the tool's own output, left as written. Every Runner cell names the roster principal. After both attempts, `git status --porcelain` in the home showed only this brief's Evidence edit. `statusgen verifyrun --check` on this brief reads row 8 as fail because its witness records exit 1. A shell exit cannot separate "the reader refused" from "the stage blocks differ" (rule 37 calls could-not-run a lower bound), so the hand reading below grades row 8 could-not-run on the evidence that the Go reader refused before any read.

Hand-run reading of each witnessed row against its Expect (output hashes checked against the printed values where the output is recomputable):

- **Row 1** (host, attempt 2): expected exit 0 with vet clean, the whole package green and both end-to-end tests passing; observed `pass exit=0`, hash 14a88e387932, the two `--- PASS:` lines for TestRunHTMLEndToEnd and TestRunFlowEndToEnd. Expect met.
- **Row 2**: expected `>= 1`; observed `pass exit=0`, hash 53c234e5e847, which is `2` plus a newline (TestParityFlow and TestParityFlowText). Expect met.
- **Row 3**: expected the TestParityHTML PASS line; observed `pass exit=0`, hash 56e0d053d594 (the line carries the test's duration, so the hash moves between runs). Expect met.
- **Row 4**: expected exit 0 from the three self-contained-page tests; observed `pass exit=0`, hash 9018d6bd4e0d. Expect met.
- **Row 5**: expected exactly one non-comment shipping exec site and the resolver test passing; observed `pass exit=0`, hash ea7588e327f2. The one site is `cmd := exec.Command(bin, args...)` at flow.go:194. Expect met.
- **Row 6**: expected a windows/amd64 build carrying `main.runHTML` and `main.runFlow`; observed `pass exit=0`, hash d30aae8eee97 (the nm lines carry addresses, so the hash moves between builds). Expect met.
- **Row 7**: expected counts `>=` windows-port/13's own (11 and 5) with both verbs named and no "not yet ported" note; observed `pass exit=0`, hash 8fb873a71531, and by hand `deskinbox` occurs on 33 lines of inbox.md and 14 of the ask-decision SKILL.md, with "not yet ported" in neither file. Expect met.
- **Row 8** (host, attempt 2): **could-not-run**. The witness records `fail exit=1` with empty output (e3b0c44298fc). The row's Expect says it needs live statusgen/deskboard binaries and a live minted credential, and reads could-not-check with a reason otherwise. The admitted host row runs with an empty HOME and no forge credential. A probe of the row's Go reader in the same environment shape (14:34:48Z to 14:34:49Z, no credit) showed it refusing before any read: `assay-config: REFUSED — no roster configured`, exit 6, empty stdout, so the awk/diff chain had nothing to compare. No verdict was produced on the parity claim. Cause: environment, tracked at medici-finance/assay#7103 (admitted host rows get an empty HOME, so roster-reading tools refuse). No probe outside the admitted envelope was run in this pass.
- **Row 9**: **fail**. Expected `summary: 3 corroborated, 0 disproved, 0 unchecked`, with an unchecked claim exiting non-zero; the witness records `fail exit=1`, empty output (the row prints only on success). A diagnosis on the host after the bracket closed (14:32:51Z to 14:32:53Z, the same statusgen v1.0.97, no credit) ran the row's two steps apart: the ancestor check exited 0, and `--consumers` printed `summary: 2 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. The UNCHECKED entry is this brief's own self-route for `plugins/assay/scripts/assay-inbox.sh` (kept as the parity oracle until windows-port/14 retires it), which the delivery leaves untouched. The row ran and contradicted its Expect, so it is `fail` (brief-rules rule 37). Nothing is disproved and the port is unchanged; the cause is the check definition after medici-finance/assay#4560, and the re-baseline of row 9's Expect is tracked at medici-finance/assay#7770.
- **Row 10**: expected the whole-tree lint to reach its `LINT:` line with no PROBLEM naming windows-port/15; observed `pass exit=0`, hash f8c8d45f8129, which is `LINT: FAIL 5 problem(s)` plus a newline. A diagnosis lint on the host (14:35:18Z to 14:37:15Z, no credit) lists five PROBLEMs naming agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65 and forge-neutral/54, each `--acceptance-forge is required` (the closure-lint class, medici-finance/assay#4823); windows-port/15 appears only in two ordering-gate NOTICEs from the stream README. Expect met. The row asks for one brief's PROBLEMs, not a clean repo-wide lint, so rule 51 does not apply to it.

Fail-first, by static read only: all eight test functions the rows name (TestRunHTMLEndToEnd, TestRunFlowEndToEnd, TestParityFlow, TestParityFlowText, TestParityHTML, TestSelfContainedPage, TestRunFlowHTML_WritesSelfContainedFile, TestResolveFlowBin_OverrideBoundToReaderName) are absent at the base e70bc86474f9 and present once each at this main, and the base package has no html or flow source. Rows 1–6 therefore exit non-zero at base by construction. No base checkout was executed.

Enumerated over flow.go, flowhtml.go, html.go and format.go at this main (each line re-read at 8d4c6d5088dd): resolveFlowBin want statusgen/deskboard @ flow.go:1094,1099 and html.go:171,176; ASSAY_STATUSGEN / ASSAY_DESKBOARD @ flow.go:48-49; `.exe` strip length 4 @ flow.go:95; WriteFile 0o600 @ html.go:190 and flow.go:1111; stagedefs @ flow.go:465-472; layout 116/36/152/66/132/96 @ flowhtml.go:58-63; commandNotDerivable @ format.go:77; the sole exec site @ flow.go:194. Ranked by consequence: the exec-site scope and binary allow-list first, the page's file mode second, the stage model third; ranked last, with no derivation needed, the layout constants and the display string, both reversible by an edit and a redeploy.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers; any other base name is refused after a case-insensitive `.exe` strip (flow.go:95), and row 5 holds both the single exec site and the resolver test.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only is the smallest exposure that still serves its reader.
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — the brief's 7-stage model, entry for entry; rows 2 and 3 hold it against the oracle.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string held only by parity with the oracle's same text; question open at medici-finance/assay#4130.

Cited issues, read 2026-12-03 as the verifier App: medici-finance/assay#7770, #7103, #4683, #4823 and #4130 are open; #4560 is closed; #8250 is the closed attestation record. This verifier made no code change and filed no issue.

**VERIFY: FAIL** — rows_passed 8 / rows_total 10 at 8d4c6d5088dd. Met: rows 2–7 and 10 in one closed, network-off admission bracket (verdict=match), and row 1 on the host. Failed: row 9, which ran and printed `2 corroborated, 0 disproved, 1 unchecked` against a pinned `3/0/0`; the cause is its check definition after medici-finance/assay#4560, and the re-baseline is tracked at medici-finance/assay#7770. Could-not-run: row 8, because the admitted host row has no roster or forge credential (environment, medici-finance/assay#7103). No deliverable defect found; nothing is disproved. Gate is model and all four risk answers are no; one display string stays NAMED, NOT DERIVED (medici-finance/assay#4130). Status stays implemented.

Tree-Digest: sha256:f7e811632c57e63acf680081c7cb26586dd7a82bae3427c44a63105e9e09e2d1
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9314 run=917804a189c87db4593fcff498138e06d374ccc9f3dcdb005f9c975444efca4d source=5ba14d5c4bbea97c4fce7d20dc6994bebdb59d2b brief=docs/streams/windows-port/brief-15-inbox-html-flow-port.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=917804a189c87db4593fcff498138e06d374ccc9f3dcdb005f9c975444efca4d source=5ba14d5c4bbea97c4fce7d20dc6994bebdb59d2b tree=sha256:f7e811632c57e63acf680081c7cb26586dd7a82bae3427c44a63105e9e09e2d1 witness=sha256:02668dc1ebdbc996f70f752d215ec2cabe74fdbb8f58f1ed28703ae18bdee559 opened=2026-12-19T01:34:23Z closed=2026-12-19T01:46:48Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Fresh non-implementer pass on 2026-12-19, at merged main 5ba14d5c4bbea97c4fce7d20dc6994bebdb59d2b, model claude-opus-5-5, tier strong. Before any row, `deskdispatch --check-verifier` admitted the run (rc=0, attestation record medici-finance/assay#9314, binding run 917804a189c8, source 5ba14d5c4bbe). The host is darwin/arm64 with git 2.56.1; the installed statusgen is v1.0.104. The Verify section is the version-2 table, which changes row 9 under the 2026-12-15 amendment. `deskpathguard rederive` listed 10 rows, all from-base, with 0 author-added. Its base is this main, because the home sits at origin/main. Every row result below comes from this run; none is carried over from an earlier Evidence entry. The deliverable sources flow.go, flowhtml.go, html.go, format.go, main.go and walk.go are byte-identical to 8d4c6d5088dd. Since then, inbox.md and the ask-decision SKILL.md each changed one prose line, and the oracle script assay-inbox.sh changed (25 lines, after the delivery).

One attempt. Rows 2–7, 9 and 10 ran through `statusgen verifyrun --sandbox=container-netns --rows 2,3,4,5,6,7,9,10` inside one closed admission bracket:
- opened 01:34:23Z, container step 01:41:23Z to 01:44:18Z, closed 01:46:48Z;
- `--bracket-digest` printed verdict=match, span-lines=tree-digest:1,container-image:1,attestation:1;
- image: the pinned verify-runner, by digest sha256:41fdda8a038c (statusgen v1.0.104, linux/arm64, go1.27.4, git 2.56.1, jq-1.6).

The container ran with `--pull never --network none --read-only`, all capabilities dropped, no-new-privileges and the host user. It used the bracket's read-only module cache, roster copy and git-history copy, with GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly, a /tmp tmpfs as HOME, and Git global and system config emptied. The home and the receipt were mounted read-only. Rows 1 and 8 were left out by `--rows` and did not execute.

Reading of each row against its Expect:

- **Row 1**: could-not-run, no witness verdict. The row runs the whole deskinbox package. That package includes windows-port/13's format parity tests, which run the oracle's jq program, and that program uses two-argument `scan`. The pinned image ships jq-1.6, which has no `scan/2`. A probe in the same image printed `jq: error: scan/2 is not defined`. In this lane the row cannot reach its verdict. This dispatch names no host lane. The runner gap is tracked at medici-finance/assay#6547.
- **Row 2**: pass, exit 0, hash 53c234e5e847. The hash is that of `2` plus a newline, so TestParityFlow and TestParityFlowText both passed. Expect `>= 1` met.
- **Row 3**: pass, exit 0, hash 0acb6475722d, the TestParityHTML PASS line. Expect met.
- **Row 4**: pass, exit 0, hash 9018d6bd4e0d. TestSelfContainedPage, TestRunFlowHTML_WritesSelfContainedFile and TestRunHTMLEndToEnd all passed. Expect met.
- **Row 5**: pass, exit 0, hash ea7588e327f2. The package has one non-comment shipping exec site, `cmd := exec.Command(bin, args...)` at flow.go:194, and the resolver test passed. Expect met.
- **Row 6**: pass, exit 0, hash 0c3c7a6e367b. The windows/amd64 build carries `main.runHTML` and `main.runFlow`. The nm lines carry addresses, so this hash changes between builds. Expect met.
- **Row 7**: pass, exit 0, hash 8fb873a71531. Both files name `deskinbox html` and `deskinbox flow`, and neither contains "not yet ported". A count after the bracket closed, in the same image with no credit, found `deskinbox` on 33 lines of inbox.md and 14 lines of the ask-decision SKILL.md. windows-port/13's counts were 11 and 5. Expect met.
- **Row 8**: could-not-run, no witness verdict. The row needs live statusgen and deskboard reads of the forge and a live minted credential. The row's own Expect says it reads could-not-check with a reason otherwise. The admitted container lane is network-off, and this dispatch names no host lane. On the host, admitted rows also get an empty HOME, so roster-reading tools refuse (medici-finance/assay#7103).
- **Row 9**: pass, exit 0, hash c396dbbd914c. The row checks the version-2 Expect. The ancestor and oracle-unchanged steps held. A diagnostic run after the bracket closed, in the same image with the same git-history copy and no credit, printed `summary: 2 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. The one UNCHECKED entry is the assay-inbox.sh self-route. The two grep lines hash to c396dbbd914c, the witness value. Context: the amendment section of this brief says no fresh run earns credit through the version-2 amendment until the re-baselining descriptor tool lands (medici-finance/assay#8881) and an approved acceptance transition binds row 9 (medici-finance/assay#7770). This pass row is evidence on the amended table only; it is not that transition.
- **Row 10**: pass, exit 0, hash 78bc3dbe3d17, which is `LINT: FAIL 6 problem(s)` plus a newline. The no-credit diagnostic lint in the same image and roster copy listed six PROBLEMs, each "could-not-check repository authority: origin has no single fetch URL". They name agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. The git-history copy has no origin fetch URL, so these PROBLEMs are an artefact of the lane (medici-finance/assay#4823) and are not a fail of this brief. windows-port/15 appears only in NOTICE lines: one stale-FAIL notice that this re-verify answers, and two ordering-gate prose notices from the stream README. No PROBLEM names windows-port/15. Expect met. The row asks about this brief's PROBLEMs, not for a clean repo-wide lint, so brief rule 51 does not apply.

Tally: 8 pass, 0 fail, 2 could-not-run (rows 1 and 8). All four risk answers are no, so fail-first was not required and no base run was made. No row is graded non-discriminating.

`statusgen verifyrun --check` on this brief does not give the same tally. It printed `9 pass, 1 fail, 0 could-not-run/missing (of 10 Verify rows); 0 author-added with no acceptance credit`, with `row 1: pass` and `row 8: fail — the witness records a failure`. `--check` takes the newest witness for each row across the whole Evidence section. This run has no witness for rows 1 and 8, so for those two rows it falls back to the 2026-12-03 host witness at 8d4c6d5088dd, an earlier run at a different source. That witness is not a result of this run, and this entry does not count it. For rows 2–7, 9 and 10, `--check` agrees with the tally above.

Enumeration covered flow.go, flowhtml.go, html.go and format.go at this main, every line re-read here:
- resolveFlowBin want statusgen and deskboard at flow.go:1094,1099 and html.go:171,176;
- ASSAY_STATUSGEN and ASSAY_DESKBOARD at flow.go:48-49;
- the `.exe` strip length 4 at flow.go:95;
- WriteFile mode 0o600 at html.go:190 and flow.go:1111;
- stagedefs at flow.go:465-472;
- the layout constants 116/36/152/66/132/96 at flowhtml.go:58-63;
- commandNotDerivable at format.go:77;
- the single exec site at flow.go:194.

Ranked by consequence: the exec-site scope and the binary allow-list come first, the page's file mode second, and the stage model third. The layout constants and the display string rank last. Both can be undone by an edit and a redeploy, so they need no derivation.

RISK-VALUE: DERIVED — resolveFlowBin want = "statusgen" / "deskboard" @ tools/desk/cmd/deskinbox/flow.go:1094,1099 — the brief names these two desk binaries as the only legitimate subprocess readers. Any other base name is refused after a case-insensitive `.exe` strip (flow.go:95). Row 5 checks both the single exec site and the resolver test.
RISK-VALUE: DERIVED — os.WriteFile mode = 0o600 @ tools/desk/cmd/deskinbox/html.go:190 (and flow.go:1111) — the page holds the decision queue, so owner-only access is the smallest exposure that still serves its reader.
RISK-VALUE: DERIVED — stagedefs = [intake, todo, in-progress, review, implemented, verified, done] @ tools/desk/cmd/deskinbox/flow.go:465-472 — this matches the brief's 7-stage model entry for entry, and rows 2 and 3 check it against the oracle.
RISK-VALUE: NAMED, NOT DERIVED — commandNotDerivable = "not derivable — desk to fill" @ tools/desk/cmd/deskinbox/format.go:77 — a display string that only parity with the oracle's identical text supports. The question is open at medici-finance/assay#4130.

Cited issues, read 2026-12-19 as the verifier App:
- open: medici-finance/assay#6547, medici-finance/assay#7103, medici-finance/assay#7770, medici-finance/assay#8881, medici-finance/assay#4823 and medici-finance/assay#4130;
- closed: medici-finance/assay#9314, the attestation record.

This verifier made no code change and filed no issue.

**VERIFY: BLOCKED** — 8 pass / 0 fail / 2 could-not-run of 10 at 5ba14d5c4bbe. Rows 2–7, 9 and 10 passed in one closed, network-off admission bracket with verdict=match. Row 1 could not run because the pinned image's jq-1.6 lacks `scan/2`, which the package's format parity tests need (medici-finance/assay#6547). Row 8 could not run because it needs the live forge and no host lane was available (medici-finance/assay#7103). No obligation failed and no deliverable defect was found. Row 9's credit also waits on the acceptance-transition chain for the version-2 amendment (medici-finance/assay#8881, medici-finance/assay#7770). Status stays implemented.

## Review
Gate: **model**. Reviewer's questions: (1) does the flow-model port reproduce the
could-not-check-vs-n/a distinction and the fleet-row "AT LEAST" partial-sum flag, or does a
blind reader silently read as zero anywhere? (2) is the html page genuinely self-contained
(row 4), and does it render through the SAME format builder walk.go uses, or has a second copy
of the five-part logic drifted in? (3) is every `exec.Command` site of these two modes scoped to
`statusgen`/`deskboard` only (row 5), with nothing that reaches `gh`/`jq`/`make`, and are the only
others the two that admit the driver to `deskinbox merge`?
