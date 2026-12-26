package board

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Ask is one thing that no agent may do and that is no yes on a sign-off card.
type Ask struct {
	ID      fact.ID   `json:"id"`
	Act     string    `json:"act"`
	Ref     string    `json:"ref,omitempty"`
	Blocked int       `json:"blocked"`        // unfinished briefs behind it, at any distance
	Next    []fact.ID `json:"next,omitempty"` // those that wait for this one itself
	Then    string    `json:"then,omitempty"`
}

// task is what became of the act that a run asked of a person. The run's own word for it proves
// little: verifiers wrote it for commands that an agent can run. The issue decides.
type task int

const (
	noTask       task = iota
	taskOpen          // the issue is open and marked as a person's
	taskUnmarked      // open, but nobody says that it needs a person
	taskDone          // closed or merged
	taskApproved      // the changed checks were approved since, and the issue is not known to be closed
	taskUnread
)

func taskOf(g judge, t *tree.Tree, b *tree.Brief, w *waiting) task {
	if !w.blockedBy("human-action") || !issueRef(w.ref()) {
		return noTask
	}
	is := taskAt(t, w.ref())
	// One issue may ask for approvals of many briefs, and stays open until the last of them is there.
	if is != taskDone && g.ApprovedSince(b, w.runs[len(w.runs)-1]) {
		return taskApproved
	}
	return is
}

func taskAt(t *tree.Tree, ref string) task {
	f, n := t.Where(ref)
	if f == nil {
		return taskUnread
	}
	if p := pull(t, ref); p != nil { // what it asks for is its merge
		switch state, _ := issueState(t, ref); {
		case state == fact.Unknown:
			return taskUnread
		case strings.EqualFold(p.State, "open"):
			return taskOpen
		}
		return taskDone
	}
	switch i := f.Issues[n]; {
	case i == nil:
		return taskUnread
	case strings.EqualFold(i.State, "closed"):
		return taskDone
	case slices.Contains(i.Labels, tree.AsksAPerson):
		return taskOpen
	}
	return taskUnmarked
}

// asksOf lists them, the one that most briefs wait behind first. A row is there only while the
// files and the forge say that the act is still to be done.
func asksOf(b *Board, g judge) []Ask {
	var out []Ask
	add := func(d *Decision, act, ref, then string) {
		a := Ask{ID: d.ID, Act: act, Ref: ref, Blocked: d.Blocked, Then: then}
		for _, x := range b.Decisions {
			if x.brief.State.Status != fact.Done && x.brief.State.Status != fact.Withdrawn && slices.Contains(x.brief.Depends, string(d.ID)) {
				a.Next = append(a.Next, x.ID)
			}
		}
		out = append(out, a)
	}
	for _, w := range b.Waiting {
		if w.Bucket == EnvBlocked {
			if ask := g.Untaken(w.brief); ask != "" {
				add(b.byID[w.ID], ask, issueOf(w.brief), "")
			}
		}
		if w.Bucket != OnlyYou {
			continue
		}
		act := Act{Kind: w.Act.Kind, Ref: w.Act.Ref}.String()
		if i := b.issue(w.Act.Ref); w.Act.Kind == actHuman && i != nil && i.Title != "" {
			act = i.Title
		} else if w.Act.Kind == actHuman && pull(b.t, w.Act.Ref) != nil {
			act = "merge or close " + w.Act.Ref
		}
		ref := w.Act.Ref
		if w.Act.Kind == actGate { // the act says it all
			ref = issueOf(w.brief)
		}
		if w.Act.Kind == actLift {
			for _, h := range b.byID[w.ID].Holds {
				if !h.OnCard {
					act, ref = "rule on "+h.ID+": "+h.Why, h.Ruling
				}
			}
		}
		add(b.byID[w.ID], act, ref, w.Act.Then)
	}
	for _, d := range b.Decisions {
		if br := d.brief; open(br.State.Status) && br.DecisionIssue > 0 && onlyPerson(g.Ruled(br.ID)) {
			ref := issueOf(br)
			var why []string // a comment that did not count is named after what is missing
			for _, r := range g.Ruled(br.ID).Reasons {
				if !slices.Contains(why, r.Detail) {
					why = append(why, r.Detail)
				}
			}
			add(d, "decide on "+ref+": "+strings.Join(why, "; "), ref, "")
		}
	}
	slices.SortStableFunc(out, func(x, y Ask) int { return cmp.Or(y.Blocked-x.Blocked, cmp.Compare(x.ID, y.ID)) })
	return out
}

// issueOf is where a person answers about the brief.
func issueOf(b *tree.Brief) string {
	if b.DecisionIssue == 0 {
		return ""
	}
	return fmt.Sprintf("#%d", b.DecisionIssue)
}

func (b *Board) issue(ref string) *tree.Issue {
	f, n := b.t.Where(ref)
	if f == nil {
		return nil
	}
	return f.Issues[n]
}

// onlyPerson: everything that is still missing is a person's to give.
func onlyPerson(v gate.Verdict) bool {
	return len(v.Reasons) > 0 && !slices.ContainsFunc(v.Reasons, func(r gate.Reason) bool { return r.Owner != "human" || r.Result == fact.Unknown })
}

func (a Ask) unblocks() string {
	var parts []string
	if a.Then != "" {
		parts = append(parts, a.Then)
	}
	if a.Blocked == 0 {
		return strings.Join(append(parts, "no other brief waits for it"), "; ")
	}
	s := fmt.Sprintf("%d briefs behind it", a.Blocked)
	if a.Blocked == 1 {
		s = "1 brief behind it"
	}
	if n := len(a.Next); n > 0 {
		var ids []string
		for _, id := range a.Next[:min(n, 3)] {
			ids = append(ids, string(id))
		}
		s += ", first " + strings.Join(ids, ", ")
	}
	return strings.Join(append(parts, s), "; ")
}

func onlyYou(b *Board, w *md) {
	if len(b.OnlyYou) == 0 {
		return
	}
	w.heading(2, "Something only you can do (%d)", len(b.OnlyYou))
	table(w, []column[Ask]{
		{"Brief", func(a Ask) string { return string(a.ID) }},
		{"What to do", func(a Ask) string { return a.Act }},
		{"Where", func(a Ask) string { return a.Ref }},
		{"What it unblocks", Ask.unblocks},
	}, b.OnlyYou)
}
