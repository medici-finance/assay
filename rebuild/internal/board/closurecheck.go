package board

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// `verifyclosure` says whether a tree stands behind a brief's verified row, `evidenceverdict` whether a run's verdict may
// be added to its Evidence. Neither runs anything or writes anything.

const (
	statePass   = "pass"
	stateFail   = "fail"
	stateNotRun = "could-not-run"
	stateAdded  = "author-added"
)

// rowState is what the record says about one Verify row.
type rowState struct{ id, state, detail string }

func (r rowState) settled() bool { return in(r.state, statePass, stateAdded) }

// states reads each acceptance row's latest witness, then lists the rows added since, which count for nothing.
func (p acceptancePlan) states(now string) (out []rowState) {
	evidence := evidenceRows(p.Evidence)
	owed := map[string]bool{}
	for _, r := range compileRows(p.Verify) {
		owed[r.ID] = true
		state, detail := lastWitness(evidence[r.ID]).stands(r)
		out = append(out, rowState{r.ID, state, detail})
	}
	for _, r := range compileRows(now) {
		if !owed[r.ID] {
			out = append(out, rowState{r.ID, stateAdded, "supplemental row; no acceptance credit (immutable original table preserved)"})
		}
	}
	return out
}

func (w *witness) stands(r VerifyRow) (state, detail string) {
	switch {
	case w == nil:
		return stateNotRun, "no execution witness in Evidence — run `statusgen verifyrun --brief <path>`"
	case w.command != oneSpaced(r.Command):
		return stateNotRun, "the witness records a different command than the Verify row now carries — the row changed after it was run, so the recorded output proves nothing about it"
	case w.verdict == statePass && !w.meetsRule(r.Expect):
		if m := citesRuleRe.FindStringSubmatch(strings.TrimSpace(r.Expect)); m != nil {
			return stateNotRun, "holds rule: the pass witness does not record the register commit, the cited rule and its check, so it is not a pass of " + m[1] + m[2]
		}
		return stateNotRun, "holds rule: the row's Expect is not exactly `holds rule <DR-id>/<rule-id>`"
	case w.verdict == statePass && r.ProseLed != "":
		return stateNotRun, proseNote(r)
	case w.verdict == statePass:
		return statePass, "witness matches the row and passed"
	case w.verdict == stateFail:
		stamped, why := w.forgeCredit(r)
		switch {
		case stamped && why == "":
			return statePass, w.cleanLint()
		case stamped:
			return stateFail, "the witness records a failure; its rule-51 stamp is not credited: " + why
		}
		return stateFail, "the witness records a failure"
	}
	return stateNotRun, "the witness records could-not-run — the row produced no verdict"
}

func proseNote(r VerifyRow) string {
	return "prose-led-command: not executed; the " + r.ProseLed + ", not a command. " + briefdoc.ProseLedRemedy(r.ProseLed)
}

// closureRows judges a brief's rows against text, the whole Evidence or one run of it.
func (v *View) closureRows(a *artifacts, text string) (rows []rowState, refusal string) {
	switch {
	case anchored(a.evidence):
		text = a.evidence
	case anchored(text):
		return nil, "protected table: selected run changes marker classification; record literal current provenance and re-run the audit"
	}
	if why := openComment(a.verify, text); why != "" {
		return nil, why
	}
	plan, why := v.acceptance(&BriefFile{Path: a.path, Verify: a.verify, Evidence: text})
	if why != "" {
		return nil, why
	}
	return plan.states(a.verify), ""
}

// structureError is a Verify or Evidence section that cannot be read as one.
type structureError struct{ detail string }

func (e structureError) Error() string {
	return "verified outcome requires well-formed Verify and Evidence sections: " + e.detail
}

