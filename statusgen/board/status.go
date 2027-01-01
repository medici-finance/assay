package board

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// statusSections is STATUS.md, in order. A section that writes nothing is left out.
var statusSections = []func(*Board, *md){
	header, rollup, parked, nextUp, deliveryWaits, rerunSection, waitingChecks, driveSections, recordOwed,
	intakeQueue, onlyYou, awaitingQueues, signedOffAnyway, authorAlone, gateAge, findings, totals, problems,
}

// Status renders STATUS.md.
func (b *Board) Status() string {
	w := &md{}
	for _, s := range statusSections {
		s(b, w)
	}
	return strings.TrimRight(w.String(), "\n") + "\n"
}

func header(b *Board, w *md) {
	w.line("<!-- GENERATED FILE — do not edit. Written from docs/streams by statusgen on main. -->")
	w.heading(1, "Project Status")
	if b.t.Repo != "" {
		w.line("_Repo: `%s`. Other repositories have their own board._", b.t.Repo)
	}
}

var tracks = []struct{ name, heading string }{
	{"product", "Product"}, {"platform", "Platform"}, {"ecosystem", "Ecosystem"}, {"", "Other"},
}

func link(s *tree.Stream) string {
	return fmt.Sprintf("[%s](docs/streams/%s/README.md)", s.Name, s.Name)
}

type tally struct{ done, live, withdrawn, unbacked, unrun int }

func (b *Board) count(s *tree.Stream) (c tally) {
	for _, br := range s.Briefs {
		switch br.State.Status {
		case fact.Withdrawn:
			c.withdrawn++
			continue
		case fact.Done:
			c.done++
		}
		c.live++
		m := b.Marks(br)
		c.unbacked += min(1, len(m.Unbacked))
		c.unrun += min(1, len(m.Unrun))
	}
	return c
}

// line is one stream of the roll-up.
type line struct {
	*tree.Stream
	tally
}

func (b *Board) lines(ss []*tree.Stream) (out []line) {
	for _, s := range ss {
		out = append(out, line{s, b.count(s)})
	}
	return out
}

func progress(s line) string { return fmt.Sprintf("%d/%d", s.done, s.live) }

func touched(s line) string {
	if s.LastTouch.IsZero() {
		return ""
	}
	return s.LastTouch.Format(time.DateOnly)
}

func streamNotes(s line) string {
	var out []string
	if s.External != "" {
		out = append(out, "→ "+s.External)
	}
	if s.Tiering != "" {
		out = append(out, s.Tiering)
	}
	c := s.tally
	for _, n := range []struct {
		n    int
		what string
	}{{c.withdrawn, "withdrawn"}, {c.unbacked, "closed with no independent run*"}, {c.unrun, "closed with a risk-bearing check never run‡"}} {
		if n.n > 0 {
			out = append(out, fmt.Sprintf("%d %s", n.n, n.what))
		}
	}
	return strings.Join(out, " · ")
}

var streamColumns = []column[line]{
	{"Stream", func(s line) string { return link(s.Stream) }},
	{"Priority", func(s line) string { return s.Priority }},
	{"Status", func(s line) string { return s.Status }},
	{"Briefs done", progress},
	{"Last touched", touched},
	{"Notes", streamNotes},
}

func (b *Board) streams(keep func(*tree.Stream) bool) []*tree.Stream {
	var out []*tree.Stream
	for _, s := range b.t.Streams {
		if keep(s) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(x, y *tree.Stream) int { return cmp.Compare(x.Name, y.Name) })
	return out
}

func rollup(b *Board, w *md) {
	w.heading(2, "Roll-up")
	for _, tr := range tracks {
		group := b.streams(func(s *tree.Stream) bool { return s.Track == tr.name && s.Status != "parked" })
		if len(group) > 0 {
			w.heading(3, "%s", tr.heading)
			table(w, streamColumns, b.lines(group))
		}
	}
}

func parked(b *Board, w *md) {
	group := b.streams(func(s *tree.Stream) bool { return s.Status == "parked" })
	if len(group) == 0 {
		return
	}
	w.heading(2, "Parked")
	table(w, append(slices.Clone(streamColumns[:2]), streamColumns[3:]...), b.lines(group))
}

