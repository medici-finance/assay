package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// enforcement-status (mistake-proofing/04) — derive the authoring guidance's
// enforcement-status claims from the lint itself.
//
// THE PROBLEM. The authoring guidance (plugins/assay/skills/author-brief/SKILL.md)
// tells authors, in its own prose, which of its rules the lint enforces and which
// are only conventions. Those claims were hand-typed and they drifted: the
// guidance stated that the `consumers:` field was enforced by "no lint" and told
// authors to leave entries deliberately non-conforming on that belief — while a
// shipped check (consumers.go) makes one class of `consumers:` claim a hard
// `--lint` PROBLEM. A guidance document that tells authors a live gate is
// decorative manufactures deliberate non-conformance. This is the documented
// error class the house has closed twice: declare the source, generate the copy,
// diff it in CI.
//
// THE SOURCE OF TRUTH — WHY A DECLARED REGISTRY, NOT A LINT RUN. The lint already
// carries a stable [rule-tag] bracket token on some emitted lines, and the
// firing-audit (lintaudit.go) reconstructs a rule set by SCRAPING a lint run. We
// deliberately do NOT reuse that as the source here, and the choice is the
// central design call of this brief:
//
//   - A lint run is a FLOOR, not a total. It can only surface a rule that FIRES
//     on the tree it runs against; a rule that is currently quiet emits no line
//     and is invisible. Worse, the third status this block must carry — "not
//     enforced", an authoring convention the lint checks at all — can NEVER be
//     produced by a run, because a rule that does not exist emits nothing to
//     scrape. Honesty about non-coverage is itself a device (spec §3 D6); a
//     source that structurally cannot represent "not enforced" defeats it.
//   - So the source is an EXPLICIT registry (lintRuleRegistry, below): the
//     declared total of the rules this guidance makes claims about, each with its
//     one-line description and its enforcement status from the three-value set.
//     The emitter renders it in a stable order; skillslint regenerates the copy
//     in the guidance and byte-diffs it in the CI job that already runs on pull
//     requests, so the copy cannot drift silently.
//
// VISIBILITY OF UNREGISTERED RULES. The cost of a declared registry is that a
// tagged lint rule could be ADDED without being registered here, and then read as
// silently absent. Two guards close that: (1) enforcementStatusRegistryCoversVerifyRowRules
// (see the test) asserts every stable rule-tag const the Verify-row lint declares
// appears in the registry, so a new tagged row that forgets to register reddens
// the suite; (2) the generated block's own header states the coverage boundary —
// that it reports what the lint enforces, not what the methodology requires, and
// that a rule enforced by a tool OUTSIDE the lint reads as `not enforced` here
// unless registered. An unregistered rule is therefore never presented as a pass:
// it is either caught by the test or covered by the stated boundary.

// EnforcementStatus is one of exactly three values. Three, not two: "not
// enforced" is a real state, and hiding it is the honesty failure the spec's
// non-coverage rule (D6) exists to prevent.
type EnforcementStatus string

const (
	// StatusFatal — the lint emits a PROBLEM for this, which makes `--lint` exit
	// non-zero. A violation cannot merge past the gate.
	StatusFatal EnforcementStatus = "fatal"
	// StatusAdvisory — the lint emits a NOTICE. It is printed and counted but
	// never moves the exit code; the gate stays green.
	StatusAdvisory EnforcementStatus = "advisory"
	// StatusNotEnforced — no lint rule checks this. It is an authoring convention
	// only, honoured by discipline, not by a gate.
	StatusNotEnforced EnforcementStatus = "not enforced"
)

// enforcementStatusValues is the exhaustive three-value set, used to validate the
// registry and to prove (in the test) that all three are representable.
var enforcementStatusValues = []EnforcementStatus{StatusFatal, StatusAdvisory, StatusNotEnforced}

func (s EnforcementStatus) valid() bool {
	for _, v := range enforcementStatusValues {
		if s == v {
			return true
		}
	}
	return false
}

