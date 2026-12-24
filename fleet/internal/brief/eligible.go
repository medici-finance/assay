package brief

import (
	"fmt"
	"regexp"
	"strings"
)

// The three answers. CouldNotCheck means a condition could not be read; it is never permission to start.
const (
	Startable     = "eligible"
	Held          = "held"
	CouldNotCheck = "could-not-check"
)

// Verdict is whether a brief may be started now. It says nothing about who must approve the result (Gate) or
// whether a plain worker can run its checks (Hold).
type Verdict struct {
	State   string
	Reason  string
	Waiting bool     // Held only because other briefs are not finished: it frees itself
	On      []string // those briefs
}

var (
	refBrief = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
	refOther = regexp.MustCompile(`^([a-z0-9]+:){1,2}[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
	refIssue = regexp.MustCompile(`^[a-z0-9]*#[0-9]+$`)
)

// Eligible applies the old board's rules to b among all briefs of the same tree.
func Eligible(b Brief, all []Brief) Verdict {
	held := func(format string, a ...any) Verdict { return Verdict{State: Held, Reason: fmt.Sprintf(format, a...)} }
	switch {
	case b.Problem != "":
		return Verdict{State: CouldNotCheck, Reason: b.Problem}
	case b.StreamStatus != "active":
		return held("its stream is %s", b.StreamStatus)
	case b.Finding != "":
		return held("open finding %s", b.Finding)
	case b.HomedIn != "":
		return held("the work belongs in %s", b.HomedIn)
	case b.Status == "in-progress":
		return Verdict{State: Startable} // someone holds it; the old board lets them go on
	case b.Status != "todo":
		return held("it is %s", b.Status)
	case b.Landed.PR != 0:
		return held("PR #%d already delivered it; only the board is behind", b.Landed.PR)
	}
	byID := make(map[string]*Brief, len(all))
	for i := range all {
		byID[all[i].ID] = &all[i]
	}
	if b.Schema == "" {
		stream, _, _ := strings.Cut(b.ID, "/")
		v := Verdict{State: Startable}
		for _, o := range all {
			if strings.HasPrefix(o.ID, stream+"/") && o.Wave < b.Wave && !finished(o) && o.Status != "withdrawn" {
				v.wait(o)
			}
		}
		return v
	}
	v := Verdict{State: Startable}
	var unknown []string
	for _, ref := range b.Depends {
		switch o := byID[ref]; {
		case o == nil:
			unknown = append(unknown, "it depends on "+ref+", which is not on this board")
		case !finished(*o) && !o.HumanPass:
			v.wait(*o)
		}
	}
	for _, e := range b.Gates { // an ordering or policy gate: a recorded pass is not enough here
		switch o := byID[e.Ref]; {
		case refBrief.MatchString(e.Ref) && o != nil:
			if !finished(*o) {
				v.wait(*o)
			}
		case refIssue.MatchString(e.Ref):
			unknown = append(unknown, "it waits for issue "+e.Ref+", which is not in this tree")
		case refOther.MatchString(e.Ref):
			unknown = append(unknown, "it waits for "+e.Ref+" in another repository")
		default:
			unknown = append(unknown, "it waits for "+e.Ref+", which cannot be found")
		}
	}
	for _, k := range b.unread {
		unknown = append(unknown, "its "+k+" condition cannot be read here")
	}
	if len(unknown) > 0 {
		v.Waiting = false
		if v.State == Startable {
			v.State = CouldNotCheck
		} else {
			unknown = append([]string{v.Reason}, unknown...)
		}
		v.Reason = strings.Join(unknown, "; ")
	}
	return v
}

func finished(b Brief) bool { return b.Status == "done" || b.Status == "verified" }

func (v *Verdict) wait(o Brief) {
	if v.State == Startable {
		*v = Verdict{State: Held, Waiting: true, Reason: "waits for "}
	} else {
		v.Reason += ", "
	}
	v.Reason += o.ID + " (" + o.Status + ")"
	v.On = append(v.On, o.ID)
}