// label is how a brief reads in a queue: number, title, and what a picker must know first.
func label(br *tree.Brief, problem bool) string {
	s := ""
	if br.ExecTier == "strong" {
		s += " [exec:strong]"
	}
	if br.HomedIn != "" {
		s += " [homed→" + br.HomedIn + "]"
	}
	return s + mark(problem)
}

func mark(problem bool) string {
	if problem {
		return " [problem]"
	}
	return ""
}

func points(d *Decision) string {
	if d.Boost > 0 {
		return fmt.Sprintf("%d + %d (drive:%s)", d.Score, d.Boost, d.Drive)
	}
	return strconv.Itoa(d.Score)
}

var queueColumns = []column[*Decision]{
	{"Stream", func(d *Decision) string { return d.ID.Stream() }},
	{"Brief", func(d *Decision) string { return d.ID.Num() + " — " + d.brief.Title + label(d.brief, d.problem) }},
	{"Wave", func(d *Decision) string { return strconv.Itoa(d.brief.Wave) }},
	{"Score", points},
}

// heldLines are the holds worth naming brief by brief, because somebody can clear them.
var heldLines = []struct {
	code Code
	what string
}{
	{OnHold, "On hold until a human rules"},
	{Environment, "Blocked by the environment; an operator clears it"},
	{HomedElsewhere, "Homed in another repository; start them there"},
	{Delivered, "Already landed but still open on the board; the next run records it, or see below"},
	{Unproven, "A merge names it but does not prove it landed; an operator checks the merge"},
	{NextDoor, "A change in another repository says it is work on it; read what it covers, then record the delivery, or cite it as partial"},
	{Finding, "Held by an open finding"},
	{QueueBreached, "Measure a queue that is over its limit; drain it first"},
	{NoBrief, "Listed with no brief file"},
}

