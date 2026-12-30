---
brief: assay:assay:desk-tools:03
title: Published-tree residual-identity scrub — drive the cold-read to an independent CLEAN
why: >-
  When a tree is published from a private origin, a tokens-only leak-sweep passing over it does
  not make it identity-clean: doc-comments, write-indicator rules, and test fixtures can still
  read as the origin's product long after the risk-path config is genericized. checked-clean is
  necessary, never sufficient. This brief owns the mechanical genericization of the residual
  origin-identity in the published `tools/desk` tree, ratchets the residue class into the
  leak-sweep token set so it cannot regress silently, and gates "done" on a FRESH independent
  cold-read of the committed tree returning CLEAN — the mechanical sweep is not self-certifying,
  and that is the whole lesson.
wave: 1
depends: []
unblocks: []
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-12 by Fable session; re-homed to the desk-tools board 2026-08-26
sources:
  - "A multi-pass independent cold-read of the staged desk-tools tree returned HAS-BLOCKERS: the tree still read as its private origin's product in compiled-source doc-comments, a write-indicator rule, and test fixtures that the prose and config passes had not touched. A tokens-only leak-sweep passed over that same tree, re-proving that checked-clean is not identity-clean."
  - "The leak-sweep tool and its three-state interface (checked-clean / checked-failed / could-not-check), and the token-file floor rules that bind an ADD-only ratchet."
exec-tier: strong
exec-tier-why: >-
  The fixture half is safety plumbing where a subtle error survives green tests: the classifier
  fixtures encode token-SHAPE cases (case segmentation, path-segment shape, digit placement); a
  replacement that changes the shape quietly stops exercising the branch it pinned while the
  suite stays green.
gate-why: >-
  The human gate carries the anti-self-certification lesson: they confirm (1) the FRESH cold-read
  was run by an INDEPENDENT session — not the implementer, not this brief's author — against the
  COMMITTED tree, and returned CLEAN; and (2) fixture replacements preserved classifier-relevant
  token SHAPES so the detection tests still exercise the branches they pinned (a weakened fixture
  is a silent detection regression no green suite reports). `sensitive-data: no` here: this
  re-homed brief carries the mechanism only — the enumerated residue set was the withheld value
  and is not restated on a public surface.
version: 2
id: 81a0f56b-2959-4b38-8c31-13e58b440b28
files:
    - tools/desk/
holds:
    - id: Q2
      ask: May the leak scan miss a listed name inside a joined word, such as fooName? The brief asks that such leftovers be caught.
      why: 'Task 3 requires case-folding "so a camel-cased survivor of a rename is still caught", but word matching does not fire on camel-case compounds. Measured with probes: `<token>Repo` and `foo<Token>()` produce no hit, while the bare, all-caps and dotted forms do. The private record names such a compound as a residue shape. The entry''s own stated reason ("word-matched so it cannot bleed into a larger token") conflicts with Task 3, and choosing between them is an owner call that this verifier cannot derive.'
      state: open
      on-card: true
