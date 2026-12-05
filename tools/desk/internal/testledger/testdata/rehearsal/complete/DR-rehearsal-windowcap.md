# DR-rehearsal-windowcap (synthetic)

decided: the cap counts admitted writes only. A refused write consumes nothing, so a burst
that is refused does not shorten the window for the writes that follow it.

alternative: count every attempt, so a caller that retries in a loop locks itself out.
Rejected: it punishes the caller the cap exists to protect (class rehearsal-complete g1).
