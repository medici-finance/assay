package board

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// rule is one lint check. A nil check is one the old program has and this build does not yet.
type rule struct {
	name  string
	check func(*View) report
}

// lintOnly rules run under --lint and not when the board is written or checked.
var lintOnly = map[string]bool{"instrument-audit-dark": true, "board-ignore": true, "human-stamp": true, "decision-gate-hold": true,
	"open-issue-debt": true, "drive-region": true}

// rules are in the order the old program ran them: PROBLEM lines print in this order.
var rules = []rule{
	{"streams", streamShape},
	{"stream-cap", streamCap},
	{"stream-source", streamSource},
	{"instrument-audit-dark", darkFlags},
	{"empty-root", emptyRoot},
	{"serves-coverage", servesCoverage},
	{"gitlab-anchor-drift", gitlabAnchors},
	{"brief-files", briefFiles},
	{"witness-inputs", witnessInputs},
	{"split-flag", splitFlags},
	{"lifecycle", lifecycle},
	{"outcome-absent", outcomeAbsent},
	{"readme-tables", readmeTables},
	{"milestone-regions", milestoneRegions},
	{"ordering-gate", proseGates},
	{"eligibility-could-not-check", unresolvedEdges},
	{"consumers", consumers},
	{"placeholder-files", placeholders},
	{"same-tag-pin", sameTag},
	{"board-ignore", boardIgnored},
	{"archived-placeholders", archivedPlaceholders},
	{"stream-archive-ready", archiveReady},
	{"freshness", freshness},
	{"brief-rule-number", ruleNumbers},
	{"merged-pr-status", landedRows},
	{"board-honesty", falseTodos},
	{"sibling-merge", siblingRows},
	{"evidence-actor", evidenceActors},
	{"root-repo", func(v *View) report { _, r := v.rootRepo(); return r }},
	{"mission", missionFaults},
	{"registers", registers},
	{"requirements", requirementRegister},
	{"dangling-satisfies", danglingSatisfies},
	{"orphan-requirement", orphanRequirements},
	{"untraced-brief", untracedBriefs},
	{"opmetrics-stale", operatorLoad},
	{"design-gate", designGate},
	{"deploy-transition", deployGate},
	{"channel-conformance", channels},
	{"human-stamp", gainedStamps},
	{"decision-gate-hold", decisionHold},
	{"drive-region", drivePlans},
	{"register-base-fallback", baseFallback},
	{"attribution", attribution},
	{"principal-attribution", principals},
	{"verified-runner", runnerDisagreement},
	{"verify-section", verifySection},
	{"verify-edit-guard", verifyEdits},
	{"unterminated-comment", openComments},
	{"reverse-orphan", phantomRows},
	{"private-stream-copy", privateStreams},
	{"verify-row-class", verifyRowClasses},
	{"cluster-row", clusterRows},
	{"verify-script-diff", changedScripts},
	{"unfailable-row", unfailableRows},
	{"fail-first", failFirst},
	{"verify-portability", portability},
	{"witness", unwitnessed},
	{"scoped-closure", scopedClosure},
	{"witness-gate", contradicted},
	{"witness-absence", closedUnwitnessed},
	{"fixture-corpus", fixtureCorpora},
	{"links", links},
	{"id-dereference", deadNames},
	{"risk-files-crossread", riskCrossRead},
	{"verify-obligation", obligations},
	{"register-refs", registerLinks},
	{"quality", quality},
	{"unrun-gate", unrunGate},
	{"standing-alarm", standingAlarms},
	{"finding-control", uncontrolled},
	{"effectiveness-closure", func(v *View) report { return v.unprovenFixes(false) }},
	{"finding-control-unfired", func(v *View) report { return v.unprovenFixes(true) }},
	{"verification-debt", verificationDebt},
	{"intake", intakeQueue},
}

