---
brief: assay:assay:desktools-v2:73
title: Make deskevidence own the on-behalf-of principal on Runner cells
why: "deskevidence skips any Runner cell that already mentions on-behalf-of, so a hand-typed annotation that names no roster human reaches the branch, and verifiers who lint their home see red rows the landing would have stamped."
wave: 1
depends: []
unblocks: ["verification-handoff/06"]
effort: M
gate: human
decision-issue: 4070
ruling: "https://github.com/medici-finance/assay/issues/4070#issuecomment-6477323944"
design: DR-desktools-v2-73
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: "Changes how the tool writes human attribution into Evidence: the stamped subject is a login on a target the roster states private, and the on-behalf-of annotation is an attribution control the segregation-of-duties checks trust. Human acceptance of the restamp-or-refuse rule is required at done."
issues: []
schema: brief-v2
version: 1
authored: 2026-10-22 by statusgen newbrief
sources:
  - 'desktools-v2: Make deskevidence own the on-behalf-of principal on Runner cells'
  - "driver ruling, 2026-10-22, for ratification at merge (its public record is the driver's merge of this gate: human brief PR, #4069, merged 2026-10-22): the verifier adds the principal through the existing tool, no new verb; deskevidence restamps or refuses any annotation that is not a roster principal; the skill says leave Runner cells unannotated and pre-check with deskevidence --dry-run"
  - docs/on-behalf-of.md
  - docs/proposals/non-ci-architecture/11-target-architecture.md (independent verification; attributed result)
  - freshness-checked 2026-10-22 @ 9a2c6ba2bc85558d77c4227984d93a728a7f7e94 (origin/main)
exec-tier: strong
exec-tier-why: "Rewriting or refusing an attribution annotation is a security-relevant write path; the parse must match the lint exactly and must never overwrite a recognised human."
domain: complicated
outcome: none
consumers:
  - "tools/desk/cmd/deskevidence/principalstamp.go and its tests: follow-up desktools-v2/73"
  - "plugins/assay/skills/verify-desk/SKILL.md and the generated Cursor mirror: follow-up desktools-v2/73"
  - "statusgen attribution lint (principalAttributionProblems): out-of-scope (unchanged; it is the oracle the parity test compares against)"
  - "Evidence rows already on a branch: out-of-scope (never rewritten, as today)"
---

# Brief 73 — Make deskevidence own the on-behalf-of principal on Runner cells

## Context

files: tools/desk/cmd/deskevidence/principalstamp.go, tools/desk/cmd/deskevidence/principalstamp_test.go, tools/desk/cmd/deskevidence/deskevidence.go, tools/desk/cmd/deskevidence/lintdiff.go; tools/desk/internal/deskkit/principal.go (read only); statusgen/attribution.go, statusgen/principal.go (read only); plugins/assay/skills/verify-desk/SKILL.md

facts:
- `deskevidence` stamps the principal at ingest. The subject comes only from the roster, through `deskkit.ResolvePrincipal` (`principalstamp.go:60`-`:72`, `deskkit/principal.go:320`). It is the neutral name on a public target and the login on a target the roster states private (`deskkit/principal.go:145`). Only rows this landing adds are touched (`stampEvidencePrincipal`, `principalstamp.go:78`). Stamping runs before the merge (`deskevidence.go:435`-`:464`).
- The stamper skips any App Runner cell that contains the bare text `on-behalf-of` (`onBehalfOfCellMarker`, `principalstamp.go:51`; `needsPrincipalStamp`, `:171`-`:183`, skip at `:175`-`:177`). The file comment makes this deliberate: "a cell that already carries an annotation — even one the lint will reject — is left for the lint to judge, never rewritten" (`:22`-`:24`).
- The lint reads a narrower marker. `onBehalfOfPrincipalOf` (`statusgen/principal.go:174`) recognises only `on-behalf-of human:<principal>` and takes the last occurrence. So a cell such as `… on-behalf-of <desk role>` is skipped by the stamper but reads as unannotated to the lint. That is a PROBLEM for rows dated on or after the `2026-09-17` cutover (`statusgen/attribution.go:708`, `:750`-`:762`). A `human:` annotation naming someone outside the roster is a PROBLEM only when the roster config is present (`cfg.Configured()`, `attribution.go:765`-`:775`; `onBehalfOfPrincipalRecognised`, `principal.go:147`). Without that config, a wrong principal passes the lint.
- Before every write, `deskevidence` runs the statusgen PROBLEM-diff on the stamped content (`deskevidence.go:636`; `lintDiffAt`, `lintdiff.go:68`). `--dry-run` stops only after every refusing gate, the lint diff included (`deskevidence.go:677`-`:695`). So a clean dry-run already shows exactly what will land, while linting the home shows the rows before the stamp.
- The commit-trailer path already strips planted annotations. `AppendOnBehalfOf` removes any caller-supplied On-behalf-of line before appending the resolved one, "so … a caller cannot pre-seed or shadow the annotation" (`deskkit/principal.go:400`-`:413`). The Runner-cell path has no equivalent.
- Brief 71 brackets container witnesses with a `witness=` digest over the Evidence span. That digest drops only the exact `(on-behalf-of human:<subject>)` parenthetical from Runner cells and collapses the whitespace around it, so restamping one exact-form annotation to another never breaks a bracket, provided nothing else in the row changes. A non-exact annotation (for example a desk-role form) stays inside the hash, so restamping it breaks that bracket and the row is not credited, which fails closed.
- verify-desk has no on-behalf-of guidance (`grep -n on-behalf-of plugins/assay/skills/verify-desk/SKILL.md` is empty at the freshness SHA). Verifiers who lint their home see App rows as unannotated PROBLEMs and hand-annotate them.