func nextUp(b *Board, w *md) {
	w.heading(2, "Next up")
	if !b.Claims.Known {
		w.note("**DEGRADED — claim filtering did not run:** %s. Some rows below may already be in flight, and streams with a concurrency limit offer nothing. Do not dispatch from this board.", b.Claims.Why)
	}
	if b.Claims.Stale != "" {
		w.note("**COULD NOT CHECK — dead claims:** %s. Branches whose PR is finished still count, so rows may be missing.", b.Claims.Stale)
	}
	if b.Unlanded != "" {
		w.note("**COULD NOT CHECK — landed work:** %s, so a brief below may already have landed in a pull request that names it only in its body.", b.Unlanded)
	}
	if b.Beside {
		w.note("**COULD NOT CHECK — work next door:** not every repository that this one registers could be searched here, so a brief below may already have landed in one of them. `statusgen lint landed --all` says which.")
	}
	for _, r := range b.Drives.Refused {
		w.note("**DRIVE NOT APPLIED — %s.** No score below carries it.", r)
	}
	for _, d := range b.Drives.Active {
		w.note("**ACTIVE DRIVE — `%s`** (%s, +%d, %s to %s). Boosted rows show base + boost.", d.Slug, d.Intensity, intensityPoints[d.Intensity], d.Starts, d.Expires)
		if d.Share > maxDriveShare {
			w.note("**DRIVE COVERAGE — `%s`** covers %.0f%% of what could start, so each of its briefs gets less.", d.Slug, d.Share*100)
		}
	}
	for _, l := range heldLines {
		var ids []string
		for _, d := range b.Decisions {
			if r := d.has(l.code); r != nil && open(d.brief.State.Status) && d.brief.Stream.Status == "active" {
				id := string(d.ID)
				if r.Ref != "" {
					id += " → " + r.Ref
				}
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			w.note("**%s (%d):** %s.", l.what, len(ids), strings.Join(ids, ", "))
		}
	}
	b.heldBack(w)
	if len(b.Queue) == 0 {
		w.line("_Nothing can start: every open brief is held._")
		return
	}
	table(w, queueColumns, b.Queue)
}

func (b *Board) heldBack(w *md) {
	eligible := 0
	byCap, byStream := map[Code]int{}, map[string]int{}
	for _, d := range b.Decisions {
		if !d.Eligible() {
			continue
		}
		eligible++
		for _, r := range d.Reasons {
			if r.isCap() {
				byCap[r.Code]++
				if r.Code != SpanCap && r.Code != DriveCap {
					byStream[d.ID.Stream()]++
				}
			}
		}
	}
	if eligible == 0 {
		return
	}
	held := ""
	if len(byCap) > 0 {
		held = "; held back: " + counts(byCap)
	}
	w.line("_Next-up: %d of %d that could start%s. At most %d at a time, and %d of a stream unless it sets less._", len(b.Queue), eligible, held, b.Limits.Span, b.Limits.PerStream)
	if len(byStream) > 0 {
		w.line("_At their stream's limit: %s._", counts(byStream))
	}
}

func counts[K ~string](m map[K]int) string {
	keys := slices.SortedFunc(maps.Keys(m), func(x, y K) int { return cmp.Or(m[y]-m[x], cmp.Compare(x, y)) })
	for i, k := range keys {
		keys[i] = K(fmt.Sprintf("%s (%d)", k, m[k]))
	}
	return strings.Join(strs(keys), ", ")
}

func strs[K ~string](in []K) []string {
	out := make([]string, len(in))
	for i := range in {
		out[i] = string(in[i])
	}
	return out
}

// deliveryWaits shows each brief that is to start from what another delivered: what holds it, or the
// receipt that lets it start and the commit to start from.
func deliveryWaits(b *Board, w *md) {
	var rows []Transfer
	for _, d := range b.Decisions {
		if d.brief.State.Status == fact.Todo {
			rows = append(rows, b.Transfers(d)...)
		}
	}
	if len(rows) == 0 {
		return
	}
	w.heading(2, "Waiting on a delivery")
	table(w, []column[Transfer]{
		{"Consumer", func(x Transfer) string { return x.Consumer }},
		{"Producer", func(x Transfer) string { return x.Producer }},
		{"Receipt or hold", func(x Transfer) string {
			if x.Digest == "" {
				return x.Reason
			}
			return fmt.Sprintf("receipt `%s` @ `%.12s` (check %s %s)", x.Digest, x.Landing, x.Contract, x.Result)
		}},
		{"Owner", func(x Transfer) string {
			if x.Digest != "" {
				return "consumer's worker"
			}
			return x.Owner
		}},
		{"Next act", func(x Transfer) string { return x.Next }},
	}, rows)
}

type waitingCheck struct {
	b *tree.Brief
	c fact.Check
}

// waitingChecks names them in finished briefs too: those stay finished, and nobody runs the check.
func waitingChecks(b *Board, w *md) {
	var rows []waitingCheck
	for _, d := range b.Decisions {
		for _, c := range d.brief.Checks {
			if c.Waits != "" && d.brief.State.Status != fact.Withdrawn {
				rows = append(rows, waitingCheck{d.brief, c})
			}
		}
	}
	if len(rows) == 0 {
		return
	}
	w.heading(2, "Checks that wait for a builder (%d)", len(rows))
	table(w, []column[waitingCheck]{
		{"Brief", func(x waitingCheck) string { return string(x.b.ID) }},
		{"Status", func(x waitingCheck) string { return string(x.b.State.Status) }},
		{"Check", func(x waitingCheck) string { return x.c.ID }},
		{"What it waits for", func(x waitingCheck) string { return x.c.Waits }},
	}, rows)
}

var driveMeaning = map[string]string{
	"ROLLING":             "work can start or is under way",
	"WAITING-ON-OPERATOR": "only an operator can move it",
	"WAITING-ON-REVIEW":   "only review or sign-off is left",
	"STUCK":               "nothing can start and nobody is named to unblock it",
}

func driveSections(b *Board, w *md) {
	for _, st := range b.Drives.Status {
		DriveSection(w, st, b.Now)
	}
}

// Drive is the section of one drive, or "" when no such drive is in force.
func (b *Board) Drive(slug string) string {
	w := &md{}
	for _, st := range b.Drives.Status {
		if st.Slug == slug {
			DriveSection(w, st, b.Now)
		}
	}
	return w.String()
}

// DriveSection renders one drive; a document may embed the same text.
func DriveSection(w *md, st DriveStatus, now time.Time) {
	w.heading(2, "Drive: `%s`", st.Slug)
	w.line("**State:** `%s` — %s.", st.State, driveMeaning[st.State])
	if len(st.Acts) > 0 {
		w.line("**Waiting on you:**")
		table(w, []column[DriveItem]{
			{"Unblocks", func(i DriveItem) string { return i.Ref }},
			{"Age", func(i DriveItem) string { at, _ := day(i.Since); return fmt.Sprintf("%dd", daysBetween(at, now)) }},
		}, st.Acts)
	}
	w.line("**Progress:** %d/%d briefs done.", st.Progress[0], st.Progress[1])
	for _, s := range []struct{ heading, stage string }{
		{"In-flight", stInFlight}, {"Blocked on review", stReview}, {"Frontier next", stReady},
	} {
		w.line("**%s:**", s.heading)
		w.list(st.Briefs[s.stage])
	}
}

func recordOwed(b *Board, w *md) {
	if len(b.Owed) == 0 && b.Unlanded == "" {
		return
	}
	w.heading(2, "Delivered, record owed (%d)", len(b.Owed))
	if b.Unlanded != "" {
		w.note("**INCOMPLETE — not known without the forge:** %s. Work whose brief is named only in a pull request's body is missing from this list and may still be offered above.", b.Unlanded)
	}
	if len(b.Owed) == 0 {
		return
	}
	table(w, []column[Owed]{
		{"Brief", func(o Owed) string { return string(o.ID) + mark(b.byID[o.ID].problem) }},
		{"Row", func(o Owed) string { return string(o.Status) }},
		{"Delivery PR", func(o Owed) string { return o.Delivery }},
		{"Missing", func(o Owed) string { return strings.Join(strs(o.Missing), "; ") }},
		{"Next act", func(o Owed) string { return o.Act.String() }},
		{"Owner", func(o Owed) string { return o.Owner }},
	}, b.Owed)
}

func intakeQueue(b *Board, w *md) {
	w.heading(2, "Intake queue")
	in := b.Intake
	switch {
	case in.Why != "":
		w.line("_COULD NOT CHECK — %s._", in.Why)
	case in.Untriaged == 0:
		w.line("_0 untriaged entries._")
	case in.Oldest == "":
		w.line("_%d untriaged, none with a readable date._", in.Untriaged)
	default:
		w.line("_%d untriaged (%d over %d days, oldest %s at %dd)._", in.Untriaged, in.Late, lateDays, in.Oldest, in.OldestAge)
	}
}

// actText is how each kind of act reads; %s is what to act on.
var actText = map[string]string{
	actMend:          "mend what made checks %s fail: the work, or the check where it asks for the wrong thing",
	actRepeat:        "run checks %s again: the last answer was a failure, and no check shows it now",
	actRepeatThere:   "run where it can: `%s`; the last answer was a failure, and no check shows it now",
	actRead:          "mend the record, if it reads the same in a full clone of main: %s",
	actWitness:       "run checks %s again with a witness before sign-off",
	actCard:          "close the sign-off card",
	actCardRemarks:   "close the sign-off card, which also rules on the open remarks %s",
	actCardAnswer:    "answer %s in a comment on the sign-off card, then close it",
	actSentBack:      "do what a human asks for on the sign-off card, where %s was sent back",
	actWaits:         "a builder mends what waits: %s",
	actLift:          "rule on the hold %s, then lift it",
	actSign:          "sign off the passing run",
	actFix:           "fix, cite %s",
	actHuman:         "do what %s asks",
	actAfter:         "what %s asked of a person is done",
	actApproved:      "the changed checks are approved; %s may still ask a person for more",
	actMark:          "do what %s asks; where only a person may, say so there and label it " + tree.AsksAPerson,
	actReadAct:       "read whether a person did what %s asks; that was not read here",
	actFlip:          "none; stuck after one main run → file",
	actEnvironment:   "environment blocker, cite %s",
	actRunCheck:      "run where it can: `%s`",
	actRunner:        "none",
	actJudge:         "dispatch one judge",
	actExplainHold:   "say why the last run was held: every check passed in it and it names no blocker",
	actAnswer:        "run checks %s: no run has answered them as they are written now",
	actGate:          "the gate still asks: %s",
	actMove:          "none: every check passed, the next flip run moves it",
	actFile:          "no issue names the recorded blocker; file one: %s",
	actTriage:        "triage, then re-bucket",
	actNone:          "none: nothing waits on it",
	actFileIssue:     "file the decision issue; the driver then rules",
	actRule:          "rule on %s",
	actRecordOutcome: "record the delivery so the row advances",
}

func (a Act) String() string {
	if a.Then != "" {
		return Act{Kind: a.Kind, Ref: a.Ref}.String() + "; then " + a.Then
	}
	s := actText[a.Kind]
	if a.Kind == actCard && a.Ref != "" {
		s += "; the run that passed says that a person is needed at %s"
	}
	if strings.Contains(s, "%s") {
		ref := a.Ref
		if ref == "" {
			ref = "nothing recorded"
		}
		return fmt.Sprintf(s, strings.Trim(ref, "`"))
	}
	return s
}

var buckets = []struct {
	bucket        Bucket
	heading, noun string
	always        bool
}{
	{HumanGate, "Awaiting human gate", "for the driver", true},
	{OnlyYou, "", "only a person can do", false},
	{Rework, "Awaiting implementer rework", "for workers", true},
	{EnvBlocked, "Environment-blocked", "for an operator", true},
	{Runner, "Runner-pending", "runner-pending", true},
	{Desk, "Desk-actionable", "for the desk", true},
	{Unchecked, "Could-not-check", "could-not-check", false},
	{Shelved, "In a paused or parked stream", "shelved", false},
}

func runCell(e *fact.Event) string {
	if e == nil {
		return ""
	}
	who := ""
	if e.By.Login != "" {
		who = e.By.Called()
	}
	return strings.TrimSpace(e.At.Format(time.DateOnly) + " " + who + " @ " + short(e.Commit))
}

func cells(b *tree.Brief) (verified, reviewed string) {
	if b.Legacy != nil {
		return b.Legacy.Verified, b.Legacy.Reviewed
	}
	return runCell(b.State.LastRun), runCell(b.State.Review)
}

var waitColumns = []column[Wait]{
	{"Stream", func(x Wait) string { return x.ID.Stream() }},
	{"Brief", func(x Wait) string { return x.ID.Num() + label(x.brief, x.problem) }},
	{"Status", func(x Wait) string { return string(x.Status) + x.marks.String() }},
	{"Score", func(x Wait) string { return strconv.Itoa(x.Score) }},
	{"_Blocked_", func(x Wait) string { return strconv.Itoa(x.Blocked) }},
	{"Age", func(x Wait) string { return x.Age }},
	{"Owner", func(x Wait) string { return x.Owner }},
	{"Next act", func(x Wait) string { return x.Act.String() }},
	{"Verified", func(x Wait) string { v, _ := cells(x.brief); return v }},
	{"Reviewed", func(x Wait) string { _, r := cells(x.brief); return r }},
}

func awaitingQueues(b *Board, w *md) {
	by := map[Bucket][]Wait{}
	for _, x := range b.Waiting {
		by[x.Bucket] = append(by[x.Bucket], x)
	}
	var parts []string
	for _, k := range buckets {
		if k.always || len(by[k.bucket]) > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", len(by[k.bucket]), k.noun))
		}
	}
	w.heading(2, "Awaiting verification / review (%d: %s)", len(b.Waiting), strings.Join(parts, " · "))
	w.line("_Highest score first: priority + idle days × %d + value + %d per brief waiting on it. `*` closed with no independent run; `‡` closed with a risk-bearing check never run._", pointsPerIdleDay, pointsPerBlocked)
	if b.Debt.Breached() {
		w.note("**The desk owes %d judgements against %d done.** Drain this queue before starting new work.", b.Debt.Desk, b.Debt.Done)
	}
	for _, k := range buckets {
		if k.heading != "" && (k.always || len(by[k.bucket]) > 0) {
			w.heading(3, "%s (%d)", k.heading, len(by[k.bucket]))
			table(w, waitColumns, by[k.bucket])
		}
	}
}

