---
brief: "assay:assay:desktools-v2:88"
title: "Judge a machine path by what it resolves to"
why: >-
  The outbound check that keeps private machine paths off public pages also refuses text that names
  no machine: escape sequences in a test, a placeholder user, a pattern in a script, and commits that
  only came in from main. Each refusal stops a push until a person overrides it. Six reports and
  two fixes, each for one shape, have not ended it.
wave: 1
depends: []
unblocks: []
effort: "M"
gate: "human"
risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: yes}
gate-why: >-
  The change makes a check that guards public writes refuse less. What is once published cannot be
  taken back, and what the check protects is a person's login name or a private host name. The person
  confirms the three shapes that will pass, and the one real spelling that will then slip through.
decision-trigger: "creation"
issues: [8423, 2413, 2090, 6196, 6556, 7838]
regression-of: "a26940df53, d4da590e60 (assay#7849, the escape shape of assay#7838 only)"
schema: "brief-v2"
outcome: none
version: 1
id: "fb2401ac-9f06-4c59-8599-43a9346922be"
authored: "2026-12-31 by intake-desk, from the error-class issue assay#8423"
sources:
  - "https://github.com/medici-finance/assay/issues/8423"
  - "https://github.com/medici-finance/assay/issues/8417 (one more instance; its own question about helper scripts is not part of this brief)"
  - "https://github.com/medici-finance/assay/pull/10397 (open: reads what each commit of a public push adds, in the same file as step 4)"
  - "tools/desk/internal/deskkit/selfcontain.go, outbound.go and outboundpush.go, read at authoring; the shapes below were run through the matcher of that commit"
  - "freshness-checked 2026-12-31 @ 60a404efff (origin/main)"
exec-tier: "strong"
exec-tier-why: >-
  (c) guard code, where a wrong exemption passes a happy-path test; (d) a design brief raised by an
  error-class trigger.
domain: "complicated"
consumers:
  - "tools/desk/internal/deskkit/outbound.go: follow-up desktools-v2/88 (every outbound write reads the new answer; its code does not change)"
  - "tools/desk/internal/deskkit/standalonecomment.go: follow-up desktools-v2/88 (uses the same scan; covered by checks 1 and 2)"
  - "tools/desk/cmd/deskpushguard/outbound.go: follow-up desktools-v2/88 (the hook reads the tracking ref that deskpr has refreshed)"
  - "tools/desk/cmd/deskpr/deskpr.go: follow-up desktools-v2/88 (refreshes the base before it judges the range)"
files:
    - tools/desk/internal/deskkit/selfcontain.go
    - tools/desk/internal/deskkit/selfcontain_machinepath_test.go
    - tools/desk/internal/deskkit/testdata/machinepath-corpus.json
    - tools/desk/internal/deskkit/machinepath-mutations.json
    - tools/desk/internal/deskkit/outboundpush.go
    - tools/desk/cmd/deskpr/deskpr.go
    - tools/desk/cmd/deskpr/main.go
    - tools/desk/cmd/deskpr/pushbase_test.go
    - tools/desk/README.md
    - changelog/machine-path-class.md
