---
brief: assay:assay:derived-board:04
title: generated Briefs table in every stream README + single-writer lint + scheduled reconcile PR
why: >-
  The engine is worthless if the board people read is still the hand-typed table. This
  brief makes the stream README's Briefs table a generated region written only by the
  regen job, makes a hand edit to it a lint PROBLEM, and schedules the reconcile so the
  board reflects a merge within the hour without anyone remembering anything.
wave: 2
depends: ["derived-board/03"]
unblocks: ["derived-board/06"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-22 by derived-board scoping session
sources:
  - "docs/streams/derived-board/spec.md §4 (where derivation runs), §5 (board: generated), §8 Q3"
  - ".github/workflows/assay-statusgen.yml — the existing single-writer regen job (push-to-main, loop guards, assay-board-writer identity)"
  - "docs/brief-rules.md §Derived surfaces — STATUS.md precedent"
  - "freshness-checked 2026-08-22 @ f78ea24 — regen job regenerates STATUS.md only; paths filter excludes STATUS.md to avoid loops"
consumers:
  - ".github/workflows/assay-statusgen.yml: fixed-here (this repo's own workflow; the human pushes workflow files)"
  - "examples/adopter-scaffold/.github/workflows/*: fixed-here"
  - "statusgen init scaffold (the workflow it writes for adopters): fixed-here"
version: 2
id: f48aa289-b2e2-4de0-83a7-f530c67f33f1
files:
    - statusgen/readmetable.go
    - statusgen/main.go
    - .github/workflows/assay-statusgen.yml
    - statusgen/init.go
    - docs/brief-rules.md
checks:
  - id: "1"
    class: ci
    run: cd statusgen && GOWORK=off go test ./record -run '^(TestReadmeTableFromFiles|TestReadmeForms|TestReadmesGoOnAfterABadOne)$' -count=1 -v && GOWORK=off go test ./rules -run '^TestPlantedDefects$/^generated-edited' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReadmeTableFromFiles \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReadmeForms \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReadmesGoOnAfterABadOne \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestPlantedDefects/generated-edited/.*brief_table_edited_by_hand.* \('}
    text: The table of briefs in a README is made from the brief files, in each of its forms, and a hand edit of it is reported
  - id: "2"
    class: host
    run: |-
      T=$(mktemp -d) || exit 1; trap 'rm -rf "$T"' 0; R=docs/streams/derived-board/README.md
      outside() { awk '/statusgen:briefs:end/{f=0} !f{print} /statusgen:briefs:begin/{f=1}' "$1"; }
      go -C statusgen build -o "$T/sg" . && git clone -q --shared . "$T/r" && cd "$T/r" && git remote remove origin && git switch -q -C main || exit 1
      outside "$R" > "$T/before" && test -s "$T/before" && sed 's/^| 01 | \[/| 01 | [EDITED /' "$R" > "$T/edited" && cp "$T/edited" "$R" && echo "edited cells before: $(grep -c EDITED "$R")" || exit 1
      env -u CI_DEFAULT_BRANCH "$T/sg" regen --readmes --root "$PWD" --offline >&2 || exit 1
      echo "edited cells after: $(grep -c EDITED "$R")"; outside "$R" > "$T/after"; cmp "$T/before" "$T/after" && echo 'outside the markers: unchanged'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'edited cells before: 1'}
      - {kind: lines, op: contains, value: 'edited cells after: 0'}
      - {kind: lines, op: contains, value: 'outside the markers: unchanged'}
    text: table region rewritten; `git diff` outside the markers is empty (`git diff -U0 -- docs/streams/derived-board/README.md \| grep -v -E '^(@@\|\+\+\+\|---)' \| grep -v -E '^\|' \| wc -l` → `0`)
  - id: "3"
    class: host
    run: (T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && go -C statusgen build -o "$T/sg" . && "$T/sg" regen --readmes --root "$PWD" --offline >&2 && git diff --binary > "$T/one" && git status --porcelain > "$T/one.st" && "$T/sg" regen --readmes --root "$PWD" --offline >&2 && git diff --binary > "$T/two" && git status --porcelain > "$T/two.st" && cmp "$T/one" "$T/two" && cmp "$T/one.st" "$T/two.st" && echo 'second run changed nothing')
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: second run changed nothing}
    text: second run changes nothing beyond the first
  - id: "4"
    class: host
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && mkdir -p -m 700 "$d/h/.config/assay" && printf ''%s\n'' ASSAY_BLESS_LOGIN=ada:2001 ASSAY_TRUSTED_LOGINS=ada:2001 ASSAY_ALLOWED_REPOS=medici-finance/assay:ci:public > "$d/h/.config/assay/roster.env" && chmod 600 "$d/h/.config/assay/roster.env" && (cd statusgen && GOWORK=off go build -o "$d/sg" .) && git clone -q --shared . "$d/r" && git -C "$d/r" update-ref refs/remotes/origin/main HEAD || exit 3; f="$d/r/docs/streams/derived-board/README.md"; HOME="$d/h" "$d/sg" --root "$d/r" --lint > "$d/before" 2>&1; echo "before rc=$?"; sed ''s/^| 01 | \[/| 01 | [EDITED /'' "$f" > "$d/new" && ! cmp -s "$f" "$d/new" && cp "$d/new" "$f" || exit 3; HOME="$d/h" "$d/sg" --root "$d/r" --lint > "$d/after" 2>&1; echo "after rc=$?"; grep ''^PROBLEM: '' "$d/after"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: before rc=0}
      - {kind: lines, op: contains, value: after rc=1}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: docs/streams/derived-board/README\.md .*brief table is generated.*\b01\b'}
    text: The lint passes on a clone of this repository. After a hand edit of row 01 in the brief table of derived-board it must end with 1, say that the table is generated, and name the file and the row.
  - id: "5"
    class: host
    run: python3 -c "import yaml;w=yaml.safe_load(open('.github/workflows/assay-statusgen.yml'));assert 'schedule' in w[True] or 'schedule' in w['on'];print('ok')"
    expect:
      - {kind: stdout, op: contains, value: ok}
    text: (YAML parses; schedule trigger present)
  - id: "6"
    class: host
    run: python3 -c "import yaml;w=yaml.safe_load(open('.github/workflows/assay-statusgen.yml'));p=w['jobs']['reconcile']['permissions'];assert p=={'contents':'read','pull-requests':'read','issues':'read'},p;print('ok')"
    expect:
      - {kind: stdout, op: contains, value: ok}
    text: (the reconcile job's token is exactly read-only contents, pull-requests and issues — scoped to that job, so other jobs' grants in the file do not move the count)
  - id: "7"
    class: host
    run: grep -c 'statusgen:briefs:begin' docs/streams/derived-board/README.md
    expect:
      - {kind: stdout, op: ==, value: "1"}
  - id: "8"
    class: host
    run: cd statusgen && go run . init --dry-run /tmp/adopter-x | grep -c 'reconcile'
    expect:
      - {kind: stdout, op: '>=', value: "1"}
    waits: The workflow that statusgen init writes no longer has the comment that this check looks for.
    text: ≥ 1 (scaffold parity)
---

# Brief 04 — generated table + single-writer lint + schedule

## Context
files:
- `statusgen/readmetable.go` (new) — render the Briefs table from frontmatter (#, title, wave, effort) + `reconcile` cells (Status, Verified, Reviewed + witness link) between the `statusgen:briefs:begin` / `statusgen:briefs:end` HTML comment markers; idempotent rewrite; anything outside the markers untouched.
- `statusgen/main.go` — `regen` gains `--readmes`; `--lint`: (a) a README with `board: generated` whose table region differs from a fresh offline render of the frontmatter columns = PROBLEM "hand edit to a generated table"; (b) the lifecycle columns are not compared offline (they are `unknown` offline) — only structure and authoring columns are.
- `.github/workflows/assay-statusgen.yml` — regen job runs `reconcile` with `GITHUB_TOKEN` (read-only `pull-requests: read`, `issues: read`), then `regen --readmes`; a new `schedule:` trigger (hourly) that opens/updates ONE PR `chore(board): reconcile` instead of pushing when stream READMEs changed; push-to-main path unchanged for `STATUS.md`.
- `statusgen/init.go` — the scaffolded adopter workflow gets the same shape.
- `docs/brief-rules.md` (§Derived surfaces) — add the README table + the markers.

facts:
- Loop guards stay: the scheduled PR's branch is `board/reconcile`, reused; the regen
  commit message keeps `[skip-status-regen]`; the workflow's `paths:` filter already
  excludes `STATUS.md`.
- `board: generated` in the stream README frontmatter is the opt-in; a README without it
  is rendered as today (hand table) and NOTICEd "ungenerated board" — this is the
  per-stream migration edge brief 06 flips fleet-wide.
- Noise floor (spec Q3): the scheduled run opens a PR only when a cell CHANGES state, not
  when only a witness link/SHA changes; SHA-only changes land on the next push-to-main regen.
- The PR is opened by the existing `assay-board-writer` identity; no new App.

## Ground rules
- NEVER git push / trigger workflows. Workflow-file changes are committed on the branch;
  the human pushes them.
- Stop at `implemented`.
- The generated region is the ONLY thing this code writes in a README.

## Task
1. `readmetable.go` + golden-file tests (render, idempotency, markers-missing error,
   untouched prose outside markers).
2. `regen --readmes`; `--lint` hand-edit PROBLEM with a mutation test (edit one authoring
   cell inside the markers → PROBLEM names stream + row).
3. Workflow: permissions, reconcile step, schedule + PR path; scaffold parity.
4. Flip THIS stream's README to `board: generated` with markers as the first live example.

## Verify (executable — no prose-only DoD items)

## Evidence
### Non-implementer verifier run — VERIFY: HELD (rows 1-3,7,8 PASS; rows 5-6 FAIL on the unlanded human-gated workflow half; row 4 could-not-check — env writeguard blocked the mutation, mechanism corroborated green) — 2026-09-06 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `5d20ff9`
Runner ≠ implementer (first non-implementer run). Isolated worktree off origin/main. Offline; statusgen from source, not PATH. `gate: model`. Impl (code side) landed; the workflow-file half is BLOCKED-ON-HUMAN (an App cannot push .github/workflows/**) — the brief itself holds at implemented for it.


`RISK-VALUE: DERIVED — the [skip-status-regen] loop-guard marker @ statusgen/init.go:428 — reused unchanged (matched by the skip regex @ :503 + the pre-existing STATUS.md paths: exclusion); a mismatch would loop CI. Reversible. RISK-VALUE: DERIVED — reconcile-job scope pull-requests:read + issues:read is least-privilege-correct (the reconcile verb only reads PR/issue witnesses) but NOT landed on merged main (rows 5-6) — present only as commented opt-in in the init.go scaffold. Remaining literals (board:generated opt-in, briefs markers) are reversible, fail-safe by construction.`
**VERIFY: HELD.** The checkable code rows (1,2,3,7,8) PASS and row 4's mechanism is corroborated green; rows 5-6 fail because the workflow's schedule:+read-only-perms are the UNLANDED human-gated .github/workflows half the brief itself holds at implemented (like sdlc/03's staged workflow) — a documented human-activation wait, not a shipped-code defect (no CFR row). Row 4 is env-blocked (needs a non-shared-homed runner or the writeguard-shared-ok sentinel). Advances once a human lands the workflow (schedule + read-only perms), then rows 5-6 run.


Implemented under the governing ruling (2026-09-04): the generated-table
infrastructure lands, but the lifecycle columns are surfaced as an INTERIM drift
NOTICE comparator rather than hard-flipped to witness-written cells ("make drift
visible as a NOTICE first, don't hard-flip behavior"). New files:
`statusgen/readmetable.go` (region render/rewrite + hand-edit lint + the
`assertedVsDerivedNotices` drift comparator), `statusgen/regen.go` (the
`regen --readmes` verb), `statusgen/readmetable_test.go`. `parse.go`/`model.go`
gain the `board:` frontmatter key; `main.go` dispatches `regen` and wires
`checkReadmeTables` into `--lint`; `init.go` gains `--dry-run` + a positional
target and scaffolds the README-regen step. This stream's README is the first
`board: generated` example.


Fail-first (clause 9): the rule-47 hand-edit guard is shown reddening on mutated
code — row 4 above edits an authoring cell inside the markers and `--lint` goes
`rc=1`; the unedited tree lints `rc=0` (full-repo `--lint --root ..`), and
`TestReadmeTableHandEditProblem` pins both the positive (authoring-cell edit →
PROBLEM) and the negative (a lifecycle-cell edit is preserved, not flagged
offline). The drift comparator's three-state honesty is pinned by
`TestReadmeTableDriftNotice` (an `unknown` derived cell never produces a NOTICE).

**Held at `implemented`.** Verify rows 5 and 6 are BLOCKED-ON-HUMAN (workflow-file
change the implementing App cannot push); the online drift-NOTICE lane and the
schedule/PR path activate when a human lands the workflow change described in the
PR body. A could-not-check is not a pass.
### Non-implementer verifier run — VERIFY: HELD (rows 1-4,7,8 PASS; rows 5-6 FAIL on the still-unlanded human-gated workflow half) — 2026-09-15 sonnet-5-verifier (verify-desk dispatch), merged main `0bf1166`

Runner ≠ implementer. Isolated worktree off `origin/main` (HEAD == `origin/main`
exactly, confirmed `git merge-base --is-ancestor HEAD origin/main`). Offline;
statusgen built from source, not PATH. `gate: model`, `risk: {regulatory: no,
customer: no, irreversible: no, sensitive-data: no}` (risk-clear). This is the
third non-implementer pass; the two prior passes (2026-09-04 implementer,
2026-09-06 verifier PR #570) both landed the same rows-1-4,7,8-PASS /
rows-5-6-BLOCKED shape. Nine days later, rows 5-6 are unchanged: the
`.github/workflows/assay-statusgen.yml` diff the brief's task 3 calls for
(`schedule:` trigger + `pull-requests: read`/`issues: read` on the regen job)
still has not been pushed by a human. Row 4, could-not-check in the prior pass
(env writeguard blocked `sed -i ''` from a shared-homed session), is a full
PASS this run: this worktree's `sed` is GNU sed 4.10 (not BSD/macOS sed), so the
brief's literal `sed -i ''` invocation fails on argument parsing in this
environment — not a guard block. Re-running the same edit with GNU-compatible
`sed -i 's/.../.../ '` syntax (same edit, same file, same intent) executed
cleanly and exercised the real lint path end-to-end.


**Risk-bearing value.** Enumeration of literal constants this item's diff introduces (merged main, `statusgen/readmetable.go`):
- `briefsMarkerBegin = "<!-- statusgen:briefs:begin -->"` @ `statusgen/readmetable.go:45`
- `briefsMarkerEnd = "<!-- statusgen:briefs:end -->"` @ `statusgen/readmetable.go:46`
- `board: "generated"` opt-in frontmatter value @ `statusgen/parse.go:27`
- `[skip-status-regen]` loop-guard marker — reused unchanged from the pre-existing regen job (`statusgen/init.go:560,772` scaffold; matched by the workflow's own skip regex), not new to this brief.

Ranked by irreversibility: the `[skip-status-regen]` marker is the only one whose
value, if wrong, has a systemic blast radius (a mismatch loops CI on every push to
main) — the other three are inert opt-in/marker strings whose failure mode is a
`PROBLEM`/NOTICE, not a loop or a write to the wrong place.

`RISK-VALUE: DERIVED — the [skip-status-regen] loop-guard marker (statusgen/init.go:560, matched by the skip regex the workflow's own \`if:\` evaluates) is reused unchanged from the pre-existing single-writer STATUS.md job; a mismatched string would re-trigger the regen job on its own commit and loop CI. Confirmed unchanged and matched on merged main. Reversible (a string literal, not a destructive default).`

`RISK-VALUE: N/A — enumeration over statusgen/readmetable.go + parse.go found no other bound/threshold; briefsMarkerBegin/End and the board:generated opt-in are inert marker/opt-in strings, fail-safe by construction (absence of the markers is a hard error at render time, not a silent no-op; absence of board:generated leaves the README on the pre-existing hand-table path).`

The `pull-requests: read` / `issues: read` reconcile-job scope named in the prior
pass's risk analysis is **not present on merged main** to derive a value from —
it is part of the still-unlanded workflow-file half (rows 5-6).

**VERIFY: HELD.** Unchanged verdict shape from the 2026-09-06 pass (PR #570):
every row attributable to this brief's shipped code (1,2,3,4,7,8) PASSES — row 4
now checked directly rather than mechanism-corroborated. Rows 5 and 6 FAIL
because the `.github/workflows/assay-statusgen.yml` `schedule:` trigger +
read-only reconcile-job permissions are the documented BLOCKED-ON-HUMAN half (an
App cannot push `.github/workflows/**`; the brief itself holds at `implemented`
for exactly this reason, task 3's intended diff described in PR #428's body).
This is a human-activation wait, not a shipped-code defect — no CFR row. Status
stays `implemented`; no flip to `verified`. Nine days elapsed since the last
verify pass with no change to the blocking file: escalating as a `help wanted`
issue on this repo (the human hand-off was previously described only in PR
bodies, never durably filed) so this stops silently recurring across verify
passes.
### Non-implementer verifier re-run — VERIFY: HELD (blocked-on-human workflow-file gap, already tracked) — sonnet-5-verifier (verify-desk dispatch), @ merged main `951ca784d100a7d201a28a34033da6709ec2ec8f`, 2026-09-18

Runner ≠ implementer. Own detached temp worktree off origin/main. Offline envelope observed (`KUBECONFIG=/dev/null`). No PR opened, no push, no status flip attempted.


Scope traceability: all 8 rows map 1:1 to their Verify rows. `git log` confirms the workflow file's last relevant commit (ca2df898f) is unrelated to schedule/reconcile — the workflow-file half remains unlanded, unchanged since the 2026-09-06 and 2026-09-15 passes.

RISK-VALUE: DERIVED — `[skip-status-regen]` loop-guard marker @ .github/workflows/assay-statusgen.yml:161 (matched by skip conditions @ lines 92,194; reused unchanged from statusgen/init.go:560,772) — confirmed present, matched, unchanged. Reversible string literal.
RISK-VALUE: N/A — enumeration over readmetable.go + parse.go found no other bound/threshold/timeout; briefsMarkerBegin/End and board:generated are inert marker/opt-in strings, fail-safe by construction.

VERIFY: HELD — rows 1,2,3,4,7,8 pass on shipped code. Rows 5,6 fail because the `.github/workflows/assay-statusgen.yml` schedule trigger + reconcile-job permissions are the documented BLOCKED-ON-HUMAN half (an App cannot push .github/workflows/**) — a human-activation wait, not a shipped-code defect. Already tracked at medici-finance/assay#1175 (OPEN, help wanted, 9+ days) — no new issue filed. Third consecutive non-implementer pass with the identical shape. Status stays implemented, no flip.
### Non-implementer verifier pass — VERIFY: HELD (rows 1,2,3,4,7,8 PASS; rows 5,6 FAIL on the documented BLOCKED-ON-HUMAN workflow-file half; 4th consecutive pass, shape unchanged since 2026-09-06) — verify-desk-dispatch-20260920T0246Z (verify-desk dispatch), @ merged main `e4109205`, 2026-09-20

Isolated worktree at origin/main (0/0), offline envelope (`KUBECONFIG=/dev/null`), read-only, non-implementer.


RISK-VALUE: DERIVED — the [skip-status-regen] loop-guard marker: writer at .github/workflows/assay-statusgen.yml:161 and both skip guards :92/:194 carry the identical literal on merged main (scaffold parity at statusgen/init.go:560,772), so the regen job's own commit cannot re-trigger the workflow; mismatch would loop CI, hence top-ranked. Reversible string literal.
RISK-VALUE: N/A — enumeration over statusgen/readmetable.go + parse.go found no other bound/threshold/timeout/limit; briefsMarkerBegin @ readmetable.go:45, briefsMarkerEnd @ :46, board:"generated" opt-in @ parse.go:27 are inert marker/opt-in strings, fail-safe by construction (missing markers = hard error at readmetable.go:396, not a silent no-op). The pull-requests: read / issues: read scopes the Deliverables name are not on merged main to derive (rows 5-6, unlanded half).

VERIFY: HELD — rows 1,2,3,4,7,8 PASS on shipped code (row 4 checked end-to-end this run); rows 5,6 FAIL on the documented BLOCKED-ON-HUMAN workflow-file half (schedule: trigger + read-only reconcile-job permissions in .github/workflows/assay-statusgen.yml — an App cannot push .github/workflows/**; the brief holds at implemented for exactly this). Board row stays implemented, Verified cell stays —; no flip. Activation wait tracked at #1175 (help wanted); not re-filed.

### Non-implementer verifier run — VERIFY: BLOCKED — 6/8 pass, 2 could-not-check, 0 fail (rows 1-4,7,8 PASS on shipped code; rows 5-6 could-not-check — the human-gated workflow-file half is still unlanded; shape unchanged since 2026-09-06) — 2026-09-23 claude-opus-4-8-verifier (verify-desk dispatch), merged main `39866201`

Runner ≠ implementer. Isolated detached worktree off `origin/main` (HEAD == origin/main ==
`39866201ce48acdce1f9b14d1cae38eb2b7eff38`). Offline envelope (`KUBECONFIG=/dev/null`), read-only,
no PR/push/flip. `gate: model`, `risk: {regulatory: no, customer: no, irreversible: no,
sensitive-data: no}` (risk-clear). statusgen built from source for rows 1-8; the execution witness
(`statusgen verifyrun`) ran from the pinned shim v1.0.26.


**Risk-bearing value — enumerate → rank → derive.** Literal constants this item's diff introduces
or changes (merged main):
- `briefsMarkerBegin = "<!-- statusgen:briefs:begin -->"` @ statusgen/readmetable.go:45
- `briefsMarkerEnd = "<!-- statusgen:briefs:end -->"` @ statusgen/readmetable.go:46
- `Board` opt-in value `"generated"` @ statusgen/parse.go:27
- `[skip-status-regen]` loop-guard marker — regen commit message @ .github/workflows/assay-statusgen.yml:161, matched by the skip guards @ :92 and :194; scaffold parity @ statusgen/init.go:560 and :772

Ranked by irreversibility: only `[skip-status-regen]` has systemic blast radius (a mismatch loops
CI on every push to main); the markers and the `board:"generated"` opt-in are inert strings whose
failure mode is a PROBLEM/NOTICE, not a loop or a mis-write.

`RISK-VALUE: DERIVED — [skip-status-regen] loop-guard marker @ .github/workflows/assay-statusgen.yml:161 (writer) matched verbatim by the skip conditions @ :92 and :194, scaffold parity @ statusgen/init.go:560,772 — confirmed present, identical, and unchanged on merged main. It is right because the regen job commits with this exact marker and its own skip `if:` excludes any head commit carrying it, so the job cannot re-trigger on its own commit; a mismatched string would loop CI. Reversible string literal.`

`RISK-VALUE: N/A — enumeration over statusgen/readmetable.go + parse.go found no other bound / threshold / tolerance / timeout / limit / authority binding; briefsMarkerBegin @ readmetable.go:45, briefsMarkerEnd @ :46 and board:"generated" @ parse.go:27 are inert marker/opt-in strings, fail-safe by construction (a board: generated README missing its markers is a hard error at readmetable.go:396 / lint PROBLEM at :430, never a silent no-op; absence of board: generated leaves the pre-existing hand-table path). The pull-requests: read / issues: read scopes named in the Deliverables are NOT on merged main (rows 5-6, unlanded half), so there is no value there to derive.`

**VERIFY: BLOCKED — 6/8 pass, 2 could-not-check, 0 fail.** Rows 1,2,3,4,7,8 PASS on this brief's
shipped code (row 4 checked end-to-end this run). Rows 5,6 are could-not-check because the
`.github/workflows/assay-statusgen.yml` `schedule:` trigger + read-only reconcile-job permissions
are the documented BLOCKED-ON-HUMAN half (an App cannot push `.github/workflows/**`; the brief holds
at `implemented` for exactly this reason). A human-activation wait that has not happened, not a
shipped-code defect — recorded as could-not-check (human-action), never as pass. Status stays
`implemented`; no flip to `verified`.

Rows 5-6 need the schedule trigger and read permissions added to the statusgen workflow, a human
workflows-scope push tracked at #1175. Rows 2-4 carry Verify-table command defects, repaired above
(brief's `--root .` roots at statusgen/; BSD `sed -i ''` under GNU sed).


### Non-implementer verifier run — VERIFY: BLOCKED — 6/8 pass, 2 could-not-check (human-action), 0 real defects — 2026-09-27 claude-opus-5-5-verifier (verify-desk dispatch), merged main 9585b4b6

Runner is not the implementer. Detached worktree off origin/main (HEAD == origin/main == 9585b4b6cc2e).
Offline envelope (KUBECONFIG=/dev/null), read-only; no PR, push or status flip. gate: model, risk
all-no (risk-clear). Rows 1-8 were also run by hand from source; the witness table above is the
statusgen verifyrun execution witness (pinned shim v1.0.27), stamped clean at 9585b4b6cc2e.

Per-row key output (hand runs):
- Row 1: exit 0, ok 0.306s; 6 tests RUN and PASS, 0 SKIP (Render, RewriteAndIdempotent, MarkersMissing, HandEditProblem, DriftNotice, EscapesPipeInTitle).
- Row 2: exit 0. The literal --root . form roots at statusgen/, which has no docs/ (trivial no-op); the corrected --root .. form also exits 0 and leaves the README diff empty, non-table changed lines = 0 (README canonical on main). Witness output hash sha256:e3b0c44298fc is the empty-output hash.
- Row 3: exit 0; porcelain count 0 after two consecutive regens, for both the literal and the corrected --root .. form (idempotent).
- Row 4: PASS by hand, FAIL in the witness. By hand: the literal BSD sed -i '' form fails under this host's GNU sed 4.10 (exit 2, "can't read s/^| 01 |...": dialect, not a guard block, file untouched); the same edit in GNU form, then --lint --root .. gives rc=1 with exactly one PROBLEM: "derived-board README: hand edit to a generated table — row 01 authoring cells (title/wave/effort) differ from the brief frontmatter; regenerate with statusgen regen --readmes". README restored, tree clean. The witness fail (exit 2) is a check-definition defect: the row's Command cell carries unescaped pipe characters inside the sed pattern, so the table parser truncates the command to its first fragment (see witness row 4). The BSD sed dialect is the second layer of the same defect.
- Row 5: exit 1, KeyError: 'on'. The parsed trigger block has only pull_request and push; there is no schedule trigger.
- Row 6: exit 1, count 0. The three permissions blocks (workflow lines 57, 97, 205) declare only contents: read.
- Row 7: exit 0; 1.
- Row 8: exit 0; 1 (scaffold parity in init.go).

What changed since the previous pass at 39866201: the statusgen workflow file changed once, in PR #1691 (an auto-flip comment rewrite). That change added neither a schedule trigger nor read scopes, and the PR's own workflow hunk was reverted because the App lacks workflows permission. The second skip guard now sits at line 203 instead of line 194. A desk-side board-reconcile writer also landed: deskreconcile, PR #1457, under tools/desk/cmd. Its commit message says it replaces the scheduled-CI path that issue #1175 is about. This brief's Verify rows for the workflow still assert the workflow shape, so re-scoping them to that verb is an authoring decision, not a verifier's. Issue #1175 is still OPEN (help wanted), with no comments.

**Risk-bearing value: enumerate, rank, derive.** Literals this item introduces or changes, on merged main:
- briefsMarkerBegin = "<!-- statusgen:briefs:begin -->" @ statusgen/readmetable.go:45
- briefsMarkerEnd = "<!-- statusgen:briefs:end -->" @ statusgen/readmetable.go:46
- Board opt-in value "generated" @ statusgen/readmetable.go:418, statusgen/regen.go:58 and :119 (the field is declared at statusgen/parse.go:27)
- [skip-status-regen] loop-guard marker: the regen commit message @ .github/workflows/assay-statusgen.yml:161, matched by the skip guards @ :92 and :203; scaffold parity @ statusgen/init.go:560 and :772 (the GitLab rule regex is @ :749)
- The Deliverables name pull-requests: read and issues: read, but neither is on merged main (rows 5-6).

Ranking: only [skip-status-regen] has a systemic blast radius (a mismatch loops CI on every push to main). The markers and the opt-in are inert strings whose failure mode is a PROBLEM or NOTICE. All are reversible string literals.

RISK-VALUE: DERIVED — [skip-status-regen] = "chore(status): regenerate [skip-status-regen]" @ .github/workflows/assay-statusgen.yml:161 — the regen job commits with this exact marker, and both push-triggered jobs' if: guards (:92, :203) exclude any head commit containing it, so the job cannot re-trigger on its own commit. The literal is identical at the writer, both guards and the init.go scaffold (:560, :772). A mismatch would loop CI.

RISK-VALUE: N/A — enumeration over statusgen/readmetable.go, regen.go and parse.go found no bound, threshold, tolerance, timeout, limit or authority binding. briefsMarkerBegin/End (readmetable.go:45-46) and the "generated" opt-in are marker and opt-in strings that fail safe by construction: a board: generated README without markers is a hard error or lint PROBLEM, never a silent no-op, and without the opt-in the README stays on the hand-table path. The pull-requests: read and issues: read scopes named in the Deliverables are not on merged main, so there is no value to derive (open question, carried by rows 5-6).

**VERIFY: BLOCKED — 6/8 pass (rows 1,2,3,4,7,8 on shipped code; row 4 end-to-end by hand), 2 could-not-check (rows 5-6, human-action).** The schedule trigger and read-only reconcile permissions in the statusgen workflow are still the unlanded human-gated workflow-file half (an App cannot push .github/workflows). This is unchanged since 2026-09-06 and tracked at #1175. The witness fail on row 4, and the --root . form in rows 2-3, are Verify-table check-definition defects, not code defects. Status stays implemented; no flip.
### Non-implementer verifier run — VERIFY: FAIL — 6/8 pass, 2 fail (rows 5-6: the workflow-file half is still unlanded), 0 could-not-check — 2026-09-30, merged main 024c87b01aba

What moved since the last run (on-main Evidence at 9585b4b6, 2026-09-27): nothing that bears on this brief. Between 9585b4b6 and 024c87b01aba the only change to the brief, the statusgen workflow, and statusgen readmetable.go / regen.go / init.go / parse.go is the Evidence block the brief itself gained. The Verify table is unchanged. The workflow's last change is still #1691, which was comment-only. #1175 is still OPEN (help wanted).

The verifier is not the implementer. Worktree: detached, off origin/main, with HEAD == origin/main == 024c87b01aba8f6c7dd7ccd939e647a9b936be09 (a re-fetch showed no movement). Offline envelope (KUBECONFIG=/dev/null), read-only; no PR, push or status flip. Frontmatter: `gate: model`, risk all-no. The hand rows ran statusgen from source; the witness came from the pinned shim v1.0.29. All commands ran from the repo root. Grounded expectation before reading prior Evidence: rows 1-4, 7 and 8 pass, and rows 5-6 fail because the workflow file has not changed. Caveat: the brief was read whole, so its earlier Evidence blocks were visible when that expectation was formed.


Execution witness below, from `statusgen verifyrun --brief docs/streams/derived-board/brief-04-generated-table.md --dry-run --root <worktree>` with the pinned shim v1.0.29. It is kept exactly as emitted. Witness row 4 fails because the Command cell is shredded: its unescaped pipes truncate the command to its first fragment (lint NOTICE `[shredded-cell]`). That is a check-definition defect; the hand run of row 4 above is the full check.


**Scope traceability.** Every hand row names the Verify row it discharges. Rows 2, 3 and 4 each carry an as-authored run and a corrected run. No verified work falls outside a Verify row.

**Findings.**
- F1 (rows 5-6): the workflow half of Task 3 is still unlanded. The statusgen workflow has no schedule trigger, no `board/reconcile` PR path and no pull-requests/issues read scopes. This is unchanged since 2026-09-06 and tracked at #1175. The regen job's committed path also covers STATUS.md only. No workflow on main runs `regen --readmes` (`git grep -e '--readmes' -- .github` has no match), so CI never regenerates the generated README table. Landing the schedule trigger and scopes alone would not close the gap.
- F2 (row 8): the row is weak. It passes on a comment line. The init scaffold does run `statusgen regen --readmes --root .` on push, but its reconcile / drift step is commented out, and it has no schedule trigger or read scopes. So "scaffold parity" in the Task 3 sense (reconcile step + schedule + PR path) is not present in the scaffold either.
- F3 (check definitions): row 4's Command cell is shredded, with raw pipes, and uses BSD-only `sed -i ''`. Rows 2 and 3 use `--root .` from inside statusgen, which is a trivial no-op. Row 1 is flagged `[gotest-run-vacuous]`. All four are lint NOTICEs or verifier-observed defects in the table, not code defects.
- F4 (risk inputs): lint NOTICE `[risk-files-crossread]`. The brief declares a path under .github/workflows yet answers all four risk questions "no".

**Risk-bearing value: enumerate, rank, derive.** The trigger fires fail-safe because the brief's declared files touch a risk-classed path (.github/workflows). Literals this item introduces or changes, as they stand on merged main:
- `briefsMarkerBegin = "<!-- statusgen:briefs:begin -->"` @ statusgen/readmetable.go:45
- `briefsMarkerEnd = "<!-- statusgen:briefs:end -->"` @ statusgen/readmetable.go:46
- `briefTableHead = "| # | Brief | Wave | Effort | Status | Verified | Reviewed |"` (plus separator) @ statusgen/readmetable.go:50-51
- `statusAt, verifiedAt, reviewedAt, width = 4, 5, 6, 7` (canonical lifecycle-column offsets) @ statusgen/readmetable.go:256
- `Board == "generated"` opt-in @ statusgen/readmetable.go:418, statusgen/regen.go:58 and :119 (field declared at statusgen/parse.go:27)
- `[skip-status-regen]`, carried in commit message `chore(status): regenerate [skip-status-regen]` @ .github/workflows/assay-statusgen.yml:161, matched by the push-job guards @ :92 and :203; scaffold parity @ statusgen/init.go:560 and :772 (GitLab rule @ :749)
- Named in the Deliverables but absent on merged main, so there is no literal to derive: `schedule:` (hourly), `pull-requests: read`, `issues: read`, branch `board/reconcile`

Ranking: only `[skip-status-regen]` has a systemic blast radius. The regen job pushes as a GitHub App, whose pushes DO trigger workflows. The markers, header, column offsets and opt-in are inert. If one were wrong, the result would be a lint PROBLEM, a NOTICE or a mis-rendered table, not a loop. All are reversible string or integer literals.

RISK-VALUE: DERIVED — `[skip-status-regen]` = "chore(status): regenerate [skip-status-regen]" @ .github/workflows/assay-statusgen.yml:161 — This value is right for three reasons. First, the regen job pushes with the board-writer App token, not GITHUB_TOKEN, so its own push re-fires push-triggered workflows. Second, both push jobs' `if:` guards (:92, :203) exclude any head commit containing this exact literal, and the literal is byte-identical at the writer, both guards and the init.go scaffold (:560, :772). Third, today the paths filter (loop guard 1) also excludes the STATUS.md-only commit. The generated README tables live under docs/**, which IS in that paths filter, so once README regeneration is wired into CI (F1) this marker becomes the only loop guard. A mismatch then would loop CI on every push to main.
RISK-VALUE: N/A — enumeration over statusgen/readmetable.go, regen.go and parse.go found no bound, threshold, tolerance, timeout, limit or authority binding beyond the marker and opt-in strings and the column offsets 4/5/6/7 @ readmetable.go:256. Those offsets are canonical defaults, overridden whenever a header row names better ones, and are pinned by the RewriteAndIdempotent test. They are reversible and need no derivation. The Deliverables' read scopes and hourly schedule are not on merged main (rows 5-6), so there is no value to derive.

rows_passed=6 rows_total=8

VERIFY: FAIL — Rows 1, 2, 3, 4, 7 and 8 pass on shipped code. Rows 5 and 6 are checked-failed: the instrument looked, and the schedule trigger and the pull-requests/issues read scopes are absent from the statusgen workflow on merged main. Earlier passes recorded this same observation as could-not-check or BLOCKED, but a check that ran and found the property missing is a fail. The cause has not changed. It is the unlanded, human-gated workflow-file half (an App cannot push .github/workflows), already tracked at #1175, not a regression in shipped code. Status stays `implemented`; no flip.

### 2026-10-02 non-implementer verifier run — 2026-10-02T22:56Z — 6/8 pass by hand, 2 fail (rows 5-6: the workflow-file half is still unlanded) — merged main e1d99484ffd9

Runner is not the implementer. Detached worktree at merged main e1d99484ffd9, left clean. Throwaway HOME; statusgen built from source at that sha (go1.27.1, darwin). `gate: model`; risk answers all `no`. Stream README row 04 reads `implemented`, Verified and Reviewed cells empty. Commands are the Verify table's rows as authored; long paths are named in words here.


Execution witness (`statusgen verifyrun --dry-run`, nothing written): 5 of 8 rows proven, exit 1. Rows 1, 2, 3, 7, 8 pass; rows 5 and 6 fail on exit 1; row 4 fails on exit 2 because the row's unescaped pipes shred the command cell to `sed -i '' 's/^` before it reaches the shell. The table has no `check:ci` row and no `--consumers` row.

Vacuity. Rows 1, 4, 7 and 8 discriminate: the ReadmeTable tests, the hand-edit PROBLEM string, the briefs markers and the `reconcile` text in the init scaffold all first appear in the implementing commit bad7f5324 (the scaffold had zero `reconcile` matches and no --dry-run flag before it), and row 4's unmutated baseline lints clean. Row 8 is weak: its one match is a commented, opt-in step in the scaffold. Rows 2 and 3 are non-discriminating as authored (the --root . form renders nothing, so they would pass with the feature absent); the --root .. form is the one that exercises the code.

Since the 2026-09-27 outcome record (blocked, 3 of 8 witnessed, at 9585b4b6): the workflow file, readmetable.go, regen.go, parse.go, init.go, the tests and this README are unchanged; main.go and the brief-rules doc changed without affecting any row; the brief gained Evidence only. #1175 is still open (help wanted; triaged 2026-10-01 as watching, waiting on a maintainer). The witness now proves rows 2 and 3 as well (5 of 8, was 3 of 8).

RISK-VALUE: DERIVED — commit marker = "chore(status): regenerate [skip-status-regen]" @ the statusgen workflow line 161 — the regen job commits with this literal and both push-triggered jobs' `if:` guards (lines 92 and 203) exclude any head commit containing it, so the job cannot re-trigger on its own commit; the same literal is in the init scaffold (statusgen/init.go:560 and :772). A mismatch would loop CI. Reversible by an edit.

RISK-VALUE: N/A — enumeration over readmetable.go, regen.go, parse.go and the init.go changes found no bound, threshold, tolerance, timeout or limit. The remaining literals are the two briefs markers (readmetable.go:45-46), the `generated` opt-in (parse.go:27) and the canonical column offsets 4/5/6/7 (readmetable.go:256, overridden by a header row); all are reversible and fail safe. The hourly schedule and the two read scopes the Deliverables name are not on merged main, so there is no landed literal to derive.

A model cannot advance this brief: rows 5 and 6 need a workflow-file change that an App cannot push. Status stays `implemented`.

VERIFY: FAIL — 6/8 pass by hand (rows 1, 2, 3, 4, 7, 8; rows 2-3 non-discriminating as authored), 2 checked-failed (rows 5-6: no schedule trigger and no pull-requests/issues read scopes in the statusgen workflow on merged main). Cause is the unlanded human-gated workflow-file half, tracked at #1175 (open); not a shipped-code defect. Witness 5/8.

## Review
Gate: model. Reviewer records verdict + date in the stream README table.
Reviewer question: can the scheduled job and the push-to-main job race on the same
README? Describe the interleaving that would produce a lost write, or show why the
branch + single-writer identity prevents it.
