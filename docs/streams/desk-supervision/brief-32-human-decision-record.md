---
brief: assay:assay:desk-supervision:32
title: Human decision record — options, recommended default, the pick and the latency
why: >-
  When the driver rules on a decision issue, nothing records which options were offered,
  which one the desk recommended, which one was picked, or how long the decision waited. So
  no one can ask "how often is the recommended default taken?" or "how long does a human gate
  hold work up, per kind of decision?". The close tool already reads the issue and the ruling;
  writing a small structured record at that moment costs almost nothing, while rebuilding it
  later from free-text threads is guesswork.
wave: 0
depends: []
unblocks: ["desk-supervision/35"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
authored: 2026-10-06 by an ad-hoc authoring session for the driver (pipeline analysis records)
exec-tier: strong
exec-tier-why: >-
  (b) correctness spans the shared Options parse (lifted out of deskinbox, which has a byte-parity
  test against the bash oracle), a new forge field on two backends, deskclose's human-decided close
  lane, and the ask-decision skill's relay shape; a record that silently mis-letters the pick or
  carries a login survives a happy-path test.
domain: complicated
outcome: none
sources:
  - "docs/streams/desk-supervision/brief-27-verify-outcome-join-keys.md — sibling record brief; same join-key and must-not-collect contract (the desk-supervision/28–35 analysis-records set)"
  - "plugins/assay/skills/ask-decision/SKILL.md — §The format (Options lettered, recommended default FIRST, never more than four), §Recording a ruling (relay `Asked as: … Answer: <letter>`), §Ratification"
  - "research note (driver-held, 2026-10-06): an independent review of pipeline analytics concluded human-gate latency and default-acceptance cannot be measured from today's records"
  - "freshness-checked 2026-10-06 @ 1fbf1153f (origin/main): deskclose's human-decided triage close posts a prose comment and an audit line only — no structured decision record (tools/desk/cmd/deskclose/triage.go:175-240, :390-404); deskkit.Issue carries no creation time (tools/desk/internal/deskkit/forge.go:286-314); the Options parse exists only inside cmd/deskinbox/format.go:277-345 and the bash oracle plugins/assay/scripts/assay-inbox.sh:695-715"
consumers:
  - "tools/desk/internal/deskkit/decisionrecord.go (record type, Options parse, pick parse, validator, local append): fixed-here"
  - "tools/desk/internal/deskkit/forge.go, forge_github.go, forge_gitlab.go (Issue gains CreatedAt): fixed-here"
  - "tools/desk/cmd/deskclose/triage.go and authority.go (record composed in the human-decided lane; ghComment gains CreatedAt): fixed-here"
  - "tools/desk/cmd/deskinbox/format.go (Options parse now calls the deskkit one): fixed-here"
  - "docs/streams/desk-supervision/human-decision-v1.md (schema doc): fixed-here"
  - "plugins/assay/skills/ask-decision/SKILL.md (one paragraph: close through deskclose's human-decided lane so the record is written): fixed-here"
  - "tools/desk/README.md (deskclose section): fixed-here"
  - "plugins/assay/scripts/assay-inbox.sh (the bash oracle's own Options parse): out-of-scope (unchanged; it stays the parity reference that Verify row 7 holds the lifted Go parse to)"
  - "deskclose's other lanes (manifest, duplicate, superseded, self-withdraw, not-planned): out-of-scope (none closes a single ruled decision issue; the manifest batch lane's per-row record is deferred to an unauthored brief)"
  - "decision issues closed by hand outside deskclose: out-of-scope (no writer runs, so no record exists; the records page in desk-supervision/35 must name this gap)"
  - "docs/records-and-retention.md: out-of-scope (listed there by desk-supervision/35, which this brief unblocks)"
files:
    - tools/desk/internal/deskkit/decisionrecord.go
    - tools/desk/internal/deskkit/decisionrecord_test.go
    - tools/desk/internal/deskkit/forge.go
    - tools/desk/cmd/deskclose/triage.go
    - tools/desk/cmd/deskclose/triage_test.go
    - tools/desk/cmd/deskclose/authority.go
    - tools/desk/cmd/deskinbox/format.go
    - docs/streams/desk-supervision/human-decision-v1.md
    - plugins/assay/skills/ask-decision/SKILL.md
    - tools/desk/README.md
    - changelog/desk-supervision-32.md
checks:
  - id: "1"
    class: ci
    run: cd tools/desk && go test ./cmd/deskclose/... ./cmd/deskinbox/... ./internal/deskkit/...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && go test ./cmd/deskclose/ -run ''^TestTriageHumanDecidedRecord$'' -v > "${TMPDIR:-/tmp}/b32-rec.out" 2>&1 && grep -F -e ''--- PASS: TestTriageHumanDecidedRecord'' "${TMPDIR:-/tmp}/b32-rec.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'fixture issue (options A/B/C, B marked recommended, opened T0) + ruling "B" at T1 → the close comment''s `human-decision-v1` block and the local line are byte-identical JSON with options `[A,B,C]`, `recommended: B`, `picked: B`, `picked_is_recommended: true`, `opened_to_ruled_s` = T1−T0'
  - id: "3"
    class: ci
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestParseRulingPick$'' -v > "${TMPDIR:-/tmp}/b32-pick.out" 2>&1 && grep -F -e ''--- PASS: TestParseRulingPick'' "${TMPDIR:-/tmp}/b32-pick.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'subtests: direct letter; "Option C — …"; "ratified" resolves through a trusted App relay''s `Answer: A`; the same relay by an untrusted author → `unparsed`; a letter that names different options under source vs walk lettering → `ambiguous`; a question or "hold" → `unparsed`'
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./internal/deskkit/ -run ''^TestValidateDecisionRecord$'' -v > "${TMPDIR:-/tmp}/b32-val.out" 2>&1 && grep -F -e ''--- PASS: TestValidateDecisionRecord'' "${TMPDIR:-/tmp}/b32-val.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: each refusal case in Task 2 is refused naming its field (ruler set to a login, picked outside the set, five options, latency mismatch, newline in a field); a valid record passes
  - id: "5"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && go test ./cmd/deskclose/ -run ''^TestTriageHumanDecidedRecordNeverCollects$'' -v > "${TMPDIR:-/tmp}/b32-nc.out" 2>&1 && grep -F -e ''--- PASS: TestTriageHumanDecidedRecordNeverCollects'' "${TMPDIR:-/tmp}/b32-nc.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the encoded record contains none of the fixture's option texts, ruling text, ruler login or App login, and `ruler` is `driver`
  - id: "6"
    class: ci
    run: 'cd tools/desk && go test ./cmd/deskclose/ -run ''^TestTriageHumanDecidedRecordStoreUnwritable$'' -v > "${TMPDIR:-/tmp}/b32-st.out" 2>&1 && grep -F -e ''--- PASS: TestTriageHumanDecidedRecordStoreUnwritable'' "${TMPDIR:-/tmp}/b32-st.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: with the local store unwritable the issue still closes, the comment still carries the block, the audit detail names `local-unwritten`; with an invalid record the close proceeds and no block is posted
  - id: "7"
    class: ci
    tags: [neighbour]
    run: 'cd tools/desk && go test ./cmd/deskinbox/ -run ''^TestParityWalk$'' -v > "${TMPDIR:-/tmp}/b32-par.out" 2>&1 && grep -F -e ''--- PASS: TestParityWalk'' "${TMPDIR:-/tmp}/b32-par.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (the lifted Options parse renders byte-identically to the bash oracle)
  - id: "8"
    class: ci
    tags: [neighbour]
    run: 'cd tools/desk && go test ./cmd/deskclose/ -run ''^TestTriageDecisionLabelControl$'' -v > "${TMPDIR:-/tmp}/b32-nb1.out" 2>&1 && grep -F -e ''--- PASS: TestTriageDecisionLabelControl'' "${TMPDIR:-/tmp}/b32-nb1.out" && go test ./cmd/deskclose/ -run ''^TestTriageDryRunWritesNothing$'' -v > "${TMPDIR:-/tmp}/b32-nb2.out" 2>&1 && grep -F -e ''--- PASS: TestTriageDryRunWritesNothing'' "${TMPDIR:-/tmp}/b32-nb2.out" && go test ./cmd/deskclose/ -run ''^TestTriageNotPlannedCloses$'' -v > "${TMPDIR:-/tmp}/b32-nb3.out" 2>&1 && grep -F -e ''--- PASS: TestTriageNotPlannedCloses'' "${TMPDIR:-/tmp}/b32-nb3.out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the needs-decision refusal, dry-run (writes nothing, no local line) and the not-planned lane (no record written) are unchanged
  - id: "9"
    class: ci
    run: statusgen --consumers --root .
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: (every routing above corroborated by the implementation diff)
  - id: "10"
    class: model
    tags: [dereference]
    run: R="$(tail -n 1 "$HOME/.config/assay/decision-records.jsonl")" && A="$(gh issue view "$(jq -r .issue <<<"$R")" -R "$(jq -r .repo <<<"$R")" --json createdAt --jq .createdAt)" && B="$(jq -r .opened_at <<<"$R")" && echo "issue created $A" && echo "record opened $B" && test -n "$A" && test "$A" = "$B" && echo equal
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^issue created [0-9]{4}-\S+$'}
      - {kind: stdout, op: regex, value: '(?m)^record opened [0-9]{4}-\S+$'}
      - {kind: lines, op: contains, value: equal}
    needs: [forge]
    text: |-
      What to look at: Read the issue's close comment with `gh issue view --comments`. Pass: it carries a `human-decision-v1` block whose `picked` matches the first line of the cited ruling comment.
      (on the desk host, after the first real human-decided close by the built tool)
      the two printed timestamps are equal; and the issue's close comment, read with `gh issue view --comments`, carries a `human-decision-v1` block whose `picked` matches the first line of the cited ruling comment
    unmatched:
      - The comparison in `look`.
      - It needs the desk host and one real human-decided close; elsewhere it is could not check.
---

# Brief 32 — Human decision record — options, recommended default, the pick and the latency

## Context
files:
- **add** `tools/desk/internal/deskkit/decisionrecord.go` (planned) + `tools/desk/internal/deskkit/decisionrecord_test.go` (planned) — `HumanDecisionRecord`, `ParseDecisionOptions`, `ParseRulingPick`, `ValidateDecisionRecord`, `AppendDecisionRecord`.
- **edit** `tools/desk/internal/deskkit/forge.go` — `Issue` gains `CreatedAt string` with the `json:",omitempty"` tag (omitempty keeps the forge golden corpus byte-identical); populate it in `forge_github.go` (`GetIssue`, `return &Issue{` at :545) and `forge_gitlab.go` (:622, :632).
- **edit** `tools/desk/cmd/deskclose/triage.go`, `tools/desk/cmd/deskclose/triage_test.go` and `tools/desk/cmd/deskclose/authority.go` (`ghComment` gains `CreatedAt`, filled at :195 from `deskkit.Comment.CreatedAt`).
- **edit** `tools/desk/cmd/deskinbox/format.go` — replace the inline Options parse (:277-345) with a call to `deskkit.ParseDecisionOptions`; rendered output unchanged.
- **add** `docs/streams/desk-supervision/human-decision-v1.md` (planned) — the schema, field table, closed sets, never-recorded list.
- **edit** `plugins/assay/skills/ask-decision/SKILL.md` — §Recording a ruling: one paragraph.
- **edit** `tools/desk/README.md` — deskclose section (around :3339).
- **add** `changelog/desk-supervision-32.md` (planned).

facts:
- The human-only close is `deskclose triage --disposition human-decided --decision <comment permalink>
  --tracker <ref>` (`tools/desk/cmd/deskclose/triage.go:13-55`). It refuses an item still labelled
  `needs-decision` (`refuseNeedsDecision`, :375) — the desk relabels to `human-decided` first — and
  authorizes only on the ruling comment ON that issue, author-verified as the roster's blessing
  authority (`humanDecidedAuthority`, :329; `verifyHumanAuthor`, `authority.go:229`).
- `applyTriage` (:175) order: read item → refuse PR → closed=no-op → authorize → compose comment →
  dry-run exit → post comment → close. The record is composed after authorize and before the comment.
- `fetchCommentKinded` (`authority.go:165`) already lists the issue's comments via
  `ListCommentsTyped`; `deskkit.Comment` carries `CreatedAt`, `Author`, `Body`, `Minimized`
  (`forge.go:552-560`). No new forge read is needed for comments; the issue's own creation time is
  the one missing field.
- Option format (ask-decision §The format): an `Options` heading, list lines lettered `A`–`D`
  (or `1`–`4`), at most four, the recommended one marked "recommended". The inbox walk RE-LETTERS
  so the recommended option becomes `A` (`assay-inbox.sh:697-711`, `deskinbox/format.go:299-339`),
  so a bare letter in a ruling can mean either the body's letter or the walk's.
- A ruling is a comment by the blessing authority whose first line names an offered letter
  ("B", "Option B — …") or ratifies ("ratified", "approved"); a ratification picks the letter in
  the newest roster-App relay before it (`Answer: <letter>`, ask-decision SKILL.md:168). Grammar
  reference: `assay-inbox.sh` `isruling`, :758-772.
- Decision issues filed by statusgen carry `<!-- needs-decision: <brief> -->` in the body
  (`statusgen/decisionissues.go:34-39`) — the brief join key when present.
- Local store: `deskDir()` = `~/.config/assay` (`deskkit/killswitch.go:65-73`); the audit log is
  `audit.jsonl` there (`deskkit/audit.go:88-93`). The record goes to `decision-records.jsonl`
  beside it.
- Join: this record cannot know `dispatch_ref` (as defined by desk-supervision/28); it joins by
  `repo` + `issue`, the `--tracker` ref (the brief/PR/issue carrying the work) and `brief` when the
  marker is present.
- single-point-of-failure: deskclose is the only writer — backed by two copies written by
  independent paths (the record embedded in the close comment on the forge, and the local JSONL
  line); either alone survives the other's loss. A decision closed by hand outside deskclose has no
  record (named in `consumers:`; not backed).

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Schema doc** `human-decision-v1.md`. One JSON object per ruled close, `schema:
   "human-decision-v1"`. Fields:
   - `repo`, `issue` (int), `tracker` (`owner/repo#N`), `brief` (from the needs-decision marker,
     else omitted);
   - `options` — list of `{id, text_sha256}`: `id` is the option's letter **as the anchor ask
     wrote it** (body or relay), `text_sha256` the digest of its cleaned text. Never the text.
   - `options_source` — closed set `body` | `relay` (which ask the options came from);
   - `recommended` — the id marked recommended, or `none` when no option carried the mark;
   - `picked` — an offered id, or one of the closed tokens `ambiguous` (the letter means a
     different option under the walk's re-lettering than under the source's) or `unparsed`
     (no letter resolvable); `picked_via` — `direct` | `ratified-relay`;
     `picked_is_recommended` (bool, false unless `picked` is an id equal to `recommended`);
   - `ruler` — the literal role string `driver`; never a login or account id;
   - `ruling_sha256` — digest of the ruling comment body;
   - `opened_at`, `asked_at`, `ruled_at`, `recorded_at` (RFC3339 UTC); `opened_to_ruled_s`,
     `asked_to_ruled_s` (int seconds, equal to the differences);
   - `tool_sha` (the build's source SHA, as the audit Entry carries).
   Add a "Never recorded" list: option text, ruling text, any comment body, any login or account
   id, any per-person aggregate. Add two rules to the schema doc:
   - **Visibility.** The forge copy lands on the close comment's own repo, whose visibility can
     differ from the `tracker` item's repo. `tracker` is already rendered in the close comment's
     source string (`deskclose/triage.go:273`) and the outbound check scans the whole comment body,
     so the block discloses nothing the comment did not already carry — the doc states that
     `tracker` is the only repo-bearing field, that it is exactly as visible as the close comment
     itself, and that the record holds no `dispatch_ref`, no option or ruling text and no login.
   - **Authenticity.** Any commenter can post a lookalike `human-decision-v1` block. A reader
     honours a block ONLY in the close comment authored by the closing role's own App identity
     (the roster-trusted App that ran `deskclose`), never in a comment by any other author, and
     prefers the local `decision-records.jsonl` line when both copies exist.
2. **deskkit.** In `decisionrecord.go`: `ParseDecisionOptions(body)` — the exact parse now inline
   in deskinbox (`section` + line regexes + recommended detection), returning source letters, the
   recommended index and cleaned texts; `ParseRulingPick(comments, anchorIdx, rulerComment)` —
   the first-line letter / ratify grammar above, resolving a ratification through the newest
   roster-trusted App comment (`deskkit.TrustedAuthorID`) carrying `Answer: <letter>`;
   `ValidateDecisionRecord` refusing: `ruler` ≠ `driver`, `picked` outside offered ids ∪
   {`ambiguous`, `unparsed`}, unknown `options_source`/`picked_via`, more than four options,
   latency fields that disagree with the timestamps or are negative, any field containing a
   newline; `AppendDecisionRecord` — one line to `decision-records.jsonl` under `deskDir()`
   (0600, O_APPEND).
3. **Forge.** Add `Issue.CreatedAt` and fill it on both backends.
4. **deskclose.** In `applyTriage`, for `--disposition human-decided` only, after `authorizeTriage`:
   compose the record from the fetched item (body, CreatedAt), the comment thread (anchor = newest
   roster-App comment that states options, else the body), and the verified ruling comment. A record
   that fails validation is NOT written; the close still proceeds and the audit line says
   `decision-record: invalid (<field>)`. Append a fenced hidden block
   `<!-- human-decision-v1 {…} -->` (the same JSON bytes) to the close comment, so the forge copy
   lands in the existing write; dry-run prints the record and writes nothing. After the close
   succeeds, append the local line; an append failure logs `decision-record: local-unwritten` to
   the audit log and stderr and does NOT fail the close (the forge copy holds it).
5. **deskinbox.** Switch `format.go` to `deskkit.ParseDecisionOptions`; `TestParityWalk` must stay green.
6. **Docs.** ask-decision §Recording a ruling: "close a ruled decision through `deskclose triage
   --disposition human-decided`, which writes the human-decision-v1 record; a hand close writes
   none." tools/desk/README.md deskclose section: the record and its two copies. Changelog fragment.

Must NOT collect (restate in the schema doc): option or ruling text; any login/id (the ruler is the
role `driver`); per-person aggregates — analysis groups by decision class, brief or stream, and the
records are never a target for ranking the driver, the desk or any agent. No model names appear in
this record at all.

## Verify (executable — no prose-only DoD items)

Pre-mortem → detection map:

| Failure mode | Caught by |
|---|---|
| Record names the walk's re-lettered letter as if it were the body's, so default-acceptance is wrong | row 3 (`ambiguous` case) |
| A login or option text leaks into a public close comment | row 5; row 4 refuses a login-shaped `ruler` |
| The record write blocks or breaks the close | row 6 |
| Lifting the Options parse changes what the inbox shows | row 7 |
| Not-planned or dry-run starts writing records | row 8 |
| Latency computed from the wrong timestamp (e.g. close time, not issue creation) | row 2 (fixture T1−T0) + row 10 (dereferenced against the forge) |
| A ratification picks from an untrusted relay | row 3 (untrusted relay → `unparsed`) |
| Desks keep closing decision issues by hand, so no records exist | review-only: row 10 proves one real record; adoption of the lane is the ask-decision text (Task 6) |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

Verification-Attestation: medici-finance/assay#2630 run=1cbfe8ed8d685c7dcbba86b6f5fcdb46dbc587f8a9d22c7e18db193e2abceb70 source=3a5634225b4c3b0ca6c52fc88822762f2eab7b32 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=any

### Non-implementer verifier run — 2026-10-11 claude-opus-5-5 (verify-desk dispatch), offline — **VERIFY: BLOCKED** — 9/10: rows 1-9 pass by hand on merged main 3a5634225b4c; row 10 could-not-check (its precondition, a real human-decided close by a build carrying this change, has not happened); the human call on the risk-files-crossread NOTICE is pending

Pin: `medici-finance/assay` main `3a5634225b4c3b0ca6c52fc88822762f2eab7b32`. Implementing commit `5655447fe` (PR #2426, merged 2026-10-11); no file under the implementation scope (deskclose, deskinbox, the deskkit decision record) changed between it and the pin. Frontmatter: `gate: model`, risk `{regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. `KUBECONFIG=/dev/null`; no row contacted a cluster. The pre-work `deskdispatch --check-verifier` admission returned rc=0 at this source, with the binding on the Verification-Attestation line above (brief sha256 2a877959 matches the binding).

**Witness table caveat.** The `statusgen verifyrun` table above ran on a darwin host. Rows 1-9 are check:ci and came back could-not-run, because the network-off sandbox needs `unshare --net`, which darwin does not have. Row 10's witness `pass exit=0` is vacuous: the row's last command is `jq` on an empty string, and that exits 0 even when the record store is absent. On this host the store is absent (`tail` reported no such file, and `gh issue view` refused the empty issue argument before any request). The per-row results below come from running each command directly at the pin. Go rows ran with `GOFLAGS=-count=1` (no cached results) and with TMPDIR set to a scratch directory outside the home.


**Mutation sweep.** The commit's own spec (cmd/deskclose/decisionrecord-mutations.json) was run with `go run ./cmd/muhar -j 0 -spec cmd/deskclose/decisionrecord-mutations.json` on an isolated tracked copy of tools/desk and forgeread at the pin. Result: harness healthy, baseline GREEN, positive control CAUGHT, 16 caught, 0 NOT CAUGHT, 0 could-not-mutate. Every hand mutation in rows 4 and 5 was applied to that copy only and reverted. The home was never mutated.

**Risk-bearing value enumeration** (scope: the deskkit decision record, the deskclose human-decided lane, and the deskinbox Options call site in 5655447fe). The trigger FIRES: the diff touches tools/desk/internal/deskkit/, which is a security-path trigger for this repo (`statusgen --lint` NOTICE risk-files-crossread on this brief). It does so although all four risk answers are no and nothing is irreversible. The enumeration:
- `maxDecisionOptions = 4` @ tools/desk/internal/deskkit/decisionrecord.go:49
- `DecisionRuler = "driver"` @ tools/desk/internal/deskkit/decisionrecord.go:35
- `decOptionIDRe = ^[A-D1-4]$` @ tools/desk/internal/deskkit/decisionrecord.go:677; `decSHA256Re = ^[0-9a-f]{64}$` @ :678
- `decBriefIDRe = ^[a-z0-9][a-z0-9-]{0,63}/[0-9]{1,4}$` @ tools/desk/internal/deskkit/decisionrecord.go:257
- local store mode `0o600` with O_APPEND @ tools/desk/internal/deskkit/decisionrecord.go:827 and :840

Ranking: every entry is a local analytics-record constant that an edit and a redeploy can undo. The top two are the ones a reader keys on.
- `RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill's format offers at most four options, and the id grammar A-D / 1-4 at :677 admits exactly four, so a fifth id could not be expressed anyway.`
- `RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the brief's must-not-collect contract makes the ruler a role and never a login. The compose path never receives the ruling author (the deskclose caller passes only the id, body and creation time), and row 5's mutation (b) shows that a login reaching the field is caught.`
- `RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:827 — this is the same owner-only mode the desk audit log beside it uses (tools/desk/internal/deskkit/audit.go:341), and the append re-applies it at :840, so a pre-existing wider file is narrowed.`

**Notes.**
- Row 1's single failure depends on the environment, not on this brief. TestSkillRepoListScannerFailsOnAPositiveControl judges a false positive by a substring test on the full temp path, so it reddens whenever TMPDIR contains verify-desk. The git-config-isolated rerun reproduced the failure, and the default-TMPDIR rerun cleared it.
- `statusgen --lint` reports NOTICE risk-files-crossread on this brief. It answers all four risk questions no, yet it declares a path under the tools/desk/internal/deskkit/ security trigger. The gate derivation (gate: model) is correct for those answers. Whether the answers are right is a reviewer's question. The record carries no login and no text, and row 5 shows that, but its forge copy is posted into close comments.
- Row 10's command cannot tell an absent store from a match, because its exit status is the trailing jq's. As written, an execution witness records pass even when the precondition is unmet.

**VERIFY: BLOCKED** — 9/10. Rows 1-9 pass by direct run at 3a5634225b4c (row 1 under the host default TMPDIR; row 9 on the implementing diff). Row 10 is could-not-check, never a pass. It is owed after the first real human-decided close by a release that carries 5655447fe. The witness's row 10 `pass exit=0` is vacuous, because the trailing jq accepts empty input. The risk-files-crossread NOTICE (the diff touches the security path tools/desk/internal/deskkit/ while all four risk answers are no) needs a human ruling on the risk answers before any sign-off. A model cannot sign this item off.

### Non-implementer verifier re-run — 2026-10-15 claude-opus-5-5 (verify-desk dispatch), offline — **VERIFY: BLOCKED** — 9/10: rows 1-9 pass on merged main 8efe5579d925; row 10's precondition is now met on the desk host, but its forge dereference is outside this run's offline envelope

Pin: `medici-finance/assay` main `8efe5579d9253813835db650d45180eea76cf33e`. Run window 2026-10-15 04:11Z to 04:22Z (UTC). Delivering change: PR #2426, merged as commit 5655447fe24e (parent f68adb19ca4e). Between that commit and the pin, no file in the record's scope changed (the deskkit decision record and its test, the deskclose package, the deskinbox Options call site and its parity test, the schema doc). Four files the brief routes did change after the merge: forge.go, forge_github.go and forge_gitlab.go gained a pull-request UpdatedAt field and a counting transport, and assay-inbox.sh gained an ASSAY_CONFIG_ECHO setting on its deskboard reader. None of those changes touches Issue.CreatedAt or the Options parse. Frontmatter: `gate: model`, risk `{regulatory: no, customer: no, irreversible: no, sensitive-data: no}`. The pre-work `deskdispatch --check-verifier` admission returned rc=0 at this source, with the binding on the Verification-Attestation line below.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 2's fixture latency is T1-T0, from 2026-10-01T09:00:00Z to 2026-10-03T10:30:15Z, which is 2 days 1 h 30 min 15 s = 178215 s. Row 9 corroborates every fixed-here route on the implementing diff. In row 10 the record's opened_at must equal the forge issue's createdAt, and the block's picked must match the ruling's first line.

Environment. KUBECONFIG=/dev/null, GOPROXY=off, GOTOOLCHAIN=local and GOFLAGS=-mod=readonly. HOME, TMPDIR, GOCACHE and GOPATH all pointed to a fresh scratch directory outside the home. That scratch path does not contain the substring that tripped the unrelated positive-control scanner test in the earlier run. The cold GOCACHE meant every result was compiled and run fresh. statusgen v1.0.42 ran with no forge token. After the runs, the home's git status, including ignored files, was empty.


**Observation for the desk (not a row result).** All 4 real records on the desk host have picked = unparsed and recommended = none. Three of them have 0 options, and one has 3 options. So the records exist, but none of them yet measures how often the default is taken. Row 10's picked-matches-ruling check is where this gets confirmed or refuted against the forge.

**Risk-bearing value enumeration.** Scope: the implementing diff 5655447fe24e against f68adb19ca4e, covering the deskkit decision record, the deskclose human-decided lane, the forge CreatedAt fill and the deskinbox call site. The trigger FIRES because the diff touches tools/desk/internal/deskkit/, a security-path trigger for this repo; `statusgen --lint` reports NOTICE risk-files-crossread on this brief. All four risk answers are no and nothing is irreversible. Enumerated literals, at the pin:
- maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49
- DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35
- DecisionRecordSchema = "human-decision-v1" @ tools/desk/internal/deskkit/decisionrecord.go:34
- decisionRecordsFile = "decision-records.jsonl" @ tools/desk/internal/deskkit/decisionrecord.go:48
- decOptionIDRe = ^[A-D1-4]$ @ tools/desk/internal/deskkit/decisionrecord.go:677; decSHA256Re = ^[0-9a-f]{64}$ @ :678
- decBriefIDRe = ^[a-z0-9][a-z0-9-]{0,63}/[0-9]{1,4}$ @ tools/desk/internal/deskkit/decisionrecord.go:257
- local store file mode 0o600 with O_APPEND @ tools/desk/internal/deskkit/decisionrecord.go:827 (re-applied at :840); directory mode 0o700 @ :820
- closed-set tokens none / ambiguous / unparsed / body / relay / direct / ratified-relay @ tools/desk/internal/deskkit/decisionrecord.go:36-42

Ranking: every entry is a constant of a local analytics record, and an edit plus a redeploy undoes any of them. None moves funds, publishes or deletes. The top three are the ones a reader or a privacy property keys on.

**VERIFY: BLOCKED** — 9/10. Rows 1-9 pass by direct run at 8efe5579d925 (row 9 on the implementing diff). Row 10 is could-not-check, never a pass. Its precondition is now met, but the forge dereference (issue createdAt and the close comment's block) needs a forge read outside this offline run. The risk-files-crossread NOTICE remains for the human to rule on.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:137), the bash parity oracle keeps the first four (plugins/assay/scripts/assay-inbox.sh:699, .[0:4]), and the id grammar ^[A-D1-4]$ at :677 can express only four ids.
RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the brief's must-not-collect contract makes the ruler a role, never a login. Row 4's ruler_is_a_login refusal and row 5's login scan both hold the field to it, and all 4 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:827 — owner-only, the same mode as the audit log beside it (tools/desk/internal/deskkit/audit.go:341). The append re-applies it at :840, so a pre-existing wider file is narrowed.
Verification-Attestation: medici-finance/assay#3007 run=85bff982bc57515a6952c009fd25e95907592402d486b1835aa61c3481fe530e source=8efe5579d9253813835db650d45180eea76cf33e brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=any


### Non-implementer verifier re-run — 2026-10-21 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the assay-verify:go1.27-py container — **VERIFY: FAIL** — 9/10: rows 1-9 pass on merged main 88ff45841dd7; row 10's timestamp half passes, but its picked half does not match the cited ruling

Pin: `medici-finance/assay` main `88ff45841dd7410e580b90f27d8ae7a32c26441d`. Run window 2026-10-21 20:46Z to 21:10Z (UTC). Delivering change: PR #2426, merged as commit 5655447fe24e (parent f68adb19ca4e). The record scope has changed since then (checked read-only between 5655447fe24e and the pin: decisionrecord.go changed in two later commits, deskclose in one, and deskinbox in nine; the edit_state field was already present at the delivering commit), so every row ran at the pin, not at the delivering commit. Frontmatter: `gate: model`, risk `{regulatory: no, customer: no, irreversible: no, sensitive-data: no}`.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 2's fixture latency T1-T0 runs from 2026-10-01T09:00:00Z to 2026-10-03T10:30:15Z, which is 2 d 1 h 30 min 15 s = 178215 s. Row 9 corroborates every fixed-here route on the implementing diff. In row 10, the latest record's opened_at equals the forge issue's createdAt, and the close comment's block has a picked that names the letter on the ruling comment's first line.

Environment. Rows 1-9 ran in the assay-verify:go1.27-py container (go1.27.2 linux/arm64) with --network none. They ran as uid 501, which has its own passwd entry, never as root. GOPROXY=off, GOFLAGS=-mod=readonly and GOTOOLCHAIN=local were set. The module cache was pre-fetched outside the container and mounted read-only, and the source tree was mounted read-only. A probe inside the container could not resolve the module proxy host, which confirms that the network was off. KUBECONFIG=/dev/null. For row 9, statusgen was built from the pin's own statusgen module inside the same container. Row 10 is gate:model +dereference, and it ran on the desk host with read-only forge reads under the verifier App token.


**Row 10 detail.** The mismatch comes from the specified grammar, not from a slip in the record writer. The schema doc says "a letter that no lettering offers" is unparsed, and the bash parity oracle has the same option-line pattern, so the walk shows no options for this issue either. The row's Expect still asks for a pick that matches the ruling, and on real data it does not. All 5 records on the desk host read picked unparsed, so the record does not yet measure how often the recommended default is taken, which is the purpose the brief gives it. One other record was spot-checked. Its opened_at also equals the forge createdAt. It has 3 options, and its unparsed is right under the grammar: the ratification names no letter, and the relay it resolves through carries no "Answer:" line.

**Risk-bearing value enumeration.** Scope: the deskkit decision record at the pin, the deskclose human-decided lane, and the deskinbox Options call site. The trigger FIRES because the diff touches tools/desk/internal/deskkit/, a security-path trigger for this repo. It fires even though all four risk answers are no.
- DecisionRecordSchema = "human-decision-v1" @ tools/desk/internal/deskkit/decisionrecord.go:34
- DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35
- decisionRecordsFile = "decision-records.jsonl" @ tools/desk/internal/deskkit/decisionrecord.go:48
- maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49
- decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93
- rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312
- decBriefIDRe = ^[a-z0-9][a-z0-9-]{0,63}/[0-9]{1,4}$ @ tools/desk/internal/deskkit/decisionrecord.go:325
- decOptionIDRe = ^[A-D1-4]$ @ tools/desk/internal/deskkit/decisionrecord.go:745; decSHA256Re = ^[0-9a-f]{64}$ @ :746
- local store directory mode 0o700 @ tools/desk/internal/deskkit/decisionrecord.go:888; file mode 0o600 with O_APPEND @ :895, re-applied at :908

Ranking: each entry is a constant of a local analytics record. An edit and a redeploy undoes any of them, and none moves funds, publishes or deletes. The ruler role and the store mode guard a privacy property. The option-line grammar decides whether the record measures anything at all, and row 10 observed it missing a real ask.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the brief's must-not-collect contract makes the ruler a role, never a login. Row 4's ruler_is_a_login refusal and row 5's login scan hold the field to it, and all 5 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, the same mode as the audit log beside it (tools/desk/internal/deskkit/audit.go:344). The append re-applies it at :908, so a pre-existing wider file is narrowed.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), the bash parity oracle keeps the first four (plugins/assay/scripts/assay-inbox.sh:734), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93 — it is held byte-for-byte to the bash oracle (plugins/assay/scripts/assay-inbox.sh:732), but the ask-decision format says only "lettered", so no spec fixes the label shape. A real ask labelled "(a)" falls outside it (row 10). Whether the grammar or the ask format should change is a contract decision for the owners. Question filed: #4175

**VERIFY: FAIL** — 9/10. Rows 1-9 pass by direct run at 88ff45841dd7, network-off in the container (row 9 on the implementing diff). Row 10 fails on its picked half: the latest real record reads picked unparsed for a ruling that names option A, because the ask's "(a)"-style labels are outside the option-line grammar. Its timestamp half passes. (blocker: #4176)
Verification-Attestation: medici-finance/assay#3976 run=dacf8eb8a5c52e2dcb0be18e43ec03b6c5edecb8fcfe05d04d20aa816d3fac76 source=88ff45841dd7410e580b90f27d8ae7a32c26441d brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier re-run — 2026-10-27 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.63 container under an admission bracket — **VERIFY: FAIL** — row 10's picked half still does not match the cited ruling; rows 1 and 7 fail in the container for environmental reasons

Pin: `medici-finance/assay` main `dda6c8c67d3bbdb185c16428609e6e11678ca63a`. Run window 2026-10-27 from 21:33Z (bracket opened) to landing; the bracketed container rows ran 21:34Z to 21:43Z (UTC). Delivering change: PR #2426, merged as commit 5655447fe24e (parent f68adb19ca4e). The record scope changed in only two commits since the 2026-10-21 run's pin 88ff45841dd7 (772dc995b and 6e8c80f9c, both test telemetry). The option-line grammar and the constants enumerated below are unchanged.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Environment. Rows 1-9 ran through `statusgen verifyrun --sandbox=container-netns` inside the pinned image `ghcr.io/medici-finance/verify-runner:v1.0.63@sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8` (linux/amd64, go1.27.2, git 2.56.0, statusgen v1.0.63). The container had --network none (interfaces lo and tunl0 only), a read-only root filesystem, every capability dropped and no-new-privileges. It ran as uid 501 with no passwd entry. /tmp was a private tmpfs, and the source tree and module cache were mounted read-only. GOPROXY was a local file cache then off, with GOFLAGS=-mod=readonly and GOTOOLCHAIN=local. The source was a scratch clone detached at the pin, identical to the verifier home apart from .git. The admission receipt was opened on the host before the rows and closed with a fresh check-verifier after them. The bracket digest check reported verdict=match. No row was run twice inside the bracket. One `go list -deps -test` pass ran before the bracket opened to warm the build cache; it ran no row.

Container witness, verbatim:

Tree-Digest: sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935
Container-Image: sha256:3a3cb3913f1311f1a9bf13ddd53c4f27361566f74ac90c89f78991e5452644b8
Verification-Attestation: medici-finance/assay#4662 run=67b4937d906155868d159192d379bb10ff7cb17a8c883f693499b6116458af12 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=67b4937d906155868d159192d379bb10ff7cb17a8c883f693499b6116458af12 source=dda6c8c67d3bbdb185c16428609e6e11678ca63a tree=sha256:6233608935c6a667c94aaddf91837c61157fad94c5c563033fa49bcd4cc07935 witness=sha256:7a38f85947ac9200f5b055b97207525da32a3fd62b8fc0bd04b9e16dc3a62996 opened=2026-10-27T21:33:50Z closed=2026-10-27T21:43:51Z before=receipt after=check-verifier

Row 10 was not selected: its command reads the forge with `gh`, and a row must not carry a forge credential, so `statusgen verifyrun` cannot witness it. It is could-not-run in this run. The 2026-10-11 witness for row 10 (`pass exit=0`) is vacuous, as that entry already says, because the trailing jq accepts empty input.

**Rows 1 and 7 diagnosis** (supplemental, same image and flags, outside the bracket, no acceptance credit). Both failures come from the runner image, not from this brief's code.
- Row 7: `TestParityWalk` SKIPs with `format_parity_test.go:218: could-not-check: \`jq\` not found on PATH — the oracle's own hard dependency; cannot run the parity check`. The row's grep finds no `--- PASS` line, so it exits 1. The image has no `jq` (`command -v jq` prints nothing). The 2026-10-21 run, in a container that had jq, passed this row with 18 subtests.
- Row 1: `cmd/deskclose` and `cmd/deskinbox` print ok. `internal/deskkit` fails for two reasons. First, `TestReviewCallerFlow` and `TestReviewCallerRollback` fail with `pr-monitor: jq not found`. Second, `TestOverrideIdentityResolvesRosterLogin` panics with a nil pointer dereference at `scanoverride_identity_test.go:105`, because uid 501 has no passwd entry, so `user.Current()` errors and the skip message reads a nil user (already open as #4329). Neither test is in this brief's scope. A brief-scope run in the same container, `go test ./internal/deskkit/ -count=1 -run 'Decision|Ruling|ParseRulingPick|ValidateDecisionRecord' -v`, exits 0 with 48 tests passing.

The missing jq is an image defect of the same class as #4318. A new bug for it could not be filed in this pass because the filing budget was spent. The draft is held for the desk.

**Row 9 detail** (supplemental, no acceptance credit). At the pin the row prints "no brief files in the diff ... nothing to corroborate", which says nothing about the routes. A host run on the delivering diff (`statusgen --consumers --brief desk-supervision/32 --base f68adb19ca4e --delivery 5655447fe24e`) exits 0 with 7 corroborated, 0 disproved and 4 unchecked.

**Row 10 observation** (read-only forge reads outside verifyrun, no acceptance credit). The latest line in the desk host's local decision-records store is the record for #4452. Timestamp half: its opened_at, 2026-10-25T20:53:44Z, equals the forge createdAt. That half passes. The close comment carries a `human-decision-v1` block that is byte-identical to the local line. Picked half: the record reads `options: []`, `recommended: none`, `picked: unparsed`, `picked_via: direct`. The ruling comment's whole body is `A`, and its sha256 equals the record's ruling_sha256, so the ruling picks A. The ask's options are bold paragraphs that start `**A (recommended): …**` and `**B: …**`. decOptionLineRe admits only `A.` or `A)` followed by whitespace, so it parses no options and the pick is unparsed. That half fails, in the same class as the "(a)"-label miss of 2026-10-21 (blocker #4176, which now has this observation attached). The store holds 21 records: 20 read picked unparsed and 1 reads ambiguous, none records an offered id, and 18 parsed zero options. So the record still does not measure default acceptance, which is the purpose the brief gives it.

**Risk-bearing value enumeration.** Scope: the deskkit decision record at the pin, the deskclose human-decided lane, and the deskinbox Options call site. The trigger FIRES because the diff touches tools/desk/internal/deskkit/, a security-path trigger for this repo. It fires even though all four risk answers are no. No Verify row carries a risk-bearing tag, so no fail-first witness is owed.
- DecisionRecordSchema = "human-decision-v1" @ tools/desk/internal/deskkit/decisionrecord.go:34
- DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35
- decisionRecordsFile = "decision-records.jsonl" @ tools/desk/internal/deskkit/decisionrecord.go:48
- maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49
- decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93
- rulingLetterRe @ tools/desk/internal/deskkit/decisionrecord.go:312
- decBriefIDRe @ tools/desk/internal/deskkit/decisionrecord.go:325
- decOptionIDRe = ^[A-D1-4]$ @ tools/desk/internal/deskkit/decisionrecord.go:745; decSHA256Re @ :746
- local store directory mode 0o700 @ tools/desk/internal/deskkit/decisionrecord.go:888; file mode 0o600 with O_APPEND @ :895, re-applied at :908

Ranking: each entry is a constant of a local analytics record. An edit and a redeploy undoes any of them, and none moves funds, publishes or deletes. The ruler role and the store mode guard a privacy property. The option-line grammar decides whether the record measures anything at all, and row 10 observed it missing a second real label shape.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the brief's must-not-collect contract makes the ruler a role, never a login. Row 4's ruler_is_a_login refusal and row 5's login scan hold the field to it, and all 21 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, the same mode as the audit log beside it (tools/desk/internal/deskkit/audit.go:344). The append re-applies it at :908, so a pre-existing wider file is narrowed.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), the bash parity oracle keeps the first four (plugins/assay/scripts/assay-inbox.sh:734), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93 — it is held byte-for-byte to the bash oracle (plugins/assay/scripts/assay-inbox.sh:732), but the ask-decision format says only "lettered", so no spec fixes the label shape. Real asks labelled "(a)" and "**A (recommended):**" fall outside it (row 10). Whether the grammar or the ask format should change is a contract decision for the owners. Question filed: #4175

**VERIFY: FAIL** — 7/10 witnessed in the container: rows 2-6, 8 and 9 pass at dda6c8c67d3b. Row 10 fails on its picked half (observed read-only; the record for a ruling of A reads picked unparsed because the ask's `**A (recommended):**` labels are outside the option-line grammar), and its timestamp half passes. Rows 1 and 7 fail in the container only because the runner image lacks jq and the container uid lacks a passwd entry (#4329). The brief-scope tests pass. (blocker: #4176)
### Non-implementer verifier re-run — 2026-10-29 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.65 container under an admission bracket — **VERIFY: FAIL** — row 10's picked half still does not match the cited ruling; rows 1 and 7 fail in the container because the image's jq is too old for the parity oracle

Pin: `medici-finance/assay` main `711d8740e8caf8aa561113ec54c97fc06c021784`. Run window 2026-10-29 from 20:23Z (admission) to landing. The bracket opened at 20:37:06Z and closed at 20:53:52Z (UTC). Delivering change: PR #2426, merged as commit 5655447fe24e (parent f68adb19ca4e). Since the 2026-10-27 run's pin dda6c8c67d3b, the record scope changed in only two commits, bf59d30bd and d3a464391. Each touches one line of tools/desk/cmd/deskinbox/flow.go. The option-line grammar, the ruling grammar and the constants enumerated below are unchanged. The runner image did change: it now ships jq (Debian 1.6-2.1+deb12u3) and a passwd entry is supplied for the container uid.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Environment. Rows 1-9 ran through `statusgen verifyrun --sandbox=container-netns` inside the pinned image `ghcr.io/medici-finance/verify-runner:v1.0.65@sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f` (linux/amd64, go1.27.3, statusgen v1.0.65, jq 1.6). The container had --network none, a read-only root filesystem, every capability dropped and no-new-privileges. It ran as uid 501, with a passwd entry for that uid mounted read-only (so the #4329 nil-user path is not reached). /tmp was a private tmpfs. The source tree and module cache were mounted read-only. GOPROXY was off, with GOFLAGS=-mod=readonly, GOTOOLCHAIN=local and KUBECONFIG=/dev/null. The source was a scratch clone detached at the pin, identical to the verifier home apart from .git. The admission receipt was opened on the host before the rows and closed with a fresh check-verifier after them. The bracket digest check reported verdict=match. No row was run twice inside the bracket. One `go test -c` pass ran before the bracket opened to warm the build cache; it ran no row.

Container witness, verbatim:

Tree-Digest: sha256:6becf45565b3507f2a6d7a9bace7779b5382ebc55eaf8ac5e6e9ad08f2a4ef9c
Container-Image: sha256:1af55e60c9222ad09dab8376b629725135c54912bb3583c13591833db90f2d8f
Verification-Attestation: medici-finance/assay#4878 run=ccf51dd68e361bbf114645b01e1304cab73182308dd81d5e3cb0e21529db43ce source=711d8740e8caf8aa561113ec54c97fc06c021784 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=ccf51dd68e361bbf114645b01e1304cab73182308dd81d5e3cb0e21529db43ce source=711d8740e8caf8aa561113ec54c97fc06c021784 tree=sha256:6becf45565b3507f2a6d7a9bace7779b5382ebc55eaf8ac5e6e9ad08f2a4ef9c witness=sha256:5aaaeab02bd9172f0ddb06d4f29ac9f67f455a070000aebc837dc76fefc52fb3 opened=2026-10-29T20:37:06Z closed=2026-10-29T20:53:52Z before=receipt after=check-verifier

Row 10 was not selected: its command reads the forge with `gh`, and a row must not carry a forge credential, so `statusgen verifyrun` cannot witness it. It is could-not-run inside the bracket.

**Rows 1 and 7 diagnosis** (supplemental, same image and flags, outside the bracket, no acceptance credit). Both failures trace to the runner image, not to this brief's code.
- Row 7: every `TestParityWalk` subtest fails with `jq failed: exit status 3` and `jq: error: scan/2 is not defined`. The image's jq is 1.6 (`jq --version` prints `jq-1.6`; the Dockerfile pins `jq=1.6-2.1+deb12u3`). The bash parity oracle calls the two-argument `scan(recmark; "i")` at plugins/assay/scripts/assay-inbox.sh:742, and that form needs jq 1.7 or later. So the oracle cannot compile in this image, and the row's grep finds no `--- PASS` line. A supplemental host run of the row's test at the pin with jq 1.8.2 exits 0 with all 18 subtests passing, as the 2026-10-21 container run did.
- Row 1: in a supplemental re-run, `cmd/deskclose` prints ok and `cmd/deskinbox` fails only in the two jq parity tests, `TestParityWalk` and `TestParityHTMLLoginShapes`. Both run the oracle's jq programs; the first fails on the scan/2 compile error above, and the second was not separately diagnosed. `internal/deskkit` hit the 10-minute per-package test timeout under amd64 emulation, with other verifier containers running beside it (the class of the closed #4323). This run does not establish that the bracketed row-1 run failed in deskkit for the same reason; its witnessed exit is 1 either way.

The jq-version gap is a new image defect. The previous image lacked jq entirely; this one ships a jq too old for the oracle. No open issue covers it, and this pass did not file one. The draft is held for the desk.

**Row 10 observation** (read-only forge reads outside verifyrun, no acceptance credit). The row's command ran on the desk host at 2026-10-29T20:31Z and exited 0. The latest line in the host's local decision-records store (22 records) is the record for #4800. Timestamp half: the command printed `2026-10-28T21:33:48Z` for both the forge createdAt and the record's opened_at. That half passes. The close comment, authored by the closing role's App, carries a `human-decision-v1` block that is byte-identical to the local line. Picked half: the record reads `options: []`, `options_source: body`, `recommended: none`, `picked: unparsed`, `picked_via: direct`. The cited ruling comment, from the driver's own login, reads `graph-execution/31: 1 — use corroborated provenance`, and its sha256 equals the record's ruling_sha256. So the ruling picks option 1. That half fails, for two reasons:
- The ask lists its options under a plain `Options:` line rather than a markdown heading, so decOptionsHeadingRe (tools/desk/internal/deskkit/decisionrecord.go:90) finds no options section. The option lines themselves (`1. **Use …`, `2. **Keep …`) would match decOptionLineRe.
- The ask's own reply instruction asks for `<board id>: <option>`. rulingLetterRe (decisionrecord.go:312) is anchored at the start of the line, so a ruling that leads with the board id never resolves to an option.

This is the class of blocker #4176 with a new ask shape, which this time comes from the decision-issue filer's format. Across the store, 21 of 22 records read picked unparsed and 1 reads ambiguous; 19 parsed zero options; all 22 carry ruler driver. The record still does not measure default acceptance, which is the purpose the brief gives it.

**Risk-bearing value enumeration.** Scope: the deskkit decision record at the pin, the deskclose human-decided lane, and the deskinbox Options call site. The trigger FIRES because the diff touches tools/desk/internal/deskkit/, a security-path trigger for this repo. It fires even though all four risk answers are no. No Verify row carries a risk-bearing tag, so no fail-first witness is owed.
- DecisionRecordSchema = "human-decision-v1" @ tools/desk/internal/deskkit/decisionrecord.go:34
- DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35
- decisionRecordsFile = "decision-records.jsonl" @ tools/desk/internal/deskkit/decisionrecord.go:48
- maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49
- decOptionsHeadingRe = (?i)^[ \t]*#{1,6}[ \t]*Options?\b @ tools/desk/internal/deskkit/decisionrecord.go:90
- decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93
- rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312
- decBriefIDRe @ tools/desk/internal/deskkit/decisionrecord.go:325
- decOptionIDRe = ^[A-D1-4]$ @ tools/desk/internal/deskkit/decisionrecord.go:745; decSHA256Re @ :746
- local store directory mode 0o700 @ tools/desk/internal/deskkit/decisionrecord.go:888; file mode 0o600 with O_APPEND @ :895, re-applied at :908

Ranking: each entry is a constant of a local analytics record. An edit and a redeploy undoes any of them, and none moves funds, publishes or deletes. The ruler role and the store mode guard a privacy property. The heading, option-line and ruling grammars decide whether the record measures anything at all, and row 10 observed them missing a third real ask shape.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the brief's must-not-collect contract makes the ruler a role, never a login. Row 4's ruler_is_a_login refusal and row 5's login scan hold the field to it, and all 22 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, the same mode as the audit log beside it (tools/desk/internal/deskkit/audit.go:344). The append re-applies it at :908, so a pre-existing wider file is narrowed.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), the bash parity oracle keeps the first four (plugins/assay/scripts/assay-inbox.sh:734), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — both are held byte-for-byte to the bash oracle (plugins/assay/scripts/assay-inbox.sh:728-736), but the ask-decision format says only "lettered", so no spec fixes the label or heading shape. Real asks labelled "(a)", "**A (recommended):**", and a plain "Options:" line fall outside them (row 10). Whether the grammar or the ask format should change is a contract decision for the owners. Question filed: #4175
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — it is anchored at the start of the ruling, while the decision-issue reply format asks for a board-id prefix (`<board id>: <option>`). No spec reconciles the two. The same contract question applies: #4175

Verification-Attestation: medici-finance/assay#4878 run=ccf51dd68e361bbf114645b01e1304cab73182308dd81d5e3cb0e21529db43ce source=711d8740e8caf8aa561113ec54c97fc06c021784 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

**VERIFY: FAIL** — 7/10 witnessed in the container: rows 2-6, 8 and 9 pass at 711d8740e8ca. Row 10 fails on its picked half (observed read-only; the record for a ruling of option 1 reads picked unparsed because the ask's plain "Options:" label is outside the heading grammar and the ruling's board-id prefix is outside the ruling grammar), and its timestamp half passes. Rows 1 and 7 fail in the container because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses; row 7's test passes on a jq 1.8 host. (blocker: #4176)
### Non-implementer verifier re-run — 2026-10-30 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.66 container (native arm64) under an admission bracket — **VERIFY: FAIL** — row 10's picked half still does not match the cited ruling; rows 1 and 7 still fail in the container because the image's jq is too old for the parity oracle

Pin: `medici-finance/assay` main `40925e8233c8a63d70682e77ca333e665f1f955e`. Run window 2026-10-30 from 02:03Z (dispatch) to the hand-back. The bracket opened at 02:06:17Z and closed at 02:09:43Z (UTC). Delivering change: PR #2426, merged as commit 5655447fe24e (parent f68adb19ca4e). Since the 2026-10-29 run's pin 711d8740e8ca, nothing in the record scope changed: the diff over tools/desk/internal/deskkit/decisionrecord.go, tools/desk/cmd/deskclose, tools/desk/cmd/deskinbox and plugins/assay/scripts/assay-inbox.sh is empty. The one forge.go change in that span (acd74fbf2) adds a review-queue visibility field and does not touch Issue.CreatedAt. The runner image did change: v1.0.66 is multi-arch, so the rows ran on its native linux/arm64 manifest rather than under amd64 emulation. Its jq is unchanged (images/verify-runner/Dockerfile:85 pins `jq=1.6-2.1+deb12u3`).

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Environment. Rows 1-9 ran through `statusgen verifyrun --sandbox=container-netns --rows 1,2,3,4,5,6,7,8,9` inside the pinned image `ghcr.io/medici-finance/verify-runner:v1.0.66@sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4` (the linux/arm64 manifest of index sha256:29494cbeca30; go1.27.3, statusgen v1.0.66, jq 1.6, git 2.56.0). The container had --network none, a read-only root filesystem, every capability dropped and no-new-privileges. It ran as uid 501 with a passwd entry for that uid mounted read-only. /tmp was a private tmpfs. The verifier home was mounted read-only at its own path, and its git directory was mounted read-only beside it, so no clone stood in for the home. The module cache was mounted read-only. GOPROXY was off, with GOFLAGS=-mod=readonly, GOTOOLCHAIN=local and KUBECONFIG=/dev/null, and no forge token was in the environment. The admission receipt was opened on the host before the rows and closed with a fresh check-verifier after them. The bracket digest check reported verdict=match. No row was run twice inside the bracket. One `go test -c` pass ran before the bracket opened to warm the build cache; it ran no row.

Container witness, verbatim:

Tree-Digest: sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465
Container-Image: sha256:097db7d3e20415bc7a2c524250e2ad89158ed93a31a7d8cd861e6cd38fc3b3b4
Verification-Attestation: medici-finance/assay#4953 run=6424d2da4a0aec0be8955053183808c97b187c5c44a958393c4eab9adf93bb18 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6424d2da4a0aec0be8955053183808c97b187c5c44a958393c4eab9adf93bb18 source=40925e8233c8a63d70682e77ca333e665f1f955e tree=sha256:a661369244ed8355ed5de43fd37a5f06b998c2d984bad8d9609bf6f80f234465 witness=sha256:7b0223f0f207685238baca30d3ae1b89e0bb358d7d9180f0194dc7a606871266 opened=2026-10-30T02:06:17Z closed=2026-10-30T02:09:43Z before=receipt after=check-verifier

Row 10 was not selected: its command reads the forge with `gh`, and a row must not carry a forge credential, so `statusgen verifyrun` cannot witness it. It is could-not-run inside the bracket and was observed by hand below.

- **Row 10** (2026-10-30): `R="$(tail -n 1 "$HOME/.config/assay/decision-records.jsonl")"; gh issue view "$(jq -r .issue <<<"$R")" -R "$(jq -r .repo <<<"$R")" --json createdAt --jq .createdAt; jq -r .opened_at <<<"$R"` on the desk host, read-only, with the verifier App's read token, at 02:13Z — expected the two printed timestamps equal, and the close comment's `human-decision-v1` block carrying a picked that matches the first line of the cited ruling; observed exit 0 and `2026-10-28T21:33:48Z` printed twice, so the timestamp half holds. The latest line of the local store (22 records, unchanged since 2026-10-28) is still the record for #4800, and no newer human-decided close has run. The close comment on #4800, authored by the closing role's App, carries a block byte-identical to that local line (compared with cmp). The record reads `options: []`, `options_source: body`, `recommended: none`, `picked: unparsed`, `picked_via: direct`. The cited ruling comment, from the driver's own login, opens `graph-execution/31: 1 — use corroborated provenance`, and the sha256 of its body equals the record's ruling_sha256 (4ac847fb6bf3). The ruling picks option 1 and the record says unparsed, so the picked half fails. The causes are the ones the 2026-10-29 run named, on unchanged code: the ask lists its options under a plain `Options:` line that decOptionsHeadingRe (tools/desk/internal/deskkit/decisionrecord.go:90) does not treat as a heading, and rulingLetterRe (decisionrecord.go:312) is anchored at the line start, so a ruling that leads with the board id never resolves to an option. Across the store, 21 of 22 records read picked unparsed and 1 reads ambiguous; 19 parsed zero options; all 22 carry ruler driver.

**Rows 1 and 7 diagnosis** (supplemental, same image and flags, outside the bracket, no acceptance credit). Both failures trace to the runner image, not to this brief's code.
- Row 7: every one of the 18 `TestParityWalk` subtests fails with `jq failed: exit status 3` and `jq: error: scan/2 is not defined at <top-level>, line 34`. The image's jq prints `jq-1.6`. The bash parity oracle calls the two-argument `scan(recmark; "i")` at plugins/assay/scripts/assay-inbox.sh:742, and that form needs jq 1.7 or later. A supplemental host run of the row's test at the pin with jq 1.8.2 exits 0 with the parent and all 18 subtests passing.
- Row 1: in a supplemental re-run, `cmd/deskclose` and `internal/deskkit/untrustcorpus` print ok, and `cmd/deskinbox` fails in the two jq parity tests, `TestParityWalk` and `TestParityHTMLLoginShapes`, both on the scan/2 compile error. In that re-run `internal/deskkit` also failed once, in `TestBeaconStoreConcurrentProcessesPreserveFields` (17.25s, while other verifier containers ran on the same host). That test passed three times alone in the same image (about 0.35s each), and two further full `internal/deskkit` runs in the same image printed no failing test (the second ended ok in 332.6s), so it reads as load-sensitive rather than as this brief's code. The 10-minute package timeout of the 2026-10-29 run did not recur on the native arm64 image. This run does not establish whether the bracketed row-1 run also failed in deskkit; its witnessed exit is 1 either way, because deskinbox fails on jq.

The jq-version gap in the runner image is still open: the image ships jq 1.6 and the parity oracle needs 1.7 or later. A read-only search of the tracker found no open issue for it or for the beacon test, and this pass filed none. The draft is held for the desk.

**Risk-bearing value enumeration.** Scope: the deskkit decision record at the pin, the deskclose human-decided lane, and the deskinbox Options call site; every literal below was re-read at 40925e8233c8 and sits on the same line as at the 2026-10-29 pin. The trigger FIRES because the diff touches tools/desk/internal/deskkit/, a security-path trigger for this repo. It fires even though all four risk answers are no. No Verify row carries a risk-bearing tag, so no fail-first witness is owed.
- DecisionRecordSchema = "human-decision-v1" @ tools/desk/internal/deskkit/decisionrecord.go:34
- DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35
- decisionRecordsFile = "decision-records.jsonl" @ tools/desk/internal/deskkit/decisionrecord.go:48
- maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49
- decOptionsHeadingRe = (?i)^[ \t]*#{1,6}[ \t]*Options?\b @ tools/desk/internal/deskkit/decisionrecord.go:90
- decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93
- rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312
- decBriefIDRe = ^[a-z0-9][a-z0-9-]{0,63}/[0-9]{1,4}$ @ tools/desk/internal/deskkit/decisionrecord.go:325
- decOptionIDRe = ^[A-D1-4]$ @ tools/desk/internal/deskkit/decisionrecord.go:745; decSHA256Re = ^[0-9a-f]{64}$ @ :746
- local store directory mode 0o700 @ tools/desk/internal/deskkit/decisionrecord.go:888; file mode 0o600 with O_APPEND @ :895, re-applied at :908

Ranking: each entry is a constant of a local analytics record. An edit and a redeploy undoes any of them, and none moves funds, publishes or deletes. The ruler role and the store mode guard a privacy property. The heading, option-line and ruling grammars decide whether the record measures anything at all, and row 10 still observes them missing a real ask shape.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the brief's must-not-collect contract makes the ruler a role, never a login. Row 4's ruler-is-a-login refusal and row 5's login scan hold the field to it, and all 22 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, the same mode as the audit log beside it (tools/desk/internal/deskkit/audit.go:344). The append re-applies it at :908, so a pre-existing wider file is narrowed.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), the bash parity oracle keeps the first four (plugins/assay/scripts/assay-inbox.sh:734), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — both are held byte-for-byte to the bash oracle (plugins/assay/scripts/assay-inbox.sh:731-733), but the ask-decision format says only "lettered", so no spec fixes the label or heading shape. Real asks labelled "(a)", "**A (recommended):**", and a plain "Options:" line fall outside them (row 10). Whether the grammar or the ask format should change is the open contract question #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — it is anchored at the start of the ruling, while the decision-issue reply format asks for a board-id prefix (`<board id>: <option>`). No spec reconciles the two. The same contract question applies: #4175

Verification-Attestation: medici-finance/assay#4953 run=6424d2da4a0aec0be8955053183808c97b187c5c44a958393c4eab9adf93bb18 source=40925e8233c8a63d70682e77ca333e665f1f955e brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

**VERIFY: FAIL** — 7/10 pass: rows 2-6, 8 and 9 pass in the container at 40925e8233c8. Row 10 fails on its picked half (observed read-only on the desk host; the record for a ruling of option 1 reads picked unparsed because the ask's plain "Options:" label is outside the heading grammar and the ruling's board-id prefix is outside the ruling grammar), and its timestamp half passes. Rows 1 and 7 fail in the container because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses; row 7's test passes on a jq 1.8 host. (blocker: #4176)

### Non-implementer verifier re-run — 2026-11-06 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.75 container (native arm64) under an admission bracket, row 10 through `statusgen verifyrun --rows 10` on the desk host

Pin: `medici-finance/assay` main `75c8d54da108ba3706f4b23ff3491fa94dad5a05`. Run window 2026-11-06 from 16:35Z (dispatch) to the hand-back. The bracket opened at 16:39:13Z and closed at 16:44:59Z (UTC); `statusgen verifyrun --bracket-digest` reports `verdict=match`. Delivering change: PR #2426, merged as commit 5655447fe24e. Since the 2026-10-30 pin 40925e8233c8, the record scope is unchanged: `git log 40925e8233c8..75c8d54da108` over tools/desk/internal/deskkit/decisionrecord.go, tools/desk/cmd/deskclose, tools/desk/cmd/deskinbox and plugins/assay/scripts/assay-inbox.sh is empty. Image: ghcr.io/medici-finance/verify-runner:v1.0.75, linux/arm64 manifest sha256:576cb2e49407; it ships go1.27.3, git 2.56.0 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, the home and module cache mounted read-only.

Rows 1-9, witnessed in the container:

Tree-Digest: sha256:926ed845203f0c8d3f003a640060f788c08bb1479f53c5da88469c9b334ed2cb
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5598 run=add27bf86bac3a7287d60fc92738dea08f6436518863e7a634fbbdae9a28ab0f source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=add27bf86bac3a7287d60fc92738dea08f6436518863e7a634fbbdae9a28ab0f source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 tree=sha256:926ed845203f0c8d3f003a640060f788c08bb1479f53c5da88469c9b334ed2cb witness=sha256:dc503eaf9a1592376de7107ca7085e121238738f65057e1d1337113f94725882 opened=2026-11-06T16:39:13Z closed=2026-11-06T16:44:59Z before=receipt after=check-verifier

Row 10 reads the forge with `gh`, so it ran outside the container through `statusgen verifyrun --rows 10` on the desk host under the normal HOME, 16:48:11Z to 16:48:15Z:

Verification-Attestation: medici-finance/assay#5598 run=add27bf86bac3a7287d60fc92738dea08f6436518863e7a634fbbdae9a28ab0f source=75c8d54da108ba3706f4b23ff3491fa94dad5a05 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

- **Row 10**: exit 0. The recorded output hash sha256:585e81b281d6 equals the sha256 of `2026-11-06T00:14:23Z` printed twice, so the forge createdAt equals the record's opened_at and the timestamp half passes. The latest local record (51 records in the store, all with ruler `driver`) is for a decision issue in a private house repository and reads `options: []`, `recommended: none`, `picked: unparsed`, `picked_via: direct`. The picked half (does picked match the first line of the cited ruling?) is not run: it needs a hand read of the ruling comment on the forge, which this dispatch does not allow outside verifyrun. Across the store, picked reads unparsed in 48 of 51 records, ambiguous in 1, and A in 2 (both with recommended A). The grammar is unchanged since the runs that observed the picked half failing; that defect stays open as #4176.

**Rows 1 and 7 diagnosis** (supplemental, same image and flags, outside the bracket, no acceptance credit). Both failures trace to the runner image, not to this brief's code.
- Row 7: the `TestParityWalk` subtests fail with `jq failed: exit status 3` and `jq: error: scan/2 is not defined at <top-level>, line 34`. The bash parity oracle calls the two-argument `scan(recmark; "i")` at plugins/assay/scripts/assay-inbox.sh:742, which needs jq 1.7 or later, and the image pins `jq=1.6-2.1+deb12u3` (images/verify-runner/Dockerfile:85). On the desk host with jq 1.8.2, the row's test at the pin exits 0 with the parent and all 18 subtests passing.
- Row 1: in a supplemental container re-run, `cmd/deskclose`, `internal/deskkit` (251.4s) and `internal/deskkit/untrustcorpus` print ok; `cmd/deskinbox` fails only in `TestParityWalk` and `TestParityHTMLLoginShapes` (html_loginshape_parity_test.go:85), both on the same scan/2 error. On the desk host with jq 1.8.2, `go test ./cmd/deskinbox/... ./cmd/deskclose/...` prints ok for both.

The jq gap in the runner image is the environment blocker. It is named in the comments on the open runner-image issue #4683; a read-only search found no dedicated open issue for it.

**Fail-first.** No Verify row carries a risk-bearing tag and all four risk answers are no, so no fail-first witness is owed.

**Risk-bearing value enumeration.** Scope and literals as in the 2026-10-30 run: every literal was re-read at 75c8d54da108 and sits on the same line (decisionrecord.go :34, :35, :48, :49, :90, :93, :312, :325, :745, :746, :888, :895, :908). The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. Ranking is unchanged: each is a constant of a local analytics record, undone by an edit and a redeploy; the ruler role and store mode guard privacy, and the heading, option-line and ruling grammars decide whether the record measures anything.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it, and all 51 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log (tools/desk/internal/deskkit/audit.go:344), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label or heading shape; the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the ruling's start while the reply format asks for a board-id prefix; same contract question, #4175.

**VERIFY: BLOCKED** — 7/10 pass: rows 2-6, 8 and 9 pass in the container at 75c8d54da108. Rows 1 and 7 fail in the container only because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses; both pass on a jq 1.8 host. Row 10's timestamp half passes; its picked half is not run (no sanctioned forge read outside verifyrun), and the picked-half defect #4176 stays open. (blocker: #4683)

### Non-implementer verifier re-run — 2026-11-08 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.75 container (native arm64) under an admission bracket, row 10 through `statusgen verifyrun --rows 10` on the desk host

Pin: `medici-finance/assay` main `ac53f30aad5e91b717cb9790efef8c4a8917e661`. Desk tools v1.0.78 on the host (statusgen v1.0.78, deskdispatch v1.0.78). Run window 2026-11-08 from 01:00Z to the hand-back. The bracket opened at 01:01:24Z and closed at 01:06:05Z (UTC); `statusgen verifyrun --bracket-digest` reports `verdict=match`. Delivering change: PR #2426, merged as commit 5655447fe24e. Since the 2026-11-06 pin 75c8d54da108, the one input change in the routed files is PR #5582 (deskboard open-PR paging), which edits tools/desk/internal/deskkit/forge.go and forge_github.go; it does not touch Issue.CreatedAt or its fill on either backend. `git log 75c8d54da108..ac53f30aad5e` over tools/desk/internal/deskkit/decisionrecord.go, tools/desk/cmd/deskclose, tools/desk/cmd/deskinbox, plugins/assay/scripts/assay-inbox.sh, the schema doc, the ask-decision skill and images/verify-runner shows no other commit. Image: ghcr.io/medici-finance/verify-runner:v1.0.75 as the house image lock pins it (index sha256:732786a33ebf), run on its linux/arm64 manifest sha256:576cb2e49407; it ships go1.27.3, git 2.56.0, statusgen v1.0.75 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private /tmp tmpfs, uid 501 with a passwd entry mounted read-only, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, the home, its git directory and the module cache mounted read-only, and no forge secret in the environment. One compile-only `go test -run '^$'` pass ran in the container before the bracket opened to warm its build cache; it ran no row. No row ran twice inside the bracket.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9, witnessed in the container:

Tree-Digest: sha256:140de362d04dafa6fc5821dad725698fcc739d49aa854b2aaaf80c0e9293d19a
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5730 run=bfc902905a76e0748b01a98b72e4965cbe5b6a0d926cde7e28ab54afb20df0fa source=ac53f30aad5e91b717cb9790efef8c4a8917e661 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bfc902905a76e0748b01a98b72e4965cbe5b6a0d926cde7e28ab54afb20df0fa source=ac53f30aad5e91b717cb9790efef8c4a8917e661 tree=sha256:140de362d04dafa6fc5821dad725698fcc739d49aa854b2aaaf80c0e9293d19a witness=sha256:e3a59ab57d5c22036cd0c64e2b9edc47532e26c4366fd49c4268232c489728f3 opened=2026-11-08T01:01:24Z closed=2026-11-08T01:06:05Z before=receipt after=check-verifier

Row 10 reads the forge with `gh`, so it ran outside the container through `statusgen verifyrun --rows 10` on the desk host under the normal HOME, 01:10:45Z to 01:10:49Z:

Verification-Attestation: medici-finance/assay#5730 run=bfc902905a76e0748b01a98b72e4965cbe5b6a0d926cde7e28ab54afb20df0fa source=ac53f30aad5e91b717cb9790efef8c4a8917e661 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

- **Row 10**: exit 0. The recorded output hash sha256:585e81b281d6 equals the sha256 of `2026-11-06T00:14:23Z` printed twice, so the forge createdAt equals the record's opened_at and the timestamp half passes. The local store is unchanged since the 2026-11-06 run: 51 records, all with ruler `driver`, the latest still for a decision issue in a private house repository, reading `options: []`, `options_source: body`, `recommended: none`, `picked: unparsed`, `picked_via: direct`. The picked half (does picked match the first line of the cited ruling?) is not run: it needs a read of the ruling comment on the forge, and this dispatch allows no forge read outside verifyrun. Across the store, picked reads unparsed in 48 of 51 records, ambiguous in 1, and A in 2. The option and ruling grammars are unchanged since the runs that observed the picked half failing; that defect stays open as #4176.

**Rows 1 and 7 diagnosis** (supplemental, same image and flags, outside the bracket after it closed, no acceptance credit). Both failures trace to the runner image, not to this brief's code, exactly as on 2026-11-06.
- Row 7: the `TestParityWalk` subtests fail with `jq: error: scan/2 is not defined at <top-level>, line 34`. The bash parity oracle calls the two-argument `scan(recmark; "i")` at plugins/assay/scripts/assay-inbox.sh:742, which needs jq 1.7 or later, and the image pins `jq=1.6-2.1+deb12u3` (images/verify-runner/Dockerfile:85, unchanged at this pin). On the desk host with jq 1.8.2, the row's test at the pin exits 0 with the parent and all 18 subtests passing.
- Row 1: in a supplemental container re-run, `cmd/deskclose`, `internal/deskkit` (236.6s) and `internal/deskkit/untrustcorpus` print ok; `cmd/deskinbox` fails only in `TestParityWalk` and `TestParityHTMLLoginShapes`, both on the same scan/2 error.

The jq gap in the runner image is still the environment blocker, carried as #4683 from the 2026-11-06 run. This dispatch made no forge read, so it did not re-check that issue's state.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag and all four risk answers are no, so no fail-first witness is owed and none was run.

**Risk-bearing value enumeration.** Scope and literals as in the 2026-10-30 run: every literal was re-read at ac53f30aad5e and sits on the same line (tools/desk/internal/deskkit/decisionrecord.go :34, :35, :48, :49, :90, :93, :312, :325, :745, :746, :888, :895, :908). The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. PR #5582 introduces paging constants in forge.go and forge_github.go, but none sits in this brief's record scope. Ranking is unchanged: each is a constant of a local analytics record, undone by an edit and a redeploy; the ruler role and store mode guard privacy, and the heading, option-line and ruling grammars decide whether the record measures anything.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it, and all 51 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log (tools/desk/internal/deskkit/audit.go:344), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label or heading shape; the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the ruling's start while the reply format asks for a board-id prefix; same contract question, #4175.

**VERIFY: BLOCKED** — 7/10 pass: rows 2-6, 8 and 9 pass in the container at ac53f30aad5e. Rows 1 and 7 fail in the container only because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses; row 7's test passes on a jq 1.8 host. Row 10's timestamp half passes; its picked half is not run (no sanctioned forge read outside verifyrun), and the picked-half defect #4176 stays open. (blocker: #4683)
### Non-implementer verifier re-run — 2026-11-10 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.81 container (native arm64) under an admission bracket, row 10 through `statusgen verifyrun --rows 10` on the desk host — **VERIFY: FAIL** — row 10's picked half still does not match the cited ruling; rows 1 and 7 still fail in the container because the image's jq is too old for the parity oracle

Pin: `medici-finance/assay` main `612750a12406f19a96a83e6ea7687d794f772f9f`. Desk tools v1.0.81 on the host (statusgen v1.0.81, deskdispatch v1.0.81). Run window 2026-11-10 from 06:31Z to the hand-back. Delivering change: PR #2426, merged as commit 5655447fe24e. The decision-record source (tools/desk/internal/deskkit/decisionrecord.go) is unchanged since commit 1ff9d94fd, and every literal below sits on the same line as at the 2026-11-08 pin. Image: ghcr.io/medici-finance/verify-runner:v1.0.81 as the house image lock pins it, run on its linux/arm64 manifest sha256:03a2949dfe48. It ships go1.27.3, git 2.56.0, statusgen v1.0.81 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private /tmp tmpfs, uid 501 with a passwd entry mounted read-only, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null. The home, its git directory and a fresh module cache (filled by the open step) were mounted read-only, and no forge secret was in the environment. No row ran twice inside the bracket.

Attempt accounting. A first bracket (opened 06:31:48Z, closed 06:39:21Z, verdict=match) also selected row 10 inside the container, where neither the forge nor the desk host's record store exists. It was discarded as superseded, and none of its rows is credited. The credited attempt below re-opened the bracket with `--rows 1,2,3,4,5,6,7,8,9` and ran row 10 on the host afterwards.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9, witnessed in the container (bracket opened 06:39:56Z, closed 06:47:10Z; `statusgen verifyrun --bracket-digest` reports `verdict=match`):

Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5976 run=b517736bab070e81432ede6c916de117dc2b9643a802689a7cfbea79cc731467 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=b517736bab070e81432ede6c916de117dc2b9643a802689a7cfbea79cc731467 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:73bdd5699e760664bce965b4c06b50aceb11ce59ffe2a4891c587de715b27815 opened=2026-11-10T06:39:56Z closed=2026-11-10T06:47:10Z before=receipt after=check-verifier

Row 10 reads the forge with `gh`, so it ran outside the container through `statusgen verifyrun --rows 10` on the desk host, 06:47:22Z to 06:47:24Z:

Verification-Attestation: medici-finance/assay#5976 run=b517736bab070e81432ede6c916de117dc2b9643a802689a7cfbea79cc731467 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

- **Row 10, timestamp half.** verifyrun's witness does not show it. The witnessed exit 0 tells us nothing, because the trailing `jq` succeeds whatever `gh` did. The output hash sha256:57d16cf7c2cd is not the hash of `2026-11-06T00:14:23Z` printed twice (sha256:585e81b281d6, the 2026-11-06 and 2026-11-08 witnesses). An admitted run removes the forge token variables from a row's environment (admittedRowEnv, statusgen/verifieradmission.go:146). The row's own `gh` therefore had only a stored login to use, and its output differs from the two timestamps. So the witnessed timestamp half is could-not-check. Supplemental read (no acceptance credit): the same command run directly on the desk host with the verifier App's read token, at 06:47:33Z, printed `2026-11-06T00:14:23Z` twice. The forge createdAt equals the record's opened_at.
- **Row 10, picked half: fails (observed read-only on the forge with the verifier App's read token).** The local store is unchanged since the 2026-11-06 run: 51 records, all with ruler `driver`. The latest is still the record for a decision issue in a private house repository. The close comment on that issue was authored by the closing role's App, and its `human-decision-v1` block is byte-identical to the local line. The record reads `options: []`, `options_source: body`, `recommended: none`, `picked: unparsed`, `picked_via: direct`. The cited ruling comment comes from the driver's own login. The sha256 of its body equals the record's ruling_sha256 (726226fc943a). Its first line is the issue's board id followed by `: 1 — approve as delivered.` The ruling picks option 1 and the record says unparsed, so the picked half fails. Both causes are in code unchanged at this pin. First, the ask lists its options under a plain `Options:` line, and decOptionsHeadingRe (tools/desk/internal/deskkit/decisionrecord.go:90) does not treat that as a heading, so no options parse. Second, rulingLetterRe (decisionrecord.go:312) is anchored at the line start, so a ruling that leads with the board id never resolves to an option. Across the store, picked reads unparsed in 48 of 51 records, ambiguous in 1, and A in 2. This run attached the failing command, its output and this third label shape to the open defect #4176. The contract question (move the grammar or the ask format) stays #4175.

**Rows 1 and 7 diagnosis** (supplemental, same image and flags, outside the bracket after it closed, no acceptance credit). Both failures trace to the runner image, not to this brief's code, as on 2026-11-06 and 2026-11-08.
- Row 7: the `TestParityWalk` subtests fail with `jq: error: scan/2 is not defined at <top-level>, line 34`. The bash parity oracle calls the two-argument `scan(recmark; "i")` at plugins/assay/scripts/assay-inbox.sh:742, which needs jq 1.7 or later. The image pins `jq=1.6-2.1+deb12u3` (images/verify-runner/Dockerfile:85, unchanged at this pin). On the desk host with jq 1.8.2, the row's test at the pin exits 0 with the parent and all 18 subtests passing.
- Row 1: in the supplemental container re-run, `cmd/deskclose` prints ok, and `cmd/deskinbox` fails only in `TestParityWalk` and `TestParityHTMLLoginShapes`, both on the same scan/2 error. In a separate container run, `internal/deskkit` (314.4s) and `internal/deskkit/untrustcorpus` print ok.

The jq gap in the runner image is still an environment failure, carried on #4683 since the 2026-11-06 run. It is reported separately from the row 10 failure, which is the obligation this verdict rests on.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. No fail-first witness is owed, and none was run.

**Risk-bearing value enumeration.** Scope and literals as in the 2026-10-30 run. Every literal was re-read at 612750a12406 and sits on the same line (tools/desk/internal/deskkit/decisionrecord.go :34, :35, :48, :49, :90, :93, :312, :325, :745, :746, :888, :895, :908). The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. The ranking is unchanged. Each value is a constant of a local analytics record, undone by an edit and a redeploy. The ruler role and the store mode guard privacy. The heading, option-line and ruling grammars decide whether the record measures anything, and row 10 still observes them missing a real ask shape.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it, and all 51 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log (tools/desk/internal/deskkit/audit.go:344), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label or heading shape; a plain "Options:" line falls outside them (row 10); the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the ruling's start while the reply format asks for a board-id prefix; same contract question, #4175.

**VERIFY: FAIL** — 7/10 pass: rows 2-6, 8 and 9 pass in the container at 612750a12406. Row 10 fails on its picked half: observed read-only, the record for a ruling of option 1 reads picked unparsed, because the ask's plain "Options:" label is outside the heading grammar and the ruling's board-id prefix is outside the ruling grammar. Its timestamp half is could-not-check in the witness, because the admitted row has no forge credential; a supplemental direct read shows the two timestamps equal. Rows 1 and 7 fail in the container only because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses (environment, #4683); row 7's test passes on a jq 1.8 host. (blocker: #4176)

### Non-implementer verifier re-run — 2026-11-12 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.83 container (native arm64) under an admission bracket, row 10 through `statusgen verifyrun --rows 10` on the desk host

Pin: `medici-finance/assay` main `680102a0877755feab9ef85dc4e1d3f52a137a54`. Desk tools v1.0.83 on the host (statusgen v1.0.83, deskdispatch v1.0.83). Run window 2026-11-12 from 20:23Z to the hand-back. Delivering change: PR #2426, merged as commit 5655447fe24e, an ancestor of the pin. The decision-record source (tools/desk/internal/deskkit/decisionrecord.go) is unchanged since commit 1ff9d94fd. Since the 2026-11-10 pin, deskclose gained GitLab note links as rulings (31e0a4d76) and the ask-decision skill gained two text edits; every literal below sits on the same line as at the 2026-11-10 pin. Image: ghcr.io/medici-finance/verify-runner:v1.0.83 as the house image lock pins it (index sha256:472a3fce50e1), run on its linux/arm64 manifest sha256:9f43928abb34. It ships go1.27.3, git 2.56.0, statusgen v1.0.83 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private /tmp tmpfs, uid 501 with a passwd entry mounted read-only, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null. The home, its git directory and a fresh module cache (filled by the open step) were mounted read-only, and no forge secret was in the environment. Admission: `deskdispatch --check-verifier` passed before any row (attestation issue #6290) and again before landing.

Attempt accounting. One attempt: rows 1-9 in one container bracket, then row 10 on the host. No row ran twice for acceptance. The diagnostic runs below are labelled supplemental and carry no acceptance credit.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9, witnessed in the container (bracket opened 20:23:48Z, closed 20:28:48Z; `statusgen verifyrun --bracket-digest` reports `verdict=match`):

Tree-Digest: sha256:f248930a0b58b0881b8dd4d1a4ee31e42201ff3a11b9e2dcc2f255b3264942b9
Container-Image: sha256:9f43928abb345da748571a0079a448e68a200f908dc6da098ab38c8dba0f3663
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6290 run=24199084098f7efb8139d847bd3bff9716c85e862354cd9857268b3e35b13b98 source=680102a0877755feab9ef85dc4e1d3f52a137a54 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=24199084098f7efb8139d847bd3bff9716c85e862354cd9857268b3e35b13b98 source=680102a0877755feab9ef85dc4e1d3f52a137a54 tree=sha256:f248930a0b58b0881b8dd4d1a4ee31e42201ff3a11b9e2dcc2f255b3264942b9 witness=sha256:f54d3363cd9b708dab59d44360fc672f1fb27ab4448757ea0d6138ae1a1d7fce opened=2026-11-12T20:23:48Z closed=2026-11-12T20:28:48Z before=receipt after=check-verifier

Row 10 reads the forge with `gh`, so it ran outside the container through `statusgen verifyrun --rows 10` on the desk host, 20:28:59Z to 20:29:01Z:

Verification-Attestation: medici-finance/assay#6290 run=24199084098f7efb8139d847bd3bff9716c85e862354cd9857268b3e35b13b98 source=680102a0877755feab9ef85dc4e1d3f52a137a54 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

- **Row 10, timestamp half: passes in the witness.** The witnessed output hash sha256:ad805e6c1485 is the hash of `2026-11-10T17:29:36Z` printed twice, so this time the row's own `gh` read reached the forge and the forge createdAt equals the record's opened_at.
- **Row 10, picked half: passes (observed read-only on the forge with the verifier App's read access).** The local store now holds 52 records, all with ruler `driver`. The latest is new since the 2026-11-10 run: the record for a decision issue on this repository (#6076), whose close comment was authored by the closing role's App. Its `human-decision-v1` block is byte-identical to the local line. The record reads `options: []`, `options_source: body`, `recommended: none`, `picked: unparsed`, `picked_via: direct`. The cited ruling comment comes from the driver's own login, and the sha256 of its body equals the record's ruling_sha256 (0e1bc193f601). Its first line is the decision record's id followed by `: approved, adding the write-path rules to read isolation: …`. That line names no offered letter. It approves with an addition, and no roster-App relay on the issue carries an `Answer:` line that a ratification could resolve through. The brief defines `unparsed` as "no letter resolvable", so `picked: unparsed` matches the ruling's first line.
- **Observation outside row 10's Expect (no verdict weight).** The issue body states its options under a `## Options` heading as `- **A (recommended):** …`, `- **B:** …`, `- **C:** …`, yet the record holds no options. decOptionLineRe (tools/desk/internal/deskkit/decisionrecord.go:93) needs `.` or `)` right after the letter, so a `**A (recommended):**` label is outside the grammar. The bash oracle has the same grammar, so the parity in row 7 holds. This is a fourth label shape for the open defect #4176, under the open contract question #4175. Across the store, picked reads unparsed in 49 of 52 records, ambiguous in 1, and A in 2.

**Rows 1 and 7 diagnosis** (supplemental, same image and flags, outside the bracket after it closed, no acceptance credit). Both failures trace to the runner image, not to this brief's code, as in every run since 2026-11-06.
- Row 7: the `TestParityWalk` subtests fail with `jq: error: scan/2 is not defined at <top-level>, line 34`. The bash parity oracle calls the two-argument `scan(recmark; "i")` at plugins/assay/scripts/assay-inbox.sh:742, which needs jq 1.7 or later. The image pins `jq=1.6-2.1+deb12u3` (images/verify-runner/Dockerfile:85, unchanged at this pin). On the desk host with jq 1.8.2, the row's test at the pin exits 0 with the parent and all 18 subtests passing.
- Row 1: in the supplemental container re-run, `cmd/deskclose` prints ok, `internal/deskkit` (196.0s) and `internal/deskkit/untrustcorpus` print ok, and `cmd/deskinbox` fails only in `TestParityWalk` and `TestParityHTMLLoginShapes`, both on the same scan/2 error.

The jq gap in the runner image is an environment blocker, carried on #4683 since the 2026-11-06 run. No acceptance obligation of this brief was observed failing in this run.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. No fail-first witness is owed, and none was run.

**Risk-bearing value enumeration.** Scope and literals as in the 2026-10-30 run. Every literal was re-read at 680102a08777 and sits on the same line (tools/desk/internal/deskkit/decisionrecord.go :34, :35, :48, :49, :90, :93, :312, :325, :745, :746, :888, :895, :908). The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. The ranking is unchanged. Each value is a constant of a local analytics record, undone by an edit and a redeploy. The ruler role and the store mode guard privacy. The heading, option-line and ruling grammars decide whether the record measures anything, and the newest real record again shows the option-line grammar missing a real ask shape.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it, and all 52 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log (tools/desk/internal/deskkit/audit.go:344), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label shape; a `**A (recommended):**` label falls outside it (the newest real record); the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the ruling's start while the reply format asks for a board-id prefix; same contract question, #4175.

**VERIFY: BLOCKED** — 8/10 pass: rows 2-6, 8 and 9 pass in the container at 680102a08777, and row 10 passes on the host on both halves (the witnessed timestamps are equal; the newest record's picked `unparsed` matches a ruling whose first line names no offered letter). Rows 1 and 7 have no admissible passing evidence: they fail in the admitted container only because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses (environment, #4683), and row 7's test passes on a jq 1.8 host as a supplemental probe. No acceptance obligation was observed failing. The brief stays `implemented`. (blocker: #4683)

### Non-implementer verifier re-run — 2026-11-14 claude-opus-5-5 (verify-desk dispatch), row 10 through `statusgen verifyrun --rows 10` on the desk host; the check:ci rows' verify-runner v1.0.84 container bracket could not open

Pin: `medici-finance/assay` main `876ca4bca37c465d80158bc8c11a5f9346736ef0`. Desk tools v1.0.84 on the host (statusgen v1.0.84, deskdispatch v1.0.84). Run window 2026-11-14 from 02:17Z to the hand-back. Delivering change: PR #2426, merged as commit 5655447fe24e, an ancestor of the pin. The decision-record source (tools/desk/internal/deskkit/decisionrecord.go) is still unchanged since commit 1ff9d94fd, and nothing under tools/desk/cmd/deskclose/ or plugins/assay/skills/ask-decision/ changed since the 2026-11-12 pin. Image intended for rows 1-9: ghcr.io/medici-finance/verify-runner:v1.0.84 (sha256:a0d6bbd15f1e1891bca9429673015f8e8ce85fc63cd561fe9cf7303f2ef3f279), with the same container flags as the 2026-11-12 run. No row ran in it, because the bracket never opened (below). Admission: `deskdispatch --check-verifier` passed before any row (attestation issue #6470) and again before landing.

Attempt accounting. Five bracket attempts, none of which ran a row:
- a1 (02:17Z) was stopped by the verifier during its open step at 02:22Z, before any receipt, to switch from the v1.0.83 image to the v1.0.84 image once v1.0.84 was available locally.
- a2 (02:22Z to 02:37Z), a3 (02:41Z to 02:58Z), a4 (02:58Z to 03:19Z) and a5 (03:20Z to 03:41Z) each ran `statusgen verifyrun --open-bracket` with a new, empty module-cache directory. Each was refused with no receipt written, because the open step's `go mod download` from proxy.golang.org failed part-way. The refusal reads `` statusgen verifyrun --open-bracket: refused, no receipt written: could-not-check — `go mod download` for tools/desk failed (exit status 1): go: golang.org/x/text@v0.43.0: read "https://proxy.golang.org/golang.org/x/text/@v/v0.43.0.zip": stream error: stream ID 665; INTERNAL_ERROR; received from peer …. No receipt was written and the image's baked cache is not a substitute ``. a3 instead failed on a `connection reset by peer` for github.com/cloudflare/circl@v1.6.3. a4 and a5 failed on the same HTTP/2 `INTERNAL_ERROR` stream errors for five or more modules each (among them golang.org/x/text, golang.org/x/crypto, google.golang.org/protobuf and k8s.io/client-go).
- Row 10 ran once, on the host, 03:04:32Z to 03:04:39Z.
No row ran twice for acceptance. The diagnostic runs below are labelled supplemental and carry no acceptance credit.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9: could-not-run. They are check:ci rows that this house runs only inside the network-off container under an admission bracket, and the bracket's open step could not fill its module cache from the module proxy (above). No witness exists for them, so this run gives them no acceptance credit and no failure.

Row 10 reads the forge with `gh`, so it ran outside the container through `statusgen verifyrun --rows 10` on the desk host, 03:04:32Z to 03:04:39Z:

Verification-Attestation: medici-finance/assay#6470 run=c19c946a021c64c905d429c5af06d0d6104cd96a3a3d1a6b7ca71d4ec6da5323 source=876ca4bca37c465d80158bc8c11a5f9346736ef0 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

- **Row 10, timestamp half: could-not-check in the witness, equal on a supplemental read.** The witnessed hash sha256:242632196f8f is not the hash of `2026-11-11T14:57:37Z` printed twice, nor of any one- or two-line framing of it that the verifier tried. The witness alone therefore does not show both reads. A supplemental direct run of the same command on the host printed `2026-11-11T14:57:37Z` twice, and the issue's forge createdAt is 2026-11-11T14:57:37Z.
- **Row 10, picked half: fails (observed read-only on the forge with the verifier App's read access).** The local store holds 55 records, all with ruler `driver`. The latest is the record for a decision issue on this repository (#6114). Its close comment was authored by the closing role's App, and its `human-decision-v1` block is byte-identical to the local line. The record reads three options `1`, `2`, `3` (`options_source: relay`), `recommended: 1`, `picked: unparsed`, `picked_via: direct`. The cited ruling comment comes from the driver's own login, and the sha256 of its body equals the record's ruling_sha256 (f15c8f045154). Its first line is `milestone-support/07: 1 — accept DR-milestone-support-07 and the bounded readiness design in PR #6119 …`, which names offered option `1`. rulingLetterRe (tools/desk/internal/deskkit/decisionrecord.go:312) is anchored at the start of the line, so the leading board id keeps it from matching. The brief defines `unparsed` as "no letter resolvable", and here a letter is resolvable, so `picked: unparsed` does not match the ruling's first line. This is the open defect #4176, under the open contract question #4175, and it reproduces the result of the unlanded v1.0.83 run of this brief. Across the store, picked reads unparsed in 52 of 55 records, ambiguous in 1, and A in 2.

**Rows 1 and 7, supplemental host runs** (no acceptance credit, outside any bracket, on the darwin desk host at the pin, with jq 1.8.2 and a minimal PATH that holds no installed deskdecision). Row 7's test exits 0, with the parent and all 18 `TestParityWalk` subtests passing. Row 1's command exits 0, printing ok for `cmd/deskclose`, `cmd/deskinbox`, `internal/deskkit` (319.957s) and `internal/deskkit/untrustcorpus`. The image's jq is still `jq=1.6-2.1+deb12u3` (images/verify-runner/Dockerfile:85), so the scan/2 environment gap (#4683) that failed rows 1 and 7 in every container run since 2026-11-06 is still present at this pin.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. No fail-first witness is owed, and none was run.

**Risk-bearing value enumeration.** Scope and literals as in the 2026-10-30 run. Every literal was re-read at 876ca4bca37c and sits on the same line (tools/desk/internal/deskkit/decisionrecord.go :34, :35, :48, :49, :90, :93, :312, :325, :745, :746, :888, :895, :908). The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. The ranking is unchanged. Each value is a constant of a local analytics record, undone by an edit and a redeploy. The ruler role and the store mode guard privacy. The heading, option-line and ruling grammars decide whether the record measures anything, and the newest real record shows the ruling grammar missing a board-id-prefixed reply.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; all 55 real records on the desk host carry driver.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log (tools/desk/internal/deskkit/audit.go:344), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the ruling's start while the reply format asks for a board-id prefix; the newest real record (#6114) is such a reply, and it reads unparsed; same contract question, #4175, defect #4176.

**VERIFY: FAIL** — 0/10 pass: row 10's picked half does not match the cited ruling (the newest record reads `picked: unparsed` for a ruling whose first line names option 1 after the board id, #4176), and its timestamp half is could-not-check in the witness. Rows 1-9 could not run, because the v1.0.84 container bracket's open step could not download its module cache in four attempts. Rows 1 and 7 pass only as supplemental host runs, with no credit. The brief stays `implemented`. (blocker: #4176)
### Non-implementer verifier re-run — 2026-11-16 claude-opus-5-5 (verify-desk dispatch), check:ci rows 1-9 network-off in the pinned verify-runner v1.0.85 container (native arm64) under an admission bracket; row 10 held outside this offline run

Pin: `medici-finance/assay` main `35ddd87674183019817c5f99f7340d44b586c24d`. Desk tools v1.0.85 on the host (statusgen v1.0.85, deskdispatch v1.0.85), git 2.56.1. Run window 2026-11-16 from 18:17Z to the hand-back. Delivering change: PR #2426, merged as commit 5655447fe24e, an ancestor of the pin. The decision-record source (tools/desk/internal/deskkit/decisionrecord.go) is still unchanged since commit 1ff9d94fd. Since the 2026-11-14 pin, deskclose changed only its GitLab merge-request receipt rendering (49de79bed, 79329e86c), and the Go toolchain moved to 1.27.4. Image: ghcr.io/medici-finance/verify-runner:v1.0.85 as the house image lock pins it (index sha256:271d9b171d01), run on its linux/arm64 manifest sha256:4630f2674433. It ships go1.27.4, git 2.56.1, statusgen v1.0.85 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private /tmp tmpfs, uid 501 with a passwd entry mounted read-only, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null. The home, its git directory and a fresh module cache (filled by the open step) were mounted read-only, and no forge secret was in the environment. Admission: `deskdispatch --check-verifier` passed before any row (attestation issue #6661) and again after the rows.

Attempt accounting. One attempt: rows 1-9 in one container bracket (opened 18:20:15Z, closed 18:31:19Z). Row 10 was held, not run. No row ran twice for acceptance. The diagnostic runs below are labelled supplemental and carry no acceptance credit.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9, witnessed in the container (`statusgen verifyrun --bracket-digest` reports `verdict=match`, span-lines=tree-digest:1,container-image:1,attestation:1):

Tree-Digest: sha256:7b25a82e60b2ed09e9210cf077f324fbe6939323cdedc7c03995e0a9db9da673
Container-Image: sha256:4630f26744337be5eb0f661056e4569c92162534306b461fcffef03c8d26a680
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6661 run=bfb09b153e54bf20c4ac02530913e4057a2b3e2bde8387e877368ae34088f68d source=35ddd87674183019817c5f99f7340d44b586c24d brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=bfb09b153e54bf20c4ac02530913e4057a2b3e2bde8387e877368ae34088f68d source=35ddd87674183019817c5f99f7340d44b586c24d tree=sha256:7b25a82e60b2ed09e9210cf077f324fbe6939323cdedc7c03995e0a9db9da673 witness=sha256:e149091424456b7413a2b6dfd00de56fe4eb70e35f217f78f82d19ee59265a7d opened=2026-11-16T18:20:15Z closed=2026-11-16T18:31:19Z before=receipt after=check-verifier

Row 10 reads the forge with `gh` on the desk host. This dispatch ran offline with no forge read, so row 10 was held and has no witness in this run:


- **Row 10 carries an open defect from the previous run.** The 2026-11-14 run observed its picked half failing (a ruling whose first line names option 1 after a board id is recorded as picked unparsed; #4176, under contract question #4175). rulingLetterRe (tools/desk/internal/deskkit/decisionrecord.go:312) is byte-unchanged at this pin, so nothing in this source addresses that defect. This run did not observe row 10 and gives it no verdict weight.

**Rows 1 and 7 diagnosis** (supplemental, no acceptance credit). Both failures trace to the runner image, not to this brief's code, as in every container run since 2026-11-06.
- Supplemental container re-run (same image, flags and module cache, outside the bracket after it closed): row 7's `TestParityWalk` fails in all 18 subtests with `jq: error: scan/2 is not defined at <top-level>, line 34`. The bash parity oracle calls the two-argument `scan(recmark; "i")` at plugins/assay/scripts/assay-inbox.sh:742, which needs jq 1.7 or later, and the image still pins `jq=1.6-2.1+deb12u3` (images/verify-runner/Dockerfile:85). Row 1's command prints ok for `cmd/deskclose`, `internal/deskkit` (468.8s) and `internal/deskkit/untrustcorpus`; `cmd/deskinbox` fails only in `TestParityWalk` and `TestParityHTMLLoginShapes`, on the same scan/2 error.
- Supplemental host runs (darwin desk host at the pin, jq 1.8.2, go1.27.4, TMPDIR outside the home): row 7's test exits 0, with the parent and all 18 subtests passing. Row 1's command on the host prints ok for `cmd/deskclose` (0.7s), `cmd/deskinbox` (4.5s, so both parity tests pass under jq 1.8.2) and `internal/deskkit/untrustcorpus`. `internal/deskkit` hit go test's default 10m timeout on this host (600.4s, in-flight test `TestCrossRepoCheckGuardReasons`, which is not a decision-record test). Run alone on the host, that test passes (ok, 41.8s), and the same package passes inside the container (468.8s). Across the two environments, every package in row 1 printed ok; no single run printed ok for all four. The home stayed clean after every host run.

The jq gap in the runner image is an environment blocker, carried on #4683. No acceptance obligation of this brief was observed failing in this run.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. No fail-first witness is owed, and none was run.

**Risk-bearing value enumeration.** Scope: the delivering diff (PR #2426) and the brief's Deliverables, re-read at 35ddd8767418. Literals: DecisionRecordSchema = "human-decision-v1" (decisionrecord.go:34), DecisionRuler = "driver" (:35), decisionRecordsFile = "decision-records.jsonl" (:48), maxDecisionOptions = 4 (:49), decOptionsHeadingRe (:90), decOptionLineRe (:93), rulingLetterRe (:312), decBriefIDRe (:325), decOptionIDRe = ^[A-D1-4]$ (:745), decSHA256Re (:746), store directory mode 0o700 (:888), store file mode 0o600 (:895, re-applied at :908). Every literal sits on the same line as at the 2026-11-14 pin. The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. Ranking: each value is a constant of a local analytics record, undone by an edit and a redeploy. The ruler role and the store mode guard privacy. The heading, option-line and ruling grammars decide whether the record measures anything.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it in the container.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log's own file mode (tools/desk/internal/deskkit/audit.go:354), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the ruling's start while the reply format asks for a board-id prefix; same contract question, #4175, defect #4176.

**VERIFY: BLOCKED** — 7/10 pass: rows 2-6, 8 and 9 pass in the container at 35ddd8767418. Rows 1 and 7 have no admissible passing evidence: they fail in the admitted container only because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses (environment, #4683), and the jq-dependent parts pass on a jq 1.8 host as supplemental probes (row 7 in full; row 1's deskinbox, with its deskkit package passing in the container but timing out at go test's 10m default on the host). Row 10 could not run in this offline dispatch (it needs a forge read), and its picked-half defect #4176 from the 2026-11-14 run stays open with the grammar unchanged. No acceptance obligation was observed failing in this run. The brief stays `implemented`. (blocker: #4683)

### Non-implementer verifier re-run — 2026-11-18 claude-opus-5-5 (verify-desk dispatch), check:ci rows network-off in the pinned verify-runner v1.0.87 container (native arm64) under an admission bracket; row 10's forge read refused on the desk host

Pin: `medici-finance/assay` main `9c845402c8c00d7c14bda75cd5222fff907fd05d`. Desk tools v1.0.87 on the host (statusgen v1.0.87, deskdispatch v1.0.87), git 2.56.1, go1.27.4. Run window 2026-11-18 from 17:20Z to the hand-back. Delivering change: PR #2426, merged as commit 5655447fe24e, an ancestor of the pin. The decision-record source (tools/desk/internal/deskkit/decisionrecord.go) is still unchanged since commit 1ff9d94fd, and plugins/assay/scripts/assay-inbox.sh is byte-unchanged since the 2026-11-16 pin 35ddd8767418. Since that pin, per git log over 35ddd8767418..9c845402c8c0 for each path: deskclose changed its item-reference, superseded-target and disposition handling (323b49686, 2db09afe9; merge b084f4849a only brings pre-pin main into that branch) and redacted remote userinfo at its exec seam (7253745481, exec.go). deskinbox gained a response-body cap and a decision-gate child deadline (b8b537e41), bounded two page walks (e2aae27ba) and bounded its remaining forge HTTP client (94f2aa4ea, which also touches deskadvisory and forgelabels, not forge.go). deskkit/forge.go changed only in a0503bc37, which makes an evidence landing's create conditional on absence. None of them touches the record, its grammar or its store. Image: ghcr.io/medici-finance/verify-runner:v1.0.87 as the house image lock pins it (index sha256:c67baa7a3c8b), run on its linux/arm64 manifest sha256:3cfd931fc8fb. It ships go1.27.4, git 2.56.1, statusgen v1.0.87 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private /tmp tmpfs, uid 501 with a passwd entry mounted read-only, HOME=/tmp, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null. The home, its git directory and a fresh module cache (filled by the open step) were mounted read-only, and no forge secret was in the environment. Admission: `deskdispatch --check-verifier` passed before any row (attestation issue #6958) and again after this Evidence edit. The protected-table re-derivation reports 10 rows, all from base, none author-added.

Attempt accounting. One attempt: all ten rows in one container bracket (opened 17:23:41Z, closed 17:35:18Z). No row ran twice for acceptance. Row 10's forge read on the desk host was refused before it ran (below). The diagnostic runs below are labelled supplemental and carry no acceptance credit.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-10, witnessed in the container (`statusgen verifyrun --bracket-digest` reports `verdict=match`, span-lines=tree-digest:1,container-image:1,attestation:1):

Tree-Digest: sha256:2ded1bc2b15c8ec9dd8a3fa08a545caa03889f4360b13d60c31e628b8a9b2715
Container-Image: sha256:3cfd931fc8fb2277df25eafbc68eccfe84ce7d7b92379b927b8c1841d99854d1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6958 run=e1e14fdcb3260dc185ddd3df0f48d12160661638fa3404fa06cad3cb3f9eeb24 source=9c845402c8c00d7c14bda75cd5222fff907fd05d brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=e1e14fdcb3260dc185ddd3df0f48d12160661638fa3404fa06cad3cb3f9eeb24 source=9c845402c8c00d7c14bda75cd5222fff907fd05d tree=sha256:2ded1bc2b15c8ec9dd8a3fa08a545caa03889f4360b13d60c31e628b8a9b2715 witness=sha256:0e9a2e8c0934d05be06bda2c72cd52a9e004d639324974f5f1cf711cad8027da opened=2026-11-18T17:23:41Z closed=2026-11-18T17:35:18Z before=receipt after=check-verifier

**Row 10's container line is not evidence.** The bracket ran every row, and the witness records row 10 as `pass exit=0`. That status is the exit of the command's last step alone (`jq -r .opened_at` on an empty string): inside the container HOME=/tmp holds no `decision-records.jsonl`, the network is none and no forge credential is set, so neither the store read nor `gh issue view` could produce a value. Neither half of row 10's Expect was observed there, and the line carries no acceptance credit.

Row 10 on the desk host:


- **Row 10 carries an open defect from an earlier run.** The 2026-11-14 run observed its picked half failing (a ruling whose first line names option 1 after a board id is recorded as picked unparsed; #4176, under contract question #4175). rulingLetterRe (tools/desk/internal/deskkit/decisionrecord.go:312) is byte-unchanged at this pin. The local store's latest record is still the same one (issue 6114, picked `unparsed`; the store was last written 2026-11-13). This run did not observe the ruling and gives row 10 no verdict weight.

**Rows 1 and 7 diagnosis** (supplemental, no acceptance credit). Row 7's failure was observed to trace to the runner image, not to this brief's code, as in every container run since 2026-11-06. For row 1 the same cause is inference, not an observation of this run (last bullet).
- Supplemental container re-run (same image digest, flags and module cache, outside the bracket after it closed): row 7's `TestParityWalk` fails in all 18 subtests with `jq: error: scan/2 is not defined at <top-level>, line 34`. The bash parity oracle calls the two-argument `scan(recmark; "i")`, which needs jq 1.7 or later, and the image still pins `jq=1.6-2.1+deb12u3` (images/verify-runner/Dockerfile:85). Row 7's witness hash sha256:e3b0c44298fc is the empty-output hash: the grep found no PASS line.
- Supplemental host runs (darwin desk host at the pin, jq 1.8.2, go1.27.4, TMPDIR outside the home, 17:38:56Z-17:49:10Z): row 7's command exits 0, with the parent and all 18 subtests passing. Row 1's command on the host prints ok for `cmd/deskclose` (4.6s), `cmd/deskinbox` (10.5s, so the parity tests pass under jq 1.8.2) and `internal/deskkit/untrustcorpus`. `internal/deskkit` again hit go test's default 10m timeout on this host (600.5s, in-flight test `TestCrossRepoCheckGuardReasons`, not a decision-record test), as on 2026-11-16. The container witness records only row 1's exit and output hash, so this run has no per-package container reading for row 1, and attributing its container failure to the jq gap alone is inference: its deskinbox package carries the parity tests that pass under jq 1.8.2, and the 2026-11-16 run saw internal/deskkit pass in the container. The home stayed clean after every host run.

The jq gap in the runner image is an environment blocker, carried on #4683. No acceptance obligation of this brief was observed failing in this run.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. No fail-first witness is owed, and none was run.

**Risk-bearing value enumeration.** Scope: the delivering diff (PR #2426) and the brief's Deliverables, re-read at 9c845402c8c0. Literals: DecisionRecordSchema = "human-decision-v1" (decisionrecord.go:34), DecisionRuler = "driver" (:35), decisionRecordsFile = "decision-records.jsonl" (:48), maxDecisionOptions = 4 (:49), decOptionsHeadingRe (:90), decOptionLineRe (:93), rulingLetterRe (:312), decBriefIDRe (:325), decOptionIDRe = ^[A-D1-4]$ (:745), decSHA256Re (:746), store directory mode 0o700 (:888), store file mode 0o600 (:895, re-applied at :908). Every literal sits on the same line as at the 2026-11-16 pin. The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. Ranking: each value is a constant of a local analytics record, undone by an edit and a redeploy. The ruler role and the store mode guard privacy. The heading, option-line and ruling grammars decide whether the record measures anything.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it in the container.
RISK-VALUE: DERIVED — local store mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log's own file mode (tools/desk/internal/deskkit/audit.go:354), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill offers never more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the ruling's start while the reply format asks for a board-id prefix; same contract question, #4175, defect #4176.

**VERIFY: BLOCKED** — 7/10 pass: rows 2-6, 8 and 9 pass in the container at 9c845402c8c0. Rows 1 and 7 have no admissible passing evidence. Row 7 fails in the admitted container because the runner image's jq 1.6 lacks the scan/2 form the parity oracle uses (observed in the supplemental container re-run; environment, #4683) and passes on a jq 1.8 host as a supplemental probe. Row 1's container failure was not read per package in this run; that it is the same jq gap is inference. Row 10 could not run: its container line is void, and its host forge read was refused by a client-side guard and not retried. Its picked-half defect #4176 from the 2026-11-14 run stays open with the grammar unchanged. No acceptance obligation was observed failing in this run. The brief stays `implemented`. (blocker: #4683)

### Correction note: 2026-11-18, verifier App (claude-opus-5-5 verifier, strong tier), merged main c5df2f7f09bb355c9fcd4aad94994a781112c191

This note corrects the 2026-11-18 re-run block above. No row was re-run. Every row result, its credit and the tally stand.

- The Pin paragraph's list of commits since the 2026-11-16 pin was wrong in three places. It now reads as git log over 35ddd8767418..9c845402c8c0 shows for each path. deskclose also changed in 7253745481 (exec.go only). 94f2aa4ea changes deskinbox (with deskadvisory and forgelabels), not deskkit/forge.go. The one forge.go change in the range is a0503bc37. The merge b084f4849a also lists under deskclose; it brings pre-pin main into the 323b49686 branch, and the net diff over the range touches only the files of the named non-merge commits. None of these commits touches a decision-record identifier, so the conclusion stands.
- The closing verdict line and the rows 1 and 7 diagnosis no longer say that row 1's container failure is the jq gap alone. This run observed that cause for row 7 only. For row 1 it is inference.
- Every input the outcome record hashes, the brief aside, is byte-identical between 9c845402c8c0 and the admission source below, so the re-issued outcome record describes the same observation.

Verification-Attestation: medici-finance/assay#7055 run=e0fdc508d9af11d149783d17f82d05753617170e23ab0e798d4288e6ed8610d7 source=c5df2f7f09bb355c9fcd4aad94994a781112c191 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — 7/10 pass, unchanged from the re-run block above. (blocker: #4683)

### Non-implementer verifier re-run — 2026-11-19 claude-opus-5-5 (verify-desk dispatch), check:ci rows 1-9 network-off in the pinned verify-runner v1.0.89 container (native arm64) under an admission bracket; row 10 held, no credential path for an admitted forge read

Pin: `medici-finance/assay` main `ebe1601c784b5e412590e7c6b814854a0f8ef791`. Desk tools v1.0.89 on the host (statusgen v1.0.89, deskdispatch v1.0.89), git 2.56.1, go1.27.4. Run date 2026-11-19 (UTC). Delivering change: PR #2426, merged as commit 5655447fe24e, an ancestor of the pin. The decision-record source (tools/desk/internal/deskkit/decisionrecord.go) is unchanged since commit 1ff9d94fd. Since the 2026-11-18 pin 9c845402c8c0, git log over 9c845402c8c0..ebe1601c784b names one commit under the brief's paths: adb3f979a8 (deskevidence read-set landing), which touches deskkit/forge.go, forge_github.go and forge_gitlab.go but no decision-record identifier; deskclose, deskinbox, plugins/assay/scripts/assay-inbox.sh and the ask-decision skill are unchanged over that range. Image: ghcr.io/medici-finance/verify-runner:v1.0.89 as the house image lock pins it (index sha256:9e1c42a6c8a8, linux/arm64 manifest sha256:fc8b7413cce2), shipping go1.27.4, git 2.56.1, statusgen v1.0.89 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private /tmp tmpfs, uid 501 with a passwd entry mounted read-only, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, HOME=/tmp. The home, its git directory, the receipt and a fresh module cache (filled by the open step) were mounted read-only, and no forge secret was in the environment. Admission: `deskdispatch --check-verifier --root <home> --brief docs/streams/desk-supervision/brief-32-human-decision-record.md` exited 0 before any row (attestation issue #7241, run fc31d3ba1645) and again at 20:30Z after the rows; its post-edit re-run is recorded below.

Attempt accounting. One attempt: rows 1-9 in one container bracket (opened 20:23:21Z, closed 20:30:12Z). Row 10 was held, not run. No row ran twice for acceptance. Two step-level notes, neither of which ran a row: the first container launch after the open step failed at docker before the image started (exit 125, its witness output directory did not exist yet); and the first `--close-bracket` call, issued with the working directory outside the home, refused with `refused, nothing appended: the receipt admits brief docs/streams/desk-supervision/brief-32-human-decision-record.md, but this run's brief is docs/streams/desk-supervision/brief-32-human-decision-record.md`; the same command re-issued from inside the home appended the bracket line below. The diagnostic runs below are labelled supplemental and carry no acceptance credit.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route against the implementation diff. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9, witnessed in the container (`statusgen verifyrun --bracket-digest` reports `verdict=match`, span-lines=tree-digest:1,container-image:1,attestation:1):

Tree-Digest: sha256:a04de6435dde967254bbea1ddaf40fb12d67dcbfdb6a3c2291c8b82efdea4664
Container-Image: sha256:9e1c42a6c8a894ff2e81915f3247ce300f7d7ee0f436321c4c4880ce9b0b3c4f
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7241 run=fc31d3ba16451240b1922fa31261527e656baba005bc3e42aba6de76f685f4a4 source=ebe1601c784b5e412590e7c6b814854a0f8ef791 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=fc31d3ba16451240b1922fa31261527e656baba005bc3e42aba6de76f685f4a4 source=ebe1601c784b5e412590e7c6b814854a0f8ef791 tree=sha256:a04de6435dde967254bbea1ddaf40fb12d67dcbfdb6a3c2291c8b82efdea4664 witness=sha256:0084940c31cd27c568ed75ae3b333768f4046979115cc13b91aa76716f01daf7 opened=2026-11-19T20:23:21Z closed=2026-11-19T20:30:12Z before=receipt after=check-verifier

**Rows 1 and 7: could-not-run (environment, #6547), not fail.** The witness cells read `fail exit=1` because the runner image's jq stopped the parity oracle before the property under test was observed. A supplemental container re-run used the same image, flags and module cache, outside the bracket after it closed (20:30:26Z-20:37:56Z, no credit). In it, row 1's command prints ok for cmd/deskclose (0.439s), internal/deskkit (402.481s) and internal/deskkit/untrustcorpus. cmd/deskinbox fails only in TestParityWalk and TestParityHTMLLoginShapes, each with `jq: error: scan/2 is not defined at <top-level>, line 34`. Row 7's TestParityWalk fails in all 18 subtests with the same error, so its grep finds no PASS line; the witness hash sha256:e3b0c44298fc is the hash of empty output. The bash parity oracle calls the two-argument scan, which needs jq 1.7 or later, and the image pins jq=1.6-2.1+deb12u3 (images/verify-runner/Dockerfile:85). A supplemental host run on the darwin desk host at the pin used jq 1.8.2, with TMPDIR outside the home, at 20:30:56Z and no credit. There, row 7's test prints `--- PASS: TestParityWalk` and ok for deskinbox. #6547 tracks the image gap (jq-1.6 in the verify-runner container lane).

**Row 9: could-not-run (check-definition, #3481), not pass.** The witness cell reads `pass exit=0`. The row's Expect, though, is that the implementation diff corroborates every routing, and on merged main the command has no diff to read. A supplemental re-run of the same command in the same image (no credit) and a host run both print `consumers: no brief files in the diff against ebe1601c784b5e412590e7c6b814854a0f8ef791 — nothing to corroborate` and exit 0. At this source the row cannot fail, so its exit 0 does not observe the property. Under ruling (a) on medici-finance/assay#4560 (issuecomment-7012397400), the next actor is #3481, which lands before any row-9 amendment. Shape-only pinning was rejected, and no pinned-delivery probe was run.

Row 10 reads the forge with gh on the desk host:


- **Row 10's picked half still reproduces the open defect #4176.** This is supplemental, outside any row, and read-only, using the verifier App's own minted credential, with no credit and no weight in the verdict. The local store's latest record has not changed since 2026-11-13: issue 6114, options 1, 2 and 3 (options_source relay), recommended 1, picked unparsed, ruler driver. The forge gives issue 6114's createdAt as 2026-11-11T14:57:37Z, which equals the record's opened_at. The issue's close comment, posted by the issue-loop role App on 2026-11-13T22:22:23Z, carries a human-decision-v1 block with the same picked and ruling_sha256. The ruling comment whose body hashes to that ruling_sha256 (f15c8f04) begins `milestone-support/07: 1 —`, which names offered option 1. rulingLetterRe (tools/desk/internal/deskkit/decisionrecord.go:312) is byte-unchanged and anchored at the start of the line, so the board-id prefix stops it from matching. #4176 and its contract question #4175 are both open. When row 10 can run, its picked half is expected to fail until #4176 is resolved.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. No fail-first witness is owed, and none was run.

**Risk-bearing value enumeration.** Scope: the delivering diff (PR #2426) and the brief's Deliverables, re-read at ebe1601c784b. Literals: DecisionRecordSchema = "human-decision-v1" (decisionrecord.go:34), DecisionRuler = "driver" (:35), decisionRecordsFile = "decision-records.jsonl" (:48), maxDecisionOptions = 4 (:49), decOptionsHeadingRe (:90), decOptionLineRe (:93), rulingLetterRe (:312), decBriefIDRe (:325), decOptionIDRe = ^[A-D1-4]$ (:745), decSHA256Re (:746), store directory mode 0o700 (:888), and store file mode 0o600 (:895, re-applied at :908). Every literal is on the same line as at the 2026-11-18 pin. The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. Ranking: each value is a constant of a local analytics record that an edit and a redeploy can undo. The ruler role and the store mode guard privacy, and the heading, option-line and ruling grammars decide whether the record measures anything.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it in the container.
RISK-VALUE: DERIVED — local store file mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:895 — owner-only, matching the audit log's own file mode (tools/desk/internal/deskkit/audit.go:354), re-applied at :908.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill never offers more than four options (plugins/assay/skills/ask-decision/SKILL.md:148), and the id grammar at :745 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is #4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:312 — anchored at the start of the ruling while the reply format asks for a board-id prefix; same contract question, #4175, and defect #4176.

**Tool runs after this block was first written** (desk host, in the home, at ebe1601c784b):
- `statusgen verifyrun --bracket-digest --witness docs/streams/desk-supervision/brief-32-human-decision-record.md` ran at 20:40:35Z and exited 0. The newest bracket's line reads `bracket=L902 header=L887 witness=sha256:0084940c31cd27c568ed75ae3b333768f4046979115cc13b91aa76716f01daf7 recorded=sha256:0084940c31cd27c568ed75ae3b333768f4046979115cc13b91aa76716f01daf7 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`, and every earlier bracket in this Evidence also reads verdict=match.
- `statusgen verifyrun --check docs/streams/desk-supervision/brief-32-human-decision-record.md` exited 1 and printed `8 pass, 2 fail, 0 could-not-run/missing (of 10 Verify rows); 0 author-added with no acceptance credit`. --check takes the last witness per row across the whole Evidence, so its tally differs from this block in two places. It reads row 10 from the 2026-11-18 container line, which that block itself recorded as void; this run has no row-10 witness. It also counts row 9's witness pass, which this block classes could-not-run above. Its rows 1 and 7 fail and rows 2-6 and 8 pass are this bracket's witness cells.
- `deskdispatch --check-verifier --root <home> --brief docs/streams/desk-supervision/brief-32-human-decision-record.md` ran at 20:40:50Z with the Evidence edit in place and exited 0. It printed the run fc31d3ba1645 binding at source ebe1601c784b, and the home held only the brief's modification.

**VERIFY: BLOCKED** — 6/10 pass (rows 2, 3, 4, 5, 6, 8, witnessed in the bracket above). Four rows could not run and none failed. Rows 1 and 7 are environment, #6547: jq 1.6 in the verify-runner image lacks scan/2. Row 9 is check-definition, #3481: there is no diff to corroborate on merged main, and per the #4560 (a) ruling #3481 lands before any row-9 amendment. Row 10 is check-definition, #4700: there is no credential path for an admitted forge read under ruling A, and the route is the in-tool read-only verb. Once row 10 can run, its picked half is expected to fail on the open defect #4176 (contract question #4175). (blocker: #6547)

### Non-implementer verifier re-run — 2026-11-24 claude-opus-5-5 (verify-desk dispatch), check:ci rows 1-9 network-off in the pinned verify-runner v1.0.92 container (native arm64) under an admission bracket; row 10 run on the desk host through statusgen verifyrun

Pin: `medici-finance/assay` main `f7e97e6a9e47467a9d9bb117692541dde0f35dc1`. Desk tools v1.0.92 on the host (statusgen v1.0.92, deskdispatch v1.0.92), git 2.56.1, go1.27.4, jq 1.8.2. Run date 2026-11-24 (UTC). Delivering change: PR medici-finance/assay#2426, merged as commit 5655447fe24e, an ancestor of the pin. Since the 2026-11-19 pin ebe1601c784b, tools/desk/internal/deskkit/decisionrecord.go changed in one commit, a3b826a4c9 (Reconcile the queue labels when closing a ruled decision). That commit lets decOptionsHeadingRe also accept a plain `Options:` line. Option and ruling screening now skip HTML comments, fenced samples, block quotes and indented code (VisibleDecisionText). The brief-marker grammar also accepts `decision-gate`. Before the pick is parsed, a ruling that begins with the issue's own board id and a colon has that prefix removed. Over the same range 36 commits touch deskclose, deskinbox, the forge files, the inbox script, the ask-decision skill or the schema doc. Image: ghcr.io/medici-finance/verify-runner:v1.0.92 run by digest sha256:d3d958719dea, shipping go1.27.4 linux/arm64, git 2.56.1, statusgen v1.0.92 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private exec-enabled /tmp tmpfs, uid 501 with a passwd entry mounted read-only, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, HOME=/tmp. The home, its git directory, the receipt, the roster copy and a fresh module cache (filled by the open step) were mounted read-only, and no forge secret was in the environment. Admission: `deskdispatch --check-verifier --root <home> --brief docs/streams/desk-supervision/brief-32-human-decision-record.md` exited 0 before any row (attestation issue medici-finance/assay#7576, run 3f331cdc3542); its post-edit re-run is recorded below.

Attempt accounting. Two attempts, no row run twice for acceptance. Attempt 1: rows 1-9 in one container bracket (opened 17:39:26Z, closed 17:52:31Z; the container ran 17:40:11Z-17:52:13Z). Attempt 2: row 10 on the desk host through `statusgen verifyrun --rows 10`, 17:52:59Z-17:53:07Z. The diagnostic runs below are labelled supplemental and carry no acceptance credit.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route against the implementation diff. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9, witnessed in the container (`statusgen verifyrun --bracket-digest` reports `verdict=match`, span-lines=tree-digest:1,container-image:1,attestation:1):

Tree-Digest: sha256:4658ba1b5b06e4f45dbbc88207aa95ac62c12d294cd5bccdb02b9cb2937c3324
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7576 run=3f331cdc35424862596cc96c3d85b16cfb3c62469340d78c275b403121ce66e6 source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3f331cdc35424862596cc96c3d85b16cfb3c62469340d78c275b403121ce66e6 source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 tree=sha256:4658ba1b5b06e4f45dbbc88207aa95ac62c12d294cd5bccdb02b9cb2937c3324 witness=sha256:731a7cd75090f9019f1ff68ece2e0a062ab28b93255083ea74a53f30dcb7e78b opened=2026-11-24T17:39:26Z closed=2026-11-24T17:52:31Z before=receipt after=check-verifier

Row 10, witnessed on the desk host by `statusgen verifyrun --rows 10` (attempt 2):

Verification-Attestation: medici-finance/assay#7576 run=3f331cdc35424862596cc96c3d85b16cfb3c62469340d78c275b403121ce66e6 source=f7e97e6a9e47467a9d9bb117692541dde0f35dc1 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

**Rows 1 and 7: could-not-run (environment, medici-finance/assay#6547), not fail.** The witness cells read `fail exit=1` because the runner image's jq stopped the parity oracles before the property under test was observed. A supplemental container re-run of row 1's command used the same image, flags and module cache, outside the bracket after it closed (17:52:53Z-18:01:34Z, no credit). It prints ok for cmd/deskclose (0.384s), internal/deskkit (432.977s) and internal/deskkit/untrustcorpus. cmd/deskinbox fails in three tests: TestParityWalk, TestParityHTMLLoginShapes and TestShowScreenOracle. All 24 of its `jq failed: exit status 3` lines carry `jq: error: scan/2 is not defined at <top-level>, line 34`, and no other failure is printed. Row 7's TestParityWalk depends on the same oracle, so its grep finds no PASS line; the witness hash sha256:e3b0c44298fc is the hash of empty output. The bash oracle calls the two-argument scan, which needs jq 1.7 or later, and the image pins jq=1.6-2.1+deb12u3 (images/verify-runner/Dockerfile:85). A supplemental host run on the darwin desk host at the pin used jq 1.8.2, with TMPDIR outside the home, at 17:53:29Z-17:53:56Z and no credit. There, row 7's test prints `--- PASS: TestParityWalk` with all 18 subtests passing, and `go test ./cmd/deskclose/... ./cmd/deskinbox/...` prints ok for both trees. Remaining act: ship jq 1.7 or later in the verify-runner image and move the desk-tools image pin to that build. Next actor: the verify-runner image and desk-tools maintainers. Tracking ref: medici-finance/assay#6547 (jq-1.6 in the verify-runner container lane).

**Row 9: could-not-run (check-definition, medici-finance/assay#5346), not pass.** The witness cell reads `pass exit=0`. The row's Expect, though, is that the implementation diff corroborates every routing, and the bare form names no delivery, so on merged main it has no implementation diff to read. A supplemental host run of the same command at 17:53Z (no credit, with this Evidence edit uncommitted in the tree) exits 0 and prints `summary: 0 corroborated, 0 disproved, 11 unchecked`, each entry marked `unchanged since the merge-base — this branch did not make this claim`. At this source the bare row cannot fail, so its exit 0 does not observe the property. medici-finance/assay#5346 is the open issue for this class, a bare `--consumers` row that passes vacuously once its brief has merged, and it names desk-supervision/32 as an example. A supplemental delivery-pinned probe was run afterwards on the desk host, in the home at the pin, outside the bracket and with no credit (2026-11-24, 21:36:19Z-21:36:23Z): `statusgen --root . --consumers --brief desk-supervision/32 --delivery 5655447fe24e3e4fbe829db67df40d886f2608ff --base f68adb19ca4eecc307b04ebab90b437e39fd47a4` (the delivery's squash commit and its parent) exits 0 and prints `summary: 7 corroborated, 0 disproved, 4 unchecked`. The four unchecked entries are the brief's out-of-scope routings, which no diff can settle. The routings corroborate once the command is pinned to the delivery, and the row as written cannot show it. Remaining act: a Verify-row amendment that pins row 9 to the delivery and its first parent, with an Expect that states the summary and leaves the out-of-scope entries to the reviewer, on its own PR with a `version:` bump. Next actor: the driver, whose merge approves the amendment. Tracking ref: medici-finance/assay#5346.

**Row 10: could-not-run (check-definition, medici-finance/assay#6991), not pass.** The witness cell reads `pass exit=0`, and statusgen decided the exit status alone (`expect: exit-status only`). The row's Expect is two equal timestamps and a matching picked, and the run did not observe either. Since medici-finance/assay#6773 (statusgen v1.0.87) every admitted row runs with a fresh, empty HOME. The record store the row tails is absent there, and gh finds no credential, so neither timestamp is printed. The final jq reads empty input and exits 0, which makes the command exit 0. A supplemental reproduction of the row's command under an empty HOME (17:53Z, no credit) exits 0 and prints only `tail: <empty home>/.config/assay/decision-records.jsonl: No such file or directory` and gh's request to authenticate. The row has two gaps, a forge read and a host-state read. Ruling A on medici-finance/assay#4700 (issuecomment-6640064366) settles the forge half: no credential goes in a row, and a forge read goes through the in-tool read-only verb. At the pin that verb is `statusgen rowread`, which allows only the `comments` read kind (statusgen/rowread.go:56) and prints no comment body, so it cannot yet print the issue's createdAt or the close comment's `human-decision-v1` block. The store half is the class that medici-finance/assay#6991 (desk-supervision/31 row 10) and medici-finance/assay#7086 (desk-supervision/33 row 9) put to the driver, a host-state row that reads `~/.config` under an admitted empty HOME. Neither ruling is recorded yet, and neither issue names this row. medici-finance/assay#7103 does not cover it either: its act gives admitted host rows a read-only roster, which supplies neither the record store nor a forge read. This row's amendment is put to the driver on medici-finance/assay#6991, the same-class decision for desk-supervision/31 row 10, where this instance is reported (2026-11-24). Remaining act: a driver Verify-row amendment of row 10 that reads the newest record through an input the admitted environment carries (decided the same way as the medici-finance/assay#6991 ruling) and reads the issue's createdAt and its close comment through the read-only verb under ruling A on medici-finance/assay#4700, widening that verb's read kinds first if the amended row needs them, keeping the Expect, on its own PR with a `version:` bump. Next actor: the driver. Tracking ref: medici-finance/assay#6991.

- **Row 10's picked half: the pinned source now strips the board-id prefix behind medici-finance/assay#4176.** This is supplemental, outside any row, and read-only, with no forge read and no credit. Since a3b826a4c9, the pick parser removes a leading `<board id>:` from the ruling when the issue body names that board id in its decision marker (decisionrecord.go:546-550 in ParseRulingPick, which calls parseDecisionBrief, defined at :397). The 2026-11-19 failing shape, a ruling that begins `milestone-support/07: 1 —`, then begins with the offered id that rulingLetterRe (:339) matches. No record written by a build that contains a3b826a4c9 was read. The local store's latest record (2026-11-22) came from an earlier build and reads picked unparsed with no options parsed. Whether medici-finance/assay#4176 is resolved is for its owner to confirm on a record written after a3b826a4c9.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. No fail-first witness is owed, and none was run.

**Risk-bearing value enumeration.** Scope: the delivering diff (PR medici-finance/assay#2426) and the brief's Deliverables, re-read at f7e97e6a9e47 together with a3b826a4c9. Literals: DecisionRecordSchema = "human-decision-v1" (decisionrecord.go:34), DecisionRuler = "driver" (:35), decisionRecordsFile = "decision-records.jsonl" (:48), maxDecisionOptions = 4 (:49), decOptionsHeadingRe = (?i)^[ \t]*(?:#{1,6}[ \t]*Options?\b|Options?:[ \t]*$) (:90, widened by a3b826a4c9 to accept a plain `Options:` line), decOptionLineRe (:93), rulingLetterRe (:339), decisionBriefLineRe (:350, now also `decision-gate`), decBriefIDRe (:352), decOptionIDRe = ^[A-D1-4]$ (:782), decSHA256Re (:783), store directory mode 0o700 (:925), and store file mode 0o600 (:932, re-applied at :945). The schema, ruler, file name, option cap, option-line, ruling-letter, id and hash literals are byte-unchanged since ebe1601c784b; only their line numbers moved. The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. Ranking: each value is a constant of a local analytics record that an edit and a redeploy can undo. The ruler role and the store mode guard privacy, and the heading, option-line and ruling grammars decide whether the record measures anything.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it in the container.
RISK-VALUE: DERIVED — local store file mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:932 — owner-only, matching the audit log's own file mode (tools/desk/internal/deskkit/audit.go:354), re-applied at :945.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill never offers more than four options (plugins/assay/skills/ask-decision/SKILL.md:185), and the id grammar at :782 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is medici-finance/assay#4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:339 — still anchored at the start of the ruling; since a3b826a4c9 the board-id prefix is removed before it runs, but only when the issue body carries the decision marker. Same contract question, medici-finance/assay#4175, and defect medici-finance/assay#4176.

**Tool runs after this block was first written** (desk host, in the home, at f7e97e6a9e47):
- `statusgen verifyrun --bracket-digest --witness docs/streams/desk-supervision/brief-32-human-decision-record.md` ran at 18:02:23Z and exited 0. The newest bracket's line reads `bracket=L958 header=L943 witness=sha256:731a7cd75090f9019f1ff68ece2e0a062ab28b93255083ea74a53f30dcb7e78b recorded=sha256:731a7cd75090f9019f1ff68ece2e0a062ab28b93255083ea74a53f30dcb7e78b verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`, and every earlier bracket in this Evidence also reads verdict=match.
- `statusgen verifyrun --check docs/streams/desk-supervision/brief-32-human-decision-record.md` exited 1 and printed `8 pass, 2 fail, 0 could-not-run/missing (of 10 Verify rows); 0 author-added with no acceptance credit`. It takes the last witness per row: rows 1-9 from this bracket and row 10 from this block's host witness. It counts rows 9 and 10 as their witness pass, while this block classes both could-not-run above, because neither exit 0 observed the row's Expect.
- `deskdispatch --check-verifier --root <home> --brief docs/streams/desk-supervision/brief-32-human-decision-record.md` ran at 18:04:10Z with the Evidence edit in place and exited 0. It printed the run 3f331cdc3542 binding at source f7e97e6a9e47, and the home held only the brief's modification.

**VERIFY: BLOCKED** — 6/10 pass (rows 2, 3, 4, 5, 6, 8, witnessed in the container bracket above). Four rows could not run and none failed. Rows 1 and 7 are environment: jq 1.6 in the verify-runner image lacks scan/2, and on the desk host with jq 1.8.2 both pass; the image and desk-tools maintainers ship jq 1.7 or later in the image (medici-finance/assay#6547). Row 9 is check-definition: the bare `--consumers` form has no implementation diff to read on merged main; the driver amends the row to pin its delivery (medici-finance/assay#5346). Row 10 is check-definition: its exit 0 observed nothing, because an admitted row has an empty HOME and, under ruling A on medici-finance/assay#4700, no forge credential; the driver amends the row to read the record through an admitted input and the forge through the read-only verb (medici-finance/assay#6991). The single blocker ref below covers rows 1 and 7 only. (blocker: medici-finance/assay#6547)

### Non-implementer verifier re-run — 2026-12-05 claude-opus-5-5 (verify-desk dispatch), check:ci rows 1-9 network-off in the pinned verify-runner v1.0.98 container (native arm64) under an admission bracket; row 10 run on the desk host through statusgen verifyrun

Pin: `medici-finance/assay` main `9354d68a5d0cb8e26811f9d399d1569fce5c2370`. Desk tools v1.0.98 on the host (statusgen v1.0.98, deskdispatch v1.0.98), git 2.56.1, go1.27.4, jq 1.8.2. Run date 2026-12-05 (UTC). Delivering change: PR medici-finance/assay#2426, merged as commit 5655447fe24e (parent f68adb19ca4e), an ancestor of the pin. Since the 2026-11-24 pin f7e97e6a9e47 (1590 commits), tools/desk/internal/deskkit/decisionrecord.go changed in two commits, ac76b06f13 and 2e464724fc (deskinbox decision screening and the risk-veto floor). They add ParseDecisionOptionsControlOnly, route option parsing through one parser with a selectable cleaner, and make the default cleaner also drop format (Cf) characters; the old control-only cleaner is kept for the control path. Every literal named in the enumeration below is byte-unchanged; only line numbers moved. Over the same range 15 commits touch deskclose, deskinbox, decisionrecord.go or the ask-decision skill. Image: ghcr.io/medici-finance/verify-runner:v1.0.98 run by digest sha256:0355cf391177, shipping go1.27.4 linux/arm64, git 2.56.1, statusgen v1.0.98 and `jq-1.6`. Container flags: `--network none`, read-only root, all capabilities dropped, no-new-privileges, a private exec-enabled /tmp tmpfs, uid 501 with a passwd entry mounted read-only, GOPROXY=off, GOFLAGS=-mod=readonly, GOTOOLCHAIN=local, KUBECONFIG=/dev/null, HOME=/tmp and GOCACHE=/tmp/go-build (the build cache moved onto the tmpfs, medici-finance/assay#8422). The home, its git directory, the receipt, the history pack, the roster copy and a fresh module cache (filled by the open step) were mounted read-only, and no forge secret was in the environment. Admission: deskdispatch --check-verifier against the home for this brief exited 0 before any row (attestation issue medici-finance/assay#8441, run 394d035e71b7); its post-edit re-run is recorded below.

Attempt accounting. Two attempts, no row run twice for acceptance; both are uncredited (credit-unchecked) until the desk lands this Evidence. Attempt 1: rows 1-9 in one container bracket (opened 01:00:05Z, closed 01:19:04Z; the container ran 01:11:14Z-01:18:47Z). Attempt 2: row 10 on the desk host through `statusgen verifyrun --rows 10`, 01:20:57Z-01:21:04Z. The diagnostic runs below are labelled supplemental and carry no acceptance credit.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route against the implementation diff. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Rows 1-9, witnessed in the container (`statusgen verifyrun --bracket-digest` reports `verdict=match`, span-lines=tree-digest:1,container-image:1,attestation:1):

Tree-Digest: sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8441 run=394d035e71b73b26f0427e5e3a3cb1d9589b29f8b94ad4c2e85876cbcb361c7b source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=394d035e71b73b26f0427e5e3a3cb1d9589b29f8b94ad4c2e85876cbcb361c7b source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 tree=sha256:3ec1ad2776cbab2990fffeb026c2475f3855e315d525104eaf9d81e85b21858e witness=sha256:6185febd57f196265c8315295070b481bbdd301d842465368394632c064c0737 opened=2026-12-05T01:00:05Z closed=2026-12-05T01:19:04Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Row 10, witnessed on the desk host by `statusgen verifyrun --rows 10` (attempt 2):

Verification-Attestation: medici-finance/assay#8441 run=394d035e71b73b26f0427e5e3a3cb1d9589b29f8b94ad4c2e85876cbcb361c7b source=9354d68a5d0cb8e26811f9d399d1569fce5c2370 brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

**Rows 1 and 7: could-not-run (environment, medici-finance/assay#6547), not fail.** The witness cells read `fail exit=1` because the runner image's jq stopped the parity oracles before the property under test was observed. A supplemental container re-run of the cmd/deskclose and cmd/deskinbox trees of row 1's command used the same image, flags and module cache, outside the bracket after it closed (01:19:15Z-01:20:39Z, no credit). It prints ok for cmd/deskclose. cmd/deskinbox fails in seven tests: TestParityWalk, TestShowRiskVetoParity, TestShowFormatCharKeysParity, TestShowFormatOnlyRepostMovesAnchor, TestShowRiskVetoFloor, TestParityHTMLLoginShapes and TestShowScreenOracle. All 311 of its `jq failed` lines carry `jq: error: scan/2 is not defined at <top-level>, line 83`, and no other failure is printed. Row 7's TestParityWalk depends on the same oracle, so its grep finds no PASS line; the witness hash sha256:e3b0c44298fc is the hash of empty output. The inbox script calls the two-argument scan, which needs jq 1.7 or later, and the image still pins jq=1.6-2.1+deb12u3 (images/verify-runner/Dockerfile:85). A supplemental host run on the darwin desk host at the pin used jq 1.8.2, an empty scratch HOME and a TMPDIR outside the home, at 01:20:47Z-01:31:00Z with no credit. There, row 1's full command exits 0 and prints ok for cmd/deskclose, cmd/deskinbox, internal/deskkit (579.975s) and internal/deskkit/untrustcorpus with no jq failure, and row 7's test prints `--- PASS: TestParityWalk` with all 18 subtests passing. Remaining act: ship jq 1.7 or later in the verify-runner image and move the desk-tools image pin to that build. Next actor: the verify-runner image and desk-tools maintainers. Tracking ref: medici-finance/assay#6547 (jq-1.6 in the verify-runner container lane), still open.

**Row 9: could-not-run (check-definition, medici-finance/assay#5346), not pass.** The witness cell reads `pass exit=0`. The row's Expect is that the implementation diff corroborates every routing, and the bare form names no delivery, so on merged main it has no implementation diff to read. A supplemental host run of the same command in the home at 01:21:28Z (no credit, with the row 10 witness uncommitted in the tree) exits 0 and prints `summary: 0 corroborated, 0 disproved, 11 unchecked, 0 brief(s) claiming nothing`. At this source the bare row cannot fail, so its exit 0 does not observe the property. A supplemental delivery-pinned probe in the same minute, `statusgen --root . --consumers --brief desk-supervision/32 --delivery 5655447fe24e3e4fbe829db67df40d886f2608ff --base f68adb19ca4eecc307b04ebab90b437e39fd47a4` (the delivery's squash commit and its parent), exits 0 and prints `summary: 7 corroborated, 0 disproved, 4 unchecked, 0 brief(s) claiming nothing`, the same counts as on 2026-11-24. The four unchecked entries are the brief's out-of-scope routings, which no diff can settle. Remaining act: a Verify-row amendment that pins row 9 to the delivery and its first parent, with an Expect that states the summary and leaves the out-of-scope entries to the reviewer, on its own PR with a `version:` bump. Next actor: the driver, whose merge approves the amendment. Tracking ref: medici-finance/assay#5346, still open.

**Row 10: could-not-run (check-definition, medici-finance/assay#6991), not pass.** The witness cell reads `pass exit=0`, and statusgen decided the exit status alone (`expect: exit-status only`). The row's Expect is two equal timestamps and a matching picked, and the run did not observe either. Every admitted row runs with a fresh, empty HOME, so the record store the row tails is absent there and gh has no credential; the final jq reads empty input and exits 0. Nothing in that path changed since the 2026-11-24 block, which recorded the empty-HOME reproduction. This run did not repeat it, because the local guard refused a reproduction that calls gh outside the sanctioned credential path (recorded under Tool runs below). Ruling A on medici-finance/assay#4700 settles the forge half: no credential goes in a row, and a forge read goes through the in-tool read-only verb, which at the pin still cannot print an issue's createdAt or a comment body. The store half is the host-state class put to the driver on medici-finance/assay#6991, where this row's instance was reported on 2026-11-24. That issue is still open with no ruling recorded. Remaining act: a driver Verify-row amendment of row 10 that reads the newest record through an input the admitted environment carries (decided the same way as the medici-finance/assay#6991 ruling) and reads the issue's createdAt and its close comment through the read-only verb under ruling A on medici-finance/assay#4700, widening that verb's read kinds first if the amended row needs them, keeping the Expect, on its own PR with a `version:` bump. Next actor: the driver. Tracking ref: medici-finance/assay#6991.

- **Row 10's property, read by hand.** This is supplemental, outside any row, with no credit; the forge reads used the verifier's own read-only role credential. The local record store holds 76 lines, file mode 0600. Its newest record is for issue medici-finance/assay#8380: opened_at 2026-12-04T09:34:12Z, and the forge reports that issue's createdAt as 2026-12-04T09:34:12Z, so the timestamp half holds for this record. The record reads options [] (options_source body), recommended none, picked unparsed, picked_via direct, and the close comment's human-decision-v1 block carries the same values. The cited ruling's first line is `Ruling: A.`. The ask, in the issue body and in its comment, offered no Options heading and no lettered options, only numbered fix lists. With no offered id there is nothing for a letter to resolve against, so picked unparsed is the recorder's documented outcome here, and this record can neither show nor refute the picked half. Whether a ruling letter should be recorded when the ask offered no lettered options belongs to the open label-contract question medici-finance/assay#4175 (defect medici-finance/assay#4176; both still open). The board-id prefix strip now sits at decisionrecord.go:574-576 in parseRulingPick; no record in the store exercises it.

**Fail-first.** No Verify row carries a risk-bearing, live, mutating or end-to-end tag, and all four risk answers are no. Both attempts ran with `--fail-first --delivering-commit 5655447fe24e3e4fbe829db67df40d886f2608ff`, and statusgen printed `no risk-bearing row among the selected rows; every row is recorded not-selected at base`, so every Base cell reads not-selected. No fail-first witness is owed.

**Risk-bearing value enumeration.** Scope: the delivering diff (PR medici-finance/assay#2426) and the brief's Deliverables, re-read at 9354d68a5d0c together with ac76b06f13 and 2e464724fc. Literals: DecisionRecordSchema = "human-decision-v1" (decisionrecord.go:34), DecisionRuler = "driver" (:35), decisionRecordsFile = "decision-records.jsonl" (:48), maxDecisionOptions = 4 (:49), decOptionsHeadingRe = (?i)^[ \t]*(?:#{1,6}[ \t]*Options?\b|Options?:[ \t]*$) (:90), decOptionLineRe (:93), rulingLetterRe (:367), decisionBriefLineRe (:378), decBriefIDRe (:380), decOptionIDRe = ^[A-D1-4]$ (:810), decSHA256Re (:811), store directory mode 0o700 (:953), and store file mode 0o600 (:960, re-applied at :973). All are byte-unchanged since f7e97e6a9e47; only their line numbers moved. The trigger fires because the delivering diff touches tools/desk/internal/deskkit/. Ranking: each value is a constant of a local analytics record that an edit and a redeploy can undo. The ruler role and the store mode guard privacy, and the heading, option-line and ruling grammars decide whether the record measures anything.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it in the container.
RISK-VALUE: DERIVED — local store file mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:960 — owner-only, matching the audit log's own file mode (tools/desk/internal/deskkit/audit.go:354), re-applied at :973.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill never offers more than four options (plugins/assay/skills/ask-decision/SKILL.md:186), and the id grammar at :810 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:93, with decOptionsHeadingRe @ :90 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is medici-finance/assay#4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:367 — still anchored at the start of the ruling, after the board-id prefix is removed (:574-576) when the issue body carries the decision marker. Same contract question, medici-finance/assay#4175, and defect medici-finance/assay#4176.

**Tool runs after this block was first written** (desk host, in the home, at 9354d68a5d0c):
- `statusgen verifyrun --close-bracket` ran at 01:19:04Z with cwd the home and exited 0, and `statusgen verifyrun --bracket-digest` on the scratch witness exited 0 with verdict=match before the witness was copied here.
- `statusgen verifyrun --bracket-digest` on this brief ran at 01:32:47Z and exited 0. The newest bracket's line reads `bracket=L1017 header=L1002 witness=sha256:6185febd57f196265c8315295070b481bbdd301d842465368394632c064c0737 recorded=sha256:6185febd57f196265c8315295070b481bbdd301d842465368394632c064c0737 verdict=match span-lines=tree-digest:1,container-image:1,attestation:1`, and both earlier brackets in this Evidence also read verdict=match.
- `statusgen verifyrun --check` on this brief exited 1 and printed `8 pass, 2 fail, 0 could-not-run/missing (of 10 Verify rows); 0 author-added with no acceptance credit`. It takes the last witness per row: rows 1-9 from this bracket and row 10 from this block's host witness. It counts rows 9 and 10 as their witness pass, while this block classes both could-not-run above, because neither exit 0 observed the row's Expect.
- deskdispatch --check-verifier against the home for this brief ran at 01:32:47Z and 01:35:39Z with the Evidence edit in place and exited 0 both times; it was run once more after this block's last edit, and that result is in the verifier's dispatch report. It printed the run 394d035e71b7 binding at source 9354d68a5d0c, and the home held only the brief's modification.
- One supplemental reproduction was refused by the local write guard and not retried: re-running row 10's command under an empty scratch HOME, which calls gh with no role credential. The same guard also refused a shell command that wrote this block's draft prose to scratch, because the prose named credential words; as the refusal directs, the draft was written to a file without the shell. No other guard refusal occurred.

**VERIFY: BLOCKED** — 6/10 pass (rows 2, 3, 4, 5, 6, 8, witnessed in the container bracket above). Four rows could not run and none failed. Rows 1 and 7 are environment: jq 1.6 in the verify-runner v1.0.98 image lacks scan/2, and on the desk host with jq 1.8.2 both pass; the image and desk-tools maintainers ship jq 1.7 or later in the image (medici-finance/assay#6547). Row 9 is check-definition: the bare `--consumers` form has no implementation diff to read on merged main, while the delivery-pinned form corroborates 7 of 11 routings with 0 disproved; the driver amends the row to pin its delivery (medici-finance/assay#5346). Row 10 is check-definition: its exit 0 observed nothing, because an admitted row has an empty HOME and, under ruling A on medici-finance/assay#4700, no forge credential; the driver amends the row to read the record through an admitted input and the forge through the read-only verb (medici-finance/assay#6991). The single blocker ref below covers rows 1 and 7 only. (blocker: medici-finance/assay#6547)

### Non-implementer verifier re-run — 2026-12-18 claude-opus-5-5 (verify-desk dispatch), rows 1-10 network-off in the pinned verify-runner v1.0.104 container (native arm64) under an admission bracket

Tree-Digest: sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:3c2a7f823efd8df887d5141dbbccf5a698b4f70a6e36342f82bb8cd7269fb1ed
Verification-Attestation: medici-finance/assay#9236 run=16927558db59d334d9a24dbacefc3ee9ce953467abd1172863b408d119d2cb21 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=16927558db59d334d9a24dbacefc3ee9ce953467abd1172863b408d119d2cb21 source=6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe tree=sha256:9b7bdd015326d488fa4b5033e3b693f2c82a00af6a85e9437c67ab5131dd25af witness=sha256:8b4a1d385174245e6677f82eea91201eb78c4cc2946eb5cb8512ea6cbe80a1d5 opened=2026-12-18T19:33:17Z closed=2026-12-18T20:07:08Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Pin: medici-finance/assay main 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe, admitted under attestation medici-finance/assay#9236 (run 16927558db59, model claude-opus-5-5, tier strong). Desk tools v1.0.104 on the host and in the image. The runner image is ghcr.io/medici-finance/verify-runner, pinned by digest sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5 (jq 1.6, go1.27.4 linux/arm64, no gh). It ran with --pull never, --network none, --read-only, a tmpfs scratch mount holding HOME and GOCACHE, and every flag the open step printed: the module cache (sha256:3c2a7f823efd), the roster copy (sha256:f95257488efc), the admitted git history (sha256:be809a70b97d) and --user. Run date 2026-12-18 (UTC). The delivering change is PR medici-finance/assay#2426, merged as commit 5655447fe24e (parent f68adb19ca4e), an ancestor of the pin.

Grading follows docs/brief-rules.md §37 (medici-finance/assay#9230): the witness grade binds, and the cause of a fail is context, never a regrade.

Attempt accounting. One attempt: rows 1-10 in one container bracket (opened 19:33:17Z, closed 20:07:08Z; the container ran 19:54:40Z-20:05:30Z). It is uncredited (credit-unchecked): `--credit` on the scratch witness printed `credit=could-not-check` because that file is outside a git work tree. The desk reads credit after landing. Before the bracket opened, a first open step at 19:26Z wrote no receipt and ran no row. It refused with `--git-history: gitcore: invalid history pack: open <shared object store>/pack-a51c9d5eb035bb525eedaf9a925b47d2e47b52a8.pack: no such file or directory`. The shared object store had been repacked at the same minute. The same command was issued again with new, empty output paths, and it opened.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route against the implementation diff. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Per row, as the witness above grades it and `statusgen verifyrun --check` reads it:

- Rows 2, 3, 4, 5, 6 and 8: pass, exit 0, each printing its named --- PASS line.
- Row 1: could-not-run. The witness timed out at the 10m per-row limit and produced no verdict. As context only: four verifier brackets were running on this host at the same time, and row 1's scope includes the cmd/deskinbox tree, where row 7 fails in this image. A completed row 1 in this image would be expected to fail on the same jq gap, but this run did not observe that.
- Row 7: fail, exit 1. The grep found no PASS line. As context only: a supplemental probe in the same image with the same flags, outside the closed bracket (20:07:30Z-20:08:39Z, no credit), shows the cause. jq reports `jq-1.6`, and TestParityWalk fails in its bash-oracle subtests with `jq: error: scan/2 is not defined`. The image's jq predates scan/2, which the parity oracle uses. This is the environment defect medici-finance/assay#6547, and it is unchanged in this pinned image.
- Row 9: pass, exit 0. Verify-row amendment request (standing, medici-finance/assay#5346): the bare form names no delivery, so on merged main it has no implementation diff to corroborate. A supplemental host run of the same command in the home at 20:09Z (no credit) exits 0 and prints `consumers: no brief files in the diff against 6c9b2bdfe7d7c407aa79d017c1284f3ea9eb0bbe — nothing to corroborate`.
- Row 10: pass, exit 0. statusgen decided the exit status alone (`expect: exit-status only`). Verify-row amendment request (standing, medici-finance/assay#6991): in the container HOME is an empty tmpfs, so there is no record store to tail, the image has no gh, and the final jq reads empty input and exits 0. The run observed neither the timestamp half nor the picked half. The row needs the desk host and a forge read, and the dispatch named no host lane, so no host run was made. Commit ab30083792 (2026-12-14, medici-finance/assay#8949) changed how a `Ruling: <id>.` first line resolves on a human-decided close, which bears on the picked-half defect medici-finance/assay#4176. This run did not check it against a real record.

**Fail-first.** All four risk answers are no and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is owed and none was run.

**Risk-bearing value enumeration.** Scope: the delivering diff (PR medici-finance/assay#2426) and the brief's Deliverables, re-read at 6c9b2bdfe7d7. Literals: DecisionRecordSchema = "human-decision-v1" (tools/desk/internal/deskkit/decisionrecord.go:34), DecisionRuler = "driver" (:35), decisionRecordsFile = "decision-records.jsonl" (:48), maxDecisionOptions = 4 (:49), decOptionsHeadingRe (:94), decOptionLineRe (:97), rulingLetterRe (:450), decOptionIDRe = ^[A-D1-4]$ (:929), store directory mode 0o700 (:1072) and store file mode 0o600 (:1079, re-applied at :1092). Ranked by irreversibility: the ruler literal and the file mode govern what can leak (a login in a public close comment cannot be unpublished by a redeploy); the option and ruling grammars govern analysis correctness and are reversible by an edit and a re-parse; the schema and file names rank last.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it in the container.
RISK-VALUE: DERIVED — local store file mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:1079 — owner-only, the same mode as the audit log's own file (tools/desk/internal/deskkit/audit.go:354), re-applied at :1092.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill never offers more than four options (plugins/assay/skills/ask-decision/SKILL.md:186), and the id grammar at :929 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:97, with decOptionsHeadingRe @ :94 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is medici-finance/assay#4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:450 — anchored at the start of the ruling; the same contract question, medici-finance/assay#4175, and defect medici-finance/assay#4176.

**Tool runs.** `statusgen verifyrun --close-bracket` exited 0 at 20:07:08Z, and `statusgen verifyrun --bracket-digest` on the scratch witness exited 0 with verdict=match and span-lines=tree-digest:1,container-image:1,attestation:1 before the witness was copied here. On this brief it reports `bracket=L1075 header=L1059 … verdict=match`. `statusgen verifyrun --check` on this brief exited 2 and printed `8 pass, 1 fail, 1 could-not-run/missing (of 10 Verify rows); 0 author-added with no acceptance credit`. deskdispatch --check-verifier against the home exited 0 before any row and again after this block was written.

**VERIFY: FAIL** — 8/10 pass, 1 fail, 1 could-not-run, matching `statusgen verifyrun --check`. Row 7 fails in the admitted container: its witness reads fail exit=1, and the cause is the image's jq 1.6, which lacks scan/2 (environment, medici-finance/assay#6547). Row 1 could not run: the witness timed out at 10m with no verdict. Rows 9 and 10 pass on their witness exit status, and both carry standing Verify-row amendment requests (medici-finance/assay#5346, medici-finance/assay#6991), because neither exit 0 observes its row's Expect. The brief stays `implemented`. (blocker: medici-finance/assay#6547)

### Non-implementer verifier re-run — 2026-12-20 claude-opus-5-5 (verify-desk dispatch), rows 1-9 network-off in the pinned verify-runner v1.0.104 container (native arm64) under an admission bracket; row 10 held (it needs the desk host and a forge read)

Tree-Digest: sha256:0b655944ede2f424b195958c05d8e6ae293e366074c18ba2ccec7f0633e9924b
Container-Image: sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5
Module-Cache: sha256:fa061f93bab3c7bbb108068bea51d4d8e3eb51221990e012a2593ed34fe6c7ff
Verification-Attestation: medici-finance/assay#9433 run=acbcf4baf87ce5c19f7d17b0c8a806701e433e1375e3ed48bd7fc22b8ffed475 source=1b51cc91c062feaf67deee732e5e70b4e2db36dd brief=docs/streams/desk-supervision/brief-32-human-decision-record.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=acbcf4baf87ce5c19f7d17b0c8a806701e433e1375e3ed48bd7fc22b8ffed475 source=1b51cc91c062feaf67deee732e5e70b4e2db36dd tree=sha256:0b655944ede2f424b195958c05d8e6ae293e366074c18ba2ccec7f0633e9924b witness=sha256:4729f0225138aaa0344d361a468bbbbcb04e188b582cf444f75cb1cfbfd7ba16 opened=2026-12-20T00:10:50Z closed=2026-12-20T00:34:30Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

Pin: medici-finance/assay main 1b51cc91c062feaf67deee732e5e70b4e2db36dd, admitted under attestation medici-finance/assay#9433 (run acbcf4baf87c, model claude-opus-5-5, tier strong). This is a wake re-verify; the trigger is an input change in tools/desk/README.md. Desk tools v1.0.104 on the host and in the image. The runner image is ghcr.io/medici-finance/verify-runner, pinned by digest sha256:41fdda8a038ceed37bcc8344ffc3b9c08b66e803d7527a3faa77ec69e1f44ae5 (jq 1.6, linux/arm64, no gh). It ran with --pull never, --network none, --read-only, a tmpfs scratch mount holding HOME and GOCACHE, and every flag the open step printed: the module cache (sha256:fa061f93bab3), the roster copy (sha256:f95257488efc), the admitted git history (sha256:629c08cc41e6) and --user. Run date 2026-12-20 (UTC). The delivering change is PR medici-finance/assay#2426, merged as commit 5655447fe24e, an ancestor of the pin.

Grading follows docs/brief-rules.md §37 (medici-finance/assay#9230): the witness grade binds, and the cause of a fail is context, never a regrade. Every row was run fresh in this dispatch; no grade is carried from the 2026-12-18 run.

Attempt accounting. One attempt: rows 1-9 in one container bracket (opened 00:10:50Z, closed 00:34:30Z; the container ran 00:19:59Z-00:32:38Z), selected with --rows 1,2,3,4,5,6,7,8,9 and a per-row --timeout of 30m in place of the 10m default. The longer limit was set before the run, because row 1 timed out at 10m on 2026-12-18 while other verifier brackets shared this host; it was not a re-run. Row 10 was left out of the container run by that --rows filter (see row 10 below). The attempt is credited: after landing, `statusgen verifyrun --bracket-digest --witness docs/streams/desk-supervision/brief-32-human-decision-record.md --credit --source 1b51cc91c062feaf67deee732e5e70b4e2db36dd` printed `credit=credited` for this bracket.

Expected before any run (taken from the brief, not from the code): row 1 exits 0 for all three package trees. Rows 2-8 each print their named --- PASS line. Row 9 corroborates every fixed-here route against the implementation diff. In row 10, the latest record's opened_at equals the issue's forge createdAt, and the close comment's block has a picked that matches the first line of the cited ruling.

Per row, as the witness above grades it:

- Rows 2, 3, 4, 5, 6 and 8: pass, exit 0, each printing its named --- PASS line.
- Row 1: fail, exit 1. The row completed inside the 30m limit. As context only: a supplemental probe in the same image with the same flags, outside the closed bracket (00:34:40Z-00:39:58Z, no credit), shows tools/desk/internal/deskkit and tools/desk/cmd/deskclose `ok`, and tools/desk/cmd/deskinbox FAIL. Seven deskinbox tests fail (TestParityWalk, TestShowScreenOracle, TestShowRiskVetoParity, TestShowRiskVetoFloor, TestShowFormatOnlyRepostMovesAnchor, TestShowFormatCharKeysParity, TestParityHTMLLoginShapes), and the run prints `jq: error: scan/2 is not defined` 314 times; the image reports `jq-1.6`. The bash parity oracle uses scan/2, which jq 1.6 lacks. This is the environment defect medici-finance/assay#6547, unchanged in this pinned image. A supplemental host run of go test on tools/desk/cmd/deskinbox with jq 1.8.2 (00:40:28Z, no credit) prints `ok`.
- Row 7: fail, exit 1. The grep found no PASS line. As context only: the same probe shows TestParityWalk failing on the same jq scan/2 error, so the bash oracle the test compares against never produced output. The obligation (the lifted parse renders byte-identically to the oracle) was not observed failing; the oracle could not run. Environment, medici-finance/assay#6547. TestParityWalk passes in the supplemental host deskinbox run above.
- Row 9: pass, exit 0, as the witness grades it (§37: the witness grade binds). As context only, not a regrade: the command cannot fail on merged main, so the row is uncovered (check-definition). The bare form names no delivery, so there is no implementation diff to corroborate. A supplemental host run of the same command in the home at 00:37:45Z (no credit) exits 0 and prints `consumers: no brief files in the diff against 1b51cc91c062feaf67deee732e5e70b4e2db36dd — nothing to corroborate`. The standing Verify-row amendment request is medici-finance/assay#5346.
- Row 10: could-not-run, with no witness verdict. It needs the desk host's record store and a forge read, and the dispatch named no host lane, so it was excluded from the container run by the --rows filter and no host run was made. The admitted container also has an empty HOME and no gh, so its exit 0 would observe neither half of the row's Expect. The standing Verify-row amendment request is medici-finance/assay#6991.

**Fail-first.** All four risk answers are no and no Verify row carries a risk-bearing, live, mutating or end-to-end tag, so no fail-first witness is owed and none was run.

**Risk-bearing value enumeration.** Scope: the delivering diff (PR medici-finance/assay#2426) and the brief's Deliverables, re-read at 1b51cc91c062. Literals: DecisionRecordSchema = "human-decision-v1" (tools/desk/internal/deskkit/decisionrecord.go:34), DecisionRuler = "driver" (:35), decisionRecordsFile = "decision-records.jsonl" (:48), maxDecisionOptions = 4 (:49), decOptionsHeadingRe (:94), decOptionLineRe (:97), rulingLetterRe (:450), decOptionIDRe = ^[A-D1-4]$ (:929), store directory mode 0o700 (:1072) and store file mode 0o600 (:1079, re-applied at :1092). Ranked by irreversibility: the ruler literal and the file mode govern what can leak (a login in a public close comment cannot be unpublished by a redeploy); the option and ruling grammars govern analysis correctness and are reversible by an edit and a re-parse; the schema and file names rank last.

RISK-VALUE: DERIVED — DecisionRuler = "driver" @ tools/desk/internal/deskkit/decisionrecord.go:35 — the must-not-collect contract makes the ruler a role, never a login; rows 4 and 5 pass on it in the container.
RISK-VALUE: DERIVED — local store file mode = 0o600 @ tools/desk/internal/deskkit/decisionrecord.go:1079 — owner-only, the same mode as the audit log's own file (tools/desk/internal/deskkit/audit.go:354), re-applied at :1092.
RISK-VALUE: DERIVED — maxDecisionOptions = 4 @ tools/desk/internal/deskkit/decisionrecord.go:49 — the ask-decision skill never offers more than four options (plugins/assay/skills/ask-decision/SKILL.md:186), and the id grammar at :929 can express only four ids.
RISK-VALUE: NAMED, NOT DERIVED — decOptionLineRe = ^(?:[-*][ \t]*)?(?:\*\*)?[A-Da-d1-4][.)][ \t] @ tools/desk/internal/deskkit/decisionrecord.go:97, with decOptionsHeadingRe @ :94 — kept equal to the bash oracle, but no spec fixes the label shape; the open contract question is medici-finance/assay#4175.
RISK-VALUE: NAMED, NOT DERIVED — rulingLetterRe = ^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-]) @ tools/desk/internal/deskkit/decisionrecord.go:450 — anchored at the start of the ruling; the same contract question, medici-finance/assay#4175, and defect medici-finance/assay#4176.

**Tool runs.** `statusgen verifyrun --close-bracket` exited 0 at 00:34:30Z, and `statusgen verifyrun --bracket-digest` on the scratch witness exited 0 with verdict=match and span-lines=tree-digest:1,container-image:1,attestation:1 before the witness was copied here. On this brief it reports `bracket=L1126 header=L1111 … verdict=match`. `statusgen verifyrun --check` on this brief exited 1 and printed `8 pass, 2 fail, 0 could-not-run/missing (of 10 Verify rows); 0 author-added with no acceptance credit`. It agrees with this run's witness on rows 1-9. It differs on row 10 only: --check takes the last witness per row across the whole Evidence section, and because this run's --rows filter left row 10 out, its row 10 `pass` is the 2026-12-18 witness at 6c9b2bdfe7d7, which this run does not carry forward. deskdispatch --check-verifier against the home exited 0 before any row and again after this block was written.

**VERIFY: BLOCKED** — 7/10 pass (rows 2, 3, 4, 5, 6, 8, 9). No acceptance obligation was observed failing. Rows 1 and 7 read fail exit=1 in the witness, and the only cause is the image's jq 1.6, which lacks scan/2 (environment, medici-finance/assay#6547); deskkit and deskclose pass inside row 1's scope. Row 9 passes as witnessed; as context, its bare form cannot fail on merged main (check-definition, medici-finance/assay#5346). Row 10 could not run: it needs the host and the forge (check-definition, medici-finance/assay#6991). The brief stays `implemented`. (blocker: medici-finance/assay#6547)

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table.
