---
brief: assay:assay:statusgen:48
title: Enforce the incident object and its postmortem gate in the register lint
why: "The registers spec now defines an incident (a finding with an ordered sev, a stated cause, actions that become typed brief or intake IDs) and a postmortem gate that stops an incident closing without an independent human sign-off. The reference linter ignores every one of those fields, so an incident with no cause, no tracked actions, or a responder's own sign-off lints clean. The gate is specified and nothing enforces it."
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: "The postmortem close is a human gate by design: an incident that a model, or the person who ran it, marks resolved is exactly the failure the gate exists to prevent. This brief turns that gate from text into a lint refusal. A defect here either lets a self-signed or could-not-check close pass as clean, or blocks every legitimate close. The lint rule itself is revertible; the gate is human because the driver accepts the change at done, checking that no could-not-check case is reported as a pass."
issues: [7912]
schema: brief-v2
version: 1
authored: 2026-12-03 by the-desk (split of the incident object's enforcement half out of #7912)
sources:
  - "spec/registers-v1.md §4.6 (the incident object, its rules, the postmortem gate and how condition 2 is evaluated) and §9.2 linter conformance item 13"
  - "spec/README.md, Known divergences: the `registers-v1.md` §4.6 and §9.2.13 row (not implemented; the findings parser ignores the incident fields)"
  - "#7912 and its delivering change #7914 (commits b4798df8e2 and 8bdccaa789): the spec half of the incident object, landed without linter enforcement"
  - "statusgen/registerentries.go (findingEntry, parseFindingFile), statusgen/requirements.go (the ordered-axis PROBLEM precedent), statusgen/decisionruling.go and statusgen/corroborate.go (the human-stamp reader and the section 7.5 ruling lane this brief reuses)"
  - "freshness-checked 2026-12-03 @ 5da9177fd7 (origin/main)"
exec-tier: strong
exec-tier-why: "(a) the gate's could-not-check cases are easy to collapse into a pass or a name match, and the spec names three distinct reasons that must stay distinct; (c) a close gate whose subtle stamp-parsing error survives its own tests either lets a responder sign their own postmortem or blocks every close."
domain: complicated
outcome: none
consumers:
  - "statusgen/incident.go (planned), read by statusgen --lint over docs/streams/findings/ in this repo and in every adopter's CI lint step: follow-up statusgen/48 (a new PROBLEM class; no existing entry in this repo declares `kind: incident`)"
  - "statusgen/registerentries.go, which builds the generated FINDINGS.md view: follow-up statusgen/48 (the incident fields round-trip through findingEntry with omitempty, so an ordinary finding's view is unchanged)"
  - "statusgen/decisionruling.go, the section 7.5 ruling lane of statusgen --corroborate: follow-up statusgen/48 (reads an incident's `postmortem-ruling` with F-<slug> in place of DR-<slug>; no new channel)"
files:
    - statusgen/registerentries.go
    - statusgen/incident.go
    - statusgen/incident_test.go
    - statusgen/testdata/incident/
    - statusgen/decisionruling.go
    - statusgen/corroborate.go
    - spec/README.md
    - docs/registers.md
    - changelog/registers-incident-lint.md
checks:
  - id: "1"
    class: ci
    run: 'out=$(GOWORK=off GOPROXY=off go -C statusgen test -count=1 -v -run ''^TestIncidentFieldRules$'' . 2>&1) && case "$out" in *''--- PASS: TestIncidentFieldRules (''*) true;; *) false;; esac'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Each required field missing is flagged; `sev: severe` is flagged naming `severe`; an undated timeline event, a `root-cause` equal to `trigger` in another case, a prose `actions-become` entry and an `I-<slug>` that no INTAKE entry defines are each flagged; an empty `affects:` on an incident is not'
  - id: "2"
    class: ci
    tags: [dereference]
    run: 'out=$(GOWORK=off GOPROXY=off go -C statusgen test -count=1 -v -run ''^TestPostmortemGate$'' . 2>&1) && case "$out" in *''--- PASS: TestPostmortemGate (''*) true;; *) false;; esac'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Refused: no `postmortem-by`; a `postmortem-by` with no `human:` token, naming a model or role identity instead (condition 1: `postmortem-by: assay-verifier-app[bot]`, and `postmortem-by: role:verifier`); `postmortem-by: human:<Name>` with `run-by: [human:<name>]` (one person, case differing); a placeholder on either side, including agent-only `run-by` (`independence-unchecked`); a hyphenated `human:<first>-<last>` on either side (`stamp-unparsed`, never read as `<first>`); a closed incident failing a step-2 rule; a true `resolved` spelled other than `true`. Passed: real-name signer with agent-only `run-by`; real-name signer absent from real-name `run-by`'
  - id: "3"
    class: ci
    run: 'out=$(GOWORK=off GOPROXY=off go -C statusgen test -count=1 -v -run ''^TestIncidentOrdinaryFindingUnchanged$'' . 2>&1) && case "$out" in *''--- PASS: TestIncidentOrdinaryFindingUnchanged (''*) true;; *) false;; esac'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      NEIGHBOUR (rule 17):
      A finding without `kind: incident` produces the same lint output and the same generated view line as before the change, including the empty-`affects:` divergence that §9.2 item 8 still records. An entry whose `kind:` is any value other than exactly `incident` (`Incident`, `incidents`) is likewise an ordinary finding, outside the field rules and the gate
  - id: "4"
    class: host
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd tools/desk && GOWORK=off go build -o "$d/muhar" ./cmd/muhar) && cd statusgen && jq -e --arg a "incident gate: condition 2 passes whenever postmortem-by is set" --arg b "incident gate: condition 1 accepts any non-empty postmortem-by" --arg t "go test . -run ''^TestPostmortemGate$'' -count=1" ''.mutations |= map(select(.name == $a or .name == $b)) | select((.mutations | length) == 2) | .test = $t | .control = .mutations[0] | del(.build, .schemata, .select)'' incident-mutations.json > "$d/spec.json" && GOWORK=off GOPROXY=off "$d/muhar" -spec "$d/spec.json"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: positive control CAUGHT}
      - {kind: stdout, op: regex, value: '(?m)^  CAUGHT +incident gate: condition 2 passes whenever postmortem-by is set$'}
      - {kind: stdout, op: regex, value: '(?m)^  CAUGHT +incident gate: condition 1 accepts any non-empty postmortem-by$'}
      - {kind: stdout, op: regex, value: '(?m)^Totals: 2 caught, 0 NOT CAUGHT, 0 could-not-mutate\.$'}
    text: |-
      MUTATION (rule 16): in the gate, (a) make condition 2 return a pass whenever `postmortem-by` is set, then re-run row 2; revert; (b) make condition 1 accept any non-empty `postmortem-by`, then re-run row 2
      Row 2 fails under each mutant. Revert after each. Proves the self-signed and could-not-check refusals come from the independence check, and the non-human refusal from condition 1, not from a missing-field rule
    unmatched:
      - The implementer creates statusgen/incident-mutations.json with entries of exactly these two names; the lines they change cannot be named before the code exists.
      - 'Which refusal turns the test red: the tool reports the test, not the case.'
  - id: "5"
    class: host
    tags: [dereference]
    run: '! grep -q -F ''§4.6 and §9.2.13'' spec/README.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The known-divergence row is gone. At the source above this exits 1, because the row is present
  - id: "6"
    class: host
    run: grep -cE -e 'sev' -e 'actions-become' spec/registers-v1.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "2"}
    text: count >= 2. The incident object stays specified
  - id: "7"
    class: host
    tags: [dereference]
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && GOWORK=off go -C statusgen build -o "$d/sg" . && { "$d/sg" --root . --lint > "$d/out" 2>&1; c=$?; grep -E -e ''^LINT: '' -e ''^PROBLEM'' "$d/out"; echo "rc=$c"; [ "$c" != 5 ] || exit 5; echo "control forms: $(grep -cE -e ''control:'' spec/registers-v1.md)"; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: rc=0}
      - {kind: stdout, op: regex, value: '(?m)^LINT: PASS$'}
      - {kind: lines, op: contains, value: 'control forms: 7'}
      - {kind: exit, op: unknown, value: "5"}
    text: |-
      `sg=$(mktemp) && GOWORK=off go -C statusgen build -o "$sg" . && "$sg" --root . --lint; echo rc=$?` then `grep -cE -e 'control:' spec/registers-v1.md`
      `rc=0`, and the `control:` count prints `7`, unchanged from the source above: the three valid `control:` forms are still three
    unmatched:
      - 'That the seven lines still describe the same three valid `control:` forms: the reviewer reads the diff of the spec.'
  - id: "8"
    class: host
    run: test -f statusgen/incident.go && ! git grep -n -e 'os/exec' -e 'net/http' -e 'exec\.Command' -- statusgen/incident.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: The file exists, and the incident code records and gates; it runs and contacts nothing
  - id: "9"
    class: ci
    tags: [flow]
    run: 'delivery=$(git log --first-parent --diff-filter=A --format=%H HEAD -- statusgen/incident.go) && test "${#delivery}" -eq 40 && base=$(git rev-parse "$delivery^1") && out=$(statusgen --root . --consumers --brief statusgen/48 --delivery "$delivery" --base "$base" 2>&1) && echo "$out" && case "$out" in *''summary: ''[1-9]*'' corroborated, 0 disproved, ''*) true;; *) false;; esac'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'and a `summary:` line reporting at least one corroborated and zero disproved routes, evaluated on the single first-parent change that introduces `statusgen/incident.go` (planned) against that commit''s actual first parent. Each `consumers:` site starts with the repository path the delivery carries and routes to this brief, so a site corroborates only where that change''s diff touches its path; the `statusgen/incident.go` (planned) site corroborates on any change that adds the file, and an untouched site reads UNCHECKED, never corroborated. This row checks the brief''s declared consumer routes against the delivery diff and nothing more: it does not run the lint, and it does not establish the producer (statusgen prints that as could-not-check). The lint reading an incident entry is covered by rows 2, 3, 4 and 7. Record each routed consumer and the unchecked count; UNCHECKED entries are the reviewer''s call, not a pass. Missing or multiple introduction commits refuse'
  - id: "10"
    class: ci
    run: 'out=$(GOWORK=off GOPROXY=off go -C statusgen test -count=1 -v -run ''^TestPostmortemRulingLane$'' . 2>&1) && case "$out" in *''--- PASS: TestPostmortemRulingLane (''*) true;; *) false;; esac'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Task 4: a `postmortem-ruling` is read through the section 7.5 lane with `F-<slug>`; only `<!-- decision-gate: F-<slug> -->` satisfies condition 6, and a `DR-<slug>` marker or a bare mention of the slug does not. If Task 4 reports NEEDS_CONTEXT instead, that report on the PR replaces this row and the brief stays `in-progress`'
