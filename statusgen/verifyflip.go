package main

// verifyflip.go — `statusgen verifyflip`: the sanctioned implemented → verified
// README flip for a gate: model brief (#2074).
//
// THE GAP IT CLOSES. A gate: model brief whose Evidence records a passing
// verifier run still needs its stream-README row moved implemented → verified
// with a Verified stamp. Until now that row was hand-edited: a person or a
// session typed a stamp that was meant to match the recorded run, and nothing
// checked that it did. This verb DERIVES the stamp from the recorded run and
// refuses rather than guess.
//
// WHAT IT ACCEPTS — every condition below is fail-closed; a miss refuses with
// NO write:
//
//   - Brief file: resolved as `statusgen brief --check-verified` resolves it —
//     exactly one brief-<NN> file in the stream directory the key names, inside
//     the board that carries the row.
//   - Frontmatter: `gate: model`, and every `risk:` answer is `no`. A
//     `gate: human` brief is closed by the human sign-off path, never here; an
//     `irreversible: yes` (or any other `yes`) brief is never flipped by a model.
//   - Verify rows: none classed `gate:human` (a person decides that row) and
//     none of a class this binary does not know.
//   - Board row: Status `implemented`, Verified cell empty.
//   - Verdict: the LAST verdict token in Evidence (`VERIFY: <WORD>`, after the
//     usual quotation hygiene) is PASS, and it is the strict bold marker
//     (verifyVerdictBoldRe — the ratified gate regex). A later FAIL, BLOCKED or
//     PARTIAL, or a pass written in looser prose, refuses.
//   - Runner: the Date/Runner table rows recorded for THAT pass (the rows
//     between the previous verdict token and the PASS line) all carry one date
//     and one runner, the runner reads `<login> @ <sha> …`, and that login and
//     sha match what the caller expects (--runner, --sha). No Date/Runner row
//     follows the PASS. The date is a YYYY-MM-DD calendar date, not after today.
//   - Provenance: git blame traces every line the stamp is built from (the
//     PASS marker and those rows), and every content line from the PASS run's
//     first line to the end of Evidence, to a commit whose own author (the
//     commit object's header, never blame's printed identity) is the roster's
//     bound verifier or a roster human. The commit that wrote the PASS marker
//     and every commit that changed the Evidence section after it are theirs
//     too (blame cannot see a deleted later FAIL), walked
//     with every side of every merge, and a merge that dropped what another
//     parent's side added counts as a change. The working tree's Evidence is
//     HEAD's. No roster, a shallow clone, a brief not at the same path since
//     the PASS was recorded, or a failed git read is could-not-check.
//   - No unrouted HELD/could-not-check line contradicts the pass, no FAIL is
//     left unanswered, and every Verify row has a passing execution witness
//     inside the PASS run itself.
//   - Outcome record (#6734, flipoutcome.go): the brief's latest
//     verify-outcome record names the flipped revision and says verified,
//     is committed, and was added by the bound verifier or a roster human.
//     Absent, another revision, another result, uncommitted, or another
//     author refuses, naming which; an unreadable record, one whose ts is not
//     RFC 3339, one not at its own record name, or a skipped legacy line
//     naming the brief is could-not-check.
//
// WHAT IT WRITES — exactly two cells of one README row: Status → `verified`
// and Verified → `<date> <runner>`, both from the recorded run. An
// `(on-behalf-of human:<name>)` qualifier on the runner stays in the Evidence
// and is left out of the stamp: verify-gate-close.yml is the sole writer of a
// `human:` token into a Verified cell, so any other one left refuses. The Reviewed
// cell and every other byte of the file are left as they were — checked after
// the rewrite against the header's own Status and Verified columns. The README
// must be a regular file, never a link. It never touches STATUS.md.
//
// It does not commit, push or run the lint; the deskevidence `flip` verb wraps
// it with the lint before/after and the verifier-identity commit on a branch.

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

const (
	verifyflipExitOK            = 0
	verifyflipExitRefused       = 1
	verifyflipExitCouldNotCheck = 2
)

const verifyflipUsage = `statusgen verifyflip — flip one gate: model brief implemented → verified, stamp derived from its recorded strict PASS

Usage:
  statusgen verifyflip --brief <stream>/<NN> --sha <sha> --runner <login> [--root <dir>] [--dry-run]

Writes Status → verified and the Verified cell → "<date> <runner>" taken from the
Date/Runner rows of the brief's latest strict **VERIFY: PASS**. Refuses (exit 1,
no write) on: gate: human, any risk: yes (irreversible included), a Verify row
classed gate:human or of an unknown class, a latest verdict that is not PASS, a
non-strict PASS, a recorded sha or runner that differs from --sha / --runner, rows
that disagree on date, sha or runner, rows after the PASS, a date that is not
YYYY-MM-DD or is after today, a PASS line, row or other content line of the PASS
run or after it not committed by the bound verifier or a roster human, a commit
by anyone else that changed Evidence after the PASS was recorded (a merge that
dropped Evidence one side added included), uncommitted Evidence changes, a
row of the PASS run whose Result cell reads held, could-not-check, blocked or
an unknown result (prose outside the Result cell decides nothing), a witness row
of the PASS span outside a Date/Runner table keyed by row (run boundary), a
Verify row without a passing witness in the PASS run, a
latest verify-outcome record for the brief that is absent, names another
revision than --sha (its source_sha; an older record without one is read by its
sha, which is usually the Evidence landing commit, so re-run the verify), does
not say verified, is uncommitted, or was not added by the bound verifier or a
roster human, or a README that is not a regular file. Exit 2 is could-not-check
(including an ambiguous brief file, no roster, a shallow clone, a brief moved or
removed since the PASS was recorded, an unreadable verify-outcome record, one
whose ts is not RFC 3339, one not at its own record name, a skipped legacy line
naming the brief, or a deciding legacy line).

Ordering: the flip and its verified outcome record are one paired landing
(deskevidence --outcome-record <file> --flip-verified, through --plan-outcome);
no other order is sanctioned. A landed record at an ancestor of the credited
source is superseded and refuses only as "absent at the credited source"; a
record at the credited source that is not a pass refuses. The rule is written
once, in docs/witness-readers.md, "Flip and outcome record ordering".

Flags:
  --brief <stream>/<NN>   the brief key (required)
  --sha <sha>             the commit the recorded run must name (7–40 hex, required)
  --runner <login>        the runner login the recorded run must name (required)
  --plan-outcome <binding> with --dry-run and a full --sha, read a candidate outcome on stdin
                           and emit a JSON README plan for a paired verifier landing
  --root <dir>            repo root (default: the cwd)
  --dry-run               print the stamp, write nothing
`

// flipRefusal is a refusal (exit 1): the tree was read and does not license the
// flip. Any other error is could-not-check (exit 2). runner marks a refusal
// runnerCellsAgree made: the run's Runner cells all read `<login> @ <sha>` but
// do not name one runner (latestPassRunnerRefusal reads it).
// reader marks a refusal of the run reader's held layer (flipRunHeldRefusal),
// which check-verified refuses on too.
type flipRefusal struct {
	msg    string
	runner bool
	reader bool
}

func (e *flipRefusal) Error() string { return e.msg }

func refuseFlip(format string, a ...any) error {
	return &flipRefusal{msg: fmt.Sprintf("refusing: "+format, a...)}
}

// refuseRunner is refuseFlip for a Runner-agreement refusal (runnerCellsAgree).
func refuseRunner(format string, a ...any) error {
	return &flipRefusal{msg: fmt.Sprintf("refusing: "+format, a...), runner: true}
}

// verifyFlipPlan is the result of a successful plan: what would be written.
type verifyFlipPlan struct {
	Readme  string // path of the stream README
	Stamp   string // the Verified cell value
	Updated []byte // the README with the row flipped
}

var (
	// flipVerdictTokRe is a verdict token of ANY word. Wider than
	// verifyVerdictRe on purpose: BLOCKED and PARTIAL are verdicts here, so a
	// BLOCKED recorded after a PASS is the latest verdict and refuses.
	flipVerdictTokRe = regexp.MustCompile(`VERIFY:[ \t]*([A-Z][A-Z-]*)`)
	// flipRunnerRe reads `<login> @ <sha><rest>` from a Runner cell.
	flipRunnerRe = regexp.MustCompile(`^(\S+) @ ([0-9a-fA-F]{7,40})\b(.*)$`)
	flipShaRe    = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	flipDateRe   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

	// flipRewriteFn is the README rewrite (seam: the wiring test swaps in a
	// bad rewrite to prove planVerifyFlip's diff guard refuses it).
	flipRewriteFn = flipRowToVerified
	// flipToday is today's date, UTC, as YYYY-MM-DD.
	flipToday = func() string { return time.Now().UTC().Format("2006-01-02") }
)

