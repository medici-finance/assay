---
brief: assay:assay:statusgen:18
title: '`--scan-issues`: print a notice when an open issue derives `gate: human` and its placeholder reads `gate: model` (detect only, no write)'
why: >-
  The issue scanner decides once, when it first writes a placeholder, whether the item needs a
  human sign-off. Triage sets the `risk:high` label and the scanner does not wait for triage, so
  on the ordinary path the label arrives after the placeholder and the item keeps `gate: model`.
  Nothing reports that. The only cover is an instruction to the triage session, added by
  statusgen/17. #2405 asked whether the scanner should ever revisit a stored gate, and the
  maintainer answered with its option c, detect only. This brief builds that: the scan prints
  one notice for each such item and changes nothing. A missed item is then printed on every
  scan until a person raises the gate by hand, and the first run lists the placeholders that
  already exist. The desk's scan drain discards that output, so the line is read only by
  running the scan directly; a `--dry-run` scan prints it and writes nothing.
wave: 2
depends: ["statusgen/17"]
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [2405]
design: DR-gate-rederive
outcome: none
schema: brief-v2
version: 1
authored: 2026-10-08 by the-desk session (on behalf of the driver)
sources:
  - "#2405 — the question and its three options (a keep derive-once, b raise on every scan, c detect only). The maintainer's answer, in their own login, is comment 6070714706 (2026-10-08T22:58:41Z), whole text `c — DR-gate-rederive`"
  - "docs/streams/decisions/DR-gate-rederive.md — the design-decision record that transcribes that answer; this brief cites it through `design:`"
  - "statusgen/scanissues.go — `planScan`: the existing-placeholder skip this brief adds the comparison to, and the `notices` slice it returns"
  - "statusgen/placeholder.go — `derivePlaceholderGate` (what an issue derives) and `parsePlaceholderFile` (what a placeholder reads as)"
  - "statusgen/main.go — `emitNotices`: the notice convention this brief reuses"
  - "statusgen/17 — adds `risk:high` to the label set that derives `gate: human`, and the intake-desk sentence this brief extends"
  - "freshness-checked 2026-10-08 @ 979e5453f (origin/main) — `planScan` skips an existing placeholder without reading its gate; no Go file compares a stored gate with the issue's labels; statusgen/17 is `todo`, so `risk:high` is not yet in `riskGateLabels` and its skill bullet is not yet in the tree; no open PR touches `statusgen/scanissues.go`"
consumers:
  - "statusgen/scanissues.go: fixed-here (this brief; the comparison at the existing-placeholder skip and the notice it appends)"
  - "plugins/assay/skills/intake-desk/SKILL.md: fixed-here (this brief; two sentences appended to the scored-triage bullet statusgen/17 adds)"
  - ".cursor/skills/intake-desk/SKILL.md: fixed-here (canonical Cursor delivery of the intake-desk notice guidance)"
  - ".cursor/assay-managed.json: fixed-here (canonical manifest digest for the regenerated intake-desk skill)"
  - "tools/desk/cmd/scanloop/lane.go: out-of-scope (the drain runs `statusgen --root . --scan-issues` and discards that command's output when it succeeds, so it does not show the notice; relaying it is not part of the answer on #2405 and is left open, see Context)"
  - "statusgen/transcribescan.go: out-of-scope (the same-repo transcriber has the same skip and prints its own notices under its own prefix; it ships inert and no workflow in this repo runs it, and the answer on #2405 names the scan)"
---

# Brief 18 — notice for a placeholder gate the issue has outgrown

## Context

files:
- `statusgen/scanissues.go` — in `planScan`, the comparison at the existing-placeholder skip and the notice it appends.
- `statusgen/scanissues_test.go` — the two new tests named in Verify.
- `plugins/assay/skills/intake-desk/SKILL.md` — two sentences appended to one bullet in the scored-triage section.
- `.cursor/skills/intake-desk/SKILL.md` and `.cursor/assay-managed.json` — canonical generated Cursor delivery of the changed skill (Task 8).
- `docs/streams/statusgen/brief-18-gate-mismatch-notice.md` — this brief's consumer routings (Task 6).
- `changelog/feat-assay--statusgen--18.md` — the per-PR fragment this repo enforces.

single-point-of-failure: a person reading the notice and editing the placeholder. The notice
changes no gate, by the answer on #2405. One layer sits behind it and does not depend on the
notice being read: the instruction statusgen/17 adds, by which a triage session that scores an
item `risk:high` and finds `gate: model` labels the issue `help wanted` and names the file. It
fires once, at triage, on a session's reading; the notice fires on every scan, from the labels.
The PR-diff risk gate is not a layer for this fault. It keys on the changed paths and reads
neither the label nor the placeholder, so it stops such an item only when its paths happen to
trip it. One known hole is recorded, not closed: the desk's scan drain discards the scan's
output when the scan succeeds (see facts), so in that lane the notice is printed and not
shown.

facts (all read on main @ 979e5453f, 2026-10-08):
- **The decision.** #2405 put three options. The maintainer answered `c — DR-gate-rederive`
  (comment 6070714706). Option c as the issue wrote it: "detect only: the scan prints one notice
  per open issue whose labels and title derive `human` while its placeholder stores
  `gate: model`; the edit stays a hand edit". The record is
  `docs/streams/decisions/DR-gate-rederive.md`.
- **Where the scanner skips.** `planScan` in `statusgen/scanissues.go` walks each scanned
  repo's OPEN issues. For each one it computes `labels := labelNames(iss.Labels)`, skips the
  issue if a label is excluded, and then skips it if `existing[repo+"#"+number]` is set. That
  second skip is the site. At it the scanner holds the issue's labels and title and has not
  read the placeholder's gate.
- **What `existing` holds.** A set of `repo#issue` keys and nothing else. It is built by
  `existingPlaceholderIssues` from every stream's root placeholders (`s.Placeholders`, each a
  parsed `*Placeholder` with `Repo`, `Issue`, `Path`, `Status`, `Gate`), and then seeded with
  the keys of placeholders in each stream's `done/` archive. The skip site therefore needs a
  way to reach the root placeholder for a key; the archive seed can stay a bare key.
- **What an issue derives.** `derivePlaceholderGate(labels, title)` in
  `statusgen/placeholder.go` returns `human` or `model`. It is the same call, with the same
  arguments, that `planScan` makes a few lines later when it first writes a placeholder. Use
  that function; do not add a second rule. Once statusgen/17 lands it returns `human` for a
  `risk:high` label. It already returns `human` for a `funds` or `security` label and for the
  words `auth`, `funds` or `security` in the title or a label, plus any deployment additions.
  The notice follows all of them, as option c says ("labels and title").
- **What a placeholder reads as.** `parsePlaceholderFile` sets `Gate` from the file's `gate:`
  line when there is one. With no `gate:` line it derives the gate from the file's stored
  labels and an empty title. The scanner always writes the line, so the second case reaches
  only hand-written or older files. This brief compares against the parsed `Gate`, so a file
  with no `gate:` line that reads as `model` is reported and one that reads as `human` is not.
- **The notice convention.** `planScan` returns `notices []string`. `runScanIssues` appends
  them to the un-block notices and calls `emitNotices` (`statusgen/main.go`), which sorts them
  and prints each to stderr as `NOTICE: <text>`. Every scan notice text starts `scan-issues: `.
  `emitNotices` runs before the dry-run branch, so a notice prints with and without
  `--dry-run`. A notice never changes the exit code: `runScanIssues` returns non-zero only for
  a refused scan, a tree it cannot load, a partly unread scan or a failed write. This brief
  reuses that convention unchanged and adds no flag, no stdout line and no exit code.
- **Closed and excluded issues never reach the site.** The loop is over open issues, so a
  closed issue is not visited. An open issue carrying an excluded label takes the earlier
  `continue`. The same scan retires both placeholders in its close-out sweep.
- **A retired placeholder can belong to an open issue.** A placeholder with `status: done`
  whose issue is open and not excluded is reactivated by the same scan: rewritten to `todo`
  in place, or moved from `done/` back to the stream root. Its path can change during the run.
- **The desk drain does not show the notice.** `tools/desk/cmd/scanloop/lane.go` runs
  `statusgen --root . --scan-issues` through a step that discards the command's output, so
  after a successful scan nothing the scan printed is shown. No workflow in this repo runs
  `--scan-issues`. A person or session sees the notice by running the command directly;
  `--dry-run` prints it and writes nothing.
