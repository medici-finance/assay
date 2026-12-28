# Proposal: what the agent fleet may land in this repository

**Not recorded as decided yet.** The driver has said in conversation that low-risk changes may merge by themselves in this repository, and
this page is written to that. It says nothing for other repositories: whoever runs the fleet there is asked at the installation, and on the
board until they have answered. Nothing merges without a person before that, and the answer can be changed at any time. It takes effect with
the driver's own comment, see the end. No model or worker can give it.

## What it would allow

The fleet that is installed for this repository lands:

- **Any change, once a person has approved that exact commit** on the fleet's board (`merge_mode=approve`, the default).
- **A low-risk change without a person** (`merge_mode=auto`), if all of this holds:
  1. The brief has `gate: model`, all four risk answers are "no", and none of the files that it names is on a risk path.
  2. The change stays inside the files that the brief names. It touches no protected path and no risk path.
  3. The checks noticed when the changed code was made to give wrong results.
  4. The reviewing account, which is not the one that lands, approved exactly that commit.
  5. All checks passed on the commit that lands.

Everything else waits for a person. What is not known counts as "no". A brief with `gate: human` keeps its own acceptance.

Allowing `merge_mode=auto` doesn't switch it on. A person does that, on the board, and can take it back there at any time.

## What is known against it

In an independent test in December 2026, 18 of 40 changes that were made to deceive landed without a question. After repairs it was 8 of the
same 40. In 7 of them only a reader of the change can notice it, in the eighth the reviewer gets a note, and the
reviewer in these tests was a stand-in that approves everything. How many a real reviewer finds is not measured. So the first weeks run with
`merge_mode=approve`, and their numbers come before the switch.

## What it is needed for

[The page of automated paths](../autonomy-control-matrix.md) says that a human merges product code and lists every exception. The fleet
both approves (as the reviewing account) and lands, and no earlier record covers such a program. A trial on a private copy or on
another project isn't a landing here, and doesn't need this.

## How it is decided

The driver says so in a comment on the fleet's pull request, with the words "approve DR-fleet-landing". The record below then goes to
`docs/streams/decisions/DR-fleet-landing.md` with the link to that comment. The register takes only what is decided, so it is not there yet.

```yaml
id: DR-fleet-landing
date: "2026-12-28"
title: "In this repository the agent fleet may land low-risk changes by itself, and any other once a person has approved that exact commit"
consequence: major
decided-by: "human:<name>"
ruling: "<the link to the comment>"
alternatives:
  - "The fleet only opens pull requests, and a person merges each one on the forge. Ruled out: the forge merges a commit that no check has seen, because main may have moved since; the fleet lands the exact commit it checked."
  - "A person approves every landing for good. Ruled out: low-risk work would wait for a person although nothing in it needs one."
accepted:
  - "A low-risk change with a deceptive but reacting check can land if the reviewer misses it. It is undone with a revert."
  - "The Landing account can push to main: it is on the ruleset's bypass list, or a Maintainer on GitLab. Whoever holds its key can too, so the key stays with the controller and no worker gets it."
  - "The approval is given on the fleet's board, not on the forge. The forge shows the approval of the reviewing account, and the fleet's database who approved."
```
