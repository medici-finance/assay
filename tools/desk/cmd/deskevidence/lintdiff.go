package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// lintdiff.go — the statusgen PROBLEM-diff guard behind deskevidence's landing gate
// (deskevidence: refuse a landing that adds a statusgen PROBLEM or lands outside
// docs/streams/). Same-day main-red episodes traced to deskevidence landing an Evidence
// row that reddened `statusgen --lint` — a bare sibling-path row, missing the `../<repo>/`
// prefix the lint requires — with no check catching it before the commit landed. The fix
// asks statusgen itself, twice: once at the landing worktree's HEAD, once at a commit on top
// of it that holds the pending write, and refuses only what the second run adds.
//
// Two layers, two seams, matching this file's existing style (mintTokenFn, forgeForFn,
// publicRepoGateFn in deskevidence.go):
//
//   - lintDiffFn (production: lintDiffAt) is what cmdEvidence calls. It owns building that
//     commit, running the before/after lint and diffing the PROBLEM sets: the whole check
//     as cmdEvidence sees it.
//   - statusgenLintFn (production: statusgenLintAt) is the one thing lintDiffAt calls
//     twice: a single `statusgen --root <dir> --lint --all --rev <commit>` shell, returning the
//     PROBLEM: lines printed. Exposed as its own seam so lintDiffAt can be tested against a
//     real temp repository without needing a real statusgen on PATH.
//
// Mirrors deskpreflight's own statusgen --lint shell (cmd/deskpreflight/main.go,
// runStatusgenLint): same neutral cwd (os.TempDir()), same "not on PATH is
// could-not-check, never a silent pass" rule (C-4 of the three-state instrument rule), just
// applied twice and diffed instead of once and reported.

// lintDiffFn is the seam cmdEvidence calls for the whole statusgen PROBLEM-diff check.
// Tests stub it (see setupFake in deskevidence_test.go) so calling cmdEvidence never shells
// a real statusgen or touches a real tree merely by landing an Evidence row; a handful of
// dedicated tests exercise lintDiffAt directly, against a real t.TempDir() root, with
// statusgenLintFn stubbed one level down instead.
var lintDiffFn = lintDiffAt

// statusgenLintFn is the seam for ONE statusgen --lint shell; lintDiffAt calls it twice
// (before and after the pending write). Production: statusgenLintAt.
var statusgenLintFn = statusgenLintAt

// lintDiffAt lints the landing worktree's HEAD and then a commit on top of it that holds the
// write (landingCommit), and returns exactly the PROBLEM lines the second run adds. A PROBLEM
// already there is real, but it is not this landing's to block.
//
// The lines are returned VERBATIM (never re-summarised), so statusgen's own hints stay in
// them. The worktree is not touched: the real write rides the forge's API.
func lintDiffAt(root, targetRepoPath string, newContent []byte, options childOptions) (introduced []string, err error) {
	before, after, err := lintPair(root, []boardEdit{{Path: targetRepoPath, Content: newContent}}, options, nil)
	if err != nil {
		return nil, err
	}
	written := []string{targetRepoPath}
	for _, e := range options.with {
		written = append(written, e.Path)
	}
	introduced, excused := attributeIntroduced(before, after, landingScopeOf(written...))
	if len(introduced)+len(excused) > 0 && options.befores.takeBack() {
		return lintDiffAt(root, targetRepoPath, newContent, options) // see lintbefore.go
	}
	printExcused(lintDiffStderr, targetRepoPath, excused)
	if len(introduced) > 0 {
		printBeforeSet(targetRepoPath, before, introduced)
	}
	return introduced, nil
}

// lintPair returns the PROBLEM lines at root's HEAD and at a commit on top of it that holds
// edits. between, when given, is asked about that commit first.
func lintPair(root string, edits []boardEdit, options childOptions, between func(childOptions) error) (before, after []string, err error) {
	for _, e := range edits {
		if err := refuseLinkedHomePath(root, e.Path); err != nil {
			return nil, nil, err
		}
	}
	if options.rev, err = landingHead(root); err != nil || options.rev == "" {
		return nil, nil, deskkit.Unverifiable("cannot resolve HEAD in "+root+" for the statusgen PROBLEM-diff check", err)
	}
	if before, err = options.befores.ask(root, options); err != nil {
		return nil, nil, err
	}
	if options.rev, err = landingCommit(root, options.rev, slices.Concat(edits, options.with)); err != nil {
		return nil, nil, err
	}
	if between != nil {
		if err := between(options); err != nil {
			return nil, nil, err
		}
	}
	after, err = statusgenLintFn(root, options)
	return before, after, err
}

