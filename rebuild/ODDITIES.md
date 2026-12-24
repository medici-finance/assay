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
- GitHub ListOpenIssues, change-file and comment decoding: an error for a value of the wrong type names a Go type; the names are kept by hand in `internal/forge/wirenames.go`.
- deskdecision ensure: `Decision-trigger: spec <!<!-- x -->-- y` is a placeholder, although what remains after removing the comment looks like an open one (`decisionensure.go`, `decisionBlockIsPlaceholder`).
- repohardenguard: a checklist row with several empty cells is refused naming one of them, picked at random (`checklist.go`, `validate`); the new code always names the first.

# Known differences, to be fixed or agreed

Each of these is reachable only with an answer the forge does not document, or not on Linux.

- GitLab answers `null` with a 2xx where an object is due: about 20 calls of the old program died with a Go panic (exit 2); the new one says could-not-check (exit 6), "… answered with no object".
- A forge value of the wrong JSON type inside a nested, unnamed Go struct: the refusal and exit code are the same, but the text after "of type" spells the struct out and differs (74 of 27,280 answers with one value changed at random).
- GitHub ListOpenIssues with a `body` that is not text: the old program did not look at the field; the new one refuses the page.
- Windows: the access-list check on token files (`internal/credential/private_windows.go`) is not ported; the new code runs its owner and mode checks only where the system has them.

# Not carried over

No command reaches any of these: each is unreachable from every `main` in the old tree (`deadcode` over all commands), or has no caller by name.

- `tools/desk/forgechange` and what serves only it (`deskkit/standalone*.go`, 82 functions). It is a public library, not part of any command, and nothing in this repository imports it. Whether a program elsewhere does cannot be seen from here: **the owner has to say**.
- `internal/forgeservice` and the mirror behind it (`deskkit/mirror*.go`, `mirrorAccess`, `ChangesUpdatedSince`, `IssuesUpdatedSince`): only its own tests and `testdata` programs start it.
- `openChangeRows`, `openChangeNumbers`, `AssertRoleForgeMatches`, `LoadCIChecks` (reading back the CI-check history; writing it is kept), deskprovenance's `upsertLiveCard`: unreachable functions.
- `postExternalStatusCheckVerdict` (GitLab external status checks): unreachable; `docs/adopting-assay-gitlab.md` describes it as waiting to be wired.
- `IssueReactions`, untyped `CloseIssue`, `RefExists` as forge calls of their own: named only by the interface and its wrappers. The branch check that used `RefExists` is kept inside the call that makes it.
- The provider refusal for a missing Guard, custody check, lock or clock: these are now called by name, so a build without one does not compile. The refusals for a missing audit and HTTP client are kept.
- "a role credential is not serializable" and "[redacted credential]": the credential a mint returns no longer holds the token, only where it is.
- "no git host is known for forge": the custody refusal before it ("no custody path known for forge") answers first for every kind that would reach it, in the old program too.
- "no origin reader" (deskdecision): replaced inside the old program by "no --repo given and the cwd has no origin remote", which is kept.
- "every role (shared)" (desklabel): the phrase for a refusal of a shared label, which every role may write.

Refusals that belong to commands not yet ported, for their builders: `ChangesOnBranch` (deskevidence); the claim-release lease, the trust query over its own client and the finding ledger in `reviewfinding.go` (deskpost); `ReadForgeBody` and the repository fetcher in `repovis.go` (deskrelease, deskpost); "invalid tool name" (deskdispatch).