checks:
  - id: "1"
    class: host
    run: cd tools/desk && go build ./... && go test ./...
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: test -f tools/desk/go.mod && o=$(gofmt -l tools/desk) && test -z "$o"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no unformatted file. `TestGofmtClean` in `tools/desk` holds the same line in CI
  - id: "3"
    class: host
    env: service:leak-sweep-kit:ASSAY_TEST_RESIDUE_KIT
    run: 'k="${ASSAY_TEST_RESIDUE_KIT:?folder with the withheld pattern files of this brief, one pattern per line: r3-sub.txt, r3-word.txt, r4.txt, r4a.txt, r5.txt, r5-re.txt; base.txt, the baseline revision before the scrub; probe.txt, one line with a residue token}" && t=$(mktemp -d) && trap ''rm -rf "$t"'' 0 && test -n "$(git ls-files -- tools/desk)" && for f in r3-sub.txt r3-word.txt; do test -s "$k/$f" || { echo "could-not-check: the kit has no $f"; exit 3; }; done && { git grep -nIiF -f "$k/r3-sub.txt" -- tools/desk > "$t/hits"; test $? -eq 1; } && echo "r3-sub.txt: no hit in the tree" && { git grep -nIiwF -f "$k/r3-word.txt" -- tools/desk > "$t/hits"; test $? -eq 1; } && echo "r3-word.txt: no hit in the tree"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'r3-sub.txt: no hit in the tree'}
      - {kind: lines, op: contains, value: 'r3-word.txt: no hit in the tree'}
      - {kind: exit, op: unknown, value: "3"}
    text: 'both greps find nothing (git grep exits 1 on no match, so an error exit is red): no origin-product residue anywhere in `tools/desk`'
  - id: 3a
    class: host
    env: service:leak-sweep-kit:ASSAY_TEST_RESIDUE_KIT,ASSAY_TEST_ORIGIN_CHECKOUT
    run: 'k="${ASSAY_TEST_RESIDUE_KIT:?folder with the withheld pattern files of this brief, one pattern per line: r3-sub.txt, r3-word.txt, r4.txt, r4a.txt, r5.txt, r5-re.txt; base.txt, the baseline revision before the scrub; probe.txt, one line with a residue token}" && o="${ASSAY_TEST_ORIGIN_CHECKOUT:?folder of a checkout of the private origin that holds the revision written in base.txt}" && for f in r3-sub.txt r3-word.txt base.txt; do test -s "$k/$f" || { echo "could-not-check: the kit has no $f"; exit 3; }; done && r=$(cat "$k/base.txt") && { git -C "$o" cat-file -e "$r^{commit}" 2>/dev/null || { echo "could-not-check: that checkout does not hold the baseline revision"; exit 3; }; } && git -C "$o" grep -qIiF -f "$k/r3-sub.txt" "$r" -- tools/desk && echo "r3-sub.txt: hits at the baseline" && git -C "$o" grep -qIiwF -f "$k/r3-word.txt" "$r" -- tools/desk && echo "r3-word.txt: hits at the baseline"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'r3-sub.txt: hits at the baseline'}
      - {kind: lines, op: contains, value: 'r3-word.txt: hits at the baseline'}
      - {kind: exit, op: unknown, value: "3"}
    text: the same grep shapes hit at the pre-scrub baseline, so row 3's empty means absent, not broken
  - id: "4"
    class: host
    env: service:leak-sweep-kit:ASSAY_TEST_RESIDUE_KIT,ASSAY_TEST_ORIGIN_CHECKOUT
    run: 'k="${ASSAY_TEST_RESIDUE_KIT:?folder with the withheld pattern files of this brief, one pattern per line: r3-sub.txt, r3-word.txt, r4.txt, r4a.txt, r5.txt, r5-re.txt; base.txt, the baseline revision before the scrub; probe.txt, one line with a residue token}" && o="${ASSAY_TEST_ORIGIN_CHECKOUT:?folder of a checkout of the private origin that holds the revision written in base.txt}" && t=$(mktemp -d) && trap ''rm -rf "$t"'' 0 && test -n "$(git ls-files -- tools/desk)" && for f in r4.txt r4a.txt base.txt; do test -s "$k/$f" || { echo "could-not-check: the kit has no $f"; exit 3; }; done && r=$(cat "$k/base.txt") && { git -C "$o" cat-file -e "$r^{commit}" 2>/dev/null || { echo "could-not-check: that checkout does not hold the baseline revision"; exit 3; }; } && { git grep -nIF -f "$k/r4.txt" -- tools/desk > "$t/hits"; test $? -eq 1; } && echo "r4.txt: no hit in the tree" && { git grep -nIF -f "$k/r4a.txt" -- tools/desk '':!tools/desk/internal/deskkit/riskpath*.go'' > "$t/hits"; test $? -eq 1; } && echo "r4a.txt: no hit in the tree" && git grep -qF -e medici-finance/assay -- tools/desk/go.mod && echo "go.mod: names the public module" && git -C "$o" grep -qIF -f "$k/r4.txt" "$r" -- tools/desk && echo "r4.txt: hits at the baseline" && git -C "$o" grep -qIF -f "$k/r4a.txt" "$r" -- tools/desk && echo "r4a.txt: hits at the baseline"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'r4.txt: no hit in the tree'}
      - {kind: lines, op: contains, value: 'r4a.txt: no hit in the tree'}
      - {kind: lines, op: contains, value: 'go.mod: names the public module'}
      - {kind: lines, op: contains, value: 'r4.txt: hits at the baseline'}
      - {kind: lines, op: contains, value: 'r4a.txt: hits at the baseline'}
      - {kind: exit, op: unknown, value: "3"}
    text: both greps empty (case-sensitive fixed strings; the risk-path base and its ratified tests are excluded, being another brief's surface), the public module self-reference is still in `go.mod`, and both pattern sets hit at the baseline
  - id: "5"
    class: host
    env: service:leak-sweep-kit:ASSAY_TEST_RESIDUE_KIT,ASSAY_TEST_ORIGIN_CHECKOUT
    run: 'k="${ASSAY_TEST_RESIDUE_KIT:?folder with the withheld pattern files of this brief, one pattern per line: r3-sub.txt, r3-word.txt, r4.txt, r4a.txt, r5.txt, r5-re.txt; base.txt, the baseline revision before the scrub; probe.txt, one line with a residue token}" && o="${ASSAY_TEST_ORIGIN_CHECKOUT:?folder of a checkout of the private origin that holds the revision written in base.txt}" && t=$(mktemp -d) && trap ''rm -rf "$t"'' 0 && test -n "$(git ls-files -- tools/desk)" && for f in r5.txt r5-re.txt base.txt; do test -s "$k/$f" || { echo "could-not-check: the kit has no $f"; exit 3; }; done && r=$(cat "$k/base.txt") && { git -C "$o" cat-file -e "$r^{commit}" 2>/dev/null || { echo "could-not-check: that checkout does not hold the baseline revision"; exit 3; }; } && { git grep -nIF -f "$k/r5.txt" -- tools/desk > "$t/hits"; test $? -eq 1; } && echo "r5.txt: no hit in the tree" && { git grep -nIE -f "$k/r5-re.txt" -- tools/desk > "$t/hits"; test $? -eq 1; } && echo "r5-re.txt: no hit in the tree" && git -C "$o" grep -qIF -f "$k/r5.txt" "$r" -- tools/desk && echo "r5.txt: hits at the baseline" && git -C "$o" grep -qIE -f "$k/r5-re.txt" "$r" -- tools/desk && echo "r5-re.txt: hits at the baseline"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'r5.txt: no hit in the tree'}
      - {kind: lines, op: contains, value: 'r5-re.txt: no hit in the tree'}
      - {kind: lines, op: contains, value: 'r5.txt: hits at the baseline'}
      - {kind: lines, op: contains, value: 'r5-re.txt: hits at the baseline'}
      - {kind: exit, op: unknown, value: "3"}
    text: the operating record is gone (no real origin commit id, provenance id, dated ref or private-tracker alias), and both pattern sets, the fixed strings and the extended regular expressions, hit at the baseline, so neither empty grep passes on a pattern that cannot match
  - id: "6"
    class: host
    run: |-
      names() { (cd "$1/tools/desk" && go test ./internal/deskkit/ -v -count=1 -timeout 1800s) > "$2.log" 2>&1; if ! awk '/^(ok|FAIL)[[:space:]]+github\.com\// { whole = (last ~ /(PASS|FAIL)$/) } { last = $0 } END { exit !whole }' "$2.log"; then echo "the tests in $1 did not run to the end"; tail -n 5 "$2.log"; return 1; fi; sed -n 's/^=== RUN *//p' "$2.log" | sort -u > "$2"; }
      d=$(mktemp -d) && git worktree add -q --detach "$d/base" 61eb62a4a61b && names "$d/base" "$d/names-base.txt" && names . "$d/names-head.txt" && test -s "$d"/names-base.txt && sed -e 's@/example-org/example-c[a-z]*$@/example-org/unlisted-repo@' -e 's@(old_[a-z]*#16_fixture)$@(old_instance-shape_fixture)@' -e 's@/release:_remove_reports_it_existed,_then_is_an_idempotent_no-op$@/release:_remove_only_the_exact_observed_revision@' "$d"/names-base.txt | sort -u > "$d"/names-want.txt && comm -23 "$d"/names-want.txt "$d"/names-head.txt > "$d"/lost.txt && cat "$d"/lost.txt && test ! -s "$d"/lost.txt
    expect:
      - {kind: exit, op: ==, value: "0"}
    timeout: 45m
    text: no deskkit test or subtest that ran at the pre-rework commit `61eb62a4a61b` is missing today, apart from the two renames and the one replacement written in the command; the base list is non-empty, so an empty difference is not two failed builds
  - id: "7"
    class: host
    run: git cat-file -e HEAD:tools/desk/README.md && git cat-file -e HEAD:tools/desk/go.mod && test -s tools/desk/README.md && grep -x 'module github.com/medici-finance/assay/tools/desk' tools/desk/go.mod
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the published tree is present in this repository. This repository has no staging step: the tree is published here as its end state, so the committed tree IS the swept surface for rows 8 and 9, exported fresh by each'
  - id: "8"
    class: host
    env: service:leak-sweep-kit:ASSAY_TEST_SWEEP_TOOL,ASSAY_TEST_SWEEP_TOKENS,ASSAY_TEST_SWEEP_SHAPE_ALLOW
    run: 'w="${ASSAY_TEST_SWEEP_TOOL:?path of the built leaksweep program}" && m="${ASSAY_TEST_SWEEP_TOKENS:?path of the private token map that leaksweep reads}" && a="${ASSAY_TEST_SWEEP_SHAPE_ALLOW:?path of the reviewed shape-allow file of the sweep owner}" && { test -x "$w" && test -s "$m" && test -r "$a" || { echo "could-not-check: no leaksweep program, token map or shape-allow file at the given path"; exit 3; }; } && t=$(mktemp -d) && trap ''rm -rf "$t"'' 0 && mkdir "$t/tree" && git archive HEAD tools/desk | tar -x -C "$t/tree" && { echo "shape-allow sha256=$(sha256sum < "$a" | cut -d " " -f 1)"; "$w" run --tree "$t/tree" --tokens "$m" --shape-allow "$a" --engines legacy > "$t/out" 2>&1; echo "sweep-exit=$?"; echo "could-not-check=$(grep -cF could-not-check "$t/out")"; echo "checked-clean=$(grep -cF checked-clean "$t/out")"; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: sweep-exit=0}
      - {kind: lines, op: contains, value: could-not-check=0}
      - {kind: stdout, op: regex, value: '(?m)^checked-clean=[1-9][0-9]*$'}
      - {kind: stdout, op: regex, value: '(?m)^shape-allow sha256=[0-9a-f]{64}$'}
      - {kind: exit, op: unknown, value: "3"}
    text: the sweep runs with `--engines legacy`, the merge gate's pinned engine set (driver ruling; the stock-detector engines are advisory for this row), exits 0 with zero `could-not-check` and a positive `checked-clean` count. It reads the sweep owner's reviewed shape-allow file, so clean means clean apart from the exact values that file permits; the Evidence names the file's SHA-256. NECESSARY, NOT SUFFICIENT; row 11 is the gate
    unmatched:
      - 'That the shape-allow file is the one the sweep owner reviewed, taken from the trusted revision: whoever sets the path answers for it.'
  - id: "9"
    class: host
    tags: [mutation]
    env: service:leak-sweep-kit:ASSAY_TEST_RESIDUE_KIT,ASSAY_TEST_SWEEP_TOOL,ASSAY_TEST_SWEEP_TOKENS,ASSAY_TEST_SWEEP_SHAPE_ALLOW
    run: 'k="${ASSAY_TEST_RESIDUE_KIT:?folder with the withheld pattern files of this brief, one pattern per line: r3-sub.txt, r3-word.txt, r4.txt, r4a.txt, r5.txt, r5-re.txt; base.txt, the baseline revision before the scrub; probe.txt, one line with a residue token}" && w="${ASSAY_TEST_SWEEP_TOOL:?path of the built leaksweep program}" && m="${ASSAY_TEST_SWEEP_TOKENS:?path of the private token map that leaksweep reads}" && a="${ASSAY_TEST_SWEEP_SHAPE_ALLOW:?path of the reviewed shape-allow file of the sweep owner}" && { test -x "$w" && test -s "$m" && test -r "$a" || { echo "could-not-check: no leaksweep program, token map or shape-allow file at the given path"; exit 3; }; } && t=$(mktemp -d) && trap ''rm -rf "$t"'' 0 && for f in probe.txt; do test -s "$k/$f" || { echo "could-not-check: the kit has no $f"; exit 3; }; done && mkdir "$t/tree" && git archive HEAD tools/desk | tar -x -C "$t/tree" && cp "$k/probe.txt" "$t/tree/tools/desk/PROBE.md" && { "$w" run --tree "$t/tree" --tokens "$m" --shape-allow "$a" --engines legacy > "$t/red" 2>&1; echo "with-probe-exit=$?"; echo "checked-failed=$(grep -cF checked-failed "$t/red")"; echo "names-probe=$(grep -cF PROBE.md "$t/red")"; rm "$t/tree/tools/desk/PROBE.md"; "$w" run --tree "$t/tree" --tokens "$m" --shape-allow "$a" --engines legacy > "$t/green" 2>&1; echo "without-probe-exit=$?"; echo "checked-clean=$(grep -cF checked-clean "$t/green")"; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^with-probe-exit=[1-9][0-9]*$'}
      - {kind: stdout, op: regex, value: '(?m)^checked-failed=[1-9][0-9]*$'}
      - {kind: stdout, op: regex, value: '(?m)^names-probe=[1-9][0-9]*$'}
      - {kind: lines, op: contains, value: without-probe-exit=0}
      - {kind: stdout, op: regex, value: '(?m)^checked-clean=[1-9][0-9]*$'}
      - {kind: exit, op: unknown, value: "3"}
    text: on the same engine set and shape-allow file as row 8 (`--engines legacy`), with the probe in an export (never a real checkout) the sweep exits non-zero and reports `checked-failed` naming the probe file; with the probe removed the same export sweeps clean again
    unmatched:
      - 'That the shape-allow file is the one the sweep owner reviewed, taken from the trusted revision: whoever sets the path answers for it.'
  - id: "10"
    class: host
    env: service:leak-sweep-kit:ASSAY_TEST_SWEEP_TOKENS,ASSAY_TEST_SWEEP_TOKENS_BEFORE
    run: 'm="${ASSAY_TEST_SWEEP_TOKENS:?path of the private token map that leaksweep reads}" && b="${ASSAY_TEST_SWEEP_TOKENS_BEFORE:?path of the same token map as it was before the change of this brief}" && { test -s "$m" && test -s "$b" || { echo "could-not-check: no token map at a given path"; exit 3; }; } && t=$(mktemp -d) && trap ''rm -rf "$t"'' 0 && yq eval ''.tokens[].allow[]?.path'' "$m" > "$t/allow" && yq eval ''.tokens[].token'' "$b" | sort > "$t/tok0" && yq eval ''.tokens[].token'' "$m" | sort > "$t/tok1" && yq eval ''.tokens[] | .token + "::" + .match + "::" + .control'' "$b" | sort > "$t/tup0" && yq eval ''.tokens[] | .token + "::" + .match + "::" + .control'' "$m" | sort > "$t/tup1" && { echo "tokens-before=$(grep -c . "$t/tok0")"; echo "prefix-allows=$(grep -c -e "/$" "$t/allow")"; echo "tokens-gone=$(comm -23 "$t/tok0" "$t/tok1" | wc -l | tr -d " ")"; echo "tuples-gone=$(comm -23 "$t/tup0" "$t/tup1" | wc -l | tr -d " ")"; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^tokens-before=[1-9][0-9]*$'}
      - {kind: lines, op: contains, value: prefix-allows=0}
      - {kind: lines, op: contains, value: tokens-gone=0}
      - {kind: lines, op: contains, value: tuples-gone=0}
      - {kind: exit, op: unknown, value: "3"}
    text: 'the token-file floors hold: no `allow:` path ends in a slash (no directory-prefix allow), every base token is still present, and every base (token, match, control) tuple is still present (ADD-only)'
  - id: "11"
    class: host
    tags: [risk-bearing]
    run: 'grep -nE ''^- Cold-read verdict: CLEAN; runner: .+; tree: [0-9a-f]{12,40}$'' docs/streams/desk-tools/brief-03-published-tree-residual-scrub.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the Evidence section carries the FRESH INDEPENDENT COLD-READ verdict line: an independent session (NOT the implementer, NOT this brief''s author) cold-read the committed `tools/desk` end-to-end for origin/product identity and its verbatim verdict, runner identity and the tree''s commit are recorded. PRESENCE gate only; its quality and independence are the human review gate''s item. HAS-BLOCKERS re-opens the residue set, and the sweep''s green (row 8) does not overrule it'
  - id: "12"
    class: host
    run: cd statusgen && go run . --root .. --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: Q1
    class: model
    target: Was the reading behind check 11 independent and complete, and are the four findings of the reading of 15 December gone? Check 11 only proves that a line with CLEAN stands in the brief. A good answer names who read, shows that this session neither wrote the brief nor did the work, that it covered the whole of tools/desk at a commit after the repairs, and what became of each of the four findings, by its number only and without the withheld words. A finding that is still in the tree is a fail, unless a comment by a person that is linked here accepts it.
  - id: "13"
    class: ci
    run: 'grep -E ''^- Cold-read verdict: '' docs/streams/desk-tools/brief-03-published-tree-residual-scrub.md | tail -n 1 | grep -E ''^- Cold-read verdict: CLEAN; runner: .+; tree: [0-9a-f]{12,40}$'''
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the last recorded cold-read verdict is CLEAN; a HAS-BLOCKERS verdict recorded after a CLEAN one turns this check red
---

