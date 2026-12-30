# Lifecycle preflight: retired

The `lifecycle-preflight` command of statusgen is gone, and so is its workflow, which was never switched on.

What it was for, a merge that delivers a brief whose design record or decision is still missing, is
now refused before the merge by two commands that judge a change against its base:

- `statusgen --lint` reads which briefs the change's commits and the pull request's text name, and
  asks for the design record and the ruling that each needs.
- `statusgen --decision-gate --pr <n>` also reads the approvals from the forge.

Both answer "could not check", not "clean", when they could not read the pull request's text.

**Do not make `lifecycle-preflight` a required check.** Nothing reports it any more, so the merge
would wait forever, and `deskflip` would refuse every delivery in that repository. If a ruleset names
it, take it out.
