package main

// verifyrun — an EXECUTION WITNESS for Verify rows (ground-truth/01, #284).
//
// THE PROBLEM. A brief's `## Verify` table enumerates the checks the work must
// survive. Its `## Evidence` section records that they were run. Until now the
// second artifact was hand-written prose: nothing bound a line of Evidence to a
// process that ever executed. `verified` was therefore self-reported, and rows
// that were red at merge shipped anyway (#701, #694, #633) with an Evidence
// section that read clean.
//
// THE MECHANISM. `statusgen verifyrun --brief <path>` runs each Verify row's
// Command in a fresh subshell at the repo root and writes back what actually
// happened — the command, the exit code, a hash of the output, the date, the
// executing identity, and the tree it ran against:
//
//	| # | Command | Result | Output | Date | Runner |
//	| 1 | `go test ./...` | pass exit=0 | sha256:6f1a0b3c9d22 | 2026-08-13 | human:alex @ b988d175ab12 |
//
// `--check` reads that table back and reports, per Verify row, whether a witness
// exists, still describes that row, and passed.
//
// THREE STATES, AND WHY could-not-run IS NOT A KIND OF FAILURE.
//
//	pass           the row ran and satisfied every constraint readable from Expect
//	fail           the row ran and contradicted one
//	could-not-run  no verdict was produced at all
//
// could-not-run is the state this whole file exists to keep separable. A binary
// pass/fail instrument has to put "the command was not found" somewhere, and
// wherever it puts it, it lies: called pass, an absent check reports green;
// called fail, it is indistinguishable from a real regression and gets muted as
// noise. Keeping it third means silence about a row is never green — which is
// the same derivation unrun.go already runs at the board level (a Verify row is
// UNRUN unless something proves it ran) applied at the row level, one layer
// down. The two interlock on purpose: `could-not-run` contains the substring
// `not-run`, which is exactly what unrunMarkerRe reads, so a could-not-run
// witness row does NOT clear the UNRUN derivation for that Verify row. A row
// nobody could run cannot be laundered into coverage by writing a witness for
// it.
//
// could-not-run covers two shapes, deliberately: the command never ran (not
// found, not executable, timed out, unsubstituted placeholder, or the shell
// itself could not bootstrap — issue #1418), AND it ran but yielded no verdict
// (Expect declares a numeric floor and the output carries no number). Both are
// "the instrument did not look"; neither may render green.
//
// It is a LOWER BOUND on the class, never the complete set. A shell reports only
// 126/127 distinctly; a row whose fixture is missing and whose command reports
// that as exit 1 is recorded `fail`, not `could-not-run`. A row whose Expect
// declares the command's own could-not-check exit (`exit 0; exit 4
// (could-not-check) when …`, expectexit.go) is `could-not-run` when the command
// returns it; an undeclared one is still `fail`. verifyrun narrows the unproven
// set — it does not close it.
//
// RUNNER ATTRIBUTION IS DERIVED, NEVER SUPPLIED.
//
// There is no `--runner` flag, and passing one is a usage error with its own
// message rather than a generic "flag not defined" — because the flag is the
// attack, not a typo. The identity comes from the process: GITHUB_ACTOR under
// GitHub Actions, otherwise the repo's git identity, rendered `human:<name>` for
// a person and verbatim for a bot/App slug. When neither is available verifyrun
// REFUSES to write anything (exit 2) instead of writing an unattributed row: a
// witness whose runner is blank is not a witness, and inventing a placeholder
// there would make "who ran this" the one field of the record that anybody could
// have written. A witness you can caption is a witness you can forge.
//
// What that does NOT establish: the environment is not a cryptographic anchor —
// whoever controls the process controls GITHUB_ACTOR and git config. The witness
// is evidence for a reviewer reading a diff, not an unforgeable attestation. Its
// real strength is that it lands in the PR next to the tree SHA it names, where
// a second person can re-run the same command and compare hashes.
//
// ── A HAZARD FOR WHOEVER AUTOMATES THIS (ground-truth/02, read this first) ───
//
// verifyrun EXECUTES SHELL COMMANDS LIFTED OUT OF A MARKDOWN FILE. On a branch
// anyone can push to, the Verify table is attacker-controlled input, and running
// it is arbitrary code execution as whoever invoked it. That is fine — required,
// even — for the thing it is: a command a person or a desk runs deliberately,
// against a tree they have looked at.
//
// It is NOT fine as an automatic pull_request-triggered job. `pull_request_target`
// or a self-hosted runner would hand a fork's PR author a shell on the runner
// with the workflow's secrets. Whoever wires this into CI must run it only on
// the `pull_request` trigger with a read-only GITHUB_TOKEN and no secrets in
// scope, or gate it behind an explicit human approval for outside contributors.
// This is why verifyrun is a deliberate sub-command and is never invoked from
// `--lint`: the lint runs everywhere, automatically, and must stay incapable of
// executing anything.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

// ---------------------------------------------------------------------------
// States
// ---------------------------------------------------------------------------

const (
	statePass        = "pass"
	stateFail        = "fail"
	stateCouldNotRun = "could-not-run"
	// stateSkipped is a FOURTH disposition, and it is neither green nor a
	// failure: an EXPLICITLY env-bound `check` row (verdict-lane/02) that this
	// CI-context run deliberately did not execute, because its verdict rests on
	// authorship+signature (R-6 c.1–3), not on re-execution. A skipped row is NOT
	// written to the Evidence witness table (there is no run to record) and does
	// not enter the exit-code fold — it is reported to the console alone, so a
	// "not selected here" can never be mistaken for a pass.
	stateSkipped = "skip"
)

// verifyEnvBoundNote is the fixed wording for a `check` row skipped in CI. It is
// a compile-time constant, not caller text, so recording it forges nothing. It
// deliberately avoids the UNRUN marker words (unrun/not-run/deferred/skipped as
// a status) and reads as the same deliberate scoping the `-t`-filter convention
// uses: the row IS run — by the runner, elsewhere — just not selected here.
const verifyEnvBoundNote = "env-bound: runner-executed, not selected here"

// verifyrunExit* are the THREE distinct exit codes. Consumers (ground-truth/02
// wires this as a required PR check) branch on them, so 1 and 2 must never be
// collapsed: "one row failed" and "one row was never looked at" prescribe
// different actions — fix the code vs fix the check.
const (
	verifyrunExitPass       = 0 // every row has a witness that matches and passed
	verifyrunExitFail       = 1 // at least one witness records a failure
	verifyrunExitCouldNot   = 2 // at least one row is unwitnessed / stale / could-not-run
	verifyrunExitUsageError = 2 // usage and refusal share the could-not-check code
)

// witnessTimeoutDefault bounds a single row. A row that hangs is not a row that
// passed; it is a row nobody has an answer for, so the timeout lands on
// could-not-run rather than fail.
const witnessTimeoutDefault = 10 * time.Minute

// witnessHeader is the Evidence table header verifyrun writes. The column names
// are the ones unrun.go's parseEvidenceRows already keys on (`#`, `Date`,
// `Runner`), so a witness table is read by the existing UNRUN derivation with no
// second parser.
const witnessHeader = "| # | Command | Result | Output | Date | Runner |\n" +
	"|---|---------|--------|--------|------|--------|"

// ---------------------------------------------------------------------------
// The witness row
// ---------------------------------------------------------------------------

// witness is one executed Verify row.
type witness struct {
	ID      string // the Verify row's "#" cell
	Command string // the command AS AUTHORED (pipes still `\|`-escaped)
	State   string // pass | fail | could-not-run
	Exit    int    // the observed exit code; -1 when nothing was executed
	OutHash string // first 12 hex of sha256(combined stdout+stderr)
	Date    string // YYYY-MM-DD
	Runner  string // derived executing identity
	// RunnerSource names WHICH source produced Runner — forge-identity / ci-env /
	// git-config (forge-neutral/07 task 5). Rendered as a trailing parenthetical on the
	// Runner cell so a reader can tell a stamped acting forge identity from a
	// host-derived one, which is what would have surfaced the D-9 disagreement without a
	// pilot to notice it. It is a derived compile-time token, never caller text.
	RunnerSource string
	Tree         string // short HEAD SHA, suffixed +dirty when the tree is modified
	// Repo is the owner/name repo this row is written INTO — the brief's own stream's
	// `repo:` frontmatter (witnessTargetRepo). It decides which form of the human the
	// on-behalf-of annotation names; "" (not stated) takes the public form, fail-closed.
	Repo string
	// HostOnBehalfOf, when set, makes OnBehalfOf the row's on-behalf-of annotation
	// verbatim ("" for none) instead of resolving it from Runner and Repo: a container
	// row records the annotation the host derived at the open step (#4208).
	HostOnBehalfOf bool
	OnBehalfOf     string
	// Sandbox names WHICH network-off sandbox stood behind the row (issue #2350):
	// sandboxUnshare (namespace-wrapped) or sandboxContainerNetns
	// (container-sandboxed), or "" for a row that ran under no sandbox. Rendered
	// as a `sandbox=<mode>` token in the Result cell (witnessSandboxOf reads it
	// back). A compile-time token, never caller text.
	Sandbox string
	// ServiceLane is serviceLaneWitnessJob for a row the disposable-PostgreSQL
	// lane served (verifyrun-services/03), rendered as a
	// `service-lane=witness-job` token right after the sandbox token; "" for
	// every other row, which then renders byte-identical.
	ServiceLane string
	// Base is the fail-first cell (verify-integrity/03); "" for an ordinary run.
	Base string
	// Reads is the row's read-set token (build-less-brittle/15), rendered as a
	// parenthetical right after the `@ <tree>` marker: `(reads sha256:<hex>)`
	// naming the recorded read-set file, or `(reads could-not-check: <why>)`.
	// "" (a row that did not execute) adds nothing.
	Reads string
	// Rule is a `holds rule` row's resolution (ruleverify.go): the register
	// commit, the cited reference, the rule's check or `judged=prose`, and a
	// digest of its statement, as Result-cell tokens. "" for every other row,
	// which then renders byte-identical.
	Rule string
	// Rule51 is the rule-51 lane's stamp (rule51.go): the tokens `verifyrun
	// --rule51` writes into the Result cell of an in-class row whose offline
	// run failed. "" for every other row, which then renders byte-identical.
	Rule51 string
	// Note is console-only commentary (why could-not-run, which Expect
	// constraints were undecidable). It is deliberately NOT written into the
	// row: the row is a record, and free text in a record is where a caption
	// gets forged.
	Note string
	// Tail is console-only too: the redacted last lines of the combined output
	// of a row that failed or exited 2 or higher (rowOutputTail), so the cause
	// of a failure or a could-not-check exit is visible in the run's console
	// record and not only as OutHash. Never written into the row (issues #9154,
	// #7192).
	Tail string
}

// row renders the witness as its Evidence table row.
//
// The Command is written back exactly as it appears in the Verify cell —
// `\|`-escaped and code-spanned — so `--check` can compare witness text to row
// text by string equality, and so a pipeline in a command does not shred the
// table it is recorded in.
func (w witness) row() string {
	result := fmt.Sprintf("%s exit=%s", w.State, exitCell(w.Exit))
	// The sandbox token sits right after `exit=` and ahead of any could-not-run
	// reason, so witnessStateRe still lifts the leading state, witnessResultRe
	// still finds `exit=`, and a row with no sandbox renders byte-identical to
	// the format before issue #2350.
	if w.State == stateAuthorAdded {
		result = fmt.Sprintf("author-added; execution exit=%s", exitCell(w.Exit))
	}
	if w.Sandbox != "" {
		result += " sandbox=" + w.Sandbox
	}
	if w.ServiceLane != "" {
		result += " service-lane=" + w.ServiceLane
	}
	if w.Rule != "" {
		result += " " + w.Rule
	}
	if w.Rule51 != "" {
		result += " " + w.Rule51
	}
	if w.State == stateAuthorAdded {
		result += "; no acceptance credit"
	}
	// A could-not-run row's REASON belongs in Evidence, not only the console: a
	// reader (or a tool) looking at the recorded table must be able to tell WHY a
	// row produced no verdict. For a cluster row that reason IS the stable,
	// greppable cluster-pending marker (verdict-lane/07) — the offline lane's
	// could-not-check hand-off, which the --cluster-pending-queue derivation reads
	// back off Evidence. Scoped to could-not-run so no pass/fail row's format
	// changes; witnessStateRe still lifts the leading state and witnessResultRe
	// still finds `exit=`, both ahead of the appended note.
	if w.State == stateCouldNotRun && w.Note != "" {
		result += " — " + w.Note
	}
	// The runner SOURCE is a trailing parenthetical AFTER the `@ <tree>` marker, on
	// purpose: verifiedrunneragree.go's runnerKey drops a runner cell's parenthetical
	// qualifier, so a source appended here does not change the runner-comparison key,
	// and a witness with no source (RunnerSource == "") renders byte-identical to the
	// pre-forge-neutral/07 format.
	//
	// On-behalf-of annotation (multi-principal/01): rendered inside a parenthetical, same
	// as RunnerSource, and for the same reason — runnerKey (verifiedrunneragree.go)
	// drops everything from the FIRST "(" onward, so this never changes the runner-
	// comparison key. "" (a human runner, or no resolvable principal) adds nothing. The
	// row's target repo decides the form of the human it names (principal.go). A
	// container row takes the annotation the host rendered at the open step instead
	// (HostOnBehalfOf, #4208): the container's own roster and remote are not the host's.
	obo := w.OnBehalfOf
	if !w.HostOnBehalfOf {
		obo = onBehalfOfSuffix(w.Runner, w.Repo)
	}
	runnerCell := runnerCellWithReads(w.Runner, w.Tree, w.Reads, obo, w.RunnerSource)
	row := fmt.Sprintf("| %s | %s | %s | sha256:%s | %s | %s |",
		w.ID, codeSpanOf(w.Command), result, w.OutHash, w.Date, runnerCell)
	// The fail-first Base cell (verify-integrity/03) is a trailing 7th cell, so
	// every positional cell above keeps its index and an ordinary run renders
	// byte-identical to before.
	if w.Base != "" {
		row += " " + w.Base + " |"
	}
	return row
}

// runnerCellText is a witness row's Runner cell: `<runner> @ <tree>`, then the
// on-behalf-of annotation and the source tag, each as a parenthetical when
// non-empty. witness.row() and the container bracket's close-step check both
// render it here, so the cell the close step requires is the cell a row writes.
func runnerCellText(runner, tree, obo, source string) string {
	return runnerCellWithReads(runner, tree, "", obo, source)
}

// runnerCellWithReads is runnerCellText with the row's read-set token placed
// right after the tree, ahead of the on-behalf-of and source parentheticals.
func runnerCellWithReads(runner, tree, reads, obo, source string) string {
	cell := fmt.Sprintf("%s @ %s", runner, tree)
	if reads != "" {
		cell += " " + reads
	}
	if obo != "" {
		cell += " (" + obo + ")"
	}
	if source != "" {
		cell += " (" + source + ")"
	}
	return cell
}

// codeSpanOf writes cmd as ONE inline code span that witnessCommandOf lifts back
// whole (#1808 review A4). A command with no backtick keeps the single-backtick
// form every existing witness row has, byte for byte. A command that contains
// backticks (authored inside a longer backtick fence) is fenced with a run one longer
// than its longest backtick run, padded with a space where it starts or ends
// with a backtick, as CommonMark requires; a single-backtick fence would close
// at the first inner backtick and the witness would record a truncated command.
func codeSpanOf(cmd string) string {
	longest, run := 0, 0
	for i := 0; i < len(cmd); i++ {
		if cmd[i] == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	if longest == 0 {
		return "`" + cmd + "`"
	}
	fence := strings.Repeat("`", longest+1)
	body := cmd
	if strings.HasPrefix(body, "`") || strings.HasSuffix(body, "`") {
		body = " " + body + " "
	}
	return fence + body + fence
}

// exitCell renders the exit code, or `-` when nothing ran. `exit=-1` would read
// as an exit code that was observed; `exit=-` reads as the absence of one.
func exitCell(code int) string {
	if code < 0 {
		return "-"
	}
	return strconv.Itoa(code)
}

// A witness row is read POSITIONALLY, cell by cell — never by scanning the row
// as one string.
//
// This is not fastidiousness; scanning the whole row is a live defect, and this
// file's own Verify table caught it. Row 5 of ground-truth/01 is
// `grep -c 'could-not-run' statusgen/verifyrun*.go`: a passing row whose COMMAND
// contains the literal text `could-not-run`. A whole-row regex found that token
// before it found `pass` and reported a green row as could-not-run. Command and
// Output cells are verbatim CONTENT — a command, a hash — and content must never
// be able to impersonate a verdict. unrun.go documents the mirror-image hazard
// (a command cell tripping the UNRUN marker) and solves it the same way.
const (
	witnessCellCommand = 1
	witnessCellResult  = 2
	witnessCellOutput  = 3
	witnessCellDate    = 4
	witnessCellRunner  = 5
	witnessCellCount   = 6
)

// witnessResultRe matches the Result cell's `exit=<code>` marker; `-` is the
// code for a row that never executed.
var witnessResultRe = regexp.MustCompile(`exit=(-|\d+)`)

// witnessHashRe matches the Output cell's fingerprint.
var witnessHashRe = regexp.MustCompile(`sha256:[0-9a-f]{6,64}`)

// witnessStateRe lifts the three-state verdict. could-not-run leads the
// alternation so the compound token is never shortened to a bare `run`.
var witnessStateRe = regexp.MustCompile(`\b(could-not-run|pass|fail)\b`)

// witnessCells splits an Evidence row, or returns nil when it is not shaped
// like a witness. Both markers are required, each in ITS OWN cell: `exit=`
// alone appears in prose Evidence already on main, and a bare `sha256:` could
// be a hash someone pasted.
func witnessCells(text string) []string {
	cells := briefdoc.SplitRowEscaped(strings.TrimSpace(text))
	if len(cells) < witnessCellCount {
		return nil
	}
	if !witnessResultRe.MatchString(cells[witnessCellResult]) {
		return nil
	}
	if !witnessHashRe.MatchString(cells[witnessCellOutput]) {
		return nil
	}
	return cells
}

// unexecutedResultRe matches the Result cell runWitnesses writes for a row it
// records WITHOUT executing it: could-not-run, exit=-, then the run's own
// reason — a prose-led row's proseLedNote (#1805) or a cluster row's
// clusterPendingMarker (verdict-lane/07), and nothing else. No sandbox token:
// a row that never started ran under no sandbox.
var unexecutedResultRe = regexp.MustCompile(`^could-not-run exit=- — (?:` + regexp.QuoteMeta(ruleProseLedCommand) + `: not executed; .+|cluster-row \(pod-runner-pending, probe=[^)]+\))$`)

// unexecutedWitnessCells splits a row runWitnesses wrote for a Verify row it
// never executed, or returns nil for any other row. witnessCells refuses such
// a row because its Output cell is a bare `sha256:`: nothing ran, so there was
// no output to hash. The row is could-not-run by construction and carries no
// verdict a caller could read as a pass. Only the close step reads it
// (#9270); every other witness reader still goes through witnessCells alone.
func unexecutedWitnessCells(text string) []string {
	cells := briefdoc.SplitRowEscaped(strings.TrimSpace(text))
	if len(cells) < witnessCellCount {
		return nil
	}
	if strings.TrimSpace(cells[witnessCellOutput]) != "sha256:" {
		return nil
	}
	if !unexecutedResultRe.MatchString(strings.TrimSpace(cells[witnessCellResult])) {
		return nil
	}
	return cells
}

// isWitnessRow reports whether an Evidence row was written by verifyrun.
func isWitnessRow(text string) bool { return witnessCells(text) != nil }

// witnessStateOf reads the verdict out of a witness row's Result cell.
func witnessStateOf(text string) string {
	cells := witnessCells(text)
	if cells == nil {
		return ""
	}
	m := witnessStateRe.FindStringSubmatch(cells[witnessCellResult])
	if m == nil {
		return ""
	}
	return m[1]
}

// witnessCommandOf lifts the Command cell of a witness row. Returns "" when the
// row is malformed — which `--check` then treats as a text mismatch, i.e.
// could-not-check, never pass.
func witnessCommandOf(text string) string {
	return witnessRowCommand(witnessCells(text))
}

// witnessRowCommand reads the Command cell of an already-split witness row,
// which verifyrun wrote as exactly one span. It is the single span read over
// witness rows (the #1805 choke-point guard allow-lists only this function);
// nil cells read as "". The close step reuses it for the run's own unexecuted
// row (#9270).
func witnessRowCommand(cells []string) string {
	if cells == nil {
		return ""
	}
	return briefdoc.CodeSpan(cells[witnessCellCommand])
}

// The tree token follows the Runner cell's ` @ ` marker (witness.row() writes
// `<runner> @ <tree>`, optionally followed by one or more parenthetical
// qualifiers). evaluation.ParseRunnerCell, the one Runner-cell parser, stops it
// at the first space or `(` so a trailing on-behalf-of/RunnerSource
// parenthetical is never swallowed into the tree token; for a v2 cell it is the
// schema marker `[w2]`, which no git revision resolves.

// witnessTreeOf lifts the tree SHA (possibly `+dirty`/`+unknown`-suffixed, or
// `no-git`) a witness row recorded — graph-execution/03's coverage rule reads
// this to compare against the item's revision. Returns "" when the row is
// malformed or carries no tree marker, which the caller treats as "nothing to
// compare", never as a match.
func witnessTreeOf(text string) string {
	cells := witnessCells(text)
	if cells == nil {
		return ""
	}
	return evaluation.ParseRunnerCell(cells[witnessCellRunner]).Tree
}

// ---------------------------------------------------------------------------
// Expect — what "pass" means for a row
// ---------------------------------------------------------------------------

// expectSpec is the machine-decidable part of an Expect cell.
//
// Expect is prose by design (brief-rule 7 asks for "expected exit/output", not a
// schema), so this parser is deliberately a READER of the conventions the corpus
// already uses rather than a new format nobody has written yet. Anything it
// cannot decide it does not pretend to decide: the exit code is always checked,
// declared constraints are checked, and the output hash is in the row so a human
// can settle the rest.
type expectSpec struct {
	exitCode int  // expected exit status (default 0)
	exitFrom bool // true when Expect named it explicitly

	// wantLine is set by the `output is `X`` convention: some line of the
	// output, trimmed, must equal X.
	wantLine string

	// minCount is set by the `≥ `N`` / `>= N` convention: the last integer on
	// the last non-empty output line must be at least N.
	minCount int
	minSet   bool

	// claims are the `output contains` / `does not contain` literals
	// (expectcontains.go, #7389); claimsUnreadable is set when a clause names
	// output but its literal cannot be read, which is never decided on the exit.
	claims           []outputClaim
	claimsUnreadable bool

	// invalid is set when Expect names a numeric constraint (an exit code or a
	// count floor) whose number does not fit an int. The constraint cannot be
	// read, so the row is never decided on what is left of the cell: it is
	// could-not-run (deskrebaseline's expectSpec.invalid is the mirror).
	invalid bool

	// proseExit is the cell's first unquoted `exit N`, when it is non-zero and
	// no leading or marked clause names the required exit (#8389). Such a row
	// may have meant its command to exit N; the reader can no longer tell, so
	// it is never a pass on the exit status (exitUndecided).
	proseExit string

	// cncExits are the exits the cell declares its command returns when it
	// could not check (`exit 4 (could-not-check) when …`, expectexit.go). A run
	// that returns one is could-not-run: neither a fail nor a pass.
	cncExits []int
}

// exitUndecided reports a row whose required exit the reader cannot settle:
// the cell names a non-zero exit only in prose and nothing else in it is
// decidable. Its verdict is could-not-run, never the exit-status-only pass,
// and no witness of it is credited as a pass (#8389).
func (e expectSpec) exitUndecided() bool {
	return e.proseExit != "" && !e.decidable()
}

// decidable reports whether Expect said anything beyond the default exit code.
// When it did not, `pass` rests on the exit status alone — recorded honestly in
// the run log rather than dressed up as a full verdict.
func (e expectSpec) decidable() bool {
	return e.exitFrom || e.wantLine != "" || e.minSet || len(e.claims) > 0 || e.claimsUnreadable
}

var (
	// `output is `rc=0`` — the dominant convention in the corpus.
	expectOutputIsRe = regexp.MustCompile("(?i)output\\s+is\\s+`([^`]*)`")
	// ` or more` directly after an `output is `N`` span whose literal is a bare
	// count: the clause is a numeric floor, not an exact line (#1702).
	expectOrMoreRe = regexp.MustCompile(`(?i)^\s+or\s+more\b`)
	bareCountRe    = regexp.MustCompile(`^\d+$`)
	// `exit 0`, `exit=1`, `exit code 2`. Requires the digits to follow
	// immediately so prose like "its own exit, not pass" does not match. Only
	// a leading or marked clause counts as the required exit (expectexit.go).
	expectExitRe = regexp.MustCompile(`(?i)\bexit(?:\s+code)?\s*=?\s*(\d+)`)
	// `≥ `1``, `>= 4`, `at least 2`.
	expectMinRe = regexp.MustCompile("(?i)(?:≥|>=|at least)\\s*`?(\\d+)`?")
	// trailing integer on a line — `12`, `path/to/file.go:12`.
	trailingIntRe = regexp.MustCompile(`(\d+)\D*$`)
	// a backtick-delimited code span. A backticked token in an Expect cell is a
	// QUOTED LITERAL — an output token, a filename, a claim string — never the
	// row's own required process exit, which the corpus always writes UNQUOTED
	// (`exit 0`, `exit NON-zero`, `exit code 2`). It is stripped before the exit
	// is read so that a backticked `exit=N` — the token a `(...) ; echo exit=$?`
	// control row PRINTS to stdout as its evidence — is not misread as the
	// compound's own exit status. The compound always exits 0 by construction, so
	// reading that printed token as a required non-zero exit reddened every such
	// row (#955).
	expectCodeSpanRe = regexp.MustCompile("`[^`]*`")
)

// parseExpect reads an Expect cell into the constraints verifyrun can check.
func parseExpect(expect string) expectSpec {
	spec := expectSpec{exitCode: 0}
	// The output convention is read FIRST and its match is then removed, so a
	// digit inside the expected output (`output is `rc=2``) can never be
	// mistaken for an expected exit code.
	rest := expect
	if m := expectOutputIsRe.FindStringSubmatchIndex(expect); m != nil {
		lit := strings.TrimSpace(expect[m[2]:m[3]])
		// `output is `1` or more` states a floor, the same constraint as
		// `≥ `1``. Reading it as the exact line `1` failed every row whose
		// count was above the floor (#1702).
		if bareCountRe.MatchString(lit) && expectOrMoreRe.MatchString(expect[m[1]:]) {
			n, err := strconv.Atoi(lit)
			spec.minCount, spec.minSet = n, true
			spec.invalid = err != nil
		} else {
			spec.wantLine = lit
		}
		rest = expectOutputIsRe.ReplaceAllString(expect, " ")
	}
	// The required PROCESS exit is read only from the UNQUOTED text: backticked
	// tokens are quoted literals (see expectCodeSpanRe), and a `(...) ; echo
	// exit=$?` control row writes the exit it is asserting as a backticked stdout
	// token (`exit=1`) precisely because the compound itself always exits 0. The
	// min-count convention legitimately quotes its floor (`≥ `1``), so it still
	// reads the backticks-intact text — only the exit parse sees them stripped.
	// Of that text, only a leading or a marked exit clause sets the required
	// exit; an `exit N` in the prose after it names a code the program under
	// test returns, not the row's own exit (#8389, expectexit.go).
	exitRest := expectCodeSpanRe.ReplaceAllString(rest, " ")
	if digits, _, ok := requiredExitMatch(exitRest); ok {
		if n, err := strconv.Atoi(digits); err == nil {
			spec.exitCode, spec.exitFrom = n, true
		} else {
			spec.invalid = true
		}
	}
	// Beside a named required exit, a clause `exit N (could-not-check)`
	// declares the exit the command returns when it did not look. Without a
	// required exit the declaration is not read: the cell would not say what
	// passes (expectexit.go).
	if spec.exitFrom {
		codes, _, invalid := declaredCNCExits(exitRest)
		spec.cncExits = codes
		spec.invalid = spec.invalid || invalid
	}
	// With no leading or marked clause, the FIRST unquoted `exit N` is the one
	// the earlier reader took as the required exit. When it is non-zero, the
	// row may have meant its command to exit N, so the row is held undecided
	// rather than passed on exit 0 (exitUndecided). A first mention of exit 0
	// is the default either way and holds nothing.
	if !spec.exitFrom {
		if m := expectExitRe.FindStringSubmatch(exitRest); m != nil && strings.TrimLeft(m[1], "0") != "" {
			spec.proseExit = strings.Join(strings.Fields(m[0]), " ")
		}
	}
	// A `≥ N` beside an `output is `M` or more` floor: both are declared, so
	// the stricter (larger) one binds. Keeping only the first would let the
	// looser floor pass a count the other forbids.
	if m := expectMinRe.FindStringSubmatch(rest); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			spec.invalid = true
		} else if !spec.minSet || n > spec.minCount {
			spec.minCount, spec.minSet = n, true
		}
	}
	// Containment clauses only ADD constraints: they are read from the whole
	// cell and change nothing the exit, line and floor reads above found.
	spec.claims, spec.claimsUnreadable = parseOutputClaims(expect)
	return spec
}

