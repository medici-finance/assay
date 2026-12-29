# What may be merged without you?

One question for the operator, asked when Assay is installed. The answer can be changed at any time.

| Answer | What it means | Value |
|---|---|---|
| **Nothing** | You merge everything yourself. This is also what counts when nobody answered, or when the answer can't be read. | `none`, or not set |
| **Records and version pins** | Reviewed [records of checks](#what-a-record-of-a-check-is), and version updates that a rebuild from the signed release confirms, are merged by themselves. | `evidence,versions` |
| **Also low-risk changes** | The same, and also changes that meet every point [below](#what-low-risk-means). | `evidence,versions,low-risk` |

**In a new installation nothing merges by itself, whatever you answer,** until you set up
[the lane in your repository](#the-lane-in-your-repository). You can answer in advance.

Everything else waits for you, whatever you answer. You can also allow only one kind, for example
`evidence`. A word that is not in this table allows nothing, not even what stands next to it.

An agent may ask the question and prepare the command. You run it yourself.

## Where the answer is

In one place: the repository variable `AUTOMERGE_CATEGORIES` on GitHub. Each repository has its own.
One that is set for the whole organisation or in an Environment does not count.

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

A new installation has none of these. You can set up the first one [for your own
Apps](#the-lane-in-your-repository). Until then you merge everything yourself.

| What merges | Follows the answer |
|---|---|
| The lane for records and version pins ([README](../tools/evidence-automerge/README.md)) | yes, once its staged workflow is live. The older workflow that runs in this repository until then does not follow it: it still asks GitHub to merge every reviewed pull request in which the verifier's App changes only files under `docs/streams/`. Disable that workflow to stop it, and cancel the requests that are already waiting (README, "Activation", step 7) |
| The fleet, the only thing that merges low-risk changes | **not yet**, and it is not part of a release yet. The answer is meant to be its upper limit: its own `merge_mode` can be stricter, never wider. Until it reads the answer, `merge_mode=approve` is what keeps it from merging alone. It does not check every point of "low-risk" yet |
| `deskautolane` and its `ASSAY_AUTOAPPROVE_*` keys | merges nothing in this release |

**Without the fleet the third answer does the same as the second.**

The answer is about merging pull requests. Generated status files, and the records that the verifier's App
commits where `main` allows it, are no merges;
[the control matrix](autonomy-control-matrix.md) lists them with their own switches.

## The lane in your repository

It merges records of checks, on GitHub. Version pins stay with this project, so there the answer `versions` does nothing.
It needs three Apps, each of them another one:

| Role | What the App does |
|---|---|
| `verifier` | opens the pull requests with the records |
| `reviewer` | gives the approval and the security pass |
| `release` | merges, and does nothing else in this lane |

One App in two roles, also in a role that is not in this table, stops the lane: whoever writes or merges a change must
not be the one who reviewed it. An agent can prepare step 4 as a draft pull request. The other steps are yours.

1. See which roles your repository names already. This only reads:

   ```sh
   gh api repos/OWNER/REPO/actions/variables/ASSAY_TRUSTED_BOT_SLUGS --jq '.value as $v | ("verifier", "reviewer", "release") as $r | $r + (if any($v | splits("[,;\\s]+"); ascii_downcase | startswith($r + "=")) then ": there" else ": MISSING" end)'
   ```

   If the answer is 404, the repository itself has no such variable. One of the organisation counts too. Its
   owners read it with `orgs/OWNER/actions/variables/ASSAY_TRUSTED_BOT_SLUGS` in place of the path above.
2. Create the App that merges. It gets Contents read and write; Pull requests, Checks, Commit statuses,
   Actions and Variables read; nothing more. Install it on this repository only. Put it on no bypass list of a
   ruleset. If `main` limits who can push, add it there. Create the Environment `release-app`, let only the
   branch `main` deploy to it, and put the secrets `RELEASE_APP_ID` and `RELEASE_APP_PRIVATE_KEY` there and nowhere else.
3. Complete the variable `ASSAY_TRUSTED_BOT_SLUGS`: name the App of each missing role as `role=slug:number`,
   with commas between the entries. Each App stands there exactly once: if it is there already, give that entry
   its role and number, and don't add a second one, or nothing merges. Keep all other entries. An entry in another
   spelling, `@slug` for example, stops the lane too. The number is that of the App's account, not the App ID:
   `gh api 'users/SLUG[bot]' --jq .id`. Whoever can write this variable decides whose approval counts, so
   it needs the same care as the answer, and `writeguard` refuses the usual commands for it too. Everything that
   reads the variable treats an App in it as one of yours.
   Set a variable of the same name and value in the Environment `release-app` too:
   `gh variable set ASSAY_TRUSTED_BOT_SLUGS -R OWNER/REPO --env release-app --body VALUE`. The job that merges runs
   there and takes that one first; everybody with write access to the repository can change the repository's own.
   Keep that one as well, because the job that finds the pull requests has no Environment. Change both together.
4. Copy [`workflow-for-your-repository.yml`](../tools/evidence-automerge/workflow-for-your-repository.yml)
   to `.github/workflows/evidence-automerge.yml`. Set `HELPER` in it to the commit of the Assay release that you use:
   `gh api repos/medici-finance/assay/releases/tags/vX.Y.Z --jq '"published \(.published_at), draft \(.draft), prerelease \(.prerelease)"' && gh api repos/medici-finance/assay/commits/refs/tags/vX.Y.Z --jq .sha`.
   It prints first what GitHub says about the release, then the commit. If it fails, or says `true` for draft or
   prerelease, use another release. The release has to contain this workflow file.
   Compare `HELPER` with what this command prints before you merge the pull request. The workflow can't know which
   release you chose. It only stops when the commit has no version tag with a published release, or when that can't
   be read. A draft or a prerelease doesn't count.
5. A ruleset of `main` has to require at least one approval and at least one check. Without either
   the lane merges nothing. Older branch protection rules without a ruleset don't count. A required check
   that is named `leak-sweep` has to be a commit status, not a job, or the lane holds everything.
6. Give the answer, `evidence`.

**When something is missing,** the job fails, names what is missing (for example the role), and merges nothing.

**To update it,** set `HELPER` to the commit of a newer release, in a pull request that you merge. Compare it
with what the command of step 4 prints before you do. Nothing updates it by itself, because that code gets the token that merges. Look at what changed first:
`https://github.com/medici-finance/assay/compare/OLD...NEW`, under `tools/evidence-automerge/`. If the workflow file
changed too, copy it again.

**To stop it,** answer `none`, or disable the workflow.

If a file other than a README lies in `docs/orders/` on `main`, the lane merges nothing: it has no reader for
orders in your repository.

## GitLab

The lane is a GitHub workflow, and nothing in this release merges on GitLab without a person. So the answer
there is "nothing", and there is nothing to set yet. The place for it will be a project CI/CD variable of the
same name (**Settings > CI/CD > Variables**), which members with the Maintainer role can read and change. The
project's audit events note who changed one and when, on Premium and Ultimate.