Design-fit: proposal 11's independent verification ends in "an attributed result" published
by a separately authorized publisher (`11-target-architecture.md:281`). Attribution is
the publisher's to write, never the runner's to claim. This brief makes the Runner cell
follow the rule the trailer path already follows: the tool resolves the principal and
any planted form is replaced or refused. Proposal 29 keeps attestations as a closed
authority core. The on-behalf-of subject is part of that core, so it must not be an
optional field that free text can fill. No new verb, flag, budget or knob is added.
`--dry-run` is the pre-check.

single-point-of-failure: deskevidence's roster resolution of the subject — backed by the PROBLEM-diff it runs on the stamped bytes before writing, and by the statusgen lint on the target branch in CI (where the roster map is set).

## Human decision

For ratification at merge: driver ruling, 2026-10-22, as in sources; its public record is the driver's merge of this gate: human brief PR, #4069, merged 2026-10-22. For acceptance at done, the
restamp-or-refuse split. Recommended: restamp when the added row's annotation names no
recognised roster human, or is not in the `human:` form. Leave it when it names the same
subject the roster resolves. Refuse (exit 5, nothing written) when it names a different
recognised human, because overwriting one human's name with another is never automatic.
Alternative: refuse in every mismatch case. That is stricter, but it forces verifiers back
into hand-editing cells.

Default if no answer: the recommended split (restamp a non-principal annotation, leave a matching one, refuse a different recognised human) after 2026-10-24.

The default above fixes only the design the implementer builds to at dispatch. It never
substitutes for the `gate: human` acceptance at done, which still decides the
restamp-or-refuse split.

## Ground rules

Normal worker admission, one isolated worktree and one draft PR. Tests use fixture rosters
and the existing seams (`principalSubjectFn`, `lintDiffFn`), with no forge access. Never
rewrite a row already on the target branch. Never take the subject from a flag, an
environment variable or the landed content. Do not change the statusgen lint. Stop at
implemented.

## Task