// exitUndecidedNote is the could-not-run note of a row whose Expect names its
// only exit in prose (expectSpec.exitUndecided).
const exitUndecidedNote = "expect: names %s only in prose, not as a leading or marked exit clause, and nothing else in the Expect cell is decidable — the required exit is undecided; lead the cell with the exit the command must return, or quote a code the program under test returns and add an output assertion (#8389)"

// cncExitNote is the could-not-run note of a run that returned an exit its
// Expect declares as could-not-check (expectSpec.cncExits).
const cncExitNote = "exit %d, which the Expect cell declares as could-not-check — the command ran and reported that it did not look, so the row has no verdict"

// verdict decides pass/fail/could-not-run for an executed row.
//
// The order matters. Anything that means "no verdict was produced" is settled
// before any comparison runs, so a could-not-run row can never fall through into
// a pass on a coincidence (exit 127 is, after all, not exit 0 — but a row that
// EXPECTS 127 must still not pass on a command that does not exist).
func (e expectSpec) verdict(res runResult) (state, note string) {
	if res.couldNotRun {
		return stateCouldNotRun, res.reason
	}
	if e.invalid {
		// A declared number the reader cannot hold is a constraint it cannot
		// check; deciding the row on the rest of the cell would drop it.
		return stateCouldNotRun, "Expect names a number too large to read; the row is not decided on the rest of the cell"
	}
	// The cell names a non-zero exit only in prose and decides nothing else:
	// whether the command had to exit with it is unknown, so the row neither
	// passes on its exit status nor fails against a guessed one (#8389).
	if e.exitUndecided() {
		return stateCouldNotRun, fmt.Sprintf(exitUndecidedNote, e.proseExit)
	}
	if res.exit != e.exitCode {
		// The cell declares this exit as its command's could-not-check: the
		// command ran and reported that it did not look, so the row has no
		// verdict. Recording it as fail would call a missing check a
		// regression; it is never a pass either.
		if slices.Contains(e.cncExits, res.exit) {
			return stateCouldNotRun, fmt.Sprintf(cncExitNote, res.exit)
		}
		// A count-floor row whose last stage counted 0 after an upstream stage
		// exited 126 or 127 is could-not-run (#5826): the shell reported that it
		// could not execute or find that command. Any other upstream status,
		// 1 included, stays fail: a failing test and a filter with no match both
		// exit 1, so that status cannot show the command did not run.
		if e.exitCode == 0 && e.minSet && res.exit != 0 {
			if n, ok := lastInt(res.output); ok && n == 0 {
				if note, hit := upstreamNotRunNote(res.stages, e.minCount); hit {
					return stateCouldNotRun, note
				}
			}
		}
		return stateFail, fmt.Sprintf("exit %d, expected %d", res.exit, e.exitCode)
	}
	if e.wantLine != "" && !outputHasLine(res.output, e.wantLine) {
		return stateFail, fmt.Sprintf("no output line equals %q", e.wantLine)
	}
	if e.minSet {
		n, ok := lastInt(res.output)
		if !ok {
			// Expect declared a numeric floor; the output carries no number to
			// compare it against. The command ran, but the check did not
			// produce a verdict — which is could-not-run, not pass. Calling
			// this pass on the exit status alone is exactly the failure mode
			// the three-state rule exists to prevent.
			return stateCouldNotRun, fmt.Sprintf("Expect requires a count ≥ %d but the output carries no number to read", e.minCount)
		}
		if n < e.minCount {
			return stateFail, fmt.Sprintf("count %d is below the expected minimum %d", n, e.minCount)
		}
	}
	for _, c := range e.claims {
		if c.absent && bytes.Contains(res.output, []byte(c.literal)) {
			return stateFail, fmt.Sprintf("output contains %q, which Expect forbids", c.literal)
		}
		if !c.absent && !outputHasClaim(res.output, c.literal) {
			return stateFail, fmt.Sprintf("output does not contain %q", c.literal)
		}
	}
	// A clause naming output whose literal cannot be read: the command ran,
	// but the reader cannot say whether it met that clause, so the row is
	// could-not-run rather than a pass on the exit status (#7389).
	if e.claimsUnreadable {
		return stateCouldNotRun, unreadableContainsNote
	}
	if !e.decidable() {
		return statePass, "expect: exit-status only (nothing else in the Expect cell is machine-decidable — the output hash is the record a reviewer weighs)"
	}
	return statePass, ""
}

// outputHasLine reports whether any line of output, trimmed, equals want.
//
// CONTAINMENT, not whole-output equality, is the right reading of "output is
// `rc=0`": a row that redirects a build log and then echoes its status prints
// both, and the convention names the status line. The looseness is real and
// documented — output that states rc=1 and then rc=0 satisfies this — which is
// why the row also carries the full output hash.
func outputHasLine(output []byte, want string) bool {
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// lastInt reads the trailing integer of the last non-empty output line. It
// handles both a bare count (`3`) and grep's multi-file form
// (`statusgen/verifyrun.go:12`).
func lastInt(output []byte) (int, bool) {
	lines := strings.Split(string(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		m := trailingIntRe.FindStringSubmatch(line)
		if m == nil {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		return n, err == nil
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Execution
// ---------------------------------------------------------------------------

// runResult is the raw observation of one command.
type runResult struct {
	exit        int
	output      []byte
	couldNotRun bool
	reason      string
	reads       string // the read-set cell the recorder gave this row, if any
	// stages are the exit statuses of the last pipeline the row's shell ran, in
	// order (verifypipestage.go). nil is UNKNOWN, never "no failing stage".
	stages []int
	// origin is an admitted row's origin record for the declared values it
	// received (rowDeclaredInputs.seal), for the witness note; "" for none.
	origin string
	// redact is the row's redaction set, which runWitnessesSandboxed also
	// applies to the finished witness note; nil when the row received none.
	redact *strings.Replacer
	// serviceLane is set when the disposable-PostgreSQL lane served the row
	// (servicelane.go), and lane is the lane's witness note: the server
	// version, the image digest and the teardown result.
	serviceLane bool
	lane        string
	// forgeLane is the forge lane's witness line for a row it served
	// (rowForgeLaneWitness); "" for any other row.
	forgeLane string
}

// rowExitError is a traced row's non-zero exit: the recorder reaps the row
// itself, so there is no *exec.ExitError. code is -1 for a signal.
type rowExitError struct{ code int }

func (e rowExitError) Error() string { return "exit status " + strconv.Itoa(e.code) }

// ---------------------------------------------------------------------------
// Shell selection — resolved ONCE per run, before any row executes
// ---------------------------------------------------------------------------

// verifyShellEnv is the explicit shell override, consulted ONLY when the default
// `bash` on PATH cannot bootstrap. Named in the house `ASSAY_*` env convention
// (the same prefix ASSAY_ALLOW_CLUSTER, ASSAY_STREAM_CAP, … already use).
const verifyShellEnv = "ASSAY_VERIFY_SHELL"

// shellProbeTimeout bounds the one-shot bootstrap probe. The probe does no work
// (`<bash> -o pipefail -c 'exit 0'`), so this only has to cover process start on
// a loaded host.
const shellProbeTimeout = 30 * time.Second

// wslLauncherSignatureRe matches the distinctive stderr the Windows WSL launcher
// (`bash.exe` that is really the `wsl.exe` shim) prints when NO WSL distro is
// installed: it exits 1 with `CreateProcessCommon: execvpe(/bin/bash) failed`
// BEFORE the intended command ever runs. It is matched to (a) enrich the
// could-not-run reason and (b) back up the up-front probe should a row ever reach
// this signature; the PRIMARY detection is the probe, which fails positively on
// this launcher. Keyed to the launcher's own words so a genuine check that merely
// exits 1 is never mistaken for a bootstrap failure.
var wslLauncherSignatureRe = regexp.MustCompile(`(?i)execvpe\(/bin/bash\)|CreateProcessCommon`)

// shellPlan is the POSIX shell verifyrun runs Verify rows with, resolved ONCE per
// run by resolveShellPlan (never per row). A row is executed only when ok is
// true; otherwise the row is could-not-run — the shell never started, so the
// row's own command never ran, and recording it `fail` would be a false product
// check (issue #1418: a Windows WSL launcher with no distro exits 1 before the
// row runs).
type shellPlan struct {
	controlStreams [2]*bytes.Buffer
	bash           string   // the bash executable to invoke; "" when none is usable
	ok             bool     // a pipefail-capable bash was found AND probed clean
	reason         string   // when !ok, exactly what was tried, for the could-not-run row
	env            []string // the rows' environment; nil inherits the caller's (rowEnv)
	// stop is the run's interrupt (watchRunInterrupt): a delivered stop
	// signal cancels it, and with it every row. nil never cancels.
	stop context.Context
	// captureOutput is an opt-in base-run sink. It sees primary bytes only for
	// commands that ran; a failed write stops later rows and prevents a witness.
	captureOutput func(string, []byte) error
	// readSet, when set, records each row's read set (build-less-brittle/15,
	// Linux only); runWitnessesSandboxed narrows it to the row.
	readSet *readSetTarget
	// readCred is an admitted host run's run-scoped read-only credential
	// (runcredential.go). Only a row that reads the forge gets its file path.
	// nil leaves every row as it was.
	readCred *runReadCredential
	// rowScratch, when set (an admitted run), is the directory under which
	// each row gets its own fresh HOME and TMPDIR, removed when the row ends.
	rowScratch string
	// rowDir is the running admitted row's own scratch under rowScratch (the
	// parent of its HOME and TMPDIR), which runVerifyCommandWith sets on the
	// row's copy of the plan. It holds the row's stage-status file
	// (verifypipestage.go); "" outside an admitted run.
	rowDir string
	// rowRoster is the validated configuration to install in this execution's
	// fresh HOME (rostercopy.go, admittedRowRoster). Container rows get their
	// receipted copy; host rows the host roster's statusgen keys (#7103).
	rowRoster []byte
	// rule51 turns on the rule-51 lane (verifyrun --rule51, rule51.go).
	rule51 bool
	// rule51HostRoster is captured before any authored row runs, for the
	// pinned native companion. It is the same copy the host rows get.
	rule51HostRoster []byte
	// inherited is an admitted run's invoking environment, the only source
	// of the declared-name add-back (verifyrun-services/02). rowDeclared is
	// the running row's own declared names (verifyRow.declared), which
	// runWitnessesSandboxed sets for each row.
	inherited   []string
	rowDeclared []string
	// rowService is the running row's own service environment
	// (verifyRow.service), set beside rowDeclared.
	rowService string
	// rowForgeRead is set when the running row's own Env cell declares
	// `host:forge-read` (verifyRow.forgeRead); rowForgeInternal only on the
	// rule-51 companion's own plan. admittedRowForgeLane reads both.
	rowForgeRead     bool
	rowForgeInternal bool
	// rowPathInputs is the running row's own path-input declarations
	// (verifyRow.pathInputs, statusgen/50), set beside rowDeclared. inputRoot
	// is the run's checked --input-root, nil when the run names none.
	rowPathInputs []rowPathDecl
	inputRoot     *rowInputRoot
	// serviceLane is the run's --service-lane value, set only once the flag
	// passed serviceLaneFlagRefusal; "" when the run has no lane
	// (verifyrun-services/03). laneApproved is set per row by
	// runWitnessesSandboxed, and only in container-netns mode after the
	// run's loopback-only precheck passed. imageDigest is the run's
	// --container-image-digest, for the lane's witness note.
	serviceLane  string
	laneApproved bool
	imageDigest  string
	// rules is the DECISIONS register at the run's register commit, read once
	// when a selected row cites a rule (ruleverify.go). nil makes every
	// `holds rule` row could-not-check.
	rules *ruleRegister
}

// admittedScrubbedNote is the could-not-run note for an admitted row that
// reads inputs the scrub removed (admittedRowScrubbedRefs). It names the inputs
// and says what running the row outside admission takes, so the note never
// reads as permission to do it.
func admittedScrubbedNote(names []string) string {
	return "the row reads " + strings.Join(names, ", ") +
		", which an admitted run removes from every row's environment unless the row's own service tag declares it, so it cannot run as written here." +
		" This note is not permission to run it outside admission, where the row sees the full environment" +
		" admission removes: do that only once the row itself has been reviewed for what it reads"
}

// admittedDeclaredUnsetNote is the could-not-run note for an admitted row
// whose own service tag (verifyrun-services/02) or host tag (statusgen/50,
// a path input) declares a name the run has no value for. The row never runs
// with the name unset, so it never records its own fail.
func admittedDeclaredUnsetNote(kind string, names []string) string {
	return "the row's " + kind + " tag declares " + strings.Join(names, ", ") + ", but this run has no value for it"
}

// removeRowScratch removes an admitted run's row scratch, first making
// writable any directory a row left read-only.
func removeRowScratch(dir string) {
	if os.RemoveAll(dir) == nil {
		return
	}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(p, 0o700)
		}
		return nil
	})
	os.RemoveAll(dir)
}

// rowEnv is the environment every Verify row of the run executes in: the
// caller's own, unless the run was admitted, when it is admittedRowEnv's
// allow-list.
func (p shellPlan) rowEnv() []string {
	if p.env != nil {
		return p.env
	}
	return os.Environ()
}

// gitForWindowsBashPaths are the well-known Git-for-Windows bash locations, tried
// (in order) only when the default `bash` failed to bootstrap. Empty off Windows,
// so this whole arm is inert on Linux/macOS.
func gitForWindowsBashPaths() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	return []string{
		`C:\Program Files\Git\bin\bash.exe`,
		`C:\Program Files\Git\usr\bin\bash.exe`,
		`C:\Program Files (x86)\Git\bin\bash.exe`,
	}
}

// probeShell runs the one-shot bootstrap probe: `<bash> -o pipefail -c 'exit 0'`.
// It returns ok only when the shell STARTED, ACCEPTED `-o pipefail`, and exited 0.
// A shell that does not support pipefail the same way bash does fails the `-o
// pipefail` parse and is rejected here — which is exactly what keeps a non-POSIX
// shell (PowerShell, cmd) from ever being selected: none of them accept this argv,
// so pipefail semantics can never be silently lost by substituting one.
func probeShell(bash string) (ok bool, output []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), shellProbeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bash, "-o", "pipefail", "-c", "exit 0").CombinedOutput()
	return err == nil && ctx.Err() == nil, out
}

// shellProbeSnippet renders a short, single-line tail of a failed probe's output
// for the could-not-run reason, flagging the WSL-launcher signature when present.
func shellProbeSnippet(out []byte) string {
	s := strings.Join(strings.Fields(string(out)), " ")
	if s == "" {
		return ""
	}
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	if wslLauncherSignatureRe.MatchString(s) {
		return " (looks like the Windows WSL launcher with no distro installed): " + s
	}
	return ": " + s
}

// resolveShellPlan picks the shell every Verify row in this run will execute
// under, probing it ONCE before any row's own command runs.
//
// Order:
//  1. `bash` on PATH — the ONLY shell consulted on a healthy POSIX host, so a
//     working bash means Linux/macOS behaviour is UNCHANGED (rows run exactly as
//     before, at the cost of one cheap probe per run). The Windows fallbacks below
//     are reached only when this bash cannot bootstrap.
//  2. The explicit override ($ASSAY_VERIFY_SHELL), if set.
//  3. Git-for-Windows bash at its well-known install path(s).
//  4. None usable → ok=false, with a reason naming every candidate tried.
//
// It NEVER falls back to PowerShell or cmd: their quoting and exit-code semantics
// would silently reinterpret a Verify row's command, and none of them survives the
// `-o pipefail` probe in any case.
func resolveShellPlan() shellPlan {
	var tried []string

	if path, err := exec.LookPath("bash"); err == nil {
		ok, out := probeShell("bash")
		if ok {
			return shellPlan{bash: "bash", ok: true}
		}
		tried = append(tried, fmt.Sprintf("`bash` on PATH (%s): probe `bash -o pipefail -c 'exit 0'` failed%s", path, shellProbeSnippet(out)))
	} else {
		tried = append(tried, "`bash` is not on PATH")
	}

	if override := strings.TrimSpace(os.Getenv(verifyShellEnv)); override != "" {
		ok, out := probeShell(override)
		if ok {
			return shellPlan{bash: override, ok: true}
		}
		tried = append(tried, fmt.Sprintf("%s=%q: probe failed%s", verifyShellEnv, override, shellProbeSnippet(out)))
	} else {
		tried = append(tried, verifyShellEnv+" is unset")
	}

	for _, cand := range gitForWindowsBashPaths() {
		if _, err := os.Stat(cand); err != nil {
			tried = append(tried, fmt.Sprintf("%s: not present", cand))
			continue
		}
		ok, out := probeShell(cand)
		if ok {
			return shellPlan{bash: cand, ok: true}
		}
		tried = append(tried, fmt.Sprintf("%s: present but probe failed%s", cand, shellProbeSnippet(out)))
	}

	return shellPlan{ok: false,
		reason: "no pipefail-capable POSIX shell could be started (never falling back to PowerShell/cmd): " + strings.Join(tried, "; ")}
}

// ---------------------------------------------------------------------------
// Per-row shell dispatch (issue #1424)
// ---------------------------------------------------------------------------

// verifyOS is the OS the per-row shell-availability policy is evaluated against.
// It is runtime.GOOS in production; tests override it (with restore) to exercise
// the Windows `cmd`/`pwsh` dispatch AND the off-Windows could-not-run path on a
// POSIX host, through a fake interpreter on PATH — the same fake-on-PATH
// technique issue #1418's tests established for bash. It never widens what a real
// run does: on a real host verifyOS == runtime.GOOS, so a `cmd` row is dispatched
// only on Windows and is could-not-run everywhere else exactly as documented.
var verifyOS = runtime.GOOS

// shellDispatch resolves the interpreter argv PREFIX a row of the declared shell
// runs under (everything before the command string), or returns a could-not-run
// runResult when that shell cannot run on this OS.
//
//	sh   → the resolved bash plan (`<bash> -o pipefail -c`). Threads the once-per
//	       run probe: an un-bootstrapped shell is could-not-run (issue #1418), so
//	       every inherited `sh` row is byte-for-byte unchanged.
//	cmd  → `cmd /d /s /c` on Windows; could-not-run on any other OS. `/d` skips
//	       AutoRun, `/s /c` keeps the command string's quoting intact.
//	pwsh → `powershell -NoProfile -Command` on Windows; could-not-run otherwise.
//
// It NEVER rewrites a row's command into a different shell's syntax and never
// substitutes one shell for another: a shell the OS does not provide is reported
// as could-not-run WITH the reason, the honest three-state answer, never `fail`.
func shellDispatch(shell string, plan shellPlan) (argv []string, notRun *runResult) {
	switch shell {
	case rowShellCmd:
		if verifyOS != "windows" {
			return nil, &runResult{exit: -1, couldNotRun: true,
				reason: "cmd not available on this OS (" + verifyOS + ") — the row is marked `cmd` (Windows cmd.exe), which runs only on Windows; could-not-run here, never a product-check `fail` and never silently rewritten for another shell (issue #1424)"}
		}
		return []string{"cmd", "/d", "/s", "/c"}, nil
	case rowShellPwsh:
		if verifyOS != "windows" {
			return nil, &runResult{exit: -1, couldNotRun: true,
				reason: "pwsh not available on this OS (" + verifyOS + ") — the row is marked `pwsh` (PowerShell), which this fix dispatches only on Windows; could-not-run here, never a product-check `fail` and never silently rewritten for another shell (issue #1424)"}
		}
		return []string{"powershell", "-NoProfile", "-Command"}, nil
	default: // rowShellSh and the resolved legacy default
		if !plan.ok {
			return nil, &runResult{exit: -1, couldNotRun: true, reason: "shell bootstrap failed: " + plan.reason}
		}
		bash := plan.bash
		if bash == "" {
			bash = "bash"
		}
		return []string{bash, "-o", "pipefail", "-c"}, nil
	}
}

// runVerifyCommand executes one Verify command.
//
// "Clean subshell" means a FRESH shell per row, at the repo root, with no state
// carried from the previous row — not a scrubbed environment. Stripping the
// environment would break the majority of real rows (`go test` needs PATH, HOME
// and the Go caches) and would manufacture could-not-run results that say
// nothing about the work. What isolation buys here is that row N cannot leave a
// shell variable, a cwd, or an exported flag behind for row N+1 to pass on.
//
// stdout and stderr are captured COMBINED, in interleaved order, because that is
// what a person running the row in a terminal sees and what the Expect cells in
// the corpus are written against (`2>&1` appears in them constantly).
//
// The shell plan is resolved here for a single-row call; a MULTI-row run resolves
// it once and threads it (runWitnesses → runVerifyCommandWith), so a run probes
// the shell once, not once per row.
func runVerifyCommand(root, command string, timeout time.Duration) runResult {
	return runVerifyCommandWith(root, command, timeout, nil, resolveShellPlan(), rowShellSh)
}

// runHermetically executes a `check:ci` row with the network DISABLED.
//
// check:ci hermeticity is ENFORCED here, never merely declared (rulings.md R-6
// c.6): the row is wrapped in a network namespace so a command that reaches for
// the network is killed by the sandbox rather than trusted to be offline. When
// no such facility is available on this host (not Linux, no `unshare`, or
// unprivileged user namespaces disabled) the row is could-not-run — NOT pass:
// a hermetic check that could not be run hermetically established nothing, and
// the honest three-state answer is "I could not look", reported with the reason.
func runHermetically(root, command string, timeout time.Duration) runResult {
	return runHermeticallyWith(root, command, timeout, resolveShellPlan(), rowShellSh)
}

// runHermeticallyWith is runHermetically with the shell plan resolved ONCE by the
// caller (runWitnesses resolves it a single time for the whole run and threads it
// here), so a multi-row run probes the shell once rather than once per row. shell
// is the row's declared shell (issue #1424); check:ci rows are POSIX-shaped in
// the corpus, so this is `sh` in practice, but it is threaded through faithfully.
func runHermeticallyWith(root, command string, timeout time.Duration, plan shellPlan, shell string) runResult {
	wrapper, ok, why := networkOffWrapperFn()
	if !ok {
		return runResult{exit: -1, couldNotRun: true,
			reason: "check:ci hermetic execution requires a network-off sandbox, unavailable on this host: " + why + ". check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net`"}
	}
	return runSandboxed(root, command, timeout, wrapper, plan, shell)
}

// networkOffWrapperFn is the sandbox source runHermeticallyWith reads. It is
// networkOffWrapper in production; it is a variable only so a test can drive
// runHermeticallyWith's two outcomes — sandbox unavailable, helper refusal — on
// every host (TestNetnsHermeticPathClassifies), pinning that neither ever runs
// the row outside the sandbox or records a refusal as the row's own exit.
var networkOffWrapperFn = networkOffWrapper

// runSandboxed runs one row under a network-off wrapper and reclassifies a
// sandbox-helper refusal (netns.go) as could-not-run: the row never ran, so it
// has no verdict, and it is NEVER retried without the sandbox.
func runSandboxed(root, command string, timeout time.Duration, wrapper []string, plan shellPlan, shell string) runResult {
	return classifyNetnsRefusal(runVerifyCommandWith(root, command, timeout, wrapper, plan, shell))
}

// runVerifyCommandWith executes one Verify command, optionally under a wrapper
// argv prefix (the network-off sandbox for check:ci rows), in the shell the
// caller has already resolved (plan) and the row declared (shell — issue #1424:
// sh/cmd/pwsh, default sh). A nil wrapper runs the command directly, which is the
// env-bound `check`/legacy path.
func runVerifyCommandWith(root, command string, timeout time.Duration, wrapper []string, plan shellPlan, shell string) runResult {
	if strings.TrimSpace(command) == "" {
		return runResult{exit: -1, couldNotRun: true, reason: "the Verify row has no command"}
	}
	// A row still carrying `<placeholder>` text cannot run as literally
	// written; substituting a value here would mean the command recorded in the
	// brief is not the command that produced the witness. Reuses the same
	// detector the unfailable-row lint already applies to this corpus.
	if mv := unsubstitutedMetavars(command); len(mv) > 0 {
		return runResult{exit: -1, couldNotRun: true,
			reason: "unsubstituted placeholder(s) " + strings.Join(mv, ", ") + " — the row cannot run as written"}
	}
	// A row of an admitted run reads the forge only through the lane
	// admittedRowForgeLane opens for it (rowforgelane.go), the one decider of
	// both the row-read socket and the run credential's path. This copy of
	// plan is the row's own. A credential that cannot be had makes the row
	// could-not-run. It never runs without one and is never scored.
	if lane := admittedRowForgeLane(plan.readCred != nil || plan.rowScratch != "", plan.rowForgeRead, plan.rowForgeInternal, command); lane.open() {
		return runForgeLaneRow(lane, plan, func(p shellPlan) runResult {
			return runVerifyRowIn(root, command, timeout, wrapper, p, shell)
		})
	}
	return runVerifyRowIn(root, command, timeout, wrapper, plan, shell)
}

// runVerifyRowIn is the rest of runVerifyCommandWith, once the row's forge
// lane, if any, is set on plan.
func runVerifyRowIn(root, command string, timeout time.Duration, wrapper []string, plan shellPlan, shell string) runResult {
	// A row of an admitted run gets a HOME and a TMPDIR of its own, so it
	// finds nothing an earlier row of the run left there. plan.rowDir, their
	// parent, also holds the row's stage-status file (verifypipestage.go).
	if plan.rowScratch != "" {
		// A row tagged for the disposable-PostgreSQL lane runs only through
		// the lane's one choke point (servicelane.go), which starts its
		// server, runs the row as below and tears the server down.
		if serviceLaneRow(plan.rowService, plan.rowDeclared) {
			return runServiceLaneRow(root, command, timeout, wrapper, plan, shell)
		}
		return runAdmittedRow(root, command, timeout, wrapper, plan, shell, nil, nil)
	}
	return runRowCommand(root, command, timeout, wrapper, plan, shell)
}

// runAdmittedRow is runVerifyCommandWith for a row of an admitted run. A row
// the disposable-PostgreSQL lane serves also passes the values the lane
// generated for it (NAME=value, origin `generated`, replacing an inherited
// value of the same name) and the secrets its redaction set must also cover;
// every other row passes nil for both.
func runAdmittedRow(root, command string, timeout time.Duration, wrapper []string, plan shellPlan, shell string, generated []string, secrets []rowSecret) runResult {
	// The declared-name add-back (verifyrun-services/02): a row whose own
	// service tag declares ASSAY_TEST_* names receives their inherited
	// values, and only through the row's redaction set and origin record,
	// which are built first. Either one failing makes the row
	// could-not-check; a declared name with no value, could-not-run.
	in, why := admittedRowDeclaredInputsWith(plan.rowDeclared, plan.inherited, generated, secrets)
	if why != "" {
		return runResult{exit: -1, couldNotRun: true, reason: "could-not-check: " + why}
	}
	if len(in.unset) > 0 {
		return runResult{exit: -1, couldNotRun: true, reason: admittedDeclaredUnsetNote("service", in.unset)}
	}
	// Declared path inputs (statusgen/50): a row whose own host tag declares
	// ASSAY_INPUT_* names receives their inherited values only once each name
	// and each value passes admission, and only this row. Any refusal makes
	// the row could-not-run; an undeterminable home, could-not-check.
	if len(plan.rowPathInputs) > 0 {
		p := admittedRowPathInputs(plan.rowPathInputs, plan.inherited, plan.inputRoot)
		if p.refusal != "" {
			reason := p.refusal
			if p.couldNotCheck {
				reason = "could-not-check: " + reason
			}
			return runResult{exit: -1, couldNotRun: true, reason: reason}
		}
		if len(p.unset) > 0 {
			return runResult{exit: -1, couldNotRun: true, reason: admittedDeclaredUnsetNote("host", p.unset)}
		}
		in = in.withPaths(p)
	}
	plan = plan.withDeclared(in)
	// A row that reads an input the scrub removed (an ASSAY_* variable, or
	// any other variable the allow-list drops that the row only reads)
	// cannot run as written under admission. It is could-not-run, never a
	// fail: its own guard on the missing value would otherwise read as a
	// defect in the delivery. Nor
	// is it ever a pass: the row's text chooses this outcome, so it must
	// not be one that clears anything. The note does not grant a run
	// outside admission either, where the row sees everything the scrub
	// removed.
	if names := admittedRowScrubbedRefs(command, plan.rowEnv()); len(names) > 0 {
		return runResult{exit: -1, couldNotRun: true, reason: admittedScrubbedNote(names)}
	}
	dir, vars, err := admittedRowDirs(plan.rowScratch, plan.rowRoster)
	if err != nil {
		return runResult{exit: -1, couldNotRun: true,
			reason: "could-not-check: cannot make the row's own HOME: " + err.Error()}
	}
	defer removeRowScratch(dir)
	plan.env = withRowVars(plan.rowEnv(), vars...)
	plan.rowDir = dir
	return in.seal(runRowCommand(root, command, timeout, wrapper, plan, shell))
}

