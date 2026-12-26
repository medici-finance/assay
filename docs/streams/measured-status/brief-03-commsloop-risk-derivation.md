---
brief: assay:assay:measured-status:03
title: "Derive the commsloop router's risk field from the envelope instead of hardcoding false, or record why false is sound — restore the risk:yes->tier:human backstop"
why: >-
  The inbound prose router pins `risk = false` on every message it assigns, so the mechanical
  `risk:yes`->`tier:human` rule in assign.yaml can never fire — the router's own prose-advisor
  action choice becomes the sole layer between a risk-shaped message and an unattended
  session-tier action. A safety backstop that is disabled by a hardcoded literal is the
  derive-not-assert seam at its most consequential: the value should come from the message, or
  its unconditional falseness should be derived and recorded.
wave: 0
depends: []
unblocks: []
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [1065]
consumers:
  - "tools/desk/internal/comms/envelope.go (the cellmsg-v1 risk signal the router would derive from): follow-up #1722 (Option 2 taken — the field does not exist upstream and the strict parser refuses one, so the wiring is tracked as issue #1722; this branch touches no consumer path)"
schema: brief-v2
authored: 2026-09-16 by measured-status scoping session
sources:
  - "#1065 — hardcoded risk=false in commsloop router, derivation needed"
  - "tools/desk/cmd/commsloop/loop.go — `const risk = false` passed into Assign(action, class, risk) for every routed item"
  - "tools/desk/cmd/commsloop assign.yaml — the dispatch-class rows whose tier splits on the risk axis (risk:yes forces tier:human)"
  - "freshness-checked 2026-09-16 @ e9fa19d3 — the adjacent comment names this a follow-up wiring gap distinct from acp-guardrails/05's contract but derives no sufficiency and files no NEEDS_CONTEXT"
exec-tier: strong
exec-tier-why: re-arms a fail-closed routing backstop on live inbound; an error here either strands safe messages at tier:human or lets a risk-shaped message reach a session-tier action unattended
domain: complicated
value: high
version: 3
id: 3134b1cd-e373-43bd-a44e-dc48da4cb05b
files:
    - tools/desk/cmd/commsloop/loop.go
    - tools/desk/cmd/commsloop/assign.yaml
    - tools/desk/cmd/commsloop
checks:
  - id: "1"
    class: host
    tags: [mutation]
    run: 'export KUBECONFIG=/dev/null GOPROXY=off; cd tools/desk && if grep -q ''const risk = false'' cmd/commsloop/loop.go; then blk=$(awk ''/^[[:space:]]*\/\/ Derivation:/{p=1;b=""} p&&/^[[:space:]]*\/\//{b=b $0 "\n";next} p&&/^[[:space:]]*const risk = false$/{printf "%s",b;f=1;exit} {p=0;b=""} END{exit !f}'' cmd/commsloop/loop.go) && grep -q ''DisallowUnknownFields'' <<<"$blk" && grep -q ''DisallowUnknownFields'' ../../comms/contract/envelope.go && { grep -rqi --include=''*.go'' --exclude=''*_test.go'' -e ''json:"risk'' -e ''^[[:space:]]*Risk[[:space:]]'' ../../comms/contract internal/comms; test $? -eq 1; } && out=$(go test ./internal/comms/ -run ''^TestRefuseMalformed$'' -count=1 -v 2>&1) && grep -q -- ''^--- PASS: TestRefuseMalformed '' <<<"$out" && echo RISK-SOURCE-OK; else out=$(go test ./cmd/commsloop/ -run ''^TestRouterRiskDerivedFromEnvelope$'' -count=1 -v 2>&1) && grep -q -- ''^--- PASS: TestRouterRiskDerivedFromEnvelope '' <<<"$out" && echo RISK-SOURCE-OK; fi'
    expect:
      - {kind: lines, op: contains, value: RISK-SOURCE-OK}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output is `RISK-SOURCE-OK`. Option 2 (the literal `const risk = false` is retained): the `// Derivation:` comment block must run unbroken down to the literal (the awk extractor prints it only then, and exits 1 otherwise) and must name `DisallowUnknownFields`; `comms/contract/envelope.go`, home of the cellmsg-v1 `Envelope` struct since #3061, must still call `DisallowUnknownFields`; no non-test Go source under `comms/contract` or `tools/desk/internal/comms` may declare a `risk` field (a `json:"risk` tag, or a field named `Risk`), and a grep exit of 2 fails the row; and `TestRefuseMalformed` must print its own `--- PASS:` line, so a renamed or skipped test fails the row instead of passing with no test run. Option 1 (the literal is gone): `TestRouterRiskDerivedFromEnvelope` prints its own `--- PASS:` line. Fail-first: at the parent of the delivering change the row exits 1, because `loop.go` carries no `Derivation:` block. Mutations: adding a `Risk` field to `Envelope`, renaming `TestRefuseMalformed`, or putting a blank line between the block and the literal each make the row print nothing and exit 1. Re-authored in the #4064 follow-up: the earlier form''s `case` fell through to exit 0 with no output when the test did not run, and its red at the pre-delivery tree came only from `comms/contract/` not existing yet'
  - id: "2"
    class: host
    tags: [mutation]
    run: 'export KUBECONFIG=/dev/null GOPROXY=off; cd tools/desk && if grep -q ''const risk = false'' cmd/commsloop/loop.go; then blk=$(awk ''/^[[:space:]]*\/\/ Derivation:/{p=1;b=""} p&&/^[[:space:]]*\/\//{b=b $0 "\n";next} p&&/^[[:space:]]*const risk = false$/{printf "%s",b;f=1;exit} {p=0;b=""} END{exit !f}'' cmd/commsloop/loop.go) && grep -q ''Native'' <<<"$blk" && test -z "$(grep -lE ''Native:|\.Native[[:space:]]*=[^=]'' cmd/commsloop/*.go | grep -v ''_test\.go'')" && out=$(go test ./cmd/commsloop/ -run ''^(TestAssignRiskYesForcesHuman|TestAssignCompiledMatchesSourceDiff)$'' -count=1 -v 2>&1) && test "$(grep -cE ''^--- PASS: (TestAssignRiskYesForcesHuman|TestAssignCompiledMatchesSourceDiff) '' <<<"$out")" -eq 2 && echo RISK-BACKSTOP-OK; else out=$(go test ./cmd/commsloop/ -run ''TestRouter.*Risk'' -count=1 -v 2>&1) && test "$(grep -c -- ''^--- PASS: TestRouter.*Risk'' <<<"$out")" -ge 2 && echo RISK-BACKSTOP-OK; fi'
    expect:
      - {kind: lines, op: contains, value: RISK-BACKSTOP-OK}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output is `RISK-BACKSTOP-OK`. Option 2: the `Derivation:` block (extracted as in row 1) names `Native`, the bound it states for the residual gap; no non-test commsloop source sets `Native`; and exactly two `--- PASS:` lines print, one each for `TestAssignRiskYesForcesHuman` (every risk-yes row is tier human) and `TestAssignCompiledMatchesSourceDiff` (the compiled table matches `assign.yaml`). Option 1: at least two router risk tests print their own `--- PASS:` lines. Fail-first: at the parent of the delivering change the row exits 1 (no `Derivation:` block). Mutations: `Native: true` in `main.go`''s `Loop` literal, or one risk-yes row moved to tier session in `assign.yaml` alone, each make the row print nothing and exit 1. Re-authored in the #4064 follow-up: the earlier form passed at the pre-delivery tree, its `case` fell through to exit 0 when the test did not run, and it did not run the source-diff test, so a change to `assign.yaml` alone went unseen'
  - id: "3"
    class: host
    tags: [mutation]
    run: cd tools/desk && test -f cmd/commsloop/loop.go && { ( ! grep -q 'const risk = false' cmd/commsloop/loop.go ) || awk '/^[[:space:]]*\/\/ Derivation:/{p=1;b=""} p&&/^[[:space:]]*\/\//{b=b $0 "\n";next} p&&/^[[:space:]]*const risk = false$/{printf "%s",b;f=1;exit} {p=0;b=""} END{exit !f}' cmd/commsloop/loop.go >/dev/null; }
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Option 1: the hardcoded literal is gone. Option 2: the literal remains and an unbroken `// Derivation:` comment block sits directly above it (the same awk extractor as row 1). `loop.go` must exist, so a moved or deleted file fails the row instead of passing on a grep exit of 2. Fail-first: at the parent of the delivering change the row exits 1, because that `loop.go` has no `Derivation:` block. Mutations: deleting the block, or a blank line or code between the block and the literal, fails the row. Re-authored in the #4064 follow-up: the earlier form passed when `Derivation:` appeared anywhere in the file, and passed vacuously when the file was missing'
  - id: "4"
    class: host
    run: export KUBECONFIG=/dev/null GOPROXY=off; cd tools/desk && go vet ./cmd/commsloop/ && { ( ! grep -q 'const risk = false' cmd/commsloop/loop.go ) || { blk=$(awk '/^[[:space:]]*\/\/ Derivation:/{p=1;b=""} p&&/^[[:space:]]*\/\//{b=b $0 "\n";next} p&&/^[[:space:]]*const risk = false$/{printf "%s",b;f=1;exit} {p=0;b=""} END{exit !f}' cmd/commsloop/loop.go) && test "$(grep -cE '^[[:space:]]*//[[:space:]]+[0-9]+\. ' <<<"$blk")" -ge 7 && grep -q '#1722' <<<"$blk"; }; }
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '(both options): `go vet` is clean, and under Option 2 the `Derivation:` block enumerates at least seven numbered classes (lines in the `// 1.` style) and names the tracked follow-up #1722. Fail-first: at the parent of the delivering change the row exits 1; vet is clean there but the block is absent. Mutations: un-numbering one class, or removing every #1722 mention from the block, fails the row. Re-authored in the #4064 follow-up: `go vet` alone passed at the pre-delivery tree'
  - id: "5"
    class: host
    run: 'export KUBECONFIG=/dev/null; d=; s=1; impl=$(git log --first-parent --format=%H --grep=''^Brief: measured-status/03$'' HEAD -- . '':!docs/streams'' '':!changelog'' | tail -1); if test -n "$impl" && b=$(git rev-parse --verify "$impl~1") && d=$(mktemp -d "${TMPDIR:-/tmp}/ms03-consumers.XXXXXX") && git clone -q --shared --no-checkout . "$d" && git -C "$d" checkout -q --detach "$impl"; then out=$(statusgen --consumers --root "$d" --brief assay:assay:measured-status:03 --base "$b"); s=$?; printf ''%s\n'' "$out"; if grep -q ''const risk = false'' tools/desk/cmd/commsloop/loop.go; then case "$out" in *''summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing''*) ;; *) s=1;; esac; fi; else echo ''no delivering change resolves on HEAD''; fi; test -n "$d" && rm -rf "$d"; exit $s'
    expect:
      - {kind: lines, op: contains, value: 'summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing'}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; output is `summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. The delivering change is the oldest first-parent commit reachable from the checked-out `HEAD` that carries the `Brief: measured-status/03` trailer and touches code. The `consumers:` claims are judged against that commit, diffed against its parent, in a throwaway clone under `$TMPDIR` that is removed afterwards. If no such commit is reachable (the tree predates delivery), the row prints `no delivering change resolves on HEAD` and exits 1; there is no merge-base fallback. While the literal `const risk = false` is retained (Option 2) the row also fails unless that exact summary line is printed; with the literal gone (Option 1) it requires only that no claim is disproved. The one UNCHECKED entry is the follow-up edge to issue #1722, which names no stream/NN brief. It stays the reviewer''s call per brief-rule 9 and is not counted as a pass. A disproved claim fails the row and names the claim. Re-authored in the #4064 follow-up: the earlier form resolved the commit through `refs/remotes/origin/main`, so it read the same commit whatever tree was checked out and passed at the pre-delivery tree; it also wrote its clone inside the checkout'
---

# Brief 03 — Derive the commsloop router risk field

## Context
files:
- `tools/desk/cmd/commsloop/loop.go` — the `const risk = false` call site feeding `Assign`.
- `tools/desk/cmd/commsloop/assign.yaml` — the risk-axis dispatch rows (read to confirm the contract).
- `tools/desk/cmd/commsloop` — tests — add coverage for a risk-shaped message routing to `TierHuman`.
facts:
- `assign.yaml`'s risk axis only ever NARROWS (a `risk:yes` row forces `tier:human`); it never
  grants more autonomy, so deriving a real risk signal can only make routing safer, never looser.
- the risk signal is "carried on the envelope as an INPUT to model resolution" per assign.yaml —
  i.e. the envelope is the intended source; today nothing populates it and the router pins false.
- the router already routes anything it cannot classify to escalate-human-issue/quarantine
  (fail-closed), so the derivation must preserve that fail-closed default when the envelope
  carries no risk signal.
- `tools/desk` is its own Go module; commsloop tests run from `tools/desk/`.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Replace `const risk = false` with a value DERIVED from the item's envelope: read the risk
   signal the envelope is specified to carry and pass it into `Assign`. When the envelope
   carries no risk signal, default to the fail-closed value the router already uses for the
   unclassifiable case (route risk-shaped-when-unknown toward tier:human / quarantine), not a
   silent `false`.
2. If wiring a real envelope signal is genuinely out of reach in this repo (the field does not
   yet exist anywhere upstream), then instead record a `// Derivation:` block at the call site
   proving why `false` is sound here — enumerate the classes of message the router sees and show
   each is covered by the router's own action choice — AND file the wiring as a tracked
   follow-up (`consumers:` `follow-up`), rather than leaving an underived literal. Under this
   option the literal `const risk = false` STAYS — the Derivation block is what justifies it,
   not a replacement for it — so mark this brief `implemented` with the follow-up issue linked
   in `## Evidence`, not as if the envelope wiring landed.
