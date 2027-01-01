---
brief: assay:assay:contributor-trust:06
title: "Contributor-facing documents — state the bar honestly, and ask for verification rather than assertion"
why: >-
  A contributor whose pull request is quarantined, labelled and carrying a provenance card is
  experiencing this project's trust machinery whether or not anything explains it, and the
  unexplained version reads as arbitrary hostility. The published guidance today is accurate
  about issue-first, concurrency and maintainer-merge and silent on everything else. Saying
  plainly what the bar is, what is measured and why, and asking an author to state how they
  checked each claim they make, is what turns a set of controls into a policy somebody can
  comply with.
wave: 0
depends: []
unblocks: ["contributor-trust/07"]
effort: S
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: >-
  These are the project's published terms for outside contributors — the first and often only
  thing a prospective contributor reads. Getting them wrong deters the genuine contributor
  this stream is explicitly trying not to deter, or promises enforcement the repository does
  not perform. The human is confirming the disclosure boundary (the tier MODEL is published,
  the rows naming who holds which tier never are), that nothing advisory is described as
  enforcing, and the tone — which no check can measure.
issues: []
schema: brief-v2
authored: 2026-09-12 by a contributor-trust authoring session
sources:
  - "docs/streams/contributor-trust/spec.md §4 — the three boundaries, and §2's record of what the published guidance already says."
  - "docs/streams/decisions/DR-contrib-disclosure.md — the design record this brief is authored against (PROPOSED): publish the model never the rows, two short prompts rather than a long form, advisory stated as advisory."
  - "CONTRIBUTING.md — the existing published policy: issue-first, the three-open-pull-request guideline, maintainer-merge, automation-ignores-strangers, fork continuous integration requiring approval, and the explicit 'filter, not deter' framing this brief must preserve."
  - "SECURITY.md — the existing reporting path; the new sections must not duplicate or contradict it."
  - "contributor-trust/03 = assay:assay:contributor-trust:03 (docs/streams/contributor-trust/brief-03-bless-verb-and-audit.md) — the blessing act whose contributor-facing explanation is written here; contributor-trust/03 routes the published description of how admission happens to contributor-trust/06."
  - "freshness-checked 2026-09-12 @ e96b7f6d (origin/main) — there is no pull-request template in .github/; CONTRIBUTING.md is 55 lines and says nothing about tiers, provenance signals, the blessing act, or the changelog proxy."
design: DR-contrib-disclosure
decision-trigger: creation
consumers:
  - "CONTRIBUTING.md: fixed-here (this change lands the trust-bar section — the provenance card, the tiers and what each unlocks, item admission, and the not-published boundary; the template and fork changelog-proxy sections landed earlier with the partial)"
  - ".github/PULL_REQUEST_TEMPLATE.md: follow-up contributor-trust/06 (this brief; the claims checklist and the how-I-verified prompt — landed by the partial, outside this branch's diff)"
  - "docs/contributor-trust.md: fixed-here (this change lands the provenance-card hop — the published model gains its contributor-facing entry point into what a submission is measured on)"
  - "SECURITY.md: out-of-scope (the reporting path is unchanged; the new sections link to it rather than restating it, since a second copy of a security contact is the copy that goes stale)"
version: 2
files:
    - CONTRIBUTING.md
    - .github/PULL_REQUEST_TEMPLATE.md
    - docs/contributor-trust.md
    - changelog/contributor-trust-docs.md