checks:
  - id: "1"
    class: ci
    tags: [neighbour]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/deskkit -run ''^TestMachinePathPasses$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestMachinePathPasses " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'every row of the negative corpus passes on every outbound surface; the corpus holds at least one row for each of issues 2413, 2090, 6196, 7838 and 8417'
  - id: "2"
    class: ci
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/deskkit -run ''^TestMachinePathRefuses$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestMachinePathRefuses " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'every row of the positive corpus is still refused on every outbound surface (branch name, commit message, added file line, body, comment, review), and the refusal names the real path'
  - id: "3"
    class: ci
    tags: [mutation]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/deskkit -run ''^TestMachinePathGrid$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestMachinePathGrid " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the class guard: every root and arm of the matcher, crossed with every kind of lead, separator and name, gives the answer that the grid states; a root or arm that the grid does not know makes the test fail'
  - id: "4"
    class: ci
    tags: [mutation]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/deskkit -run ''^TestMachinePathGridPlant$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestMachinePathGridPlant " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the positive control: the grid, run over a matcher with one planted extra arm and over one with one arm removed, reports both'
  - id: "5"
    class: ci
    tags: [neighbour]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./internal/deskkit -run ''^TestAbsPathSkipsRegexEscape$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestAbsPathSkipsRegexEscape " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the corpus of the earlier fix still holds, with its must-refuse rows unchanged'
  - id: "6"
    class: ci
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskpr -run ''^TestPushAfterMergedBase$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestPushAfterMergedBase " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'end to end over two local repositories: main holds a commit whose message carries a real-looking machine path, the branch merges it while the tracking ref is old, and the push goes through; the same path in a commit of the branch, in its merge message, or in a conflict resolution is refused'
  - id: "7"
    class: ci
    tags: [flow]
    run: 'f=$(mktemp) && cd tools/desk && go test -count=1 -v ./cmd/deskpr -run ''^TestPushBaseNotRefreshed$'' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestPushBaseNotRefreshed " "$f")" -eq 1'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'when the base cannot be refreshed, the check judges the whole range against the old ref, still refuses, and says that the base was not refreshed; it never drops a commit from the range for that reason'
  - id: "8"
    class: ci
    tags: [mutation]
    run: '(cd tools/desk && s=internal/deskkit/machinepath-mutations.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -ge 7 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'muhar catches every plant: any name counts as a placeholder; an escape run is skipped when only its host looks like an escape; unequal separator runs count as an escape run; the scan resumes after the whole skipped span; a pattern segment is skipped on its letter alone, without the quantifier; the grid ignores an unknown arm; a failed refresh of the base empties the range'
---

# Brief 88 — Judge a machine path by what it resolves to

This brief describes shapes in words and never spells them: the check that it changes also reads this
file. Below, a *lead* is the run of separators in front of a host name, a *home root* is the folder
that holds the home folders on macOS, Linux or Windows, and a *segment* is what stands between two
separators.

## Context

facts (all read or run on 60a404efff, 2026-12-31):

- **The class.** The matcher decides on how text looks, not on whether it names a machine. Every
  instance has the same result: a refusal on text that holds no login name and no host name.
- **Where it is.** `findAbsMachinePath` in `selfcontain.go` has three arms: `reAbsMachinePath` (POSIX
  roots), `reWinUsersPath` (drive letter and home root) and `reWinUNCPath` (host and share). It
  returns the first match only. `scanSelfContainment` calls it for every surface through
  `OutboundCheck`, and only when the target is public or its visibility is unknown.
- **What two earlier fixes cover.** `uncIsEscapeRun` skips a host-and-share match when every segment
  is a hexadecimal or Unicode escape body. No other shape is skipped.

| Instance | Shape that is refused wrongly |
|---|---|
| 2413 | newline escapes, doubled for a quoted string, between lines of a diff in a test fixture; only when the character in front is not a letter or digit |
| 2090 | a home root, with or without a drive letter in front, then a one-letter placeholder user |
| 6196 | a home root under a variable, then a one-letter placeholder |
| 8417 | a pattern literal in JavaScript: escaped slashes, a word, then a character class with a quantifier; two lines of one real script |
| 6556 | not a shape: commits of main, merged into the branch, are read as the branch's own |

- **6556 is a stale ref.** `pushRangeHashes` leaves out what the local tracking ref of main already
  holds. A checkout that fetched main by URL has the commits and an old tracking ref, so the merged
  commits count as new. An old base only makes the check read too much, never too little.
- **Must stay refused:** a real login name under any home root, also behind a variable; a real host
  and share, plain or doubled for a quoted string, with forward or mixed separators; a host whose
  name looks like an escape (`x86`, `x64`, `u0041`); a real path later in a span whose start was
  skipped. `selfcontain_regexescape_test.go` holds part of this list.
- **A trial** with the rules of steps 2 and 3 passed the four shapes of the
  table (6556 is not a shape) and kept every must-refuse row except the half-escaped spelling that the
  decision section names. The existing self-containment tests stayed green.
- **Out of scope:** a home root inside the path of a web address, which has no report; the size of
  the exemption list; who may override a refusal.
- **Pull request 10397** (approved, open) makes a public push read what each commit adds, in
  `outboundpush.go`. Start from a main that holds it, or merge it in when it lands; step 4 changes
  which commits are in the range, not what is read in each.

layering: flat tool, no new package. One pure function decides whether a candidate names a machine;
the regular expressions only find candidates. The refresh of the base is an effect and stays in
`deskpr`, which holds the session's credential. Tasks 1 and 4; checks 3 and 6.

