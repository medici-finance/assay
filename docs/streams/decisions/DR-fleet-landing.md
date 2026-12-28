---
id: DR-fleet-landing
date: "2026-12-28"
title: "In this repository the agent fleet may land low-risk changes by itself, and any other once a person has approved that exact commit"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/9749#issuecomment-8161788220"
alternatives:
  - "The fleet only opens pull requests, and a person merges each one on the forge. Ruled out: the forge merges a commit that no check has seen, because main may have moved since; the fleet lands the exact commit it checked."
  - "A person approves every landing for good. Ruled out: low-risk work would wait for a person although nothing in it needs one."
accepted:
  - "A low-risk change with a deceptive but reacting check can land if the reviewer misses it. It is undone with a revert."
  - "The Landing account can push to main: it is on the ruleset's bypass list, or a Maintainer on GitLab. Whoever holds its key can too, so the key stays with the controller and no worker gets it."
  - "The approval is given on the fleet's board, not on the forge. The forge shows the approval of the reviewing account, and the fleet's database who approved."
---

The driver approved this named record on 2026-12-28, for the text of
[the proposal](../../proposals/fleet-landing.md) as it stood at `52a81873d`:

https://github.com/medici-finance/assay/issues/9749#issuecomment-8161788220

An earlier comment of the same day names this record too, but was made on a text that ruled automatic landing out. It is not the ruling.

**What it decides.** The agent fleet that is installed for this repository may land a change once a person has approved that exact
commit on its board, and a low-risk change without a person. A change is low-risk only if all of this holds, and what is not known
counts as "no":

1. The brief has `gate: model`, all four risk answers are "no", and none of the files that it names is on a risk path.
2. The change stays inside the files that the brief names. It touches no protected path and no risk path.
3. The checks noticed when the changed code was made to give wrong results.
4. The reviewing account, which is not the one that lands, approved exactly that commit.
5. All checks passed on the commit that lands.

**What it does not decide.** It switches nothing on: the fleet starts with `merge_mode=approve`, and a person changes that on the
board and can take it back there. It says nothing for other repositories, where whoever runs the fleet is asked. A brief with
`gate: human` keeps its own acceptance.