# Brief 03 — Published-tree residual-identity scrub — drive the cold-read to an independent CLEAN

The published `tools/desk` tree is a fresh, history-free copy of source developed from a private
origin. This brief mutates SOURCE content (comments, examples, fixtures) so the tree stops
reading as the origin's product. It certifies nothing and publishes nothing on its own: the
mechanical scrub feeds the standing security-review gate and the human public-copy gate, and
replaces neither.

> **Withheld value.** The concrete residue set — the exact origin-specific tokens, the file:line
> locations, and the product vocabulary the cold-read found — is the withheld value of this scrub
> and is NOT restated here. The mechanism is public; the enumerated targeting aid stays out of
> any public surface. An implementer works the residue from the private cold-read record, never
> from a public restatement.

## Dependencies
The risk-path / taxonomy / grouping briefs this originally depended on (which genericize the
compiled origin-map before the cold-read can return CLEAN) have landed outside this stream, so no
typed `depends:` edge remains. The mechanical scrub may be prepared in parallel, but the terminal
Verify rows run against a tree with all of those landed.

## Context
files:
- `tools/desk/` — the residual-scrub edit surface across `tools/desk` compiled-source doc-comments and test fixtures (worked from the private cold-read record — the greps are the contract, not restated here), plus the leak-sweep token set (ADD-only ratchet).