---

# Brief 48 — Enforce the incident object and its postmortem gate in the register lint

## Context

files: `statusgen/registerentries.go`, `statusgen/incident.go` (planned), `statusgen/incident_test.go` (planned), `statusgen/testdata/incident/` (planned), `statusgen/decisionruling.go`, `statusgen/corroborate.go`, `spec/README.md`, `docs/registers.md`, `changelog/registers-incident-lint.md` (planned)

facts:
- source: 5da9177fd7, 3 December 2026.
- `spec/registers-v1.md` §4.6 defines the incident object (`kind: incident`, `sev`,
  `trigger`, `timeline`, `root-cause`, `actions`, `actions-become`, `run-by`,
  `postmortem-by`, `postmortem-ruling`) and the postmortem gate. §9.2 item 13 states what a
  conforming linter MUST flag. Both landed in #7914 with the enforcement explicitly left out.
- `spec/README.md` lists §4.6 and §9.2.13 as a known divergence: the findings parser ignores
  every incident field, so an incident lints as an ordinary finding.
- `statusgen/registerentries.go` `findingEntry` carries no `kind`, `sev`, `run-by` or
  `postmortem-by` field, and `grep -rn -i postmortem statusgen/` returns nothing at the source
  above. Build the check; do not look for one.
- No entry under `docs/streams/findings/` declares `kind: incident` at the source above, so a
  hard PROBLEM reds nothing that already exists in this repository.
