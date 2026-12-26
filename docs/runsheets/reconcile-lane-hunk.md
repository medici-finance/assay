# Human runsheet — the board reconcile lands on main itself

The scheduled board reconcile no longer opens a `chore(board): reconcile` pull request. The scheduled
job commits what landed and pushes it to main itself, the way STATUS.md is regenerated. That was
ruled for desk-tools/36 (issue 2688, ratified 2026-10-12: mechanism B, one writer in CI).

**The statusgen switch carries this change.** It is built into `ci/staged-workflows/assay-statusgen.yml`
together with the new statusgen commands, so the workflow file is replaced once and not twice. The
separate diff this runsheet used to carry was made for the old commands and is gone; do not apply a
saved copy of it. Until the switch is merged, the job keeps opening `chore(board): reconcile` pull
requests under the standing rules.

## What the job does

It runs in full at minute 17 of every hour. At minutes 2, 32 and 47 a small job first asks with one
request whether a sign-off card was closed, and nothing more happens when none was.

1. It clones main into a directory of its own, builds statusgen and deskread from it, and records
   what landed and which briefs a person signed off: new record files under
   `docs/streams/<stream>/records/<NN>/`, and the generated `docs/streams/<stream>/README.md` tables.
   Any other changed path ends the job, and a record that was there already is never changed.
2. It makes one commit, whose parent is the main it fetched, and runs the full lint over that commit
   against that main.
3. Only then is the board-writer App's token minted, for the one step that pushes. The push is a
   fast-forward and never forced. If main moved in between, the push is refused, the job is red, and
   the next run starts from the new main.

**Your sign-off.** Close the card. `verify-gate-close` judges the close and answers on the card, within
a few minutes: it counts, or the card is open again with the reason. It writes nothing on main, because
anybody who may close an issue can start it. The job above records the sign-off at its next tick, so
the board shows it within about a quarter of an hour, or a little later when GitHub starts the
scheduled runs late.

Briefs that are held are listed with the reason in the job's log and in the commit message, and
nothing is written for them. If a whole kind of read from the forge fails, the job writes nothing and
is red. It says how many requests its reads took. The commit carries no `[skip-status-regen]` marker,
so STATUS.md follows.

`statusgen/wiring/reconcilejob_test.go` runs the job's own texts against a local repository, together
with a list of edits that each must turn a test red. `statusgen/wiring/boardjob_test.go` runs every
job of the board workflows from start to end with the real statusgen, against a forge that answers,
refuses or has used up its limit.

## What only a maintainer can do

Do these when the switch is merged, in this order. No bot may do them.

1. **App.** The board-writer App needs `Contents: write` (push to main) and `Issues: write` (open the
   sign-off cards). `Pull requests: write` is no longer used once the switch is in.
2. **Repository variables** (Settings, Secrets and variables, Actions, Variables).
   `ASSAY_TRUSTED_BOT_SLUGS` must hold an entry `board-writer=<slug>:<account id>` beside the other
   Apps, and `ASSAY_BLESS_LOGIN` the person who signs off, as `<login>:<account id>`. A close counts
   only on a card that this App opened, so a card that the workflow's own token opened earlier does
   not; the job opens a new one for a brief that still needs a yes.
   An entry that cannot be read makes the whole roster void, and then the jobs are red.
   `ASSAY_STRONG_MODELS` lists the models that may verify a risky brief, by exact name, with commas
   between them. While it is empty no model counts as strong, and every risky brief waits for you.
3. **Files.** Copy `assay-statusgen.yml`, `verify-gate-open.yml`, `verify-gate-close.yml` and
   `forge-surface-control.yml` from `ci/staged-workflows/` over their namesakes in
   `.github/workflows/`, in the switch itself, with a maintainer's credential, and set the four entries in `ci/staged-workflows/declared-changes.json`
   to `identical`. Put this commit on the branch of the switch before you merge it: the old jobs cannot
   work with the new statusgen, so between a merge and a later copy they would all be red. Remove
   `.github/scripts/verify-gate-close-floor.test.sh` in the same commit. It copies a step that the
   old close job had, its test data are gone, and nothing runs it.
4. **The check on the switch itself.** `corroborate` builds statusgen from the base commit, which
   still has the old one, so it fails on this one pull request. That is expected, and only there.
5. **Required check, after the switch is on main** and one later pull request has shown it:
   Settings, Rules, Rulesets, `protect-main`, Require status checks to pass, add `statusgen-lint`
   with GitHub Actions as its source. The job has no filter on paths and runs on every pull request,
   so nothing waits for a check that never comes. Leave the bypass list as it is: the board-writer App
   alone, because it pushes to main without a pull request.

## If it goes wrong

Set the workflow to disabled (Actions, statusgen-board, Disable workflow). Nothing else depends on
this workflow: records and tables catch up on the next run after it is enabled again.
`deskreconcile` still does the same by hand, through a pull request.
