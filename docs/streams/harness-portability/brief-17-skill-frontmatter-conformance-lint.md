---
brief: assay:assay:harness-portability:17
title: Skill frontmatter conformance lint — Codex / agentskills hard limits fail CI
why: >-
  Two shipped skills already exceed the 1024-character description limit that both the
  agentskills spec and Codex impose (`install` 1103, `pr-review-desk` 1187), and CI is green
  on both. On a current Codex CLI the description is silently cut at 1021 characters plus
  "..."; an older CLI refused to load the skill at all. Either way an adopter on Codex gets a
  skill whose trigger text has lost its tail, and nothing in this repo notices. The limits
  are already written down in the Codex capability matrix — nothing enforces them. This
  brief turns the per-skill hard limits into an exit-code-bearing skillslint rule, reports
  the soft budgets as NOTICEs, and brings the two offending descriptions under the limit so
  the rule lands green.
wave: 0
depends: []
unblocks: ["harness-portability/18"]
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-23 by intake-desk authoring dispatch
sources: ["freshness-checked 2026-09-23 @ e284ba9b8 — `tools/skillslint` at that SHA enforces a real YAML load, name==dir and a non-empty description (lint.go LintSkills), plus an advisory word-count NOTICE (hidden.go budgetThresholdSkillMd = 3000); no description length, name length/pattern, byte, line or bundle-budget bound exists. `skillslint --root ../..` exits 0 on the bundle at that SHA despite the two over-limit descriptions", "measured 2026-09-23 @ e284ba9b8 over plugins/assay/skills/*/SKILL.md (14 skills, YAML-loaded, Unicode code points): description chars install 1103, pr-review-desk 1187, all others <= 1002; bundle description total 10202; 12 of 14 bodies exceed 8000 bytes (11 exceed 8 KiB); 5 exceed 500 lines; 7 exceed 20000 bytes (~5000 tokens at 4 bytes/token)", "agentskills specification https://agentskills.io/specification read 2026-09-23: `name` 1-64 chars, lowercase a-z 0-9 and hyphens, no leading/trailing/consecutive hyphen, must match the parent directory; `description` 1-1024 chars; body `< 5000 tokens recommended`; `Keep your main SKILL.md under 500 lines`", "Codex skills docs https://learn.chatgpt.com/docs/build-skills read 2026-09-23: the initial skills list uses at most 2% of the model's context window, or 8,000 characters when the window is unknown; Codex shortens descriptions first, then may omit skills with a warning; the page says a selected skill's full SKILL.md is still read", "openai/codex @ 30fc6864cc1318121eca1843c217fe00ce1212f1 codex-rs/ext/skills/src/render.rs read 2026-09-23: MAX_CATALOG_SKILL_DESCRIPTION_CHARS = 1_024 (truncate_catalog_skill_description keeps 1021 chars + \"...\"), DEFAULT_SKILL_METADATA_CHAR_BUDGET = 8_000, SKILL_METADATA_CONTEXT_WINDOW_PERCENT = 2, APPROX_BYTES_PER_TOKEN = 4, MAX_SKILL_PROMPT_BYTES = 8_000 (truncate_main_prompt_contents)", "openai/codex @ 30fc6864 codex-rs/ext/skills/src/host_prompt.rs read 2026-09-23: load_skill_prompts truncates a body to MAX_SKILL_PROMPT_BYTES only when `is_agent_plugin_skill(skill)` — whether an `assay@assay` plugin install is classed that way is UNVERIFIED (Verify row 9)", "https://github.com/openai/codex/issues/13941 (closed): Codex CLI 0.111.0 refused a SKILL.md whose description exceeded 1024 characters — `invalid description: exceeds maximum length of 1024 characters`", "docs/research/codex-harness-capabilities.md line 77 @ e284ba9b8 already records `name` 1-64 / `description` 1-1024 as the Codex contract — documented, not enforced", ".github/workflows/ci.yml @ e284ba9b8: the `skillslint` job runs `cd tools/skillslint && go run . --root ../..`, so a new exit-1 rule inside skillslint gates PRs with no workflow edit"]
consumers: ["tools/skillslint (conformance.go, conformance_test.go, main.go, README.md, testdata/conformance/**): fixed-here (harness-portability/17 lands the conformance rule, its tests, fixtures and README section in this branch's diff)", "plugins/assay/skills/install/SKILL.md description: fixed-here (shortened to <= 1024 chars, trigger phrases first)", "plugins/assay/skills/pr-review-desk/SKILL.md description: fixed-here (shortened to <= 1024 chars, trigger phrases first)", "every harness that loads the bundle's skill descriptions (Claude Code, Codex, Cursor): out-of-scope (they read the same YAML field unchanged; a shorter description is a strict subset of what they accept, and no generated packaging embeds per-skill descriptions)", ".github/workflows/ci.yml: out-of-scope (the existing `skillslint` job already runs the tool; the new rule rides it with no workflow edit)"]
exec-tier: strong
exec-tier-why: >-
  (a): rewriting `pr-review-desk`'s and `install`'s descriptions is trigger-text judgement —
  which phrases a harness must still match on after the cut is a design call the facts do
  not pre-specify. The lint half alone would be `any`.
version: 2
files:
    - tools/skillslint/conformance.go
    - tools/skillslint/conformance_test.go
    - tools/skillslint/testdata/conformance/
    - tools/skillslint/main.go
    - tools/skillslint/README.md
    - plugins/assay/skills/install/SKILL.md
    - plugins/assay/skills/pr-review-desk/SKILL.md
    - changelog/harness-portability-17-skill-frontmatter-conformance-lint.md