- `spec/registers-v1.md` defines exactly three valid `control:` forms (§4.5);
  `grep -cE -e 'control:' spec/registers-v1.md` prints `7` at the source above. This brief adds
  no fourth form.
- The ordered-axis precedent is `statusgen/requirements.go`: a missing or out-of-set `impact`
  is a hard PROBLEM naming the offending value. `sev` takes the same posture (§3.5).
- The human-stamp reader lowercases each name it parses, and the reference stamp pattern
  matches only the leading `[0-9A-Za-z_]` run (§4.6 cites both by file). The gate MUST check
  that the whole stamp text matched before it uses the name, or a hyphenated stamp such as
  `human:<first>-<last>` reads as just `<first>`.
- Offline envelope: `--lint` reads the tree only. The `postmortem-ruling` corroboration is the
  existing forge-reading section 7.5 lane of `--corroborate`, not a lint read.

single-point-of-failure: today the only control on an incident close is the person who sets
`resolved: true`, and that person may be the responder, the party with the strongest reason to
close early. This brief adds the mechanical layer: the lint refuses a close whose signer is a
responder, or whose independence it cannot establish. The layers that remain independent of
it are the human review of the change that flips `resolved: true` (which reads whether the
`root-cause` states a cause, a judgement no lint makes), and `--corroborate`, which checks a
real-name stamp or a ruling link against the forge. The lint is presence and attribution on
text, never identity (§4.6, "attribution on text"), and its failure messages say so.