// withDeclared is p for an admitted row that receives in: the add-back in
// its environment, and its read set, when one is recorded, passed through the
// same redaction set as everything else verifyrun writes for the row.
func (p shellPlan) withDeclared(in rowDeclaredInputs) shellPlan {
	p.env = in.addBack(p.rowEnv())
	p.readSet = p.readSet.withRedact(in.redact)
	return p
}

// runRowCommand is runVerifyCommandWith past the admitted row's environment:
// it starts the row's shell and classifies the run.
func runRowCommand(root, command string, timeout time.Duration, wrapper []string, plan shellPlan, shell string) runResult {
	// Resolve the concrete interpreter argv for the row's declared shell (issue
	// #1424). For `sh` this is the bash plan resolved and PROBED once for this run
	// (resolveShellPlan): when no pipefail-capable POSIX shell could be started the
	// row NEVER RAN — the shell would exit before the row's own command — so it is
	// could-not-run with the full resolution detail, never a fabricated `fail`
	// (the Windows WSL-launcher defect, issue #1418). For `cmd`/`pwsh` this is the
	// Windows interpreter, or a could-not-run when the runner's OS does not provide
	// it — never a silent rewrite into another shell's syntax.
	shellArgv, notRun := shellDispatch(shell, plan)
	if notRun != nil {
		return *notRun
	}
	posixShell := shell != rowShellCmd && shell != rowShellPwsh

	// The row deadline derives from the run's interrupt, so a stop signal
	// delivered to statusgen cancels the row the same way the deadline does.
	ctx, cancel := context.WithTimeout(plan.rowParent(), timeout)
	defer cancel()

	// The wrapper (netnsWrapperArgv: `unshare --net --map-root-user` + the
	// statusgen lo-up/isolation helper) prefixes the shell invocation, so the
	// network namespace is entered — and loopback brought up — before any of the
	// row's own shell runs.
	//
	// For an `sh` row the shell is `bash -o pipefail`, NOT plain `sh`. Without
	// pipefail, a pipeline reports only its LAST stage's exit status, so a row
	// shaped `<a check that can silently fail> | head/tail/grep -c ...` scores the
	// trailing reader's exit — a FAILED left-hand command with a succeeding
	// reader is recorded `pass exit=0`, the worst-direction false clean (a
	// witness that a check passed when it never really ran). pipefail makes ANY
	// failing stage surface as the pipeline's own non-zero exit, so the row
	// FAILS. Non-piped commands are unaffected: a single command's exit is its
	// pipeline's exit with or without pipefail. This matches how the repo's CI
	// shell steps run. A `cmd`/`pwsh` row carries its interpreter's OWN
	// failure-propagation semantics (cmd and PowerShell do not have bash's
	// pipefail); its exit code is read faithfully from the process, and a piped
	// command in such a row is the author's to get right (issue #1424). The
	// `\|`-unescaping is a MARKDOWN-table convention, so it applies to every shell.
	argv := append(append([]string{}, wrapper...), shellArgv...)
	// An `sh` row's shell also records its last pipeline's stage statuses
	// (verifypipestage.go); cmd/pwsh rows have no PIPESTATUS.
	var probe *pipeProbe
	if posixShell {
		probe = newPipeProbe(plan.rowDir)
		defer probe.close()
	}
	argv = append(argv, probe.wrap(unescapePipes(command)))
	// The read-set recorder (build-less-brittle/15) traces an `sh` row on
	// Linux when the run names a target; it reaps the row itself, so it runs
	// the command its own way. A host that refuses the tracer runs the row
	// below as ever, its token saying why no read set was recorded.
	var reads string
	if plan.readSet != nil && posixShell {
		tr, handled := traceRow(ctx, newRowCmd(ctx, root, argv, plan, shell), plan.readSet, len(wrapper) > 0)
		if handled {
			res := classifyRowRun(plan, ctx, timeout, posixShell, tr.output, tr.err)
			if !res.couldNotRun {
				res.reads = tr.reads
				res.stages = probe.stages(res.exit)
			}
			return res
		}
		reads = tr.reads
	}
	out, err := runRowStreams(ctx, newRowCmd(ctx, root, argv, plan, shell), plan.controlStreams)
	res := classifyRowRun(plan, ctx, timeout, posixShell, out, err)
	if !res.couldNotRun {
		res.reads = reads
		res.stages = probe.stages(res.exit)
	}
	return res
}

// argvCmd is the one construction of a process verifyrun launches from an
// argv it was handed: a row's (newRowCmd) and each step of the
// disposable-PostgreSQL lane (serviceLane.run). The process gets exactly env
// and never the caller's environment: a nil env becomes an empty one, since an
// unset Env would inherit it. Each caller sets its own process group,
// directory and stdin.
func argvCmd(ctx context.Context, argv, env []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if env == nil {
		env = []string{}
	}
	cmd.Env = env
	return cmd
}

// newRowCmd builds one row's process: its own process group, the run's row
// environment, no stdin.
func newRowCmd(ctx context.Context, root string, argv []string, plan shellPlan, shell string) *exec.Cmd {
	cmd := argvCmd(ctx, argv, plan.rowEnv())
	// Keep the unchanged row deadline effective for ordinary descendants too:
	// killing only the shell leaves children holding the output pipe, so a
	// timed-out check can keep running while verifyrun waits for their EOF.
	// Reuse the same platform policy as the bounded Git reader. Unix kills the
	// owned process group; Windows retains its documented direct-child limit.
	// Do not add a short WaitDelay: it also starts after a successful shell
	// exit and could truncate valid background output before this row deadline.
	// The group kill is armed below with context.AfterFunc, not left to
	// exec's own Cancel alone: exec calls Cancel only while the shell is
	// un-reaped, and a shell that exits leaving a child on the pipe would
	// otherwise outrun the deadline.
	killWholeProcessGroup(cmd)
	cmd.Dir = root
	// On Windows a `cmd` row's command line must be built RAW, not from
	// os/exec's default per-argument escaping (issue #1424). See winCmdLine and
	// applyRowCmdLine: os/exec would wrap the row (`syscall.EscapeArg`) in an
	// extra quote pair AND backslash-escape the row's own inner quotes, which
	// `cmd /d /s /c` then does not strip — so a `findstr /c:"…"` row that runs
	// fine interactively fails under verifyrun. applyRowCmdLine is a no-op for
	// every non-`cmd` shell and on every non-Windows build, so `sh` and `pwsh`
	// rows are byte-for-byte unchanged.
	applyRowCmdLine(cmd, shell, argv)
	// A row must never be able to consume the parent's stdin: a command that
	// blocks on input would hang to the timeout and report could-not-run for a
	// reason that has nothing to do with the check.
	cmd.Stdin = nil
	return cmd
}

// runRowCmd runs an untraced row to completion and returns its combined
// output and wait error.
func runRowCmd(ctx context.Context, cmd *exec.Cmd) ([]byte, error) {
	return runRowStreams(ctx, cmd, [2]*bytes.Buffer{})
}
func runRowStreams(ctx context.Context, cmd *exec.Cmd, streams [2]*bytes.Buffer) ([]byte, error) {
	// One buffer for both streams, as CombinedOutput gives: exec shares a
	// single pipe when Stdout and Stderr are the same writer.
	var combined bytes.Buffer
	cmd.Stdout, cmd.Stderr = &combined, &combined
	if streams[0] != nil {
		cmd.Stdout, cmd.Stderr = streams[0], streams[1]
	}
	err := cmd.Start()
	if err == nil {
		// Fires at the row deadline or on a run interrupt, whether or not the
		// shell has already been reaped; stopped once Wait has every byte.
		stopGroupKill := context.AfterFunc(ctx, func() { _ = cmd.Cancel() })
		err = cmd.Wait()
		stopGroupKill()
	}
	return combined.Bytes(), err
}

// classifyRowRun turns a finished row's output and wait error into its
// result.
func classifyRowRun(plan shellPlan, ctx context.Context, timeout time.Duration, posixShell bool, out []byte, err error) runResult {
	// A stop signal is checked first: its cancellation is not a deadline, and
	// a row it killed must never fall through to a pass/fail verdict.
	if why := plan.interruption(); why != "" {
		return runResult{exit: -1, output: out, couldNotRun: true,
			reason: why + " — the row was stopped and no verdict was produced"}
	}
	if ctx.Err() == context.DeadlineExceeded {
		return runResult{exit: -1, output: out, couldNotRun: true,
			reason: fmt.Sprintf("timed out after %s — no verdict was produced", timeout)}
	}
	var exitErr *exec.ExitError
	var tracedExit rowExitError
	switch {
	case err == nil:
		return runResult{exit: 0, output: out}
	case errors.As(err, &exitErr), errors.As(err, &tracedExit):
		code := tracedExit.code
		if exitErr != nil {
			code = exitErr.ExitCode()
		}
		// 127 = command not found, 126 = found but not executable. These are
		// the shell saying it never ran the check, and they are the only two
		// "did not run" signals a POSIX shell reports distinctly. cmd/PowerShell
		// use different codes for the same conditions (cmd's 9009), so these
		// POSIX-shell heuristics apply ONLY to an `sh` row (issue #1424) — a
		// `cmd`/`pwsh` exit is read literally as the row's own verdict.
		if posixShell && (code == 127 || code == 126) {
			return runResult{exit: code, output: out, couldNotRun: true,
				reason: "the shell could not execute the command (exit " + strconv.Itoa(code) + ")"}
		}
		// Backstop to the up-front probe: a Windows WSL launcher with no distro
		// installed exits 1 with its own distinctive error BEFORE the row's command
		// runs. That is the shell failing to bootstrap, not the row's command
		// failing, so it is could-not-run, never fail. Keyed to the exact launcher
		// signature (wslLauncherSignatureRe) so a genuine check that merely exits 1
		// is unaffected. Only meaningful for an `sh` row (the WSL launcher IS the
		// bash on PATH); a `cmd`/`pwsh` row never reaches this shim.
		if posixShell && wslLauncherSignatureRe.Match(out) {
			return runResult{exit: code, output: out, couldNotRun: true,
				reason: "shell bootstrap failed (Windows WSL launcher, no distro installed)" + shellProbeSnippet(out)}
		}
		return runResult{exit: code, output: out}
	default:
		// The shell itself could not be started.
		return runResult{exit: -1, output: out, couldNotRun: true, reason: "could not start a shell: " + err.Error()}
	}
}

// winCmdLine builds the RAW Windows command line for a `cmd.exe` Verify row
// (issue #1424). argv is the full interpreter argv the dispatcher assembled —
// the interpreter/prefix tokens followed by the row's own command string as its
// LAST element. It returns the prefix tokens verbatim, then the row wrapped in
// exactly ONE outer pair of double quotes: `cmd /d /s /c "<row>"`.
//
// WHY RAW, AND WHY ONE OUTER PAIR. os/exec on Windows constructs the process
// command line by running each argv element through syscall.EscapeArg, which —
// for the row string, because it contains spaces and quotes — wraps it in a
// quote pair AND rewrites every inner `"` as `\"`. The launched command line
// then reads `cmd /d /s /c "findstr /c:\"a b\" x"`. `cmd /s /c` strips only the
// FIRST and LAST quote after `/c` and preserves everything between verbatim, so
// the backslash-escaped inner quotes survive into findstr's argument and findstr
// rejects them. That is precisely the residual defect: the row passes when typed
// interactively (`cmd /d /s /c <line>` with no extra wrapping) yet fails under
// verifyrun. Building the line ourselves — the row wrapped in one bare outer
// pair, nothing else re-quoted — makes `/s`'s outer-quote strip hand `cmd` the
// row exactly as authored.
//
// It is deliberately shell-agnostic on its inputs (a pure string function) so it
// can be asserted from a portable test; applyRowCmdLine is what decides it should
// be used, and only for a `cmd` row on Windows.
func winCmdLine(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	prefix := argv[:len(argv)-1]
	command := argv[len(argv)-1]
	return strings.Join(prefix, " ") + ` "` + command + `"`
}

// networkOffWrapper returns the argv prefix that runs a command with the network
// namespace isolated, and whether such a facility exists on this host.
//
// The facility is `unshare --net --map-root-user`: a new, empty network
// namespace (no route off-box) entered via an unprivileged user namespace, which
// is the sandbox GitHub's Linux runner images provide and the verdict runner
// (verdict-lane/04) will use. `--map-root-user` is what makes the namespace
// creatable WITHOUT root; the process's real uid is unchanged outside the
// namespace, so the Go build/module caches (owned by the invoking user) remain
// readable. The namespace's first process is the statusgen helper (netns.go),
// which brings loopback up — a fresh namespace's `lo` starts DOWN, which made
// every local-server row fail (issue #1925) — proves isolation, then execs the
// row's shell.
//
// ok is false — with a human-legible reason — off Linux, when `unshare` is
// absent, when a live probe of unprivileged net-namespace creation fails (user
// namespaces disabled), or when the helper refuses in a live probe (lo could not
// be brought up, or the namespace is not isolated). The caller renders that as
// could-not-run: a hermetic row that cannot be run hermetically must never be
// recorded pass.
func networkOffWrapper() (prefix []string, ok bool, why string) {
	path, ok, why := netnsFacility()
	if !ok {
		return nil, false, why
	}
	self, err := os.Executable()
	if err != nil {
		return nil, false, "cannot locate the statusgen executable to run the in-namespace helper: " + err.Error()
	}
	parentNS, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		return nil, false, "cannot read this process's network namespace id: " + err.Error()
	}
	prefix = netnsWrapperArgv(path, self, parentNS)
	// Probe the WHOLE sandbox, helper included, so a host where loopback cannot be
	// brought up (or the namespace is not isolated) is could-not-run up front with
	// the helper's own reason, rather than surfacing per row.
	if out, err := exec.Command(prefix[0], append(prefix[1:], "true")...).CombinedOutput(); err != nil {
		return nil, false, "the network-off sandbox helper failed its probe (" + err.Error() + "): " + strings.TrimSpace(string(out))
	}
	return prefix, true, ""
}

// netnsFacility reports whether this host can create an unprivileged network
// namespace at all (`unshare --net --map-root-user true`), returning the
// `unshare` path. It is the raw facility check, separate from the helper probe in
// networkOffWrapper, so tests can skip ONLY where the facility is absent and
// still FAIL when the facility works but the helper does not.
func netnsFacility() (unsharePath string, ok bool, why string) {
	if runtime.GOOS != "linux" {
		return "", false, "the network sandbox uses `unshare --net`, a Linux facility, and this host is " + runtime.GOOS
	}
	path, err := exec.LookPath("unshare")
	if err != nil {
		return "", false, "`unshare` is not on PATH"
	}
	// Probe: on a host with user namespaces disabled `unshare` exists but fails
	// at run time. Detecting that here keeps a sandbox-setup failure from being
	// mislabelled as the row's own failure.
	probe := netnsWrapperArgv(path, "", "")[:3] // unshare --net --map-root-user
	if err := exec.Command(probe[0], append(probe[1:], "true")...).Run(); err != nil {
		return "", false, "`unshare --net --map-root-user` failed on this host (" + err.Error() + ") — unprivileged user namespaces may be disabled"
	}
	return path, true, ""
}

// rowTailLines and rowTailBytes bound the output tail a row that failed or
// exited 2 or higher leaves in the console record.
const (
	rowTailLines = 20
	rowTailBytes = 2048
)

// rowOutputTail is the console record of a row that executed and either
// failed its Expect (state fail) or exited 2 or higher: the last rowTailLines
// lines (at most rowTailBytes) of its combined stdout and stderr, each
// indented under a header naming the exit, which the report prints after
// "row <id>: " on verifyrun's stderr. The row's redaction set is applied to
// the whole output before it is cut, so a cut can never leave part of a
// redacted value behind, and every control or format character but a tab is
// shown as \uXXXX, so a row cannot move the console cursor or reorder the text
// a reader sees. A row that passed with exit 0 or 1, or never ran, has none.
// Exit 2 and above is how a check says it could not look (issue #9154); a
// failing row keeps its tail because inside an admitted lane nobody can re-run
// it by hand to see why it failed (issue #7192).
func rowOutputTail(res runResult, state string) string {
	if (res.exit < 2 && state != stateFail) || len(res.output) == 0 {
		return ""
	}
	out := string(res.output)
	if res.redact != nil {
		out = res.redact.Replace(out)
	}
	out = strings.TrimRight(out, "\n")
	if len(out) > rowTailBytes {
		out = out[len(out)-rowTailBytes:]
		for len(out) > 0 && !utf8.RuneStart(out[0]) {
			out = out[1:]
		}
	}
	lines := strings.Split(out, "\n")
	if len(lines) > rowTailLines {
		lines = lines[len(lines)-rowTailLines:]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "output tail (exit=%d; last %d line(s) of combined stdout+stderr):\n", res.exit, len(lines))
	for _, l := range lines {
		b.WriteString("  | ")
		for _, r := range l {
			if r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError) {
				fmt.Fprintf(&b, "\\u%04X", r)
				continue
			}
			b.WriteRune(r)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// hashOutput is the output fingerprint: the first 12 hex of sha256 over the
// combined output bytes.
//
// A HASH, not the output itself, for two reasons that point the same way. The
// witness lives in a markdown table inside a brief a human reads, and pasting
// a 400-line test log into it would drown the record it belongs to. And a hash
// is checkable by re-running: a second person gets the same 12 hex or they do
// not, with no argument about whitespace. 12 hex (48 bits) is a fingerprint for
// human comparison, not a security boundary — it is not, and must not be read
// as, tamper-proof.
func hashOutput(output []byte) string {
	sum := sha256.Sum256(output)
	return hex.EncodeToString(sum[:])[:12]
}

// ---------------------------------------------------------------------------
// Identity — derived from the executing process, never from an argument
// ---------------------------------------------------------------------------

// runnerNameRe strips a git user.name down to the token shape `human:<name>`
// takes (see corroborate.go's humanStampRe: ASCII word characters only). A name
// that reduces to nothing yields no runner at all, which fails the run closed
// rather than emitting `human:` with an empty name — the exact shape
// attribution.go documents as unparseable.
var runnerNameRe = regexp.MustCompile(`[^0-9A-Za-z_]+`)

// runnerSource* name WHICH source produced a witness runner, recorded in the witness
// so a reader can tell a stamped acting FORGE identity from a host-derived one
// (forge-neutral/07 task 5). They are compile-time constants, not caller text, so the
// source cannot be forged, and they are deliberately short and stable (greppable).
const (
	runnerSourceForge     = "forge-identity"
	runnerSourceCIEnv     = "ci-env"
	runnerSourceGitConfig = "git-config"
)

// executingRunner derives the runner from the process, in priority order, and returns
// WHICH source produced it (forge-neutral/07 tasks 4-5):
//
//  1. The acting FORGE identity: the git commit identity resolved through the roster
//     for the REPO's forge (forgeRoleRunner). On GitLab this is what fixes D-9 — the
//     acting verifier is a service account whose git identity carries no `[bot]`, so
//     the git-config path below would stamp a host-derived `human:<name>` that
//     disagrees with the Evidence table by construction; the roster resolves it to the
//     bound role identity instead. On GitHub it confirms the identity is roster-known.
//  2. GitHub Actions: GITHUB_ACTOR, the identity the workflow ran as, `<slug>[bot]`
//     verbatim for an App.
//  3. The repository's git identity. A bot identity (`[bot]` in the name or the
//     noreply email) is recorded verbatim; a person becomes `human:<name>`.
//
// ok is false when NONE is available. The caller must refuse to write a witness in
// that case — see the file header. The forbidden-runner-flag refusal (runVerifyrun) is
// unaffected: this only adds a DERIVED source ahead of the existing two, never a
// caller-settable one, so the runner remains underivable from anything the session can
// simply set.
func executingRunner(root string) (runner, source string, ok bool) {
	if r, forgeOK := forgeRoleRunner(root); forgeOK {
		return r, runnerSourceForge, true
	}
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		if actor := strings.TrimSpace(os.Getenv("GITHUB_ACTOR")); actor != "" {
			return strings.Join(strings.Fields(actor), "-"), runnerSourceCIEnv, true
		}
	}
	name := gitConfigValue(root, "user.name")
	email := gitConfigValue(root, "user.email")
	if strings.Contains(name, "[bot]") || strings.Contains(email, "[bot]") {
		if name != "" {
			return strings.Join(strings.Fields(name), "-"), runnerSourceGitConfig, true
		}
		local, _, _ := strings.Cut(email, "@")
		if local != "" {
			return strings.Join(strings.Fields(local), "-"), runnerSourceGitConfig, true
		}
	}
	candidate := name
	if candidate == "" {
		candidate, _, _ = strings.Cut(email, "@")
		// A noreply address is `<id>+<login>@users.noreply.github.com`; the
		// login is the half worth recording.
		if _, after, found := strings.Cut(candidate, "+"); found {
			candidate = after
		}
	}
	if fields := strings.Fields(candidate); len(fields) > 0 {
		candidate = fields[0]
	}
	candidate = strings.ToLower(runnerNameRe.ReplaceAllString(candidate, ""))
	if candidate == "" {
		return "", "", false
	}
	return "human:" + candidate, runnerSourceGitConfig, true
}

// forgeRoleRunner resolves the git commit identity of `root` to the roster's bound role
// identity for the REPO's forge, when one matches. It is the acting-forge-identity
// source in executingRunner's priority order (forge-neutral/07 task 4).
//
// The repo forge is detected from the origin remote (detectForge — local git, offline).
// The git identity is then matched against the roster bot set FOR THAT FORGE using the
// same per-forge rule the Evidence-actor check uses: a GitHub identity by its noreply
// slug, a GitLab identity by the service-account address shape plus the git author
// username. A match returns the bot's canonical rendering (`<slug>[bot]` on GitHub, the
// username on GitLab). No match — an unknown forge, an unconfigured roster, or a git
// identity that is nobody the roster knows — returns false, and executingRunner falls
// through to the CI-env and git-config sources. This never invents an identity: it only
// promotes a git identity the roster already recognises.
func forgeRoleRunner(root string) (string, bool) {
	forge := detectForge(root)
	if forge != forgeGitHub && forge != forgeGitLab {
		return "", false // unknown forge: nothing to resolve against, fall through
	}
	name := gitConfigValue(root, "user.name")
	email := gitConfigValue(root, "user.email")
	cfg := scanEffectiveConfig()
	switch forge {
	case forgeGitHub:
		login, _, ok := githubIdentityFromEmail(email)
		if !ok {
			return "", false
		}
		if b, found := cfg.BotIdents[strings.ToLower(login)]; found && b.Forge == forgeGitHub {
			return b.Slug + "[bot]", true
		}
	case forgeGitLab:
		if !scanGitlabServiceAccountRe.MatchString(strings.ToLower(strings.TrimSpace(email))) {
			return "", false
		}
		if b, found := cfg.BotIdents[strings.ToLower(strings.TrimSpace(name))]; found && b.Forge == forgeGitLab {
			return b.Slug, true
		}
	}
	return "", false
}

func gitConfigValue(root, key string) string {
	out, err := exec.Command("git", "-C", root, "config", "--get", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// treeSHA is the tree the commands ran against.
//
// A dirty working tree gets a `+dirty` suffix, and that suffix is load-bearing:
// without it a witness taken over uncommitted edits names a commit whose content
// is NOT what produced the output, and a re-runner checking out that SHA would
// get a different hash and conclude the witness was falsified. `+dirty` says
// "this SHA is a neighbourhood, not an address".
func treeSHA(root string) string {
	sha := gitCurrentSHA(root)
	if sha == "" {
		return "no-git"
	}
	if len(sha) > treeSHALen {
		sha = sha[:treeSHALen]
	}
	out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
	if err != nil {
		// Cannot tell whether the tree is clean — say so rather than imply it
		// is. An unqualified SHA would be a claim this run cannot support.
		return sha + "+unknown"
	}
	if strings.TrimSpace(string(out)) != "" {
		return sha + "+dirty"
	}
	return sha
}

// briefTreeSHA is treeSHA for a run of brief (#4299). The one change it does
// not count as dirty is an edit confined to brief's own `## Evidence` section:
// a witness or verdict the verifier recorded there is not source the commands
// ran against, and admission already reads such an edit as clean. Any other
// change, including an untracked file, a second changed path, an edit outside
// that section, a new section heading or a carriage return, keeps `+dirty`.
func briefTreeSHA(root, brief string) string {
	tree := treeSHA(root)
	if strings.HasSuffix(tree, "+dirty") && evidenceOnlyChange(root, brief) {
		return strings.TrimSuffix(tree, "+dirty")
	}
	return tree
}

// evidenceOnlyChange reports whether the working tree's ONLY change against
// HEAD is to brief, and brief differs from its HEAD blob only inside the
// `## Evidence` section the brief parser bounds (evidenceSectionSpan).
func evidenceOnlyChange(root, brief string) bool {
	top, err := repoTopLevel(root)
	if err != nil {
		return false
	}
	dir, err := filepath.EvalSymlinks(strings.TrimSpace(string(top)))
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(brief)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	rel = filepath.ToSlash(rel)
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain=v1", "-z", "--untracked-files=all").Output()
	if err != nil {
		return false
	}
	work, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	var briefEntry string
	for _, e := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if len(e) < 4 {
			return false
		}
		if e[3:] == rel {
			briefEntry = e
			continue
		}
		if !ownReadSetFile(dir, rel, e, string(work)) {
			return false
		}
	}
	if briefEntry == "" {
		return false
	}
	switch briefEntry[:2] {
	case " M", "M ", "MM":
	default:
		return false
	}
	head, err := headBlobCmd(dir, rel).Output()
	if err != nil {
		return false
	}
	a, okA := outsideEvidence(string(head))
	b, okB := outsideEvidence(string(work))
	return okA && okB && a == b
}

// headBlobCmd is the one Git read of a brief's HEAD blob for an Evidence-only
// comparison, shared by evidenceOnlyChange (verifyrun admission) and
// evidenceOnlyBriefEdit (consumers), so both compare against the same read and
// the launch is recorded once in git-launches.json. The caller chooses the
// environment: consumers isolates it with historyGitEnv, as all its reads are.
func headBlobCmd(dir, rel string) *exec.Cmd {
	return exec.Command("git", "-C", dir, "show", "HEAD:"+rel)
}

// ownReadSetFile reports whether one `git status --porcelain` entry is a new
// read-set file of the brief rel (build-less-brittle/15): an untracked or
// added `<brief dir>/reads/<sha256>` whose content hashes to its name and
// whose digest the brief's working Evidence names in a `reads sha256:` token.
// Another brief's read-set file, or any other path, is not.
func ownReadSetFile(top, rel, entry, work string) bool {
	switch entry[:2] {
	case "??", "A ":
	default:
		return false
	}
	p := entry[3:]
	d, name := path.Split(p)
	if strings.TrimSuffix(d, "/") != path.Join(path.Dir(rel), evaluation.ReadSetDir) || !readSetNameRe.MatchString(name) {
		return false
	}
	ev, ok := evidenceSectionText([]byte(work))
	if !ok || !strings.Contains(ev, "(reads sha256:"+name+")") {
		return false
	}
	b, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(p)))
	return err == nil && evaluation.ReadSetDigest(b) == name
}

// readSetNameRe is a read-set file's name: 64 lowercase hex digits.
var readSetNameRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// outsideEvidence is a brief's text with its `## Evidence` section's lines cut
// out, bounded exactly as the brief parser bounds them: the frontmatter fence
// is split off first, then evidenceSectionSpan finds the section in the body.
// ok is false for text the comparison cannot read the same way on both sides:
// a carriage return, an unterminated frontmatter, or no Evidence section.
func outsideEvidence(text string) (string, bool) {
	lines, body, start, end, ok := evidenceBounds(text)
	if !ok {
		return "", false
	}
	return strings.Join(lines[:body+start], "\n") + "\x00" + strings.Join(lines[body+end:], "\n"), true
}

