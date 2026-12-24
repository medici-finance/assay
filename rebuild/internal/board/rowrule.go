package board

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// A row whose Expect cell is `holds rule <record>/<rule>` runs the Go test that rule names. The rule is read from the
// trunk's own history, so a branch cannot change what it is held to.

const (
	registerDir    = "docs/streams/decisions"
	versionLimit   = 2000
	laterRuleShown = 4
)

// standingRules is the register at one commit of the trunk.
type standingRules struct {
	git      *gitReader
	commit   string
	err      string
	line     []string // the trunk's first parents, newest first
	index    *ruleIndex
	later    map[string][]string // the rules that supersede one
	red      map[string]int      // problems by record file
	versions [][]pastRecord
	past     string // why the history could not be read
	walked   bool
}

type pastRecord struct {
	id    string
	rules []Rule
	bad   bool
}

// citedRule is the rule an Expect cell names. It is "" when the cell only mentions one.
func citedRule(expect string) (ref string, cites bool) {
	expect = strings.TrimSpace(expect)
	if m := citesRuleRe.FindStringSubmatch(expect); m != nil {
		return m[1] + m[2], true
	}
	return "", mentionsRule(expect, false) || mentionsRule(expect, true)
}

func openRules(root, commit string) *standingRules {
	v := NewView(root, LoadConfig(false), Options{})
	s := &standingRules{git: v.strict(), later: map[string][]string{}, red: map[string]int{}}
	fail := func(format string, a ...any) *standingRules {
		s.err = fmt.Sprintf(format, a...)
		return s
	}
	trunk := s.git.line("rev-parse", "--verify", "--quiet", "--end-of-options", remoteMain+"^{commit}")
	if !fullSHARe.MatchString(trunk) {
		return fail("the trunk ref %s does not resolve here, so no register commit can be checked", remoteMain)
	}
	if commit == "" {
		commit = trunk
	}
	if !fullSHARe.MatchString(commit) {
		return fail("the register commit is not a 40-hex commit id")
	}
	line, err := s.git.run("rev-list", "--first-parent", "--end-of-options", trunk)
	if err != nil {
		return fail("the first-parent history of %s cannot be read", remoteMain)
	}
	if s.line = strings.Fields(line); !in(commit, s.line...) {
		return fail("the register commit %s is not on the first-parent line of %s; a rule is read only from trunk history", commit, remoteMain)
	}
	s.commit = commit
	files, why := s.listing(commit)
	if why != "" {
		return fail("%s at %s", why, commit)
	}
	var all []Decision
	for _, name := range slices.Sorted(maps.Keys(files)) {
		kind, data, err := s.git.object(files[name])
		if err != nil || kind != "blob" {
			return fail("a record of the register at %s cannot be read", commit)
		}
		d, err := parseDecision(data)
		if err != nil {
			return fail("a record of the register at %s does not parse", commit)
		}
		d.file = name
		all = append(all, d)
	}
	slices.SortStableFunc(all, func(a, b Decision) int { return strings.Compare(a.ID, b.ID) })
	s.index = indexRules(all)
	for _, ref := range slices.Sorted(maps.Keys(s.index.rules)) {
		for _, old := range s.index.older(ref) {
			s.later[old] = append(s.later[old], ref)
		}
	}
	for i := range all {
		all[i].file = "\x00" + all[i].file + "\x00"
	}
	var r report
	decisionFaults(&r, all)
	for _, p := range r.P {
		f := strings.SplitN(p, "\x00", 3)
		if len(f) < 3 || f[0] != "" {
			return fail("the register at %s has a PROBLEM that names no record", commit)
		}
		s.red[f[1]]++
	}
	return s
}

func parseDecision(data []byte) (Decision, error) {
	front, _, err := briefdoc.Split(string(data))
	if err != nil {
		return Decision{}, err
	}
	return readDecision(front)
}

// listing are the register's record files at a commit, by name; none when there is no register yet.
func (s *standingRules) listing(commit string) (files map[string]string, why string) {
	c := s.git.commit(commit)
	if c == nil {
		return nil, "the register listing is not readable"
	}
	dir := s.git.at(c, registerDir)
	if dir == "" {
		return nil, ""
	}
	if kind, _, err := s.git.object(dir); err != nil || kind != "tree" {
		return nil, "the register path is not a directory"
	}
	files = map[string]string{}
	for name, e := range s.git.entries(dir) {
		if e.dir || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		if !in(e.mode, "100644", "100755") {
			return nil, "a record of the register is not a regular file"
		}
		files[name] = e.id
	}
	return files, ""
}