1. `needsPrincipalStamp` and its caller classify each added App row with the lint's own
   reading: the last `on-behalf-of human:<p>`, matched case-insensitively. Cases: no
   annotation means stamp, as today. Annotation equal to the resolved subject means leave
   it. Annotation naming the same roster human in the other form (the login where the
   target's form is the neutral name, or the reverse) is the same subject, not a different
   human: strip and restamp it in the target's form, because a login must never stay on a
   target the roster states public. Annotation present but not in the `human:` form, or naming no recognised roster
   human, means strip every on-behalf-of fragment from the cell and stamp the resolved one
   (the trailer path's strip-then-append rule). The stamped annotation is always written as
   one parenthetical in the Runner cell and the rest of the row is left byte-identical,
   which keeps brief 71's bracket digest stable. Annotation naming a different recognised
   human means refuse with exit 5, name the row, and write nothing.
2. Recognition uses the same roster data the subject resolution reads, so it does not
   depend on the target's lint config being present. Update the file comment to the new
   rule.
3. Add a parity test with a table of Runner-cell fixtures (bare App, App with the same
   subject, App with a desk-role annotation, App with an unknown `human:` name, App with a
   different known human, App with the same human in the other form, human runner,
   pre-cutover dates). The parity is one-directional: for every fixture where
   `stampEvidencePrincipal` succeeds, `statusgen --lint`, run with a configured fixture
   roster on the stamped content, reports no attribution PROBLEM for that row. The refusal
   of a different recognised human is deliberately stricter than the lint, which accepts
   any recognised human (`statusgen/attribution.go:765`-`:775`, `principal.go:147`); that
   fixture is asserted as a refusal with nothing written and sits outside the parity claim.
   The lint stays unchanged (Ground rules).
4. verify-desk: in the Evidence-landing passage, say to leave Runner cells unannotated,
   never type an on-behalf-of annotation, and pre-check with `deskevidence … --dry-run`,
   not by linting the home, where App rows read as unstamped. Regenerate the Cursor
   mirror.

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check:ci +mutation | `cd tools/desk && go test ./cmd/deskevidence/ -run '^TestPrincipalStamp$' -count=1 -v` | exit 0 and named PASS; the desk-role annotation and the unknown `human:` name are restamped to the resolved subject; the same-subject cell is byte-identical; a different known human refuses with nothing written; rows already on the branch are untouched; mutation: revert `needsPrincipalStamp` to the bare `on-behalf-of` skip — the named test must fail |
| 2 | check:ci +flow +mutation | `cd tools/desk && go test ./cmd/deskevidence/ -run '^TestPrincipalStampLintParity$' -count=1 -v` | exit 0 and named PASS; for every fixture where the stamp succeeds, the lint reports no attribution PROBLEM on the stamped row; the different-known-human fixture is refused with nothing written and is the one named case stricter than the lint; the other-form fixture is restamped in the target's form; mutation: revert `needsPrincipalStamp` to the bare `on-behalf-of` skip — the named test must fail |
| 3 | check:ci | `cd tools/desk && go test ./cmd/deskevidence/ -run '^TestDryRunRestampsPlantedPrincipal$' -count=1 -v` | exit 0 and named PASS; a dry-run of a landing with a planted desk-role annotation shows the restamped row and runs the PROBLEM-diff before stopping |
| 4 | check:ci | `cd tools/desk && go test ./cmd/deskevidence/ ./internal/deskkit/ -count=1` | exit 0; every package reports `ok` |
| 5 | check:ci | `grep -n 'on-behalf-of' plugins/assay/skills/verify-desk/SKILL.md` | at least one match, in the Evidence-landing passage, naming `--dry-run` |
| 6 | check:ci | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | exit 0; no Cursor-mirror drift reported |
| 7 | check | `statusgen --root . --consumers --brief desktools-v2/73 --base $(git merge-base origin/main HEAD)` | pre-merge, on the implementation branch: exit 0; declared implementation sites and follow-up references corroborate; out-of-scope judgments remain UNCHECKED and reviewer-owned; completeness is not proved |
| 8 | check | `statusgen --root . --lint` | exit 0; no PROBLEM line names this brief |

Pre-mortem: a parser that differs from the lint's (first rather than last occurrence, or
case-sensitive) lets a planted cell through. Row 2 catches that by comparing against the
lint itself. A restamp that overwrites a real human is caught by row 1's different-human
refusal. A change that reaches rows already on the branch is caught by row 1's untouched
case. Mutation check: revert `needsPrincipalStamp` to the bare `on-behalf-of` skip and
confirm rows 1 and 2 go red.

The implementation must create the exact named tests; an empty go-test match is not PASS.

## Evidence

<!-- Independent postmerge verifier records actual commands, source and outcomes here. -->

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 1 | `cd tools/desk && go test ./cmd/deskevidence/ -run '^TestPrincipalStamp$' -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:c0fa32154dca | 2026-12-21 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 green rc=0 · head=631d760dd1f3 · delivering=d8b64df87c1d |
| 2 | `cd tools/desk && go test ./cmd/deskevidence/ -run '^TestPrincipalStampLintParity$' -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:e747e1e83a38 | 2026-12-21 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 green rc=0 · head=631d760dd1f3 · delivering=d8b64df87c1d |
| 3 | `cd tools/desk && go test ./cmd/deskevidence/ -run '^TestDryRunRestampsPlantedPrincipal$' -count=1 -v` | pass exit=0 sandbox=container-netns | sha256:d95f185dea42 | 2026-12-21 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 green rc=0 · head=631d760dd1f3 · delivering=d8b64df87c1d |
| 4 | `cd tools/desk && go test ./cmd/deskevidence/ ./internal/deskkit/ -count=1` | fail exit=1 sandbox=container-netns | sha256:a7a3a9febb6e | 2026-12-21 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 red rc=1 · head=631d760dd1f3 · delivering=d8b64df87c1d |
| 5 | `grep -n 'on-behalf-of' plugins/assay/skills/verify-desk/SKILL.md` | pass exit=0 sandbox=container-netns | sha256:c1603077155b | 2026-12-21 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 red rc=1 · head=631d760dd1f3 · delivering=d8b64df87c1d |
| 6 | `cd tools/desk && go run ./cmd/deskinstall --harness cursor --forge github --repo ../.. --bundle ../../plugins/assay --check` | pass exit=0 sandbox=container-netns | sha256:ce87fee58d82 | 2026-12-21 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: no read-set recorder in this build) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 green rc=0 · head=631d760dd1f3 · delivering=d8b64df87c1d |
Tree-Digest: sha256:b4a53d2d942fc4ce74f006c36a96a2be8a32db09df1b5f66a93fba00be308235
Container-Image: sha256:2d801f5d075f0ba89ad9170ff48323845cb74c5599e3ef3d552751309404a458
Module-Cache: sha256:c2b32f2eca1936ae1bad709f031a1f91fea53d30e46fba757b9e7a8f6c73c054
Verification-Attestation: medici-finance/assay#9499 run=6b4e27b8bc97e2ed349d52dda68d89b5ac0545ee2e93d92f0e0acdec6d3db747 source=631d760dd1f37cc1ecebecd6d921785bf2e77ba4 brief=docs/streams/desktools-v2/brief-73-make-deskevidence-own-the-on-behalf-of-principal-on-runner-cells.md model=claude-opus-5-6 tier=strong
Admission-Bracket: run=6b4e27b8bc97e2ed349d52dda68d89b5ac0545ee2e93d92f0e0acdec6d3db747 source=631d760dd1f37cc1ecebecd6d921785bf2e77ba4 tree=sha256:b4a53d2d942fc4ce74f006c36a96a2be8a32db09df1b5f66a93fba00be308235 witness=sha256:1b518050d671987f138aefa4f6562fa4a46836557fd1922e4336d5828c3fef80 opened=2026-12-21T23:29:11Z closed=2026-12-22T00:09:42Z before=receipt after=check-verifier