// runVerifyflip is the `statusgen verifyflip` entry point.
func runVerifyflip(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verifyflip", flag.ContinueOnError)
	defer transitionFlags(fs)()
	fs.SetOutput(stderr)
	fs.Usage = func() {}
	briefKey := fs.String("brief", "", "")
	sha := fs.String("sha", "", "")
	runner := fs.String("runner", "", "")
	rootDir := fs.String("root", ".", "")
	dryRun := fs.Bool("dry-run", false, "")
	planOutcome := fs.String("plan-outcome", "", "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return printVerifyflip(stdout, verifyflipExitOK, "%s", verifyflipUsage)
		}
		return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "%s", verifyflipUsage)
	}
	if fs.NArg() > 0 || *briefKey == "" || *sha == "" || *runner == "" {
		return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "%s", verifyflipUsage)
	}
	if !flipShaRe.MatchString(*sha) {
		return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "statusgen verifyflip: --sha must be 7–40 hex characters, got %q\n", *sha)
	}

	var candidate *flipOutcomeCandidate
	hasCandidate := false
	fs.Visit(func(f *flag.Flag) { hasCandidate = hasCandidate || f.Name == "plan-outcome" })
	if hasCandidate {
		if !*dryRun || len(*sha) != 40 || *planOutcome == "" {
			return printVerifyflip(stderr, verifyflipExitCouldNotCheck,
				"statusgen verifyflip: --plan-outcome requires an attestation binding, --dry-run, and a full --sha\n")
		}
		const maxRecordBytes = 1 << 20
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxRecordBytes+1))
		if err != nil || len(raw) > maxRecordBytes {
			return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "statusgen verifyflip: cannot read candidate outcome record\n")
		}
		candidate = &flipOutcomeCandidate{raw: raw, binding: *planOutcome}
	}
	plan, err := planVerifyFlipWithOutcome(*rootDir, *briefKey, *sha, *runner, candidate)
	if err != nil {
		var r *flipRefusal
		if errors.As(err, &r) {
			return printVerifyflip(stderr, verifyflipExitRefused, "statusgen verifyflip: %s: %v\n", *briefKey, err)
		}
		return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "statusgen verifyflip: could-not-check — %s: %v\n", *briefKey, err)
	}
	rel, rerr := filepath.Rel(*rootDir, plan.Readme)
	if rerr != nil {
		rel = plan.Readme
	}
	if candidate != nil {
		plan.Readme = filepath.ToSlash(rel)
		if err := json.NewEncoder(stdout).Encode(plan); err != nil {
			return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "statusgen verifyflip: could-not-check — write plan: %v\n", err)
		}
		return verifyflipExitOK
	}
	if _, err := fmt.Fprintf(stdout, "brief: %s\nreadme: %s\nverified-stamp: %s\n", *briefKey, filepath.ToSlash(rel), plan.Stamp); err != nil {
		return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "statusgen verifyflip: could-not-check — write stamp: %v\n", err)
	}
	if *dryRun {
		return printVerifyflip(stdout, verifyflipExitOK, "dry-run: nothing written\n")
	}
	info, err := os.Lstat(plan.Readme)
	if err != nil {
		return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "statusgen verifyflip: could-not-check — %v\n", err)
	}
	if !info.Mode().IsRegular() {
		return printVerifyflip(stderr, verifyflipExitRefused, "statusgen verifyflip: %s: %v\n",
			*briefKey, refuseFlip("%s is not a regular file — the flip never writes through a link", plan.Readme))
	}
	if err := os.WriteFile(plan.Readme, plan.Updated, info.Mode().Perm()); err != nil {
		return printVerifyflip(stderr, verifyflipExitCouldNotCheck, "statusgen verifyflip: could-not-check — write %s: %v\n", plan.Readme, err)
	}
	return printVerifyflip(stdout, verifyflipExitOK, "flipped: implemented → verified\n")
}

func printVerifyflip(w io.Writer, code int, format string, args ...any) int {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return verifyflipExitCouldNotCheck
	}
	return code
}

// planVerifyFlip runs every check and returns what would be written. A
// *flipRefusal error refuses; any other error is could-not-check.
func planVerifyFlip(root, key, wantSHA, wantRunner string) (verifyFlipPlan, error) {
	return planVerifyFlipWithOutcome(root, key, wantSHA, wantRunner, nil)
}

type flipOutcomeCandidate struct {
	raw     []byte
	binding string
}

func planVerifyFlipWithOutcome(root, key, wantSHA, wantRunner string, candidate *flipOutcomeCandidate) (verifyFlipPlan, error) {
	stream, num, ok := splitBriefKey(key)
	if !ok || strings.Contains(stream, ":") {
		return verifyFlipPlan{}, fmt.Errorf("--brief must be <stream>/<NN>, got %q", key)
	}
	streams, _, err := loadStreams(root)
	if err != nil {
		return verifyFlipPlan{}, fmt.Errorf("cannot read the board at %s: %w", root, err)
	}
	s, row := findBriefRow(streams, stream, num)
	if s == nil || row == nil {
		return verifyFlipPlan{}, fmt.Errorf("brief %s is not on any stream board under %s", key, root)
	}
	// The brief file: resolved exactly as `statusgen brief --check-verified`
	// (the deskevidence flip's closure check) resolves it — the stream
	// DIRECTORY named by the key, exactly one brief-<NN> file in it. Zero or
	// several files, or a key naming the stream by anything but that
	// directory, is could-not-check, never a silent pick.
	info, err := resolveBriefKey(root, key)
	if err != nil {
		return verifyFlipPlan{}, err
	}
	path := filepath.Join(root, filepath.FromSlash(info.File))
	if filepath.Clean(filepath.Dir(path)) != filepath.Clean(s.Dir) {
		return verifyFlipPlan{}, fmt.Errorf("brief %s resolves to %s, outside the board at %s", key, info.File, s.Dir)
	}
	bf, okParse, perr := parseBriefFile(path)
	if perr != nil || !okParse {
		return verifyFlipPlan{}, fmt.Errorf("cannot parse brief file %s as brief-v1: %v", path, perr)
	}

	// Frontmatter: who may flip this brief at all.
	switch bf.Gate {
	case "model":
	case "human":
		return verifyFlipPlan{}, refuseFlip("gate is human — a human-gated brief is closed by the human sign-off path, never by this verb")
	default:
		return verifyFlipPlan{}, refuseFlip("gate is %q, not model", bf.Gate)
	}
	if len(bf.Risk) == 0 {
		return verifyFlipPlan{}, refuseFlip("the brief has no risk block — no risk answer, no model flip")
	}
	if strings.TrimSpace(bf.Risk["irreversible"]) != "no" {
		return verifyFlipPlan{}, refuseFlip("risk.irreversible is %q, not no — an irreversible brief is never flipped by a model", bf.Risk["irreversible"])
	}
	for k, v := range bf.Risk {
		if strings.TrimSpace(v) != "no" {
			return verifyFlipPlan{}, refuseFlip("risk.%s is %q, not no — any risk: yes brief needs a human, not this verb", k, v)
		}
	}

	// Board row.
	if row.Status != "implemented" {
		return verifyFlipPlan{}, refuseFlip("README Status is %q, not implemented", row.Status)
	}
	if normalizeMark(strings.TrimSpace(row.Verified)) != "" {
		return verifyFlipPlan{}, refuseFlip("README Verified cell already reads %q — this verb never overwrites a stamp", row.Verified)
	}

	// Verdict, the run that recorded it, and a passing witness inside that run
	// for every Verify row: the reader's decision on the brief's own sections
	// (flipreader.go), which the regression corpus pins.
	verify, _, err := briefSections(path)
	if err != nil {
		return verifyFlipPlan{}, fmt.Errorf("cannot read the brief file for %s: %w", key, err)
	}
	ev, err := flipEvidenceDecision(key, verify, bf.Evidence, path, wantSHA, wantRunner)
	if err != nil {
		return verifyFlipPlan{}, err
	}
	stamp, run, marks, runStart, findings := ev.Stamp, ev.Run, ev.Marks, ev.RunStart, ev.Findings

	// Provenance: the text says who ran it; git says who wrote it. Every line
	// the stamp is built from, every content line from the PASS run's first
	// line to the end of Evidence, and every commit that changed Evidence after
	// the PASS was recorded must be the bound verifier's or a roster human's.
	if err := flipProvenance(path, bf.Evidence, marks, runStart); err != nil {
		return verifyFlipPlan{}, err
	}

	// Outcome record (#6734): the run that wrote the PASS also wrote a
	// verify-outcome record. Its latest record must name this revision and say
	// verified; absent, another revision or another result refuses, and an
	// unreadable record is could-not-check (flipoutcome.go).
	if candidate != nil && !flipRunBinding(run, candidate.binding, findings, bf.Evidence, marks[len(marks)-1]) {
		return verifyFlipPlan{}, refuseFlip("the latest PASS must name exactly the admitted verification attestation in each native witness")
	}
	if err := flipOutcomeCheck(root, key, wantSHA, candidate); err != nil {
		return verifyFlipPlan{}, err
	}

	readme := filepath.Join(s.Dir, "README.md")
	if fi, lerr := os.Lstat(readme); lerr != nil {
		return verifyFlipPlan{}, lerr
	} else if !fi.Mode().IsRegular() {
		return verifyFlipPlan{}, refuseFlip("%s is not a regular file — the flip never writes through a link", readme)
	}
	raw, err := os.ReadFile(readme)
	if err != nil {
		return verifyFlipPlan{}, err
	}
	updated, err := flipRewriteFn(string(raw), num, stamp)
	if err == nil {
		err = flipRowDiffCheck(string(raw), updated, num)
	}
	if err != nil {
		return verifyFlipPlan{}, fmt.Errorf("%s: %w", readme, err)
	}
	return verifyFlipPlan{Readme: readme, Stamp: stamp, Updated: []byte(updated)}, nil
}

