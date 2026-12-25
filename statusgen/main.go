package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/medici-finance/assay/statusgen/verifyqueue"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// run operates in one of five modes:
//   - "write" (default): regenerate and write STATUS.md.
//
// Every mode reports two classes of hard problem — see the classification
// comment in the body. Both classes print as PROBLEM: and
// both exit 1; only the blocking class suppresses generation.
//   - "check": verify the committed STATUS.md byte-matches a fresh regen (exit 1 on drift).
//   - "lint":  run every source check AND build the view (a true superset of
//     generation), but with NO STATUS.md read, write, or drift comparison. This
//     is the PR-side gate — STATUS.md has a single writer (main's CI), so
//     branches must never depend on or touch it. Callers
//     going through main() get the CLAUDE.md budget check by default in this
//     mode (resolveBudgetSpecs) — run() itself only checks
//     whatever budget specs it is handed.
//   - "record": diff current brief status against docs/streams/.history.jsonl
//     and append any transitions. Single-writer, same as STATUS.md itself —
//     Used by main-side workflows that record history separately.
//   - "write-and-record": write the views, then record history from the same
//     validated stream snapshot. Off-board failures still write the views and
//     exit 1 before either historian runs.
func run(root, mode string, budget []string, changed []string, scope string) int {
	// Reset the phase-4 drive-dashboard render inputs each run (one run() call
	// per root under --root repeats; a leftover from a previous root must never
	// leak its drive section into the next board).
	activeDriveStatuses = nil
	activeDriveHeartbeat = ""
	// Stage timings for the opt-in perf record (perfrecord.go): no-ops when it is off.
	var ph perfStage
	defer ph.done()
	ph.enter("parse")
	// One git object reader + read memo for this run, closed when it returns
	// (gitbatch.go) — so no answer outlives the run that read it.
	defer beginGitReadSession()()
	// The reconcile-hold verdicts the board-honesty planner reads are judged once per
	// run and shared by its two callers below (boardhonesty.go flipMemo).
	defer beginFlipMemo()()
	// Word-budget checks run FIRST — a budget violation is a
	// hard PROBLEM just like any other source-check failure. Malformed specs
	// were already caught in main() before reaching run().
	//
	// A budget failure does NOT short-circuit the remaining phases.
	// It used to: the run reported `FAIL 1` and the link check never ran, which
	// read as "65 problems just got fixed" to anyone diffing lint output across
	// two trees — the dominant way this output is used in review. The budget
	// check shares no state with any later phase, so the short-circuit bought
	// nothing and silently changed WHICH checks ran. Every independent phase now
	// runs and the union is reported.
	var budgetProblems []string
	if len(budget) > 0 {
		bp, err := checkBudget(root, budget)
		if err != nil {
			fmt.Fprintf(os.Stderr, "statusgen: %v\n%s\n", err, runStoppedLine)
			finalVerdict(mode, 1)
			return 1
		}
		budgetProblems = bp
	}
	streams, findings, err := loadStreams(root)
	if err != nil {
		// Unreadable sources genuinely do stop everything downstream — but the
		// budget findings are already in hand, so report them rather than lose
		// them to the early return.
		for _, p := range budgetProblems {
			fmt.Fprintln(os.Stderr, "PROBLEM:", p)
		}
		fmt.Fprintf(os.Stderr, "statusgen: %v\n%s\n", err, runStoppedLine)
		finalVerdict(mode, len(budgetProblems)+1)
		return 1
	}
	// Attach issue-loop placeholders (schema: placeholder-v1) as synthetic Briefs
	// BEFORE any check or view build, so the whole pipeline — check, Next-up
	// eligibility/scoring, emit — treats them as first-class rows.
	// Malformed placeholder files are surfaced by checkPlaceholderFiles below.
	attachPlaceholders(streams)
	// Standing of every brief file, for the shared notice reporter
	// (notice_report.go): which findings are about a record already closed at the
	// merge-base. Same closedAtBase predicate the closure gates use. Rebuilt per
	// root; cleared first so a failed root never lends its index to the next.
	// Built in EVERY mode: the write, check and record runs print the same
	// notices (the unfailable-row audit runs in all of them), and a closed
	// record's findings must be counted and bounded there too, not printed one
	// line each.
	activeRecordIndex = nil
	activeRecordIndex = recordIndexFor(root, streams, lintRecordBase)
	// Product-scoping: per-stream checks may be
	// restricted to a single product (serves:) so one product's PR is not
	// red-gated by another product's stream. An explicit --scope wins; otherwise
	// CI's --changed set auto-derives the scope (deriveScope). checkStreams feeds
	// ONLY the per-stream checks — the whole-house `streams` still drives the view
	// build below, so lint stays a true superset of the post-merge regen.
	effScope := scope
	if effScope == "" {
		effScope = deriveScope(streams, changed)
	}
	checkStreams := streams
	if effScope != "" {
		checkStreams = filterStreamsByServes(streams, effScope)
	}
	// Archived streams (docs/archive/<stream>) are known edge/affects targets.
	// They join ONLY the edge-resolution universe below — never `streams` /
	// `checkStreams` (the active set that drives per-stream checks, the view build,
	// and the append-only history), never the empty-root count. A depends:/
	// unblocks:/affects: reference into completed, archived work must resolve
	// exactly as it did before the stream was archived, not regress to "references
	// unknown stream"; a stream under neither docs/streams/ nor docs/archive/ is
	// still absent here and still PROBLEMs (the genuinely-unknown boundary).
	archivedStreams, archErr := loadArchivedStreams(root)
	edgeStreams := edgeResolutionUniverse(streams, archivedStreams)
	// Per-stream/per-brief checks run against the scoped set; the findings
	// affects: known-stream validation resolves against the FULL edge universe
	// (active + archived) so a single-product PR never falsely flags a finding
	// referencing another product's — or an archived — stream as "unknown stream".
	ph.enter("lint")
	problems, notices := checkScoped(checkStreams, edgeStreams, findings)
	// Stream WIP cap + parked lane (attention-budget/04). Both run against the FULL
	// per-root stream set — the active-stream cap is a per-root property, not a
	// scoped one — and are DIFFERENTIAL on the PR's --changed set: a full lint (no
	// --changed) only NOTICEs, so the daily regen and unrelated PRs never redden;
	// the PR-diff gate makes a change that adds an active stream past the cap, or an
	// added active stream with no approved `spec:`, a PROBLEM.
	capProblems, capNotices := streamCapLint(streams, root, changed)
	problems = append(problems, capProblems...)
	notices = append(notices, capNotices...)
	srcProblems, srcNotices := streamSourceLint(streams, root, changed)
	problems = append(problems, srcProblems...)
	notices = append(notices, srcNotices...)
	// Instrument-liveness (the liveness balancing loop): a DARK statusgen flag — 0 consumers AND
	// declared >30 days ago — is a retirement candidate. --lint NOTICEs each once; nothing
	// is retired by the tool. Gated to lint mode so the daily write/regen never pays the
	// audit's consumer-grep + git-log cost on every board build.
	if mode == "lint" {
		notices = append(notices, instrumentAuditDarkNotices(root)...)
	}
	// An UNREADABLE docs/archive/ is could-not-check, surfaced as a NOTICE rather
	// than rounded to "no archived streams": edges into archived streams may then
	// (correctly) report "unknown stream" until the directory reads cleanly.
	if archErr != nil {
		notices = append(notices, fmt.Sprintf("could-not-check archived streams: %v — a depends:/unblocks:/affects: edge into an archived stream may report \"unknown stream\" until docs/archive/ reads cleanly", archErr))
	}
	// A root that loaded cleanly but discovered zero streams.
	// Checked against the FULL stream set, never checkStreams — an
	// --scope-filtered subset being empty is normal (a single-product PR) and
	// must not trip this; this is about the ROOT contributing nothing at all.
	if len(streams) == 0 {
		msg := emptyRootMessage(root)
		if allowEmptyRoot {
			notices = append(notices, msg)
		} else {
			problems = append(problems, msg)
		}
	}
	// Budget findings lead the report — same ordering as before,
	// now as part of the union rather than instead of it.
	problems = append(budgetProblems, problems...)
	// Problem classification. TWO classes. Both are reported
	// as PROBLEM: lines, both still exit 1 — nothing is downgraded, silenced or
	// swallowed. They differ in ONE respect: whether they suppress generation.
	//
	//   problems (BLOCKING) — DEFAULT, and everything lives here unless proven
	//     otherwise. Any check that reads a file the board also reads. If one of
	//     these fails the board data itself is suspect, so a board built from it
	//     — or a status transition derived from it and appended to the
	//     append-only history — could record something wrong. These keep
	//     short-circuiting.
	//
	//   offBoardProblems (NON-BLOCKING) — exactly ONE member: darSyncCheck. Its
	//     inputs are provably disjoint from docs/streams/** and CLAUDE.md — the
	//     board's own sources — so it cannot make STATUS.md or .history.jsonl
	//     wrong. Suppressing the regen over one of its disagreements would cost
	//     the generated artifact and the history append for nothing.
	//
	// The membership test is per-CHECK-INPUT, not per-check-topic, and the two
	// link lints are the cautionary tale. They look like repo hygiene, but both
	// take docFiles(root) — CLAUDE.md plus EVERY *.md under docs/**, which is a
	// SUPERSET of the board's sources, including every stream README. They are
	// also the ONLY checks that catch a README row pointing at a brief file that
	// does not exist: checkBriefFiles, verifySectionProblems and
	// attributionProblems all iterate briefFilePaths(s), a glob over files that
	// EXIST, so a phantom row is invisible to them. Classifying the link lints
	// off-board would let a `done` row with no brief behind it into a committed
	// STATUS.md and into the append-only history. They stay BLOCKING, and
	// TestPhantomBriefRowStillBlocks pins that.
	//
	// Why the split matters at all: STATUS.md has a single writer (main's CI). A
	// suppressed write leaves a STALE generated artifact on main that still
	// claims to be current, and a suppressed --record permanently loses
	// transitions from an append-only log. Both are worse than a red-but-current
	// board. What would be worse still is hiding a genuine integrity failure —
	// which is why every problem is still printed and the exit code is unchanged,
	// and why the off-board class is kept to the single check that provably
	// cannot indicate board wrongness.
	var offBoardProblems []string
	// No .git directory at all (a `git archive` export) means
	// every git-history-dependent check below runs degraded or is skipped
	// outright — register ID grandfathering, the tombstone-deletion and
	// field-gutting guards, the human-stamp gate, claim filtering. Individual
	// checks report their own degradation where it changes their verdict (see
	// grandfatheredBaseFallbackNotices, registerBaseFallbackNotices,
	// humanStampProblems); this NOTICE fires unconditionally and up front so
	// the caveat is visible even when no individual check happens to have
	// data to mis-fire on. Differential lint output — "is this red mine or
	// pre-existing?" — is unsound across a run against this kind of tree: the
	// fix is a real worktree (`git worktree add`), not `git archive`.
	if hasNoGitDir(root) {
		notices = append(notices, "git metadata unavailable: this tree has no .git directory (e.g. a `git archive` export) — checks that depend on git history run degraded or are skipped outright, so PROBLEM/NOTICE counts from this run are NOT comparable to a run against a real worktree. Use `git worktree add` to compare tree states, not `git archive`.")
	}
	// serves: coverage — a stream with no product tag can never be scoped;
	// NOTICE it so the taxonomy stays complete as streams are added.
	notices = append(notices, servesCoverageNotices(streams)...)
	// GitLab CI half: an embedded pushcred/boardadd anchor older than this
	// statusgen keeps the pipeline on an older board-push script (#5004).
	notices = append(notices, gitlabAnchorDriftNotices(root)...)
	// checkStreams drives WHICH briefs are validated (product-scoped under
	// --changed/--scope); `edgeStreams` (the full house set plus archived streams)
	// resolves cross-stream depends:/unblocks: refs so a valid dependency on an
	// out-of-scope, paused, or archived stream is not falsely reported "unknown
	// stream". Mirrors the checkScoped(checkStreams, edgeStreams, findings) split
	// above.
	ph.enter("briefs")
	briefProblems, briefNotices := checkBriefFiles(checkStreams, edgeStreams)
	problems = append(problems, briefProblems...)
	notices = append(notices, briefNotices...)
	// `inputs:` Context field (statusgen/36): the declaration reads, and the
	// literal-path lower bound over each Verify row's Command.
	problems = append(problems, witnessInputsProblems(root, checkStreams)...)
	ph.enter("lint")
	// Split-flag conservation: a child brief may not carry a weaker gate/risk flag
	// than the brief it was split from (splitflags.go). checkStreams is the scoped
	// child set; edgeStreams resolves the parent even when scoping dropped its
	// stream — the same split checkBriefFiles uses for depends:/unblocks:.
	splitProblems, splitNotices := splitFlagProblems(checkStreams, edgeStreams)
	problems = append(problems, splitProblems...)
	notices = append(notices, splitNotices...)
	// §8 spec/scoping-doc lifecycle lint (spec-routing/01, spec/lifecycle-v1.md §8):
	// an approved/routed document missing `**Routes-to:**` is a hard PROBLEM (§8.3);
	// an unclassified `**Status:**` first token is a NOTICE (§8.1); an approved
	// document no brief's sources: dereferences is an advisory owed NOTICE (§8.5).
	// Runs against the FULL house set so citation is evaluated across every brief,
	// and over spec/** + docs/** so a spec doc outside a product scope is still
	// checked. A doc carrying no `**Status:**` header is unclassified/legacy and is
	// IGNORED, never defaulted up to approved (§8.6) — so this never reds a tree
	// whose specs predate the header.
	lifecycleProblems, lifecycleNotices := lifecycleLintChecks(root, streams)
	problems = append(problems, lifecycleProblems...)
	notices = append(notices, lifecycleNotices...)
	// outcome-absent (spec/brief-v1.md §3.2): a brief authored after the outcome
	// line's cutover that names neither a requirement id nor `none` is an advisory
	// NOTICE. Scoped like checkBriefFiles (checkStreams); grandfathered by date.
	notices = append(notices, outcomeAbsentNotices(checkStreams)...)

	// derived-board/04: a hand edit to a board: generated stream README's
	// marker-wrapped Briefs table (its authoring columns) is a PROBLEM, the same
	// single-writer defect as hand-editing STATUS.md (rule 47). Offline, tree-only,
	// scoped to board: generated streams — an unwrapped README is untouched.
	readmeTableProblems, readmeTableNotices := checkReadmeTables(checkStreams)
	problems = append(problems, readmeTableProblems...)
	notices = append(notices, readmeTableNotices...)
	// milestone-support/11: the separate generated milestone region.
	problems = append(problems, checkMilestoneRegions(checkStreams)...)
	// #1250 ordering-gate lint (dependency-graph-design.md §6): flags gate-shaped
	// README/brief prose ("no X before Y", "blocked on", "gated on") whose real
	// ordering prerequisite is encoded in no `depends:`/`unblocks:` edge, so an
	// unencoded gate surfaces as a worklist NOTICE instead of silently dispatching
	// a worker past it. NOTICE severity this phase (§6.3 Phase A) — flips to
	// PROBLEM once `gates:`/`feathers:` exist for authors to reach for.
	ph.enter("ordering")
	notices = append(notices, orderingGateNotices(checkStreams)...)
	ph.enter("lint")
	// Eligibility evaluator could-not-check surface (graph-execution/01 Task
	// item 4): a gates:/feathers: edge (or an unsatisfied depends:) the
	// evaluator cannot resolve offline — an unregistered/unpublished alias, an
	// absent sibling checkout, a forge-backed target — HOLDS the brief; this
	// names the hold on a full lint so a registry or checkout gap that
	// silently held work is visible here, not only in --eligibility/--next-up
	// output. edgeStreams resolves cross-repo refs the same way checkBriefFiles
	// does. Declared source: statusgen/eligibilitycli.go.
	notices = append(notices, eligibilityCouldNotCheckNotices(edgeStreams)...)
	// consumers: routing claims (brief-rule 9). Offline
	// half only: a follow-up naming a brief that does not exist is DISPROVED by
	// the stream tables and is a hard problem; anything needing a diff to settle
	// is a NOTICE here and the gate is `--consumers`, which judges it against the
	// branch's own diff. See consumers.go for why the severities split that way.
	consumerProblems, consumerNotices := consumersCheck(root, checkStreams)
	problems = append(problems, consumerProblems...)
	notices = append(notices, consumerNotices...)
	placeholderProblems, placeholderNotices := checkPlaceholderFiles(checkStreams)
	problems = append(problems, placeholderProblems...)
	notices = append(notices, placeholderNotices...)
	// Same-tag pin lint (derived-board/06 §6): a root's .assay-versions whose
	// artifact lines carry DIFFERENT tags is the mixed-version state (statusgen
	// v1.0.0 next to desk-tools v0.13.0 over one tree) that misreads a v2 board.
	// PROBLEM when the tags differ; a no-op when the file is absent (this repo's
	// own root carries no pin file), so it never reds an un-pinned tree.
	if pinProblem, has := sameTagPinLint(root); has {
		problems = append(problems, pinProblem)
	}
	// Ignored board paths (#2915): a .gitignore rule that makes git refuse the
	// regen job's path-scoped add of STATUS.md or docs/streams fails every push
	// to main. Lint mode only — the regen run itself must still write the board
	// so the commit step can name the rule (boardadd.sh). See boardignore.go.
	if mode == "lint" {
		ignoreProblems, ignoreNotices := boardIgnoreLint(root)
		problems = append(problems, ignoreProblems...)
		notices = append(notices, ignoreNotices...)
	}
	// The per-stream done/ archive checks — a NOTICE for a
	// retired placeholder still at the stream root (archive candidate) and a
	// PROBLEM for any non-done brief/placeholder parked under done/. Additive,
	// outside the tombstone guard (registers.go).
	archiveProblems, archiveNotices := checkArchivedPlaceholders(checkStreams)
	problems = append(problems, archiveProblems...)
	notices = append(notices, archiveNotices...)
	// Stream-LEVEL archive-ready surface (#947): a NOTICE per stream whose every
	// brief is done (and which carries at least one real README-table brief), so
	// the desk sees the whole stream is an archive candidate. Detect, don't
	// auto-flip — the archival itself stays a desk confirmation. Notice-only, so
	// it never changes the exit code; the stream-level counterpart to the
	// retired-placeholder NOTICE above.
	notices = append(notices, streamArchiveReadyNotices(checkStreams)...)
	notices = append(notices, freshnessCheckNotices(checkStreams)...)
	// Numbering-space collisions in docs/brief-rules.md (desk-hardening/05, #54):
	// two branches allocating the same rule number in parallel merge cleanly and
	// leave a citation ("brief-rule 26") that resolves to two different rules. This
	// is the BRANCH-LOCAL half and it says so in its own output: on a branch it can
	// only read that branch's copy, so it sees the collision after main already
	// carries both. `statusgen mergecheck` runs the same detector over the
	// trial-merged tree, which is where it can see it first. NOTICE severity, per
	// mergedstatus.go's precedent — the corpus carried 2 collisions when the check
	// was written. Declared source: statusgen/numberspace.go.
	notices = append(notices, briefRuleNumberNotices(root)...)
	// Merged-PR / status reconciliation (#270): a merge that
	// names <stream>/<NN> in its branch or subject, against a README row still at
	// todo/in-progress, means Next-up is offering work that already landed. NOTICE
	// only this phase — promotion to PROBLEM is a later ruling, after the standing
	// backlog of drifted rows is reconciled. Skipped outright on a tree with no
	// .git (the unconditional NOTICE above already states that caveat); otherwise
	// three-state, with the git read's own error surfaced as could-not-check.
	// deliveryHistory (crossroot.go) also reads every other configured root's
	// merged `Brief:`-trailer PRs: a brief delivered by a PR that merged in
	// another repo is as delivered as one that merged here.
	ownRepo, _ := rootRepo(streams)
	mergedPRs, crossNotices, mergedErr := deliveryHistory(root, ownRepo)
	if !errors.Is(mergedErr, errNoGitForMerge) {
		notices = append(notices, mergedPRStatusNotices(checkStreams, mergedPRs, mergedErr)...)
	}
	notices = append(notices, crossNotices...)
	// Board-honesty phantom-row detector: classify every todo row and surface the
	// ones that pass the freshness gate but are not dispatchable from here
	// (already-merged-unflipped, out-of-repo/dehoused/re-homed deliverables,
	// statusgen-source-elsewhere, deferred-by-gate), so the todo count stops
	// overstating the real dispatchable backlog. NOTICE severity, per the
	// mergedstatus.go precedent one block above — a phantom row is surfaced, not
	// hard-gated, and the git-derived class 1 reuses the same merge read.
	// Declared source: statusgen/boardhonesty.go.
	notices = append(notices, boardHonestyNotices(root, checkStreams, mergedPRs, mergedErr)...)
	// The same classifier, applied to dispatch: a todo row caught on STRONG evidence
	// (a merged `Brief:`-trailer PR, a re-homed pointer row) is held out of Next-up
	// via Brief.PhantomHeld before nextUp() below. Full `streams`, like the
	// sibling-merge mutation, so an out-of-scope stream's row is held on the board
	// that renders it. A failed merge read holds no merged-delivery row (re-homed
	// pointer rows, which need no git, are still held).
	applyPhantomHolds(root, streams, mergedPRs, mergedErr)
	// Sibling-merge-unreconciled (siblingmerge.go): the
	// SEVENTH board-honesty phantom class, wired right after class 1 like the
	// package comment describes, but through its OWN driver rather than
	// classifyPhantom — it needs a live read of ANOTHER repo's checkout,
	// which none of the tree-only classes above carry. Runs over the FULL
	// `streams` (not the scoped checkStreams above) because it also MUTATES
	// each checked-failed TODO row's Brief.MergedInSibling for the Next-up
	// eligibility exclusion (nextup.go) below, and nextUp() itself walks the
	// full set — a scoped mutation here would leave an out-of-scope stream's
	// row un-excluded on the very board that renders it. NOTICE-only,
	// exactly like every other class in this file: never a PROBLEM, never an
	// exit-code change here (severity comes from the eligibility exclusion
	// and the dedicated `phantoms` verb instead). OPT-IN: without
	// --sibling-merge or ASSAY_SIBLING_MERGE=1 no other checkout is read and
	// at most one "not-checked" NOTICE says so (siblingMergeOffNotices).
	if siblingNotices, ran := runSiblingMergeIfOptedIn(streams, root); ran {
		notices = append(notices, siblingNotices...)
	} else {
		notices = append(notices, siblingMergeOffNotices(streams, root)...)
	}
	// Evidence-actor (desk-apps/07, F-verify-self-attest): a `verified`/`done`
	// row is backed only when an ACCEPTED actor — the roster-bound verifier App or
	// a roster-known human — committed at least one line of its `## Evidence`
	// section. Everything else on a verified row is prose the verifying session
	// wrote about itself. The pre-cutover backlog (92 of 141 rows measured
	// unbacked at adoption) stays a NOTICE — arming a PROBLEM against it would red
	// every unrelated PR (the mergedstatus.go precedent, one line above) — but a
	// row THIS BRANCH newly closes to verified/done is no longer backlog, so
	// evidenceActorGate promotes that case to a PROBLEM (verify-integrity/04 item
	// 2), merge-base scoped exactly like unrunGateChecks above. Skipped on a tree
	// with no .git, exactly like the reconciliation above; every other
	// unreachable input reports could-not-check by name rather than clean.
	if !hasNoGitDir(root) {
		ph.enter("evidence")
		eaProblems, eaNotices := evidenceActorGate(root, checkStreams)
		problems = append(problems, eaProblems...)
		notices = append(notices, eaNotices...)
		ph.enter("lint")
	}
	// `repo:` frontmatter validation: form + one-repo-per-
	// root agreement. Runs on the FULL stream set, not the scoped subset — repo
	// ownership is a property of the root, so a product-scoped PR must not be able
	// to hide a conflicting declaration in an out-of-scope stream. Inert when no
	// stream declares a repo:, which is why adding it changes nothing for a repo
	// that has not adopted the field.
	rootRepoName, repoProblems := rootRepo(streams)
	problems = append(problems, repoProblems...)
	// Optional authored `mission:` block (docs/stream-view-contract.md): a
	// present-but-invalid block is a PROBLEM, never silently dropped or
	// replaced by README prose. Inert for streams without the block.
	problems = append(problems, missionProblems(streams)...)
	// Register-integrity check, path-scoped by the CI-supplied --changed set the
	// same way the DAR/product-scope checks already are. With NO --changed set (a
	// full-tree / main-side regen) this is unchanged: every register defect is a
	// hard PROBLEM. With a --changed set (the PR-side gate) a pre-existing defect
	// on a register file the diff never touched demotes to a NOTICE — it is
	// already red on main's own status-regen, which owns it — so one unrelated
	// main-side register defect no longer hard-fails every open PR that touches
	// docs/streams/**. A defect the PR's own diff introduces or touches (that file
	// in the changed set) still fails: the gate keeps its teeth for the case it
	// exists for.
	regProblems, regNotices := registerIntegrityScoped(root, changed)
	problems = append(problems, regProblems...)
	notices = append(notices, regNotices...)
	// REQUIREMENTS register (registers-v1 §6): per-entry shape validation —
	// slug id, the ordered impact axis, the lifecycle, acceptance criteria,
	// typed satisfied-by refs. The paired NOTICE states what is NOT checked:
	// traceability is reserved, so an uncited requirement changes no exit code.
	problems = append(problems, requirementRegisterProblems(root)...)
	notices = append(notices, requirementRegisterNotices(root)...)
	// Requirement TRACEABILITY (registers-v1 §6.5, sdlc/02): the three corpus-wide
	// checks §6.5 deferred as reserved, landed advisory-first (§4.5). orphan-
	// requirement (an accepted requirement no brief cites) and untraced-brief (a
	// forward brief in a `traced:` stream citing nothing) are NOTICEs that never
	// change the exit code; dangling-satisfies (a satisfies: naming an in-repo REQ
	// id no entry defines) is a hard PROBLEM, because the append-only register
	// makes a missing in-repo id a typo or a deleted entry, never legacy debt. Runs
	// on the FULL stream set, never checkStreams: a requirement's satisfying brief
	// may live in any stream, so a product-scoped subset would manufacture false
	// orphans. Pure over the tree, same offline envelope as the register checks.
	problems = append(problems, danglingSatisfiesProblems(root, streams)...)
	notices = append(notices, orphanRequirementNotices(root, streams, time.Now())...)
	notices = append(notices, untracedBriefNotices(streams)...)
	// Operator-load day-file freshness (attention-budget/01): a NOTICE when the
	// mm/40 opmetrics collector has not landed a day-file recently. Silent on a
	// root that has never carried one.
	notices = append(notices, opmetricsStaleNotices(root, time.Now())...)
	// Design-approval gate (sdlc/05, spec/lifecycle-v1.md §4.4): a RISK-GATED brief
	// authored after the cutover may not sit at in-progress-or-later without an
	// approved design-decision record (DR-<slug> under docs/streams/decisions/).
	// Scoped — gate: model all-risks-no briefs are untouched — and grandfathered by
	// authoring date, so the pin bump reds nothing already in flight. The paired
	// NOTICE carries the three-state could-not-check when the register is
	// unreadable. Runs on the product-scoped subset for the gate and reads the
	// register at root. Declared source: statusgen/designgate.go.
	problems = append(problems, designGateProblems(root, checkStreams)...)
	notices = append(notices, designGateNotices(root, checkStreams)...)
	// Deploy transition + DEPLOYS register (sdlc/06, docs/deploy-model.md): a
	// DEPLOY record's precondition — its brief: reference is at least
	// `verified` — plus RUNBOOK record shape and the undrilled-drill-row
	// could-not-check. Declared source: statusgen/deploygate.go.
	problems = append(problems, deployTransitionProblems(root, checkStreams)...)
	notices = append(notices, deployTransitionNotices(root, checkStreams)...)
	// The register field-gutting guard inside registerIntegrityProblems compares
	// against the merge-base with origin/main. When that ref is unresolvable the
	// base falls back to HEAD and already-committed gutting is compared against
	// itself — a silent fail-open. Say so rather than run degraded in silence
	// (review NOTE); advisory, never a hard problem.
	notices = append(notices, registerBaseFallbackNotices(root)...)
	// Channel-conformance sweep (distribution/05): advisory NOTICE per
	// adopter-facing surface still teaching a non-sanctioned acquisition
	// channel, plus an explicit could-not-check line for anything the sweep
	// could not read and an explicit line for every KNOWN-ACCEPTED deviation.
	// Advisory by design — it never changes the exit code — but it always
	// prints a summary, including on a clean run, so "passed" and "did not
	// run" are distinguishable. Declared source: statusgen/channels.go.
	notices = append(notices, channelConformanceNotices(root)...)
	// Human-stamp sole-writer gate: verify-gate-close.yml
	// is the sole permitted writer of human:<name> sign-off stamps in stream-README
	// Verified/Reviewed cells. This --lint rule flags any stamp gained on a PR
	// branch relative to the merge-base with origin/main. Armed only on branches
	// (merge-base != HEAD); inert on main itself. Gated to --lint mode only:
	// in write/check/record modes the gate is not meaningful (there is no PR branch
	// to compare against).
	if mode == "lint" {
		hp, hn := humanStampProblems(root, streams)
		problems = append(problems, hp...)
		notices = append(notices, hn...)
		// Decision-gate hold, layer one (lifecycle-v1 §4.5): a gate: human brief
		// moved to implemented/verified/done, relabelled, or dropped against the
		// merge-base needs a well-formed ruling: link to a comment on its recorded
		// decision issue. Offline; who wrote the comment is layer two's to check
		// (--decision-gate, and the same lane in --corroborate / --close-verify).
		dgp, dgn := decisionGateHoldProblems(root)
		problems = append(problems, dgp...)
		notices = append(notices, dgn...)
		// Stale-issue alarm (methodology-metrics/28): a NOTICE + board line when
		// an open issue has been sitting past the threshold, mirroring the intake-
		// debt alarm applied to issues. OPT-IN: it reads through the run's
		// forgeReader, whose DEFAULT is offline, so a plain --lint starts no
		// process and reaches no network and the line is absent. `--lint --forge`
		// wires the desk-tools-backed reader. Advisory only — never a hard problem.
		// Gated to --lint mode so the STATUS.md regen path stays deterministic.
		if n := openIssueDebtNotice(staleIssueDaysCfg, forgeReaderForRun); n != "" {
			notices = append(notices, n)
		}
		// Drive-plan honesty: PROBLEM a drive-plan .md whose
		// snapshot region has drifted from a fresh render, or that has no manifest
		// beside it. --lint only (the PR gate); STATUS.md-free. Its claim read is
		// this run's own (lintClaims), so without --forge it reads none and stays
		// offline (#3323). Absent docs/roadmap/drives ⇒ inert.
		lintClaimRead := func(r string, s []*Stream) (map[string]bool, ClaimSource) {
			return lintClaims(r, mode, s)
		}
		var dp, dn []string
		if effScope == "" {
			dp, dn = driveRegionLintProblems(root, streams, lintClaimRead, nowFunc())
		} else {
			// Snapshot frontiers use the full board, including rows outside
			// the product-scoped checks above. Hydrate those once per sweep.
			dp, dn = driveRegionLintProblems(root, nil, lintClaimRead, nowFunc())
		}
		problems = append(problems, dp...)
		notices = append(notices, dn...)
	}
	// T9: when origin/main is unresolvable, grandfatheredIDs returns empty and
	// idFormatProblems fires numeric-regression PROBLEMs against every
	// legitimately-landed legacy entry, with messages that do not name the
	// real cause. This NOTICE states it.
	notices = append(notices, grandfatheredBaseFallbackNotices(root)...)
	// The single off-board check — the only NON-BLOCKING problem class. Its
	// inputs are outside the board's own sources (docs/streams/** and CLAUDE.md),
	// which the board never reads, so a disagreement still fails the run but does
	// not suppress generation. What the check inspects is defined by the build
	// (see darSyncCheck's definition); it may be a no-op.
	darProblems, darNotices := darSyncCheck(root, changed)
	offBoardProblems = append(offBoardProblems, darProblems...)
	notices = append(notices, darNotices...)
	attrProblems, attrNotices := attributionProblems(checkStreams)
	problems = append(problems, attrProblems...)
	notices = append(notices, attrNotices...)
	// On-behalf-of principal attribution (multi-principal/01): an App-authored Evidence
	// row with an unrecognised on-behalf-of principal, or with none at all dated at or
	// after principalAttributionCutoverDate (the write path's own landing date), is a
	// hard PROBLEM. A missing-annotation row dated BEFORE the cutover is a NOTICE — no
	// write path existed yet to stamp it (see principalAttributionProblems' comment).
	paProblems, paNotices := principalAttributionProblems(checkStreams)
	problems = append(problems, paProblems...)
	notices = append(notices, paNotices...)
	// Verified-cell / Evidence-runner AGREEMENT (F-verify-self-attest family): a
	// NOTICE per `verified`/`done` brief whose Verified cell credits a runner other
	// than the actor who ran a strict majority of its own Evidence rows — the drift
	// a legitimate Verify-table RE-RUN leaves behind when the register cell keeps
	// naming the original verifier while the re-run stamped the Evidence with the
	// shepherd's identity. NOTICE for the same reason as evidenceActorNotices above
	// (a pre-check backlog, and a residual cross-namespace false-positive); it
	// changes no exit code and weakens no verification-integrity assertion. Offline,
	// tree-only. Declared source: statusgen/verifiedrunneragree.go.
	notices = append(notices, verifiedRunnerDisagreementNotices(checkStreams)...)
	problems = append(problems, verifySectionProblems(checkStreams)...)
	// A pull request that edits a delivered brief's Verify table must carry an
	// acceptance transition (#7870). Inert outside a pull_request event; reads
	// the merge-base board, never the working tree's rows.
	problems = append(problems, verifyEditGuardProblems(root)...)
	// An unterminated `<!--` in a Verify or Evidence section (#1939): the row
	// parsers read past it, a rendered page may hide everything after it, so it
	// is a PROBLEM rather than a silent disagreement between the two views.
	problems = append(problems, unterminatedCommentProblems(checkStreams)...)
	// Reverse-orphan (distribution/13 Task E-a): a README brief ROW whose brief
	// FILE is absent is a phantom brief. checkBriefFiles guards the forward
	// direction (a file with no row); this guards the reverse (a row with no
	// file), which every file-iterating check above is blind to. Three-state: a
	// phantom row is a hard PROBLEM, an unreadable stream dir is a could-not-check
	// NOTICE.
	reverseOrphanP, reverseOrphanN := reverseOrphanProblems(checkStreams)
	problems = append(problems, reverseOrphanP...)
	notices = append(notices, reverseOrphanN...)
	// *-private → do-not-copy publication assertion (distribution/13 Task E-b):
	// a stream directory whose basename matches *-private MUST resolve to a
	// do-not-copy disposition in docs/publication-manifest.yaml, making the
	// naming convention a machine-checked invariant so a private stream can never
	// silently ship to a public tree. Inert where no manifest and no *-private
	// stream exist (e.g. a public repo); three-state otherwise.
	privDoNotCopyP, privDoNotCopyN := privateStreamDoNotCopyProblems(root, checkStreams)
	problems = append(problems, privDoNotCopyP...)
	notices = append(notices, privDoNotCopyN...)
	// Verify row CLASSES (verdict-lane/02): an unknown class is a hard PROBLEM
	// (a row that routes nowhere is exempt from every gate), and a check:ci/check
	// SCRIPTED row on a non-todo brief whose verify.d script is missing or not
	// executable is a hard PROBLEM (a runner cannot re-execute an absent file).
	// A todo brief listing its planned scripts is exempt — see rowclass.go.
	problems = append(problems, verifyRowClassProblems(checkStreams)...)
	// Cluster Verify rows (verdict-lane/07): a `check:cluster` row is run by a
	// pod-side probe. A row that names no probe, or names one no documented probe
	// provides (docs/streams/.pod-probes), routes nowhere and can never be
	// executed — a hard PROBLEM. Inert where no cluster rows exist (e.g. a board
	// with no pod/online verify lane).
	problems = append(problems, clusterRowProblems(checkStreams)...)
	// Reviewer-conspicuity (verdict-lane/02): when THIS PR's diff touches any
	// docs/streams/*/verify.d/** script, raise a conspicuous NOTICE naming each
	// one so the reviewer — the trust anchor for verify scripts, with no freeze
	// rule behind them — assesses the change as executable code, not a docs edit.
	// Inert with no --changed set, exactly like the DAR check.
	notices = append(notices, verifyScriptDiffNotices(changed)...)
	// Unfailable Verify rows: a row whose command is structurally
	// incapable of failing manufactures evidence. Transition-scoped
	// (verify-integrity/03): R1–R10 are a PROBLEM on a closure THIS branch makes
	// and stay a NOTICE on every brief already closed at the merge-base —
	// rewriting a closed brief's Verify table to green the gate is the very
	// falsification the check exists to catch. The strength rules R11–R13 are
	// NOTICEs everywhere (docs/verify-row-strength.md).
	ufProblems, ufNotices := unfailableRowChecks(root, checkStreams)
	problems = append(problems, ufProblems...)
	notices = append(notices, ufNotices...)
	// Fail-first (verify-integrity/03): a closure THIS branch makes must carry,
	// for each risk-bearing Verify row, a `verifyrun --fail-first` witness that
	// reds on the merge-base or an ancestor of it that already holds the brief. See witnessgate.go / failfirst.go.
	ffProblems, ffNotices := failFirstGateChecks(root, checkStreams)
	problems = append(problems, ffProblems...)
	notices = append(notices, ffNotices...)
	// Portability is advisory; existing POSIX rows remain executable records.
	notices = append(notices, verifyPortabilityNotices(checkStreams)...)
	// Missing EXECUTION WITNESS (ground-truth/01, #284): a brief the README
	// calls verified/done whose Evidence carries no record that a Verify row was
	// actually executed. A NOTICE over the inherited corpus: absence alone
	// proves neither non-execution nor closure age, and hand-writing witnesses
	// into closed briefs would manufacture the evidence the witness replaces.
	// New closures are gated separately by witnessAbsenceGateChecks below.
	notices = append(notices, witnessNotices(checkStreams)...)
	// CONTRADICTED status cell (ground-truth/02, #284): a brief the README
	// calls verified/done whose own Evidence carries a witness recording a
	// FAILURE. Distinct from the NOTICE above, and a harder severity on
	// purpose — that one is about a MISSING record (the whole inherited
	// corpus), this one is about a record that says the opposite of the
	// cell. Transition-scoped like unrunGateChecks below: only a closure
	// this branch made is a PROBLEM. See witnessgate.go.
	wgProblems, wgNotices := witnessGateChecks(root, checkStreams)
	// On a fork pull_request run only, the unbound-verifier could-not-check on a
	// brief the diff does not touch is a NOTICE (protectedforkscope.go, #8726).
	pcProblems, pcNotices := scopedClosureProblems(root, checkStreams)
	problems = append(problems, pcProblems...)
	notices = append(notices, pcNotices...)
	problems = append(problems, wgProblems...)
	notices = append(notices, wgNotices...)
	// Missing EXECUTION WITNESS, but only for closures THIS branch makes: a
	// brief flipped to verified/done post-merge-base with no witness for one
	// or more Verify rows is a PROBLEM, not the
	// per-stream NOTICE above the inherited corpus still gets. Reuses the SAME
	// closedAtBase predicate — never a second one. See witnessgate.go.
	waProblems, waNotices := witnessAbsenceGateChecks(root, checkStreams)
	problems = append(problems, waProblems...)
	notices = append(notices, waNotices...)
	ph.enter("links")
	// Dead-link lint. BLOCKING: docFiles(root) is CLAUDE.md plus every
	// *.md under docs/**, so its inputs INCLUDE every stream README and brief
	// file. It is also the only check that catches a README row whose brief file
	// does not exist — see the classification comment above.
	// Declared fixture corpora (fixturecorpus.go). Runs BEFORE the link lint it
	// narrows, so the log reads in the order the reader needs it: what was
	// exempted, then what was checked. One NOTICE per honoured corpus naming the
	// subtree and its file count — an exemption is never silent — and one PROBLEM
	// per marker declared outside docs/streams/<corpus>/, which is inert in the
	// resolver and refused here so the author is told rather than left with a
	// mechanism that quietly does nothing.
	fcProblems, fcNotices := fixtureCorpusChecks(root)
	problems = append(problems, fcProblems...)
	notices = append(notices, fcNotices...)
	docs, docWalkProblems := docFiles(root)
	// An unreadable docs subtree is a could-not-check, not zero problems: surface
	// it so the lint fails instead of passing on a truncated file set
	// (docs/three-state-instrument-rule.md).
	problems = append(problems, docWalkProblems...)
	problems = append(problems, linkProblems(root, docs)...)
	// Identifier dereference (mistake-proofing/02): a backticked TEST or FUNCTION
	// name cited in CLAUDE.md or a brief must resolve against the tree, exactly as
	// a backticked FILE path already must. Lands ADVISORY (NOTICE) —
	// identifierDereferenceFatal gates the flip to a hard PROBLEM once the
	// inherited corpus census is fixed/waived. See linkcheck.go.
	idProblems, idNotices := identifierDereferenceCheck(root, docs)
	problems = append(problems, idProblems...)
	notices = append(notices, idNotices...)
	// Risk×files cross-read (mistake-proofing/01): a brief that declares a path
	// matching the risk-path classifier while answering all four risk questions
	// "no" has a gate DERIVED correctly from wrong INPUTS. Lands ADVISORY (NOTICE)
	// — riskFilesCrossReadFatal gates the flip to a hard PROBLEM. Uses checkStreams
	// (the validated brief set), same scoping as checkBriefFiles. See
	// riskfilescrossread.go.
	crProblems, crNotices := riskFilesCrossRead(checkStreams)
	problems = append(problems, crProblems...)
	notices = append(notices, crNotices...)
	// Verify-row obligation derivation (mistake-proofing/03): derive the typed
	// obligation a brief owes from the SHAPE OF ITS CHANGE (the branch diff, its
	// declared paths, its task prose) and NOTICE each obligation owed-but-absent.
	// Diff-scoped — evaluates only a brief this branch edited; an unavailable diff
	// is could-not-check, never "nothing is owed". Lands ADVISORY (NOTICE) —
	// obligationDerivationFatal gates the flip; the mutation obligation's promotion
	// is mistake-proofing/06. Presence is the control, adequacy stays review (D7).
	// See obligationderivation.go.
	obProblems, obNotices := verifyObligationDerivation(root, checkStreams)
	problems = append(problems, obProblems...)
	notices = append(notices, obNotices...)
	// Register-reference link lint: for every markdown link
	// whose text is F-NN/I-NN, verify target file exists and frontmatter id
	// matches. Bare refs are never checked. BLOCKING for the same reason — it
	// takes the same docFiles(root) superset.
	rp, rn := registerRefProblems(root, docs)
	problems = append(problems, rp...)
	notices = append(notices, rn...)
	ph.enter("lint")
	// Point-quality (I-08): unbacked verified/done
	// rows are a NOTICE, never a hard problem — this is a rendering/
	// visibility gap-closer, not a new lifecycle gate.
	notices = append(notices, qualityNotices(checkStreams)...)
	// UNRUN board state (absorbing F-impl-claims-unproven):
	// a verified/done brief closed over a risk-bearing Verify row that has no
	// completed Evidence row behind it. BLOCKING class — it reads brief files,
	// the same sources the board reads, and it can make a `done` row wrong.
	// Scoped to the TRANSITION: only a closure this branch made is a PROBLEM;
	// the pre-existing backlog surfaces as NOTICEs (see unrun.go's header for
	// why, and why that is not fail-open).
	unrunProblems, unrunNotices := unrunGateChecks(root, checkStreams)
	problems = append(problems, unrunProblems...)
	notices = append(notices, unrunNotices...)
	// Standing-alarm / flood NOTICEs (ISA-18.2): surface
	// findings past the age threshold (and register floods) so the desk/retro sees
	// them without a manual FINDINGS.md scan. Advisory only — never hard problems.
	notices = append(notices, standingAlarmNotices(findings, currentAlarmConfig(), nowFunc())...)
	// Finding→control closure NOTICEs (coder-skills-review/03): surface every
	// recurring-class finding whose bug class has not yet landed a permanent
	// control. Advisory-first — a NOTICE, never a hard PROBLEM, because a hard gate
	// over an unclassified backlog only manufactures false-positives. Resolves a
	// control's `<stream>/<NN>` brief reference against the FULL stream set (not
	// the product-scoped checkStreams) so the control lands regardless of scope.
	notices = append(notices, findingControlNotices(findings, streams, nowFunc())...)
	// Corrective-action effectiveness (iso-9001/03): a resolved finding owes a
	// record of the command that shows its failure mode is gone — PROBLEM when
	// dated on or after effectivenessBoundary, NOTICE before it. The recurring-class
	// path (findingcontrol) escalates in the same change. Presence floor only; each
	// message states that adequacy stays with the reviewer.
	effP, effN := effectivenessClosureMessages(findings, streams)
	problems = append(problems, effP...)
	notices = append(notices, effN...)
	fcP, fcN := findingControlUnfiredMessages(findings, streams)
	problems = append(problems, fcP...)
	notices = append(notices, fcN...)
	// Verification-debt alarm: the Awaiting queue
	// is the throughput valve — fire a NOTICE when depth crosses threshold
	// or exceeds the total done count.
	if n := debtNotice(checkStreams); n != "" {
		notices = append(notices, n)
	}
	// Intake untriaged-age alarm: surface untriaged intake
	// entries past the 3-day threshold. Offline/deterministic — keys on
	// disposition: new only and uses the in-git date frontmatter.
	intakeAlarmResult := IntakeAlarmResult{}
	intakeEntries, intakeErr := loadIntake(root)
	if intakeErr != nil {
		// Best-effort: a broken intake dir produces a diagnostic NOTICE but never
		// a hard failure — the board must still build. Crucially, mark the result
		// Unreadable so the ARTIFACT's intake line reads could-not-check rather
		// than "the front door is clear" — the NOTICE alone went to stderr while
		// the board contradicted it (docs/three-state-instrument-rule.md).
		intakeAlarmResult = IntakeAlarmResult{Unreadable: true, Reason: intakeErr.Error()}
		notices = append(notices, fmt.Sprintf("intake register COULD-NOT-CHECK: %v — the board's intake line reads could-not-check, not a clean front door", intakeErr))
	} else {
		intakeAlarmResult = intakeAlarm(intakeEntries, nowFunc())
		if n := intakeDebtNotice(intakeAlarmResult); n != "" {
			notices = append(notices, n)
		}
		// Surface per-entry bad-date NOTICEs (named ID + offending value) so a
		// typo'd date field never silently exempts an entry from the age alarm.
		notices = append(notices, intakeAlarmResult.BadDates...)
		// Surface decision-needed entries without a decision-issue.
		// Advisory only — the entry may have been flipped moments before the issue
		// is filed, but it must not stay that way.
		notices = append(notices, intakeDecisionIssueNotices(intakeEntries)...)
		// Root-level entry file coexisting with an already-split layout
		// (issue-loop/15): advisory only, names each file that has not yet
		// moved into its disposition subdir.
		notices = append(notices, intakeRootFileNotices(root, intakeEntries)...)
		// Surface scoped→<stream> entries whose target stream was never authored
		// and have aged past the threshold: the intake-desk tier gate only
		// QUEUES stream/brief authoring by flipping the entry — nothing drains the
		// queue, so a flip can dangle indefinitely with no alarm. Advisory only,
		// keyed on the full known-stream set so a target that IS a real stream never
		// fires. Uses `streams` (the full house set), not the product-scoped subset.
		notices = append(notices, intakeScopedUnauthoredNotices(intakeEntries, streams, nowFunc())...)
	}

	// BLOCKING problems short-circuit before the view is built — a broken source
	// set can't produce a meaningful Next-up. Notices still surface. Off-board
	// problems are reported here too, so a run that stops early still lists
	// everything it found (the "which checks ran" property).
	if len(problems) > 0 {
		emitLintNotices(mode, notices)
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "PROBLEM:", p)
		}
		for _, p := range offBoardProblems {
			fmt.Fprintln(os.Stderr, "PROBLEM:", p)
		}
		fmt.Fprintln(os.Stderr, boardProvenanceLine(len(problems)+len(offBoardProblems)))
		finalVerdict(mode, len(problems)+len(offBoardProblems))
		return 1
	}

	// Build the generated view now — this also exercises applyFindings/nextUp/
	// emit, so --lint is a true superset of generation minus the STATUS.md byte
	// compare: a PR that would crash main's post-merge regen fails here instead.
	ph.enter("view")
	applyFindings(streams, findings)
	// The critical tier's reviewer-finding arm reads the same findings (phase 3).
	// Set explicitly every run so a prior invocation's value can never leak in; nil
	// is the inert default. It only takes effect when a drive is active (nextUp).
	activeFindings = findings
	// The stamped-security arm's ratified authority set comes from roster
	// configuration, never a compiled-in identity; unset is an explicit state whose
	// stamps are reported, not silently ignored (drivecritical.go).
	wireCriticalStampAuthorities(scanEffectiveConfig())
	notices = append(notices, criticalStampNotices(streams)...)
	for _, s := range streams {
		rel, _ := filepath.Rel(root, s.Dir)
		s.LastTouch = gitLastTouch(root, rel)
	}
	// Claim filtering answers the board's whole question — "what is unclaimed and
	// dispatchable". When the remote read fails, that answer is NOT available, and
	// the run says so (NOTICE + in-board banner below) instead of quietly emitting
	// the superset as if it had filtered.
	//
	// A plain --lint (no --forge) does NOT read them at all (forge-neutral/18, the
	// reach contract in docs/statusgen-lint-reach.md): the claim read is
	// `git ls-remote --heads origin` — a network round-trip to the forge — and its
	// dead-claim decay starts `gh api graphql` or calls a GitLab API. Offline, the
	// claim set is could-not-check, rendered as itself through the same degraded
	// notice a failed read produces; it never decides the lint verdict (every
	// PROBLEM is counted above, before this line).
	ph.enter("claims")
	claimed, claimSource := lintClaims(root, mode, streams)
	ph.enter("view")
	// Per-brief staleness clock: read each brief's own
	// last recorded transition from the historian so aging measures from the
	// brief's history, not the stream's git touch. A missing/unreadable log just
	// yields an empty map — every brief then falls back to stream LastTouch.
	briefTouch := map[string]time.Time{}
	if entries, err := LoadHistory(filepath.Join(root, filepath.FromSlash(historyRelPath))); err == nil {
		briefTouch = LastTransitionTime(entries)
	}
	// Stale-implemented alarm (F-impl-claims-unproven rec 3): an `implemented`
	// brief with none of
	// its Verify rows corroborated, aged past the threshold. Lives HERE rather
	// than in the check phase because it needs both the historian's per-brief
	// transition times and the git LastTouch fallback, neither of which is
	// populated until this point.
	notices = append(notices, staleImplementedNotices(checkStreams, briefTouch, nowFunc())...)
	// Drive campaign (methodology-metrics/45). Loaded from docs/roadmap/drives/
	// and wired into the nextUp package var BEFORE the board is built. loadDrives
	// NEVER returns an error: an absent directory is inert (byte-identical
	// baseline), and any malformed/expired/over-concurrent manifest degrades to
	// fail-neutral WARN lines here (surfaced as NOTICEs — exit 0, NEVER a PROBLEM;
	// a drive manifest must never be able to freeze the board). nowFunc() is the
	// ONE sanctioned wall-clock input (UTC-day granularity — see drives.go).
	activeDriveSet = loadDrives(root, streams, nowFunc())
	notices = append(notices, activeDriveSet.Warnings...)
	// The claim set travels WITH the record of whether it could be read: the
	// per-stream max-concurrent capping needs the difference between "nothing
	// is claimed" and "we could not look", and nu.Claims is set from the same
	// value rather than by a separate assignment a caller can forget.
	nu := nextUp(streams, ClaimView{Claimed: claimed, Source: claimSource}, briefTouch)
	// Drive anti-Goodhart coverage NOTICEs (a drive covering > threshold of the
	// eligible board self-taxes) surface on --lint too, not only in the artifact.
	notices = append(notices, nu.DriveCoverageNotices...)
	// The main-red arm's could-not-check (no --main-health input while a drive is
	// active) is a NOTICE here and a line on the board — never a silent green.
	if nu.MainRedUnknown != "" {
		notices = append(notices, nu.MainRedUnknown)
	}
	// Honesty gate (brief-44 Verify row 3): a boosted Next-up pick shown without
	// the active-drive banner is a PROBLEM (rc≠0) — the drive term must always be
	// displayed decomposed and attributed. nextUp sets the banner whenever a shown
	// pick is boosted, so this pins that invariant; it is NOT the fail-neutral
	// path (a malformed manifest applies zero boost and so has no boosted pick to
	// gate).
	if dp := driveBannerProblems(nu); len(dp) > 0 {
		emitLintNotices(mode, notices)
		for _, p := range dp {
			fmt.Fprintln(os.Stderr, "PROBLEM:", p)
		}
		fmt.Fprintln(os.Stderr, boardProvenanceLine(len(dp)))
		finalVerdict(mode, len(dp))
		return 1
	}
	// A degraded claim read is announced on stderr AND carried into the emitted
	// board by nu.Claims. --require-claims escalates it to a hard failure for
	// callers that must never dispatch from an unfiltered board.
	if n := claimSource.Notice(nu.Eligible); n != "" {
		notices = append(notices, n)
		if requireClaims {
			emitLintNotices(mode, notices)
			fmt.Fprintln(os.Stderr, "PROBLEM:", "claim filtering could not be established and --require-claims is set: "+claimSource.Reason)
			fmt.Fprintln(os.Stderr, boardProvenanceLine(1))
			finalVerdict(mode, 1)
			return 1
		}
	}
	// Dead-claim decay that could not look is the SECOND way this read goes blind
	// (#1111): a distinct could-not-check line in the run's own output, plus the
	// banner nu.Claims carries into the emitted board. It is NOT folded into the
	// line above — that one says the board is an unfiltered SUPERSET, this one
	// says it is a SUBSET holding real backlog behind corpses, and a reader who
	// confuses them draws the opposite conclusion.
	//
	// Deliberately NOT escalated by --require-claims, and not a PROBLEM: that flag
	// exists for the superset case, where dispatching off the board risks two
	// sessions on one brief. An undecayed claim set is the opposite and is SAFE to
	// dispatch from — it merely hides work. Making it exit 1 would redden every
	// adopter lint that runs without a forge credential (the merge-request half of
	// a GitLab pipeline has none by design), which is the failure mode that trains
	// a desk to ignore its own instrument. The artifact wearing the
	// could-not-check is what makes this three-state; the exit code is not.
	if d := claimSource.DecayNotice(); d != "" {
		notices = append(notices, d)
	}
	// Span-of-control overflow is a WIP-pressure alarm, surfaced as a --lint
	// NOTICE as well as an in-STATUS line.
	if nu.Overflow() {
		notices = append(notices, fmt.Sprintf(
			"Next-up overflow: %d of %d eligible shown, %d held back (%s) — WIP pressure",
			len(nu.Picks), nu.Eligible, nu.HeldBack(), heldBackReason(nu)))
	}
	// Could-not-check on a stream that asked to serialize: report it as its own
	// NOTICE. It is NOT the same condition as the board-wide degraded claim
	// read — that one says the board is a superset; this one says specific
	// streams are being withheld BECAUSE of it.
	if len(nu.SerializedUnknown) > 0 {
		notices = append(notices, fmt.Sprintf(
			"Next-up could-not-check: %d stream(s) declare max-concurrent (%s) but claim filtering did not run — "+
				"in-flight is unknowable, so they are held back to zero rather than offered unserialized",
			len(nu.SerializedUnknown), strings.Join(nu.SerializedUnknown, ", ")))
	}
	// Decision-surface check (the "top-of-Next-up" leg):
	// a gate:human brief PICKED for Next-up while still `todo` is about to be
	// dispatched into its human gate — surface the missing decision issue NOW,
	// before the wait turns invisible. Scoped to actual picks (not the whole
	// todo backlog) so the register is not flooded (review); dispatched/
	// awaiting statuses are covered status-wide in checkBriefFiles.
	notices = append(notices, nextUpDecisionNotices(nu)...)
	emitLintNotices(mode, notices)
	// Off-board problems: reported in full, byte-identical to the
	// blocking path, and they still set the exit code below. Generation is NOT
	// suppressed by them — the banner says so out loud so nobody reads a written
	// STATUS.md as "the run passed".
	if len(offBoardProblems) > 0 {
		for _, p := range offBoardProblems {
			fmt.Fprintln(os.Stderr, "PROBLEM:", p)
		}
		tail := "they do not suppress anything in this mode."
		if mode == "write" || mode == "record" || mode == "write-and-record" {
			tail = "the generated views were regenerated rather than left stale, " +
				"because an off-board failure cannot make the board wrong."
		}
		fmt.Fprintf(os.Stderr,
			"statusgen: %d off-board problem(s) above are outside the board's own sources. "+
				"The run FAILS (exit 1) and they must still be "+
				"fixed — but %s\n",
			len(offBoardProblems), tail)
		fmt.Fprintln(os.Stderr, boardProvenanceLine(len(offBoardProblems)))
	}

	// Awaiting-age: render how long each awaiting row has sat in
	// its current status, from the historian. Best-effort: a missing/unreadable
	// log renders "—" everywhere, never an error — the board must still build.
	var ages map[string]string
	// entered is the RAW per-brief "entered its current awaiting status" time —
	// the same derivation the rendered ages come from, kept unrendered so the
	// per-stream age-at-gate metric can ORDER by it rather than by a display
	// string. A nil map (unreadable historian) is honest: ages render "—", never 0.
	var entered map[string]time.Time
	if hist, err := LoadHistory(filepath.Join(root, filepath.FromSlash(historyRelPath))); err == nil {
		cur := make(map[string]string)
		for _, s := range streams {
			for _, b := range s.Briefs {
				if b.Status == "implemented" || b.Status == "verified" {
					cur[s.Name+"/"+b.Num] = b.Status
				}
			}
		}
		entered = awaitingEnteredAt(hist, cur)
		ages = awaitingAges(hist, cur, nowFunc())
	}
	// Age at the human gate (methodology-metrics/38) — computed OUTSIDE the
	// history guard on purpose: a stream with a brief at the human gate must
	// still appear on the board when the historian could not be read, wearing a
	// "—", rather than vanishing from the section as if nothing were waiting.
	gateAges := oldestHumanGateAges(streams, entered, nowFunc())

	// Drive dashboard render inputs (methodology-metrics phase 4): the active
	// drives' frontier/state plus the git-derived last-regen heartbeat. The
	// heartbeat is deterministic per committed tree (the committed STATUS.md
	// blob's provenance) — no fresh wall-clock read into the board bytes.
	activeDriveStatuses = driveStatuses(activeDriveSet, streams, claimed, nowFunc())
	activeDriveHeartbeat = driveHeartbeatLine(root)

	ph.enter("render")
	leaveRender := perfEnter("render")
	out := emit(streams, findings, nu, ages, gateAges, intakeAlarmResult, briefTouch, rootRepoName)
	leaveRender()
	ph.done()
	if mode == "lint" {
		// The PR-side gate is UNCHANGED: off-board problems still fail --lint,
		// with the same count and the same exit code as before this split. Lint
		// never writes anything, so there was never a write to preserve here.
		finalVerdict(mode, len(offBoardProblems))
		if len(offBoardProblems) > 0 {
			return 1
		}
		return 0 // sources valid + view builds; STATUS.md never read or written
	}
	ph.enter("write")
	if mode == "record" {
		// single-writer append; never reached from --lint. The append happens
		// (the board sources passed every check that reads them), and the run
		// still exits 1 if anything off-board failed.
		if code := recordHistorians(root, streams); code != 0 {
			return code
		}
		if len(offBoardProblems) > 0 {
			return 1
		}
		return 0
	}
	statusPath := filepath.Join(root, "STATUS.md")
	if mode == "check" {
		// The verdict counts DRIFT only — an off-board problem is not drift, and
		// folding it in would print "CHECK: DRIFT 2" over a byte-perfect
		// STATUS.md (reviewer N4). It still sets the exit code below.
		drift := 0
		existing, _ := os.ReadFile(statusPath)
		if string(existing) != out {
			fmt.Fprintln(os.Stderr, staleGeneratedFileMsg("STATUS.md", root))
			drift++
		}
		if rp := checkRegisterViews(root); len(rp) > 0 {
			for _, p := range rp {
				fmt.Fprintln(os.Stderr, "PROBLEM:", p)
			}
			drift += len(rp)
		}
		// A stale binary regenerates a different board, so drift ("this generated
		// file is out of date") is the most direct red a differently-versioned
		// binary produces — stamp which binary reported it (#186).
		if drift > 0 {
			fmt.Fprintln(os.Stderr, boardProvenanceLine(drift))
		}
		finalVerdict(mode, drift)
		if drift > 0 || len(offBoardProblems) > 0 {
			return 1
		}
		return 0
	}
	defer perfEnter("write")()
	if err := os.WriteFile(statusPath, []byte(out), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	fmt.Println("wrote", statusPath)
	if err := writeRegisterViews(root); err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	fmt.Println("wrote register views (INTAKE.md, FINDINGS.md)")
	if len(offBoardProblems) > 0 {
		return 1
	}
	if mode == "write-and-record" {
		return recordHistorians(root, streams)
	}
	return 0
}