| # | Command | Result | Output | Date | Runner | Base |
|---|---------|--------|--------|------|--------|------|
| 7 | `statusgen --root . --consumers --brief desktools-v2/73 --base $(git merge-base origin/main HEAD)` | fail exit=2 | sha256:c74c70757cbc | 2026-12-22 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 red rc=2 · head=631d760dd1f3 · delivering=d8b64df87c1d output=sha256:1757a10e0dd27b94e0f9e084570e15e3239d5b311c708a820e829aa7f0ceb9d9 log=row-000001.log |
| 8 | `statusgen --root . --lint` | fail exit=1 rule51=pass forge-rc=0 forge-out=sha256:00e9668c3bf7 pin=v1.0.106 cred=verifier-run-read cred-digest=sha256:0b6e49b8a0ec stamp=sha256:bdeb8a6251a1f637e381cf452ee86e3690812d9bab3f5eac5ccb5f6b1f54dee9 | sha256:fb877edc5e9c | 2026-12-22 | assay-verifier-app[bot] @ 631d760dd1f3 (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:ian) (forge-identity) | base=19ec1644d5d8 green rc=0 · head=631d760dd1f3 · delivering=d8b64df87c1d output=sha256:74e87693441e169a40e9077de3f820d0c3a3256422e621507a848d361f38ceed log=row-000002.log |
Verification-Attestation: medici-finance/assay#9499 run=6b4e27b8bc97e2ed349d52dda68d89b5ac0545ee2e93d92f0e0acdec6d3db747 source=631d760dd1f37cc1ecebecd6d921785bf2e77ba4 brief=docs/streams/desktools-v2/brief-73-make-deskevidence-own-the-on-behalf-of-principal-on-runner-cells.md model=claude-opus-5-6 tier=strong

Ran by: non-implementer verifier on merged main

