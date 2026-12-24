# Old behaviour that looks like a mistake, reproduced as is

One line each: tool, input, what it does, where in the old source.

- `statusgen --lint`: outcome logs are not matched to a brief whose number ends in a letter (`22a`). `awaiting_bucket.go`.
- `statusgen --lint`: a renamed stream README never finds its old stamps, since `git diff -M` is asked about the new path alone; every stamp in it reads as gained. `humanstamp.go` `detectRename`.
- `statusgen --lint --diff-base`: every notice keeps the `NOTICE:` lead it was read back with, so it prints `NOTICE: NOTICE:`. `difflint.go` `emitDiffLintResult`.
- `statusgen --lint --json`: a refused configuration prints the plain `LINT: REFUSED` line, not JSON. `main.go`.
- `statusgen --roadmap`: the page style holds `%!;(MISSING)`, a percent sign read as a format verb. `roadmap.go`.
- `statusgen --roadmap`: blockers and P0 findings are matched to a stream by name prefix, so `web` also takes those of `web-old`. `roadmap.go`.
- `statusgen --register-links`: bare ids become links only when the root is `.`. `registerlinks.go`.
- `statusgen --bottleneck`: the shift check compares a stage's label with a stage's name, which never match for some stages. `bottleneck.go`.
- `statusgen --export-evidence`: an `authored:` of only blanks ends the program with a Go panic. `evidenceexport.go`.
- `statusgen`: under a `GIT_CONFIG_COUNT` it does not know, the reads behind an evidence repair refuse. `gitcore_read.go`.
- `statusgen --lint`: a risk table with two bad values names whichever its map yields first, so the message varies between runs. `brieffile.go`, `parseRisk`; the same for several published aliases in the register migration message.
- every GitHub call: an error whose message holds the digits 429 anywhere (an issue number, say) counts as rate limited (`forge_github.go`, `GhRateLimitSignature`).
- deskdecision ensure: `--repo a/b/c` is taken as owner `a` and name `b/c` and asked of the forge (`decisionensure.go`, `run`).
- deskdecision ensure: a brief that says `decision-issue: 99999999999999999999` is looked up as the largest integer (`decisionensure.go`, `run`).
- deskdecision ensure: the result line reads `decision-issue: decision-issue: <url> created`, the prefix twice (`decisionensure.go`, `run`).
- deskdecision ensure: labels named for the queue by the forge's list are matched without regard to case, but the label written is always `needs-decision` (`decisionensure.go`, `run`).
- deskroster preflight: `--branch` is accepted, documented as the landing branch, and used by nothing (`preflight.go`, `Landing.Branch`).
- deskmigrate, deskroster width, the operator hook file and any traced error chain: decoder errors name old Go types such as `deskkit.WidthEntry`; the new code rewrites its own type names back to them.
- deskusage record: with two unusable counts the old program names whichever its map yields first, so the message varies between runs; the new one always takes them in alphabetical order (`record.go`, `ptrs`).
- deskperf --by-day: one record with a negative wall time makes the sum it is added to the largest integer (`perfforge.go`, `satAdd`).
- GitHub ListOpenIssues, change-file and comment decoding: an error for a value of the wrong type names a Go type; the names are kept by hand in `internal/forge/wirenames.go`.
- deskdecision ensure: `Decision-trigger: spec <!<!-- x -->-- y` is a placeholder, although what remains after removing the comment looks like an open one (`decisionensure.go`, `decisionBlockIsPlaceholder`).
- repohardenguard: a checklist row with several empty cells is refused naming one of them, picked at random (`checklist.go`, `validate`); the new code always names the first.
- deskrebaseline: a relative `--root` other than `.` is applied twice for git questions, so those facts read as unknown (`count.go`, `gitOutput` with `-C`).
- deskrebaseline: a row whose brief is risk-bearing is refused, but its command has already been run (`facts.go`, `gatherRowFacts`).
- deskrebaseline: a brief whose last line is the header of its Verify table crashes the program with a Go panic, exit 2 (`brief.go`, `parseVerifyRows`).
- deskflip: the program in `ASSAY_RISK_CALLOUT` is run twice for one flip (`flip.go`).
- deskautolane: every label swap on ejection or admission fails with "refusing to apply labels with no target kind", after the ejection comment is already posted (`lane.go`, `LabelChange` without its `Target`).
- deskwt: where git writes relative worktree pointers (`worktree.useRelativePaths`), lock ages and verifier admissions are not found (`lockreclaim.go`, `lockFileMtimes`).