3. Which option applies determines which rows below are in scope; record the choice in
   `## Evidence` before filling the table.
   - **Option 1 (envelope wiring landed):** add a test asserting a risk-shaped envelope routes
     to `TierHuman` (the backstop fires) and an unknown-risk envelope fails closed rather than
     routing to a session tier. Rows 1, 2 and 4 apply; row 3 must show the literal gone.
   - **Option 2 (Derivation block + follow-up):** no new routing behaviour exists to test, so
     there is no new routing test to add (do not invent a test to force a pass). Row 3 must
     show the Derivation block present at the call site with the literal still `false`. Rows 1
     and 2 are not N/A: under Option 2 they re-check the facts the `Derivation:` block depends
     on (see the re-baseline note below; the version-1 reading of them as N/A is superseded).
     Row 5 checks the `consumers:` claims against the delivering change.
   - **Re-baseline (version 2, #1915):** Option 2 was taken and merged. Rows 1 and 2 now
     choose their branch from the tree (the retained literal means Option 2), so neither is
     ever N/A: under Option 2 they re-check the facts the `Derivation:` block depends on,
     and under Option 1 they run the original tests and require that the tests actually ran.
     Row 1's struct scan reads `comms/contract` (where #3061 moved the `Envelope` struct and its
     strict parser) as well as `tools/desk/internal/comms`; row 5 reads the option from the tree.
     Row 5 is pinned to the delivering change, so it has a diff to read after the merge.
     Historical locations: the `consumers:` entry and the Evidence section below name
     `tools/desk/internal/comms/envelope.go`, the pre-#3061 location, and are left as recorded.
   - **Re-baseline (version 3, follow-up to #4064):** every row now fails at the parent of the
     delivering change and passes on the delivered tree. Under Option 2, rows 1 to 4 read the
     `// Derivation:` comment block only when it runs unbroken down to the retained literal, and
     require it to name, respectively, `DisallowUnknownFields` (row 1), `Native` (row 2), and at
     least seven numbered classes plus #1722 (row 4); row 3 requires `loop.go` to exist. Each
     test-backed row requires the test's own anchored `--- PASS:` line, so a renamed or skipped
     test fails the row, and row 2 also runs the compiled-table source-diff test. Row 5 resolves
     the delivering change from the checked-out `HEAD` with no merge-base fallback, and clones
     under `$TMPDIR`. Every Evidence section recorded before this re-baseline ran the version-2
     commands, so none of it witnesses version 3; a verifier re-runs this table on merged main.

## Verify (executable — no prose-only DoD items)

## Evidence
Option taken (implementer record, 2026-09-27): **Option 2 — Derivation block + tracked
follow-up.** The cellmsg-v1 envelope (`tools/desk/internal/comms/envelope.go`) carries no
risk field anywhere upstream and its strict parser (`DisallowUnknownFields`) refuses one,
so no sender can produce the signal assign.yaml's risk axis reads; wiring a real envelope
signal is genuinely out of reach in this change. The `// Derivation:` block at the call
site (`tools/desk/cmd/commsloop/loop.go`, above the retained `const risk = false`)
enumerates the seven classes of message the router can see and shows each is covered
without the risk axis; the residual gap (a mis-routed risk-shaped message reaching
TierSession) is filed as the tracked wiring follow-up, issue #1722.

Implementer's local runs of the applicable rows (the verifier re-runs; rows 1 and 2 are
N/A — Option 2 taken, no new routing behaviour exists to test, no pass forced):


