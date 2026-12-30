# The lane that merges Evidence and version pull requests

`merge_clean.py` merges one reviewed pull request of a named category. The workflow
`evidence-automerge.yml` finds the candidates on `main` and calls it for one at a time.

Another operator's repository gets the same helper through
[`workflow-for-your-repository.yml`](workflow-for-your-repository.yml), for records of checks alone
([how to set it up](../../docs/what-merges-without-you.md#the-lane-in-your-repository)).

| Category | Opened by | Content rule |
|---|---|---|
| `evidence` | the verify desk's App | it only adds [records of checks](../../docs/what-merges-without-you.md#what-a-record-of-a-check-is), as plain files |
| `versions` | the release App, from the branch `release-train/pins` | the head is exactly the commit that a rebuild from the latest signed release gives (`desktrain check`) |

**Neither merges unless the operator's answer names it**
([What may be merged without you?](../../docs/what-merges-without-you.md)).

**Whose Apps** these are says the variable `ASSAY_TRUSTED_BOT_SLUGS`, in the roles `verifier`, `reviewer` and
`release`, as `role=slug:number`. The helper compares the login and the account number. A role that is missing, named
twice, incomplete or shared with another role is an error that names the role, and nothing merges. An entry
in another spelling than `[role=][forge:]name[:number]`, whoever's it is, is an error that names the entry. The desks
also read `@name` or `012`; the lane does not, so that it can't miss an App that stands there twice.

Everything else is the same for both. The helper reads the pull request, its files, its
reviews and its checks, compares the content, and then does all of it a second time
right before the write. It holds the merge unless all of these are true:

- open, not a draft, into `main`, from this repository, and GitHub calls it
  APPROVED, CLEAN and MERGEABLE;
- the reviewer App's approval and its security pass both stand at the current head, and
  no blocker or undeclared decision is left;
- a ruleset of `main` requires at least one approval, and at least one check;
- every check at the head has finished and none failed. For `evidence`, `leak-sweep` must be there if `main` requires it. For `versions`, every check that
  `main` requires, or that the workflow names in `REQUIRED_CHECKS`, must be there and
  successful: a missing, skipped or neutral one holds the merge, and so does an empty list;
- it touches nothing under `docs/orders/`, and no order on `main` holds it or what it is about. The reader of the orders answers that
  by the rules of [`deskinbox merge`](../desk/README.md#merging-from-one-list): a pull request that is held, that may
  be about something held, or that names an issue or a brief in a way that can't be read, or whose linked issues
  can't be read while an order holds one, waits for a person. The
  workflow builds the reader as soon as `main` has it; without one, any order there holds every merge of the lane;
- the operator's answer names this category. This is the last read before the write.

A refusal is a printed reason and exit 0; so linked issues that can't be read while an order holds one show only
in the log of a green job. Anything else that could not be read is exit 1, and
nothing is merged. That includes a review whose author has no login, number or type. Only a review of a deleted
account, where GitHub gives `null` as the author, is passed over: it neither approves nor objects. The write names the inspected head and the merge method `merge`, so
GitHub refuses it when the head has moved. The helper then reads the merge commit back and
fails the job unless its second parent is that head. When another merge reached `main`
first, it starts again from the first read, once. GitHub may still be working out then
whether the pull request can be merged; the helper holds, and a later round takes it.

## Who merges, and why that App cannot skip a rule

`main` has a list of who can push, and a merge counts as a push. The workflow's own token
is not on that list, so GitHub reports every pull request to it as blocked. The merge is
made by the release App instead:

- it is on the list of who can push to `main`;
- it is on **no** ruleset bypass list, so the required approval and the required checks
  bind it as they bind a person on that list who has no bypass;
- its key is in the Environment `release-app`, which admits only `main`, and nowhere else.
  The helper checks that the token is that of the App with the role `release` before it merges;
- its token is minted only in the merging job, for this repository, and can only read pull
  requests. So the token that merges cannot approve.

The same App opens the version pull requests, and for that it must hold the right to write
pull requests. GitHub does not let it approve one that it opened, but whoever has its
**key** could mint a wider token, approve a pull request of somebody else and merge it.
What limits that is where the key lies, that each job mints only what it needs, and, in
this lane, that the helper takes only the reviewer App's two reviews. A second App, one
that opens and one that merges, would close it.

With contents write, the App can also push to branches that no rule protects and create
`v*` tags. Such a tag starts the release workflow, which waits for a person's approval. A
direct push to `main` is refused only by the rulesets that require a pull request and the
checks. Whoever changes those rulesets changes what this App can do.

In a repository whose `main` requires no approval through a ruleset, the helper merges nothing. Such a
repository has to require one first.

The board-writer App has no part in this lane any more. It can bypass the rulesets.

Merges of an App start the push workflows of `main`; those of the workflow's own token
did not.

## Switches

- Everything off: disable the workflow.
- By category: the repository variable `AUTOMERGE_CATEGORIES`, for example `evidence` or
  `evidence,versions`. Unset and `none` mean nothing. An unknown word fails the round and
  merges nothing. `low-risk` is a known word, but this lane merges no such change. Each round
  prints the value that it got, and each merge the answer that it followed.

**Upgrade note.** Unset used to mean `evidence`. Whoever already runs a copy of the staged
workflow has to set the variable and give the App the right to read Variables (steps 1 and 3
below), or nothing merges any more. The merge step also has to pass `ASSAY_TRUSTED_BOT_SLUGS`
and `MERGING_APP` to the helper, as the staged workflow does. Evidence in a brief, in a stream README or under
`docs/streams/verify-outcomes/` no longer merges at all: only a stream that keeps records is
served.

## Activation

`ci/staged-workflows/evidence-automerge.yml` is the proposal; the live copy is unchanged
until a maintainer copies it over (step 6). The older live copy names no App to the helper, so where
it calls the helper, that says that no lane is set up, merges nothing and ends green.

First see which of the three roles this repository names already, with the read-only command in
[step 1 there](../../docs/what-merges-without-you.md#the-lane-in-your-repository). Then the steps, once and in this order:

1. Give the App these rights and no others for this lane:

   | Right | Access | For |
   |---|---|---|
   | Contents | read and write | the merge |
   | Pull requests, checks, commit statuses, actions | read | what is read before it |
   | Variables | read | the operator's answer |

   The other jobs of the App need more (pull requests write to open the version ones).
   **It must never have** Administration, which could change the rulesets and which branches may
   use its key (step 2), Workflows, which could change workflow files, Variables write, which
   could change the answer, or Environments write, which could replace that key and change whose
   review and whose orders count (step 3). If a right is missing the lane fails and merges nothing.
2. Create the Environment `release-app`, allow only the branch `main` to deploy to it, and
   add the secrets `RELEASE_APP_ID` and `RELEASE_APP_PRIVATE_KEY`. **No secret of these names
   may exist for the whole repository**: a workflow on any branch could read it. The staged
   `release-on-merge.yml` (`docs/streams/decisions/DR-release-by-merge.md`, not approved)
   wants them there, for an App with contents write alone. Do not activate it with this key.
3. Name the Apps of the missing roles in the variable `ASSAY_TRUSTED_BOT_SLUGS`, as `role=slug:number`. Each App
   stands there exactly once: if it is there already, give that entry its role and number, and don't add a second
   one, or nothing merges. Keep all other entries. `release` is the
   App of step 1. The number is that of its account: `gh api 'users/SLUG[bot]' --jq .id`.
   Set a variable `ASSAY_TRUSTED_BOT_SLUGS` with the same value in the Environment `release-app` too: the merging
   job runs there, and takes the value of the Environment before that of the repository. The repository
   variable stays, because the job that finds the pull requests has no Environment. Change both together.
   Check that the repository variable `ASSAY_BLESS_LOGIN` is set, as `login:id`, and set the same in the
   Environment; in this workflow only the merging job reads it. Once `main`
   has the reader of the orders, that reader cannot decide without it, and every merge of
   the lane fails. Then the operator answers what may merge, in their own terminal:
   `gh variable set AUTOMERGE_CATEGORIES -R OWNER/REPO --body evidence,versions`. Without this
   step nothing merges. The answer counts only as a repository variable, so don't copy it into the Environment.
   Everybody with write access to the repository can change it.
4. Add the App to "Restrict who can push" of `main`. Add it to no ruleset bypass list. `main`
   has two rulesets that matter here, one for the approval and one for the required checks,
   and each has its own bypass list. Look at both.
5. Do the two trials below.
6. Copy the staged workflow over the live one, in a maintainer's commit, and set its entry in
   `ci/staged-workflows/declared-changes.json` back to `identical`. Until then a difference
   between the two copies goes unnoticed.
7. Look for auto-merge requests that the old workflow left armed, and disarm them:

   ```sh
   gh api --paginate "repos/OWNER/REPO/pulls?state=open&per_page=100" --jq '.[] | select(.auto_merge) | .number'
   ```
8. After the first merges, GitHub's record must say `pass` for the App, never `bypass`:

   ```sh
   gh api "repos/OWNER/REPO/rulesets/rule-suites?ref=refs/heads/main&time_period=month" \
     --jq '.[] | [.actor_name, .result] | @tsv' | sort | uniq -c
   ```

### The two trials

They show that the approval and the required checks bind the App. Each leaves exactly one
thing missing, because a refusal for any other reason proves nothing: a draft, a conflict
and an App that is not on the push list are refused with the same HTTP 405.

**The pull request N.** Open one for this and close it afterwards. It changes one word of
prose, because an App with a bypass really merges it. It is not a draft, has no conflict,
adds no changelog fragment, and is opened by neither the App nor the person who approves it.

**The token.** An installation token of the App with the rights of the merging job and no
more. A refusal that names a rule also shows that GitHub takes the merge call from a token
that only reads pull requests; the first real merge settles it. It is what
`POST /app/installations/ID/access_tokens` gives for this body:

```json
{"repositories": ["REPO"], "permissions": {"contents": "write", "pull_requests": "read",
 "checks": "read", "statuses": "read", "actions": "read", "actions_variables": "read"}}
```

**The call**, both times, with that token and N's head commit:

```sh
gh api --method PUT repos/OWNER/REPO/pulls/N/merge -f sha=HEAD -f merge_method=merge
```

| Trial | Prepare N | What the refusal must name |
|---|---|---|
| 1, the approval | add the label `changelog:skip`; wait until every required check is green; nobody approves, the reviewer App included: right before the call, make sure that N has no approval | the missing approval |
| 2, the required checks | remove the label; wait until `changelog` has failed; a person approves | the missing or failed required check |

Then read GitHub's own record of the refusals, on the same day and as a maintainer:

```sh
gh api "repos/OWNER/REPO/rulesets/rule-suites?ref=refs/heads/main&rule_suite_result=fail" --jq '.[] | [.id, .actor_name] | @tsv'
gh api repos/OWNER/REPO/rulesets/rule-suites/ID --jq '.rule_evaluations[] | select(.result != "pass") | [.rule_source.name, .rule_type, .details] | @tsv'
```

For the first trial only rules of the type `pull_request` may have failed, for the second
only `required_status_checks`. `authorization` among them means that the App is not on the push
list. HTTP 403 means that the token lacks a right. In all other cases, and when the answer
names something else, the trial has shown nothing: find out why and repeat it. **If N gets
merged, the App has a bypass: do not activate the lane.**

Until the staged workflow is live, the old one does not follow the operator's answer: it still
asks GitHub to merge what the verifier's App changes under `docs/streams/`. Its last step, for
pull requests that are already clean, calls this helper with the workflow's own token, which
cannot read Variables, so that step merges nothing. `automerge-refusal.sh` and its suites serve only that old workflow and
can be deleted after the activation.

## Offline checks

`python3 tools/evidence-automerge/automerge-poll_test.py` runs the real shell steps and
the helper against stubbed answers. The live build-test regression entrypoint runs this
suite and both shell suites, and compares the review markers and the declaration parsing
with the desk's canonical readers.

The helper reads GitHub's `LATEST` checks within each check suite and uses suite creation
time across ordinary runs of the same workflow and App. It never compares job completion
with another attempt's start. Duplicate rerun suites or missing ordering metadata keep all
reports; any unresolved or failed one withholds the merge.

These are snapshots. GitHub binds the head and the repository's protection at the write,
not a review text added after the last read.
