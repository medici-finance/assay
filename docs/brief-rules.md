# Brief rules

The rules a `brief-v1` file must satisfy, each stated with its reason. The template is in
`brief-template.md`; this is why it looks the way it does. A validator (`statusgen --lint`)
enforces the machine-checkable ones; the rest are review-gated.

The brief-authoring device rules **B1-B10** in `docs/mistake-proofing.md` bind alongside
these. They govern the authoring *act* rather than the file's contents — how the brief gets
written, and what proves the Verify table can fail — and are stated once there, not here.

## Structure

1. **Load-bearing facts live in islands, not prose.** Frontmatter, tables, and Verify rows
   are the record; prose motivates but never solely carries a fact a script or reviewer
   needs. Reason: prose drifts and can't be parsed; a renamed brief with a prose dependency
   silently breaks.
2. **References are typed IDs** (`stream/NN`, `F-NN`, `I-NN`) — never fuzzy names ("the
   pricing brief") or arrow notation (`←12a`). Reason: a typed ID survives renumbering and
   greps cleanly.
3. **A brief is self-contained.** If executing it needs knowledge from another brief, link
   it in `facts:`/Read-first or state it in `depends:`. Reason: any single agent must
   execute a brief without the whole plan in context.

## Dependencies and waves

4. **`depends`/`unblocks` are typed and inverse; same-wave deps are forbidden.**
   `wave` is derived: Wave 0 = no deps, Wave N = depends only on briefs in waves < N
   (strictly earlier — depWave must be less than briefWave). A brief whose `depends:`
   points to another brief in the same wave breaks strict wave-layering and miscomputes
   the critical path; `statusgen --lint` reports violations as NOTICEs (advisory; will promote to PROBLEM once adopter repos are migrated). Reason: the wave layout is a
   projection of the dependency graph; keeping them consistent lets the board schedule work
   and compose waves as true parallelism boundaries.
44. **Every ordering/behavioural gate is a typed EDGE, never README prose alone.**
   A prerequisite that says "no X before Y," "blocked on," "must land before," or a
   behavioural "no CronJob brief starts before the loop skills file-and-exit" is a
   dependency the same as any `depends:`. If it lives only in prose, statusgen's Next-up
   (computed purely from the `depends:` graph) cannot see it and the standing worker pool
   dispatches straight past it — a silent premature-dispatch, the most dangerous blocker
   class because it is invisible to every Next-up consumer (a prior issue). Encode it as
   `depends:`/`unblocks:` (in-repo — authoring an OWNING brief for a behavioural gate where
   none exists, per the `<stream>/NN` owning-brief pattern) or a desk feathering row (cross-repo);
   the prose then survives as a caption on a real edge. `statusgen --lint` flags gate-shaped
   prose with no matching edge as an `ordering-gate` NOTICE (design: `docs/dependency-graph-design.md`
   §3.4); a per-line `<!-- graph: not-a-gate -->` waiver silences a false positive.
5. **Data-first, capability-sized pieces.** Scope each brief to one coherent, testable
   capability or enabling contribution (brief spec §1.2, §5.5); a brief doing two distinct,
   separately deliverable roles becomes two. Task length and subsystem count are cues to
   review scope, not split criteria. Split a broad prerequisite when a consumer needs only
   an earlier part of it, and account for every original requirement when you do.
6. **Find and verify the REAL head of the critical path.** The critical path is the chain
   that, if it slips, slips everything. The recurring failure is sequencing work behind a
   step that is itself blocked by something not even in the path. For each "smallest
   unblocking move," check the code/config/tracker that it actually works — don't assume. If
   the proposed first step depends on something unproven, that something is the real head;
   say so.

## Verify

These three rules say what a row must BE. Rules 25-29 ("Row-runner discipline",
below) say what its command must not DO — the shapes that report a verdict
nothing measured.

> A Verify row probes the **delta** a brief introduces; the **baseline** it does not
> touch is guarded separately by the standing truth suite, and the tiers, regression
> floor, and flake rules that frame both live in [`docs/test-policy.md`](test-policy.md).
> A green Verify table is not a claim about the baseline — that split is the policy's,
> stated there rather than restated here.

7. **Verify rows must be runnable by someone who didn't do the work.** A row with no literal
   command and no expected exit/output is not a DoD item — it's a hope.
   **Which span is the command.** The execution witness (`statusgen verifyrun`, rule 36)
   runs the FIRST code span of the Command cell — right for a cell that is one code span,
   wrong for a prose cell that mentions a function, a file, an `owner/repo` or a label
   before the real command: the witness runs the mention (exit 127) and the check is never
   witnessed. In a prose cell, mark the command explicitly with a code span starting
   `cmd:` — `` In `PublicRepoGate` change the check, then `cmd: cd tools/desk && go test ./internal/deskkit/ -count=1` ``
   — and every tool that lifts the command (verifyrun, the check:ci re-execution lane,
   `newbrief`, the row lint, and the tools/desk executors `verifyloop` and
   `deskrebaseline`) takes the first honoured `cmd:` span. A cell whose first span is
   already its command needs no marker, and a cell with no marker lifts exactly as
   before — except that a row the lint flags `prose-led-command` (including a lifted
   command that is only a `#` shell comment) is recorded could-not-run
   without being executed (running the mention measures nothing, and a word like `gh`
   or a comment exits 0), until its command is marked; the check:ci verdict re-execution lane refuses such a
   row the same way, and `verifyrun --check` does not audit an old pass witness on it as pass.
   A `cmd:` span whose command is itself only a `#` comment is refused the same way, by
   statusgen and the tools/desk executors alike: replace it with the command that
   performs the check.
   A marker counts only where the rendered table shows it as code: not between
   escaped backticks, and not in a cell whose prose carries an unescaped `<` or `[` (raw
   HTML, a comment, a link or an image can hide text from the reader) or a dollar in any
   spelling (`$`, `\$`, or a character reference such as `&#36;` — GitHub renders
   dollar-wrapped text as math, so any `&…;` reference in prose counts), and not in a cell
   where a span's opening backticks are fused to the text before them (only whitespace, the
   cell start or a `(` may lead a span). The marker span itself must follow whitespace or the
   cell start, and end the cell or be followed by whitespace or plain punctuation. Escape
   `<` and `[` as `\<`, `\[`; keep dollars out of a marked Command cell. `statusgen --lint`
   NOTICEs a prose cell whose first span is not a command shape, or is only a shell comment such as an inline `## Coverage` heading (`prose-led-command`), a
   cell with two markers (`cmd-marker-ambiguous`), a marker that replaces a command-shaped
   first span (`cmd-marker-overrides-command`), and a `cmd:` span that is not honoured
   (`cmd-marker-not-honoured`), and a marked command that cannot fail — `true`, `:`,
   `exit 0`, a lone `echo` — (`cmd-marker-vacuous`). Findings on a brief already `done` or `verified` at the merge-base are not rewritten: `statusgen --lint`
   counts them per rule in one shared historical report (`[historical-notices]` lines and a totals
   line) instead of printing each; `--lint --all` lists every one and `--lint --json` emits the
   deterministic report. Active, newly closed and unknown-status briefs keep individual NOTICEs.
   The marker is `cmd:`, not `run:`: `run:` is the GitHub Actions step key, and a quoted
   workflow line in Verify prose must never become the command the witness executes.
8. **Prose deliverables get PRESENCE gates; quality is the human gate (the honesty rule).**
   For docs/articles, executable checks verify that required elements *exist* (a file, a
   section, a token) — `wc -w ≥ N` or `grep -c` passes N words of garbage with the right
   tokens. State in the Verify section that it gates presence and the human review gate owns
   quality. Reason: posing grep rows as quality DoD is checkmark-DoD — the exact anti-pattern
   the system exists to catch.