- **The notice carries no text from the issue.** It names the repo, the issue number and the
  placeholder's repo-relative path. It does not print the title or a label, so nothing an issue
  author wrote reaches a reader through it. An issue's author can edit its title and so cause
  a notice; the notice only ever asks for a stricter gate.

Out of scope. None of these is decided by this brief, by #2405's answer or by the record:
1. Changing a stored gate from the scan, in either direction. That is option b of #2405, which
   was not taken.
2. Editing any existing placeholder. The first run of the notice is the worklist for #2405's
   second question; each edit stays a hand edit, one item at a time.
3. A way to silence the notice for an item a person deliberately keeps at `gate: model`. Such
   an item is reported on every scan.
4. Showing the notice in the desk's scan drain, or anywhere other than the scan's stderr.
5. The same-repo transcriber (`--transcribe-scan`), which has the same skip.
6. Who may set or remove `risk:high`, and the keyword list. Both are as statusgen/17 left them.

design-fit:
  owner: `statusgen/scanissues.go` — `planScan`, which owns what a scan reports about an issue whose placeholder already exists
  contract: none — what a scan reports about an existing placeholder has no row in the semantic-owner index; one function owns it and the derivation it calls is `derivePlaceholderGate`, unchanged
  retires: []
  weight: verbs 0, flags 0, refusals 0, notices +1, rule-text lines +5 (two sentences in the intake-desk skill, as wrapped in Task 5)
  why-add: >-
    The notice goes into the owner, at the line that already holds both inputs, and reuses the
    existing notice path; no second mechanism is added. Adding nothing was option a of #2405
    and the answer ruled it out. Retiring the triage instruction from statusgen/17 to pay for
    the notice was considered and rejected: the instruction puts the item in front of a named
    person through a `help wanted` label, and the notice only prints a line that the desk
    drain does not show. The skill sentences are added because the bullet they extend is where a
    triage session reads what to do about a late `risk:high`.

## Ground rules
- NEVER push to main or trigger workflows by hand. Feature branch + draft PR only.
- Stop at `implemented` — you do not set verified/done.
- Detect only. This change writes no file, plans no write and changes no exit code. Do not add
  a `scanPlan` or `closeOutPlan` for a mismatch, and do not touch `renderPlaceholder`,
  `applyCloseOut` or `parsePlaceholderFile`.
- Call `derivePlaceholderGate` with the issue's labels and title, exactly as the first-write
  path does. Do not add a `risk:high` check of your own and do not change the vocabulary.
- The notice text carries the repo, the issue number and the placeholder path. Never the title
  and never a label.
- Never suggest lowering a gate. A placeholder that reads `gate: human` produces no notice,
  whatever the issue derives.
- Add tests as new functions. Do not edit or loosen an assertion in an existing test. If an
  existing test goes red because its fixture now produces this notice, report it in the PR.
- This brief needs statusgen/17's change in the tree. If `"risk:high"` is not in
  `riskGateLabels`, or the skill bullet Task 5 extends is absent, report NEEDS_CONTEXT.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Fail-first: write the tests in steps 3 and 4 before step 2, run Verify row 2, and paste the
   red output (zero mismatch notices, want three) into the PR body under `## Fail-first`.
2. In `planScan`, at the existing-placeholder skip, before the `continue`: for each ROOT
   placeholder that carries this `repo#issue` key, append one notice when all three hold:
   - its `Status` is not `done`;
   - its parsed `Gate` is `model`;
   - `derivePlaceholderGate(labels, iss.Title)` is `human`.

   The notice text is exactly this, with the placeholder's path relative to the scan root and
   written with forward slashes (the same form `scanPlan.Rel` uses):

   ```
   scan-issues: <repo>#<N> derives gate: human but placeholder <rel> reads gate: model — the scan does not change it; set gate: human in the file by hand
   ```

   Give the skip site a lookup from the key to the root placeholders (a map built beside
   `existing` from `s.Placeholders` is enough). Leave the archive seed as a bare key: a
   placeholder in `done/` is never compared. A placeholder that is retired when the scan reads
   it is not reported in that scan, including when the same scan reactivates it; after the
   reactivation it is an active root placeholder and the next scan reports it. A `--dry-run`
   scan plans the reactivation and writes nothing, so it does not report such an item until a
   writing scan's reactivation is in the tree it reads. One line is
   appended per mismatching placeholder file. The scanner never creates a second placeholder
   for an issue, so in a tree it maintains that is one line per issue.
3. `TestScanGateMismatchNotice` (planned) in `statusgen/scanissues_test.go`, through `planScan`
   with `fixtureLister` and `blessAll` on a `scanFixtureRepo` root. Count the notices that
   contain `derives gate: human but placeholder`. Placeholders are at the stream root with
   `status: todo` unless stated, and titles are neutral unless stated:
   - stored `gate: model`, issue open with `[bug, risk:high]` → one notice, equal to the full
     text above with this repo, number and `docs/streams/alpha/<file>`;
   - stored `gate: model`, issue open with `[bug]` and the title `rotate the auth token cache`
     → one notice (the title derives `human`), and the notice does not contain the title;
   - no `gate:` line and stored labels `[bug]`, issue open with `[bug, risk:high]` → one notice;
   - stored `gate: human`, issue open with `[bug, risk:high]` → none;
   - stored `gate: human`, issue open with `[bug]` (a gate raised by hand on an issue that
     derives `model`) → none;
   - no `gate:` line and stored labels `[risk:high]`, issue open with `[risk:high]` → none;
   - stored `gate: model`, issue open with `[bug]` → none;
   - stored `gate: model` and stored labels `[risk:high]`, issue absent from the open list
     (closed) → none, and the close-out plan for it is still `retire`;
   - stored `gate: model`, issue open with `[risk:high, verify-gate]` (an excluded label) →
     none, and the close-out plan is still `retire-label`;
   - `status: done` and stored `gate: model` at the stream root, issue open with `[risk:high]`
     → none, and the close-out plan is still `reactivate`;
   - the same, with the file in the stream's `done/` archive → none, and the plan is still
     `reactivate`;
   - a placeholder for a second scanned repo with the same issue number as the first case,
     stored `gate: human`, its issue open with `[risk:high]` → none: the lookup is keyed by
     repo and number, not number alone. Write this file's frontmatter in the test, because
     the `placeholderFile` helper fixes the repo.

   Then assert the total is exactly three, that no creation plan exists for any of these
   issues, and that a second `planScan` call over the same streams returns the same three.
4. `TestScanGateNoticeWritesNothing` (planned) in the same file, through `runScanIssues` on a
   temp root shaped like `TestScanIssuesDryRunWritesNothing`'s, holding one placeholder with
   stored `gate: model` whose issue is open with `[bug, risk:high]` and nothing else to do.
   Run it with `dryRun` true and again with `dryRun` false, capturing stderr with
   `captureStderr`. For each run assert: the exit code is 0; stderr holds exactly one line
   that starts `NOTICE: scan-issues: ` and contains `derives gate: human but placeholder`; the
   placeholder's bytes are identical before and after; and the sorted list of file paths
   under the scanned stream directory is identical before and after.
