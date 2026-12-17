# DR-rehearsal-windowcap (synthetic)

date: 2026-06-02
approval: the owning stream's design-approval authority

decided: the cap counts every attempt, admitted or refused, so the count matches what the
downstream meter bills.

alternative: count admitted writes only. Rejected: the meter bills refused attempts too, so a
cap that ignored them would let the billed total pass the budget.

## Amendment (proposed 2026-12-17)

date: 2026-12-17
approval: pending, the owning stream's design-approval authority
source: `ruling-rehearsal-windowcap.md` (date 2026-10-14); class #9128 (g1, g2, g3)
investigation: docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete.md
oracle: docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md

decided: the cap counts admitted writes only; a refused attempt consumes nothing from the
window, so the count matches what the downstream meter bills from 2026-10-14. Supersedes the
2026-06-02 decided line above.

alternative: keep counting every attempt. Rejected: since 2026-10-14 the meter bills admitted
writes only, so a count that includes refused attempts makes a window admit fewer writes than
the budget allows; class #9128 records three such instances (g1, g2, g3).

unchanged: `Allow` refuses once the count reaches `Cap`; `Reset` returns the count to zero; a
change to `Cap` applies from the next `Allow` against the count already held; a `Cap` of zero or
below admits nothing. The cap is still not a security control and guards no trust boundary.
