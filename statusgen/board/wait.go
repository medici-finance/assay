package board

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Bucket is the queue a delivered brief waits in, which is to say whose turn it is.
type Bucket string

const (
	HumanGate  Bucket = "human gate"
	Rework     Bucket = "implementer rework"
	EnvBlocked Bucket = "environment-blocked"
	Runner     Bucket = "runner-pending"
	Desk       Bucket = "desk-actionable"
	Unchecked  Bucket = "could-not-check"
	Shelved    Bucket = "shelved" // its stream is paused or parked

	// OnlyYou: a person has to do something that is no yes on a card, and no agent may do it.
	OnlyYou Bucket = "only a person"
)

// Act is the next thing to do. Kind is closed; Ref is what to act on.
type Act struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref,omitempty"`
	Then string `json:"then,omitempty"` // what comes next: the checks to run once the blocker is gone, or what the desk then links
}

// Wait is one brief at implemented or verified.
type Wait struct {
	ID      fact.ID     `json:"id"`
	Status  fact.Status `json:"status"`
	Bucket  Bucket      `json:"bucket"`
	Owner   string      `json:"owner,omitempty"`
	Act     Act         `json:"act"`
	Score   int         `json:"score"`
	Blocked int         `json:"blocked"`
	Age     string      `json:"age,omitempty"`

	brief   *tree.Brief
	marks   Marks
	problem bool
}

// Debt compares what the desk owes with what is finished.
type Debt struct {
	Desk int `json:"desk"`
	Done int `json:"done"`
}

const debtLimit = 10

func (d Debt) Breached() bool { return d.Desk > debtLimit || d.Desk > d.Done }

// verdict is the last pass or fail anybody reached, and the blocker still standing after it.
// A run that could not finish leaves the verdict alone, but for a check that failed in it. A failure is
// over once every check that failed has passed since; that alone is no pass.
func verdict(b *tree.Brief) (last fact.Result, blocker *fact.Blocker, runs []*fact.Event) {
	var moved time.Time // to verified or done
	for i := range b.Events {
		switch e := &b.Events[i]; {
		case e.Kind == fact.KRun:
			runs = append(runs, e)
		case e.State != nil && closed(e.State.To) && e.At.After(moved):
			moved = e.At
		}
	}
	slices.SortStableFunc(runs, func(x, y *fact.Event) int { return x.At.Compare(y.At) })
	at, fell := -1, map[string]bool{} // the checks that failed and have not passed since
	for i, e := range runs {
		got, named := e.Run.Outcome(), false
		if got == fact.Pass {
			clear(fell)
		}
		for _, c := range e.Run.Checks {
			switch c.Result {
			case fact.Fail:
				fell[c.ID], named = true, true
			case fact.Pass:
				delete(fell, c.ID)
			}
		}
		if got == fact.Fail && !named {
			fell[""] = true // only a pass of the whole ends it
		}
		if got != fact.Fail && passesAll(b, e.Run) {
			maps.DeleteFunc(fell, func(id string, _ bool) bool { // no run can pass a check that is gone
				return id != "" && !slices.ContainsFunc(b.Checks, func(c fact.Check) bool { return c.ID == id })
			})
		}
		switch {
		case len(fell) > 0:
			last = fact.Fail
		case got == fact.Pass:
			last = fact.Pass
		case last == fact.Fail:
			last = fact.Unknown
		}
		if e.Run.Blocker != nil {
			at = i
		}
	}
	if at >= 0 && !moved.After(runs[at].At) && stands(b, runs, at) {
		blocker = runs[at].Run.Blocker
	}
	return last, blocker, runs
}

// passesAll: the run passed every check that the brief has now, but for those only a person answers.
func passesAll(b *tree.Brief, r *fact.Run) bool {
	some := false
	for _, c := range b.Checks {
		if c.Class == "human" {
			continue
		}
		some = true
		if !slices.ContainsFunc(r.Checks, func(x fact.CheckResult) bool {
			return x.ID == c.ID && x.Result == fact.Pass && x.Hash == c.Hash()
		}) {
			return false
		}
	}
	return some
}

func clean(r *fact.Run) bool { return r.Outcome() == fact.Pass }

