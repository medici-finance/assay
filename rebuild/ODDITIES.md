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
- deskclaim-ref list: the claims are printed in a random order that changes from run to run (`gogit.go`, `List`, over the git library's map of refs).
- deskclaim-ref steal: a failure to replace a claim gives no cause, while a failure to create one does (`claim.go`, `cmdSteal`).
- deskfile new --for-pr: on GitHub a brief file that is not there is an unreadable one (exit 6), so the search never goes on to the stream's README; on GitLab it does (`bound.go`, `resolveBriefFile`).
- deskfile new: for the desk role the hints about a missing label say "the desk desk" (`deskfile.go`, `labelCreateHint`).
- GitHub ListOpenIssues, change-file and comment decoding: an error for a value of the wrong type names a Go type; the names are kept by hand in `internal/forge/wirenames.go`.
- deskdecision ensure: `Decision-trigger: spec <!<!-- x -->-- y` is a placeholder, although what remains after removing the comment looks like an open one (`decisionensure.go`, `decisionBlockIsPlaceholder`).
- repohardenguard: a checklist row with several empty cells is refused naming one of them, picked at random (`checklist.go`, `validate`); the new code always names the first.
- deskrebaseline: a relative `--root` other than `.` is applied twice for git questions, so those facts read as unknown (`count.go`, `gitOutput` with `-C`).
- deskrebaseline: a row whose brief is risk-bearing is refused, but its command has already been run (`facts.go`, `gatherRowFacts`).
- deskrebaseline: a brief whose last line is the header of its Verify table crashes the program with a Go panic, exit 2 (`brief.go`, `parseVerifyRows`).
- deskflip: the program in `ASSAY_RISK_CALLOUT` is run twice for one flip (`flip.go`).
- deskautolane: every label swap on ejection or admission fails with "refusing to apply labels with no target kind", after the ejection comment is already posted (`lane.go`, `LabelChange` without its `Target`).
- deskwt: where git writes relative worktree pointers (`worktree.useRelativePaths`), lock ages and verifier admissions are not found (`lockreclaim.go`, `lockFileMtimes`).
- commsloop: with `DESK_LOOP` unset it sets it to `commsloop`, which is no known loop's name, so it always refuses with exit 6 until an operator sets one (`main.go`).
- deskdispatch context pickup and `statusgen context recheck`: a receipt or a snapshot without impacts is written with `null` for the list, which the check then refuses ("want array, got null"), so it is never admitted (`contexthandoff`, reconcile). Kept in `internal/handoff`.
- deskdispatch: a kit whose brief declares no scope that can be derived says nothing about write overlap, while fanoutloop prints `scopes: could-not-derive` for the same brief (`dispatch.go`).
- `statusgen newbrief`: when two published aliases name the same repository, the message lists them in the order of a map, so it varies between runs; the new one sorts them. A login that two humans of the roster share is answered with either one there, and with the first by name here. `newbrief.go`, `rosterconfig.go`.
- `statusgen reconcile --apply`, `lifecycle-preflight` and the pull-request flips of `--next-up`: the lint hold asks the decision gate again only for a brief that is `gate: human` now. One just relabelled away from human, or without its `gate:` key, is moved without being held; the refusal then shows at a later brief of the run, which is held for it. Two streams or rows of one name turn this off. `reconcileholdinc.go` `decisionGateIncremental`.
- `statusgen milestone-report` and every read of a milestone plan: the program does not say of itself that it reads `milestone-v1`, so it never opens a record, and no plan is ever known. `milestones.go` `milestoneReader`.
- `statusgen delivery-bind`: "complete local Git history is required" is never printed; a shallow clone is refused before as one that cannot be opened. `deliverybind.go`, `consumerdelivery.go`.
- deskevidence: a brief whose last line is `## Evidence`, with no line end, makes the on-behalf-of stamp panic (exit 2); the new code panics at the same place (`principalstamp.go`, `stampEvidencePrincipal`).
- deskevidence: any math command the reader does not know, in a Runner cell, counts as showing an App's run (`principalstamp.go`).
- deskpost: a verify-gate change on GitLab is judged without its issues' labels, so the label that would admit it never does (`target.go`, `comment.go`).
- deskpost: the prerequisite of a change on GitLab is never satisfied, since only the GitHub client fills in the merge (`externalprerequisite.go`, `forgeclient.go`).

# Known differences, to be fixed or agreed

Each of these is reachable only with an answer the forge does not document, or not on Linux.

- GitLab answers `null` with a 2xx where an object is due: about 20 calls of the old program died with a Go panic (exit 2); the new one says could-not-check (exit 6), "… answered with no object".
- A forge value of the wrong JSON type inside a nested, unnamed Go struct: the refusal and exit code are the same, but the text after "of type" spells the struct out and differs (74 of 27,280 answers with one value changed at random).
- GitHub ListOpenIssues with a `body` that is not text: the old program did not look at the field; the new one refuses the page.
- A hotfix whose source changes a file that must ship as a release is refused by a list of paths. The old list is kept and the same code in this tree is added to it, under `rebuild/`. **When this tree moves to where the old one was, the list has to move with it** (`internal/kit/hotfixoverlay.go`; its test fails when a listed file is gone).
- deskperf and deskroster built for a system that is neither Linux, macOS nor Windows: the old code said "process start time could not be read" and the like; the new code does not build there. No release is made for one.
- verifyloop: a brief whose last line is the header of a Verify table made the old planner die with a Go panic (exit 2); the new one finds no rows.
- verifyloop: with several invalid entries in the runner table the old error named one of them at random; the new one always names the first.
- statusgen: where a first-version approval misses several of its columns, the old refusal named one of them at random; the new one always names the first.
- statusgen with `ASSAY_TELEMETRY=1`: the times in the performance record, and its counts of git and file reads, are the new program's, which reads each thing once.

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
- statusgen `readMilestoneAcceptance`, `milestoneAcceptanceObservation` and what only they use (`milestoneacceptance.go`): named nowhere but in their own tests.
- statusgen `darSyncCheck`: `--lint` does call it, but the function is one line, `return nil, nil` (`openstub.go`), and no other build of it exists in the tree.
- statusgen instance: `exportInstance`, `importInstance`, `findingsError`, `instantiate`, `findNode`, `projectPacket`, `credentialFree`, `unresolvedInputs`, `staleDependencies`, `sameStrings`, `instanceHolds`, `packetIsCurrent`, `buildHandoff`, `acceptHandoff`; contexthandoff `Manifest.Canonical`, `Manifest.Digest`, `ResolveWorkSubject`: unreachable functions.
- The hotfix test seam (`hotfixseam*.go`, `-tags` build only): release builds never had it.
- deskpushguard: "could not open the repository" once a ref has already resolved in it, and the error returns of `checkRegisterIDCollisions` and `checkForeignCommits`, which are always nil.
- deskmerge "the report did not marshal": the report holds only text, numbers and lists.
- deskautolane: the named acceptance's creation time is parsed once, not again in `supersededAcceptance`; the refusal is kept.
- deskrebaseline: `validRename` and the relative-path checks of `briefRel` are made once, not again on the same value.
- deskwt: "the shared git-common-dir is not resolved", the nil checks of `pathGuard` and "admin registry belongs to a different common Git store": there is one repository value, and it is not made without the directory. "takes at most one positional": the flag parser refuses a second one first, in the old program too. The reasons why a branch was kept, and lines for a cause that is missing, were never printed.
- `cellcache`'s wiping, creating, launching and leasing: they belong to `cellctl`; only what `deskwt prune` calls is here.

- deskverdict, deskpost and the other record commands: the hooks their tests replaced (`now`, `newForge`, `runGit` and the like).
- desk knobs (`knob.go`): the layer of a configuration file and its check for a name set twice: no command passes a file.
- deskclose `verifyLane`: its last step, resolving a target that no lane has resolved: every lane has.
- deskinbox: the veto by the base screen on its own: all it reads and matches is read and matched by the declared-risk veto, and a proposal it stops as edited is stopped earlier. Also the decision card's Class line (never filled in), the texts of comment-reader errors (never shown), and the flow model as JSON (never printed).
- deskpost: the reason for a malformed prerequisite citation: one without its three words has no condition to be looked up by, so the answer was always "uncited"; the finding ledger's rounds and arbitration, which nothing read back.
- deskevidence: the refusal of an audit child begun through `Start`: the new code has one way to run one.

The loop and dispatch commands. The first two lines are unreachable by the tool's list; the rest has a caller by name, but no command ever sets what leads to it:

- commsgw: the file inbox (`WriteAccepted` … `AckMailbox`), `PreCheck`, `RunOutbound`; comms `LoadACL`, `Admit`; commsloop `LoadAssign`; loopengine's tables of error classes and bounds; verifyflow `PlanCandidates`.
- fanoutloop `Dispatch`, `Land`, `OnIdle` and both dispatch sinks; scanloop `discoverOpenScanPR`; verifyloop `Dispatch`, `OnIdle`, native dispatch, durable records and prompts of its own; deskdispatch `cmdDispatch`, `cmdStampOnly`, `cmdVerifierAttestation`, `run`, `phantomCheck`.
- commsloop's native executor (`dispatch_native.go`, `roleprofile.go`'s tool policy): `Native` is set only by tests. The same for verifyloop's.
- loopengine's crash recovery, its sweep of workers that stopped, and every retry of a dispatch: commsloop gives the engine no lineage and no liveness policy, and the one failure its delivery can give is of the kind that is never retried. The lines the engine prints when it skips them are kept.
- The refusals of a seam that was never wired ("no inbound surface is wired", "no PR index is wired …", "no per-brief lookup is wired", "the outbound prose gate is required" and the like): the new code calls the function itself.
- scanloop: filing an issue from a lane, the result feeder, the refusals of a record the program wrote itself a moment before, and "two tracked exits for one item" at landing: no plan produces such an item.
- fanoutloop: the lane of addressed board rows, and the repair steps after planning (claim, merged, resolved): `RepairObligation`'s methods for them are called by no command.
- deskdispatch: the check for a merged sibling change (its function is nil outside tests), the messages for a forge without the full review interface, for two packets of one kit and for a helper without a Go version: both helpers have one.
- deskmonitor "repository missing from qualified feedback": `pr --from-review` takes no repositories, so none can be missing.
- The usage texts of flags in the loop commands: the old programs answer `--help` with "bad flags: flag: help requested" and never print them.

