package brief

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The board states of a brief. The first five are in order; blocked and withdrawn are off the path.
var ordered = []string{"todo", "in-progress", "implemented", "verified", "done"}

func rank(s string) int { return slices.Index(ordered, s) }

func known(s string) bool { return rank(s) >= 0 || s == "blocked" || s == "withdrawn" }

// Facts are what must be on record for a move. The zero value allows nothing that needs one.
type Facts struct {
	Human        bool // gate: human, or any risk answered yes
	Irreversible bool // the risk question of that name is yes

	Design     bool // an approved design record exists, or the brief predates that rule
	Ruled      bool // a human ruling (or the owner's approval of the exact commit) is recorded
	Landed     bool // the delivering change is on main
	Passed     bool // every Verify row passed at the landed revision, run by someone other than the builder
	Approved   bool // the reviewer's approval is on the exact commit that landed
	SignedOff  bool // a named human signed the brief off
	Retired    bool // the withdrawal date and reason are recorded
	Revived    bool // the plan was amended to bring a withdrawn brief back
	Abandoned  bool // no open change carries the brief any more
	Reverted   bool // the landed change was taken back
	Unverified bool // a later run failed, or the brief changed after its run
	Unapproved bool // the approval or sign-off was taken back

	LeftFrom string // leaving blocked: the state it was blocked in
}

// MayMove is every single-step board move and what it needs. why names the first missing condition.
//
// Sources: spec/lifecycle-v1.md 2-4, statusgen/lifecycle.go (what each state rests on), reconcile.go (todo or
// in-progress to implemented on merge), verifyflip.go (implemented to verified), autoflip.go (verified to done for
// gate model), verifyissues.go closeVerify (verified or implemented to done by a human sign-off).
func MayMove(from, to string, f Facts) (ok bool, why string) {
	need := func(conds ...any) (bool, string) {
		for i := 0; i < len(conds); i += 2 {
			if !conds[i].(bool) {
				return false, "needs " + conds[i+1].(string)
			}
		}
		return true, ""
	}
	ruled := f.Ruled || !f.Human
	design := f.Design || !f.Human
	const (
		aDesign   = "an approved design record"
		aRuling   = "a recorded human ruling"
		aLanding  = "the change on main"
		aPass     = "a passing independent run of every check"
		aSignOff  = "a named human's sign-off"
		aRevert   = "a recorded revert"
		aLaterRed = "a later failed or outdated check run"
	)
	switch {
	case !known(from):
		return false, fmt.Sprintf("%q is not a state", from)
	case !known(to):
		return false, fmt.Sprintf("%q is not a state", to)
	case from == to:
		return false, "it is already " + to
	}
	switch from + " > " + to {
	case "todo > in-progress":
		return need(design, aDesign)
	case "todo > implemented", "in-progress > implemented":
		return need(design, aDesign, ruled, aRuling, f.Landed, aLanding)
	case "implemented > verified":
		return need(ruled, aRuling, f.Passed, aPass, f.SignedOff || !f.Irreversible, aSignOff)
	case "verified > done":
		if f.Human {
			return need(ruled, aRuling, f.SignedOff, aSignOff)
		}
		return need(f.Approved, "the reviewer's approval of the landed commit")
	case "implemented > done": // the human sign-off closes both steps at once; gate model takes them one by one
		return need(f.Human, "to be verified first (only a human sign-off skips that)", ruled, aRuling, f.Passed, aPass, f.SignedOff, aSignOff)

	case "in-progress > todo":
		return need(f.Abandoned || f.Reverted, "the work to be abandoned or reverted")
	case "implemented > todo", "implemented > in-progress", "verified > todo", "verified > in-progress", "done > todo", "done > in-progress":
		return need(f.Reverted, aRevert)
	case "verified > implemented", "done > implemented":
		return need(f.Unverified, aLaterRed)
	case "done > verified":
		return need(f.Unapproved, "the approval to be taken back")

	case "todo > blocked", "in-progress > blocked", "implemented > blocked", "verified > blocked":
		return true, ""
	case "blocked > todo", "blocked > in-progress", "blocked > implemented", "blocked > verified":
		if rank(to) > max(rank(f.LeftFrom), 0) {
			return false, "a blocked brief returns no further than the state it left"
		}
		return need(ruled || rank(to) < rank("implemented"), aRuling)

	case "todo > withdrawn", "in-progress > withdrawn", "implemented > withdrawn", "verified > withdrawn", "done > withdrawn", "blocked > withdrawn":
		return need(ruled, aRuling, f.Retired, "a withdrawal date and reason")
	case "withdrawn > todo":
		return need(f.Revived, "an amended plan that revives it")
	}
	return false, "there is no such step"
}

// route finds the shortest chain of single steps from one state to another under the facts.
func route(from, to string, f Facts) []string {
	prev := map[string]string{from: ""}
	for queue := []string{from}; len(queue) > 0; queue = queue[1:] {
		at := queue[0]
		if at == to {
			path := []string{at}
			for at = prev[at]; at != ""; at = prev[at] {
				path = append([]string{at}, path...)
			}
			return path
		}
		for _, next := range append(slices.Clone(ordered), "blocked", "withdrawn") {
			if _, seen := prev[next]; seen {
				continue
			}
			if ok, _ := MayMove(at, next, f); ok {
				prev[next] = at
				queue = append(queue, next)
			}
		}
	}
	return nil
}

// BoardState is what the board shows for a fleet job. Before landing nothing beyond in-progress is claimed.
// Landing gives Landed, Passed and Approved (and SignedOff for gate human) in one step, because the fleet checks and
// reviews the exact commit that lands, so a landed job is done.
func BoardState(job string) string {
	switch job {
	case "queued", "cancelled": // cancelling a job does not withdraw its brief
		return "todo"
	case "building", "publishing", "reviewing", "ready", "landing":
		return "in-progress"
	case "held", "failed":
		return "blocked"
	case "done":
		return "done"
	}
	return ""
}