// A mixed run has one binding per native witness. Only the already admitted
// candidate supplies the expected value. Row closure and verifier provenance
// have both been checked before this function runs.
func flipRunBinding(run, binding string, findings []checkFinding, evidence string, verdictLine int) bool {
	bindings := protectedMarkersNamed(normalizedProtectedEvidence(run), "Verification-Attestation:")
	for _, marker := range bindings {
		if !marker.literal || marker.text != binding {
			return false
		}
	}
	if len(bindings) == 0 || len(bindings) > 2 {
		return false
	}
	if !strings.Contains(run, "sandbox="+sandboxContainerNetns) {
		return len(bindings) == 1
	}
	lines := strings.Split(run, "\n")
	visible := strings.Split(stripCode(run), "\n")
	var headers []int
	var displacedBinding bool
	for i, line := range lines {
		if visible[i] == "" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(visible[i]), "Verification-Attestation:") && line != binding {
			displacedBinding = true
		}
		if isWitnessHeaderLine(line) {
			headers = append(headers, i)
		}
	}
	// Count rows with the parser the row closure used.
	containerRows, hostRows := 0, 0
	for _, rows := range parseEvidenceRows(run) {
		for _, row := range rows {
			if !isWitnessRow(row.Text) {
				continue
			}
			if witnessSandboxOf(row.Text) == sandboxContainerNetns {
				containerRows++
			} else {
				hostRows++
			}
		}
	}
	if containerRows == 0 || hostRows == 0 {
		return len(bindings) == 1
	}
	if displacedBinding || len(bindings) != 2 || len(headers) != 2 || containerRows+hostRows != len(findings) {
		return false
	}
	checks := bracketChecks(run)
	if len(checks) != 1 || checks[0].verdict != "match" || len(containerRowsOutsideSpans(run, checks)) != 0 {
		return false
	}
	check := checks[0]
	owed := make(map[string]bool, len(findings))
	for _, f := range findings {
		owed[f.ID] = true
	}
	// flipLatestPass strips comments. Check the native spans against their
	// original file lines so removing a comment cannot repair an altered digest
	// or turn a commented host marker into native output.
	literal := func(first, last int) bool { return true }
	if strings.Contains(evidence, "<!--") {
		spans, ok := flipStrippedSpans(evidence)
		from := verdictLine - len(lines)
		if !ok || from < 0 || verdictLine > len(spans) {
			return false
		}
		raw := strings.Split(evidence, "\n")
		literal = func(first, last int) bool {
			return strings.Join(lines[first:last], "\n") == strings.Join(raw[spans[from+first][0]:spans[from+last-1][1]+1], "\n")
		}
	}
	for _, header := range headers {
		container := header+1 == check.header
		i, ok := flipNativeRowEnd(lines, header, container, owed)
		if !ok {
			return false
		}
		if container {
			if !literal(header, check.bracket) || !flipContainerBinding(lines, header, i, check.bracket-1, binding) {
				return false
			}
			continue
		}
		if flipNpmLines(lines, i) {
			i += 2
		}
		if i >= len(lines) || lines[i] != binding || !literal(header, i+1) {
			return false
		}
	}
	return len(owed) == 0
}

// flipNpmLines reports whether lines[i:] opens with a host-lane witness's npm
// pair (#7572, #9193): an Npm-Cache line, then an Npm-Staging line, each with a
// well-formed digest. The staging line is never accepted without the cache
// line above it.
func flipNpmLines(lines []string, i int) bool {
	digestLine := func(j int, prefix string) bool {
		return j < len(lines) && strings.HasPrefix(lines[j], prefix) && sha256DigestRe.MatchString(strings.TrimPrefix(lines[j], prefix))
	}
	return digestLine(i, npmCachePrefix) && digestLine(i+1, npmStagingPrefix)
}

// Consume each already-audited row exactly once across the two native tables.
// The returned position starts that table's own metadata.
func flipNativeRowEnd(lines []string, header int, container bool, owed map[string]bool) (int, bool) {
	i := header + 2
	if i >= len(lines) || !isWitnessRow(lines[i]) {
		return 0, false
	}
	tableHeader := lines[header] + "\n" + lines[header+1]
	if tableHeader != witnessHeader && tableHeader != witnessHeaderFailFirst {
		return 0, false
	}
	for ; i < len(lines); i++ {
		cells := witnessCells(lines[i])
		if cells == nil {
			break
		}
		id, sandbox := strings.TrimSpace(cells[0]), witnessSandboxOf(lines[i])
		if !owed[id] || (sandbox == sandboxContainerNetns) != container {
			return 0, false
		}
		fields := strings.Count(cells[witnessCellResult], "sandbox=")
		if fields > 1 || fields == 1 && sandbox == "" {
			return 0, false
		}
		delete(owed, id)
	}
	return i, true
}

// The bracket's verified digest covers the optional host observation as well
// as the container writer's block. Validate the latter with the close reader.
func flipContainerBinding(lines []string, header, rowEnd, end int, binding string) bool {
	if end > rowEnd && strings.HasPrefix(lines[end-1], "Kubernetes-Observation: ") {
		if !sha256DigestRe.MatchString(strings.TrimPrefix(lines[end-1], "Kubernetes-Observation: ")) {
			return false
		}
		end--
	}
	if end <= rowEnd {
		return false
	}
	block, err := findContainerBlock(strings.Join(lines[header:end], "\n") + "\n")
	return err == nil && block.attestation == binding
}

// flipVerdictTok is one verdict token found in Evidence.
type flipVerdictTok struct {
	line   int
	word   string
	strict bool // the token opens a strict bold **VERIFY: PASS…** marker
	struck bool // inside a ~~struck~~ span: never a verdict, still the end of a run
}

// flipVerdictTokens returns every verdict token in document order, after the
// hygiene lastVerifyVerdict applies (fenced code, blockquotes, struck spans)
// plus inline code spans — a verdict in any of them is a quotation. A token in
// a struck span is returned with struck set: a retracted verdict is never the
// latest verdict, but it still closes the run recorded above it.
func flipVerdictTokens(lines []string) []flipVerdictTok {
	var toks []flipVerdictTok
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || strings.HasPrefix(trimmed, ">") {
			continue
		}
		for _, span := range strikethroughRe.FindAllString(line, -1) {
			for _, m := range flipVerdictTokRe.FindAllStringSubmatch(inlineCodeRe.ReplaceAllString(span, ""), -1) {
				toks = append(toks, flipVerdictTok{line: i, word: m[1], struck: true})
			}
		}
		line = strikethroughRe.ReplaceAllString(line, "")
		line = inlineCodeRe.ReplaceAllString(line, "")
		strictAt := map[int]bool{}
		for _, m := range verifyVerdictBoldRe.FindAllStringSubmatchIndex(line, -1) {
			if line[m[2]:m[3]] == "PASS" {
				strictAt[m[0]+2] = true // the token starts after the opening **
			}
		}
		for _, m := range flipVerdictTokRe.FindAllStringSubmatchIndex(line, -1) {
			toks = append(toks, flipVerdictTok{line: i, word: line[m[2]:m[3]], strict: strictAt[m[0]]})
		}
	}
	return toks
}

// latestVerdictIndex is the index in toks of the latest recorded verdict: the
// last one outside a struck span, or -1 when Evidence records none. It is the
// one selector flipLatestPass and latestEvidenceVerdict share, so the closure
// lint and the Evidence-landing check read the same verdict as "latest".
func latestVerdictIndex(toks []flipVerdictTok) int {
	li := -1
	for i, t := range toks {
		if !t.struck {
			li = i
		}
	}
	return li
}

// latestEvidenceVerdict returns the latest recorded verdict word in Evidence
// as flipLatestPass selects it, and the number of unstruck verdicts recorded.
// word is "" when Evidence records no verdict. An unterminated comment is an
// error: the record cannot be read as written.
func latestEvidenceVerdict(evidence string) (word string, count int, err error) {
	stripped, unterminated := stripRowComments(evidence)
	if unterminated >= 0 {
		return "", 0, refuseFlip("Evidence carries an unterminated <!-- — the record cannot be read as written")
	}
	toks := flipVerdictTokens(strings.Split(stripped, "\n"))
	for _, t := range toks {
		if !t.struck {
			count++
		}
	}
	if li := latestVerdictIndex(toks); li >= 0 {
		word = toks[li].word
	}
	return word, count, nil
}

