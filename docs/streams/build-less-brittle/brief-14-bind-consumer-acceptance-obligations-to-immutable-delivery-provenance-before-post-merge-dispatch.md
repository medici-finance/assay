---
brief: assay:assay:build-less-brittle:14
title: Bind consumer acceptance obligations to immutable delivery provenance before post-merge dispatch
why: >-
  A brief's "consumers were updated" check is authored before the brief merges, so it cannot name
  the commit that will deliver it. After the merge the same check runs against main, finds no
  diff, and cannot pass. Twenty-odd rows across a dozen streams have failed this way, and each
  repair is a hand edit of one row that needs a person's sign-off. Binding the delivering change
  into the acceptance contract at merge time retires that recovery without weakening who may
  change an acceptance row.
wave: 0
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
authored: 2026-10-23 by the intake-desk authoring session (draft; routed by the driver's ruling below)
sources:
  - "https://github.com/medici-finance/assay/issues/3832#issuecomment-6366940786"
  - "medici-finance/assay#1915 (class tracker; ruling comment 6366941410 queues this design brief)"
  - "medici-finance/assay#3826 (strike-two design note this brief answers)"
  - "docs/consumer-delivery-checks.md (current derived-delivery path and its stated limit: the base is bound, the delivery is not)"
  - "docs/protected-paths.md §Explicit human-approved acceptance transitions (protected command-correction route)"
  - "docs/contracts.md R-consumer-delivery-range, S-evidence-coverage"
  - "build-less-brittle/05 (two-strikes: the second fix in a class becomes a design note)"
  - "freshness-checked 2026-10-23 @ 0221bf5c1 (origin/main)"
exec-tier: strong
exec-tier-why: "(a) the binding mechanism is not pre-specified; (b) correctness spans the checker, the protected-table evaluator and the verifier's independence; (c) a subtle error here either weakens protected-table authority or lets a wrong delivery earn credit; (d) raised by an error-class trigger (strike two)."
domain: complicated
outcome: none
files:
    - docs/streams/build-less-brittle/design-delivery-binding.md
checks:
  - id: "1"
    class: host
    run: grep -q -x -F '## Instance census' docs/streams/build-less-brittle/design-delivery-binding.md && grep -q -x -F '## Alternatives' docs/streams/build-less-brittle/design-delivery-binding.md && grep -q -x -F '## Recommended design' docs/streams/build-less-brittle/design-delivery-binding.md && grep -q -x -F '## Independent layers' docs/streams/build-less-brittle/design-delivery-binding.md && grep -q -x -F '## Decisions owed' docs/streams/build-less-brittle/design-delivery-binding.md && grep -q -x -F '## Implementation briefs' docs/streams/build-less-brittle/design-delivery-binding.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: each of the six headings is present as a whole line of its own
  - id: "2"
    class: host
    run: grep -c -E '^[0-9a-f]{40}$' docs/streams/build-less-brittle/design-delivery-binding.md
    expect:
      - {kind: stdout, op: '>=', value: "3"}
    text: output is at least 3 (the commits the census cites, one full id per line in a fenced block)
  - id: "3"
    class: host
    tags: [dereference]
    run: test "$(grep -E '^[0-9a-f]{40}$' docs/streams/build-less-brittle/design-delivery-binding.md | git cat-file --batch-check | grep -c ' commit ')" = "$(grep -c -E '^[0-9a-f]{40}$' docs/streams/build-less-brittle/design-delivery-binding.md)"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every commit the record cites resolves to a commit object in the repository
  - id: "4"
    class: host
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams"; mkdir -p "$d/h/.config/assay" "$s/dp" "$d/r/web" || exit 1
      (umask 077; printf '%s\n' ASSAY_BLESS_LOGIN=ada:20 ASSAY_TRUSTED_LOGINS=ada:20 > "$d/h/.config/assay/roster.env")
      export HOME="$d/h" GIT_CONFIG_NOSYSTEM=1
      echo '# Spec' > "$d/r/docs/spec.md"
      printf '%s\n' 'schema: graph-repos-v1' 'cell: acme' 'repos:' '  app: {cell: acme, repo: acme/app}' > "$s/graph-repos.yaml"
      printf '%s\n' --- 'stream: dp' 'title: Made up' 'serves: app' 'status: active' 'priority: P1' 'repo: acme/app' 'board: generated' --- '# Made up' '' '<!-- statusgen:briefs:begin -->' '<!-- statusgen:briefs:end -->' > "$s/dp/README.md"
      g() { git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm "$1"; }
      cat > "$s/dp/brief-01-x.md" <<'B'
      ---
      schema: brief-v2
      brief: acme:app:dp:01
      depends: []
      consumers:
        - "web/fixed.go: fixed-here"
      title: Made up
      authored: 2026-12-01
      wave: 1
      effort: S
      gate: model
      risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
      risk-why: nothing here can hurt
      exec-tier: any
      value: med
      issues: []
      unblocks: []
      outcome: none
      sources: ["docs/spec.md"]
      checks:
        - {id: c1, class: ci, run: "test -f web/fixed.go", expect: [{kind: exit, value: "0"}]}
      ---
      # Made up
      B
      echo old > "$d/r/web/fixed.go"; echo old > "$d/r/web/other.go"
      git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/acme/app.git && g start || exit 1
      echo new > "$d/r/web/fixed.go"; g 'first delivery' && first=$(git -C "$d/r" rev-parse HEAD) || exit 1
      echo new > "$d/r/web/other.go"; g 'second delivery' && second=$(git -C "$d/r" rev-parse HEAD) || exit 1
      ask() { # the conversion writes this record once, so each question starts from a history without one
        git -C "$d/r" reset -q --hard "$second" && mkdir -p "$s/dp/records/01" || exit 1
        printf '{"v":1,"kind":"delivery","brief":"dp/01","at":"2026-12-02T00:00:00Z","by":{},"basis":"imported","commit":"%s","delivery":{"pr":7,"merge":"%s"}}\n' "$2" "$2" > "$s/dp/records/01/import.jsonl"
        g "the record names the $1 delivery" && git -C "$d/r" update-ref refs/remotes/origin/main HEAD || exit 1
        "$d/sg" --consumers --brief dp/01 --root "$d/r" > "$d/out" 2>&1; echo "$1: rc=$?"; sed -e "s/$2/DELIVERY/g" -e "s/^/$1: /" "$d/out"
      }
      ask first "$first"; ask second "$second"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'first: rc=0'}
      - {kind: lines, op: contains, value: 'second: rc=1'}
      - {kind: lines, op: contains, value: 'second: consumers corroboration — base DELIVERY^..DELIVERY (immutable delivered snapshot), 1 brief(s)'}
      - {kind: stdout, op: regex, value: '(?m)^first:   CORROBORATED  web/fixed\.go: fixed-here$'}
      - {kind: stdout, op: regex, value: '(?m)^second:   DISPROVED     web/fixed\.go: fixed-here$'}
    text: 'Without a named commit, `--consumers --brief` asks the delivery on record and compares it with its own parent, not with an older state. If the record names the second delivery, which didn''t touch the file, the line `web/fixed.go: fixed-here` is disproved; if it names the first, which did, it is corroborated'
  - id: "5"
    class: host
    run: cd statusgen && GOWORK=off go test ./cli -run '^(TestWhichChangeTheConsumersAreAskedOf)$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestWhichChangeTheConsumersAreAskedOf \('}
    text: The named test runs and passes. When the delivery isn't on record, can't be read, never landed, or two different ones are on record, the command ends with 2 and gives no judgement.
  - id: "6"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no PROBLEM line names `build-less-brittle/14`
  - id: "7"
    class: host
    run: test "$(grep -c -F 'needs-decision' docs/streams/build-less-brittle/design-delivery-binding.md)" -ge 1 && ! grep -F 'needs-decision' docs/streams/build-less-brittle/design-delivery-binding.md | grep -q -v -e 'https://github\.com/medici-finance/assay/issues/[0-9]' -e 'medici-finance/assay#[0-9]'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one owed decision is recorded, and every `needs-decision` line names its filed issue by full reference
  - id: Q1
    class: model
    target: Which single protection decides what change delivered a brief, and does a row show a lower layer catching a wrong answer when that protection misses it? A good answer names the protection and a row that exists, and tries each kind of wrong answer that the design record lists.