// JobState is where a brief of the old board enters the fleet; "" means it gets no job.
func JobState(board string) string {
	switch board {
	case "todo":
		return "queued"
	case "in-progress", "implemented", "blocked": // begun or landed under the old tools: the owner decides
		return "held"
	case "verified", "done": // both satisfy every dependency
		return "done"
	}
	return ""
}

// Transition is one line of .history.jsonl. From is empty for the first sighting of a brief. TS is when the board
// was looked at, not when the brief moved, so states in between can be missing.
type Transition struct {
	TS    string `json:"ts"`
	Brief string `json:"brief"`
	From  string `json:"from"`
	To    string `json:"to"`
	SHA   string `json:"sha"`
}

// Move is the ruling on one logged transition.
type Move struct {
	Line int `json:"line"`
	Transition
	Allowed bool     `json:"allowed"`
	Reason  string   `json:"reason,omitempty"` // why it differs from the rules
	Steps   []string `json:"steps,omitempty"`  // the lawful chain, with the states the log skipped
}

// Replay is the result over a whole log.
type Replay struct {
	Seeds   int    `json:"seeds"`
	Moves   []Move `json:"moves"`
	Allowed int    `json:"allowed"`
	Differs int    `json:"differs"`
}

// ReplayTransitions checks a log against MayMove. The log shows states only, so the facts of forward moves (merged,
// passed, approved, signed off) are taken as given; CheckTransitions tests them against a tree. A move that is
// lawful only after something went wrong (a revert, a failed re-run, a revived plan) is reported as differing,
// because the log alone cannot show that, and so is a move that does not start where the brief last was.
func ReplayTransitions(r io.Reader) (Replay, error) { return replay(r, nil) }

// CheckTransitions is ReplayTransitions with the gate and the recorded stamps taken from briefs parsed at a
// commit at or after the end of the log. It checks what the board and the brief files record: the Verified and
// Reviewed cells, a human's name, the ruling and the design record. Only states a brief still has can be checked.
func CheckTransitions(r io.Reader, briefs []Brief) (Replay, error) {
	m := map[string]Brief{}
	for _, b := range briefs {
		m[b.ID] = b
	}
	return replay(r, m)
}

func replay(r io.Reader, briefs map[string]Brief) (Replay, error) {
	var out Replay
	last := map[string]string{}
	left := map[string]string{} // where a now blocked brief was before
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for n := 1; sc.Scan(); n++ {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var t Transition
		if err := json.Unmarshal(sc.Bytes(), &t); err != nil {
			return out, fmt.Errorf("line %d: %w", n, err)
		}
		if t.Brief == "" || t.To == "" {
			return out, fmt.Errorf("line %d: no brief or no state", n)
		}
		was, seen := last[t.Brief]
		last[t.Brief] = t.To
		if t.To == "blocked" {
			left[t.Brief] = t.From
		}
		if t.From == "" && !seen {
			out.Seeds++
			if known(t.To) {
				continue
			}
		}
		m := Move{Line: n, Transition: t}
		f := Facts{Design: true, Ruled: true, Landed: true, Passed: true, Approved: true, SignedOff: true, Retired: true, Abandoned: true, LeftFrom: left[t.Brief]}
		b, inTree := briefs[t.Brief]
		if inTree {
			f.Human, f.Irreversible = b.RiskGated(), b.Risk["irreversible"] == "yes"
		} else {
			f.Human = t.From == "implemented" && t.To == "done" // lawful in one step only then; else via verified
		}
		switch {
		case seen && was != t.From:
			m.Reason = fmt.Sprintf("the log last had it %s, not %q", was, t.From)
		default:
			m.Steps = route(t.From, t.To, f)
			if m.Steps == nil {
				_, m.Reason = MayMove(t.From, t.To, f)
			} else if inTree {
				m.Reason = missingRecord(b, m.Steps[1:])
			}
		}
		m.Allowed = m.Reason == ""
		if m.Allowed {
			out.Allowed++
		} else {
			out.Differs++
		}
		out.Moves = append(out.Moves, m)
	}
	return out, sc.Err()
}

// missingRecord says which record of the reached states the tree lacks.
func missingRecord(b Brief, steps []string) string {
	for _, s := range steps {
		if rank(s) > rank(b.Status) && b.Status != "withdrawn" {
			continue // it moved back since; its stamps may be gone
		}
		switch s {
		case "implemented", "withdrawn":
			if b.RiskGated() && b.DecisionIssue != 0 && b.Ruling == "" {
				return fmt.Sprintf("%s without a recorded ruling on decision issue #%d", s, b.DecisionIssue)
			}
			if slices.Contains(b.HoldKinds, "no design record") && s == "implemented" {
				return "implemented without an approved design record"
			}
		case "verified":
			if !leadDate.MatchString(b.Verified) {
				return "verified without a dated Verified entry"
			}
			if b.Risk["irreversible"] == "yes" && !namesHuman(b.Reviewed) {
				return "irreversible and verified without a named human"
			}
		case "done":
			if !leadDate.MatchString(b.Reviewed) {
				return "done without a dated Reviewed entry"
			}
			if b.RiskGated() && !namesHuman(b.Reviewed) {
				return "gate human and done without a named human"
			}
		}
	}
	return ""
}

func namesHuman(cell string) bool {
	for _, w := range strings.Fields(cell) {
		if len(w) > len("human:") && strings.HasPrefix(w, "human:") {
			return true
		}
	}
	return false
}