var placeholderRe = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*-)?issue-([0-9]+)\.md$`)

const defaultBudget = "CLAUDE.md:2850"

// tryRule runs one step and records what of it this build cannot do.
func (v *View) try(name string, step func()) {
	defer func() {
		switch p := recover().(type) {
		case nil:
		case Gap:
			v.unbuilt = append(v.unbuilt, name+": "+string(p))
		default:
			panic(p)
		}
	}()
	step()
}

func (v *View) apply(rules []rule) (all report) {
	for _, r := range rules {
		if lintOnly[r.name] && v.Mode != "lint" {
			continue
		}
		v.try(r.name, func() {
			if r.check == nil {
				gap("rule")
			}
			got := r.check(v)
			all.P = append(all.P, got.P...)
			all.N = append(all.N, got.N...)
		})
	}
	return all
}

// Run checks one repository and, by mode, writes or compares its board. It returns the exit code.
func (v *View) Run() int {
	defer v.git.close()
	stopped := func(before []string, err error) int {
		printProblems(before)
		fmt.Fprintf(os.Stderr, "statusgen: %v\nstatusgen: stopped before the checks ran\n", err)
		v.verdict(nil, len(before)+1)
		return 1
	}
	over, err := v.overBudget()
	if err != nil {
		return stopped(nil, err)
	}
	if err := v.load(); err != nil {
		return stopped(over, err)
	}
	v.standingNow = v.standing()
	if v.Scope == "" {
		v.Scope = v.deriveScope()
	}
	v.checked = v.streams
	if v.Scope != "" {
		v.checked = slices.DeleteFunc(slices.Clone(v.streams), func(s *Stream) bool { return !servesProduct(v.Scope)(s) })
	}
	archErr := v.loadArchive()
	all := v.apply(rules)
	all.P = append(over, all.P...)
	if archErr != nil {
		all.note(`could-not-check archived streams: %v — a depends:/unblocks:/affects: edge into an archived stream may report "unknown stream" until docs/archive/ reads cleanly`, archErr)
	}
	if v.hasNoGitDir() {
		all.note("%s", "git metadata unavailable: this tree has no .git directory (e.g. a `git archive` export) — checks that depend on git history run degraded or are skipped outright, so PROBLEM/NOTICE counts from this run are NOT comparable to a run against a real worktree. Use `git worktree add` to compare tree states, not `git archive`.")
	}
	if len(all.P) > 0 {
		rep := v.printNotices(all.N)
		printProblems(all.P)
		return v.failed(rep, len(all.P))
	}
	return v.board(all.N)
}

func (v *View) failed(rep *noticeReport, n int) int {
	fmt.Fprintln(os.Stderr, provenance(n))
	v.verdict(rep, n)
	return 1
}

func printProblems(ps []string) {
	for _, p := range ps {
		fmt.Fprintln(os.Stderr, "PROBLEM:", p)
	}
}

func (v *View) printNotices(notices []string) *noticeReport {
	rep := buildNotices(notices, v.standingNow)
	if v.Mode != "lint" || !v.JSON {
		rep.text(os.Stderr, v.ShowAll)
	}
	return rep
}

func (v *View) verdict(rep *noticeReport, n int) {
	switch {
	case v.Tally != nil:
		*v.Tally += n
	case len(v.unbuilt) > 0:
	case v.Mode == "lint" && v.JSON:
		rep.verdictJSON(os.Stdout, n)
	case v.Mode == "lint" && n == 0:
		fmt.Println("LINT: PASS")
	case v.Mode == "lint":
		fmt.Printf("LINT: FAIL %d problem(s)\n", n)
	case v.Mode == "check" && n == 0:
		fmt.Println("CHECK: PASS")
	case v.Mode == "check":
		fmt.Printf("CHECK: DRIFT %d\n", n)
	}
}

func provenance(n int) string {
	if base, ok := HotfixBase(Version); ok {
		return fmt.Sprintf("statusgen: the %d PROBLEM(s) above were produced by a local HOTFIX build %s over pin %s. Re-check against the sha256-pinned release named in .assay-versions (see %s) before treating this red as ground truth.", n, Version, base, "docs/distribution.md, section: The .assay-versions pin file")
	}
	if Version != devVersion {
		return fmt.Sprintf("statusgen: the %d PROBLEM(s) above were produced by statusgen %s. Confirm this tag matches the sha256-pinned release named in .assay-versions (see %s) before treating this red as ground truth — a STAMPED binary that is BEHIND the pin is itself a stale oracle (#186).", n, Version, "docs/distribution.md, section: The .assay-versions pin file")
	}
	return fmt.Sprintf(`statusgen: the %d PROBLEM(s) above were produced by an UNSTAMPED local build (version "dev") — a stale local statusgen can red a board the pinned binary passes (#186). Re-check against the sha256-pinned release named in .assay-versions (see %s) before treating this red as ground truth.`, n, "docs/distribution.md, section: The .assay-versions pin file")
}