9. **A brief that changes a SHARED VALUE enumerates its consumers and verifies the FLOW.**
   A shared value is anything another component reads: a party/identity, an env-var name, a
   config key, a field's *meaning*, a wire/JSON format, a default. Grep for every reader,
   list each with a disposition (fixed-here / follow-up `stream/NN` / out-of-scope why), and
   add a flow-level Verify row (end-to-end completion), not only a site-local one. Reason
   (the cost that forced it): a change correct at its own site — "the agent submits as its
   own party" — silently broke a downstream fallback that assumed the old coupling; the
   whole end-to-end flow died while every local check stayed green.

   **The list is a structured field, and every entry is a claim that gets corroborated.**

   ```yaml
   consumers:
     - "statusgen/consumers.go: fixed-here (routing parse + the corroboration mode)"
     - "docs/reports/daily/opmetrics.json: follow-up <stream>/41"
     - "tools/statusgen/: out-of-scope (frozen tree; consumers read the pinned release binary)"
   ```

   A `consumers:` entry is written by the implementer *about their own work*, which is
   exactly the class of self-assessed claim that can reach `implemented` while still
   unproven. So nothing treats an entry as true because it is present. `statusgen --consumers`
   judges each entry against the branch's own diff and reports it in three states:

   | State | Meaning | Effect |
   |---|---|---|
   | `CORROBORATED` | every path the `fixed-here` site resolves to is in the diff; `follow-up <stream>/<NN>` to another brief exists **and** references back; a self-route (`follow-up` naming this brief) only when the diff touches every path its site resolves to, or names a site absent from the tree (deleted or renamed here) | — |
   | `DISPROVED` | the diff contradicts the claim: a path the site names is absent from the diff, the target brief does not exist, `out-of-scope` names a file this same diff edits, or the entry states no routing at all | **exit 1 — the gate** |
   | `UNCHECKED` | the evidence is not visible here: an out-of-repo path, a component named in prose, `out-of-scope` whose truth is a judgement no diff settles, a self-route whose site the diff leaves wholly or partly untouched (an open deferral, never `DISPROVED`), or an entry **inherited unchanged from the merge-base** (some earlier branch made that claim) | printed and counted, never a pass |

   For post-merge verification, pin the delivery and its first parent with the explicit
   [delivery-check contract](consumer-delivery-checks.md); the branch default is not a
   historical verification range. Assert exact corroborated/unchecked counts and retain
   the unchecked review obligations.

   Site grammar, as the gate reads it:
   - a **directory** site (`statusgen/`) is touched when anything under it is — and because
     that makes a trailing slash the cheapest way to widen a claim, a corroborated directory
     site **names the paths it rests on and how many there are**. `docs/: fixed-here` resting
     on one file and `docs/brief-rules.md: fixed-here` naming that file are both honest, but
     they are no longer indistinguishable in the log: the reviewer can see how thin the
     evidence is and ask for a narrower site;
   - a **glob or brace** site names a SET and claims the whole set — `docs/streams/*/README.md:
     fixed-here` is disproved if one README is untouched. Fixed part of a set? Split the entry.
     (Passing on a single match made widening the site the cheapest way to green a claim.)
   - the routing token is matched case-insensitively and however it is spaced, so a doubled
     space or a capital letter cannot quietly demote a checkable claim to `UNCHECKED`;
   - an entry with no routing token is `DISPROVED` by the gate — that needs no diff to settle,
     and leaving it unchecked would make unreadability the cheapest way past the gate. Pointing
     at another repo is still fine, it just has to route: `"[other-repo] path/x.md: out-of-scope
     (tracked in other-repo#NN)"`.

   Three rules follow from that table:
   - **The brief carries a Verify row that checks the delivery.** In the same repository,
     use `statusgen --root . --consumers --brief <stream>/<NN> --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"`.
     Assert the exact summary counts. In a risk-bearing row, first test the delivered behavior
     so its absence explains the failure on the parent.
   - **The `UNCHECKED` residue belongs in that row's "Expect" column**, in words a reviewer
     can weigh ("the two out-of-scope exclusions are judgements — reviewer confirms the
     frozen tree really has no live reader"). It does not get restated as fact in the
     frontmatter, where it would read as settled.
   - **After the merge**, run `statusgen verifyrun --brief <path> --fail-first --delivering-commit <landed-sha>`.
     The runner supplies the delivery and first-parent IDs to both runs. An explicit
     `--base` alone selects a branch diff, which can be empty on merged main.
     See [consumer delivery checks](consumer-delivery-checks.md) for the history lookup
     on existing bare commands and the cases that return exit 2.

   What the gate does **not** establish: that the list is COMPLETE. It judges the entries
   that were written; a consumer left off the list is invisible to it, and the run says so on
   every invocation. Completeness is still the author's and reviewer's job.

   `statusgen --lint` runs the offline half over the whole corpus: it hard-fails only on a
   claim the stream tables *disprove* (a `follow-up` naming a brief that does not exist),
   and NOTICEs everything a diff would be needed to settle — because a corpus-wide lint
   runs against briefs whose diff is long gone, and an instrument must not report an
   answer it cannot establish. A brief already merged is never rewritten to satisfy the
   gate: its entries are inherited, so editing it for any other reason cannot red-gate CI.

## Evidence

> Rule numbering in this file is **append-only**: rules are cited by number from other docs
> and skills, so a rule added to an earlier topic takes the next free number rather than
> renumbering everything after it. Hence 36–37 sitting under Verify.
>
> **These two were 25 and 26 until 2026-08-13, and the renumber is the repair of a
> numbering-space collision, not a style change.** Two briefs allocated out of this space in
> parallel; each diff was internally consistent, neither contained the other's number, and
> git merged them cleanly — so `^25.` and `^26.` each appeared twice in the merged file and
> "brief-rule 26" resolved to two different rules. The Row-runner block keeps 25–29 because
> that is where the live citations land — rule 7's own preamble, and `desk-hardening/01`
> citing "brief-rules 26/28" for the alternation and shredded-cell rules; the Evidence pair
> moved to the next free numbers above the maximum. `statusgen mergecheck` now detects this
> class before the merge and `statusgen --lint` NOTICEs it after (rule 40).

36. **The `## Evidence` section is a LOG OF RUNS, and each entry is an EXECUTION WITNESS.**
    `statusgen verifyrun --brief <path>` executes each Verify row's Command in a fresh
    subshell at the repo root and appends one witness row per Verify row:

    ```
    | # | Command | Result | Output | Date | Runner |
    |---|---------|--------|--------|------|--------|
    | 1 | `go test ./... > /tmp/out 2>&1; echo rc=$?` | pass exit=0 | sha256:6f1a0b3c9d22 | 2026-08-13 | human:alex @ b988d1753038 |
    ```

    | Column | What it holds |
    |---|---|
    | `#` | the Verify row this witnesses, by its own `#` cell |
    | `Command` | the command **as authored in the Verify table** — code-spanned, pipes still `\|`-escaped, so a later run can prove the row has not been edited since |
    | `Result` | `<state> exit=<code>`, where state is `pass`, `fail` or `could-not-run`, and the code is `-` when nothing executed; a row a network-off sandbox stood behind adds `sandbox=<mode>` (`unshare` or `container-netns`, rule 45) |
    | `Output` | `sha256:` + the first 12 hex of the sha256 of the combined stdout+stderr — a fingerprint two people can compare, **not** a tamper-proof seal |
    | `Date` | `YYYY-MM-DD` |
    | `Runner` | `<identity> @ <12-char HEAD SHA>`, the SHA suffixed `+dirty` when the working tree was modified and `+unknown` when cleanliness could not be determined |

    Rules that follow from it being a log:

    - **Runs APPEND; they never overwrite.** An implementer's run, an independent verifier's
      re-run, and a re-verify at a later SHA are three separate facts, and `statusgen` unions
      every table in the section. Rewriting the section in place would let a green re-run
      erase a red one — editing the recorded basis of a past sign-off, which is the
      falsification the whole mechanism exists to catch.
    - **The runner is DERIVED from the executing identity, never supplied.** `GITHUB_ACTOR`
      under GitHub Actions, otherwise the repo's git identity — a bot recorded verbatim
      (`assay-reviewer-app[bot]`), a person as `human:<name>`. There is deliberately no flag,
      and passing one is refused with its own message: *a witness you can caption is a witness
      you can forge.* When no identity can be derived, `verifyrun` writes nothing and exits 2
      rather than emitting an unattributed row.
    - **A witness is evidence, not an attestation.** Whoever controls the process controls the
      environment it reads. What makes it worth something is that it lands in a PR diff, next
      to the tree SHA it names, where a second person can re-run the command and compare
      hashes. It does not replace rule 7's independence requirement — that a `verified` stamp
      rests on rows re-run by someone who did not do the work — it makes it checkable.
    - `statusgen --lint` NOTICEs a `verified`/`done` brief whose Evidence has no witness for
      one or more Verify rows, rolled up one line per stream. **NOTICE, not a hard error**, for
      this phase: every brief closed before the mechanism existed lacks witnesses by
      construction, and hand-writing them in to green the gate would manufacture precisely the
      evidence the witness replaces. It flips to a hard problem once the active streams are
      backfilled — the same phased path `gate-why` took.

37. **The witness result is THREE-STATE, and `could-not-run` is never `pass`.** This is the
    three-state instrument invariant (§ *Three-state instrument invariant* below) applied at
    the row level:

    | State | Meaning |
    |---|---|
    | `pass` | the row ran and satisfied every constraint readable from its Expect cell |
    | `fail` | the row ran and contradicted one |
    | `could-not-run` | **no verdict was produced** — command not found or not executable, an unsubstituted `<placeholder>`, a timeout, a row whose Expect declares a numeric floor the output carries no number to compare against, a piped row with a count floor whose last stage counted 0 after an upstream stage exited 126 or 127 (an upstream exit of 1 stays `fail`), or a command that returned an exit its Expect declares as could-not-check (below) |

    `verifyrun --check <path>` re-reads the section and exits **0** (every row witnessed,
    matching and passing), **1** (a witness records a failure), or **2** (a row has no witness,
    its witness records `could-not-run`, or the witness records a command the Verify row no
    longer carries). Three distinct codes, and 1 and 2 must not be collapsed by a consumer:
    1 says *the work is wrong*, 2 says *the instrument did not look*, and they prescribe
    different actions. Where both are present the run reports 2 — the weaker state of
    knowledge wins, because the failure count means nothing until the check is repaired.

    Two consequences worth stating outright:

    - A witness whose Command no longer matches the Verify row is `could-not-run`, not `pass`.
      Otherwise editing a row after running it would be the cheapest way to keep a green
      witness.
    - `could-not-run` contains the substring `not-run`, which is what the UNRUN derivation
      already reads. That interlock is deliberate: writing a `could-not-run` witness for a row
      **does not** clear that row's UNRUN state on the board. A row nobody could run cannot be
      laundered into coverage by recording that nobody could run it.

    What this does **not** establish: `could-not-run` is a LOWER BOUND on the class. A shell
    reports only 126/127 distinctly, so a row whose fixture is missing and whose command
    reports that as exit 1 is recorded `fail`. And a row whose Expect is pure prose is decided
    on its exit status alone — the run says so on that row, and the output hash is what a
    reviewer weighs for the rest. `verifyrun` narrows the unproven set; it does not close it.

    **Declaring a command's own could-not-check exit.** When the command under test has an
    exit that means "I did not look" (no model logged in, no credential, an offline cache),
    the Expect cell may name it beside the required exit, in a clause of its own that begins
    `exit N (could-not-check)`:

    ```text
    exit 0; exit 4 (could-not-check) when no model is logged in
    ```

    A run that returns 4 is then `could-not-run` with a note naming the declared exit; a run
    that returns 0 is judged as before; any other exit is `fail`. The clause is never the
    required exit, even at the head of the cell, so a declared exit can never pass-count a
    row. `could not check` and any letter case read the same; prose may follow the marker,
    but the marker must sit directly after the code, at the head of its clause. The
    declaration is read only where it is unambiguous:

    - the cell must also name its required exit (a leading or marked `exit N` clause). In a
      cell with no required exit, the clause declares nothing and the row is decided exactly
      as before;
    - a marker on `exit 0`, or on the required exit itself, declares nothing: that code
      decides the row and cannot also mean the check did not look;
    - an `exit N` without the marker stays prose, so a run returning it is `fail` — only a
      declared exit leaves the fail set.

    A declared exit is not prose, so the `exit-in-prose` lint does not list it.

51. **A Verify row whose Expect is a clean repo-wide statusgen lint is credited when `statusgen --lint --acceptance-forge` is clean at the pinned revision, witnessed in the host lane.** Ruling: https://github.com/medici-finance/assay/issues/4823#issuecomment-6725046323

    The offline lint re-audits every `verified` or `done` brief that carries an
    `Acceptance-Transition:` record, and that record's approval can be read only from the
    forge. Offline, each such brief is a PROBLEM, for example `could-not-check human
    authority: --acceptance-forge is required`, or `could-not-check repository authority:
    …` in a checkout without a usable github.com origin. So once any transitioned brief is
    closed, a row that runs the bare repo-wide lint cannot pass anywhere off the forge. The
    authoritative CI lint already runs with `--acceptance-forge`
    ([protected paths](protected-paths.md)).

    What this rule changes, and what it does not:

    - **It says what credits the row. It does not change the lint.** The offline PROBLEM
      stays as it is, and `--acceptance-forge` still grants no approval: it only lets the
      lint read the recorded one, and it corroborates that record afresh on every run.
    - **What counts.** The same pinned statusgen release, at the revision the row's witness
      names, run with `--acceptance-forge` in the host lane (a network-off `check:ci`
      sandbox cannot reach the forge), exits 0 with `LINT: PASS`.
    - **Which credential reads the approval.** Only the run that `statusgen verifyrun
      --rule51` makes inside an admitted run, under that run's verifier read credential. Its
      stamp records `cred=verifier-run-read` and the credential's digest, and a stamp naming
      any other class, or no credential digest, is not credited. A forge-enabled run made any
      other way (by hand, under an explicitly set forge credential variable, or under a stored
      forge login) writes no stamp and is never credited, whatever it printed.
    - **What does not count.** A forge-enabled run is `could-not-run` when any PROBLEM
      says an authority read did not complete: `could-not-check repository authority: …`,
      or `human approval could not be corroborated: …` because the record could not be read
      from the checkout or the forge did not answer: no forge client, a fetch error, an
      HTTP error on the comment other than not-found or gone, any HTTP error on the issue,
      or a payload that did not parse. That holds even when other
      PROBLEMs are present: the weaker state of knowledge wins, as in rule 37. A read that
      completed and refuted the approval is `fail`. That covers a malformed ruling link; a
      comment that is deleted or never existed (not-found or gone), edited, bot-authored, or by an unmapped or
      wrong author; a comment on another repository, issue or pull request, or on an issue
      without the record's marker; a record the comment does not name; and an approval
      that does not name the exact transition payload. Any other PROBLEM is also `fail`.
      Neither is credit, though the lint exits 1 for both. A row whose Expect asks for
      something other than a clean repo-wide lint (one brief's lint, a named NOTICE, a
      problem count) is outside this rule.
    - **The row is not rewritten.** The Verify row keeps its authored command, because
      editing a protected row needs its own transition.
    - **The tool writes the witness: `statusgen verifyrun --rule51`.**
      Ruling A: https://github.com/medici-finance/assay/issues/4823#issuecomment-7015568405
      The class is exact, never a substring: the command is, token for token,
      `statusgen` with `--lint` and at most one `--root .` (or `--root=.`), or
      `cd statusgen && go run .` with `--lint` and `--root ..`, and nothing else (no
      `--diff-base`, `--acceptance-forge`, `--json`, redirection, pipe or `;`). The Expect
      decides on exit 0 with no count bound and no required line but `LINT: PASS`. For
      each such row the offline run records red, an admitted host run with `--rule51` also
      runs its own binary as `--root . --lint --acceptance-forge` under the run's verifier
      read credential. The row's witness keeps its authored command and offline result
      and gains a stamp in its Result cell: `rule51=<state> forge-rc=<n>
      forge-out=sha256:<12> pin=<version> cred=verifier-run-read cred-digest=sha256:<12>
      stamp=sha256:<64>`. The stamp's digest binds it to the row's id, command, offline
      result and output hash, tree and date. `verifyrun --check` and the closure gate
      (`brief --check-verified`, which `deskevidence` runs) credit the row only when that
      digest holds, the forge state is `pass` with rc 0, the credential class is the
      verifier's run-scoped read credential, the pin is a release tag (a `dev` build is
      not a pin) and the tree is a clean revision. Anything else stays the recorded
      failure. The digest is unkeyed: it is a tool format, not a signature, so a
      hand-written stamp is held to admission and review like any witness row.
    - **A hand record is not a rule-36 witness, and it is never credited.** A prose or
      hand-table citation of a forge run does not clear the row. Where one is still
      written for a reader, it is never a table row: `statusgen` reads every `|` table
      row in an `## Evidence` section, so a row in the witness columns would become the Verify row's newest witness, recording a
      command the row does not carry. `verifyrun --check` would then report the row
      `could-not-run`, and the witness gate would refuse the close. Write it as
      prose or a fenced block outside any table, with no line starting with `|`. State
      the command as run, its exit status and the state decided above, the revision, the
      date, who ran it, and the `sha256:` fingerprint of the combined output. Include the
      run's primary output too: the `LINT: PASS` line, and the stderr line
      `acceptance transition: reading approval <url>` for each approval read, which shows
      the corroboration ran rather than being skipped. The identity is as stated by whoever
      records the run, not derived, so a reviewer re-runs the command and compares the
      fingerprint.