// LintRule is one declared rule: its stable identity (the rule-tag), what it
// checks in one line, and its enforcement status.
type LintRule struct {
	Tag    string
	Checks string
	Status EnforcementStatus
}

// lintRuleRegistry is the DECLARED SINGLE SOURCE for the enforcement-status
// claims the authoring guidance makes. Every status here is a fact about the
// lint's code, verifiable at the cited site:
//
//   - The Verify-row family (verifyrows.go rules const block, strength.go) is
//     emitted through unfailableRowChecks. R1–R10 are a PROBLEM on a closure
//     the branch makes (strength.go promotedRowRules), so they are `fatal`; the
//     rest of the family is always a NOTICE — `advisory`.
//   - The consumers: family (consumers.go consumersCheck): a `follow-up
//     <stream>/<NN>` whose target is not a brief in any stream README is `add`ed
//     to problems (consumers.go:381) — a `--lint` PROBLEM, so it is `fatal`. The
//     rest of the family is `notice`d — `advisory`.
//   - The flow Verify row (author-brief rule 6) is `not enforced`: the guidance
//     names it as a planned/advisory check, and consumersCheck does not verify
//     that a shared-value brief carries a cross-component flow row.
//
// Adding a rule here is the ONLY way it enters the generated block; the block is
// a pure function of this slice (see renderEnforcementBlock), which is what the
// EnforcementStatusTracksTheLint test proves.
var lintRuleRegistry = []LintRule{
	{"verify-row-portability", "a Verify row hardcodes /tmp, sh/bash -c or findstr without an explicit OS marker (TMPDIR fallback is exempt)", StatusAdvisory},
	// Verify-row shape lint (verifyrows.go). R1–R10 (docs/verify-row-strength.md)
	// are fatal for a closure the branch makes and NOTICEs everywhere else — the
	// differential shape stream-cap uses below (verify-integrity/03). The rest of
	// the family is advisory.
	{ruleERELiteralPipe, "a `\\|` inside a `grep -E` pattern is a literal pipe, not alternation, so the row matches almost nothing and passes blind — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleGrepZeroCount, "a `grep -c` whose pass bar is satisfied by a zero count measures nothing — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleGrepPipeZeroCount, "a grep feeding a later pipeline stage under a zero-count Expect fails on its own success path under pipefail (grep exits 1 on no match), and passes on exit status alone when a match is present", StatusAdvisory},
	{ruleExitInProse, "an unquoted non-zero `exit N` in an Expect cell's prose, outside the leading or marked exit clause: verifyrun does not read it as the required exit, so the row is held to the exit the leading or marked clause names, else `exit 0`. A cell with neither that clause nor an output assertion is `could-not-run` only when the first unquoted `exit N` in it is non-zero; when that first mention is `exit 0`, a later non-zero mention holds nothing and the row passes on exit 0 alone (#8389). A clause that begins `exit N (could-not-check)` beside a required exit is a declared could-not-check exit, not prose, and is not listed (`docs/brief-rules.md` rule 37)", StatusAdvisory},
	{ruleExitSwallowed, "a shell pipeline whose real exit status is sunk by a later stage, so the row cannot fail — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleRE2LiteralPipe, "a `\\|` inside a `go test -run`/`-bench` selector is a literal pipe in RE2, not alternation — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleMetavar, "an unsubstituted `<metavar>` placeholder left in the Command cell, so the row cannot be run as written — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleGoRunExit, "a `go run` in the Command cell flattens the program's exit code, so a non-zero result reads as success — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleBREAlternation, "a pipe in a basic-regex grep pattern (no `-E`/`-P`) is an ordinary character, so the pattern matches the Verify row itself — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleShreddedCell, "a raw `|` in the Command cell is read as a table delimiter, truncating the command and shifting every later column — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleMovingRef, "a diff base pinned to a moving ref (a branch name, not a SHA) makes the row's result drift under it — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{rulePortability, "a GNU-only shell construct that fails on the BSD/macOS userland a reviewer may run the row on — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief", StatusFatal},
	{ruleGoTestRunVacuous, "a `go test -run` selector with no `--- PASS` assertion in the same command, so the row passes whether or not the named test exists, is built, or was ever renamed away (open briefs only; a closed brief's rows are summarised, not individually flagged)", StatusAdvisory},
	{ruleProseLedCommand, "a Command cell whose lift — the `cmd:`-marked command, else the first code span — is not a command: a prose mention (a file, a path, an `owner/repo`, a code identifier, a word ahead of the real command), a shell comment, or a shell no-op (`:`, a cmd.exe `REM` / `::` remark); verifyrun and the desk executors record the row could-not-run. Fix a mention by marking the real command with a `cmd:` code span; fix a comment or no-op, marked or not, by replacing it with the command that performs the check", StatusAdvisory},
	{ruleCmdMarkerAmbiguous, "a Command cell with competing `cmd:` markers or no unambiguous visible command", StatusAdvisory},
	{ruleCmdMarkerOverrides, "a `cmd:` marker that replaces a first code span which reads as a command itself (multi-word), so the row runs something other than the span a reader sees first", StatusAdvisory},
	{ruleCmdMarkerNotHonoured, "a `cmd:` span verifyrun ignores because the rendered cell may not show it as code (backslash-escaped backticks; raw HTML, a link, an image, a dollar in any spelling or a character reference in the cell's prose; a span fused to the text before it; or a marker not set apart by whitespace), so the row cannot run", StatusAdvisory},
	{ruleCmdMarkerVacuous, "a `cmd:`-marked command that cannot fail (`true`, `:`, `exit 0`, a lone `echo`), so the row passes whatever the tree holds", StatusAdvisory},
	// Verify-row strength heuristics R11–R13 (strength.go, verify-integrity/03):
	// advisory everywhere — they flag weak rows, not provably unfailable ones.
	{ruleTriviallyGreen, "a command that exits 0 whatever the tree holds — `true`, `echo ok`, a trailing `|| true`, a `git log --grep` with no count, or an existence test on a path the brief itself declares", StatusAdvisory},
	{ruleNoOutputAssert, "an Expect of exactly `exit 0` on a command whose output nobody asserts on (use `exit 0; output contains \"<literal>\"` or `exit 0; <N> lines`)", StatusAdvisory},
	{ruleTableNoFiles, "no Verify command references any path the brief's `files:` declares, so the table may prove nothing about the change (an unparseable `files:` is COULD-NOT-CHECK)", StatusAdvisory},

	// Fail-first closure gate (failfirst.go, witnessgate.go, verify-integrity/03):
	// fatal only for a closure the branch makes (verified/done, and not so at the
	// merge-base); a missing origin/main degrades it to a NOTICE.
	{"fail-first-closure", "a risk-bearing Verify row of a closure this branch makes (verified/done, and not so at the merge-base) has no current fail-first witness, is unproven or non-discriminating, was run for an earlier command, or names a base that is neither the merge-base nor the first parent of a recorded delivering commit on the default branch's history (with one recorded, the base or the delivering commit must hold the brief at its current path) (docs/verify-row-strength.md)", StatusFatal},
	{"verify-unplaced-rows", "a closure this branch makes whose `## Verify` section holds text `statusgen verifyrun` cannot place and that looks like Verify rows: a numbered row that lost its table header (a prose paragraph split the table), a table headed `Expect` with no `Command` column, or a row too short to reach `Command`. A `Failure mode | Caught by` map, a mutation map or a legend is not Verify-shaped and is not reported", StatusFatal},

	// Duplicate brief ID (brieffile.go, issue #8622): the merge-time backstop
	// behind newbrief's authoring-time open-PR number check.
	{"brief-id-duplicate", "two brief files in the tree carry the same `brief:` ID (one stream directory, one brief number, `07` and `7` alike); a file with no `brief:` frontmatter, such as a sidecar contract, carries no ID. CI lints the pull request merged with main, so a collision with main goes red; a collision between two open pull requests is caught by `statusgen newbrief` when it allots the number", StatusFatal},

	// consumers: routed-consumer lint (consumers.go). One class is fatal.
	{"consumers-followup-missing-brief", "a `consumers: follow-up <stream>/<NN>` whose target is not a brief in any stream README — the routing claim is false", StatusFatal},
	{"consumers-unrouted", "a `consumers:` entry that names no routing token (`fixed-here` / `follow-up` / `out-of-scope`)", StatusAdvisory},
	{"consumers-followup-no-target", "a `follow-up` routing that names no `<stream>/<NN>` target — a deferral with no holder", StatusAdvisory},
	{"consumers-followup-one-way", "a `follow-up` target that exists but never references the deferring brief back — the coverage claim is one-way", StatusAdvisory},
	{"consumers-prose", "a `consumers:` written as a prose paragraph rather than a routed list, so nothing can corroborate it", StatusAdvisory},
	{"consumers-no-verify-row", "a brief carrying `consumers:` but no Verify row that runs `statusgen --consumers` to corroborate the routing", StatusAdvisory},
	{"consumers-missing-list", "a brief whose prose reads as changing a shared surface but enumerates no `consumers:` (a heuristic prompt, never a verdict)", StatusAdvisory},
	{"consumers-out-of-scope-no-reason", "an `out-of-scope` routing with no substantive reason for the reviewer who must weigh the exclusion", StatusAdvisory},

	// Stream WIP cap + parked lane (attention-budget/04). Differential: a full lint
	// only NOTICEs; the PR-diff gate makes each a PROBLEM, so both are fatal.
	{"stream-cap", "a change that adds an active stream past the per-root active-stream cap (ASSAY_STREAM_CAP) with no offsetting park — no net new streams past the cap", StatusFatal},
	{"stream-source", "a newly active stream must cite a readable `spec:` with an `approved` or `routed` lifecycle header", StatusFatal},

	// Eligibility evaluator could-not-check surface (eligibilitycli.go,
	// graph-execution/01). Advisory: the underlying hold already excludes the
	// brief from Next-up (a board-shape effect, not a --lint PROBLEM); this
	// rule only NAMES the could-not-check reason so it is visible on a full
	// lint run.
	{ruleEligibilityCouldNotCheck, "a gates: edge (or unsatisfied depends:) the eligibility evaluator could not resolve offline — an unregistered/unpublished alias, an absent sibling checkout, or a forge-backed target — which HOLDS the brief out of Next-up", StatusAdvisory},

	// Workflow-pattern node-contract lint (graph-execution/02, patterns.go).
	// Enforced by the separate `statusgen patterns --lint` subcommand (like
	// `conform`, never part of the board `--lint`); all four fatal — each makes
	// `patterns --lint` exit 1.
	{rulePatternEffectExceedsRole, "a pattern node whose declared effect kind is not permitted for its role, per the role-to-effect-kind table in spec/workflow-pattern-v1.md §7 — a generated instance would carry a permission its role does not hold", StatusFatal},
	{rulePatternReviewSameRole, "a pattern node whose evidence includes a review claim but shares its role with the node that produced its input — the implementer<->reviewer separation is not machine-checked", StatusFatal},
	{rulePatternJoinNotCheck, "a pattern's `join` names a node whose kind is not `check` — the pattern has no independent integration check", StatusFatal},
	{rulePatternRiskInputMissing, "a pattern's `risk-input` omits one of the four risk-class verdicts (low/standard/elevated/human) — an instance of that risk class has no declared mandatory gates", StatusFatal},
	{rulePatternHumanFloor, "a pattern node that outputs a human-floor artifact (`merge-commit`, `release`, `deployment`) without being a human decision, or any effect targeting one — an automated node could take an act reserved to a person", StatusFatal},
	{rulePatternHumanRole, "a pattern node with `role: human` that is not a `kind: decision` or that declares effects — human ownership could become an automated act", StatusFatal},
	{rulePatternSchemaViolation, "a pattern file that breaks workflow-pattern-v1's shape (an unknown key, a missing field, a value outside its enum) — a generated instance would read a pattern the schema does not describe", StatusFatal},
	{rulePatternEffectTargetUnowned, "a non-effect-kind pattern node declares an effect whose target is not among its own outputs — a node claiming a consequence outside its own declared output boundary", StatusFatal},
	{rulePatternSignalInput, "a signal pattern whose signal input is malformed or off an entry node, whose input classes differ from the declared signal classes, that has a node unreachable from the signal input, or whose class names a missing exit or an incomplete gate-red record — a class could escape the rules that range over the input", StatusFatal},
	{rulePatternReplayMandatory, "a signal pattern with no node producing the reserved `replay-fixture` artifact, or a producer that owes it under no mandatory command claim — a fix could land with no reproduction of the failure", StatusFatal},
	{rulePatternAdmissionOpen, "a signal class admitting a trigger outside schedule/push, push from a ref other than refs/heads/main, or no admission at all while any node in the pattern declares effects — a run of unchecked provenance could reach an automated effect", StatusFatal},
	{rulePatternRemedySetOpen, "a signal class listing a remedy outside the closed remedy set, a mechanical exit with no remedy or not kind effect, or no `.github/` refused-path while any node declares effects — an automated fix could touch gate configuration", StatusFatal},
	{rulePatternJudgementDefault, "a signal class whose judgement exit is not a human decision with options and a default among them — the person closing the decision gets no recommended next step", StatusFatal},
	{rulePatternCulpritRecord, "a culprit record whose fields are not the fixed six, or whose default or withheld class is not judgement, or whose withheld file is not null — a withheld or unresolved culprit could route to the mechanical exit", StatusFatal},
	{rulePatternDecisionOptions, "`options`, `default` or `containment` on a node that is not a decision, a default outside the node's options, or a duplicate option — a non-decision node would carry a person's choice", StatusFatal},
	{rulePatternContainmentSet, "a containment list that is not exactly the five containment values, on a node that is not an effect-free human decision, with a pre-selected default, or a signal pattern without exactly one containment node — containment could become an automated act", StatusFatal},

	// Runtime resource record lint (sdlc/24, runtimeresource.go,
	// docs/runtime-adapters.md). Enforced by the separate `statusgen
	// runtime-resource --lint` subcommand (like `patterns`, never part of the
	// board `--lint`); all eleven fatal — each makes `runtime-resource --lint`
	// exit 1.
	{ruleRRSchemaViolation, "a runtime resource record that breaks runtime-resource-v1's shape, repeats an effect id, or carries a ttl, lifetime or timestamp the rules cannot evaluate", StatusFatal},
	{ruleRRUnknownAdapter, "a runtime resource record whose adapter is not in the adapter registry, is not registered for the record's class, or does not implement a verb the record uses", StatusFatal},
	{ruleRRTTLExceedsBound, "a runtime resource requested for longer than its adapter's registered max-ttl", StatusFatal},
	{ruleRRExpired, "an unclaimed runtime resource past its ttl, or a claimed one past its retention, still recorded as live", StatusFatal},
	{ruleRRClaimWithoutPrincipal, "a runtime resource claim (or a release of a claimed resource) not authorized by a human or organization principal, or ownership no succeeded claim backs", StatusFatal},
	{ruleRRUnreconciledRelease, "a runtime resource release counted done with no later reconcile receipt observing the resource absent", StatusFatal},
	{ruleRRUnreconciledEffect, "a runtime resource effect with outcome unknown left unreconciled, or another effect issued while one is pending", StatusFatal},
	{ruleRRReceiptMissing, "a runtime resource effect recorded succeeded with no adapter receipt", StatusFatal},
	{ruleRRStateUnsupported, "a runtime resource record whose state is not the one its receipts support, read in order (the latest authoritative observation wins), or whose receipt time is outside its effect's window", StatusFatal},
	{ruleRRCredentialNotRotated, "a runtime resource claim with no recorded rotation of the agent credential, or a release with no recorded revocation", StatusFatal},
	{ruleRRCredentialOutlivesTTL, "a runtime resource whose agent credential lifetime exceeds the resource's ttl", StatusFatal},

	// Authoring conventions the lint does NOT check — the third status, stated so
	// the block's non-coverage is itself visible (spec §3 D6).
	{"consumers-flow-verify-row", "that a shared-value brief's Verify table carries at least one row exercising the cross-component flow end-to-end — a judgement call no lint decides", StatusNotEnforced},
}

// renderEnforcementBlock renders the registry as the generated block that lives
// in the authoring guidance. It is a PURE function of rules: same input, same
// bytes. Rows are sorted by tag so an unrelated change never reorders the table
// (an unstable order turns every edit into a diff). An invalid status is a
// programming error in the registry and is returned as an error rather than
// emitted, so a malformed registry reddens rather than shipping a false claim.
func renderEnforcementBlock(rules []LintRule) (string, error) {
	seen := map[string]bool{}
	sorted := make([]LintRule, 0, len(rules))
	for _, r := range rules {
		if r.Tag == "" {
			return "", fmt.Errorf("enforcement-status: a registry rule has an empty tag")
		}
		if !r.Status.valid() {
			return "", fmt.Errorf("enforcement-status: rule %q has status %q, which is not one of fatal/advisory/not enforced", r.Tag, r.Status)
		}
		if seen[r.Tag] {
			return "", fmt.Errorf("enforcement-status: rule tag %q is declared twice", r.Tag)
		}
		seen[r.Tag] = true
		sorted = append(sorted, r)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Tag < sorted[j].Tag })

	var b strings.Builder
	// The FIRST line is the region anchor skillslint locates on, and it doubles as
	// the human's "this is generated" signal — no injected marker comment, matching
	// the shared-guardrail generator's first-line-anchor style.
	b.WriteString("## Enforcement status of these rules (generated — do not hand-edit)\n")
	b.WriteString("\n")
	b.WriteString("Regenerate with `statusgen enforcement-status` piped through the skillslint sync\n")
	b.WriteString("(`cd tools/skillslint && go run . --sync --root ../..`); the byte-diff gate in the skillslint CI job fails\n")
	b.WriteString("if this block drifts from the lint's rule registry. Hand-edit it and the gate reddens.\n")
	b.WriteString("\n")
	b.WriteString("This table reports what `statusgen --lint` enforces, **not** what the methodology\n")
	b.WriteString("requires. A rule enforced only by a tool outside the lint — a CI workflow, a desk-side\n")
	b.WriteString("guard — reads as `not enforced` here unless it is registered. The three statuses are\n")
	b.WriteString("exact: **fatal** is a `--lint` PROBLEM that makes the run exit non-zero; **advisory** is\n")
	b.WriteString("a NOTICE that is printed but never gates; **not enforced** means no lint rule checks it —\n")
	b.WriteString("it is an authoring convention only.\n")
	b.WriteString("\n")
	b.WriteString("| rule | what it checks | status |\n")
	b.WriteString("| --- | --- | --- |\n")
	for _, r := range sorted {
		b.WriteString(fmt.Sprintf("| `%s` | %s | %s |\n", r.Tag, r.Checks, r.Status))
	}
	// No trailing newline beyond the last row's: the region is compared line for
	// line, and a stray blank line at the tail would be a perpetual diff.
	return strings.TrimRight(b.String(), "\n"), nil
}

// runEnforcementStatus is the `statusgen enforcement-status` subcommand: it
// prints the generated block to stdout. It is a pure emitter — it reads no files
// and touches no tree, so it never belongs in `--lint` and needs no --root. The
// generator-and-diff half lives in skillslint (it owns the guidance copy and the
// CI byte-diff), which shells out to this emitter for the block's bytes.
func runEnforcementStatus(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintf(stderr, "statusgen enforcement-status: unexpected argument %q — the emitter takes none (it renders the compiled-in registry)\n", args[0])
		return 2
	}
	block, err := renderEnforcementBlock(lintRuleRegistry)
	if err != nil {
		fmt.Fprintln(stderr, "statusgen enforcement-status:", err)
		return 2
	}
	fmt.Fprintln(stdout, block)
	return 0
}