// flipStampFromEvidence derives the Verified stamp from the latest strict PASS
// and checks the recorded run against wantSHA / wantRunner. run is that PASS's
// own lines (comments stripped): the witness check reads them and nothing else.
// marks are the line indices, in the comment-stripped Evidence, of every
// Date/Runner row the stamp is built from and of the PASS marker itself (the
// marker last): the provenance check judges those lines strictly. runStart is
// the index of the run's first line: the provenance check judges every content
// line from there to the end of Evidence, because the witness reader consumes
// the whole run and the verdict choice depends on every line after the PASS.
func flipStampFromEvidence(evidence, wantSHA, wantRunner string) (stamp, run string, marks []int, runStart int, err error) {
	p, err := flipLatestPass(evidence)
	if err != nil {
		return "", "", nil, 0, err
	}
	rec, want := strings.ToLower(p.SHA), strings.ToLower(wantSHA)
	if !strings.HasPrefix(rec, want) && !strings.HasPrefix(want, rec) {
		return "", "", nil, 0, refuseFlip("sha mismatch: the latest PASS ran at %s, expected %s", p.SHA, wantSHA)
	}
	if p.Runner != wantRunner {
		return "", "", nil, 0, refuseFlip("runner mismatch: the latest PASS was run by %q, expected %q", p.Runner, wantRunner)
	}
	return p.Stamp, p.Run, p.Marks, p.RunStart, p.StampErr
}

// flipPass is the latest strict PASS run as flipLatestPass reads it: who ran
// it at which sha, its own lines, and the line indices the provenance check
// judges. StampErr is flipStamp's verdict on the rendered stamp, kept apart so
// a reader that never writes a stamp (the reconcile fold) is not refused by a
// rule that governs only the write.
type flipPass struct {
	Stamp    string
	StampErr error
	Runner   string
	SHA      string
	// Cell is the run's agreed Runner reading, `<login> @ <sha>` plus the tail
	// runnerCellsAgree returns, principal kept (flipStamp drops it): what the
	// human close stamps (evidenceVerifierInfo), never one row's text.
	Cell     string
	Run      string // comment-removed selected text; closureRunWitnesses preserves full-record classification
	Marks    []int
	RunStart int
	// RecordLanding is read-only v2 provenance, never an execution SHA/stamp.
	RecordLanding string
	RecordRun     string // library-rendered diagnostic, not execution provenance
}

// flipLatestPass reads the latest strict PASS run out of Evidence with every
// check flipStampFromEvidence applies except the caller's expected sha and
// runner: the latest verdict of any word is the strict bold PASS, and every
// Date/Runner row of its run agrees on one date, one `<login> @ <sha>`. Every
// error is a *flipRefusal. The reconcile fold (reconcilefold.go) derives
// `verified` from it, so the board and verifyflip read one PASS the same way.
func flipLatestPass(evidence string) (flipPass, error) {
	return selectLatestPass(evidence, nil)
}

// latestCoveragePass uses the same run selector as the legacy read. Only the
// existing row owner receives canonical coverage for its read-only v2 arm.
func latestCoveragePass(evidence string, coverage Coverage) (flipPass, error) {
	return selectLatestPass(evidence, &coverage)
}

func selectLatestPass(evidence string, coverage *Coverage) (flipPass, error) {
	return selectLatestPassSeen(evidence, coverage, nil)
}

// selectLatestPassSeen is selectLatestPass; seen, when set, is handed every
// refusal a read of the run returned, in the order the reads were made, so a
// caller can ask why the selector credited no run without selecting one of
// its own (latestPassRunnerRefusal, #6767).
func selectLatestPassSeen(evidence string, coverage *Coverage, seen func(error)) (flipPass, error) {
	lines, start, end, err := latestPassSpan(evidence)
	if err != nil {
		return flipPass{}, err
	}
	return readSelectedRun(lines, start, end, coverage, seen)
}

// latestAuditRun is the run the `verifyrun --check` audit of a protected
// table reads (#9248): the latest run whatever its verdict. A latest PASS is
// read by flipLatestPass itself, strictness included, so the audit of a PASS
// run is the closure's read unchanged. Any other verdict's run is bounded and
// read exactly as a PASS run is (latestVerdictSpan, readSelectedRun): one
// date, one `<login> @ <sha>`, every witness row inside a Date/Runner table.
// Only the PASS-word and strict-marker refusals are skipped. Never use it on
// a closure or flip path: those credit a run, and only a PASS run is credited.
func latestAuditRun(evidence string) (flipPass, error) {
	word, _, err := latestEvidenceVerdict(evidence)
	if err != nil || word == "" || word == "PASS" {
		return flipLatestPass(evidence)
	}
	lines, start, end, err := latestVerdictSpan(evidence, false)
	if err == nil {
		var p flipPass
		if p, err = readSelectedRun(lines, start, end, nil, nil); err == nil {
			return p, nil
		}
	}
	return flipPass{}, auditRunRefusal(err, word)
}

// auditRunRefusal rewords a run-reader refusal, written for the PASS run, for
// the word's run. A message that already reads "latest PASS run" keeps a
// single "run" (strings.NewReplacer tries its pairs in argument order).
func auditRunRefusal(err error, word string) error {
	r := strings.NewReplacer("latest PASS run", "latest "+word+" run", "latest PASS", "latest "+word+" run")
	return fmt.Errorf("%s", r.Replace(err.Error()))
}

// readSelectedRun reads the run [start, end) a selector bounded.
func readSelectedRun(lines []string, start, end int, coverage *Coverage, seen func(error)) (flipPass, error) {
	// The run is the latest PASS run only (#4294). It is read from the verdict
	// before it; when that span does not read as one run and an entry heading
	// lies in it, the run is read again from the latest such heading, so the
	// tail of an earlier entry whose verdict sits at its top (its rows, its
	// BLOCKED bullet) is not read as this run's. The re-read must pass every
	// check on its own rows; an ambiguous heading (heldRunFrom) keeps the
	// first refusal. RunStart stays the verdict-bounded start: the provenance
	// check keeps judging every line from there, never fewer.
	var p flipPass
	if _, err := latestPassRunFrom(lines, start, end, func(from int) error {
		q, err := flipReadRun(lines, start, from, end, coverage)
		if err == nil {
			p = q
		} else if seen != nil {
			seen(err)
		}
		return err
	}); err != nil {
		return flipPass{}, err
	}
	return p, nil
}

// readCoverageRun receives only rows already bounded and read by flipReadRun.
// Canonical coverage grants read-only record provenance, never a write stamp.
func readCoverageRun(lines []string, start, from, end int, rows [][2]string, at []int, coverage Coverage) (flipPass, error) {
	if !coverage.Released {
		return flipPass{}, refuseFlip("coverage is not released for the v2 PASS")
	}
	byRecord := map[string]*evaluation.WitnessProvenance{}
	seenRows := map[string]bool{}
	for _, claim := range coverage.Claims {
		if claim.Kind != "command" {
			continue
		}
		w := claim.Witness
		if !claim.Released || w == nil || w.Brief != coverage.BriefID || w.Row == "" || seenRows[w.Row] || !isObjectID(w.Landing) || !hex64Re.MatchString(w.RecordID) || byRecord[w.RecordID] != nil {
			return flipPass{}, refuseFlip("v2 PASS has no unambiguous released record provenance")
		}
		seenRows[w.Row] = true
		byRecord[w.RecordID] = w
	}
	if len(rows) != len(byRecord) {
		return flipPass{}, refuseFlip("v2 PASS rows differ from its released record set")
	}
	date := rows[0][0]
	if !flipDateRe.MatchString(date) {
		return flipPass{}, refuseFlip("bad date: the latest PASS is dated %q, not YYYY-MM-DD", date)
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return flipPass{}, refuseFlip("bad date: the latest PASS has no calendar date")
	}
	if date > flipToday() {
		return flipPass{}, refuseFlip("bad date: the latest PASS is after today")
	}
	seen := map[string]bool{}
	runner, cr, landing := "", "", ""
	for _, row := range rows {
		cell := evaluation.ParseRunnerCell(row[1])
		w := byRecord[cell.RecordID]
		if !flipRowDated(row) || row[0] != date || cell.Schema != evaluation.WitnessSchemaV2 || cell.Malformed || w == nil || seen[cell.RecordID] || w.Runner != cell.Identity || w.Date != row[0] || w.CR != cell.CR {
			return flipPass{}, refuseFlip("v2 PASS rows do not match one released run")
		}
		if landing != "" && (landing != w.Landing || runner != w.Runner || cr != w.CR) {
			return flipPass{}, refuseFlip("v2 PASS mixes record landings, runners or change requests")
		}
		runner, cr, landing = w.Runner, w.CR, w.Landing
		seen[cell.RecordID] = true
	}
	pass := flipPass{Runner: runner, RecordLanding: landing, RecordRun: byRecord[evaluation.ParseRunnerCell(rows[0][1]).RecordID].RunDescription(), Run: strings.Join(lines[from:end], "\n"), RunStart: start,
		StampErr: refuseFlip("v2 coverage provenance supplies no Verified-cell write stamp")}
	for _, i := range at {
		pass.Marks = append(pass.Marks, from+i)
	}
	pass.Marks = append(pass.Marks, end)
	return pass, nil
}