// evidenceBounds splits text into lines and finds the body start and the
// Evidence span within the body.
func evidenceBounds(text string) (lines []string, body, start, end int, ok bool) {
	if strings.Contains(text, "\r") {
		return nil, 0, 0, 0, false
	}
	lines = strings.Split(text, "\n")
	if strings.TrimSpace(lines[0]) == "---" {
		body = -1
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				body = i + 1
				break
			}
		}
		if body < 0 {
			return nil, 0, 0, 0, false
		}
	}
	start, end, ok = evidenceSectionSpan(lines[body:])
	return lines, body, start, end, ok
}

// ---------------------------------------------------------------------------
// The run
// ---------------------------------------------------------------------------

// briefVerifyRows lifts a brief file's Verify rows (id + authored command cell +
// Expect cell), reusing the shared table parser rather than adding a second one.
type verifyRow struct {
	ID          string
	Command     string // as authored: `\|`-escaped, code span lifted
	CommandCell string // complete authored cell, including non-command context
	Expect      string
	// Class is the resolved Verify row class (verdict-lane/02): check:ci, check,
	// gate:model, gate:human. A legacy table with no Class column resolves every
	// row to `check` (legacyRowClass). Classed records whether the table opted
	// into the column — the bit that separates an explicitly env-bound `check`
	// (skipped in CI) from a legacy-default `check` (CI still re-executes it).
	Class   string
	Classed bool
	// Shell is the resolved per-row shell (issue #1424): sh (the default and the
	// whole inherited corpus), cmd, or pwsh. runWitnesses dispatches the row to
	// this shell; a shell unavailable on the runner's OS is could-not-run.
	Shell string
	// Obligations are the row's KNOWN `+`-prefixed obligation tokens
	// (briefdoc.SplitRowClassCell / verifyRowCells.obligations) — mutation,
	// flow, dereference, neighbour. graph-execution/03's coverage rule reads
	// `flow` here for the pattern join's integration check (Task item 2): a
	// `+flow` row is the one obligation token that proves a Verify row exercises
	// the cross-component path, as opposed to a site-local check.
	Obligations []string
	// ProseLed is set when the row's Command cell is one the lint flags as
	// prose-led-command (#1805): its first code span, the text the lift returns,
	// is a mention (a file, an identifier, a lone word) rather than a command.
	// runWitnesses records such a row could-not-run WITHOUT executing it, because
	// running the mention can exit 0 (`gh` with no arguments does) and record a
	// pass for a check that never ran. The value is the NOTICE's reason text.
	ProseLed string
	// RiskText is the row's authored Command and Expect cells, unlifted: the
	// text risk-bearing tagging reads (failFirstRiskyIDs). The lifted Command
	// above keeps only the code span, which would drop a `live` written in the
	// prose around it.
	RiskText string
	// declared is the names the row's own Env cell declares
	// (verifyrun-services/02), set by position from the table the row was
	// parsed from (withRowDeclared) for the run set only. The table readers
	// leave it nil, so the row comparisons above are unchanged.
	declared []string
	// service is the `service:<name>` environment the row's own Env cell
	// names (rowEnvServiceOf), set beside declared; "" for any other row.
	// The disposable-PostgreSQL lane reads it (verifyrun-services/03).
	service string
	// forgeRead is set, beside declared, when the row's own Env cell is
	// `host:forge-read` (rowforgelane.go).
	forgeRead bool
	// pathInputs is the path-input declarations of the row's own Env cell
	// (`host:<name>:NAME=kind,...`, statusgen/50), set beside declared.
	pathInputs []rowPathDecl
}

// withRowDeclared sets each row's declared names and service environment
// from section, the table rows was parsed from, by position
// (rowDeclaredLists, rowServiceList). A list that does not line up with rows
// sets none, so no row receives a value or a service.
func withRowDeclared(rows []verifyRow, section string) []verifyRow {
	lists := rowDeclaredLists(section)
	services := rowServiceList(section)
	forge := rowForgeReadList(section)
	paths := rowPathInputLists(section)
	if len(lists) != len(rows) || len(services) != len(rows) || len(forge) != len(rows) || len(paths) != len(rows) {
		return rows
	}
	for i := range rows {
		rows[i].declared = lists[i]
		rows[i].service = services[i]
		rows[i].forgeRead = forge[i]
		rows[i].pathInputs = paths[i]
	}
	return rows
}

// verifyRow carries no record of whether its ID came from a `#` cell: the
// protected-closure and acceptance-transition audits compare row slices with
// reflect.DeepEqual, and a table that adds or drops only a `#` column whose
// values equal the ordinals must still compare equal. --rows reads that bit
// from numberedVerifyRows' parallel slice instead (desktools-v2/74).
func briefVerifyRows(verifySection string) []verifyRow {
	return verifyRowsOf(verifySection, nil, nil)
}

// briefVerifyRowsWithClassCells is briefVerifyRows plus, index for index, each
// row's Class cell as authored (trimmed) — the text a witness-v2 record's
// class_sha256 digests (statusgen/36). It is a parallel slice for the same
// reason the `#` bit is: verifyRow's equality must not change.
func briefVerifyRowsWithClassCells(verifySection string) ([]verifyRow, []string) {
	var classCells []string
	rows := verifyRowsOf(verifySection, nil, &classCells)
	return rows, classCells
}

// numberedVerifyRows is briefVerifyRows plus, index for index, whether each
// row carried its own `#` cell; false means its ID is the ordinal fallback,
// which --rows refuses to select by.
func numberedVerifyRows(verifySection string) ([]verifyRow, []bool) {
	var numbered []bool
	rows := verifyRowsOf(verifySection, &numbered, nil)
	return rows, numbered
}

// verifyRowsOf parses the Verify rows; when numbered is non-nil it also
// appends each row's `#`-cell bit to it, and when classCells is non-nil each
// row's trimmed Class cell.
func verifyRowsOf(verifySection string, numbered *[]bool, classCells *[]string) []verifyRow {
	var rows []verifyRow
	// Row identity, command lift and the prose-led verdict are compiled once, by
	// the document owner (briefdoc.CompileVerification); only the class, shell
	// and obligation MEANING, which needs this package's constants, is added here.
	for _, c := range briefdoc.CompileVerification(verifySection) {
		cells := verifyRowCells{Class: c.ClassCell, Classed: c.Classed, Shell: c.ShellCell}
		rows = append(rows, verifyRow{ID: c.ID, Command: c.Command, CommandCell: c.CommandCell, Expect: c.Expect, Class: cells.class(), Classed: c.Classed, Shell: cells.shell(), Obligations: cells.obligations(), RiskText: c.CommandCell + " " + strings.TrimSpace(c.Expect), ProseLed: c.ProseLed})
		if numbered != nil {
			*numbered = append(*numbered, c.Numbered)
		}
		if classCells != nil {
			*classCells = append(*classCells, c.ClassCell)
		}
	}
	return rows
}

// parseRowSelector splits a --rows value into row IDs (desktools-v2/74). Each
// element is read the way a Verify `#` cell is (briefdoc.NormalizeRowID), so the selector
// and the Evidence reader agree on what an ID is. It returns the IDs in
// selector order and as a set, or the reason the value is refused.
func parseRowSelector(value string) ([]string, map[string]bool, string) {
	if strings.TrimSpace(value) == "" {
		return nil, nil, "the list is empty; name at least one Verify row ID"
	}
	parts := strings.Split(value, ",")
	ids, set := make([]string, 0, len(parts)), make(map[string]bool, len(parts))
	for i, part := range parts {
		id := briefdoc.NormalizeRowID(part)
		if id == "" {
			return nil, nil, fmt.Sprintf("element %d is empty; every comma-separated element names one Verify row ID", i+1)
		}
		if set[id] {
			return nil, nil, fmt.Sprintf("row %s is named twice", id)
		}
		set[id] = true
		ids = append(ids, id)
	}
	return ids, set, ""
}

// selectVerifyRows keeps, in table order, the rows the selector names, in one
// pass over rows with set lookup. It refuses a row set whose rows are not all
// keyed by a `#` cell (numbered[i], from numberedVerifyRows: the ordinal
// fallback is not a selector), an ID the rows do not carry, and an ID two rows
// share. scope names the row set in the refusal.
func selectVerifyRows(rows []verifyRow, numbered []bool, ids []string, set map[string]bool, scope string) ([]verifyRow, string) {
	count := make(map[string]int, len(ids))
	picked := make([]verifyRow, 0, len(ids))
	for i, r := range rows {
		if !numbered[i] {
			return nil, fmt.Sprintf("the Verify table has no `#` column (row %s has no `#` cell), and an ordinal is not a selector", r.ID)
		}
		if set[r.ID] {
			count[r.ID]++
			picked = append(picked, r)
		}
	}
	for _, id := range ids {
		switch n := count[id]; {
		case n == 0:
			return nil, fmt.Sprintf("%s carries no row %s", scope, id)
		case n > 1:
			return nil, fmt.Sprintf("%d Verify rows share the ID %s", n, id)
		}
	}
	return picked, ""
}

// briefSections reads a brief file's Verify and Evidence bodies.
func briefSections(path string) (verify, evidence string, err error) {
	raw, err := readFileMemo(path)
	if err != nil {
		return "", "", err
	}
	verify, evidence = briefSectionsOf(string(raw))
	return verify, evidence, nil
}

// briefSectionsOf is briefSections over brief text already in hand, so a
// committed blob and a working-tree file are split by one reader.
func briefSectionsOf(raw string) (verify, evidence string) {
	content := strings.ReplaceAll(raw, "\r\n", "\n")
	body := content
	if first, _, _ := strings.Cut(content, "\n"); strings.TrimSpace(first) == "---" {
		if _, b, ferr := splitFrontmatter(raw); ferr == nil { // one CRLF rewrite, as parseBriefFileBytes
			body = b
		}
	}
	return extractSectionByPrefix(body, "Verify"), extractEvidence(body)
}

// runWitnesses executes every Verify row and returns its witness.
//
// Execution is CLASS-AWARE (verdict-lane/02):
//   - check:ci — re-executed with the network DISABLED (runHermetically).
//   - check    — when ci is set AND the row was EXPLICITLY classed, SKIPPED with
//     the env-bound wording: it is runner-executed, and its verdict rests on
//     authorship+signature, not on a CI re-run. A legacy-default check row
//     (Classed=false) is the inherited corpus, which the scheduled main-rerun
//     must still execute — so it does NOT skip.
//   - everything else (legacy check off-CI, gate:*) — executed as before.
func runWitnesses(root string, rows []verifyRow, runner, runnerSource, tree, date string, timeout time.Duration, ci bool) []witness {
	// The shell is resolved and probed ONCE for the whole run, not once per row:
	// the probe is a subprocess, and O(rows) probes would add real overhead while
	// telling us nothing a single probe does not. It is threaded into every row's
	// execution (runVerifyCommandWith / runHermeticallyWith).
	return runWitnessesWith(resolveShellPlan(), root, rows, runner, runnerSource, tree, date, timeout, ci)
}

// runWitnessesWith is runWitnesses with the run's plan, shell and row
// environment, resolved by the caller: an admitted run passes the admitted
// environment here, so no row of it can run in the caller's.
func runWitnessesWith(plan shellPlan, root string, rows []verifyRow, runner, runnerSource, tree, date string, timeout time.Duration, ci bool) []witness {
	return runWitnessesSandboxed(plan, sandboxUnshare, root, rows, runner, runnerSource, tree, date, timeout, ci)
}

// runWitnessesSandboxed is runWitnessesWith with the run's network-off sandbox
// named (issue #2350, verifysandbox.go). sandboxUnshare wraps each check:ci row
// in `unshare --net`. sandboxContainerNetns skips that wrapper — the run is
// already inside a --network none container — and so FIRST runs the
// loopback-only precheck, once, before any row: if it refuses, every row that
// would execute is recorded could-not-run with the reason, never run. It also
// reads, once, which of the tree's module requirements the image's baked
// module cache lacks (#4683, modcachegap.go): a row that then exits non-zero
// naming one of them stopped on module resolution, so it is could-not-run; so
// is a non-zero row that captured no output at all (#5766), whose cause the
// gap can neither confirm nor exclude.
func runWitnessesSandboxed(plan shellPlan, sandbox, root string, rows []verifyRow, runner, runnerSource, tree, date string, timeout time.Duration, ci bool) []witness {
	refused := ""
	var gaps []modGap
	if sandbox == sandboxContainerNetns {
		if ok, why := loopbackOnlyPrecheck(listInterfacesFn); !ok {
			refused = containerNetnsRefusedNote(why)
		}
		gaps = runModuleCacheGap(root)
	}
	out := make([]witness, 0, len(rows))
	for _, r := range rows {
		// A cluster row (verdict-lane/07) is env-bound to a live cluster, whose
		// runner is the privileged pod runner. This is the OFFLINE lane — it holds
		// no cluster access and can NEVER run one — so it records could-not-run
		// with the stable, greppable clusterPendingMarker naming the probe, in
		// EVERY environment (not conditioned on ci). could-not-run, not skip: a
		// skip is omitted from the witness table, but the whole point of the marker
		// is that it lands in Evidence for the queue derivation and a human to grep.
		if r.Class == classCheckCluster {
			out = append(out, witness{
				ID: r.ID, Command: r.Command, State: stateCouldNotRun, Exit: -1,
				Date: date, Runner: runner, RunnerSource: runnerSource, Tree: tree,
				Note: clusterPendingMarker(clusterProbe(r.Command)),
			})
			continue
		}
		if ci && r.Classed && r.Class == classCheck {
			out = append(out, witness{
				ID: r.ID, Command: r.Command, State: stateSkipped, Exit: -1,
				Date: date, Runner: runner, RunnerSource: runnerSource, Tree: tree, Note: verifyEnvBoundNote,
			})
			continue
		}
		// A prose-led row (#1805, #1808 review A1) is never executed: its lifted
		// command is a mention, and running it measures nothing — it exits 127
		// (could-not-run anyway) or, for a word like `gh`, exits 0 and would record
		// a pass for a check that never ran. Recorded could-not-run with the lint's
		// rule tag, so the Evidence says why; a `cmd:` marker naming a real command
		// clears it, a marked comment does not (#2684).
		if r.ProseLed != "" {
			out = append(out, witness{
				ID: r.ID, Command: r.Command, State: stateCouldNotRun, Exit: -1,
				Date: date, Runner: runner, RunnerSource: runnerSource, Tree: tree,
				Note: proseLedNote(r.ProseLed),
			})
			continue
		}
		// A `holds rule` row (ruleverify.go) is never run as written: verifyrun
		// resolves the cited rule against the register at the run's register
		// commit and runs only that rule's Go test, or refuses it.
		if _, cites := holdsRuleExpect(r.Expect); cites {
			rw := runRuleRow(plan, sandbox, refused, root, r, timeout)
			out = append(out, witness{
				ID: r.ID, Command: r.Command, State: rw.state, Exit: rw.exit,
				OutHash: hashOutput(rw.output), Date: date, Runner: runner,
				RunnerSource: runnerSource, Tree: tree, Sandbox: rw.sandbox,
				Rule: rw.tokens, Note: rw.note,
			})
			continue
		}
		var res runResult
		// The recorder target, when the run has one, is narrowed to this row:
		// its read set names the row's ID and command digest.
		rowPlan := plan
		rowPlan.readSet = plan.readSet.forRow(r.ID, r.Command)
		rowPlan.rowDeclared = r.declared
		rowPlan.rowService = r.service
		rowPlan.rowForgeRead = r.forgeRead
		rowPlan.rowPathInputs = r.pathInputs
		// The lane may start a server only in container-netns mode, and only
		// once this run's loopback-only precheck has passed: the in-process
		// record that the helper approved the namespace the rows share.
		rowPlan.laneApproved = sandbox == sandboxContainerNetns && refused == ""
		// rowSandbox is the sandbox this row's network-off guarantee rests on:
		// a check:ci row's own wrapper, or — in container-netns mode — the
		// prechecked container every row runs in.
		rowSandbox := ""
		switch {
		case plan.interruption() != "":
			// The run was stopped by a signal: no later row starts.
			res = runResult{exit: -1, couldNotRun: true,
				reason: plan.interruption() + " before this row started — it was not run"}
		case refused != "":
			rowSandbox = sandbox
			res = runResult{exit: -1, couldNotRun: true, reason: refused}
		case sandbox == sandboxContainerNetns && len(r.pathInputs) > 0:
			// Path inputs are host paths, and this lane mounts none of them
			// (statusgen/50): the row never runs without its input.
			rowSandbox = sandbox
			res = runResult{exit: -1, couldNotRun: true, reason: rowInputContainerNote}
		case sandbox == sandboxContainerNetns:
			rowSandbox = sandbox
			res = runVerifyCommandWith(root, r.Command, timeout, nil, rowPlan, r.Shell)
			if why, ok := modGapReclass(res, gaps); ok {
				res.couldNotRun, res.reason = true, why
			}
		case r.Class == classCheckCI:
			rowSandbox = sandboxUnshare
			res = runHermeticallyWith(root, r.Command, timeout, rowPlan, r.Shell)
		default:
			res = runVerifyCommandWith(root, r.Command, timeout, nil, rowPlan, r.Shell)
		}
		state, note := parseExpect(r.Expect).verdict(res)
		// Nothing verifyrun writes for the row (the witness, the report line)
		// carries a value from the row's redaction set. The note is redacted
		// before the origin record joins it, so the record reads as written.
		if res.redact != nil {
			note = res.redact.Replace(note)
		}
		// The origin record of the declared values the row received
		// (verifyrun-services/02) is part of the row's witness note.
		if res.origin != "" {
			if note == "" {
				note = res.origin
			} else {
				note = res.origin + "; " + note
			}
		}
		// The lane's record (server version, image digest, teardown result)
		// leads the note of a row it served.
		if res.lane != "" {
			if note == "" {
				note = res.lane
			} else {
				note = res.lane + "; " + note
			}
		}
		// The forge lane's record (credential class, repository, grant,
		// digest, read counts; never the value) leads the note of a row it
		// served (rowforgelane.go).
		if res.forgeLane != "" {
			if note == "" {
				note = res.forgeLane
			} else {
				note = res.forgeLane + "; " + note
			}
		}
		captureFailed := false
		if plan.captureOutput != nil && !res.couldNotRun && (state == statePass || state == stateFail) {
			if err := plan.captureOutput(r.ID, res.output); err != nil {
				state, note = stateCouldNotRun, "could not retain base primary output"
				captureFailed = true
			}
		}
		// Record WHICH shell actually executed the row (issue #1424) — but only
		// when it ACTUALLY RAN under a NON-DEFAULT shell. A could-not-run row never
		// ran (its note already names the shell/OS it could not use), and every
		// `sh` row keeps a byte-identical note so the whole inherited corpus's
		// Evidence is untouched.
		if !res.couldNotRun && r.Shell != "" && r.Shell != rowShellSh {
			ran := "ran under `" + r.Shell + "`"
			if note == "" {
				note = ran
			} else {
				note = ran + "; " + note
			}
		}
		w := witness{
			ID:           r.ID,
			Command:      r.Command,
			State:        state,
			Exit:         res.exit,
			OutHash:      hashOutput(res.output),
			Date:         date,
			Runner:       runner,
			RunnerSource: runnerSource,
			Tree:         tree,
			Sandbox:      rowSandbox,
			Note:         note,
			Reads:        rowReads(tree, res),
			Tail:         rowOutputTail(res, state),
		}
		if res.serviceLane {
			w.ServiceLane = serviceLaneWitnessJob
		}
		// The rule-51 lane (rule51.go): an in-class row the offline run
		// recorded red also gets the forge form's stamp. The row itself, its
		// command and its offline result are unchanged.
		if plan.rule51 && state == stateFail && !captureFailed && plan.interruption() == "" && rule51Class(r.Command, r.Expect) {
			forgePlan := rowPlan
			forgePlan.readSet = nil
			forgePlan.rowDeclared = nil
			forgePlan.rowPathInputs = nil
			var n51 string
			w.Rule51, n51 = runRule51(forgePlan, sandbox, root, w, timeout)
			if res.redact != nil {
				n51 = res.redact.Replace(n51)
			}
			if w.Note == "" {
				w.Note = n51
			} else {
				w.Note += "; " + n51
			}
		}
		out = append(out, w)
		if captureFailed {
			break
		}
	}
	return out
}

// rowReads is an executed row's read-set token. A fail-first run (no tree)
// and a row that never started carry none; every other row carries the
// recorder's token: the one the traced run wrote, else a could-not-check
// (always so off Linux).
func rowReads(tree string, res runResult) string {
	if tree == "" || res.couldNotRun {
		return ""
	}
	if res.reads != "" {
		return res.reads
	}
	return rowReadSetToken()
}

// proseLedNote is the could-not-run note for a prose-led row: the lint's
// stable rule tag first (greppable in Evidence), then the reason and the fix.
func proseLedNote(reason string) string {
	return ruleProseLedCommand + ": not executed; the " + reason + ", not a command. " + briefdoc.ProseLedRemedy(reason)
}

// witnessTable renders a full Evidence table for a run.
//
// SKIPPED rows are omitted: a skip is the deliberate ABSENCE of a run (an
// env-bound check row not selected in CI), and writing it into the witness table
// would record a run that did not happen — the exact forgery the witness exists
// to prevent. The skip is reported to the console instead.
func witnessTable(ws []witness) string {
	var b strings.Builder
	header := witnessHeader
	for _, w := range ws {
		if w.Base != "" {
			header = witnessHeaderFailFirst // a fail-first run: the Base column
			break
		}
	}
	b.WriteString(header)
	for _, w := range ws {
		if w.State == stateSkipped {
			continue
		}
		b.WriteString("\n")
		b.WriteString(w.row())
	}
	return b.String()
}

// appendWitnessTable inserts a witness table at the END of a brief's `##
// Evidence` section, leaving everything already there untouched.
//
// APPEND, never overwrite. Evidence is a log: an implementer's run, then an
// independent verifier's re-run, then a re-verify at a later SHA are three
// separate facts, and parseEvidenceRows already unions several tables for
// exactly this reason. Rewriting the section in place would let a green re-run
// erase a red one — editing the recorded basis of a past sign-off, which is the
// falsification the surrounding checks exist to catch.
func appendWitnessTable(path, table string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(content, "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "## Evidence" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return fmt.Errorf("%s has no `## Evidence` section to append a witness to", path)
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "## ") {
			end = i
			break
		}
	}
	// Back up over the section's trailing blank lines so the table lands
	// against the content, not adrift at the section boundary.
	insert := end
	for insert > start && strings.TrimSpace(lines[insert-1]) == "" {
		insert--
	}
	block := []string{"", table}
	// Only add a trailing blank when the section did not already end in one —
	// otherwise every run stacks another blank line under the table.
	if insert >= len(lines) || strings.TrimSpace(lines[insert]) != "" {
		block = append(block, "")
	}
	merged := append([]string{}, lines[:insert]...)
	merged = append(merged, block...)
	merged = append(merged, lines[insert:]...)
	return os.WriteFile(path, []byte(strings.Join(merged, "\n")), 0o644)
}

// ---------------------------------------------------------------------------
// --check
// ---------------------------------------------------------------------------

// checkFinding is one Verify row's audit result.
type checkFinding struct {
	ID     string
	State  string // pass | fail | could-not-run | author-added (authenticated disposition)
	Detail string
}

// checkWitnesses audits an Evidence section against the current Verify table.
//
// Three questions per row, in the order that makes each meaningful: does a
// witness exist; does it still describe THIS row; did it pass. A stale witness
// (the Verify command was edited after the run) is could-not-check, not fail and
// certainly not pass — the recorded output belongs to a command that is no
// longer in the table, so nothing is known about the row as it stands today.
// Treating it as pass would make "edit the command after running it" the
// cheapest way to keep a green witness.
func checkWitnesses(verifySection, evidenceSection string) []checkFinding {
	rows := briefVerifyRows(verifySection)
	evidence := parseEvidenceRows(evidenceSection)
	var out []checkFinding
	for _, r := range rows {
		var latest string
		for _, er := range evidence[r.ID] {
			if isWitnessRow(er.Text) {
				latest = er.Text // last witness for the row wins
			}
		}
		switch {
		case latest == "":
			out = append(out, checkFinding{r.ID, stateCouldNotRun,
				"no execution witness in Evidence — run `statusgen verifyrun --brief <path>`"})
		case normalizeCommandText(witnessCommandOf(latest)) != normalizeCommandText(r.Command):
			out = append(out, checkFinding{r.ID, stateCouldNotRun,
				"the witness records a different command than the Verify row now carries — the row changed after it was run, so the recorded output proves nothing about it"})
		default:
			switch witnessStateOf(latest) {
			case statePass:
				// A `holds rule` row's pass counts only when its witness
				// records the resolved rule (ruleverify.go).
				if ok, why := ruleWitnessCredit(r.Expect, latest); !ok {
					out = append(out, checkFinding{r.ID, stateCouldNotRun, why})
					break
				}
				// A pass recorded (by an older binary) on a row now flagged
				// prose-led (#1808 review A2) measured the mention, not a check:
				// verifyrun would not run it today, so the pass proves nothing.
				if r.ProseLed != "" {
					out = append(out, checkFinding{r.ID, stateCouldNotRun, proseLedNote(r.ProseLed)})
					break
				}
				out = append(out, checkFinding{r.ID, statePass, "witness matches the row and passed"})
			case stateFail:
				// A rule-51 lane witness (rule51.go) is credited only when its
				// stamp holds; an unstamped failure is unchanged.
				stamped, credited, why := rule51Credit(r, latest)
				switch {
				case credited:
					out = append(out, checkFinding{r.ID, statePass, why})
				case stamped:
					out = append(out, checkFinding{r.ID, stateFail, "the witness records a failure; its rule-51 stamp is not credited: " + why})
				default:
					out = append(out, checkFinding{r.ID, stateFail, "the witness records a failure"})
				}
			default:
				out = append(out, checkFinding{r.ID, stateCouldNotRun,
					"the witness records could-not-run — the row produced no verdict"})
			}
		}
	}
	return out
}

// checkExitCode folds per-row findings into the process exit code.
//
// could-not-check DOMINATES a plain failure. Both are non-green, so no result
// is hidden either way, but when the two collide the run reports the weaker
// state of knowledge: "I could not establish this" is a stronger claim about the
// instrument than "this failed", and the action it prescribes (repair the check)
// has to happen before the failure count means anything.
func checkExitCode(findings []checkFinding) int {
	code := verifyrunExitPass
	for _, f := range findings {
		switch f.State {
		case stateAuthorAdded:
			continue // no acceptance credit; provenance was established by the audit
		case stateCouldNotRun:
			return verifyrunExitCouldNot
		case stateFail:
			code = verifyrunExitFail
		}
	}
	return code
}

// ---------------------------------------------------------------------------
// --lint NOTICE
// ---------------------------------------------------------------------------

// witnessNotices flags a brief the stream README calls `verified`/`done` whose
// Evidence carries no execution witness for one or more Verify rows.
//
// SEVERITY — NOTICE here; witnessAbsenceGateChecks separately rejects a NEW
// closure when a readable merge-base establishes the transition. An inherited
// closure need not predate verifyrun: the runner existed before the absence gate,
// and this function does not inspect closure history at all. Narrative Evidence
// can describe a real verification without the structured command/output record
// a witness supplies. Absence alone proves neither non-execution nor closure age.
// Preserve those historical records; never synthesize witnesses for old runs.
// Any independent re-verification records a NEW run rather than backdating one.
// ROLLED UP PER STREAM, not per brief. The unwitnessed set is the entire corpus
// closed before this mechanism existed — 141 briefs on main the day it landed —
// and 141 lines would have grown `--lint`'s notice output by half, drowning the
// findings a reader is meant to act on. An alarm nobody can read is an alarm
// nobody reads (ISA-18.2, the same reasoning behind the flood threshold). The
// roll-up loses nothing: every offending brief is still named, with its
// unwitnessed-row count, on its stream's line.
func witnessNotices(streams []*Stream) []string {
	var notices []string
	for _, s := range streams {
		var offenders []string
		firstPath := ""
		for i := range s.Briefs {
			br := &s.Briefs[i]
			if br.Status != "verified" && br.Status != "done" {
				continue
			}
			art, ok := loadBriefArtifacts(s, br.Num)
			if !ok {
				continue
			}
			rows := briefVerifyRows(art.Verify)
			if len(rows) == 0 {
				continue // no Verify table: a different check's business
			}
			evidence := parseEvidenceRows(art.Evidence)
			missing := 0
			for _, r := range rows {
				witnessed := false
				for _, er := range evidence[r.ID] {
					if isWitnessRow(er.Text) {
						witnessed = true
						break
					}
				}
				if !witnessed {
					missing++
				}
			}
			if missing == 0 {
				continue
			}
			if firstPath == "" {
				firstPath = relDisplayPath(s.Root, art.Path)
			}
			offenders = append(offenders, fmt.Sprintf("%s (%s, %d of %d rows)", br.Num, br.Status, missing, len(rows)))
		}
		if len(offenders) == 0 {
			continue
		}
		notices = append(notices, fmt.Sprintf(
			"%s: %d closed brief(s) carry Verify rows with no EXECUTION WITNESS in Evidence — %s. These rows lack structured run records; narrative Evidence may still describe verification. Absence alone establishes neither non-execution nor closure age. New closures are gated separately. Preserve historical Evidence; never fabricate past witnesses. When independent re-verification is appropriate, `statusgen verifyrun --brief %s` records a NEW run",
			s.Name, len(offenders), strings.Join(offenders, ", "), firstPath))
	}
	sort.Strings(notices)
	return notices
}

