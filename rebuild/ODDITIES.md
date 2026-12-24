# Old behaviour that looks like a mistake, reproduced as is

One line each: tool, input, what it does, where in the old source.

- `statusgen --lint`: outcome logs are not matched to a brief whose number ends in a letter (`22a`). `awaiting_bucket.go`.
- `statusgen --lint`: a renamed stream README never finds its old stamps, since `git diff -M` is asked about the new path alone; every stamp in it reads as gained. `humanstamp.go` `detectRename`.
- `statusgen --lint --diff-base`: every notice keeps the `NOTICE:` lead it was read back with, so it prints `NOTICE: NOTICE:`. `difflint.go` `emitDiffLintResult`.
- `statusgen --lint --json`: a refused configuration prints the plain `LINT: REFUSED` line, not JSON. `main.go`.
- every GitHub call: an error whose message holds the digits 429 anywhere (an issue number, say) counts as rate limited (`forge_github.go`, `GhRateLimitSignature`).
- deskdecision ensure: `--repo a/b/c` is taken as owner `a` and name `b/c` and asked of the forge (`decisionensure.go`, `run`).
- deskdecision ensure: a brief that says `decision-issue: 99999999999999999999` is looked up as the largest integer (`decisionensure.go`, `run`).
- deskdecision ensure: the result line reads `decision-issue: decision-issue: <url> created`, the prefix twice (`decisionensure.go`, `run`).
- deskdecision ensure: labels named for the queue by the forge's list are matched without regard to case, but the label written is always `needs-decision` (`decisionensure.go`, `run`).
- deskroster preflight: `--branch` is accepted, documented as the landing branch, and used by nothing (`preflight.go`, `Landing.Branch`).
- deskmigrate, deskroster width, the operator hook file and any traced error chain: decoder errors name old Go types such as `deskkit.WidthEntry`; the new code rewrites its own type names back to them.
- deskperf --by-day: one record with a negative wall time makes the sum it is added to the largest integer (`perfforge.go`, `satAdd`).
