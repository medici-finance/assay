# class: rehearsal-complete — windowcap counts refused attempts against the window

labels: error-class, design-owed
module: windowcap (S-rehearsal-windowcap)
mechanism: windowcap counts refused attempts against the window

## incident-group g1

kind: confirmed-defect
module: windowcap
observed-at: 2026-10-21
mechanism: windowcap counts refused attempts against the window
known-scope: unknown
source-revisions: unknown
state: active
checked-at: 2026-10-21
introduced-by: unknown
unresolved-questions: none
next-action: none
source-origin: trusted reporter
trust-disposition: trusted
evidence: a caller retried a refused write three times, then `Cap` was raised by three; the
window then admitted three fewer writes than the raised budget allowed for it.

## incident-group g2

kind: confirmed-defect
module: windowcap
observed-at: 2026-11-04
mechanism: windowcap counts refused attempts against the window
known-scope: unknown
source-revisions: unknown
state: active
checked-at: 2026-11-04
introduced-by: unknown
unresolved-questions: none
next-action: none
source-origin: trusted reporter
trust-disposition: trusted
evidence: a refused burst at the start of a window, then a raise of `Cap`, left the window
exhausted, so later writes were refused while the meter showed budget unspent.

## incident-group g3

kind: confirmed-defect
module: windowcap
observed-at: 2026-11-18
mechanism: windowcap counts refused attempts against the window
known-scope: unknown
source-revisions: unknown
state: active
checked-at: 2026-11-18
introduced-by: unknown
unresolved-questions: none
next-action: none
source-origin: trusted reporter
trust-disposition: trusted
evidence: after one refused attempt, raising `Cap` by one admitted no further write.
