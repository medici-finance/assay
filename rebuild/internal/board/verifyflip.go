package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// `verifyflip` moves a brief's board row from implemented to verified, with a stamp taken from its recorded run. It
// refuses (exit 1) what the tree does not license; what cannot be read is could-not-check (exit 2).

const verifyFlipUsage = `statusgen verifyflip — flip one gate: model brief implemented → verified, stamp derived from its recorded strict PASS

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

var (
	revisionRe = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	itemNumRe  = regexp.MustCompile(`^[0-9]+$`)
)

// flipPlan is what a flip would write.
type flipPlan struct {
	Readme  string
	Stamp   string
	Updated []byte
}

type flipper struct {
	*View
	key, sha, runner string
	candidate        []byte // an outcome record not landed yet, with the attestation it belongs to
	binding          string
	planning         bool
}

func VerifyFlip(args []string, stdout, stderr io.Writer) int {
	fs, parse := quietFlags("verifyflip", verifyFlipUsage, stdout, stderr)
	forge := fs.Bool("acceptance-forge", false, forgeFlagHelp)
	f := flipper{}
	fs.StringVar(&f.key, "brief", "", "")
	fs.StringVar(&f.sha, "sha", "", "")
	fs.StringVar(&f.runner, "runner", "", "")
	root := fs.String("root", ".", "")
	dry := fs.Bool("dry-run", false, "")
	fs.StringVar(&f.binding, "plan-outcome", "", "")
	if code, ok := parse(args); !ok {
		return code
	}
	stop := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, "statusgen verifyflip: "+format+"\n", a...)
		return code
	}
	if fs.NArg() > 0 || f.key == "" || f.sha == "" || f.runner == "" {
		fmt.Fprint(stderr, verifyFlipUsage)
		return 2
	}
	if !revisionRe.MatchString(f.sha) {
		return stop(2, "--sha must be 7–40 hex characters, got %q", f.sha)
	}
	if f.planning = flagGiven(fs, "plan-outcome"); f.planning {
		if !*dry || len(f.sha) != 40 || f.binding == "" {
			return stop(2, "--plan-outcome requires an attestation binding, --dry-run, and a full --sha")
		}
		const most = 1 << 20
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, most+1))
		if err != nil || len(raw) > most {
			return stop(2, "cannot read candidate outcome record")
		}
		f.candidate = raw
	}
	f.View = NewView(*root, LoadConfig(false), Options{Approvals: *forge})
	defer f.git.close()
	plan, err := f.plan()
	if isRefusal(err) {
		return stop(1, "%s: %v", f.key, err)
	}
	if err != nil {
		return stop(2, "could-not-check — %s: %v", f.key, err)
	}
	shown, err := filepath.Rel(*root, plan.Readme)
	if err != nil {
		shown = plan.Readme
	}
	shown = filepath.ToSlash(shown)
	if f.planning {
		plan.Readme = shown
		if err := json.NewEncoder(stdout).Encode(plan); err != nil {
			return stop(2, "could-not-check — write plan: %v", err)
		}
		return 0
	}
	fmt.Fprintf(stdout, "brief: %s\nreadme: %s\nverified-stamp: %s\n", f.key, shown, plan.Stamp)
	if *dry {
		fmt.Fprintln(stdout, "dry-run: nothing written")
		return 0
	}
	info, err := writable(plan.Readme)
	if isRefusal(err) {
		return stop(1, "%s: %v", f.key, err)
	}
	if err != nil {
		return stop(2, "could-not-check — %v", err)
	}
	if err := os.WriteFile(plan.Readme, plan.Updated, info.Mode().Perm()); err != nil {
		return stop(2, "could-not-check — write %s: %v", plan.Readme, err)
	}
	fmt.Fprintln(stdout, "flipped: implemented → verified")
	return 0
}

func writable(name string) (os.FileInfo, error) {
	info, err := os.Lstat(name)
	if err == nil && !info.Mode().IsRegular() {
		err = refusing("%s is not a regular file — the flip never writes through a link", name)
	}
	return info, err
}

// plan runs every check, in the order their refusals are promised, and writes nothing.
func (f *flipper) plan() (plan flipPlan, err error) {
	at := strings.LastIndex(f.key, "/")
	stream, num := strings.TrimSpace(f.key[:max(at, 0)]), strings.TrimSpace(f.key[at+1:])
	if stream == "" || num == "" || strings.Contains(stream, ":") {
		return plan, fmt.Errorf("--brief must be <stream>/<NN>, got %q", f.key)
	}
	if err = f.open(false); err != nil {
		return plan, fmt.Errorf("cannot read the board at %s: %w", f.root, err)
	}
	s, row := f.boardRow(stream, num)
	if row == nil {
		return plan, fmt.Errorf("brief %s is not on any stream board under %s", f.key, f.root)
	}
	file, err := f.keyedBrief(f.key)
	if err != nil {
		return plan, err
	}
	bf, err := f.brief(file)
	if err != nil {
		return plan, fmt.Errorf("%s: %v", f.key, err)
	}
	if filepath.Dir(file) != filepath.Clean(s.Dir) {
		return plan, fmt.Errorf("brief %s resolves to %s, outside the board at %s", f.key, f.rel(file), s.Dir)
	}
	if bf == nil {
		return plan, fmt.Errorf("cannot parse brief file %s as brief-v1: <nil>", file)
	}
	if err = mayFlip(bf, row); err != nil {
		return plan, err
	}
	raw, err := f.read(file)
	if err != nil {
		return plan, fmt.Errorf("cannot read the brief file for %s: %w", f.key, err)
	}
	a := &artifacts{path: file, evidence: bf.Evidence}
	a.verify, _ = sectionsOf(string(raw))
	p, rows, err := f.passing(a)
	if err != nil {
		return plan, err
	}
	h := &tableHistory{v: f.View, bf: bf, rel: f.rel(file)}
	if err = h.vouched(p); err != nil {
		return plan, err
	}
	if f.planning && !f.boundTo(p, rows, bf.Evidence) {
		return plan, refusing("the latest PASS must name exactly the admitted verification attestation in each native witness")
	}
	if err = f.outcomeAgrees(); err != nil {
		return plan, err
	}
	plan.Readme, plan.Stamp = filepath.Join(s.Dir, "README.md"), p.stamp
	if _, err = writable(plan.Readme); err != nil {
		return plan, err
	}
	board, err := os.ReadFile(plan.Readme)
	if err != nil {
		return plan, err
	}
	now, err := verifiedRow(string(board), num, p.stamp)
	if err != nil {
		return plan, fmt.Errorf("%s: %w", plan.Readme, err)
	}
	plan.Updated = []byte(now)
	return plan, nil
}

// keyedBrief is the one brief file of the stream directory and number a key names.
func (v *View) keyedBrief(key string) (string, error) {
	stream, num, _ := strings.Cut(key, "/")
	if stream == "" || !itemNumRe.MatchString(num) {
		return "", fmt.Errorf("invalid key %q: want <stream>/<NN>", key)
	}
	dir := filepath.Join(v.root, "docs", "streams", stream)
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if n, ok := briefNum(e.Name()); ok && n == num && !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	switch len(names) {
	case 0:
		return "", fmt.Errorf("no brief file for %s", key)
	case 1:
		return filepath.Join(dir, names[0]), nil
	}
	return "", fmt.Errorf("multiple brief files for %s: %s", key, strings.Join(names, ", "))
}

// mayFlip refuses a brief whose flip is a person's to make, or whose row is not waiting for one.
func mayFlip(bf *BriefFile, row *Brief) error {
	switch bf.Gate {
	case "model":
	case "human":
		return refusing("gate is human — a human-gated brief is closed by the human sign-off path, never by this verb")
	default:
		return refusing("gate is %q, not model", bf.Gate)
	}
	if len(bf.Risk) == 0 {
		return refusing("the brief has no risk block — no risk answer, no model flip")
	}
	if risk := bf.Risk["irreversible"]; strings.TrimSpace(risk) != "no" {
		return refusing("risk.irreversible is %q, not no — an irreversible brief is never flipped by a model", risk)
	}
	for _, k := range sortedPaths(bf.Risk) {
		if strings.TrimSpace(bf.Risk[k]) != "no" {
			return refusing("risk.%s is %q, not no — any risk: yes brief needs a human, not this verb", k, bf.Risk[k])
		}
	}
	if row.Status != "implemented" {
		return refusing("README Status is %q, not implemented", row.Status)
	}
	if unmark(strings.TrimSpace(row.Verified)) != "" {
		return refusing("README Verified cell already reads %q — this verb never overwrites a stamp", row.Verified)
	}
	return nil
}

func sameRevision(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// passing is the latest PASS, when it is the run the caller expects and every row passed in it.
func (f *flipper) passing(a *artifacts) (p passRun, rows []rowState, err error) {
	no := func(err error) (passRun, []rowState, error) { return p, nil, err }
	if p, err = f.latestPass(a.evidence); err != nil {
		return no(err)
	}
	switch {
	case !sameRevision(p.sha, f.sha):
		return no(refusing("sha mismatch: the latest PASS ran at %s, expected %s", p.sha, f.sha))
	case p.runner != f.runner:
		return no(refusing("runner mismatch: the latest PASS was run by %q, expected %q", p.runner, f.runner))
	case p.stampErr != nil:
		return no(p.stampErr)
	}
	if err = undecidedRow(f.key, a.verify, p.text); err == nil {
		err = failStands(f.key, "implemented", a.evidence)
	}
	if err != nil {
		return no(err)
	}
	for _, r := range compileRows(a.verify) {
		if r.Class == gateHuman {
			return no(refusing("gate-class: Verify row %s is classed gate:human — a human decides that row, so this verb never flips the brief", r.ID))
		}
		if !in(r.Class, rowClasses...) {
			return no(refusing("gate-class: Verify row %s has unknown class %q — the verb cannot tell who decides it", r.ID, r.Class))
		}
	}
	rows, why := f.closureRows(a, p.text)
	if why != "" {
		return no(refusing("%s", why))
	}
	if len(rows) == 0 {
		return no(refusing("the brief has no Verify rows — a PASS with nothing to attest is not a flip signal"))
	}
	var bad []string
	for _, r := range rows {
		if !r.settled() {
			bad = append(bad, "row "+r.id+": "+r.state)
		}
	}
	if len(bad) > 0 {
		return no(refusing("Verify row(s) lack a passing execution witness (%s)", strings.Join(bad, "; ")))
	}
	return p, rows, nil
}

// boundTo is whether every table of the run carries the attestation and nothing else. A run may have one table from a
// container and one from the host; each then ends with its own.
func (f *flipper) boundTo(p passRun, rows []rowState, evidence string) bool {
	bound := markers(p.text, attestationLead)
	if len(bound) == 0 || len(bound) > 2 || slices.ContainsFunc(bound, func(m markedLine) bool { return !m.literal || m.text != f.binding }) {
		return false
	}
	lines, plain := strings.Split(p.text, "\n"), strings.Split(withoutCode(p.text), "\n")
	var heads []int
	moved := false
	for i, l := range lines {
		if plain[i] != "" {
			moved = moved || strings.HasPrefix(strings.TrimSpace(plain[i]), attestationLead) && l != f.binding
			if isWitnessHead(l) {
				heads = append(heads, i)
			}
		}
	}
	sealed, open := 0, 0
	for _, of := range evidenceRows(p.text) {
		for _, r := range of {
			switch w := r.witness(); {
			case w == nil:
			case w.sandbox() == sandboxNetns:
				sealed++
			default:
				open++
			}
		}
	}
	if sealed == 0 || open == 0 || !strings.Contains(p.text, "sandbox="+sandboxNetns) {
		return len(bound) == 1
	}
	brackets := readBrackets(p.text)
	if moved || len(bound) != 2 || len(heads) != 2 || sealed+open != len(rows) ||
		len(brackets) != 1 || brackets[0].verdict != "match" || len(unbracketed(p.text, brackets)) > 0 {
		return false
	}
	owed := map[string]bool{}
	for _, r := range rows {
		owed[r.id] = true
	}
	// A comment cut out of the record must not mend a span, so each is held against the file's own lines.
	raw := strings.Split(evidence, "\n")
	spans, readable := strippedSpans(evidence)
	from := p.marks[len(p.marks)-1] - len(lines)
	if !readable || from < 0 {
		return false
	}
	literal := func(first, last int) bool {
		return strings.Join(lines[first:last], "\n") == strings.Join(raw[spans[from+first][0]:spans[from+last-1][1]+1], "\n")
	}
	for _, head := range heads {
		b := brackets[0]
		inContainer := head == b.head
		end, ok := takeRows(lines, head, inContainer, owed)
		if !ok {
			return false
		}
		if inContainer {
			if !literal(head, b.at+1) || !f.boundContainer(lines[head:b.at], end-head) {
				return false
			}
			continue
		}
		if end+1 < len(lines) && sumLine(lines[end], npmCacheLine) && sumLine(lines[end+1], npmStagingLine) {
			end += 2
		}
		if end >= len(lines) || lines[end] != f.binding || !literal(head, end+1) {
			return false
		}
	}
	return len(owed) == 0
}

func sumLine(line, label string) bool {
	sum, ok := strings.CutPrefix(line, label)
	return ok && prefixedSumRe.MatchString(sum)
}

// takeRows strikes one table's rows off the ones owed and gives the line after them.
func takeRows(lines []string, head int, inContainer bool, owed map[string]bool) (end int, ok bool) {
	end = head + 2
	if end >= len(lines) || !in(lines[head]+"\n"+lines[head+1], witnessTable, failFirstTable) {
		return 0, false
	}
	for ; end < len(lines); end++ {
		w := (EvidenceRow{Text: lines[end]}).witness()
		if w == nil {
			break
		}
		id, sandbox, named := strings.TrimSpace(w.cells[0]), w.sandbox(), strings.Count(w.cells[2], "sandbox=")
		if !owed[id] || (sandbox == sandboxNetns) != inContainer || named > 1 || named == 1 && sandbox == "" {
			return 0, false
		}
		delete(owed, id)
	}
	return end, end > head+2
}

func (f *flipper) boundContainer(span []string, rowsEnd int) bool {
	if last := len(span) - 1; last+1 > rowsEnd && strings.HasPrefix(span[last], observationLine) {
		if !sumLine(span[last], observationLine) {
			return false
		}
		span = span[:last]
	}
	if len(span) <= rowsEnd {
		return false
	}
	run, err := readContainerRun(strings.Join(span, "\n") + "\n")
	return err == nil && run.attested == f.binding
}

// outcomeAgrees holds the flip to the record its run wrote: the brief's latest, for that revision, a pass, and landed by
// the verifier. A candidate stands in for one that is not landed yet.
func (f *flipper) outcomeAgrees() error {
	bad := func(format string, a ...any) error { return fmt.Errorf("outcome record: "+format, a...) }
	list, skipped, err := f.outcomeList()
	if err != nil {
		return bad("verify-outcome records unreadable: could-not-check: %v", err)
	}
	if err = f.outcomesRankable(list, skipped); err != nil {
		return err
	}
	if err = f.outcomesCommitted(); err != nil {
		return err
	}
	var next *outcome
	if f.planning {
		if next, err = readOutcome(f.candidate); err != nil {
			return refusing("invalid candidate outcome record: %v", err)
		}
		if next.Brief != f.key {
			return refusing("candidate outcome record names %q, expected %q", next.Brief, f.key)
		}
		if next.path, err = next.recordName(); err != nil {
			return refusing("invalid candidate outcome record: %v", err)
		}
		next.name, next.source = path.Base(next.path), "candidate:"+next.path
		for _, o := range list {
			if o.Brief == f.key && o.digest == next.digest {
				return refusing("candidate outcome record is already recorded: %s", o.source)
			}
		}
		list = append(list, next)
	}
	all := outcomes{latest: map[string]*outcome{}, ahead: map[string]bool{}}
	all.fold(list, f.now)
	last := all.latest[f.key]
	switch {
	case all.ahead[f.key]:
		return bad("a verify-outcome record for %s is dated beyond the clock-skew tolerance — it never wins, so the latest record is unknown", f.key)
	case last == nil:
		return refusing("outcome record absent: no verify-outcome record names %s — the flip needs the record its verify run wrote", f.key)
	case next != nil && last.source != next.source:
		return refusing("candidate outcome record is not the latest for %s; the latest is %s", f.key, last.source)
	}
	said, err := last.says()
	if err != nil {
		return bad("%s cannot be read: %v", last.source, err)
	}
	if next != nil && !strings.EqualFold(said.SourceSHA, f.sha) {
		return refusing("candidate outcome record source_sha must match the full observation SHA %s", f.sha)
	}
	rev, older := strings.TrimSpace(said.SourceSHA), false
	if rev == "" {
		rev, older = strings.TrimSpace(said.SHA), true
	}
	if !revisionRe.MatchString(rev) {
		return bad("%s names no readable revision (source_sha/sha %q)", last.source, rev)
	}
	if !sameRevision(rev, f.sha) {
		switch {
		case !older && f.predates(rev):
			return refusing("outcome record absent at the credited source: the latest verify-outcome record for %s (%s) names %s, an ancestor of the credited run at %s, so it is superseded and the run's own record is not landed — land the record and the flip together in one paired landing (deskevidence --outcome-record <file> --flip-verified; docs/witness-readers.md, \"Flip and outcome record ordering\")", f.key, last.source, rev, f.sha)
		case older:
			return refusing("outcome record revision mismatch: the latest verify-outcome record for %s (%s) carries no source_sha, and its sha %s is not the flip's %s — on an older record sha is usually the Evidence landing commit, not the run's revision; re-run the verify so it writes a record with source_sha", f.key, last.source, rev, f.sha)
		}
		return refusing("outcome record revision mismatch: the latest verify-outcome record for %s (%s) names %s, the flip is at %s", f.key, last.source, rev, f.sha)
	}
	if (&outcome{Outcome: said.Outcome}).result() != "pass" {
		return refusing("outcome record result mismatch: the latest verify-outcome record for %s (%s) says outcome %q, the flip requests verified", f.key, last.source, said.Outcome)
	}
	if next == nil {
		if err = f.outcomeAuthored(last); err != nil {
			return err
		}
	}
	for _, o := range list {
		at, err := o.says()
		source := strings.TrimSpace(at.SourceSHA)
		if err != nil || o.Brief != f.key || !revisionRe.MatchString(source) || !sameRevision(source, f.sha) {
			continue
		}
		if (&outcome{Outcome: at.Outcome}).result() != "pass" {
			return refusing("outcome record disagrees at the credited source: %s records outcome %q at %s, the source of the run the flip credits — a record at the run's own source that is not a pass is never superseded", o.source, at.Outcome, at.SourceSHA)
		}
	}
	return nil
}

type outcomeSays struct {
	Outcome   string `json:"outcome"`
	SHA       string `json:"sha"`
	SourceSHA string `json:"source_sha"`
}

func (o *outcome) says() (said outcomeSays, err error) {
	return said, json.Unmarshal(o.raw, &said)
}

// outcomesRankable refuses records of the brief that cannot be put in order or stand under another record's name.
func (f *flipper) outcomesRankable(list []*outcome, skipped []skippedOutcome) error {
	for _, o := range list {
		if o.Brief != f.key {
			continue
		}
		if _, err := time.Parse(time.RFC3339, o.TS); err != nil {
			return fmt.Errorf("outcome record: %s names %s with ts %q, which is not RFC 3339 — it cannot be ranked, so the latest record is unknown", o.source, f.key, o.TS)
		}
		if o.path == "" {
			continue
		}
		want, err := o.recordName()
		if err != nil {
			return fmt.Errorf("outcome record: %s names %s but has no record name: %v", o.source, f.key, err)
		}
		if want != o.path {
			return fmt.Errorf("outcome record: %s names %s but its bytes belong at %s — a misfiled or edited record is not counted", o.source, f.key, want)
		}
	}
	for _, s := range skipped {
		var head struct {
			Brief string `json:"brief"`
		}
		read := json.Unmarshal(s.line, &head) == nil
		if head.Brief == f.key || !read && bytes.Contains(s.line, fmt.Appendf(nil, "%q", f.key)) {
			return fmt.Errorf("outcome record: a legacy line in %s naming %s was skipped as unreadable (malformed or undatable) — the latest record is unknown", s.source, f.key)
		}
	}
	return nil
}

var outcomeLogRe = regexp.MustCompile(`^docs/streams/verify-outcomes.*\.jsonl$`)

// outcomesCommitted refuses while a record of the stream, or an older log, differs from HEAD.
func (f *flipper) outcomesCommitted() error {
	stream, _, _ := strings.Cut(f.key, "/")
	if _, err := (&outcome{Brief: f.key, TS: "1970-01-01T00:00:00Z"}).recordName(); err != nil {
		return fmt.Errorf("outcome record: %v", err)
	}
	dir := path.Join(outcomeDir, stream)
	ours := func(rel string) bool { return covers(dir, rel) || outcomeLogRe.MatchString(rel) }
	prefix, err := f.git.run("rev-parse", "--show-prefix")
	status := ""
	if err == nil {
		status, err = f.git.run("status", "--porcelain", "-z", "--untracked-files=all")
	}
	if err != nil {
		return fmt.Errorf("outcome record: git status: %v", err)
	}
	prefix = strings.TrimSpace(prefix)
	type change struct{ at, line string }
	var dirty []change
	for entries := strings.Split(status, "\x00"); len(entries) > 1; entries = entries[1:] {
		code, at := entries[0][:2], entries[0][3:]
		names, line := []string{at}, code+" "+at
		if strings.ContainsAny(code, "RC") {
			names, line = append(names, entries[1]), code+" "+entries[1]+" -> "+at
			entries = entries[1:]
		}
		if slices.ContainsFunc(names, func(n string) bool { rel, in := strings.CutPrefix(n, prefix); return in && ours(rel) }) {
			dirty = append(dirty, change{at, line})
		}
	}
	slices.SortFunc(dirty, func(a, b change) int { return strings.Compare(a.at, b.at) })
	if len(dirty) > 0 {
		return refusing("outcome record: uncommitted verify-outcome record changes for %s (%s) — an uncommitted record has no author to judge; commit it as the verifier or discard it", f.key, dirty[0].line)
	}
	files, err := f.git.run("ls-tree", "-r", "-z", "--name-only", "--full-tree", "HEAD")
	if err != nil {
		return fmt.Errorf("outcome record: reading the HEAD tree: %v", err)
	}
	for name := range strings.SplitSeq(files, "\x00") {
		rel, in := strings.CutPrefix(name, prefix)
		if name == "" || !in || !ours(rel) {
			continue
		}
		head, err := f.git.show("HEAD", name)
		if err != nil {
			return fmt.Errorf("outcome record: git show HEAD:%s: %v", name, err)
		}
		work, err := os.ReadFile(f.path(rel))
		if err != nil || normalizeLF(work) != normalizeLF(head) {
			return refusing("outcome record: uncommitted verify-outcome record changes (%s differs from HEAD) — an uncommitted record has no author to judge; commit it as the verifier or discard it", rel)
		}
	}
	return nil
}

// outcomeAuthored holds every commit that added the record to the bound verifier or a roster human.
func (f *flipper) outcomeAuthored(o *outcome) error {
	bad := func(format string, a ...any) error { return fmt.Errorf("outcome record: "+format, a...) }
	if o.path == "" {
		return bad("the deciding record for %s is a legacy log line (%s), which has no adding commit of its own to judge", o.Brief, o.source)
	}
	who, why := f.cfg.actors()
	if why != "" {
		return bad("%s", why)
	}
	out, err := f.history("log", "--full-history", "--no-renames", "--diff-filter=A", "--no-merges", "--format=%H", "HEAD", "--", o.path)
	if err != nil {
		return bad("git log %s: %v", o.path, err)
	}
	added := strings.Fields(out)
	if len(added) == 0 {
		return bad("no commit adds %s — its author cannot be judged", o.path)
	}
	for _, c := range added {
		by, err := f.rawAuthor(c)
		if err != nil {
			return bad("%s: %v", o.path, err)
		}
		if kind, why := who.judge(by); kind != actorAccepted {
			return refusing("outcome record: the deciding verify-outcome record %s was not added by the bound verifier or a roster human — %s", o.path, why)
		}
	}
	return nil
}

// predates is whether a revision is an ancestor of the one the flip credits.
func (f *flipper) predates(rev string) bool {
	a, _ := f.commitNamed(rev)
	b, _ := f.commitNamed(f.sha)
	return objectIDRe.MatchString(a) && objectIDRe.MatchString(b) && a != b && f.isAncestor(a, b)
}

// verifiedRow flips a brief's row, and refuses unless two cells of that one line are all that changed.
func verifiedRow(board, num, stamp string) (string, error) {
	now, err := editBoardRow(board, num, func(set func(column, to string), _ func(string) string) {
		set("status", "verified")
		set("verified", stamp)
	})
	if err != nil {
		return "", err
	}
	was, is := strings.Split(board, "\n"), strings.Split(now, "\n")
	at := 0
	for at < len(was) && was[at] == is[at] {
		at++
	}
	if at == len(was) {
		return "", errors.New("the rewrite changed nothing")
	}
	old, cells := splitRow(was[at]), splitRow(is[at])
	if "|"+strings.Join(old, "|")+"|" != was[at] {
		return "", fmt.Errorf("row #%s cannot be rewritten byte-for-byte", num)
	}
	if len(old) < 2 || strings.TrimSpace(old[0]) != num {
		return "", fmt.Errorf("the rewrite touched a line that is not row #%s", num)
	}
	top := at
	for top > 0 && isTableRow(was[top-1]) {
		top--
	}
	if top+1 >= at || !isRuleLine(was[top+1]) {
		return "", fmt.Errorf("row #%s: no header row with a |---| separator above it — the Status and Verified columns cannot be resolved", num)
	}
	head := splitRow(was[top])
	if len(head) != len(old) {
		return "", fmt.Errorf("row #%s: the header has %d cells, the row %d — the columns cannot be resolved", num, len(head), len(old))
	}
	for i := range head {
		head[i] = lower(head[i])
	}
	status, verified := lastIndex(head, "status"), lastIndex(head, "verified")
	if status < 0 || verified < 0 {
		return "", fmt.Errorf("row #%s: the header names no Status or no Verified column", num)
	}
	changed := 0
	for i := range old {
		if old[i] == cells[i] {
			continue
		}
		changed++
		a, b := strings.TrimSpace(old[i]), strings.TrimSpace(cells[i])
		if !(i == status && a == "implemented" && b == "verified") && !(i == verified && unmark(a) == "" && unmark(b) != "") {
			return "", fmt.Errorf("the rewrite changed cell %d of row #%s (%q → %q), which is neither Status implemented → verified nor the empty Verified cell", i, num, a, b)
		}
	}
	if changed != 2 {
		return "", fmt.Errorf("the rewrite changed %d cells of row #%s, want exactly Status and Verified", changed, num)
	}
	return now, nil
}
