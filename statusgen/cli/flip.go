package cli

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

// autoFlip moves every brief that has earned its next state. Human-gated briefs that wait for
// their card are not reported as stuck: they wait for a person, as they should.
func autoFlip(c *Call) int {
	c.Forge = !c.Offline
	t, err := c.one(want{open: c.DryRun, pulls: c.DryRun})
	if err != nil {
		if errors.As(err, new(unread)) { // the job counts the lines of the answer, and this is none of a brief
			c.say("COULD-NOT-CHECK: the forge could not be read, so no brief was judged")
		}
		return c.fail("%v", err)
	}
	events, skips := gate.Flip(t, c.actor(t, ""))
	_, kept, no, bad := each(events, func(es []fact.Event) ([]record.File, error) { return c.record(t, es) })
	stuck := 0
	for _, id := range slices.Sorted(maps.Keys(no)) {
		stuck++
		c.say("%s REFUSED (stays %s) — %s (problem, author)", id, t.ByID[id].State.Status, no.why(id))
	}
	switch events = kept; {
	case c.DryRun:
		c.flips(t, events)
	default:
		word := "FLIPPED"
		if bad != nil {
			word = "READY"
		}
		for _, e := range events {
			if e.State != nil {
				c.say("%s "+word+" %s→%s — %s", e.Brief, e.State.From, e.State.To, gate.Unnamed(e.State.Why))
			}
		}
	}
	for _, s := range skips {
		if b := t.ByID[s.Brief]; s.To != fact.Done || b.Gate != "model" {
			continue
		}
		stuck++
		word := "REFUSED"
		if s.Verdict.Result == fact.Unknown {
			word = "COULD-NOT-CHECK"
		}
		c.say("%s %s (stays verified) — %s", s.Brief, word, reasons(s.Verdict))
	}
	if bad != nil {
		return c.fail("no brief was moved: %v", bad)
	}
	if len(events) > 0 && !c.DryRun {
		if code := c.follow(t.Root); code != Yes {
			return code
		}
	}
	if c.Check && stuck > 0 {
		return Unchecked
	}
	return Yes
}

// flips lists what would move, for a person who decides whether it may: what carries each brief,
// and what the gate does not judge but the reader may know better.
func (c *Call) flips(t *tree.Tree, events []fact.Event) {
	var ids []fact.ID
	path, note, reviews := map[fact.ID]string{}, map[fact.ID]string{}, map[fact.ID][]*fact.Event{}
	closing := 0
	for i := range events {
		e := &events[i]
		switch {
		case e.State != nil:
			if path[e.Brief] == "" {
				ids, path[e.Brief] = append(ids, e.Brief), string(e.State.From)
			}
			path[e.Brief] += "→" + string(e.State.To)
			if _, more, ok := strings.Cut(e.State.Why, "; "); ok {
				note[e.Brief] = gate.Unnamed(more)
			}
			if e.State.To == fact.Done {
				closing++
			}
		case e.Approval != nil:
			reviews[e.Brief] = append(reviews[e.Brief], e)
		}
	}
	g := gate.New(t)
	c.say("%d briefs would move, %d of them to done. Nothing was changed.", len(ids), closing)
	for _, id := range ids {
		b := t.ByID[id]
		c.say("\n%s READY %s — %s", id, path[id], b.Title)
		known := map[int]bool{}
		if d := gate.DeliveredBy(t, id); d != nil {
			known[d.PR] = true
			c.say("  delivered:       %s", landed(t, d))
		}
		var runs []*fact.Event
		seen := g.Counted(b)
		for _, ch := range b.Checks {
			if r := seen.State.ByCheck[ch.ID]; r != nil && !slices.Contains(runs, r) {
				runs = append(runs, r)
			}
		}
		for _, r := range runs {
			n := 0
			for _, x := range seen.State.ByCheck {
				if x == r {
					n++
				}
			}
			c.say("  checked:         %d of %d checks pass at %.9s, %s, by %s", n, len(b.Checks), r.Commit, r.At.Format("2006-01-02"), r.By.Called())
		}
		if note[id] != "" {
			c.say("  note:            %s", oneLine(note[id]))
		}
		for _, r := range reviews[id] {
			known[r.Approval.Issue] = true
			c.say("  approved:        #%d, %s, by %s", r.Approval.Issue, r.At.Format("2006-01-02"), r.By.Called())
		}
		for _, m := range alsoChanged(t, id, known) {
			c.say("  also changed by: %s; %s", landed(t, m), c.inRun(t, m, runs))
		}
		c.mentions(t, id)
	}
	if len(ids) > 0 {
		c.say("")
	}
}