// signedOffAnyway lists the sign-offs whose latest run says otherwise. The state stands; a person
// who reads the board must see both.
func signedOffAnyway(b *Board, w *md) {
	rows := slices.DeleteFunc(slices.Clone(b.Decisions), func(d *Decision) bool { return d.Against == nil })
	if len(rows) == 0 {
		return
	}
	w.heading(2, "Signed off, but the last run did not pass (%d)", len(rows))
	table(w, []column[*Decision]{
		{"Brief", func(d *Decision) string { return string(d.ID) + mark(d.problem) }},
		{"Status", func(d *Decision) string { return string(d.brief.State.Status) }},
		{"Last run", func(d *Decision) string { return d.Against.Verdict.String() + " — " + runCell(d.brief.State.LastRun) }},
		{"Checks that did not pass", func(d *Decision) string { return d.Against.checks() }},
		{"Reviewed", func(d *Decision) string { _, r := cells(d.brief); return r }},
	}, rows)
}

// authorAlone lists the briefs that only their author verified. A person accepted that, and says why.
func authorAlone(b *Board, w *md) {
	rows := slices.DeleteFunc(slices.Clone(b.Decisions), func(d *Decision) bool { return d.Alone == nil })
	if len(rows) == 0 {
		return
	}
	w.heading(2, "Verified by nobody but the author (%d)", len(rows))
	table(w, []column[*Decision]{
		{"Brief", func(d *Decision) string { return string(d.ID) + mark(d.problem) }},
		{"Status", func(d *Decision) string { return string(d.brief.State.Status) }},
		{"Author", func(d *Decision) string { return d.Alone.Author }},
		{"What a person said", func(d *Decision) string { return d.Alone.Word }},
	}, rows)
}