// tokens bind a witness to the rule as it stood.
func (s *standingRules) tokens(ref string, r Rule) string {
	t := "register=" + s.commit + " rule=" + ref
	if r.Judged != nil {
		t += " judged=prose"
	} else if r.Check != nil {
		check := strings.TrimSpace(*r.Check)
		if _, _, ok := readRuleCheck(check); !ok {
			check = "refused"
		}
		t += " check=" + check
	}
	return t + " statement=sha256:" + hexSum(strings.TrimSpace(r.Statement))[:12]
}

// admit finds the rule a row cites, or says why it may not be run.
func (s *standingRules) admit(ref string) (r foundRule, tokens, why string) {
	if s.err != "" {
		return r, "", "could-not-check: " + s.err
	}
	r, fault := s.index.resolve(ref)
	tokens = "register=" + s.commit + " rule=" + ref
	switch fault {
	case ruleMalformed:
		return r, "register=" + s.commit, "the cited reference is not of the form " + ruleRefForm + "; nothing ran"
	case ruleNoRecord:
		return r, tokens, ref + " names no record in the register at this commit; nothing ran"
	case ruleNoRule:
		return r, tokens, ref + " names a record with no rule of that id at this commit; nothing ran"
	case ruleAmbiguous:
		return r, tokens, "more than one rule answers to " + ref + " at this commit; nothing ran"
	}
	tokens = s.tokens(ref, r.Rule)
	switch c, red := s.index.cycles[ref], s.red[r.file]; {
	case c != nil:
		return r, tokens, fmt.Sprintf("could-not-check: %s is in a supersedes cycle among %d rules, so no rule in it is the later one; nothing ran", ref, c.size)
	case red > 0:
		return r, tokens, fmt.Sprintf("record %s is lint-red at this commit (%d PROBLEM(s); run `statusgen --lint`); its rules are not run; nothing ran", r.record, red)
	case len(s.later[ref]) > 0:
		now, circular := s.inForce(ref)
		if circular {
			return r, tokens, "could-not-check: " + ref + " is superseded through a supersedes cycle; nothing ran"
		}
		more := ""
		if len(now) > laterRuleShown {
			more = fmt.Sprintf(" and %d more", len(now)-laterRuleShown)
			now = now[:laterRuleShown]
		}
		return r, tokens, ref + " is superseded; cite the rule in force instead: " + strings.Join(now, ", ") + more + "; nothing ran"
	}
	if why := s.edited(r, ref); why != "" {
		return r, tokens, why + "; nothing ran"
	}
	return r, tokens, ""
}

// inForce are the last rules in the lines that supersede one.
func (s *standingRules) inForce(ref string) (now []string, circular bool) {
	seen, queue := map[string]bool{ref: true}, []string{ref}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if s.index.cycles[at] != nil {
			return nil, true
		}
		if len(s.later[at]) == 0 {
			now = append(now, at)
		}
		for _, next := range s.later[at] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	slices.Sort(now)
	return now, false
}

func (r Rule) print() string {
	check, judged := "\x00", "\x00"
	if r.Check != nil {
		check = strings.TrimSpace(*r.Check)
	}
	if r.Judged != nil {
		judged = strings.TrimSpace(*r.Judged)
	}
	return fmt.Sprintf("%q", []string{r.ID, strings.TrimSpace(r.Statement), check, judged, strings.Join(r.Supersedes, "\x00")})
}