// stands: the last blocker is over once every check it stopped has passed in a later run and did
// not fail again. One that stopped no check stopped the brief: the checks had passed beside it, so
// that they pass again says nothing, and only a passing run that a tool recorded, and that names
// no blocker, ends it. A table somebody typed does not.
func stands(b *tree.Brief, runs []*fact.Event, at int) bool {
	seen, stop := map[string]fact.Result{}, runs[at]
	for _, e := range runs[:at+1] {
		for _, c := range e.Run.Checks {
			seen[c.ID] = c.Result
		}
	}
	named := map[string]bool{}
	for _, c := range stop.Run.Checks {
		named[c.ID] = true
	}
	var stopped []string
	for _, c := range b.Checks {
		if stop.Run.Verdict != fact.Pass && (named[c.ID] || len(named) == 0) && seen[c.ID] != fact.Pass {
			stopped = append(stopped, c.ID)
		}
	}
	later := map[string]fact.Result{}
	for _, e := range runs[at+1:] {
		if !e.At.After(stop.At) {
			continue // the same session in another lane
		}
		if clean(e.Run) && (e.Basis == fact.Recorded || e.Run.Tool != "") {
			return false
		}
		for _, c := range e.Run.Checks {
			switch {
			case c.Result != fact.Unknown:
				later[c.ID] = c.Result
			case clean(e.Run): // a pass for the table that this row stands in
				later[c.ID] = fact.Pass
			}
		}
	}
	return len(stopped) == 0 || slices.ContainsFunc(stopped, func(id string) bool { return later[id] != fact.Pass })
}

// waiting is what the bucket rows look at.
type waiting struct {
	b       *tree.Brief
	status  fact.Status
	human   bool
	task    task // where the last run named a person's act: what its issue says now
	yes     bool // a person's yes is all that the gate still needs
	verdict fact.Result
	blocker *fact.Blocker
	runs    []*fact.Event // oldest first
	unrun   []fact.Check  // current checks with no pass or fail, but for those only a person answers
	person  bool          // one of those is there
	holds   []tree.Hold   // that no human has cleared
	asks    []tree.Hold   // of those, the questions that still take a typed answer
	back    []tree.Hold   // and the questions a human sent back
	waits   []fact.Check  // checks that a builder has to mend first
	failed  []string      // current checks whose last answer is a fail
	gaps    []string      // checks whose pass lacks what closing needs
	unread  string        // what of the brief or its records cannot be read
}

func (w *waiting) blockedBy(kinds ...string) bool {
	return w.blocker != nil && slices.Contains(kinds, strings.ToLower(w.blocker.Kind))
}

func (w *waiting) anyUnrun(f func(fact.Check) bool) bool { return slices.ContainsFunc(w.unrun, f) }

// place is the first unanswered check that only a particular place can answer.
func (w *waiting) place() string {
	if len(w.unrun) == 0 || w.anyUnrun(func(c fact.Check) bool { return c.Class != "cluster" && (c.Env == "" || c.Env == "none") }) {
		return ""
	}
	return cmp.Or(w.unrun[0].Run, w.unrun[0].Target, w.unrun[0].Text)
}

// held is the first unanswered check that somebody last tried to run and could not. A try at an
// older wording counts here: it answers nothing, but it says the place was missing something.
func (w *waiting) held() string {
	last := map[string]fact.Result{}
	for _, e := range w.runs {
		for _, r := range e.Run.Checks {
			last[r.ID] = r.Result
		}
	}
	for _, c := range w.unrun {
		if last[c.ID] == fact.Held {
			return cmp.Or(c.Run, c.Target, c.Text)
		}
	}
	return ""
}

// elsewhere is what has to run in another place than here.
func (w *waiting) elsewhere() string { return cmp.Or(w.place(), w.held()) }

// unattended: the verify runner can answer it with nobody watching.
func unattended(c fact.Check) bool {
	return (c.Class == "ci" || c.Class == "host") && c.Run != "" &&
		!slices.ContainsFunc(c.Tags, func(t string) bool { return strings.HasPrefix(t, "shell:") })
}

func (w *waiting) unanswered() string {
	var out []string
	for _, c := range w.unrun {
		out = append(out, c.ID)
	}
	return strings.Join(out, ", ")
}

func (w *waiting) failures() string { return strings.Join(w.failed, ", ") }

