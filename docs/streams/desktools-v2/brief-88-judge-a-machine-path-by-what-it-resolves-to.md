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
  confirms the three shapes that will pass, and the five kinds of real name that will then slip
  through: a login of one letter, a login with a space when the text seems to end at that space, a login in
  some home folders that are sorted by first letter, a server path that is escaped by half and has
  only names in n, r or t, and a server name inside a search pattern of one exact form.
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
  - "https://github.com/medici-finance/assay/pull/10397 (merged 2026-12-31: reads what each commit of a public push adds, in the same file as step 4)"
  - "tools/desk/internal/deskkit/selfcontain.go, outbound.go and outboundpush.go, read at authoring; the shapes below were run through the matcher of that commit"
  - "freshness-checked 2027-01-01 @ b3d530ca01 (origin/main)"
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
    run: '(cd tools/desk && s=internal/deskkit/machinepath-mutations.json && n=$(jq -e ''.mutations | length'' "$s") && test "$n" -ge 18 && o=$(mktemp) && trap ''rm -f "$o"'' 0 && { go run ./cmd/muhar -j 1 -spec "$s" > "$o"; r=$?; cat "$o"; test "$r" -eq 0; } && test "$(tail -n 1 "$o")" = "Totals: $n caught, 0 NOT CAUGHT, 0 could-not-mutate.")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'muhar catches every plant: any name counts as a placeholder; a home name is cut at a space; a home name is cut at an apostrophe with a letter behind it; a home name is cut at an escaped apostrophe or space; a quote ends a home name when no such quote stands in front of it; the folders behind a one-letter home are not read; they are read only up to a space; two dots behind a one-letter home are allowed; an escape run is skipped when only its host looks like an escape; unequal separator runs count as an escape run; the escape rule stops at the end of the match; the escape rule stops at an apostrophe inside a folder name; a pattern is skipped whatever its lead is; a pattern is skipped on its class letter alone, without the quantifier; the scan resumes after the whole skipped span; the letter-or-digit rule applies inside a skipped span; the grid ignores an unknown arm; a failed refresh of the base empties the range'
---

# Brief 88 — Judge a machine path by what it resolves to

This brief describes shapes in words and never spells them: the check that it changes also reads this
file. Below, a *home root* is the folder that holds the home folders on macOS, Linux or Windows, and a
*segment* is what stands between two separators. The *lead* of a candidate is what stands in front of
its first name: for a server path the run of separators in front of the host, for a home path the home
root with its last separator and, on Windows, the drive letter. A quote, of any of the three kinds, is
*part of a name* when a letter or a digit follows it. When more quotes and backslashes follow it, the
character behind the last quote of that run counts, so an apostrophe that is doubled, or put in by
closing and reopening the quotes, is part of a name too. A *closing quote* is a quote that is not part
of a name, when the same kind of quote also stands on the same line in front of the candidate. Letters
and digits are those of every script here, not only ASCII.

## Context

facts (all read or run on b3d530ca01, 2027-01-01):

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
| 8417 | a pattern literal in JavaScript: an escaped forward slash as the lead, a word, then a character class with a quantifier; two lines of one real script, and on one of them more pattern text follows |
| 6556 | not a shape: commits of main, merged into the branch, are read as the branch's own |

- **6556 is a stale ref.** `pushRangeHashes` leaves out what the local tracking ref of main already
  holds. A checkout that fetched main by URL has the commits and an old tracking ref, so the merged
  commits count as new. An old base only makes the check read too much, never too little.
- **Must stay refused:** everything below is refused today.
  - A real login name under any home root, also behind a variable. This includes a login of an initial,
    a space (plain or escaped) and a surname, a login with an apostrophe, a comma or a bracket right
    behind its first letter, and a home folder that is sorted by first letter when a folder behind the
    letter begins with that letter, also when a folder between them has a space in its name.
  - The same logins and folder names in an escaped spelling: an apostrophe that is doubled, put in by
    closing and reopening the quotes, or written with a backslash or as an escape code; a space behind
    a backslash or a backtick, or as an escape code; and a letter with an accent as an escape code.
  - A real host and share, plain or doubled for a quoted string, with forward or mixed separators, and
    a host whose name looks like an escape (`x86`, `x64`, `u0041`).
  - A real host whose share is a class letter with a star or a question mark, plain or doubled, with or
    without more folders behind it, and a full host name behind a lead of forward slashes only.
  - A half-escaped server path in which any name up to the closing quote or the end of the line,
    also behind a space or an apostrophe, begins with another letter than n, r or t.
  - A real path later in a span whose start was skipped, also when the last character in front of its
    lead is a letter or a digit.

  The exceptions are the five losses that the decision section names.
  `selfcontain_regexescape_test.go` holds part of this list.