// edited is how a rule was changed on the trunk without a new record. A rule may only be added, and stay as it was.
func (s *standingRules) edited(r foundRule, ref string) string {
	if !s.walked {
		s.walked = true
		s.past = s.walk()
	}
	if s.past != "" {
		return "could-not-check: " + s.past
	}
	seen, gap := false, false
	for _, version := range s.versions {
		var found []Rule
		holders := 0
		for _, past := range version {
			if past.bad {
				return "could-not-check: a trunk version of the register holds a record that does not parse, so the history of " + ref + " cannot be read"
			}
			if past.id != r.record {
				continue
			}
			if holders++; holders > 1 {
				return "could-not-check: a trunk version of the register holds " + r.record + " in more than one file, so the history of " + ref + " cannot be read"
			}
			for _, rule := range past.rules {
				if rule.ID == r.ID {
					found = append(found, rule)
				}
			}
			if len(found) > 1 {
				return "could-not-check: a trunk version of " + r.record + " repeats the rule id"
			}
		}
		switch {
		case len(found) == 0 && !seen:
			return ref + " has been removed from its record on " + remoteMain + " since the register commit"
		case len(found) == 0:
			gap = true
		case gap:
			return ref + " was removed from its record and put back on " + remoteMain
		case found[0].print() != r.print():
			return ref + " has been edited in place on " + remoteMain + " since it landed (registers-v1 §3.1); a changed rule arrives in a new record that supersedes it"
		default:
			seen = true
		}
	}
	if !seen {
		return "could-not-check: " + ref + " was not found in the register's trunk history"
	}
	return ""
}

// walk reads every version the register had on the trunk, newest first.
func (s *standingRules) walk() string {
	if s.git.line("rev-parse", "--is-shallow-repository") != "false" {
		return "the repository's history is shallow or unreadable, so the register cannot be checked for an in-place edit"
	}
	read, listed, last := map[string]pastRecord{}, map[string]bool{}, "-"
	for _, commit := range s.line {
		c := s.git.commit(commit)
		if c == nil {
			return "the register's trunk versions cannot be read"
		}
		dir := s.git.at(c, registerDir)
		if dir == last {
			continue
		}
		last = dir
		if !listed[dir] && dir != "" {
			if len(listed) >= versionLimit {
				return "the register has more trunk versions than verifyrun reads"
			}
			listed[dir] = true
		}
		files, why := s.listing(commit)
		if why != "" {
			return "at a trunk version, " + why
		}
		var version []pastRecord
		for _, name := range slices.Sorted(maps.Keys(files)) {
			id := files[name]
			past, known := read[id]
			if !known {
				kind, data, err := s.git.object(id)
				d, unread := parseDecision(data)
				past = pastRecord{d.ID, d.Rules.items, err != nil || kind != "blob" || unread != nil}
				read[id] = past
			}
			version = append(version, past)
		}
		s.versions = append(s.versions, version)
	}
	return ""
}

// runRule runs the check of the rule a row cites, and fills in the record of it.
func (p *rowRunner) runRule(root string, r VerifyRow, w *rowRecord) {
	w.state, w.exit = stateNotRun, -1
	ref, _ := citedRule(r.Expect)
	if ref == "" {
		w.note = "holds rule: the Expect cell is not exactly `holds rule " + ruleRefForm + "`; nothing ran"
		return
	}
	if strings.TrimSpace(r.Command) != ref {
		w.note = "holds rule: the Command cell must be the cited reference itself, as one code span; verifyrun runs the rule's check, never the cell; nothing ran"
		return
	}
	rule, tokens, why := p.rules.admit(ref)
	w.rule = tokens
	if why != "" {
		w.note = "holds rule: " + why
		return
	}
	if rule.Judged != nil {
		w.note = "holds rule: judged: prose — this rule needs the verifier's judgement against its statement; verifyrun ran nothing and records no verdict"
		return
	}
	check := ""
	if rule.Check != nil {
		check = strings.TrimSpace(*rule.Check)
	}
	pkg, test, ok := readRuleCheck(check)
	if !ok {
		w.note = "holds rule: the rule's check: is not a Go test of the form <pkg/path>:<TestName>, the one form verifyrun runs; nothing ran"
		return
	}
	res := p.runGoTest(root, r.Class, pkg, test, w)
	w.exit, w.output = res.exit, outputSum(res.output)
	if w.note = res.why; !res.unrun {
		w.state, w.note = testVerdict(res, test)
	}
}

