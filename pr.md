Merge this before #9760 and #9765, and not together with them in one pull request.

## What this changes

Eleven checks of two finished briefs are withdrawn. They test the commands `deskclaim` and `desktick`, which #9765 and #9760 delete. The owner decided on 27 December 2026 that their passes on record count as proof of the delivery and that they are no longer run. Both briefs stay finished, and no other check changes.

- **desk-tools/10:** checks 2, 3, 4, 5, 6, 7, 9 and 10. All eight passed on 16 September 2026. Without the command seven of them could never pass again; check 10 would go on passing with half of its subject gone.
- **windows-port/11:** checks 1, 6 and 8. All three passed on 30 September 2026. Without the command they could never pass again.

Each brief now has a section "Withdrawn checks". It says what each check asked, why it goes and who decided it.

**What still watches the rest**

- CI runs all tests of `tools/desk` for every pull request. That covers what checks 9 and 1 tested beside the two commands: `deskkit`, `loopengine`, `deskmonitor` and `scanloop`. Check 9 of desk-tools/08 runs all these tests too.
- The format of the Go files is tested by `TestGofmtClean`, the grammar of the tick line by `TestRegexpEqualsScript`. Both run in CI.
- Check 5 of windows-port/00 builds every command of `tools/desk` for Windows, and so does each release.

**What nothing watches any more** is what the two commands themselves did. After #9765 one part of `deskkit` is also left without a user or a test: `AcquireDetailed` reports whether a claim was taken over, from whom and how old it was, and only `deskclaim` read that.

## Who approves

A second agent, that made neither the change nor the work. Each comment holds the line below and nothing else, except the `On-behalf-of:` line that an app adds. `statusgen-lint` stays red until both are there. A comment doesn't start it, so somebody runs it again after the second one.

| Brief | Checks | Comment on | Line |
|---|---|---|---|
| desk-tools/10 | 2, 3, 4, 5, 6, 7, 9, 10 | #407 | `approve desk-tools/10 check-change 17de1f9a4016c0d5ab95d415518dee2dd4991c32` |
| windows-port/11 | 1, 6, 8 | #1640 | `approve windows-port/11 check-change 0af56ac8e877efef5f7d52a41a2a8b24d862c41d` |

The first line is for the three checks that are left in desk-tools/10, the second for the nine that are left in windows-port/11. An older approval of windows-port/11 on #1640 doesn't count for this.

## Claims and how you verified them

- Claim: Each withdrawn check has a pass on record.
  How you verified it: Read the notes and runs in the records of both briefs. Check 6 of windows-port/11 passed in an earlier form; the verifier wrote down then that both programs had printed the same 183 bytes.
- Claim: With the two comments the lint passes.
  How you verified it: Ran `statusgen --lint` of v1.0.109 on a copy of the branch, with the records and with a `main` that has the changes of `mend-check-commands` and their records, against a saved copy of the forge with made-up comments: 2 problems without them, none with them.
- Claim: Nothing else on the board moves.
  How you verified it: Compared `statusgen export` before and after: only the lists of checks of the two briefs differ. Both stay done, and windows-port/14, which depends on windows-port/11, stays the same.
- Claim: #9760 and #9765 still merge cleanly.
  How you verified it: Merged both into a copy of the branch, at 1bce220e4 and dc8b99674, without a conflict. In either order the lint finds no new problem for the two briefs. Checks 7, 10 and 11 of windows-port/11 pass there.
- Not run: the other checks that are left. Their commands and conditions are unchanged.

## Automated assistance

Yes. An agent in a session of the owner wrote the change and this text, and pushed the first commit. The worker app merged `main`, added the records and opened this pull request. The output was checked against CONTRIBUTING's "What must not appear" list.

## Linked issue

No issue asks for this change. The one below is the closest: it is about checks that can't pass, too. This fixes none of the briefs it names, so it stays open.

Issue: #9063