// printBeforeSet writes the before-landing PROBLEM set to lintDiffStderr beside the lines
// counted as introduced, so a refusal shows the whole delta: an introduced line whose
// brief also has a differently worded line before is visible as a change, not only as an
// addition (#6581).
func printBeforeSet(targetRepoPath string, before, introduced []string) {
	var b strings.Builder
	fmt.Fprintf(&b, "deskevidence: lint delta for %s: %d PROBLEM line(s) before this landing, %d introduced\n",
		targetRepoPath, len(before), len(introduced))
	if len(before) == 0 {
		b.WriteString("  before: (none)\n")
	}
	for _, p := range before {
		b.WriteString("  before: " + p + "\n")
	}
	for _, p := range introduced {
		b.WriteString("  introduced: " + p + "\n")
	}
	fmt.Fprint(lintDiffStderr, b.String())
}

// lintDiffStderr receives the NOTICE lines for after-only could-not-check PROBLEMs that
// lintDiffAt does not count (#6581). A seam so tests can read them.
var lintDiffStderr io.Writer = os.Stderr

// A could-not-check PROBLEM says statusgen could not read something (an origin's authority,
// a forge it was not given) — not that the tree is wrong. Its wording follows the reader's
// environment, so the before and after runs need not print the same line for the same
// unchanged brief: #6581 saw one brief's could-not-check in the after run only, and three
// briefs' "--acceptance-forge is required" in the after run of an outcome record for a
// fourth. So every new-PROBLEM gate (the Evidence and outcome-record landings through
// lintDiffAt, and the flip) attributes after-only lines by brief key, with the parser the
// closure gate's splitClosureProblems uses (outcome.go): an after-only could-not-check from
// a KNOWN producer (couldNotCheckRe) on a brief OUTSIDE what the write touches is reported,
// not refused. Every other after-only line still refuses — any line in scope (the write's own
// brief, or every brief of a stream whose README it writes), any finding that is not a known
// producer's could-not-check wherever it lands, every line when the write names no brief or
// stream, and every line while either run reports a stream whose frontmatter name differs from
// its directory (which of the two a line means by its key is then in doubt). A line that both
// runs print in the same words is not compared further, in scope or not.

// landingScope is what a write touches, in statusgen's keys: whole briefs, and whole
// streams (a README is an input of every brief on its board).
type landingScope struct {
	briefs, streams map[string]bool
}

func (s landingScope) named() bool { return len(s.briefs)+len(s.streams) > 0 }

func (s landingScope) owns(key string) bool {
	stream, _, _ := strings.Cut(key, "/")
	return s.briefs[key] || s.streams[stream]
}

func (s *landingScope) addBrief(key string) {
	if k := briefKey(key); k != "" {
		if s.briefs == nil {
			s.briefs = map[string]bool{}
		}
		s.briefs[k] = true
	}
}

func (s *landingScope) addStream(stream string) {
	if k := briefKey(stream + "/0"); k != "" {
		if s.streams == nil {
			s.streams = map[string]bool{}
		}
		s.streams[stream] = true
	}
}

var (
	briefFileName   = regexp.MustCompile(`^brief-([0-9]+[a-z]?)-[^/]*\.md$`)
	outcomeFileName = regexp.MustCompile(`^([0-9]+[a-z]?)-[^/]*\.json$`)
)

// landingScopeOf names what a landing at these paths touches: of each, the brief of a brief file
// docs/streams/<stream>/brief-<num>-*.md or of a per-file outcome record
// <deskkit.OutcomeRecordsDir>/<stream>/<num>-*.json, or the whole stream of a board
// docs/streams/<stream>/README.md. Any other path names nothing, and nothing is excused.
func landingScopeOf(paths ...string) (s landingScope) {
	for _, p := range paths {
		s.addPath(p)
	}
	return s
}

