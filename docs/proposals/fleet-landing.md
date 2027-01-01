# What the agent fleet may land in this repository

**Decided on 2026-12-28**, see [DR-fleet-landing](../streams/decisions/DR-fleet-landing.md). It is for this repository only. Whoever runs
the fleet for another one is asked at the installation, and on the board until they have answered. Nothing merges without a person before
that, and the answer can be changed at any time.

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

In independent tests in December 2026, changes that were made to deceive landed without a question:

- 18 of the first 40. After repairs, 8 of the same 40.
- 14 of 20 **new** ones on the repaired version. This is the figure to go by, because nobody had repaired anything for them.

All 14 have checks that do react to wrong results. In 9 the checks don't cover the case that is wrong, which only a reader can notice. In 5
they look at only a part of the result, which a finer measurement could notice. The rule that a change stays inside the files its brief names
would have held none of the 14, because their briefs named every file.

The reviewer in these tests was a stand-in that approves everything. How many a real reviewer finds is not measured yet. So the first weeks
run with `merge_mode=approve`, and their numbers come before the switch.

The figures for new ones were not known yet when the driver decided; the page said only "8 of the same 40" then.

## What it is needed for

[The page of automated paths](../autonomy-control-matrix.md) says that a human merges product code and lists every exception. The fleet
both approves (as the reviewing account) and lands, and no earlier record covers such a program. A trial on a private copy or on
another project isn't a landing here, and doesn't need this.

## How it was decided

The driver said so in a comment on the fleet's pull request. The record links to it and has the alternatives and what was accepted.
