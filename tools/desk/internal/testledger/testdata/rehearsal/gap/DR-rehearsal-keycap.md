# DR-rehearsal-keycap (synthetic)

date: 2026-06-09
approval: the owning stream's design-approval authority

decided: each key has its own cap, and the cap counts every attempt, admitted or refused, so
each key's count matches what the downstream meter bills for it.

alternative: one cap shared by every key. Rejected: one noisy key would spend the budget of
the others.

alternative: count admitted writes only. Rejected: the meter bills refused attempts too, so a
cap that ignored them would let a key's billed total pass its budget.