// closed is whether everything a verified row rests on is there, and the rows it rests on.
func (v *View) closed(key, status, stamp string, a *artifacts) (rows []rowState, err error) {
	no := func(format string, x ...any) ([]rowState, error) {
		return nil, fmt.Errorf("verified outcome"+format, x...)
	}
	if !settled(status) {
		return no(" requires status verified or done, got %q", status)
	}
	if !datedRe.MatchString(stamp) {
		return no(" requires a dated runner in the Verified cell (YYYY-MM-DD <runner>)")
	}
	pass, runErr := v.latestPass(a.evidence)
	text := a.evidence
	if runErr == nil {
		text = pass.text
	}
	rows, refusal := v.closureRows(a, text)
	var unproven []string
	if refusal == "" {
		var plan acceptancePlan
		if plan, refusal = v.acceptance(&BriefFile{Path: a.path, Verify: a.verify, Evidence: a.evidence}); refusal == "" {
			var r report
			v.shownFailing(&r, witnessed{artifacts: a, status: status}, key, plan, compileRows(plan.Verify))
			unproven = r.P
		}
	}
	if refusal != "" {
		return nil, structureError{refusal}
	}
	if !slices.ContainsFunc(rows, func(r rowState) bool { return r.state != stateAdded }) {
		return no(" requires Verify rows with passing execution witnesses")
	}
	if !hasHumanReviewer(stamp) {
		for _, r := range compileRows(a.verify) {
			if r.Class == gateHuman {
				return no(": Verify row %s is classed gate:human but the Verified cell %q names no human:<name>", r.ID, stamp)
			}
		}
	}
	var open []string
	for _, r := range rows {
		if !r.settled() {
			open = append(open, fmt.Sprintf("row %s: %s — %s", r.id, r.state, r.detail))
		}
	}
	switch {
	case len(open) > 0:
		return no(" requires passing execution witnesses: %s", strings.Join(open, "; "))
	case len(unproven) > 0:
		return no(" requires fail-first witnesses: %s", strings.Join(unproven, "; "))
	case runErr != nil:
		return rows, v.disputedRunner(a.evidence)
	}
	return rows, undecidedRow(key, a.verify, pass.text)
}

// disputedRunner is why the rows of the latest PASS do not name one runner, when that is what is wrong with it.
func (v *View) disputedRunner(evidence string) (dispute error) {
	v.passAs(evidence, func(lines []string) (passRun, error) {
		p, err := v.readRun(lines)
		if is := (runnerDispute{}); dispute == nil && errors.As(err, &is) {
			dispute = err
		}
		return p, err
	})
	return dispute
}

// resultWords are the words a Result cell may lead with, and whether one leaves its row undecided.
var (
	resultWords = map[string]bool{statePass: false, stateFail: false, stateNotRun: false, "deferred": false, "skip": false, stateAdded: false,
		"held": true, "could-not-check": true, "blocked": true}
	resultWordRe = regexp.MustCompile("^[\\s*_`]*([A-Za-z][A-Za-z-]*)")
)

const (
	causeComment = "has comment markers left after its HTML comments are removed, so its rows cannot be counted — remove the nested or split comment"
	causeStruck  = "reads differently with its struck text removed — delete the struck text, so that only the current result is left"
	causeWidth   = "does not have the number of cells its table header has, so its Result cell cannot be placed — escape a literal pipe as \\| and give the row one cell per header column"
	causeLead    = "leads its Result cell with a word that is not the result the witness check takes from it — begin the cell with the row's one result"
	causeColumn  = "passes in the third cell, which the witness check credits, but not in its Result column — make the two agree"
)

func resultWord(cell string) string {
	if m := resultWordRe.FindStringSubmatch(cell); m != nil {
		return lower(m[1])
	}
	return ""
}

