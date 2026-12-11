# DR-rehearsal-windowcap (synthetic)

date: 2026-06-02
approval: the owning stream's design-approval authority

decided: the cap counts every attempt, admitted or refused, so the count matches what the
downstream meter bills.

alternative: count admitted writes only. Rejected: the meter bills refused attempts too, so a
cap that ignored them would let the billed total pass the budget.

## Amendment 2026-12-05 (synthetic)

date: 2026-12-05
approval: the owning stream's design-approval authority, recording its ruling of 2026-10-14
(`ruling-rehearsal-windowcap.md`)

decided: from 2026-10-14 the cap counts admitted writes only; a refused attempt consumes nothing
from the window, because the downstream meter bills admitted writes only from that date. This
supersedes the 2026-06-02 `decided:` line above. The cap still mirrors the meter's budget.

alternative: keep counting every attempt. Rejected: the meter no longer bills a refused attempt,
so counting one makes the window refuse writes the budget still allows (class #8560, g1-g3).

oracle: `docs/investigations/2026-12-05-windowcap-oracle.md`. Design brief:
`brief-02-windowcap-admitted-only.md` (rehearsal-windowcap/02).