facts:
- `leaksweep run --tree DIR` is three-state and TOKENS-ONLY, case-sensitive — which is exactly
  why the terminal gate is a fresh independent cold-read, not the sweep. Checked-clean is
  necessary, never sufficient.
- The staging step materialised the tree for the copy disposition and had to report STAGED (exit 0);
  INCOMPLETE/REFUSED was a STOP routed to the publication owner, never worked around here. The
  tree is now published in this repository as its end state, so the committed tree is the swept
  surface and row 7 asserts that topology instead.
- token-SHAPE preservation rule: a fixture replacement must preserve the classifier-relevant
  shape of what it replaces — length class, case pattern, digit placement, separator/segment
  structure. Same-shape is what keeps the detection tests exercising the same branches.
- the module path and repo self-references for the public home are ACCEPTED (a kept
  self-reference); the residue greps are scoped so they do not flag it.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity
  does).
- Never touch the risk-path compiled base or the live write-indicator rule — those belong to the
  briefs that own them, behind their own ordering guards; scrubbing them here would silently
  weaken a guard. This brief owns only the PROSE and fixture residue those briefs leave behind.
- The token set is ADD-only here: no entry removed, no `match:`/`control:` weakened, no
  directory-prefix `allow:` — a widening ratchet only.
- Replacements preserve classifier-relevant token SHAPE — never swap a fixture for a token of a
  different shape class.