// runRoots is the multi-root driver. It runs the SAME
// per-root pipeline (run) once per root, so every check and every derived datum
// — registers, historian, ages, counts, budget, links — comes from that root's
// own tree; nothing is ever computed from roots[0] and applied to the rest.
//
// Ordering: the cross-root pre-pass (duplicate stream names, duplicate repo:
// declarations) runs FIRST, and its blast radius is the COLLIDING roots only.
// Ambiguous ownership makes every downstream number attributable to the wrong
// repo — but only for the roots that actually clash, so those are quarantined
// (announced, and their boards deliberately left untouched) while every
// uninvolved root is boarded normally. Failing all N roots over a clash between
// two of them silently stops regenerating boards that are perfectly well-defined,
// and an un-regenerated board looks exactly as current as a fresh one. The run
// still exits non-zero: a quarantine is a failure, not a warning.
//
// Budget specs resolve PER ROOT: effectiveBudgetSpecs drops the auto-applied
// default when that root has no CLAUDE.md, so a second root without one is not
// red-gated by the first root's convention. An EXPLICIT --budget is honored
// against every root (a caller asking for a check gets it everywhere), never
// against the first one only.
//
// A single root takes the original path verbatim — same call, same verdict
// printing — so 1-arg behavior is byte-identical.
func runRoots(roots []string, mode string, budget []string, changed []string, scope string) int {
	if len(roots) == 0 {
		roots = []string{"."}
	}
	if len(roots) == 1 {
		return run(roots[0], mode, effectiveBudgetSpecs(mode, budget, roots[0]), changed, scope)
	}

	crossProblems, quarantined := crossRootProblems(roots)
	for _, p := range crossProblems {
		fmt.Fprintln(os.Stderr, "PROBLEM:", p)
	}
	if len(crossProblems) > 0 {
		fmt.Fprintln(os.Stderr, boardProvenanceLine(len(crossProblems)))
	}

	// The cross-root problems are part of the ONE verdict line, exactly as the
	// per-root ones are — seeded into the accumulator before the loop so a
	// collision can never be masked by clean roots that follow it.
	total := len(crossProblems)
	verdictAccum = &total
	// Restored on EVERY exit from here, panic included. A panic mid-loop would
	// otherwise leave the accumulator dangling non-nil for the rest of the
	// process, and the next finalVerdict would silently swallow its line instead
	// of printing it.
	defer func() { verdictAccum = nil }()
	exit := 0
	if len(crossProblems) > 0 {
		exit = 1
	}
	covered := 0
	for _, root := range roots {
		// PROBLEM/NOTICE lines carry no root prefix (they are produced deep in
		// the per-check helpers), so the driver frames each root's block. Without
		// this a two-root run prints two undifferentiated streams of findings.
		// Printed BEFORE the root is attempted, so it enumerates configured roots
		// rather than successful ones — hence the coverage line after the loop.
		fmt.Fprintf(os.Stderr, "statusgen: === root %s ===\n", root)
		if quarantined[root] {
			// Named explicitly rather than skipped in silence: the whole point of
			// quarantining is that this root's board is now stale, and a stale
			// board is indistinguishable from a current one by inspection.
			fmt.Fprintln(os.Stderr, quarantinedRootMsg(root))
			continue
		}
		if code := run(root, mode, effectiveBudgetSpecs(mode, budget, root), changed, scope); code != 0 {
			exit = 1
			continue
		}
		covered++
	}
	// Say what was actually covered. The per-root banners above are printed
	// BEFORE each attempt, so on their own they report configured roots, not
	// successful ones — a partially-failed run is otherwise legible only by
	// counting banners against PROBLEM blocks. Worded as "without error" rather
	// than "covered" because run() returns non-zero both for a root it could not
	// load and for a root it read fine and found problems in; this line does not
	// pretend to tell those apart.
	fmt.Fprintf(os.Stderr, "statusgen: %d/%d root(s) completed without error\n", covered, len(roots))
	// Restores printing for the single line below. The deferred reset above is
	// the panic-path safety net, not this.
	verdictAccum = nil
	finalVerdict(mode, total)
	return exit
}