func (p *rowRunner) runGoTest(root, class, pkg, test string, w *rowRecord) (res rowResult) {
	var wrapper []string
	switch {
	case p.interrupted() != "":
		return unrun("%s before this row started — it was not run", p.interrupted())
	case p.refused != "":
		w.sandbox = p.sandbox
		return unrun("%s", p.refused)
	case p.sandbox == sandboxNetns:
		w.sandbox = p.sandbox
	case class == classCI:
		var why string
		if wrapper, why = offlineWrapper(); why != "" {
			return unrun("check:ci hermetic execution requires a network-off sandbox, unavailable on this host: %s", why)
		}
		w.sandbox = sandboxUnshare
	}
	module, rel, err := testModule(root, pkg)
	if err != nil {
		return unrun("holds rule: %v; nothing ran", err)
	}
	if rel != "." {
		rel = "./" + filepath.ToSlash(rel)
	}
	env := p.environ()
	if p.admitted != nil {
		dir, err := p.admitted.newHome()
		if err != nil {
			return unrun("could-not-check: cannot make the row's own HOME: %v", err)
		}
		defer removeScratch(dir)
		env = setVars(env, "HOME="+filepath.Join(dir, "home"), "TMPDIR="+filepath.Join(dir, "tmp"))
	}
	ctx, cancel := context.WithTimeout(p.parent(), p.timeout)
	defer cancel()
	argv := append(slices.Clone(wrapper), "go", "test", "-json", "-count=1", "-run", "^"+test+"$", rel)
	out, err := p.finish(ctx, p.with(env).command(ctx, module, argv, "sh"))
	if res = p.outcome(ctx, false, out, err); wrapper != nil {
		res = netnsRefused(res)
	}
	return res
}

// testModule is the module a check's package is in, with no link on the way to it.
func testModule(root, pkg string) (module, rel string, err error) {
	if root, err = filepath.Abs(root); err != nil {
		return "", "", err
	}
	dir := root
	for part := range strings.SplitSeq(pkg, "/") {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if err != nil {
			return "", "", errors.New("the check's package directory does not exist in the tree")
		}
		if !info.IsDir() {
			return "", "", errors.New("the check's package path is not a plain directory in the tree")
		}
	}
	for d := dir; ; d = filepath.Dir(d) {
		if info, err := os.Lstat(filepath.Join(d, "go.mod")); err == nil && info.Mode().IsRegular() {
			rel, err = filepath.Rel(d, dir)
			return d, rel, err
		}
		if d == root {
			return "", "", errors.New("no go.mod at or above the check's package inside the tree")
		}
	}
}

func testVerdict(res rowResult, test string) (state, note string) {
	said := map[string]bool{}
	lines := bufio.NewScanner(bytes.NewReader(res.output))
	lines.Buffer(make([]byte, 64<<10), 16<<20)
	for lines.Scan() {
		var event struct{ Action, Test string }
		if bytes.HasPrefix(lines.Bytes(), []byte("{")) && json.Unmarshal(lines.Bytes(), &event) == nil && event.Test == test {
			said[event.Action] = true
		}
	}
	note = "holds rule: the rule's check " + test
	switch {
	case res.exit == 0 && said["pass"] && !said["fail"] && !said["skip"]:
		return statePass, ""
	case res.exit != 0 && said["fail"]:
		return stateFail, note + " failed"
	case said["skip"]:
		return stateNotRun, note + " skipped, so it produced no verdict"
	case res.exit == 0:
		return stateNotRun, note + " did not run (no such test in the package), so it produced no verdict"
	}
	return stateNotRun, "holds rule: the check's package did not build or the test did not report (exit " + strconv.Itoa(res.exit) + "), so it produced no verdict"
}

// derivedAgain is why a recorded pass of a rule is not what the register at the recorded commit gives.
func derivedAgain(root, ref string, w *witness, opened map[string]*standingRules) string {
	if ref == "" || w == nil {
		return "the witness cannot be read"
	}
	got := strings.Fields(w.cells[2])
	commit := ""
	for _, t := range got {
		if c, ok := strings.CutPrefix(t, "register="); ok {
			if commit != "" && commit != c {
				return "the witness records more than one register commit"
			}
			commit = c
		}
	}
	if !fullSHARe.MatchString(commit) {
		return "the witness records no register commit"
	}
	s := opened[commit]
	if s == nil {
		s = openRules(root, commit)
		opened[commit] = s
	}
	if s.err != "" {
		return "could-not-check: " + s.err
	}
	r, fault := s.index.resolve(ref)
	if fault != ruleFound {
		return "the register at " + commit + " does not resolve the rule"
	}
	for t := range strings.FieldsSeq(s.tokens(ref, r.Rule)) {
		if !in(t, got...) {
			return "the register at " + commit + " gives " + t + " but the witness does not record it"
		}
	}
	return ""
}