## Derived status cells

Rules 36-37 say what the Evidence record IS. The rules here say what every lifecycle
cell on a stream board may claim on top of the witnesses that already exist, and who
repairs the board when a cell and its witness disagree. The lifecycle vocabulary is
exactly `todo`, `in-progress`, `implemented`, `verified`, `done`, `blocked`, and
`unknown`; an `unknown` cell carries its reason in parentheses on the board.

The derivation contract, one row per cell — rule 30 is the principle it generalizes,
rules 46-47 the edges it rests on:

| Cell | Derived from | Witness the instrument must have looked at |
|---|---|---|
| `todo` | nothing else applies, **and the instrument looked** | PR search ran; no open/merged PR carries this brief's trailer; no witness |
| `in-progress` | an OPEN PR carries `Brief: <stream>/<NN>` (rule 46) | the PR (number, head SHA, draft/ready) |
| `implemented` | a MERGED PR carries the trailer | the merge commit SHA on the default branch |
| `verified` | `statusgen verifyrun --check` exit 0, the rows re-run by a non-implementer (rule 30) | the witness log |
| `done` | `verified` + (`gate: model` → App approval at head; `gate: human` → a `human:<login>` Evidence row) | the review id / the Evidence row |
| `blocked` | the linked issue carries `question` / `needs-decision` / `help wanted`, or the brief carries `blocked-by: env` | the issue + label |
| `unknown` | the instrument **could not look** (no network, API error, rate-limited, no trailer convention yet) | — the board prints WHY, per cell |

**`unknown` is a first-class cell.** A derived negative (`todo`) is legal only when the
search ran and returned nothing. An offline `statusgen --lint` on a branch renders every
PR-derived cell `unknown (offline)` — it never renders `todo`. This is the three-state
instrument invariant (§ *Three-state instrument invariant*) applied to the board itself.
**Demotion is automatic, promotion is witnessed.** A PR re-opened after a revert, a red
witness, a dismissed approval: the cell falls back to the highest state still witnessed;
nothing advances a cell but the witness its row names.

30. **Every lifecycle Status cell is DERIVED from its witness, not asserted by whoever
    edited the table — and a cell whose witness goes red falls back to the highest state
    still witnessed** (the derivation table above; the `verified`/`done` mechanics in
    detail here). A board cell is a claim about the world, and every such claim already
    has a durable witness somewhere: an open or merged PR carrying the brief's `Brief:`
    trailer, a `verifyrun` log, an App approval at head, a human ruling in an Evidence
    row, a labelled blocking issue. A claim with a machine-readable witness must not
    stay hand-asserted, or the board can disagree with its own evidence and nothing
    notices. The `verified`/`done` rows have had their machine-readable form since rule
    36 — `statusgen verifyrun --check <brief>` exits 0 — and `verified` reverts to
    `implemented` when its witness goes red. Three states, three treatments:

    | `verifyrun --check` | What the cell may say | Enforced by |
    |---|---|---|
    | exit 0 — every row witnessed, matching, passing | `verified` / `done` | — |
    | exit 1 — a witness records a FAILURE | `implemented` (at most) | `statusgen --lint` PROBLEM on a closure the branch made; NOTICE when inherited |
    | exit 2 — no witness, stale witness, or `could-not-run` | `implemented` (at most) | `statusgen --lint` NOTICE, rolled up per stream (rule 36) |

    **Scoped to the transition, and phased on purpose.** A cell already `verified`/`done` at
    the merge-base was closed by an earlier branch, so it is grandfathered to a NOTICE — an
    unrelated PR must not inherit somebody else's red. And exit 2 is a NOTICE rather than a
    PROBLEM in this phase because it describes the inherited corpus, not a live act: measured
    2026-08-13, 319 of 320 brief files carried no witness for any row (the mechanism landed
    that day) while **zero** rows anywhere recorded `fail`. Absence is the backlog;
    contradiction is always something a run just wrote. Exit 2 promotes to a PROBLEM once the
    active streams are backfilled — the same phased path `gate-why` and the unfailable-row
    lint took.

    **The override is the demotion, and it is not a bypass.** A brief whose witness is red is
    never stranded: set the cell to `implemented` and the check releases in seconds, leaving
    an audit row in the diff. What changed is that the repo stopped making a claim it could
    not support. There is deliberately no flag, label, env var, or commit-message token that
    suppresses the check — a suppression a worker can apply to their own branch would make
    the cell asserted again, one level up.

    **What this does not settle.** A green witness is not independence: rule 36 still requires
    that a `verified` stamp rest on rows re-run by someone who did not do the work, and
    `verifyrun` records who ran them precisely so a reviewer can check that. And the
    `verified` → `done` step for a `gate: human` brief is a human sign-off, unchanged by this
    rule; a derived demotion can take a cell back to `implemented`, it never advances one.

31. **A PR that turns a neighbouring brief's witness red carries the re-baseline, or says in
    its body that it does not.** The brief whose table goes stale is usually *not* the brief
    the PR is about — a refactor moves a path some other brief's Verify command greps, and
    that brief's row was designed as a tripwire (#634) with nothing listening. So the
    obligation lands where the cause is: the PR that reddens a row either re-runs that brief
    and commits the fresh witness (`statusgen verifyrun --brief <path>` — runs APPEND, the
    red run stays on the log), or states in the PR body which brief it left red and why that
    is out of scope. Reason: without this, a red row becomes a post-merge archaeology issue
    weeks later, filed against whoever finds it rather than whoever caused it — which is the
    verifier desk's largest issue source (29 filed in the week to 2026-08-13).

    **The out-of-scope note is read by a reviewer, never by CI.** No workflow parses a PR body
    for an exemption token, and none should: a CI-honoured escape hatch a worker can type
    into their own PR is a self-service bypass of the gate, which is the shape rule 30's
    override paragraph rejects. The note is an argument addressed to a person, and the person
    can decline it.

    **Drain, don't file.** The correction for a red row on main lands as a re-baseline PR, not
    as an issue. A red witness is already a red check annotating the exact brief and row; a
    second copy in the issue tracker adds a queue entry and no information.

46. **The `Brief:` trailer is the only PR→brief edge.** A PR is linked to the brief it
    delivers by exactly one trailer line in its body — `Brief: <stream>/<NN>` (the
    hierarchical forms of brief-v2 are accepted on read: `<stream>:<NN>`,
    `<repo>:<stream>:<NN>`, `<cell>:<repo>:<stream>:<NN>`; issue-only work with no brief
    carries `Issue: #<N>` instead, and a PR that only AUTHORS briefs carries
    `Authors: <stream>/<NN>[, …]`, which names them without asserting delivery — `deskpr create`
    refuses `Brief:` on a branch that only authors that brief). No title parsing, no branch-name heuristics: a
    derivation that cannot find the trailer finds nothing, and a merged PR with no
    trailer is a lint finding (NOTICE during backfill, PROBLEM after), never a guess. A
    trailer inside a fenced code block is documentation, not a link. There is
    deliberately no bypass flag, env var, or commit-message token — an override a worker
    can type into their own PR makes the edge asserted again, one level up, which is the
    shape rule 30's override paragraph rejects.

47. **A generated board table has exactly ONE WRITER; a hand edit to it is a PROBLEM.**
    When a stream README's Briefs table is wrapped in generated markers (the README
    frontmatter gains `board: generated`), every lifecycle cell in it is written by the
    regen loop from the witnesses rule 30 names, and hand-editing the table is the same
    defect as hand-editing `STATUS.md` — `statusgen --lint` PROBLEMs a marker-wrapped
    table whose content differs from the derivation. Until a stream's table is wrapped,
    its cells stay hand-written and rule 35's diff-against-merge-history NOTICE is the
    check that applies; the wrapping is a per-stream migration, not a flag-day edit.

## Provenance and gating

10. **Provenance is required.** A brief with an empty `sources:` is untraceable — no one can
    tell why the work exists or whether it's still needed. Name a scoping doc, finding, or
    intake ID.
11. **`gate` is derived from risk, not chosen.** Record all four answers (regulatory,
    customer, irreversible, sensitive-data); if ANY is `yes`, `gate` must be `human`. Reason:
    the answers are what a reviewer audits; the gate is just their conclusion. A human gate
    at `done` needs a review entry naming a human (`human:<name>`), not a model sign-off.

## Execution tiering (effort-keyed)

12. **Authoring/decomposition is strong-tier work; implementation is cheap-tier behind
    strong gates.** Errors in authoring (risk gates, dependencies, critical-path head)
    compound through every downstream implementer; implementation errors get caught by the
    gates. So a fast/cheap-tier model must not author a brief set — a cheap draft anchors the
    strong model that reviews it.