Review follow-up (2026-09-27): both reviewer findings from the first review round are
addressed in this push. The Derivation block's closing sentence, which named the class-6
consult-failure default as the layer behind the retained literal, is corrected — class 6
only fires when the consult itself fails, not when a successful consult mis-routes, so it
cannot be that backstop. The block now names the controls that actually apply: Dispatch's
own `Native` zero-value (no session fired, mailbox delivery only) today, and, if `Native` is
ever enabled, the kill switch and role-fenced session. The Verify table above gained a
`Class` column with row 3 marked `+mutation`, with the red-then-green proof recorded in
Evidence. The hand-edited board row in the stream README (row 03's Status cell) is reverted
to `todo` — the generated table is statusgen's to write, and the PR body's claim of a row
flip is dropped in the same push.


### Independent verification — 2026-10-02 (non-implementer, merged main 6e419774479f)

Runner for every row below: assay-verifier-app[bot] @ 6e419774479f (claude-opus-5-5, on-behalf-of human:ian). The table above is the execution witness from the same run; this block is the hand reading of each row. Main carries Option 2 (literal kept, `Derivation:` block at the call site, follow-up issue #1722 recorded as a `consumers:` edge).


Result: 2 of 3 applicable rows pass (rows 1 and 2 are N/A under Option 2); row 5 fails as written. Status stays `implemented`. The row-5 shape is the class tracked in #1915; rows 1, 2 and 5 need a Verify-table re-baseline before the witness can read green.

Derivation block checked by hand against the tree: the envelope carries no risk field and the parser refuses unknown fields (`envelope.go` line 149); every `risk: "yes"` row of `assign.yaml` is tier human; `Native` is declared and read in `loop.go` but assigned nowhere outside tests.

RISK-VALUE: DERIVED — `risk = false` at `tools/desk/cmd/commsloop/loop.go:302`. No sender can express a risk signal today, so `false` is what an envelope-derived read would yield; the assign table's risk axis only narrows. Conditional: this stops holding if `Native` is enabled for the router before #1722 lands.
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at c690023a864b (Option 2 holds; rows 3–4 pass, rows 1–2 N/A, row 5 could-not-check as written)

Verification-Attestation: medici-finance/assay#2931 run=116f1b6e90378ea372ea249a7d5a189605778ed553ebd0bdb7e6ad84c919f335 source=c690023a864b1c1cfdd55c0a28e19d22e572048d brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Fresh non-implementer pass on merged main c690023a864b, admitted by the dispatcher check (exit 0, binding above). Main still carries Option 2: the literal `const risk = false` stays at tools/desk/cmd/commsloop/loop.go line 302, the `Derivation:` block covers lines 244 to 301, and the follow-up wiring issue #1722 is still open and recorded as a `consumers:` edge. loop.go, assign.yaml and the comms envelope source are unchanged from the implementing commit 0842782a4b09 to c690023a864b. That commit changed only comment lines in loop.go. Checked by hand at c690023a864b: the cellmsg-v1 Envelope struct has no risk field, and ParseEnvelope refuses unknown fields (envelope.go line 149). All 14 `risk: "yes"` rows in assign.yaml are `tier: human`. The commsloop `Loop.Native` field (loop.go line 71) is not set to true anywhere outside tests. Rows 1 and 2 are N/A under Option 2, as the brief's Expect cells say. Their exit 0 is vacuous (no test matches), so it does not count as a pass. Row 5 as written runs against merged main with no `--base`. The tool reports COULD-NOT-CHECK, and that is not a pass. This is the check-definition class tracked in #1915. As a diagnostic only, not the row: with `--base` set to the parent of the implementing commit, it exits 0 with `0 corroborated, 0 disproved, 1 unchecked`.


Enumeration (risk-bearing values). The implementing commit 0842782a4b09 changed only comment lines in loop.go, so it introduced or changed no literal. The values the item's Deliverables name are: the `risk` constant (loop.go line 302), the `risk: "yes"` to `tier: human` rows of assign.yaml (14 rows, lines 38 to 75), and the `Native` zero value that bounds the residual gap (loop.go line 71: a declared bool, assigned nowhere outside tests). The Derivation block depends on that zero value. Ranked by blast radius: the `risk` constant first, the assign.yaml rows second. All of them are reversible by an edit and a redeploy, and the brief's frontmatter has `irreversible: no`.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today. The cellmsg-v1 Envelope struct has no risk field, and ParseEnvelope's DisallowUnknownFields (envelope.go:149) refuses one, so false is exactly what an envelope-derived read would return. assign.yaml's risk axis only narrows (every risk:"yes" row is tier human), so false cannot grant more autonomy than the router's action choice already gives. This is conditional: it stops holding if commsloop's Loop.Native is enabled before #1722 lands. Native is still false in all non-test code at c690023a864b.

RISK-VALUE: DERIVED — risk:"yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (all 14 rows, lines 38 to 75) — this is the standing convention that any risk:yes goes to a human gate, as stated in the table's own header (lines 17 to 20). This item left the rows unchanged, and grep confirms no risk:"yes" row maps to any other tier.

**VERIFY: BLOCKED** — rows 3 and 4 pass and rows 1 and 2 are N/A (Option 2). Row 5 is could-not-check as written: post-merge `--consumers --brief` with no `--base` (check-definition class #1915). The diagnostic with `--base` shows 0 disproved. The Verify table needs a re-baseline before row 5 can pass. Status stays `implemented`.

### Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at f005cb98440a (version-2 Verify table; Option 2 holds; all five rows pass)

Verification-Attestation: medici-finance/assay#3177 run=83319776eea8922939262837657c840e90e0f4e0804b95a3673dd76bf93c1065 source=f005cb98440a522cdb23217d440bdca92e5165ce brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=any

Fresh non-implementer pass on merged main f005cb98440a. The dispatcher check admitted it (exit 0, binding above). This is the first run against the version-2 Verify table (re-baselined under #1915), so rows 1, 2 and 5 now choose their branch from the tree. Main still carries Option 2. The literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block at lines 244 to 301. The delivering change is 0842782a4b09, the first-parent commit with the `Brief: measured-status/03` trailer. Its loop.go diff touches comment lines only. The rows ran in a throwaway HOME and TMPDIR with the real Go caches, using GIT_CONFIG_NOSYSTEM=1, KUBECONFIG=/dev/null and bash -o pipefail. grep resolved to /usr/bin/grep (BSD grep 2.6.0) and statusgen was v1.0.45. Every mutation below ran in a throwaway shared clone outside the home, and each clone was reset afterwards.


Derivation block re-checked by hand against f005cb98440a:
- The cellmsg-v1 Envelope struct is at comms/contract/envelope.go line 88 and has no risk field. ParseEnvelope calls DisallowUnknownFields at line 147.
- All 14 risk "yes" data rows of assign.yaml (lines 38 to 75) are tier human. All 14 Risk true rows of compiledAssign in assign.go are TierHuman.
- No non-test commsloop source sets Native.

One stale citation, which does not block: the Derivation comment still names the envelope's pre-#3061 location (internal/comms/envelope.go). The struct now lives in comms/contract, and the facts the block relies on hold there.

Enumeration (risk-bearing values):
- The delivering change 0842782a4b09 introduced or changed no literal; its loop.go diff has no non-comment lines.
- The values the Deliverables name are:
  - the `risk` constant (loop.go line 302);
  - the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored in compiledAssign from assign.go line 125);
  - the Native zero value that bounds the residual gap (loop.go line 71, a declared bool that no non-test code assigns).

Ranked by what breaks: the `risk` constant first, then the risk-yes rows, then Native. All of them can be undone by an edit and a redeploy, and the frontmatter has `irreversible: no`.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today. The Envelope struct (comms/contract/envelope.go:88) has no risk field, and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false cannot grant more autonomy than the router's action choice already gives. This holds only while commsloop's Loop.Native stays at its zero value, which is still the case in all non-test code at f005cb98440a. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror from tools/desk/cmd/commsloop/assign.go:125) — this follows the standing rule that any risk:yes goes to a human gate, as the table's header states (assign.yaml lines 17 to 20). The rows are unchanged by this item. A grep and the compiled-table invariant test both show no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 rows on the version-2 Verify table at f005cb98440a (Option 2). The mutation proofs for rows 1, 2 and 3 behave as their Expect cells state. Gate: model; status left for the gate to advance.

### Execution witness — 2026-10-20 container runner at b73d90d774fc (Option 2; all five rows pass)

Verification-Attestation: medici-finance/assay#3632 run=9c194ee1bf845f0ae2556055127d1de78bb6c2ac5872fda4e8655a9eca9362d3 source=b73d90d774fca8aec8974ef410da63ebcb10eece brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

The table below is a mechanical re-run of the five Verify rows by `statusgen verifyrun --sandbox container-netns`, on merged main b73d90d774fc, admitted by the dispatcher check (exit 0, binding above). Runner class: a local docker container, image assay-verify:go1.27 (built from golang:1.27.2-trixie, git 2.47), started with `--network none`, sandbox=container-netns, the engine's default seccomp profile, with statusgen and the desk tools built from this tree inside the container. It follows the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). Between f005cb98440a and b73d90d774fc, the only code change on the rows' paths is a comment-line citation fix inside the `Derivation:` block of the commsloop loop source (#3367). The literal, the envelope parser and the assign table are unchanged, and so is the Verify table.


The substance is the 2026-10-16 non-implementer block above, run by hand at f005cb98440a: all five rows passed with 0 fail, with mutation proofs for rows 1, 2 and 3 and both risk-bearing values derived.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail in the container witness at b73d90d774fc (verifyrun --check: 5 pass, 0 fail, 0 could-not-run), matching the by-hand pass at f005cb98440a.

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 471fa0febe6d (Option 2; all five rows pass, network-off container)

Verification-Attestation: medici-finance/assay#3987 run=eb08bb5955a0306599dd4ef2bddee2c722bb93957c38774a28568ccd6fa3486c source=471fa0febe6d4370b973cf2380a0513f6a1d7efd brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Fresh non-implementer pass on merged main 471fa0febe6d, admitted by the dispatcher check (exit 0, binding above). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244. Between b73d90d774fc and 471fa0febe6d nothing changed under tools/desk/cmd/commsloop, comms/contract or tools/desk/internal/comms, and the Verify table is unchanged. Runner class: the rows ran in a local docker container, image assay-verify:go1.27-py (go 1.27.2, git 2.47.3, GNU grep 3.11), started with `--network none` as uid 65534 (nobody, with a passwd entry), GOPROXY=off over a read-only module cache, with a read-only roster mount at the container user's config path and statusgen built from this tree inside the container. The rows ran under bash -o pipefail against a full-history local clone checked out at 471fa0febe6d with refs/remotes/origin/main set to the same commit; its tracked tree is byte-identical to the admitted home (tree listing and file diff both match). The mutations ran in the same container against that clone, and each was reverted with the clone left clean.


Derivation facts re-checked by hand at 471fa0febe6d:
- The cellmsg-v1 Envelope struct is at comms/contract/envelope.go line 88 and has no risk field. ParseEnvelope calls DisallowUnknownFields at line 147.
- All 14 risk "yes" data rows of assign.yaml (lines 38 to 75) are tier human. All 14 Risk true entries of compiledAssign in assign.go (lines 125 to 162) are TierHuman.
- No non-test commsloop source sets Native; the field is declared at loop.go line 71 and only read at line 355.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduced or changed no literal: every changed loop.go line in both is a comment. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored in compiledAssign at assign.go lines 125 to 162), and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first (a wrong false would let a risk-shaped message reach a session tier), then the risk-yes rows, then Native. All can be undone by an edit and a redeploy, and the frontmatter has `irreversible: no`.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today: the Envelope struct (comms/contract/envelope.go:88) has no risk field and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test code at 471fa0febe6d. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). The rows are unchanged by this item; a grep and the compiled-table invariant test both show no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at 471fa0febe6d (Option 2), network-off container, non-root uid. The mutation proofs for rows 1, 2 and 3 behave as their Expect cells state. Gate: model; status left for the gate to advance.

### Non-implementer verifier run — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (Option 2; all five rows pass, write-mode verifyrun witness)

Fresh non-implementer pass on merged main 05dc9fbc88f2, admitted by the dispatcher check (exit 0, binding medici-finance/assay#4059 run=0756f7d7bb7d, carried in the attestation line under the table). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244. Between 471fa0febe6d and 05dc9fbc88f2 nothing changed under tools/desk/cmd/commsloop, comms/contract or tools/desk/internal/comms, and the Verify table is unchanged. No Verify row is classed check:ci (rows 1 to 3 are check +mutation, rows 4 and 5 are check), so the network-off container mode does not apply to any row. The table below is the witness `statusgen verifyrun` wrote in write mode, run from the admitted home on a clean tree (exit 0, 5 pass, 0 fail, 0 could-not-run). Output digests: row 1 is the digest of `RISK-SOURCE-OK`, row 2 the digest of `RISK-BACKSTOP-OK`, rows 3 and 4 the empty-output digest, and row 5 printed `summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`, with delivering change 0842782a4b09 diffed against its parent 9509504ef56b.

Verification-Attestation: medici-finance/assay#4059 run=0756f7d7bb7d8efa3f856b9b274d3a6bb87f9bf2ed49a6c3ead208367dbda050 source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Supplemental notes (plain prose, no row credit; mutation probes run in a throwaway clone at 05dc9fbc88f2, never in the home):
- Row 1 mutation: adding `Risk bool` with a `json:"risk,omitempty"` tag as the first field of the Envelope struct in comms/contract/envelope.go made the row exit 1 and print nothing.
- Row 2 mutations: adding `Native: true` to the production Loop literal in tools/desk/cmd/commsloop/main.go made the row exit 1 and print nothing; moving the compiled route-review/routine/risk-true entry in tools/desk/cmd/commsloop/assign.go line 131 to TierSession made the row exit 1 and print nothing. The same move made only in assign.yaml left row 2 green, because TestAssignRiskYesForcesHuman reads the compiled table; the yaml-to-compiled agreement is held by TestAssignCompiledMatchesSourceDiff in the same package, not by this row.
- Row 3 mutation: with loop.go taken from 0842782a4b09~1 the command exits 1; from 0842782a4b09 it exits 0.
- Derivation facts: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and ParseEnvelopeWith calls DisallowUnknownFields at line 147. All 14 risk "yes" rows of assign.yaml (lines 38 to 75) are tier human, and all 14 `Risk: true` entries of compiledAssign (assign.go lines 125 to 162) are TierHuman. No non-test Go source under tools/desk sets Native; the field is declared at loop.go line 71 and read at line 355.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal: every non-blank changed loop.go line in both is a comment. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162), and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first (a wrong false would let a risk-shaped message reach a session tier), then the risk-yes rows, then Native. All can be undone by an edit and a redeploy, and the frontmatter has `irreversible: no`.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today: the Envelope struct (comms/contract/envelope.go:88) has no risk field and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test code at 05dc9fbc88f2. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). The rows are unchanged by this item; a grep and the compiled-table invariant test both show no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at 05dc9fbc88f2 (Option 2), witnessed by write-mode verifyrun from the admitted home. Gate: model; status left for the gate to advance.