- **A trial** with the rules of steps 1 to 3 passed the four shapes of the table (6556 is not a shape),
  both lines of 8417 included, and kept every kind of text in the list above refused. The existing
  self-containment tests stayed green. Over the 2.18 million lines of the tree, 375 are refused today and
  39 of them then pass: 29 hold escaped line breaks, 10 hold a one-letter home folder, and none holds a
  real name. In 1,500,000 random texts that were built from separators, roots, hosts and logins, nothing
  was newly refused, and every text that then passed is one of the three shapes. A cross of fourteen
  spellings of an apostrophe or a space with the roots, the quotes around the path and what follows it
  gave 14,896 texts that are refused today; the only ones that passed are the second loss of the
  decision section. The trial also showed
  why step 1 speaks of the letter-or-digit rule: `notUNCLead` drops a candidate whose lead stands
  behind a letter or a digit, so a real host glued to the end of a skipped pattern was lost.
- **Passes today and has to go on passing:** a web address that stands inside another one or has a
  doubled separator, and the shape of 7838.
- **Out of scope:** a home root inside the path of a web address, which has no report; the size of
  the exemption list; who may override a refusal.
- **Pull request 10397** has merged, so main holds it: a public push reads what each commit adds, in
  `outboundpush.go`. Step 4 changes which commits are in the range, not what is read in each.

layering: flat tool, no new package. One pure function decides whether a candidate names a machine;
the regular expressions only find candidates. The refresh of the base is an effect and stays in
`deskpr`, which holds the session's credential. Tasks 1 and 4; checks 3 and 6.

single-point-of-failure: this check is the one automatic control in front of a public write by a desk
tool. Two things keep it honest and fail for different reasons: the must-refuse corpus (a wrong rule)
and the grid with its plant (a shape that nobody thought of). There is no second layer for this class.
The leak sweep of the repository reads the page after publication, but it finds only names that
somebody listed and text that looks like a secret, not an unlisted login or host name.

design-fit:
  owner: tools/desk/internal/deskkit (selfcontain.go)
  contract: S-publication-scan
  retires: [uncIsEscapeRun as a special case beside the matcher; its rule becomes one row of the resolver]
  weight: {verbs: 0, flags: 0, refusals: 0, rule-text lines: 0}
  why-add: n/a

## Human decision

Our tools read every text before they publish it and refuse it when it holds the path of a private
machine: a login name in a home folder, or the name of a file server. That check also refuses text
that names no machine, and each time a person has to override it or the work stops. Six such reports
are open.

The proposal lets three kinds of text pass:

- **One-letter user.** A home folder whose user is one single letter, as in examples.
- **Line-break escapes.** Text that is made of line-break and tab escapes up to the closing quote or the
  end of the line.
- **Search pattern.** A search pattern that looks like a server name but has one exact form: an escaped
  forward slash in front of the name, and behind it the sign for a kind of character with a repeat
  sign, such as a star.

This has a price. Five kinds of real name are refused today and would then be published:

- **From the first: a user whose login is one letter.**
- **From the first: a login with a space in it, when only one letter stands in front of the space and
  the text seems to end there.** That is so when the line breaks at the space. It is also so when a
  quote or a backtick stands right in front of the space and the same sign stands earlier on the line,
  as some command lines write a space. The check then sees the one letter alone.
- **From the first: some sorted home folders.** Some shared servers put home folders into a folder for
  each letter. The full login behind the letter would pass when no folder there begins with that letter,
  for example when the folders are sorted by surname and the login begins with the first name.
- **From the second: a server path that was escaped by only half**, when every name in it, up to the
  closing quote or the end of the line, begins with the letter n, r or t.
- **From the third: a real server name inside a search pattern of that exact form**, for example in a
  script that looks for links to that server.

All other spellings that we tried stay refused. That includes a login with a plain space in it on one
line, a login with an apostrophe in it, also when the apostrophe is escaped, a server path in its
normal spelling or escaped in full, and a server path with a star in it.

Options:
1. **Accept all three** — the known wrong refusals end. All five kinds above can slip through.
2. **Accept the first and the third, not the second** — the half-escaped server path stays refused. The
   other four kinds can slip through. Tests that hold escaped line breaks keep needing an override by a
   person.
3. **Accept none** — the check stays as strict as it is and no real name slips through that is refused
   today. Only the reading of commits that came in from main is repaired. Every other wrong refusal
   still needs a person.

Recommended: option 1.

Default if no answer: none — blocks until answered

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at implemented: whoever builds a brief never verifies it.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Build only what the recorded decision allows. With option 2 or 3, this brief is changed first, in a
  reviewed pull request of its own: the shapes that stay refused move from the negative to the positive
  corpus. Check 1 then asks for no negative row for 2413 (option 2), or for none of 2413, 2090, 6196
  and 8417 (option 3), and check 2 asks for those rows instead. The shape of 7838 passes today, so its
  row stays negative with every option. Check 8 loses the plants of the rules that are not built. With
  option 2 those are the three on unequal runs, the end of the match and the apostrophe in a folder
  name, which leaves fifteen. With option 3 also the eight on the home name and the folders behind it,
  the two on the pattern, and the two on what follows a skipped span, which only the new shapes can
  catch. That leaves three: the host-only escape, the unknown arm and the failed refresh.
