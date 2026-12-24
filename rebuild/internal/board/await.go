package board

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Every brief at implemented or verified waits for someone. This file says for whom, from the brief's text, its
// Evidence and the latest recorded verification outcome.

const (
	waitUnchecked = iota
	waitHuman
	waitRework
	waitEnv
	waitRunner
	waitDesk
	waitPaused
	waitParked
)

// waitHeadings name the queues in the order of the constants above.
var waitHeadings = []string{"Could-not-check", "Awaiting human gate", "Awaiting implementer rework", "Environment-blocked",
	"Runner-pending", "Desk-actionable", "Paused stream", "Parked stream"}

// placement is the queue a brief waits in, whose it is, and their next act.
type placement struct {
	queue int
	owner string
	act   func() string
}

const (
	noEnvCommand = "no command recorded (`blocked-by: env`)"
	envBlocker   = "environment blocker, cite "
	noBlockerRef = "no blocker ref recorded"
	verifyDesk   = "verify-desk"
)

var (
	riskNamedRe   = regexp.MustCompile(`RISK-VALUE:\s*NAMED,\s*NOT DERIVED`)
	presenceRe    = regexp.MustCompile(`(?i)\bpresence[- ]gates?\b|\bgates?\s+presence\b`)
	billedRe      = regexp.MustCompile(`(?i)\b(billed|metered|live[- ]probe|externally[- ]authenticated)\b`)
	uncheckedRe   = regexp.MustCompile(`(?i)\bcould-not-check\b`)
	blockerRefRe  = regexp.MustCompile(`(^|[\s(\[])([A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)?)?#[0-9]+\b|/issues/[0-9]+\b`)
	codeSpanRe    = regexp.MustCompile("(`+)([^`\n]+?)(`+)")
	clusterMarkRe = regexp.MustCompile(`cluster-row \(pod-runner-pending, probe=([^)]+)\)`)
	runDateRe     = regexp.MustCompile(`\b(20[0-9]{2}-[01][0-9]-[0-3][0-9])\b`)
	baseCellRe    = regexp.MustCompile(`\bbase=([0-9a-f]{7,40}|-)\s+(red|green|absent|unproven|not-selected)\b(?:\s+rc=(-|\d+))?(?:\s*·\s*head=([^\s|]+))?`)
	deliveringRe  = regexp.MustCompile(`·\s*delivering=([0-9a-f]{7,40})(?:\s|$)`)
	baseOutputRe  = regexp.MustCompile(`\soutput=(sha256:[0-9a-f]{64}) log=(row-[0-9]{6}\.log)$`)

	outcomeKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+$`)

	onlineLanes = []string{"online", "live", "live-session", "cluster", "session"}
)

// outcome is a recorded result of one verification.
type outcome struct {
	Brief       string `json:"brief"`
	TS          string `json:"ts"`
	Outcome     string `json:"outcome"`
	BlockerKind string `json:"blocker_kind"`
	BlockerRef  string `json:"blocker_ref"`
	name        string // breaks a tie on time
	fault       string // why the fields beyond brief and ts could not be read
}

func (o *outcome) kind() string { return lower(o.BlockerKind) }

// result reads the outcome word: pass, fail, hold, or "" when it is not one.
func (o *outcome) result() string {
	switch lower(o.Outcome) {
	case "verified":
		return "pass"
	case "verify-fail", "fail":
		return "fail"
	case "blocked", "needs-context", "needs-dash":
		return "hold"
	}
	return ""
}

func (o *outcome) ref() string {
	if r := strings.TrimSpace(o.BlockerRef); r != "" && !strings.EqualFold(r, "none") {
		return r
	}
	return noBlockerRef
}

// outcomes are the latest record of each brief. A record dated ahead of the clock never wins.
type outcomes struct {
	latest map[string]*outcome
	ahead  map[string]bool
	unread string
}

const outcomeDir = "docs/streams/verify-outcomes"

// inTree words a read error with the repository's own path.
func inTree(err error, rel string) error {
	var at *fs.PathError
	if errors.As(err, &at) {
		return &fs.PathError{Op: at.Op, Path: rel, Err: at.Err}
	}
	return err
}

func readOutcome(line []byte) (o *outcome, digest string, err error) {
	o = &outcome{}
	var head struct {
		Brief string `json:"brief"`
		TS    string `json:"ts"`
	}
	switch line = bytes.TrimSpace(line); {
	case len(line) == 0:
		return nil, "", fmt.Errorf("empty verify-outcome record")
	case json.Unmarshal(line, &head) != nil:
		return nil, "", fmt.Errorf("invalid verify-outcome record JSON: %w", json.Unmarshal(line, &head))
	case strings.TrimSpace(head.Brief) == "":
		return nil, "", fmt.Errorf("verify-outcome record has no brief key")
	}
	if err := json.Unmarshal(line, o); err != nil {
		o.fault = err.Error()
	}
	o.Brief, o.TS = head.Brief, head.TS
	sum := sha256.Sum256(append(slices.Clone(line), '\n'))
	return o, hex.EncodeToString(sum[:])[:12], nil
}

func (v *View) outcomes() (all outcomes) {
	return once(v, "outcomes", func() outcomes {
		all := outcomes{latest: map[string]*outcome{}, ahead: map[string]bool{}}
		if _, err := os.Stat(v.root); err != nil {
			all.unread = fmt.Sprintf("cannot stat root %s: %v", v.root, err)
			return all
		}
		if err := v.readOutcomes(&all); err != nil {
			all.unread = "could-not-check: " + err.Error()
		}
		return all
	})
}

func (v *View) readOutcomes(all *outcomes) error {
	seen := map[string]bool{}
	add := func(o *outcome, digest, name, source string) {
		if seen[digest] {
			return
		}
		seen[digest] = true
		if o.fault != "" {
			o.fault = fmt.Sprintf("verify-outcome record %s: %s", source, o.fault)
		}
		o.name = name
		at, err := time.Parse(time.RFC3339, o.TS)
		if err == nil && at.After(v.now.Add(5*time.Minute)) {
			all.ahead[o.Brief] = true
			return
		}
		if cur := all.latest[o.Brief]; cur != nil {
			if was, _ := time.Parse(time.RFC3339, cur.TS); at.Before(was) || at.Equal(was) && name <= cur.name {
				return
			}
		}
		all.latest[o.Brief] = o
	}
	streams, err := v.readDir(v.path(outcomeDir))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot read %s: %w", path.Join(v.root, outcomeDir), inTree(err, outcomeDir))
	}
	for _, s := range streams {
		if !s.IsDir() {
			continue
		}
		dir := outcomeDir + "/" + s.Name()
		files, err := v.readDir(v.path(dir))
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", path.Join(v.root, dir), inTree(err, dir))
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			rel := dir + "/" + f.Name()
			raw, err := v.read(v.path(rel))
			if err != nil {
				return fmt.Errorf("cannot read record %s: %w", path.Join(v.root, rel), inTree(err, rel))
			}
			o, digest, err := readOutcome(raw)
			if err != nil {
				return fmt.Errorf("malformed verify-outcome record %s: %w", path.Join(v.root, rel), err)
			}
			add(o, digest, f.Name(), "record:"+path.Join(v.root, rel))
		}
	}
	// The older single-file logs are read leniently: a line that cannot be used is passed over.
	logs, _ := filepath.Glob(v.path("docs/streams/verify-outcomes*.jsonl"))
	for _, log := range logs {
		raw, err := v.read(log)
		if os.IsNotExist(err) {
			continue
		}
		shown := path.Join(v.root, v.rel(log))
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", shown, inTree(err, v.rel(log)))
		}
		for line := range bytes.SplitSeq(raw, []byte("\n")) {
			o, digest, err := readOutcome(line)
			if err != nil {
				continue
			}
			at, err := time.Parse(time.RFC3339, o.TS)
			if err != nil || !outcomeKeyRe.MatchString(o.Brief) {
				continue
			}
			_, num, _ := strings.Cut(o.Brief, "/")
			add(o, digest, fmt.Sprintf("%s-%s-%s.json", num, at.UTC().Format("20060102T150405Z"), digest), "legacy:"+shown)
		}
	}
	for _, o := range all.latest {
		if o.fault != "" {
			all.unread = o.fault
		}
	}
	return nil
}

// waiting is one brief's record as the queues read it.
type waiting struct {
	v                            *View
	s                            *Stream
	b                            *Brief
	file                         *BriefFile
	gate, blockedBy              string
	irreversible, repair, online bool
	path, verify, evidence       string
	rows                         []briefdoc.RowCells
	verdict                      briefdoc.Verdict
	blocker                      *outcome
}

func say(format string, a ...any) func() string {
	return func() string { return fmt.Sprintf(format, a...) }
}

func (v *View) placed(s *Stream, b *Brief) placement {
	return once(v, "placed "+s.Name+"/"+b.Num, func() placement {
		switch s.Status {
		case "paused":
			return placement{queue: waitPaused}
		case "parked":
			return placement{queue: waitParked}
		}
		w := waiting{v: v, s: s, b: b, gate: b.Gate, blockedBy: b.BlockedBy, evidence: b.Evidence}
		if unread := w.load(); unread != "" {
			return placement{waitUnchecked, verifyDesk, say("could-not-check: %s", unread)}
		}
		return w.place()
	})
}

func (w *waiting) load() (unread string) {
	for _, p := range w.v.briefPaths(w.s) {
		if num, ok := briefNum(p); ok && num == w.b.Num {
			w.path = p
			break
		}
	}
	if w.path == "" {
		return ""
	}
	raw, err := w.v.read(w.path)
	if err != nil {
		return fmt.Sprintf("cannot read %s: %v", w.path, err)
	}
	if content := strings.ReplaceAll(string(raw), "\r\n", "\n"); hasFrontmatter(content) {
		if bf, err := w.v.brief(w.path); err == nil && bf != nil {
			w.file = bf
			w.irreversible = lower(bf.Risk["irreversible"]) == "yes"
			if w.gate == "" {
				w.gate = bf.Gate
			}
			if w.blockedBy == "" {
				w.blockedBy = bf.BlockedBy
			}
			f, err := briefdoc.ParseFields(briefdoc.Frontmatter(content))
			w.repair = err != nil || !in(lower(f.Values["in-repair"]), "no", "false", "none", "")
			w.online = in(lower(f.Values["verify-lane"]), onlineLanes...)
		}
	}
	w.verify, w.evidence = sectionsOf(string(raw))
	briefdoc.VerifyTable(w.verify, func(r briefdoc.RowCells) { w.rows = append(w.rows, r) })
	return ""
}

func (w *waiting) place() placement {
	unchecked := func(format string, a ...any) placement {
		return placement{waitUnchecked, verifyDesk, say("could-not-check: "+format, a...)}
	}
	if hidden := hiddenFrom(w.evidence); hidden != "" {
		return unchecked("Evidence holds an unterminated HTML comment (`%s`) — every row after it is hidden", hidden)
	}
	w.verdict = briefdoc.LastVerdict(w.evidence, false)
	all := w.v.outcomes()
	id := w.s.Name + "/" + w.b.Num
	last := all.latest[id]
	switch {
	case all.unread != "":
		return unchecked("verify-outcome records unreadable: %s", all.unread)
	case all.ahead[id]:
		return unchecked("a verify-outcome record for this brief is dated beyond the clock-skew tolerance — it never wins, so the latest state is unknown")
	case last != nil && last.result() == "":
		return unchecked("the latest verify-outcome record has an unrecognised outcome %q", last.Outcome)
	case last == nil && w.verdict == briefdoc.VerdictFail:
		return unchecked("Evidence's last verdict is FAIL but no verify-outcome record names this brief — the blocker class is unrecorded")
	}
	blocker, unordered := standingBlocker(last, w.verdict, w.evidence)
	if unordered != "" {
		return unchecked("%s", unordered)
	}
	w.blocker = blocker
	unrun := w.runs(false)
	if w.verdict == briefdoc.VerdictPass && (w.gate == "human" || w.irreversible) ||
		w.gate == "human" && w.b.Status == "verified" && w.verdict != briefdoc.VerdictFail {
		if w.witnessFirst() {
			return placement{waitDesk, verifyDesk, w.witnessAct}
		}
		if blocker != nil {
			return placement{waitHuman, "driver", w.heldAct}
		}
		return placement{waitHuman, "driver", w.signOff}
	}
	kind := ""
	if blocker != nil {
		kind = blocker.kind()
	}
	switch {
	case in(kind, "implementation", "check-definition") && blockerRefRe.MatchString(strings.TrimSpace(blocker.BlockerRef)):
		return placement{waitRework, "worker", say("fix, cite %s", strings.TrimSpace(blocker.BlockerRef))}
	case kind == "human-action":
		return placement{waitHuman, "driver", say("human action, cite %s", blocker.ref())}
	}
	if w.b.Status == "verified" && w.gate == "model" && in(strings.TrimSpace(w.b.Reviewed), "", "—", "-") && blocker == nil {
		return placement{waitRunner, "CI auto-flip", say("none; stuck after one main run → file")}
	}
	if act, blocked := w.envAct(unrun); blocked {
		return placement{waitEnv, "operator", say("%s", act)}
	}
	if w.gate == "model" && len(unrun) > 0 && w.verdict != briefdoc.VerdictFail && blocker == nil &&
		!slices.ContainsFunc(unrun, func(r rowRuns) bool { return !r.offline() }) {
		return placement{waitRunner, "verify runner", say("none")}
	}
	if w.needsJudge(unrun) {
		return placement{waitDesk, verifyDesk, say("dispatch one judge")}
	}
	return placement{waitDesk, verifyDesk, say("triage, then re-bucket")}
}

// witnessFirst is whether a passed brief still lacks the witnesses its closing gate will ask for, and a run can add them.
func (w *waiting) witnessFirst() bool {
	if w.b.Status != "implemented" || w.verdict != briefdoc.VerdictPass || w.repair || w.online ||
		w.blocker != nil && !(w.blocker.result() == "hold" && w.blocker.kind() == "human-action") {
		return false
	}
	if _, blocked := w.envAct(w.runs(true)); blocked {
		return false
	}
	return len(w.witnessGaps()) > 0
}

// witnessGaps are the rows with no run recorded, and the risky ones with no run of the base commit.
func (w *waiting) witnessGaps() (ids []string) {
	if w.path == "" {
		return nil
	}
	missing := func(verify, evidence string, unmet func(VerifyRow, []EvidenceRow) bool) {
		rows := evidenceRows(evidence)
		for _, r := range compileRows(verify) {
			if unmet(r, rows[r.ID]) {
				ids = append(ids, r.ID)
			}
		}
	}
	missing(w.verify, w.evidence, func(_ VerifyRow, rows []EvidenceRow) bool { return lastWitness(rows) == nil })
	if plan, refusal := w.v.acceptance(&BriefFile{Path: w.path, Verify: w.verify, Evidence: w.evidence}); refusal == "" {
		risky := w.file != nil && w.file.anyRisk()
		missing(plan.Verify, plan.Evidence, func(r VerifyRow, rows []EvidenceRow) bool {
			last := lastWitness(rows)
			return (risky || liveRowRe.MatchString(r.RiskText)) && (last == nil || last.command != oneSpaced(r.Command) || !last.sawBase())
		})
	}
	var ordered []string
	for _, r := range compileRows(w.verify) {
		if slices.Contains(ids, r.ID) {
			addOnce(&ordered, r.ID)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		addOnce(&ordered, id)
	}
	return ordered
}

// lastWitness is the latest row a runner wrote among those for one Verify row.
func lastWitness(rows []EvidenceRow) (last *witness) {
	for _, r := range rows {
		if w := r.witness(); w != nil {
			last = w
		}
	}
	return last
}

// sawBase is whether the run also records what the row did without the change.
func (w *witness) sawBase() bool {
	if len(w.cells) < 7 {
		return false
	}
	cell := w.cells[6]
	m := baseCellRe.FindStringSubmatch(cell)
	if m == nil || m[2] == "not-selected" {
		return false
	}
	ran := in(m[2], "red", "green")
	if out, log := strings.Count(cell, "output="), strings.Count(cell, "log="); out+log > 0 &&
		(!ran || out != 1 || log != 1 || !baseOutputRe.MatchString(strings.TrimSpace(cell))) {
		return false
	}
	n := strings.Count(cell, "delivering=")
	return n == 0 || n == 1 && (ran || m[2] == "absent") && deliveringRe.MatchString(cell)
}

func (w *waiting) witnessAct() string {
	ids := w.witnessGaps()
	for i, id := range ids {
		ids[i] = "#" + id
	}
	at, err := filepath.Rel(w.v.root, w.path)
	if err != nil || strings.HasPrefix(at, "..") {
		at = w.path
	}
	return "gather the close-gate witnesses before sign-off: run " +
		fmt.Sprintf("%s`statusgen verifyrun --fail-first --brief %s` and commit the witness table: the close gate refuses this PASS until Verify row(s) %s carry their witnesses (an execution witness on every row, a fail-first Base cell on each risk-bearing row)", "", at, strings.Join(ids, ", "))
}

func (w *waiting) heldAct() string {
	kind, result := w.blocker.kind(), w.blocker.result()
	if !in(kind, "implementation", "check-definition", "human-action", "environment") {
		kind = "no recognised kind"
	}
	ref := w.blocker.ref()
	if ref != noBlockerRef {
		ref = "cite " + ref
	}
	return fmt.Sprintf("resolve the recorded blocker before sign-off: %s (%s), %s", result, kind, ref)
}

func (w *waiting) signOff() string {
	if w.gate == "human" && (w.b.Status == "verified" || strictPass(w.evidence) && !w.v.heldUnanswered(w.file, w.evidence)) {
		return "close the sign-off card"
	}
	return "sign off the PASS verdict (no sign-off card is raised for this brief)"
}

var (
	heldWordRe    = regexp.MustCompile(`(?i)\b(HELD|could-not-check)\b`)
	heldCommentRe = regexp.MustCompile(`(?s)<!--(?:>|->|.*?-->)`)
)

// heldUnanswered is whether a passed brief's Evidence still records a refused row nobody has answered.
func (v *View) heldUnanswered(bf *BriefFile, evidence string) bool {
	text := evidence
	for i := 0; i < 8 && heldCommentRe.MatchString(text); i++ {
		text = heldCommentRe.ReplaceAllString(text, "")
	}
	if !heldCommentRe.MatchString(text) && !heldWordRe.MatchString(evidence) && !heldWordRe.MatchString(text) && !strings.Contains(evidence, "~~") {
		return false
	}
	gap("refused rows of a passed human gate")
	return false
}

// standingBlocker is the recorded result that still stands in the way. A fail is answered by a pass run on a later day.
func standingBlocker(last *outcome, verdict briefdoc.Verdict, evidence string) (blocker *outcome, unordered string) {
	if last == nil || last.result() == "pass" {
		return nil, ""
	}
	if last.result() == "hold" || verdict != briefdoc.VerdictPass {
		return last, ""
	}
	recorded := ""
	if at, err := time.Parse(time.RFC3339, strings.TrimSpace(last.TS)); err == nil {
		recorded = at.UTC().Format(time.DateOnly)
	}
	passed := passDate(evidence)
	switch {
	case passed == "" || recorded == "":
		return nil, fmt.Sprintf("the latest verify-outcome record is a fail (%s) and the Evidence's live verdict is PASS, but the two cannot be ordered (record date %q, PASS run date %q)", lower(last.Outcome), recorded, passed)
	case recorded < passed:
		return nil, ""
	}
	return last, ""
}

// passDate is the newest date written at or above the last live verdict.
func passDate(evidence string) (at string) {
	newest := ""
	briefdoc.WalkVerdictLines(evidence, func(line string, tokens []briefdoc.Verdict) {
		for _, m := range runDateRe.FindAllString(line, -1) {
			if _, ok := isoDate(m); ok && m > newest {
				newest = m
			}
		}
		if briefdoc.LastPassFail(tokens) != briefdoc.VerdictNone {
			at = newest
		}
	})
	return at
}

// rowRuns is a Verify row with what its Evidence rows say of a run that did not happen.
type rowRuns struct {
	briefdoc.RowCells
	parked, unchecked bool
}

func (w *waiting) runs(all bool) (out []rowRuns) {
	rows := evidenceRows(w.evidence)
	for i, r := range w.rows {
		id := briefdoc.NormalizeRowID(r.Num)
		if id == "" {
			id = strconv.Itoa(i + 1)
		}
		u, done := rowRuns{RowCells: r}, false
		for _, e := range rows[id] {
			switch {
			case clusterMarkRe.MatchString(e.Text):
				u.parked = true
			case uncheckedRe.MatchString(inlineCodeRe.ReplaceAllString(readSetAnyRe.ReplaceAllString(e.Text, ""), "")):
				u.unchecked = u.unchecked || codeSpanRe.MatchString(e.Text)
			default:
				done = done || e.complete()
			}
		}
		if all || !done {
			out = append(out, u)
		}
	}
	return out
}

func (r rowRuns) class() string { return rowClass(r.Classed, r.Class) }
func (r rowRuns) billed() bool {
	return billedRe.MatchString(r.Command + " " + r.Expect + " " + r.Class)
}

// offline is whether the verify runner can run the row by itself.
func (r rowRuns) offline() bool {
	return in(r.class(), classCI, classCheck) && rowShell(r.Shell) == "sh" && !r.billed()
}

func (w *waiting) envAct(rows []rowRuns) (act string, blocked bool) {
	for _, r := range rows {
		if r.class() == classCluster || r.parked || r.billed() || r.unchecked {
			return spanContent(r.Command), true
		}
	}
	if w.blocker != nil && w.blocker.kind() == "environment" {
		return envBlocker + w.blocker.ref(), true
	}
	return noEnvCommand, w.blockedBy == "env"
}

func (w *waiting) needsJudge(unrun []rowRuns) bool {
	return riskNamedRe.MatchString(w.evidence) || presenceRe.MatchString(w.verify) ||
		slices.ContainsFunc(unrun, func(r rowRuns) bool { return in(r.class(), "gate:model", "gate:human") }) ||
		w.blocker != nil && in(w.blocker.kind(), "", "unknown")
}

// spanContent unwraps a cell that is one code span.
func spanContent(cell string) string {
	c := strings.TrimSpace(cell)
	if m := codeSpanRe.FindStringSubmatch(c); m != nil && len(m[1]) == len(m[3]) && len(m[0]) == len(c) {
		return strings.TrimSpace(m[2])
	}
	return c
}

// tally counts the waiting briefs by queue, and the done ones.
func (v *View) tally(streams []*Stream) (queue [waitParked + 1]int, total, done int) {
	for _, s := range streams {
		for i := range s.Briefs {
			switch b := &s.Briefs[i]; b.Status {
			case "done":
				done++
			case "implemented", "verified":
				total++
				queue[v.placed(s, b).queue]++
			}
		}
	}
	return queue, total, done
}

const debtLimit = 10

// debt is the desk's own backlog of verification, breached when it is large or outnumbers what is done.
func (v *View) debt(streams []*Stream) (desk, unchecked, done int, breached bool) {
	queue, _, done := v.tally(streams)
	unchecked = queue[waitUnchecked]
	desk = queue[waitDesk] + unchecked
	return desk, unchecked, done, desk > debtLimit || desk > done
}

func verificationDebt(v *View) (r report) {
	desk, unchecked, done, breached := v.debt(v.checked)
	if !breached {
		return r
	}
	count := fmt.Sprintf("%d desk-actionable", desk)
	if unchecked > 0 {
		count += fmt.Sprintf(" (%d of them could-not-check)", unchecked)
	}
	r.note("verification debt: %s awaiting vs %d done — the queue is the constraint; drain before dispatching new implementation work", count, done)
	return r
}