### Fail-first addendum — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (supersedes the closure reading of the section above; row 1 red at base, all five rows pass at head)

This addendum supersedes the 2026-10-22 section above only where that section left the board row at `implemented`. Its rows, digests and verdict stand. A test flip of the board row to `verified` was refused by `statusgen --lint` (v1.0.54) with one problem: risk-bearing Verify row 1 had no fail-first witness (no Base cell). Row 1 is risk-bearing because its Expect text carries the row tag `live`. The table below is the witness `statusgen verifyrun --fail-first` wrote in write mode, run from the admitted home with `--base 9509504ef56b`. That base is the parent of the delivering change 0842782a4b09, which is the change row 5 resolves. The tool ran every row at head and only the risk-bearing row 1 at base. The head stamp reads `+dirty` because the uncommitted Evidence above was in the tree; the Evidence is the only change.

Reading of the base result (plain prose, no row credit): row 1 exits 1 at base 9509504ef56b. On that tree the literal `const risk = false` is present (loop.go line 253), so the row takes its Option 2 branch. The first check in that branch fails: comms/contract/envelope.go is absent at base, because #3061 moved the Envelope struct there after this change. So the red shows that the row cannot pass without the facts it checks. It does not come from the comment-only lines the delivering change added. Row 3 is the row whose red-then-green rests on the delivering change itself; its mutation proof is in the sections above.