// gateAge shows, per stream, the human-gated brief that has waited longest.
func gateAge(b *Board, w *md) {
	oldest := map[string]Wait{}
	for _, x := range b.Waiting {
		if x.brief.Gate != "human" {
			continue
		}
		if was, ok := oldest[x.ID.Stream()]; !ok || waitsLonger(x, was) {
			oldest[x.ID.Stream()] = x
		}
	}
	rows := slices.SortedFunc(maps.Values(oldest), func(x, y Wait) int {
		switch {
		case waitsLonger(x, y):
			return -1
		case waitsLonger(y, x):
			return 1
		}
		return cmp.Compare(x.ID, y.ID)
	})
	w.heading(2, "Age at the human gate")
	table(w, []column[Wait]{
		{"Stream", func(x Wait) string { return x.ID.Stream() }},
		{"Oldest at gate", func(x Wait) string { return x.Age }},
		{"Brief", func(x Wait) string { return x.ID.Num() }},
	}, rows)
}

// waitsLonger puts an unknown age last: it is not zero, but nothing can be claimed about it.
func waitsLonger(x, y Wait) bool {
	a, b := changed(x.brief), changed(y.brief)
	if a.IsZero() || b.IsZero() {
		return b.IsZero() && !a.IsZero()
	}
	return a.Before(b)
}