func (s *landingScope) addPath(targetRepoPath string) {
	cleaned := path.Clean(targetRepoPath)
	dir, file := path.Dir(cleaned), path.Base(cleaned)
	stream := path.Base(dir)
	if id, ok := briefstore.RecordOf(cleaned); ok {
		s.addBrief(string(id))
		return
	}
	switch {
	case path.Dir(dir) == deskkit.OutcomeRecordsDir:
		if m := outcomeFileName.FindStringSubmatch(file); m != nil {
			s.addBrief(stream + "/" + m[1])
		}
	case path.Dir(dir) != "docs/streams" || stream == path.Base(deskkit.OutcomeRecordsDir):
	case file == "README.md":
		s.addStream(stream)
	default:
		if m := briefFileName.FindStringSubmatch(file); m != nil {
			s.addBrief(stream + "/" + m[1])
		}
	}
}

// foreignCouldNotCheck knows one producer of could-not-check: the read of the approval that a
// change of a brief's checks needs, which statusgen's gate reports about the brief's checks as
// `could-not-check: … [gate-forge-unread]`. It is not a lexical match on the marker: what the line
// is about, the start of its text and the rule that ends it must all be this producer's. Any other
// could-not-check, including a new one, is refused until it is added here.
var couldNotCheckRe = regexp.MustCompile(`^could-not-check: .* \[gate-forge-unread\]$`)

// streamDirMismatch reports whether a lint run names a stream whose frontmatter name
// differs from its directory.
var streamDirMismatch = regexp.MustCompile(`^PROBLEM: docs/streams/[^/ ]+/README\.md \(stream\): .* \[stream-schema\]$`)

// attributeIntroduced is after minus before, by exact line, except that an after-only
// could-not-check on a brief outside scope is returned as excused rather than introduced.
func attributeIntroduced(before, after []string, scope landingScope) (introduced, excused []string) {
	had := make(map[string]bool, len(before))
	attribute := scope.named()
	for _, p := range before {
		had[p] = true
		attribute = attribute && !streamDirMismatch.MatchString(p)
	}
	for _, p := range after {
		attribute = attribute && !streamDirMismatch.MatchString(p)
	}
	for _, p := range after {
		if had[p] {
			continue
		}
		had[p] = true
		if attribute && foreignCouldNotCheck(p, scope) {
			excused = append(excused, p)
			continue
		}
		introduced = append(introduced, p)
	}
	return introduced, excused
}

func foreignCouldNotCheck(problem string, scope landingScope) bool {
	key, about, rest := problemBriefKey(problem)
	return key != "" && !scope.owns(key) && about == changedChecks && couldNotCheckRe.MatchString(rest)
}

// printExcused writes one NOTICE per excused line: reported, never silently dropped.
func printExcused(w io.Writer, target string, excused []string) {
	for _, p := range excused {
		fmt.Fprintln(w, "deskevidence: NOTICE: not counted as introduced by "+target+
			" (could-not-check on a brief this write does not touch): "+p)
	}
}

// unjudged reports whether a lint line says that statusgen did not judge the root as a whole: no
// stream was found, or something could not be read that the board or the judgement of a change is
// made of. Every [unreadable] line counts, but for those of oneFileRe. Of what the lint only gives
// a notice about, the archive and what a whole run is judged by count: the files, the history and
// the older versions of the briefs.
//
// The rule's id is read only as the last word of the line, where statusgen writes it, and what the
// line is about only at its start: `PROBLEM: <path> (<why>): … [<rule>]`, without a path
// `PROBLEM: <why>: … [<rule>]`.
func unjudged(line string) bool {
	switch rule := line[strings.LastIndexByte(line, ' ')+1:]; {
	case strings.HasPrefix(line, "PROBLEM: "):
		return rule == "[empty-root]" || rule == "[unreadable]" && (!oneFileRe.MatchString(line) || lostBriefRe.MatchString(line))
	case strings.HasPrefix(line, "NOTICE: "):
		return rule == "[not-checked]" && wholeRunRe.MatchString(line)
	}
	return false
}