// undecidedRow refuses a passing run in which a Verify row's result is held, or cannot be read for certain.
func undecidedRow(key, verify, run string) error {
	unread := func(which, cause string) error {
		return refusing("could-not-check: brief %s: %sthe latest PASS run %s", key, which, cause)
	}
	if again, _ := stripComments(run); again != run {
		return unread("", causeComment)
	}
	known := map[string]bool{}
	for _, r := range compileRows(verify) {
		known[r.ID] = true
	}
	var err error
	tableRows(run, func(header, cells []string, ordinal int, line string) {
		if err != nil || len(cells) == 0 {
			return
		}
		result, id := lastIndex(header, "result"), lastIndex(header, "#", "item", "row")
		w := (EvidenceRow{Text: line}).witness()
		if result < 0 && w == nil {
			return
		}
		credit, state := fmt.Sprint(ordinal), w.leads()
		if id >= 0 && id < len(cells) {
			if named := briefdoc.NormalizeRowID(cells[id]); named != "" {
				credit = named
			}
		}
		left := strings.TrimSpace(briefdoc.StrikethroughRe.ReplaceAllString(line, ""))
		now := (EvidenceRow{Text: left}).witness()
		if w != nil && known[credit] && now == nil {
			err = unread(fmt.Sprintf("row %q of ", credit), causeStruck)
			return
		}
		kept := briefdoc.SplitRowEscaped(left)
		if len(kept) == 0 || strings.Trim(strings.Join(kept, ""), " -") == "" {
			return
		}
		name := briefdoc.NormalizeRowID(kept[0])
		if id >= 0 && id < len(kept) {
			name = briefdoc.NormalizeRowID(kept[id])
		}
		if !known[name] && w != nil && known[credit] {
			name = credit
		}
		if !known[name] {
			return
		}
		words, cause := []string{""}, causeStruck
		if len(kept) == len(cells) {
			words, cause = resultsOf(now, state, kept, len(header), result)
		}
		for _, word := range words {
			held, ok := resultWords[word]
			switch {
			case ok && !held:
				continue
			case word == "" && cause != "":
				err = unread(fmt.Sprintf("row %q of ", name), cause)
			case !ok:
				err = refusing("could-not-check: brief %s: row %q of the latest PASS run has Result %q, which is not a known result token — an unread result is never a pass", key, name, word)
			default:
				err = refusing("held: brief %s: row %q of the latest PASS run reads %q in its Result cell — a PASS marker is not a flip signal while a row of its run is not decided", key, name, word)
			}
			return
		}
	})
	return err
}

// leads is the result a runner's row carries, "" when it is not one or carries none.
func (w *witness) leads() string {
	switch {
	case w == nil:
		return ""
	case w.verdict == "" && strings.HasPrefix(strings.TrimSpace(w.cells[2]), stateAdded):
		return stateAdded
	}
	return w.verdict
}

// resultsOf are the words that decide a row; an empty one is a doubt, which the cause explains.
func resultsOf(w *witness, before string, cells []string, width, result int) (words []string, cause string) {
	if w != nil {
		lead := resultWord(w.cells[2])
		switch {
		case w.leads() != before:
			return []string{lead, ""}, causeStruck
		case lead != before:
			return []string{lead, ""}, causeLead
		case result < 0 || result == 2:
			return []string{lead}, ""
		case len(cells) != width:
			return []string{lead, ""}, causeWidth
		}
		column := resultWord(cells[result])
		if lead == statePass && column != statePass {
			return []string{lead, column, ""}, causeColumn
		}
		return []string{lead, column}, ""
	}
	switch {
	case result < 0:
		return []string{""}, causeStruck
	case len(cells) < width:
		return []string{""}, causeWidth
	}
	last := len(cells) - (width - result)
	for _, c := range cells[result:last] {
		if word := resultWord(c); resultWords[word] {
			return []string{word}, ""
		}
	}
	return []string{resultWord(cells[last])}, ""
}

const verifyClosureUsage = `statusgen verifyclosure — is a lint-valid ` + "`verified`" + ` closure present for one brief?

Usage:
  statusgen verifyclosure --brief <stream>/<NN> [--root <dir>]

Reads the board, brief and local Git provenance; runs no Verify commands and writes nothing. Exit 0 when the
tree accepts a ` + "`verified`" + ` closure for the brief (the Verified stamp is present AND
every Verify row carries a passing execution witness), exit 1 when it does not
(the stuck-flip shape a ` + "`verified`" + ` sidecar row must not record), exit 2 when the
brief or board could not be read (could-not-check).

Flags:
  --brief <stream>/<NN>   the brief key, e.g. desk-tools/14 (required)
  --root <dir>            repo root to read (default: the cwd)
`

const evidenceVerdictUsage = `statusgen evidenceverdict — may this run's verdict be appended to a brief's Evidence?

Usage:
  statusgen evidenceverdict --brief-path <repo-relative path> (--after <file> | --verdict <WORD>) [--before <file>] [--root <dir>]

Reads the board and the given brief text; runs nothing and writes nothing. Exit 1 when the
brief's board status is verified or done and the run's verdict (the latest recorded verdict
in --after's Evidence, or --verdict) is any verdict other than PASS or FAIL: such a run
belongs in the outcome record only. Exit 0 otherwise. Exit 2 when the board or the brief
text cannot be read, or the brief's board status cannot be resolved (no brief file at the
path, a path that is a symlink or is reached through a symlinked directory below --root, an
id that does not parse, no board row for it).

Flags:
  --brief-path <path>  the brief file, relative to --root (required)
  --after <file>       the brief file as it would land
  --verdict <WORD>     the run's verdict word, in place of --after
  --before <file>      the brief file as it stands before this landing (optional)
  --root <dir>         repo root to read (default: the cwd)
`

