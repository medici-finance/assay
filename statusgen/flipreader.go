package main

import (
	"regexp"
	"sort"
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

// The one reader of a Verify run for the verified flip (statusgen/49).
//
// verifyflip, the reconcile fold and `brief --check-verified` used to decide by
// scanning the whole Evidence entry as text, and each new wording that scan
// misread was patched one rule at a time. This reader decides with three
// independent layers instead, each reading the credited run as data:
//
//  1. Run boundary. The credited run is the span latestPassSpan and
//     latestPassRunFrom select: from the verdict before the latest strict
//     PASS, or from the latest entry heading when that reads as one run.
//     Nothing outside it is read: no earlier run, no prose between runs, no
//     superseded HELD line. Inside it, Date/Runner rows are read only from
//     tables keyed by a row column (flipRowKeyCols), and every execution
//     witness row the span holds must be one of them (flipUnreadWitness), so
//     the run reader and the witness reader agree on which tables are witness
//     tables (#5429).
//  2. Row result from the Result cell. A row's hold state is its Result cell's
//     leading token, read as data (flipRunHeld). Notes, Observed, Output and
//     prose never decide a row. A token outside flipResultTokens refuses as
//     could-not-check, never as PASS.
//  3. One Runner grammar. The descriptive qualifiers a Runner cell may carry
//     are the closed table runnerDescForms below, which the writers render
//     from (runnerVerifierQual) and runnerDescQualRe is built from, so the
//     reader admits exactly the forms a writer emits. The agreement rule
//     itself (runnerCellsAgree) is unchanged.
//
// The flip and its verified outcome record follow the one ordering rule in
// docs/witness-readers.md ("Flip and outcome record ordering").

// runnerDescForm is one descriptive Runner qualifier form: a reading of who ran
// a row that names no identity, so it may differ from row to row.
type runnerDescForm struct {
	name    string // the form as documented
	pattern string // its regexp body, anchored by runnerDescQualRe
}

// runnerModelSlug is the model-name token every descriptive form shares.
const runnerModelSlug = `[a-z0-9][a-z0-9.-]*`

// runnerDescForms is the closed table of descriptive qualifiers (Human decision
// D1). Adding a form here is the only way to widen the grammar, and
// TestRunnerGrammarWriters pins that every form renders and parses.
var runnerDescForms = []runnerDescForm{
	{name: "model verifier", pattern: `model verifier`},
	{name: "model verifier <model>", pattern: `model verifier ` + runnerModelSlug},
	{name: "<model> verifier", pattern: runnerModelSlug + ` verifier`},
	{name: "<model>, <tier> tier", pattern: runnerModelSlug + `, (?:` + strings.Join(runnerExecTiers(), "|") + `) tier`},
}

// runnerExecTiers is the tier vocabulary of the `<model>, <tier> tier` form:
// the brief `exec-tier:` values (validExecTier), sorted.
func runnerExecTiers() []string {
	out := make([]string, 0, len(validExecTier))
	for t := range validExecTier {
		out = append(out, regexp.QuoteMeta(t))
	}
	sort.Strings(out)
	return out
}

// runnerDescPattern is the alternation runnerDescQualRe anchors.
func runnerDescPattern() string {
	parts := make([]string, len(runnerDescForms))
	for i, f := range runnerDescForms {
		parts[i] = f.pattern
	}
	return `^(?:` + strings.Join(parts, "|") + `)$`
}

// runnerVerifierQual renders the `<model>, <tier> tier` qualifier a verifier
// stamps on its Runner cells. It returns "" for a tier outside the vocabulary,
// so no writer can emit a form the reader would not admit.
func runnerVerifierQual(model, tier string) string {
	q := model + ", " + tier + " tier"
	if !validExecTier[tier] || !runnerDescQualRe.MatchString(q) {
		return ""
	}
	return q
}

// flipRowKeyCols are the header cells that key a table's rows to Verify rows,
// as parseEvidenceRows reads them. A Date/Runner table without one credits no
// row by key (a supplemental Probe/Observation table), so the run reader does
// not read its Runner cells; an execution witness row in such a table still
// refuses through flipUnreadWitness.
var flipRowKeyCols = map[string]bool{"#": true, "item": true, "row": true}

// flipUnreadWitness returns the first execution witness row (isWitnessRow) in
// lines that is not at one of the indices at (the rows flipDateRunnerRows
// read), or "". Such a row would be credited by the witness reader while its
// Date and Runner were never read, so the run refuses (#5429).
func flipUnreadWitness(lines []string, at []int) string {
	read := make(map[int]bool, len(at))
	for _, i := range at {
		read[i] = true
	}
	for i, l := range lines {
		if !read[i] && strings.HasPrefix(strings.TrimSpace(l), "|") && isWitnessRow(l) {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

// flipResultTokens classifies a Result cell's leading token: true is a hold
// (the row is not decided), false is a decided row whose coverage the witness
// check owns. A token absent from the map is not known and refuses as
// could-not-check. The row-result words come from the protocol's owner,
// statusgen/evaluation.
var flipResultTokens = map[string]bool{
	evaluation.RowPass:        false,
	evaluation.RowFail:        false,
	evaluation.RowCouldNotRun: false,
	evaluation.RowDeferred:    false,
	"skip":                    false,
	// The protected writer's author-added row: decided, and credited only by
	// the protected closure (closureSatisfied), never by this layer.
	stateAuthorAdded:  false,
	"held":            true,
	"could-not-check": true,
	"blocked":         true,
}

// flipResultTokenRe lifts a Result cell's leading token past emphasis marks.
var flipResultTokenRe = regexp.MustCompile("^[\\s*_`]*([A-Za-z][A-Za-z-]*)")

// flipHeldRow is one row the held layer refuses: its key, its Result cell's
// token ("" when none reads) and whether the token is unknown.
type flipHeldRow struct {
	Key, Token string
	Unknown    bool
}

// flipRunHeld reads the hold state of the credited run (layer 2): every data
// row keyed to a Verify row of verify, in every table in run whose header has a
// Result column. A row keyed to no Verify row (a supplemental reading such as
// S1) earns no credit, so it decides nothing either. A row's key is read as
// the witness reader (parseEvidenceRows) reads it: from the header's row-key
// column (flipRowKeyCols) wherever it sits, normalised by
// briefdoc.NormalizeRowID; a table with no such column keys on its first
// cell, normalised the same way. A struck row is void. A
// witness row's state is witnessStateOf; any other row's Result cell is read
// by header position, counted from the right when an unescaped pipe widened
// the row. It returns the first row that holds or reads no known token.
func flipRunHeld(verify, run string) (flipHeldRow, bool) {
	ids := map[string]bool{}
	for _, r := range briefVerifyRows(verify) {
		ids[r.ID] = true
	}
	lines := strings.Split(run, "\n")
	width, result, keyCol := 0, -1, -1
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "|") {
			result = -1
			continue
		}
		if separatorRowRe.MatchString(strings.Trim(line, "|")) {
			continue
		}
		if i+1 < len(lines) && separatorRowRe.MatchString(strings.Trim(strings.TrimSpace(lines[i+1]), "|")) {
			hdr := briefdoc.SplitRowEscaped(line)
			width, result, keyCol = len(hdr), -1, -1
			for j, c := range hdr {
				name := strings.ToLower(strings.TrimSpace(c))
				switch {
				case name == "result":
					result = j
				case flipRowKeyCols[name]:
					keyCol = j
				}
			}
			i++
			continue
		}
		if result < 0 {
			continue
		}
		line = strings.TrimSpace(strikethroughRe.ReplaceAllString(line, ""))
		cells := briefdoc.SplitRowEscaped(line)
		if len(cells) == 0 || strings.Trim(strings.Join(cells, ""), " -") == "" {
			continue // a struck or empty row
		}
		key := flipRowKey(cells, keyCol)
		if !ids[key] {
			continue
		}
		var token string
		switch {
		case isWitnessRow(line):
			token = witnessStateOf(line)
			// The protected writer's supplemental row (verifyrun's protected
			// table) leads its Result cell with author-added, read as the
			// protected closure reads it (protectedclosure.go).
			if wc := witnessCells(line); token == "" && wc != nil && strings.HasPrefix(strings.TrimSpace(wc[witnessCellResult]), stateAuthorAdded) {
				token = stateAuthorAdded
			}
		case len(cells) == width:
			token = flipResultToken(cells[result])
		case len(cells) > width:
			token = flipResultToken(cells[len(cells)-(width-result)])
		}
		hold, known := flipResultTokens[token]
		if !known || hold {
			return flipHeldRow{Key: key, Token: token, Unknown: !known}, true
		}
	}
	return flipHeldRow{}, false
}

// flipRowKey is a data row's key for the held layer: the cell under the
// header's row-key column (keyCol, from flipRowKeyCols), or the first cell
// when the table has none, normalised by briefdoc.NormalizeRowID exactly as
// parseEvidenceRows normalises a witness row's key.
func flipRowKey(cells []string, keyCol int) string {
	if keyCol >= 0 && keyCol < len(cells) {
		return briefdoc.NormalizeRowID(cells[keyCol])
	}
	return briefdoc.NormalizeRowID(cells[0])
}

// flipResultToken is a Result cell's leading token, lower-cased, or "".
func flipResultToken(cell string) string {
	m := flipResultTokenRe.FindStringSubmatch(cell)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

// flipRunHeldRefusal is the held layer's refusal for the credited run, or nil.
// verifyflip and the reconcile fold reach it through flipHeldRefusal, and
// `brief --check-verified` through latestPassRunnerRefusal.
func flipRunHeldRefusal(briefID, verify, run string) error {
	h, held := flipRunHeld(verify, run)
	if !held {
		return nil
	}
	if h.Unknown {
		return refuseHeld("could-not-check: brief %s: row %q of the latest PASS run has Result %q, which is not a known result token — an unread result is never a pass", briefID, h.Key, h.Token)
	}
	return refuseHeld("held: brief %s: row %q of the latest PASS run reads %q in its Result cell — a PASS marker is not a flip signal while a row of its run is not decided", briefID, h.Key, h.Token)
}

// refuseHeld is a *flipRefusal from the reader's held layer; check-verified
// refuses on it as verifyflip does.
func refuseHeld(format string, a ...any) error {
	err := refuseFlip(format, a...).(*flipRefusal)
	err.reader = true
	return err
}

// flipReaderDecision is the reader's own decision on a brief's Verify and
// Evidence sections: the credited run (layers 1 and 3, with the caller's
// expected sha and runner), the held layer on that run, a FAIL after the PASS,
// and the row class. It reads no repository. The regression corpus
// (flipcorpus_test.go) pins it on every case.
func flipReaderDecision(key, verify, evidence, wantSHA, wantRunner string) (flipEvidence, error) {
	stamp, run, marks, runStart, err := flipStampFromEvidence(evidence, wantSHA, wantRunner)
	if err != nil {
		return flipEvidence{}, err
	}
	if err := flipHeldRefusal(key, verify, run); err != nil {
		return flipEvidence{}, err
	}
	if err := closeVerifyFailRefusal(key, "implemented", evidence); err != nil {
		return flipEvidence{}, &flipRefusal{msg: err.Error()}
	}
	// Row class: a gate: model brief can still carry a Verify row a HUMAN
	// decides. Such a row is closed by a person, so the brief is never flipped
	// here; a class this binary does not know cannot say who decides, so it
	// refuses too.
	for _, r := range briefVerifyRows(verify) {
		switch {
		case r.Class == classGateHuman:
			return flipEvidence{}, refuseFlip("gate-class: Verify row %s is classed gate:human — a human decides that row, so this verb never flips the brief", r.ID)
		case !knownRowClasses[r.Class]:
			return flipEvidence{}, refuseFlip("gate-class: Verify row %s has unknown class %q — the verb cannot tell who decides it", r.ID, r.Class)
		}
	}
	return flipEvidence{Stamp: stamp, Run: run, Marks: marks, RunStart: runStart}, nil
}

// flipEvidenceDecision is flipReaderDecision followed by the witness closure
// of the credited run: every Verify row carries a passing execution witness
// INSIDE the PASS run, the same lines the stamp comes from. A row witnessed
// only by an earlier run (at another sha, closed by another verdict) never ran
// at the stamped sha, so it does not count. path is the brief's repository
// path, which a protected table's closure reads history at. This is what
// planVerifyFlipWithOutcome runs before its board, provenance and outcome
// checks.
func flipEvidenceDecision(key, verify, evidence, path, wantSHA, wantRunner string) (flipEvidence, error) {
	ev, err := flipReaderDecision(key, verify, evidence, wantSHA, wantRunner)
	if err != nil {
		return flipEvidence{}, err
	}
	findings, refusal := closureRunWitnesses(verify, evidence, ev.Run, path)
	if refusal != "" {
		return flipEvidence{}, refuseFlip("%s", refusal)
	}
	if len(findings) == 0 {
		return flipEvidence{}, refuseFlip("the brief has no Verify rows — a PASS with nothing to attest is not a flip signal")
	}
	if checkExitCode(findings) != verifyrunExitPass {
		var bad []string
		for _, f := range findings {
			if !closureSatisfied(f) {
				bad = append(bad, "row "+f.ID+": "+f.State)
			}
		}
		return flipEvidence{}, refuseFlip("Verify row(s) lack a passing execution witness (%s)", strings.Join(bad, "; "))
	}
	ev.Findings = findings
	return ev, nil
}

// flipEvidence is what flipEvidenceDecision credits.
type flipEvidence struct {
	Stamp    string
	Run      string
	Marks    []int
	RunStart int
	Findings []checkFinding
}