var (
	// oneFileRe: one file's own trouble, which leaves every brief on the board. That is a record, a
	// decision, a requirement, an intake entry, and the checks of a brief whose file is read. It does
	// not stop a landing elsewhere, and a landing that causes it is refused by the comparison.
	oneFileRe = regexp.MustCompile(`^PROBLEM: docs/(?:streams/(?:decisions|requirements|intake)/[^ ]+ \(|` +
		`(?:streams|archive)/[^/ ]+/(?:records/[^ ]+ \(|brief-[^/ ]+\.md \((?:checks|verify-hidden): ))`)

	// lostBriefRe: records whose brief is not on the board.
	lostBriefRe = regexp.MustCompile(`^PROBLEM: [^ ]+ \(records for a brief that has no file\): `)

	wholeRunRe = regexp.MustCompile(`^NOTICE: (?:listing files: |git history: |older versions of the briefs: |docs/archive \(|` +
		`docs/archive/[^/ ]+/README\.md \((?:yaml: |frontmatter is not closed))`)
)

// statusgenLintAt shells `statusgen --root <root> --lint` from a neutral working directory
// (os.TempDir(), exactly as deskpreflight's runStatusgenLint does — cmd/deskpreflight/main.go
// — so statusgen scans exactly root and never the calling process's own cwd) and returns the
// PROBLEM: lines it printed. statusgen not being on PATH is Unverifiable (could-not-check,
// never a silent pass — C-4 of the three-state instrument rule, docs/three-state-instrument-rule.md).
//
// The exit code is read before the lines:
//
//   - exit 0 → the tree linted clean; return no problems.
//   - exit 1 → the normal "problems found" outcome, not a runner failure; return the PROBLEM
//     lines. None at all is could-not-check.
//   - any other exit → statusgen could not EVALUATE this root or refused its own
//     configuration. It may have printed PROBLEM lines before that, and they are not its
//     whole answer. This is could-not-check too.
//
// A line that says that statusgen could not judge this root as a whole (unjudged) is
// could-not-check whatever the exit code.
//
// Could-not-check is Unverifiable, NOT "0 problems / clean" and not a set of lines to compare:
// folding it into a report is the exact silent-pass #1078 caught, where a landing run against
// a root that is not a full, current checkout of the target repo (the scratchpad / bare-cwd
// invocation verify-desk's own skill documents) would sail EVERY landing through. Reporting it
// Unverifiable makes cmdEvidence refuse the landing (exit 6) rather than trust an
// un-evaluable lint.
func statusgenLintAt(root string, options childOptions) ([]string, error) {
	if _, err := exec.LookPath("statusgen"); err != nil {
		return nil, deskkit.Unverifiable("statusgen is not on PATH — cannot check this landing for introduced PROBLEMs", err)
	}
	// --all: without it only the first few notices of a rule are listed, and one of the rest may count (unjudged).
	cmd := statusgenAudit(context.Background(), auditLint, root, options, "--all")
	cmd.Dir = os.TempDir()
	out, cerr := cmd.CombinedOutput()
	exit := 0
	if cerr != nil {
		ee, ok := cerr.(*exec.ExitError)
		if !ok {
			return nil, deskkit.Unverifiable("could not run statusgen --lint at "+root, cerr)
		}
		exit = ee.ExitCode()
	}
	var problems []string
	var diag, unread string // the first structural or summary line, and the first unjudged one
	for _, ln := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(ln)
		if unread == "" && unjudged(t) {
			unread = t
		}
		if strings.HasPrefix(t, "PROBLEM:") {
			problems = append(problems, t)
			continue
		}
		if diag == "" && (strings.HasPrefix(t, "statusgen:") || strings.HasPrefix(t, "LINT: ")) {
			diag = t
		}
	}
	if unread == "" && (exit == 0 || exit == 1 && len(problems) > 0) {
		return problems, nil
	}
	msg := fmt.Sprintf("statusgen --lint could not evaluate %s for the landing PROBLEM-diff (exit %d, %d PROBLEM line(s)). "+
		"The root may be an incomplete or absent checkout of the target repo, so what it says cannot be compared", root, exit, len(problems))
	if why := cmp.Or(unread, diag); why != "" {
		msg += ": " + why
	}
	return nil, deskkit.Unverifiable(msg, nil)
}