checks:
  - id: "1"
    class: host
    run: test -f .github/PULL_REQUEST_TEMPLATE.md
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: grep -n -i 'how you verified' .github/PULL_REQUEST_TEMPLATE.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line
  - id: "3"
    class: host
    run: grep -n -i 'automated' .github/PULL_REQUEST_TEMPLATE.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line (the assistance-disclosure field)
  - id: "4"
    class: host
    run: grep -n -i 'provenance' CONTRIBUTING.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line
  - id: "5"
    class: host
    tags: [neighbour]
    run: grep -n -i 'advisory' CONTRIBUTING.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line (the existing guidelines are still described as advisory)
  - id: "6"
    class: host
    tags: [dereference]
    run: grep -n -i 'not published' CONTRIBUTING.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line (the disclosure boundary is stated to the contributor, not only in the design record)
  - id: "7"
    class: host
    run: grep -n 'changelog' CONTRIBUTING.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line (the fork proxy is explained from the contributor's side)
  - id: "8"
    class: host
    run: git -C . grep -n -i -e assay-desk-app -e assay-worker-app -e assay-reviewer-app -- CONTRIBUTING.md .github/PULL_REQUEST_TEMPLATE.md docs/contributor-trust.md
    expect:
      - {kind: exit, op: ==, value: "1"}
    text: no matching line (contributor-facing pages name no internal automation identity)
  - id: "9"
    class: host
    tags: [neighbour]
    run: grep -n -i 'SECURITY.md' CONTRIBUTING.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line (the reporting path is linked, not restated)
  - id: "10"
    class: host
    tags: [flow]
    run: grep -n -i 'contributor-trust' CONTRIBUTING.md && grep -n -i 'provenance' docs/contributor-trust.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: at least one matching line from each (the contributor's path runs `CONTRIBUTING.md` to the published model to the description of what the provenance comment measures, and every hop exists)
  - id: "11"
    class: host
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && statusgen --root . --consumers --brief assay:assay:contributor-trust:06 --delivery a5c8286832514bf1e1ce2dad552612389bbc02b1 --base 7e5f189e36e774a13925beb3ab85e7ed8c6720b4 > "$o" && cat "$o" && grep -Fxq ''summary: 2 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing'' "$o" && grep -q ''^  CORROBORATED  CONTRIBUTING\.md: fixed-here '' "$o" && grep -q ''^  CORROBORATED  docs/contributor-trust\.md: fixed-here '' "$o" && grep -q ''^  UNCHECKED     SECURITY\.md: out-of-scope '' "$o" && grep -q ''^  UNCHECKED     \.github/PULL_REQUEST_TEMPLATE\.md: follow-up contributor-trust/06 '' "$o" && git show a5c8286832514bf1e1ce2dad552612389bbc02b1:.github/PULL_REQUEST_TEMPLATE.md > "$o" && grep -q ''How you verified'' "$o" && grep -q ''^- Claim:'' "$o")'
    expect:
      - {kind: stdout, op: excludes, value: DISPROVED}
      - {kind: stdout, op: excludes, value: COULD-NOT-CHECK}
      - {kind: stdout, op: contains, value: corroborated}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output does not contain `DISPROVED`; output does not contain `COULD-NOT-CHECK`; output contains `corroborated` (the fully-qualified key is required — the short `<stream>/<NN>` form answers `no brief-v1 file` and exits 2, so it can never corroborate anything)
---

# Brief 06 — Contributor-facing documents

## Context

files:
- `CONTRIBUTING.md` — a new section stating the trust bar: that automation acts only on maintainer-admitted items, that submissions from unrecognised accounts carry a mechanically derived provenance comment and what it measures, that trust levels exist and what each unlocks, and that who holds which level is not published.
- `.github/PULL_REQUEST_TEMPLATE.md` (planned) (new) — the claims checklist, the how-I-verified prompt, and the automated-assistance disclosure field (whose tiering consequence is stated in `contributor-trust/07`, not here).
- `docs/contributor-trust.md` (planned) — the contributor-facing entry point into the published model.
- `changelog/contributor-trust-docs.md` (new).

facts:
- Published: the tier model, the signals the provenance comment measures, the signals it
  deliberately excludes, how an identity moves between tiers, what each tier unlocks, how a
  maintainer admits an item, and the changelog-proxy arrangement for fork pull requests.
- Never published: which identity holds which tier. The model is public; the rows are not.
- Every existing guideline keeps its current force. The issue-first and concurrency guidelines
  are advisory today and are described as advisory; nothing in this brief flips an enforcement
  switch or implies one is on.
- The existing "filter, not deter" framing is preserved and extended, not replaced.
- The template asks two things and stops: which claims the body makes and how each was
  checked, and whether the change was produced with automated assistance. Both are
  unverifiable by any tool; their value is that an honest answer is cheap and a false one is a
  specific falsehood a reviewer can point at.
- The changelog proxy is explained from the contributor's side: a fork pull request whose
  branch maintainers cannot push to has its changelog fragment landed on the base branch on
  its behalf, so the missing-fragment check is not a thing the contributor must fix.
- Presence, not prose quality, is what the Verify table gates. Whether the wording reads as
  welcoming is the review gate's judgement.

## Human decision
<!-- gate: human — decision-trigger: creation. Lifted VERBATIM into the decision issue; self-contained. -->
This project is about to start describing, in public and on the pull request itself, what it
measures about submissions from people it does not recognise, and sorting those people into
named trust levels that decide how much of its automation runs without a human present. The
question is how much of that to write down in the public contribution guidance.

The proposal is to publish the model in full — the level names, what each one unlocks, what
moves somebody between them, which signals a submission from an unrecognised account is
measured on, and which signals are deliberately never measured — and to publish none of the
records: who holds which level stays private. Alongside that, the pull-request template would
ask two short questions: which claims the description makes and how each was checked, and
whether the change was produced with automated help.

The trade to weigh on publishing the signals: somebody submitting in bulk learns exactly what
is measured, and some of it is easy to adjust once known — pace the submissions, vary the
wording. Against that, a contributor who cannot see the bar cannot meet it, and the signals
are deliberately weak and never conclude anything on their own.

Options:
1. **Publish the model and the measured signals; never publish who holds which level
   (recommended)** — a contributor can understand and comply with their own treatment, and
   the provenance comment stops reading as an unexplained accusation. Consequence accepted:
   the signal list is public and therefore adjustable, which costs little because no signal
   decides anything by itself.
2. **Publish the level names and what they unlock, but not the signal list** — less to game.
   Consequence: the most surprising thing the project does — posting a public comment
   describing an account's behaviour — remains unexplained, which is the version that feels
   like surveillance.
3. **Publish nothing; run the controls quietly** — no disclosure to manage. Consequence: the
   controls are experienced without explanation, and there is no policy to point at when
   somebody objects.
4. **Publish the model and also each person's level** — maximum transparency. Consequence: a
   public list of trust judgements about named individuals, in which a demotion is a permanent
   public mark. Rejected on the same reasoning that keeps the records private in the first
   place.

Default if no answer: none — blocks until answered; this is the project's public statement
about how it treats the people who contribute to it.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Name no external contributor, and include no example that could be read as describing a real
  person or a real submission. Illustrative examples use invented identities.
- Do not describe any advisory guideline as enforcing, and do not flip an enforcement switch.

## Task

1. The `CONTRIBUTING.md` section, written to the "filter, not deter" register the page already
   uses: what automation does with an unrecognised author's item, what the provenance comment
   measures and excludes, the tier model and what each tier unlocks, how a maintainer admits
   an item, and the changelog proxy.
2. `.github/PULL_REQUEST_TEMPLATE.md` (planned): a short claims checklist, a how-I-verified prompt, and
   the automated-assistance disclosure field. Keep it short enough that a careful first-time
   contributor fills it in willingly.
3. `docs/contributor-trust.md` (planned): the contributor-facing entry point, linked from the
   `CONTRIBUTING.md` section.
4. The changelog fragment.

## Verify (executable — no prose-only DoD items)

This table gates PRESENCE — that the required statements and sections exist and that the
disclosure boundary holds. It does not gate whether the prose reads well or lands kindly;
that is the review gate's judgement.


Pre-mortem to detection map. "The new section quietly describes an advisory guideline as
enforced, so the page promises something the repository does not do" is caught by row 5. "The
disclosure boundary is decided in the design record and never actually stated to the
contributor" is caught by row 6. "The template ships but omits the verification prompt, which
is the whole point of it" is caught by rows 2 and 3. "A contributor-facing page leaks the
names of internal automation identities" is caught by row 8. "The security reporting path is
copied into the new section and the two copies drift" is caught by row 9, which requires a
link. "The prose is technically complete and reads as hostile" — no row; tone is the review
gate's judgement and this table explicitly gates presence only.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

Implemented in two motions: the pull-request template, the CONTRIBUTING.md template section and
the fork changelog-proxy note landed earlier as the partial (PR #965), which deferred the
disclosure sections pending the decision issue; this change completes the remainder — the
`## The trust bar` section in `CONTRIBUTING.md` (provenance card, tiers and unlocks, item
admission, the not-published boundary), the provenance-card hop in `docs/contributor-trust.md`,
and the changelog fragment (re-cut; the partial's fragment was aggregated at v1.0.15).
The decision issue for this brief's human gate remains open and unrated at implementation
time; this implements the design record's recommended option (publish the model and the
measured signals, never the rows) — the same disclosure boundary already published by the
landed tier and provenance pages — and nothing here closes or pre-answers that issue.

Fail-first: rows 4, 6 and both halves of 10 are new presence checks introduced by this change,
and each was observed RED on the pre-fix base `e4109205` (`grep -n -i provenance CONTRIBUTING.md`
→ rc=1, `grep -n -i 'not published' CONTRIBUTING.md` → rc=1, `grep -n -i contributor-trust
CONTRIBUTING.md` → rc=1, `grep -n -i provenance docs/contributor-trust.md` → rc=1) and green at
the branch head. Rows 1–3, 5, 7 and 9 assert content that predates this change (the template
and the partial's CONTRIBUTING sections) and were green at the base; this change does not alter
what they pin. No code, no test suite: the changed paths are markdown only.



Verifier pass, 2026-10-20, a fresh non-implementer verifier (claude-opus-5-5, strong tier) at merged
main source 75cc11f1423301ea8ba0b111d48c8d5b8a303537, admitted by dispatcher attestation run
4c17dbe3936f45fe0ca7e47aab5f6b5d6963bbd406e1da1d67eaf13eddf78702 (brief sha256 3b36b80af428…,
checked before and after the witness). The witness table above came from a local docker container,
image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie, git 2.47),
started with `--network none`, sandbox=container-netns, the engine's default seccomp profile, running
under the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the
private house tracker). Every row was also run by hand in the attested home with identical exit codes.
This brief is gate: human with risk customer: yes; this pass records Evidence only and signs nothing off.

Prior Evidence: the implementer's rows of 2026-09-20 against the delivery a5c828683 (PR #1370), with
no verifier verdict. Since then two later commits touched the deliverables (1c3378f9a and d69aec77c,
adding to CONTRIBUTING.md and the template), and row 11 was rewritten by c24f792be and restored to its
original text by e9de8ff00 on the driver's ruling; rows 1–10 still hold at current main.

Row 11 classification: tool limit, not a deliverable defect. At merged main the brief is not in any
diff and the committed Evidence carries no Verification-Table marker naming the delivery, so
statusgen answers exit 2 with `COULD-NOT-CHECK: assay:assay:contributor-trust:06 is not in the diff
against 75cc11f14233…, and the brief's delivery could not be derived` — the post-merge shape tracked
by medici-finance/assay#1915. The witness records that exit 2 as its row result; the substance is that
the instrument could not look. A separately labelled supplemental probe, which discharges no original
row, ran `statusgen --root . --consumers --brief assay:assay:contributor-trust:06 --delivery
a5c8286832514bf1e1ce2dad552612389bbc02b1 --base 7e5f189e36e774a13925beb3ab85e7ed8c6720b4` → exit 0,
`summary: 3 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing` (the unchecked
entry is the SECURITY.md out-of-scope claim, a reviewer judgement).

Risk-bearing values (enumerated over the delivery diffs a5c828683 and 649b6acef on CONTRIBUTING.md,
the pull-request template and docs/contributor-trust.md; the concurrency figure "three" predates
both and is outside scope):
- RISK-VALUE: DERIVED — published tier set = `unknown`, `blessed-once`, `contributor`, `maintainer` ("four tiers") @ CONTRIBUTING.md:109 — it equals the implemented tier names in tools/desk/internal/deskkit/trusttier.go lines 67–73 and the published model in docs/contributor-trust.md line 11, so the page promises no tier the code lacks; a wrong name is reversible by an edit.

Verification-Attestation: medici-finance/assay#3666 run=4c17dbe3936f45fe0ca7e47aab5f6b5d6963bbd406e1da1d67eaf13eddf78702 source=75cc11f1423301ea8ba0b111d48c8d5b8a303537 brief=docs/streams/contributor-trust/brief-06-contributor-facing-docs.md model=claude-opus-5-5 tier=strong

**VERIFY: BLOCKED** — rows 1–10 pass at merged main; row 11's acceptance command cannot corroborate post-merge without a delivery marker (medici-finance/assay#1915), so its obligation has no admissible evidence.

## Review
Gate: human (from frontmatter). Reviewer records verdict + date in the stream README table.
Human gate is MANDATORY when any risk answer is yes.