// unblocked: nobody has said what stops it.
func (w *waiting) unblocked() bool {
	return w.blocker == nil || w.blockedBy("", "unknown") && w.ref() == ""
}

// toRepeat is every check without an answer, or all that a run can answer where only the run as a whole
// failed. Where every check is for a person, it is all of those.
func (w *waiting) toRepeat() string {
	if len(w.unrun) > 0 {
		return w.unanswered()
	}
	var out, people []string
	for _, c := range w.b.Checks {
		if c.Class == "human" {
			people = append(people, c.ID)
		} else {
			out = append(out, c.ID)
		}
	}
	if len(out) == 0 {
		out = people
	}
	return strings.Join(out, ", ")
}

// signs: a person accepts it, and every check passed once, so what lacks a witness runs again now.
func (w *waiting) signs() bool {
	return w.verdict == fact.Pass && (w.human || w.b.Risk.Irreversible)
}

// card: what is to be signed stands on a sign-off card.
func (w *waiting) card() bool { return w.human || w.person || len(w.holds) > 0 }

func (w *waiting) ref() string {
	if w.blocker == nil || strings.EqualFold(w.blocker.Ref, "none") {
		return ""
	}
	if at, _, _ := strings.Cut(w.blocker.Ref, " "); issueRef(at) {
		return at // people explain themselves after the issue
	}
	return w.blocker.Ref
}

// bucketRow is one line of the decision table; the first row that matches decides.
type bucketRow struct {
	when   func(*waiting) bool
	bucket Bucket
	owner  string
	act    string
	ref    func(*waiting) string
}

const (
	actLift        = "lift-hold"
	actMend        = "mend-failure"
	actRepeat      = "repeat-failed-run"
	actRepeatThere = "repeat-failed-check"
	actRead        = "mend-record"
	actWitness     = "gather-witness"
	actCard        = "close-card"
	actCardRemarks = "close-card-and-rule"
	actCardAnswer  = "answer-card"
	actSentBack    = "answer-sent-back"
	actWaits       = "mend-check"
	actSign        = "sign-off"
	actFix         = "fix"
	actHuman       = "human-action"
	actAfter       = "run-after-act"
	actApproved    = "run-after-approval"
	actMark        = "do-or-ask"
	actReadAct     = "read-human-action"
	actFlip        = "auto-flip"
	actEnvironment = "environment"
	actRunCheck    = "run-check"
	actRunner      = "verify-run"
	actJudge       = "judge"
	actExplainHold = "explain-hold"
	actAnswer      = "run-unanswered"
	actGate        = "satisfy-gate"
	actMove        = "next-flip"
	actFile        = "file-blocker"
	actTriage      = "triage"
)