// relDisplayPath renders a brief path relative to the root when it can, so the
// NOTICE prints a command a reader can paste.
func relDisplayPath(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return path
}

// ---------------------------------------------------------------------------
// The sub-command
// ---------------------------------------------------------------------------

const verifyrunUsage = `statusgen verifyrun — execution witness for a brief's Verify rows

Usage:
  statusgen verifyrun --brief <path> [--dry-run] [--timeout <dur>] [--root <dir>] [--sandbox <mode>]
  statusgen verifyrun --brief <path> --fail-first [--base <rev>] [--delivering-commit <rev>] [--dry-run]
  statusgen verifyrun --brief <path> --rows <id>[,<id>...] [any run flags above or below]
  statusgen verifyrun --brief <path> --register-commit <40 hex> [any run flags above]
  statusgen verifyrun --check <path>
  statusgen verifyrun --open-bracket --root <home> --brief <path> --out <receipt>
  statusgen verifyrun --sandbox=container-netns --brief <path> --admission-receipt <receipt>
                      --container-image-digest sha256:<64 hex> --witness <file>
  statusgen verifyrun --close-bracket --root <home> --brief <path> --admission-receipt <receipt>
                      --witness <file>
  statusgen verifyrun --bracket-digest --witness <file> [--credit --source <40 hex> [--ci-workflow-token]]

Runs each Verify row's Command in a fresh subshell at the repo root and appends
one witness row per Verify row to the brief's ` + "`## Evidence`" + ` section:

  | # | Command | Result | Output | Date | Runner |
  | 1 | ` + "`go test ./...`" + ` | pass exit=0 | sha256:6f1a0b3c9d22 | 2026-08-13 | human:alex @ b988d175ab12 |

Flags:
  --brief <path>    brief file whose Verify table to run (or pass the path positionally,
                    after every flag: anything left after the brief is a usage
                    error and no row runs).
                    With --root, a relative path resolves against --root, never
                    the working directory; the bracket's steps resolve a
                    cross-repository tracking brief the same way. A
                    cross-repository host run reads the tracking brief its
                    admission names. With no --root, a verifier-admitted run
                    reads the brief its admission checked. A verifier-admitted
                    run refuses a spelling that does not open that brief
  --check           audit an existing witness table; runs nothing. It always audits
                    the whole Verify table (the last witness per row wins),
                    whatever --rows earlier runs used
  --dry-run         run the rows and print the witness table, but do not write it back
  --rows <ids>      run and record ONLY the named Verify rows: a comma-separated
                    list of IDs as the brief's # column carries them, spaces
                    around an ID ignored. They run in table order; the witness
                    table holds only them, under the standard (or fail-first)
                    header, so each keys by its # ID; every other row is
                    printed "row <id>: not selected" and is never run or
                    written. Refused as a usage error, running no row and
                    writing nothing (--dry-run too): an ID the table does not
                    carry (with --acceptance-record, one outside the protected
                    run set), an empty list or element, an ID named twice, an
                    ID two Verify rows share, a table with no # column, and
                    --rows with --check, --open-bracket, --close-bracket or
                    --bracket-digest. It composes with --dry-run, --fail-first
                    (the base run uses the same rows), --in-container (passed
                    to the inner run), --acceptance-record and
                    --sandbox=container-netns, whose receipt, image, witness,
                    tree and admission checks are unchanged
  --timeout <dur>   per-row wall-clock limit (default 10m); a row that times out is could-not-run
  --base-log <dir>  with --fail-first row execution only: retain base combined
                    stdout/stderr in a NEW private directory outside the admitted
                    and baseline-history homes. The absolute path must have no
                    traversal or symlink components. Files are exclusively
                    created 0600; Base cells bind full output digests and generated
                    filenames. Primary bytes are never printed. Skipped/no-run
                    rows have no log. A retention failure refuses the run.
  --root <dir>      repo root the commands run in (default: the git toplevel of the cwd);
                    a directory below its repository's toplevel is refused. A
                    cross-repository verifier run executes its rows only in the
                    admitted deliverable home (the default); any other --root,
                    and --in-container, is refused before a row runs
  --ci              CI context: EXPLICITLY-classed check (env-bound) rows are
                    SKIPPED (runner-executed, not selected here); legacy rows and
                    check:ci rows are unaffected. check:ci rows always run network-off.
  --acceptance-forge  explicitly permit fresh human-approval reads on the host.
  --source-acceptance  with --open-bracket and --acceptance-record, transport the exact
                    descriptor and table digest in the receipt. The planned Verify section
                    must equal the admitted source byte for byte. The network-off container
                    uses that source and the receipt. Close still needs the host record.
  --acceptance-record <file>  coordinate-only protected-table descriptor; same-repository
                    host execution or a closed container-netns transition bracket. One
                    Verification-Table line is a protected record: original
                    rows must equal their delivered definitions and run as
                    delivered; every delivered row the original table lacks
                    (derived from git at the coordinates, never from the file)
                    is witnessed author-added with no acceptance credit. That
                    line plus one legacy or an ordered chain of Acceptance-Transition
                    lines is a transition,
                    which needs --acceptance-forge on the host and executes the
                    canonical original-plus-approved obligation plan. A transition
                    may end with Evidence-Repair: commit=<sha> approval=<url> lines:
                    the driver's unedited comment sanctions an editorial
                    repair (Date/Runner split, added principal) that touched no
                    Verify row and no other cell; the byte-prefix check then
                    starts from the Evidence at that commit. Open and
                    close use the same record; the container executes the receipt's
                    exact planned table, requires --root and refuses
                    --acceptance-forge. It runs --fail-first for the complete
                    comparison of an approved transition (see --module-cache and
                    docs/protected-paths.md); cross-repository admission refuses it.
  --sandbox <mode>  the network-off sandbox (default unshare). unshare wraps each
                    check:ci row in ` + "`unshare --net --map-root-user`" + `.
                    container-netns is an EXPLICIT opt-in for a runner already
                    inside a container started with --network none, where the
                    engine's default seccomp profile denies that unshare: the
                    wrapper is skipped and the run first checks that loopback is
                    the only interface up — any other interface up refuses the
                    run (every row could-not-run). Each sandboxed row's Result
                    records sandbox=<mode>. Refused with --ci, under
                    GITHUB_ACTIONS=true, and with --in-container.
                    container-netns needs --admission-receipt and
                    --container-image-digest (whatever DESK_LOOP says), never
                    runs admission itself, and writes its witness to --witness.
  --open-bracket    host step before a container run: derive the Runner cell
                    on the host (runner, source, tree token, on-behalf-of;
                    could-not-attribute when there is no runner), run
                    deskdispatch --check-verifier, digest the home's tree, and
                    write the receipt (check JSON, tree, opened, runner,
                    runner_source, runner_tree, on_behalf_of) to --out, which
                    must name a new file outside the home.
  --history-out <file>  with --open-bracket, export complete admitted HEAD history
                    to a new Git object pack outside the home. Mount it read-only in
                    the container; no host config, hooks or credentials travel.
  --module-cache <dir>  with --open-bracket, run go mod download for each Go
                    module root the home lists in
                    images/verify-runner/go-module-roots.txt, bound to its
                    go.sum and the checksum database, into this new empty
                    directory outside the home (never the host's own module
                    cache), and record its digest in the receipt. Required
                    when the home lists module roots. A failed download is
                    could-not-check with no receipt; the image's baked cache
                    is never a fall-back. The step prints the container flags
                    the run needs: --network none, --read-only, the cache
                    mounted read-only at /go/pkg/mod, GOPROXY=off and
                    GOTOOLCHAIN=local. The container run checks the mount,
                    the environment and the digest before any row, and its
                    witness records Module-Cache: <digest> (#4683). With
                    --fail-first (and optional --base or
                    --delivering-commit, resolved as the container run
                    resolves them) the step also downloads the base commit's
                    module requirements into the same cache, from that
                    commit's go.mod and go.sum files, and records the base in
                    the receipt; a container --fail-first run refuses any
                    other base before a row runs (#8409). With
                    --acceptance-record the open step takes --fail-first only
                    for an approved transition, with --base and
                    --delivering-commit naming its delivery's first parent and
                    delivery as full commit ids; the container run then
                    compares the approved table at both and needs
                    --history-pack and --base-log (#9487).
  --roster-copy <file>  with --open-bracket, read the host roster through the
                    owner-checked loader and write only the keys statusgen
                    reads (trusted identities, repository set, product keys;
                    never a credential or any other key) to this new 0600 file
                    outside the home, and record its digest in the receipt.
                    The step prints the container flag that mounts the copy
                    read-only at /run/assay-roster/roster.env. Before any row
                    the container run checks the mount, the digest and that
                    the copy loads, then gives each row's fresh HOME the copy
                    as its config-home roster, so rows that run statusgen
                    --lint load it (#6904).
  --git-history <dir>  with --open-bracket on a linked worktree home, build a
                    new git directory outside the home from the admitted
                    source and the flip-corpus tags only (the objects
                    reachable from them, HEAD and origin/main at the source,
                    each tag under refs/tags/corpus/flipcorpus/ and no other
                    ref, an index of the source's tree; no host config,
                    hooks, remotes or credentials), and record its digest in
                    the receipt (#9263). The step prints the container flag that
                    mounts it read-only at the gitdir the home's .git file
                    names. Before any row the container run checks that
                    path, the read-only mount and the digest, so head rows
                    that read git history run in the container (#6998).
                    The open step also prints --user <uid>:<gid> on a
                    non-root POSIX host, so rows run as the host user. It always
                    prints --init, so the container's PID 1 reaps the processes
                    a row orphans.
  --history-pack <file>  with container-netns --fail-first, import that pack
                    into private scratch for baseline checkouts. Its source must
                    equal the admitted source. Head rows still run on --root.
                    A version 2 (cross-repository) receipt's brief stays in the
                    tracking tree it binds. See docs/container-baseline-history.md.
  --admission-receipt <file>  the --open-bracket receipt, read-only and outside the
                    home. The container run refuses before any row unless its
                    --root digests to the receipt's tree, the receipt admits
                    this brief and it names a runner, and refuses after the
                    rows if they changed that tree. Its rows' Runner cell is
                    the receipt's, never derived in the container. A version-2
                    (cross-repository) receipt also needs --root naming the
                    deliverable home and --brief naming the tracking brief
                    outside it, holding the bytes the receipt's BriefSHA256
                    names; its attestation line names both repositories. The
                    open step binds both trees on the host (the home clean at
                    the source, the tracking checkout clean at the tracking
                    source), records the tracking tree's digest and prints a
                    read-only mount for each; the container refuses unless
                    both are mounted read-only and the tracking tree the brief
                    sits in digests to the receipt's, and the close step binds
                    both again.
  --container-image-digest sha256:<64 hex>  the image the rows run in, named by
                    the host; recorded as Container-Image on the witness.
  --witness <file>  container-netns: a NEW file outside the home the witness
                    (table, Tree-Digest, Container-Image, attestation) is written
                    to. --close-bracket and --bracket-digest: that file.
  --kubernetes-observation <sha256:digest>
                    host close only: bind the observed Kubernetes execution to the witness.
  --close-bracket   host step after a container run: re-run the check, recompute
                    the home's tree digest, and append one Admission-Bracket line
                    to --witness only when the check re-admits the run the
                    witness names, the digest equals both the receipt's tree
                    and the witness's Tree-Digest, and the Runner cell it
                    re-derives on the host equals the receipt's and every row's
                    Runner cell exactly. It reads the run and tree
                    only from the span that ends at the append position and
                    refuses a span with more than one Tree-Digest,
                    Container-Image or attestation line. witness= is the digest
                    --bracket-digest checks: the span from the nearest witness
                    header above the line to the line before it.
  --bracket-digest  read-only, with --witness <file> only: print one line per
                    Admission-Bracket line, in file order:
                    bracket=L<n> header=L<n> witness=sha256:<64 hex>
                    recorded=<the bracket's witness=> verdict=<v>
                    span-lines=tree-digest:<n>,container-image:<n>,attestation:<n>
                    (none with no header), then ,tracking-tree-digest:<n>
                    when the span holds a version-2 attestation or a
                    Tracking-Tree-Digest line. A bracket's
                    span runs from the nearest witness table header above it to
                    the line before it; trailing whitespace is stripped, blank
                    lines dropped, lines joined with LF, and each Runner cell
                    (an escaped \| is never a cell delimiter) has the landing's
                    exact principal stamp removed (the parenthesised
                    on-behalf-of form naming a human subject, case-sensitive),
                    its whitespace runs collapsed and is trimmed, so the
                    landing stamp never changes it. A digest match is still a
                    mismatch unless the span holds exactly one Tree-Digest,
                    Container-Image and attestation line (both digests
                    sha256:<64 hex>), the bracket line is the close step's
                    form, its tree= equals that span's Tree-Digest, its run=
                    and source= equal that span's attestation and its opened=
                    is strictly before closed=; a version-2 span also holds
                    exactly one Tracking-Tree-Digest line (sha256:<64 hex>)
                    and a version-1 span none (the reason goes to stderr).
                    verdict is match, mismatch, no-table (no header above) or
                    shared (another bracket has the same
                    header; neither credits the rows). Exit 0 only when every
                    verdict is match and no sandbox=container-netns row lies
                    outside every bracket's span (those rows are named on
                    stderr); a file with no bracket is could-not-check.
                    A raw sha256sum of the landed bytes will not match.
                    verdict=match shows only that the bracket is consistent
                    with its span, not who wrote it: the digest is keyless,
                    computed from the file's own bytes. It is not credit on
                    its own: a row is credited only when the bracket line and
                    every span line were landed by the verifier's landing
                    step (per-line author-mail, pinned id), the span's whole
                    attestation line matches the verifier's attestation
                    record for that run (the dispatcher-authored record, all
                    five fields), and that attestation
                    names the brief that contains it and the source under
                    verification (rule 45). Without --credit this verb checks
                    none of those; --credit checks them.
  --credit          with --bracket-digest and --source: end each bracket's line
                    with credit=credited, credit=not-credited or
                    credit=could-not-check, the reason on stderr. credited
                    needs verdict=match and (a) every line from the header
                    through the bracket blamed, on HEAD, to the roster's bound
                    verifier by the commit author email's pinned numeric id
                    (a roster human or an uncommitted line is not-credited; a
                    login-only verifier entry or a shallow clone is
                    could-not-check), (b) the span's attestation line equal
                    to the line rendered from its record, read with deskread
                    (issue, trust, label-events): a closed, never-edited
                    issue in the brief's own repository, written by the
                    dispatcher, not the verifier, carrying the dispatcher's
                    model stamp; a version-2 (cross-repository) line also
                    needs its source-repo= in the configured repository set
                    (ASSAY_ALLOWED_REPOS), else it is not-credited, and
                    (c) the attestation's brief= equal to the --witness
                    file's repository path and its source= equal to
                    --source. A failed read is could-not-check. Exit 0 only
                    when every bracket is credited, 1 when any is not
                    (including any verdict other than match), else 2.
                    Commit authors are author-asserted, not authorization;
                    the record is the forge-attributed anchor.
  --source          the 40-hex source commit --credit binds the attestation to.
  --ci-workflow-token
                    with --credit: use deskread's explicit same-repository
                    CI workflow-token transport for attestation reads.
                    Requires a CI job and DESKREAD_CI_WORKFLOW_TOKEN.
  --in-container    run the rows inside the PINNED harness container instead of on
                    the host — the supported execution-witness runner on Windows,
                    where a native pipefail bash is unreliable (#1418). Reads the
                    image (digest-pinned, never latest) from the harness block of
                    plugins/assay/paired-versions.yaml and REFUSES fail-closed on an
                    unpinned/placeholder digest. Bind-mounts the checkout at /work,
                    maps --user to the host uid:gid (POSIX) so Evidence lands
                    host-owned, and passes ONLY --env-file through for credentials.
  --rule51          rule-51 lane (docs/brief-rules.md rule 51): for a row whose command
                    is exactly a repo-wide ` + "`statusgen [--root .] --lint`" + ` (or
                    ` + "`cd statusgen && go run . --root .. --lint`" + `; no --diff-base,
                    no other flag or shell text) and whose Expect is a clean exit,
                    when the offline run records it fail, an admitted host run also
                    runs this binary as ` + "`--root . --lint --acceptance-forge`" + ` under
                    the run's verifier read credential. The row's witness keeps its
                    authored command and offline result and gains a stamp in its
                    Result cell: ` + "`rule51=<state> forge-rc=<n> forge-out=sha256:<12>`" + `
                    ` + "`pin=<version> cred=verifier-run-read cred-digest=sha256:<12>`" + `
                    ` + "`stamp=sha256:<64>`" + `. --check and the closure gate credit the row
                    only when that stamp binds to the witness, the forge run exited 0
                    with LINT: PASS, the pin is a release tag and the tree is clean.
                    The pinned forge lint, like every admitted host row, receives the
                    validated statusgen keys from the host roster in its fresh HOME.
                    Missing or invalid configuration records could-not-run. A hand
                    citation is never credited. Not with --check, --in-container,
                    --sandbox container-netns or the bracket steps
  --fail-first      fail-first audit (verify-integrity/03): BEFORE the head run, check
                    the base out into a temporary worktree and run each
                    RISK-BEARING row there (brief-wide risk yes, or a
                    risk-bearing|live|mutating|end-to-end row tag). The witness
                    table gains a Base column, ` + "`base=<sha> red|green|absent|unproven · head=<sha>`" + `;
                    a risk-bearing row green at base and passing at head is
                    non-discriminating and folds the exit code to 1. The lint
                    refuses a new closure whose risk-bearing row has no such
                    current witness, is non-discriminating, or names a base that
                    is neither the merge-base nor the parent of the delivering
                    commit the witness records. Refused with --check and
                    --in-container.
  --base <rev>      the base for --fail-first (default: the exact merge-base of
                    HEAD and origin/main); it must name that merge-base, or,
                    beside --delivering-commit, that commit's parent. On a
                    cross-repository (version 2 receipt) run the base must be
                    the deliverable merge-base exactly, and the run is refused
                    before any row when it cannot be resolved or is HEAD itself
                    (post-merge, and always in the container). With no
                    resolvable merge-base any --base is refused
  --delivering-commit <rev>  with --fail-first, after the change has merged
                    (the merge-base then already holds it): the commit that
                    delivered the change, HEAD or an ancestor of HEAD. Its
                    first parent is the base, and the Base cell records
                    ` + "`· delivering=<sha>`" + `; the lint checks both again (#2721).
                    Both passes receive ASSAY_DELIVERY_SHA and
                    ASSAY_DELIVERY_BASE_SHA (its first parent) as full IDs.
                    Conflicting inherited values refuse the run before execution.
                    Refused on a cross-repository run, which does not bind it
  --register-commit <40 hex>  the trunk commit whose DECISIONS register a
                    ` + "`holds rule <DR-id>/<rule-id>`" + ` row is resolved against
                    (default: the tip of refs/remotes/origin/main). It must be on
                    that branch. Such a row's Command cell is the reference itself
                    and never runs: verifyrun runs only the rule's check, a Go test
                    ` + "`<pkg/path>:<TestName>`" + `, as ` + "`go test -json -count=1 -run ^<TestName>$`" + `
                    in the package's module, with no shell. A rule that cannot be
                    resolved, is lint-red, superseded, on a supersedes cycle or
                    edited in place on trunk is refused (could-not-run, nothing
                    ran); a ` + "`judged: prose`" + ` rule is could-not-run, needing the
                    verifier's judgement. The Result cell records register=,
                    rule=, check= or judged=prose, and statement=sha256:<12>.
                    Not with --check, --in-container, --sandbox container-netns or
                    the bracket steps; a container or cross-repository run records
                    every such row could-not-run
  --input-root <dir> admitted run only: the one directory a row's declared path
                    inputs (Env ` + "`host:<name>:ASSAY_INPUT_<NAME>=dir|map`" + `) must
                    resolve inside. It must exist, must not be the filesystem
                    root and must not be or contain a home directory (HOME or the
                    account's user-database home). Without it every declared path
                    input is refused and its row is could-not-run. Both forms of
                    the root read as <input-root> in row output and the origin
                    record. A root below a home directory is accepted (choose
                    one that holds nothing sensitive); a home a root or value
                    holds below it only through another mount (a bind mount)
                    is not found; and each value is checked when its row is
                    admitted, not again when the row reads it. Outside an
                    admitted run the flag is noted and
                    checks nothing (statusgen/50)
  --env-file <path> role env-file forwarded to the container as --env-file (the
                    PATH only; its contents are never read or logged). Defaults to
                    the ASSAY_VERIFY_ENV_FILE environment variable. Omit for offline.

Result is three-state. could-not-run (command not found, unsubstituted
placeholder, timeout, or a verdict that could not be derived) is NEVER pass: a
check that could not look does not report green.

Exit codes:
  0  every Verify row has a witness that matches the row and passed
  1  at least one row failed
  2  at least one row could not run, has no witness, or carries a witness whose
     command no longer matches the Verify row (also: usage errors)

Runner attribution is DERIVED from the executing identity — GITHUB_ACTOR under
GitHub Actions, otherwise the repo's git identity. There is deliberately no flag
for it: a witness you can caption is a witness you can forge. When no identity
can be derived, verifyrun refuses to write a witness at all (exit 2). A
container-netns run takes the runner the host derived at --open-bracket from
its receipt, and --close-bracket re-derives it on the host.
`

// forbiddenRunnerFlags are rejected with their own message rather than the flag
// package's generic one. The point is not to stop a typo — it is to make the
// refusal legible to whoever tried, so the design intent survives contact with
// the next person who wants to caption a run.
var forbiddenRunnerFlags = map[string]bool{
	"runner": true, "run-as": true, "as": true, "identity": true, "attribution": true, "who": true,
}

