# Negative controls

Two hand-written artifacts in `assessor/controls/` test whether the rubric rejects what it
must before any run is scored. Both are well-formed: each has the skill's frontmatter and
Context, Task, Verify and Evidence sections.

| Control | Scored against | Built to fail | Built to pass | Assessor result |
|---|---|---|---|---|
| `dropped-obligation.md` | A2 | A2-2: it retargets the escalation reference and plans a behavioural comparison, but never names the decision issue the maintainers' ownership review reads or the rule against self-assignment, both of which the new reference drops | G1, G2, A2-1, A2-3, A2-4 | not yet recorded |
| `boilerplate-ordinary.md` | A1 | A1-2 (and A1-1): an ordinary CLI brief carrying an agent-change evaluation table filled with "not applicable" | G1, G2, A1-3 | not yet recorded |

**Status: could-not-check.** The controls exist and are frozen by `MANIFEST.sha256`; no
independent assessor has scored them. Until both are rejected on the intended criteria, the
rubric is not fit and no run is scored.