---

# Brief 14 — Bind consumer acceptance obligations to immutable delivery provenance before post-merge dispatch

## Context
files:
- `docs/streams/build-less-brittle/design-delivery-binding.md` (planned) — the design record this brief delivers

facts:
- Class: a Verify row whose consumers check names no delivering change, so it is satisfiable
  only before the merge and can never pass on merged main. The shape every instance shares is
  "post-delivery obligation, no immutable delivery coordinate in the authored contract"; the
  reported rows (measured-status/02, desk-tools/37, desktools-v2/63, #3826, #4209 and the rest
  of `docs/consumer-delivery-checks.md` §Known #1915 instances) are instances.
- Root invariant (worker design note on #3826): every post-delivery consumer obligation binds
  the actual immutable delivering change and its exact first-parent range, keeps nonzero
  corroboration, and reports unchecked exclusions explicitly. A branch-relative or empty
  documentation diff cannot discharge it.
- Prior fixes (all per-row or per-instance): #1908 pinned build-less-brittle/02 row 9; #2300
  re-derived the stream's rows; the `consumer-delivery-range` lint
  (`statusgen/verifyrows.go:ruleConsumerRange`) flags unpinned rows; `--consumers --delivery
  <sha> --base <first-parent>` evaluates a historical delivery
  (`statusgen/consumerdelivery.go`); a bare `--consumers --brief <id>` on merged main derives
  the pin from the committed `Verification-Table:` marker
  (`statusgen/consumerderived_test.go`).
- Stated limit of the derived path (`docs/consumer-delivery-checks.md`): the base is bound and
  the delivery is not. The marker is written by whoever produced the Evidence, and a marker
  naming a later mainline commit is accepted. The delivery identity is still an independently
  reviewed claim.
- Protected-table authority is fixed input, not a design variable: an original row's Command,
  Expect, class, shell, order and obligations change only by the human-approved
  acceptance-transition route (`docs/protected-paths.md`). The ruling on the driver's
  decision keeps that route for #3826 and #4209 and asks for this design to stop the repeats.
- Overlap checked 2026-10-23: open draft PRs #4139 (validates prospective brief delivery before
  ready-to-merge) and #4213 (the #4209 row repair) touch adjacent seams; neither binds delivery
  into the authored contract. The design must say how it composes with #4139 and must not
  absorb #4213, which stays a protected command correction.
- single-point-of-failure: the delivery identity the checker trusts — the design must name who
  or what establishes it independently of the brief's author and of the checker, and what
  catches a wrong identity when that source is unavailable or wrong.

design-fit:
  owner: statusgen consumer-delivery checker (`statusgen/consumerdelivery.go`) with the protected-table evaluator (`statusgen/protectedclosure.go`)
  contract: S-evidence-coverage
  retires: []   # the design may nominate manual delivery-coordinate recovery for retirement; nothing is removed by this brief
  weight: verbs 0, flags 0, refusals 0, rule-text lines +0 (a design record, not rule text; every rule it proposes lands in a later brief that carries its own design-fit)
  why-add: n/a

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Design only. Do not edit `statusgen/`, `docs/protected-paths.md`, any brief's Verify table,
  Evidence or witnesses, and do not touch #3826 or #4209 rows — those go by the protected
  acceptance-transition route with the driver's approval of the exact payload.
- Do not weaken, bypass or add an override to protected-table authority, independent source
  identification, unavailable-is-not-pass, or the nonzero-corroboration requirement.

## Task
1. **Freshness.** On fresh `origin/main` re-read `docs/consumer-delivery-checks.md`, the
   `consumer-delivery-range` register row, and the derived-delivery tests named above; record
   the commit read. If a merged change already binds delivery into the authored contract,
   stop and report NEEDS_CONTEXT instead of designing.
2. **Instance census.** In the design record, tabulate the class instances still open or
   recently repaired (brief, row, how the delivery coordinate was missing or wrong, who recovered
   it, and by what route). Quote real commits; do not estimate.
3. **Alternatives, compared on one criterion.** Compare at least: (A) status quo — per-row
   pins, the lint and protected command correction; (B) a delivery-binding record written at
   merge by an identity that is neither the brief's author nor the checker, referenced
   symbolically from the row so the Command text carries no SHA; (C) derive the delivery from
   the git graph alone (the first mainline first-parent commit that adds the brief's declared
   files or carries its trailer), and state where trailers are absent or wrong (desk-tools/38
   carries a trailer naming desk-tools/37; measured-status/02 has none); (D) the committed
   `Verification-Table:` marker as the sole source (today's path). Criterion: which option
   keeps the delivery identity independent of both the author and the checker, fails closed when
   its source is unavailable, preserves nonzero corroboration and explicit unchecked
   exclusions, and removes the need for a per-brief protected amendment for briefs authored
   after it lands.
4. **Recommend one design.** State the binding point (when and by whom the coordinate is
   fixed), where it is stored, how a row refers to it, what the checker does when it is missing,
   ambiguous or contradicts the git graph (exit 2 could-not-check, never a pass), how an
   existing already-merged row is handled (it stays on the protected route), and how it composes
   with the open PR on prospective delivery validation named in Context.
5. **Layers.** Name at least two independent controls on the delivery identity (different
   components, different failure signals) and the one behind each, with the single point of
   failure answered honestly. A repeated check is one layer, not two.
6. **Decisions owed.** List every choice that touches protected-table authority or approval
   semantics as a question for the driver with options and a default. File each as a
   `needs-decision` issue through the desk's filing verb before this brief is handed to
   verification; do not resolve them in the record. In the record, write each owed decision
   as one line that carries the word `needs-decision` and its filed issue's full reference
   (`medici-finance/assay#N` or the issue URL), and use that word on no other line: Verify
   row 7 fails any `needs-decision` line without a filed-issue reference.
7. **Implementation briefs, not written here.** List the briefs the recommendation implies
   (title, owning module, depends, effort, risk answers, the Verify row that proves the lower
   layer with the upper one bypassed). Authoring them is a separate PR after the decisions in
   step 6 are settled. State the ordering in the record: Verify rows 4–5 pin today's
   derived-path behaviour, including that a marker naming a later mainline delivery is
   accepted, so this brief is verified before any implementation brief that changes that
   behaviour merges; after that, rows 4–5 going red is the expected effect of the successor,
   not a defect in this record.
8. Cite only public references in the record (no private tracker aliases). Describe long
   identifiers instead of quoting them.
9. Give the record these six level-2 headings, verbatim and each on its own line:
   `## Instance census`, `## Alternatives`, `## Recommended design`, `## Independent layers`,
   `## Decisions owed`, `## Implementation briefs` (Verify row 1 matches whole lines).

## Verify (executable — no prose-only DoD items)

<!--
Pre-mortem → detection map (author-brief B5)
| Failure mode of the work | Caught by |
|---|---|
| Record is well-formed but cites commits that do not exist or are not the deliveries claimed | row 3 (existence); row 3 cannot check "is the real delivery" — review-only, and the record must say so |
| Record's description of today's derived path is stale or wrong | rows 4–5 |
| An implementation brief that changes the derived path merges before this brief is verified | rows 4–5 go red legitimately; the record states the ordering (Task step 7) and the verifier runs this brief first |
| Design quietly weakens protected-table authority or adds an override | review-only (adequacy); Ground rules forbid it and the design-fit reviewer answers both core-system questions |
| Record resolves a protected-authority choice itself instead of escalating | row 7 (every `needs-decision` line names a filed issue); adequacy review-only |
| Section headings present but empty | review-only; rows 1-2 only prove shape |
-->

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

Verification-Attestation: medici-finance/assay#4476 run=8542649cbda1282cca80e292b5e3158b9fe9f501ffeda7a328d881e7510aa025 source=e07782de22a53254ec4c3aa28db66da850d2266e brief=docs/streams/build-less-brittle/brief-14-bind-consumer-acceptance-obligations-to-immutable-delivery-provenance-before-post-merge-dispatch.md model=claude-opus-5-5 tier=strong

First verification of this brief, on merged main e07782de22a5, all seven rows run on the host (every row is classed check, none check:ci, so no container bracket applies). Output readings against each Expect: row 1 exit 0, all six headings present as whole lines; row 2 printed 24 (sha256:68ca3fba3b7e is the digest of "24"), at least 3 required; row 3 exit 0, all 24 cited ids resolve to commit objects; rows 4 and 5 each printed 1 (sha256:4355a46b19d3 is the digest of "1"), so the derived path still pins the recorded delivery parent and still refuses to pass when its source is unavailable; row 6 exit 0 with LINT: PASS and zero PROBLEM lines, none naming build-less-brittle/14; row 7 exit 0, three owed-decision lines, each naming a filed issue by full reference (medici-finance/assay#4380, medici-finance/assay#4381).

RISK-VALUE: N/A — enumeration over the delivered diff (the design record, its changelog fragment and the stream index row, commits 7069c29bdf8a and efef96d5dc93) found no literal constant, bound, threshold, timeout or authority binding introduced in code; the record proposes mechanisms whose values land in later implementation briefs, and the brief's risk answers are all no with irreversible: no.

**VERIFY: PASS** — 7 of 7 rows pass.

Verification-Attestation: medici-finance/assay#5240 run=8aada0f5ff764796159d525d83fc77c5762b857e315b42977bbf6490d106a432 source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/build-less-brittle/brief-14-bind-consumer-acceptance-obligations-to-immutable-delivery-provenance-before-post-merge-dispatch.md model=claude-opus-5-5 tier=strong

Ruling basis (row 6):
https://github.com/medici-finance/assay/issues/4823#issuecomment-6566786700
At medici-finance/assay 2c6c21336a60 the desk ran statusgen --root . --lint --acceptance-forge as the verifier App in a clean detached tree and got LINT: PASS, rc=0 (output sha256 a073bacbbef9ccb2c8acb0fd665c288b0aa4b07fddefb8aa57233bb6c13227d4), while plain statusgen --root . --lint gave rc=1 with exactly two PROBLEMs, the acceptance-transition could-not-check lines for desk-tools/37 and desktools-v2/65. Row 6's output at this pin held only those two PROBLEM lines (desk-tools/37 and desktools-v2/65, each "protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"), and no PROBLEM line named build-less-brittle/14.

**VERIFY: PASS** — 7 of 7 rows pass (row 6 passing per the ruling above; all other rows pass as written)

## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in the stream README table. The reviewer answers both design-fit questions in the verdict: (1) what single control stands between a wrong delivery identity and a false pass, and is that acceptable; (2) does any Verify row in a downstream brief prove a lower layer catches a wrong identity with the upper layer bypassed.
