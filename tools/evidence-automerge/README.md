# The lane that merges Evidence and version pull requests

`merge_clean.py` merges one reviewed pull request of a named category. The workflow
`evidence-automerge.yml` finds the candidates on `main` and calls it for one at a time.

| Category | Opened by | Content rule | On by default |
|---|---|---|---|
| `evidence` | the verify desk's App | every changed file is under `docs/streams/`, none is a generated single-writer artifact | yes |
| `versions` | the release App, from the branch `release-train/pins` | the head is exactly the commit that a rebuild from the latest signed release gives (`desktrain check`) | no |

Everything else is the same for both. The helper reads the pull request, its files, its
reviews and its checks, compares the content, and then does all of it a second time
right before the write. It holds the merge unless all of these are true:

- open, not a draft, into `main`, from this repository, and GitHub calls it
  APPROVED, CLEAN and MERGEABLE;
- the reviewer App's approval and its security pass both stand at the current head, and
  no blocker or undeclared decision is left;
- every check at the head has finished and none failed. For `versions`, every check that
  `main` requires, or that the workflow names in `REQUIRED_CHECKS`, must be there and
  successful: a missing, skipped or neutral one holds the merge, and so does an empty list;
- it touches nothing under `docs/orders/`, and no order on `main` holds it. This is the
  last read before the write. The workflow builds the reader of the orders as soon as
  `main` has it; without a reader, any order there holds every merge of the lane.

A refusal is a printed reason and exit 0. Anything that could not be read is exit 1, and
nothing is merged. The write names the inspected head and the merge method `merge`, so
GitHub refuses it when the head has moved. The helper then reads the merge commit back and
fails the job unless its second parent is that head. When another merge reached `main`
first, it starts again from the first read, once.

## Who merges, and why that App cannot skip a rule

`main` has a list of who can push, and a merge counts as a push. The workflow's own token
is not on that list, so GitHub reports every pull request to it as blocked. The merge is
made by the release App instead:

- it is on the list of who can push to `main`;
- it is on **no** ruleset bypass list, so the required approval and the required checks
  bind it as they bind a person on that list who has no bypass;
- its key is in the Environment `release-app`, which admits only `main`, and its token is
  minted only in the merging job, for this repository;
- it never approves. For a pull request that it opened itself the approval therefore
  comes from another identity.

In a repository whose `main` requires no review, GitHub gives no answer about reviews.
The helper takes an empty answer only when the calling workflow sets `NO_REVIEW_RULE` to
`true`. The workflow here must not. Where it is set, nothing but the helper's own reading
of the two reviews stands behind the approval, so requiring a review there is the better way.

The board-writer App has no part in this lane any more. It can bypass the rulesets.

Merges of an App start the push workflows of `main`; those of the workflow's own token
did not.

## Switches

- Everything off: disable the workflow.
- One category: the repository variable `AUTOMERGE_CATEGORIES`, for example `evidence` or
  `evidence,versions`. Unset means `evidence`. `none` turns both off. An unknown word
  fails the round and merges nothing.

## Activation

`ci/staged-workflows/evidence-automerge.yml` is the proposal; the live copy is unchanged
until a maintainer copies it over. Before that, once:

1. Create the Environment `release-app`, allow only the branch `main` to deploy to it, and
   add the secrets `RELEASE_APP_ID` and `RELEASE_APP_PRIVATE_KEY`.
2. Check that the repository variable `ASSAY_BLESS_LOGIN` is set, as `login:id`. Once `main`
   has the reader of the orders, that reader cannot decide without it, and every merge of
   the lane fails.
3. Add the App to "Restrict who can push" of `main`. Add it to no ruleset bypass list.
4. Prove that the protection binds the App. Before the activation, with a token of the
   App and an open pull request N at commit HEAD that nobody approved:

   ```sh
   gh api --method PUT repos/OWNER/REPO/pulls/N/merge -f sha=HEAD -f merge_method=merge
   ```

   GitHub must answer HTTP 405, and the pull request must stay open. After the first
   merges, GitHub's own record must say `pass` for the App, never `bypass`:

   ```sh
   gh api "repos/OWNER/REPO/rulesets/rule-suites?ref=refs/heads/main&time_period=month" \
     --jq '.[] | [.actor_name, .result] | @tsv' | sort | uniq -c
   ```

Until the staged workflow is live, the old one keeps calling this helper with its own
token, and holds. `automerge-refusal.sh` and its suites serve only that old workflow and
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