// latestPassRunFrom is the run boundary every reader of the latest PASS run
// shares (#4294, #5229): read is tried on [start, end), the span latestPassSpan
// bounds; when it refuses and an entry heading lies in the span, it is tried
// once more from the latest such heading (heldRunFrom), so an earlier entry's
// tail is never read as this run. It returns the first line of the run read
// accepted, or read's first refusal: when the retry also refuses, when no
// heading narrows the span, or when the heading boundary is ambiguous.
func latestPassRunFrom(lines []string, start, end int, read func(from int) error) (int, error) {
	err := read(start)
	if err == nil {
		return start, nil
	}
	from, ok := heldRunFrom(lines, start, end)
	if !ok || from == start {
		return 0, err
	}
	if rerr := read(from); rerr != nil {
		return 0, err
	}
	return from, nil
}

// flipReadLooseRun reads lines [from, end) as a run whose Runner cells lack
// the `<login> @ <sha>` form, and nothing else wrong: at least one Date/Runner
// row, every row dated with one calendar date no later than today, and every
// Runner cell the same text, none of which reads `<login> @ <sha>`. It returns
// that date and Runner cell; any other shape refuses, as flipReadRun would.
func flipReadLooseRun(lines []string, from, end int) (date, runner string, err error) {
	rows, _ := flipDateRunnerRows(lines[from:end])
	if len(rows) == 0 {
		return "", "", refuseFlip("runner mismatch: no Date/Runner rows are recorded for the latest PASS")
	}
	date, runner = rows[0][0], rows[0][1]
	if !flipDateRe.MatchString(date) {
		return "", "", refuseFlip("bad date: the latest PASS is dated %q, not YYYY-MM-DD", date)
	}
	if _, perr := time.Parse("2006-01-02", date); perr != nil {
		return "", "", refuseFlip("bad date: the latest PASS is dated %q, not a calendar date", date)
	}
	if today := flipToday(); date > today {
		return "", "", refuseFlip("bad date: the latest PASS is dated %s, after today (%s UTC)", date, today)
	}
	for _, r := range rows {
		if !flipRowDated(r) {
			return "", "", refuseFlip("runner mismatch: a row of the latest PASS has no Date or Runner")
		}
		if r[0] != date {
			return "", "", refuseFlip("date mismatch: rows of the latest PASS carry %q and %q", date, r[0])
		}
		if r[1] != runner {
			return "", "", refuseFlip("runner mismatch: rows of the latest PASS read %q and %q", runner, r[1])
		}
	}
	if flipRunnerRe.MatchString(runner) {
		return "", "", refuseFlip("runner mismatch: the latest PASS run reads <login> @ <sha> but did not read as one run")
	}
	return date, runner, nil
}

// latestPassSpan is the run selection every reader of "the recorded verify
// pass" shares: flipLatestPass reads the run it bounds, and
// evidenceVerifierInfo (the sign-off card and the one-step human close stamp)
// reads the same run's first dated row, so no reader names an earlier run
// (#5229). It returns the comment-stripped Evidence lines and the span
// [start, end) of the latest strict PASS run: start is the line after the
// verdict before it (0 when none), end the PASS marker's own line. It refuses,
// as a *flipRefusal, when the latest unstruck verdict of any word is not the
// strict bold PASS, when Date/Runner rows follow that PASS, or when live
// content follows it under a protected table.
func latestPassSpan(evidence string) (lines []string, start, end int, err error) {
	return latestVerdictSpan(evidence, true)
}

// latestVerdictSpan is latestPassSpan's run boundary. passOnly keeps the
// flip's rule (the latest verdict must be the strict bold PASS); without it
// the span is the latest run whatever its verdict, for the `verifyrun
// --check` audit alone (latestAuditRun, #9248). Every other refusal applies
// in both modes.
func latestVerdictSpan(evidence string, passOnly bool) (lines []string, start, end int, err error) {
	stripped, unterminated := stripRowComments(evidence)
	if unterminated >= 0 {
		return nil, 0, 0, refuseFlip("Evidence carries an unterminated <!-- — the record cannot be read as written")
	}
	lines = strings.Split(stripped, "\n")
	toks := flipVerdictTokens(lines)
	li := latestVerdictIndex(toks)
	if li < 0 {
		return nil, 0, 0, refuseFlip("verdict mismatch: Evidence records no VERIFY verdict")
	}
	last := toks[li]
	if passOnly && last.word != "PASS" {
		return nil, 0, 0, refuseFlip("verdict mismatch: the latest recorded verdict is VERIFY: %s, not PASS", last.word)
	}
	if passOnly && !last.strict {
		return nil, 0, 0, refuseFlip("non-strict PASS: the latest verdict is not the strict **VERIFY: PASS** marker — record the canonical bold marker; the gate is not loosened")
	}
	start = 0
	for i := li - 1; i >= 0; i-- {
		if toks[i].line < last.line {
			start = toks[i].line + 1
			break
		}
	}
	// Verdict-first layouts put a run's rows BELOW its verdict; there the
	// rows above this PASS belong to the run before it. Rows after the latest
	// PASS mean the convention does not hold here: refuse, never guess.
	if after, _ := flipDateRunnerRows(lines[last.line+1:]); len(after) > 0 {
		return nil, 0, 0, refuseFlip("runner mismatch: %d Date/Runner row(s) follow the latest PASS — record each run's rows after the previous verdict and before its own", len(after))
	}
	if len(protectedMarkers(normalizedProtectedEvidence(stripped))) > 0 {
		// A newer unfinished protected record must not borrow this PASS.
		// Keep this in the shared selector so callers passing p.Run cannot
		// discard a live tail before closure, audit or coverage sees it.
		for _, line := range strings.Split(stripCode(stripped), "\n")[last.line+1:] {
			line = strings.TrimSpace(strikethroughRe.ReplaceAllString(line, ""))
			if line != "" && !strings.HasPrefix(line, ">") {
				return nil, 0, 0, refuseFlip("protected table: live content follows the latest PASS; complete the current run before closing")
			}
		}
	}
	return lines, start, last.line, nil
}

// flipReadRun reads lines [from, end) as the run the strict PASS on line end
// closes, with start the line after the verdict before it: its Date/Runner
// rows must agree on one date and one `<login> @ <sha>`.
func flipReadRun(lines []string, start, from, end int, coverage *Coverage) (flipPass, error) {
	rows, at := flipDateRunnerRows(lines[from:end])
	if len(rows) > 0 && coverage != nil && evaluation.ParseRunnerCell(rows[0][1]).Schema == evaluation.WitnessSchemaV2 {
		return readCoverageRun(lines, start, from, end, rows, at, *coverage)
	}
	if len(rows) == 0 {
		return flipPass{}, refuseFlip("runner mismatch: no Date/Runner rows are recorded for the latest PASS")
	}
	// The run reader and the witness reader read one set of witness rows
	// (#5429): a witness row whose Date and Runner this reader did not read
	// would be credited without them, so the span is not one run.
	if w := flipUnreadWitness(lines[from:end], at); w != "" {
		return flipPass{}, refuseRunner("run boundary: an execution witness row of the latest PASS span sits outside a Date/Runner table keyed by row: %q", w)
	}
	date, runner := rows[0][0], rows[0][1]
	if !flipDateRe.MatchString(date) {
		return flipPass{}, refuseFlip("bad date: the latest PASS is dated %q, not YYYY-MM-DD", date)
	}
	if _, perr := time.Parse("2006-01-02", date); perr != nil {
		return flipPass{}, refuseFlip("bad date: the latest PASS is dated %q, not a calendar date", date)
	}
	if today := flipToday(); date > today {
		return flipPass{}, refuseFlip("bad date: the latest PASS is dated %s, after today (%s UTC)", date, today)
	}
	cells := make([]string, 0, len(rows))
	for _, r := range rows {
		if !flipRowDated(r) {
			return flipPass{}, refuseFlip("runner mismatch: a row of the latest PASS has no Date or Runner")
		}
		if !flipRunnerRe.MatchString(r[1]) {
			return flipPass{}, refuseFlip("sha mismatch: runner %q does not read <login> @ <sha>", r[1])
		}
		if r[0] != date {
			return flipPass{}, refuseFlip("date mismatch: rows of the latest PASS carry %q and %q", date, r[0])
		}
		cells = append(cells, r[1])
	}
	// One run, one runner, one sha (#4299, #6767): runnerCellsAgree is the
	// one reading of the run's Runner cells that `brief --check-verified`
	// shares (latestPassRunnerRefusal).
	login, sha, tail, err := runnerCellsAgree(cells)
	if err != nil {
		return flipPass{}, err
	}
	p := flipPass{Runner: login, SHA: sha, Cell: login + " @ " + sha + tail, Run: strings.Join(lines[from:end], "\n"), RunStart: start}
	p.Stamp, p.StampErr = flipStamp(date, []string{runner, login, sha, tail})
	for _, i := range at {
		p.Marks = append(p.Marks, from+i)
	}
	p.Marks = append(p.Marks, end)
	return p, nil
}

// flipRowDated reports whether a Date/Runner row (flipDateRunnerRows) carries
// both cells: a Date that is not empty or a dash placeholder, and a Runner
// that is not empty. A run with a row that fails it is not a PASS run, for
// verifyflip's run reader and the held scan's latest-run rule alike.
func flipRowDated(r [2]string) bool {
	return r[0] != "" && normalizeMark(r[0]) != "" && r[1] != ""
}

