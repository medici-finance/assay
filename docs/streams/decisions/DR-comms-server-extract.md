---
id: DR-comms-server-extract
date: "2026-12-15"
title: "Approve the bounded extraction of the comms server over the existing file backend, with C1(a), C2(a) and C3"
consequence: major
decided-by: "human:ian"
alternatives:
  - "Narrow or revise: take C1(b) and/or C2(b), or drop the Poll/Ack authorizer to a follow-up, and resubmit the report. This was the second option the decision issue offered. The driver chose option 1 instead."
  - "C1(b): bind the outbound prose gate to the A2A listener as well. Peer messages that are accepted today would start being held. The driver chose C1(a)."
  - "C2(b): keep Poll and Ack without server-side caller authorization outside local-only mode. The driver chose C2(a)."
  - "Leave admission and the queue inside tools/desk. A second service host cannot reuse package-main gateway logic, which is the status quo the brief exists to retire (brief comms-core/02 `why:`)."
accepted:
  - "The public `comms/server` package owns admission and the Send, Poll and Ack use cases behind required ports. A missing port fails construction and is never treated as allow (C3)."
  - "The public `comms/backend/file` package holds the existing queue records unchanged: paths, JSON, file modes and atomic writes. It claims no broker-grade durability. The deskfile quarantine filer stays in tools/desk."
  - "Both gateway listeners call one service. The local socket binds the outbound prose gate; the A2A listener delivers, and the drain screens peer content as before (C1(a))."
  - "A gateway refuses to poll or acknowledge another cell's mailbox in every mode, a new refusal outside local-only mode. It is returned to the caller and not journalled, so the closed refusal vocabulary is unchanged (C2(a))."
  - "Role isolation within a cell stays a documented client-side limit: one signing key per cell lets the service bind a caller's cell but not its role."
---

**Ruling recorded (2026-12-15): option 1, with C1(a), C2(a) and C3.** The driver ruled on the
decision issue for brief comms-core/02,
[#6567](https://github.com/medici-finance/assay/issues/6567), from the driver's own login. The
ruling comment, posted 2026-12-15T21:26:32Z, is:

https://github.com/medici-finance/assay/issues/6567#issuecomment-7750371945

It reads: `comms-core/02: approve the bounded extraction per issuecomment-7721920321 with
C1(a), C2(a) and C3 as stated. This authorizes the implementation draft PR only; review,
verification, merge, status and release stay gated.` Its last line is
`Ruling-Subject: assay:assay:comms-core:b-02@1 card=none`. It restates an earlier comment on the
same issue that carried no `Ruling-Subject:` line. The record's `date:` is that comment's
posting date (UTC). The comment had not been edited when this record was written.

This record copies that ruling into the register for the lifecycle's design-approval gate
(`spec/lifecycle-v1.md` §4.4). It makes no new decision. The human act is the driver's comment
on #6567.

**What the approval rests on.** The compatibility and authority report in
[issuecomment-7721920321](https://github.com/medici-finance/assay/issues/6567#issuecomment-7721920321).
This record cites that report and does not restate it. The report covers changed credential
sources, accepted messages, refusals, persisted records and the public API, and states C1 to C3.

**Why there is no `ruling:` link.** The ruling comment names the brief by its board id. It does
not name this record. The register's corroboration check requires the comment's own text to name
the record's `DR-<slug>` id (`spec/registers-v1.md` §7.5, condition 5), so a link to that comment
would fail as `record-not-named`. The brief's own `ruling:` frontmatter carries the link instead.

**Acceptance of this record is pending a driver act.** With no `ruling:` link, the corroboration
check reads only an APPROVED review, or an explicit approval comment, by the driver's own login on
the pull request that adds this record. None existed when this record was written. If the driver
instead comments on #6567 naming `DR-comms-server-extract`, that comment goes in this record as
the `ruling:` link before merge. Without one of those, the stamp cannot be corroborated, and the
record should not merge.

**This record is not evidence that the work is correct.** That is the job of the brief's Verify
table, run by an independent verifier on merged main.

**The consequence level.** The ruling comment states no level. `consequence: major` is a desk
default, declared in the pull request that adds this record and open to change by the maintainer.
If the extraction is wrong, a host could admit messages the gateway refuses today, or a caller
could reach another cell's mailbox. Either needs rework, but nothing is irreversible: no release,
activation or broker switch rides on this record.
