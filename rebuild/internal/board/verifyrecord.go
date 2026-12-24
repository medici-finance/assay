package board

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Who runs `verifyrun`, on which tree, what its rows are given, and how the run is told and written down.

func gitSetting(root, key string) string {
	out, _ := exec.Command("git", "-C", root, "config", "--get", key).Output()
	return strings.TrimSpace(string(out))
}

// executingRunner derives the name a witness carries: the App or service account this checkout commits as, the CI actor,
// or the person git is set up for.
func executingRunner(root string) (runner, source string) {
	name, email := gitSetting(root, "user.name"), gitSetting(root, "user.email")
	origin, _ := exec.Command("git", "-C", root, "remote", "get-url", "origin").Output()
	host, _ := splitRemote(string(origin))
	bots := LoadConfig(false).BotIdents
	switch forgeOf(host) {
	case "github":
		if m := githubNoreplyRe.FindStringSubmatch(email); m != nil {
			if b, ok := bots[lower(strings.TrimSuffix(m[2], "[bot]"))]; ok && b.Forge == "github" {
				return b.Slug + "[bot]", "forge-identity"
			}
		}
	case "gitlab":
		if b, ok := bots[lower(name)]; ok && b.Forge == "gitlab" && gitlabServiceRe.MatchString(lower(email)) {
			return b.Slug, "forge-identity"
		}
	}
	dashed := func(s string) string { return strings.Join(strings.Fields(s), "-") }
	if actor := dashed(os.Getenv("GITHUB_ACTOR")); os.Getenv("GITHUB_ACTIONS") == "true" && actor != "" {
		return actor, "ci-env"
	}
	who, _, _ := strings.Cut(email, "@")
	if strings.Contains(name+"\n"+email, "[bot]") {
		if name != "" {
			who = name
		}
		if who != "" {
			return dashed(who), "git-config"
		}
	}
	if _, after, tagged := strings.Cut(who, "+"); tagged {
		who = after
	}
	if name != "" {
		who = name
	}
	if words := strings.Fields(who); len(words) > 0 {
		who = words[0]
	}
	if who = strings.ToLower(notInRunnerRe.ReplaceAllString(who, "")); who == "" {
		return "", ""
	}
	return "human:" + who, "git-config"
}

// principalFor is the person an App's run was made for: by login in a private repository, else by neutral name.
func principalFor(runner, home, brief string) string {
	runner, _, _ = strings.Cut(runner, " ")
	c := LoadConfig(false)
	if _, known := c.Humans[c.BlessLogin]; !strings.HasSuffix(runner, "[bot]") || !c.Configured() || !known {
		return ""
	}
	v := NewView(home, c, Options{})
	private := func(repo string) bool { return strings.HasSuffix(c.Repos[strings.TrimSpace(repo)], ":private") }
	if s, err := v.parseStream(filepath.Join(filepath.Dir(brief), "README.md")); err == nil && repoSlugRe.MatchString(s.Repo) && private(s.Repo) {
		out, err := exec.Command("git", "-C", home, "remote", "get-url", "--push", "--all", "origin").Output()
		if to := strings.Fields(string(out)); err != nil || len(to) == 1 && private(repoOn(to[0], c.rosterHost())) {
			return "on-behalf-of human:" + c.BlessLogin
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.HumanLogins)) {
		if c.HumanLogins[name] == c.BlessLogin && name != "" {
			return "on-behalf-of human:" + name
		}
	}
	return ""
}

func treeOf(root string) string {
	head := headOf(root)
	if head == "" {
		return "no-git"
	}
	head = head[:min(len(head), 12)]
	out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
	switch {
	case err != nil:
		return head + "+unknown"
	case strings.TrimSpace(string(out)) != "":
		return head + "+dirty"
	}
	return head
}