13. **Effort keys the execution tier.** Effort S may run inline at the session's tier
    (dispatch overhead dominates). Effort M/L should be *planned* at your tier then
    **dispatched** to cheap-tier implementers behind the verify/review gates. Reason: running
    M/L inline at a strong tier is the cost leak the system is built to avoid. A session
    cannot downlevel itself; dispatch is the only way down.

## Mid-flight changes

14. **Route a mid-flight tweak by one test: does the brief's Verify table change?**
    - No → just do it. A brief is a contract, not a step list; small course-corrections
      inside the contract need no ceremony.
    - Yes → amend the brief in the same commit (and demote it if it was past `implemented`,
      so it re-gates).
    - No owning brief exists → a one-line intake entry or a new small brief; never an
      untracked drive-by change.
    Reason: the Verify table is the contract's observable surface — changing it changes what
    "done" means, which must be visible to the board and re-reviewed.
15. **Splitting a brief mid-execution is authoring.** Apply the authoring rules (data-first
    pieces, typed deps, README rows). The splitting session keeps ONLY the piece it was
    actively mid-implementing; every other piece returns to the board as an unclaimed `todo`.
    Reason: self-assigning the whole split set is the rabbit-hole reflex at brief
    granularity — invisible to the board and un-re-tiered.
## Three-state instrument invariant

Every desk instrument — any program, script, query, or check whose output a human or
another instrument acts on — reports in three states, never two: **checked-clean** /
**checked-failed** / **could-not-check**. The canonical rule is in
`docs/three-state-instrument-rule.md`. These two rules apply it to Verify tables:

16. **A brief that adds a CHECK must include a mutation-test Verify row.** Revert the fix
    or break the guarded thing, run the check, and confirm it goes RED. Reason (the cost
    that forced it): six of the eight measured instances — a deploy Job reporting a broken
    pipeline green, a CI rollup reading page 1 of N as "all passed", a board printing
    "worker must act" without checking a worker exists — would have been caught in
    minutes by a single row that proved the instrument fails when the guarded thing is
    broken. A green table that was never mutation-tested is the very defect this rule closes.

17. **A brief that touches a shared lister/flag/query must include a neighbour Verify row.**
    One row exercises the *adjacent consumer* of the shared code path — not the
    deliverable. Reason: every well-scoped Verify table is blind to collateral regression
    in a sibling feature sharing a code path, flag, or data source; the tighter the row,
    the blinder. A neighbour row proves the change didn't silently break the thing next
    to it that uses the same mechanism.

## Register & brief IDs

18. **Sequential-ID collisions are a known hazard under parallel authorship.** When
    assigning a brief number (e.g., ``01`` in ``<stream>/01``), check not only
    the README on fresh main but also brief files added by open PRs — the merged-main
    view is the wrong read surface because another open PR may have already claimed the
    same number. The durable fix is **slug-identified briefs** (``<stream>/brief-01-three-state``
    instead of ``brief-01``) — the findings and intake registers already use this
    pattern and have eliminated the collision class. Until slugs are adopted, two
    checks hold the line. ``statusgen newbrief`` is the authoring check: it skips
    any number an open PR already touches in the stream. ``statusgen --lint`` is
    the gate: it refuses two brief files carrying one ``brief:`` ID and names both
    paths, and CI runs it on the PR merged with main. Two open PRs that pick one
    ID both pass until the first merges; the second goes red on its next CI run
    after that (a push or a merge of main), and a run from before the first merge
    does not re-lint it. Reason: three parallel sessions
    each picking next-free from merged main all claim the same number; at least one
    must renumber after the fact. Slug identity kills the counter entirely.
19. **A register with per-entry files uses slugs, not sequential numbers.** Findings
    (``docs/streams/findings/``) and intake (``docs/streams/intake/``) entries use
    letter-prefixed slugs (``F-<slug>``, ``I-<slug>``) — the counter is dead.
    New entries using numeric IDs trip a ``statusgen --lint`` PROBLEM.
    A brief number collision is the same class at brief granularity;
    briefs inherit the same durable fix when they move to slug identity.

## Dispatch discipline

Every dispatch from a desk to an implementer or reviewer is a contract. These rules
prevent the desk's output — confident, compressed, citation-free by the time a worker
sees it — from becoming unreviewed authority. Dispatch-template rules for the desk and
fanout tooling live with those skills; this section covers only rules that apply to brief text.

20. **A figure claimed as "measured" must name the artifact that measured it.**
    "Measured" without a named instrument is a claim, not a measurement — the claim
    "X is measured" is itself unmeasured. Reason: a real incident — a
    claimed "measured" figure was a crashed probe's cap, applied as ground truth by
    five workers across nine sites because it was presented as settled fact.

21. **A cap a run survived bounds only the quantity it caps.** It is not a measurement
    of consumption, and it says nothing about quantities that live outside the cap.
    A WASM heap cap, for example, bounds V8 old-space only — WASM linear memory and
    native buffers sit outside it, so the process working set is unbounded by the cap.
    Reason: the same incident — a probe's heap cap was quoted as the
    sync's full working-set cost, ignoring the WASM boundary; the figure propagated
    across nine sites because it carried no primary-source citation a worker could check.