5. In the intake-desk skill's scored-triage section, append these TWO sentences to the end of
   the bullet statusgen/17 added (the bullet that begins "`risk:high` gates the placeholder, at
   first write only" and ends "in it by hand."). Keep the wording: Verify row 5 pins four of
   its clauses and that it directly follows statusgen/17's sentence. Re-wrap the bullet if the
   file needs that. Edit only that bullet and leave every generated block alone.

   ```
   `statusgen --scan-issues` prints one `NOTICE` for each such item on every pass, with or
   without `--dry-run`, naming the issue and the placeholder file, until the file reads
   `gate: human`: that line is the mechanical signal that this edit is still owed. The desk's
   scan drain does not show it; read it by running `statusgen --root . --scan-issues --dry-run`,
   which writes nothing.
   ```

   The text says where the signal is and how to read it. It says the desk drain does not
   show it, because it does not, so a triage session does not take the line for a reminder
   someone else is already reading.
6. In this brief's frontmatter, change the two `consumers:` entries that read `follow-up
   statusgen/18` to `fixed-here`, keeping each site and its parenthesised note. Leave the two
   `out-of-scope` entries as they are. Verify row 7 refuses a leftover `follow-up`.
7. Add the changelog fragment.
8. Regenerate the Cursor skill twin and its tracked manifest with the canonical
   `deskinstall --harness cursor --forge github --repo . --bundle plugins/assay` placement.
   Keep the generated delivery diff to the intake-desk skill and its manifest digest, and
   declare both as `fixed-here` consumers. Do not edit the generated files by hand.

## Verify (executable — no prose-only DoD items)
Every row that runs one named test anchors its selector, writes the output to a file and asserts
that test's `--- PASS:` line, so a missing or renamed test fails the row. Row 4 runs four
selector groups, the first of them (`Scan`) unanchored, and asserts the `--- PASS:` lines of
both tests this brief adds. Rows 1–6, 8 and 9 read the tree and run the same before and after
merge. Row 7 reads git history: it pins the delivering commit and its first parent, so it runs
on merged main or any later commit and needs a checkout with full history.

| # | Command | Expect | Class |
|---|---------|--------|-------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | exit 0 | check:ci |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | exit 0; through `planScan`, the three mismatching placeholders (a late `risk:high` label, a gate word in the title, a file with no `gate:` line that reads `model`) each get exactly one notice with the pinned text, and the nine others get none: stored `human` beside a `human` issue, a hand-raised `human` beside a `model` issue, a gate-less file that reads `human`, `model` beside `model`, a closed issue, an excluded label, a retired placeholder at the root and in the archive, and a same-numbered issue in a second repo. The total is three on the first and on a second pass. Mutation: with the appended notice removed the row exits 1 (zero notices, want three); with the `Gate` condition dropped it exits 1 on the stored-`human` cases; with the `Status` condition dropped it exits 1 on the retired case | check:ci +mutation |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | exit 0; through the `--scan-issues` entrypoint, with and without `--dry-run`: the run exits 0, stderr carries exactly one `NOTICE: scan-issues: ` line for the mismatch, the placeholder's bytes are unchanged and no file under the stream directory was created, moved or removed. Red when the change writes the placeholder, plans a write for it, or changes the exit code | check:ci +flow |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | exit 0; every existing test that plans or runs the issue scan passes, so none depended on a skipped placeholder producing no notice, and the run includes both tests this brief adds. The four selectors are `Scan` (every test with Scan in its name), `^TestCloseOut`, `^TestRe[oa][pc]` (the reopen and reactivate tests) and `^TestLabelHold`; together they cover every test that calls `planScan` or `runScanIssues` directly. The row replaces a whole-package run: that run includes statusgen/36's two skew tests, which the selectors here exclude because they fail by design unless `SG_OLD_BIN` names a prior release binary that only CI supplies (ruling on medici-finance/assay#4459), and on a loaded host it needs more than 1200s. CI's own `go test` step runs the whole package with the baseline; this row does not, and needs no baseline, no network and nothing beyond the checkout. Red at the pre-delivery base: neither new test exists there, so the first `grep -F` exits 1 although the selected tests pass. Red when an existing scan test regresses | check:ci +neighbour |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | exit 0; the skill's scored-triage section, read with its lines joined so that re-wrapping does not matter, carries the new text directly after the sentence statusgen/17 added (the first pattern spans the two), and it says what is printed, what it names, when it stops, that the desk drain does not show it and how to read it. A `.` in a pattern stands for a backtick. Red when the text is absent, does not directly follow statusgen/17's sentence, or lacks a clause. The row does not pin that nothing follows the text in the bullet. The row reads the skill's text. Whether the scan prints what the text says is rows 2 and 3 | check:ci +dereference |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | exit 0; the intake-desk skill still passes every skill check after the two-sentence edit, and no generated block drifted | check:ci |
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | exit 0, run on merged main or any later commit that has the delivery in its history: no `consumers:` entry routes to this brief as a follow-up, and the instrument, pinned to the delivering merge commit (the merge of the delivering pull request, #4539) and its first parent, corroborates all four `fixed-here` entries, disproves none, and lists the two `out-of-scope` entries as unchecked. The row names both commits, so it does not depend on `origin/main` or on the checked-out commit being the base of anything. It needs the full local history: a shallow or history-less checkout makes the instrument report could-not-check (exit 2), which is not a pass. Red at the pre-delivery base: the delivery commit is not in that tree's history (exit 2) and the brief there still routes two entries as follow-ups (the first grep). Red when a `fixed-here` path is missing from the delivery diff (the instrument reports `DISPROVED` and exits 1) | check |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | exit 0; the scan-level test statusgen/17 adds still passes: an existing `gate: model` placeholder for a `risk:high` issue is neither re-planned nor re-read as `human`. The notice was added beside the derive-once rule and did not change it. Red when that test is absent, which means statusgen/17 has not landed | check:ci +neighbour |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | exit 0; the generated Cursor skill contains the same notice guidance and its manifest digest matches. Before canonical regeneration this check reports both paths as `content-differs` | check:ci +dereference |

Pre-mortem — "this shipped and was wrong; what went wrong?":

| Failure mode | Caught by |
|---|---|
| The notice also fires for a placeholder that reads `human`, or reads as advice to lower a gate | row 2 (the stored-`human` and hand-raised cases) |
| The notice never fires: the lookup misses, or is keyed by issue number alone | row 2 (three expected, and the second-repo case) |
| An issue gets two notices in one scan | row 2 (the count is exact) |
| The change writes the placeholder or changes the exit code | row 3 |
| The notice prints the issue's title or a label | row 2 (the title case) and row 3 (one pinned line) |
| The derive-once rule was changed along the way | rows 4 and 8 |
| The skill sentences are missing, misplaced or say something else | row 5 |
| statusgen/17 has not landed, so `risk:high` derives `model` | rows 2, 5 and 8 go red |
| Nobody sees the notice, because the desk drain drops the scan's output | no row. Review-only: it is outside the answer on #2405, routed `out-of-scope` in `consumers:` and listed under Out of scope |
| An item a person deliberately keeps at `gate: model` is reported on every scan | no row. Review-only: a known limit, listed under Out of scope |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->
### Non-implementer verifier run — 2026-10-29 — claude-opus-5-5 (strong), source 9e61aee3f8e9

Verified on merged main at source 9e61aee3f8e946198214101938c0420ca37d7f6a (delivered by PR #4539, merge commit c49e6877db03). Brief frontmatter: gate model, every risk answer no, not irreversible.

The check:ci rows 1-6, 8 and 9 ran inside the closed admission bracket: host open-bracket, then the verify-runner v1.0.65 image (linux/amd64) under docker run with network none, read-only root, all capabilities dropped and the receipt mounted read-only, then host close-bracket; the bracket digest reports verdict=match. Row 7 is classed check (it needs git history and the forge-free consumers instrument), so it ran on the host through verifyrun with only that row selected. Both witness blocks below are the tool's own bytes.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:2b7f5c595340 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:93fd5e2962cc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && GOWORK=off go test -count=1 -timeout 600s .` | fail exit=1 sandbox=container-netns | sha256:0e25d1bbcf30 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:aa57cc340c0a | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:d972e8243ca7 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:54208d57d196 | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:45a7cf09742c66449d44c13be973ed4b287736e750b4de6f320474fc5a2c821b
Container-Image: sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f
Verification-Attestation: medici-finance/assay#4836 run=15fd02d3a7a5083f2c4828d21ffa67644535b5d76c5d0b9a53922e19b3487728 source=9e61aee3f8e946198214101938c0420ca37d7f6a brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=15fd02d3a7a5083f2c4828d21ffa67644535b5d76c5d0b9a53922e19b3487728 source=9e61aee3f8e946198214101938c0420ca37d7f6a tree=sha256:45a7cf09742c66449d44c13be973ed4b287736e750b4de6f320474fc5a2c821b witness=sha256:8a67081672870e0cc86f11a13dd48fb798e2c8ad54dc1f3168f3c4c4eb14fb51 opened=2026-10-29T17:51:18Z closed=2026-10-29T18:07:27Z before=receipt after=check-verifier

#### Host witness (row 7)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --base "$(git merge-base refs/remotes/origin/main HEAD)" > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved' "${TMPDIR:-/tmp}/sg18-r7.out"` | fail exit=2 | sha256:e3b0c44298fc | 2026-10-29 | assay-verifier-app[bot] @ 9e61aee3f8e9 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4836 run=15fd02d3a7a5083f2c4828d21ffa67644535b5d76c5d0b9a53922e19b3487728 source=9e61aee3f8e946198214101938c0420ca37d7f6a brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 5, 6, 8 and 9 pass inside the container lane (7 of 9).
- Row 4 is could-not-run in this environment: no test failed. The container run of the package suite stopped at the row's own 600s budget (`panic: test timed out after 10m0s`, no failing test reported; the tests still running at the deadline were unrelated to this brief). Two separate causes stand in the way, neither in this brief's delivery: (a) the host was under heavy load from other verifier containers (load average 37-58 on 16 cores), and the emulated linux/amd64 package suite needs well over 600s like that; (b) since this brief merged, the package also contains the witness skew tests TestWitnessSkewOldReader and TestWitnessV1Unchanged (statusgen/36). They fail by design when SG_OLD_BIN is unset, and CI sets it through statusgen/fetch-baseline.sh before go test. Row 4's literal command does not provide it. So at the current source, row 4 as written cannot exit 0 outside CI on any host.
- Row 7 exits 2 on merged main. That is the consumers instrument's COULD-NOT-CHECK: once merged, the merge-base of main and HEAD is HEAD itself, so the diff is empty and the brief is "not in the diff". Nothing was disproved. The row is pinned to the pre-merge form and cannot pass on merged main.

#### Supplemental host observations — no acceptance credit

All of these were recorded on 2026-10-29 by the same verifier session that produced the witnesses above, at the same source unless a different commit is named.

- Row 4 diagnosis: the full package suite on the darwin-arm64 host, with the budget raised to 40m, finished in 845.8s. 2959 top-level tests passed and exactly two failed: TestWitnessSkewOldReader and TestWitnessV1Unchanged, both reporting "SG_OLD_BIN is unset". Then statusgen/fetch-baseline.sh fetched the v1.0.52 baseline and checked it against that release's checksums.txt (sha256 01aed27b2b90…). With SG_OLD_BIN pointing at it, both tests pass (`--- PASS: TestWitnessSkewOldReader`, `--- PASS: TestWitnessV1Unchanged`, ok 5.254s). Every test in the package therefore passes once CI's precondition is supplied. The only remaining gap is the 600s budget under this host's load.
- Row 7 post-merge replay, following the instrument's own recipe for a merge commit (check out M^2 and use its own merge-base). It used a scratch clone at PR head b7668886e24f, with refs/remotes/origin/main set to f2e232039c99 (the merge's first parent), so the merge-base resolves to the PR base 8663d6ae0579. Row 7's exact command was run there and exited 0: 4 corroborated, 0 disproved, 2 unchecked as out of scope (two files outside this brief's claims), 0 briefs claiming nothing.
- Row 2 discrimination (mutations in a scratch clone at the source, reverted afterwards): removing the appended notice gives exit 1, "got 0 mismatch notices, want 3". Dropping the placeholder-gate condition gives exit 1, "got 6 … want 3". Dropping the done-status condition gives exit 1, "got 4 … want 3". The test pins each of the three conditions independently.