// onlyRecorded is whether nothing in the repository changed but the Evidence of this brief and the read sets it names.
func onlyRecorded(root, brief string) bool {
	top := realPath(toplevelIn(root))
	abs, err := filepath.Abs(brief)
	if top == "" || err != nil {
		return false
	}
	rel, err := filepath.Rel(top, realPath(abs))
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	rel = filepath.ToSlash(rel)
	out, err := exec.Command("git", "-C", top, "status", "--porcelain=v1", "-z", "--untracked-files=all").Output()
	now, unread := os.ReadFile(abs)
	if err != nil || unread != nil {
		return false
	}
	_, evidence := sectionsOf(string(now))
	edited := false
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if len(entry) >= 4 && entry[3:] == rel && in(entry[:2], " M", "M ", "MM") {
			edited = true
			continue
		}
		m := readSetEntry.FindStringSubmatch(entry)
		if m == nil || m[1] != path.Dir(rel) || !strings.Contains(evidence, "(reads sha256:"+m[2]+")") {
			return false
		}
		if set, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(entry[3:]))); err != nil || hexSum(string(set)) != m[2] {
			return false
		}
	}
	was, err := exec.Command("git", "-C", top, "show", "HEAD:"+rel).Output()
	a, okA := besidesEvidence(string(was))
	b, okB := besidesEvidence(string(now))
	return edited && err == nil && okA && okB && a == b
}

func toplevelIn(dir string) string {
	top, _ := tellGit(dir, "rev-parse", "--show-toplevel")
	return top
}

// executionTree names the tree the rows run on.
func (r *verifyRun) executionTree() (string, error) {
	tree := treeOf(r.home)
	clean := strings.TrimSuffix(tree, "+dirty")
	if clean != tree && onlyRecorded(r.home, r.path) {
		tree = clean
	}
	if r.table.changed {
		full := commitAt(r.home, "HEAD")
		if full == "" || clean != treeOf(r.home) || strings.Contains(tree, "+") {
			return "", r.stop("transition execution requires a clean immutable source")
		}
		return full, nil
	}
	return tree, nil
}

// rosterForRows is the owner's roster with only the keys this program reads.
func rosterForRows() ([]byte, error) {
	at := rosterPath()
	raw, err := readRosterFile(at)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("could-not-check — no host roster at %s", at)
	case err != nil:
		return nil, fmt.Errorf("refusing the host roster %s: %v", at, err)
	}
	vals := rosterValues(raw)
	if c := parseConfig("write", "config file "+at, vals); len(c.Problems) > 0 {
		why := strings.Join(c.Problems, "; ")
		if echoMasked() {
			why = maskQuoted(why)
		}
		return nil, fmt.Errorf("the host roster %s does not load (%s), so a row would refuse it too", at, why)
	}
	for _, key := range slices.Collect(maps.Keys(vals)) {
		if !in(key, rosterReadKeys...) {
			delete(vals, key)
		}
	}
	var out bytes.Buffer
	out.WriteString("# statusgen verifyrun --open-bracket roster copy: the keys statusgen reads, no other.\n")
	for _, key := range slices.Sorted(maps.Keys(vals)) {
		out.WriteString(key + "=" + vals[key] + "\n")
	}
	if !maps.Equal(rosterValues(out.Bytes()), vals) {
		return nil, fmt.Errorf("a value in %s does not survive the copy's KEY=value format unchanged", at)
	}
	return out.Bytes(), nil
}

// shareAdmitted sets up what the rows of an admitted run get in place of the caller's environment.
func (r *verifyRun) shareAdmitted(cred *runCredential) (drop func(), err error) {
	scratch, err := os.MkdirTemp("", "verifyrun-row-")
	if err != nil {
		return nil, fmt.Errorf("cannot make the rows' scratch: %w", err)
	}
	tell := func(format string, a ...any) { fmt.Fprintf(r.stderr, "statusgen verifyrun: "+format+"\n", a...) }
	inherited := os.Environ()
	a := &admittedRun{inherited: inherited, scratch: scratch, cred: cred}
	r.runner.env = append(admittedEnv(inherited), goDirs(inherited)...)
	if kv, why := replayInput(inherited, r.home); why != "" {
		tell("%s is not passed to the rows: %s", replayVar, why)
	} else if kv != "" {
		r.runner.env = append(r.runner.env, kv)
	}
	if r.inputRoot != "" {
		if a.inputRoot = openInputRoot(r.inputRoot); a.inputRoot.refusal != "" {
			tell("no declared path input is passed to the rows: %s", a.inputRoot.refusal)
		}
	}
	if a.roster, err = rosterForRows(); err != nil {
		tell("admitted rows get no roster in their HOME: %v", err)
	}
	if r.rule51 {
		a.forgeRoster = a.roster
	}
	r.runner.admitted = a
	return func() { removeScratch(scratch) }, nil
}

