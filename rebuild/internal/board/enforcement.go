package board

import (
	"errors"
	"fmt"
	"io"
)

// The table of what lint does about each rule, in the order it is printed. The skill pages carry a copy, checked byte for byte.

const (
	fatal      = "fatal"
	advisory   = "advisory"
	convention = "not enforced"
)

type enforced struct{ tag, status, checks string }

var enforcement = []enforced{
	{"bre-alternation", fatal, "a pipe in a basic-regex grep pattern (no `-E`/`-P`) is an ordinary character, so the pattern matches the Verify row itself — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief"},
	{"brief-id-duplicate", fatal, "two brief files in the tree carry the same `brief:` ID (one stream directory, one brief number, `07` and `7` alike); a file with no `brief:` frontmatter, such as a sidecar contract, carries no ID. CI lints the pull request merged with main, so a collision with main goes red; a collision between two open pull requests is caught by `statusgen newbrief` when it allots the number"},
	{"cmd-marker-ambiguous", advisory, "a Command cell with competing `cmd:` markers or no unambiguous visible command"},
	{"cmd-marker-not-honoured", advisory, "a `cmd:` span verifyrun ignores because the rendered cell may not show it as code (backslash-escaped backticks; raw HTML, a link, an image, a dollar in any spelling or a character reference in the cell's prose; a span fused to the text before it; or a marker not set apart by whitespace), so the row cannot run"},
	{"cmd-marker-overrides-command", advisory, "a `cmd:` marker that replaces a first code span which reads as a command itself (multi-word), so the row runs something other than the span a reader sees first"},
	{"cmd-marker-vacuous", advisory, "a `cmd:`-marked command that cannot fail (`true`, `:`, `exit 0`, a lone `echo`), so the row passes whatever the tree holds"},
	{"consumers-flow-verify-row", convention, `that a shared-value brief's Verify table carries at least one row exercising the cross-component flow end-to-end — a judgement call no lint decides`},
	{"consumers-followup-missing-brief", fatal, "a `consumers: follow-up <stream>/<NN>` whose target is not a brief in any stream README — the routing claim is false"},
	{"consumers-followup-no-target", advisory, "a `follow-up` routing that names no `<stream>/<NN>` target — a deferral with no holder"},
	{"consumers-followup-one-way", advisory, "a `follow-up` target that exists but never references the deferring brief back — the coverage claim is one-way"},
	{"consumers-missing-list", advisory, "a brief whose prose reads as changing a shared surface but enumerates no `consumers:` (a heuristic prompt, never a verdict)"},
	{"consumers-no-verify-row", advisory, "a brief carrying `consumers:` but no Verify row that runs `statusgen --consumers` to corroborate the routing"},
	{"consumers-out-of-scope-no-reason", advisory, "an `out-of-scope` routing with no substantive reason for the reviewer who must weigh the exclusion"},
	{"consumers-prose", advisory, "a `consumers:` written as a prose paragraph rather than a routed list, so nothing can corroborate it"},
	{"consumers-unrouted", advisory, "a `consumers:` entry that names no routing token (`fixed-here` / `follow-up` / `out-of-scope`)"},
	{"eligibility-could-not-check", advisory, `a gates: edge (or unsatisfied depends:) the eligibility evaluator could not resolve offline — an unregistered/unpublished alias, an absent sibling checkout, or a forge-backed target — which HOLDS the brief out of Next-up`},
	{"ere-literal-pipe", fatal, "a `\\|` inside a `grep -E` pattern is a literal pipe, not alternation, so the row matches almost nothing and passes blind — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief"},
	{"exit-in-prose", advisory, "an unquoted non-zero `exit N` in an Expect cell's prose, outside the leading or marked exit clause: verifyrun does not read it as the required exit, so the row is held to the exit the leading or marked clause names, else `exit 0`. A cell with neither that clause nor an output assertion is `could-not-run` only when the first unquoted `exit N` in it is non-zero; when that first mention is `exit 0`, a later non-zero mention holds nothing and the row passes on exit 0 alone (#8389). A clause that begins `exit N (could-not-check)` beside a required exit is a declared could-not-check exit, not prose, and is not listed (`docs/brief-rules.md` rule 37)"},
	{"fail-first-closure", fatal, `a risk-bearing Verify row of a closure this branch makes (verified/done, and not so at the merge-base) has no current fail-first witness, is unproven or non-discriminating, was run for an earlier command, or names a base that is neither the merge-base nor the first parent of a recorded delivering commit on the default branch's history (with one recorded, the base or the delivering commit must hold the brief at its current path) (docs/verify-row-strength.md)`},
	{"gnu-only", fatal, `a GNU-only shell construct that fails on the BSD/macOS userland a reviewer may run the row on — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief`},
	{"gorun-exit", fatal, "a `go run` in the Command cell flattens the program's exit code, so a non-zero result reads as success — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief"},
	{"gotest-run-vacuous", advisory, "a `go test -run` selector with no `--- PASS` assertion in the same command, so the row passes whether or not the named test exists, is built, or was ever renamed away (open briefs only; a closed brief's rows are summarised, not individually flagged)"},
	{"grep-pipe-zero-count", advisory, `a grep feeding a later pipeline stage under a zero-count Expect fails on its own success path under pipefail (grep exits 1 on no match), and passes on exit status alone when a match is present`},
	{"grep-zero-count", fatal, "a `grep -c` whose pass bar is satisfied by a zero count measures nothing — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief"},
	{"moving-ref", fatal, `a diff base pinned to a moving ref (a branch name, not a SHA) makes the row's result drift under it — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief`},
	{"no-output-assertion", advisory, "an Expect of exactly `exit 0` on a command whose output nobody asserts on (use `exit 0; output contains \"<literal>\"` or `exit 0; <N> lines`)"},
	{"pattern-containment-set", fatal, `a containment list that is not exactly the five containment values, on a node that is not an effect-free human decision, with a pre-selected default, or a signal pattern without exactly one containment node — containment could become an automated act`},
	{"pattern-culprit-record", fatal, `a culprit record whose fields are not the fixed six, or whose default or withheld class is not judgement, or whose withheld file is not null — a withheld or unresolved culprit could route to the mechanical exit`},
	{"pattern-decision-options", fatal, "`options`, `default` or `containment` on a node that is not a decision, a default outside the node's options, or a duplicate option — a non-decision node would carry a person's choice"},
	{"pattern-effect-exceeds-role", fatal, `a pattern node whose declared effect kind is not permitted for its role, per the role-to-effect-kind table in spec/workflow-pattern-v1.md §7 — a generated instance would carry a permission its role does not hold`},
	{"pattern-effect-target-not-owned", fatal, `a non-effect-kind pattern node declares an effect whose target is not among its own outputs — a node claiming a consequence outside its own declared output boundary`},
	{"pattern-human-floor-output", fatal, "a pattern node that outputs a human-floor artifact (`merge-commit`, `release`, `deployment`) without being a human decision, or any effect targeting one — an automated node could take an act reserved to a person"},
	{"pattern-human-role-not-decision", fatal, "a pattern node with `role: human` that is not a `kind: decision` or that declares effects — human ownership could become an automated act"},
	{"pattern-join-not-check", fatal, "a pattern's `join` names a node whose kind is not `check` — the pattern has no independent integration check"},
	{"pattern-judgement-no-default", fatal, `a signal class whose judgement exit is not a human decision with options and a default among them — the person closing the decision gets no recommended next step`},
	{"pattern-remedy-set-open", fatal, "a signal class listing a remedy outside the closed remedy set, a mechanical exit with no remedy or not kind effect, or no `.github/` refused-path while any node declares effects — an automated fix could touch gate configuration"},
	{"pattern-replay-not-mandatory", fatal, "a signal pattern with no node producing the reserved `replay-fixture` artifact, or a producer that owes it under no mandatory command claim — a fix could land with no reproduction of the failure"},
	{"pattern-review-same-role", fatal, `a pattern node whose evidence includes a review claim but shares its role with the node that produced its input — the implementer<->reviewer separation is not machine-checked`},
	{"pattern-risk-input-missing-verdict", fatal, "a pattern's `risk-input` omits one of the four risk-class verdicts (low/standard/elevated/human) — an instance of that risk class has no declared mandatory gates"},
	{"pattern-schema-violation", fatal, `a pattern file that breaks workflow-pattern-v1's shape (an unknown key, a missing field, a value outside its enum) — a generated instance would read a pattern the schema does not describe`},
	{"pattern-signal-admission-open", fatal, `a signal class admitting a trigger outside schedule/push, push from a ref other than refs/heads/main, or no admission at all while any node in the pattern declares effects — a run of unchecked provenance could reach an automated effect`},
	{"pattern-signal-input", fatal, `a signal pattern whose signal input is malformed or off an entry node, whose input classes differ from the declared signal classes, that has a node unreachable from the signal input, or whose class names a missing exit or an incomplete gate-red record — a class could escape the rules that range over the input`},
	{"pipeline-exit-sunk", fatal, `a shell pipeline whose real exit status is sunk by a later stage, so the row cannot fail — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief`},
	{"prose-led-command", advisory, "a Command cell whose lift — the `cmd:`-marked command, else the first code span — is not a command: a prose mention (a file, a path, an `owner/repo`, a code identifier, a word ahead of the real command), a shell comment, or a shell no-op (`:`, a cmd.exe `REM` / `::` remark); verifyrun and the desk executors record the row could-not-run. Fix a mention by marking the real command with a `cmd:` code span; fix a comment or no-op, marked or not, by replacing it with the command that performs the check"},
	{"rE2-literal-pipe", fatal, "a `\\|` inside a `go test -run`/`-bench` selector is a literal pipe in RE2, not alternation — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief"},
	{"runtime-resource-claim-without-principal", fatal, `a runtime resource claim (or a release of a claimed resource) not authorized by a human or organization principal, or ownership no succeeded claim backs`},
	{"runtime-resource-credential-not-rotated", fatal, `a runtime resource claim with no recorded rotation of the agent credential, or a release with no recorded revocation`},
	{"runtime-resource-credential-outlives-ttl", fatal, `a runtime resource whose agent credential lifetime exceeds the resource's ttl`},
	{"runtime-resource-expired", fatal, `an unclaimed runtime resource past its ttl, or a claimed one past its retention, still recorded as live`},
	{"runtime-resource-receipt-missing", fatal, `a runtime resource effect recorded succeeded with no adapter receipt`},
	{"runtime-resource-schema-violation", fatal, `a runtime resource record that breaks runtime-resource-v1's shape, repeats an effect id, or carries a ttl, lifetime or timestamp the rules cannot evaluate`},
	{"runtime-resource-state-unsupported", fatal, `a runtime resource record whose state is not the one its receipts support, read in order (the latest authoritative observation wins), or whose receipt time is outside its effect's window`},
	{"runtime-resource-ttl-exceeds-bound", fatal, `a runtime resource requested for longer than its adapter's registered max-ttl`},
	{"runtime-resource-unknown-adapter", fatal, `a runtime resource record whose adapter is not in the adapter registry, is not registered for the record's class, or does not implement a verb the record uses`},
	{"runtime-resource-unreconciled-effect", fatal, `a runtime resource effect with outcome unknown left unreconciled, or another effect issued while one is pending`},
	{"runtime-resource-unreconciled-release", fatal, `a runtime resource release counted done with no later reconcile receipt observing the resource absent`},
	{"shredded-cell", fatal, "a raw `|` in the Command cell is read as a table delimiter, truncating the command and shifting every later column — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief"},
	{"stream-cap", fatal, `a change that adds an active stream past the per-root active-stream cap (ASSAY_STREAM_CAP) with no offsetting park — no net new streams past the cap`},
	{"stream-source", fatal, "a newly active stream must cite a readable `spec:` with an `approved` or `routed` lifecycle header"},
	{"table-touches-no-files", advisory, "no Verify command references any path the brief's `files:` declares, so the table may prove nothing about the change (an unparseable `files:` is COULD-NOT-CHECK)"},
	{"trivially-green", advisory, "a command that exits 0 whatever the tree holds — `true`, `echo ok`, a trailing `|| true`, a `git log --grep` with no count, or an existence test on a path the brief itself declares"},
	{"unsubstituted-metavar", fatal, "an unsubstituted `<metavar>` placeholder left in the Command cell, so the row cannot be run as written — fatal for a closure this branch makes (verified/done, and not so at the merge-base); a NOTICE on every other brief"},
	{"verify-row-portability", advisory, `a Verify row hardcodes /tmp, sh/bash -c or findstr without an explicit OS marker (TMPDIR fallback is exempt)`},
	{"verify-unplaced-rows", fatal, "a closure this branch makes whose `## Verify` section holds text `statusgen verifyrun` cannot place and that looks like Verify rows: a numbered row that lost its table header (a prose paragraph split the table), a table headed `Expect` with no `Command` column, or a row too short to reach `Command`. A `Failure mode | Caught by` map, a mutation map or a legend is not Verify-shaped and is not reported"},
}