single-point-of-failure: this check is the one automatic control in front of a public write by a desk
tool. Two things keep it honest and fail for different reasons: the must-refuse corpus (a wrong rule)
and the grid with its plant (a shape that nobody thought of). After publication the separate leak
sweep of the repository reads the page again; this brief does not change it.

design-fit:
  owner: tools/desk/internal/deskkit (selfcontain.go)
  contract: none — the outbound check has no row in the semantic-owner index
  retires: [uncIsEscapeRun as a special case beside the matcher; its rule becomes one row of the resolver]
  weight: {verbs: 0, flags: 0, refusals: 0, rule-text lines: 0}
  why-add: n/a

## Human decision

Our tools read every text before they publish it and refuse it when it holds the path of a private
machine: a login name in a home folder, or the name of a file server. That check also refuses text
that names no machine, and each time a person has to override it or the work stops. Six such reports
are open.

The proposal lets three kinds of text pass. First, a home folder whose user is one single letter, as
in examples. Second, text that is made of line-break and tab escapes from beginning to end. Third,
the part of a search pattern that looks like a server name but is followed by a pattern sign such as
a star.

This has a price. A real server path that was escaped by only half, and in which the server name and
every folder begin with the letter n, r or t, looks exactly like the second kind. It would then be
published. The same path in its normal spelling, or escaped in full, is still refused. A real user
whose login name is one letter would also pass.

Options:
1. **Accept all three** — the known wrong refusals end. The two rare cases above can slip through.
2. **Accept the first and the third, not the second** — nothing about server names is given up for
   escapes. Tests that hold escaped line breaks keep needing an override by a person.
3. **Accept none** — the check stays as strict as it is. Only the reading of commits that came in
   from main is repaired. Every other wrong refusal still needs a person.

Recommended: option 1.

Default if no answer: none — blocks until answered

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at implemented: whoever builds a brief never verifies it.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Build only what the recorded decision allows. With option 2 or 3, move the shapes that stay refused
  from the negative to the positive corpus and say so in the pull request.
- Write no refused shape into a source file, a commit message or the pull request. The corpus uses
  stand-in characters, as `selfcontain_regexescape_test.go` does.

## Task

1. Put one function behind all three arms that gets a candidate and says whether it names a machine.
   The arms find candidates and nothing else. After a candidate is turned down, go on right behind
   its lead, not behind its end, so that a real path later in the same span is found.
2. Home roots: turn a candidate down when the name behind the root is a single letter. A variable in
   front of the root is no reason to turn it down, because the name behind it can be real.
3. Host and share: turn a candidate down only
   - when every segment is a hexadecimal or Unicode escape body, as today; or
   - when the lead and every separator are backslash runs of the same even length and every segment
     begins with n, r or t; or
   - when the separator is a backslash run and the share is a character-class letter followed by a
     quantifier.
4. Refresh the tracking ref of the default branch in `deskpr create` and `deskpr update`, over the
   session's own credential, before the range is judged. The pre-push hook then reads the same ref.
   `create --check` stays offline. When the refresh fails or was not tried, judge the range as today
   and let a refusal say that the base was not refreshed. Never leave a commit out for any reason
   other than that the refreshed base holds it.
5. Put the instances and the must-refuse rows into one corpus file with a source for each row, and
   run both halves over every surface. A later instance is then one row.
6. Write the class guard: a grid of all roots and arms, leads, separators and names with the expected
   answer, which fails when the matcher has an arm that the grid does not know. Keep the plant of
   check 4 in the tree. Before the fix, run checks 1, 3 and 6 and show them red, and name the shape
   that is not in any report.
7. Say in `deskpr`'s help and in `tools/desk/README.md` what passes and what a stale base does. Add
   the changelog fragment.

## Pre-mortem

| What went wrong | Caught by |
|---|---|
| A real login or host name passes because a new exemption is too wide | checks 2 and 8 |
| A real path behind a skipped candidate is missed | checks 2 and 8 |
| The next shape is refused again, or a new arm comes without tests | checks 3 and 4 |
| The half of the class that came first breaks again | check 5 |
| The branch's own commit is taken for one of main | check 6 |
| The refresh fails and the range silently becomes empty | checks 7 and 8 |
| The corpus holds rows that no surface reads | checks 1 and 2 run each row on each surface |
| The half-escaped server path is published | not caught: the price that the person accepts or refuses above |