checks:
  - id: "1"
    class: host
    run: cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/desc-1025
    expect:
      - {kind: exit, op: ==, value: "1"}
      - {kind: stderr, op: contains, value: "1025"}
      - {kind: stderr, op: contains, value: "1024"}
    text: exit 1; stderr contains `1025` and `1024`
  - id: "2"
    class: host
    run: cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/desc-1024-multibyte
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (chars, not bytes, are counted)
  - id: "3"
    class: host
    run: cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/name-mismatch
    expect:
      - {kind: exit, op: ==, value: "1"}
      - {kind: stderr, op: contains, value: '!= directory'}
    text: exit 1; stderr contains `!= directory`
  - id: "4"
    class: host
    run: cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/name-pattern
    expect:
      - {kind: exit, op: ==, value: "1"}
      - {kind: stderr, op: regex, value: '(?m)name ".+" does not match .*name pattern'}
    text: stderr names the name pattern
  - id: "5"
    class: host
    run: cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/budget-over
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stderr, op: contains, value: NOTICE}
      - {kind: stderr, op: contains, value: "8000"}
    text: exit 0; stderr contains `NOTICE` and `8000` (budget is advisory)
  - id: "6"
    class: host
    run: cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --root ../..
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: on the real bundle after Task 4; no `install` or `pr-review-desk` description Issue
  - id: "7"
    class: host
    run: (cd tools/skillslint && go build -o /tmp/skillslint-hp17 .) && rm -rf /tmp/hp17-mut && mkdir -p /tmp/hp17-mut/install && git show e284ba9b8:plugins/assay/skills/install/SKILL.md > /tmp/hp17-mut/install/SKILL.md && /tmp/skillslint-hp17 --skills-dir /tmp/hp17-mut
    expect:
      - {kind: exit, op: ==, value: "1"}
      - {kind: stderr, op: contains, value: "1103"}
    text: 'exit 1; stderr contains `1103` (mutation: the pre-fix description reddens the rule)'
  - id: "8"
    class: host
    run: cd tools/skillslint && go test ./... -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "9"
    class: human
    tags: [risk-bearing]
    target: 'Live Codex probe, in a Codex CLI session with the `assay@assay` plugin installed: `codex exec ''Use the pr-review-desk skill. Quote verbatim the LAST level-2 heading of its SKILL.md, and say whether you were told the skill was truncated.''`'
    text: 'Evidence records which holds: the last heading is quoted (plugin body NOT truncated at 8000 bytes) or the reply reports the truncation warning (it IS). `BLOCKED (needs live Codex)` is a legitimate record; a truncation result is filed as a follow-up, not fixed here'
  - id: "10"
    class: host
    run: 'curl -fsSL -o /tmp/hp17-render.rs https://raw.githubusercontent.com/openai/codex/30fc6864cc1318121eca1843c217fe00ce1212f1/codex-rs/ext/skills/src/render.rs && grep -c -e ''MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024'' -e ''MAX_SKILL_PROMPT_BYTES: usize = 8_000'' -e ''DEFAULT_SKILL_METADATA_CHAR_BUDGET: usize = 8_000'' /tmp/hp17-render.rs'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "3"}
    needs: [network]
    text: exit 0; prints `3` (the cited limits resolve at the pinned SHA)
  - id: "11"
    class: host
    run: S=$(git log --first-parent -1 --format=%H HEAD -- . ':(exclude)STATUS.md') && test -n "$S" && R=$(gh api "repos/medici-finance/assay/commits/$S/check-runs?check_name=skillslint&filter=all&per_page=100" --jq 'if .total_count < 1 or .total_count > 100 or .check_runs == [] then "could-not-check" elif any(.check_runs[]; .status == "completed" and .conclusion != "success") then "not-success" elif any(.check_runs[]; .status != "completed") then "could-not-check" else "success" end') && echo "$S $R" && test "$R" = success
    expect:
      - {kind: exit, op: ==, value: "0"}
    needs: [forge]
    text: |-
      (after merge)
      prints the 40-character source sha followed by `success`, meaning every `skillslint` run on that commit has completed and succeeded. `not-success` (a completed run concluded otherwise) and `could-not-check` (no run, a run not yet completed, or more runs than one page holds) exit 1, and neither is a pass
  - id: "12"
    class: host
    run: M=aa1cc0e3677570d1ec38e36d754a3cfe132bfc8d && D=$(mktemp -d) && git worktree add --detach "$D" "$M" >/dev/null && (cd "$D" && statusgen --consumers --root . --brief harness-portability/17 --base "$M^1"); rc=$?; git worktree remove --force "$D"; test $rc -eq 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'summary: 3 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing'}
      - {kind: stdout, op: regex, value: '\A(?:[^ \n][^\n]*\n|\n| {16}[^\n]*\n|  CORROBORATED [^\n]*\n|  UNCHECKED [^\n]*: ?(?:out-of-scope)\b[^\n]*\n)*\z'}
    text: 'no routing claim disproved (the implementation flips its own `follow-up` entries to `fixed-here`). Pinned to PR #1663''s squash-merge commit M and run inside a detached worktree of M, so the window is exactly `M^1..M`, the implementing change; `merge-base origin/main HEAD` is HEAD on merged main and the run there exits 2 (`COULD-NOT-CHECK`). Non-vacuity: the summary line reads `3 corroborated, 0 disproved, 2 unchecked`'
  - id: "13"
    class: host
    run: 'd=$(mktemp -d) && (cd statusgen && go build -o "$d/statusgen" .) && { "$d/statusgen" --root . --lint > "$d/out" 2>&1; c=$?; grep -E -e ''^LINT: '' -e ''^PROBLEM'' "$d/out"; exit "$c"; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^LINT: PASS$'}
      - {kind: stdout, op: excludes, value: PROBLEM}
      - {kind: exit, op: unknown, value: "5"}
    text: |-
      (built from this repo's `statusgen/`, not an older `PATH` binary)
      no PROBLEM line naming this brief
---

# Brief 17 — Skill frontmatter conformance lint

## Context
files:
- `tools/skillslint/conformance.go` (planned)
- `tools/skillslint/conformance_test.go` (planned)
- `tools/skillslint/testdata/conformance/` (planned)
- `tools/skillslint/main.go`
- `tools/skillslint/README.md`
- `plugins/assay/skills/install/SKILL.md`
- `plugins/assay/skills/pr-review-desk/SKILL.md`
- `changelog/harness-portability-17-skill-frontmatter-conformance-lint.md` (planned)
facts:
- limits (dated 2026-09-23, see `sources:`): description <= 1024 Unicode chars (agentskills + Codex
  `MAX_CATALOG_SKILL_DESCRIPTION_CHARS`); name 1-64 chars, `^[a-z0-9]+(-[a-z0-9]+)*$`, equals
  its directory (agentskills). Soft: body < 5000 tokens, < 500 lines (agentskills); Codex
  truncates an agent-plugin skill body at 8000 bytes; Codex's skills-list budget is 2% of the
  context window in tokens, or 8000 chars when the window is unknown.
- current bundle @ e284ba9b8: `install` 1103 chars, `pr-review-desk` 1187; total 10202 chars
  over 14 skills. Re-measure: YAML-load each `plugins/assay/skills/*/SKILL.md` frontmatter and
  count code points of the trimmed `description`.
- skillslint today (`lint.go` LintSkills) already does a strict yaml.v3 load, name==dir and
  non-empty description; `--root` names a repo root and the glob `plugins/assay/skills/*/SKILL.md`
  is FIXED, so it cannot read an adopter's own skills directory. Exit codes: 0 clean,
  1 violation, 2 could-not-check. Advisory output is a `skillslint: NOTICE:` line on stderr.
- CI: the `skillslint` job in `.github/workflows/ci.yml` runs the tool from source on every PR.
- sibling: `harness-portability/16` (Codex long-context compaction cap) is a separate Codex-limit
  brief; no shared file.

**Budget ruling (recorded here, reversible).** The bundle-wide description budget is a
**NOTICE, not a failure**: the Codex 8000-char figure applies only when the context window is
unknown (a known window gets 2% of it in tokens — ~4000 tokens, ~16000 bytes, for a
200k window), and when it binds Codex
degrades by shortening descriptions, not by refusing. Cutting ~2200 chars from 14 trigger texts
to satisfy a fallback path would harm triggering on every harness. The hard failures are the
per-skill limits, where a harness truncates or refuses one skill.

## Ground rules
- NEVER git push / trigger workflows. Leave commits per the task instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Conformance rule (exit-code bearing)** in a new `conformance.go`, called for every skill
   file `LintSkills` reads, each finding an `Issue` (so exit 1):
   - description longer than 1024 chars, counted with `utf8.RuneCountInString` on the trimmed
     YAML-loaded value — never `len()` (bytes);
   - name longer than 64 chars, or not matching `^[a-z0-9]+(-[a-z0-9]+)*$`;
   - keep the existing name==dir and strict-YAML checks as they are (do not duplicate them).
   The message names the limit, the measured length and the source (`agentskills / Codex`).
2. **Advisory NOTICEs** (stderr, never move the exit code), at most one line per skill listing
   every threshold it crosses: body > 8000 bytes (Codex plugin-body truncation), > 500 lines,
   > 5000 approx tokens (bytes / 4, Codex's `APPROX_BYTES_PER_TOKEN`). One bundle line when the
   summed description chars exceed 8000 (the Codex unknown-window list budget), saying the
   rendered list line (name + locator) costs more than the description alone.
3. **Adopter reach**: add a repeatable `--skills-dir <dir>` flag. When given, skillslint runs
   ONLY the structural + conformance checks over `<dir>/*/SKILL.md` (the other halves check
   this repo's own tree and do not apply to an adopter's directory) and exits 0/1/2 as today;
   zero matched files is exit 2. Without the flag, behaviour over `--root` is unchanged.
4. **Shorten** the `install` and `pr-review-desk` descriptions to <= 1024 chars each. Keep the
   trigger phrases and quoted user asks FIRST (truncation cuts the tail); cut mechanism detail
   the body already carries. Keep the folded `>-` form. Do not touch other descriptions.
5. Fixtures under `testdata/conformance/`: `desc-1025` (ASCII, 1025 chars), `desc-1024-multibyte`
   (1024 chars, >= 2048 bytes), `name-mismatch`, `name-pattern` (`Bad--Name`), `budget-over`
   (9 valid skills, summed descriptions > 8000). Tests drive `LintSkills` / the flag path.
6. README: add the conformance rule to "What it checks" with the limits table and the budget
   ruling above. Changelog fragment with one `### Added` bullet.

## Verify (executable — no prose-only DoD items)

> **2026-12-01:** Row 11 re-shaped so its result no longer depends on when it runs (#4156). It read
> the moving `main` head and took the first check run listed. It now reads the source commit of the
> verified checkout: `HEAD`, walking back over commits that change only `STATUS.md`, which CI does
> not run on. It reads every attempt (`filter=all`) and requires all of them to have completed with
> `success`. No deliverable change, no Evidence row touched, no status change.


Pre-mortem → detection map:

| Failure mode | Caught by |
|---|---|
| Length counted in bytes, so a multi-byte description under 1024 chars fails | row 2 |
| Rule ships but never fires on the real bundle's pre-fix text | row 7 |
| Descriptions shortened by cutting the trigger phrases, not the mechanism tail | review-only — trigger adequacy is judgement; reviewer compares the first 300 chars before/after |
| Budget wired as a failure, reddening CI on every adopter bundle over 8000 | row 5 |
| `--skills-dir` silently passes on an empty directory | review-only — Task 3 states exit 2; the reviewer checks the zero-match branch has a test |
| Cited Codex limits were misread or moved upstream | row 10 |

## Evidence

<!-- appended at implementation/verification time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" requires this section filled by someone who did NOT implement.
     Row 9 needs a live Codex install; record BLOCKED with the reason if none exists. -->

### Implementation-time run (implementer, sonnet-5-worker, 2026-09-24, darwin, non-hermetic)

Recorded at `implemented`; per-brief-rule this is NOT the verified run — a non-implementer
must re-run every row to flip verified.


Pre-mortem/detection-map failure modes (byte-vs-rune, rule-never-fires-on-real-bundle,
budget-wired-as-failure, empty-skills-dir) are each caught by the rows above (2, 7, 5)
and by `TestLintSkillsDir_EmptyDirFailsClosed` (unit-level, exit-2 fail-closed path).
### Verification re-run (non-implementer verifier, 2026-10-01, darwin/arm64, go1.27.1) — merged main @ 024c87b01aba8f6c7dd7ccd939e647a9b936be09

What moved since the last run: main advanced to 024c87b01aba (implementing squash commit aa1cc0e36, PR #1663, unchanged); this brief's Verify table is unchanged; blocker #1657 (self-referential `git merge-base origin/main HEAD` BASE in row 12) is still OPEN with no activity since 2026-09-30. Every row was re-run on current main; the result is again 11/13.

Every row was run from the repo root of a detached worktree at the merged sha. `statusgen` for rows 12 and 13 was built from this repo's `statusgen/` (the `--version` is `dev`, not an older PATH binary). Per the desk rule it was called with an absolute `--root` spelled as `"$(git rev-parse --show-toplevel)"`.


**Scope traceability.** Each row above discharges the Verify row with the same number; 12a and 12b both discharge Verify row 12. No verified work falls outside a Verify row. The only extra checks were the byte/char measurement in row 2, the stderr-only re-runs in rows 1 and 3–5, and the `-v` re-run in row 8. Each one strengthens its own row.

**Findings.**
- Verify row 12 as authored cannot be satisfied on merged main. It is one of the 13 briefs listed in #1657, which is still OPEN and has had no activity since 2026-09-30. The corrected anchor (`aa1cc0e36^`) shows the claims themselves hold: 3 corroborated, 0 disproved. The fix belongs in the brief's Verify row, per #1657.
- Verify row 9 needs a live Codex session with the plugin installed. A Codex CLI is present on this runner, but calling it is a billed external model call, which is outside this pass's offline envelope. A driver-run probe (or a sanctioned Codex run) is needed to close it.

**Risk-bearing value.** The brief's risk metadata is all `no` (`irreversible: no`, gate `model`) and the diff touches no risk-classed path. Enumeration still ran over every literal that `tools/skillslint/conformance.go` introduces (commit aa1cc0e36):
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 (hard)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (all advisory NOTICE-only)

Ranking: every value is a lint threshold, so a wrong value is undone by an edit and a re-release. None of them is irreversible. The advisory budgets never move the exit code and rank last; they need no derivation. The top-ranked values are the hard limits, because a wrong limit either lets a truncated or refused skill ship green, or reddens CI on valid adopter skills.
- RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69. The agentskills specification (fetched 2026-10-01) states the description is "Max 1024 characters". Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` resolves at the pinned upstream SHA (row 10). The check counts code points with `utf8.RuneCountInString` (conformance.go:106), matching the spec's character unit (row 2).
- RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71. The agentskills specification (fetched 2026-10-01) states "Max 64 characters" / "1-64 characters" for `name`. The name pattern at :76 encodes the same spec's rule: lowercase alphanumerics, hyphen-separated, no leading/trailing/consecutive hyphen (row 4).

rows_passed=11 rows_total=13 (row 9: could-not-check, excluded by the offline envelope; row 12: could-not-check as authored, #1657 — passes only in the corrected form 12b)

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 and maxNameChars = 64 @ tools/skillslint/conformance.go:71 (agentskills spec + Codex constant at pinned SHA); advisory budgets rank last, no derivation needed

VERIFY: BLOCKED — blocker #1657 (Verify row 12's self-referential BASE); row 9 needs a live Codex session

### 2026-10-02 desk dispatch — Verification re-run (non-implementer verifier, 2026-10-02T22:55Z, darwin/arm64, go1.27.1) — merged main @ e1d99484ffd9

Every row ran from the repo root with a throwaway HOME and the default system temp dir. Rows 1–8, 10, 12 and 13 are the authored commands verbatim; the cells below shorten the scratch-binary prefix to `skillslint-hp17` and `statusgen-hp17` (both built from this checkout).


**Execution witness.** `statusgen verifyrun --brief <this brief> --dry-run` exited 2 with 10 of 13 rows proven (1–8, 10, 13). Row 9 was could-not-run (exit 127: the row is prose, not a command). Row 11 exited 4 only because the throwaway HOME holds no forge credential; by hand it prints `success`. Row 12 exited 2, as in 12a.

**Vacuity check** (mutations in a scratch clone, never on the verified checkout).
- Rows 1–5 and 7 discriminate: built from the implementing commit's parent, the tool exits 2 on each with `flag provided but not defined: -skills-dir`.
- Raising the description limit to 2048 turns row 1 to exit 0 and row 8 red (two tests fail). Counting bytes instead of code points turns row 2 to exit 1 and row 8 red (one test fails).
- Row 6 discriminates only on the description half: restoring the pre-fix pr-review-desk description makes it exit 1 (`description is 1187 characters`). Built from the implementing commit's parent it also exits 0, so it does not prove the rule exists; row 7 carries that.
- Row 8's bare exit code is non-discriminating (the package's tests passed before this work too); the mutations above show the new tests are what give it force.
- Rows 10, 11 and 13 pass with or without this brief's work. Row 10 checks the cited upstream constants, row 11 checks a CI job that predates the brief, row 13 is the board lint. They are honest guards, not proof of the implementation.

**Risk-bearing value.** Gate is `model` and every risk answer is `no`; the diff touches no risk-classed path. Enumeration over the literals the implementing commit aa1cc0e36 introduced in conformance.go (tools/skillslint):
- `maxDescriptionChars = 1024` @ conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ conformance.go:76 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only)

Ranking: all are lint thresholds, undone by an edit and a re-release; none is irreversible. The advisory budgets never move the exit code and rank last. The hard limits rank first.
- RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ conformance.go:69 — the agentskills specification (fetched 2026-10-02) says "Max 1024 characters" / "Must be 1-1024 characters", and the Codex catalog description constant reads `1_024` at the pinned upstream SHA (row 10). The check counts code points, matching the spec's unit (row 2).
- RISK-VALUE: DERIVED — maxNameChars = 64 @ conformance.go:71 — the agentskills specification (fetched 2026-10-02) says "Max 64 characters. Lowercase letters, numbers, and hyphens only" / "Must be 1-64 characters"; the pattern at :76 encodes the same rule (row 4).

**Findings.**
- Row 12 as authored cannot be satisfied on merged main; this brief is one of those listed in #1657, which is still OPEN. The corrected anchor shows the claims hold (3 corroborated, 0 disproved). The fix belongs in the Verify row.
- Row 9 needs a driver-run or otherwise sanctioned live Codex probe.
- The changelog fragment named in Context is no longer in the tree: it was folded into the v1.0.28 changelog aggregation, which is the expected lifecycle.
- Nothing under tools/skillslint's conformance files, the two shortened skill descriptions, or this brief's Verify table changed since the 2026-10-01 run; results match that run row for row.

rows_passed=11 rows_total=13 (row 9: could-not-check, needs a live Codex session; row 12: exit 2 as authored, #1657 — passes only in the corrected form 12b)

VERIFY: BLOCKED — row 12 as authored exits 2 on merged main (check-definition, #1657 open); row 9 needs a live Codex session; the other 11 rows pass
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at c690023a864b (13 of 13 rows pass; row 12 passes as authored at its re-pinned window; row 9 live Codex probe ran)

Verification-Attestation: medici-finance/assay#2930 run=a01e19ccf0391a3cd65064045148b43723937d7279b0e94f71cea62aeeb9f4f7 source=c690023a864b1c1cfdd55c0a28e19d22e572048d brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

Context. A fresh verifier ran every row from a detached checkout of merged main at c690023a864b (darwin/arm64, go1.27.2, git 2.56.0), after the dispatcher admission check passed. The admission check passed again after the last row. Rows 1–8, 10 and 13 are the authored commands. The only change is that the scratch binaries and the mutation tree were written to a session scratch directory instead of the literal /tmp paths. Row 12 is the authored command, run inside a scratch clone of the same commit so the temporary worktree it adds is never registered in the shared object store. Rows 12 and 13 used a statusgen built from this commit's own statusgen directory (`--version` prints `dev`). Row 9 used the runner's own Codex CLI 0.162.1, with the `assay@assay` plugin enabled, in a read-only sandbox and an ephemeral session started in an empty scratch directory. Rows 10 and 11 made read-only network calls. The checkout was left clean: no tracked, untracked or ignored changes.


**Risk-bearing value.** Gate is `model` and every risk answer is `no` (`irreversible: no`). The diff (aa1cc0e36) touches no risk-classed path. Enumeration covered every literal that the implementing change introduced in the conformance file under tools/skillslint, re-read at c690023a864b:
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only, never moves the exit code)

Ranking: every value is a lint threshold, so a wrong one is undone by an edit and a re-release, and none is irreversible. The hard limits rank first. A wrong hard limit either lets a skill that Codex truncates or refuses ship green, or reddens CI on valid adopter skills. The advisory budgets rank last and need no derivation.

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the agentskills specification (fetched 2026-10-14) says "Max 1024 characters" and "Must be 1-1024 characters"; Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` resolves at the pinned upstream SHA (row 10); the check counts code points with utf8.RuneCountInString, matching the spec's character unit (row 2)
RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the agentskills specification (fetched 2026-10-14) says "Max 64 characters" and "Must be 1-64 characters"; the pattern at :76 encodes the same spec's rule: a-z, 0-9 and hyphens, no leading, trailing or consecutive hyphen (row 4)

**Findings.**
- Row 12 now passes as authored. It was re-pinned to the implementing commit's own window, and the self-referential BASE defect that kept earlier runs at 11 of 13 no longer applies to this brief. The umbrella issue for that defect class (medici-finance/assay#1657) is still OPEN and still lists this brief. This brief's share of it is resolved.
- Row 9 shows that in a `codex exec` session the model reached the skill by reading the file with a shell command; Codex did not inject the skill body into the prompt. The truncation it saw was Codex's generic shell-output cap, and the model read past it with `tail`. So the probe as worded cannot observe the 8000-byte injected-body truncation (`MAX_SKILL_PROMPT_BYTES`). Whether an installed plugin skill counts as an agent-plugin skill on the injection path is still could-not-check. A sharper probe would need a session that injects the skill body.
- Description headroom: the bundle now has 17 skills. The largest descriptions are install 1010, upgrade-assay 1002 and worker-desk 992 characters, so all are within 32 characters of the 1024 limit. The rule will catch any growth past it.

rows_passed=13 rows_total=13

**VERIFY: PASS** — 13/13 rows pass at c690023a864b; row 9 recorded (last heading quoted, no skill-body truncation on the shell-read path)

### Non-implementer verifier run — 2026-10-15 claude-opus-5-5 verifier at a39ad90497c1

Execution witness: `statusgen verifyrun` (v1.0.44) on the clean admitted checkout, before any hand run. Its table is below as it wrote it; it exited 2 because row 9 is prose, not a command (exit 127).

Verification-Attestation: medici-finance/assay#3068 run=dd56690d611bbf7adaed22034dca5da9d9605a705b305ef17c6d07a314ea0fb0 source=a39ad90497c10cdc16413695c3ce9b74c2b098d6 brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=any

Hand runs. A fresh verifier ran every row by hand at a39ad90497c1 (darwin/arm64, go1.27.2, git 2.56.0) after the dispatcher admission check passed (Verification-Attestation above). Rows 1–8 and 10 are the authored commands, run from the checkout root; their scratch outputs went to the literal /tmp paths the rows name and to a session scratch directory, never into the checkout. Go ran with a throwaway HOME and the real build and module caches. No Verify row is classed `check:ci` (the table has no Class column, so every row is the legacy `check` class), so no row needed the network-off sandbox. Row 12 ran as authored inside a scratch clone of this commit, so its temporary worktree was registered in the clone, not in the shared object store. Row 13 used a statusgen built from this commit's statusgen directory (`--version` prints `dev`). Rows 9–11 made outbound calls: a Codex model call, a read of a pinned upstream file, and a read-only forge query.


**Mutation checks** (on a scratch copy of this commit's tracked tree, outside the checkout). The copy's skillslint tests were green before the mutations.
- Raising `maxDescriptionChars` from 1024 to 2048 made the row 1 command exit 0, and row 8 went red: TestConformanceDescriptionIssue_OverLimitFails and TestLintSkillsDir_OverLongDescriptionFails fail.
- Counting bytes instead of code points (`len(desc)` in place of `utf8.RuneCountInString(desc)` at conformance.go line 106) made the row 2 command exit 1, and row 8 went red: TestConformanceDescriptionIssue_MultibyteCountedInRunes fails.
- After each mutation the file was restored. `cmp` against this commit's conformance.go shows the restored file is identical, and the copy's tests are green again (exit 0). The checkout itself was never mutated.

**Risk-bearing value.** Gate is `model` and every risk answer is `no` (`irreversible: no`). The implementing change (aa1cc0e36, PR #1663) touches no risk-classed path, and it is still the only commit that has changed the conformance file. Enumeration covered every literal that change introduced in tools/skillslint/conformance.go, re-read at a39ad90497c1:
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only; they never move the exit code)

Ranking: every value is a lint threshold, so a wrong one is undone by an edit and a re-release. None is irreversible. The hard limits rank first: a wrong one either lets a skill that Codex truncates or refuses ship green, or reddens CI on valid adopter skills. The advisory budgets rank last and need no derivation.

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the agentskills specification (fetched 2026-10-15) says "Max 1024 characters" and "Must be 1-1024 characters"; Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` is at render.rs:21 at the pinned upstream SHA (row 10); the check counts code points with utf8.RuneCountInString (conformance.go:106), the spec's character unit (row 2 and its mutation)
RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the agentskills specification (fetched 2026-10-15) says "Max 64 characters. Lowercase letters, numbers, and hyphens only. Must not start or end with a hyphen" and "Must be 1-64 characters"; the pattern at :76 encodes the same rule, with no consecutive hyphens (row 4)
RISK-VALUE: DERIVED — namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$ @ tools/skillslint/conformance.go:76 — the same specification text: a-z, 0-9 and single hyphens between runs, so no leading, trailing or consecutive hyphen; the fixture Bad--Name fails on both the uppercase letters and the double hyphen (row 4)

**Findings.**
- Nothing in the conformance code, its fixtures, the two shortened descriptions or this brief's Verify table changed since the 2026-10-14 run at c690023a864b; results match that run row for row, apart from the row 11 detail below.
- Row 9 again shows Codex reaching the skill by a shell read, not by injecting the body. The question in the brief's sources (whether an installed plugin skill is an agent-plugin skill on the injected-body path, MAX_SKILL_PROMPT_BYTES = 8000) remains could-not-check with this probe wording.
- Description headroom is unchanged: install 1010, upgrade-assay 1002 and worker-desk 992 characters are each within 32 of the 1024 limit.

rows_passed=13 rows_total=13

**VERIFY: PASS** — 13/13 rows pass at a39ad90497c1; row 9 recorded (last heading quoted, no skill-body truncation on the shell-read path); mutations redden rows 1, 2 and 8 as expected

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 836aa874936c

Verification-Attestation: medici-finance/assay#3919 run=fbbd4c20f4851021a82effcea9fe7012d331566383db06cb7085a6c6e53488c7 source=836aa874936cfdb5dc292e634f7fe57212df1057 brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

Hand runs. A fresh verifier, not the implementer, ran every row at 836aa874936c (darwin/arm64, go1.27.2, git 2.56.0) after the dispatcher admission check passed. Rows 1–8 and 10 are the authored commands, run from the admitted checkout root; their outputs went to the literal /tmp paths the rows name and to a session scratch directory outside the checkout. Row 12 ran as authored inside a scratch clone of this commit, so its temporary worktree (a fresh mktemp -d dir) was registered in the clone, not in the shared object store. Row 13 used a statusgen built from this commit's statusgen directory (`--version` prints `dev`). Rows 9–11 made outbound calls: a Codex model call, a read of a pinned upstream file, and read-only forge queries. The checkout had no changes after the rows ran (`git status --short` empty).


**Supplemental mutation checks** (in a scratch clone of this commit, outside the checkout; they discharge no row). Raising `maxDescriptionChars` from 1024 to 2048 made the row 1 command exit 0, and the skillslint tests went red (TestConformanceDescriptionIssue_OverLimitFails, TestLintSkillsDir_OverLongDescriptionFails). Counting bytes instead of code points (`len(desc)` in place of `utf8.RuneCountInString(desc)` at conformance.go line 106) made the row 2 command exit 1, and TestConformanceDescriptionIssue_MultibyteCountedInRunes went red. Each mutation was restored with `git checkout`, and the clone was clean afterwards.

**Risk-bearing value.** Gate is `model` and every risk answer is `no` (`irreversible: no`). The implementing change (aa1cc0e36, PR #1663) touches no risk-classed path, and it is still the only commit that has changed tools/skillslint/conformance.go. Enumeration covered every literal that change introduced in that file, re-read at 836aa874936c:
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only; they never move the exit code)

Ranking: every value is a lint threshold, so a wrong one is undone by an edit and a re-release; none is irreversible. The hard limits rank first: a wrong one either lets a skill that Codex truncates or refuses ship green, or reddens CI on valid adopter skills. The advisory budgets rank last and need no derivation.

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the agentskills specification sets `description` at 1-1024 characters, and Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` resolves at the pinned upstream SHA (row 10); the check counts code points with utf8.RuneCountInString (conformance.go:106), the spec's character unit (row 2 and its mutation)
RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the agentskills specification sets `name` at 1-64 characters
RISK-VALUE: DERIVED — namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$ @ tools/skillslint/conformance.go:76 — the agentskills name rule: lowercase a-z, 0-9 and single hyphens between runs, so no leading, trailing or consecutive hyphen; the fixture Bad--Name fails on both the uppercase letters and the double hyphen (row 4)

**Findings.**
- Row 11 is timing-dependent: it reads the first check run of main's current head, which is empty whenever that head's newest run is queued. A definition repair (pin the query to the verified commit and select a completed run) would make it deterministic; that needs a reviewed brief change and fresh admission.
- Since the 2026-10-15 run at a39ad90497c1, conformance.go and the conformance fixtures are unchanged; the install and pr-review-desk SKILL.md files and other skillslint files changed (new checks such as ACT-BLOCK and AMBIENT-AUTH). Rows 6 and 8 cover those changes and stay green.
- Row 9 again shows Codex reaching the skill by a shell read, not by injecting the body. Whether an installed plugin skill takes the injected-body path (MAX_SKILL_PROMPT_BYTES = 8000) remains could-not-check with this probe wording.

rows_passed=12 rows_total=13

**VERIFY: BLOCKED** — 12/13 rows pass at 836aa874936c; row 11 could-not-check (main's newest skillslint run stayed queued for the whole 68-minute window; no failed skillslint run observed); rows 1–10, 12, 13 pass; row 9 recorded (last heading quoted, no skill-body truncation on the shell-read path) (blocker: #4156)
### Non-implementer verifier run — 2026-10-30 claude-opus-5-5 verifier at 9d1e3f5375dc

Execution witness: `statusgen verifyrun` (v1.0.66, installed) on the clean admitted checkout, before any hand run, for the rows it can run unattended (1–8, 10, 13). Its table and attestation are below as it wrote them. Rows 9, 11 and 12 were run by hand and are recorded as bullets after the attestation.

Verification-Attestation: medici-finance/assay#4935 run=c3d75a2f4eca9a730c93f0101f5a7cfe1343279ecab48cf4f715b8d054ec79d9 source=9d1e3f5375dc6d81a3cb7f00d5cd6ce2a5232bb1 brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

Hand runs. A fresh verifier, not the implementer, ran these at 9d1e3f5375dc (darwin/arm64, go1.27.2, git 2.56.0) after the dispatcher admission check passed (Verification-Attestation above). Outputs went to a session scratch directory outside the checkout; the checkout had no changes after the rows ran except this Evidence section.

- **Row 9** (2026-10-30): `codex exec 'Use the pr-review-desk skill. Quote verbatim the LAST level-2 heading of its SKILL.md, and say whether you were told the skill was truncated.'` (Codex CLI 0.164.0, model gpt-6.1-sol, `assay@assay` plugin enabled, run with `--sandbox read-only --skip-git-repo-check --ephemeral` and stdin closed, from an empty scratch directory) — expected a record of which holds: last heading quoted (NOT truncated) or truncation warning reported (IS); observed exit 0, reply quoted `## Optional local performance context`, the real last level-2 heading of pr-review-desk at this commit (line 1399 of 1418). Codex did not inject the skill body: the model read it with a shell `cat` of the installed plugin copy (cache version 1.0.66), and the logged transcript of that read is complete, ending with the same heading. The reply's "the tool output explicitly warned that the skill's output was truncated" refers to the shell tool-output cap; the transcript has no skill-body truncation notice. A follow-up `rg '^## '` in the same session failed with an IO error because the plugin cache was replaced by version 1.0.67 mid-run; the 1.0.67 copy has the same sha256 as this commit's file (prefix 8298aa8634d2, 120366 bytes). PASS (record): the last heading was quoted, so the plugin body was NOT cut at 8000 bytes on this shell-read path; the injected-body path was not exercised.
- **Row 11** (2026-10-30): `gh api 'repos/medici-finance/assay/commits/main/check-runs?check_name=skillslint' --jq '.check_runs[0].conclusion'` (verifier App token, re-run about every 30s) — expected prints `success`; observed exit 0 and an empty line on every run from 01:12:56Z to 01:20:02Z while the newest skillslint check run on main's head was `queued` or `in_progress` (main moved from 5c5ccb9ae5b6 to 40925e8233c8 meanwhile), then at 01:20:33Z exit 0 printing `success` (head 40925e8233c8, run `completed`). The skillslint run on this source commit had also completed `success` at 00:59:11Z (supplemental pinned query; it discharges no row). PASS; the row is still timing-bound on a moving head (#4156).
- **Row 12** (2026-10-30): `M=aa1cc0e3677570d1ec38e36d754a3cfe132bfc8d && D=$(mktemp -d) && git worktree add --detach "$D" "$M" >/dev/null && (cd "$D" && statusgen --consumers --root . --brief harness-portability/17 --base "$M^1"); rc=$?; git worktree remove --force "$D"; test $rc -eq 0` (statusgen v1.0.66 on PATH; run inside a scratch clone of this commit so the temporary worktree was registered in the clone, not in the shared object store) — expected exit 0, no routing claim disproved, summary `3 corroborated, 0 disproved, 2 unchecked`; observed exit 0, `summary: 3 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing`. CORROBORATED: the tools/skillslint entry, the install SKILL.md description and the pr-review-desk SKILL.md description. UNCHECKED: the two out-of-scope entries. PASS.
- **Row 13** (2026-10-30): `statusgen --lint --root .` (statusgen built from this commit's statusgen directory, `--version` prints `dev`, run in the admitted checkout) — expected exit 0, no PROBLEM line naming this brief; observed exit 1, `LINT: FAIL 1 problem(s)`, the single PROBLEM being `desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`. The installed v1.0.66 witness run above gives the same exit 1. No PROBLEM line names this brief; its lines are advisory NOTICEs only (verify-row-portability on rows 1–7 and 10, consumer-delivery-range on row 12, no-output-assertion on row 8). could-not-check: the one PROBLEM is the lint's own could-not-check on another brief's acceptance authority, open as #4823; the brief-specific half of the expectation holds.

**Supplemental probes** (they discharge no row).
- Rows 1–8 re-run in a scratch clone of this commit gave the same results as the witness: row 1 `description is 1025 characters, over the 1024-character hard limit` (exit 1); row 3 `frontmatter name "not-the-desk" != directory "the-desk"` (exit 1); row 4 `name "Bad--Name" does not match the agentskills name pattern ^[a-z0-9]+(-[a-z0-9]+)*$` (exit 1); row 5 NOTICE `summed description characters 8100 exceeds the 8000-character budget` (exit 0); row 6 `SKILLSLINT: PASS — 18 skill file(s) under ../..` with HIDDEN-CHARS, HOUSE-VALUES, GUARDRAILS, ENFORCEMENT-BLOCK, ACT-BLOCK, AMBIENT-AUTH and POSIX-TOKEN all PASS, 26 advisory NOTICE lines including the bundle line `summed description characters 11091`, and a grep for an install or pr-review-desk `SKILL.md: description` line found nothing (grep rc 1); row 7 `description is 1103 characters` (exit 1); row 8 `ok github.com/medici-finance/assay/tools/skillslint 9.275s`.
- `statusgen --lint --acceptance-forge --root .` (installed v1.0.66, verifier App token, in the admitted checkout): exit 0, `LINT: PASS`. With forge authority read, the desktools-v2/65 PROBLEM clears and the lint is green; this brief still has NOTICEs only.

**Risk-bearing value.** Gate is `model` and every risk answer is `no` (`irreversible: no`). The implementing change (aa1cc0e36, PR #1663) touches no risk-classed path, and it is still the only commit that has changed tools/skillslint/conformance.go. Enumeration covered every literal that change introduced in that file, re-read at 9d1e3f5375dc:
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:75 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only; they never move the exit code)

Ranking: every value is a lint threshold, so a wrong one is undone by an edit and a re-release; none is irreversible. The hard limits rank first: a wrong one either lets a skill that Codex truncates or refuses ship green, or reddens CI on valid adopter skills. The advisory budgets rank last and need no derivation.

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the agentskills specification sets `description` at 1-1024 characters, and Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` resolves at the pinned upstream SHA (row 10); the check counts code points with utf8.RuneCountInString (conformance.go:106), the spec's character unit (row 2)
RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the agentskills specification sets `name` at 1-64 characters
RISK-VALUE: DERIVED — namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$ @ tools/skillslint/conformance.go:75 — the agentskills name rule: lowercase a-z, 0-9 and single hyphens between runs, so no leading, trailing or consecutive hyphen; the fixture Bad--Name fails on both the uppercase letters and the double hyphen (row 4)

**Findings.**
- Row 13's red is not this brief's: on current main `statusgen --lint` without `--acceptance-forge` cannot read the human authority for the desktools-v2/65 acceptance transition and reports it as a PROBLEM (#4823). With `--acceptance-forge` it is green. Until #4823 lands or the row gains the flag, row 13 cannot pass as authored.
- Row 11 passed only after about 8 minutes of re-runs: it reads `.check_runs[0]` of main's moving head, which is empty while that head's newest run is queued (#4156).
- Since the 2026-10-21 run at 836aa874936c, tools/skillslint is unchanged; the install and pr-review-desk SKILL.md files changed. Rows 6 and 8 cover those changes and stay green (row 6 now counts 18 skill files).

rows_passed=12 rows_total=13

**VERIFY: BLOCKED** — 12/13 rows pass at 9d1e3f5375dc; rows 1–12 pass; row 9 recorded (last heading quoted, no skill-body truncation on the shell-read path); row 13 could-not-check (the lint's only PROBLEM is its own could-not-check on another brief's acceptance authority; no PROBLEM names this brief; green with --acceptance-forge) (blocker: #4823)

### Non-implementer verifier run — 2026-11-01 claude-opus-5-5 verifier at 99627c1b8084

Execution witness: `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,10,13` (v1.0.67, installed) on the clean admitted checkout, before any hand run. Its table and attestation are below as it wrote them. Rows 9, 11 and 12 were run by hand and are in the second table, with row 13's hand run on the locally built binary its Command names.

Verification-Attestation: medici-finance/assay#5123 run=8d3383998f5e21ec5cd07298d5c91a40203b73dae2bf757d29e6c76cceae4ac3 source=99627c1b8084886957217eb072e4e86e6c337977 brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

Hand runs. A fresh verifier, not the implementer, ran these at 99627c1b8084 (darwin/arm64, go1.27.2, git 2.56.0) after the dispatcher admission check passed (Verification-Attestation above). Outputs went to a session scratch directory outside the checkout; the checkout had no changes after the rows ran except this Evidence section.


**Supplemental probes** (they discharge no row).
- Rows 1–8 re-run in a scratch clone of this commit gave the same results as the witness: row 1 `description is 1025 characters, over the 1024-character hard limit` (exit 1); row 2 `SKILLSLINT: PASS — 1 skill file(s)` (exit 0); row 3 `frontmatter name "not-the-desk" != directory "the-desk"` (exit 1); row 4 `name "Bad--Name" does not match the agentskills name pattern ^[a-z0-9]+(-[a-z0-9]+)*$` (exit 1); row 5 NOTICE `summed description characters 8100 exceeds the 8000-character budget` (exit 0); row 6 `SKILLSLINT: PASS — 18 skill file(s) under ../..` with 26 NOTICE lines including the bundle line `summed description characters 11091`, and a grep for an install or pr-review-desk `SKILL.md: description` line found nothing (grep rc 1); row 7 `description is 1103 characters` (exit 1); row 8 `ok github.com/medici-finance/assay/tools/skillslint` (exit 0).
- Row 10: `grep -c` on the fetched render.rs printed `3` when read back after the witness run.
- `statusgen --lint --acceptance-forge --root .` (installed v1.0.67, verifier App token, in the admitted checkout): exit 0, `LINT: PASS`, no PROBLEM line. With forge authority read, the desktools-v2/65 PROBLEM clears.

**Risk-bearing value.** Gate is `model` and every risk answer is `no` (`irreversible: no`). The implementing change (aa1cc0e36, PR #1663) touches no risk-classed path, and it is still the only commit that has changed tools/skillslint/conformance.go. Enumeration covered every literal that change introduced in that file, re-read at 99627c1b8084:
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only; they never move the exit code)

Ranking: every value is a lint threshold, so a wrong one is undone by an edit and a re-release; none is irreversible. The hard limits rank first: a wrong one either lets a skill that Codex truncates or refuses ship green, or reddens CI on valid adopter skills. The advisory budgets rank last and need no derivation.

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the brief's cited agentskills specification sets `description` at 1-1024 characters, and Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` resolves at the pinned upstream SHA (row 10); the check counts code points with utf8.RuneCountInString (conformance.go:106), the spec's character unit (row 2)
RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the brief's cited agentskills specification sets `name` at 1-64 characters (specification text taken from the brief's sources, not re-fetched in this run)
RISK-VALUE: DERIVED — namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$ @ tools/skillslint/conformance.go:76 — the agentskills name rule in the brief's sources: lowercase a-z, 0-9 and single hyphens between runs, so no leading, trailing or consecutive hyphen; the fixture Bad--Name fails on both the uppercase letters and the double hyphen (row 4)

**Findings.**
- Row 13's red is not this brief's: on current main `statusgen --lint` without `--acceptance-forge` cannot read the human authority for the desktools-v2/65 acceptance transition and reports it as a PROBLEM (#4823, open). With `--acceptance-forge` it is green. Until #4823 lands or the row gains the flag, row 13 cannot pass as authored.
- A hand re-run of `statusgen --lint --root .` on installed v1.0.67 crashed once with exit 2 and `fatal error: concurrent map writes` (go-git `ObjectStorage.loadIdxFile`, reached from `evidenceActorGate` through `blameEvidenceAuthors`, `blameRawLines`). The witness run and two further re-runs on the same tree exited 1 with the row 13 PROBLEM, so this is intermittent. It discharges and changes no row.
- Row 11 passed first read because main's head had its skillslint run complete; the row stays timing-bound on a moving head (#4156, open).
- Since the 2026-10-30 run at 9d1e3f5375dc, tools/skillslint is unchanged; the install and pr-review-desk SKILL.md files changed. Rows 6 and 8 cover those changes and stay green.

rows_passed=12 rows_total=13

**VERIFY: BLOCKED** — 12/13 rows pass at 99627c1b8084; rows 1–12 pass; row 9 recorded (last heading quoted, no skill-body truncation on the shell-read path); row 13 could-not-check (the lint's only PROBLEM is its own could-not-check on another brief's acceptance authority; no PROBLEM names this brief; green with --acceptance-forge) (blocker: #4823)
### Non-implementer verifier run — 2026-11-10 claude-opus-5-5 verifier at 612750a12406

Execution witness: `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,10,13` (v1.0.81, installed) on the clean admitted checkout, before any hand run. Its table and attestation are below as it wrote them. Rows 9, 11 and 12 were run by hand and are in the second table, with row 13's hand run on the locally built binary its Command names.

Verification-Attestation: medici-finance/assay#6032 run=8d5f88707cc8bf29f907396afe3aba599fdbedc6d84ab2580e982d3279ee7740 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

Hand runs. A fresh verifier, not the implementer, ran these at 612750a12406 (darwin/arm64, go1.27.3, git 2.56.0) after the dispatcher admission check passed (Verification-Attestation above). Outputs went to a session scratch directory outside the checkout; the checkout had no changes after the rows ran except this Evidence section.


**Supplemental probes** (they discharge no row).
- Rows 1–8 re-run in a scratch clone of this commit gave the same exit codes as the witness, and the stderr content their Expect cells name: row 1 `description is 1025 characters, over the 1024-character hard limit` (exit 1); row 2 `SKILLSLINT: PASS — 1 skill file(s) under --skills-dir` (exit 0); row 3 `frontmatter name "not-the-desk" != directory "the-desk"` (exit 1); row 4 `name "Bad--Name" does not match the agentskills name pattern ^[a-z0-9]+(-[a-z0-9]+)*$` (exit 1); row 5 NOTICE `summed description characters 8100 exceeds the 8000-character budget` (exit 0); row 6 `SKILLSLINT: PASS — 18 skill file(s) under ../..` with HIDDEN-CHARS, HOUSE-VALUES, GUARDRAILS, ENFORCEMENT-BLOCK, ACT-BLOCK, AMBIENT-AUTH and POSIX-TOKEN all PASS, 26 NOTICE lines including the bundle line `summed description characters 11091`, and a grep for an install or pr-review-desk `SKILL.md: description` line found nothing (grep rc 1); row 7 `description is 1103 characters` (exit 1); row 8 `ok github.com/medici-finance/assay/tools/skillslint` (exit 0).
- Row 10: `grep -c` on the fetched render.rs printed `3` when read back after the witness run (the witness run refreshed the file at 10:29Z).
- `statusgen --root . --gate-scores` (installed v1.0.81) reads this brief as status implemented, queueBucket environment-blocked, queueNextAct citing #4823, queueValid true.
- A supplemental `statusgen --lint --acceptance-forge` probe was not run: the writeguard refused the Bash call that combined it with an issue-state read ("writeguard: BLOCKED — ambient forge credential read"). It was not retried; it would discharge no row either way.

**Risk-bearing value.** Gate is `model` and every risk answer is `no` (`irreversible: no`). The implementing change (aa1cc0e36, PR #1663) touches no risk-classed path, and it is still the only commit that has changed tools/skillslint/conformance.go. Enumeration covered every literal that change introduced in that file, re-read at 612750a12406:
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only; they never move the exit code)

Ranking: every value is a lint threshold, so a wrong one is undone by an edit and a re-release; none is irreversible. The hard limits rank first: a wrong one either lets a skill that Codex truncates or refuses ship green, or reddens CI on valid adopter skills. The advisory budgets rank last and need no derivation.

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the brief's cited agentskills specification sets `description` at 1-1024 characters, and Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` resolves at the pinned upstream SHA (row 10); the check counts code points with utf8.RuneCountInString (conformance.go:106), the spec's character unit (row 2)
RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the brief's cited agentskills specification sets `name` at 1-64 characters (specification text taken from the brief's sources, not re-fetched in this run)
RISK-VALUE: DERIVED — namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$ @ tools/skillslint/conformance.go:76 — the agentskills name rule in the brief's sources: lowercase a-z, 0-9 and single hyphens between runs, so no leading, trailing or consecutive hyphen; the fixture Bad--Name fails on both the uppercase letters and the double hyphen (row 4)

**Findings.**
- Row 13's red is not this brief's. On this commit the offline lint reports three foreign PROBLEMs (desk-tools/37, desktools-v2/65, forge-neutral/54), all `could-not-check repository authority ... an include may affect authority`; on 2026-11-01 it was one (desktools-v2/65, `--acceptance-forge is required`). This is the #4823 class. Until #4823 lands or the row gains a forge-authority flag, row 13 cannot pass as authored.
- Row 11 passed on the first read because main's head was this source commit with its skillslint run complete; the row stays timing-bound on a moving head (#4156).
- Since the 2026-11-01 run at 99627c1b8084, tools/skillslint and the install SKILL.md are unchanged; pr-review-desk SKILL.md gained two lines (70bb9d780, desk-containers/18). Rows 6 and 8 cover that change and stay green.

rows_passed=12 rows_total=13

**VERIFY: BLOCKED** — 12/13 rows pass at 612750a12406; rows 1–12 pass; row 9 recorded (last heading quoted, no skill-body truncation on the shell-read path); row 13 could-not-check (the lint's three PROBLEMs are its own could-not-check on other briefs' acceptance authority; no PROBLEM names this brief) (blocker: #4823)
### Correction (2026-11-10): F-row13-credit-path

This corrects the 2026-11-10 run above (attestation medici-finance/assay#6032, source 612750a12406). It also settles the two advisory findings raised with it, F-include-text and F-only-mention. Nothing above is rewritten; rows 1–12 stand as recorded.

**What was wrong.**
- "Supplemental probes" says a `statusgen --lint --acceptance-forge` probe "would discharge no row either way". That is wrong: a standing driver rule credits exactly that probe for a row like row 13, and the run above did not cite it.
- "Findings" says row 13 "cannot pass as authored" until the lint issue lands or the row gains a forge-authority flag. That is wrong for the same reason: the credit path is available now.
- F-include-text: the Findings bullet set this run's PROBLEM text (`could-not-check repository authority ... an include may affect authority`) beside the 2026-11-01 text as if the lint's shape had changed in the tree. It did not; the wording comes from the host. The admitted checkout is a linked worktree whose git directory sits inside the shared checkout, and for that location the host's global git config conditionally includes a file that defines a `url.*.insteadOf` section. `gitcore/originincludes.go:279` refuses origin authority when an include defines a `remote`, `url` or `extensions` section, so the lint reported could-not-check on repository authority instead of on human authority. The count change (one brief on 2026-11-01, three now) is real and is recorded on #4823; only the wording is environmental.
- F-only-mention: row 13's hand-run Observed cell says the brief's "only mention" in the lint output is the ordering-gate NOTICE. That holds only for the literal string `harness-portability/17`. The output also names this brief by path in advisory NOTICEs (verify-row-portability on rows 1–7 and 10, no-output-assertion on row 8, consumer-delivery-range on row 12), and at the Evidence head also by its `assay:assay:harness-portability:17` id in two verify-obligation NOTICEs (`+dereference`, `+flow`). None is a PROBLEM, so row 13's brief-specific half still holds.

**What is right.** The standing rule (option A, 2026-11-08):
https://github.com/medici-finance/assay/issues/4823#issuecomment-6725046323
It says a Verify row whose Expect is a clean repo-wide statusgen lint is credited when `statusgen --lint --acceptance-forge` is clean at the pinned revision, witnessed in the host lane. Row 13's Expect ("exit 0; no PROBLEM line naming this brief") is that kind of row.

**Re-witness in the ruled form.** A fresh full clone of this repository (not shallow) outside the shared checkout, on the host (no container), darwin/arm64, go1.27.3, git 2.56.0. `statusgen` was built from `statusgen/` at 612750a12406 (`--version` prints `dev`). The forge reads used the verifier App's own minted token, passed only to the lint command. HOME was a throwaway directory holding only the desk roster file, with no global git config.


Controls, run in the same clone with the same binary (they credit nothing):
- Offline `statusgen --lint --root .` at 612750a12406 under the host's normal HOME: exit 1, `LINT: FAIL 3 problem(s)`; desk-tools/37, desktools-v2/65 and forge-neutral/54, each `protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`. That is the shape tracked on #4823. This clone's git directory is outside the conditionally included location, so the include does not apply and the repository-authority wording does not appear.
- The same offline command under the throwaway HOME: the same exit 1 and the same three PROBLEMs.
- The ruled form at the Evidence head 1e01f091724f (it adds only this Evidence section and its outcome record; `statusgen/` is identical to 612750a12406), throwaway HOME, 12:05:28Z to 12:06:44Z: exit 0, `LINT: PASS`, 0 PROBLEM lines.

**Why this is a hand run and not an execution-witness row.** `statusgen verifyrun` runs each row's Command verbatim, and row 13's Command has no `--acceptance-forge`. Its own `--acceptance-forge` flag feeds only the Acceptance-Transition record path (`statusgen/verifyrun.go:2632`, `statusgen/acceptancetransition.go:251`), not the rows' subshells. So the witness table above still reads row 13 `fail exit=1`, and the credit form is witnessed by hand in the host lane, which is what the rule asks for. The Verify row itself is unchanged; amending it is a driver act. The first run did not execute the probe because the writeguard refused the combined call that also read the issue state. This run made the lint its own call.

**Outcome.** With row 13 credited the run passes all rows. The outcome record still stays `blocked` (`environment`, #4823). Per the 2026-11-10 verify-desk note on #4823, `deskevidence` refuses a `verified` outcome record while the closure-tree lint is red ("verified outcome requires a lint-valid closure tree"). The brief stays `implemented` until that hold lifts.

rows_passed=13 rows_total=13

**VERIFY: PASS** — 13/13 rows pass at 612750a12406; rows 1–12 as recorded above; row 13 credited on a clean `statusgen --lint --acceptance-forge` (exit 0, `LINT: PASS`, 0 PROBLEM) in the host lane under the standing rule cited in "What is right"
### Non-implementer verifier run — 2026-11-11 claude-opus-5-5 verifier at b856f281f758

Execution witness: `statusgen verifyrun --rows 1,2,3,4,5,6,7,8,10,13` (v1.0.82, installed) on the clean admitted checkout, before any hand run. Its table and attestation are below as it wrote them. Rows 9, 11 and 12 were run by hand and are in the second table, with row 13's hand runs on the locally built binary its Command names.

Verification-Attestation: medici-finance/assay#6187 run=78731b1d3f249f684183e79f2088b624d908fdab744ccd01b9b904bce688df2e source=b856f281f758fd9517595b9d6ca496b3dfbdf734 brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

Hand runs. A fresh verifier, not the implementer, ran these at b856f281f758 (darwin/arm64, go1.27.3, git 2.56.0) after the dispatcher admission check passed (Verification-Attestation above). HOME was a throwaway directory holding only the desk roster file, with no global git config; outputs went to a scratch directory outside the checkout, and the checkout had no changes after the rows ran.


**Supplemental probes** (they discharge no row).
- Rows 1–8 re-run with a binary built from this commit's tools/skillslint gave the same exit codes as the witness and the stderr content their Expect cells name: row 1 `description is 1025 characters, over the 1024-character hard limit` (exit 1); row 2 `SKILLSLINT: PASS — 1 skill file(s) under --skills-dir` (exit 0; the fixture file is 1067 characters, 2775 bytes); row 3 `frontmatter name "not-the-desk" != directory "the-desk"` (exit 1); row 4 `name "Bad--Name" does not match the agentskills name pattern ^[a-z0-9]+(-[a-z0-9]+)*$` (exit 1); row 5 NOTICE `summed description characters 8100 exceeds the 8000-character budget` (exit 0); row 6 `SKILLSLINT: PASS — 18 skill file(s) under ../..` with HIDDEN-CHARS, HOUSE-VALUES, GUARDRAILS, ENFORCEMENT-BLOCK, ACT-BLOCK, AMBIENT-AUTH and POSIX-TOKEN all PASS, 26 NOTICE lines including the bundle line `summed description characters 11091`, and a grep for an install or pr-review-desk `SKILL.md: description` line found nothing (grep rc 1); row 7 `description is 1103 characters` (exit 1); row 8 `ok github.com/medici-finance/assay/tools/skillslint` (exit 0).
- Zero-match branch: `--skills-dir` on an empty directory exits 2 with `SKILLSLINT: COULD-NOT-CHECK`.
- Row 10: `grep -c` on the fetched render.rs printed `3` when read back after the witness run.
- Re-measured at this commit: install description 1010 characters, pr-review-desk 735.

**Risk-bearing value.** Gate is `model` and every risk answer is `no` (`irreversible: no`). The implementing change (aa1cc0e36, PR #1663) touches no risk-classed path, and it is still the only commit that has changed tools/skillslint/conformance.go. Enumeration covered every literal that change introduced in that file, re-read at b856f281f758:
- `maxDescriptionChars = 1024` @ tools/skillslint/conformance.go:69 (hard, exit 1)
- `maxNameChars = 64` @ tools/skillslint/conformance.go:71 (hard, exit 1)
- `namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 (hard, exit 1)
- `bodyByteBudget = 8000` @ :83, `bodyLineBudget = 500` @ :85, `bodyTokenBudget = 5000` @ :88, `approxBytesPerToken = 4` @ :92, `bundleDescriptionBudget = 8000` @ :99 (advisory NOTICE only; they never move the exit code)

Ranking: every value is a lint threshold, so a wrong one is undone by an edit and a re-release; none is irreversible. The hard limits rank first; the advisory budgets rank last and need no derivation.

RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the brief's cited agentskills specification sets `description` at 1-1024 characters, and Codex's `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024` resolves at the pinned upstream SHA (row 10); the check counts code points with utf8.RuneCountInString (conformance.go:106), the spec's character unit (row 2)
RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the brief's cited agentskills specification sets `name` at 1-64 characters (specification text taken from the brief's sources, not re-fetched in this run)
RISK-VALUE: DERIVED — namePattern = ^[a-z0-9]+(-[a-z0-9]+)*$ @ tools/skillslint/conformance.go:76 — the agentskills name rule in the brief's sources: lowercase a-z, 0-9 and single hyphens between runs, so no leading, trailing or consecutive hyphen; the fixture Bad--Name fails on both the uppercase letters and the double hyphen (row 4)

**Findings.**
- Wake inputs: since 612750a12406, tools/skillslint is unchanged; install SKILL.md and pr-review-desk SKILL.md changed in their bodies only (no frontmatter hunk). Rows 6 and 8 cover that change and stay green.
- Row 13's offline red is still not this brief's: the same three foreign PROBLEMs as 2026-11-10 (#4823, open). The credit form under the standing rule is clean.
- Row 11 passed on the first read because main's head was this source commit with its skillslint run complete; the row stays timing-bound on a moving head (#4156).
- Row 9 ran against the installed plugin copy (1.0.81), which predates this commit's pr-review-desk body edits; the last level-2 heading is the same in both.

rows_passed=13 rows_total=13

**VERIFY: PASS** — 13/13 rows pass at b856f281f758; rows 1–8 and 10 by the execution witness; rows 9, 11 and 12 by hand; row 13 credited on a clean `statusgen --lint --acceptance-forge` (exit 0, `LINT: PASS`, 0 PROBLEM) in the host lane under the standing rule (#4823 comment above); row 9 recorded (last heading quoted, no skill-body truncation on the shell-read path)

Verification-Attestation: medici-finance/assay#7939 run=6e5c9c65023b865c38bd96409fa5ceac5d44b77449260ad521da542da11059d9 source=afc01d2f9a2450a9ae6bbafa67fe36e7640178ff brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

### Verify run 2026-12-01 at afc01d2f9a24: hand rows, credit and verdict

Fresh admitted run at merged main afc01d2f9a2450a9ae6bbafa67fe36e7640178ff under the Verification-Attestation line above. It replaces the earlier draft Evidence PR (medici-finance/assay#7758). No result below is copied from that PR or from any earlier Evidence.

- **Attempt 1.** Rows 1 to 8, 10 and 13 are the `statusgen verifyrun --rule51` witness table above. The run started 2026-12-01T01:29:45Z and finished 01:35:42Z. The process exit was 1, from row 13's offline lint.
- **Attempt 2.** `verifyrun` cannot execute rows 9, 11 and 12 here. They were run by hand in the declared verifier Git environment, from 01:36:03Z to 01:36:56Z.
- **Host.** darwin-arm64, go1.27.4, git 2.56.1, statusgen v1.0.96. No row is `check:ci`.


Supplemental host observation for row 11, no acceptance credit:


**Row 13.**

- The row is `statusgen --lint --root .`, and its Expect is exit 0 with no PROBLEM naming this brief. That puts it in the rule-51 class, so it ran inside the admitted run through `statusgen verifyrun --rule51`.
- Its stamp reads `rule51=pass forge-rc=0 pin=v1.0.96 cred=verifier-run-read`.
- The `fail exit=1` in the same cell is the bare offline lint. Rule 51 expects that lint to be red off the forge.
- Rule 51 asks for "the same pinned statusgen release", and the stamp names v1.0.96, the pinned release.
- `statusgen verifyrun --check` on this brief printed `row 13: pass — rule-51 lane: offline lint red; --acceptance-forge clean at v1.0.96 @ afc01d2f9a24`.

**Credit.**

- `statusgen verifyrun --bracket-digest --witness docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md --credit --source afc01d2f9a2450a9ae6bbafa67fe36e7640178ff` exited 0. Its only output was `... carries no Admission-Bracket: line, so there is nothing to check`.
- It printed no `credit=` line, so no attempt is credited.
- Both attempts are recorded as uncredited with reason credit-unchecked. That is the closed-set reason for a credit check that produced no result.

**Whole-table read.**

- `statusgen verifyrun --check` ran before this hand section was added. It printed `12 pass, 0 fail, 1 could-not-run/missing (of 13 Verify rows)`.
- That check reads every table under this Evidence heading, including tables from earlier runs. Its row 9 could-not-run and its passes for rows 11 and 12 therefore come from those earlier tables, not from this run.
- This run's results for rows 9, 11 and 12 are the hand table above.

**Risk-bearing values.** The brief carries risk metadata, all `no`, and it is reversible. The procedure still runs, because the diff changes values that the brief pins as hard limits.

- **Enumerated.** The scope is the implementing change aa1cc0e36, which is the only commit on tools/skillslint/conformance.go, plus the brief's Deliverables:
  - maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69
  - maxNameChars = 64 @ tools/skillslint/conformance.go:71
  - namePattern = `^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76
  - bodyByteBudget = 8000 @ tools/skillslint/conformance.go:83
  - bodyLineBudget = 500 @ tools/skillslint/conformance.go:85
  - bodyTokenBudget = 5000 @ tools/skillslint/conformance.go:88
  - approxBytesPerToken = 4 @ tools/skillslint/conformance.go:92
  - bundleDescriptionBudget = 8000 @ tools/skillslint/conformance.go:99
  - the exit literals `exit = 1` (an Issue) @ tools/skillslint/main.go:96 and `return 2` (COULD-NOT-CHECK) @ tools/skillslint/main.go:315
  - the counting unit for descriptions, utf8.RuneCountInString @ tools/skillslint/conformance.go:106
- **Ranked.** Every entry is reversible by an edit and a release.
  - The three hard limits rank first. If one is too loose, CI passes a skill that Codex silently truncates or refuses, and the adopter loses trigger text. If one is too tight, CI goes red on a skill that conforms.
  - The exit literals rank next. They follow the repo's existing lint convention: 1 is a finding and 2 is could-not-check.
  - The five budgets are advisory and only print a NOTICE. They rank last and need no derivation.
- **Derived.**
  - RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — Codex render.rs at the pinned 30fc6864 declares `MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024`, and row 10's grep re-ran in this witness. Its truncate_catalog_skill_description leaves a description untouched exactly when `char_indices().nth(1024)` is none, which means 1024 chars or fewer. The lint fails above 1024 and counts code points, not bytes (conformance.go:106). That is the same boundary in the same unit. Rows 1 and 2 show that 1025 fails and that a 1024-char multibyte description passes.
  - RISK-VALUE: DERIVED — namePattern = `^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 — the brief's dated agentskills constraint (facts, line 46) allows lowercase letters, digits and hyphens, with no hyphen at the start or end and no doubled hyphen. The pattern accepts one or more `[a-z0-9]` runs joined by single hyphens, which is exactly that set. Row 4 shows `Bad--Name` refused.
  - RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — the agentskills name length is 1 to 64 chars (brief facts, line 46). The pattern's `+` enforces the lower bound of 1, and the length check counts code points (conformance.go:119).

rows_passed=12 rows_total=13

**VERIFY: BLOCKED** — 12/13 rows pass at afc01d2f9a24, and no acceptance obligation was observed to fail. Row 11 could not run: main's head is a skip-status-regen status commit with no skillslint check run. The row's dependence on whatever main's head is when it runs is the check-definition issue medici-finance/assay#4156. Row 13 passes by its rule-51 stamp. Row 9 is recorded with the last heading quoted.

Verification-Attestation: medici-finance/assay#9322 run=87a4c5dfcbb057fc286f2cf8f3bef04205df28eca7cde30e30ff5b4008e43f2f source=6f549ff8c23d443de19e7d56d1335afa0b1767d7 brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong

Tree-Digest: sha256:e5ef2a261a338d785bfac6b0580e222fc05a08e296b9fe8fd641c4760d1c86b2
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9322 run=87a4c5dfcbb057fc286f2cf8f3bef04205df28eca7cde30e30ff5b4008e43f2f source=6f549ff8c23d443de19e7d56d1335afa0b1767d7 brief=docs/streams/harness-portability/brief-17-skill-frontmatter-conformance-lint.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=87a4c5dfcbb057fc286f2cf8f3bef04205df28eca7cde30e30ff5b4008e43f2f source=6f549ff8c23d443de19e7d56d1335afa0b1767d7 tree=sha256:e5ef2a261a338d785bfac6b0580e222fc05a08e296b9fe8fd641c4760d1c86b2 witness=sha256:2293759fbab490f3d2606d83daf53a205e6ddb7a61cd618c49233ef640a65833 opened=2026-12-19T02:45:59Z closed=2026-12-19T03:03:25Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

### Verify run 2026-12-19 at 6f549ff8c23d: lanes, hand rows and verdict

Fresh admitted run at merged main 6f549ff8c23d443de19e7d56d1335afa0b1767d7 under attestation medici-finance/assay#9322 (claude-opus-5-5, tier strong). The desk tools are v1.0.104. No result below is copied from an earlier Evidence entry.

- **Admission.** `deskdispatch --check-verifier` exited 0 before any row ran, and again after this entry was written.
- **Attempt 1 (container-netns).** Rows 1 to 8 ran in one closed admission bracket. The bracket opened at 2026-12-19T02:45:59Z and closed at 03:03:25Z. The rows themselves ran from 02:58:05Z to 03:01:32Z, and the container exited 0. The image was the pinned verify-runner digest sha256:41fdda8a038c, with network none and a read-only root. The bracket also mounted a read-only module cache (sha256:fa061f93bab3, 17 roots) and a read-only git-history copy (sha256:177116e8c07d). `statusgen verifyrun --bracket-digest` reported `verdict=match` for witness sha256:2293759fbab4. That witness is the table directly above, and rows 1 to 8 all pass.
- **Attempt 2 (host, rule 51).** Row 13 went to the rule-51 host lane named in the dispatch: `statusgen verifyrun --rows 13 --rule51`, run from 03:03:45Z to 03:03:50Z, rc 2. That is the witness table just before the container table. It recorded row 13 as `could-not-run exit=- — the Verify row has no command`. No lint ran, offline or forge.
- **Rows 9 to 12** were not executed. No lane named in this dispatch can run them. The table below gives each row's reason.


**Whole-table read and credit.**

- After this entry was written, `statusgen verifyrun --check` printed `10 pass, 0 fail, 3 could-not-run/missing (of 13 Verify rows)`. For rows 1 to 8 and row 13 it agrees with this run row for row.
- It also passes rows 10 and 12. Those passes come from the 2026-12-01 tables at afc01d2f9a24 under this Evidence heading, not from this run. It does not read the hand table above, and in this run rows 10 and 12 could not run. This entry therefore counts 8 pass and 5 could-not-run.
- `statusgen verifyrun --bracket-digest --credit --source 6f549ff8c23d` printed `verdict=match` and `credit=not-credited` before the Evidence commit, with the reason `provenance: L740 differs from HEAD; an uncommitted line has no author`. On the committed brief it prints `credit=credited` for the L740 bracket (attempt 1, rows 1-8). Attempt 2 (row 13, refused at the lift) is not credited, and because the credited attempt must be the last one, the outcome record keeps attempt 1 as `uncredited`.

**Delivery code unchanged.** Since the last full pass, tools/skillslint/conformance.go has had no behaviour change. The only commit on it after the implementing change aa1cc0e36 edited a comment, from the desk-tools/53 review-desk rename. Every limit below sits at the same line it held in the 2026-12-01 entry.

**Risk-bearing values.** The brief carries risk metadata, all `no`, and it is reversible. The procedure still runs, because the delivery pins hard limits.

- **Enumerated** from the implementing change aa1cc0e36 and the brief's Deliverables:
  - maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69
  - maxNameChars = 64 @ tools/skillslint/conformance.go:71
  - namePattern = `^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76
  - bodyByteBudget = 8000 @ tools/skillslint/conformance.go:83
  - bodyLineBudget = 500 @ tools/skillslint/conformance.go:85
  - bodyTokenBudget = 5000 @ tools/skillslint/conformance.go:88
  - approxBytesPerToken = 4 @ tools/skillslint/conformance.go:92
  - bundleDescriptionBudget = 8000 @ tools/skillslint/conformance.go:99
  - the rune counting unit, utf8.RuneCountInString @ tools/skillslint/conformance.go:106 and :119
- **Ranked.** The three hard limits come first. If one is too loose, a skill that Codex truncates passes CI. If one is too tight, a conforming skill goes red. The counting unit comes next. The five budgets only print a NOTICE (row 5 passes exit 0 with `NOTICE` and `8000`), so they rank last and need no derivation.
- **Derived.**
  - RISK-VALUE: DERIVED — maxDescriptionChars = 1024 @ tools/skillslint/conformance.go:69 — the brief's dated sources (facts, line 45) cite agentskills and Codex `MAX_CATALOG_SKILL_DESCRIPTION_CHARS`, which is 1024 Unicode chars at the pinned Codex commit 30fc6864. Row 10 re-reads that pinned file, but it did not run in this attempt. This witness shows the boundary directly: row 1 (1025 chars) exits 1, and row 2 (1024 multibyte chars) exits 0. The limit is therefore inclusive and counted in runes, not bytes.
  - RISK-VALUE: DERIVED — namePattern = `^[a-z0-9]+(-[a-z0-9]+)*$` @ tools/skillslint/conformance.go:76 — the brief's dated agentskills constraint (facts, line 46) allows lowercase letters, digits and single interior hyphens. The pattern accepts exactly that set. Row 4 shows a non-conforming name refused with exit 1.
  - RISK-VALUE: DERIVED — maxNameChars = 64 @ tools/skillslint/conformance.go:71 — agentskills allows a name of 1 to 64 chars (facts, line 46). The pattern's `+` enforces the lower bound, and the length check counts runes (conformance.go:119).

**Follow-ups.**

- Row 13 needs a Verify-row amendment that adds a `cmd:` marker to `statusgen --lint --root .`. Filed as medici-finance/assay#9420, which also records that `statusgen --lint` v1.0.104 prints no `cmd-marker-ambiguous` notice for this row although the lift refuses it. The windows-port/00 analogue is medici-finance/assay#9026.
- Rows 9 to 12 need a lane that can reach the host, the network or the forge. A mixed host and container run cannot record verified closure (medici-finance/assay#7994).
- Row 11 no longer reads main's head: its re-shape closed the medici-finance/assay#4156 defect (medici-finance/assay#7988). It needs only a lane that can read the forge.

rows_passed=8 rows_total=13

**VERIFY: BLOCKED** — 8/13 rows pass at 6f549ff8c23d (rows 1 to 8, container-netns witness, bracket verdict=match). No acceptance obligation was observed to fail. Rows 9 to 12 could not run, because no lane in this dispatch can reach the live Codex CLI, the network, the forge or a writable git dir; row 11's own definition is sound since medici-finance/assay#7988. Row 13 could not run because its Command cell lifts no command (check definition: it needs a `cmd:` marker, medici-finance/assay#9420).

## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table and
answers: are the shortened descriptions' opening sentences still the trigger text a harness
matches on?