#### Risk-bearing values

Enumerated over the delivery diff 8663d6ae0579..b7668886e24f (7 paths). The literals that decide behaviour: the derived-gate comparison == "human" (statusgen/scanissues.go:499), the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:501), the notice text (statusgen/scanissues.go:508), the placeholder key repo + "#" + issue number (statusgen/scanissues.go:439 and :497), the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:207-211), the regenerated cursor manifest digest for intake-desk (.cursor/assay-managed.json:24), and the test's want-count 3 (statusgen/scanissues_test.go:2069). No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the three gate and status conditions.

RISK-VALUE: "human" / "model" (statusgen/scanissues.go:499, :501) — derived: derivePlaceholderGate returns only these two values (statusgen/placeholder.go:169-176), and Task 2 names the mismatch as derived human against a file reading model. Row 2's mutations show the test fails when the gate condition is dropped.
RISK-VALUE: "done" (statusgen/scanissues.go:501) — derived: done is the retired-placeholder status the brief excludes from the notice. Row 2's mutation shows the test fails (4 notices, not 3) when the condition is dropped.
RISK-VALUE: placeholder key repo + "#" + number (statusgen/scanissues.go:439, :497) — derived: the key includes the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers the second-repository case.

**VERIFY: BLOCKED** — 7 of 9 rows pass at source 9e61aee3f8e9. Row 4 is could-not-run here (600s budget exceeded under host load, plus the SG_OLD_BIN precondition added after delivery that only CI supplies; with it supplied, every package test passes). Row 7 is COULD-NOT-CHECK on merged main (pre-merge-pinned row, exit 2; the post-merge replay corroborates 4 of 4 with 0 disproved). No obligation was observed to fail.
### Non-implementer verifier run — 2026-10-30 — claude-opus-5-5 (strong), source 40925e8233c8

Re-verified on merged main at source 40925e8233c8a63d70682e77ca333e665f1f955e (delivery unchanged: PR #4539, merge commit c49e6877db03; no file of the delivery changed between the earlier run's source 9e61aee3f8e9 and this one). Brief frontmatter: gate model, every risk answer no, not irreversible.

The check:ci rows 1-6, 8 and 9 ran inside the closed admission bracket: host open-bracket, then the verify-runner v1.0.66 image (native linux/arm64) under docker run with network none, read-only root, all capabilities dropped, the home and its git directory mounted read-only and the receipt mounted read-only, then host close-bracket; the bracket digest reports verdict=match. Row 7 is classed check (it needs git history and the forge-free consumers instrument), so it ran on the host through verifyrun with only that row selected. Both witness blocks below are the tool's own bytes.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:ba918aab06aa | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:500917e72f25 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && GOWORK=off go test -count=1 -timeout 600s .` | fail exit=1 sandbox=container-netns | sha256:a9a57494acb4 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:aa57cc340c0a | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:54208d57d196 | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#4945 run=affdbf44e1214494bd29966c8dffca23f238bc81c241b6437c275ff5195aae48 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=affdbf44e1214494bd29966c8dffca23f238bc81c241b6437c275ff5195aae48 source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:d32a6595cf6ddcc83012653ef25e9d8541ff6bfc941b311338647ecad281b0be opened=2026-10-30T01:32:09Z closed=2026-10-30T01:39:00Z before=receipt after=check-verifier

#### Host witness (row 7)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --base "$(git merge-base refs/remotes/origin/main HEAD)" > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved' "${TMPDIR:-/tmp}/sg18-r7.out"` | fail exit=1 | sha256:e3b0c44298fc | 2026-10-30 | assay-verifier-app[bot] @ 40925e8233c8 (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#4945 run=affdbf44e1214494bd29966c8dffca23f238bc81c241b6437c275ff5195aae48 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 5, 6, 8 and 9 pass inside the container lane (7 of 9).
- Row 4 is could-not-run as written (its witness Result is fail exit=1; for the verdict it counts as could-not-run): no test of this brief and no scan test failed. The suite finished well inside the row's 600s budget on the native arm64 image, so the earlier run's timeout cause is gone. Exactly two tests failed, TestWitnessSkewOldReader and TestWitnessV1Unchanged (statusgen/36), each reporting "SG_OLD_BIN is unset". Under the ruling on medici-finance/assay#4459 these tests fail by design unless SG_OLD_BIN names the v1.0.52 baseline binary. CI exports it through statusgen/fetch-baseline.sh before go test, and row 4's literal command does not provide it. At this source the row as written cannot exit 0 outside CI on any host. That is a check-definition gap, not a delivery fault.
- Row 7 is could-not-check on merged main (its witness Result is fail exit=1; for the verdict it counts as could-not-run): the instrument disproved nothing. The row is pinned to the pre-merge form. On merged main the merge-base of main and HEAD is HEAD itself. With this Evidence edit uncommitted in the home, the instrument also reads the brief from the working tree and reports "0 corroborated, 0 disproved, 6 unchecked", every entry "unchanged since the merge-base", so the final grep fails (exit 1). The earlier run, which had no uncommitted edit, got exit 2. Either way the row's own Expect says it does not pass on merged main.

#### Supplemental observations — no acceptance credit

All of these were recorded on 2026-10-30 by the same verifier session that produced the witnesses above.

- **Row 4** (2026-10-30): row 4's exact command, unbracketed, in the same v1.0.66 arm64 image with network none and the home mounted read-only — expected exit 0; observed exit 1 after 304s. go test reported "FAIL ... statusgen 273.518s". The only failures were TestWitnessSkewOldReader and TestWitnessV1Unchanged, both "SG_OLD_BIN is unset".
- **Row 4** (2026-10-30): the same command and container, with SG_OLD_BIN set to a v1.0.52 baseline built from the v1.0.52 tag commit 2718fc978b74 for linux/arm64. This follows the build steps of fetch-baseline.sh's from-source mode, because v1.0.52 ships no linux-arm64 release asset. Expected exit 0; observed exit 0, "ok github.com/medici-finance/assay/statusgen 224.721s". Every test in the package passes once CI's precondition is supplied.
- **Row 7** (2026-10-30): row 7's exact command, run post-merge by the instrument's own recipe for a merge commit (check out M^2, use its own merge-base). It ran in a scratch clone at PR head b7668886e24f, with that clone's refs/remotes/origin/main set to f2e232039c99 (the merge's first parent), so the merge-base resolves to the PR base 8663d6ae0579. Expected exit 0 with "summary: 4 corroborated, 0 disproved". Observed exit 0, "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The two unchecked entries are the out-of-scope routings.
- **Row 2** (2026-10-30): discrimination check. Mutations were made in a scratch clone at source 40925e8233c8 and reverted afterwards, running the row's test selector. Expected each mutation to turn the row red. Observed: replacing the appended notice with a no-op gives exit 1, "got 0 mismatch notices, want 3". Dropping the placeholder-gate condition gives exit 1, "got 6 mismatch notices, want 3". Dropping the done-status condition gives exit 1, "got 4 mismatch notices, want 3". The test pins each of the three conditions independently.