func ParseBudget(spec string) (path string, words int, err error) {
	at := strings.LastIndex(spec, ":")
	if at < 0 {
		return "", 0, fmt.Errorf("--budget: malformed value %q — want path:maxwords", spec)
	}
	words, err = strconv.Atoi(spec[at+1:])
	if err != nil || words < 0 {
		return "", 0, fmt.Errorf("--budget: malformed maxwords in %q — want a non-negative integer", spec)
	}
	return spec[:at], words, nil
}

func (v *View) overBudget() (out []string, err error) {
	specs := v.Budget
	if v.Mode == "lint" && len(specs) == 0 && !missing(v.path("CLAUDE.md")) {
		specs = []string{defaultBudget}
	}
	for _, spec := range specs {
		rel, limit, err := ParseBudget(spec)
		if err != nil {
			return nil, err
		}
		raw, err := v.read(filepath.Join(v.root, rel))
		if err != nil {
			out = append(out, fmt.Sprintf("%s: budgeted file is missing — %s not found", rel, rel))
		} else if n := len(strings.Fields(string(raw))); n > limit {
			out = append(out, fmt.Sprintf("%s: %d words exceeds budget of %d (cap — diet before merging)", rel, n, limit))
		}
	}
	return out, nil
}

func emptyRoot(v *View) (r report) {
	if len(v.streams) > 0 {
		return r
	}
	add := r.prob
	if v.AllowEmptyRoot {
		add = r.note
	}
	add("%s: exists and is readable but resolves to 0 streams — a typo'd, renamed, or mid-restructure docs/streams is indistinguishable from a legitimately empty bootstrap root without this diagnostic; pass --allow-empty-root if this root genuinely has none authored yet", v.path("docs/streams"))
	return r
}

// baseFallback says when registers were judged without the merge base that tells old entries from new ones.
func baseFallback(v *View) (r report) {
	findings := 0
	files, _ := v.readDir(v.path("docs/streams/findings"))
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".md") {
			findings++
		}
	}
	entries := func(n int) string {
		if n == 1 {
			return "y is"
		}
		return "ies are"
	}
	why := "origin/main could not be resolved, so the grandfathered set is empty and all register entries are treated as new — legitimately-landed legacy numeric entries will fire numeric-regression PROBLEMs whose messages do not name this as the cause"
	if v.hasNoGitDir() {
		why = "this tree has no .git directory at all (e.g. a `git archive` export), so no register-ID grandfathering could be determined and the numeric-regression rule was skipped entirely rather than mis-fire against every pre-existing legacy-numeric entry"
		if findings > 0 {
			r.note("register field-gutting guard is running degraded: %s (%d finding entr%s affected). If this is CI, fetch origin/main before the lint step; if this is a git-archive export, lint a real worktree instead (`git worktree add`) for a result comparable to CI.", "this tree has no .git directory at all (e.g. a `git archive` export), so the guard could not read a landed base at all and was skipped entirely", findings, entries(findings))
		}
	} else if v.git.mergeBase(remoteMain) != "" {
		return r
	}
	n := len(v.entryFiles("intake")) + findings
	if n > 0 {
		r.note("register ID validation is running degraded: %s (%d register entr%s affected). If this is CI, fetch origin/main before the lint step; if this is a git-archive export, lint a real worktree instead (`git worktree add`) for a result comparable to CI.", why, n, entries(n))
	}
	return r
}