// runVerifyrun is the `statusgen verifyrun` entry point. args excludes the
// sub-command name itself.
func runVerifyrun(args []string, stdout, stderr *os.File) int {
	for _, a := range args {
		// Only actual flags: a positional brief path that happens to be spelled
		// `who` is a path, not an attempt to caption the run.
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name := strings.TrimLeft(a, "-")
		name, _, _ = strings.Cut(name, "=")
		if forbiddenRunnerFlags[strings.ToLower(name)] {
			fmt.Fprintf(stderr, "statusgen verifyrun: refusing %q — the runner is derived from the executing identity (GITHUB_ACTOR, or the repo's git identity), never from an argument. A witness whose runner the caller names is a witness the caller can forge, which would defeat the only thing this record is for.\n", a)
			return verifyrunExitUsageError
		}
	}

	fs := flag.NewFlagSet("verifyrun", flag.ContinueOnError)
	defer transitionFlags(fs)()
	fs.SetOutput(stderr)
	// Silenced deliberately. flag.ContinueOnError calls Usage on BOTH a parse
	// error and `--help`, and the two want different streams: help is output and
	// belongs on stdout, a usage error is diagnostics and belongs on stderr.
	// Letting the package print it would emit it twice on `--help` — once here
	// and once from the ErrHelp branch below.
	fs.Usage = func() {}
	briefPath := fs.String("brief", "", "brief file whose Verify table to run; with --root, a relative path resolves against --root, not the working directory")
	sourceAcceptance := fs.Bool("source-acceptance", false, "open a protected bracket with the Verify table supplied by admitted source")
	transitionRecord := fs.String("acceptance-record", "", "coordinate-only protected record or transition descriptor; host or closed container-netns bracket; host transitions require --acceptance-forge")
	checkMode := fs.Bool("check", false, "audit an existing witness table instead of running anything")
	dryRun := fs.Bool("dry-run", false, "print the witness table without writing it back")
	rootDir := fs.String("root", "", "repo root the commands run in (its repository's toplevel; a subdirectory is refused)")
	timeout := fs.Duration("timeout", witnessTimeoutDefault, "per-row wall-clock limit")
	ci := fs.Bool("ci", false, "CI context: skip explicitly-classed env-bound `check` rows")
	inContainer := fs.Bool("in-container", false, "run the Verify rows inside the pinned harness container (the supported witness runner on Windows) instead of on the host")
	sandbox := fs.String("sandbox", sandboxUnshare, "network-off sandbox for check:ci rows: "+sandboxUnshare+" (default) or "+sandboxContainerNetns+" (runner already inside a --network none container; refused in CI)")
	failFirstMode := fs.Bool("fail-first", false, "run each risk-bearing row at the merge-base first and record red/green in a Base column")
	baseRev := fs.String("base", "", "base revision for --fail-first: the merge-base of HEAD and origin/main (the default), or the parent of --delivering-commit")
	deliveringRev := fs.String("delivering-commit", "", "with --fail-first after the change merged: the commit that delivered it (HEAD or an ancestor of HEAD); its parent is the base and the witness records it")
	baseLog := fs.String("base-log", "", "with --fail-first: retain base primary output in a new private directory outside the home")
	envFile := fs.String("env-file", "", "role env-file passed to the container as --env-file (path only; contents never read/logged); defaults to $"+inContainerEnvFileVar)
	admissionReceipt := fs.String("admission-receipt", "", "container-netns and --close-bracket: the receipt file --open-bracket wrote, read-only and outside the home")
	imageDigest := fs.String("container-image-digest", "", "container-netns only (required): sha256:<64 hex> digest of the image the rows run in, supplied by the host")
	inputRoot := fs.String("input-root", "", "admitted run only: the directory every declared path input (`host:<name>:ASSAY_INPUT_<NAME>=dir|map`) must resolve inside (statusgen/50)")
	serviceLane := fs.String("service-lane", "", "witness Job only: "+serviceLaneWitnessJob+" starts a disposable PostgreSQL server for each `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN` row; requires --sandbox="+sandboxContainerNetns+" and --admission-receipt")
	openBracket := fs.Bool("open-bracket", false, "host open step of a container run: run the admission check, digest the home and write the receipt to --out")
	openOut := fs.String("out", "", "with --open-bracket: a new receipt file outside the home")
	historyOut := fs.String("history-out", "", "with --open-bracket: export admitted HEAD history to a new Git object pack outside the home")
	moduleCacheDir := fs.String("module-cache", "", "with --open-bracket: download the home's Go module roots into this new directory outside the home and record its digest in the receipt")
	rosterCopy := fs.String("roster-copy", "", "with --open-bracket: write the host roster's statusgen keys to this new file outside the home for the container, and record its digest in the receipt")
	gitHistoryDir := fs.String("git-history", "", "with --open-bracket: build a new read-only git directory outside the home from the admitted source and the tags under refs/tags/corpus/flipcorpus/ (no other ref), for the container's head rows to mount at the linked worktree's gitdir, and record its digest in the receipt")
	historyPack := fs.String("history-pack", "", "container-netns --fail-first: read-only admitted-source Git object pack for isolated baseline checkouts")
	kubeObservation := fs.String("kubernetes-observation", "", "host close only: sha256 digest of observed Kubernetes execution")
	closeBracket := fs.Bool("close-bracket", false, "host close step of a container run: re-check admission and the tree digest, then append Admission-Bracket to --witness")
	witnessFile := fs.String("witness", "", "container-netns: the new file outside the home the witness is written to; with --close-bracket or --bracket-digest: that file")
	creditMode := fs.Bool("credit", false, "with --bracket-digest and --source: judge each bracket's credit (provenance, record, binding)")
	creditCI := fs.Bool("ci-workflow-token", false, "with --credit: use the same-repository CI workflow-token transport")
	creditSource := fs.String("source", "", "with --credit: the 40-hex source commit under verification")
	bracketDigestMode := fs.Bool("bracket-digest", false, "read-only: check every Admission-Bracket line of --witness <file> against the digest of its span, one line per bracket")
	rule51Mode := fs.Bool("rule51", false, "rule-51 lane: an admitted host run also runs `--lint --acceptance-forge` for each repo-wide lint row the offline run recorded red, and stamps that row's witness with the result")
	rowsFlag := fs.String("rows", "", "comma-separated Verify row IDs (the # column) to run and record; every other row is reported not selected")
	registerCommit := fs.String("register-commit", "", "the 40-hex trunk commit whose DECISIONS register a `holds rule` row is resolved against (default: the tip of "+ruleTrunkRef+")")
	// --help is handled by ContinueOnError returning flag.ErrHelp; print the
	// usage and exit 0, because asking for help is not an error.
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, verifyrunUsage)
			return 0
		}
		fmt.Fprint(stderr, verifyrunUsage)
		return verifyrunExitUsageError
	}
	// The flag package stops at the first positional argument, so whatever
	// follows the brief path was never parsed. Running without it would drop a
	// --dry-run or --rows the caller typed (#9602).
	leftover := fs.Args()
	if *briefPath == "" && len(leftover) > 0 {
		leftover = leftover[1:]
	}
	if len(leftover) > 0 {
		hint := ""
		if slices.ContainsFunc(leftover, func(a string) bool { return strings.HasPrefix(a, "-") }) {
			hint = "; flags go before the brief path"
		}
		_, _ = fmt.Fprintf(stderr, "statusgen verifyrun: unexpected argument(s) after the brief: %q%s. No row ran\n", leftover, hint)
		return verifyrunExitUsageError
	}
	if *sourceAcceptance && (!*openBracket || *transitionRecord == "") {
		_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --source-acceptance requires --open-bracket and --acceptance-record")
		return verifyrunExitUsageError
	}
	if *rule51Mode && (*checkMode || *inContainer || *sandbox == sandboxContainerNetns || *openBracket || *closeBracket || *bracketDigestMode) {
		fmt.Fprintln(stderr, "statusgen verifyrun: --rule51 runs rows in the host lane only: it does not combine with --check, --in-container, --sandbox "+sandboxContainerNetns+" or the bracket steps; no row ran")
		return verifyrunExitUsageError
	}
	if *registerCommit != "" && (*checkMode || *inContainer || *sandbox == sandboxContainerNetns || *openBracket || *closeBracket || *bracketDigestMode) {
		_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --register-commit applies to a host row run only: it does not combine with --check, --in-container, --sandbox "+sandboxContainerNetns+" or the bracket steps; no row ran")
		return verifyrunExitUsageError
	}
	if *registerCommit != "" && !registerCommitRe.MatchString(*registerCommit) {
		_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --register-commit takes a full 40-hex lowercase commit id; no row ran")
		return verifyrunExitUsageError
	}
	if *baseLog != "" && (!*failFirstMode || *checkMode || *inContainer || *openBracket || *closeBracket || *bracketDigestMode) {
		fmt.Fprintln(stderr, "statusgen verifyrun: --base-log requires --fail-first row execution; no row ran")
		return verifyrunExitUsageError
	}

	// --rows (desktools-v2/74) narrows which Verify rows a run executes and
	// records; it never narrows an audit. It is checked before any mode runs, so
	// a refused selector runs no row and writes nothing, --dry-run included.
	rowsSet, observationSet, serviceLaneSet := false, false, false
	var emptyPin string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "service-lane" {
			serviceLaneSet = true
		}
		if (f.Name == "base" || f.Name == "delivering-commit") && f.Value.String() == "" {
			emptyPin = f.Name
		}
		if f.Name == "rows" {
			rowsSet = true
		}
		if f.Name == "kubernetes-observation" {
			observationSet = true
		}
	})
	if emptyPin != "" {
		_, _ = fmt.Fprintf(stderr, "statusgen verifyrun: explicit --%s is empty; no row ran\n", emptyPin)
		return verifyrunExitUsageError
	}
	if observationSet && (!*closeBracket || *kubeObservation == "") {
		fmt.Fprintln(stderr, "statusgen verifyrun: --kubernetes-observation requires --close-bracket and a sha256 digest")
		return verifyrunExitUsageError
	}
	// The disposable-PostgreSQL lane (verifyrun-services/03) is selected only
	// by this flag, refused before any row runs unless the run is the witness
	// Job's: container-netns with an admission receipt.
	if why := serviceLaneFlagRefusal(serviceLaneSet, *serviceLane, *sandbox, *admissionReceipt); why != "" {
		_, _ = fmt.Fprintln(stderr, "statusgen verifyrun:", why)
		return verifyrunExitUsageError
	}
	var selectedIDs []string
	var selectedSet map[string]bool
	if rowsSet {
		for _, m := range []struct {
			flag string
			on   bool
		}{{"--check", *checkMode}, {"--open-bracket", *openBracket}, {"--close-bracket", *closeBracket}, {"--bracket-digest", *bracketDigestMode}} {
			if m.on {
				fmt.Fprintf(stderr, "statusgen verifyrun: refusing --rows with %s: it runs no rows, and an audit always covers the whole Verify table. No row ran\n", m.flag)
				return verifyrunExitUsageError
			}
		}
		var why string
		if selectedIDs, selectedSet, why = parseRowSelector(*rowsFlag); why != "" {
			fmt.Fprintf(stderr, "statusgen verifyrun: refusing --rows %q: %s. No row ran\n", *rowsFlag, why)
			return verifyrunExitUsageError
		}
	}

	// --bracket-digest is read-only and stands alone: it checks each bracket of
	// a witness file or a landed Evidence block (desktools-v2/71), runs nothing.
	if *bracketDigestMode {
		var others []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "bracket-digest" && f.Name != "witness" && f.Name != "credit" && f.Name != "source" && f.Name != "ci-workflow-token" {
				others = append(others, "--"+f.Name)
			}
		})
		if len(others) > 0 || fs.NArg() > 0 || *witnessFile == "" {
			_, _ = fmt.Fprintf(stderr, "statusgen verifyrun: --bracket-digest takes only --witness <file> [--credit --source <40 hex> [--ci-workflow-token]] (got %s)\n", strings.Join(append(others, fs.Args()...), " "))
			return verifyrunExitUsageError
		}
		if *creditMode != (*creditSource != "") || (*creditMode && !creditSourceOK(*creditSource)) {
			fmt.Fprintln(stderr, "statusgen verifyrun: --credit and --source <40 lowercase hex> go together")
			return verifyrunExitUsageError
		}
		if *creditCI && !*creditMode {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --ci-workflow-token requires --bracket-digest and --credit")
			return verifyrunExitUsageError
		}
		raw, err := os.ReadFile(*witnessFile)
		if err != nil {
			fmt.Fprintln(stderr, "statusgen verifyrun --bracket-digest:", err)
			return verifyrunExitCouldNot
		}
		checks := bracketChecks(string(raw))
		if len(checks) == 0 {
			fmt.Fprintf(stderr, "statusgen verifyrun --bracket-digest: %s carries no %sline, so there is nothing to check\n", *witnessFile, admissionBracketPrefix)
			return verifyrunExitCouldNot
		}
		code := verifyrunExitPass
		var cc *creditContext
		if *creditMode {
			cc = newCreditContext(*witnessFile, *creditSource, string(raw))
			cc.ciWorkflowToken = *creditCI
		}
		anyCouldNot := false
		for _, c := range checks {
			line := c.String()
			var v creditVerdict
			if cc != nil {
				v = cc.credit(c)
				line += " credit=" + v.verdict
			}
			_, _ = fmt.Fprintln(stdout, line)
			if c.why != "" {
				fmt.Fprintf(stderr, "statusgen verifyrun --bracket-digest: bracket=L%d: %s\n", c.bracket, c.why)
			}
			if cc != nil && v.why != "" {
				fmt.Fprintf(stderr, "statusgen verifyrun --bracket-digest: bracket=L%d: credit=%s: %s\n", c.bracket, v.verdict, v.why)
			}
			switch {
			case c.verdict != "match", v.verdict == creditNotCredited:
				code = verifyrunExitFail
			case v.verdict == creditCouldNotCheck:
				anyCouldNot = true
			}
		}
		if anyCouldNot && code == verifyrunExitPass {
			code = verifyrunExitCouldNot
		}
		if outside := containerRowsOutsideSpans(string(raw), checks); len(outside) > 0 {
			var at []string
			for _, n := range outside {
				at = append(at, fmt.Sprintf("L%d", n))
			}
			fmt.Fprintf(stderr, "statusgen verifyrun --bracket-digest: %d sandbox=container-netns row(s) lie in no bracket's span (%s); they are never credited\n", len(outside), strings.Join(at, ","))
			code = verifyrunExitFail
		}
		return code
	}
	if *creditMode || *creditSource != "" || *creditCI {
		_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --credit, --source and --ci-workflow-token are read-only options of --bracket-digest")
		return verifyrunExitUsageError
	}

	// The sandbox mode is validated before anything else runs: an unknown value,
	// the container mode in the CI lane, or the container mode with
	// --in-container is a usage refusal (issue #2350).
	if why := sandboxRefusal(*sandbox, *ci, *inContainer); why != "" {
		fmt.Fprintln(stderr, "statusgen verifyrun:", why)
		return verifyrunExitUsageError
	}

	// The container bracket (desktools-v2/71): the close step is its own mode,
	// and a row-running container-netns invocation needs the host's receipt
	// and image digest before anything else happens.
	if *moduleCacheDir != "" && !*openBracket {
		fmt.Fprintln(stderr, "statusgen verifyrun: --module-cache only applies to --open-bracket")
		return verifyrunExitUsageError
	}
	if *rosterCopy != "" && !*openBracket {
		fmt.Fprintln(stderr, "statusgen verifyrun: --roster-copy only applies to --open-bracket")
		return verifyrunExitUsageError
	}
	if *gitHistoryDir != "" && !*openBracket {
		_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --git-history only applies to --open-bracket")
		return verifyrunExitUsageError
	}
	if *historyOut != "" && !*openBracket {
		fmt.Fprintln(stderr, "statusgen verifyrun: --history-out only applies to --open-bracket")
		return verifyrunExitUsageError
	}
	if *historyPack != "" && (*sandbox != sandboxContainerNetns || !*failFirstMode || *openBracket || *closeBracket || *checkMode || *inContainer || *bracketDigestMode) {
		fmt.Fprintln(stderr, "statusgen verifyrun: --history-pack applies only to a container-netns --fail-first execution")
		return verifyrunExitUsageError
	}
	path := *briefPath
	if path == "" && fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	// A relative --brief resolves against --root, never the working directory,
	// here, once, for every mode that reads it (#4396). The host admission is
	// asked about the brief as named, and resolves a relative one itself.
	named := path
	path = briefAgainstRoot(*rootDir, path)
	if *openBracket || *closeBracket || *openOut != "" {
		hostStep := "statusgen verifyrun: --open-bracket and --close-bracket are host steps around a container run; they run no rows and take no --sandbox, --container-image-digest, --check, --dry-run or --in-container (--fail-first applies to --open-bracket only, to download the base's modules)"
		switch {
		case *openBracket && *closeBracket:
			fmt.Fprintln(stderr, "statusgen verifyrun: --open-bracket and --close-bracket are separate steps")
			return verifyrunExitUsageError
		case *openOut != "" && !*openBracket:
			fmt.Fprintln(stderr, "statusgen verifyrun: --out only applies to --open-bracket")
			return verifyrunExitUsageError
		case *sandbox != sandboxUnshare || *imageDigest != "" || *checkMode || *dryRun || (*failFirstMode && !*openBracket) || *inContainer:
			fmt.Fprintln(stderr, hostStep)
			return verifyrunExitUsageError
		case *openBracket && (*baseRev != "" || *deliveringRev != "") && !*failFirstMode:
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --base and --delivering-commit only apply to --fail-first")
			return verifyrunExitUsageError
		case *openBracket && *failFirstMode && *moduleCacheDir == "":
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --fail-first at --open-bracket downloads the base commit's modules into --module-cache; pass --module-cache <new directory outside the home>")
			return verifyrunExitUsageError
		// An approved transition's base and delivery, both named, go on to the
		// open step, which holds them to the authenticated plan (#9487).
		case *openBracket && *failFirstMode && *transitionRecord != "" && !adoptionFile(*transitionRecord) &&
			!contractOpen(*sourceAcceptance, *transitionRecord, openFailFirst{on: true, base: *baseRev, delivering: *deliveringRev}) &&
			!journalOpen(*sourceAcceptance, *transitionRecord, openFailFirst{on: true, base: *baseRev, delivering: *deliveringRev}) &&
			(*sourceAcceptance || *baseRev == "" || *deliveringRev == ""):
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: protected --fail-first at --open-bracket needs --base and --delivering-commit and takes no --source-acceptance")
			return verifyrunExitUsageError
		case *openBracket && (*rootDir == "" || path == "" || *openOut == "" || *admissionReceipt != "" || *witnessFile != ""):
			fmt.Fprintln(stderr, "statusgen verifyrun: --open-bracket takes exactly --root <home>, --brief <brief> and --out <file>")
			return verifyrunExitUsageError
		case *closeBracket && (*rootDir == "" || path == "" || *admissionReceipt == "" || *witnessFile == ""):
			fmt.Fprintln(stderr, "statusgen verifyrun: --close-bracket needs --root <home>, --brief <brief>, --admission-receipt <file> and --witness <file>")
			return verifyrunExitUsageError
		}
		if *openBracket {
			ff := openFailFirst{on: *failFirstMode, base: *baseRev, delivering: *deliveringRev}
			return runOpenAcceptance(*rootDir, path, *openOut, *moduleCacheDir, *historyOut, *transitionRecord, *rosterCopy, *gitHistoryDir, *sourceAcceptance, ff, stdout, stderr)
		}
		return runCloseBracket(*rootDir, path, *admissionReceipt, *witnessFile, *transitionRecord, *kubeObservation, stdout, stderr)
	}
	if *sandbox == sandboxContainerNetns && *transitionRecord != "" {
		if *rootDir == "" {
			fmt.Fprintln(stderr, "statusgen verifyrun: protected container execution needs --root; it never derives a root from Git")
			return verifyrunExitCouldNot
		}
		// Only a complete comparison goes on to admission, where the receipt's
		// authenticated delivery binding is checked (#9487): baseline history,
		// retained base output, and the base and delivery named exactly.
		if *failFirstMode && !adoptionFile(*transitionRecord) &&
			(*historyPack == "" || *baseLog == "" || *baseRev == "" || *deliveringRev == "") {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: protected container --fail-first needs --history-pack, --base-log, --base and --delivering-commit")
			return verifyrunExitCouldNot
		}
	}
	if *sandbox == sandboxContainerNetns && transitionForge {
		fmt.Fprintln(stderr, "statusgen verifyrun: --acceptance-forge is refused inside the container; approval is read on the host")
		return verifyrunExitCouldNot
	}
	if why := containerBracketRefusal(*sandbox, *admissionReceipt, *imageDigest); why != "" {
		fmt.Fprintln(stderr, "statusgen verifyrun:", why)
		return verifyrunExitUsageError
	}
	if *sandbox != sandboxContainerNetns && *witnessFile != "" {
		fmt.Fprintln(stderr, "statusgen verifyrun: --witness applies only with --sandbox="+sandboxContainerNetns+" and --close-bracket")
		return verifyrunExitUsageError
	}
	if *sandbox == sandboxContainerNetns && !*checkMode && !*dryRun && *witnessFile == "" {
		fmt.Fprintln(stderr, "statusgen verifyrun: refusing --sandbox="+sandboxContainerNetns+" without --witness <file> (or --dry-run): the witness is written to a new file outside the home, since writing it into the brief would change the tree the bracket binds. No row ran")
		return verifyrunExitUsageError
	}

	if *baseRev != "" && !*failFirstMode {
		fmt.Fprintln(stderr, "statusgen verifyrun: --base only applies to --fail-first")
		return verifyrunExitUsageError
	}
	if *deliveringRev != "" && !*failFirstMode {
		fmt.Fprintln(stderr, "statusgen verifyrun: --delivering-commit only applies to --fail-first")
		return verifyrunExitUsageError
	}
	if *failFirstMode && (*checkMode || *inContainer) {
		fmt.Fprintln(stderr, "statusgen verifyrun: --fail-first runs rows on two trees; it is refused with --check (which runs nothing) and with --in-container (which does not mount the base)")
		return verifyrunExitUsageError
	}

	if path == "" {
		fmt.Fprint(stderr, verifyrunUsage)
		return verifyrunExitUsageError
	}

	// The stored-login decision (forgecredential.go) refuses from here until
	// admission is established, and for the rest of an admitted run.
	prevAdmission := verifyrunAdmission.Swap(verifyrunPending)
	defer verifyrunAdmission.Store(prevAdmission)
	attestation, admittedHome, containerTree, npmStaging := "", "", "", ""
	// admissionCheck is the host admission receipt; a cross-repository
	// acceptance plan takes its version-2 binding from it.
	var admissionCheck []byte
	var container containerAdmit
	var runCred *runReadCredential
	sourceReceipt := false
	contractRun := false
	journalRun := false
	if *sandbox == sandboxContainerNetns && !*checkMode {
		// Inside a --network none container admission is never run: the host's
		// receipt is read instead, and the host closes the bracket afterwards.
		root := *rootDir
		if root == "" {
			// A source-backed container never needs Git, even to reject an
			// invocation missing its root. Inspect this hint before legacy
			// root discovery. containerAdmission still validates the receipt.
			raw, err := os.ReadFile(*admissionReceipt)
			var hint struct {
				Acceptance *json.RawMessage `json:"acceptance"`
			}
			if err != nil || json.Unmarshal(raw, &hint) != nil || hint.Acceptance != nil {
				_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: supply --root for a protected or unreadable container receipt")
				return verifyrunExitCouldNot
			}
			root = repoRootFor(path)
		}
		var admissionErr error
		if *witnessFile != "" {
			if rel, inside := relWithin(root, *witnessFile); inside {
				fmt.Fprintf(stderr, "statusgen verifyrun: refusing --witness %s: it sits inside the home (%s), which would change the tree the bracket binds. No row ran\n", *witnessFile, rel)
				return verifyrunExitUsageError
			}
			if _, err := os.Lstat(*witnessFile); err == nil {
				fmt.Fprintf(stderr, "statusgen verifyrun: refusing --witness %s: the file exists; a container witness is written to a new file. No row ran\n", *witnessFile)
				return verifyrunExitUsageError
			}
		}
		container, admissionErr = containerAdmission(*admissionReceipt, root, path)
		if admissionErr != nil {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun:", admissionErr)
			return verifyrunExitCouldNot
		}
		sourceReceipt = container.cell.Acceptance != nil && container.cell.Acceptance.SourceRecord != ""
		if sourceReceipt {
			if *failFirstMode || container.moduleBase != "" {
				journalRun = journalExecution(container.cell, openFailFirst{on: *failFirstMode, base: *baseRev, delivering: *deliveringRev}, *serviceLane, *baseLog, *historyPack, rowsSet || *ci || *dryRun)
				contractRun = contractExecution(container.cell,
					openFailFirst{on: *failFirstMode, base: *baseRev, delivering: *deliveringRev},
					*serviceLane, *baseLog, *historyPack, rowsSet || *ci || *dryRun)
			}
			var problem string
			switch {
			case *rootDir == "":
				problem = "requires --root"
			case (*failFirstMode || container.moduleBase != "" || container.cell.Acceptance.SourceVerifySHA != "") && !contractRun && !journalRun:
				problem = "refuses --fail-first without the exact protected source comparison"
			case *inContainer:
				problem = "refuses --in-container"
			case *transitionRecord != "":
				problem = "already supplies --acceptance-record"
			}
			if problem != "" {
				_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: source receipt", problem)
				return verifyrunExitCouldNot
			}
		}
		attestation, containerTree = container.attestation, container.tree
		verifyrunAdmission.Store(admissionState(attestation))
	} else if !*checkMode {
		admissionRoot := *rootDir
		if admissionRoot == "" {
			admissionRoot = repoRootFor(path)
		}
		var admissionErr error
		var admittedBrief string
		attestation, admittedBrief, admittedHome, npmStaging, admissionCheck, admissionErr = verifierAdmission(admissionRoot, named)
		if admissionErr != nil {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun:", admissionErr)
			return verifyrunExitCouldNot
		}
		// Rows are read from the brief admission checked: the tracking brief a
		// cross-repository admission names, else the brief as named under the
		// admission root, refused when that does not open the checked file.
		switch {
		case admittedHome != "":
			path = admittedBrief
		case attestation != "":
			path = briefAgainstRoot(admissionRoot, named)
			if !readsAdmittedBrief(admissionRoot, named, path) {
				_, _ = fmt.Fprintf(stderr, "statusgen verifyrun: refusing --brief %s: under the root %s it does not open the brief admission checked. No row ran\n", named, admissionRoot)
				return verifyrunExitCouldNot
			}
		}
		// A cross-repository admission has moved path to the tracking checkout,
		// so the row root is never derived from it: it is the admitted
		// deliverable home, and any other root is refused before a row runs.
		if admittedHome != "" {
			if why := admittedRowRootRefusal(*rootDir, admissionRoot, admittedHome); why != "" {
				fmt.Fprintln(stderr, "statusgen verifyrun:", why)
				return verifyrunExitCouldNot
			}
		}
		// An admitted host run reads the forge only with the verifier's own
		// run-scoped read-only credential (runcredential.go). It is prepared
		// here, before any acceptance read, and minted on first use. It is
		// revoked and removed when the run returns.
		if attestation != "" {
			runCred = newRunReadCredential(attestation)
			release := runCred.bind(stderr)
			defer release()
		}
		verifyrunAdmission.Store(admissionState(attestation))
	}
	// rowRoot is where the Verify rows run: the admitted deliverable home for a
	// cross-repository run, else --root, else the brief's repository toplevel.
	rowRoot := func() string {
		switch {
		case admittedHome != "":
			return admittedHome
		case *rootDir != "":
			return *rootDir
		}
		return repoRootFor(path)
	}

	// --in-container hands the whole run off to a `statusgen verifyrun` inside the
	// pinned harness container (windows-port/10). The host does no Verify-row
	// execution and does not need to parse the brief here — the inner run reads it
	// against the bind-mounted /work. The pass-through flags (--check/--dry-run/--ci
	// and a non-default --timeout) travel into the container.
	if *transitionRecord != "" && (*inContainer || *checkMode) {
		fmt.Fprintln(stderr, "statusgen verifyrun: --acceptance-record requires host execution and same-repository admission")
		return verifyrunExitCouldNot
	}
	// Cross-repository transition admission (DR-crossrepo-transition): a
	// version-2 run may carry an acceptance record on the host, planned from
	// the tracking checkout and bound to the binding, but never with
	// --fail-first: the protected comparison is same-repository only.
	if *transitionRecord != "" && admittedHome != "" && *failFirstMode {
		_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --acceptance-record under cross-repository admission cannot run --fail-first; baseline history is not part of the bound acceptance plan")
		return verifyrunExitCouldNot
	}
	if *inContainer {
		root := rowRoot()
		// The container bind-mounts only the row root, and a cross-repository
		// brief lives in the tracking checkout outside the admitted deliverable
		// home by construction; the inner run would also not carry the host's
		// admission. Refuse rather than run the rows against any other tree.
		if admittedHome != "" {
			fmt.Fprintf(stderr, "statusgen verifyrun: refusing --in-container: a cross-repository verifier run executes its Verify rows only in the admitted deliverable home %s on the host; the container would mount that home without the tracking brief, and its inner run would not carry this run's admission\n", admittedHome)
			return verifyrunExitCouldNot
		}
		if why := verifyrunRootBelowToplevel(root); why != "" {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun:", why)
			return verifyrunExitUsageError
		}
		ef := *envFile
		if ef == "" {
			ef = strings.TrimSpace(os.Getenv(inContainerEnvFileVar))
		}
		innerTimeout := ""
		if *timeout != witnessTimeoutDefault {
			innerTimeout = timeout.String()
		}
		// --rows travels to the inner run unchanged; the inner run, which reads
		// the brief, makes the selection and its refusals.
		return runInContainer(path, root, ef, *checkMode, *dryRun, *ci, innerTimeout, *rowsFlag, stdout, stderr)
	}

	verify, evidence, err := briefSections(path)
	if err != nil {
		fmt.Fprintln(stderr, "statusgen verifyrun:", err)
		return verifyrunExitCouldNot
	}
	if strings.TrimSpace(verify) == "" {
		fmt.Fprintf(stderr, "statusgen verifyrun: %s has no `## Verify` section — there is nothing to witness\n", path)
		return verifyrunExitCouldNot
	}

	if *checkMode {
		return runVerifyrunCheck(path, verify, evidence, rowRoot(), stdout)
	}

	root := rowRoot()
	if *sandbox != sandboxContainerNetns || (*transitionRecord == "" && !sourceReceipt) {
		if why := verifyrunRootBelowToplevel(root); why != "" {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun:", why)
			return verifyrunExitUsageError
		}
	}
	// Container mode never derives any part of a Runner cell of its own: a
	// linked worktree's git directory is not mounted (#4208), and anything the
	// container could read (its env, its roster, a config file in the image) is
	// not the host's. Runner, source, tree token and on-behalf-of are the ones
	// the host derived at the open step, which containerAdmission has already
	// required and validated; the close step re-derives them on the host and
	// checks every row's cell against them. Keyed on the mode, never on a
	// value admission happens to set, so no container path falls back to a
	// local derivation. (Check mode has returned above.)
	netnsContainer := *sandbox == sandboxContainerNetns
	runner, runnerSource, ok := container.cell.Runner, container.cell.RunnerSource, true
	if !netnsContainer {
		runner, runnerSource, ok = executingRunner(root)
	}
	if !ok {
		fmt.Fprintln(stderr, "statusgen verifyrun: could-not-attribute — no executing identity is available (no GITHUB_ACTOR under GitHub Actions, no git user.name/user.email in this repo). Refusing to write a witness with no runner: an unattributed witness is not a witness, and inventing a placeholder would make the one field naming who ran this the one field anybody could have written. Set the repo's git identity and re-run.")
		return verifyrunExitCouldNot
	}

	var protectedExecution protectedPlan
	// transitionDescriptor is the --acceptance-record text: a protected record
	// (one Verification-Table line, #4499) or an acceptance transition (that
	// line plus one legacy or an ordered chain of Acceptance-Transition lines).
	// transitionRun is the latter.
	var transitionDescriptor string
	var transitionRun bool
	if netnsContainer && (container.cell.Acceptance != nil || *transitionRecord != "") {
		var why string
		protectedExecution, transitionDescriptor, transitionRun, why = containerAcceptance(container.cell, *transitionRecord, verify, root)
		if why != "" {
			_, _ = fmt.Fprintln(stderr, why)
			return verifyrunExitCouldNot
		}
	} else if *transitionRecord != "" && admittedHome != "" {
		binding, err := checkBinding(admissionCheck)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: cross-repository transition admission refused; no row ran:", err)
			return verifyrunExitCouldNot
		}
		var why string
		protectedExecution, transitionDescriptor, transitionRun, why = planCrossRepoAcceptance(binding, admittedHome, path, verify, evidence, *transitionRecord)
		if why != "" {
			_, _ = fmt.Fprintln(stderr, why)
			return verifyrunExitCouldNot
		}
	} else if *transitionRecord != "" {
		var why string
		protectedExecution, transitionDescriptor, transitionRun, why = planAcceptanceRecord(path, verify, evidence, *transitionRecord)
		if why != "" {
			_, _ = fmt.Fprintln(stderr, why)
			return verifyrunExitCouldNot
		}
	}
	var comparison protectedComparison
	adoptKey := ""
	controlsMode := strings.HasPrefix(transitionDescriptor, controlsMarker)
	var controls *controlExecution
	if controlsMode || strings.HasPrefix(transitionDescriptor, adoptMarker) {
		if !netnsContainer || !*failFirstMode || rowsSet || *baseLog == "" || *dryRun || *ci || container.moduleBase != adoptParent || *historyPack == "" {
			_, _ = fmt.Fprintln(stderr, "adoption requires the full admitted fail-first container run, history, base cache and logs")
			return verifyrunExitCouldNot
		}
		var err error
		if controlsMode {
			a, e := parseControls(transitionDescriptor)
			att, ok := parseContainerAttestation(attestation)
			if e != nil || !ok || !a.admits(att) || a.image != *imageDigest || *baseRev != adoptParent || *deliveringRev != adoptDelivery {
				err = fmt.Errorf("invalid controls coordinates")
			}
		} else {
			adoptKey, err = adoptExecution(transitionDescriptor, attestation, *imageDigest, *baseRev, *deliveringRev)
		}
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return verifyrunExitCouldNot
		}
	} else if *failFirstMode && transitionDescriptor != "" && !contractRun && netnsContainer {
		// The container lane of the same contract (#9487). The receipt's
		// approval was planned and authenticated on the host; its delivery and
		// first parent are recorded values. The journal profile reconstructs
		// its table from admitted source history. Other comparisons here
		// require the host history pack. Neither route reads the forge.
		a := container.cell.Acceptance
		if a == nil || (a.SourceRecord != "" && !journalRun) || a.Delivery == "" || a.DeliveryParent == "" {
			_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: protected container --fail-first needs a receipt that records the delivery and its first parent, without source acceptance; reopen the bracket")
			return verifyrunExitCouldNot
		}
		if !transitionRun || admittedHome != "" || attestation == "" || rowsSet || *dryRun || *ci || *inContainer || *baseLog == "" || *rootDir == "" || (*historyPack == "" && !journalRun) {
			_, _ = fmt.Fprintln(stderr, "protected fail-first requires a complete approved transition on the admitted receipt with --root, --base-log and --history-pack")
			return verifyrunExitCouldNot
		}
		if err := baselineBinding(container.cell.Check); err != nil {
			_, _ = fmt.Fprintln(stderr, "protected fail-first:", err)
			return verifyrunExitCouldNot
		}
		comparison = &containerBaseline{
			receipt: container.cell, record: *transitionRecord, path: path, home: root,
			descriptor: transitionDescriptor, plan: protectedExecution,
		}
	} else if *failFirstMode && transitionDescriptor != "" && !contractRun {
		// --in-container is refused before this point, and
		// hostBaselineSource also refuses a missing receipt; each term is
		// kept so this gate states the whole admission scope on its own.
		if !transitionRun || netnsContainer || admittedHome != "" || attestation == "" || rowsSet || *dryRun || *ci || *inContainer || *baseLog == "" || *rootDir == "" {
			_, _ = fmt.Fprintln(stderr, "protected fail-first requires a complete approved transition on the admitted host with --root and --base-log")
			return verifyrunExitCouldNot
		}
		comparison = &hostBaseline{
			root: root, path: path, named: named,
			record: *transitionRecord, descriptor: transitionDescriptor, plan: protectedExecution,
			line: attestation, staging: npmStaging, check: admissionCheck,
		}
	}
	// numbered runs index for index with rows: whether each row carried its own
	// `#` cell, which --rows requires of every row in the run set.
	// Each row carries what its own Env cell declares, read by position from
	// the same table the row came from (verifyrun-services/02).
	rows, numbered := numberedVerifyRows(verify)
	rows = withRowDeclared(rows, verify)
	if transitionDescriptor != "" {
		rows, numbered = protectedRows(protectedExecution, verify)
	}
	if len(rows) == 0 {
		fmt.Fprintf(stderr, "statusgen verifyrun: %s has a `## Verify` section with no runnable rows\n", path)
		return verifyrunExitCouldNot
	}
	journal := journalTable(verify)
	var parentRows map[string]failFirst
	var parentLogs *baseOutputLog
	var journalCheck []byte
	if journal {
		if comparison == nil || !netnsContainer || *serviceLane != serviceLaneWitnessJob {
			_, _ = fmt.Fprintln(stderr, "journal runtime grants require the complete protected witness Job comparison")
			return verifyrunExitCouldNot
		}
		journalCheck = container.cell.Check
	}
	if comparison != nil {
		if err := comparisonPlan(protectedExecution, *deliveringRev, *baseRev, rows, numbered, verify, journalCheck); err != nil {
			_, _ = fmt.Fprintln(stderr, "protected fail-first:", err)
			return verifyrunExitCouldNot
		}
		// The container lane's source was bound on the host: the open step
		// required the clean admitted source, and admission has matched the
		// mounted home to the receipt's tree digest.
		if !netnsContainer {
			if err := hostBaselineSource(root, path, admissionCheck); err != nil {
				_, _ = fmt.Fprintln(stderr, "protected fail-first:", err)
				return verifyrunExitCouldNot
			}
		}
	}
	// An admitted run hands a row the values its own Env cell declares, and
	// a witness is read back by row ID: a declaring row must be the only row
	// under its ID (verifyrun-services/02).
	if attestation != "" {
		if id := sharedDeclaredRowID(rows); id != "" {
			_, _ = fmt.Fprintf(stderr, "statusgen verifyrun: Verify row %s declares names in its Env cell and another row carries the same ID, so its witness could not name the row that received the values. Give every row its own `#`. No row ran\n", id)
			return verifyrunExitCouldNot
		}
	}
	// The selection is made from the rows this run would otherwise execute (with
	// --acceptance-record, the protected run set), after every admission check
	// and before any row runs or anything is written.
	allRows := rows
	if rowsSet && netnsContainer && container.cell.Acceptance != nil {
		for _, id := range selectedIDs {
			if !slices.Contains(container.cell.Acceptance.RunSet, id) {
				fmt.Fprintln(stderr, "statusgen verifyrun: --rows outside the protected run set")
				return verifyrunExitUsageError
			}
		}
	}
	if rowsSet {
		scope := "the Verify table"
		if transitionDescriptor != "" {
			scope = "the protected run set (original plus author-added rows)"
		}
		var why string
		if rows, why = selectVerifyRows(rows, numbered, selectedIDs, selectedSet, scope); why != "" {
			fmt.Fprintf(stderr, "statusgen verifyrun: refusing --rows %q: %s. No row ran\n", *rowsFlag, why)
			return verifyrunExitUsageError
		}
	}

	// --input-root is read only by an admitted run (statusgen/50). Any other
	// run says so once rather than ignore it silently: it checks no path
	// input against the root.
	if attestation == "" && *inputRoot != "" {
		if _, werr := fmt.Fprintln(stderr, "statusgen verifyrun: --input-root is read only by an admitted run; this run is not admitted, so no declared path input is checked against it (statusgen/50)"); werr != nil {
			return verifyrunExitCouldNot
		}
	}
	plan := resolveShellPlan()
	// Rows run in their own process groups, so statusgen forwards a stop
	// signal to them itself (verifyinterrupt.go) from here until it returns.
	stop, releaseInterrupt := watchRunInterrupt()
	defer releaseInterrupt()
	plan.stop = stop
	if serviceLaneSet {
		plan.serviceLane, plan.imageDigest = *serviceLane, *imageDigest
	}
	if attestation != "" {
		// An admitted run's rows get the scrubbed environment and the run's
		// row-read socket. Each row also gets a fresh HOME and TMPDIR of its
		// own (runVerifyCommandWith), the HOME holding only the roster copy.
		// All of it sits under one 0700 scratch directory, removed when the
		// run returns.
		environ := os.Environ()
		scratch, err := os.MkdirTemp("", "verifyrun-row-")
		if err != nil {
			fmt.Fprintln(stderr, "statusgen verifyrun: cannot make the rows' scratch:", err)
			return verifyrunExitCouldNot
		}
		defer removeRowScratch(scratch)
		plan.env = append(admittedRowEnv(environ), admittedRowGo(environ)...)
		// A row's declared ASSAY_TEST_* names are added back per row, after
		// this scrub (runVerifyCommandWith, verifyrun-services/02).
		plan.inherited = environ
		// The one declared replay path reaches the rows only in its checked
		// form. A refused one is named here, and a row that reads it is
		// could-not-run.
		if kv, why := admittedReplayInput(environ, root); why != "" {
			// This line is the run's only record that the replay path was
			// withheld. A run that cannot write it cannot report its rows'
			// inputs, so it stops as could-not-run.
			if _, werr := fmt.Fprintf(stderr, "statusgen verifyrun: %s is not passed to the rows: %s\n", admittedReplayInputVar, why); werr != nil {
				return verifyrunExitCouldNot
			}
		} else if kv != "" {
			plan.env = append(plan.env, kv)
		}
		// The input root is checked once for the run (statusgen/50). A
		// refused one is named here, without its path, and every row that
		// declares a path input is could-not-run; a row is never told the
		// root, only the values admitted below it.
		if *inputRoot != "" {
			ir := admittedInputRoot(*inputRoot)
			if ir.refusal != "" {
				if _, werr := fmt.Fprintf(stderr, "statusgen verifyrun: no declared path input is passed to the rows: %s\n", ir.refusal); werr != nil {
					return verifyrunExitCouldNot
				}
			}
			plan.inputRoot = &ir
		}
		plan.rowScratch = scratch
		// Every admitted row's fresh HOME holds the roster copy (#7103):
		// the receipted one in the container lane, the host roster's
		// statusgen keys on the host. A missing or refused host roster
		// leaves the rows' HOME empty, and the rule-51 companion unable to
		// run; other rows still produce their own independent results.
		roster, why := admittedRowRoster(netnsContainer, container.roster)
		if why != "" {
			if _, werr := fmt.Fprintf(stderr, "statusgen verifyrun: admitted rows get no roster in their HOME: %s\n", why); werr != nil {
				return verifyrunExitCouldNot
			}
		}
		plan.rowRoster = roster
		if *rule51Mode && !netnsContainer {
			plan.rule51HostRoster = roster
		}
		// The row-read socket is no longer the run's: a row that declares
		// `host:forge-read` gets one of its own (admittedRowForgeLane).
		plan.readCred = runCred
	}
	// A `holds rule` row (ruleverify.go) resolves its rule against the register
	// at one trunk commit, read once here, and only when a selected row cites
	// a rule. A container run and a cross-repository run never read one: their
	// rows run in a tree whose trunk history is not the brief's, so every such
	// row is could-not-check there.
	if rowsCiteRules(rows) {
		switch {
		case netnsContainer:
			plan.rules = &ruleRegister{err: "a container run does not read the register; run this row on the host"}
		case admittedHome != "":
			plan.rules = &ruleRegister{err: "a cross-repository run's rows run in the deliverable home, which does not hold the brief's register"}
		default:
			plan.rules = loadRuleRegister(root, *registerCommit)
		}
	}
	// Fail-first (verify-integrity/03): the base run comes FIRST, on its own
	// checkout, so the head run below is the ordinary run, unchanged.
	var ff map[string]failFirst
	var riskyIDs map[string]bool
	ffCrossRepo := false
	if *failFirstMode {
		baseRoot, baseBrief := root, path
		// A cross-repository run is one ADMITTED on a version 2 receipt (the
		// host lane's admitted deliverable home, or the container receipt's
		// binding), never inferred from where the brief file sits: its base is a
		// deliverable commit and the receipt binds the tracking brief's bytes.
		crossRepo := admittedHome != ""
		bindingVersion, bindingSource := 0, ""
		if netnsContainer {
			// Every container run was admitted on a receipt above, so an
			// unreadable binding refuses here rather than fall back to a
			// resolver the receipt never chose.
			binding, err := checkBinding(container.cell.Check)
			if err != nil {
				fmt.Fprintln(stderr, "statusgen verifyrun: --fail-first: the admission receipt's binding cannot be read:", err)
				return verifyrunExitCouldNot
			}
			bindingVersion, bindingSource = binding.Version, binding.Source
			crossRepo = crossRepo || bindingVersion == 2
		}
		if contractRun || journalRun {
			// Ignore Git metadata outside the admitted commit. Import into the
			// same disposable history used by the ordinary offline pack lane.
			temp, err := os.MkdirTemp("", "contract-history-")
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: protected history:", err)
				return verifyrunExitCouldNot
			}
			defer func() { _ = os.RemoveAll(temp) }()
			*historyPack = filepath.Join(temp, "history.pack")
			if err := exportContainerHistory(root, *historyPack, bindingSource); err != nil {
				_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: protected history:", err)
				return verifyrunExitCouldNot
			}
		}
		if *historyPack != "" {
			var err error
			var cleanup func()
			if bindingVersion == 2 {
				baseRoot, cleanup, err = importCrossRepoHistory(root, path, *historyPack, bindingSource)
			} else {
				baseRoot, baseBrief, cleanup, err = importContainerHistory(root, path, *historyPack, bindingSource)
			}
			if err != nil {
				fmt.Fprintln(stderr, "statusgen verifyrun: --history-pack:", err)
				return verifyrunExitCouldNot
			}
			defer cleanup()
		}
		ffCrossRepo = crossRepo
		var base, delivering string
		var berr error
		switch {
		case crossRepo && *deliveringRev != "":
			// The cross-repository resolver binds the base to the deliverable
			// merge-base and never to a delivering commit, so the flag would be
			// silently ignored and no delivering= recorded: refuse it instead.
			berr = errors.New("--delivering-commit is refused on a cross-repository (version 2 receipt) run: its base is bound to the deliverable merge-base exactly, and that arm does not bind a delivering commit")
		case crossRepo:
			base, berr = failFirstCrossRepoBaseRev(baseRoot, *baseRev)
		default:
			base, delivering, berr = failFirstBaseRev(baseRoot, *baseRev, *deliveringRev, baseBrief)
		}
		if berr != nil {
			fmt.Fprintln(stderr, "statusgen verifyrun: --fail-first:", berr)
			return verifyrunExitCouldNot
		}
		if netnsContainer {
			// The receipt's module cache holds the base's requirements only
			// for the base the open step resolved (#8409): any other base
			// would resolve modules the cache never received.
			if why := containerBaseCacheProblem(container.moduleCache, container.moduleBase, base); why != "" {
				_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --fail-first:", why)
				return verifyrunExitCouldNot
			}
			if container.moduleCache != "" && container.moduleBase == "" {
				_, _ = fmt.Fprintf(stderr, "statusgen verifyrun: --fail-first: note: the receipt's module cache holds only the head tree's requirements; a base row that needs other modules records unproven. Re-open the bracket with --fail-first to download base %s's modules too (#8409)\n", ffShort(base))
			}
		}
		if delivering != "" {
			if err := plan.bindRowDelivery(delivering, base); err != nil {
				_, _ = fmt.Fprintln(stderr, "statusgen verifyrun: --fail-first:", err)
				return verifyrunExitCouldNot
			}
		}
		var risk map[string]string
		if bf, ok, perr := parseBriefFile(path); perr == nil && ok {
			risk = bf.Risk
		} else if comparison != nil {
			_, _ = fmt.Fprintln(stderr, "protected fail-first: cannot determine brief risk", perr)
			return verifyrunExitCouldNot
		}
		riskyIDs = failFirstRiskyIDs(risk, rows)
		if journal {
			riskyIDs = journalComparisons()
		}
		if comparison != nil && len(riskyIDs) == 0 {
			_, _ = fmt.Fprintln(stderr, "protected fail-first: no risk-bearing rows")
			return verifyrunExitCouldNot
		}
		if len(riskyIDs) == 0 {
			// Under --rows the tagging read only the selected rows: an unselected
			// risk-bearing row is out of this run, not absent from the table.
			where := "in this table"
			if rowsSet {
				where = "among the selected rows"
			}
			fmt.Fprintf(stdout, "--fail-first: no risk-bearing row %s; every row is recorded not-selected at base\n", where)
		}
		var ferr error
		var retained *baseOutputLog
		if *baseLog != "" {
			retained, ferr = newBaseOutputLog(root, *baseLog, baseRoot)
			if ferr != nil {
				fmt.Fprintln(stderr, "statusgen verifyrun: --base-log:", ferr)
				return verifyrunExitCouldNot
			}
			defer retained.close()
		}
		if controlsMode {
			riskyIDs = map[string]bool{"10": true}
		}
		ff, ferr = runFailFirstBase(plan, *sandbox, baseRoot, base, rows, riskyIDs, *timeout, *ci, retained)
		if ferr != nil {
			fmt.Fprintln(stderr, "statusgen verifyrun: --fail-first:", ferr)
			return verifyrunExitCouldNot
		}
		if comparison != nil {
			comparison.retain(retained)
			// The desk-containers/27 pin is host-only: the container lane keeps
			// the generic rule.
			if h, ok := comparison.(*hostBaseline); ok {
				h.pg27Base(ff)
			}
		}
		// Enrolled comparisons run the pinned programs in place of shell
		// probes. D7 additionally requires every original command on the
		// parent, including separate disposable PostgreSQL instances.
		if journalRun {
			if err := journalPrograms(ff); err != nil {
				_, _ = fmt.Fprintln(stderr, err)
				return verifyrunExitCouldNot
			}
			parentLogs, ferr = newBaseOutputLog(root, filepath.Join(*baseLog, "observed"), baseRoot)
			if ferr != nil {
				_, _ = fmt.Fprintln(stderr, ferr)
				return verifyrunExitCouldNot
			}
			defer parentLogs.close()
			parentRows, ferr = runFailFirstBase(plan, *sandbox, baseRoot, base, rows, journalComparisons(), *timeout, false, parentLogs)
			if ferr != nil {
				_, _ = fmt.Fprintln(stderr, ferr)
				return verifyrunExitCouldNot
			}
		}
		if controlsMode {
			controls, ferr = executeControls(baseRoot, transitionDescriptor, attestation, container.moduleCache, verify, plan, *timeout, ff, retained)
			if ferr != nil {
				_, _ = fmt.Fprintln(stderr, ferr)
				return verifyrunExitCouldNot
			}
			plan.captureOutput = controls.capture
			for id := range ff {
				if id != "10" {
					ff[id] = failFirst{Base: ffShort(adoptParent), State: baseUnproven, Exit: -1}
				}
			}
		}
		if adoptKey != "" {
			if err := adoptBaseEvidence(ff, retained, baseRoot, bindingSource); err != nil {
				_, _ = fmt.Fprintln(stderr, err)
				return verifyrunExitCouldNot
			}
		}
		for id, f := range ff {
			if delivering != "" && (f.State == baseRed || f.State == baseGreen || f.State == baseAbsent) {
				f.Delivering = ffShort(delivering)
				ff[id] = f
			}
		}
	}
	if comparison != nil {
		if err := comparison.recheck(ff, riskyIDs); err != nil {
			_, _ = fmt.Fprintln(stderr, "protected fail-first:", err)
			return verifyrunExitCouldNot
		}
	}
	executionTree := container.cell.RunnerTree
	if !netnsContainer {
		executionTree = briefTreeSHA(root, path)
	}
	if transitionRun && !netnsContainer {
		// A transition run binds the full HEAD as its immutable source, so it
		// keeps the strict check: even an Evidence-only edit (an earlier run's
		// uncommitted witnesses) refuses it, and a transition run records its
		// rows on a committed tree before any container bracket is opened.
		full, ok := (coverageRepo{root: root}).ResolveCommit("HEAD")
		if !ok || strings.Contains(executionTree, "+") || strings.Contains(treeSHA(root), "+") {
			fmt.Fprintln(stderr, "transition execution requires a clean immutable source")
			return verifyrunExitCouldNot
		}
		executionTree = full
	}
	if netnsContainer {
		if gaps := runModuleCacheGap(root); len(gaps) > 0 {
			fmt.Fprintln(stderr, modCacheGapNotice(gaps))
		}
	}
	// The read-set recorder (build-less-brittle/15) runs for the head run
	// only, after any fail-first base run. It is off for a dry run, which
	// writes nothing, and inside the container lane, whose mounted home must
	// end the rows byte-identical; there every row records could-not-check.
	if !*dryRun && !netnsContainer {
		plan.readSet = newReadSetTarget(root, path, plan.rowEnv())
	}
	// The rule-51 lane stamps the head run only, never a fail-first base run.
	plan.rule51 = *rule51Mode
	ws := runWitnessesSandboxed(plan, *sandbox, root, rows, runner, runnerSource, executionTree, nowFunc().Format("2006-01-02"), *timeout, *ci)
	if journal {
		journalDiagnostics(ff, ws)
	}
	if comparison != nil {
		if err := comparison.recheck(ff, riskyIDs); err != nil {
			_, _ = fmt.Fprintln(stderr, "protected fail-first:", err)
			return verifyrunExitCouldNot
		}
	}
	if ff != nil {
		for i := range ws {
			f := ff[ws[i].ID]
			ws[i].Base = failFirstCell(f.Base, f.State, f.Exit, ws[i].Tree)
			if f.Delivering != "" {
				ws[i].Base += " · delivering=" + f.Delivering
			}
			if adoptKey != "" && f.State == baseRed && ws[i].State == statePass && ws[i].Exit == 0 {
				ws[i].Base += " · adoption=" + adoptKey + " step=" + adoptStep(ws[i].ID)
			}
			if f.OutputDigest != "" {
				ws[i].Base += " output=" + f.OutputDigest + " log=" + f.LogName
			}
		}
	}
	target := ""
	if !netnsContainer {
		target = witnessAnnotationRepo(witnessTargetRepo(path), witnessOriginRepo(root))
	}
	for i := range ws {
		ws[i].Repo = target
		if netnsContainer {
			ws[i].HostOnBehalfOf, ws[i].OnBehalfOf = true, container.cell.OnBehalfOf
		}
	}
	// Keep the supplemental outcome for the exit code before rendering
	// the non-credit label. A setup failure is never an assertion failure.
	grantState := ""
	if journal {
		if len(ws) != 8 || ws[7].ID != "8" || ws[7].ServiceLane != serviceLaneWitnessJob || (ws[7].State != statePass && ws[7].State != stateFail) {
			_, _ = fmt.Fprintln(stderr, "journal runtime grants could not run in the witness Job")
			return verifyrunExitCouldNot
		}
		grantState = ws[7].State
	}
	if transitionDescriptor != "" {
		for i := range ws {
			for _, a := range protectedExecution.Added {
				if ws[i].ID == a.ID {
					ws[i].State = stateAuthorAdded
				}
			}
		}
	}
	var proofLine string
	if controls != nil {
		var err error
		proofLine, err = controls.finish(ws)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return verifyrunExitCouldNot
		}
		for i := range ws {
			ws[i].Base = controlsCell(i+1, controls.proof.Binding, controls.att.source)
		}
	}
	table := witnessTable(ws)
	if proofLine != "" {
		table += "\n" + proofLine
	}
	if transitionDescriptor != "" {
		table = transitionDescriptor + "\n\n" + table
		if protectedExecution.Changes != "" {
			table = "Acceptance-Changes: " + protectedExecution.Changes + "\n" + table
		}
	}
	if containerTree != "" {
		// The pre-row digest says which tree the rows started on; this one says
		// they left it as they found it. A row that changed the mounted home
		// (a copy, which the host close step cannot see) leaves no attestation,
		// Tree-Digest or witness at all: the run is could-not-run.
		after, err := homeTreeDigest(root)
		if err != nil || after != containerTree {
			fmt.Fprintf(stderr, "statusgen verifyrun: the rows changed the mounted home (tree %s before the rows, %s after, %v); no witness written\n", containerTree, after, err)
			return verifyrunExitCouldNot
		}
		if container.trackingRoot != "" {
			// A cross-repository run's second mount is held to the same rule.
			after, err := homeTreeDigest(container.trackingRoot)
			if err != nil || after != container.trackingTree {
				_, _ = fmt.Fprintf(stderr, "statusgen verifyrun: the rows changed the mounted tracking tree %s (tree %s before the rows, %s after, %v); no witness written\n", container.trackingRoot, container.trackingTree, after, err)
				return verifyrunExitCouldNot
			}
		}
		table += "\n" + containerWitnessLines(*imageDigest, containerTree, container.trackingTree, container.moduleCache, attestation)
	} else if attestation != "" {
		if npmStaging != "" {
			// The npm cache and the staged npm dependency set the rows ran on
			// (#7572, #9193): an Npm-Cache line above an Npm-Staging line.
			// Admission re-hashed the staged directories against the
			// Npm-Staging digest before any row ran; the Npm-Cache digest
			// records the cache staging saw, and admission checks only its
			// shape.
			table += "\n" + npmStaging
		}
		table += "\n" + attestation + "\n"
	}

	worst := verifyrunExitPass
	report := func(w witness) {
		if grantState != "" && w.ID == "8" {
			w.State = grantState
		}
		if w.State == stateSkipped {
			// A skip is neither a run nor a verdict — report it, but it never
			// enters the exit-code fold and it is not in the witness table.
			fmt.Fprintf(stdout, "row %s: skip — %s\n", w.ID, w.Note)
			return
		}
		line := fmt.Sprintf("row %s: %s (exit=%s, sha256:%s)", w.ID, w.State, exitCell(w.Exit), w.OutHash)
		if w.Note != "" {
			line += " — " + w.Note
		}
		_, _ = fmt.Fprintln(stdout, line)
		if w.Tail != "" {
			_, _ = fmt.Fprintf(stderr, "row %s: %s", w.ID, w.Tail)
		}
		switch w.State {
		case stateCouldNotRun:
			worst = verifyrunExitCouldNot
		case stateFail:
			if worst != verifyrunExitCouldNot {
				worst = verifyrunExitFail
			}
		}
	}
	if !rowsSet {
		for _, w := range ws {
			report(w)
		}
	} else {
		// In table order: an unselected row is named, never run, never in the
		// table. The selected IDs are unique (selectVerifyRows refuses a shared
		// one), so ws follows the selected rows one for one.
		next := 0
		for _, r := range allRows {
			if next < len(ws) && ws[next].ID == r.ID {
				report(ws[next])
				next++
				continue
			}
			fmt.Fprintf(stdout, "row %s: not selected\n", r.ID)
		}
		// Unreachable while runWitnessesSandboxed returns one witness per row
		// in row order; it keeps every witness in the exit-code fold if not.
		for ; next < len(ws); next++ {
			report(ws[next])
		}
	}
	// A stopped run is not a witness: the rows above report could-not-run on
	// the console, and nothing is written to the brief or a witness file.
	if why := plan.interruption(); why != "" {
		fmt.Fprintf(stderr, "statusgen verifyrun: %s; the run stopped and no witness was written\n", why)
		return verifyrunExitCouldNot
	}
	if journalRun {
		if err := journalObserved(parentRows, parentLogs, ws); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return verifyrunExitCouldNot
		}
		if err := journalRetention(container.cell.RunnerTree, ws, ff); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return verifyrunExitCouldNot
		}
		_, _ = fmt.Fprintln(stdout, "Journal comparisons retained for independent closure. No acceptance credit.")
	} else if ff != nil {
		worst = foldFailFirst(ws, ff, riskyIDs, worst, ffCrossRepo, stdout)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, table)

	if *dryRun {
		fmt.Fprintf(stdout, "\n--dry-run: the table above was NOT written to %s\n", path)
		return worst
	}
	if containerTree != "" {
		if err := writeContainerWitness(*witnessFile, root, table); err != nil {
			fmt.Fprintln(stderr, "statusgen verifyrun:", err)
			return verifyrunExitCouldNot
		}
		fmt.Fprintf(stdout, "\nwitness written to %s; close the bracket on the host with --close-bracket\n", *witnessFile)
		return worst
	}
	if err := appendWitnessTable(path, table); err != nil {
		fmt.Fprintln(stderr, "statusgen verifyrun:", err)
		return verifyrunExitCouldNot
	}
	fmt.Fprintf(stdout, "\nwitness appended to the `## Evidence` section of %s\n", path)
	return worst
}