// pickRows are the rows of the table that is run, and those of them that were asked for.
func (r *verifyRun) pickRows() (all, chosen []VerifyRow, err error) {
	all = r.table.rows(r.verify)
	if len(all) == 0 {
		return nil, nil, fmt.Errorf("%s has a `## Verify` section with no runnable rows", r.path)
	}
	if id := sharedDeclaredRow(all); r.line != "" && id != "" {
		return nil, nil, fmt.Errorf("Verify row %s declares names in its Env cell and another row carries the same ID, so its witness could not name the row that received the values. Give every row its own `#`. No row ran", id)
	}
	if !r.given["rows"] {
		return all, all, nil
	}
	no := func(format string, a ...any) ([]VerifyRow, []VerifyRow, error) {
		return nil, nil, errors.New(r.rowsRefused(fmt.Sprintf(format, a...)))
	}
	count := map[string]int{}
	for _, row := range all {
		if !row.Numbered {
			return no("the Verify table has no `#` column (row %s has no `#` cell), and an ordinal is not a selector", row.ID)
		}
		if in(row.ID, r.chosen...) {
			count[row.ID]++
			chosen = append(chosen, row)
		}
	}
	for _, id := range r.chosen {
		switch n := count[id]; {
		case n == 0:
			return no("%s carries no row %s", r.table.scope(), id)
		case n > 1:
			return no("%d Verify rows share the ID %s", n, id)
		}
	}
	return all, chosen, nil
}

// baseline is what `--fail-first` found before the change.
type baseline struct {
	at    map[string]baseResult
	risky map[string]bool
	cross bool
	keep  *baseLog
}

func (r *verifyRun) runFirst(rows []VerifyRow) (*baseline, error) {
	no := func(err error) (*baseline, error) { return nil, fmt.Errorf("--fail-first: %w", err) }
	first := &baseline{risky: map[string]bool{}, cross: r.admission.home != ""}
	var base, delivery string
	var err error
	switch {
	case first.cross && r.delivering != "":
		err = errors.New("--delivering-commit is refused on a cross-repository (version 2 receipt) run: its base is bound to the deliverable merge-base exactly, and that arm does not bind a delivering commit")
	case first.cross:
		base, err = pickCrossBase(r.home, r.base)
	default:
		base, delivery, err = pickBase(r.home, r.base, r.delivering, r.path)
	}
	if err != nil {
		return no(err)
	}
	if delivery != "" {
		if err := r.runner.tellDelivery(delivery, base); err != nil {
			return no(err)
		}
	}
	bf, _ := NewView(r.home, LoadConfig(false), Options{}).brief(r.path)
	for _, row := range rows {
		if bf != nil && bf.anyRisk() || liveRowRe.MatchString(row.RiskText) {
			first.risky[row.ID] = true
		}
	}
	if len(first.risky) == 0 {
		where := "in this table"
		if r.given["rows"] {
			where = "among the selected rows"
		}
		fmt.Fprintf(r.stdout, "--fail-first: no risk-bearing row %s; every row is recorded not-selected at base\n", where)
	}
	if r.baseLog != "" {
		if first.keep, err = newBaseLog(r.baseLog, r.home); err != nil {
			return nil, fmt.Errorf("--base-log: %w", err)
		}
	}
	if first.at, err = r.runner.runAtBase(r.home, base, rows, first.risky, first.keep); err != nil {
		first.keep.close()
		return no(err)
	}
	for id, b := range first.at {
		if delivery != "" && in(b.state, "red", "green", "absent") {
			b.delivering = short12(delivery)
			first.at[id] = b
		}
	}
	return first, nil
}

