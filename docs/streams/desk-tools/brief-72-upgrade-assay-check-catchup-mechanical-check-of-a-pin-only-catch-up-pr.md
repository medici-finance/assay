---
brief: assay:assay:desk-tools:72
title: 'upgrade-assay --check-catchup: mechanical check of a pin-only catch-up PR'
why: >-
  A catch-up PR (desk-tools/71) changes only the pin file and the plugin ref, to the release the
  reviewing desk itself runs. Today a reviewer audits each hash by hand against `checksums.txt`,
  which is slow and error-prone. A read-only check can do that audit exactly. The reviewer runs it
  from its own install, verifies the attestation itself, and recomputes the expected files from
  the PR's base. Any other change in the diff sends the PR back to an ordinary review. The merge
  stays human.
wave: 3
depends: ["desk-tools/69", "desk-tools/71"]
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [9460]
schema: brief-v2
version: 3
authored: 2026-12-21 by a scoping session for issue 9460
sources:
  - "medici-finance/assay#9460 — item 3 of the catch-up proposal: every hash equals the attested checksums.txt, the tag equals the reviewer's own release tag, no other file changed; any other file makes it an ordinary review"
  - "tools/desk/cmd/upgrade-assay/main.go (repinContent, digestFor) and the --to-installed path desk-tools/71 adds, read at c21c198038"
  - "plugins/assay/skills/review-desk/SKILL.md — 'The reviewer's bar' section; the link-trailer rule names a pin bump / re-pin PR as Issue:-only work; nothing recognises a catch-up today, read at c21c198038"
  - freshness-checked 2026-12-21 @ c21c198038 (origin/main)
exec-tier: strong
exec-tier-why: "It lets a reviewer clear a supply-chain change without reading the hashes. A check that compares too little (digests but not the rest of the file, or one file but not the path list) would clear a PR it should not."
consumers:
  - "tools/desk/cmd/upgrade-assay/main.go: follow-up desk-tools/72 (this brief; --check-catchup and --base flags, exit 13)"
  - "tools/desk/cmd/upgrade-assay/checkcatchup.go: follow-up desk-tools/72 (this brief; new file)"
  - "plugins/assay/skills/review-desk/SKILL.md: follow-up desk-tools/72 (this brief; a 'Catch-up re-pin PR' subsection under the reviewer's bar)"
  - ".cursor/skills/review-desk/SKILL.md: follow-up desk-tools/72 (this brief; generated copy)"
  - "plugins/assay/skills/upgrade-assay/SKILL.md: follow-up desk-tools/72 (this brief; the Catch-up section names the review check and exit 13)"
  - ".cursor/skills/upgrade-assay/SKILL.md: follow-up desk-tools/72 (this brief; generated copy)"
files:
    - tools/desk/cmd/upgrade-assay/main.go
    - tools/desk/cmd/upgrade-assay/checkcatchup.go
    - plugins/assay/skills/review-desk/SKILL.md
    - plugins/assay/skills/upgrade-assay/SKILL.md
    - changelog/upgrade-assay-check-catchup.md
    - tools/desk/cmd/upgrade-assay/checkcatchup_test.go