var bucketRows = []bucketRow{
	{func(w *waiting) bool { return len(w.back) > 0 }, Rework, "worker", actSentBack, func(w *waiting) string { return names(w.back) }},
	{func(w *waiting) bool { return w.yes && len(w.asks) > 0 }, HumanGate, "driver", actCardAnswer,
		func(w *waiting) string { return names(w.asks) }},
	{func(w *waiting) bool { return w.yes && w.card() && len(w.holds) > 0 }, HumanGate, "driver", actCardRemarks,
		func(w *waiting) string { return names(w.holds) }},
	{func(w *waiting) bool { return w.yes && w.card() }, HumanGate, "driver", actCard, (*waiting).ref},
	{func(w *waiting) bool { return w.yes }, HumanGate, "driver", actSign, nil},
	{func(w *waiting) bool { return w.unblocked() && len(w.failed) > 0 }, Rework, "worker", actMend, (*waiting).failures},
	{func(w *waiting) bool { return w.unblocked() && w.unread != "" }, Unchecked, "verify-desk", actRead, func(w *waiting) string { return w.unread }},
	{func(w *waiting) bool { return w.unblocked() && w.verdict == fact.Fail && w.elsewhere() != "" }, EnvBlocked, "operator", actRepeatThere, (*waiting).elsewhere},
	{func(w *waiting) bool { return w.unblocked() && w.verdict == fact.Fail }, Desk, "verify-desk", actRepeat, (*waiting).toRepeat},
	{func(w *waiting) bool {
		return len(w.holds) > len(tree.OnCard(w.holds)) && len(w.unrun)+len(w.failed) == 0 && w.blocker == nil
	}, OnlyYou, "driver", actLift, func(w *waiting) string {
		return names(slices.DeleteFunc(slices.Clone(w.holds), func(h tree.Hold) bool { return h.OnCard }))
	}},
	{func(w *waiting) bool {
		return w.signs() && w.status == fact.Implemented && len(w.gaps) > 0 &&
			w.elsewhere() == "" && w.b.BlockedBy != "env" && w.blocker == nil
	}, Desk, "verify-desk", actWitness, func(w *waiting) string { return strings.Join(w.gaps, ", ") }},
	{func(w *waiting) bool {
		return w.blockedBy("implementation", "check-definition") && issueRef(w.blocker.Ref)
	},
		Rework, "worker", actFix, (*waiting).ref},
	{func(w *waiting) bool { return w.task == taskOpen }, OnlyYou, "driver", actHuman, (*waiting).ref},
	{func(w *waiting) bool { return w.task == taskDone }, Desk, "verify-desk", actAfter, (*waiting).ref},
	{func(w *waiting) bool { return w.task == taskApproved }, Desk, "verify-desk", actApproved, (*waiting).ref},
	{func(w *waiting) bool { return w.task == taskUnmarked }, Desk, "verify-desk", actMark, (*waiting).ref},
	{func(w *waiting) bool { return w.task == taskUnread }, EnvBlocked, "operator", actReadAct, (*waiting).ref},
	{func(w *waiting) bool {
		return w.status == fact.Verified && w.b.Gate == "model" && !w.person && w.blocker == nil && w.b.State.Review == nil
	}, Runner, "CI auto-flip", actFlip, nil},
	{func(w *waiting) bool { return w.place() != "" }, EnvBlocked, "operator", actRunCheck, (*waiting).place},
	{func(w *waiting) bool { return w.blockedBy("environment") && w.ref() != "" }, EnvBlocked, "operator", actEnvironment, (*waiting).ref},
	{func(w *waiting) bool { return w.held() != "" }, EnvBlocked, "operator", actRunCheck, (*waiting).held},
	{func(w *waiting) bool { return w.blockedBy("environment") || w.b.BlockedBy == "env" }, EnvBlocked, "operator", actEnvironment, (*waiting).ref},
	{func(w *waiting) bool {
		// after a hold nobody explained, running it again only repeats the hold
		stopped := len(w.runs) > 0 && w.runs[len(w.runs)-1].Run.Verdict == fact.Held
		return w.b.Gate == "model" && len(w.unrun) > 0 && w.verdict != fact.Fail && w.blocker == nil && !stopped &&
			!w.anyUnrun(func(c fact.Check) bool { return !unattended(c) })
	}, Runner, "verify runner", actRunner, nil},
	{func(w *waiting) bool {
		return w.blockedBy("", "unknown") || w.anyUnrun(func(c fact.Check) bool { return c.Class == "model" })
	}, Desk, "verify-desk", actJudge, nil},
	{func(w *waiting) bool { return w.blocker == nil && len(w.unrun) > 0 }, Desk, "verify-desk", actAnswer, (*waiting).unanswered},
	{func(w *waiting) bool {
		return w.blocker == nil && !w.person && len(w.runs) > 0 && w.runs[len(w.runs)-1].Run.Verdict == fact.Held
	}, Desk, "verify-desk", actExplainHold, nil},
	{func(w *waiting) bool { return w.blocker != nil && w.ref() != "" }, Desk, "verify-desk", actFile, (*waiting).ref},
	{func(w *waiting) bool {
		return w.blocker != nil || w.verdict != fact.Pass && !w.person || len(w.unrun) > 0
	}, Desk, "verify-desk", actTriage, nil},
}

// turn is whose move it is when the gate still asks something of a brief that passed.
var turn = map[string]struct {
	bucket Bucket
	owner  string
}{
	"author": {Rework, "worker"}, "implementer": {Rework, "worker"}, "human": {OnlyYou, "driver"}, "operator": {EnvBlocked, "operator"},
	"verifier": {Desk, "verify-desk"}, "reviewer": {Desk, "verify-desk"},
}

