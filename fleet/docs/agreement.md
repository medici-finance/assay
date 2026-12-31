# Fleet's check run against `statusgen verifyrun`

> This was measured before main moved the checks from the Verify tables into the frontmatter of the briefs, and before fleet took its
> verdicts from `statusgen/runner`. "Row", "Expect" and "old tool" mean the tables and the program of that time. The numbers were not taken
> again. The two can no longer judge the same result differently; they still run it in different places. What may start is compared by
> `fleet/tools/agree/start.py`.

**`verifyrun` cannot be deleted on this evidence.** Of 146 landed briefs that await verification, 32 were compared: 245 of 1,392 rows.
Both tools gave the same verdict on 241 rows: 202 pass, 37 fail, 2 without a verdict. They disagreed on 4. In three the old tool is
wrong, and in one fleet ran out of time. Where they disagreed, fleet passed nothing that fails on its own.

Of the 32 briefs, 12 pass every row on fleet, 5 fail, and 15 have a row that got no real answer here.

What still stands in the way:

- 114 briefs were not run, among them every brief that needs a person or is on hold.
- Fleet has nowhere to run 33 of the 40 rows it did not pass. They need a tool, the operator roster, the network, the delivery diff or a person.
- `verifyrun --in-container`, the lane that writes evidence today, was not compared. It needs a host admission receipt.

## The four disagreements

| Row | Fleet | Old tool | Cause |
|---|---|---|---|
| desk-tools/68, 4 | pass | fail | Old tool wrong. Its network-off wrapper runs the row as user 0 of a user namespace. There an unreadable file can be read and a parent directory looks foreign, so tests for those cases fail. The same tests pass without the wrapper |
| intake-class-routing/03, 3 | pass | fail | The same |
| intake-class-routing/05, 4 | pass | fail | The same: `foreign cache ancestor` |
| desktools-v2/74, 6 | no verdict after 10 minutes | fail | Time limit. The row runs the whole `statusgen` test suite. Alone, without the wrapper, the suite shows two real failures (`TestModCacheFromSourceOnly`, `TestModuleRootsCoverTree`), both about fleet's own files, and did not end in 18 minutes at the lowest CPU priority. The old run's output is not kept, so that these two made it fail is likely, not shown |

## Fleet faults found and fixed

Each of these made rows fail that pass in a clone:

- Checks saw 50 commits and no `origin/main`. They now get all history and `origin/main` (`TestCheckHasHistory`).
- The checkout had no `origin` remote. It now names the forge's repository (`TestCheckHasHistory`).
- Orphaned processes stayed as zombies while a row ran, so a program that waits for one to end hung (`TestOrphansReaped`).
- The worker image told Go not to stamp the commit into programs. No unit test; intake-class-routing/05 row 4 shows it.

## The 40 rows that fleet did not pass

| Rows | Why |
|---|---|
| 14 | A tool is missing: npm and Node (9), tmux (4), jq 1.7 (1) |
| 8 | The operator roster file is missing, so `statusgen` refuses to judge |
| 6 | They compare the brief with the diff that delivered it. On landed main that diff is empty |
| 3 | The row is prose for a person, not a command |
| 3 | The row itself is wrong |
| 2 | They need the network and the forge |
| 2 | Over 10 minutes on 2 CPUs |
| 2 | Real failures |

## Every brief that was run

"Fails" means a real failure or a wrong row, whatever else is missing. "A person reads it" marks an Expect that no program can judge:
fleet checks only the exit status and holds the brief for a person.