// quietFlags is a flag set that prints its own usage; parsed is false when the verb is over, with its exit code.
func quietFlags(name, usage string, stdout, stderr io.Writer) (fs *flag.FlagSet, parse func(args []string) (code int, parsed bool)) {
	fs = verbFlags(name, stderr)
	fs.Usage = func() {}
	return fs, func(args []string) (int, bool) {
		err := fs.Parse(args)
		switch {
		case errors.Is(err, flag.ErrHelp):
			fmt.Fprint(stdout, usage)
			return 0, false
		case err != nil:
			fmt.Fprint(stderr, usage)
			return 2, false
		}
		return 0, true
	}
}

func flagGiven(fs *flag.FlagSet, name string) (given bool) {
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == name })
	return given
}

const forgeFlagHelp = "explicitly corroborate acceptance transitions on the forge; otherwise transitions remain held"

func VerifyClosure(args []string, stdout, stderr io.Writer) int {
	fs, parse := quietFlags("verifyclosure", verifyClosureUsage, stdout, stderr)
	forge := fs.Bool("acceptance-forge", false, forgeFlagHelp)
	brief := fs.String("brief", "", "brief key <stream>/<NN> to evaluate")
	root := fs.String("root", "", "repo root to read (default: cwd)")
	if code, ok := parse(args); !ok {
		return code
	}
	key := strings.TrimSpace(*brief)
	if key == "" {
		fmt.Fprint(stderr, verifyClosureUsage)
		return 2
	}
	stop := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "statusgen verifyclosure: "+format+"\n", a...)
		return 2
	}
	at := strings.LastIndex(key, "/")
	stream, num := strings.TrimSpace(key[:max(at, 0)]), strings.TrimSpace(key[at+1:])
	if stream == "" || num == "" {
		return stop("--brief must be <stream>/<NN>, got %q", key)
	}
	if *root == "" {
		*root = "."
	}
	v := NewView(*root, LoadConfig(false), Options{Approvals: *forge})
	defer v.git.close()
	if err := v.open(false); err != nil {
		return stop("could-not-check — cannot read the board at %s: %v", *root, err)
	}
	s, row := v.boardRow(stream, num)
	if row == nil {
		return stop("could-not-check — brief %s is not on any stream board under %s (nothing records its Status)", key, *root)
	}
	a := v.artifacts(s, num)
	if a == nil {
		return stop("could-not-check — cannot read the brief file for %s under %s", key, *root)
	}
	rows, err := v.closed(key, row.Status, row.Verified, a)
	if err != nil {
		why := err.Error()
		if broken := (structureError{}); errors.As(err, &broken) {
			why = broken.detail
		}
		fmt.Fprintf(stdout, "%s: NOT accepted — %s\n", key, why)
		return 1
	}
	count := map[string]int{}
	for _, r := range rows {
		count[r.state]++
	}
	fmt.Fprintf(stdout, "%s: accepted — Status %q, Verified cell stamped, %d passing acceptance row(s), %d author-added row(s) with no acceptance credit\n",
		key, row.Status, count[statePass], count[stateAdded])
	return 0
}

// boardRow finds a brief's row in the stream of that name or directory.
func (v *View) boardRow(stream, num string) (*Stream, *Brief) {
	for _, s := range v.streams {
		if s.Name == stream || filepath.Base(s.Dir) == stream {
			if b := s.row(num); b != nil {
				return s, b
			}
		}
	}
	return nil, nil
}