// cleared places a brief that every check passed and nothing blocks: only the gate can still say
// what is missing. A person comes last: a yes before the rest is there would finish nothing.
func cleared(why []gate.Reason) (Bucket, string, Act) {
	why = slices.Clone(why)
	slices.SortStableFunc(why, func(x, y gate.Reason) int { return cmp.Compare(rank(x.Owner), rank(y.Owner)) })
	if len(why) > 0 {
		t := turn[why[0].Owner]
		return t.bucket, t.owner, Act{Kind: actGate, Ref: why[0].Detail}
	}
	return Runner, "CI auto-flip", Act{Kind: actMove}
}

func rank(owner string) int {
	if owner == "human" {
		return 1
	}
	return 0
}

func names(hs []tree.Hold) string {
	var out []string
	for _, h := range hs {
		out = append(out, h.ID)
	}
	return strings.Join(out, ", ")
}

// judge is what the board asks of the gate; it decides none of this itself.
type judge interface {
	YesFinishes(*tree.Brief) bool
	BeforeYes(*tree.Brief) []gate.Reason
	Questions(*tree.Brief) (open, back []tree.Hold)
	Decide(fact.ID, fact.Status) gate.Verdict
	Counted(*tree.Brief) gate.Counted
	Handed(*tree.Brief) (got fact.Result, owner, detail string)
	Ruled(fact.ID) gate.Verdict
	Untaken(*tree.Brief) string
	ApprovedSince(*tree.Brief, *fact.Event) bool
}

func bucketOf(g judge, t *tree.Tree, b *tree.Brief, holds []tree.Hold) (Bucket, string, Act) {
	seen := g.Counted(b).Brief
	w := &waiting{b: seen, holds: holds, status: b.State.Status, human: b.Gate == "human", yes: g.YesFinishes(b), gaps: closeGaps(seen)}
	var open []tree.Hold
	open, w.back = g.Questions(b)
	for _, h := range open {
		if h.Typed {
			w.asks = append(w.asks, h)
		}
	}
	w.verdict, w.blocker, w.runs = verdict(seen)
	w.task = taskOf(g, t, b, w)
	for _, c := range b.Checks {
		switch r := seen.State.Result[c.ID].Result; {
		case c.Waits != "":
			w.waits = append(w.waits, c)
		case r == fact.Pass:
		case r == fact.Fail:
			w.failed = append(w.failed, c.ID)
		case c.Class == "human":
			w.person = true
		default:
			w.unrun = append(w.unrun, c)
		}
	}
	if len(w.waits) > 0 && len(w.back) == 0 && w.task != taskOpen { // what a person has to do stays in their list
		return Rework, "worker", Act{Kind: actWaits, Ref: w.mends()}
	}
	next := fact.Verified
	if w.status == fact.Verified {
		next = fact.Done
	}
	for _, r := range g.Decide(b.ID, next).Reasons {
		if r.Code == "unreadable" && r.Owner == "author" { // the brief's own files, not an entry on the forge
			w.unread = r.Detail
		}
	}
	left := func() []gate.Reason {
		if w.human || w.person || b.Risk.Irreversible {
			return g.BeforeYes(b)
		}
		return slices.DeleteFunc(slices.Clone(g.Decide(b.ID, next).Reasons), func(r gate.Reason) bool {
			// The flip run reads what could not be read here, and a blocker nobody can judge comes with the reason.
			return r.Result == fact.Unknown && (gate.NeedsForge(r.Code) || r.Code == "blocked")
		})
	}
	if len(w.unrun) > 0 && len(w.back) == 0 && g.Decide(b.ID, next).Result == fact.Pass {
		return cleared(nil) // a person took the run although a check did not start in it
	}
	if w.blocker == nil && len(w.unrun) > 0 && len(w.back) == 0 {
		if why := left(); wordOnly(why) {
			return cleared(why) // no run brings what is missing
		}
	}
	if flips := w.status == fact.Verified && !w.human && !w.person && w.blocker == nil && b.State.Review == nil && len(w.back) == 0 && w.verdict != fact.Fail && len(w.failed) == 0 && w.unread == ""; flips {
		word := func(r gate.Reason) bool {
			return slices.Contains([]string{"needs-review", "review-stale", "changes-requested"}, r.Code)
		}
		if why := left(); slices.ContainsFunc(why, word) {
			return cleared(why) // no flip run brings what the reviewer has not said
		}
	}
	for _, r := range bucketRows {
		if !r.when(w) {
			continue
		}
		act := Act{Kind: r.act}
		if r.ref != nil {
			act.Ref = strings.TrimSpace(r.ref(w))
		}
		if w.blocker != nil && slices.Contains([]string{actFix, actFile, actHuman, actAfter, actApproved, actMark, actReadAct, actEnvironment}, r.act) {
			act.Then = w.again()
		}
		if r.act != actRead && w.unread != "" {
			act.Then = strings.TrimSuffix(Act{Kind: actRead, Ref: w.unread}.String()+"; "+act.Then, "; ")
		}
		return r.bucket, r.owner, act
	}
	return cleared(left())
}

