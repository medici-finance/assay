package board

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// edgeReasons lists every edge of br that is not satisfied. Feathers advise; the rest hold.
// semantic: S-eligibility
func edgeReasons(g judge, t *tree.Tree, br *tree.Brief) []Reason {
	var out []Reason
	add := func(c Code, ref, typ, why string, state fact.Result, detail string) {
		if state == fact.Pass {
			return
		}
		if detail == "" {
			detail = why
		}
		out = append(out, Reason{Code: c, State: state, Ref: ref, Type: typ, Detail: detail, Advisory: c == Feather})
	}
	for _, dep := range br.Depends {
		row := t.ByID[fact.ID(dep)]
		if row == nil {
			add(Depends, dep, "build-dep", "", fact.Unknown, "no such brief in this repository")
			continue
		}
		p := g.Counted(row)
		if startable(p) {
			continue
		}
		if closed(p.State.Status) || p.State.Status == fact.Implemented && p.Unshown && passed(p) {
			out = append(out, Reason{Code: Depends, State: fact.Fail, Ref: dep, Type: "build-dep", Detail: unaccepted, Owner: "human"})
			continue
		}
		if h := handoffTo(p, br.ID); h != nil {
			state, owner, detail := receipt(g, t, row, p, h)
			if state != fact.Pass {
				out = append(out, Reason{Code: Handoff, State: state, Ref: dep, Type: "build-dep", Detail: detail, Owner: owner})
			}
			continue
		}
		state, detail, again := unready(p)
		out = append(out, Reason{Code: Depends, State: state, Ref: dep, Type: "build-dep", Detail: detail, Rerun: again})
	}
	for _, e := range br.Gates {
		state, detail := edgeState(g, t, e.Ref)
		add(Gate, e.Ref, e.Type, e.Reason, state, detail)
	}
	for _, e := range br.Feathers {
		state, detail := edgeState(g, t, e.Ref)
		add(Feather, e.Ref, e.Type, e.Reason, state, detail)
	}
	for _, m := range br.Milestones {
		state, detail := milestoneState(t, m)
		add(Milestone, m, "behavioural-gate", "", state, detail)
	}
	return out
}

// startable: work that depends on p may begin. A human-gated brief whose checks all pass only
// waits for a signature, and a plain dependency does not wait for that, unless nothing but the
// signature will say that the work did anything.
func startable(p gate.Counted) bool {
	return !p.Unshown && (closed(p.State.Status) || p.Gate == "human" && p.State.Status == fact.Implemented && passed(p))
}

const unaccepted = "no check shows that this work made a difference, and no person has accepted it"

func edgeState(g judge, t *tree.Tree, s string) (fact.Result, string) {
	r, ok := tree.ParseRef(s)
	switch {
	case !ok:
		return fact.Unknown, "not a reference to a brief, issue or milestone"
	case r.Milestone != "":
		return milestoneState(t, s)
	case r.Issue > 0:
		return issueState(t, s)
	}
	b, why := target(t, r)
	if b == nil {
		return fact.Unknown, why
	}
	if closed(b.State.Status) {
		if t.ByID[b.ID] == b && g.Counted(b).Unshown { // a neighbour's gate is not here
			return fact.Fail, unaccepted
		}
		return fact.Pass, ""
	}
	return fact.Fail, "it is " + string(b.State.Status)
}

// issueState: only an issue closed as completed is settled, and only a pull request that was merged. A
// forge that knows no reasons says none, and there a close is all there is.
func issueState(t *tree.Tree, ref string) (fact.Result, string) {
	f, n := t.Where(ref)
	if p := pull(t, ref); p != nil {
		switch {
		case !p.MergedAt.IsZero():
			return fact.Pass, ""
		case strings.EqualFold(p.State, "open"):
			return fact.Fail, "the pull request is open"
		case strings.EqualFold(p.State, "closed"):
			return fact.Fail, "the pull request was closed without a merge"
		}
		return fact.Unknown, "the state of the pull request was not read"
	}
	if f == nil || f.Issues[n] == nil {
		return fact.Unknown, "the issue was not read"
	}
	if f.Issues[n].State != "closed" {
		return fact.Fail, "the issue is open"
	}
	states, read := f.Issues[n].States.All()
	if !read || len(states) == 0 || !states[len(states)-1].Closed {
		return fact.Unknown, "how the issue was closed was not read"
	}
	if why := states[len(states)-1].Reason; why != "" && why != "completed" {
		return fact.Fail, "the issue was closed as " + why + ", not as completed"
	}
	return fact.Pass, ""
}

