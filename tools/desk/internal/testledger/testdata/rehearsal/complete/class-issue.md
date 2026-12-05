# class: rehearsal-complete — windowcap refuses writes inside the cap after a refused burst

labels: error-class, design-owed
module: windowcap (S-rehearsal-windowcap)

## incident-group g1

kind: defect
introduced-by: the commit that added `w.used++` above the cap comparison in `Allow`
what broke: after one refused write, the next window position was already spent; admitted
writes fell short of `Cap` until `Reset`.
regression test: none yet (the oracle's §2 records the empty cell).

## incident-group g2

kind: defect
introduced-by: the same commit
what broke: a retry loop on refusal counted every retry, so the window stayed exhausted.
