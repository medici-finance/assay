---
id: DR-desktools-v2-73
date: "2026-11-16"
title: "deskevidence owns the on-behalf-of principal on Runner cells (desktools-v2/73): option 1, the restamp-or-refuse split, ratified by a driver comment that names this record"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/4070#issuecomment-7324182388"
alternatives:
  - "Refuse in every mismatch case — stricter, but it forces verifiers back into hand-editing cells (the brief's `## Human decision` and decision issue #4070). The driver's comment on #4070 chose option 1 over it."
accepted:
  - "The chosen option. Restamp a non-principal or non-`human:` annotation to the resolved subject; leave a matching one byte-identical; refuse with exit 5, writing nothing, an annotation naming a different recognised human (the driver's comment on #4070; delivered by #4075)."
  - "The delivered hardening. A landing whose added Evidence a Markdown renderer and the attribution lint would read differently is refused with exit 5, naming the line; a decorative lead before a human runner is refused too and lands with a plain Runner cell (#4102; `docs/on-behalf-of.md`)."
  - "Independent verification of the brief's Verify table stays a separate act; this record supplies none."
---

## State and provenance

**Ratified — 2026-12-01.** An unedited comment from the driver's own account on
[issue #4070](https://github.com/medici-finance/assay/issues/4070#issuecomment-7324182388),
posted 2026-12-01, names `DR-desktools-v2-73` as the design record for the ruling on
`desktools-v2/73`. This record's `ruling:` key cites that comment. The issue carries the
decision-gate marker for `assay:assay:desktools-v2:73`, and the brief's `design:` key cites this
record.

The ruling itself is an earlier unedited comment from the driver's own account on
[issue #4070](https://github.com/medici-finance/assay/issues/4070#issuecomment-6477323944),
posted 2026-10-28, which names `desktools-v2/73` and chooses option 1, the restamp-or-refuse
split. It did not name this record, because the record did not exist yet; the brief's `ruling:`
key cites that earlier comment.

The `decided-by` stamp above is the public placeholder and names nobody
(`spec/registers-v1.md` §7.5); the `ruling:` link carries the corroboration, which the
`statusgen --corroborate` check resolves on the forge.

**Written after implementation.** desktools-v2/73 was delivered by
[#4075](https://github.com/medici-finance/assay/pull/4075), merged 2026-10-22, with the residual
hardening in [#4102](https://github.com/medici-finance/assay/pull/4102), merged 2026-10-29, both
before this record existed. This record was written afterwards to back-fill the design-approval
gate for a delivered brief that other work depends on: verification-handoff/06 declares
`desktools-v2/73` in `depends`. It did not precede the implementation. It is written on demand
under the ruling on #5145, which limits back-filled records to held briefs that block other work.

This record does not mint a decision. The decision text and the alternative are taken from the
brief and #4070; the delivered behaviour is taken from #4075 and #4102. Nothing here adds
rationale beyond what those record.

## The decision put to the driver

`docs/streams/desktools-v2/brief-73-make-deskevidence-own-the-on-behalf-of-principal-on-runner-cells.md`
asks, for acceptance at done, for the restamp-or-refuse split:

1. **The split (recommended in the brief).** Restamp when the added row's annotation names no
   recognised roster human or is not in the `human:` form; leave it when it names the subject the
   roster resolves; refuse (exit 5, nothing written) when it names a different recognised human.
2. **Refuse in every mismatch case.**

The driver chose option 1 on 2026-10-28 and named this record on 2026-12-01.

## What this record does not decide

It does not record a verification result. It does not move the brief's board row. It does not
decide verification-handoff/06 or any other dependent.