// flipSHAAgree reports whether two Runner-cell shas name one commit: equal,
// or the shorter is at least treeSHALen (the container receipt's tree token)
// long and an exact prefix of the longer. A shorter abbreviation, a case
// change or any other difference is a different sha. The closure audit
// anchors the run's sha to the source separately (transitionWitnessTree).
func flipSHAAgree(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a == b || (len(a) >= treeSHALen && strings.HasPrefix(b, a))
}

// flipQualRe matches one trailing parenthetical qualifier of a Runner cell.
var flipQualRe = regexp.MustCompile(`^\s*\(([^()]*)\)`)

// flipStamp renders the Verified stamp from the recorded runner. A qualifier
// naming a `human:` principal (the Evidence row's `on-behalf-of human:<name>`
// annotation) stays in the Evidence and is left out of the stamp: the sole
// writer of a `human:` token in a Verified cell is verify-gate-close.yml, and
// the human-stamp lint rejects one gained on a branch. Every other qualifier is
// kept verbatim; a stamp that would still carry `human:` is refused.
func flipStamp(date string, m []string) (string, error) {
	tail, kept := m[3], ""
	for tail != "" {
		q := flipQualRe.FindStringSubmatch(tail)
		if q == nil {
			kept += tail // not a clean qualifier list: kept whole, judged below
			break
		}
		if !strings.Contains(strings.ToLower(q[1]), "human:") {
			kept += " (" + q[1] + ")"
		}
		tail = tail[len(q[0]):]
	}
	stamp := strings.TrimSpace(date + " " + m[1] + " @ " + m[2] + kept)
	if strings.Contains(strings.ToLower(stamp), "human:") {
		return "", refuseFlip("human-stamp: the derived stamp %q carries a `human:` token — the sole human: writer is verify-gate-close.yml", stamp)
	}
	return stamp, nil
}

// flipDateRunnerRows returns (date, runner) for every data row of every table
// in lines whose header names Date, Runner and a row key (flipRowKeyCols), and
// the index of each in lines. Like evidenceVerifierInfo it
// reads Date and Runner counted from the RIGHT, which survives an unescaped | in
// a command; columns the header places to the right of Runner (a fail-first
// table's Base) are skipped, not read as Runner.
func flipDateRunnerRows(lines []string) (rows [][2]string, at []int) {
	inTable := false
	trail := 0 // header columns to the RIGHT of Runner (a fail-first table's Base)
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "|") {
			inTable = false
			continue
		}
		if separatorRowRe.MatchString(strings.Trim(line, "|")) {
			continue
		}
		if i+1 < len(lines) && separatorRowRe.MatchString(strings.Trim(strings.TrimSpace(lines[i+1]), "|")) {
			hasDate, hasRunner, keyed := false, false, false
			hdr := splitRow(line)
			trail = 0
			for j, c := range hdr {
				switch name := strings.ToLower(strings.TrimSpace(c)); {
				case name == "date":
					hasDate = true
				case name == "runner":
					hasRunner = true
					trail = len(hdr) - 1 - j
				case flipRowKeyCols[name]:
					keyed = true
				}
			}
			// Only a table keyed by row credits a Verify row (flipRowKeyCols);
			// a supplemental Probe/Observation table is not the run's (#7591).
			inTable = hasDate && hasRunner && keyed
			i++
			continue
		}
		if !inTable {
			continue
		}
		cells := splitRow(line)
		if len(cells) < 2+trail {
			continue
		}
		// A row's read-set token (build-less-brittle/15) names that row's own
		// recorded inputs, so it differs row to row by design; it is not part
		// of the run's runner and sha agreement, nor of the stamp. Only a token
		// verifyrun writes, where it writes it, is removed (review S21); any
		// other token-shaped text stays and takes part in that agreement.
		rows = append(rows, [2]string{strings.TrimSpace(cells[len(cells)-2-trail]), stripLeadingReadSetToken(strings.TrimSpace(cells[len(cells)-1-trail]), writerReadsAtRe)})
		at = append(at, i)
	}
	return rows, at
}

// flipRowDiffCheck is the post-condition on the README rewrite (the rewrite
// itself is transcribe-verdict's flipRowToVerified): exactly one line changed,
// it is row num, it rebuilds byte-for-byte from its cells, and of its cells
// only two differ — the Status and Verified columns, resolved by name from the
// header row of the row's own table. Status must go implemented → verified and
// Verified must have been empty; the Reviewed cell (empty or not) and every
// other cell are never touched. A row whose header cannot be resolved refuses.
func flipRowDiffCheck(before, after, num string) error {
	bl, al := strings.Split(before, "\n"), strings.Split(after, "\n")
	if len(bl) != len(al) {
		return fmt.Errorf("the rewrite changed the README's line count")
	}
	changed := -1
	for i := range bl {
		if bl[i] != al[i] {
			if changed >= 0 {
				return fmt.Errorf("the rewrite changed more than one README line")
			}
			changed = i
		}
	}
	if changed < 0 {
		return fmt.Errorf("the rewrite changed nothing")
	}
	oc, nc := splitRow(bl[changed]), splitRow(al[changed])
	if "|"+strings.Join(oc, "|")+"|" != bl[changed] {
		return fmt.Errorf("row #%s cannot be rewritten byte-for-byte", num)
	}
	if len(oc) != len(nc) || len(oc) < 2 || strings.TrimSpace(oc[0]) != num {
		return fmt.Errorf("the rewrite touched a line that is not row #%s", num)
	}
	si, vi, err := flipHeaderCols(bl, changed, len(oc))
	if err != nil {
		return fmt.Errorf("row #%s: %w", num, err)
	}
	diff := 0
	for j := range oc {
		if oc[j] == nc[j] {
			continue
		}
		diff++
		o, n := strings.TrimSpace(oc[j]), strings.TrimSpace(nc[j])
		switch {
		case j == si && o == "implemented" && n == "verified":
		case j == vi && normalizeMark(o) == "" && normalizeMark(n) != "":
		default:
			return fmt.Errorf("the rewrite changed cell %d of row #%s (%q → %q), which is neither Status implemented → verified nor the empty Verified cell", j, num, o, n)
		}
	}
	if diff != 2 {
		return fmt.Errorf("the rewrite changed %d cells of row #%s, want exactly Status and Verified", diff, num)
	}
	return nil
}

// flipHeaderCols walks up from data row `row` to the top of its table, and
// returns the Status and Verified column indices named by the header row (the
// line above the table's |---| separator). width is the data row's cell count;
// a header of another width, a missing separator, or a missing column errs.
func flipHeaderCols(lines []string, row, width int) (si, vi int, err error) {
	top := row
	for top > 0 && strings.HasPrefix(strings.TrimSpace(lines[top-1]), "|") {
		top--
	}
	if top+1 >= row || !separatorRowRe.MatchString(strings.Trim(strings.TrimSpace(lines[top+1]), "|")) {
		return 0, 0, fmt.Errorf("no header row with a |---| separator above it — the Status and Verified columns cannot be resolved")
	}
	hdr := splitRow(lines[top])
	if len(hdr) != width {
		return 0, 0, fmt.Errorf("the header has %d cells, the row %d — the columns cannot be resolved", len(hdr), width)
	}
	si, vi = -1, -1
	for j, c := range hdr {
		switch strings.ToLower(strings.TrimSpace(c)) {
		case "status":
			si = j
		case "verified":
			vi = j
		}
	}
	if si < 0 || vi < 0 {
		return 0, 0, fmt.Errorf("the header names no Status or no Verified column")
	}
	return si, vi, nil
}

