
> **2026-12-01:** Row 11 re-shaped so its result no longer depends on when it runs (#4156). It read
> the moving `main` head and took the first check run listed. It now reads the source commit of the
> verified checkout: `HEAD`, walking back over commits that change only `STATUS.md`, which CI does
> not run on. It reads every attempt (`filter=all`) and requires all of them to have completed with
> `success`. No deliverable change, no Evidence row touched, no status change.

| # | Command | Expect |
|---|---------|--------|
| 1 | `cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/desc-1025` | exit 1; stderr contains `1025` and `1024` |
| 2 | `cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/desc-1024-multibyte` | exit 0 (chars, not bytes, are counted) |
| 3 | `cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/name-mismatch` | exit 1; stderr contains `!= directory` |
| 4 | `cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/name-pattern` | exit 1; stderr names the name pattern |
| 5 | `cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --skills-dir testdata/conformance/budget-over` | exit 0; stderr contains `NOTICE` and `8000` (budget is advisory) |
| 6 | `cd tools/skillslint && go build -o /tmp/skillslint-hp17 . && /tmp/skillslint-hp17 --root ../..` | exit 0 on the real bundle after Task 4; no `install` or `pr-review-desk` description Issue |
| 7 | `(cd tools/skillslint && go build -o /tmp/skillslint-hp17 .) && rm -rf /tmp/hp17-mut && mkdir -p /tmp/hp17-mut/install && git show e284ba9b8:plugins/assay/skills/install/SKILL.md > /tmp/hp17-mut/install/SKILL.md && /tmp/skillslint-hp17 --skills-dir /tmp/hp17-mut` | exit 1; stderr contains `1103` (mutation: the pre-fix description reddens the rule) |
| 8 | `cd tools/skillslint && go test ./... -count=1` | exit 0 |
| 9 | Live Codex probe, in a Codex CLI session with the `assay@assay` plugin installed: `codex exec 'Use the pr-review-desk skill. Quote verbatim the LAST level-2 heading of its SKILL.md, and say whether you were told the skill was truncated.'` | Evidence records which holds: the last heading is quoted (plugin body NOT truncated at 8000 bytes) or the reply reports the truncation warning (it IS). `BLOCKED (needs live Codex)` is a legitimate record; a truncation result is filed as a follow-up, not fixed here |
| 10 | `curl -fsSL -o /tmp/hp17-render.rs https://raw.githubusercontent.com/openai/codex/30fc6864cc1318121eca1843c217fe00ce1212f1/codex-rs/ext/skills/src/render.rs && grep -c -e 'MAX_CATALOG_SKILL_DESCRIPTION_CHARS: usize = 1_024' -e 'MAX_SKILL_PROMPT_BYTES: usize = 8_000' -e 'DEFAULT_SKILL_METADATA_CHAR_BUDGET: usize = 8_000' /tmp/hp17-render.rs` | exit 0; prints `3` (the cited limits resolve at the pinned SHA) |
| 11 | `S=$(git log --first-parent -1 --format=%H HEAD -- . ':(exclude)STATUS.md') && test -n "$S" && R=$(gh api "repos/medici-finance/assay/commits/$S/check-runs?check_name=skillslint&filter=all&per_page=100" --jq 'if .total_count < 1 or .total_count > 100 or .check_runs == [] then "could-not-check" elif any(.check_runs[]; .status == "completed" and .conclusion != "success") then "not-success" elif any(.check_runs[]; .status != "completed") then "could-not-check" else "success" end') && echo "$S $R" && test "$R" = success` (after merge) | exit 0; prints the 40-character source sha followed by `success`, meaning every `skillslint` run on that commit has completed and succeeded. `not-success` (a completed run concluded otherwise) and `could-not-check` (no run, a run not yet completed, or more runs than one page holds) exit 1, and neither is a pass |
| 12 | `M=aa1cc0e3677570d1ec38e36d754a3cfe132bfc8d && D=$(mktemp -d) && git worktree add --detach "$D" "$M" >/dev/null && (cd "$D" && statusgen --consumers --root . --brief harness-portability/17 --base "$M^1"); rc=$?; git worktree remove --force "$D"; test $rc -eq 0` | exit 0; no routing claim disproved (the implementation flips its own `follow-up` entries to `fixed-here`). Pinned to PR #1663's squash-merge commit M and run inside a detached worktree of M, so the window is exactly `M^1..M`, the implementing change; `merge-base origin/main HEAD` is HEAD on merged main and the run there exits 2 (`COULD-NOT-CHECK`). Non-vacuity: the summary line reads `3 corroborated, 0 disproved, 2 unchecked` |
| 13 | `statusgen --lint --root .` (built from this repo's `statusgen/`, not an older `PATH` binary) | exit 0; no PROBLEM line naming this brief |

Pre-mortem → detection map:

| Failure mode | Caught by |
|---|---|
| Length counted in bytes, so a multi-byte description under 1024 chars fails | row 2 |
| Rule ships but never fires on the real bundle's pre-fix text | row 7 |
| Descriptions shortened by cutting the trigger phrases, not the mechanism tail | review-only — trigger adequacy is judgement; reviewer compares the first 300 chars before/after |
| Budget wired as a failure, reddening CI on every adopter bundle over 8000 | row 5 |
| `--skills-dir` silently passes on an empty directory | review-only — Task 3 states exit 2; the reviewer checks the zero-match branch has a test |
| Cited Codex limits were misread or moved upstream | row 10 |