func missing(path string) bool {
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

func placeholders(v *View) (r report) {
	for _, s := range v.checked {
		entries, _ := v.readDir(s.Dir)
		for _, e := range entries {
			if placeholderRe.MatchString(e.Name()) {
				gap("placeholder briefs: " + s.Dir + "/" + e.Name())
			}
		}
	}
	return r
}

// archivedPlaceholders finds work moved out of sight, under done/, before it was done.
func archivedPlaceholders(v *View) (r report) {
	for _, s := range v.checked {
		dir := filepath.Join(s.Dir, "done")
		entries, _ := v.readDir(dir)
		for _, e := range entries {
			if placeholderRe.MatchString(e.Name()) {
				gap("archived placeholder briefs: " + s.Dir)
			}
			num, ok := briefNum(e.Name())
			if !ok || !isBriefPath(e.Name()) {
				continue
			}
			if row := s.row(num); row != nil && row.Status != "done" && !isWithdrawn(row.Status) {
				r.prob("%s: brief under %s/ has README-row status %q — only `status: done` (or `withdrawn`) work may be archived (no parking active work out of sight)", filepath.Join(dir, e.Name()), "done", row.Status)
			}
		}
	}
	return r.sorted()
}

func fixtureCorpora(v *View) (r report) {
	files, err := v.repoFiles()
	if err != nil {
		r.prob("fixture-corpus marker sweep: %v — could-not-check: this run cannot state which subtrees (if any) are exempted from the link and stamp scans", err)
		return r
	}
	var dirs []string
	for _, f := range files {
		if filepath.Base(f) == fixtureMarker {
			dirs = append(dirs, filepath.ToSlash(filepath.Dir(f)))
		}
	}
	slices.Sort(dirs)
	for _, d := range dirs {
		if !fixtureScope(d) {
			r.prob("fixture-corpus marker %s is out of scope and INERT — it exempts nothing. A corpus may declare itself only strictly under %s<corpus>/. A marker at the repo root, over docs/, or over %s itself would switch both scans off for every stream at once: that is not an exemption, it is a bypass. Move the marker into the corpus directory, or delete it.", filepath.ToSlash(filepath.Join(d, fixtureMarker)), streamsPrefix, "docs/streams")
			continue
		}
		n := 0
		for _, f := range files {
			if strings.HasPrefix(f, d+"/") && f != d+"/"+fixtureMarker {
				n++
			}
		}
		r.note("fixture corpus exempted: %s (%d %s) — declared by %s. The link/backticked-path check and the human:<name> stamp scan skip this subtree; every other check (leak sweep, register lints, numbering collisions, the board itself) still reads it.", d, n, plural(n, "file"), fixtureMarker)
	}
	return r
}

// CheckReadable refuses a tree whose stream records cannot be read, or that asks for a reader capability.
func CheckReadable(roots []string) (exit int, reason string) {
	for _, root := range roots {
		for _, base := range []string{"docs/streams", "docs/archive"} {
			dir := filepath.Join(root, base)
			info, err := os.Lstat(dir)
			if os.IsNotExist(err) {
				continue
			}
			if err == nil && !info.IsDir() {
				err = fmt.Errorf("requirements directory is not a regular directory: %s", dir)
			}
			if err == nil {
				err = filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error { return readableRecord(dir, path, e, err) })
			}
			if err != nil {
				return 6, asciiLine(err.Error())
			}
		}
	}
	return 0, ""
}

func readableRecord(dir, path string, e fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return err
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	done := len(parts) == 2 && parts[1] == "done"
	brief := strings.HasPrefix(e.Name(), "brief-") && strings.HasSuffix(e.Name(), ".md")
	record := len(parts) == 2 && (parts[1] == "README.md" || brief) || len(parts) == 3 && parts[1] == "done" && brief
	switch {
	case e.Type()&os.ModeSymlink != 0:
		if done || record {
			return fmt.Errorf("cannot establish requirements through symlink: %s", path)
		}
		return nil
	case e.IsDir() && (len(parts) == 1 || done):
		return nil
	case e.IsDir():
		return fs.SkipDir
	case !record || parts[1] == "README.md" && briefdoc.ReservedRegisterNames[parts[0]]:
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if parts[1] == "README.md" && briefdoc.RegisterDeclaration.Match(raw) || !hasFrontmatter(string(raw)) {
		return nil
	}
	block, _, err := briefdoc.Split(string(raw))
	if err != nil {
		return fmt.Errorf("%s: unreadable requirements frontmatter: %w", path, err)
	}
	fields, err := briefdoc.ParseMapping(block)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if _, ok := fields["reader-requirements"]; ok {
		gap("reader-requirements in " + path)
	}
	return nil
}

// asciiLine keeps a message to one bounded line of plain ASCII.
func asciiLine(raw string) string {
	const cut, limit = "... [truncated]", 2048
	var out strings.Builder
	for _, r := range raw {
		part := string(r)
		if r < 0x20 || r > 0x7e {
			part = strconv.QuoteRuneToASCII(r)
			part = part[1 : len(part)-1]
		}
		if out.Len()+len(part) > limit-len(cut) {
			return out.String() + cut
		}
		out.WriteString(part)
	}
	return out.String()
}

// Unbuilt lists what this run needed that this build does not do; a run with any has no verdict.
func (v *View) Unbuilt() []string { return v.unbuilt }

// Guard turns a gap raised outside a rule into its message.
func Guard(step func()) (missing string) {
	defer func() {
		switch p := recover().(type) {
		case nil:
		case Gap:
			missing = string(p)
		default:
			panic(p)
		}
	}()
	step()
	return ""
}