### Architecture pickup

- Read `docs/go-engineering.md`, `spec/registers-v1.md` §4.6 and §9.2, and the findings
  parse path in `statusgen/registerentries.go` at pickup.
- Extend `findingEntry` with the incident fields (all `omitempty`, so an ordinary finding
  round-trips unchanged) and put the incident rules and the gate in one new file. Reuse the
  existing typed-ID resolution for `actions-become` (brief IDs and INTAKE `I-<slug>` IDs) and
  the existing stamp parsing; add no second stamp grammar, identity map or corroboration
  channel.
- Bind the gate to the parsed `resolved` boolean, never to the literal token `true`.

## Desk-decided default

One posture choice, taken by the desk as a reversible default (the driver can reverse it at merge or at acceptance). §9.2 item 13 makes a failed postmortem gate a hard
PROBLEM, but says only "flag" for the field rules (a missing field, an out-of-set `sev`, an
undated timeline event, a `root-cause` identical to its `trigger`, an `actions-become` entry
that is prose or dereferences to nothing).

Options:
1. **Both are hard PROBLEMs** (recommended). The field rules are MUST rules in §4.6, the
   `sev` precedent in `requirements.go` is a PROBLEM, and no incident entry exists yet, so
   there is no backlog to grandfather.
2. **Field rules are NOTICEs, the gate is a PROBLEM.** Softer for adopters who start filing
   incidents before they learn the schema; leaves an incident with no actions able to merge.

Default taken: option 1. A lint posture is revertible, so the work does not wait on it. The gate half is not in question:
the spec makes it a PROBLEM and nothing here relaxes that.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- Do not add a fourth valid `control:` form, and do not add anything that runs, schedules or
  dispatches a procedure because of an incident entry (§4.6, "No automatic action tier").
