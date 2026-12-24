# Old behaviour that looks like a mistake, reproduced as is

One line each: tool, input, what it does, where in the old source.

- every GitHub call: an error whose message holds the digits 429 anywhere (an issue number, say) counts as rate limited (`forge_github.go`, `GhRateLimitSignature`).
- deskdecision ensure: `--repo a/b/c` is taken as owner `a` and name `b/c` and asked of the forge (`decisionensure.go`, `run`).
- deskdecision ensure: a brief that says `decision-issue: 99999999999999999999` is looked up as the largest integer (`decisionensure.go`, `run`).
- deskdecision ensure: the result line reads `decision-issue: decision-issue: <url> created`, the prefix twice (`decisionensure.go`, `run`).
- deskdecision ensure: labels named for the queue by the forge's list are matched without regard to case, but the label written is always `needs-decision` (`decisionensure.go`, `run`).