func findings(b *Board, w *md) {
	var rows []tree.Record
	for _, f := range b.t.Reg.Findings {
		if !resolved(f) {
			rows = append(rows, f)
		}
	}
	w.heading(2, "Unresolved findings")
	table(w, []column[tree.Record]{
		{"ID", func(f tree.Record) string { return f.ID }},
		{"Date", func(f tree.Record) string { return dateOf(f) }},
		{"Title", func(f tree.Record) string { return f.Title }},
		{"Affects", func(f tree.Record) string { return strings.Join(f.Affects, ", ") }},
	}, rows)
}

func dateOf(r tree.Record) string {
	if r.Date.IsZero() {
		return text(r.Fields["date"])
	}
	return r.Date.Format(time.DateOnly)
}

func totals(b *Board, w *md) {
	var c tally
	by := map[string]int{}
	for _, s := range b.t.Streams {
		n := b.count(s)
		c.done, c.live, c.withdrawn = c.done+n.done, c.live+n.live, c.withdrawn+n.withdrawn
		by[s.Status]++
	}
	w.heading(2, "Totals")
	w.line("**%d** streams: %s · **%d/%d** briefs done · **%d** withdrawn", len(b.t.Streams), counts(by), c.done, c.live, c.withdrawn)
}

// problems is what is wrong with single briefs or files. What may be wrong with any brief, or could
// not be read, leaves no board to write.
func problems(b *Board, w *md) {
	if len(b.problems) == 0 {
		return
	}
	w.heading(2, "Problems (%d)", len(b.problems))
	w.line("_A brief marked `[problem]` is shown as recorded, and takes no next step until its problem is mended._")
	table(w, []column[tree.Finding]{
		{"About", func(f tree.Finding) string { return cmp.Or(string(f.Brief), f.Path) }},
		{"Part", func(f tree.Finding) string { return f.Key }},
		{"Problem", func(f tree.Finding) string { return f.Msg }},
		{"Rule", func(f tree.Finding) string { return f.Rule }},
	}, b.problems)
}