Verification-Attestation: medici-finance/assay#4059 run=0756f7d7bb7d8efa3f856b9b274d3a6bb87f9bf2ed49a6c3ead208367dbda050 source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Admission: `deskdispatch --check-verifier` exit 0 before the run and again after this addendum was written, with the same binding (medici-finance/assay#4059 run=0756f7d7bb7d). RISK-VALUE lines: unchanged from the section above (both DERIVED). Nothing changed on the rows' paths between that section and this run.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at 05dc9fbc88f2 (Option 2). Risk-bearing row 1 is red at base 9509504ef56b and passes at head. Board row 03 moves to `verified` in this change.
### Non-implementer verifier run — 2026-10-30 claude-opus-5-5 verifier at c0327f233dd1 (Option 2; all five rows pass, fail-first verifyrun witness)

Fresh non-implementer pass on merged main c0327f233dd1, admitted by the dispatcher check (exit 0, binding medici-finance/assay#4940 run=43a202bb5306, carried in the attestation line under the table). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244. Between 05dc9fbc88f2 and c0327f233dd1 nothing changed under tools/desk/cmd/commsloop, comms/contract or tools/desk/internal/comms; the only change to this brief is the Context `files:` line rewritten into the declaration grammar (#3697), and the Verify table is unchanged. No Verify row is classed check:ci (rows 1 to 3 are check +mutation, rows 4 and 5 are check), so the network-off container mode does not apply to any row. The table below is the witness `statusgen verifyrun --fail-first --base 9509504ef56b` (v1.0.66) wrote in write mode, run from the admitted home on a clean tree (exit 0, 5 pass, 0 fail, 0 could-not-run). The base is the parent of the delivering change 0842782a4b09, the change row 5 resolves. The tool ran every row at head and only the risk-bearing row 1 at base.

Verification-Attestation: medici-finance/assay#4940 run=43a202bb530690f7d198fa22bc8095b764139c51fbb4baa92215c52cd4045a64 source=c0327f233dd19132a59e20ab815ba059578db4ae brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Reading of the witness (plain prose, no row credit):
- Rows 1 to 4 have the same output digests as the 2026-10-22 witness: row 1 is the digest of `RISK-SOURCE-OK`, row 2 the digest of `RISK-BACKSTOP-OK`, rows 3 and 4 the empty-output digest. Row 5's digest differs from the 2026-10-22 witness. A supplemental hand re-run of the row 5 command from the home (exit 0; it is no row credit) resolved the delivering change 0842782a4b09 against its parent 9509504ef56b and printed `summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`, the exact Option 2 line, with the one UNCHECKED entry being the follow-up #1722 edge (no stream/NN target; the reviewer's call under brief-rule 9, not counted as a pass). The digest difference therefore lies in the other lines the row prints, such as the tool's configuration banner; it is not attributed further here.
- Row 1 base result: red, exit 1, at 9509504ef56b. On that tree the literal is present (loop.go line 253) and comms/contract/envelope.go does not exist (#3061 moved the Envelope struct there later), so the Option 2 branch fails its first check. Row 3 is the row whose red-then-green rests on the delivering change itself: at 9509504ef56b loop.go has no `Derivation:` line, and at 0842782a4b09 the block starts at line 244.
- Derivation facts re-checked by hand at c0327f233dd1: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and DisallowUnknownFields is called at line 147. All 14 risk "yes" rows of assign.yaml (lines 38 to 75) are tier human, and all 14 `Risk: true` entries of compiledAssign (assign.go lines 125 to 162) are TierHuman. No non-test commsloop source sets Native; the field is declared at loop.go line 71 and read at line 355.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal: every non-blank changed loop.go line in both is a comment, and nothing on those paths changed since. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162), and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first (a wrong false would let a risk-shaped message reach a session tier), then the risk-yes rows, then Native. All can be undone by an edit and a redeploy, and the frontmatter has `irreversible: no`.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today: the Envelope struct (comms/contract/envelope.go:88) has no risk field and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test commsloop code at c0327f233dd1. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). The rows are unchanged by this item; a grep and the compiled-table invariant test both show no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at c0327f233dd1 (Option 2). Risk-bearing row 1 is red at base 9509504ef56b and passes at head. Gate: model; status left for the gate to advance.

### Non-implementer verifier run — 2026-10-31 claude-opus-5-5 verifier at 2a3b4be18948 (Option 2; all five rows pass, fail-first verifyrun witness)

Fresh non-implementer pass on merged main 2a3b4be18948, admitted by the dispatcher check (exit 0, binding medici-finance/assay#5100 run=53bb0eeafc43, carried in the attestation line under the table). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244. Between c0327f233dd1 and 2a3b4be18948 nothing changed under tools/desk/cmd/commsloop, comms/contract or tools/desk/internal/comms, and the only change to this brief is the 2026-10-30 Evidence landing, so the Verify table is unchanged. No Verify row is classed check:ci, so the network-off container mode does not apply to any row. The table below is the witness `statusgen verifyrun --fail-first --base 9509504ef56b` (v1.0.67) wrote in write mode, run from the admitted home on a clean tree (exit 0). The base is the parent of the delivering change 0842782a4b09, the change row 5 resolves. The tool ran every row at head and only the risk-bearing row 1 at base. The delivering PRs #1724 and #3367 carry no wrote-to-the-test label (read from the forge this run), so the table is not a protected one and no Verification-Table marker applies; `deskpathguard rederive` reported 5 rows and 0 author-added, with base equal to the attested head, so that read compares the table with itself and is no independent re-derivation.

Verification-Attestation: medici-finance/assay#5100 run=53bb0eeafc4316cb256a6c902d6a35536c74d8c00a3d875445062d921a582345 source=2a3b4be189484335a8592a80d619011d350a74c7 brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Reading of the witness (plain prose, no row credit):
- Row 1's digest matches `RISK-SOURCE-OK`, row 2's matches `RISK-BACKSTOP-OK`, and rows 3 and 4 carry the empty-output digest. All four were recomputed by hand. A supplemental hand re-run of the row 5 command from the home (exit 0; it is no row credit) resolved the delivering change 0842782a4b09 against its parent 9509504ef56b and printed `summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`, the exact Option 2 line. The one UNCHECKED entry is the follow-up #1722 edge (no stream/NN target; the reviewer's call under brief-rule 9, not counted as a pass). That re-run captured stdout alone and its digest differs from the witness; the difference is not attributed further here.
- Row 1 base result: red, exit 1, at 9509504ef56b, recorded by the tool in the Base cell. Row 3's red-then-green rests on the delivering change itself, as the mutation below shows.
- Mutation probes, run by hand in a throwaway clone outside the home at 2a3b4be18948, with the same row commands under a throwaway HOME (supplemental, no row credit). Baseline, unmutated: rows 1, 2 and 3 exit 0, rows 1 and 2 with their marker lines. Row 1 with a `Risk` field added to the Envelope struct: exit 1, no output. Row 2 with `Native: true` in the production Loop literal (main.go line 125): exit 1, no output. Row 2 with the risk-yes row at assign.go line 125 moved to TierSession: exit 1, no output. Row 3 with loop.go taken from 9509504ef56b: exit 1, no output. Each diff was confirmed applied before the row was read.
- Derivation facts re-checked by hand at 2a3b4be18948: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and DisallowUnknownFields is called at line 147. All 14 risk "yes" rows of assign.yaml (lines 38 to 75) are tier human, and all 14 `Risk: true` entries of compiledAssign (assign.go lines 125 to 162) are TierHuman. No non-test commsloop source sets Native; the field is declared at loop.go line 71 and read at line 355.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal: every non-blank changed loop.go line in both is a comment, and nothing on those paths changed since the last run. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162), and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first (a wrong false would let a risk-shaped message reach a session tier), then the risk-yes rows, then Native. All can be undone by an edit and a redeploy.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today: the Envelope struct (comms/contract/envelope.go:88) has no risk field and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test commsloop code at 2a3b4be18948. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). The rows are unchanged by this item; a grep and the compiled-table invariant test both show no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at 2a3b4be18948 (Option 2). Risk-bearing row 1 is red at base 9509504ef56b and passes at head. Gate: model; status left for the gate to advance.

### Non-implementer verifier run — 2026-11-02 claude-opus-5-5 verifier at 2c6c21336a60 (batch re-witness; Option 2; all five rows pass, fail-first verifyrun witness)

