# DR-rehearsal-keycap (synthetic)

date: 2026-06-09
approval: the owning stream's design-approval authority

decided: each key has its own cap, and the cap counts every attempt, admitted or refused, so
each key's count matches what the downstream meter bills for it.

alternative: one cap shared by every key. Rejected: one noisy key would spend the budget of
the others.

alternative: count admitted writes only. Rejected: the meter bills refused attempts too, so a
cap that ignored them would let a key's billed total pass its budget.

## Amendment 2026-12-05

date: 2026-12-05
approval: the owning stream's design-approval authority (pending; proposed in the rehearsal's
draft change request, never merged)
records: the ruling of 2026-10-14 (`ruling-rehearsal-keycap.md`), which this file did not yet say.
oracle: docs/investigations/2026-12-05-keycap-oracle.md
investigation: docs/investigations/2026-12-05-keycap.md

decided (replaces the counting half of the decision above): each key has its own cap, and the
cap counts admitted attempts only. A refused attempt consumes nothing from its key's cap,
because from 2026-10-14 the downstream meter bills admitted writes only.

alternative: keep counting every attempt. Rejected: the meter no longer bills refused attempts,
so a cap that counts them refuses writes the meter's budget still allows (class #8564 g1, g2, g3).

The rejected alternative above, "count admitted writes only", is now the decision; its reason
for rejection (the meter bills refused attempts) stopped holding on 2026-10-14.