- Stream grep conventions apply: no `\b`, no `\|` alternation inside `-E`, every negative grep
  carries a positive control, capture to a file and test `$?`.
- This brief certifies nothing and publishes nothing; the copy is the human's act behind the
  security-review gate and the human copy gate.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. Re-grep every residue item at pickup from the private cold-read record (line numbers drift;
   the greps are the contract). Report any item already fixed or newly moved as an annotation,
   not silence.
2. Apply the residual-genericization mechanically, shape-preserving. Confirm-and-keep any
   methodology-native vocabulary (the register directory names, etc.), recording the
   confirmation rather than editing it.
3. ADD the ratchet token entries for the residue class (all `ci: true`, each with a valid
   `match:` + `control:`), under the token-file floors — case-folding included, so a
   camel-cased survivor of a rename is still caught.
4. Build/test/format green (Verify rows 1–2); residue greps empty with positive controls
   (rows 3–5); fixture-coverage neighbour check (row 6) shows no coverage thinned.
5. Sweep the committed tree: the published tree is present (row 7), leaksweep certificate on a
   fresh export with zero could-not-check (row 8), ratchet mutation red (row 9), token-file
   floors hold (row 10).
6. Dispatch the FRESH INDEPENDENT COLD-READ of the committed `tools/desk` tree to a session that
   neither implemented nor authored this brief; its verbatim verdict goes in Evidence (row 11),
   headed by one line `- Cold-read verdict: <CLEAN or HAS-BLOCKERS>; runner: <identity>; tree: <commit>`.
   CLEAN is the terminal condition; HAS-BLOCKERS re-opens the residue set.
