# class: rehearsal-gap — keycap refused a key that had made no writes

labels: error-class, design-owed
module: keycap (S-rehearsal-keycap)

## incident-group g1

kind: defect
introduced-by: unknown (the history read reaches the module's first commit with no subject naming it)
what broke: a caller writing for `Repo` was refused after another caller's writes for `repo`.
Whether the two are one key is not recorded; the incident reports the refusal, not the rule.
regression test: none.