checks:
  - id: "1"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./cmd/upgrade-assay/ -run ''^TestCheckCatchupMatch$'' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e ''--- PASS: TestCheckCatchupMatch '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'In a fixture git repo, the head commit is the output of the `--to-installed` path over the base commit. The check, given the base branch, exits 0 and prints the match line. The line names the merge-base commit and the head commit in full, and `git status --porcelain` is empty after it. Red at base: the test does not exist'
  - id: "2"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./cmd/upgrade-assay/ -run ''^TestCheckCatchupRefusals$'' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e ''--- PASS: TestCheckCatchupRefusals '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'each subtest on its own exit. Exit 13: an extra file in the diff, and a two-file diff whose span has a migration in the base''s `migrations/`. Exit 5: one digest changed, a pin comment dropped, a head tag other than the reviewer''s, another settings key changed. Exit 11: no bundle, a `checksums.txt` not bound to the reviewer''s tag, and a non-default `--release-home`. Exit 7: a `--base` given as a commit id, as `HEAD` and as a tag, one subtest each. Exit 12: a reviewer stamped dev, hotfix, or behind the base pin. Red at base: the test does not exist. Mutation: compare only the digest fields and not the whole file, and the dropped-comment and settings-key subtests must fail. A second mutation: skip the path-set step, and the extra-file subtest must fail. A third: skip the migration check, and the migration subtest must fail'
  - id: "3"
    class: host
    tags: [flow]
    run: cd tools/desk && D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && go build -o "$D/ua" ./cmd/upgrade-assay && git -C "$D" init -q r && printf 'assay v1.0.40\n' > "$D/r/.assay-versions" && git -C "$D/r" add .assay-versions && git -C "$D/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -q -m base && "$D/ua" --root "$D/r" --check-catchup --base HEAD --fetch --release-home example.invalid/none 2> "$D/e"; c=$?; [ "$c" -eq 12 ] && grep -q -e dev "$D/e"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'a real unstamped reviewer build refuses to clear a catch-up and says why, before any fetch. The stamp is decided before `--base` or `--release-home` is read, so neither value changes the result. Red at base: the unknown flag exits 7'
  - id: "4"
    class: ci
    tags: [neighbour]
    run: cd tools/desk && go vet ./cmd/upgrade-assay/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/upgrade-assay/ -count=1 -timeout 900s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && cd ../.. && grep -q -e '^### Catch-up re-pin PR' plugins/assay/skills/review-desk/SKILL.md && grep -q -e 'check-catchup' plugins/assay/skills/review-desk/SKILL.md && grep -E -e '^[|] 13 [|]' plugins/assay/skills/upgrade-assay/SKILL.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'upgrade-assay passes in full, including the desk-tools/71 tests that share the writer. The review-desk skill has the subsection and names the check, and the upgrade-assay table has exit 13. Red at base: none of the three exists'
  - id: "5"
    class: host
    tags: [flow, dereference]
    run: test -n "${ASSAY_DELIVERY_SHA:-}" && test -n "${ASSAY_DELIVERY_BASE_SHA:-}" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-72-upgrade-assay-check-catchup-mechanical-check-of-a-pin-only-catch-up-pr.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/72 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA" > "$o" 2>&1 && grep -F -e '0 disproved, 0 unchecked' "$o"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Red at base: the consumers still read follow-up'
  - id: F2
    class: model
    target: 'Does check 2 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 2: Mutation: compare only the digest fields and not the whole file, and the dropped-comment and settings-key subtests must fail. A second mutation: skip the path-set step, and the extra-file subtest must fail. A third: skip the migration check, and the migration subtest must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 72 — upgrade-assay --check-catchup: mechanical check of a pin-only catch-up PR

## Dependencies

- **desk-tools/69** — the shared verifier and the verified, tag-bound fetch. The check verifies
  the attestation and the tag binding itself and never trusts the receipt in the PR body.
- **desk-tools/71** — the exact bytes a catch-up writes. The check recomputes them and compares,
  so it must agree with that writer. Both call the same functions.

## Context

files:
- `tools/desk/cmd/upgrade-assay/main.go` — flags, `usage`, exit-code block
- **add** `tools/desk/cmd/upgrade-assay/checkcatchup.go` (planned), `checkcatchup_test.go` (planned)
- `plugins/assay/skills/review-desk/SKILL.md` — "The reviewer's bar"
- `plugins/assay/skills/upgrade-assay/SKILL.md` — the Catch-up section from desk-tools/71
- **add** `changelog/upgrade-assay-check-catchup.md` (planned)

facts:
- **The writer is deterministic.** For a base `.assay-versions` and an attested composition,
  `repinContent` produces one byte sequence. desk-tools/71 adds the same for the one settings ref
  value. Recomputing from the PR's base and comparing bytes with the PR's head is therefore an
  exact check. It covers digests, tags, comments and line order together.
- **The reviewer's tag selects the release; it is not evidence.** A review desk runs the
  machine's installed desk tools, and their `deskkit.ReleaseTag` is the target the PR must match.
  The check does not verify that stamp. `-ldflags -X` can stamp any tag into a local build
  (desk-tools/71 row 3 does so), and in a catch-up the authoring and reviewing desks usually share
  one install. So the tag only chooses which release to fetch. Every byte the check compares comes
  from the attested `checksums.txt`, bound to that tag by desk-tools/69.
- **The review desk has no catch-up path today.** Its link-trailer rule already treats a re-pin PR
  as `Issue:` work. Nothing tells the reviewer that a mechanical check exists or what to do with
  its result.
- **Never build the PR head.** The check runs the reviewer's installed `upgrade-assay` against the
  PR's git objects. Nothing from the PR is built or executed.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- **Read-only.** The check writes nothing to the working tree, the index or any ref.
- **The attestation verify is mandatory** and done by the check itself, every run.
- **Exit 12 is about the reviewer's install, never the PR.** A dev, hotfix or malformed reviewer
  stamp, or a reviewer tag not ahead of the base's pin, cannot clear a catch-up. The check exits
  12 and the PR gets an ordinary review. Exit 12 is never a finding against the PR.
- **The merge stays human.** A passing check clears the reviewer's hash audit, nothing more. The
  review is still a real verdict through the review desk's usual lane, and `deskflip`'s own gates
  still apply.