7. Do not run the copy.

## Verify (executable — no prose-only DoD items)
Rows 7–11 require the dependency briefs landed — run them against a tree with all in; recording
them earlier is BLOCKED, never PASS. Row 11 is a PRESENCE gate on the independent verdict
existing and naming its runner; its quality/independence is the human review gate's item.

Rows 3–10 read the withheld values from a private witness kit, never from this file. Each row's
command is the literal `cmd:` span; it runs from the root of a checkout of this repository at the
commit under verification and FAILS CLOSED (non-zero) when an input it needs is unset or
unreadable, so a missing kit is a red row, never a vacuous pass. The inputs, all absolute paths:

- `DT03_KIT` — a directory holding the private record's residue patterns, one fixed string per
  line: `r3-sub.txt` (case-insensitive substrings), `r3-word.txt` (case-insensitive words),
  `r4.txt` (origin names and paths), `r4a.txt` (origin infrastructure layout), `r5.txt`
  (operating record: real commit ids, provenance ids, dated refs), `r5-re.txt` (operating-record
  extended regular expressions), plus `base.txt` (the pre-scrub baseline revision in the private
  origin, for the positive controls) and `probe.txt` (one line carrying a residue-class token).
- `DT03_ORIGIN` — a checkout of the private origin that contains the `base.txt` revision.
- `DT03_SWEEP` — the `leaksweep` binary; `DT03_TOKENS` — the private token set;
  `DT03_TOKENS_BASE` — that token set as it stood before this brief's ratchet.
- `DT03_SHAPE_ALLOW` — the sweep owner's reviewed shape-allow file, read from the owner's trusted
  checkout and never from the swept tree. Each entry permits exact values in one named file.
  The runner takes its SHA-256 with `shasum -a 256` and writes it in the Observed cell of row 8's
  Evidence, because the sweep does not print it.

