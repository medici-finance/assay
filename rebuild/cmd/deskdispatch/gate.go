package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The gate of a review: conditions of the change under which a review would only repeat what is known. A condition that
// cannot be read holds nothing.

func isCommit(s string) bool { return commitText.MatchString(s) }

var commitText = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

type gate struct {
	f     forge.Forge
	repo  forge.Repo
	n     int
	pr    *forge.PullRequest
	head  string
	names []string // of the conditions that hold it
	why   []string
	notes []string // on the conditions that could not be read
}

func (g *gate) hold(name, format string, a ...any) {
	g.names, g.why = append(g.names, name), append(g.why, "  - "+name+": "+fmt.Sprintf(format, a...))
}

func (g *gate) note(s string) { g.notes = append(g.notes, s) }

func (g *gate) judge(mine []verdict) error {
	g.head = strings.TrimSpace(g.pr.HeadSHA)
	g.requiredChecks()
	g.description()
	g.decision()
	g.laneRuling(mine)
	for _, n := range g.notes {
		roundNote("%s — that condition does not hold the dispatch.", n)
	}
	if len(g.names) == 0 {
		return nil
	}
	head := g.head
	if !isCommit(head) {
		head = "unknown"
	}
	return kit.Refused(fmt.Sprintf("review dispatch HELD — %s#%d at head %s: %s. No reviewer was dispatched, no claim was "+
		"taken and nothing is recorded as reviewed; this is a delay, not a verdict.\n%s\n"+
		"Dispatch again once the reason clears: each condition is read fresh every time.",
		g.repo.Slug(), g.n, head, strings.Join(g.names, ", "), strings.Join(g.why, "\n")))
}