# Known differences, to be fixed or agreed

Each of these is reachable only with an answer the forge does not document, or not on Linux.

- GitLab answers `null` with a 2xx where an object is due: about 20 calls of the old program died with a Go panic (exit 2); the new one says could-not-check (exit 6), "… answered with no object".
- A forge value of the wrong JSON type inside a nested, unnamed Go struct: the refusal and exit code are the same, but the text after "of type" spells the struct out and differs (74 of 27,280 answers with one value changed at random).
- GitHub ListOpenIssues with a `body` that is not text: the old program did not look at the field; the new one refuses the page.
- A hotfix whose source changes a file that must ship as a release is refused by a list of paths. The old list is kept and the same code in this tree is added to it, under `rebuild/`. **When this tree moves to where the old one was, the list has to move with it** (`internal/kit/hotfixoverlay.go`; its test fails when a listed file is gone).
- deskperf and deskroster built for a system that is neither Linux, macOS nor Windows: the old code said "process start time could not be read" and the like; the new code does not build there. No release is made for one.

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
- writeguard "cannot resolve desk hooks configuration": in the old program the function asked cannot fail (`hooksPath` returns a constant).
- `writepolicy`'s refusals of a malformed path observation (missing canonical path, component or volume): the caller used to hand observations in; the new package makes them itself, and what it cannot observe is held as unresolved, as before.
- "unknown usage field" (deskusage): in the old program too, a record with one is refused first for not having exactly its eleven fields.
- preflight "write transport probe failed" (`checkWriteTransport`): the old probe never returned an error; every failure is an inconclusive or rejected verdict, which are kept.
- `DeliveredLocalBrief`'s comparison of the brief's repository: a trailer never carries one there.
- `deskkit/leakshape.go`: only its own test calls it. "avatar: unknown glyph", "avatar: bad hex colour" and the panics on a command declared wrongly: mistakes in the program's own tables, which the compiler or a test now finds.
- statusgen `darSyncCheck`: `--lint` does call it, but the function is one line, `return nil, nil` (`openstub.go`), and no other build of it exists in the tree.
- The hotfix test seam (`hotfixseam*.go`, `-tags` build only): release builds never had it.
- deskpushguard: "could not open the repository" once a ref has already resolved in it, and the error returns of `checkRegisterIDCollisions` and `checkForeignCommits`, which are always nil.
- deskmerge "the report did not marshal": the report holds only text, numbers and lists.
- deskautolane: the named acceptance's creation time is parsed once, not again in `supersededAcceptance`; the refusal is kept.
- deskrebaseline: `validRename` and the relative-path checks of `briefRel` are made once, not again on the same value.
- deskwt: "the shared git-common-dir is not resolved", the nil checks of `pathGuard` and "admin registry belongs to a different common Git store": there is one repository value, and it is not made without the directory. "takes at most one positional": the flag parser refuses a second one first, in the old program too. The reasons why a branch was kept, and lines for a cause that is missing, were never printed.
- `cellcache`'s wiping, creating, launching and leasing: they belong to `cellctl`; only what `deskwt prune` calls is here.

Refusals that belong to commands not yet ported, for their builders: `ChangesOnBranch` (deskevidence); the claim-release lease, the trust query over its own client and the finding ledger in `reviewfinding.go` (deskpost); `ReadForgeBody` and the repository fetcher in `repovis.go` (deskrelease, deskpost); "invalid tool name" (deskdispatch).