Fresh non-implementer re-witness on merged main 2c6c21336a60, the pinned commit of the one-time batch re-witness ruled on medici-finance/assay#2026. Admitted by the dispatcher check (exit 0, binding medici-finance/assay#5275 run=5f9c4ab4b16c, carried in the attestation line under the table). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244. Between 2a3b4be18948 and 2c6c21336a60 nothing changed under tools/desk/cmd/commsloop, comms/contract or tools/desk/internal/comms, and the only change to this brief is the 2026-10-31 Evidence landing, so the Verify table is unchanged. No Verify row is classed check:ci, so the container bracket does not apply to any row. The brief carries no Verification-Table record. The table below is the witness `statusgen verifyrun --fail-first --base 9509504ef56b` (v1.0.69) wrote in write mode, run from the admitted home on a clean tree (exit 0), with TMPDIR and GOCACHE outside the home. The base is the parent of the delivering change 0842782a4b09, the change row 5 resolves at this commit. The tool ran every row at head and only the risk-bearing row 1 at base. `statusgen verifyrun --check` on the brief: 5 pass, 0 fail, 0 could-not-run/missing of 5 Verify rows.

Verification-Attestation: medici-finance/assay#5275 run=5f9c4ab4b16cc6b8b2148c6499de192233090316045162c56e26872b2f67e7b9 source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Reading of the witness (plain prose, no row credit):
- Row 1's digest matches `RISK-SOURCE-OK` and row 2's matches `RISK-BACKSTOP-OK`, both recomputed by hand; rows 3 and 4 carry the empty-output digest. Row 5 exits 0 only when its Option 2 summary line is printed, since the literal is retained; its digest equals the 2026-10-31 witness's.
- Row 1 base result: red, exit 1, at 9509504ef56b, recorded by the tool in the Base cell.
- Derivation facts re-checked by hand at 2c6c21336a60: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and DisallowUnknownFields is called at line 147. All 14 risk "yes" rows of assign.yaml are tier human, and all 14 `Risk: true` entries of compiledAssign in assign.go are TierHuman. No non-test commsloop source sets Native; the field is declared at loop.go line 71 and read at line 355.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal (every changed loop.go line is a comment), and nothing on those paths changed since. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162) and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first, then the risk-yes rows, then Native. All can be undone by an edit and a redeploy.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today: the Envelope struct (comms/contract/envelope.go:88) has no risk field and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's action choice already gives. This holds only while Loop.Native stays at its zero value, still true of all non-test commsloop code at 2c6c21336a60. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). A grep and the compiled-table invariant test (row 2) both show no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at 2c6c21336a60 (Option 2). Risk-bearing row 1 is red at base 9509504ef56b and passes at head. Gate: model; status left where it is.
### Non-implementer verifier run — 2026-11-10 claude-opus-5-5 verifier at 612750a12406 (version-3 Verify table; Option 2 holds; all five rows pass)