Refusals that belong to commands not yet ported, for their builders: `ReadForgeBody` and the repository fetcher in `repovis.go` (deskrelease).

The milestone and reconcile code of statusgen. What a command calls but no command can reach:

- `milestoneacceptance.go`, and in `milestonehistory.go` the acceptance records, receipts, `exportRequirements`, `WriteExportV2`, `MembershipStore`, `decodeManifestV2`, `ImportExport`: no caller supplies an acceptance record. For the same reason the states accepted, supported and satisfied, and work counts that need them, are not in `milestone-report`.
- `streamview`: `bindings.go`, most of `contract.go`; `streamViewVersioned` and what only it calls (`streamViewSeed`): no caller. `DecodeMilestoneReport` is called by deskboard alone. The checks of a report the program has just built itself cannot fail.
- `applyReconcileWrites`, `writeStatusCell`, `matchBackfillPR`, `handSaidBeforeGeneration`, `applyReconcileBackfill`, `transitionProblems`, the `ReviewsAtHead` of statusgen itself, `backfillRegisterRefs`, `backfillOneFile`, `parsePreservedLifecycle`, `ProjectBriefs`, the stores of `briefevent`, `loadObligations`: no caller, nor has what only they call.
- The self-check of the lint hold (`holdCrossCheck`, `holdOptions.reference`): only tests turn it on.