// finish tells what came of the rows and writes the table; the code is the worst of them.
func (r *verifyRun) finish(ws []rowRecord, all []VerifyRow, first *baseline) (code int, err error) {
	principal := principalFor(r.who.runner, r.home, r.path)
	for i := range ws {
		ws[i].principal = principal
		if first != nil {
			b := first.at[ws[i].id]
			if ws[i].base = b.cell(ws[i].tree); b.delivering != "" {
				ws[i].base += " · delivering=" + b.delivering
			}
			if b.sum != "" {
				ws[i].base += " output=" + b.sum + " log=" + b.log
			}
		}
		if r.table.added(ws[i].id) {
			ws[i].state = stateAdded
		}
	}
	table := r.table.head() + recordTable(ws)
	if r.staging != "" {
		table += "\n" + r.staging
	}
	if r.line != "" {
		table += "\n" + r.line + "\n"
	}
	code = r.tell(ws, all)
	if why := r.runner.interrupted(); why != "" {
		return 0, fmt.Errorf("%s; the run stopped and no witness was written", why)
	}
	if first != nil {
		code = weighBase(r.stdout, ws, first.at, first.risky, code, first.cross)
	}
	fmt.Fprintf(r.stdout, "\n%s\n", table)
	if r.dryRun {
		fmt.Fprintf(r.stdout, "\n--dry-run: the table above was NOT written to %s\n", r.path)
		return code, nil
	}
	if err := appendRecord(r.path, table); err != nil {
		return 0, err
	}
	fmt.Fprintf(r.stdout, "\nwitness appended to the `## Evidence` section of %s\n", r.path)
	return code, nil
}

func (r *verifyRun) tell(ws []rowRecord, all []VerifyRow) (code int) {
	for i := 0; i < len(all) || len(ws) > 0; i++ {
		if len(ws) == 0 || i < len(all) && ws[0].id != all[i].ID {
			fmt.Fprintf(r.stdout, "row %s: not selected\n", all[i].ID)
			continue
		}
		w := ws[0]
		ws = ws[1:]
		if w.state == stateSkipped {
			fmt.Fprintf(r.stdout, "row %s: skip — %s\n", w.id, w.note)
			continue
		}
		note := ""
		if w.note != "" {
			note = " — " + w.note
		}
		fmt.Fprintf(r.stdout, "row %s: %s (exit=%s, sha256:%s)%s\n", w.id, w.state, exitCell(w.exit), w.output, note)
		if w.tail != "" {
			fmt.Fprintf(r.stderr, "row %s: %s", w.id, w.tail)
		}
		switch w.state {
		case stateNotRun:
			code = 2
		case stateFail:
			code = max(code, 1)
		}
	}
	return code
}

// audit is `--check`: the latest run on record, held against the table, with nothing run.
func (r *verifyRun) audit() int {
	v := NewView(r.home, LoadConfig(false), Options{Approvals: r.forge})
	bf := &BriefFile{Path: r.path, Verify: r.verify, Evidence: r.evidence}
	refusal := openComment(r.verify, r.evidence)
	var plan acceptancePlan
	if refusal == "" {
		plan, refusal = v.audited(bf)
	}
	if refusal != "" {
		fmt.Fprintf(r.stdout, "%s: refused — %s\n", r.path, refusal)
		return 2
	}
	rows := plan.states(r.verify)
	r.rulesHold(rows)
	if len(rows) == 0 {
		fmt.Fprintf(r.stdout, "%s: no Verify rows to check\n", r.path)
		return 2
	}
	count := map[string]int{}
	for _, row := range rows {
		count[row.state]++
		fmt.Fprintf(r.stdout, "row %s: %s — %s\n", row.id, row.state, row.detail)
	}
	fmt.Fprintf(r.stdout, "%s: %d pass, %d fail, %d could-not-run/missing (of %d Verify rows); %d author-added with no acceptance credit\n",
		r.path, count[statePass], count[stateFail], count[stateNotRun], len(rows), count[stateAdded])
	switch {
	case count[stateNotRun] > 0:
		return 2
	case count[stateFail] > 0:
		return 1
	}
	if word := latestWord(r.evidence); anchored(r.evidence) && !in(word, "", "PASS") {
		fmt.Fprintf(r.stdout, "%s: the latest run records VERIFY: %s although every row passed; it is not a passing run\n", r.path, word)
		if word == "FAIL" {
			return 1
		}
		return 2
	}
	return 0
}