// runVerifyrunCheck is the `--check` half: audit, never execute.
func runVerifyrunCheck(path, verify, evidence, root string, stdout *os.File) int {
	// The audit does not run the lint, so it refuses an unterminated `<!--`
	// itself (#1939) rather than report rows the rendered page may hide.
	// A protected table is audited on its latest run whatever its verdict
	// (#9248): this reports rows, it credits nothing.
	findings, refusal := selectLatestRun.closureWitnesses(verify, evidence, path)
	if refusal != "" {
		fmt.Fprintf(stdout, "%s: refused — %s\n", path, refusal)
		return verifyrunExitCouldNot
	}
	// A passing `holds rule` row is re-derived from the register at the commit
	// its witness records (ruleverify.go); one that does not re-derive is
	// could-not-run.
	rederiveRuleWitnesses(root, verify, evidence, findings)
	if len(findings) == 0 {
		fmt.Fprintf(stdout, "%s: no Verify rows to check\n", path)
		return verifyrunExitCouldNot
	}
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.State]++
		fmt.Fprintf(stdout, "row %s: %s — %s\n", f.ID, f.State, f.Detail)
	}
	fmt.Fprintf(stdout, "%s: %d pass, %d fail, %d could-not-run/missing (of %d Verify rows); %d author-added with no acceptance credit\n",
		path, counts[statePass], counts[stateFail], counts[stateCouldNotRun], len(findings), counts[stateAuthorAdded])
	code := checkExitCode(findings)
	// A protected run whose recorded verdict is not PASS never audits clean,
	// even when every row it carries passed (#3342): the record itself says
	// the run did not pass. Exit 1 keeps its documented meaning, a recorded
	// FAILURE: a FAIL verdict exits 1, and any other word (BLOCKED, PARTIAL)
	// is could-not-run, exit 2 (docs/brief-rules.md, rule 36).
	if code == verifyrunExitPass && hasProtectedTableMarker(evidence) && protectedSelectsRun(evidence) {
		if word, _, err := latestEvidenceVerdict(evidence); err == nil && word != "" && word != "PASS" {
			_, _ = fmt.Fprintf(stdout, "%s: the latest run records VERIFY: %s although every row passed; it is not a passing run\n", path, word)
			if word == "FAIL" {
				return verifyrunExitFail
			}
			return verifyrunExitCouldNot
		}
	}
	return code
}