// flipProvenance is the who-wrote-it check on the latest PASS. The Runner cell
// is text, and whoever can edit the brief can type the verifier's login into
// it; who committed a line is git metadata, not text. Three layers, each
// judged by the Evidence-actor policy (evidenceactor.go) — the bound verifier
// or a roster human passes, anything else (another App, an unknown address, a
// line not yet committed) refuses. Every identity judged is the author header
// of a commit object (blameRawLines, rawCommitAuthor), never the author fields
// blame prints: blame rewrites those through repository-controlled identity
// mapping, so a line could read as an identity that never committed it.
//
//  1. The stamp's own lines. The PASS marker and every Date/Runner row the
//     stamp is built from (marks: line indices in the comment-stripped
//     Evidence) are blamed, every raw file line behind them is accounted for,
//     and every one is judged, comment-only lines included (flipJudgeBlame).
//  2. Everything the verb reads. The witness reader consumes every line of the
//     PASS run, whatever its table header says, and which PASS is "latest"
//     depends on every line after it. So every raw line from the run's first
//     line (runStart) to the end of Evidence is blamed and accounted for, and
//     every CONTENT line among them is judged (flipJudgeExtent). Blank and
//     comment-only lines are structure: the brief template's contract comment
//     sits there, owned by whoever created the file.
//  3. What blame cannot see. A deleted line leaves no blame record, so a later
//     verifier FAIL removed by another App would leave a clean blame. The
//     commit that wrote the PASS marker, and every commit since it that
//     changed the Evidence section, must be the verifier's or a roster
//     human's (flipJudgeHistory). The walk follows every parent of every merge, and a
//     merge changed nothing only when it is the trivial result — its Evidence
//     is one parent's, and every other parent's Evidence is already a merge
//     base's while the kept parent's is none of theirs (flipEvidenceChanged). A brief not at the same path since the
//     PASS was recorded is could-not-check. And the working tree's Evidence
//     must be HEAD's: an uncommitted deletion has neither a blame record nor a
//     commit.
//
// This is stricter than the Evidence-actor lint, which asks only whether ANY
// Evidence line is the verifier's: a verifier's older FAIL above an appended
// PASS satisfies that lint, never this check.
//
// Could-not-check (never a pass): no roster or no bound verifier, a shallow
// clone (blame and history cannot reach the commits behind the lines), an
// Evidence section that cannot be mapped to file lines, or git failing.
func flipProvenance(path, evidence string, marks []int, runStart int) error {
	p := evidenceActorPolicyFromRoster()
	if p.Unavailable != "" {
		return fmt.Errorf("provenance: %s", p.Unavailable)
	}
	if len(marks) == 0 {
		return fmt.Errorf("provenance: no PASS lines to blame")
	}
	dir, base := filepath.Dir(path), filepath.Base(path)
	if isShallowRepository(dir) {
		return fmt.Errorf("provenance: %s is in a shallow clone — blame cannot reach the commits behind the PASS", base)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(content, "\n")
	ev := strings.Split(evidence, "\n")
	start, end, ok := evidenceLineRange(content)
	if !ok || start-1+len(ev) > len(lines) || strings.Join(lines[start-1:start-1+len(ev)], "\n") != evidence {
		return fmt.Errorf("provenance: the Evidence section of %s cannot be mapped to file lines", base)
	}
	spans, ok := flipStrippedSpans(evidence)
	if !ok {
		return fmt.Errorf("provenance: the comment-stripped Evidence of %s cannot be mapped to file lines", base)
	}

	// Layer 1: the stamp's own lines.
	args := []string{"blame", "--line-porcelain"}
	want := 0
	for _, m := range marks {
		if m < 0 || m >= len(spans) {
			return fmt.Errorf("provenance: PASS line %d is outside the Evidence of %s", m, base)
		}
		args = append(args, "-L", fmt.Sprintf("%d,%d", start+spans[m][0], start+spans[m][1]))
		want += spans[m][1] - spans[m][0] + 1
	}
	out, err := historyGit(dir, append(args, "--", base)...).Output()
	if err != nil {
		return fmt.Errorf("provenance: git blame %s: %v", base, err)
	}
	stamp, err := blameRawLines(dir, string(out), false)
	if err != nil {
		return fmt.Errorf("provenance: %s: %v", base, err)
	}
	if err := flipJudgeBlame(p, stamp, want, base); err != nil {
		return err
	}

	// The working tree's Evidence is HEAD's: layers 2 and 3 read history, and
	// an uncommitted deletion is in neither.
	head, err := flipEvidenceAt(dir, "HEAD", base)
	if err != nil {
		return fmt.Errorf("provenance: %v", err)
	}
	if head != extractEvidence(content) {
		return refuseFlip("provenance: the Evidence section of %s differs from HEAD — an uncommitted change has no author to judge; commit it as the verifier or discard it", base)
	}

	// Layer 2: every line the verb reads, from the run's first line to the end
	// of Evidence.
	if runStart < 0 || runStart >= len(spans) {
		return fmt.Errorf("provenance: the PASS run starts outside the Evidence of %s", base)
	}
	first, last := start+spans[runStart][0], end
	out, err = historyGit(dir, "blame", "--line-porcelain",
		"-L", fmt.Sprintf("%d,%d", first, last), "--", base).Output()
	if err != nil {
		return fmt.Errorf("provenance: git blame %s: %v", base, err)
	}
	extent, err := blameRawLines(dir, string(out), false)
	if err != nil {
		return fmt.Errorf("provenance: %s: %v", base, err)
	}
	recs, err := flipJudgeExtent(p, extent, last-first+1, base)
	if err != nil {
		return err
	}

	// Layer 3: every commit since the PASS marker was written that changed
	// Evidence. The marker's raw lines sit at a known offset in the extent.
	mk := marks[len(marks)-1]
	var since []string
	for i := start + spans[mk][0]; i <= start+spans[mk][1]; i++ {
		since = append(since, recs[i-first].Commit)
	}
	return flipJudgeHistory(p, dir, base, since)
}

// flipJudgeBlame judges the blame of the PASS lines line by line, as records
// from blameRawLines (each author is its commit object's own). Coverage is
// established, never inferred: the output must hold exactly want line records
// (every raw file line behind the marker and the Date/Runner rows), each with
// an author, and every one of them must be the bound verifier or a roster
// human. It deliberately does NOT use blamePorcelainAuthors: that set is
// filtered to content-bearing lines and deduplicated, which is right for the
// Evidence-actor lint's any-line question and wrong here — a filter that drops
// a selected line would leave the remaining authors looking complete. A record
// count or an author that cannot be read is could-not-check; an author outside
// the accepted set refuses.
func flipJudgeBlame(p evidenceActorPolicy, lines []blameLine, want int, base string) error {
	if want <= 0 || len(lines) != want {
		return fmt.Errorf("provenance: blame of %s returned %d line(s) for the %d PASS line(s) asked about", base, len(lines), want)
	}
	for _, bl := range lines {
		if bl.Author.Name == "" && bl.Author.Email == "" {
			return fmt.Errorf("provenance: blame of %s named no author for a PASS line", base)
		}
		if v, why := p.classify(bl.Author.Name, bl.Author.Email); v != actorVerifier && v != actorHuman {
			return refuseFlip("provenance: a line of the latest PASS (the marker or a Date/Runner row) is not owned by the bound verifier or a roster human — %s", why)
		}
	}
	return nil
}

// flipStrippedSpans maps each line of stripRowComments(evidence) to the raw
// evidence lines it came from, as an inclusive 0-based [first, last] range: a
// comment that spans lines folds them into one stripped line, and blame must
// see every raw line behind it. ok is false when the walk does not rebuild
// stripRowComments' output exactly — then the mapping is not trusted.
func flipStrippedSpans(evidence string) (spans [][2]int, ok bool) {
	want, unterminated := stripRowComments(evidence)
	if unterminated >= 0 {
		return nil, false
	}
	var b strings.Builder
	line, first, at := 0, 0, 0
	for _, m := range append(htmlCommentClosedRe.FindAllStringIndex(evidence, -1), []int{len(evidence), len(evidence)}) {
		for _, c := range []byte(evidence[at:m[0]]) {
			b.WriteByte(c)
			if c == '\n' {
				spans = append(spans, [2]int{first, line})
				line++
				first = line
			}
		}
		line += strings.Count(evidence[m[0]:m[1]], "\n")
		at = m[1]
	}
	spans = append(spans, [2]int{first, line})
	if b.String() != want || len(spans) != strings.Count(want, "\n")+1 {
		return nil, false
	}
	return spans, true
}

// flipJudgeExtent judges the blame of every raw line from the PASS run's first
// line to the end of Evidence. Coverage is established as in flipJudgeBlame:
// exactly want records, each with an author and a commit. Every CONTENT line
// (text outside HTML comments, blameLineBearsContent, with the comment state
// carried from line to line; the extent opens outside a comment because a
// stripped line never begins inside one) must be the bound verifier's or a
// roster human's. The records are returned so the caller can read the PASS
// marker's commit.
func flipJudgeExtent(p evidenceActorPolicy, recs []blameLine, want int, base string) ([]blameLine, error) {
	if want <= 0 || len(recs) != want {
		return nil, fmt.Errorf("provenance: blame of %s returned %d line(s) for the %d line(s) of the PASS run and after", base, len(recs), want)
	}
	inComment := false
	for _, bl := range recs {
		if (bl.Author.Name == "" && bl.Author.Email == "") || bl.Commit == "" {
			return nil, fmt.Errorf("provenance: blame of %s named no author or commit for a line of the PASS run", base)
		}
		var bearing bool
		bearing, inComment = blameLineBearsContent(bl.Content, inComment)
		if !bearing {
			continue
		}
		if v, why := p.classify(bl.Author.Name, bl.Author.Email); v != actorVerifier && v != actorHuman {
			return nil, refuseFlip("provenance: a content line of the latest PASS run or after it (%q) is not owned by the bound verifier or a roster human — %s", bl.Content, why)
		}
	}
	return recs, nil
}

// flipZeroCommit is the id blame gives a line not yet committed.
var flipZeroCommit = regexp.MustCompile(`^0+$`)

// flipJudgeHistory judges the commit(s) that wrote the PASS marker and every
// commit reachable from HEAD, and not from them, that touched the brief file,
// each by its commit object's own author (rawCommitAuthor). The walk
// is --full-history: git's default simplification follows only a merge's
// TREESAME parent and prunes the other side, so a merge that kept the side
// WITHOUT a later verifier FAIL would hide both itself and the FAIL. A commit
// that changed the Evidence section (flipEvidenceChanged) must be authored by
// the bound verifier or a roster human. Blame sees only lines that are still
// there; this sees the deletion of a later verdict, or of a whole later run,
// including one done by a merge resolution.
//
// The brief must sit at the same path in every commit judged and in the
// commit(s) that wrote the marker: blame follows a rename, a path-limited walk
// does not, so a change made under an earlier name would never be walked. A
// moved or removed brief is could-not-check.
func flipJudgeHistory(p evidenceActorPolicy, dir, base string, since []string) error {
	cache := map[string]string{}
	evAt := func(rev string) (string, error) {
		if s, ok := cache[rev]; ok {
			return s, nil
		}
		s, err := flipEvidenceAt(dir, rev, base)
		if err != nil {
			return "", err
		}
		cache[rev] = s
		return s, nil
	}
	seen := map[string]bool{}
	var commits []string
	for _, c := range since {
		if c == "" || flipZeroCommit.MatchString(c) {
			return fmt.Errorf("provenance: the PASS marker of %s has no commit to walk history from", base)
		}
		ev, err := evAt(c)
		if err != nil {
			return fmt.Errorf("provenance: %v", err)
		}
		if ev == flipAbsent {
			return fmt.Errorf("provenance: %s is not at this path in commit %.12s, which wrote the PASS marker — history across a move cannot be judged", base, c)
		}
		// The commit that wrote the marker is judged too, not only the
		// commits after it: this layer then reaches the marker's author
		// without going through blame at all.
		if !seen[c] {
			seen[c] = true
			commits = append(commits, c)
		}
		hashes, err := flipHistoryWalk(dir, base, c)
		if err != nil {
			return fmt.Errorf("provenance: git rev-list %s..HEAD %s: %v", c, base, err)
		}
		for _, h := range hashes {
			if !seen[h] {
				seen[h] = true
				commits = append(commits, h)
			}
		}
	}
	for _, h := range commits {
		out, err := historyGit(dir, "log", "-1", "--format=%P", h).Output()
		if err != nil {
			return fmt.Errorf("provenance: git log %s: %v", h, err)
		}
		author, err := rawCommitAuthor(dir, h)
		if err != nil {
			return fmt.Errorf("provenance: %s: %v", base, err)
		}
		ev, err := evAt(h)
		if err != nil {
			return fmt.Errorf("provenance: %v", err)
		}
		if ev == flipAbsent {
			return fmt.Errorf("provenance: %s is not at this path in commit %.12s, after the latest PASS — history across a move or removal cannot be judged", base, h)
		}
		changed, err := flipEvidenceChanged(dir, ev, strings.Fields(string(out)), evAt)
		if err != nil {
			return fmt.Errorf("provenance: %v", err)
		}
		if !changed {
			continue
		}
		if v, why := p.classify(author.Name, author.Email); v != actorVerifier && v != actorHuman {
			return refuseFlip("provenance: commit %.12s changed the Evidence section of %s, writing the latest PASS or after it, and is not the bound verifier's or a roster human's — %s", h, base, why)
		}
	}
	return nil
}

// flipEvidenceChanged reports whether a commit whose Evidence is ev, with the
// given parents, changed the Evidence section. A commit with one parent
// changed it when the two differ; a root commit always did. A merge changed
// nothing only when it is the trivial result: its Evidence equals some parent
// X's, and every other parent Y brought nothing X lacks — Y's Evidence equals
// X's, or Y's side made no net change by flipSideBroughtNothing. A merge that
// equals one parent but dropped what another parent's side added — a later
// verifier FAIL resolved away — changed Evidence, and its author is judged
// like any other.
func flipEvidenceChanged(dir, ev string, parents []string, evAt func(string) (string, error)) (bool, error) {
	pev := make([]string, len(parents))
	for i, par := range parents {
		s, err := evAt(par)
		if err != nil {
			return false, err
		}
		pev[i] = s
	}
	for x := range parents {
		if pev[x] != ev {
			continue
		}
		trivial := true
		for y := range parents {
			if y == x || pev[y] == ev {
				continue
			}
			bases, err := flipMergeBases(dir, parents[x], parents[y])
			if err != nil {
				return false, err
			}
			nothing, err := flipSideBroughtNothing(pev[x], pev[y], bases, evAt)
			if err != nil {
				return false, err
			}
			if !nothing {
				trivial = false
				break
			}
		}
		if trivial {
			return false, nil
		}
	}
	return true, nil
}

// flipSideBroughtNothing reports whether a merge parent Y, with Evidence yev,
// made no net change that the kept parent X, with Evidence xev, lacks, judged
// against every merge base of X and Y. It holds when yev equals the Evidence
// at SOME merge base, and xev equals the Evidence at NONE of them. No merge
// base (unrelated histories) never holds.
//
// The two base tests are independent, so the answer is that rule for every
// input and asks nothing of the caller. When xev == yev, a base that matches
// yev also matches xev, so the rule cannot hold and the answer is false: the
// pair does not make the merge trivial. False is the fail-closed answer for
// equal Evidence, which the rule was not written for. flipEvidenceChanged
// skips a parent whose Evidence equals the merge's before it asks, so today
// it never passes equal Evidence.
//
// Why SOME base suffices for Y (#4466): a merge base is an ancestor of X, so
// when Y's Evidence is a base's, every byte Y carries — a later FAIL included
// — was already in X's own history. X lacking it means a commit on X's side
// after that base removed it, and that commit is walked and judged on its own
// (a merge on X's side by this same rule). The merge that keeps X then removes
// nothing X's history had not already removed. The match is on the whole
// section, so a base from before Y's verdict cannot stand in for Y. Requiring
// EVERY base to match judged a criss-cross merge whose branch side is
// unchanged since the newer base but differs from the older one.
//
// Why NO base may hold X's Evidence: when some base b' does, X's side made no
// net change since b' while Y's side did, so a merge taken from b' would keep
// Y's Evidence. The two sides then resolved one disagreement in opposite
// directions, and the merge picked a side — that is judged.
func flipSideBroughtNothing(xev, yev string, bases []string, evAt func(string) (string, error)) (bool, error) {
	some, xAt := false, false
	for _, b := range bases {
		bev, err := evAt(b)
		if err != nil {
			return false, err
		}
		if bev == yev {
			some = true
		}
		if bev == xev {
			xAt = true
		}
	}
	return some && !xAt, nil
}

// flipMergeBases lists every merge base of a and b. Unrelated histories have
// none (git exits 1 with no output); any other failure is an error.
//
// It runs `git merge-base` itself, so it is on TestMergeBaseChokePoint's
// allow-list: both operands are full commit object ids (the %P parents of a
// commit rev-list yielded), never a ref handed over by name. That is enforced
// here, not assumed: anything but an object id is refused before git runs,
// and --end-of-options stops either operand reading as an option. The call is
// spelled out (not through historyGit) so the choke-point guard sees it; it
// carries historyGit's isolation all the same.
func flipMergeBases(dir, a, b string) ([]string, error) {
	if !isObjectID(a) || !isObjectID(b) {
		return nil, fmt.Errorf("git merge-base: operands must be commit object ids, got %q and %q", a, b)
	}
	return memoMergeBases(dir, a, b, func() ([]string, error) {
		out, err := historyGitEnv(exec.Command("git", "--no-replace-objects", "-c", "diff.algorithm=myers",
			"-C", dir, "merge-base", "--all", "--end-of-options", a, b)).Output()
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) && ee.ExitCode() == 1 && len(strings.TrimSpace(string(out))) == 0 {
				return nil, nil
			}
			return nil, fmt.Errorf("git merge-base %s %s: %v", a, b, err)
		}
		return strings.Fields(string(out)), nil
	})
}

