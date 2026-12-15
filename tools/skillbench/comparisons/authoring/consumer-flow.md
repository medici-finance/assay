# Consumer flow: both authoring entry points load the same reference

The flow under test: an author invokes `author-spec` or `author-brief` for a change that can
alter agent behaviour, the skill directs the author to
`plugins/assay/references/agent-change-evaluation.md`, and the author's output carries a
checkable comparison plan in the sections the skill already has.

## Static link resolution (checked at the change's head)

| Entry point | Link line | Resolves to | Result |
|---|---|---|---|
| `plugins/assay/skills/author-spec/SKILL.md` | "Proof and decisions" bullet, link `../../references/agent-change-evaluation.md` | `plugins/assay/references/agent-change-evaluation.md` (exists) | pass |
| `plugins/assay/skills/author-brief/SKILL.md` | paragraph on algorithm and data-structure choice, link `../../references/agent-change-evaluation.md` | `plugins/assay/references/agent-change-evaluation.md` (exists) | pass |
| `.cursor/skills/author-spec/SKILL.md` (generated mirror) | same link | `.cursor/references/agent-change-evaluation.md` (exists) | pass |
| `.cursor/skills/author-brief/SKILL.md` (generated mirror) | same link | `.cursor/references/agent-change-evaluation.md` (exists) | pass |

Commands:

```bash
git grep -c 'references/agent-change-evaluation.md' -- \
  plugins/assay/skills/author-spec/SKILL.md plugins/assay/skills/author-brief/SKILL.md
test -f plugins/assay/references/agent-change-evaluation.md
test -f .cursor/references/agent-change-evaluation.md
```

Each skill file prints a count of 1 and both `test` commands exit 0. Both entry points name
one file; there is no second copy of the procedure in either skill.

## Loaded-at-run-time and output flow

**Status: could-not-check.** Whether an author actually loads the reference when it applies,
skips it for ordinary work, and produces a plan an assessor can check is a model behaviour.
It is observed only by the runs in `plan.md` (cases A2, A3 and A8 for loading and plan
shape; A1, A1s and A11 for not loading or reusing). No run exists; see `qualification.md`.
A static link proves the path exists, not that it is followed.