func lowered(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (g *gate) requiredChecks() {
	if strings.TrimSpace(g.pr.BaseRef) == "" || !isCommit(g.head) {
		g.note("the change's base branch or head could not be read, so its required checks could not be read")
		return
	}
	required, err := g.f.RequiredStatusChecks(g.repo, g.pr.BaseRef)
	if err != nil {
		g.note("could not read the base branch's required checks")
	}
	if len(required) == 0 || err != nil {
		return
	}
	at, err := g.f.ChecksAtHead(g.repo, g.head)
	switch {
	case err != nil || at == nil:
		g.note("could not read the checks at the head")
	case at.CheckRunsTotalCount > len(at.CheckRuns) || at.StatusTotalCount > len(at.Statuses):
		g.note("the forge served only part of the checks at the head")
	default:
		if red := redChecks(required, at); len(red) > 0 {
			g.hold("required-check-red", "%d required check(s) failed on their latest completed run: %s", len(red), strings.Join(red, ", "))
		}
	}
}

// redChecks quotes the required checks that failed under every way in which the forge reports them.
func redChecks(required []string, at *forge.ChecksAtHead) (red []string) {
	var all []change.Check
	for _, r := range at.CheckRuns {
		r.Name = lowered(r.Name)
		all = append(all, change.Check{CheckRun: r})
	}
	for _, s := range at.Statuses {
		all = append(all, change.Check{CheckRun: forge.CheckRun{Name: lowered(s.Context)}, State: s.State, CreatedAt: s.CreatedAt, IsStatus: true})
	}
	all = change.Latest(all, func(a, b change.Check) bool { return a.IsStatus == b.IsStatus })
	seen := map[string]bool{"": true}
	for _, name := range required {
		key := lowered(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		reported, failed := false, true
		for _, c := range all {
			if c.Name != key {
				continue
			}
			reported = true
			if c.IsStatus {
				failed = failed && slices.Contains([]string{"failure", "error"}, lowered(c.State))
			} else {
				failed = failed && is(c.Status, "completed") &&
					slices.Contains([]string{"failure", "timed_out", "startup_failure"}, lowered(c.Conclusion))
			}
		}
		if reported && failed {
			red = append(red, strconv.Quote(strings.TrimSpace(name)))
		}
	}
	return red
}

var (
	weightHeading = regexp.MustCompile(`(?mi)^#{1,6}[ \t]+weight\b.*$`)
	anyHeading    = regexp.MustCompile(`(?m)^#{1,6}[ \t]+\S`)
	declaredHead  = regexp.MustCompile("(?mi)^[ \\t>|*+-]*head[ \\t]+`?([0-9a-f]{7,40})\\b")
)

// description holds a change whose text states the weight of an earlier head.
func (g *gate) description() {
	at := weightHeading.FindStringIndex(g.pr.Body)
	if at == nil {
		return
	}
	section := g.pr.Body[at[1]:]
	if next := anyHeading.FindStringIndex(section); next != nil {
		section = section[:next[0]]
	}
	head := strings.ToLower(g.head)
	var declared []string
	for _, m := range declaredHead.FindAllStringSubmatch(section, -1) {
		if !strings.ContainsAny(m[1], "0123456789") {
			continue
		}
		declared = append(declared, strings.ToLower(m[1]))
		if strings.HasPrefix(head, strings.ToLower(m[1])) {
			return
		}
	}
	if len(declared) > 0 && isCommit(head) {
		g.hold("description-stale", "the description's weight section declares head %s, which is not "+
			"the head on the forge — the description was not updated for this head", strings.Join(declared, ", "))
	}
}

func (g *gate) ruling(n int, isChange bool) rulingState {
	if kit.BlessAuthorityLogin() == "" {
		return rulingUnknown
	}
	state, _, _ := itemRuling(g.f, g.repo, n, isChange)
	return state
}

func (g *gate) decision() {
	if !hasLabel(g.pr.Labels, decisionLabel) {
		return
	}
	switch g.ruling(g.n, true) {
	case rulingMissing:
		g.hold("decision-not-ruled", "the change carries `"+decisionLabel+"` and the ratifying identity has "+
			"written nothing on it since that label was applied")
	case rulingUnknown:
		g.note("the change carries `" + decisionLabel + "` but whether a ruling is recorded could not be read")
	}
}

var itemRef = regexp.MustCompile(`^(?:([A-Za-z0-9._-]+/[A-Za-z0-9._-]+))?#([0-9]{1,9})$`)

// laneRuling holds a lane whose verdict at this head waits for rulings alone, while one of them is missing.
func (g *gate) laneRuling(mine []verdict) {
	if len(mine) == 0 {
		return
	}
	last := mine[len(mine)-1]
	if !last.blocking || !isCommit(g.head) || !is(last.head, g.head) || !change.PrereqOnly(last.body) {
		return
	}
	findings, _, err := change.ParseFindings(last.body)
	if err != nil {
		return
	}
	var on []string
	for _, f := range findings {
		if !f.Standing(last.head) {
			continue
		}
		switch f.Blocker {
		case "code-content":
			return
		case "external-prerequisite":
			on = append(on, strings.TrimSpace(f.SharedRepair))
		}
	}
	const blocked = "this lane's verdict at this head blocks on #"
	var waiting []string
	for _, item := range on {
		m := itemRef.FindStringSubmatch(item)
		if m == nil || m[1] != "" && !strings.EqualFold(m[1], g.repo.Slug()) {
			return
		}
		n, _ := strconv.Atoi(m[2])
		i, err := g.f.GetIssue(g.repo, n)
		if err != nil || i == nil {
			g.note(blocked + m[2] + ", which could not be read")
			return
		}
		if !is(i.State, "open") || !hasLabel(i.Labels, decisionLabel) {
			return
		}
		switch g.ruling(n, i.IsPullRequest) {
		case rulingUnknown:
			g.note(blocked + m[2] + ", whose ruling state could not be read")
			return
		case rulingMissing:
			waiting = append(waiting, "#"+m[2])
		}
	}
	if len(waiting) > 0 {
		slices.SortFunc(waiting, cmp.Compare[string])
		g.hold("lane-awaits-ruling", "this lane's review %d at this head blocked only on rulings, and "+
			"no ruling is recorded yet on %s", last.id, strings.Join(waiting, ", "))
	}
}