- Write no refused shape into a source file, a commit message or the pull request. The corpus uses
  stand-in characters, as `selfcontain_regexescape_test.go` does.

## Task

1. Put one function behind all three arms that gets a candidate, with the text behind it, and says
   whether it names a machine. The arms find candidates and nothing else. After a candidate is turned
   down, go on right behind its lead, not behind its end, so that a real path later in the same span is
   found. Inside a span that the host-and-share arm turned down, the letter-or-digit rule
   (`notUNCLead`) does not apply. Everywhere else it stays as it is, and a candidate that this rule
   drops is still left out as a whole, up to its end.
2. Home roots: turn a candidate down only when all three hold:
   - The whole name behind the root is one ASCII letter. Behind it comes the end of the text, a line
     break, a separator of that kind of path, a closing quote, or one of these with no letter or digit
     right behind it: a closing bracket, a comma, a semicolon. A space, a quote that is no closing
     quote, a backslash behind a POSIX name, and every other character keep the refusal.
   - Behind a Windows name, a run of backslashes is no separator, and keeps the refusal, when it
     escapes what follows: a space with a letter or a digit behind it, a quote that is part of a name,
     or the body of a hexadecimal, octal or Unicode escape.
   - When a separator follows the name, no later folder begins with the same letter, in either case,
     or with two dots. Read on for later folders up to the closing quote or the end of the line; a
     space, a comma, a bracket and an apostrophe inside a folder name do not end the reading.

   The cost is a few refusals that stay: a one-letter placeholder with a possessive ending, one with
   more text behind it on the same line that has a separator followed by the same letter, one whose
   text was opened with a quote on an earlier line, a POSIX one right in front of an escaped quote, and
   a Windows one whose next folder looks like an escape code.

   A variable in front of the root is no reason to turn it down, because the name behind it can be real.
3. Host and share: turn a candidate down only when one of these holds:
   - Every segment is a hexadecimal or Unicode escape body, as today.
   - The text from the lead to the closing quote, or to the end of the line when there is none, and not
     only to the end of the match, holds no forward slash, and every backslash run in it has the same
     even length and stands in front of n, r or t. Only a last run right in front of the closing quote
     may differ.
   - The candidate begins with a pattern of one form. The lead is one backslash and, right behind it,
     one forward slash; at most one more forward slash may stand in front of the backslash. Then come
     one name of at least two characters, one backslash, a class letter (d, w, s or b, small or
     capital) and a quantifier (star, plus, question mark or opening brace). What follows the
     quantifier does not count here; step 1 judges it. A lead of backslashes only, of forward slashes
     only, or one that ends in a backslash stays refused.
4. Refresh the tracking ref of the default branch in `deskpr create` and `deskpr update` before the
   range is judged.
   - Read the default branch from the push destination, over the session's own credential, and only
     after `pushDestinationGate` and `pushTransportGate` have passed. The refreshed ref decides which
     commits are left out, so it must come from the place that the push goes to.
   - Today both verbs run `scanWrite` before they get that credential. Move the credential and the
     refresh in front of the range scan; all gates that stand in front of them now stay there.
   - `--check` of both verbs stays offline and does not refresh.
   - The pre-push hook then reads the same ref.
   - When the refresh fails or was not tried, judge the range as today and let a refusal say that the
     base was not refreshed. Never leave a commit out for any reason other than that the refreshed base
     holds it.
5. Put the instances and the must-refuse rows into one corpus file with a source for each row, and
   run both halves over every surface. Every kind of text in the must-refuse list above gets at least
   one row, and each of the five losses gets a row that is marked as accepted by the decision. A later
   instance is then one row.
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
| A real path behind a skipped candidate is missed, also right behind a letter | checks 2 and 8 |
| The rule reads only the match, and the real name stands behind its end | checks 2 and 8 |
| An apostrophe, a comma or a bracket inside a real name, plain or escaped, ends the reading too early | checks 2 and 8 |
| The next shape is refused again, or a new arm comes without tests | checks 3 and 4 |
| The half of the class that came first breaks again | check 5 |
| The branch's own commit is taken for one of main | check 6 |
| The refresh fails and the range silently becomes empty | checks 7 and 8 |
| The corpus holds rows that no surface reads | checks 1 and 2 run each row on each surface |
| The base is refreshed from another place than the push goes to | step 4 puts it behind both push gates; check 6 |
| One of the five kinds of real name in the decision section is published | not caught: the price that the person accepts or refuses above |