// pull is the pull request that ref names, or nil for an issue and for what was not read. One number can
// mean one of each, so an issue whose read failed for another reason is no pull request.
func pull(t *tree.Tree, ref string) *tree.PR {
	f, n := t.Where(ref)
	if f == nil || f.Issues[n] != nil {
		return nil
	} else if why := f.Missing["issue issue "+strconv.Itoa(n)]; why != "" && !strings.Contains(why, tree.IsAChange) {
		return nil
	}
	return f.PRs[n]
}

func handoffTo(p gate.Counted, consumer fact.ID) *fact.Handoff {
	for i, h := range p.Handoffs {
		if h.Consumer == string(consumer) {
			return &p.Handoffs[i]
		}
	}
	return nil
}

// receipt says whether a consumer may start from the producer's landed delivery before the
// producer is verified: the whole work landed and still stands, and its contract check must have
// passed on or after that delivery.
func receipt(g judge, t *tree.Tree, b *tree.Brief, p gate.Counted, h *fact.Handoff) (state fact.Result, owner, detail string) {
	d, run := p.State.Delivery, p.State.ByCheck[h.Contract]
	known := false
	for _, c := range p.Checks {
		known = known || c.ID == h.Contract
	}
	switch {
	case !known:
		return fact.Unknown, "producer's author", "contract check " + h.Contract + " is not one of the producer's checks"
	case d == nil:
		return fact.Fail, "producer's worker", "awaiting-delivery"
	}
	if state, owner, detail = g.Handed(b); state != fact.Pass {
		return state, owner, detail
	}
	switch {
	case fact.CheckOf(p.Checks, h.Contract).Waits != "":
		return fact.Fail, "producer's repair", "contract-waits-for-a-builder"
	case run == nil:
		return fact.Fail, "verifier", "awaiting-contract-run"
	case run.At.Before(d.At):
		return fact.Fail, "producer", "receipt-stale"
	case p.State.Result[h.Contract].Result == fact.Fail:
		return fact.Fail, "producer's repair", "contract-failed"
	case p.State.Result[h.Contract].Result != fact.Pass:
		return fact.Unknown, "verifier", "the contract check did not finish"
	case t.Config.OnGitLab(run.By):
		return fact.Unknown, "operator", "the contract check was run by an account on GitLab, and a handoff does not rest on such a run"
	case p.Doubt[h.Contract] != nil:
		return fact.Unknown, "operator", p.Doubt[h.Contract][0].Detail
	}
	return fact.Pass, "", ""
}

// milestoneState: a milestone is reached when every contributor is done, every milestone it
// requires is reached and it was accepted. Only a receipt proves that, and nothing installed reads
// one, so no milestone counts as reached. An "accepted" that somebody typed is no proof.
func milestoneState(t *tree.Tree, s string) (fact.Result, string) {
	r, ok := tree.ParseRef(s)
	if !ok || r.Milestone == "" || r.Rev == 0 {
		return fact.Unknown, "not a versioned milestone reference"
	}
	if r.Cell != "" || r.Repo != "" {
		return fact.Unknown, "the milestone is in another repository"
	}
	return reached(t, fmt.Sprintf("%s@%d", r.Milestone, r.Rev), map[string]bool{})
}

func reached(t *tree.Tree, m string, seen map[string]bool) (fact.Result, string) {
	if seen[m] {
		return fact.Fail, m + " depends on itself"
	}
	seen[m] = true
	defer delete(seen, m)
	rec := milestone(t, m)
	if rec == nil {
		return fact.Unknown, "no record of " + m
	}
	state, why := fact.Pass, ""
	worse := func(r fact.Result, w string) {
		if r != fact.Pass && state != fact.Fail && (state == fact.Pass || r == fact.Fail) {
			state, why = r, w
		}
	}
	for _, c := range texts(rec["contributes"]) {
		id, _, _ := strings.Cut(c, "@")
		if b := t.ByID[fact.ID(strings.Replace(id, ":", "/", 1))]; b == nil {
			worse(fact.Unknown, "contributor "+c+" was not found")
		} else if b.State.Status != fact.Done {
			worse(fact.Fail, string(b.ID)+" is "+string(b.State.Status))
		}
	}
	for _, q := range texts(rec["requires-milestones"]) {
		r, w := reached(t, q, seen)
		worse(r, w)
	}
	worse(fact.Unknown, "whether "+m+" was accepted could not be checked")
	return state, why
}

func milestone(t *tree.Tree, ref string) map[string]any {
	stream, rest, _ := strings.Cut(ref, ":")
	id, version, _ := strings.Cut(rest, "@")
	for _, s := range t.Streams {
		if s.Name != stream {
			continue
		}
		list, _ := s.Extra["milestones"].([]any)
		for _, x := range list {
			if m, _ := x.(map[string]any); m != nil && text(m["id"]) == id && text(m["version"]) == version {
				return m
			}
		}
	}
	return nil
}
