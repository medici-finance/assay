# What may be merged without you?

One question for the operator, asked when Assay is installed. The answer can be changed at any time.

| Answer | What it means | Value |
|---|---|---|
| **Nothing** | You merge everything yourself. This is also what counts when nobody answered, or when the answer can't be read. | `none`, or not set |
| **Records and version pins** | Reviewed [records of checks](#what-a-record-of-a-check-is), and version updates that a rebuild from the signed release confirms, are merged by themselves. | `evidence,versions` |
| **Also low-risk changes** | The same, and also changes that meet every point [below](#what-low-risk-means). | `evidence,versions,low-risk` |

**In a new installation nothing merges by itself yet, whatever you answer.** Nothing that follows the answer is
set up there ([below](#who-follows-the-answer)). You can answer in advance.

Everything else waits for you, whatever you answer. You can also allow only one kind, for example
`evidence`. A word that is not in this table allows nothing, not even what stands next to it.

An agent may ask the question and prepare the command. You run it yourself.

## Where the answer is

In one place: the repository variable `AUTOMERGE_CATEGORIES` on GitHub. Each repository has its own.
One that is set for the whole organisation does not count.

| | Command |
|---|---|
| See the answer, and since when it holds | `gh api repos/OWNER/REPO/actions/variables/AUTOMERGE_CATEGORIES --jq '.value, .updated_at'` (404 means that it is not set, so nothing) |
| Set or change it | `gh variable set AUTOMERGE_CATEGORIES -R OWNER/REPO --body evidence,versions` |
| Stop everything | `gh variable set AUTOMERGE_CATEGORIES -R OWNER/REPO --body none` |

**From when a change counts.** The answer is read again right before each merge. So a change also
counts for what is already waiting, and a stricter answer stops every merge that has not been sent yet.

**Who can change it.** Everybody with write access to the repository, and an App with the right to write
Variables. Assay's Apps never ask for that right; don't give it to one. In an agent's session `writeguard`
refuses the usual commands that change it. That guard reads the text of a command, so it stops mistakes;
the access rights are what really limits it. Don't let agents work under a person's account.

**Who changed it.** GitHub notes the person and the time as `repo.update_actions_variable` (also `create`
and `remove`): in the organisation's audit log, which its owners can read, and in the security log of the
person who did it. For a repository that belongs to a person there is only the second. The note does not hold
the value. Each round of the merging workflow prints the variable as that run got it, and the answer that a merge
followed. The older ones can be read there for as long as GitHub keeps the logs.

**An answer with `versions` in it is your decision** that an App may merge version pins without a person.
No other approval of that is asked for. GitHub doesn't keep the value, so note it with your other decisions.

## What a record of a check is

A **new** file that statusgen wrote for one run of a brief's checks:
`docs/streams/<stream>/records/<NN>/<time>-run-<digest>.json`. The lane merges a pull request of the
verifier's App only if it adds such files and does nothing else.

Everything else under `docs/streams/` waits for you, also when the verifier's App changes it: briefs with
their checks and frontmatter, rulings, registers, READMEs, and the records of approvals, deliveries and
changes of state. So does a change to a record that exists, a link, and a submodule. In a stream without a
`records/` directory the results stand in the brief itself, so there you merge them.

## What "low-risk" means

This is the only definition. A tool may merge a change as low-risk only when it checks every point. A change
is low-risk when **all** of this is true, read from the brief as it stands on `main` without the change:

- it delivers a brief with `gate: model`;
- all four risk questions of that brief are answered, and each answer is "no";
- the brief needs no strong model;
- it changes only files that the brief names;
- it changes no brief;
- it touches no [protected path](protected-paths.md);
- another account than the author's approved it, at the last commit of the pull request;
- every check at that commit has finished, and passed.

What can't be determined is not low-risk.

## Who follows the answer

A new installation has none of these. The lane works only in this repository, because it knows only this
project's own Apps; copying its workflow is not enough. Until there is a lane for your own Apps, you merge
everything yourself.

| What merges | Follows the answer |
|---|---|
| The lane for records and version pins ([README](../tools/evidence-automerge/README.md)) | yes, once its staged workflow is live. The older workflow that runs in this repository until then does not follow it: it still asks GitHub to merge every reviewed pull request in which the verifier's App changes only files under `docs/streams/`. Disable that workflow to stop it, and cancel the requests that are already waiting (README, "Activation", step 7) |
| The fleet, the only thing that merges low-risk changes | **not yet**, and it is not part of a release yet. The answer is meant to be its upper limit: its own `merge_mode` can be stricter, never wider. Until it reads the answer, `merge_mode=approve` is what keeps it from merging alone. It does not check every point of "low-risk" yet |
| `deskautolane` and its `ASSAY_AUTOAPPROVE_*` keys | merges nothing in this release |

**Without the fleet the third answer does the same as the second.**

The answer is about merging pull requests. Generated status files, and the records that the verifier's App
commits where `main` allows it, are no merges;
[the control matrix](autonomy-control-matrix.md) lists them with their own switches.

## GitLab

The lane is a GitHub workflow, and nothing in this release merges on GitLab without a person. So the answer
there is "nothing", and there is nothing to set yet. The place for it will be a project CI/CD variable of the
same name (**Settings > CI/CD > Variables**), which members with the Maintainer role can read and change. The
project's audit events note who changed one and when, on Premium and Ultimate.
