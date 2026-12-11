# class: rehearsal-gap — keycap counts refused attempts against a key's cap

labels: error-class, design-owed
module: keycap (S-rehearsal-keycap)
mechanism: keycap counts refused attempts against a key's cap

## incident-group g1

kind: confirmed-defect
module: keycap
observed-at: 2026-10-22
mechanism: keycap counts refused attempts against a key's cap
known-scope: unknown
source-revisions: unknown
state: active
checked-at: 2026-10-22
introduced-by: unknown
unresolved-questions: none
next-action: none
source-origin: trusted reporter
trust-disposition: trusted
evidence: a caller retried a refused write for key `ingest` twice, then `Cap` was raised by
two; the key then admitted two fewer writes than the raised budget allowed for it.

## incident-group g2

kind: confirmed-defect
module: keycap
observed-at: 2026-11-05
mechanism: keycap counts refused attempts against a key's cap
known-scope: unknown
source-revisions: unknown
state: active
checked-at: 2026-11-05
introduced-by: unknown
unresolved-questions: none
next-action: none
source-origin: trusted reporter
trust-disposition: trusted
evidence: a refused burst for key `export`, then a raise of `Cap`, left that key exhausted for
the rest of the window while the meter showed its budget unspent.

## incident-group g3

kind: confirmed-defect
module: keycap
observed-at: 2026-11-19
mechanism: keycap counts refused attempts against a key's cap
known-scope: unknown
source-revisions: unknown
state: active
checked-at: 2026-11-19
introduced-by: unknown
unresolved-questions: none
next-action: none
source-origin: trusted reporter
trust-disposition: trusted
evidence: after one refused attempt for key `sync`, raising `Cap` by one admitted no further
write for it.