// flipAbsent is what flipEvidenceAt returns for a revision where the file does
// not exist: no Evidence text can equal it.
const flipAbsent = "\x00absent"

// flipEvidenceAt returns the Evidence section of base (a file in dir) at rev.
// A revision where the file does not exist yields a sentinel no Evidence text
// can equal; any other git failure is an error.
func flipEvidenceAt(dir, rev, base string) (string, error) {
	if !memoBlobKnown(dir, rev, base) && historyGit(dir, "cat-file", "-e", rev+":./"+base).Run() != nil {
		_, err, supported := commitReadOutput(gitCoreForCommits(dir, rev), rev)
		if !supported {
			err = historyGit(dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}").Run()
		}
		if err != nil {
			return "", fmt.Errorf("git cannot resolve %s in %s", rev, dir)
		}
		return flipAbsent, nil
	}
	out, err := memoBlobAt(dir, rev, base, func() ([]byte, error) {
		return historyGit(dir, "show", rev+":./"+base).Output()
	})
	if err != nil {
		return "", fmt.Errorf("git show %s:%s: %v", rev, base, err)
	}
	return extractEvidence(strings.ReplaceAll(string(out), "\r\n", "\n")), nil
}

// flipHistoryWalk retains Git's full-history path selection. The selected
// in-process PathHistory iterator exposes all reachable commits, not this
// exclusion and merge-simplification query; its native oracle is qualified by
// TestFlipHistoryParity, including a merge that drops the path.
func flipHistoryWalk(dir, base, since string) ([]string, error) {
	out, err := historyGit(dir, "rev-list", "--full-history", since+"..HEAD", "--", base).Output()
	return strings.Fields(string(out)), err
}
