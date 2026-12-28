# Proposal: the agent fleet may land what a person approved on its board

**Nothing is decided.** Approving this is the driver's act alone, and no model or worker can do it.

## What it would allow

- One installation of the fleet lands changes in a repository of this project, with `merge_mode=approve`: each landing needs a person's
  approval of that commit.
- It doesn't allow `merge_mode=auto`, on any brief.
- A brief with `gate: human` keeps its own acceptance. This record doesn't stand in for it.

## What it is needed for

[The page of automated paths](../autonomy-control-matrix.md) says that a human merges product code and lists every exception. The
fleet both approves (as the reviewing account) and lands, and no earlier record covers such a program.

A trial on a private copy or on another project isn't a landing here, and doesn't need this record.

## If it is approved

The driver says so in a comment on the fleet's pull request, with the words "approve DR-fleet-landing". The record below then goes to
`docs/streams/decisions/DR-fleet-landing.md` with the link to that comment. The register takes only what is decided, so it is not there yet.

```yaml
id: DR-fleet-landing
date: "2026-12-28"
title: "The agent fleet may land a product change once a person has approved that exact commit on its board"
consequence: major
decided-by: "human:<name>"
ruling: "<the link to the comment>"
alternatives:
  - "The fleet only opens pull requests, and a person merges each one on the forge. Not proposed: the forge merges a commit that no check has seen, because main may have moved since; the fleet lands the exact commit it checked."
  - "The fleet also lands gate:model work without a person (merge_mode=auto). Not proposed now: in independent tests, changes with a check that proves nothing still got through. It needs a decision of its own, with the numbers of real use."
accepted:
  - "The Landing account can push to main: it is on the ruleset's bypass list, or a Maintainer on GitLab. Whoever holds its key can too, so the key stays with the controller and no worker gets it."
  - "The approval is given on the fleet's board, not on the forge. The forge shows the approval of the reviewing account, and the fleet's database who approved."
```