const enforcementHead = `## Enforcement status of these rules (generated — do not hand-edit)

Regenerate with ` + "`" + `statusgen enforcement-status` + "`" + ` piped through the skillslint sync
(` + "`" + `cd tools/skillslint && go run . --sync --root ../..` + "`" + `); the byte-diff gate in the skillslint CI job fails
if this block drifts from the lint's rule registry. Hand-edit it and the gate reddens.

This table reports what ` + "`" + `statusgen --lint` + "`" + ` enforces, **not** what the methodology
requires. A rule enforced only by a tool outside the lint — a CI workflow, a desk-side
guard — reads as ` + "`" + `not enforced` + "`" + ` here unless it is registered. The three statuses are
exact: **fatal** is a ` + "`" + `--lint` + "`" + ` PROBLEM that makes the run exit non-zero; **advisory** is
a NOTICE that is printed but never gates; **not enforced** means no lint rule checks it —
it is an authoring convention only.

| rule | what it checks | status |
| --- | --- | --- |
`

// EnforcementStatus is `statusgen enforcement-status`.
func checkEnforcement(rules []enforced) error {
	seen := map[string]bool{}
	for _, r := range rules {
		switch {
		case r.tag == "":
			return errors.New("enforcement-status: a registry rule has an empty tag")
		case !in(r.status, fatal, advisory, convention):
			return fmt.Errorf("enforcement-status: rule %q has status %q, which is not one of fatal/advisory/not enforced", r.tag, r.status)
		case seen[r.tag]:
			return fmt.Errorf("enforcement-status: rule tag %q is declared twice", r.tag)
		}
		seen[r.tag] = true
	}
	return nil
}

func EnforcementStatus(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintf(stderr, "statusgen enforcement-status: unexpected argument %q — the emitter takes none (it renders the compiled-in registry)\n", args[0])
		return 2
	}
	if err := checkEnforcement(enforcement); err != nil {
		fmt.Fprintln(stderr, "statusgen enforcement-status:", err)
		return 2
	}
	fmt.Fprint(stdout, enforcementHead)
	for _, r := range enforcement {
		fmt.Fprintf(stdout, "| `%s` | %s | %s |\n", r.tag, r.checks, r.status)
	}
	return 0
}