## Task
1. Add `upgrade-assay --root <checkout> --check-catchup --base <branch> --fetch`. `--base` names
   the PR's base branch as a branch ref, for example `origin/main` for a PR into `main`. The check
   resolves it under `refs/heads/` or `refs/remotes/` only. A commit id, `HEAD`, a tag or any other
   expression is exit 7, naming the value. The base commit is `git merge-base <branch> HEAD`; the
   path set and the recompute both start from it. The check reads both commits from git objects,
   never from the working tree.
2. **Target, first.** Take the reviewer's own `deskkit.ReleaseTag` and refuse it as desk-tools/71
   does, before any git read or fetch: exit 12 for dev, hotfix or a malformed tag. After the path
   set, a tag not ahead of the base's umbrella pin is also exit 12. The head's umbrella line must
   equal the tag, or exit 5. A `--release-home` other than the default is exit 11, after the stamp
   checks and before any git read or fetch, as in desk-tools/71.
3. **Path set.** `git diff --name-only <base commit> HEAD` must contain `.assay-versions` and may
   contain `.claude/settings.json`. Any other path is **exit 13** (`exitNotCatchup`), naming the
   first such path: this is not a catch-up, so review it normally. A span, from the base's umbrella
   pin to the reviewer's tag, that selects any migration from the base commit's `migrations/` is
   also exit 13, naming the migration: desk-tools/71 refuses such a span, so the PR owes edits
   that two files cannot carry.
4. **Composition.** Fetch `checksums.txt` for that tag from the default release home through the
   desk-tools/69 verified, tag-bound fetch. Any attestation or tag-binding failure is exit 11.
5. **Recompute and compare.** Apply the desk-tools/71 writers to the base's `.assay-versions` and
   `.claude/settings.json` with the attested composition. Each must equal the head's bytes exactly.
   On a mismatch, exit 5 and name the first differing line of the first differing file. Run
   `deskkit.CheckPins` over the head's files in a temporary directory, which must be clean.
6. **Output.** On success print one line: `catch-up: mechanical match — <tag>, base <base
   commit> head <head commit>, <n> pin lines, plugin ref <old>→<new>|not pinned here, attested by
   <workflow>@<ref> (log index <i>), bound by <signer ref>|release-images.json <version>`. Both
   commits are full 40-hex ids. Exit 0.
7. **Review-desk skill.** Add a "Catch-up re-pin PR" subsection under "The reviewer's bar":
   - when a PR's changed files are only `.assay-versions` and optionally `.claude/settings.json`,
     run the check from the reviewer's own install in the review worktree at the PR head, with
     `--base origin/<the PR's base branch>` as the forge reports it;
   - before citing the match line, confirm its head commit is the PR's current head and its base
     commit is the merge-base with that branch;
   - exit 0: the verdict cites the match line in place of a hand audit of the hashes, and the
     reviewer still reads the PR body and trailer as usual;
   - exit 12: the reviewer's own install cannot clear this catch-up; do an ordinary review, and
     do not raise exit 12 as a finding;
   - exit 13: an ordinary review;
   - exit 5 or 11: a blocking finding that quotes the refusal;
   - exit 7: the reviewer's own invocation is wrong; correct `--base` and run it again;
   - never build or run anything from the PR;
   - the merge stays human.

   Name the check in upgrade-assay's Catch-up section. Regenerate `.cursor/skills/` with
   `tools/harnessgen`. Add the changelog fragment.

## Verify (executable — no prose-only DoD items)

## Threat model and detection

| Failure mode | Caught by |
|---|---|
| A PR smuggles another file in beside the pin change | row 2 (extra-file subtest and its mutation) |
| A PR moves the pin past a migration and leaves the migration out | row 2 (migration subtest and its mutation) |
| A PR pins a digest that is not the attested one | row 2 (one-digest subtest) |
| A PR moves the pin to a release other than the one the reviewer runs | row 2 (other-tag subtest) |
| The attested `checksums.txt` belongs to a release other than the reviewer's tag | desk-tools/69 row 3 (the tag binding) and row 2 here (the not-bound and non-default-home subtests) |
| The reviewer's own stamp is not the release it claims (a local build stamped by `-ldflags`, or one install shared by the authoring and reviewing desks) | not detected by the check, by design: the tag only selects the release, and every compared byte comes from the attested, tag-bound `checksums.txt` (desk-tools/69 row 3). review-only: the reviewer runs the check from its deskinstall-installed binary, never a local build, and the merge stays human |
| A `--base` near the head narrows the path set | row 2 (commit-id, `HEAD` and tag `--base` subtests), and the match line's base and head commits, which the reviewer checks against the PR before citing it |
| The check trusts the receipt in the PR body | review-only: the reviewer confirms the check reads no PR body and fetches the bundle itself |
| The check builds or runs code from the PR | row 3 and review-only: it reads git objects only |
| A passing check is treated as a merge | the skill text (row 4) and the unchanged human merge gate |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