func EvidenceVerdict(args []string, stdout, stderr io.Writer) int {
	fs, parse := quietFlags("evidenceverdict", evidenceVerdictUsage, stdout, stderr)
	fs.Bool("acceptance-forge", false, forgeFlagHelp)
	brief := fs.String("brief-path", "", "repo-relative brief file")
	after := fs.String("after", "", "the brief file as it would land")
	verdict := fs.String("verdict", "", "the run's verdict word")
	before := fs.String("before", "", "the brief file before this landing")
	root := fs.String("root", "", "repo root to read (default: cwd)")
	if code, ok := parse(args); !ok {
		return code
	}
	word := strings.ToUpper(strings.TrimSpace(*verdict))
	if *brief == "" || (*after == "") == (word == "") || fs.NArg() > 0 {
		fmt.Fprint(stderr, evidenceVerdictUsage)
		return 2
	}
	stop := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "statusgen evidenceverdict: could-not-check — "+format+"\n", a...)
		return 2
	}
	if *root == "" {
		*root = "."
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return stop("cannot resolve %s: %v", *root, err)
	}
	v := NewView(*root, LoadConfig(false), Options{})
	if err := v.open(false); err != nil {
		return stop("cannot read the board at %s: %v", *root, err)
	}
	key, status, err := v.boardStatus(abs, filepath.ToSlash(filepath.Clean(strings.TrimSpace(*brief))))
	if err != nil {
		return stop("%v", err)
	}
	lands := func(format string, a ...any) int {
		fmt.Fprintf(stdout, "%s: landable — %s\n", key, fmt.Sprintf(format, a...))
		return 0
	}
	if !settled(status) {
		return lands("status %q", status)
	}
	if *after != "" {
		count := 0
		if word, count, err = verdictIn(*after); err != nil {
			return stop("%s: %v", *after, err)
		}
		if word == "" {
			return lands("Evidence records no verdict")
		}
		if *before != "" {
			was, n, err := verdictIn(*before)
			if err != nil {
				return stop("%s: %v", *before, err)
			}
			if was == word && n == count {
				return lands("this landing records no new verdict")
			}
		}
	}
	if in(word, "PASS", "FAIL") {
		return lands("status %q, verdict VERIFY: %s", status, word)
	}
	fmt.Fprintf(stdout, "%s: NOT landable — status %q, this run's verdict is VERIFY: %s; a re-run of a verified or done brief whose verdict is any verdict other than PASS or FAIL is recorded in the outcome record only\n",
		key, status, word)
	return 1
}

// boardStatus is what the board says about the brief whose file is rel. A path that leads there by a link does not count.
func (v *View) boardStatus(root, rel string) (key, status string, err error) {
	no := func(format string, a ...any) (string, string, error) {
		return "", "", fmt.Errorf("%s: %s", rel, fmt.Sprintf(format, a...))
	}
	const unresolved = ", so its board status cannot be resolved"
	for _, s := range v.streams {
		for _, p := range v.briefPaths(s) {
			abs, err := filepath.Abs(p)
			if err != nil {
				return no("cannot make %s absolute"+unresolved+": %v", p, err)
			}
			if r, err := filepath.Rel(root, abs); err != nil || filepath.ToSlash(r) != rel {
				continue
			}
			fi, err := os.Lstat(abs)
			if err != nil {
				return no("cannot stat the brief file"+unresolved+": %v", err)
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				return no("the brief path is a symlink" + unresolved)
			}
			switch there, err := unlinked(root, abs); {
			case err != nil:
				return no("cannot resolve the brief path"+unresolved+": %v", err)
			case there != rel:
				return no("the brief path is reached through a symlinked directory" + unresolved)
			}
			num, ok := briefNum(p)
			if !ok {
				return no("the brief id does not parse from its file name" + unresolved)
			}
			if row := s.row(num); row != nil {
				return s.Name + "/" + num, lower(row.Status), nil
			}
			return no("stream %s has no board row for brief %s, so its status cannot be resolved", s.Name, num)
		}
	}
	return no("no brief file at this path under %s"+unresolved, root)
}

// unlinked is where a file lies under root once every link is followed.
func unlinked(root, file string) (rel string, err error) {
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return "", err
	}
	if file, err = filepath.EvalSymlinks(file); err != nil {
		return "", err
	}
	rel, err = filepath.Rel(root, file)
	return filepath.ToSlash(rel), err
}

// verdictIn is the latest verdict of a brief file's Evidence, and how many stand in it.
func verdictIn(path string) (word string, count int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	raw, _ := io.ReadAll(f)
	_, evidence := sectionsOf(string(raw))
	stripped, open := stripComments(evidence)
	if open >= 0 {
		return "", 0, refusing("%s", "Evidence carries an unterminated <!-- — the record cannot be read as written")
	}
	for _, w := range verdictWords(strings.Split(stripped, "\n")) {
		if !w.struck {
			word = w.word
			count++
		}
	}
	return word, count, nil
}