// runGateScores loads streams, computes the historian-backed gate scores for all
// awaiting briefs, and emits them as a JSON array.
// Each row: {brief, score, blockedCount, stream, status}. Sorted by score
// descending. STATUS.md-free — never reads or writes the generated board.
func runGateScores(root string) int {
	// loadHydratedStreams (not bare loadStreams + attachPlaceholders): the
	// gate score reads Brief.Value and Brief.Depends, both of which are
	// hydrated from brief-file frontmatter ONLY as a side effect of
	// checkBriefFiles. Skipping that step made --gate-scores drop the value
	// weight and the unblocks term (issue #266).
	streams, _, err := loadHydratedStreams(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	briefTouch := map[string]time.Time{}
	if entries, err := LoadHistory(filepath.Join(root, filepath.FromSlash(historyRelPath))); err == nil {
		briefTouch = LastTransitionTime(entries)
	}
	gates := gateScores(streams, briefTouch)
	// The root's declared repo, carried on every row so a
	// cross-repo aggregator (deskboard nextup) can attribute a brief to its repo
	// from the DATA rather than from whichever root it happened to invoke. A
	// malformed/conflicting declaration is a hard PROBLEM in --lint; here it just
	// yields "" and the field is omitted.
	repo, _ := rootRepo(streams)
	// JSON rows for deskboard consumption.
	type row = verifyqueue.Row
	rows := make([]row, 0, len(gates))
	for _, g := range gates {
		br := g.Brief
		q := queueFor(g.Stream, &br)
		rows = append(rows, row{
			QueueVersion:      q.Version,
			QueueClass:        q.Class,
			QueueBucket:       q.Bucket,
			QueueOwner:        q.Owner,
			QueueNextAct:      q.NextAct,
			QueueGate:         q.Gate,
			QueueRisk:         q.Risk,
			QueueIrreversible: q.Irreversible,
			QueueValid:        q.Valid,
			QueueWhy:          q.Why,
			Brief:             g.Stream.Name + "/" + g.Brief.Num,
			Score:             g.Score,
			BlockedCount:      g.BlockedCount,
			Stream:            g.Stream.Name,
			Status:            g.Brief.Status,
			Repo:              repo,
		})
	}
	defer perfEnter("render")()
	out, err := json.Marshal(rows)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	fmt.Println(string(out))
	return 0
}

// runClusterPendingQueue loads streams and emits the pod verify runner's
// worklist — the code-verified / cluster-pending briefs (verdict-lane/07) — as a
// JSON array. Read-only and STATUS.md-free, the same discipline as
// runGateScores. Each row carries the brief id, stream, status, repo, the
// cluster probes still pending, the brief's gate, and its completion mode —
// "flip" (gate:model, no risk axis yes) or "evidence-only" (the runner lands
// Evidence and the human signs; clusterCompletion). An empty queue prints `[]`
// and exits 0.
func runClusterPendingQueue(root string) int {
	streams, _, err := loadStreams(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	queue := clusterPendingQueue(streams)
	if queue == nil {
		queue = []clusterPendingEntry{}
	}
	out, err := json.Marshal(queue)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	fmt.Println(string(out))
	return 0
}

// emitNotices prints deduplicated, sorted NOTICE lines to stderr. Notices are
// advisory (exit 0); they never affect the return code.
func emitNotices(notices []string) {
	sort.Strings(notices)
	for _, n := range notices {
		fmt.Fprintln(os.Stderr, "NOTICE:", n)
	}
}

// budgetFlags is a repeatable --budget flag that accumulates "path:maxwords" specs.
type budgetFlags []string

func (b *budgetFlags) String() string { return strings.Join(*b, ", ") }
func (b *budgetFlags) Set(v string) error {
	*b = append(*b, v)
	return nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "__verifyrun-contract-stage" {
		exitProcess(runComparisonStage(os.Args[2:], os.Stdout))
	}
	if len(os.Args) > 1 && os.Args[1] == "lifecycle-preflight" {
		exitProcess(runLifecyclePreflight(os.Args[2:], os.Stdout, os.Stderr))
	}

	// The check:ci network-off sandbox re-executes statusgen as its in-namespace
	// helper (netns.go, issue #1925). Dispatched first: it brings loopback up,
	// proves isolation and execs the row — or refuses — and never returns.
	maybeRunNetnsHelper()

	// `statusgen --version` / `statusgen version` — pure introspection, answered
	// before flag parsing.
	//
	// Recognised as the SOLE argument only: `--version --lint` or
	// `--root . --version` fall through to the flag parser and are a usage error
	// (exit 2), because a version query combined with real work has no defined
	// meaning — do you get the version, the work, or both? Consumers checking a
	// pin invoke it alone, which is the form the pin-check contract needs.
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println(statusgenVersion)
		exitProcess(0)
	}
	// `statusgen --version --json` — the same introspection, machine-readable:
	// the version plus the brief schemas this build supports and the first
	// release of each (briefschemaversions.go). The bare form above stays
	// exactly one line, because pin checks compare it verbatim.
	if len(os.Args) == 3 && (os.Args[1] == "--version" || os.Args[1] == "version") && os.Args[2] == "--json" {
		printVersionJSON()
		exitProcess(0)
	}

	// `statusgen verifyrun` — positional subcommand (like `init` below) that
	// EXECUTES a brief's Verify rows and writes an execution witness into its
	// Evidence section, or audits an existing one (`--check`).
	//
	// Intercepted before flag parsing for the same reason `init` is: it owns its
	// own flag namespace. That matters more here than it does for `init` — the
	// parent parser already has a `--check` and a `--brief`, and verifyrun's
	// mean something else entirely. Sharing them would give one flag two
	// definitions, which is how a caller ends up auditing a witness they meant
	// to write.
	//
	// It is a WRITE-capable, subprocess-spawning sub-command, so it is never run
	// as part of `--lint`: the lint is offline and side-effect-free, and a check
	// that executes arbitrary commands lifted out of a markdown table has no
	// business inside it. `--lint` only NOTICEs the ABSENCE of a witness (see
	// witnessNotices); producing one is always an explicit invocation.
	if len(os.Args) > 1 && os.Args[1] == "withdrawal-audit" {
		exitProcess(runWithdrawalAudit(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `statusgen witnessdigest` — the canonical v2 content digests of a brief at
	// a revision (witnessdigest.go, statusgen/36); read-only, own flag namespace.
	if len(os.Args) > 1 && os.Args[1] == "witnessdigest" {
		exitProcess(runWitnessDigest(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "delivery-bind" {
		exitProcess(runDeliveryBind(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "preview-stamps" {
		exitProcess(runPreviewStamps(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `statusgen receipt` — the consumer-receipt-v1 derivation
	// (consumerreceipts.go, graph-execution/45); read-only, own flag namespace.
	if len(os.Args) > 1 && os.Args[1] == "receipt" {
		exitProcess(runReceipt(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "verifyrun" {
		exitProcess(runVerifyrun(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `statusgen rowread` — the read-only forge lane a Verify row reads through
	// (rowread.go, #4700): a closed set of read kinds over deskread, which holds
	// the credential in its own process. Read-only, own flag namespace.
	if len(os.Args) > 1 && os.Args[1] == "rowread" {
		exitProcess(runRowread(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen verifyclosure` — the READ-ONLY board question "does this tree
	// present a lint-valid `verified` closure for one brief?" (verifyclosure.go).
	// Unlike `verifyrun` it runs nothing and writes nothing; it reads the brief's
	// board row (the Verified stamp) and its Evidence witnesses and answers with an
	// exit code. It owns its own --brief/--root namespace, so — like the
	// subcommands around it — it is intercepted before the parent flag parser.
	//
	// It is never part of `--lint`: the witness-absence half is already a `--lint`
	// NOTICE (witnessNotices/witnessgate.go), and this command exists for the ONE
	// caller that must decide BEFORE a write whether recording `outcome:verified`
	// in the verify-outcomes sidecar is warranted (deskevidence's sidecar gate).
	if len(os.Args) > 1 && os.Args[1] == "verifyclosure" {
		exitProcess(runVerifyclosure(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen evidenceverdict` — the READ-ONLY landing question "may this
	// run's verdict be appended to this brief's Evidence?" (evidenceverdict.go):
	// a non-decisive verdict on a verified or done brief belongs in the outcome
	// record only. deskevidence asks it before any Evidence write.
	if len(os.Args) > 1 && os.Args[1] == "evidenceverdict" {
		exitProcess(runEvidenceverdict(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen verifyflip` — the sanctioned implemented → verified README flip
	// for a gate: model brief, its Verified stamp derived from the recorded strict
	// PASS (verifyflip.go, #2074). Own flag namespace, so intercepted here.
	if len(os.Args) > 1 && os.Args[1] == "verifyflip" {
		exitProcess(runVerifyflip(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen mergecheck` — the MERGE-TIME RE-CHECK (desk-hardening/05, #54).
	// Re-asks "is this branch still correct?" against the TRIAL-MERGED tree rather
	// than the branch's own, which is the only tree that can show a semantic merge
	// collision (see mergecheck.go's header).
	//
	// Intercepted before flag parsing for the same reason `verifyrun` and `init`
	// are: it owns its own flag namespace, and its `--base`/`--head`/`--probe` mean
	// nothing to the parent parser.
	//
	// Never part of `--lint`. The lint is offline and side-effect-free; mergecheck
	// shells out to git, can fetch, and with --exec runs a command over an
	// extracted tree. `--lint` carries only the branch-local NOTICE half
	// (briefRuleNumberNotices), which is explicitly labelled as unable to see a
	// cross-branch collision.
	if len(os.Args) > 1 && os.Args[1] == "mergecheck" {
		exitProcess(runMergecheck(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen shardcheck` — positional subcommand (like `verifyrun` above)
	// that decides whether a brief's declared `parallel-streams:` split may be
	// dispatched to concurrent workers (methodology/43, shardcheck.go).
	//
	// Intercepted before flag parsing for verifyrun's reason: it owns --brief
	// and --root with its own meanings, and it is a DISPATCH-TIME question
	// (does this split collide against the current tree?) rather than a board
	// question, so it has no business inside --lint. --lint validates only the
	// declaration's shape; this validates the plan against the files.
	if len(os.Args) > 1 && os.Args[1] == "shardcheck" {
		exitProcess(runShardcheck(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen phantoms` — positional subcommand (like `mergecheck` above,
	// phantomscli.go) that gives the sibling-merge-
	// unreconciled class a dedicated, exit-code-bearing verb: `--lint` never
	// changes exit code for ANY board-honesty phantom class (severity NOTICE,
	// deliberately — boardhonesty.go), so a CI row or a desk sweep that wants
	// to go red on a checked-failed sibling merge without arming that against
	// the whole board's --lint uses this instead. Intercepted before flag
	// parsing for verifyrun's reason: it owns --root/--class/--sibling-root
	// with its own meanings and reads no STATUS.md, exactly like --eligibility.
	if len(os.Args) > 1 && os.Args[1] == "phantoms" {
		exitProcess(runPhantoms(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen enforcement-status` — the emitter half of mistake-proofing/04.
	// Prints the generated enforcement-status block (the lint's rules and each
	// one's fatal/advisory/not-enforced status) to stdout, from the compiled-in
	// registry. It reads no files and mutates nothing, so — like the subcommands
	// above — it owns no board semantics and is never part of `--lint`. skillslint
	// shells out to it for the block's bytes when it regenerates or byte-diffs the
	// copy in the authoring guidance (enforcementstatus.go's header explains why
	// the source is a declared registry rather than a scraped lint run).
	if len(os.Args) > 1 && os.Args[1] == "enforcement-status" {
		exitProcess(runEnforcementStatus(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen backfill` — the ONE-OFF status-historian replayer
	// (agentic-metrics/03, backfill.go). Walks each stream README's git history,
	// diffs each commit's status table through diffHistory, and PREPENDS the
	// reconstructed pre-seed transitions to docs/streams/.history.jsonl
	// (idempotent on {brief,to,sha}; live rows preserved byte-for-byte).
	//
	// Intercepted before flag parsing for verifyrun's reason: it owns its own
	// --root/--dry-run namespace. Emphatically NOT part of --lint/--record: the
	// lint is offline and side-effect-free, and this shells out to git across
	// the whole history and writes the log. It is a manual, one-time invocation,
	// never wired into CI — the live single-writer path (recordHistory) is the
	// only scheduled writer of the historian.
	if len(os.Args) > 1 && os.Args[1] == "backfill" {
		exitProcess(runBackfill(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen reconcile` — derive each brief's PR-sourced lifecycle cell from
	// the `Brief:` trailer (derived-board/03, reconcile.go). Intercepted before
	// flag parsing for verifyrun's reason: it owns --repo/--offline/--token-file,
	// which mean nothing to the parent parser. It is the ONLY verb that reads the
	// network (ghfetch.go), and only READ-ONLY endpoints; `--offline` makes it
	// tree-only, the arm --lint uses (every PR-derived cell unknown).
	if len(os.Args) > 1 && os.Args[1] == "reconcile" {
		exitProcess(runReconcile(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen outcomes split` — the desk-supervision/24 migration: writes one record file
	// per legacy docs/streams/verify-outcomes*.jsonl line under
	// docs/streams/verify-outcomes/<stream>/, idempotent, `--check` audits without writing.
	// Intercepted before flag parsing for verifyrun's reason: it owns its own
	// --root/--check namespace and is a WRITE-capable subcommand (without --check), so like
	// verifyrun it is never part of --lint.
	if len(os.Args) > 1 && os.Args[1] == "outcomes" {
		exitProcess(runOutcomes(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen regen --readmes` — positional subcommand (derived-board/04) that
	// regenerates the marker-wrapped Briefs table in every board: generated stream
	// README from the brief frontmatter, and — with an online --repo — prints the
	// board-vs-witness drift NOTICEs. STATUS.md stays the default (flags-only)
	// regen's job; this verb only touches stream READMEs.
	if len(os.Args) > 1 && os.Args[1] == "regen" {
		exitProcess(runRegen(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen conform` — positional subcommand (like `verifyrun` above) that
	// validates brief frontmatter against the embedded, machine-readable brief-v1
	// contract (schemas/brief-v1.json) and, with --emit-schema, prints that
	// contract so it is reproducible from any pinned binary (conform.go).
	//
	// Intercepted before flag parsing for verifyrun's reason: it owns --root and
	// --emit-schema. It is READ-ONLY and offline, but it is a DISTINCT surface from
	// --lint (schema contract, not methodology rules) and reports its own
	// three-state exit, so it is a subcommand rather than a --lint leg.
	if len(os.Args) > 1 && os.Args[1] == "conform" {
		exitProcess(runConform(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen patterns --lint [--root DIR]` — validate every
	// spec/workflow-patterns/*.yaml workflow-pattern-v1 file against
	// schemas/workflow-pattern-v1.json and the cross-field MUST rules a schema
	// cannot express (graph-execution/02, patterns.go).
	//
	// Intercepted before flag parsing for conform's reason: it owns --root and
	// its own --lint verb flag, and it is a DISTINCT artifact-class surface
	// (pattern files, not briefs) from the board `--lint`, so it is a subcommand
	// rather than a `--lint` leg — same shape as `conform`.
	if len(os.Args) > 1 && os.Args[1] == "patterns" {
		exitProcess(runPatterns(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `statusgen instance validate --file PATH ...` (graph-execution/09) —
	// validates one workflow-instance-v1 document against its schema, its pattern
	// and the work item's acceptance version (instance.go). A distinct artifact
	// class with its own flags, so a subcommand, like `patterns`.
	if len(os.Args) > 1 && os.Args[1] == "instance" {
		exitProcess(runInstance(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen runtime-resource --lint --adapters FILE [--as-of RFC3339]
	// PATH...` — validate runtime-resource-v1 records against
	// schemas/runtime-resource-v1.json, an adapter registry, and the contract
	// rules a schema cannot express (sdlc/24, runtimeresource.go,
	// docs/runtime-adapters.md). Offline: it reads the files it is given and
	// never contacts an adapter. A distinct artifact class, so a subcommand,
	// same shape as `patterns`.
	if len(os.Args) > 1 && os.Args[1] == "runtime-resource" {
		exitProcess(runRuntimeResource(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen migrate brief-v1-to-v2 [--dry-run] [--root DIR]` — the brief-v1 →
	// brief-v2 flag-day migration (derived-board/06, migrate.go). Intercepted
	// before flag parsing for verifyrun's reason: it owns its own target
	// positional plus --root/--dry-run, and it is a WRITE-capable tree mutation
	// that has no business inside the offline, side-effect-free --lint. It is the
	// executable half of a deskmigrate `statusgen-regen` op.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		exitProcess(runMigrate(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen brief <stream/NN>` — resolve an item key to its file, frontmatter
	// and board row, as JSON (desk-tools/12, briefinfo.go). Intercepted before flag
	// parsing for verifyrun's reason: it owns --root and its own --json/--text, and
	// it takes POSITIONAL keys the parent parser would reject. It is READ-ONLY and
	// offline — a lookup verb that prints what --lint already parses, never a board
	// write — so it is a subcommand rather than a --lint leg.
	if len(os.Args) > 1 && os.Args[1] == "brief" {
		exitProcess(runBriefInfo(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen context discover|recheck|check` — the offline future-state
	// resolver (statusgen/20, context.go). READ-ONLY and offline: it reads only
	// the --snapshot root and the files it names, so it is a subcommand with its
	// own Cobra parser rather than a --lint leg.
	if len(os.Args) > 1 && os.Args[1] == "context" {
		exitProcess(runContext(os.Args[2:], os.Stdout, os.Stderr))
	}

	// `statusgen init` — positional subcommand (like `git init`) that scaffolds the
	// streams structure into a repo. Intercepted before flag parsing so first-run
	// users get the natural `statusgen init` UX; `--root DIR` targets DIR.
	if len(os.Args) > 1 && os.Args[1] == "init" {
		fs := flag.NewFlagSet("init", flag.ContinueOnError)
		var initRoots rootFlags
		fs.Var(&initRoots, "root", "repository root to scaffold")
		dryRun := fs.Bool("dry-run", false, "print what would be scaffolded (paths + bodies) without writing anything")
		forgeFlag := fs.String("forge", "", "which forge's CI half to scaffold: github | gitlab (default: auto-detect from the origin remote; an unrecognised host writes no CI half rather than defaulting to github)")
		if perr := fs.Parse(os.Args[2:]); perr != nil {
			if errors.Is(perr, flag.ErrHelp) {
				exitProcess(0)
			}
			exitProcess(2)
		}
		forge, err := parseForgeFlag(*forgeFlag)
		if err != nil {
			fmt.Fprintln(os.Stderr, "statusgen:", err)
			exitProcess(2)
		}
		// The target may be given as --root DIR or as a single trailing positional
		// (`statusgen init [--dry-run] DIR`); the positional is the natural
		// first-run UX. Exactly one target either way.
		if pos := fs.Args(); len(pos) > 0 {
			if len(initRoots) > 0 || len(pos) > 1 {
				fmt.Fprintf(os.Stderr, "statusgen: init takes exactly one target — a single --root or a single positional DIR, not both/several\n")
				exitProcess(2)
			}
			initRoots = rootFlags{pos[0]}
		}
		// Scaffolding is inherently one-repo-at-a-time; taking the first of
		// several silently would scaffold the wrong tree.
		resolved, err := resolveRoots(initRoots)
		if err != nil {
			fmt.Fprintln(os.Stderr, "statusgen:", err)
			exitProcess(2)
		}
		if len(resolved) > 1 {
			fmt.Fprintf(os.Stderr, "statusgen: init accepts exactly one --root; got %d — scaffold one repo at a time\n", len(resolved))
			exitProcess(2)
		}
		// An explicit --forge wins; otherwise detect from the target's origin
		// remote (runInit does the detection). --dry-run previews either way.
		if forge != forgeUnknown {
			// An explicit --forge is always a resolved forge, so the CI half is
			// written unconditionally (remotePresent=true; host unused).
			exitProcess(runInitForge(resolved[0], forge, true, "", *dryRun))
		}
		exitProcess(runInit(resolved[0], *dryRun))
	}

	// `statusgen newbrief` — the brief-authoring FRONT DOOR (mistake-proofing/05,
	// B1): a generator that emits a lint-clean brief skeleton with the gate DERIVED
	// from the risk answers (refusing a supplied gate, and — non-interactive — an
	// unanswered risk question), the wave DERIVED from the dependencies (refusing a
	// nonexistent one), the INVERSE edge written into each dependency in the same
	// change, and the freshness stamp produced by a fetch it performs (could-not-
	// check on failure, never an invented value). Intercepted before flag parsing
	// for verifyrun's reason: it owns its own --stream/--depends/--risk namespace,
	// and it must NOT be reachable by fallthrough to the default write mode.
	if len(os.Args) > 1 && os.Args[1] == "newbrief" {
		exitProcess(runNewBrief(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}

	// `statusgen lint --check <name>` and `statusgen verify-gate-close --ref <ref>` — the fleet
	// topology contract's registry-resolved verbs (topology.go). Intercepted before flag parsing:
	// each owns its own --root/--check/--ref namespace, and verify-gate-close is a WRITE that must
	// never be reachable by fallthrough to the default regenerate. The whole-corpus gate stays
	// `statusgen --lint`; `lint --check` runs only the named checks.
	if len(os.Args) > 1 && os.Args[1] == "lint" {
		exitProcess(runLintNamed(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "verify-gate-close" {
		exitProcess(runVerifyGateClose(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "acceptance-route" {
		exitProcess(runAcceptanceRoute(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "human-name" {
		exitProcess(runHumanName(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `statusgen checks lint [--root DIR] [FILE...]` — the check-spec-v1 linter
	// (statusgen/54, checkspec.go). Read-only; intercepted before flag parsing.
	if len(os.Args) > 1 && os.Args[1] == "checks" {
		exitProcess(runChecks(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == "milestone-report" {
		exitProcess(runMilestoneReport(os.Args[2:], os.Stdout, os.Stderr))
	}

	// UNKNOWN POSITIONAL SUBCOMMAND — fail closed (#1075).
	//
	// Every genuine positional subcommand (verifyrun, mergecheck, shardcheck,
	// conform, brief, init; plus the sole-argument version/--version handled at
	// the top) has been intercepted above. What remains here as os.Args[1] is either a flag (begins
	// with "-", which the flag parser below owns) or a bare non-flag token — and a
	// bare non-flag token can now only be a misspelled or nonexistent subcommand.
	//
	// The default mode is regenerate, a WRITE. Letting an unrecognised token fall
	// through to it means `statusgen mergcheck` (typo) or `statusgen mergecheck`
	// against a binary too old to have the subcommand runs a tree-mutating
	// regenerate and reports success — the false-green shape
	// docs/three-state-instrument-rule.md forbids: a pass for a question never
	// asked. So we diagnose the unknown token and the valid set to stderr and exit
	// non-zero, writing nothing. Regenerate stays the default only for the
	// genuinely no-positional (flags-only) invocation.
	if len(os.Args) > 1 {
		first := os.Args[1]
		if first != "" && !strings.HasPrefix(first, "-") {
			fmt.Fprintf(os.Stderr, "statusgen: unknown subcommand %q\n", first)
			fmt.Fprintln(os.Stderr, "known subcommands: init, newbrief, checks, verifyrun, verifyclosure, evidenceverdict, verifyflip, mergecheck, shardcheck, conform, brief, context, backfill, reconcile, lifecycle-preflight, regen, migrate, lint, verify-gate-close, acceptance-route, human-name, milestone-report, enforcement-status, phantoms, preview-stamps, version")
			fmt.Fprintln(os.Stderr, "(for the default regenerate, pass flags only — e.g. --root DIR, --check, --lint)")
			exitProcess(2)
		}
	}

	// --root is REPEATABLE: each occurrence adds a root,
	// and the run emits one STATUS.md per root filtered to that root's streams.
	// Omitting it entirely keeps the historical default of ".".
	var roots rootFlags
	// The `(default ".")` is spelled out because flag.Var — unlike flag.String —
	// prints no default in usage output, and the default is unchanged.
	flag.Var(&roots, "root", `repository root (default "."; repeatable — one STATUS.md per root)`)
	checkMode := flag.Bool("check", false, "verify STATUS.md is current instead of writing it; with --auto-flip-model, exit 2 when any candidate is REFUSED or COULD-NOT-CHECK (so a stuck row fails the run visibly)")
	lintMode := flag.Bool("lint", false, "run all checks without reading or writing STATUS.md (defaults --budget to "+defaultBudgetSpec+" unless overridden)")
	defer transitionFlags(flag.CommandLine)()
	forgeMode := flag.Bool("forge", false, "opt in to the forge-backed checks. WITHOUT it statusgen is OFFLINE: it starts no forge process and makes no network call, and every forge-backed check reports could-not-check as itself rather than reading green. WITH it those checks read through the desk-tools `deskread` verb on the forge seam. The default is offline because a check that quietly stopped looking is indistinguishable from one that looked and found nothing")
	lintAuditMode := flag.Bool("lint-audit", false, "30-day check-firing audit (statusgen/01): sample daily commits, tally per-rule PROBLEM/NOTICE firings, flag COLD (0-firing, un-tested) rules as retirement candidates — read-only, advisory, never retires a rule")
	instrumentAuditMode := flag.Bool("instrument-audit", false, "instrument-liveness audit: for every flag declared in statusgen/main.go, report the consumers found by grepping the roots (default: <root>/{.github/workflows,plugins/assay/skills,plugins/assay/scripts,Makefile,tools/desk/cmd}) — WIRED (>=1), COLD (0), or DARK (0 AND declared >30d ago). Read-only, advisory; --lint NOTICEs each DARK flag, nothing is retired. With --json emits {flags:[...]}. --roots overrides the grep roots")
	instrumentRootsFlag := flag.String("roots", "", "--instrument-audit: comma-separated directories to grep for flag consumers (default: the day-one consumer surface under --root); a house root adds its own workflows/skills/tools")
	allowEmptyRootFlag := flag.Bool("allow-empty-root", false, "allow a root whose docs/streams exists but resolves to 0 streams (default: hard PROBLEM, same class as a missing/unreadable docs/streams); with this flag it downgrades to a NOTICE, for a root that has genuinely adopted the methodology but has not authored a stream yet")
	allNoticesFlag := flag.Bool("all", false, "--lint only: list every historical notice (a finding about a record already verified/done at the merge-base) as its own line. By default --lint prints actionable findings plus one bounded per-rule historical total; nothing is removed either way and no PROBLEM or exit code changes")
	diffBaseFlag := flag.String("diff-base", "", "--lint only: make the lint DIFFERENTIAL against this base ref (e.g. refs/remotes/origin/main). Evaluates the register at the merge-base of HEAD and <ref> AND at the working tree, fires PROBLEM only for problems the diff INTRODUCES, demotes pre-existing base-side problems to NOTICE, and promotes an actionable NOTICE the diff introduces on an added or edited brief to PROBLEM (notice ratchet; docs/verify-row-strength.md); always prints a base-vs-diff summary line. Fails safe to a full-strength lint (nothing demoted, ratchet reported could-not-check) when the base cannot be resolved or materialised; a head or base lint that does not complete (a tree statusgen cannot load) stops the run as could-not-check, with no comparison")
	recordBaseFlag := flag.String("record-base", "", "internal, --lint only: the commit whose closed rows count as historical notices (--diff-base sets it on its inner runs)")
	var budget budgetFlags
	flag.Var(&budget, "budget", "word-budget check: relpath:maxwords (repeatable); overrides --lint's default of "+defaultBudgetSpec)
	// --sibling-root (siblingmerge.go): overrides where a
	// registered sibling's checkout lives on this machine, for the
	// sibling-merge-unreconciled detector. Repeatable; also read from the
	// SAME DESK_ROOTS environment variable the desk tools already use
	// (effectiveSiblingRootOverrides). The two together are the operator's
	// allowlist: a sibling named by neither is never read (could-not-check),
	// whatever the tree's registry says.
	flag.Var(&siblingRootFlagValues, "sibling-root", `sibling checkout "<owner>/<repo>=<path>" the sibling-merge-unreconciled detector may read (repeatable; also read from DESK_ROOTS); only repos named here or in DESK_ROOTS are ever read`)
	// --sibling-merge (siblingmerge.go): the opt-in for the sibling read on
	// --lint, the STATUS.md regen, --next-up and --roadmap. Off by default,
	// because DESK_ROOTS is routinely inherited from the environment and the
	// scanned tree's registry would otherwise choose which other local
	// checkouts get read. ASSAY_SIBLING_MERGE=1 (exactly "1") is the env form.
	// `statusgen phantoms --class sibling-merge-unreconciled` needs neither.
	flag.BoolVar(&siblingMergeFlagValue, "sibling-merge", false, "opt in to the sibling-merge-unreconciled sibling read on --lint, regen, --next-up and --roadmap (also ASSAY_SIBLING_MERGE=1); reads only repos named in DESK_ROOTS or --sibling-root")
	writeAndRecord := flag.Bool("write-and-record", false, "regenerate the board and append its status and DORA histories after a successful write (main CI only)")
	recordMode := flag.Bool("record", false, "append brief status transitions to docs/streams/.history.jsonl (main CI only)")
	verifyIssuesMode := flag.Bool("verify-issues", false, "emit JSON for newly-eligible verify-gate (gate:human + verified) briefs")
	existingMarkers := flag.String("existing-markers", "", "file of already-existing verify-gate issue markers (one per line, or raw issue bodies)")
	// Decision issues — self-contained sub-command that emits
	// JSON for gate:human briefs at implemented/verified that lack an open
	// needs-decision issue. Same STATUS.md-free discipline as verify-issues.
	decisionIssuesMode := flag.Bool("decision-issues", false, "emit JSON for newly-eligible needs-decision (gate:human + implemented/verified) briefs")
	decisionMarkers := flag.String("decision-markers", "", "file of already-existing decision-issue markers (one per line, or raw issue bodies)")
	// Authoring-owed issues (spec-routing/01, spec/lifecycle-v1.md §8.5) —
	// self-contained, STATUS.md-free, offline, same discipline as --decision-issues.
	// One JSON issue payload per approved-but-uncited spec/scoping document.
	owedIssuesMode := flag.Bool("owed-issues", false, "emit JSON for approved-but-uncited spec/scoping documents (spec/lifecycle-v1.md §8.5): one authoring-owed issue payload per document with no open owed issue")
	owedMarkers := flag.String("owed-markers", "", "file of already-existing authoring-owed issue markers (one per line, or raw issue bodies)")
	// Drive lifecycle issues (methodology-metrics phase 2) — self-contained,
	// STATUS.md-free, offline. Emits the drive tracking issue + aged operator-act
	// issues + the @operator ping decision as JSON, same discipline as decision-issues.
	driveIssuesMode := flag.Bool("drive-issues", false, "emit JSON for active-drive tracking + aging operator-act issues (methodology-metrics drives phase 2)")
	// Board-freeze watchdog (methodology-metrics phase 4): the INDEPENDENT
	// out-of-band meta-alarm. Reads ONLY the heartbeat's freshness (STATUS.md
	// commit-time / mtime, NEVER content) and fails LOUD past 2× the regen
	// cadence: rc 1 + a BOARD FROZEN alarm + one board-freeze issue payload as
	// JSON. rc 0 = fresh (silent); rc 2 = could-not-check. Does NO board build,
	// so a board-build PROBLEM can neither abort nor silence it.
	watchdogMode := flag.Bool("watchdog", false, "board-freeze watchdog: alarm (rc 1 + JSON issue payload) when STATUS.md freshness exceeds 2× the regen cadence; does NO board build")
	driveMarkers := flag.String("drive-markers", "", "file of already-existing drive-issue markers (tracking/act/ping; one per line, or raw issue bodies/comments)")
	// Drive snapshot: print the `## Drive: <slug>` dashboard
	// section on its own — the same render drivedash writes into STATUS.md, offline
	// and STATUS.md-free — so a drive-plan file can carry a fenced snapshot of the
	// board's own truth. With the boolean --check modifier and a trailing <file>
	// positional it compares that file's region against a fresh render (0 identical,
	// 1 drift, 2 could-not-check). Reuses the existing --check flag; the shipped
	// board-check is untouched.
	driveSnapshotSlug := flag.String("drive-snapshot", "", "print the `## Drive: <slug>` dashboard section (offline, STATUS.md-free); with --check <file> compare that file's drive-snapshot region against a fresh render (exit 0 identical, 1 drift, 2 could-not-check)")
	// Sign-off digest (methodology-metrics/38) — the BATCH view over
	// --verify-issues' per-brief cards: one body listing EVERY brief awaiting a
	// human sign-off, oldest-first, each with its recorded Evidence link. Same
	// STATUS.md-free, fully offline discipline as verify-issues. Surfacing only:
	// it reports, and never closes, flips, or nudges anything.
	signoffDigestMode := flag.Bool("signoff-digest", false, "print the human-gate sign-off digest: every brief awaiting a human sign-off, oldest-first, with Evidence links (exits non-zero with a could-not-check body when its inputs cannot be read — never an empty digest). With --json: a leak-safe aggregate (counts + oldest age only, no brief ids/titles) for the publish pipeline")
	// Issue scanner — self-contained sub-command that reads OPEN
	// issues across the fixed repo set (gh) and WRITES a placeholder brief per
	// unhandled one. Never invoked by --lint (no network dependency on the offline
	// gate); never pushes or mutates GitHub issues (read-only there).
	scanIssuesMode := flag.Bool("scan-issues", false, "emit placeholder briefs for unhandled OPEN issues across the fixed repo set (reads gh; writes files, never STATUS.md)")
	scanJudgments := flag.String("judgments", "", "with --scan-issues: a file of recorded intake judgments (intake-handoff-v1, JSON lines); the scan publishes each placeholder's latest recorded judgment as <stem>.handoff.json and sets its handoff keys. Absent file: the scan runs as without it")
	scanTarget := flag.String("scan-target", "", "with --scan-issues --judgments: the owner/repo this scan's delta is committed to. Free text in a judgment is published only when this repo is marked private in the roster AND the root's one origin push address is that repository's plain https or ssh address on the forge's own host (an SSH host alias, another host or a non-default port counts as public); absent, the root counts as public")
	scanDryRun := flag.Bool("dry-run", false, "with --scan-issues / --transcribe-scan / --auto-flip-model: list what WOULD happen without writing (the --transcribe-scan `--check` surface)")
	// --transcribe-scan is the SAME-REPO scan transcriber (scan-lane/01, R-7): it
	// re-derives the issue-loop placeholder delta for the home repo directly on the
	// candidate tree, gated by the R-7 clause-1 trust predicate and enactment gate.
	// It ships INERT — it evaluates no clause until R-7's sign-off resolves. Unlike
	// --scan-issues it is a SERVER-SIDE lane, so it is NOT forced file-only: it reads
	// the roster from the CI transport when in Actions (scanClassForMode's default
	// branch), exactly like every mode except --scan-issues. --dry-run is its
	// no-write "--check" surface.
	transcribeScanMode := flag.Bool("transcribe-scan", false, "same-repo scan transcriber (R-7): re-derive the issue-loop placeholder delta on the candidate tree behind the clause-1 trust predicate + enactment gate; INERT until R-7 is signed. --dry-run = --check")
	// --transcribe-verdict is the VERIFY VERDICT transcriber (verdict-lane/03, R-6):
	// it sweeps open verifier-authored verdict issues and lands the byte-bounded R-6
	// delta (Evidence appends + model-tier status flips) on the candidate tree behind
	// the full clause battery — authorship (cl.1), RS256 signature + body-edit
	// timeline (cl.2), byte-bounds + irreversible/human-stamp refusal (cl.4–5),
	// check:ci network-off re-execution (cl.6), the cl.9 flood tripwire and the cl.10
	// main-health hold — and the R-6 enactment gate. It ships INERT: it evaluates no
	// clause until R-6's sign-off resolves. Like --transcribe-scan it is a server-side
	// lane (not forced file-only) and --dry-run is its no-write "--check" surface.
	transcribeVerdictMode := flag.Bool("transcribe-verdict", false, "verify verdict transcriber (R-6): land the Evidence-append + model-tier-flip delta from signed verifier verdict issues on the candidate tree behind authorship + RS256 signature + check:ci re-execution + the enactment gate; INERT until R-6 is signed. --dry-run = --check")
	verdictPubkey := flag.String("pubkey", "", "--transcribe-verdict: verifier public-key PEM path; falls back to the ASSAY_VERIFIER_PUBKEY variable (PEM or base64-of-PEM)")
	// --transcribe-scan-delta is the CROSS-REPO scan-delta transcriber
	// (the house-private brief, R-7 clause 4): it sweeps open issues on the home
	// repo for a scan-delta payload block signed with the issue-loop role key
	// (deskverdict --key issue-loop), verifies it under the SAME R-7 enactment
	// gate as --transcribe-scan, and lands the cross-repo placeholder delta
	// behind the full clause-4 battery — container author (an identity fact),
	// role-declared RS256 signature, body-unedited timeline, per-entry API
	// re-check where readable, and same-repo-entry refusal. It ships INERT: it
	// evaluates no clause until R-7's sign-off resolves, and it adds NO second
	// arming path. --dry-run is its no-write "--check" surface.
	transcribeScanDeltaMode := flag.Bool("transcribe-scan-delta", false, "cross-repo scan-delta transcriber (R-7 cl.4): re-derive the cross-repo placeholder delta from signed issue-loop-role scan-delta issues behind the clause-4 battery + the SAME R-7 enactment gate as --transcribe-scan; INERT until R-7 is signed. --dry-run = --check")
	scanDeltaPubkey := flag.String("scan-delta-pubkey", "", "--transcribe-scan-delta: issue-loop public-key PEM path; falls back to the ASSAY_ISSUE_LOOP_PUBKEY variable (PEM or base64-of-PEM)")
	closeVerifyID := flag.String("close-verify", "", "flip <stream>/<NN> verified→done with a human:<name> sign-off (refuses if not verified/gate:human)")
	// Model-path auto-flip (methodology-metrics/39). The gate:human counterpart
	// is --close-verify above, and the two never meet: this mode's candidate
	// filter is `gate: model` and nothing else. There is deliberately NO
	// companion flag that skips the SHA corroboration — see autoflip.go.
	autoFlipModelMode := flag.Bool("auto-flip-model", false, "flip gate:model briefs verified→done from the reviewer App's APPROVED review at the merged head (records PR#+SHA; refuses on any SHA mismatch; never touches gate:human)")
	registerLinksFlag := flag.Bool("register-links", false, "backfill: rewrite bare F-NN/I-NN tokens in brief files to linked form")
	span := flag.Int("span", defaultSpanOfControl, "Next-up span-of-control cap: max items shown (default 20 — agent-worked queue, not the human EEMUA-191 7±2)")
	overflowT := flag.Int("overflow-threshold", -1, "eligible-brief count above which Next-up flags overflow; <0 = same as --span")
	mainHealthFlag := flag.String("main-health", "", "the INJECTED main-health input for the drives critical tier's main-red arm: `green`, or `red:<owner/repo#N>[,...]` naming the issue(s) tracking the red main. statusgen never reads live CI; omit the flag and the arm reports could-not-check (named on the board while a drive is active), never a silent green")
	roleClaimsFlag := flag.Bool("role-claims", false, "read claims through deskgit as the bound desk role; never fall back to ambient Git")
	requireClaimsFlag := flag.Bool("require-claims", false, "fail (exit 1, nothing written) instead of emitting a degraded board when the origin claim read fails")
	// FINDINGS alarm-KPI knobs (ISA-18.2). Standalone
	// block so sibling statusgen flag PRs merge trivially.
	alarmsMode := flag.Bool("alarms", false, "print FINDINGS alarm KPIs (rate, standing-alarm age, flood) and exit")
	standingAge := flag.Int("standing-age-days", defaultStandingAgeDays, "standing-alarm age threshold in days (default ~1 retro-cycle)")
	flood := flag.Int("flood-threshold", defaultFloodThreshold, "active-unresolved finding count above which the register floods (ISA-18.2)")
	// Methodology metric emitters retained after the oss-replacement/06 DevLake
	// split (Ian ruling #1213, DevLake feeds INTO the retained roadmap pages).
	// The standalone commodity DORA/velocity/code-efficiency CLI surface
	// (--dora/--dora-series/--trend/--code) was removed; the grouped-DORA core
	// the roadmap consumes lives in roadmapdora.go. --autonomy/--issues/--cynefin
	// are newer methodology modes and are retained. Shared knobs
	// (--since/--json/--series/--weekly/--daily/--history) are declared once here.
	// BACK-COMPAT NOTE: --dora and --trend were later re-added below as aliases
	// (--trend == --verif-backlog; --dora re-emits the retained grouped-DORA core)
	// because the pinned daily-harvest/v0.1.0 collector still calls them; --dora-series
	// and --code stay removed (no caller). See the alias block after --history.
	verifBacklogMode := flag.Bool("verif-backlog", false, "roll the status-transition log up into the awaiting-verification backlog curve (impl+verif standing count over time; does not read/write STATUS.md)")
	autonomyMode := flag.Bool("autonomy", false, "emit the step-3 adoption-ladder gauges (autonomy ratio ×2 variants, token efficiency, deterministic-gate share) as a system; reuses --since / --json; diagnostic, never a target or per-person scorecard")
	ladderMode := flag.Bool("ladder", false, "emit the adoption-ladder POSITION indicator (mm/42): one computed step 0–4 from behavioral axes (autonomy ratio, gate share, dispatch autonomy, token efficiency) + the binding-constraint axis; degrades to an explicit 'unmeasured range' (never a silent zero) when the private mm/40 opmetrics day-file is absent, so it ships publicly; reuses --since / --json; diagnostic, never a target or per-person scorecard")
	issuesMode := flag.Bool("issues", false, "emit issue metrics (counts, age/sitting-time, internal-vs-external, by-raising-desk) as a system; diagnostic, not a target")
	selfImprovementMode := flag.Bool("self-improvement", false, "with --issues: emit the self-improvement metric (self-healed vs human-touched among resolved issues + the rate, by-touch-type breakdown); reuses --json/--series/--team-logins; diagnostic, not a target")
	staleIssueDays := flag.Int("stale-issue-days", defaultStaleIssueDays, "--issues/--lint: age in days past which an open issue trips the stale-issue alarm (default 7)")
	teamLogins := flag.String("team-logins", "", "--issues/--self-improvement: extra comma-separated team/internal logins beyond the roster trusted logins + bots")
	cynefinMode := flag.Bool("cynefin", false, "classify active work by Cynefin domain (clear/complicated/complex/chaotic): distribution, drift, and a Disorder list of untagged briefs; reuses --json / --weekly / --daily (does not read/write STATUS.md)")
	doraJSON := flag.Bool("json", false, "machine-readable JSON output. With --lint it prints the deterministic notice report (per-rule and per-status counts, actionable and historical partitions, could-not-check states) on stdout in place of the LINT: line. Also used with --issues / --autonomy / --ladder / --cynefin / --bottleneck / --intake-debt / --intake-exits / --eligibility / --coverage")
	doraSeries := flag.Bool("series", false, "time series (per-period buckets) instead of a single aggregate. Used with --issues")
	since := flag.String("since", "", "period start (YYYY-MM-DD) for --verif-backlog / --autonomy / --ladder / --issues")
	weekly := flag.Bool("weekly", false, "bucket by ISO week (default) for --verif-backlog / --cynefin")
	daily := flag.Bool("daily", false, "bucket by day for --verif-backlog / --cynefin")
	historyPath := flag.String("history", "", "history log path (default docs/streams/.history.jsonl, relative to --root) for --verif-backlog")
	// BACK-COMPAT ALIASES (v0.14.0 regression fix). The pinned daily-harvest/v0.1.0
	// collector still shells out to `statusgen -dora` and `statusgen -trend`, which
	// v0.14.0 removed — so daily-harvest dies on "flag provided but not defined" for
	// every consumer. Re-add both so old callers work unchanged; the new flags stay
	// primary.
	//   --trend  == --verif-backlog: the historian roll-up runTrend was renamed
	//               runVerifBacklog (same signature, same awaiting-verification
	//               backlog curve). A pure alias.
	//   --dora   emits the grouped-DORA core (roadmapdora.go/computeDoraGrouped) that
	//               survived the DevLake split (Ian #1213). The standalone DORA CLI
	//               was removed; --dora is re-exposed over the retained computation
	//               (see doracli.go), reusing --since / --json.
	doraMode := flag.Bool("dora", false, "back-compat alias (daily-harvest/v0.1.0): emit grouped-DORA metrics (per-stream throughput+instability) from the historian; the standalone DORA CLI moved to DevLake (Ian #1213). Reuses --since / --json / --by")
	doraBy := flag.String("by", "stream", "--dora grouping dimension: stream | goal")
	doraTimingMode := flag.Bool("dora-timing", false, "emit the recorded DORA-timing aggregate (change_lead_time + time_to_restore, p50/p90 in hours) from docs/streams/.dora-timing.jsonl; an honest could-not-check (never a fabricated 0) for an empty window. Reuses --since / --until / --json")
	doraTimingUntil := flag.String("until", "", "period end (YYYY-MM-DD, exclusive) for --dora-timing; default now")
	// --dora-json is the INTERNAL full-DORA feed emitter (dorajson.go): the frozen
	// publish-contract shape over the retained grouped core + the recorded timing
	// substrate. It is NOT a revival of the removed standalone DORA CLI, and it is
	// distinct from --dora, which keeps emitting the grouped back-compat shape its
	// pinned consumer expects. It emits only the metrics this project sources
	// itself; deployment frequency comes from the external platform.
	doraJSONMode := flag.Bool("dora-json", false, "emit the frozen full-DORA publish feed (change_lead_time + change_failure_rate + time_to_restore) as JSON on stdout; deployment frequency is sourced externally and is not emitted. Honest could-not-check, never a fabricated 0. Reuses --since / --until, capped by --dora-limit")
	doraJSONLimit := flag.Int("dora-limit", defaultDoraJSONLimit, "result cap on each recorded timing series read by --dora-json; past it the most recent records in the window are aggregated and the metric is marked partial")
	trendMode := flag.Bool("trend", false, "back-compat alias for --verif-backlog (daily-harvest/v0.1.0): roll the status-transition log up into the awaiting-verification backlog curve. Reuses --since / --daily / --weekly / --history")
	// --roadmap: the internal roadmap-deck overview + per-stream pages. RETAINED
	// (Ian ruling #1213): DevLake feeds INTO these pages; the grouped-DORA tile
	// they render is computed in roadmapdora.go.
	roadmapMode := flag.Bool("roadmap", false, "render the roadmap deck overview page (docs/reports/roadmap/index.html)")
	// Cadenced roadmap artifacts (statusgen/13): with --roadmap, re-render the
	// same deck skeleton over a CLOSED window — weekly (prior ISO week) | monthly
	// (prior calendar month) — to docs/reports/<cadence>/<window>/. Empty = the
	// point-in-time --roadmap, unchanged.
	cadenceMode := flag.String("cadence", "", "with --roadmap: render a closed-window artifact — weekly (prior ISO week) | monthly (prior calendar month) — to docs/reports/<cadence>/<window>/; empty = point-in-time --roadmap")
	// Consumer corroboration is offline and STATUS.md-free. The separate
	// human-stamp corroboration mode below is forge-backed.
	consumersMode := flag.Bool("consumers", false, "corroborate the consumers: routing claims of the briefs this branch touches against its own diff (exit 1 = a claim is DISPROVED, 2 = the diff could not be taken)")
	consumersDelivery := flag.String("delivery", "", "--consumers: immutable full delivery commit SHA; requires --brief and --base set to its first parent; evaluates delivered claims and tree, never the working tree")
	consumersBase := flag.String("base", remoteMainRef, "--consumers: base ref for the three-dot diff; with --brief and no --base/--delivery, a brief outside the diff needs a committed Verification-Table marker or a unique Brief trailer delivery. For post-merge checks pin --delivery and its first-parent --base")
	consumersBrief := flag.String("brief", "", "brief ID (<stream>/<NN>); optional for --consumers, required for --coverage-replay-at")
	corroborateMode := flag.Bool("corroborate", false, "check human:<name> stamps against PR reviews/comments for corroboration (requires --pr)")
	corroboratePRs := flag.String("pr", "", "comma-separated PR numbers (required with --corroborate; with --decision-gate, the PRs to judge)")
	corroborateRecord := flag.String("ruling-record", "", "with --corroborate instead of --pr: corroborate ONE decision record (repo-relative docs/streams/decisions/<name>.md) through its ruling: link, outside any PR (exit 0 = corroborated, 1 = not, 2 = could-not-check)")
	rulingBrief := flag.String("ruling-brief", "", "with --ruling-record (required there): the repo-relative gate: human brief the ruling must rule on — the ruling comment's decision issue must carry the brief's decision-gate marker and the comment must name the brief")
	decisionGateMode := flag.Bool("decision-gate", false, "the decision-gate hold, both layers (lifecycle-v1 §4.5): refuse a gate: human brief moved to implemented/verified/done, relabelled, or dropped without a human ruling on its decision issue. Needs --pr <N> or --decision-gate-base <rev>")
	decisionGateBase := flag.String("decision-gate-base", "", "with --decision-gate: judge the working tree against this local revision (e.g. HEAD, for an uncommitted landing) instead of a PR's merge-base")
	// Daily factory-floor bottleneck report: per-stage
	// WIP + dwell, constraint location, shift detection, prescribed ToC action.
	// Self-contained diagnostic sub-command — never reads or writes STATUS.md.
	bottleneckMode := flag.Bool("bottleneck", false, "emit the daily factory-floor bottleneck report (per-stage WIP + dwell, constraint, shift, action). With --json: a side-effect-free machine-readable emitter (no dated file written) for the publish pipeline")
	bottleneckOut := flag.String("bottleneck-out", "", "with --bottleneck: write the dated report file to this directory instead of <root>/docs/reports/factory-floor/, so the report runs on a read-only --root. Shift detection still reads the prior reports under --root. Empty = the default location, unchanged. Ignored with --json, which writes no file")
	intakeHandoffsMode := flag.Bool("intake-handoffs", false, "emit versioned intake handoff companions and classification-needed legacy entries; v1 exits unchanged")
	intakeExitsMode := flag.Bool("intake-exits", false, "emit the intake register's intake-exit-v1 records (spec/intake-exit-v1.md): with --json, one JSON line per triaged entry that maps to an exit AND carries a complete triage stamp, then a {stamped, unstamped, unmapped} summary line. Could-not-check (exit 6) when no intake register exists")
	intakeDebtMode := flag.Bool("intake-debt", false, "emit the intake front-door debt aggregate (untriaged count, over-threshold, oldest age). With --json: a leak-safe counts-only object for the publish pipeline (no entry ids/dates)")
	// Brief-flow metrics (statusgen/07): the AssayScore (statusgen/08) input
	// family. Every one is a self-contained sub-command (STATUS.md-free),
	// reuses --since/--until/--json, and emits a three-state `state` field.
	throughputMode := flag.Bool("throughput", false, "emit weighted brief throughput (effort-point sum of to:\"done\" historian transitions, S=1/M=3/L=8), issue-loop segmented from authored streams. Reuses --since / --until / --json")
	leadtimeMode := flag.Bool("leadtime", false, "emit authored->done lead time (median + p85, with n) per S/M/L size bucket. Reuses --since / --until / --json; --by-size selects the (currently only) per-size breakdown")
	leadtimeBySize := flag.Bool("by-size", false, "--leadtime: break the lead-time distribution down by S/M/L (currently the only supported --leadtime shape; the flag is accepted for forward compatibility with an aggregate-only mode)")
	flowEfficiencyMode := flag.Bool("flow-efficiency", false, "emit touch/(touch+wait) flow efficiency from historian dwell (in-progress = touch; todo/implemented/verified = wait) — a proxy pending a real work-start event; could-not-check under thin data. Reuses --since / --until / --json")
	// --flow (graph-execution/07): the scheduling-vs-service split the
	// bottleneck/flow-efficiency proxies cannot answer — eligible-to-start
	// delay, active work time, external wait, verification time — plus
	// ci_slot_saturation and gate_catch_override. Reuses --since / --until /
	// --json / --forge; never contacts the network unless --forge is set.
	flowMode := flag.Bool("flow", false, "emit the flow-instruments report (graph-execution/07): per-brief eligible-to-start / active-work / external-wait / verification durations, fleet medians, ci_slot_saturation and gate_catch_override, with an environment stamp. Reuses --since / --until / --json / --forge / --ci-hours-per-day. Exit 0 only once every source was read; 3 when ci_slot_saturation or gate_catch_override is could-not-check")
	ciHoursPerDay := flag.Float64("ci-hours-per-day", 0, "--flow: available CI wall-clock hours per day, the ci_slot_saturation divisor. Absent (0 or unset) ⇒ could-not-check, never an invented number")
	firstPassYieldMode := flag.Bool("first-pass-yield", false, "emit first-pass yield: the share of to:\"done\" briefs, linked to their merged PR via the Brief: trailer, merged with 0 CHANGES_REQUESTED, no VERIFY:FAIL, and no unresolved finding naming them. Reuses --since / --until / --json; reads gh")
	reviewReworkMode := flag.Bool("review-rework", false, "emit the CHANGES_REQUESTED rounds/PR distribution over brief-linked merged PRs, from the full (un-laundered) reviews array. Reuses --since / --until / --json; reads gh")
	decisionLatencyMode := flag.Bool("decision-latency", false, "emit the needs-decision queue's latency (created->closed, p50/p90 hours) + live WIP + oldest-open age. Reuses --since / --until / --json; reads through the desk-tools `deskread` verb")
	netFlowMode := flag.Bool("net-flow", false, "emit per-stream net flow (historian arrivals - completions in the window) plus a live stall flag (active ∧ backlog>0 ∧ no transition >=14d). Reuses --since / --until / --json")
	assayScoreMode := flag.Bool("assayscore", false, "emit the composite AssayScore (statusgen/08): geometric mean of the four 0–100 sub-scores (Speed/Flow/Quality/Value) rolled up from the brief-flow metrics, always published with its four sub-scores + raw inputs + baseline_window. A could-not-check dimension is excluded (never coerced to 0) and the composite is flagged `incomplete`. Reuses --since / --until / --json; Quality reads gh, Value reads through the desk-tools `deskread` verb")
	launchMode := flag.Bool("launch", false, "print launch-readiness rollup — transitive depends: of the go-live gate (assay-launch/05) with live status (never reads/writes STATUS.md)")
	// Per-release requirement traceability rollup (sdlc/02): per requirement, its
	// acceptance criteria, the briefs that name it, each brief's status + Evidence,
	// and a three-state per-requirement verdict (satisfied | partial |
	// could-not-check). An INPUT to --export-evidence (sdlc/08), never a second
	// bundler. Read-only, STATUS.md-free, offline. Reuses --since / --json.
	requirementsRollupMode := flag.Bool("requirements-rollup", false, "emit the per-release requirement traceability rollup: per requirement its acceptance criteria, the briefs that name it, each brief's status + Evidence, and a three-state verdict (satisfied | partial | could-not-check). Reuses --since / --json; reports what was authored, not measured (registers-v1 §6.4)")
	launchTarget := flag.String("launch-target", "assay-launch/05", "target brief for --launch (default assay-launch/05)")
	// Evidence-bundle export (gtm/05): deterministic tarball of briefs, registers,
	// and Evidence blocks in a date range, with a generated manifest.json.
	// Takes two positional args <from> <to> (YYYY-MM-DD) and requires -o <path>.
	// -o is parsed from flag.Args() because positional args stop flag parsing.
	exportEvidenceMode := flag.Bool("export-evidence", false, "export an evidence bundle tarball for the given date range (positional <from> <to>; -o <path>; optional -generated <RFC3339> for byte-reproducible output)")
	// Release-keyed audit-pack export (sdlc/08): a sibling of --export-evidence
	// keyed on a release tag (docs/release-notes/<tag>.md) rather than a date
	// range — "show me everything behind release Y", walking
	// release -> brief -> requirement -> Evidence/review verdict. Reuses
	// writeEvidenceBundle's manifest.json shape verbatim (auditpack.go);
	// -o and -generated are declared as ordinary flags (unlike
	// --export-evidence's manual flag.Args() scan) because this mode takes no
	// positional argument to stop flag parsing early.
	exportAuditPackMode := flag.Bool("export-audit-pack", false, "export a release-keyed audit pack: manifest.json (identical shape to --export-evidence) plus audit-pack-report.json, a per-requirement chain of briefs/PR/review verdicts for --release <tag> (docs/release-notes/<tag>.md). Requires -release and -o; optional -generated <RFC3339> for byte-reproducible output")
	auditPackRelease := flag.String("release", "", "--export-audit-pack: the release tag to scope the pack to (resolved against docs/release-notes/<tag>.md)")
	auditPackOutput := flag.String("o", "", "--export-audit-pack: output tarball path")
	auditPackGenerated := flag.String("generated", "", "--export-audit-pack: optional RFC3339 manifest timestamp for byte-reproducible output")
	// Derived graph export (landscape-followups/06): read-only DOT/JSONL of the
	// typed brief/finding/intake/issue graph, emitted from the existing parse
	// tree. No new store; never reads or writes STATUS.md or any register view.
	graphMode := flag.String("graph", "", "export the derived brief/finding/intake/issue graph in \"dot\" (Graphviz) or \"jsonl\" (one node/edge object per line) form; read-only, deterministic, never touches STATUS.md")
	// Gate-score emitter: JSON for deskboard consumption.
	gateScoresMode := flag.Bool("gate-scores", false, "emit awaiting-queue gate scores as JSON (brief, score, blockedCount, stream, status, repo, plus the versioned queue* classification: queueVersion, queueClass, queueBucket, queueOwner, queueNextAct, queueGate, queueRisk, queueIrreversible, queueValid, queueWhy)")
	// Next-up (DISPATCH queue) emitter: JSON for deskboard consumption. Distinct
	// population from --gate-scores — the same claim-filtered, capped nextUp()
	// selection the STATUS.md board shows (todo/in-progress, unclaimed, eligible),
	// plus the held-back decomposition. Reuses --span / --overflow-threshold /
	// --require-claims.
	nextUpMode := flag.Bool("next-up", false, "emit the DISPATCH queue as JSON: the claim-filtered, capped Next-up selection (todo/in-progress, unclaimed, eligible) plus the held-back decomposition (eligible/shown/heldByStreamCap/heldBySpan/claimsKnown). NOT --gate-scores, which is the awaiting-verification backlog")
	eligibilityMode := flag.Bool("eligibility", false, "emit the eligibility evaluator's verdict for every brief (graph-execution/01): gates:/feathers:/depends: become gating, with a reason. One line per brief (`<id>  <verdict>  <holds…>`), or --json for the full {id,verdict,holds,notices} structure. Exit 0 on any verdict; exit 2 when the tree cannot be read. Offline by construction — a forge-backed gate reports could-not-check regardless of --forge, except that --consumer-receipts --forge derives the handoff receipts")
	consumerReceiptsMode := flag.Bool("consumer-receipts", false, "with --forge: derive a consumer-receipt-v1 for every declared `handoffs:` entry (graph-execution/45) so a handoff edge can be satisfied before its producer is verified. Read-only. Without --forge, or without this flag, every handoff edge is could-not-check `receipt-unavailable-offline` and the consumer waits as it did before. Refused with --drive-snapshot, which is offline")
	coverageMode := flag.Bool("coverage", false, "emit the evidence coverage verdict for every brief (graph-execution/03): every mandatory claim (its own Verify rows, plus a bound pattern node's mandatory evidence) must resolve `pass` at the item's revision or the brief is `held`, with the first reason. One line per brief (`<id> released|held <n-claims> <reason>`), or --json for the full {brief,released,claims} structure. Exit 0 on any verdict; exit 2 when the tree cannot be read. Offline by construction, same discipline as --eligibility")
	coverageReplayAt := flag.String("coverage-replay-at", "", "with --coverage --brief, compare one brief's coverage at HEAD and a full local ancestor commit SHA; read-only, no closure credit")
	clusterPendingQueueMode := flag.Bool("cluster-pending-queue", false, "emit the pod verify runner's worklist as JSON (verdict-lane/07): the briefs code-verified but cluster-pending — status implemented, every declared `check:cluster` probe parked by the offline lane (a could-not-check marker in Evidence), no VERIFY:FAIL. Each entry carries completion: flip (gate:model, no risk axis yes) or evidence-only (land Evidence, human signs). Read-only, STATUS.md-free")
	// Gate-effectiveness telemetry: override rate, catch
	// rate, ceremonial-gate detection. Self-contained diagnostic sub-command,
	// same STATUS.md-free discipline as --dora/--trend/--bottleneck. --root
	// points at ONE window's fixture/data directory (see gatetelemetry.go).
	gateTelemetryMode := flag.Bool("gate-telemetry", false, "emit gate-effectiveness telemetry (override rate, catch rate, ceremonial-gate detection) for one window's --root")
	// Opt-in fleet-drift telemetry (gtm/08): anonymized, counts-only, OFF BY
	// DEFAULT. Armed ONLY when --telemetry is passed AND ASSAY_TELEMETRY=1 is in
	// the environment (double opt-in — no CI vendor default can flip it). When
	// armed, an ordinary --lint/write run prints and would send the payload;
	// --telemetry-dry-run prints it and never sends. See telemetry.go / docs/telemetry.md.
	telemetryMode := flag.Bool("telemetry", false, "opt in to anonymized, counts-only statusgen telemetry (also requires ASSAY_TELEMETRY=1 in the environment); OFF by default")
	telemetryDryRun := flag.Bool("telemetry-dry-run", false, "with --telemetry and ASSAY_TELEMETRY=1, print the telemetry payload and never send it")
	// Product-scoping. --changed: a file of changed
	// repo-relative paths (one per line, CI passes the PR diff) — path-scopes the
	// DAR check (31) and auto-derives the product scope (32). --scope: an explicit
	// product override (serves:), skipping auto-derivation. Both apply to --lint;
	// absent = today's whole-house behavior (main regen never passes them).
	changedFile := flag.String("changed", "", "file of changed repo-relative paths (one per line); path-scopes the DAR check and auto-derives --scope")
	changedOnlyFlag := flag.String("changed-only", "", "--lint only: LOCAL pre-push convenience — comma-separated repo-relative paths; scopes the lint to them and prints a loud banner naming what was examined. REFUSES (non-zero, no override) when it detects it is running inside the CI gate (GITHUB_ACTIONS=true) — the CI gate always runs the full unscoped --lint. Mutually exclusive with --changed")
	scopeFlag := flag.String("scope", "", "restrict per-stream lint to one product (serves:): example-app|example-service|assay|platform; overrides --changed derivation")
	parseMainFlags()
	if *coverageReplayAt != "" && (!*coverageMode || *consumersBrief == "" || *consumersMode || *lintMode) {
		fmt.Fprintln(os.Stderr, "statusgen: --coverage-replay-at requires --coverage and --brief, and cannot be used with --consumers or --lint")
		exitProcess(2)
	}
	if *consumersDelivery != "" && !*consumersMode {
		fmt.Fprintln(os.Stderr, "statusgen: --delivery requires --consumers")
		exitProcess(2)
	}
	if *bottleneckOut != "" && !*bottleneckMode {
		fmt.Fprintln(os.Stderr, "statusgen: --bottleneck-out requires --bottleneck")
		exitProcess(2)
	}

	// The roster class is chosen ONCE, from the invoked mode, BEFORE any check can
	// read the roster — scanEffectiveConfig caches on first use, so a later call
	// would be ignored. See scanClassForMode: --scan-issues is the acting mode and
	// stays file-only; every other mode reads the CI transport when, and only when,
	// it is actually running in a GitHub Actions job.
	scanSetToolClass(scanClassForMode(*scanIssuesMode))

	// P3: echo the effective roster ONCE per run, for EVERY mode, on stderr.
	//
	// It was previously echoed only from runScanIssues, so the mode that actually
	// runs in the consumer's CI — --lint — printed nothing about the configuration
	// it was judging with. That is the mode where an invisible roster does the most
	// damage: the human-login map decides whether a Verified cell clears the
	// verifier floor, and an unreadable map turns a passing brief into a PROBLEM on
	// a PR that never touched it. Whoever reads that CI log needs the roster in the
	// same log.
	scanEchoEffectiveConfig(os.Stderr)
	// A refused process configuration cannot enter any --lint evaluator. Keep
	// this ahead of ordinary, multi-root and differential dispatch: none may
	// turn an unavailable trust axis into PASS (or demote it as a base defect).
	if *lintMode && len(scanEffectiveConfig().Problems) > 0 {
		fmt.Fprintln(os.Stderr, "statusgen: configuration REFUSED; trust-dependent checks could-not-check")
		fmt.Fprintln(os.Stdout, "LINT: REFUSED configuration; trust-dependent checks could-not-check")
		exitProcess(5)
	}

	resolvedRoots, rootErr := resolveRoots(roots)
	if rootErr != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", rootErr)
		exitProcess(2)
	}
	// Notice-report switches (notice_report.go). --all and the lint form of --json
	// mean something only for a plain single-root --lint; refuse the rest rather
	// than accept a flag that silently does nothing.
	lintDetailAll = *allNoticesFlag
	lintRecordBase = *recordBaseFlag
	if *recordBaseFlag != "" && (!*lintMode || *diffBaseFlag != "") {
		fmt.Fprintln(os.Stderr, "statusgen: --record-base is set by --diff-base on its inner --lint runs; it does not combine with --diff-base or another mode")
		exitProcess(2)
	}
	lintJSONMode = *lintMode && *doraJSON
	if *allNoticesFlag && !*lintMode {
		fmt.Fprintln(os.Stderr, "statusgen: --all is only valid with --lint")
		exitProcess(2)
	}
	if lintJSONMode && (len(resolvedRoots) > 1 || *diffBaseFlag != "") {
		fmt.Fprintln(os.Stderr, "statusgen: --lint --json reports one root's findings; it does not combine with --diff-base or multiple roots")
		exitProcess(2)
	}
	// `root` is the SINGLE-root view, used by every self-contained sub-command
	// below. Those sub-commands are one-repo diagnostics (a DORA window, a
	// historian trend, one repo's gate scores); none of them has multi-root
	// semantics today, so multi-root is REFUSED rather than narrowed to the first
	// root. Silently narrowing is the exact failure this brief exists to prevent
	// — a whole repo's work disappearing from a board with no signal
	// (a lesson from a security review). Run them once per root.
	root := &resolvedRoots[0]
	if len(resolvedRoots) > 1 {
		if name := singleRootOnlySubcommand(map[string]bool{
			"--verify-issues":         *verifyIssuesMode,
			"--decision-issues":       *decisionIssuesMode,
			"--owed-issues":           *owedIssuesMode,
			"--drive-issues":          *driveIssuesMode,
			"--drive-snapshot":        *driveSnapshotSlug != "",
			"--signoff-digest":        *signoffDigestMode,
			"--scan-issues":           *scanIssuesMode,
			"--transcribe-scan":       *transcribeScanMode,
			"--transcribe-scan-delta": *transcribeScanDeltaMode,
			"--transcribe-verdict":    *transcribeVerdictMode,
			"--close-verify":          *closeVerifyID != "",
			"--decision-gate":         *decisionGateMode,
			"--auto-flip-model":       *autoFlipModelMode,
			"--alarms":                *alarmsMode,
			"--verif-backlog":         *verifBacklogMode,
			"--trend":                 *trendMode, // back-compat alias of --verif-backlog
			"--dora":                  *doraMode,
			"--dora-timing":           *doraTimingMode,
			"--dora-json":             *doraJSONMode,
			"--autonomy":              *autonomyMode,
			"--ladder":                *ladderMode,
			"--issues":                *issuesMode,
			"--cynefin":               *cynefinMode,
			"--intake-debt":           *intakeDebtMode,
			"--intake-exits":          *intakeExitsMode,
			"--intake-handoffs":       *intakeHandoffsMode,
			"--throughput":            *throughputMode,
			"--leadtime":              *leadtimeMode,
			"--flow-efficiency":       *flowEfficiencyMode,
			"--first-pass-yield":      *firstPassYieldMode,
			"--review-rework":         *reviewReworkMode,
			"--decision-latency":      *decisionLatencyMode,
			"--net-flow":              *netFlowMode,
			"--instrument-audit":      *instrumentAuditMode,
			"--assayscore":            *assayScoreMode,
			"--roadmap":               *roadmapMode,
			"--bottleneck":            *bottleneckMode,
			"--launch":                *launchMode,
			"--requirements-rollup":   *requirementsRollupMode,
			"--export-evidence":       *exportEvidenceMode,
			"--export-audit-pack":     *exportAuditPackMode,
			"--graph":                 *graphMode != "",
			"--gate-scores":           *gateScoresMode,
			"--next-up":               *nextUpMode,
			"--eligibility":           *eligibilityMode,
			"--coverage":              *coverageMode,
			"--cluster-pending-queue": *clusterPendingQueueMode,
			"--register-links":        *registerLinksFlag,
			"--gate-telemetry":        *gateTelemetryMode,
			"--telemetry-dry-run":     *telemetryDryRun,
			"--flow":                  *flowMode,
			// --consumers takes ONE git diff, against one root's HEAD. Narrowing
			// to the first root corroborates one repo's claims and reports
			// the others clean, unread.
			"--consumers": *consumersMode,
		}); name != "" {
			fmt.Fprintf(os.Stderr,
				"statusgen: %s accepts exactly one --root; got %d. Run it once per root — no sub-command narrows to the first root.\n",
				name, len(resolvedRoots))
			exitProcess(2)
		}
	}
	// --consumer-receipts is armed before any sub-command can exit, so every reader of the
	// evaluator sees the same handoff observations (graph-execution/45).
	if err := armConsumerReceipts(*consumerReceiptsMode, *forgeMode, *driveSnapshotSlug != ""); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "statusgen: "+err.Error())
		exitProcess(2)
	}
	if *coverageReplayAt != "" {
		exitProcess(runCoverageReplay(*root, *consumersBrief, *coverageReplayAt, *doraJSON, os.Stdout, os.Stderr))
	}

	// Wire the alarm-KPI thresholds before any run — the
	// --lint standing-alarm NOTICE and the --alarms view both read these.
	if *standingAge >= 0 {
		standingAgeDays = *standingAge
	}
	if *flood >= 0 {
		floodThreshold = *flood
	}
	// Wire the stale-issue threshold before any run — the --lint stale-issue
	// NOTICE reads it (the --issues emitter takes the flag value directly).
	if *staleIssueDays >= 0 {
		staleIssueDaysCfg = *staleIssueDays
	}

	// Wire the Next-up span-of-control knobs before any
	// run. The overflow threshold defaults to the span cap: overflow == more
	// eligible briefs than the span shows.
	if *span > 0 {
		spanOfControl = *span
	}
	if *overflowT >= 0 {
		overflowThreshold = *overflowT
	} else {
		overflowThreshold = spanOfControl
	}
	// Fail-closed opt-in for claim filtering. Default off:
	// the board must still render, wearing its degradation. A caller that
	// dispatches from the board sets this and gets exit 1 instead.
	requireClaims = *requireClaimsFlag
	roleClaimReads = *roleClaimsFlag
	// The main-red arm's injected input (drives phase 3). A malformed value is a
	// usage refusal — never a silent fallback to could-not-check or to green.
	if mh, err := parseMainHealth(*mainHealthFlag); err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		exitProcess(2)
	} else {
		activeMainHealth = mh
	}
	// Fail-closed opt-in for a zero-stream root. Default off: a
	// root that resolves to 0 streams is a hard PROBLEM, matching the three
	// adjacent cases (missing/unreadable docs/streams, nonexistent root) that
	// already fail closed.
	allowEmptyRoot = *allowEmptyRootFlag

	// Budget flags: validate spec syntax early — malformed
	// specs are a usage error and should exit before any checks run.
	budgetSpecs := []string(budget)
	for _, spec := range budgetSpecs {
		if _, _, err := parseBudgetSpec(spec); err != nil {
			fmt.Fprintln(os.Stderr, "statusgen:", err)
			exitProcess(2)
		}
	}

	// verify-gate modes are self-contained sub-commands: they do not read or
	// write STATUS.md and never run the full source-check suite.
	if *verifyIssuesMode {
		exitProcess(runVerifyIssues(*root, *existingMarkers))
	}

	// Decision issues: self-contained, same STATUS.md-free
	// discipline as verify-issues. Emits JSON for gate:human briefs at
	// implemented/verified lacking an open needs-decision issue.
	if *decisionIssuesMode {
		exitProcess(runDecisionIssues(*root, *decisionMarkers))
	}
	// Authoring-owed issues (spec-routing/01): self-contained, STATUS.md-free,
	// offline. Emits one JSON issue payload per approved spec/scoping document
	// whose path no brief's sources: dereferences (spec/lifecycle-v1.md §8.5).
	if *owedIssuesMode {
		exitProcess(runOwedIssues(*root, *owedMarkers))
	}
	// Drive lifecycle issues (methodology-metrics phase 2): self-contained, same
	// STATUS.md-free discipline as decision-issues. Emits the active-drive tracking
	// issue + aged operator-act issues + the @operator ping decision as JSON. A
	// malformed/expired manifest is fail-neutral (NOTICE + empty array), never an
	// error — a drive can no more fail this command than it can freeze the board.
	if *driveIssuesMode {
		exitProcess(runDriveIssues(*root, *driveMarkers))
	}
	// Board-freeze watchdog (methodology-metrics phase 4): self-contained,
	// STATUS.md-free, offline. It performs NO board build — the whole point is
	// that the alarm must not share the failure mode it detects. Its fail-loud
	// polarity (rc 1 + alarm + issue) is deliberate and out-of-band: it alarms
	// without aborting any board write, so it can never itself become the freeze
	// it detects.
	if *watchdogMode {
		exitProcess(runWatchdog(*root))
	}
	// Drive snapshot: self-contained, STATUS.md-free,
	// offline. Prints the `## Drive: <slug>` section, or (with --check + a trailing
	// <file>) compares that file's region. Placed BEFORE the checkMode board-check
	// switch below so the boolean --check reads as this sub-command's modifier when
	// --drive-snapshot is set.
	if *driveSnapshotSlug != "" {
		exitProcess(runDriveSnapshot(*root, *driveSnapshotSlug, *checkMode, flag.Args(), nowFunc()))
	}
	// Sign-off digest: the roll-up over the per-brief cards. Self-contained,
	// STATUS.md-free, offline. Non-zero exit means could-not-check — never an
	// empty digest standing in for an all-clear.
	if *signoffDigestMode {
		exitProcess(runSignoffDigest(*root, *doraJSON))
	}
	// Issue scanner: self-contained, same STATUS.md-free discipline
	// as the verify-gate modes. READ-only against GitHub — it lists issues and
	// writes local placeholder files; it never creates or mutates an issue.
	if (*scanJudgments != "" || *scanTarget != "") && !*scanIssuesMode {
		fmt.Fprintln(os.Stderr, "statusgen: --judgments and --scan-target apply to --scan-issues only")
		exitProcess(2)
	}
	if *scanTarget != "" && *scanJudgments == "" {
		fmt.Fprintln(os.Stderr, "statusgen: --scan-target is the commit target for --judgments; pass both or neither")
		exitProcess(2)
	}
	if *scanIssuesMode {
		// #1223/#1255: ALL THREE forge reads route through the native forge (via the `deskread`
		// verb), never a `gh` shell-out — the OPEN-issue list (defaultScanIssueLister, #1223),
		// the un-block comment read and the trust-gate bless read (defaultScanCommentLister,
		// defaultScanBlessChecker, #1255). A `gh` read left on this path 401s on every rostered
		// repo under scanloop's replaced HOME.
		exitProcess(runScanIssuesWith(*root, *scanDryRun, scanPublishOpts{Judgments: *scanJudgments, Target: *scanTarget}, defaultScanIssueLister, defaultScanCommentLister, defaultScanBlessChecker, defaultScanLabelHoldChecker))
	}
	// Same-repo scan transcriber (scan-lane/01, R-7): self-contained,
	// STATUS.md-free. The workflow's "run" step. INERT until the R-7 sign-off
	// resolves; --dry-run is the no-write "--check" surface.
	if *transcribeScanMode {
		exitProcess(runTranscribeScan(*root, *scanDryRun,
			ghIssueLister, issueCommentLister, ghAuthorResolver, ghIssueBlessChecker, defaultScanLabelHoldChecker, ghCommentResolver))
	}
	// Cross-repo scan-delta transcriber (the house-private brief, R-7 clause 4):
	// self-contained, STATUS.md-free. INERT until the SAME R-7 sign-off
	// resolves as --transcribe-scan; --dry-run is the no-write "--check" surface.
	if *transcribeScanDeltaMode {
		exitProcess(runTranscribeScanDelta(*root, *scanDryRun, *scanDeltaPubkey,
			ghIssueLister, ghVerdictIssueResolver, ghAuthorResolver, ghCommentResolver))
	}
	// Verify verdict transcriber (verdict-lane/03, R-6): self-contained,
	// STATUS.md-free. The workflow's "run" step. INERT until the R-6 sign-off
	// resolves; --dry-run is the no-write "--check" surface.
	if *transcribeVerdictMode {
		exitProcess(runTranscribeVerdict(*root, *scanDryRun, *verdictPubkey,
			ghIssueLister, ghVerdictIssueResolver, hermeticCheckCIRunner,
			ghVerdictMainHealth(*root), ghCommentResolver))
	}
	if *closeVerifyID != "" {
		exitProcess(runCloseVerify(*root, *closeVerifyID))
	}
	// Model-path auto-flip: same self-contained, STATUS.md-free discipline as
	// the verify-gate modes. Reads gh (reviews) and git (history); writes only
	// stream README rows, and only for gate:model briefs whose merge PR carries
	// a live App approval at the merged head.
	if *autoFlipModelMode {
		exitProcess(runAutoFlipModel(*root, *scanDryRun, *checkMode))
	}
	if *alarmsMode {
		exitProcess(runAlarms(*root))
	}
	// Awaiting-verification backlog curve — self-contained sub-command, same
	// STATUS.md-free discipline as the verify-gate modes above. This is the
	// METHODOLOGY metric rehomed out of the split-out trend.go
	// (oss-replacement/06): the standing lead-time-debt count over time. The
	// commodity DORA/velocity/code-efficiency CLI surface that used to sit beside
	// it is now DevLake's; the grouped-DORA core the roadmap consumes stays in
	// roadmapdora.go (Ian ruling #1213 — DevLake feeds INTO the retained roadmap).
	// --trend is the v0.14.0 back-compat alias of --verif-backlog (daily-harvest/
	// v0.1.0 still calls `statusgen -trend`); it runs the identical handler.
	if *verifBacklogMode || *trendMode {
		period := "weekly"
		if *daily {
			period = "daily"
		}
		if *weekly {
			period = "weekly"
		}
		exitProcess(runVerifBacklog(*root, *historyPath, *since, period))
	}
	// --dora is the v0.14.0 back-compat alias (daily-harvest/v0.1.0 still calls
	// `statusgen -dora`): it emits the grouped-DORA core retained in roadmapdora.go.
	// Self-contained diagnostic sub-command — never reads or writes STATUS.md.
	if *doraMode {
		exitProcess(runDora(*root, *since, strings.ToLower(strings.TrimSpace(*doraBy)), *doraJSON))
	}
	// DORA-timing query: the read side of the .dora-timing.jsonl substrate the
	// recorder writes under --record. Self-contained, offline, STATUS.md-free —
	// same discipline as --dora/--trend.
	if *doraTimingMode {
		exitProcess(runDoraTiming(*root, *since, *doraTimingUntil, *doraJSON))
	}
	// The internal full-DORA publish feed (dorajson.go). Always JSON — it exists to
	// be machine-read by the publish producer — so it does not consult --json.
	if *doraJSONMode {
		exitProcess(runDoraJSON(*root, *since, *doraTimingUntil, *doraJSONLimit))
	}
	// Autonomy / token / gate-share emitter (mm/41) — self-contained
	// diagnostic sub-command. Reuses the shared --since window and --json flag.
	if *autonomyMode {
		exitProcess(runAutonomy(*root, *since, *doraJSON))
	}
	// Adoption-ladder POSITION indicator (mm/42) — self-contained diagnostic
	// sub-command built on the same behavioral axes as --autonomy. Ships
	// publicly: a missing private opmetrics day-file degrades to an explicit
	// 'unmeasured range', never an error and never a silent zero.
	if *ladderMode {
		exitProcess(runLadder(*root, *since, *doraJSON))
	}
	// Issue metrics emitter — self-contained sub-command, same
	// STATUS.md-free discipline as the modes above. --self-improvement (mm/03)
	// is a modifier of --issues, not its own top-level mode, mirroring how
	// --json/--series modify it.
	if *issuesMode {
		if *selfImprovementMode {
			exitProcess(runSelfImprovement(*root, *doraJSON, *doraSeries, *staleIssueDays, *teamLogins))
		}
		exitProcess(runIssues(*root, *doraJSON, *doraSeries, *staleIssueDays, *teamLogins))
	}
	// Cynefin-domain view: self-contained diagnostic sub-command — domain
	// distribution, drift, and the Disorder list. Same STATUS.md-free discipline
	// as --dora/--trend; a lens, never a gate.
	if *cynefinMode {
		period := "weekly"
		if *daily {
			period = "daily"
		}
		if *weekly {
			period = "weekly"
		}
		exitProcess(runCynefin(*root, period, *doraJSON))
	}
	if *decisionGateMode {
		exitProcess(runDecisionGate(*root, *corroboratePRs, *decisionGateBase))
	}
	if *rulingBrief != "" && *corroborateRecord == "" {
		fmt.Fprintln(os.Stderr, "statusgen: --ruling-brief needs --ruling-record")
		exitProcess(2)
	}
	if *corroborateRecord != "" {
		if !*corroborateMode || strings.TrimSpace(*corroboratePRs) != "" {
			fmt.Fprintln(os.Stderr, "statusgen: --ruling-record needs --corroborate and no --pr (it corroborates one record outside any PR)")
			exitProcess(2)
		}
		exitProcess(runCorroborateRecord(*root, *corroborateRecord, *rulingBrief))
	}
	if *corroborateMode {
		exitProcess(runCorroborate(*corroboratePRs))
	}
	// consumers corroboration — self-contained
	// sub-command; never reads or writes STATUS.md. Exits 1 when the branch diff
	// DISPROVES a routing claim, 2 when the diff itself could not be taken.
	if *consumersMode {
		// Empty expansions must never switch a pinned request to history
		// inference, a branch diff or an untargeted scan.
		baseGiven := false
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "base", "delivery", "brief":
				if f.Value.String() == "" {
					fmt.Fprintf(os.Stderr, "statusgen: --consumers: COULD-NOT-CHECK: explicit --%s is empty\n", f.Name)
					exitProcess(2)
				}
				baseGiven = baseGiven || f.Name == "base"
			}
		})
		if *consumersDelivery != "" {
			exitProcess(runDeliveryConsumers(*root, *consumersBase, *consumersBrief, *consumersDelivery))
		}
		if !baseGiven && *consumersBrief != "" {
			exitProcess(runConsumersDerived(*root, *consumersBrief))
		}
		exitProcess(runConsumers(*root, *consumersBase, *consumersBrief))
	}
	// Bottleneck report: self-contained diagnostic
	// sub-command — per-stage WIP + dwell, constraint location, shift detection,
	// prescribed ToC action. Same STATUS.md-free discipline as --dora/--trend.
	if *bottleneckMode {
		exitProcess(runBottleneckTo(*root, *bottleneckOut, *doraJSON))
	}
	// Intake front-door debt emitter (agentic-metrics/02): self-contained,
	// offline, STATUS.md-free — same discipline as --bottleneck --json.
	if *intakeDebtMode {
		exitProcess(runIntakeDebt(*root, *doraJSON))
	}
	// Intake exit records (desk-supervision/33): self-contained, offline, STATUS.md-free.
	if *intakeHandoffsMode {
		exitProcess(writeIntakeHandoffs(*root, os.Stdout, os.Stderr))
	}
	if *intakeExitsMode {
		exitProcess(runIntakeExits(*root, *doraJSON))
	}
	// Brief-flow metrics (statusgen/07). All seven are self-contained,
	// STATUS.md-free sub-commands, same discipline as --dora-timing/--bottleneck;
	// the two that read the forge (--review-rework/--first-pass-yield share a
	// gh source; --decision-latency reads through deskread) degrade to
	// could-not-check rather than error when the read or the target repo is
	// unavailable (briefflowreview.go, briefdecision.go).
	if *throughputMode {
		exitProcess(runThroughput(*root, *since, *doraTimingUntil, *doraJSON))
	}
	if *leadtimeMode {
		// --by-size is accepted but not yet branched on: by-size is the only
		// --leadtime shape implemented today (briefflow.go); the flag exists so
		// an explicit `--leadtime --by-size` invocation is forward-compatible
		// with a future aggregate-only mode rather than erroring.
		_ = *leadtimeBySize
		exitProcess(runLeadTimeBySize(*root, *since, *doraTimingUntil, *doraJSON))
	}
	if *flowEfficiencyMode {
		exitProcess(runFlowEfficiency(*root, *since, *doraTimingUntil, *doraJSON))
	}
	if *flowMode {
		exitProcess(runFlow(*root, *forgeMode, *doraJSON, *since, *doraTimingUntil, *ciHoursPerDay))
	}
	if *firstPassYieldMode {
		exitProcess(runFirstPassYield(*root, *since, *doraTimingUntil, *doraJSON, defaultBFPRSource))
	}
	if *reviewReworkMode {
		exitProcess(runReviewRework(*root, *since, *doraTimingUntil, *doraJSON, defaultBFPRSource))
	}
	if *decisionLatencyMode {
		exitProcess(runDecisionLatency(*root, *since, *doraTimingUntil, *doraJSON, defaultDecisionQueueSource))
	}
	if *netFlowMode {
		exitProcess(runNetFlow(*root, *since, *doraTimingUntil, *doraJSON))
	}
	if *assayScoreMode {
		exitProcess(runAssayScore(*root, *since, *doraTimingUntil, *doraJSON, defaultBFPRSource, defaultDecisionQueueSource))
	}
	// Roadmap deck overview + per-stream pages — RETAINED (Ian ruling #1213).
	// DevLake feeds INTO these internal pages; roadmapdora.go computes the DORA
	// tiles they render today.
	if *roadmapMode {
		exitProcess(runRoadmap(*root, *cadenceMode))
	}
	// --cadence acts only under --roadmap; passing it alone is a usage error
	// rather than a silent no-op that runs a whole-board regen.
	if *cadenceMode != "" {
		fmt.Fprintln(os.Stderr, "statusgen: --cadence requires --roadmap")
		exitProcess(2)
	}
	// Launch readiness rollup (assay-launch/04): self-contained diagnostic sub-command,
	// same STATUS.md-free discipline as --dora/--trend/--roadmap.
	if *launchMode {
		exitProcess(runLaunch(*root, *launchTarget))
	}
	// Requirement traceability rollup (sdlc/02): self-contained, read-only,
	// STATUS.md-free, offline. Emits the per-release ask→work→evidence rollup the
	// audit-pack brief (sdlc/08) feeds into --export-evidence.
	if *requirementsRollupMode {
		exitProcess(runRequirementsRollup(*root, *since, *doraJSON))
	}
	// Derived graph export (landscape-followups/06): self-contained, read-only,
	// STATUS.md-free — same discipline as --gate-scores / --next-up. Emits the
	// typed graph the tool already parses, in DOT or JSONL; never reads or
	// writes STATUS.md or a generated register view.
	if *graphMode != "" {
		exitProcess(runGraph(*root, *graphMode))
	}
	// Gate-score emitter: self-contained JSON output for
	// deskboard consumption. Same STATUS.md-free discipline as --dora/--trend.
	if *gateScoresMode {
		exitProcess(runGateScores(*root))
	}
	// Next-up (DISPATCH queue) emitter: self-contained JSON output for deskboard
	// consumption. Same STATUS.md-free discipline as --gate-scores; the span/overflow
	// and require-claims knobs are already wired above; --consumer-receipts is armed
	// near the top (armConsumerReceipts).
	if *nextUpMode {
		exitProcess(runNextUp(*root))
	}
	// Eligibility evaluator emitter (graph-execution/01): self-contained,
	// STATUS.md-free, same discipline as --next-up / --gate-scores. Offline by
	// construction — it never reads --forge, apart from the handoff receipts
	// armed above.
	if *eligibilityMode {
		exitProcess(runEligibility(*root, *doraJSON))
	}
	// Coverage-rule emitter (graph-execution/03): self-contained, STATUS.md-free,
	// same discipline as --eligibility. Offline by construction — the revision
	// comparison reads the local tree's own HEAD, never a live PR/merge lookup.
	if *coverageMode {
		exitProcess(runCoverage(*root, *doraJSON))
	}
	// Cluster-pending queue (verdict-lane/07): self-contained JSON worklist for
	// the pod verify runner — the briefs code-verified but cluster-pending. Same
	// STATUS.md-free, read-only discipline as --gate-scores / --next-up.
	if *clusterPendingQueueMode {
		exitProcess(runClusterPendingQueue(*root))
	}
	// Gate-effectiveness telemetry: self-contained,
	// STATUS.md-free, same discipline as --dora/--trend/--bottleneck above.
	if *gateTelemetryMode {
		exitProcess(runGateTelemetry(*root))
	}
	// Opt-in telemetry dry-run (gtm/08): self-contained, STATUS.md-free preview
	// of the anonymized payload. Requires the full double opt-in even to PREVIEW,
	// so the arming rule is uniform and there is a single, testable "off" state.
	// Never sends.
	if *telemetryDryRun {
		if !telemetryArmed(*telemetryMode) {
			fmt.Fprintf(os.Stderr,
				"telemetry: not armed — pass --telemetry AND set %s=1 to preview the payload. Nothing collected.\n",
				telemetryEnvVar)
			exitProcess(0)
		}
		runTelemetry(*root, true)
		exitProcess(0)
	}
	// Evidence-bundle export (gtm/05): self-contained sub-command, same
	// STATUS.md-free discipline as --dora/--trend. Single-root only.
	// -o is parsed from flag.Args() because the Go flag package stops
	// flag parsing at the first non-flag (positional) argument.
	if *exportEvidenceMode {
		args := flag.Args()
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "statusgen: --export-evidence requires two positional arguments: <from> <to> (YYYY-MM-DD)")
			exitProcess(2)
		}
		from, to := args[0], args[1]
		output := ""
		generatedArg := ""
		for i := 2; i+1 < len(args); i++ {
			switch args[i] {
			case "-o":
				output = args[i+1]
			case "-generated":
				// Optional explicit manifest timestamp. Supplying it makes the
				// bundle byte-reproducible (brief-05: "generation timestamp
				// passed in — statusgen stays deterministic"); omitting it uses
				// the clock, so only manifest.generated differs between runs.
				generatedArg = args[i+1]
			}
		}
		if output == "" {
			fmt.Fprintln(os.Stderr, "statusgen: --export-evidence requires -o <output>")
			exitProcess(2)
		}
		var generated time.Time
		if generatedArg != "" {
			g, err := time.Parse(time.RFC3339, generatedArg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "statusgen: -generated must be RFC3339 (e.g. 2026-08-03T00:00:00Z), got %q\n", generatedArg)
				exitProcess(2)
			}
			generated = g
		}
		exitProcess(runEvidenceExport(*root, from, to, output, generated))
	}
	// Release-keyed audit-pack export (sdlc/08). Unlike --export-evidence, this
	// mode takes no positional argument, so -release/-o/-generated are ordinary
	// registered flags that flag.Parse() already consumed above.
	if *exportAuditPackMode {
		if strings.TrimSpace(*auditPackRelease) == "" {
			fmt.Fprintln(os.Stderr, "statusgen: --export-audit-pack requires -release <tag>")
			exitProcess(2)
		}
		if strings.TrimSpace(*auditPackOutput) == "" {
			fmt.Fprintln(os.Stderr, "statusgen: --export-audit-pack requires -o <output>")
			exitProcess(2)
		}
		var generated time.Time
		if strings.TrimSpace(*auditPackGenerated) != "" {
			g, err := time.Parse(time.RFC3339, *auditPackGenerated)
			if err != nil {
				fmt.Fprintf(os.Stderr, "statusgen: -generated must be RFC3339 (e.g. 2026-08-03T00:00:00Z), got %q\n", *auditPackGenerated)
				exitProcess(2)
			}
			generated = g
		}
		exitProcess(runAuditPackExport(*root, *auditPackRelease, *auditPackOutput, generated))
	}
	if *registerLinksFlag {
		rep, err := backfillRegisterRefsReport(*root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "register-links:", err)
			exitProcess(1)
		}
		fmt.Printf("register-links: %d bare references linked across brief files\n", rep.Linked)
		fmt.Printf("register-links: %d generated-view links repaired to their unique durable entry\n", rep.Repaired)
		for _, u := range rep.Unresolved {
			fmt.Printf("register-links: author-owed, left unchanged: %s\n", u)
		}
		exitProcess(0)
	}
	// Lint-audit (statusgen/01) — read-only advisory sub-command: sample daily commits
	// over 30 days, tally per-rule firing counts, flag COLD rules. Never retires a
	// rule itself and never gates CI.
	if *lintAuditMode {
		exitProcess(runLintAudit(*root))
	}
	// Instrument-audit (the liveness balancing loop) — read-only advisory sub-command: classify
	// every declared statusgen flag WIRED/COLD/DARK by consumer grep, --json optional.
	// Never retires a flag itself; --lint NOTICEs DARK flags.
	if *instrumentAuditMode {
		exitProcess(runInstrumentAudit(*root, splitInstrumentRoots(*instrumentRootsFlag), *doraJSON))
	}

	// Wire the run's forge reader. The default (set at forgeReaderForRun's
	// declaration) is OFFLINE: no process start, no network, every repo
	// could-not-check. --forge is the ONLY thing that replaces it, so there is no
	// path by which a check reaches a forge from a run that did not ask for one.
	if *forgeMode {
		forgeReaderForRun = newDeskreadReader()
		forgeReadsOptedIn = true
	}

	mode := "write"
	switch {
	case *lintMode:
		mode = "lint"
	case *checkMode:
		mode = "check"
	case *recordMode:
		mode = "record"
	case *writeAndRecord:
		mode = "write-and-record"
	}
	// Budget specs are resolved PER ROOT inside runRoots (bare --lint defaults to
	// the same spec CI enforces, and drops itself on a root with no
	// CLAUDE.md) — resolving here would apply the first root's answer to all of
	// them.

	// Product-scoping inputs. --scope must name a known product; an
	// unknown value is a usage error, not a silent no-op.
	if *scopeFlag != "" && !validServes[*scopeFlag] {
		fmt.Fprintf(os.Stderr, "statusgen: --scope %q is not a known product (example-app|example-service|assay|platform)\n", *scopeFlag)
		exitProcess(2)
	}
	var changedPaths []string
	if *changedFile != "" {
		raw, err := os.ReadFile(*changedFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "statusgen: --changed:", err)
			exitProcess(2)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if p := strings.TrimSpace(line); p != "" {
				changedPaths = append(changedPaths, p)
			}
		}
	}
	// --changed-only: the louder, CI-refusing local sibling of --changed (task 5,
	// forge-neutral/18). resolveChangedOnly is the pure decision core (see changedonly.go);
	// main() only performs the print/exit its result names, so the CI-gate refusal is a
	// table-driven unit test rather than a subprocess spawn.
	if r := resolveChangedOnly(*changedOnlyFlag, *changedFile != "", mode == "lint", scanInCI()); *changedOnlyFlag != "" {
		switch {
		case r.Refusal != "":
			fmt.Fprintln(os.Stderr, r.Refusal)
			exitProcess(1)
		case r.UsageErr != "":
			fmt.Fprintln(os.Stderr, "statusgen:", r.UsageErr)
			exitProcess(2)
		default:
			fmt.Fprintln(os.Stderr, r.Banner)
			changedPaths = append(changedPaths, r.Paths...)
		}
	}
	// Validate the differential-mode option before any reader preflight.
	if *diffBaseFlag != "" && mode != "lint" {
		fmt.Fprintln(os.Stderr, "statusgen: --diff-base is only valid with --lint")
		exitProcess(2)
	}
	// Capability and retained release-boundary refusals cover both ordinary
	// and differential readers before they inspect the selected records.
	if gate := refuseIfTreeTooNew(resolvedRoots, statusgenVersion, os.Stderr); gate != 0 {
		exitProcess(gate)
	}
	// Differential register lint compares the base and current register; it
	// does not bypass mandatory-capability admission.
	if *diffBaseFlag != "" {
		exitProcess(runDiffLintRoots(resolvedRoots, *diffBaseFlag, budgetSpecs, *changedFile, *scopeFlag))
	}
	code := runRoots(resolvedRoots, mode, budgetSpecs, changedPaths, *scopeFlag)
	// Opt-in telemetry (gtm/08): only after an ordinary lint/write run, and only
	// when armed by the double opt-in. Each root emits its own anonymized,
	// counts-only payload; telemetry never changes the run's exit code (a
	// collection/send failure is reported and swallowed inside runTelemetry).
	if telemetryArmed(*telemetryMode) {
		for i := range resolvedRoots {
			runTelemetry(resolvedRoots[i], false)
		}
	} else if *telemetryMode {
		// --telemetry given but ASSAY_TELEMETRY!=1: telemetry stays OFF. Say so
		// once, so the second, deliberate switch is discoverable rather than a
		// silent no-op.
		fmt.Fprintf(os.Stderr,
			"telemetry: --telemetry given but %s is not \"1\" — telemetry stays OFF (both are required).\n",
			telemetryEnvVar)
	}
	exitProcess(code)
}

// singleRootOnlySubcommand returns the flag name of the first ENABLED sub-command
// that has no multi-root semantics, or "" when none is enabled. Iteration is over
// a sorted key list so the refusal message is deterministic when a caller enables
// two at once.
func singleRootOnlySubcommand(enabled map[string]bool) string {
	names := make([]string, 0, len(enabled))
	for name := range enabled {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if enabled[name] {
			return name
		}
	}
	return ""
}
