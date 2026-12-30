<!-- GENERATED from plugins/assay/references/brief-review.md by deskinstall --harness cursor. Do not edit. -->
# Brief review: what a reader must judge

<!-- assay:harnesslint non-matrix-reference — harness-neutral review questions for the author and reviewer of a brief; it names no harness capability and carries no per-skill degradation cells -->

`statusgen --lint` decides what a program can decide: fields, references, states, and whether a
check has a command and an expectation. The questions below need a reader. Ask them when you write
a brief and again when you review one or its delivery.

An objection names the brief, the check, and what would go wrong. Do not object to style. Do not
raise these points on closed briefs.

## Can each check fail?

The best answer is a run: the check must fail on the base commit and pass on the delivery. Where
nobody has run it, look for these.

- The command succeeds whatever the tree holds: `true`, `echo`, a `test -f` on a file that was
  already there.
- A later part hides the failure: `|| true`, a pipe into `wc`, `head` or `tee` without `pipefail`,
  a `;` after the part that matters.
- `go test -run <name>` passes when no test has that name. The runner reports a run without tests as
  unknown, but a pattern that still matches some other test hides the loss. Name the test exactly.
- `grep -c` prints a count and exits 1 when the count is zero. Say which of the two you expect.
- `grep` with `\|` means "or" in a basic pattern and a literal bar with `-E`. In a `go test -run`
  pattern `\|` is a literal bar too.
- `go run` turns every failing exit code into 1. Build the program first when the code matters.
- The check compares with a moving reference such as `origin/main`. After the merge that reference
  contains the work, so the check no longer compares anything. Name a commit.
- A placeholder such as `<name>` is still in the command.
- The check asks only for exit 0 from a program that reports its result in words. Expect the words.

## Does the check prove this work?

- At least one check exercises what the brief changes, not only the build or the whole suite.
- The expectation follows from the brief's goal. It is not copied from what the code printed.
- A check that a person or a model answers says what to look at and what counts as a pass.
- The command runs where the check says it runs. Tools and flags that exist on one system only
  (`sed -i`, `date -d`, `xargs -r`, `readlink -f`) need a check marked for that system.
- A new guard, gate or validator has a check that breaks it on purpose and sees it refuse.
- A change to a path that users or other programs go through has a check of that whole path.
- A brief that builds on a named function, flag or file has a check that the name still exists.

When a delivery changes a script that a check runs, read the script as part of the check. A script
that got weaker is a check that got weaker.

## Is the risk answered honestly?

Compare the four risk answers with the files the brief names and, in review, with the diff.

- Workflow files, permissions, tokens, release scripts and branch rules change who may do what.
- Files that other repositories or installed copies read reach beyond this one.
- Deleting data, rewriting history and publishing cannot be undone.
- Customer data, personal data and credentials are sensitive, also in fixtures and logs.

If an answer is "no" and a file suggests "yes", ask for one sentence that says why it is "no".

## Is the order written down where the board reads it?

Text such as "after X lands", "blocked on Y" or "needs the ruling on Z" does nothing. If the work
must wait, it belongs in `depends`, `gates` or `blocked-by`. If it need not wait, remove the text.
The same holds for work that moved elsewhere: record it in `homed-in` or withdraw the brief with a
successor.

## Who else is affected?

- A brief that changes something others read lists them in `consumers`, each as changed here, out of
  scope with a reason, or followed up in a named brief.
- "Every other caller is unchanged" is a claim. Search for the callers and list them.
- The follow-up brief exists and mentions the item. A follow-up nobody wrote is not a route.
- The delivery contains the changes that the list marks as made here.

## Do the words hold?

- `why` says what is wrong today and for whom. "Improve X" and a repeat of the title do not.
- Functions, flags and files named in the text exist, or the text says that the brief adds them.
- `domain` fits the work. If the approach is not known yet, the first brief is an experiment with a
  question and an end, not an implementation.
- A brief that carries out a decision does what the decision says. Read the decision, not the
  brief's summary of it.
- "Approved by", "as agreed" and "the owner wants" link to the place where that person said it.
  Without the link, treat the statement as not made.
- Install and upgrade instructions use the published channel, not a branch or a local path.

## Did the fix work?

For a finding that is being closed, ask what has been watched since the fix, for how long, and
whether the problem could have come back unseen. "Merged" is not an answer. If the control has never
fired, say whether that is because nothing happened or because it does not work.