- No field, flag, link or environment variable may bypass the gate. Could-not-check is never a pass.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. **Parse** the incident fields on a findings entry. An entry without `kind: incident` (or
   with any other value) keeps today's behaviour exactly.
2. **Field rules** (§4.6 "Rules", §9.2 item 13), at the posture the desk-decided default sets (hard PROBLEMs): every
   required field present; `sev` in `minor` < `major` < `critical`, naming an offending value;
   at least one timeline event, each starting with a `YYYY-MM-DD` date or an RFC3339
   timestamp; `root-cause` not identical to `trigger` after trimming and ignoring case; at
   least one action; at least one `actions-become` ID, each a typed brief ID or an `I-<slug>`
   that this repository defines; at least one `run-by` identity. An empty `affects:` is
   conforming for an incident.
3. **The postmortem gate**, a hard PROBLEM, for every incident whose `resolved` parses true:
   `postmortem-by` must name a human; condition 2 is decided exactly as §4.6 "How condition 2
   is evaluated" sets out, with the two named could-not-check reasons
   (`independence-unchecked`, `stamp-unparsed`) reported under those names and never as a
   pass or a name match; and the entry must still satisfy step 2.
4. **`postmortem-ruling`**: route it through the existing section 7.5 ruling lane of
   `--corroborate`, reading `F-<slug>` where the lane reads `DR-<slug>`, with only the
   `<!-- decision-gate: F-<slug> -->` marker form satisfying condition 6. If the lane cannot
   take a finding without a new channel, report NEEDS_CONTEXT rather than build one.
5. **Docs**: remove the §4.6 and §9.2.13 row from the known-divergences table in
   `spec/README.md`, update `docs/registers.md` to say the lint enforces the object and the
   gate (and what it does not establish: independence by name, not identity), and add a
   changelog fragment.

## Verify (executable — no prose-only DoD items)

Run from the repository root. Check each named test actually ran; an empty `go test -run`
match is not a pass.


Pre-mortem (threat model):
- **A responder signs their own postmortem.** Case differs (`Ann`/`ann`) or the stamp carries
  a suffix that a leading-run parse truncates. Row 2 catches both; row 4's mutant must be caught.
- **A model or role signs the postmortem.** A `postmortem-by` naming an App, bot or role
  identity instead of a `human:` token, which a presence-only check would accept. Row 2
  catches it under condition 1; row 4's second mutant must be caught.
- **A near-miss `kind:` enters the gate.** `Incident` or `incidents` is read as an incident,
  or the reverse. Row 3 pins that only the exact value `incident` is gated.
- **The ruling lane accepts the wrong marker.** A `DR-` marker or a bare slug mention
  satisfies a finding's condition 6. Row 10 catches it.
- **Could-not-check passes.** A placeholder signer, or agent-only `run-by` with a placeholder,
  treated as independent. Row 2 catches it under `independence-unchecked`.
- **Spelling bypass.** `resolved: yes` or another true spelling skips a gate bound to the token
  `true`. Row 2 catches it.
- **Ordinary findings change.** The new fields leak into the generic path and red or rewrite
  existing findings. Row 3 catches it.
- **Scope creep into action.** The incident code starts running or dispatching something.
  Row 8 catches the obvious forms; anything subtler is review-only.
- **A fourth `control:` form slips in.** Row 7 catches it.
- **The cause is a restatement of the symptom in other words.** No row; review-only. The lint
  checks only the identical-text floor; the human who signs the postmortem judges the cause.

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter `gate: human`; see `gate-why`). Human gate is MANDATORY. The reviewer
confirms that every could-not-check case in §4.6 fails the gate under its named reason, and
that nothing in the incident code acts. Reviewer records verdict + date in the stream README table.