A row's capture files under `/tmp` and every sweep report can name withheld tokens: they stay on
the verifying machine and never enter a public surface. Every negative grep has a positive
control at the pre-scrub baseline, so a row cannot pass on a broken grep. In rows 4 and 5 the
controls run in the same command as the checks they guard. Row 3's controls are row 3a, a
separate row that must also pass: row 3 is green only together with row 3a.


## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     Row 11's cell carries the independent cold-read verdict VERBATIM plus the runner identity;
     the terminal rows (7 through 11) are recorded BLOCKED (never PASS) until the dependency
     briefs have landed. The
     "verified" status requires this section filled by someone who did NOT implement. -->

### Verification — 2026-09-25 (assay-verifier-app[bot] @ 893cd6114b03, claude-opus-5-5[1m], on-behalf-of human:ian) — VERIFY: FAIL

Execution witness (`statusgen verifyrun --brief`, statusgen built from this tree, verbatim):


Hand-written rows for the same pass. The witness table above is the verbatim output of `statusgen verifyrun` built from this tree. For rows 3 to 11 the Verify table's Command cell is prose rather than a runnable command. The witness therefore ran whatever backticked fragment it found in each cell (`test ! -s`, `-e`, `echo $?`, `tools/desk`, and so on), and those witness verdicts measure the fragment, not the check. The witness passes for rows 3a, 6 and 7 are vacuous for that reason. The witness pass for row 2 is the exit status of the trailing `echo $?`, and the value that command printed was `1`. The rows below record what was actually measured. The row 3 to 5 grep patterns live in the private cold-read record and are not restated here, per this brief's withheld-value rule. Merged main is 893cd6114b0382a1f71e6ef763c6601a5e19d270, run on darwin/arm64 with go1.26.5, offline.


RISK-VALUE (kit §4). No public diff exists for this brief, because the implementation landed in the private origin and the public home-handoff. The enumeration covers this brief's Deliverables: the fixture replacements in tools/desk, and the residue-class ratchet block (6 entries) in the private token set. Tokens are withheld; only fields and line numbers are cited.
- RISK-VALUE: DERIVED — goodCommit = "c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00" @ tools/desk/cmd/desksourceguard/verify_test.go:169 — this is the top rank, because publishing a real internal SHA to public history cannot be undone. The classifier it feeds is fullSHA = ^[0-9a-f]{40}$ @ tools/desk/cmd/desksourceguard/verify.go:64. The synthetic value is 40 lowercase hex characters, which is exactly that shape class, so the test still exercises the full-SHA branch. The row 5 grep confirms the real value is gone.
- RISK-VALUE: NAMED, NOT DERIVED — match = word on two of the six ratchet entries @ private token set:1082 and :1094 — OPEN QUESTION: Task 3 requires case-folding "so a camel-cased survivor of a rename is still caught", but word matching does not fire on camel-case compounds. Measured with probes: `<token>Repo` and `foo<Token>()` produce no hit, while the bare, all-caps and dotted forms do. The private record names such a compound as a residue shape. The entry's own stated reason ("word-matched so it cannot bleed into a larger token") conflicts with Task 3, and choosing between them is an owner call that this verifier cannot derive. Today's greps (row 3) show no such compound in the tree, so this is a regression-control gap, not live residue.
- RISK-VALUE: DERIVED — ci = true on all six ratchet entries @ private token set:1083, :1095, :1105, :1115, :1129, :1146 — Task 3 of this brief requires case-folding for the residue class, and all six carry it.
- RISK-VALUE: DERIVED (low rank, reversible) — control = assay on all six entries — the control string must be present in the swept tree for a rule to count as live, and it is present across the public tree. The row 8 output reports every entry's control present.

VERIFY: FAIL. Row 1's full-suite run is red on two load-sensitive timing packages, which pass when re-run in isolation. Row 2 fails as written (7 unformatted files, none on this scrub's surface). Row 8 is NOT CERTIFIED (failed=2). The terminal row 11 has no independent CLEAN, and the last recorded cold-read was HAS-BLOCKERS with one finding still present. Rows 3 to 11 of this Verify table cannot be executed as written (check-definition), so the witness verdicts for those rows measure fragments. The mechanical residue greps (rows 3 to 5, with their controls firing) are clean, and the ratchet fires (row 9). gate: human. Status stays implemented. Evidence only, with no flip.

### Verification — 2026-12-15 (assay-verifier-app[bot] @ 052dd0ac2efc, claude-opus-5-5, on-behalf-of human:ian) — VERIFY: FAIL

Fresh full pass of the Verify table on merged main 052dd0ac2efc61cc94e2dcfc20d4ef7997e55417, run by a non-implementer verifier on darwin/arm64 with go1.27.4, offline, in the declared verifier Git environment (global and system Git config pinned off). Every row is class `check`, so every row is a host hand row and no container bracket applies. Nothing below is carried over from the 2026-09-25 pass. Withheld values (kit patterns, token strings, sweep reports) stayed on the verifying machine; the private sweep inputs are the private sweep owner's revision, recorded privately (its leaksweep source, built locally, and its token set of 99 entries). Labelled supplementals earn no credit; they only attribute a red.