| Brief | Rows passed on fleet | Result | What failed or is missing |
|---|---|---|---|
| agent-execution/02 | 4 of 5 | Cannot run all rows | Row 4 needs the diff that delivered the brief |
| agent-execution/10 | 2 of 12 | Cannot run all rows | Rows 1–9 need npm, Node and `node_modules`; row 10 needs the diff that delivered the brief |
| apps-installer/10 | 6 of 6 | Passes, a person reads it |  |
| build-less-brittle/12 | 13 of 13 | Passes |  |
| cell-api/09 | 5 of 6 | Cannot run all rows | Row 6 needs the diff that delivered the brief |
| composability/01 | 11 of 11 | Passes |  |
| contributor-trust/09 | 15 of 16 | Fails | Row 16 is wrong: `statusgen` prints the text that Expect forbids on every such run |
| derived-board/04 | 7 of 8 | Fails | Row 4 is wrong: an unescaped `\|` cuts the command in two, and `sed -i ''` is macOS only |
| desk-containers/09 | 11 of 15 | Cannot run all rows | Rows 2, 3, 4, 7 need tmux |
| desk-supervision/13 | 9 of 11 | Cannot run all rows | Rows 5, 6 need the operator roster file |
| desk-supervision/37 | 10 of 12 | Cannot run all rows | Row 1 ran out of time: over 10 minutes on 2 CPUs; row 11 needs the diff that delivered the brief |
| desk-tools/28 | 7 of 7 | Passes |  |
| desk-tools/33 | 4 of 5 | Cannot run all rows | Row 4 needs the operator roster file |
| desk-tools/36 | 2 of 4 | Cannot run all rows | Row 3 needs network and `gh`; row 4 needs the operator roster file |
| desk-tools/38 | 3 of 3 | Passes |  |
| desk-tools/68 | 4 of 5 | Cannot run all rows | Row 5 needs the diff that delivered the brief |
| desktools-v2/60 | 5 of 5 | Passes |  |
| desktools-v2/72 | 5 of 7 | Fails | Row 3 fails: guards in `deskkit` refuse some of fleet's own files; row 7 needs the operator roster file |
| desktools-v2/74 | 8 of 10 | Cannot run all rows | Row 6 ran out of time: over 10 minutes on 2 CPUs; row 10 needs the operator roster file |
| forge-gitlab/13 | 8 of 8 | Passes, a person reads it |  |
| forge-neutral/49 | 3 of 4 | Cannot run all rows | Row 4 needs the diff that delivered the brief |
| graph-execution/07 | 8 of 9 | Cannot run all rows | Row 9 needs the operator roster file |
| harness-portability/09 | 3 of 5 | Cannot run all rows | Rows 3, 4 are prose, not a command |
| harness-portability/10 | 3 of 4 | Cannot run all rows | Row 3 is prose, not a command |
| intake-class-routing/03 | 4 of 4 | Passes |  |
| intake-class-routing/04 | 5 of 5 | Passes |  |
| intake-class-routing/05 | 6 of 7 | Fails | Row 5 is wrong: it runs a bash script with `sh` |
| iso-9001/06 | 9 of 10 | Cannot run all rows | Row 10 needs the operator roster file |
| measured-status/02 | 5 of 5 | Passes |  |
| statusgen/18 | 9 of 9 | Passes |  |
| statusgen/26 | 4 of 4 | Passes |  |
| windows-port/15 | 7 of 10 | Fails | Row 1 needs jq 1.7 (both images pin 1.6); row 8 needs network and forge access; row 9 fails: 2 routing claims hold and 1 is unchecked; it wants 3 |

## Not run

- 32 briefs that a model may verify, without a hold: apps-installer/02, derived-board/03, derived-board/10, desk-supervision/08, desk-supervision/24, desk-supervision/36, desk-tools/07, desk-tools/19, desk-tools/21, desk-tools/26, desk-tools/27, desk-tools/56, desk-tools/57, desk-tools/59, desktools-v2/13, desktools-v2/19, desktools-v2/20, desktools-v2/21, desktools-v2/22, desktools-v2/23, desktools-v2/44, desktools-v2/45, desktools-v2/47, forge-neutral/15, forge-neutral/16, forge-neutral/33, graph-execution/03, graph-execution/34, harness-portability/04, harness-portability/15, harness-portability/17, measured-status/01.
- 82 briefs that need a person or are on hold.

## How it was run

Both tools ran on commit `ad0abd2a9` in one image: the Go worker image plus the tools `images/verify-runner` pins, except tmux.
Each brief ran as user 65532 without network or capabilities, on a read-only root, with 2 CPUs. `verifyrun` ran in its default lane
with `--dry-run`, and needed the container's seccomp and AppArmor filters off to make its namespace. The machine was shared, so time
limits hit sooner than on a free one.

Made up for this test:

- The controller is a stand-in that hands out the checks and stores the results. The worker is the real `fleet worker`.
- `origin/main` is the tested commit itself, and the `origin` address is never contacted.

Twenty briefs ran on a fleet build from before the rule that `no tests to run` is no pass. None of their recorded output has that text.
Expired limits, wrong rows and missing tools were not worked around, and no check was loosened.

To repeat it, see the top of `fleet/tools/agree/agree.py`, at a commit from before the change: its `old` step reads what `verifyrun` printed
then. A finished brief is skipped, so the rest can be added to this result.