Source 631d760dd1f3, statusgen and desk-tools v1.0.106, fail-first against the delivering merge d8b64df87c1d (medici-finance/assay#4075) and its first parent 19ec1644d5d8. Rows 1 to 6 ran in one network-off container bracket (the bracket digest reports a match). Rows 7 and 8 ran on the darwin host. All 8 rows executed.

Row accounting: by witness grade, 6 pass (rows 1, 2, 3, 5, 6, 8) and 2 fail (rows 4 and 7). The brief answers sensitive-data yes, so every row is risk-bearing and must fail at base. Rows 1, 2, 3, 6 and 8 are green at base and at head, so each one fails that fail-first obligation. That is a FAIL of the row definition, not of the delivered code. No witness grade is changed here.

- Rows 1, 2 and 3: witness grade pass, exit 0 at head with the named tests present and passing. Each row is green at base and at head, which is a failed fail-first obligation: a FAIL of the row definition, not of the delivered code. None of the three tests exists at the base commit, so the base command matched no test and exited 0. The Expect asks for a named PASS, but the command does not assert one, and the runner graded the base on its exit status.
- Why rows 1, 2 and 3 are green and not absent: docs/verify-row-strength.md keeps the absent state for a row that fails to start at base and whose command itself requires the PASS line of a test that no Go file at base names. These rows started at base and exited 0, and their commands carry no PASS assertion. Neither condition holds, so green is the correct grade.
- Row 4: exit 1, red at base and head. The internal/deskkit package ended at 600.185s, which is the default 10 minute go test deadline; the row sets no timeout of its own. The retained output ends in a goroutine dump inside TestNewDeskCommandsAppendPerformance, which was running a go build at the time. The host load average was about 47 at the start. The retained tail does not show the cmd/deskevidence result. The row's obligation, every package reports ok, is therefore not established by this run. The fixed package deadline is tracked by medici-finance/assay#8186.
- Row 5: red at base, green at head, discriminating. The matched passage follows the Evidence-landing text, tells the verifier to leave Runner cells unannotated, and names the dry-run as the pre-check.
- Row 6: witness grade pass, exit 0 with no Cursor-mirror drift. Green at base and at head, which is a failed fail-first obligation: a FAIL of the row definition, not of the delivered code. The check compares the mirror with the bundle, and the two already agreed before the change.
- Row 7: exit 2 at base and head, COULD-NOT-CHECK. The Expect is written for the pre-merge implementation branch. On merged main the merge base of origin/main and HEAD is HEAD itself, so the diff is empty and the command corroborates nothing and disproves nothing. It cannot show whether the consumer claims hold. This shape is tracked by medici-finance/assay#6099.
- Row 8: witness grade pass under brief rule 51. The offline half exits 1 and the credentialed half exits 0, which is the lint row's pass form. The offline half reports 6 problems, all could-not-check human authority on other briefs: agent-execution/01, desk-tools/37, desk-tools/39, desktools-v2/65, forge-neutral/54 and graph-execution/16. No problem names this brief. Green at base and at head, which is a failed fail-first obligation: a FAIL of the row definition, not of the delivered code. The base cell records exit 0, because a repo-wide lint was already clean before the change. Rule 51 credits the head result and gives no exemption from the fail-first rule.

Mutation proof (rows 1 and 2), run by assay-verifier-app[bot] on 2026-12-22 in a throwaway copy of the source outside the home. The unmodified copy passes both tests (27 and 54 subtests). With needsPrincipalStamp returned to the bare marker skip, TestPrincipalStamp exits 1 (22 subtests fail) and TestPrincipalStampLintParity exits 1 (36 subtests fail). Both named tests fail as the rows require. This meets the +mutation obligation of rows 1 and 2 and is good evidence for the code. It does not replace the fail-first witness.

Supplemental probes, run by assay-verifier-app[bot] on 2026-12-22, no acceptance credit:

- Row 4's two packages in the same image, network-off, with a 60 minute deadline and verbose output: exit 0. Both packages report ok, cmd/deskevidence in 1012.597s and internal/deskkit in 1097.396s, with no failing test and 30 skips. TestNewDeskCommandsAppendPerformance passed in 336.45s and TestSharedReadLowerScope passed without an origin remote. This supports the deadline on a loaded host as the cause of the row 4 fail. It does not discharge the row.
- Row 7's check pinned to delivery d8b64df87c1d and base 19ec1644d5d8: exit 0, 2 corroborated, 0 disproved, 2 unchecked. The two unchecked entries are the out-of-scope judgments, which stay with the reviewer.

Risk-bearing values, enumerated over the delivering diff of principalstamp.go and deskevidence.go in tools/desk/cmd/deskevidence, line numbers at 631d760dd1f3. The remaining literals in that diff are loop indexes, slice offsets, white-space trims and message text. A wrong value in the first four can put a wrong or unreadable human attribution on a public branch, where a later edit does not remove it from history.

- RISK-VALUE: DERIVED — onBehalfOfPrincipalOf marker = "on-behalf-of" + " human:" @ tools/desk/cmd/deskevidence/principalstamp.go:2645 (and :2657) — equals the marker literal the lint reads at statusgen/principal.go:175, and both take the last occurrence, compared in lower case. A different literal would let the tool and the lint name different humans for one cell.
- RISK-VALUE: DERIVED — canonicalStamp form = "(" + marker + " human:" + subject + ")" @ tools/desk/cmd/deskevidence/principalstamp.go:397 — equals the only form the bracket digest removes from a Runner cell, onBehalfOfStampRe at statusgen/containerbracket.go:1871. Any other spelling would stay in the digest and break a closed bracket on landing.
- RISK-VALUE: DERIVED — needsPrincipalStamp leave condition = n == 1 @ tools/desk/cmd/deskevidence/principalstamp.go:2611 — the brief lets a cell stand only when it already names the resolved subject. With two or more markers the lint reads only the last one, so exactly one is the only count at which the whole cell is known to agree. The refusal at :2608 runs first and covers every human fragment.
- RISK-VALUE: DERIVED — Runner cell character bound = unicode.MaxASCII (U+007F) @ tools/desk/cmd/deskevidence/principalstamp.go:491 — the marker, the App logins, the commit and the source tags are all ASCII, so nothing legitimate lies above the bound. A character above it can render differently from the bytes the lint compares, and the tool refuses it.
- RISK-VALUE: DERIVED — runnerSourceTags = "(forge-identity)", "(ci-env)", "(git-config)" @ tools/desk/cmd/deskevidence/principalstamp.go:88 — these are the three runner-source names statusgen writes, at statusgen/verifyrun.go:1682 to :1684, in their parentheses. The list only sets where the stamp goes in the cell.
- RISK-VALUE: DERIVED — ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51 — unchanged by this diff and used by the new refusal. The brief and the ratified decision both require exit 5 with nothing written for a different recognised human.

Amendment requests for the brief owner, through the Verify-row amendment path:

- Rows 1, 2 and 3: make the command assert the named PASS. Write the verbose go test output to one mktemp file, then require the fixed string `--- PASS: TestPrincipalStamp ` in that file with a single grep, and do the same for TestPrincipalStampLintParity and TestDryRunRestampsPlantedPrincipal. The trailing space keeps subtests out. At this base the package still builds, so the grep finds no line and the row reads red. If a base tree could not start the row, the same form would read absent, provided the command stays inside the grammar in docs/verify-row-strength.md. The gate accepts both states.
- Row 4: give it an explicit go test timeout that fits both packages on a loaded host.
- Row 6: keep the drift check and also require text that this change added, such as "Leave Runner cells unannotated", in the generated Cursor mirror. The base mirror does not hold that text.
- Row 7: give it a post-merge form that pins the delivery and its first parent.
- Row 8: replace it with a check on something this change delivered, such as the new restamp rules in docs/on-behalf-of.md. A repo-wide lint that is clean at base cannot fail there, and adding an assertion to the lint command takes it out of the rule 51 class. The CI lint still covers the repo-wide result.

Rows 1, 2, 3, 6 and 8 were checked against the fail-first obligation and failed it, because nothing in them shows a difference between the tree with the change and the tree without it. Rows 4 and 7 also stay open for the causes above. The head results, the mutation proof and the supplemental probes show no defect in the delivered code.

**VERIFY: FAIL** — check definition: risk-bearing rows 1, 2, 3, 6 and 8 are green at base and at head, so they fail the fail-first obligation. Row 4 hit the default go test deadline (medici-finance/assay#8186) and row 7 cannot check a merged brief (medici-finance/assay#6099). No defect in the delivered code was found.

## Review

Gate: human (gate-why above). Independent correctness and security review of the exact head.