Independent cold-read for row 11. The runner is a session that neither implemented nor authored this brief; it read the committed `tools/desk` at the source commit for origin and product identity.

- Cold-read verdict: HAS-BLOCKERS; runner: assay-verifier-app[bot]; tree: 052dd0ac2efc61cc94e2dcfc20d4ef7997e55417

Coverage: the tree is 4318 files and about 890K lines, so it was not read line by line end to end. What was covered: every file was swept with lexical identity probes (the roster's withheld identifiers, logins, numeric ids, aliases and repository names; host and SSH aliases; origin path stems; private-tracker alias shapes; product-domain vocabulary), and every hit cluster was read in context and traced through history. That coverage is enough to establish blockers and is not enough to support a CLEAN. Per this brief's withheld-value rule, findings are given by class, and their exact locations stay in the private cold-read record.
1. A real numeric forge account ID of a trusted human identity is used as a test-fixture value: one deskkit test file, two lines. It was added after this scrub, and the private token set does not register it.
2. An origin identity stem survives a rename in a test-fixture repository slug, with the owner made generic and the stem kept: one deskkit test file, one line. The token set registers only the compound form, so a stem survivor gets past it.
3. Origin product-domain vocabulary is used as a fixture repository name: two askassay test files, about 20 lines. It was added after this scrub.
4. Dated incident citations of a private origin tracker, in the bare alias#N form (row 5's operating-record class): one deskboard test file and two deskpost files, four lines.
Advisory, not counted as a blocker: several thousand bare `#N` references carried over from the origin's issue numbering were not checked one by one. The following were read and cleared as methodology-native or public self-reference: house-layer vocabulary, the roster file name, the public org's self-references, two neutralised origin product names, the example-org decks fixtures, the public App slugs and generic host words.

RISK-VALUE (kit §4). Tokens are withheld; fields and line numbers only.
- RISK-VALUE: DERIVED — goodCommit = "c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00" @ tools/desk/cmd/desksourceguard/verify_test.go:169, feeding fullSHA = ^[0-9a-f]{40}$ @ tools/desk/cmd/desksourceguard/verify.go:64: 40 lowercase hex characters, the same shape class, so the full-SHA branch is still exercised.
- RISK-VALUE: DERIVED — ci = true and control = assay on all six residue-class ratchet entries @ private token set:1106/1107, :1118/1119, :1128/1129, :1138/1139, :1152/1153, :1169/1170 (the private sweep owner's revision, recorded privately); row 8's token stage reports every control present.
- RISK-VALUE: NAMED, NOT DERIVED — match = word on two of the six entries @ private token set:1105 and :1117. A word match does not fire on a camel-cased compound, and Task 3 asks for case-folding so that such a survivor is still caught. This question is still open with the sweep owner. Cold-read finding 2 is the same gap seen from the stem side.

VERIFY: FAIL. Row 1 is red: one real host-shellcheck finding outside this surface, plus Git-environment interference that the supplemental attributes. Row 6 is red as written on one later out-of-surface subtest rename, with no coverage thinned by this scrub. Row 8 is NOT CERTIFIED. No token entry failed; the shape stage is red only because the row passes no allow file. That is the row definition and the sweep owner's to fix, not this brief's residue. Row 11 is checked-failed: the independent cold-read returned HAS-BLOCKERS with four findings, which re-opens the residue set. Rows 3 to 5, 9 and 10 could not be checked as written because the private kit was not supplied. Row 12 could not be checked offline and raises no problem about this brief. gate: human. Status stays implemented. Evidence only, no flip.

Verification-Attestation: medici-finance/assay#9013 run=32f3d5060c5a3fe09698a5000c10c8ab8b22ecde64242b2e10ce1b537583e476 source=052dd0ac2efc61cc94e2dcfc20d4ef7997e55417 brief=docs/streams/desk-tools/brief-03-published-tree-residual-scrub.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

## Review
Gate: human. The reviewer confirms: (1) row 11's cold-read was run by a genuinely independent
session against the COMMITTED tree and returned CLEAN — a green row 8 with row 11 unevidenced is
indistinguishable from the failure mode this brief exists to close; (2) fixture replacements are
shape-preserving and row 6 shows no coverage thinned; (3) the token-file diff is ADD-only under
the floors; (4) the risk-path base and the live write-indicator were not touched; and (5) the
standing gates — security-review and the human public-copy gate — are still in front of the copy:
this brief's CLEAN feeds them and replaces neither. The enumerated residue set is never restated
on a public surface.