22. **A dispatch names its authority envelope.** Every dispatch states what it grants —
    repos, paths/write-surfaces, tools, and any budget — and the envelope must be a
    subset of the dispatcher's own authority: a desk cannot delegate what it does not
    hold. The subset relation must be checkable from the two artifacts alone (the
    dispatcher's own grant and the dispatch it writes), not from memory or intent.
    Source: CIGAR's handoff mechanism intersects a child's capabilities with the
    issuer's own scope — a result never amplifies authority.

23. **No amplification.** A worker that needs more than its envelope reports the
    request; the dispatcher grants explicitly — a recorded, reviewable act — or
    bounces. A result produced using authority outside the envelope is a finding
    about the dispatch, not a deliverable to accept. Source: CIGAR records a
    requested-but-ungranted capability rather than silently absorbing the request
    or silently widening the grant.

24. **Declared exclusions.** Dispatch context states what was deliberately excluded —
    files, surfaces, or candidates considered and left out — so a scoped view is
    never mistaken for the whole. This promotes the existing "never truncate dispatch
    file lists" / "a scoped view is not evidence of absence" practice from lore to
    rule; CIGAR's selection manifests, which record rejected candidates and not just
    the selected ones, are the independent derivation.


## Row-runner discipline

Rules 7-9 say what a Verify row must BE. These say what it must not do — five
command shapes that make a row report a verdict it did not measure. Each is
decidable from the command text, so `statusgen --lint` flags it (NOTICE, tagged
with the rule name in brackets). The rules below were derived from a corpus
inventory of an existing brief set; run `statusgen --lint` over your own tree to
produce the equivalent inventory for it.

The shared shape is worth naming, because it is not carelessness: **in every
case the harness silently substitutes its own answer for the one under test,
and the row goes green either way.** None of these is discoverable from a
passing run — which is why they are lint rules and not review vigilance.

25. **Never assert a specific non-zero exit code through `go run`** (`gorun-exit`,
    #493). `go run` does not propagate the program's status: it prints
    `exit status 5` to stderr and itself exits **1**. Every non-zero code
    flattens to 1, so a row cannot tell 3 (disabled) from 4 (rate-limited) from
    5 (refused) from 6 (could-not-check) — the whole three-state contract. `go
    run` also exits 1 when the package does not COMPILE, so such a row passes on
    a tree whose code never built. Measured on PR #487: `go run` → 1, the built
    binary on the same world → 5.
    - Write: `go build -o /tmp/tool ./cmd/tool && /tmp/tool …; echo $?`
    - A row expecting exit **0** is unaffected and needs no change.

26. **A pipe in a grep pattern needs `-E`, and `-E` needs the pipe unescaped —
    so use neither** (`bre-alternation` / `ere-literal-pipe`, #262, #509). Without
    `-E` the pattern is a BASIC regex where `|` is an ordinary character, so
    `grep -c "alpha|beta|gamma"` searches for one 17-character literal — and in a
    brief the single line containing it is the Verify row itself, which returns 1
    and passes a `≥1` bar having measured nothing (#257's table returned
    1,1,1,1,1,1,1 against thresholds 3,3,1,3,2,3,3). With `-E`, `\|` is a literal
    pipe and matches nothing. The markdown escape makes the two indistinguishable
    on sight: GFM renders `\|` as `|`, so the source and the rendered page are
    different commands.
    - Write: `grep -cE -e alpha -e beta -e gamma f.md` — no pipe at all, so it
      reads identically in both.
    - For a genuinely literal pipe: `grep -F`, or a `[\|]` bracket class.

27. **RE2 selectors get one token or a chain, never an alternation — and every
    `-run` needs its own `--- PASS` assertion**
    (`rE2-literal-pipe` / `shredded-cell` / `gotest-run-vacuous`, #374,
    statusgen/14). `go test -run` / `-bench` compiles RE2, where `\|` is a
    literal pipe: `-run 'Forged\|Sub\|Onboard'` matches zero tests, prints "no
    tests to run", and exits 0 — and the Evidence row records the vacuous
    command as though the tests ran (two live briefs did exactly this). Writing
    the pipe RAW does not fix it: a bare `|` is a table-cell delimiter wherever
    it sits, so the command is cut at the pipe, the Expect column becomes a
    fragment of the command, and every other row check goes blind past the cut.
    There is no spelling of an RE2 alternation that survives a table cell
    unambiguously.
    - Write: `-run Forged`, or `go test -run A ./... && go test -run B ./...`,
      or move the command to a fenced block outside the table.

    A single unambiguous token is not enough on its own: `go test -run
    'TestNoSuchName'` also prints "no tests to run" and exits 0 whether or not a
    test by that name exists, so a row that never checks a `-run` selector
    actually matched anything is silently green from the day it ships to the
    day the named test is renamed out from under it (measured on this repo's
    `qualgen` module, statusgen/14). `--lint` flags this as `gotest-run-vacuous`
    (advisory, open briefs only — a closed brief's rows are summarised, not
    individually flagged). Anchor a NAMED selector (`Test` + letters/digits/`_`,
    after stripping one leading `^`/trailing `$`) and assert its OWN
    `--- PASS: <name>` line; a GROUP token (`Cadence`, matching several tests)
    needs only some `--- PASS` line. A negated grep (`! grep …`) or one
    neutralised with `|| true` does not count as an assertion, and a mismatched
    `--- PASS:` line (naming a different test than the selector) does not
    satisfy a named selector.
    - Write: `go test -run '^Name$' -v ./pkg/... > "${TMPDIR:-/tmp}/x.out" 2>&1
      && grep -F -e '--- PASS: Name' "${TMPDIR:-/tmp}/x.out"`.

    A count of exactly one is accepted as well (#8555), in this one shape and no
    other: `f=$(mktemp) && cd dir && go test -count=1 -v . -run '^Name$' > "$f"
    2>&1; test "$(grep -c -F -e "--- PASS: Name " "$f")" -eq 1` (`; test` and
    `&& test` both work). The selector is anchored at both ends, the file is
    fresh, and the pattern ends with a space so that a passing subtest of a
    failed test does not count. A test that matches nothing counts 0 and fails
    the row. The shape is for one package: a package pattern with `...`, or a
    second package word starting with `.`, keeps the notice. Any other comparison (`-ge`, `-eq 2`), a second selector,
    another file, a command before the shape, or a trailing `; …`, `|| …` or
    `| …` keeps the notice.

    `-run '^$'` is exempt: it is the standard idiom for running NO tests
    alongside `-bench`/`-fuzz`, deliberately matches no test name, and so has
    no `--- PASS:` line it could ever assert — the same reason `-bench`/`-fuzz`
    selectors themselves are out of scope. An unanchored empty pattern
    (`-run ''`) is not the same thing and is not exempt: in Go, an empty regexp
    matches every name, so that row runs everything.

28. **A comparison base must be a pinned SHA or a computed merge-base, never a
    branch** (`moving-ref`, #639). A row based on `origin/main` is a function of
    another branch's tip, not of the tree under test. Measured: the identical
    `statusgen --consumers --base origin/main` returned exit 1 and exit 2 on
    consecutive runs because background commits advanced main between them. A
    flappy gate is worse than a failing one — the green run and the red run are
    equally unreproducible, so re-running settles no disagreement.
    - Write: `--base $(git merge-base origin/main HEAD)`, an explicit SHA, or
      the PR's own `base.sha`.
    - `refs/remotes/origin/main` is the same moving ref by its long name.

28a. **A zero-count row must not pipe a bare `grep` into a later stage**
    (`grep-pipe-zero-count`, #1862). `statusgen verifyrun` runs every row under
    `bash -o pipefail`, and grep exits 1 when it matches nothing. A row like
    `grep -rn old docs/ | wc -l` with Expect `0` therefore FAILS when the property
    holds (nothing found), and when a match is present grep exits 0, so a bare `0`
    Expect leaves the verdict to exit status alone.
    - Write: `{ grep -rn old docs/ || [ $? -eq 1 ]; } | wc -l`, with Expect
      ``output is `0` ``. Tolerate only grep's no-match status; a plain `|| true`
      also hides a real grep error.
    - Where the searched path could vanish, add a positive leg that proves it
      exists: `test -n "$(git ls-tree --name-only HEAD docs)" && …`.
    - A leading `!`, the guarded `{ … || … ; } |` form, a `≥ 1` Expect and an
      Expect that also declares a non-zero exit (``output is `0`, exit 1``) are
      silent.

29. **Rows run on macOS too — no GNU-isms** (`gnu-only`, #650). A Verify row is
    run by whoever verifies, on their own machine, and a row that only works on
    ubuntu produces a different verdict per platform with the platform invisible
    in the Evidence cell. The catalogued instance fails QUIETLY: under BSD `grep`
    a `<(…)` process substitution's `/dev/fd/N` reads as EMPTY, so
    desk-hardening/06 rows 1,4,5,6,7 returned count 0 with the content plainly
    present — an empty read is indistinguishable from a genuine absence, so it
    looks like a finding about the code rather than about the row.
    - `<(cmd)` → a pipe: `sed … | grep -cE …`
    - `grep -P` → `grep -E`
    - `sed -i 's/…/'` → `sed -i '' 's/…/'` (BSD needs the suffix argument)
    - `readlink -f`, `date -d`, `stat -c`, `xargs -r`, `sort -V`, `tac`,
      `mapfile` — all GNU-only; the lint names a portable substitute for each.

45. **A Verify table MAY declare each row's CLASS, and a scripted row must exist
    and be executable** (`<stream>/NN`; the row-classes spec lives with that
    stream's design docs in the authoring repo and is staged separately). Add an
    optional `Class` column
    right after `#` — `| # | Class | Command | Expect |` — so the verdict lane can
    route each row instead of re-interpreting prose+shell at run time:
    - `check:ci` — HERMETIC (tree-only). CI re-executes it **network-off** and
      refuses the verdict on mismatch; hermeticity is enforced at execution
      (`statusgen verifyrun` disables the network), never merely declared.
      The default sandbox is `unshare --net --map-root-user`, and the CI lane
      always uses it. **`--sandbox=container-netns`** is an explicit opt-in for a
      runner that is ALREADY inside a container started with `--network none`
      under the engine's default seccomp profile, where that `unshare` is denied.
      Its preconditions: it is selected only by the flag, never inferred from the
      environment; the `unshare` wrapper is skipped, so before any row runs
      verifyrun checks that no interface other than loopback has `IFF_UP` set
      (a down interface such as `tunl0` is fine) — any other interface up, or an
      interface list it cannot read, refuses the run and every row is
      `could-not-run`, never `pass`; it is refused under `--ci`, under
      `GITHUB_ACTIONS=true`, and with `--in-container`. Every row a sandbox stood
      behind records which one in its witness Result cell — `sandbox=unshare`
      (namespace-wrapped) or `sandbox=container-netns` (container-sandboxed) —
      so a reader can tell the two apart.
      A `sandbox=container-netns` row is credited only inside a closed
      **admission bracket** (desktools-v2/71), run within one dispatch with no
      edit to the home between its steps: (1) on the host, `statusgen verifyrun
      --open-bracket --root <home> --brief <path> --out <receipt>` derives
      every part of a witness Runner cell on the host — the executing runner
      (the same sources and order as any witness; `could-not-attribute` and
      no receipt when there is none), the home's tree token and the
      on-behalf-of annotation for the repo the rows are written into — runs
      the admission check, digests the home's tree and writes the receipt
      (check JSON, `tree`, `opened`, `runner`, `runner_source`,
      `runner_tree`, `on_behalf_of`) outside the home — when the home lists Go
      module roots in `images/verify-runner/go-module-roots.txt` it also
      requires `--module-cache <dir>`, a new empty directory outside the home
      and outside the host's own module cache, downloads each root's modules
      there against its committed `go.sum` with checksum verification on,
      records the cache's digest as the receipt's `module_cache` (a failed
      download is could-not-check with no receipt, never the image's baked
      cache) and prints the container flags that mount it read-only, plus `--init` on every open (the container runs with it, so PID 1 reaps the processes a row orphans: a zombie still answers signal 0); (2) in the container, `verifyrun --sandbox=container-netns
      --admission-receipt <receipt> --container-image-digest sha256:<64 hex>
      --witness <file>` never runs admission or derives an identity itself,
      refuses `could-not-attribute` before any row when the receipt names no
      runner, and refuses before any row when the runner, source, tree token
      or annotation is malformed, writes every row's Runner cell from the
      receipt alone (`<runner> @ <runner_tree> (<on_behalf_of>)
      (<runner_source>)`, deriving no part of it from its own git, roster or
      environment), refuses before any row unless its mounted root digests
      to the receipt's `tree` and the receipt admits this brief, refuses after
      the rows if they changed that tree (then no attestation or
      `Tree-Digest` is written), under a `module_cache` receipt refuses before
      any row unless the cache at GOMODCACHE is mounted read-only, digests to
      the receipt's, and runs with `GOPROXY=off`, `GOTOOLCHAIN=local` and no
      checksum-loosening setting, and writes the witness table, then
      `Tree-Digest:`, `Container-Image:`, `Module-Cache:` (with a
      `module_cache` receipt) and the `Verification-Attestation:`
      line to a new file outside the home; (3) on the host, `verifyrun
      --close-bracket --root <home> --brief <path> --admission-receipt
      <receipt> --witness <file>` re-runs the check and appends one
      `Admission-Bracket: run=… source=… tree=sha256:… witness=sha256:…
      opened=… closed=… before=receipt after=check-verifier` line only when the
      check re-admits the run the witness names, the Runner cell it
      re-derives on the host (runner, source, tree token, annotation) equals
      the receipt's and every row's Runner cell is exactly that cell, the
      witness's `Module-Cache` is the receipt's (none when it has none), and the
      home still digests to
      both the receipt's `tree` and the witness's `Tree-Digest`, read only
      from the span that ends at the append position (a span with more than
      one `Tree-Digest`, `Container-Image` or attestation line is refused). The tree
      digest is sha256 over the sorted `<path> NUL <mode> NUL <sha256 of
      content or link target> NUL` entries of every regular file and symlink
      under the root, top-level `.git` excluded. `witness=` is the witness
      digest `statusgen verifyrun --bracket-digest --witness <file>` prints:
      sha256 over the span from the nearest witness header line
      (`| # | Command | …`) above the bracket to the line before it, with
      trailing whitespace stripped, blank lines dropped and lines joined with
      LF, and each row's Runner cell (an escaped `\|` is never a cell
      delimiter, as in the landing) normalised in three steps (remove the
      exact `(on-behalf-of human:<subject>)` stamp, collapse whitespace runs,
      trim), so the Evidence landing's principal stamp leaves it unchanged.
      The `Tree-Digest`, `Container-Image` and attestation lines credited
      with a bracket are the ones inside its own span, one of each, and its
      `tree=` is compared with that span's `Tree-Digest`, never a line from
      another bracket's span; the bracket's `run=` and `source=` must equal
      that span's attestation and its `opened=` must be strictly before
      `closed=` (both UTC RFC 3339), and the span's `Tree-Digest` and
      `Container-Image` values must be `sha256:<64 hex>`; the verb reports
      `mismatch` otherwise.
      The verb prints one line per bracket in the file (`bracket=` and
      `header=` line numbers, `witness=`, `recorded=`,
      `verdict=match|mismatch|no-table|shared` where `shared` means another
      bracket covers the same table, and `span-lines=`, the span's
      `Tree-Digest`, `Container-Image` and attestation line counts) and
      exits 0 only when every verdict is
      `match` and no `sandbox=container-netns` row lies in no bracket's
      span. Check it with that verb on the landed file, never a raw
      `sha256sum`. A container row is credited only inside exactly one
      bracket's span, and only when that bracket's verdict is `match`.
      `verdict=match` shows only that the bracket is consistent with its
      span, not who wrote it: the digest is keyless and computed from the
      file's own bytes. A row is credited only when all of these conditions
      hold. (1) The bracket line and every span line were landed by the
      verifier's landing step: on the landed brief, `git blame
      --line-porcelain` gives every line an `author-mail` that is the roster
      verifier's noreply address with its pinned numeric id, never judged by
      the display name; a roster human does not qualify, and one verifier
      line elsewhere does not cover the rest. (2) The span's attestation
      matches the verifier's attestation record for that run: the whole
      `Verification-Attestation:` line (run, source, brief, model and tier)
      equals the line rendered from the record its `<repo>#<issue>` names,
      and that record is admitted as `ReadVerifierAttestation` admits it: an
      issue titled exactly `[verification-attestation] <run>`, authored by
      the roster's dispatcher identity (distinct from the verifier), closed,
      its body never edited, and carrying the dispatcher's model stamp for
      that model and tier. A record by any other author, the verifier
      included, is not credit. (3) That attestation names the brief that
      contains it (`brief=`) and the source under verification (`source=`).
      A bracket and span written outside the landing step, a bracketed block
      copied from another brief or an earlier source, or an attestation that
      does not match its record is not credit, even when the digest matches.
      `statusgen verifyrun --bracket-digest --witness <brief> --credit
      --source <40 hex>` checks all three, read-only: each bracket's line
      ends `credit=credited`, `credit=not-credited` or
      `credit=could-not-check`, with the reason on standard error, and it
      exits 0 only when every bracket is `credit=credited`. A row is
      credited only on `credit=credited`, never on `verdict=match` alone.
      The record must be in the brief's own repository, authored by the
      dispatcher; a login-only verifier match, a shallow clone, a missing
      roster or an unreadable record is `credit=could-not-check`, which is
      not credit. A
      container-netns run without
      `--admission-receipt` is a usage refusal whatever `DESK_LOOP` says.
      A version 2 (cross-repository) receipt runs the same bracket with
      `--root` naming the deliverable home and `--brief` the tracking
      repository's brief outside it: each step refuses unless both
      repositories are named and differ, the brief holds the bytes the
      binding's `BriefSHA256` names, and (open and close) the host check's
      admitted home is `--root`; the close also requires the host binding to
      equal the receipt's. Its attestation line names both repositories,
      inside the digest. The credit rule above credits a version 2 span only
      when both repositories pass the repository checks: the tracking
      repository, where the record lives, is the brief's own, and the source
      repository (`source-repo=`) is in the configured repository set. A
      version 2 span whose source repository is outside that set is
      `credit=not-credited`.
      Known limits: a
      linked worktree's git directory is not mounted in the container unless the
      open step took `--git-history` and it is mounted read-only as printed, so
      otherwise rows that need git history run on the host, and the container takes its
      Runner cell only from the receipt, which is keyless: the close step's
      host re-derivation is what confirms it, and a receipt written by an
      older `statusgen` (no `runner` or `runner_tree`) is refused; the
      bracket's `witness=` digest does not cover the on-behalf-of annotation
      (digest normalisation drops it, as `deskevidence` stamps it at
      landing), so an annotation edit after the close is not a digest
      mismatch — the exact cell check binds it only at the close; the
      in-container digest is
      only as trustworthy as the pinned image that computes it; and the
      per-line provenance in (1) reads the commit author git records, which
      is author-asserted attribution, not authorization: whoever can commit
      to the brief can write the verifier's author address. The forge-attributed record
      in (2) is the anchor; only server-side rules on who may push to the
      brief's branch prevent the forgery, and a verifier roster entry with
      no numeric id leaves provenance could-not-check.
      **A table that mixes container-witnessable rows with host-only rows**
      (rows that need git history, a host tool or an env-bound input) is
      assembled with `statusgen verifyrun --rows <id>[,<id>...]`
      (desktools-v2/74), which runs and records only the named rows, under
      the standard witness header so each keys by its `#` ID, and prints
      every other row `row <id>: not selected`. Run the container bracket
      above with `--rows` naming the container-witnessable rows, then a host
      `verifyrun --rows` naming the host-only rows. The two selections are
      **disjoint** and together cover the whole Verify table. Either landing
      order satisfies the audit, and both tables must be landed in the same
      run before its verdict line. Before that verdict, `statusgen verifyrun
      --check` accepts the whole table: every owed row is satisfied and
      supplemental rows remain explicitly uncredited. `--bracket-digest`
      reports `verdict=match` for the container bracket. Never hand-paste or fence a
      witness table: every table in Evidence is one `verifyrun` wrote.
      `--rows` changes only which rows a run executes: `--check` always
      audits the whole table, the last witness for a row still wins, and the
      credit rule above is unchanged. `--rows` is refused, running no row and
      writing nothing, for an ID the table does not carry (under
      `--acceptance-record`, one outside the protected run set), an empty
      list or element, an ID named twice or shared by two rows, a table with
      no `#` column, and with `--check`, `--open-bracket`, `--close-bracket`
      or `--bracket-digest`.
      With `--acceptance-record`, execute all protected host rows, including
      supplemental rows, in ONE host invocation on a clean committed source
      before inserting uncommitted Evidence. A `--rows` selection may omit the
      disjoint container-witnessable rows: bracket those on the same source
      and land the closed witness through the sanctioned Evidence path. Both
      selections together cover the whole protected table, while its
      `Verification-Table:` descriptor appears exactly once. A second protected
      host invocation still cannot close. Container execution may happen first
      with its witness outside the home, but landing that uncommitted Evidence
      first makes the protected host execution refuse. Current-table container
      rows receive no exemption from their owed original definitions; retain
      the protected acceptance route and whole-table/bracket-credit checks.
      Never rewrite witness cells or receipt fields to align sources. A protected record
      (the `Verification-Table:` line alone) needs no `--acceptance-forge`;
      it refuses an original row whose delivered definition differs from
      its original one, and witnesses supplemental rows `author-added`.
      A protected or transition record may instead run inside a closed
      **container-netns transition bracket**, opened and closed on the dispatch
      host with the same `--acceptance-record` descriptor. The host plans and
      re-plans through the shared evaluator, re-reading transition approvals
      with `--acceptance-forge`. By default the container takes the same descriptor and executes the
      table carried in the receipt. If that table is byte-identical to admitted source,
      the host may add `--source-acceptance` at open. The container then takes only the
      receipt, checks its approval coordinates and reads the digest-bound table from
      its explicit `--root`. Both forms keep approval reads on the host.
      Close compares the exact table, descriptor, source, changes and witness
      commands. `deskdispatch --check-verifier` runs only on the dispatch host:
      a different runtime still refuses `environment changed since admission:
      runtime`; never re-admit inside the runner. Under
      cross-repository transition admission (a version-2 binding),
      cross-repository admission may carry the record on the host and in the
      bracket: the plan is computed from the tracking
      checkout, which must be clean at the bound tracking commit and hold the
      bound brief bytes before and after planning; the approval is read from
      the binding's tracking repository, and an `origin` naming another
      repository refuses before any forge read; the rows run in the deliverable
      home at the bound source. The receipt's acceptance member also carries the
      tracking commit and brief digest, each equal to the binding's.
      `--in-container` and `--check` with the record still refuse, and so does
      `--fail-first` under cross-repository admission. Protected
      container execution needs explicit `--root` and runs `--fail-first` for the
      complete comparison of an approved transition
      ([protected paths](protected-paths.md)). Credit is unchanged (`credit=credited` only); a digest match alone grants none.
    - `check` — deterministic but ENV-BOUND (a live PEM, a real queue, a tool on
      PATH). A runner executes it; CI skips an explicitly-classed one (its verdict
      rests on the verifier's authorship+signature, not on a CI re-run).
    - `gate:model` / `gate:human` — JUDGMENT rows. `gate:human` stays on the
      verify-gate issue pair, outside the transcription lane.

    A table with **no** `Class` column is legacy: every row is treated as `check`,
    and the whole inherited corpus keeps its exact prior behaviour — the column is
    additive. A `check:ci`/`check` row may be a **reviewed script** instead of an
    inline command — `docs/streams/<stream>/verify.d/brief-NN/row-K.sh`
    (executable, exit 0 = PASS) — and then the row's Command cell IS that script
    path; the reviewer who approves the brief approves the script (the reviewer is
    the trust anchor, no freeze rule). `statusgen --lint` hard-errors (PROBLEM) on
    an **unknown class**, and on a `check:ci`/`check` scripted row whose script is
    **missing or not executable** on a brief the board has moved past `todo`; and
    it raises a conspicuous NOTICE naming every `verify.d/**` script a PR's diff
    touches, so a change to runner-executed code is reviewed as code.

    A Verify table MAY ALSO declare each row's **SHELL** in an optional `Shell`
    column (issue #1424) — `| # | Shell | Command | Expect |` — for a row whose
    command is written in a native-Windows syntax that only means what the author
    intended under `cmd.exe`, e.g. `findstr /c:"…" docs\streams\…\spec.md` (under
    bash the quotes and backslash path are reinterpreted before the Windows tool
    sees them, so the row fails with a bash-level error while the identical row
    passes under `cmd /c`). Three shells, **default `sh`**:
    - `sh` — POSIX bash (`bash -o pipefail -c`), the default when the column is
      **absent or the cell is empty**. Every inherited row is `sh`; behaviour is
      byte-for-byte unchanged, and the shell is **never guessed** from the command
      text.
    - `cmd` — Windows `cmd.exe` (`cmd /d /s /c`).
    - `pwsh` — PowerShell (`powershell -NoProfile -Command`).

    `verifyrun` dispatches each row to its declared shell, reading that shell's own
    exit code faithfully (`cmd`/PowerShell do not have bash's `pipefail`; a piped
    command in such a row is the author's to get right). A row marked for a shell
    the runner's OS does not provide — a `cmd`/`pwsh` row on Linux/macOS — is
    **could-not-run** with the reason, **never a `fail`** and never silently
    rewritten into another shell. The `Shell` column is INDEPENDENT of `Class` (a
    legacy table with no `Class` column may still carry a `Shell` column).
    `statusgen --lint` hard-errors (PROBLEM) on an **unknown shell** — a typo like
    `bash` (meaning `sh`) or `powershell` (meaning `pwsh`) — caught at authoring
    time, so a marker the tool cannot resolve is never silently treated as the
    default.

    At authoring, prefer POSIX commands (`grep -F`, forward-slash paths) for portable
    checks. A genuinely native Windows command MUST declare `Shell: cmd` or `Shell: pwsh`
    via its table cell in the first draft. Do not leave `findstr` with cmd quoting and
    backslash paths on implicit `sh`. Changing a command or its shell requires a reviewed
    Verify-table change, never an Evidence-only edit by the verifier.

    A Verify table MAY ALSO declare WHERE each row runs, in an optional `Env`
    column (issue #6065) — `| # | Class | Env | Command | Expect |`. The class says
    who executes a row; the environment says what that executor needs, so a
    non-implementer knows where to witness it. A closed grammar, lower-cased:
    - `tree` — the checkout alone, network-off: what CI re-executes.
    - `host` or `host:<name>` — the witness's own machine (installed tools, local
      config).
    - `service:<name>` — a NAMED NON-PRODUCTION service instance: a database, an
      API, a staging deployment. `<name>` is the identifier the brief's
      `## Context` (or its spec) describes. A production instance is never a
      Verify environment.
    - `cluster:<name>` — a live cluster, run by the pod runner (`check:cluster`).

    A `service:<name>` cell may also DECLARE the cell dev-env names the row needs
    (desk-containers/35): `service:<name>:<NAME>[,<NAME>…]`, for example
    `service:pg-local:DEVENV_PGHOST,DEVENV_PGPORT`. `<name>` keeps its grammar,
    which admits neither `:` nor `,`, so the form parses without ambiguity. A row
    that declares no names receives none from the cell's dev-env file
    ([`../containers/secrets.md`](../containers/secrets.md) §4.5). A declarable
    name matches `DEVENV_[A-Z0-9_]+`, or `ASSAY_TEST_[A-Z0-9_]+` except every name
    under `ASSAY_TEST_DOCKER_`, and nothing else (deny by default): no shell,
    loader, interpreter, forge client, git or Assay component reads the `DEVENV_`
    namespace on its own. Only `DEVENV_` names come from the dev-env file. An
    `ASSAY_TEST_` name is the test-service exception (verifyrun-services/02,
    [D1 amendment](https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987)):
    an admitted run adds back, after its scrub, the inherited value of each one the
    row's own cell declares, and only to that row; it is never read from the file.
    An `ASSAY_TEST_DOCKER_*` name points a row at a container engine and is never
    declarable. The row passes a declared value to its tool explicitly in its own
    command (`PGHOST="$DEVENV_PGHOST" psql …`), where review sees it. In every
    table with the column, whatever the row's class, `statusgen --lint`
    hard-errors on a malformed name, a duplicate name, a name outside the
    allow-list (naming its class where it is a path-and-home, dynamic-loader,
    interpreter-options, tool-configuration, agent-socket or Assay name, and the
    container-engine exclusion for an `ASSAY_TEST_DOCKER_*` name) and declared
    names on any kind but `service` or `host:<name>`.

    A `host:<name>` cell may DECLARE PATH INPUTS (statusgen/50):
    `host:<name>:<NAME>=<kind>[,<NAME>=<kind>…]`, for example
    `host:fixtures:ASSAY_INPUT_FIXTURE_DIR=dir`. `<kind>` is `dir` (one directory)
    or `map` (a JSON object of at most 8 lower-case aliases, each matching
    `[a-z][a-z0-9-]{0,15}`, to directories). A path input name matches
    `ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}` and nothing else: no tool reads that
    namespace, and a structural test (`TestRowInputToolReads`) keeps it unread by
    every Go module and tracked `*.sh` file outside `testdata/`. Inside the
    namespace a credential-shaped name (`TOKEN`, `SECRET`, `PASSWORD`,
    `CREDENTIAL`, `PRIVATE`, a `_KEY` suffix) is refused, and so is a name an
    admitted run already passes through another channel. An admitted run passes a
    declared input only to the declaring row, and only when the operator named
    `verifyrun --input-root <dir>`: the root is refused when it is the filesystem
    root, is or contains a home directory, or holds a byte the map encoder does
    not reproduce. The homes are `HOME` and the account's user-database home,
    each as given and resolved and, on darwin, also spelled through the data
    volume (`/System/Volumes/Data`), whose firmlinks give every home that second
    spelling; the root is compared with them by spelling, and by file identity
    with each of them and each of their ancestors, and a root that cannot be
    read for that comparison is refused. Each value must resolve, symbolic links
    followed, to a directory inside the root, holding no `|`, that is not (nor
    has, between it and the root, the root included, a directory that is), by
    file identity, a home directory or one of its ancestors; a directory on that
    walk that cannot be read refuses the value. The value passed is the
    resolved path; the row's origin line and every output read the root as
    `<input-root>`. Three limits are left to the operator: a root inside a home
    directory (one below a home, not the home or above it) is accepted, so
    choosing a root that holds nothing sensitive is the operator's act; the
    check compares the root, each value and the directories between them, not
    everything below them, so a home that a root or value holds below it only
    through another mount (a bind mount, a firmlink other than the darwin data
    volume's) is not found, and ruling such a mount out is the operator's act;
    and a value is resolved when the row is admitted and passed as a path, so a
    directory under the root that changes between admission and the row's run
    (an earlier row, another writer) is not re-checked. Every refusal,
    and a value the run lacks, is could-not-run; a user-database lookup that fails
    is could-not-check. The container-netns lane passes no path input, so a
    declaring row is could-not-run there. `statusgen --lint` hard-errors on a host
    declaration without a kind or with an unknown kind, names on a bare `host`
    cell, a refused name and a name declared twice.

    `<name>` is lower-case letters, digits, `.`, `_` and `-`. In a table that
    carries the column, `statusgen --lint` hard-errors (PROBLEM) on an Env cell
    outside the grammar; on a `check:ci` row naming anything but `tree` (CI reaches
    no host, service or cluster, so the row can only fail or be faked there); on a
    row naming a non-tree environment in a table with no `Class` column (an
    unclassed row is legacy `check`, which the scheduled main re-run still
    executes); and on an explicitly classed `check` or `check:cluster` row with an
    empty Env (an env-bound row must say where it is witnessed). Gate rows are
    judged, not executed: their Env cell is informational. A table without the
    column lints exactly as before; add it whenever a row needs anything beyond
    the checkout. A row that needs a project secret or a live service is witnessed
    by someone other than the implementer, in the environment it names; the
    implementer's own report of its run is not that witness (see the verify-desk
    and review-desk skills).

    *(Numbering note: the authoring repo's copy of this file allocated this rule and
    the typed-edge rule in the Dependencies section the same number in parallel —
    the collision class rule 40's detector exists for. This file allocates cleanly:
    44 is the typed-edge rule, 45 is this one.)*

## Derived surfaces

A fact that appears on more than one surface has exactly one declared source; every other
occurrence is regenerated from it, or diffed against it by a check. A hand-maintained
second copy is the defect whatever it contains — it drifts, and the discipline that was
supposed to keep it current is the discipline that already failed (#592 → #627 → #685 is
the same defect filed three times).

The surfaces under this section so far: `STATUS.md` (regenerated from the stream
boards); the issue-loop scan PR's body counts (rule 34); and each stream README's
Briefs table, whose lifecycle cells derive from the witnesses rule 30 names — the table
becomes a generated surface with exactly one writer (rule 47) as each stream is wrapped
in markers, and is diffed against merge history until then (rule 35).

A stream README's generated region sits between `<!-- statusgen:briefs:begin -->` and
`<!-- statusgen:briefs:end -->`; its README frontmatter carries `board: generated`.
`statusgen regen --readmes` rewrites only the lines between the markers, so everything
outside them is hand-written prose it never touches. The scheduled writer is a staged
proposal until a maintainer promotes it: the board workflow's hourly reconcile job
(`ci/staged-workflows/assay-statusgen.yml`), which
will never push the default branch: it carries a change as one pull request on the branch
`board/reconcile`, and the push-to-default-branch job keeps writing `STATUS.md` alone.
Until that promotion, the desk-side `deskreconcile` verb carries changes on the same branch
and pull request; after it, each of the two replaces the other's tree on that branch
(the job writes trailer-witnessed rows only, the verb also backfills). Either way a
Status cell moves to `implemented`, and a table is re-rendered, only by a reviewed pull
request. Other lifecycle cells are not covered by that sentence: the board workflow's
`model-autoflip` job and the verify-gate close workflow write their rows on the default
branch.

32. **A worker's terminal verdict on a PR is a DISPOSITION RECORD, not a prose comment.**
    A conclusion that only a human can read is one a sweep must re-derive. In one
    2026-08-12 batch-fanout cycle, 8 of 10 completed orphan dispatches re-derived a
    conclusion an earlier pass had already posted; one orphan was re-derived four times
    across three weeks, and one sweep cited a worker's own "this is dead" note as
    evidence of activity. Write the record with `deskdisposition set`, which emits both
    halves:

    - the **label** `disposition:<verdict>` — the index a sweep filters on in the
      `gh pr list --json number,labels` call it already makes; and
    - the **marker comment** — the record, carrying the evidence link a reader needs:

    ```
    <!-- desk-disposition v1 -->
    Disposition: SUPERSEDED
    Evidence: https://github.com/<owner>/<repo>/pull/223
    Recorded-By: <session or App>
    Recorded-At: 2026-08-13
    ```

    The vocabulary is CLOSED — an open one is a prose comment with extra steps:

    | Verdict | Meaning | Evidence | Still dispatchable? |
    |---|---|---|---|
    | `SUPERSEDED` | the work landed through a different branch/PR | required | no |
    | `RESOLVED-ELSEWHERE` | the outcome was reached another way (issue already closed, row already advanced on main) | required | no |
    | `NEEDS-REBASE` | established stale-base/conflict defect | optional | yes |

    Advisory markers and routine progress are not disposition records. Still-actionable
    work without a base/conflict defect requires no disposition write; keep progress in the
    PR workpad. Waiting-on-input remains a hold label with its explanation.

    Evidence is required for the terminal verdicts because "superseded" with no link to
    what superseded it is the same unfalsifiable claim the prose comment was.

    **The record does not close anything.** Writing it is the worker's; closing the PR is
    a human-authorized event and belongs to `deskclose` (issue-flow/03), which consumes
    these records as its queue. Stated-but-unexecuted close intent is its own failure
    (one tracker item sat that way from 2026-08-09) — the record is what makes the close
    decidable without re-investigating. **And a `SUPERSEDED` record is answered by a
    second role before it closes:** under a worker token `deskclose superseded` only
    PROPOSES (`superseded?` label + proposal comment naming the target); the review desk,
    under the reviewer token, confirms (closes, with a back-reference on the target) or
    disputes (`needs-decision`, human-only close). The role is read from the token's roster
    binding, never from a flag — see `docs/streams/desk-tools/superseded-confirmation.md`.

33. **A check that reads a derived surface is three-state.** checked-clean (it read, and
    found nothing) / checked-failed (it read, and found something) / could-not-check (it
    could not read). A PR whose disposition could not be read is **not** dispatch-eligible
    — an instrument that could not look must never answer the question it was asked, and
    a sweep that rate-limits reports could-not-check for the whole repo rather than an
    empty queue.

34. **Counts on an emitted artifact are derived from the artifact they describe.** The
    issue-loop scan PR's created/retired counts come from
    `git diff <merge-base>..HEAD -- docs/streams/issue-loop/` at push time
    (`deskscanbody emit`), never from a body written once and pushed past. The
    belt-and-suspenders half is `deskscanbody check`, which refuses a title/body whose
    stated counts disagree with the diff — the class becomes a red gate instead of a
    reviewer catch, which is what #592 and #627 both relied on and both lost.

35. **A merged PR that names a brief must not leave that brief at `todo`.**
    `statusgen --lint` emits a NOTICE when a merge whose branch or subject names
    `<stream>/<NN>` sits against a README row still at `todo`/`in-progress`: the board is
    then offering work that already landed (desk-hardening/01 was offered at score 3500
    for days after PR #255 merged its deliverables). The cell stays hand-written — a
    status transition is a judgement, and a PR can land only part of a brief — but it is
    now DIFFED against the merge history instead of trusted. Severity is NOTICE until the
    standing backlog of drifted rows is reconciled; promotion to PROBLEM is a later
    ruling.

## Merge-time re-check

The review gate asks "is this correct against main?" and answers it against the main that
existed at review time. The merge lands it in a different main. These three rules occupy that
gap.

38. **Cite by EXPRESSION, not by line number.** A citation names the thing it points at — a
    function name, a rule's heading text, a section title, an identifier — optionally with a
    line number as a convenience, never instead of the name. Reason: a `file:line` citation
    is silently invalidated by any edit above it, and the failure is undetectable, because a
    stale line number still resolves to *a* line. The observed shape is a citation that after
    a rebase points into a code fence, reads as confirming something, and confirms nothing.
    An expression citation either resolves or visibly does not.

    This is also what makes a hand-maintained numbering space citable at all: rule 40's
    detector reports both allocations by their heading text, so a reader can tell which rule a
    "brief-rule 26" meant even while the number is ambiguous.

39. **A materially-changed diff re-derives the PR body and the Verify table in the SAME
    push.** Material means: a version bump, a changed part/artifact count, a reverted or
    replaced design decision, a dropped or added deliverable — anything that makes a sentence
    in the body no longer describe the diff. Mandatory on `gate: human` briefs, because there
    the human signs the BODY: a stale body means the signature attests to fiction, and the
    recorded instance is a PR body asserting a funds-protection property the code had already
    reverted. The reviewer half is rule 32's discipline applied to every delta re-review —
    read the body and the Verify table against the CURRENT diff, and treat any claim the diff
    contradicts as a blocker, not a nit.

    This is derive-or-diff with the body as the copy: the diff is the source, the body is a
    hand-written second copy of what the diff does, and a copy that is not regenerated must be
    checked against its source. It is deliberately a review rule and not a mechanised gate —
    deciding whether prose still describes a diff is a judgement, and a checker that guessed
    would either miss the interesting cases or block on rewording.

40. **A merge-time re-check runs against the MERGED tree, and reports four states, not two.**
    A semantic merge collision — two changes each valid alone, invalid together, textually
    non-conflicting — is invisible to every check that reads one branch's tree, including this
    repo's own lint. `statusgen mergecheck` computes the trial merge (writing no ref, checking
    nothing out, merging nothing) and runs its probes over that tree. Four states, because
    collapsing any pair of them sends someone to the wrong file:

    | State | Meaning | What it asks of the worker |
    |---|---|---|
    | `MERGE-INTRODUCED` | the probe passes on the branch and fails on the combination | fix it here; nobody else can see it |
    | `PRE-EXISTING` | it already fails on the branch alone | fix it here, but the merge is innocent |
    | `STALE-BASE` | the base carries a CI-invoked path the branch's tree lacks | resync; a failure here is currency, not a defect |
    | `could-not-check` | a probe did not run | repair the instrument — this is never a pass |

    The last row is the three-state invariant at merge time and it is the load-bearing one: a
    re-check that cannot reach its base and answers "current" certifies stale work with a
    green tick.

    Two things this rule deliberately does NOT do. It does not gate on merge-currency —
    measured 2026-08-13, 52 of 52 open PRs in this repo were behind main, and a hard gate
    there reds the whole queue on day one — so currency is reported and never fails. And it
    does not judge approval staleness: a GitHub review's `commit_id` has been observed to
    disagree with the head named in the review's own body, and **the direction and frequency
    of that disagreement are unmeasured**, so it is not a sound staleness signal in either
    direction. Approval currency is therefore reported as could-not-check.

    State that one at its evidential strength, because this rule is cited from other briefs.
    The disagreement is a SINGLE observation (`#881`); a 10-PR sweep taken afterwards (`#940`)
    failed to establish any direction — 4 of 5 sampled reviews had `commit_id` equal to head
    with no post-review push, consistent with the field being correct, and `#750`'s
    `commit_id` correctly lagged head. No review body in that sweep names a SHA, so no
    cross-check exists to measure a direction with. It is **not** established that the field
    under-reports staleness and **not** established that it fails open. The reason not to
    build on it is the unknown error direction itself: a signal that cannot be characterised
    cannot be trusted either way, and a merge-time claim resting on it inherits an unmeasured
    error. "We have not measured this" is the finding — do not upgrade it to a direction.

    **A check ships with the list of shapes it cannot see.** `mergecheck` prints its blind
    spots on every run, clean or red — compile-level collisions when nothing was compiled,
    behavioural collisions, namespaces other than this file's rule numbers, collisions with
    a still-open PR, and approval currency. A clean verdict that does not say what it did not
    look at is read as "nothing is wrong".

## Parallel work on one brief

A brief may declare that its work decomposes into concurrent shards
(`parallel-streams:`). These two rules bound that. Absence of the field is the default
and needs neither.

41. **A file partition is a precondition, not a safety argument.** Disjoint paths prevent
    exactly one collision class — two workers writing the same bytes — and that only when
    a check proves the disjointness against the real tree rather than reading an author's
    assertion. Three classes survive a path partition untouched, and all three have
    reddened this repo's main: a **semantic** collision (one shard changes a declaration
    another shard calls; no textual conflict, both shards green in isolation), a **shared
    space** (rule numbers, board rows, a generated artifact, a module graph, a pin set —
    where the contended resource is not the byte, which is how this very file came to
    carry rules 25 and 26 twice before that was reconciled, and why rule 40's detector
    exists), and a collision with a **different branch** entirely.
    A split therefore ships with a checker that names which classes it covers and reports
    every pair it could not reason about; the covered/uncovered boundary is stated, never
    implied by a green run. Reason: the failure this rule prevents is not a bad split, it
    is a split believed safe on the strength of a check that never looked at the thing
    that broke.

42. **A shard's verdict is not the brief's verdict, and an unread sibling is
    could-not-check.** Applying rule 33 to a split: a shard reporting success while any
    sibling shard's state could not be read reports **could-not-check**, and the brief
    stays in-progress with the missing shards named. The brief-level Verify table runs
    against the RECOMBINED tree, because N per-shard greens are evidence about N trees
    and none of them is the tree that merges. A partial split is reported as partial;
    it is never a silently half-applied brief.

## Verify row semantics: dereferencing vs. presence

43. **A brief whose deliverable makes checkable factual claims must include at least one
    DEREFERENCING Verify row — not only presence/formatting checks.** Two Verify rows can
    both go green without proving the same thing, and the format should make authors notice
    which one they are writing:
    - **Dereferencing checks** resolve something: fetch a link and inspect what it actually
      serves, run a documented command and compare its real output/exit code against the
      specific claim the deliverable makes, check a documented ID or property against the
      live system it describes. These CAN fail on a document that is factually wrong but
      well-formed.
    - **Presence/formatting checks** (`grep -c`, `wc -w`, "section X exists") prove the
      deliverable is well-formed — a required section is there, at the required length, with
      the required tokens. They CANNOT fail on a wrong-but-well-formed document: a confidently
      worded falsehood sitting in the right section, at the right word count, passes exactly
      like the truth would.

    This sharpens rule 8, it doesn't relax it: rule 8 says a presence-only table must be
    *disclosed* as gating presence, not quality; this rule says that when the deliverable
    carries checkable facts, the table must also carry at least one row *capable* of catching
    a wrong one, so the honest disclosure in rule 8 doesn't quietly become the whole floor.

    **This rule is a different axis from the row-runner rules (25-29) and from the
    unfailable-row lint** (`statusgen`'s `verifyrows.go`), and it is worth being precise
    about the difference, because the three are easy to mistake for one another:
    - Rules 25-29 catch commands whose TEXT betrays that the harness substituted its own
      answer for the one under test — a `go run` exit-code assertion, a BRE `\|` alternation,
      an escaped pipe under `-E`, an unpinned comparison base, a GNU-only flag. They are
      decidable from the command string, so `statusgen --lint` flags them.
    - The unfailable-row lint catches rows structurally incapable of failing for *any* input
      (a `grep -c` gated on an expected count of zero, an always-zero pipeline sink).
    - This rule catches a row that is well-formed, portable, and genuinely failable, and still
      measures nothing about the claim. `grep -c "Section 3" doc.md` returns 0 on a malformed
      doc, so it is failable and passes both of the above — and it fails only on a *missing*
      section, never on a wrong claim inside a present one.

    A brief can therefore clear every mechanical row check in this file and still ship a Verify
    table that cannot catch a false statement. That gap is what this rule closes, and it closes
    it at authoring time, by judgement, not by lint.

    Reason (the triggering evidence): a brief `<stream>/NN` (a GitHub App setup guide)
    shipped a Verify table with 8 rows, every one a grep-presence count ("section X appears ≥N
    times", wordcount ≥800, lint exit 0) — all 8 passed, and the guide was factually wrong in
    four places, one load-bearing: it asserted a GitHub enforcement property that GitHub does
    not actually provide. The same session had already hit the sibling shape once:
    another brief `<stream>/NN` (a market analysis) passed its model review gate with citation
    links present but never resolved, carrying an invented competitor name and a URL that
    serves a different vendor's docs. Neither defect was catchable by a table built entirely of
    presence counts — the row that would have caught either one had to fetch the URL or check
    the named claim against a live system, not count characters near it.

    Applies when the deliverable asserts something checkable about the world — a setup/config
    guide, a market or competitive analysis, a spec, anything carrying "X is true" claims a
    reader could act on. Does **not** apply to genuinely presence-only deliverables (a docs-only
    reformat, a template scaffold, a brief whose content makes no factual claim to dereference)
    — manufacturing a dereferencing row there checks something arbitrary just to satisfy the
    rule, which is its own kind of checkmark-DoD. Whether a deliverable "makes checkable factual
    claims" is a judgement call the author states, not a mechanical trigger — **no lint enforces
    this rule**, and that is a declared limitation, not an omission: deciding whether a row
    dereferences requires knowing what the deliverable claims, which is not in the command text.

    **Relation to a proposed link-resolution lint.** A proposed report-repo lint would resolve
    every link in a report-repo doc and flag a 404 or wrong host. If/when that lands, it is a partial,
    mechanical instance of *this* rule — link-resolution is one specific kind of dereferencing
    check, not the whole class (running a documented command and checking its real output, or
    checking a documented ID against a live API, dereference just as much and involve no link
    at all). Don't treat a passing link-resolution lint as satisfying this rule on its own if
    the brief's factual claims aren't primarily link-shaped; and don't skip authoring a
    dereferencing row on the assumption that a future lint will supply one — this rule is the
    authoring-time requirement, that proposed lint (if built) is a narrower automated assist layered
    on top.

## Design gate and threat model (risk-gated briefs)

48. **A risk-gated brief passes the DESIGN-APPROVAL GATE before it moves to `in-progress`.**
    A brief whose `gate` is `human`, or any of whose four `risk` answers is `yes`, may not
    leave `todo` until it cites an approved **design-decision record** — a `DR-<slug>` entry
    in the DECISIONS register (`docs/streams/decisions/`, [`../spec/registers-v1.md`](../spec/registers-v1.md)
    §7) — with its `design:` frontmatter key. The record captures what was decided, the
    alternatives ruled out, the consequences accepted, its ordered `consequence` axis, and a
    `human:<name>` `decided-by` stamp. The gate exists so a wrong DESIGN is caught at
    authoring — when the alternatives were never enumerated — not only when the finished diff
    reaches the review gate. It is scoped (a `gate: model` all-risks-`no` brief is untouched)
    and grandfathered by authoring date (a pin bump reds nothing already in flight); the
    normative rules are [`../spec/lifecycle-v1.md`](../spec/lifecycle-v1.md) §4.4.
    `statusgen --lint` enforces it (`designgate.go`), three-state: an unreadable register is
    `could-not-check`, never a silent pass. Design-approval authority is the same human-gate
    the `gate: human` decision-issue already carries — it is NOT a second channel — and the
    gate proves an approved record with a human approver EXISTS; it does not mechanically
    prove that approver differs from the brief's author (the attribution-not-identity limit,
    `lifecycle-v1.md` §7.1.2).

49. **A risk-gated brief carries a recorded THREAT MODEL — the pre-mortem made mandatory.**
    The pre-mortem of [`mistake-proofing.md`](mistake-proofing.md) **B5** — "this shipped and
    was wrong, what went wrong?", each failure mode mapped to the Verify row that catches it —
    is REQUIRED and RECORDED on any risk-gated brief ([`../spec/brief-v1.md`](../spec/brief-v1.md)
    §4.7), with an explicit "no row; review-only" line for any failure mode no row covers.
    This is B5 made mandatory for the briefs where a wrong design costs most, wired into the
    brief's existing single-point-of-failure note rather than a second pre-mortem ceremony.
    The recorded threat model is what a reviewer of a core-system-adjacent brief reads to
    answer the defense-in-depth question — does a lower layer catch the fault with the upper
    one bypassed. Presence is checkable; whether the enumerated failure modes are the *right*
    ones is the review gate's judgement (rule 8's honesty split).