func landed(t *tree.Tree, c *tree.Commit) string {
	pr, title := "", c.Subject
	if c.PR > 0 {
		pr = fmt.Sprintf("#%d, ", c.PR)
		if t.Forge != nil && t.Forge.PRs[c.PR] != nil {
			title = cmp.Or(t.Forge.PRs[c.PR].Title, title)
		}
	}
	return fmt.Sprintf("%s%.9s, %s, %q", pr, c.Hash, c.At.Format("2006-01-02"), title)
}

// alsoChanged are the landed changes of code that name the brief only in their title. A title is no
// proof of a delivery, so the gate does not count them; a person should see them.
func alsoChanged(t *tree.Tree, id fact.ID, known map[int]bool) []*tree.Commit {
	code := map[*tree.Commit]bool{}
	for c, at := range t.Git.Landing {
		code[at] = code[at] || c.Code || c == at && tree.Together(at, nil, true).Code()
	}
	var out []*tree.Commit
	for _, m := range t.Git.Chain() {
		title := m.Subject
		if t.Forge != nil && t.Forge.PRs[m.PR] != nil {
			title += "\n" + t.Forge.PRs[m.PR].Title
		}
		if code[m] && (m.PR == 0 || !known[m.PR]) && namesBrief(title, id) && !slices.Contains(t.Git.Delivered[id], m) {
			out = append(out, m)
		}
	}
	return out
}

func (c *Call) inRun(t *tree.Tree, m *tree.Commit, runs []*fact.Event) string {
	for _, r := range runs {
		if c.within(t.Root, m.Hash, r.Commit) != nil {
			return "NOT shown to be in the commit that was checked"
		}
	}
	return "in the commit that was checked"
}

// mentions lists the open issues and pull requests that name the brief.
func (c *Call) mentions(t *tree.Tree, id fact.ID) {
	const label = "  still open:      "
	if t.Forge == nil {
		c.say(label + "not known, the forge was not read")
		return
	}
	issues, why := t.Forge.ListIssues("issues")
	for _, i := range issues {
		if strings.EqualFold(i.State, "open") && namesBrief(i.Title+"\n"+i.Body, id) {
			c.say(label+"issue #%d, %q", i.Number, i.Title)
		}
	}
	prs, whyPRs := t.Forge.ListPRs("open-prs")
	for _, p := range prs {
		if strings.EqualFold(p.State, "open") && namesBrief(p.Title+"\n"+p.Body, id) {
			c.say(label+"pull request #%d, %q", p.Number, p.Title)
		}
	}
	if why := cmp.Or(why, whyPRs); why != "" {
		c.say(label+"perhaps more, not all was read: %s", why)
	}
}

// namesBrief finds stream/07, and stream--07 or stream-07 as branches spell it.
func namesBrief(text string, id fact.ID) bool {
	word := func(b byte) bool {
		return b == '-' || b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	for _, sep := range []string{"/", "--", "-"} {
		name := id.Stream() + sep + id.Num()
		for rest, before := text, byte(' '); ; {
			i := strings.Index(rest, name)
			if i < 0 {
				break
			}
			if i > 0 {
				before = rest[i-1]
			}
			end := i + len(name)
			open := !word(before) || sep != "/" && strings.HasSuffix(rest[:i], "--")
			if open && (end == len(rest) || rest[end] == '-' || !word(rest[end])) {
				return true
			}
			before, rest = rest[end-1], rest[end:]
		}
	}
	return false
}