Fresh non-implementer run on merged main 612750a12406, admitted by the dispatcher check (exit 0, binding medici-finance/assay#6037 run=d567bc4c7609, carried in the attestation line under the table). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244. No commit between 4cf9795597f6 (the 2026-11-06 run) and 612750a12406 touches tools/desk/cmd/commsloop, comms/contract or tools/desk/internal/comms. No Verify row is classed check:ci, so the container bracket does not apply. `deskpathguard rederive` reads 5 rows and 0 author-added. The table below is the witness that `statusgen verifyrun --fail-first --base 9509504ef56b --rows 1,2,3,4,5` (v1.0.81, darwin-arm64, go1.27.3) wrote in write mode, run from the admitted home on a clean tree (exit 0), with TMPDIR and the Go caches outside the home. The base is the parent of the delivering change 0842782a4b09, which is the change row 5 resolves at this commit. The tool chose no risk-bearing row (frontmatter risk all no, no row tag), so every Base cell reads not-selected. `statusgen verifyrun --check` on the brief: 5 pass, 0 fail, 0 could-not-run/missing of 5 Verify rows, 0 author-added.

Verification-Attestation: medici-finance/assay#6037 run=d567bc4c7609635406cbffd4c75aca4e6c670f96c8bfe2d912698840181ad83c source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Reading of the witness (plain prose, no row credit):
- Row 1 output digest is the digest of `RISK-SOURCE-OK`, row 2 of `RISK-BACKSTOP-OK`, and rows 3 and 4 carry the empty-output digest. Row 5 exits 0 only when the Option 2 summary line prints, because the literal is retained; its digest equals the 2026-11-02 witness.
- The Runner cells carry the tool note that the read recorder is Linux-only and could not check on this darwin host. The rows themselves ran and passed.
- Supplemental base observation (no acceptance credit): in a scratch clone outside the home at 9509504ef56b, all five rows exit 1; row 5 prints `no delivering change resolves on HEAD`. This matches the fail-first claims in the Expect cells.
- Supplemental mutation probes (no acceptance credit), in a scratch clone at 612750a12406: a `Risk` field added to `Envelope` turns row 1 red; a blank line between the block and the literal turns rows 1 to 4 red; renaming `TestRefuseMalformed` turns row 1 red; moving the assign.yaml line 38 risk-yes row to tier session turns row 2 red; removing #1722 from the block turns row 4 red. The unmutated clone passes rows 1 to 4.
- Derivation facts re-checked by hand at 612750a12406: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and DisallowUnknownFields is called at line 147. All 14 risk "yes" rows of assign.yaml (lines 38 to 75) are tier human, and all 14 `Risk: true` entries of the compiled table in assign.go (lines 125 to 162) are TierHuman. No non-test commsloop source sets Native; the field is declared at loop.go line 71.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal: every changed loop.go line is a comment. The #5215 merge f2813aef3eca changed only this brief and a changelog entry. Nothing on those code paths has changed since. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162) and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first, then the risk-yes rows, then Native. All three can be undone by an edit and a redeploy.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today. The Envelope struct (comms/contract/envelope.go:88) has no risk field, and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's own action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test commsloop code at 612750a12406. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). A grep and the compiled-table invariant test (row 2) both show that no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at 612750a12406 (version-3 table, Option 2). Gate: model; status left where it is.
### Correction (2026-11-10): F-whatmoved-anchor

What was wrong. The 2026-11-10 section above says: "No commit between 4cf9795597f6 (the 2026-11-06 run) and 612750a12406 touches tools/desk/cmd/commsloop, comms/contract or tools/desk/internal/comms." There was no 2026-11-06 run of this brief. 4cf9795597f6 is a 2026-11-06 `chore(status): regenerate` commit on main. This brief has no Evidence section dated 2026-11-06, and docs/streams/verify-outcomes/measured-status/ holds a single record for 03, `03-20261002T112659Z-bc3037845ea7.json`. The sentence is true only over the window from that wrong anchor. It is false from the last real witness and from the last landed record.

What is right. The range starts at the previous landed outcome record, sha 6e419774479f (2026-10-02, outcome `blocked`, wake predicate `relevant-input-changed`). Its declared inputs are this brief, tools/desk/cmd/commsloop/loop.go and tools/desk/cmd/commsloop/assign.yaml. From 6e419774479f to 612750a12406, 15 non-merge commits touch those inputs:

- loop.go: one commit, a724e99dc (#3367). It changes one comment line, the envelope path cited in the Derivation block (internal/comms/envelope.go becomes comms/contract/envelope.go). The whole loop.go diff over the range is that one line. No code line moved.
- assign.yaml: no commit. Its sha256 is `ba7c8adabc0bc900…` at both 6e419774479f and 612750a12406, equal to the record's input digest.
- This brief: 14 commits.
  - Its own Verify changes: 75435adf1 (#2963, re-baseline of rows 1, 2 and 5), 6ed0928d9 (re-baseline so every row fails before delivery) and d9d774a40 (bump to version 3, merged via #5215). The 2026-11-10 run is the first witness of the version-3 table.
  - Other brief edits: b0bff74a0 (#3697, Context files: block rewrite).
  - Evidence and verification commits: 2d1c4de79 (#2053), e656bbcbd (#2933), 5e18ed262 (#3182), 19472d869, 0cb6f66ac, 09a3a22a4, 6a631fbf4, cbccd6149, d674e50ec and dba2df628.

Measured from the last witness, the 2026-11-02 section at 2c6c21336a60, three of those commits are newer: 6ed0928d9, dba2df628 and d9d774a40. All three touch only this brief.

The directories the old sentence named are wider than the record's inputs, and commits moved in them too. From 2c6c21336a60, one commit touches them: 017a40c96 (merged via #5293). It changes only comms/contract/deps_test.go, a test file, and does not touch the derivation. From 6e419774479f, seven commits touch them: f73ec32ea (#2255), 437c9ca04 (#2308), ce012f183 (#2731), b17e8b14f (#3051), 2cb2b41f0 (#3061, which moved the envelope contract into comms/contract), a724e99dc (#3367) and 017a40c96. tools/desk/cmd/commsloop/assign.go, the compiled mirror of assign.yaml, has no commit in the range.

What still holds. No non-comment code moved on the derivation path in loop.go or assign.yaml since the previous record. The literal `const risk = false`, the 14 risk-yes rows and their compiled mirror are unchanged. This matches the Enumeration paragraph above. The rows, digests and RISK-VALUE lines of the 2026-11-10 section are unaffected.

Commands (full clone of medici-finance/assay at d6f7a904dd30, each path passed as its own argument):

- `git log -1 --format='%H %cs %s' 4cf9795597f6` prints a `chore(status): regenerate` commit dated 2026-11-06.
- `ls docs/streams/verify-outcomes/measured-status/ | grep '^03'` prints one record, whose `sha` is 6e419774479f.
- `git log --no-merges --format='%h %cs %s' 6e419774479f..612750a12406 -- docs/streams/measured-status/brief-03-commsloop-risk-derivation.md tools/desk/cmd/commsloop/loop.go tools/desk/cmd/commsloop/assign.yaml` lists the 15 commits above.
- `git diff 6e419774479f 612750a12406 -- tools/desk/cmd/commsloop/loop.go` shows the single comment line.
- `git show 6e419774479f:tools/desk/cmd/commsloop/assign.yaml | shasum -a 256` and the same at 612750a12406 both print `ba7c8adabc0bc900…`.
- `git log --no-merges --format='%h %s' 2c6c21336a60..612750a12406 -- tools/desk/cmd/commsloop comms/contract tools/desk/internal/comms` lists 017a40c96. The same command from 6e419774479f lists the seven commits above, and from 4cf9795597f6 it lists none.

### Non-implementer verifier run — 2026-11-13 claude-opus-5-5 verifier at f9c836b11e51 (version-3 Verify table; Option 2 holds; all five rows pass)

Fresh non-implementer re-run on merged main f9c836b11e51, admitted by the dispatcher check (exit 0, binding medici-finance/assay#6380 run=3abd1704327d, carried in the attestation line under the table). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block running unbroken down to it. Since 612750a12406 (the 2026-11-10 witness), `git log --no-merges 612750a12406..f9c836b11e51` over tools/desk/cmd/commsloop, comms/contract, tools/desk/internal/comms and this brief lists only the two 2026-11-10 Evidence commits (48af248ff, d6f7a904d), which touch this brief alone. No Verify row is classed check:ci, so the container bracket does not apply; every row ran on the host. `deskpathguard rederive` reads 5 rows from base and 0 author-added. The table below is the witness that `statusgen verifyrun --fail-first --base 9509504ef56b --rows 1,2,3,4,5` (v1.0.83, darwin-arm64, go1.27.4) wrote in write mode from the admitted home on a clean tree (exit 0), with TMPDIR and the Go caches outside the home. The base is the parent of the delivering change 0842782a4b09, the change row 5 resolves at this commit. The tool chose no risk-bearing row (frontmatter risk all no, no row tag), so every Base cell reads not-selected. `statusgen verifyrun --check` on the brief: 5 pass, 0 fail, 0 could-not-run/missing of 5 Verify rows, 0 author-added.

Attempts: attempt 1 (2026-11-13T04:48:36Z to 04:48:42Z, rows 1 to 5) was the same command with `--dry-run`; all five rows passed with the digests below, and it is superseded by attempt 2 (2026-11-13T04:50:23Z to 04:50:29Z, rows 1 to 5), the write-mode run whose witness follows.

Verification-Attestation: medici-finance/assay#6380 run=3abd1704327d649add7724bab0dae3c2e5c5e657c888deee18bf90db6384ea37 source=f9c836b11e51bd5f9661b0da40f7a63ed1c18f0e brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Reading of the witness (plain prose, no row credit):
- Row 1's output digest is the digest of `RISK-SOURCE-OK`, row 2's of `RISK-BACKSTOP-OK`, and rows 3 and 4 carry the empty-output digest. Row 5 exits 0 only when the Option 2 summary line prints, because the literal is retained. All five digests equal the 2026-11-10 witness.
- The Runner cells carry the tool's note that the read recorder is Linux-only and could not check on this darwin host. The rows themselves ran and passed.
- Supplemental base observation (no acceptance credit): in a scratch clone outside the home at 9509504ef56b, all five rows exit 1, and row 5 prints `no delivering change resolves on HEAD`. This matches the fail-first claims in the Expect cells.
- Supplemental mutation probes (no acceptance credit), in a scratch clone at f9c836b11e51: a `Risk` field added to `Envelope` turns row 1 red; a blank line between the block and the literal turns rows 1 to 4 red; renaming `TestRefuseMalformed` turns row 1 red; `Native: true` in main.go's `Loop` literal turns row 2 red; moving the assign.yaml line 38 risk-yes row to tier session turns row 2 red; removing #1722 from the block turns row 4 red. The unmutated clone passes rows 1 to 5.
- Derivation facts re-checked by hand at f9c836b11e51: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and DisallowUnknownFields is called at line 147. All 14 risk "yes" rows of assign.yaml (lines 38 to 75) are tier human, and all 14 `Risk: true` entries of the compiled table in assign.go (lines 125 to 162) are TierHuman. No non-test commsloop source sets Native; the field is declared at loop.go line 71.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal: every changed loop.go line is a comment. No commit since 612750a12406 touches those code paths. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162) and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first, then the risk-yes rows, then Native. All three can be undone by an edit and a redeploy.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today. The Envelope struct (comms/contract/envelope.go:88) has no risk field, and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's own action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test commsloop code at f9c836b11e51. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). A grep and the compiled-table invariant test (row 2) both show that no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at f9c836b11e51 (version-3 table, Option 2). Gate: model; the brief is already verified, so status is left where it is and no outcome record is written.

### Non-implementer verifier run — 2026-11-13 claude-opus-5-5 verifier at 48e6fddbec36 (version-3 Verify table; Option 2 holds; all five rows pass)

Fresh non-implementer re-run on merged main 48e6fddbec36, admitted by the dispatcher check (exit 0, binding medici-finance/assay#6452 run=b1efe21d4ec8, carried in the attestation line under the table). Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244 running unbroken down to it. Since f9c836b11e51 (the earlier 2026-11-13 witness), `git log --no-merges f9c836b11e51..48e6fddbec36` over tools/desk/cmd/commsloop, comms/contract, tools/desk/internal/comms and this brief lists only the Evidence commit 5d3b62cb2, which touches this brief alone. No Verify row is classed check:ci, so the container bracket does not apply; every row ran on the host. `deskpathguard rederive` reads 5 rows from base and 0 author-added. The table below is the witness that `statusgen verifyrun --fail-first --base 9509504ef56b --rows 1,2,3,4,5` (v1.0.83, darwin-arm64, go1.27.4) wrote in write mode from the admitted home on a clean tree (exit 0), with TMPDIR and the Go caches outside the home. The base is the parent of the delivering change 0842782a4b09, the change row 5 resolves at this commit. The tool chose no risk-bearing row (frontmatter risk all no, no row tag), so every Base cell reads not-selected. `statusgen verifyrun --check` on the brief: 5 pass, 0 fail, 0 could-not-run/missing of 5 Verify rows, 0 author-added.

Attempts: one attempt (2026-11-13T23:20:28Z to 23:20:36Z, rows 1 to 5), the write-mode run whose witness follows.

Verification-Attestation: medici-finance/assay#6452 run=b1efe21d4ec80a263c85441bf17fdf5f9c43cbf035af078d7fd8469ad3b53969 source=48e6fddbec36ccf2e2b9e5da720244c450796021 brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Reading of the witness (plain prose, no row credit):
- Row 1's output digest is the digest of `RISK-SOURCE-OK`, row 2's of `RISK-BACKSTOP-OK`, and rows 3 and 4 carry the empty-output digest. Row 5 prints the consumers report, whose summary line is `summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing` (re-run by hand outside the home); it exits 0 only when that line prints, because the literal is retained. All five digests equal the f9c836b11e51 witness.
- The Runner cells carry the tool's note that the read recorder is Linux-only and could not check on this darwin host. The rows themselves ran and passed.
- Supplemental base observation (no acceptance credit): in a scratch clone outside the home at 9509504ef56b, all five rows exit 1, and row 5 prints `no delivering change resolves on HEAD`. This matches the fail-first claims in the Expect cells.
- Supplemental mutation probes (no acceptance credit), in a scratch clone at 48e6fddbec36: a `Risk` field added to `Envelope` turns row 1 red; renaming `TestRefuseMalformed` turns row 1 red; a blank line between the block and the literal turns rows 1 to 4 red; `Native: true` in main.go's `Loop` literal turns row 2 red; moving the assign.yaml line 38 risk-yes row to tier session turns row 2 red; removing #1722 from the block turns row 4 red; un-numbering class 7 turns row 4 red. The unmutated clone passes rows 1 to 5.
- Derivation facts re-checked by hand at 48e6fddbec36: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and DisallowUnknownFields is called at line 147. All 14 risk "yes" rows of assign.yaml (lines 38 to 75) are tier human, and all 14 `Risk: true` entries of the compiled table in assign.go (lines 125 to 162) are TierHuman. No non-test commsloop source sets Native; the field is declared at loop.go line 71.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal: every changed loop.go line is a comment. No commit since f9c836b11e51 touches those code paths. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162) and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first, then the risk-yes rows, then Native. All three can be undone by an edit and a redeploy.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today. The Envelope struct (comms/contract/envelope.go:88) has no risk field, and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's own action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test commsloop code at 48e6fddbec36. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). A grep and the compiled-table invariant test (row 2) both show that no risk-yes row maps to any other tier.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at 48e6fddbec36 (version-3 table, Option 2). Gate: model; the brief is already verified, so status is left where it is and no outcome record is written.

### Non-implementer verifier run — 2026-11-22 claude-opus-5-5 verifier at e4acd02ff3eb (version-3 Verify table; Option 2 holds; all five rows pass, Linux host lane)

Fresh non-implementer re-run on merged main e4acd02ff3eb2724940ece59d38b1f646f9dee9f, woken by a change to this brief's inputs. Admission: `deskdispatch --check-verifier --root <home> --brief <this brief>` exited 0 before any row ran, with the home clean, binding medici-finance/assay#7463 run=60ef8e07e916 source=e4acd02ff3eb model=claude-opus-5-5 tier=strong, carried in the attestation line under the table. Host: the OrbStack Linux VM assay-verify-amd64-20261021 (Ubuntu 24.04 amd64, git 2.56.1, go1.27.4, deskdispatch v1.0.90 and statusgen v1.0.89 release binaries from /opt/desk-tools/bin, no locally built binary), with KUBECONFIG=/dev/null, every inherited GIT_* variable unset, GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT=0, GIT_TERMINAL_PROMPT=0, GOTOOLCHAIN=local, and TMPDIR and the Go caches outside the home.

Option 2 still holds: the literal `const risk = false` is at tools/desk/cmd/commsloop/loop.go line 302, with the `Derivation:` block from line 244 running unbroken down to it. Since 48e6fddbec36 (the last landed witness), `git diff --stat 48e6fddbec36 e4acd02ff3eb` over tools/desk/cmd/commsloop, comms/contract, tools/desk/internal/comms and this brief shows only this brief's Evidence section (31 lines added, commit 359b081e4); no code input changed. `deskpathguard rederive` reads 5 rows from base and 0 author-added.

No Verify row is classed check:ci, so the container bracket does not apply and the default unshare sandbox wraps no row (no Result cell carries a sandbox token). All five rows ran in one host-lane invocation: `statusgen verifyrun --brief <this brief> --fail-first --base 9509504ef56b715fa8fabbba60006f6d6902e595 --delivering-commit 0842782a4b09c4cab237e1300fbe10ff0fb2281c --rows 1,2,3,4,5`, in write mode, exit 0. The delivering commit is the change row 5 resolves at this source (0842782a4b09, #1724), and the base is its first parent. Fail-first: the tool printed "--fail-first: no risk-bearing row among the selected rows; every row is recorded not-selected at base", because the frontmatter risk answers are all no and no row carries a risk-bearing tag, so every Base cell reads not-selected. The table below is the witness that run wrote.

Attempts: one attempt (2026-11-22T20:37:13Z to 2026-11-22T20:39:05Z, rows 1 to 5), the write-mode run whose witness follows. No attempt was discarded.

Verification-Attestation: medici-finance/assay#7463 run=60ef8e07e916736cf31c53db519a468d83243b1af7dabaa1f3d700775ea4ec2e source=e4acd02ff3eb2724940ece59d38b1f646f9dee9f brief=docs/streams/measured-status/brief-03-commsloop-risk-derivation.md model=claude-opus-5-5 tier=strong

Reading of the witness (plain prose, no row credit):
- `statusgen verifyrun --check` on the brief after the run: exit 0, "5 pass, 0 fail, 0 could-not-run/missing (of 5 Verify rows); 0 author-added with no acceptance credit".
- Rows 1 to 4 carry the same output digests as the 2026-11-13 witnesses: row 1 is the digest of `RISK-SOURCE-OK`, row 2 of `RISK-BACKSTOP-OK`, and rows 3 and 4 the empty-output digest. Row 5's digest (sha256:a6c0e8b0492d) differs from the earlier darwin witnesses (sha256:d21c16d7adac). The row exits 0 only when the Option 2 summary line prints, because the literal is retained. A supplemental probe (no acceptance credit), `statusgen --consumers --root <scratch clone at 0842782a4b09> --brief assay:assay:measured-status:03 --base 9509504ef56b`, run outside the home, exited 0 and printed `summary: 0 corroborated, 0 disproved, 1 unchecked, 0 brief(s) claiming nothing`. Its one UNCHECKED entry is the follow-up edge to #1722, which names no stream/NN brief and stays the reviewer's call. The changed row-5 digest is not explained from the hash alone.
- Each Runner cell carries the tool's own note "(reads could-not-check: a system call from another ABI)": the Linux read-set recorder stopped on a system call from a non-native ABI, so no read set was recorded. The rows themselves ran and passed.
- Derivation facts re-checked by hand at e4acd02ff3eb: the Envelope struct (comms/contract/envelope.go line 88) has no risk field, and DisallowUnknownFields is called at line 147. A grep over the non-test Go source in comms/contract and tools/desk/internal/comms finds no `json:"risk` tag and no field named `Risk`. All 14 risk "yes" rows of assign.yaml (lines 38 to 75) are tier human, and all 14 `Risk: true` entries of the compiled table in assign.go (lines 125 to 162) are TierHuman. No non-test commsloop source sets Native; the field is declared at loop.go line 71.

Enumeration (risk-bearing values). The delivering change 0842782a4b09 and its follow-up a724e99dcd89 introduce or change no literal: `git show -U0` over their Go and YAML files has no changed line that is not a `//` comment. No commit since 48e6fddbec36 touches those code paths. The values the Deliverables name are the `risk` constant (loop.go line 302), the risk-yes to tier-human rows (assign.yaml lines 38 to 75, mirrored at assign.go lines 125 to 162) and the Native zero value that bounds the residual gap (loop.go line 71). Ranked by what breaks if wrong: the `risk` constant first, then the risk-yes rows, then Native. All three can be undone by an edit and a redeploy.

RISK-VALUE: DERIVED — risk = false @ tools/desk/cmd/commsloop/loop.go:302 — no sender can express a risk signal today. The Envelope struct (comms/contract/envelope.go:88) has no risk field, and DisallowUnknownFields (comms/contract/envelope.go:147) refuses one at parse, so false is exactly what an envelope-derived read would return. The assign table's risk axis only narrows, so false grants no more autonomy than the router's own action choice already gives. This holds only while Loop.Native stays at its zero value, which is still true of all non-test commsloop code at e4acd02ff3eb. #1722 tracks the wiring that would replace the literal.

RISK-VALUE: DERIVED — risk "yes" rows tier = human @ tools/desk/cmd/commsloop/assign.yaml:38 (14 rows, lines 38 to 75; compiled mirror at tools/desk/cmd/commsloop/assign.go:125 to 162) — this follows the standing rule that any risk:yes goes to a human gate, as the table header states (assign.yaml lines 17 to 20). A grep and the compiled-table invariant test (row 2) both show that no risk-yes row maps to any other tier.

Post-edit admission witness: after this Evidence section was written, `deskdispatch --check-verifier --root <home> --brief <this brief>` at 2026-11-22T20:43:16Z exited 0 with the same binding (Issue 7463, Run 60ef8e07e916, Source e4acd02ff3eb, Model claude-opus-5-5, Tier strong), and `statusgen verifyrun --check` still read 5 pass, 0 fail, 0 could-not-run/missing of 5 Verify rows.

**VERIFY: PASS** — 5/5 Verify rows pass with 0 fail and 0 could-not-run at e4acd02ff3eb (version-3 table, Option 2, Linux host lane). Gate: model; the brief is already verified, so status is left where it is.





## Review
Gate: model (from frontmatter). Reviewer records verdict + date in the stream README table.
