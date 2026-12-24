# Old behaviour that looks like a mistake, reproduced as is

One line each: tool, input, what it does, where in the old source.

- every GitHub call: an error whose message holds the digits 429 anywhere (an issue number, say) counts as rate limited (`forge_github.go`, `GhRateLimitSignature`).
- deskdecision ensure: `--repo a/b/c` is taken as owner `a` and name `b/c` and asked of the forge (`decisionensure.go`, `run`).
- deskdecision ensure: a brief that says `decision-issue: 99999999999999999999` is looked up as the largest integer (`decisionensure.go`, `run`).
- deskdecision ensure: the result line reads `decision-issue: decision-issue: <url> created`, the prefix twice (`decisionensure.go`, `run`).
- deskdecision ensure: labels named for the queue by the forge's list are matched without regard to case, but the label written is always `needs-decision` (`decisionensure.go`, `run`).
- deskroster preflight: `--branch` is accepted, documented as the landing branch, and used by nothing (`preflight.go`, `Landing.Branch`).
- deskmigrate, deskroster width, the operator hook file and any traced error chain: decoder errors name old Go types such as `deskkit.WidthEntry`; the new code rewrites its own type names back to them.
- deskperf --by-day: one record with a negative wall time makes the sum it is added to the largest integer (`perfforge.go`, `satAdd`).
- deskclaim-ref list: the claims are printed in a random order that changes from run to run (`gogit.go`, `List`, over the git library's map of refs).
- deskclaim-ref steal: a failure to replace a claim gives no cause, while a failure to create one does (`claim.go`, `cmdSteal`).
- deskfile new --for-pr: on GitHub a brief file that is not there is an unreadable one (exit 6), so the search never goes on to the stream's README; on GitLab it does (`bound.go`, `resolveBriefFile`).
- deskfile new: for the desk role the hints about a missing label say "the desk desk" (`deskfile.go`, `labelCreateHint`).