#### Risk-bearing values

Enumerated over the delivery diff 8663d6ae0579..b7668886e24f (7 paths), re-read at this source. None of these lines changed since the earlier run. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:499);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:501);
- the notice text (statusgen/scanissues.go:508);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:439 and :497);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:207-211);
- the regenerated cursor manifest digest for intake-desk, b7e2d1b2e86b… (.cursor/assay-managed.json:24);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the three gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:499, :501 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:169-176), and Task 2 defines the mismatch as a derived human against a file that reads model. The notice can therefore only ask for a stricter gate. The row 2 mutation shows the test fails when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:501 — done is the retired-placeholder status that Task 2 excludes from the notice. The row 2 mutation shows the test fails (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:439, :497 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: BLOCKED** — 7 of 9 rows pass at source 40925e8233c8. Row 4 is could-not-run as written: the only failing tests are the two statusgen/36 skew tests, which need the SG_OLD_BIN precondition that only CI supplies. With it supplied, every package test passes, well inside the 600s budget. Row 7 is could-not-check on merged main: the row is pinned pre-merge, and the post-merge replay corroborates 4 of 4 with 0 disproved. No obligation was observed to fail.
### Non-implementer verifier run — 2026-11-10 — claude-opus-5-5 (strong), source 612750a12406

Verified on merged main at source 612750a12406f19a96a83e6ea7687d794f772f9f. The delivery is PR #4539, merge commit c49e6877db03, first parent f2e232039c99. Since that merge, the delivered lines in statusgen/scanissues.go are unchanged; the only edits to that file wrap two forge CLI calls in ghGuard, and the intake-desk skill gained one unrelated boot note above the scored-triage section. Brief frontmatter: gate model, every risk answer no, not irreversible. The Verify table re-derives to 9 rows, all from-base, 0 author-added.

The check:ci rows 1-6, 8 and 9 ran inside the closed admission bracket. The host ran open-bracket with a fresh module cache. The verify-runner v1.0.81 image (native linux/arm64, pinned by the release digest) then ran under docker with network none, a read-only root, all capabilities dropped and no-new-privileges. The home, its git directory, the module cache and the receipt were all mounted read-only. The host then ran close-bracket, and the bracket digest reports verdict=match. The witness block below is the tool's own bytes.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:87d1ffd4b36d | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:54208d57d196 | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6008 run=4e5e101cf7f84c8960f67daa26c80edd3ba25d9d93e2894d7343a8ad6a77493b source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=4e5e101cf7f84c8960f67daa26c80edd3ba25d9d93e2894d7343a8ad6a77493b source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:780aa738f5b97672d3f24a58b9c5f07d397dec7cd1b5ad15f95915559cb02817 opened=2026-11-10T08:32:36Z closed=2026-11-10T08:33:16Z before=receipt after=check-verifier

#### Host-lane witness (row 7, class check)

Row 7 reads git history and builds the consumers instrument, so it ran on the host as `statusgen verifyrun --rows 7` in the home. The tool appended the block below; it is copied here byte for byte, and the in-home append was then restored.

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-10 | assay-verifier-app[bot] @ 612750a12406 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6008 run=4e5e101cf7f84c8960f67daa26c80edd3ba25d9d93e2894d7343a8ad6a77493b source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong


#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container lane, and row 7 passes in the host lane: 9 of 9. Row 4 is the re-derived selector form. It ran all four selector groups, including both tests this brief adds, and it is no longer the whole-package run that failed before on the statusgen/36 baseline precondition.
- Row 7's consumers summary matched the expected line: 4 corroborated, 0 disproved, 2 unchecked, 0 briefs claiming nothing.
- An earlier host launch of row 7 that passed --witness was refused by verifyrun as a usage error, before any row ran, because v1.0.81 accepts --witness only with the container bracket. It ran no row and is not an attempt.
- The admission check passes after the Evidence draft, and the home is clean.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:499);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:501);
- the notice text (statusgen/scanissues.go:508);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:439 and :497);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:209-213; they moved down two lines because of the unrelated boot note);
- the cursor manifest digest for the intake-desk skill, now 9103e830c765… (.cursor/assay-managed.json:25; regenerated since delivery, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:499, :501 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:501 — done is the retired-placeholder status that Task 2 excludes from the notice. Row 2's fixture holds both the root and the archive retired cases.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:439, :497 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: VERIFIED** — 9 of 9 rows pass at source 612750a12406 (rows 1-6, 8 and 9 in the closed container bracket, row 7 on the host). Gate model, every risk answer no, fail-first owed on no row.
**VERIFY: PASS** — correction to the 2026-11-10 verdict line above: its marker read VERIFIED, which is not in the verdict vocabulary; the verdict is PASS, 9 of 9 rows at source 612750a12406. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.
### Non-implementer verifier run — 2026-11-13 — claude-opus-5-5 (strong), source f9c836b11e51

Verified on merged main at source f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e in the dispatched detached home (attestation medici-finance/assay#6386, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99. Brief frontmatter: gate model, every risk answer no, not irreversible. Since the 2026-11-10 run at 612750a12406, statusgen/scanissues.go gained the scan-stream README opener (an unrelated fix) and the intake-desk skill reworded one credential sentence outside the scored-triage section. The delivered comparison and notice lines are byte-identical; they moved from lines 499-508 to 556-565.

One attempt under one admission (run 2da1a056584905f1), in two lanes whose `--rows` selections are disjoint and together cover all 9 rows:

- Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 05:13:32Z to 05:13:39Z. It used the installed statusgen v1.0.83 as `statusgen verifyrun --rows 7 --dry-run`, under a minimal PATH (the desk tools, git, go and jq only), offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.
- The check:ci rows (1-6, 8 and 9) ran in the released verify-runner v1.0.83 image (linux/arm64, native; statusgen v1.0.83, go1.27.3, git 2.56.0), pinned by digest, inside an admission bracket opened and closed on the host, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 05:12:26Z and closed at 05:13:04Z, and `--bracket-digest` reports verdict=match.

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6386 run=2da1a056584905f185fccbb0a2a56104111edfc2dd96b8fb1921779b99ee7c0a source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:cbdde98c4454 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:ad62f7f21902 | 2026-11-13 | assay-verifier-app[bot] @ f9c836b11e51 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6386 run=2da1a056584905f185fccbb0a2a56104111edfc2dd96b8fb1921779b99ee7c0a source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2da1a056584905f185fccbb0a2a56104111edfc2dd96b8fb1921779b99ee7c0a source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e tree=sha256:ddf3f991f55d0a522bcbc08983a0f8ff908262ab3891e6b58cb7c43f76d46bfa witness=sha256:f64bc739ee2a1882419571af53cddb225a1e767b5ecf63c60a2507c2b4536723 opened=2026-11-13T05:12:26Z closed=2026-11-13T05:13:04Z before=receipt after=check-verifier

#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container bracket, and row 7 passes in the host lane: 9 of 9 required rows, none unrun.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7's consumers output reads "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the home was clean after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-13 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (05:14:11Z-05:14:34Z, darwin-arm64 host, minimal PATH, GOPROXY=off). Each mutation was made in a copy extracted with git archive outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md:209-213);
- the cursor manifest digest for the intake-desk skill, now 8c981ff91fb7… (.cursor/assay-managed.json:25; it has been regenerated since the delivery, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source f9c836b11e51 (rows 1-6, 8 and 9 in the closed container bracket, row 7 in the host lane). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.
### Non-implementer verifier run — 2026-11-13 (second) — claude-opus-5-5 (strong), source a49aa8cb6a2d

Verified on merged main at source a49aa8cb6a2da82207cde13b8c935e652ce29662 in the dispatched detached home (attestation medici-finance/assay#6426, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99. Brief frontmatter: gate model, every risk answer no, not irreversible. This pass re-runs the whole table because a changelog input changed after the earlier 2026-11-13 run at f9c836b11e51. Between the two sources, statusgen/ is unchanged. The intake-desk skill and its Cursor twin gained a scan-worktree paragraph outside the scored-triage section, and the Cursor manifest digest for that skill moved with it. Two changelog fragments were added for other work. The delivered comparison and notice lines are byte-identical at statusgen/scanissues.go:556-565.

One attempt under one admission (run ae433ad561e4f593), from 14:59:31Z to 15:01:12Z, in two lanes whose `--rows` selections are disjoint and together cover all 9 rows:

- The check:ci rows (1-6, 8 and 9) ran in the released verify-runner v1.0.83 image (linux/arm64, native), pinned by digest, inside an admission bracket opened and closed on the host, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 14:59:51Z and closed at 15:00:49Z from inside the home, and `--bracket-digest` reports verdict=match. No row here runs muhar, so the read-only home did not affect any row.
- Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 15:01:02Z to 15:01:12Z. It used the installed statusgen v1.0.83 as `statusgen verifyrun --rows 7 --dry-run`, under a minimal PATH (the desk tools, git, go and jq only), offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.
- At 14:59:16Z, before the attempt, one open-bracket call was refused with no receipt written because the module-cache directory it named already held an earlier run's files. It ran no row and is not an attempt. The bracket was then opened against a new, empty directory.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:b96ca73acc77 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:ad62f7f21902 | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:1d0ccbb1d9817abf4e359c1968c41661ab5805a0a80b15fd2950aa3a2fcc7ebe
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6426 run=ae433ad561e4f593b3272be2e09f92aa25cc9a650aba5a824aefeb82b86a7b3e source=a49aa8cb6a2da82207cde13b8c935e652ce29662 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ae433ad561e4f593b3272be2e09f92aa25cc9a650aba5a824aefeb82b86a7b3e source=a49aa8cb6a2da82207cde13b8c935e652ce29662 tree=sha256:1d0ccbb1d9817abf4e359c1968c41661ab5805a0a80b15fd2950aa3a2fcc7ebe witness=sha256:685fc182ccc072c0dd12f01eb1ff59bffeb3243d945ba6d33ab73aa7b5c7d8dd opened=2026-11-13T14:59:51Z closed=2026-11-13T15:00:49Z before=receipt after=check-verifier

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-13 | assay-verifier-app[bot] @ a49aa8cb6a2d (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6426 run=ae433ad561e4f593b3272be2e09f92aa25cc9a650aba5a824aefeb82b86a7b3e source=a49aa8cb6a2da82207cde13b8c935e652ce29662 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container bracket, and row 7 passes in the host lane: 9 of 9 required rows, none unrun.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7's consumers output reads "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- Row 9 passes against the regenerated Cursor twin, so the new manifest digest for the intake-desk skill matches its content.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the home was clean after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-13 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (15:01:31Z-15:02:04Z, darwin-arm64 host, minimal PATH, GOPROXY=off). Each mutation was made in a copy extracted with git archive outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, now 9254913d5dfc… (.cursor/assay-managed.json:25; regenerated since the earlier run, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source a49aa8cb6a2d (rows 1-6, 8 and 9 in the closed container bracket, row 7 in the host lane). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.

### Non-implementer verifier run — 2026-11-14 — claude-opus-5-5 (strong), source 876ca4bca37c

Verified on merged main at source 876ca4bca37c465d80158bc8c11a5f9346736ef0 in the dispatched detached home (attestation medici-finance/assay#6486, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99. Brief frontmatter: gate model, every risk answer no, not irreversible. This pass re-runs the whole table because the Cursor manifest and the tool pin changed after the 2026-11-13 run at a49aa8cb6a2d. Between the two sources, statusgen/, tools/skillslint/ and the intake-desk skill are byte-identical. In the Cursor manifest the version field moved and the digests of two other Cursor files changed; the intake-desk entry is unchanged. Under tools/desk/, deskdispatch, scanloop and some deskkit and cellctl tests changed; row 9 builds deskinstall from that module.

One attempt under one admission (run 1b21c60fe3da97db), from 06:15:22Z to 06:26:09Z, in two lanes whose `--rows` selections are disjoint and together cover all 9 rows:

- The check:ci rows (1-6, 8 and 9) ran in the released verify-runner v1.0.84 image (linux/arm64, native), pinned by digest, inside an admission bracket opened and closed on the host, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 06:24:52Z and closed at 06:25:31Z from inside the home, and `--bracket-digest` reports verdict=match. No row here runs muhar, so the read-only home did not affect any row.
- Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 06:25:58Z to 06:26:09Z. It used the installed statusgen v1.0.84 as `statusgen verifyrun --rows 7 --dry-run`, under a minimal PATH (the desk tools, git, go and jq, plus the system directories), offline (GOPROXY=off, GOTOOLCHAIN=local, the bracket's module cache), with KUBECONFIG pointed at the null device and no forge credential in the environment. The table and attestation line below are reproduced unchanged, and nothing was written to the home.

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:8327769aa4e8 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:ad62f7f21902 | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0
Container-Image: sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6486 run=1b21c60fe3da97db31de34dc846eff2cc7e462c1f31c0973f585dbd26cbb6196 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1b21c60fe3da97db31de34dc846eff2cc7e462c1f31c0973f585dbd26cbb6196 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 tree=sha256:91378ff254042b32cbaed37048db853565b9dee9fb49afd6a4997d4cbfa7a8b0 witness=sha256:5182e5bfad0e839d67b5139dfded5935eb6fa1e18747eb7e0c5619db5ae63a0f opened=2026-11-14T06:24:52Z closed=2026-11-14T06:25:31Z before=receipt after=check-verifier

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-14 | assay-verifier-app[bot] @ 876ca4bca37c (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#6486 run=1b21c60fe3da97db31de34dc846eff2cc7e462c1f31c0973f585dbd26cbb6196 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Row accounting

- Rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the container bracket, and row 7 passes in the host lane: 9 of 9 required rows, none unrun.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7's consumers output reads "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing". The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- Row 9 passes at this source, so the regenerated Cursor twin and its manifest still match the bundle after the manifest change.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the home was clean after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-14 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (06:28:00Z-06:28:27Z, darwin-arm64 host, minimal PATH, GOPROXY=off). Each mutation was made in a copy extracted with git archive outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.
- **Repository lint** (`statusgen --root . --lint`, host, v1.0.84): exit 1 on three PROBLEMs, all on other briefs (desk-tools/37, desktools-v2/65, forge-neutral/54: "could-not-check human authority: --acceptance-forge is required"). None names this brief. This is the repo-wide hold tracked at medici-finance/assay#4823.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, 9254913d5dfc… (.cursor/assay-managed.json:25; unchanged since the earlier run, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:166-177), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source 876ca4bca37c (rows 1-6, 8 and 9 in the closed container bracket, row 7 in the host lane). Gate model, every risk answer no. The verified flip is held by medici-finance/assay#4823, and the outcome record is blocked on it.

### Non-implementer verifier run — 2026-11-25 — claude-opus-5-5 (strong), source 77ff0f2222a2

Verified on merged main at source 77ff0f2222a28df926c38ad30fea4a368173712e in the dispatched detached home (attestation medici-finance/assay#7728, claude-opus-5-5, tier strong). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99; both are in this checkout's full history. Brief frontmatter: gate model, every risk answer no, not irreversible. This pass re-runs the whole table at a later source than the 2026-11-14 run at 876ca4bca37c. Between the two sources the delivered comparison and notice lines are byte-identical at statusgen/scanissues.go:556-565. Around them, runScanIssues now delegates to a new runScanIssuesWith, whose dry-run and write exits pass through a new finishPublish step (row 3 drives that entrypoint), and statusgen/placeholder.go gained a HandoffOpened field and a single-listing placeholderFilePaths. The intake-desk skill and its Cursor twin were rewritten outside the scored-triage bullet, and the Cursor manifest digest for that skill moved with them. tools/skillslint and tools/desk also changed; rows 6 and 9 build from them.

Two attempts under one admission (run 55b63484795c4f69), in two lanes whose `--rows` selections are disjoint and together cover all 9 rows. The host lane ran first and the container bracket last:

- Attempt 1. Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 06:35:24Z to 06:35:31Z. It used the installed statusgen v1.0.94 as `statusgen verifyrun --rows 7`, which appended the table below to this section itself. It ran under the declared verifier Git environment, offline (GOPROXY=off, GOTOOLCHAIN=local), with KUBECONFIG pointed at the null device. The table and attestation line are the tool's bytes, unchanged.
- Attempt 2. The check:ci rows (1-6, 8 and 9) ran from 06:36:20Z to 06:37:07Z in the released verify-runner v1.0.94 image, referenced by digest only (linux/arm64, native, no platform override), inside an admission bracket opened and closed on the host from inside the home, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges and a non-root uid. The home, its repository's git directory, the module cache and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 06:36:15Z and closed at 06:37:15Z, and `--bracket-digest` reports verdict=match.

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#7728 run=55b63484795c4f699ce69034f0ce0711fcd02ef7b91f3f268dfd4587fc1354ae source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:c7ca7a1a91b6 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:6bb20d956bb4 | 2026-11-25 | assay-verifier-app[bot] @ 77ff0f2222a2 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:826f3ddbdf2aa42df644af933918643f7ea76cae2e5f0043436155dc4bfd4a67
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7728 run=55b63484795c4f699ce69034f0ce0711fcd02ef7b91f3f268dfd4587fc1354ae source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=55b63484795c4f699ce69034f0ce0711fcd02ef7b91f3f268dfd4587fc1354ae source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:826f3ddbdf2aa42df644af933918643f7ea76cae2e5f0043436155dc4bfd4a67 witness=sha256:9ee8e88177a0ad551394b8ea974580ecd868342f571283f534932e5d250647cc opened=2026-11-25T06:36:15Z closed=2026-11-25T06:37:15Z before=receipt after=check-verifier

#### Row accounting

- Row 7 passes in the host lane (attempt 1), and rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the closed container bracket (attempt 2): 9 of 9 required rows, none unrun.
- Row 3 passes through the `--scan-issues` entrypoint as it now stands, with the publication step in the exit path: exit 0, one notice line, the placeholder bytes and the stream listing unchanged, with and without `--dry-run`.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7 asserts the consumers output line "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing", pinned to the delivery merge and its first parent. The four fixed-here entries are corroborated, and the two out-of-scope entries (the scanloop lane and the same-repo transcriber) are unchecked by design.
- Row 9 passes at this source, so the Cursor twin and its manifest digest match the bundle after the intake-desk skill rewrite.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the open and close steps re-admitted the same run. The home held only this Evidence edit after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-11-25 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (06:37:54Z-06:38:27Z, darwin-arm64 host, GOPROXY=off, GOTOOLCHAIN=local). Each mutation was made in a copy of statusgen and its five local replace modules, extracted with git archive at this source outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test exits 1: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it exits 1: "got 6 mismatch notices, want 3". The extra three are the two stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it exits 1: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99 (7 paths), and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the label set riskGateLabels = {"funds", "security", "risk:high"} that derivePlaceholderGate reads (statusgen/placeholder.go:93, from statusgen/17; this brief calls it unchanged);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, now 24430fdb260e… (.cursor/assay-managed.json:31; it moved with the skill rewrite since the earlier run, and row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:167-178), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case.

**VERIFY: PASS** — 9 of 9 rows pass at source 77ff0f2222a2 (row 7 in the host lane, rows 1-6, 8 and 9 in the closed container bracket). Gate model, every risk answer no.

### Non-implementer verifier run — 2026-12-03 — claude-opus-5-5 (tier any), source 3cc6967ba3da

Verified on merged main at source 3cc6967ba3daa2abefce10f94aa99440555a42cb in the dispatched detached home (attestation medici-finance/assay#8238, claude-opus-5-5, tier any). The runner is not the implementer. The delivery is medici-finance/assay#4539, merge commit c49e6877db03, first parent f2e232039c99; both are in this checkout's full history. Brief frontmatter: gate model, every risk answer no, not irreversible. No row is tagged risk-bearing, live, mutating or end-to-end, so no fail-first base run is owed. This pass re-runs the whole table at a later source than the 2026-11-25 run at 77ff0f2222a2. Between the two sources the delivered files (statusgen/scanissues.go, statusgen/placeholder.go, statusgen/scanissues_test.go, the intake-desk skill) are unchanged, and the Cursor manifest digest for the intake-desk skill is unchanged; statusgen/main.go, tools/desk and tools/skillslint changed elsewhere, and rows 3, 6 and 9 build from them.

Four attempts under one admission (run 58ffe09f91fc88ea). Each lane ran twice, and only the last pair of witnesses is shown here. The `--rows` selections of the two lanes are disjoint and together cover all 9 rows. The host lane ran before the container bracket each time:

- Attempts 1 and 2 are discarded as superseded. Attempt 1 was row 7 on the host (09:08:32Z-09:08:48Z) and attempt 2 was a container bracket for the other eight rows (opened 09:09:29Z, closed 09:11:05Z, `--bracket-digest` verdict=match). Every row passed. The host run's isolated HOME had no roster file, though, so its Runner cell carried the App identity with no on-behalf-of principal, and the lint flags that. Both witnesses were re-run in order rather than edited by hand: the host cell must not be restamped, and the container bracket has to stay the last attempt.
- Attempt 3. Row 7 (class check) reads git history, so it ran on the darwin-arm64 host from 09:16:06Z to 09:16:15Z, through the pinned statusgen v1.0.97 release binary as `statusgen verifyrun --rows 7`, which appended the table below to this section itself. It ran under the declared verifier Git environment, offline (GOPROXY=off, GOTOOLCHAIN=local), with a fresh HOME holding only a roster copy, Go caches outside the home, no forge credential in the row environment, and KUBECONFIG pointed at the null device. The table and attestation line are the tool's bytes, unchanged.
- Attempt 4. The check:ci rows (1-6, 8 and 9) ran from 09:16:55Z to 09:17:58Z in the released verify-runner v1.0.97 image, referenced by digest only (linux/arm64, native, no platform override), inside an admission bracket opened and closed on the host from inside the home, with `--timeout 45m` and every row's command unchanged. The open step filled a new, empty module cache and a roster copy outside the home. The container ran with network none, a read-only root, all capabilities dropped, no-new-privileges, a non-root uid and a private writable /tmp for HOME and GOCACHE. The home, its repository's git directory, the module cache, the roster copy and the receipt were all mounted read-only, and GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly were set. The bracket was opened at 09:16:51Z and closed at 09:18:07Z, and `--bracket-digest` reports verdict=match.

#### Host lane (row 7, class check)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 7 | `! grep -q -e '[:] follow-up statusgen/18' docs/streams/statusgen/brief-18-gate-mismatch-notice.md && cd statusgen && GOWORK=off go build -o "${TMPDIR:-/tmp}/sg18c" . && cd .. && "${TMPDIR:-/tmp}/sg18c" --root . --consumers --brief statusgen/18 --delivery c49e6877db037fe7595ea863c43bb40eedc771cf --base f2e232039c99455b0b9a7dacfe639f9f68b164d2 > "${TMPDIR:-/tmp}/sg18-r7.out" 2>&1 && grep -q -F -e 'summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing' "${TMPDIR:-/tmp}/sg18-r7.out"` | pass exit=0 | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) |
Verification-Attestation: medici-finance/assay#8238 run=58ffe09f91fc88eaedbad0a53e453395bafed767991152aedc1cc0491268131e source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=any

#### Container-lane witness (rows 1-6, 8, 9)

| # | Command | Result | Output | Date | Runner |
|---|---------|--------|--------|------|--------|
| 1 | `cd statusgen && GOWORK=off go build ./... && GOWORK=off go vet ./...` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 2 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateMismatchNotice$' -v . > "${TMPDIR:-/tmp}/sg18-r2.out" 2>&1 && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r2.out"` | pass exit=0 sandbox=container-netns | sha256:5a42b48343f9 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 3 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanGateNoticeWritesNothing$' -v . > "${TMPDIR:-/tmp}/sg18-r3.out" 2>&1 && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r3.out"` | pass exit=0 sandbox=container-netns | sha256:255fbc5f9354 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 4 | `cd statusgen && : > "${TMPDIR:-/tmp}/sg18-r4.out" && for p in Scan '^TestCloseOut' '^TestRe[oa][pc]' '^TestLabelHold'; do if ! GOWORK=off go test -count=1 -timeout 300s -run "$p" -v . >> "${TMPDIR:-/tmp}/sg18-r4.out" 2>&1; then exit 1; fi; done && grep -F -e '--- PASS: TestScanGateMismatchNotice' "${TMPDIR:-/tmp}/sg18-r4.out" && grep -F -e '--- PASS: TestScanGateNoticeWritesNothing' "${TMPDIR:-/tmp}/sg18-r4.out"` | pass exit=0 sandbox=container-netns | sha256:08099b8bb1dd | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 5 | `awk '/^## /{f=/^## Scored triage/} f{$1=$1; printf "%s ", $0}' plugins/assay/skills/intake-desk/SKILL.md > "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'in it by hand\. .statusgen --scan-issues. prints one .NOTICE. for each such item on every pass' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'naming the issue and the placeholder file, until the file reads .gate: human.' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'mechanical signal that this edit is still owed' "${TMPDIR:-/tmp}/sg18-r5.txt" && grep -q -e 'scan drain does not show it; read it by running .statusgen --root \. --scan-issues --dry-run., which writes nothing\.' "${TMPDIR:-/tmp}/sg18-r5.txt"` | pass exit=0 sandbox=container-netns | sha256:e3b0c44298fc | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 6 | `cd tools/skillslint && go build -o "${TMPDIR:-/tmp}/sg18-skl" . && "${TMPDIR:-/tmp}/sg18-skl" --root ../..` | pass exit=0 sandbox=container-netns | sha256:82675ba89442 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 8 | `cd statusgen && GOWORK=off go test -count=1 -timeout 300s -run '^TestScanRiskHighPlaceholderGate$' -v . > "${TMPDIR:-/tmp}/sg18-r8.out" 2>&1 && grep -F -e '--- PASS: TestScanRiskHighPlaceholderGate' "${TMPDIR:-/tmp}/sg18-r8.out"` | pass exit=0 sandbox=container-netns | sha256:0402bb278da5 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
| 9 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:c01df4372c85 | 2026-12-03 | assay-verifier-app[bot] @ 3cc6967ba3da (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) |
Tree-Digest: sha256:e9d03f72fe29c21e782168ae2f64ed2f25d2581f3f5951eed6db9d9b3ebc8e6c
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8238 run=58ffe09f91fc88eaedbad0a53e453395bafed767991152aedc1cc0491268131e source=3cc6967ba3daa2abefce10f94aa99440555a42cb brief=docs/streams/statusgen/brief-18-gate-mismatch-notice.md model=claude-opus-5-5 tier=any
Admission-Bracket: run=58ffe09f91fc88eaedbad0a53e453395bafed767991152aedc1cc0491268131e source=3cc6967ba3daa2abefce10f94aa99440555a42cb tree=sha256:e9d03f72fe29c21e782168ae2f64ed2f25d2581f3f5951eed6db9d9b3ebc8e6c witness=sha256:43972ff86e368464aeedf4edb239863e7aa1b3821c248bcd58419dc13b6d97ad opened=2026-12-03T09:16:51Z closed=2026-12-03T09:18:07Z before=receipt after=check-verifier

#### Row accounting

- Row 7 passes in the host lane (attempt 3), and rows 1, 2, 3, 4, 5, 6, 8 and 9 pass inside the closed container bracket (attempt 4): 9 of 9 required rows, none unrun. The superseded attempts 1 and 2 gave the same results.
- Row 2 passes: through planScan, the three mismatching placeholders each get exactly one notice with the pinned text and the nine others get none, on the first and on a second pass.
- Row 3 passes through the `--scan-issues` entrypoint with and without `--dry-run`: exit 0, one notice line, the placeholder bytes and the stream listing unchanged.
- Row 4 is the four-selector form (Scan, ^TestCloseOut, ^TestRe[oa][pc], ^TestLabelHold), and both tests this brief adds are among its PASS lines.
- Row 7 asserts the consumers output line "summary: 4 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing", pinned to the delivery merge and its first parent.
- Row 9 passes at this source, so the Cursor twin and its manifest digest still match the bundle.
- The admission check (`deskdispatch --check-verifier`) returned rc=0 before any row ran, and the open and close steps of both brackets re-admitted the same run. The home held only this Evidence edit after both lanes.

#### Supplemental observations — no acceptance credit

These were recorded on 2026-12-03 by the same verifier session, assay-verifier-app[bot] (claude-opus-5-5), at the same source. They discharge no row.

- **Row 2 discrimination** (09:11:30Z-09:12:03Z, darwin-arm64 host, GOPROXY=off, GOTOOLCHAIN=local, fresh HOME). Each mutation was made in a copy of statusgen and its five local replace modules, extracted with git archive at this source outside the home, and row 2's own test selector was run against it. The home was not touched. With no mutation the test passes. Expected each mutation to turn the row red, and each did:
  - With the appended notice replaced by a no-op (statusgen/scanissues.go:565), the test fails: "got 0 mismatch notices, want 3".
  - With the placeholder-gate condition dropped (line 558 reduced to the done check), it fails: "got 6 mismatch notices, want 3". The extra three are the two stored-human cases and the second-repository case.
  - With the done-status condition dropped (line 558 reduced to the gate check), it fails: "got 4 mismatch notices, want 3". The extra one is the retired placeholder at the stream root.

#### Risk-bearing values

These were enumerated over the delivery diff, merge c49e6877db03 against its first parent f2e232039c99, and re-read at this source. The literals that decide behaviour:

- the derived-gate comparison == "human" (statusgen/scanissues.go:556);
- the skip conditions ph.Status == "done" and ph.Gate != "model" (statusgen/scanissues.go:558);
- the notice text (statusgen/scanissues.go:565);
- the placeholder key repo + "#" + issue number (statusgen/scanissues.go:496 and :554);
- the label set riskGateLabels = {"funds", "security", "risk:high"} that derivePlaceholderGate reads (statusgen/placeholder.go:93, from statusgen/17; this brief calls it unchanged);
- the scored-triage sentences (plugins/assay/skills/intake-desk/SKILL.md, the bullet at lines 203-213);
- the Cursor manifest digest for the intake-desk skill, 24430fdb260e… (.cursor/assay-managed.json:31; row 9 shows it matches);
- the test's want-count 3 (statusgen/scanissues_test.go:2069).

No value is irreversible: the change only detects and writes nothing, which row 3 pins. The top-ranked values are the gate and status conditions and the key.

RISK-VALUE: DERIVED — derived gate == "human", stored ph.Gate != "model" @ statusgen/scanissues.go:556, :558 — derivePlaceholderGate returns only "human" or "model" (statusgen/placeholder.go:167-179), and Task 2 defines the mismatch as an issue that derives human against a file that reads model. So the notice can only ask for a stricter gate. The supplemental mutation shows the test turns red when the gate condition is dropped.
RISK-VALUE: DERIVED — ph.Status == "done" @ statusgen/scanissues.go:558 — done is the retired-placeholder status that Task 2 excludes from the notice. The supplemental mutation shows the test turns red (4 notices, not 3) when the condition is dropped.
RISK-VALUE: DERIVED — key = repo + "#" + strconv.Itoa(number) @ statusgen/scanissues.go:496, :554 — the key carries the repository, so the same issue number on a second repository is a different placeholder. Row 2's fixture covers that second-repository case, and the gate-dropped mutation shows that case is otherwise reported.

**VERIFY: PASS** — 9 of 9 rows pass at source 3cc6967ba3da (row 7 in the host lane, rows 1-6, 8 and 9 in the closed container bracket). Gate model, every risk answer no.

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