// wordOnly: all that the gate still asks for is that somebody says something.
func wordOnly(why []gate.Reason) bool {
	return len(why) > 0 && !slices.ContainsFunc(why, func(r gate.Reason) bool {
		return r.Owner != "human" && r.Owner != "reviewer" || r.Result == fact.Unknown
	})
}

// mends is what the checks that wait for a builder say themselves.
func (w *waiting) mends() string {
	var out []string
	for _, c := range w.waits {
		out = append(out, "check "+c.ID+": "+c.Waits)
	}
	return strings.Join(out, "; ")
}

// again names the checks that still have to answer after the blocker is gone.
func (w *waiting) again() string {
	var ids []string
	if len(w.waits) > 0 {
		return Act{Kind: actWaits, Ref: w.mends()}.String()
	}
	for _, c := range w.b.Checks {
		if w.b.State.Result[c.ID].Result != fact.Pass {
			ids = append(ids, c.ID)
		}
	}
	switch {
	case len(ids) > 0:
		return "run checks " + strings.Join(ids, ", ") + " again"
	case w.signs() && w.status == fact.Implemented && len(w.gaps) > 0:
		return "run checks " + strings.Join(w.gaps, ", ") + " again with a witness"
	}
	return ""
}

// closeGaps lists the checks that another run can make ready for closing the brief: no output shows
// that they ran, or they guard a risk and were never shown to fail without the change. No run shows
// that of a consumer report, so the gate sends such a check to its author.
func closeGaps(b *tree.Brief) []string {
	var out []string
	for _, c := range b.Checks {
		r := b.State.Result[c.ID]
		unproven := gate.FailsFirst(b, c) && !gate.BaseFailed(c, r)
		if r.Output == "" && c.Run != "" || unproven && !needs.ConsumerCheck(c.Run) {
			out = append(out, c.ID)
		}
	}
	return out
}

func (b *Board) wait(g judge) {
	from := len(b.Waiting)
	var holds [][]tree.Hold
	for _, d := range b.Decisions {
		br := d.brief
		switch br.State.Status {
		case fact.Done:
			b.Debt.Done++
			continue
		case fact.Implemented, fact.Verified:
		default:
			continue
		}
		w := Wait{ID: d.ID, Status: br.State.Status, Bucket: Shelved, Score: d.Score, Blocked: d.Blocked, brief: br, marks: b.Marks(br)}
		if at := changed(br); !at.IsZero() {
			w.Age = fact.Age(b.Now.Sub(at))
		}
		b.Waiting = append(b.Waiting, w)
		holds = append(holds, d.Holds)
	}
	place := func(g judge, i int) {
		w := &b.Waiting[from+i]
		if at := w.brief.Stream.Status; at != "paused" && at != "parked" || g.YesFinishes(w.brief) {
			w.Bucket, w.Owner, w.Act = bucketOf(g, b.t, w.brief, holds[i])
		}
	}
	if own, ok := g.(*gate.Gate); ok {
		own.Each(len(holds), func(own *gate.Gate, i int) { place(own, i) })
	} else {
		for i := range holds {
			place(g, i)
		}
	}
	for _, w := range b.Waiting[from:] {
		if w.Bucket == Desk || w.Bucket == Unchecked {
			b.Debt.Desk++
		}
	}
	slices.SortFunc(b.Waiting, func(x, y Wait) int {
		return cmp.Or(y.Score-x.Score, cmp.Compare(x.ID.Stream(), y.ID.Stream()), cmp.Compare(x.ID.Num(), y.ID.Num()))
	})
}
