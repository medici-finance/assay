---
brief: assay:assay:desk-containers:16
title: "Interim mechanism for the runner-lifecycle `pause` transition — cell-scoped stop flags `STOP.cell.<cell>[.<loop>]`, honoured by the Guard for any session carrying the cell marker"
why: >-
  Pausing one cell's desks today means touching `STOP` or `STOP.<loop>` in the operator's
  config home. A house cell's home links to that same directory, so the flag also stops every
  other cell on the machine that runs a loop with that name. A `drain` or `pause` verb cannot
  be built on a switch that cannot be aimed. In the target architecture, pause is a
  transition of the one runner lifecycle and ownership contract, not a flag file. Until that
  contract ships, this brief gives the transition an interim first implementation scoped to
  one cell, enforced in the same two places the existing flags are: the loop's own check and
  the tool Guard.
wave: 7
depends: []
unblocks: ["desk-containers/18", "desk-containers/20"]
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
decision-trigger: creation
decision-issue: 4401
ruling: "https://github.com/medici-finance/assay/issues/4401#issuecomment-6399335268"
design: DR-cell-stop-flags
issues: []
schema: brief-v2
version: 3
authored: 2026-10-14 by a worker-desk fan-out session (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "Driver request 2026-10-14: a `drain <cell>` that drains the loops first and then shuts down; the driver's stated preference (relayed, pending ratification via the medici-finance/assay#2890 merge): drain/pause/resume/restart/handoff are runner-lifecycle states and transitions, with today's STOP-flag/cadence mechanism labelled interim"
  - "docs/proposals/non-ci-architecture/11-target-architecture.md §What happens to today's tools — 'loopengine, drainloop, cellctl cadence, loopadmin, graph controller → One runner lifecycle and ownership contract; reuse implementations against it'"
  - "docs/proposals/non-ci-architecture/21-cell-operator-surface.md (added by this PR) — defines the lifecycle states and transitions and maps `pause`/`resume` to this interim mechanism"
  - "tools/desk/README.md §Runtime state — `STOP` halts every loop at its next iteration boundary, `STOP.<loop-name>` halts one loop, precedence `DISABLED` > `STOP` > `STOP.<name>`, flags are not self-clearing, names resolved through `tools/desk/internal/deskkit/loopnames.go`"
  - "plugins/assay/skills/{pr-review-desk,verify-desk,worker-desk}/SKILL.md — each loop's iteration-boundary check reads `$HOME/.config/assay/STOP` and `STOP.$DESK_LOOP`; `deskkit.Guard()` enforces the same flags independently before every outward verb"
  - "docs/cellctl.md — a house cell's `home/.config/assay` is a symlink to the operator's real config home, so today's flags are machine-wide for every house cell"
  - "#2880 (PR #2884) — sets the cell marker `ASSAY_CELL` (plus `ASSAY_CELL_DIR`, `ASSAY_CELL_ROLE`) on every process cellctl launches, whether or not comms is configured; `DESK_CELL`/`DESK_ROLE` stay comms-only. The marker name is the driver's stated preference (relayed, pending ratification via the medici-finance/assay#2890 merge)"
  - "freshness-checked 2026-10-14 @ 0cb900584 (origin/main) — no cell-scoped stop flag exists; `deskkit.Guard()` knows `DISABLED`, `STOP`, `STOP.<name>`, `STOP.run.<key>` and `HEARTBEAT`"
gate-why: >-
  This changes `deskkit.Guard()`, the tool-layer kill switch every desk verb consults. The risk
  answers are all no, but the path is the suite's safety plumbing, and a stop flag that
  silently matches nothing reads as "stopped" while desks keep writing. What the human
  confirms: cell flags only ever ADD stops (never clear or outrank DISABLED, STOP or
  STOP.<loop>); cell membership comes only from the launcher-set marker; a cell flag
  whose cell name is malformed or whose loop part names no known loop is reported inert, and one whose
  cell has no registration under the reader's cells root is reported with that root named, not honoured silently; and the Guard enforces it for every loop, with the iteration check of the three loops that have one (pr-review-desk, verify-desk, worker-desk) as a second layer; intake-desk and the-desk have no iteration check yet, so for them the Guard is the only layer.
exec-tier: strong
exec-tier-why: (b) the flag is a shared value read by the Guard, three skill bodies and cellctl; (c) safety plumbing, where a silent no-op stop is the failure that unit tests miss
domain: complicated
consumers:
  - "the runner lifecycle and ownership contract (target owner of pause/resume): out-of-scope (graph-execution runtime-coordination/runner packages R2/R3; this brief is the interim adapter and is retired when that contract ships, per docs/proposals/non-ci-architecture/21-cell-operator-surface.md)"
  - "tools/desk/internal/deskkit (Guard and the stop-flag reader): follow-up desk-containers/16 (this brief)"
  - "plugins/assay/skills/{pr-review-desk,verify-desk,worker-desk}/SKILL.md iteration-boundary check (the three with an existing STOP check): follow-up desk-containers/16 (this brief; one added line each, beside the existing two)"
  - "plugins/assay/skills/{intake-desk,the-desk}/SKILL.md: out-of-scope (they have no iteration-boundary STOP check today; adding one is new loop behaviour this brief does not take on — for these two the Guard is the only layer, as it already is for STOP and STOP.<loop>)"
  - ".cursor/skills/** (generated mirror of the skill bodies): follow-up desk-containers/16 (this brief; regenerated with `deskinstall --harness cursor`, never hand-edited)"
  - "tools/desk/cmd/deskboard (STOP display, inert-name marking): follow-up desk-containers/16 (this brief; shows cell-scoped flags and marks a malformed cell name or unknown loop inert, and a cell unregistered under its cells root with that root named)"
  - "tools/desk/cmd/cellctl launch environment (`ASSAY_CELL`, `ASSAY_CELL_DIR`, `ASSAY_CELL_ROLE`): out-of-scope (#2880 / PR #2884 sets them; this brief only reads `ASSAY_CELL` and `ASSAY_CELL_ROLE`)"
  - "tools/desk/README.md §Runtime state: follow-up desk-containers/16 (this brief)"
---

# Brief 16 — Cell-scoped stop flags

## Context
files:
- `tools/desk/internal/deskkit/` — the stop-flag reader behind `Guard()`, plus tests
- `plugins/assay/skills/{pr-review-desk,verify-desk,worker-desk}/SKILL.md` — the iteration-boundary check (and the regenerated `.cursor/skills/` mirror)
- `tools/desk/internal/deskkit/skillstop_test.go` (planned) — runs the three skills' extracted iteration-boundary snippet with the Guard absent
- `tools/desk/cmd/deskboard/` — the stop display
- `tools/desk/README.md` — §Runtime state
- `changelog/desk-containers-16-cell-stop-flags.md` (planned)

facts:
- **Interim, not the design.** This is the first implementation of the lifecycle `pause` / `resume` transitions defined in amendment 21. The runner lifecycle contract replaces it, and the replacement must keep this brief's two guarantees: a pause aimed at one cell never stops another cell, and a stop only ever adds.
- New flags, in the same directory as today's: `STOP.cell.<cell>` stops every loop of that cell; `STOP.cell.<cell>.<loop>` stops one loop of that cell. `<loop>` resolves through `loopnames.go` exactly as `STOP.<loop>` does.
- A session belongs to a cell only through `ASSAY_CELL` (its role through `ASSAY_CELL_ROLE`), which #2880 sets on every launched process. `ASSAY_CELL*` are process-environment markers (constants in `tools/desk/internal/cellstop/marked.go`), never `roster.env` keys, so the fail-closed roster key schema does not apply to them. `DESK_CELL` is comms-only and is not read. A session with no marker is unaffected by cell flags. Cell flags only ever add stops; they never clear or override `DISABLED`, `STOP` or `STOP.<loop>`.
- Precedence: `DISABLED` > `STOP` > `STOP.cell.<cell>` > `STOP.<loop>` = `STOP.cell.<cell>.<loop>`. Any one present is a stop.
- **Baseline (checked 2026-10-14 @ 7bb318197):** `grep -c 'config/assay/STOP'` is 2 in pr-review-desk, verify-desk and worker-desk, and 0 in intake-desk and the-desk. Only those three loops have an iteration-boundary STOP check today, and only they gain the cell line. intake-desk and the-desk keep relying on the Guard alone, as they already do for `STOP` and `STOP.<loop>`.
- **Threat model (same OS account).** Any desk on the machine can write `STOP.cell.<other-cell>` and pause another cell, and a session can drop its own marker. Neither is an escalation over today's machine-wide `STOP`, which any desk can already write.
- Layer 1 is the loop's own iteration-boundary check in the three skill bodies above. Layer 2 is `Guard()` before every outward verb. They fail for different reasons in different components: a skill that skips its check is still refused by the Guard; a binary that predates this brief still stops at the skill check.
- A cell flag whose cell name is malformed, or whose loop part names no known loop, is reported **inert** by `deskboard` (it halts nothing), the same treatment an unknown loop name gets today. A cell flag naming a cell with no registration under the cells root **as `deskboard` resolves it** is also tagged inert, but its reason names that root and says the flag may still be live: the Guard keys on the session's marker alone, so a cell registered under another root is still stopped. It is never reported as halting nothing.
- Cell names are validated (`[a-z0-9-]`, the existing cell-name rule) before any path is built from them.

## Human decision
Should desks be stoppable one cell at a time, by adding a cell-scoped stop flag to the safety check every desk tool runs?

Today a stop switch either stops every desk on the machine or every desk with a given role, across all cells, because host cells share one settings folder. This adds a switch aimed at one cell (and one for one role in one cell). It can only add stops; it never lifts an existing stop or the master kill switch. A desk belongs to a cell only through a marker the launcher sets. A switch naming a cell with no registration under the cells root the board resolves is tagged INERT on the board, its reason naming that root and saying the cell may be registered elsewhere, rather than silently ignored.

Options:
1. **Adopt** — add both cell-scoped flags to the safety check and to the loop check of the three desks that have one. Drain and pause (brief 18) build on it.
2. **Adopt the loop check only** — desks honour the cell flag in their own loop, but the tool-level safety check is unchanged. Weaker: a desk that skips its own check keeps writing.
3. **Reject** — drain and pause use the machine-wide flags, stopping every cell's matching desks.

Default if no answer: none — blocks until answered.

**Ruled 2026-10-25: option 1, adopt**, per the driver's ruling on decision issue
medici-finance/assay#4401:
https://github.com/medici-finance/assay/issues/4401#issuecomment-6399335268
The ruling keeps the implementation already on main, delivered by medici-finance/assay#2971
(merged 2026-10-16, trailer `Brief: desk-containers/16`). The adopted design is recorded in
[DR-cell-stop-flags](../decisions/DR-cell-stop-flags.md).

## Ground rules
- NEVER git push / trigger workflows. Stop at `implemented`.
- Do not change the semantics of any existing flag.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Extend the deskkit stop reader and `Guard()` with the two cell-scoped flags and the precedence above.
2. Add the cell-flag line to the three skill bodies that have an iteration-boundary check; regenerate the `.cursor/skills/` mirror.
3. Show cell flags in `deskboard`, with the inert marking.
4. Document the flags in `tools/desk/README.md` §Runtime state; write the changelog fragment.

## Verify (executable — no prose-only DoD items)
| # | Class | Command | Expect |
|---|-------|---------|--------|
| 1 | check | `o=$(mktemp) && go -C tools/desk test ./internal/deskkit/ -run 'TestGuardCellStop' -count=1 -v > "$o" 2>&1; s=$?; tail -n 15 "$o"; test $s -eq 0 && test "$(grep -E -e '^--- PASS: (TestGuardCellStop\|TestGuardCellStopNeverClears) ' "$o" \| sort -u -k3,3 \| wc -l)" -eq 2` | exit 0 — claim, as first written: `--- PASS` — with the marker `cell=a`: `STOP.cell.a` stops; `STOP.cell.a.worker-desk` stops worker-desk only; `STOP.cell.b` does not stop it; with no marker, no cell flag stops it |
| 2 | check | `o=$(mktemp) && go -C tools/desk test ./internal/deskkit/ -run 'TestGuardCellStopNeverClears' -count=1 -v > "$o" 2>&1; s=$?; tail -n 15 "$o"; test $s -eq 0 && test "$(grep -E -e '^--- PASS: TestGuardCellStopNeverClears ' "$o" \| sort -u -k3,3 \| wc -l)" -eq 1` | exit 0 — claim, as first written: `--- PASS` — `STOP` present plus a cell marker for a different cell is still a stop |
| 3 | check | `o=$(mktemp) && go -C tools/desk test ./internal/deskkit/ -run 'TestCellNameRejectsTraversal' -count=1 -v > "$o" 2>&1; s=$?; tail -n 15 "$o"; test $s -eq 0 && test "$(grep -E -e '^--- PASS: TestCellNameRejectsTraversal ' "$o" \| sort -u -k3,3 \| wc -l)" -eq 1` | exit 0 — claim, as first written: `--- PASS` — a marker value of `../x` or `a/b` is refused `exit 6` and builds no path |
| 4 | check +dereference | `r=review-desk; test -d "plugins/assay/skills/$r" \|\| r=pr-review-desk; for s in $r verify-desk worker-desk; do grep -c 'STOP[.]cell[.]' "plugins/assay/skills/$s/SKILL.md" \|\| exit 1; done` | exit 0 — claim, as first written: every file 1 or more |
| 4b | check | `o=$(mktemp) && go -C tools/desk test ./internal/deskkit/ -run 'TestSkillStopSnippetGuardBypassed' -count=1 -v > "$o" 2>&1; s=$?; tail -n 15 "$o"; test $s -eq 0 && test "$(grep -E -e '^--- PASS: TestSkillStopSnippetGuardBypassed ' "$o" \| sort -u -k3,3 \| wc -l)" -eq 1` | exit 0 — claim, as first written: `--- PASS` — the iteration-boundary snippet extracted from each of the three SKILL.md files, run in a temp HOME with the marker `cell=a`, `STOP.cell.a` present and no Guard on PATH, exits the loop and names the flag (the skill layer holds with the Guard layer absent) |
| 4c | check | `o=$(mktemp) && go -C tools/desk test ./cmd/cellctl/ -run 'TestStampCellMarkerReplacesInherited\|TestCockpitLaunchCarriesNoMarker' -count=1 -v > "$o" 2>&1; s=$?; tail -n 15 "$o"; test $s -eq 0 && test "$(grep -E -e '^--- PASS: (TestStampCellMarkerReplacesInherited\|TestCockpitLaunchCarriesNoMarker) ' "$o" \| sort -u -k3,3 \| wc -l)" -eq 2` | exit 0 — claim, as first written: `--- PASS` for both — #2880's (PR #2884) tests: every launched process carries `ASSAY_CELL`, `ASSAY_CELL_DIR` and `ASSAY_CELL_ROLE` (an inherited marker is replaced), and a cockpit launch carries no marker. Both tests are on main since #2884 merged (2026-10-14) |
| 5 | gate:model +flow | `h=$(mktemp -d) && mkdir -p -m 700 "$h/.config/assay" && printf '%s\n' ASSAY_BLESS_LOGIN=ada:2001 ASSAY_TRUSTED_LOGINS=ada:2001 ASSAY_ALLOWED_REPOS=example-org/tracker:ci:private > "$h/.config/assay/roster.env" && chmod 600 "$h/.config/assay/roster.env" && (cd tools/desk && go build -o "$h/df" ./cmd/deskfile) && export HOME="$h" ASSAY_CELL=a DESK_LOOP=worker-desk && touch "$h/.config/assay/STOP.cell.a" && { "$h/df" check -R example-org/tracker --title probe > "$h/o1" 2>&1; test $? -eq 3; } && grep -F STOP.cell.a "$h/o1" && rm "$h/.config/assay/STOP.cell.a" && { "$h/df" check -R example-org/tracker --title probe > "$h/o2" 2>&1; s=$?; tail -n 2 "$h/o2"; test $s -eq 6; } && ! grep -q -F STOP.cell "$h/o2" && grep -q -F -e "cannot mint the worker App installation token" "$h/o2"` | exit 0 — with the flag the command is refused and names STOP.cell.a; without it the same command gets past the guard and stops only at the missing app key |
| 6 | check | `statusgen --root . --lint` | exit 0 |
| 6a | check | `statusgen --root . --consumers --brief desk-containers/16 --delivery ab8c472905b1e57c1c6b89f9f13fbd08486c2a01 --base 06696f067b409a1fd40ddf8e9fe5b63481fb31a6` | exit 0 — the `consumers:` routing holds against the branch diff |
| 6b | check +mutation | `go -C tools/desk run ./cmd/muhar -spec cmd/deskboard/cellstopbanner-mutations.json` | exit 0 — baseline GREEN, positive control CAUGHT, `Totals: 3 caught, 0 NOT CAUGHT, 0 could-not-mutate`. The three mutants are planted in `tools/desk/cmd/deskboard/main.go`'s stop banner and each reddens `TestBannerShowsCellStopFlags` (`go -C tools/desk test ./cmd/deskboard/ -run '^TestBannerShowsCellStopFlags$' -count=1 -v` is `--- PASS` unmutated): the INERT tag dropped (a flag that halts nothing reads as armed), the INERT tag inverted (a live `STOP.cell.<cell>[.<loop>]` flag reads as inert), and the banner's read of active flags switched off (a cell-scoped drain is invisible on every board read) |

## Acceptance amendment — 2026-12-25 (version 3)

Version 3 changes the cells named below. Row order, classes, shells and the Evidence record are
unchanged. Each new check passes on main and was seen to fail when what it covers is wrong.

- **Row 1 (Command+Expect).** Go exits 0 even when no test matches; the check now requires each named test to print its own PASS line.
- **Row 2 (Command+Expect).** Go exits 0 even when no test matches; the check now requires each named test to print its own PASS line.
- **Row 3 (Command+Expect).** Go exits 0 even when no test matches; the check now requires each named test to print its own PASS line.
- **Row 4 (Command+Expect).** The review skill was renamed from pr-review-desk to review-desk on 2026-12-03 (fc7cb6c47), leaving a redirect stub at the old path; the row now reads the skill where it lives. Each of the three files must match on its own.
- **Row 4b (Command+Expect).** Go exits 0 even when no test matches; the check now requires each named test to print its own PASS line.
- **Row 4c (Command+Expect).** The two tests were on main before this brief; both must now print PASS, proven by letting an inherited cell marker survive, which turns it red.
- **Row 5 (Command+Expect).** The row described steps for a person. It is now one command: with the stop flag present the tool must refuse and name the flag, and with the flag removed the same command must get past the guard and stop only at the next step, a missing app key.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `go -C tools/desk test ./internal/deskkit/ -run 'TestGuardCellStop' -count=1 -v` | pass exit=0 | sha256:bca9f56efa2a | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 2 | `go -C tools/desk test ./internal/deskkit/ -run 'TestGuardCellStopNeverClears' -count=1 -v` | pass exit=0 | sha256:7b0884df5dc7 | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 3 | `go -C tools/desk test ./internal/deskkit/ -run 'TestCellNameRejectsTraversal' -count=1 -v` | fail exit=0 | sha256:bccebd2bbb25 | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 4 | `grep -c 'STOP.cell.' plugins/assay/skills/pr-review-desk/SKILL.md plugins/assay/skills/verify-desk/SKILL.md plugins/assay/skills/worker-desk/SKILL.md` | pass exit=0 | sha256:6897ab55bfe9 | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 4b | `go -C tools/desk test ./internal/deskkit/ -run 'TestSkillStopSnippetGuardBypassed' -count=1 -v` | pass exit=0 | sha256:1394e63a1125 | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 4c | `go -C tools/desk test ./cmd/cellctl/ -run 'TestStampCellMarkerReplacesInherited\|TestCockpitLaunchCarriesNoMarker' -count=1 -v` | pass exit=0 | sha256:10a2b8e381f5 | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 6 | `statusgen --root . --lint` | fail exit=1 | sha256:d9cc338bb34c | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 6a | `statusgen --root . --consumers --brief desk-containers/16` | fail exit=2 | sha256:53185e7f939f | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
| 6b | `go -C tools/desk run ./cmd/muhar -spec cmd/deskboard/cellstopbanner-mutations.json` | pass exit=0 | sha256:e3ccde1b027c | 2026-10-30 | assay-verifier-app[bot] @ 5fdae0d07b58 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4986 run=018107dbf816fc87b429dc5b82accba85e3158220052dd305ac727c21f6c0a2d source=5fdae0d07b58aba9042b112258727ac33862bd93 brief=docs/streams/desk-containers/brief-16-cell-scoped-stop-flags.md model=claude-opus-5-5 tier=strong

### Post-merge verification, 2026-10-30 (non-implementer, merged main 5fdae0d07b58)

Witness: the table directly above, written by installed statusgen verifyrun v1.0.67 (`--rows 1,2,3,4,4b,4c,6,6a,6b`) on a darwin-arm64 host, in the admitted home detached at merged main 5fdae0d07b58aba9042b112258727ac33862bd93, with GH_TOKEN unset and KUBECONFIG=/dev/null. No row calls the forge. Delivery: PR #2971, merge ab8c472905b1e57c1c6b89f9f13fbd08486c2a01, first parent 06696f067b409a1fd40ddf8e9fe5b63481fb31a6. The runner is not the implementer. Row 5 is a gate:model flow row with prose in its Command cell, so it is not in the witness; it was run by hand and is recorded below.

Observed per row:
- **Row 1** (2026-10-30): exit 0; TestGuardCellStop passes with all 9 subtests (cell-wide stop, per-loop stop, another cell's flag does not stop, no marker does not stop, a cell directory alone is not membership, and the rest).
- **Row 2** (2026-10-30): exit 0; TestGuardCellStopNeverClears passes with all 4 subtests.
- **Row 3** (2026-10-30): exit 0; `--- PASS: TestCellNameRejectsTraversal` with subtests `../x`, `a/b`, `A`, `a.b`, `a_b` and `..` all PASS, which is what the Expect cell asks for. The witness Result reads `fail exit=0` because verifyrun reads the words "exit 6" in the Expect prose (the exit code the code under test returns) as the command's own expected exit. The command's behaviour meets the obligation, but the instrument's verdict on this row is fail, so the row gets no credit until the Expect cell is reworded.
- **Row 4** (2026-10-30): exit 0; counts are pr-review-desk 5, verify-desk 6 and worker-desk 5, so every file has at least 1.
- **Row 4b** (2026-10-30): exit 0; TestSkillStopSnippetGuardBypassed passes for the pr-review-desk, verify-desk and worker-desk snippets.
- **Row 4c** (2026-10-30): exit 0. verifyrun unescapes the table's `\|` to `|` before running the command; a probe repository confirmed this, so the witness ran the intended alternation. A supplemental run of the same command with a literal `|` shows `--- PASS: TestStampCellMarkerReplacesInherited` and `--- PASS: TestCockpitLaunchCarriesNoMarker`. The supplemental earns no credit.
- **Row 5** (2026-10-30): the installed v1.0.67 deskfile binary was called directly (no skill body in the path, so the skill-layer check is bypassed), with `env -i`, a fresh temp HOME, `ASSAY_CELL=a`, `DESK_LOOP=worker-desk` and `deskfile check -R example-org/example --title row5-probe`. Expected: the Guard refuses with the stop exit code naming STOP.cell.a, and the same command proceeds once the flag is removed. Observed:
  - With STOP.cell.a present: exit 3, `refused: stop flag active (result=disabled) — STOP.cell.a (empty reason)`.
  - With the flag removed: exit 5, `refused: example-org/example is not in the desk-tools repo set`. This is the verb's own repo-scope check past the Guard; the temp HOME has no roster.
  - With only STOP.cell.b present: exit 5, the same non-stop refusal, so another cell's flag does not stop cell a.
  - Result: pass.
- **Row 6** (2026-10-30): exit 1, `LINT: FAIL 1 problem(s)`. The only PROBLEM is in another brief: `desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`. Nothing in this brief is flagged. This lint failure on main is tracked as #4823. Row 6 is could-not-run until main lints clean.
- **Row 6a** (2026-10-30): exit 2. The tool says the brief is not in the diff against the merged-main source, and the delivery cannot be derived because the committed Evidence has no Verification-Table marker naming it. As written, the row command carries no delivery or base binding, so on merged main it cannot reach the delivery diff; #4560 tracks the same class of row. Row 6a is could-not-run.
  - Supplemental (no credit): the same command with `--delivery ab8c472905b1e57c1c6b89f9f13fbd08486c2a01 --base 06696f067b409a1fd40ddf8e9fe5b63481fb31a6` exits 1, with 5 corroborated, 1 disproved and 2 unchecked.
  - The disproved claim is the out-of-scope entry for the intake-desk and the-desk skill bodies, because the delivery edits the-desk's skill body. That edit is one prose line, the stop-flag precedence sentence under "Stop flags need no prose check", extended with the two cell-scoped flags. It adds no iteration-boundary check, so the exclusion's substance holds, but the path-level claim as worded is contradicted. The desk weighs whether to reword it.
- **Row 6b** (2026-10-30): exit 0, `Harness healthy: baseline GREEN, positive control CAUGHT` and `Totals: 3 caught, 0 NOT CAUGHT, 0 could-not-mutate.`

Risk-bearing values. The frontmatter risk answers are all no, and nothing here is irreversible: every value is reversible by an edit and a redeploy. Enumeration over the delivery diff:
- cellNameRe = `^[a-z0-9-]+$` @ tools/desk/internal/deskkit/cellstopflag.go:36, also the cellctl cell-name rule (ValidCellName, used by tools/desk/cmd/cellctl/cell.go:408 and :488 and new.go:273)
- cellStopPrefix = "STOP.cell." @ tools/desk/internal/deskkit/cellstopflag.go:30
- CellMarkerEnv = "ASSAY_CELL" @ tools/desk/internal/deskkit/cellstopflag.go:27
- CellRoleMarkerEnv = "ASSAY_CELL_ROLE" @ tools/desk/internal/deskkit/cellstopflag.go:28
- Guard stop exit = ExitDisabled 3 @ tools/desk/internal/deskkit/exitcodes.go:44
- invalid-marker exit = ExitUnverifiable 6 @ tools/desk/internal/deskkit/exitcodes.go:55
- skill snippet guard pattern `""|*[!a-z0-9-]*` @ plugins/assay/skills/pr-review-desk/SKILL.md:213, verify-desk/SKILL.md:1155, worker-desk/SKILL.md:829

Ranked: cellNameRe is first, because it is the only value that decides whether a marker can steer a file path. The prefix and the marker names come next, as naming contracts pinned by tests. The exit codes reuse existing constants.

RISK-VALUE: DERIVED — cellNameRe = `^[a-z0-9-]+$` @ tools/desk/internal/deskkit/cellstopflag.go:36 — the class excludes '/' and '.', so no marker can name a nested path, '.', '..' or a dotted traversal under the state directory; it equals the cell-name rule cellctl already enforces, so every launchable cell has a reachable flag name. The row 3 subtests and the skill snippet's matching case pattern both exercise it.
RISK-VALUE: NAMED, NOT DERIVED — cellStopPrefix = "STOP.cell." @ tools/desk/internal/deskkit/cellstopflag.go:30 — a naming choice beside the existing STOP and STOP.<loop>, with no derivation behind the spelling.
RISK-VALUE: N/A — exit codes 3 and 6 @ tools/desk/internal/deskkit/exitcodes.go:44,55 — existing shared constants reused, not new values.

**VERIFY: BLOCKED** — (blocker: #4560, check-definition; also #4823) no obligation was observed to fail. Rows 1, 2, 4, 4b, 4c, 5 and 6b pass: 7 of 10. Row 3 meets its obligation but gets no credit, because the instrument records fail from the "exit 6" wording in its Expect cell. Row 6 is could-not-run while main's lint is red on desktools-v2/65 (#4823). Row 6a is could-not-run because its command has no delivery or base binding on merged main (#4560 class); with that binding supplied, it disproves one out-of-scope claim on a one-line prose edit. Gate human: Evidence only, no status change.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `go -C tools/desk test ./internal/deskkit/ -run 'TestGuardCellStop' -count=1 -v` | pass exit=0 | sha256:b2c2e9db9035 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 2 | `go -C tools/desk test ./internal/deskkit/ -run 'TestGuardCellStopNeverClears' -count=1 -v` | pass exit=0 | sha256:2a1ddb617a1e | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 3 | `go -C tools/desk test ./internal/deskkit/ -run 'TestCellNameRejectsTraversal' -count=1 -v` | pass exit=0 | sha256:c7871905e5ad | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4 | `grep -c 'STOP.cell.' plugins/assay/skills/pr-review-desk/SKILL.md plugins/assay/skills/verify-desk/SKILL.md plugins/assay/skills/worker-desk/SKILL.md` | pass exit=0 | sha256:6897ab55bfe9 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4b | `go -C tools/desk test ./internal/deskkit/ -run 'TestSkillStopSnippetGuardBypassed' -count=1 -v` | pass exit=0 | sha256:4d8fc10dda23 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 4c | `go -C tools/desk test ./cmd/cellctl/ -run 'TestStampCellMarkerReplacesInherited\|TestCockpitLaunchCarriesNoMarker' -count=1 -v` | pass exit=0 | sha256:30e538976046 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6 | `statusgen --root . --lint` | fail exit=5 | sha256:2820314aa90c | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6a | `statusgen --root . --consumers --brief desk-containers/16 --delivery ab8c472905b1e57c1c6b89f9f13fbd08486c2a01 --base 06696f067b409a1fd40ddf8e9fe5b63481fb31a6` | fail exit=1 | sha256:56c59a710032 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
| 6b | `go -C tools/desk run ./cmd/muhar -spec cmd/deskboard/cellstopbanner-mutations.json` | pass exit=0 | sha256:da20e796176f | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8126 run=f6508f44eb01c6ccb65267639f7d447efd072d73796542e0e2f205521f0a8ae8 source=5da9177fd7dca25b034c1eaf95839a68a5650830 brief=docs/streams/desk-containers/brief-16-cell-scoped-stop-flags.md model=claude-opus-5-5 tier=strong

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 6 | `statusgen --root . --lint` | fail exit=5 rule51=pass forge-rc=0 forge-out=sha256:667037b237dc pin=v1.0.97 cred=verifier-run-read cred-digest=sha256:6682b308e80e stamp=sha256:2f814ad9c49379d55db1066b1d9f58c294f060a676874310f0ea6149eedea644 | sha256:8cad3fc0c1a2 | 2026-12-03 | assay-verifier-app[bot] @ 5da9177fd7dc (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8126 run=f6508f44eb01c6ccb65267639f7d447efd072d73796542e0e2f205521f0a8ae8 source=5da9177fd7dca25b034c1eaf95839a68a5650830 brief=docs/streams/desk-containers/brief-16-cell-scoped-stop-flags.md model=claude-opus-5-5 tier=strong

### Post-merge re-verification, 2026-12-03 (non-implementer, merged main 5da9177fd7dc)

Witness: the two tables directly above, written by installed statusgen verifyrun v1.0.97 on a darwin-arm64 host in the admitted home, detached at merged main 5da9177fd7dca25b034c1eaf95839a68a5650830, with the declared verifier Git environment, GH_TOKEN unset and KUBECONFIG=/dev/null. The first table is attempt 1 (rows 1, 2, 3, 4, 4b, 4c, 6, 6a, 6b). The second is attempt 2, row 6 alone in the rule-51 lane (`--rows 6 --rule51`); it is the newest witness for row 6. `statusgen verifyrun --check` on the brief afterwards reports 8 pass, 1 fail (6a) and 1 without a witness (row 5, a gate:model flow row whose Command cell is prose, recorded by hand below). Rows are class check, not check:ci, so they run in the host lane. The runner is not the implementer. Delivery: PR #2971, merge ab8c472905b1e57c1c6b89f9f13fbd08486c2a01, first parent 06696f067b409a1fd40ddf8e9fe5b63481fb31a6.

Observed per row (key lines come from a separately labelled supplemental re-run of the same commands at the same revision, because the witness keeps only an output hash; the supplemental earns no credit):
- **Row 1** (2026-12-03): exit 0; `--- PASS: TestGuardCellStop` with 9 subtests passing, among them the cell-wide stop, the per-loop stop, "a different cell's flag does not stop" and "no marker → no cell flag stops".
- **Row 2** (2026-12-03): exit 0; `--- PASS: TestGuardCellStopNeverClears` with 4 subtests: STOP and STOP.<loop> still stop a session marked for another cell, DISABLED still wins, STOP wins over an invalid marker.
- **Row 3** (2026-12-03): exit 0; `--- PASS: TestCellNameRejectsTraversal` with subtests `../x`, `a/b`, `A`, `a.b`, `a_b` and `..`. The test plants a flag at the path a naive join would build and asserts Guard returns the unverifiable exit 6 and no planted path. The witness records pass this time.
- **Row 4** (2026-12-03): exit 0; counts are pr-review-desk 5, verify-desk 6, worker-desk 5.
- **Row 4b** (2026-12-03): exit 0; `--- PASS: TestSkillStopSnippetGuardBypassed` for the pr-review-desk, verify-desk and worker-desk snippets.
- **Row 4c** (2026-12-03): exit 0; `--- PASS: TestStampCellMarkerReplacesInherited` and `--- PASS: TestCockpitLaunchCarriesNoMarker`.
- **Row 5** (2026-12-03, run by hand, gate:model flow): the installed deskfile v1.0.97 binary was called directly, with no skill body in the path, so the skill-layer check is bypassed. It ran under `env -i` with a fresh temp HOME, `ASSAY_CELL=a`, `DESK_LOOP=worker-desk`, and `deskfile check -R example-org/example --title row5-probe`. Observed:
  - With STOP.cell.a present: exit 3, `refused: stop flag active (result=disabled) — STOP.cell.a (empty reason)`.
  - With the flag removed: exit 5, `refused: example-org/example is not in the desk-tools repo set`. This is the verb's own repo-scope check, past the Guard; the temp HOME has no roster.
  - With only STOP.cell.b present: exit 5, the same non-stop refusal, so another cell's flag does not stop cell a.
  - With STOP.cell.a.worker-desk present: exit 3, `refused: stop flag active (result=disabled) — STOP.cell.a.worker-desk (empty reason)`.
  - Combined log fingerprint sha256:cf4d052472e0. Result: pass.
- **Row 6** (2026-12-03): the offline witness records `fail exit=5`. In the rule-51 lane the same pinned binary, run with `--acceptance-forge` under the run's verifier read credential, exits 0 (`rule51=pass forge-rc=0 pin=v1.0.97 cred=verifier-run-read`). verifyrun --check credits the row: "rule-51 lane: offline lint red; --acceptance-forge clean at v1.0.97 @ 5da9177fd7dc". A supplemental offline run of the bare command printed `LINT: FAIL 5 problem(s)`. All five are `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, on agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65 and forge-neutral/54. None is on this brief. Result: pass (rule 51).
- **Row 6a** (2026-12-03): exit 1. The row now binds `--delivery ab8c4729… --base 06696f06…` and reads the delivered snapshot. Summary: 4 corroborated, 1 disproved, 3 unchecked. The DISPROVED entry is the out-of-scope claim for the intake-desk and the-desk skill bodies: "claims out-of-scope but this diff changes plugins/assay/skills/the-desk/SKILL.md — the branch contradicts its own exclusion". The edit is one prose sentence under "Stop flags need no prose check". It extends the stated precedence with the two cell-scoped flags and adds no iteration-boundary check, so the exclusion's substance holds. The `consumers:` entry as written is still contradicted by the delivery, and the Expect (exit 0) is not met. Result: fail.
- **Row 6b** (2026-12-03): exit 0; `Harness healthy: baseline GREEN, positive control CAUGHT.` and `Totals: 3 caught, 0 NOT CAUGHT, 0 could-not-mutate.`

Risk-bearing values. The frontmatter risk answers are all no, and none of these values is irreversible: each can be undone by an edit and a redeploy. Enumeration over the delivery diff (06696f06..ab8c4729), re-read at 5da9177fd7dc:
- cellNameRe = `^[a-z0-9-]+$` @ tools/desk/internal/deskkit/cellstopflag.go:36. ValidCellName wraps it; cellctl uses that function (cell.go:414 and :494, new.go:289, cadence.go:170).
- cellStopPrefix = "STOP.cell." @ tools/desk/internal/deskkit/cellstopflag.go:30.
- CellMarkerEnv = "ASSAY_CELL" @ tools/desk/internal/deskkit/cellstopflag.go:27.
- CellRoleMarkerEnv = "ASSAY_CELL_ROLE" @ tools/desk/internal/deskkit/cellstopflag.go:28.
- Guard stop exit = ExitDisabled 3 @ tools/desk/internal/deskkit/exitcodes.go:44.
- Invalid-marker exit = ExitUnverifiable 6 @ tools/desk/internal/deskkit/exitcodes.go:55.
- Banner tag = "INERT STOP" @ tools/desk/cmd/deskboard/main.go:1040.
- Skill snippet guard pattern `""|*[!a-z0-9-]*` in plugins/assay/skills/pr-review-desk/SKILL.md (lines 222 and 224), verify-desk/SKILL.md (lines 1367 and 1369) and worker-desk/SKILL.md (lines 883 and 885).

Ranked: cellNameRe comes first, because it is the only value that decides whether a marker can steer a file path. Next come the skill snippet pattern, which is the shell twin of that rule, then the prefix and the marker names, which are naming contracts pinned by tests. The exit codes and the banner tag come last; they are existing constants or display text.

RISK-VALUE: DERIVED — cellNameRe = `^[a-z0-9-]+$` @ tools/desk/internal/deskkit/cellstopflag.go:36 — the character class excludes '/' and '.', so no marker can name a nested path, '.', '..' or a dotted traversal under the state directory. It is the same rule cellctl enforces on cell names through ValidCellName, so every launchable cell has a reachable flag name. The row 3 subtests exercise it.
RISK-VALUE: DERIVED — skill snippet pattern `""|*[!a-z0-9-]*` @ plugins/assay/skills/pr-review-desk/SKILL.md:222 (and verify-desk/SKILL.md:1367, worker-desk/SKILL.md:883) — the case arm skips an empty marker or one with any character outside [a-z0-9-], which is the complement of cellNameRe. The shell layer therefore never builds a flag path from a marker the Go layer would refuse.
RISK-VALUE: NAMED, NOT DERIVED — cellStopPrefix = "STOP.cell." @ tools/desk/internal/deskkit/cellstopflag.go:30 — a naming choice beside the existing STOP and STOP.<loop>, with no derivation behind the spelling.
RISK-VALUE: N/A — exit codes 3 and 6 @ tools/desk/internal/deskkit/exitcodes.go:44,55 — existing shared constants, reused rather than introduced.

**VERIFY: FAIL** — row 6a: `statusgen --consumers` against the bound delivery exits 1. The out-of-scope `consumers:` entry for the intake-desk and the-desk skill bodies is DISPROVED, because the delivery edits one prose sentence in the-desk's skill body. The other nine obligations pass, row 6 through the rule-51 lane and row 5 by hand. The failure is in the brief's routing declaration, not in the stop-flag behaviour. Gate human: Evidence only, no status change.

## Review
Gate: human (see gate-why). All four risk answers are no; the gate is for the safety-plumbing path. Rows 1, 2 and 5 exercise the Guard; row 4b exercises the skill-layer check with the Guard absent. The reviewer checks that the two layers are proven independently.