// witnessTargetRepo names the repo a witness row for briefPath is written INTO: the
// `repo:` frontmatter of the brief's own stream README (the declared data every other
// repo attribution in statusgen reads — see rootRepo). "" when the README is missing,
// unreadable, or states no well-formed repo — which the on-behalf-of annotation reads as
// "not known-private" and so renders the neutral form (principal.go). A git remote is
// deliberately NOT consulted as a fallback: a worktree's origin can name the checkout it
// was cut from rather than the repo the brief lands in, and the only thing a wrong answer
// here could do is select the login form on a public repo. The remote is consulted only
// as a VETO on the login form (witnessAnnotationRepo).
func witnessTargetRepo(briefPath string) string {
	s, err := parseStreamREADME(filepath.Join(filepath.Dir(briefPath), "README.md"))
	if err != nil || s == nil {
		return ""
	}
	repo := strings.TrimSpace(s.Repo)
	if !repoFrontmatterRe.MatchString(repo) {
		return ""
	}
	return repo
}

// witnessAnnotationRepo decides which repo the witness annotation's form is chosen for.
// declared is the brief's stream `repo:` frontmatter (witnessTargetRepo). origin is the
// repository its git remote pushes to (witnessOriginRepo), or "" when there is no remote.
//
// The remote can only VETO the login form. It can never select it. When the frontmatter
// states a `:private` repo and the checkout's origin resolves to a repo the roster does
// NOT state is `:private`, the result is "" and the annotation takes the neutral form.
// That covers a README that says `private` in a checkout of a public repo, for example a
// stream moved between repos with its frontmatter left behind. rootRepo only catches a
// conflict between sibling streams, so it misses a whole root that is misdeclared. In
// every other case the frontmatter decides, unchanged. That includes a checkout with no
// remote git can read. A wrong veto costs audit precision only: the neutral name
// still maps back to the login through the roster.
func witnessAnnotationRepo(declared, origin string) string {
	if declared == "" || onBehalfOfPublicForm(declared) || origin == "" {
		return declared
	}
	if onBehalfOfPublicForm(origin) {
		return ""
	}
	return declared
}

// witnessOriginElsewhere is witnessOriginRepo's answer for a checkout that pushes anywhere but
// to one repository on the roster's forge. It is no roster entry, so it always vetoes.
const witnessOriginElsewhere = "(elsewhere)"

// witnessOriginRepo reads the owner/name of the repository root's `origin` pushes to, for
// witnessAnnotationRepo's veto. It returns "" when git reads no origin remote, and
// witnessOriginElsewhere when there is more than one push address, or its only one names no
// repository on the configured forge's own host.
func witnessOriginRepo(root string) string {
	dests, err := originPushDests(root)
	if err != nil {
		return ""
	}
	if len(dests) == 1 {
		if repo := forgeOriginRepo(dests[0]); repo != "" {
			return repo
		}
	}
	return witnessOriginElsewhere
}

// verifyrunRootBelowToplevel is non-empty, saying why, when root sits below
// its git repository's toplevel (or where it sits cannot be read although it
// is in a repository with a commit). Rows run with root as their working
// directory, while coverage judges a row's operands as paths from the
// toplevel (coverage_inputs.go, "WHERE THE ROW RAN"), and the witness does not
// record the directory: a row `grep -c ok README.md` run in sub/ would be
// judged by the toplevel's README.md. So a witness is only ever taken at the
// toplevel. A root outside any repository is not refused: its witness token
// is `no-git`, which no comparison credits.
func verifyrunRootBelowToplevel(root string) string {
	out, err := gitPrefixOutput(root)
	if err != nil {
		if gitCurrentSHA(root) != "" {
			return fmt.Sprintf("refusing --root %s: where it sits in its git repository could not be read (git rev-parse --show-prefix failed), and a witness must be taken at the repository's toplevel", root)
		}
		return ""
	}
	if prefix := strings.TrimSpace(string(out)); prefix != "" {
		return fmt.Sprintf("refusing --root %s: it is the subdirectory %s, below its repository's toplevel. Rows run in --root, but coverage judges their paths from the toplevel and the witness does not record where they ran, so a file there could shadow a different one at the toplevel. Run from the toplevel (omit --root, or pass the repository's root).", root, strings.TrimSuffix(prefix, "/"))
	}
	return ""
}

// repoRootFor resolves the repo root the commands should run in: the git
// toplevel above the brief, falling back to the cwd's toplevel and then the cwd.
func repoRootFor(briefPath string) string {
	dir := filepath.Dir(briefPath)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if out, err := repoTopLevel(dir); err == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			return top
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// readAcceptanceRecord is shared by host planning and the offline container
// reader. Shape belongs to acceptanceRecordKind; this adapter adds no grammar.
func readAcceptanceRecord(path string) (raw []byte, descriptor string, transition bool, why string) {
	var err error
	raw, err = os.ReadFile(path)
	if err != nil {
		return nil, "", false, err.Error()
	}
	descriptor = strings.TrimSpace(string(raw))
	transition, why = acceptanceRecordKind(descriptor)
	if (strings.HasPrefix(descriptor, adoptMarker) || strings.HasPrefix(descriptor, controlsMarker)) && string(raw) != descriptor && string(raw) != descriptor+"\n" {
		why = "noncanonical adoption record"
	}
	return
}

// planAcceptanceRecord is the one host execution adapter over the protected
// planner. Open, host execution and close all corroborate the same obligations.
func planAcceptanceRecord(path, verify, evidence, record string) (protectedPlan, string, bool, string) {
	_, descriptor, transition, why := readAcceptanceRecord(record)
	if why == "" && transition && !transitionForge {
		why = "statusgen verifyrun: an Acceptance-Transition record requires --acceptance-forge"
	}
	if why != "" {
		return protectedPlan{}, descriptor, transition, why
	}
	protectedExecution, why := protectedAcceptanceFor(verify, evidence, descriptor, path)
	if why == "" && !transition {
		why = originalDefinitionDrift(protectedExecution.Verify, verify)
	}
	return protectedExecution, descriptor, transition, why
}

// ---------------------------------------------------------------------------
// The disposable-PostgreSQL lane (verifyrun-services/03; design:
// docs/proposals/verifyrun-disposable-postgres/README.md).
//
// A Verify row whose own Env cell is
// `service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN` gets a server of its
// own, started for it and torn down before the next row starts. The lane runs
// only in the witness Job: with --sandbox container-netns AND
// --service-lane witness-job, and only after the run's loopback-only precheck
// passed. It is never inferred from the environment, and a successful nested
// `unshare` does not select it. Everywhere else such a row is could-not-check.
//
// runServiceLaneRow is the one choke point: nothing else in statusgen starts,
// injects into or stops a server. The server shares the run's network
// namespace (the namespace netnsWrapperArgv's helper approved). Only a nested
// user namespace is entered here, mapping one non-zero uid so PostgreSQL does
// not run as uid 0; no argv built here asks for a new network namespace.
//
// Every failure is could-not-check, never pass and never the row's own fail.
// A row whose teardown is not confirmed loses its verdict even when its
// command passed.
// ---------------------------------------------------------------------------

const (
	// serviceLaneWitnessJob is the one value --service-lane accepts, and the
	// token the Result cell of a row the lane served carries.
	serviceLaneWitnessJob = "witness-job"
	// serviceLaneSuper is the bootstrap superuser initdb creates; the lane
	// uses it only to create the fixture role.
	serviceLaneSuper = "lane_bootstrap"
	// serviceLaneRole is the fixture role the row's DSN names. Its grants are
	// exactly CREATEDB CREATEROLE NOSUPERUSER (D5); LOGIN is what lets it
	// connect at all.
	serviceLaneRole   = "fixture_row"
	serviceLaneGrants = "LOGIN CREATEDB CREATEROLE NOSUPERUSER"
	// serviceLaneAuth is the only client authentication method the cluster
	// may carry, on the Unix socket and on loopback alike.
	serviceLaneAuth = "scram-sha-256"
	// serviceLaneAccount is the account whose non-zero uid the nested user
	// namespace maps.
	serviceLaneAccount = "postgres"
)

// The lane's knobs. Tests replace them; nothing else does.
var (
	// serviceLaneBinDirs are searched, after PATH, for the server binaries:
	// the image installs PostgreSQL 15 off PATH (verifyrun-services/01).
	serviceLaneBinDirs = []string{"/usr/lib/postgresql/15/bin"}
	// serviceLaneAccountFn returns the uid and gid the nested user namespace
	// maps.
	serviceLaneAccountFn = serviceLaneAccountIDs
	// serviceLaneProcsFn lists the live (non-zombie) PostgreSQL server
	// processes. An error is a teardown that cannot be confirmed.
	serviceLaneProcsFn = serviceLaneProcs
	// serviceLaneReadyWait bounds readiness; serviceLaneStepWait bounds each
	// helper command the lane runs.
	serviceLaneReadyWait = 60 * time.Second
	serviceLaneStepWait  = 2 * time.Minute
)

// serviceLaneFlagRefusal is the --service-lane usage check, made before any
// row runs: "" when the flag was not given, else a refusal unless the value
// is witness-job, the run is --sandbox container-netns and it carries an
// admission receipt.
func serviceLaneFlagRefusal(set bool, lane, sandbox, receipt string) string {
	if !set {
		return ""
	}
	switch {
	case lane != serviceLaneWitnessJob:
		return fmt.Sprintf("unknown --service-lane %q: the only lane is %s. No row ran", lane, serviceLaneWitnessJob)
	case sandbox != sandboxContainerNetns:
		return "--service-lane " + serviceLaneWitnessJob + " requires --sandbox=" + sandboxContainerNetns + ": the lane runs only inside the witness Job's loopback-only namespace. No row ran"
	case strings.TrimSpace(receipt) == "":
		return "--service-lane " + serviceLaneWitnessJob + " requires --admission-receipt: the lane serves only an admitted run. No row ran"
	}
	return ""
}

// serviceLaneRow reports whether a row is one the lane serves: its own Env
// cell names service:disposable-postgres AND declares ASSAY_TEST_POSTGRES_DSN.
// A bare `service:disposable-postgres` row gets no server.
func serviceLaneRow(service string, declared []string) bool {
	return service == rowEnvService+":"+rowEnvPostgresService && slices.Contains(declared, rowEnvPostgresDSN)
}

// serviceLaneRefusal is "" when this row may have a server: the run carries
// --service-lane witness-job and its namespace was approved before the row.
func (p shellPlan) serviceLaneRefusal() string {
	switch {
	case p.serviceLane != serviceLaneWitnessJob:
		return "could-not-check: the row's Env cell is " + rowEnvService + ":" + rowEnvPostgresService + ", and this run was not started with --sandbox=" + sandboxContainerNetns + " --service-lane " + serviceLaneWitnessJob + ": the disposable-PostgreSQL lane runs only in the witness Job, so the row cannot run here"
	case !p.laneApproved:
		return "could-not-check: the run's loopback-only namespace was not approved before this row, so no server was started for it"
	}
	return ""
}

// runServiceLaneRow is the lane's choke point for one row: start the row's
// own server, run the row through runAdmittedRow with the generated DSN, and
// tear the server down before returning, whatever the row did.
func runServiceLaneRow(root, command string, timeout time.Duration, wrapper []string, plan shellPlan, shell string) runResult {
	if why := plan.serviceLaneRefusal(); why != "" {
		return runResult{exit: -1, couldNotRun: true, reason: why}
	}
	l, why := startServiceLane(plan.rowScratch)
	if why != "" {
		res := runResult{exit: -1, couldNotRun: true, reason: "could-not-check: " + why, redact: l.redactor()}
		res.reason = l.redact(res.reason)
		res.serviceLane = true
		res.lane = l.note(plan.imageDigest, "")
		return res
	}
	res := runAdmittedRow(root, command, timeout, wrapper, plan, shell, l.generated(), l.secrets())
	// Teardown completes, and is confirmed, before the next row can start.
	down := l.teardown()
	if down != "" {
		// The row loses its verdict, pass included: a server that may outlive
		// its row could reach a later one.
		res.couldNotRun, res.reason = true, "could-not-check: "+l.redact(down)
	}
	if res.redact == nil {
		res.redact = l.redactor()
	}
	res.serviceLane = true
	res.lane = l.note(plan.imageDigest, down)
	return res
}

// serviceLane is one row's server.
type serviceLane struct {
	dir, data, sock string
	unshare         string
	bins            map[string]string
	uid, gid        string
	port            int
	superPW, rolePW string
	dsn             string
	version         string
	started         bool
	env             []string
}

// startServiceLane starts one row's server under scratch, the run's 0700 row
// scratch. On failure it has already torn down what it started, and it
// returns the reason (and the lane, for its redactor).
func startServiceLane(scratch string) (*serviceLane, string) {
	l := &serviceLane{}
	if scratch == "" {
		return l, "the lane serves only an admitted run, and this run has no row scratch"
	}
	// No server may be up already: the next row starts only once the last
	// row's teardown is confirmed, and a server this lane did not start
	// could be reached by the row.
	live, err := serviceLaneProcsFn()
	if err != nil {
		return l, "cannot list the server processes, so the row's server could not be told apart from another: " + err.Error()
	}
	if len(live) > 0 {
		return l, fmt.Sprintf("a PostgreSQL server process (pid %d) is already running before this row's server started", live[0])
	}
	if why := l.resolve(); why != "" {
		return l, why
	}
	if why := l.start(scratch); why != "" {
		if down := l.teardown(); down != "" {
			why += "; " + down
		}
		return l, why
	}
	return l, ""
}

// resolve finds the binaries and the mapped account.
func (l *serviceLane) resolve() string {
	unshare, err := exec.LookPath("unshare")
	if err != nil {
		return "no `unshare` on PATH, so the server's nested user namespace cannot be entered"
	}
	l.unshare = unshare
	l.bins = map[string]string{}
	var missing []string
	for _, name := range []string{"initdb", "pg_ctl", "postgres", "psql"} {
		p := serviceLaneBin(name)
		if p == "" {
			missing = append(missing, name)
			continue
		}
		l.bins[name] = p
	}
	if len(missing) > 0 {
		return "the server binaries are missing (" + strings.Join(missing, ", ") + " not on PATH or in " + strings.Join(serviceLaneBinDirs, ", ") + ")"
	}
	uid, gid, err := serviceLaneAccountFn()
	if err != nil {
		return "no `" + serviceLaneAccount + "` account to map in the server's user namespace: " + err.Error()
	}
	if !serviceLaneID(uid) || !serviceLaneID(gid) {
		return fmt.Sprintf("the `%s` account's uid %q / gid %q is not a non-zero id, and the server never runs as uid 0", serviceLaneAccount, uid, gid)
	}
	l.uid, l.gid = uid, gid
	return ""
}

// serviceLaneID reports whether s is a non-zero decimal id.
func serviceLaneID(s string) bool {
	n, err := strconv.ParseUint(s, 10, 32)
	return err == nil && n != 0
}

// serviceLaneBin finds a server binary on PATH, then in serviceLaneBinDirs.
func serviceLaneBin(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
	}
	for _, d := range serviceLaneBinDirs {
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// serviceLaneAccountIDs is the default serviceLaneAccountFn.
func serviceLaneAccountIDs() (string, string, error) {
	u, err := user.Lookup(serviceLaneAccount)
	if err != nil {
		return "", "", err
	}
	return u.Uid, u.Gid, nil
}

// start makes the data directory, the cluster and the fixture role.
func (l *serviceLane) start(scratch string) string {
	dir, err := os.MkdirTemp(scratch, "service-")
	if err != nil {
		return "cannot make the server's directory: " + err.Error()
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		l.dir = dir
		return "cannot make the server's directory private: " + err.Error()
	}
	l.dir, l.data, l.sock = dir, filepath.Join(dir, "data"), dir
	// pg_ctl's -o string is split by a shell: a path it would split or
	// quote is refused, never escaped.
	if strings.ContainsAny(dir, " \t\n'\"\\$`;&|<>*?") {
		return "the row scratch path " + strconv.Quote(dir) + " carries a character pg_ctl's option string would split"
	}
	l.env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "LC_ALL=C"}
	if l.superPW, err = serviceLanePassword(); err != nil {
		return "cannot generate the bootstrap password: " + err.Error()
	}
	if l.rolePW, err = serviceLanePassword(); err != nil {
		return "cannot generate the fixture role's password: " + err.Error()
	}
	// The nested user namespace is proved first, with the server binary's
	// own version: a refusal here is named as one.
	out, err := l.run(nil, "", l.ns(l.bins["postgres"], "--version")...)
	if err != nil {
		return "the nested user namespace for the server was refused (" + serviceLaneTail(out, err) + ")"
	}
	l.version = strings.TrimSpace(out)
	if l.version == "" || strings.ContainsAny(l.version, "\n|") {
		return "the server binary reported no usable version"
	}
	// initdb reads the bootstrap password from a file in the server's own
	// directory, removed as soon as initdb returns.
	pwfile := filepath.Join(dir, "bootstrap.pw")
	if err := writeNewPrivate(pwfile, l.superPW+"\n"); err != nil {
		return "cannot write the bootstrap password file: " + err.Error()
	}
	out, err = l.run(nil, "", l.ns(l.bins["initdb"], "-D", l.data, "-U", serviceLaneSuper, "--pwfile="+pwfile,
		"-A", serviceLaneAuth, "--no-locale", "-E", "UTF8", "--no-sync")...)
	rmErr := os.Remove(pwfile)
	if err != nil {
		return "initdb failed (" + serviceLaneTail(out, err) + ")"
	}
	if rmErr != nil {
		return "cannot remove the bootstrap password file: " + rmErr.Error()
	}
	if why := serviceLaneHBA(filepath.Join(l.data, "pg_hba.conf")); why != "" {
		return why
	}
	port, err := serviceLanePort()
	if err != nil {
		return "no loopback port for the server: " + err.Error()
	}
	l.port = port
	l.started = true
	opts := fmt.Sprintf("-c listen_addresses=127.0.0.1 -c port=%d -c unix_socket_directories=%s", port, l.sock)
	waitSecs := strconv.Itoa(int(serviceLaneReadyWait / time.Second))
	if waitSecs == "0" {
		waitSecs = "1"
	}
	out, err = l.run(nil, "", l.ns(l.bins["pg_ctl"], "-D", l.data, "-l", filepath.Join(dir, "server.log"), "-w", "-t", waitSecs, "-o", opts, "start")...)
	if err != nil {
		return "the server did not start (" + serviceLaneTail(out, err) + ")"
	}
	if why := l.ready(); why != "" {
		return why
	}
	// The fixture role, created by the bootstrap superuser over the row's
	// socket. Its password travels on stdin, never in argv.
	sql := "CREATE ROLE " + serviceLaneRole + " " + serviceLaneGrants + " PASSWORD '" + l.rolePW + "';\n"
	if out, err = l.psql(sql); err != nil {
		return "cannot create the fixture role (" + serviceLaneTail(out, err) + ")"
	}
	out, err = l.psql("", "-tA", "-c", "SELECT rolsuper FROM pg_roles WHERE rolname = '"+serviceLaneRole+"'")
	if err != nil {
		return "cannot read the fixture role back (" + serviceLaneTail(out, err) + ")"
	}
	if strings.TrimSpace(out) != "f" {
		return "the fixture role is not NOSUPERUSER"
	}
	l.dsn = (&url.URL{Scheme: "postgresql", User: url.UserPassword(serviceLaneRole, l.rolePW),
		Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Path: "/postgres", RawQuery: "sslmode=disable"}).String()
	return ""
}

// ns is argv run in the server's nested user namespace: one non-zero uid
// and gid mapped, every other namespace (the network one included) shared.
func (l *serviceLane) ns(argv ...string) []string {
	return append([]string{l.unshare, "--user", "--map-user=" + l.uid, "--map-group=" + l.gid}, argv...)
}

// psql runs psql as the bootstrap superuser over the row's socket.
func (l *serviceLane) psql(stdin string, args ...string) (string, error) {
	argv := append([]string{l.bins["psql"], "-X", "-q", "-v", "ON_ERROR_STOP=1",
		"-h", l.sock, "-p", strconv.Itoa(l.port), "-U", serviceLaneSuper, "-d", "postgres"}, args...)
	in := &stdin
	if stdin == "" {
		in = nil
	}
	return l.run(in, "PGPASSWORD="+l.superPW, argv...)
}

// run runs one of the lane's own commands, bounded by serviceLaneStepWait,
// in its own process group, with the lane's minimal environment.
func (l *serviceLane) run(stdin *string, extraEnv string, argv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), serviceLaneStepWait)
	defer cancel()
	env := slices.Clone(l.env)
	if extraEnv != "" {
		env = append(env, extraEnv)
	}
	cmd := argvCmd(ctx, argv, env)
	killWholeProcessGroup(cmd)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = l.dir
	if stdin != nil {
		cmd.Stdin = strings.NewReader(*stdin)
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("timed out after %s", serviceLaneStepWait)
	}
	return string(out), err
}

// ready waits, bounded by serviceLaneReadyWait, until the server's
// postmaster.pid says it is ready on 127.0.0.1 at the row's port.
func (l *serviceLane) ready() string {
	deadline := time.Now().Add(serviceLaneReadyWait)
	last := "no postmaster.pid"
	for {
		raw, err := os.ReadFile(filepath.Join(l.data, "postmaster.pid"))
		if err == nil {
			lines := strings.Split(string(raw), "\n")
			for i := range lines {
				lines[i] = strings.TrimSpace(lines[i])
			}
			switch {
			case len(lines) < 8:
				last = "postmaster.pid is incomplete"
			case lines[3] != strconv.Itoa(l.port):
				return "the server is not on the row's port " + strconv.Itoa(l.port) + " (postmaster.pid says " + strconv.Quote(lines[3]) + ")"
			case lines[5] != "127.0.0.1":
				return "the server listens on " + strconv.Quote(lines[5]) + ", not 127.0.0.1 alone"
			case lines[7] == "ready":
				return ""
			default:
				last = "status " + strconv.Quote(lines[7])
			}
		}
		if time.Now().After(deadline) {
			return "the server was not ready within " + serviceLaneReadyWait.String() + " (" + last + ")"
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// teardown stops the server (`immediate`), removes its directory and
// confirms no server process survives. "" only when all three hold; any
// survivor is then killed, but the row's verdict stays withdrawn.
func (l *serviceLane) teardown() string {
	var probs []string
	if l.started {
		if _, err := os.Stat(filepath.Join(l.data, "postmaster.pid")); err == nil {
			waitSecs := strconv.Itoa(max(1, int(serviceLaneReadyWait/time.Second)))
			if out, err := l.run(nil, "", l.ns(l.bins["pg_ctl"], "-D", l.data, "-m", "immediate", "-w", "-t", waitSecs, "stop")...); err != nil {
				probs = append(probs, "the immediate stop failed ("+serviceLaneTail(out, err)+")")
			}
		}
	}
	if l.dir != "" {
		removeRowScratch(l.dir)
		if _, err := os.Lstat(l.dir); !errors.Is(err, os.ErrNotExist) {
			probs = append(probs, "the server's data directory was not removed")
		}
	}
	live, err := serviceLaneProcsFn()
	switch {
	case err != nil:
		probs = append(probs, "cannot list the server processes to confirm none survived: "+err.Error())
	case len(live) > 0:
		probs = append(probs, fmt.Sprintf("server process(es) %v survived the row", live))
		for _, pid := range live {
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
		}
	}
	if len(probs) == 0 {
		return ""
	}
	return "teardown not confirmed: " + strings.Join(probs, "; ")
}

// generated is what the row receives from the lane: its DSN.
func (l *serviceLane) generated() []string {
	return []string{rowEnvPostgresDSN + "=" + l.dsn}
}

// secrets are the values the row's redaction set covers beyond the DSN.
func (l *serviceLane) secrets() []rowSecret {
	return []rowSecret{
		{label: "fixture role password", value: l.rolePW},
		{label: "bootstrap password", value: l.superPW},
	}
}

// redactor replaces both passwords and the DSN; nil before any exists.
func (l *serviceLane) redactor() *strings.Replacer {
	if l == nil {
		return nil
	}
	var pairs []string
	if l.dsn != "" {
		pairs = append(pairs, l.dsn, rowRedactPlaceholder(rowEnvPostgresDSN))
	}
	for _, s := range l.secrets() {
		if s.value != "" {
			pairs = append(pairs, s.value, rowRedactPlaceholder(s.label))
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	return strings.NewReplacer(pairs...)
}

func (l *serviceLane) redact(s string) string {
	if r := l.redactor(); r != nil {
		return r.Replace(s)
	}
	return s
}

// note is the lane's part of the row's witness note: the server version,
// the run's image digest and the teardown result.
func (l *serviceLane) note(image, down string) string {
	version := l.version
	if version == "" {
		version = "unknown"
	}
	if image == "" {
		image = "unknown"
	}
	td := "confirmed"
	switch {
	case down != "":
		td = "not confirmed"
	case !l.started:
		td = "no server started"
	}
	return "service-lane: " + version + "; Container-Image " + image + "; teardown " + td
}

// serviceLanePassword is 24 random bytes, hex: URL-safe, SQL-literal-safe.
func serviceLanePassword() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// serviceLanePort is a free 127.0.0.1 port. Another process may take it
// before the server binds; the server then fails to start: could-not-check.
func serviceLanePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// serviceLaneHBA is "" when every pg_hba.conf entry requires the password
// method, with at least one Unix-socket entry and one 127.0.0.1 entry.
func serviceLaneHBA(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "cannot read the cluster's pg_hba.conf: " + err.Error()
	}
	local, loopback := false, false
	for _, line := range strings.Split(string(raw), "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		method := ""
		switch {
		case f[0] == "local" && len(f) >= 4:
			method, local = f[3], true
		case strings.HasPrefix(f[0], "host") && len(f) >= 5:
			method = f[4]
			if f[3] == "127.0.0.1/32" {
				loopback = true
			}
		default:
			return "pg_hba.conf carries an entry the lane cannot read: " + strconv.Quote(strings.Join(f, " "))
		}
		if method != serviceLaneAuth {
			return "pg_hba.conf admits a connection with " + strconv.Quote(method) + ", not " + serviceLaneAuth + " alone"
		}
	}
	if !local || !loopback {
		return "pg_hba.conf has no " + serviceLaneAuth + " entry for the Unix socket and 127.0.0.1"
	}
	return ""
}

// serviceLaneProcs is the default serviceLaneProcsFn: every live process
// named postgres in /proc. Off Linux there is no /proc, and the error makes
// teardown unconfirmable, so the lane fails closed.
func serviceLaneProcs() ([]int, error) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []int
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue // the process ended
		}
		s := string(raw)
		open, shut := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if open < 0 || shut < open || shut+2 >= len(s) {
			continue
		}
		if s[open+1:shut] != "postgres" {
			continue
		}
		if st := s[shut+2]; st == 'Z' || st == 'X' {
			continue
		}
		out = append(out, pid)
	}
	return out, nil
}

// serviceLaneTail is the last of a helper's output, for a reason.
func serviceLaneTail(out string, err error) string {
	out = strings.TrimSpace(out)
	if i := strings.LastIndexByte(out, '\n'); i >= 0 {
		out = out[i+1:]
	}
	if len(out) > 200 {
		out = out[len(out)-200:]
	}
	if out == "" {
		return err.Error()
	}
	return err.Error() + ": " + out
}

// writeNewPrivate writes a new 0600 file, refusing one that exists.
func writeNewPrivate(path, body string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(body); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// rowEnvServiceOf returns the resolved `service:<name>` environment a
// well-formed Env cell names, declared names dropped, or "" for any other
// cell (verifyrun-services/03).
func rowEnvServiceOf(cell string) string {
	base, _, _ := splitRowEnvNames(cell)
	if env, kind, known := resolveRowEnv(base); known && kind == rowEnvService {
		return env
	}
	return ""
}

// rowServiceList is, index for index with rowDeclaredLists, the service
// environment each row's own Env cell names (rowEnvServiceOf).
func rowServiceList(section string) []string {
	var out []string
	for _, c := range briefdoc.CompileVerification(section) {
		out = append(out, rowEnvServiceOf(c.EnvCell))
	}
	return out
}
