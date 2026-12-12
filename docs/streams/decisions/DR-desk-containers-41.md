---
id: DR-desk-containers-41
date: "2026-12-03"
title: "A second cell that runs the house mechanics under its own roster and App identities is a new cell kind, `peer`, whose boundary is preventing accidental use of the operator's credentials only, not isolation from a hostile process"
consequence: major  # the transcriber's classification, not part of the ruling
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/5877#issuecomment-7382159805"
alternatives:
  - "A setting on `house`, `CELL_IDENTITY=cell` (brief option 2). Not chosen: the ruling selected option A, the new kind. Under option 2, a cellctl binary older than the change ignores or warns on the key and launches the cell as a plain house cell whose desks inherit the launching shell's identity variables, and the kind table no longer says on its own whose credentials a cell reads."
  - "Hold (brief option 3): keep the hand-written k8s `DESKD=0` recipe and close #5877 for k8s cells only. Not chosen: the ruling selected option A. Under option 3 the second cell still has no cadence or status."
accepted:
  - "The boundary as the brief states it and the ruling accepts it: a `peer` cell prevents accidental use of the operator's credentials only. It is not isolation from a hostile process. The window still runs as the operator's OS user, so a process that bypasses the window's environment (git by absolute path reading the operator's `.netrc`, a direct keychain read) is not stopped. Isolation from a hostile process is desk-containers/40's per-role OS identity, not this brief."
  - "Inside that boundary the desk verbs, writeguard, the model-policy hook and deskd fail closed: a desk verb that cannot prove it is reading the cell's own config home refuses instead of falling back to the operator's."
  - "A cellctl binary older than the change refuses a `peer` cell as an unknown kind, rather than launching it as a house cell under the operator's credentials."
---

This records the design that brief desk-containers/41
(`docs/streams/desk-containers/brief-41-peer-cell-kind-house-mechanics-own-identities.md`)
is to be built to, and the human ruling on its decision issue, #5877. The issue body carries
the decision-gate marker for the brief, and the brief cites this record in `design:`.

## The ruling

The driver (`human:<name>`) ruled on #5877 from their own account, on 2026-12-03, in three
comments. The one `ruling:` links names both the brief and this record:

https://github.com/medici-finance/assay/issues/5877#issuecomment-7382159805

Relayed as given, it reads:

> desk-containers/41 and DR-desk-containers-41: option A, a new kind `peer`, with the stated boundary.

The two earlier comments are kept here as history. The first states the boundary in words.
Relayed as given, it reads:

> Ruling for desk-containers/41: option A, a new kind `peer`. I accept the boundary: it prevents accidental use of the operator credentials only, not isolation from a hostile process.

The second approves this record by name. Relayed as given, it reads:

> DR-desk-containers-41: approved. desk-containers/41 takes option A, a new kind `peer`, with the stated boundary.

The comments label the choice "A". The brief numbers its options, and the comments' text
restates option 1, a new kind `peer`.

## The decision

Option 1 of the brief: a new cell kind, `peer`. `CELL_KIND=peer` runs the house code path,
and its scaffold, check, window environment and kind change are its own. The roster,
`apps.env`, the App keys and the token cache come from the cell's own `home/.config/assay`,
and a desk verb that cannot prove it is reading that directory refuses instead of falling
back to the operator's.

The boundary is the one the brief's `## Human decision` states and the first comment above
accepts in its own words: peer prevents accidental use of the operator's credentials, and
nothing more. It is not isolation from a hostile process.

## Not decided here

- Whether the delivered change meets the brief. That is the review gate and the brief's
  Verify table, run by an independent verifier; this record does not award acceptance, and
  it does not stand in for the `gate: human` acceptance at done.
- Isolation from a hostile process. That stays with desk-containers/40.
- Any loosening of an existing custody control. The brief's ground rules keep them as they
  are.