// rulesHold takes back the pass of a row that cites a rule the register does not hold as the witness says.
func (r *verifyRun) rulesHold(rows []rowState) {
	expects := map[string]string{}
	for _, row := range compileRows(r.verify) {
		expects[row.ID] = row.Expect
	}
	evidence := evidenceRows(r.evidence)
	opened := map[string]*standingRules{}
	for i, row := range rows {
		ref, cites := citedRule(expects[row.id])
		if !cites || row.state != statePass {
			continue
		}
		if why := derivedAgain(r.home, ref, lastWitness(evidence[row.id]), opened); why != "" {
			rows[i].state, rows[i].detail = stateNotRun, "holds rule: "+why+", so the pass of "+ref+" is not re-derived"
		}
	}
	for _, s := range opened {
		s.git.close()
	}
}

// latestWord is the verdict of the last run, whatever it was.
func latestWord(evidence string) string {
	live, _ := stripComments(evidence)
	word := ""
	for _, w := range verdictWords(strings.Split(live, "\n")) {
		if !w.struck {
			word = w.word
		}
	}
	return word
}

// checkBrackets is `--bracket-digest`: each closed container run in a file, held against the digest that closed it.
func (r *verifyRun) checkBrackets() int {
	refuse := func(format string, a ...any) int {
		fmt.Fprintf(r.stderr, "statusgen verifyrun"+format+"\n", a...)
		return 2
	}
	var others []string
	for _, name := range slices.Sorted(maps.Keys(r.given)) {
		if !in(name, "bracket-digest", "witness", "credit", "source", "ci-workflow-token") {
			others = append(others, "--"+name)
		}
	}
	switch {
	case len(others) > 0 || len(r.args) > 0 || r.witness == "":
		return refuse(": --bracket-digest takes only --witness <file> [--credit --source <40 hex> [--ci-workflow-token]] (got %s)", strings.Join(append(others, r.args...), " "))
	case r.credit != (r.source != "") || r.credit && !fullSHARe.MatchString(r.source):
		return refuse(": --credit and --source <40 lowercase hex> go together")
	case r.creditCI && !r.credit:
		return refuse(": --ci-workflow-token requires --bracket-digest and --credit")
	}
	raw, err := os.ReadFile(r.witness)
	if err != nil {
		return refuse(" --bracket-digest: %v", err)
	}
	all := readBrackets(string(raw))
	if len(all) == 0 {
		return refuse(" --bracket-digest: %s carries no %sline, so there is nothing to check", r.witness, bracketLine)
	}
	if r.credit {
		gap("verifyrun --bracket-digest --credit")
	}
	code := 0
	for _, b := range all {
		fmt.Fprintln(r.stdout, b)
		if b.why != "" {
			refuse(" --bracket-digest: bracket=L%d: %s", b.at+1, b.why)
		}
		if b.verdict != "match" {
			code = 1
		}
	}
	if rows := unbracketed(string(raw), all); len(rows) > 0 {
		at := make([]string, len(rows))
		for i, n := range rows {
			at[i] = fmt.Sprintf("L%d", n)
		}
		refuse(" --bracket-digest: %d sandbox=container-netns row(s) lie in no bracket's span (%s); they are never credited", len(at), strings.Join(at, ","))
		code = 1
	}
	return code
}
