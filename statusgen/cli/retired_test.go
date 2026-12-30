package cli

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The scan takes a placeholder off the board when its issue ends. In a stream with records the lint
// asks the forge whether the issue did, and nothing but a placeholder leaves that way.
func TestAPlaceholderLeavesWithItsIssue(t *testing.T) {
	const (
		page  = "docs/streams/alpha/issue-7.md"
		away  = "docs/streams/alpha/done/issue-7.md"
		log   = "docs/streams/alpha/records/issue-7/import.jsonl"
		event = `{"v":1,"kind":"state","brief":"alpha/issue-7","at":"2029-12-02T00:00:00Z","by":{},"basis":"imported","state":{"to":"blocked"}}` + "\n"
	)
	text := func(status, gate, repo string) string {
		return "---\nschema: placeholder-v1\nbrief: alpha/issue-7\nissue: 7\nrepo: " + repo + "\nwave: 0\nstatus: " + status + "\ngate: " + gate + "\nlabels: [bug]\n---\nSee issue #7 — the issue body is the spec.\n"
	}
	retire := func(r repo, text string) {
		r.git("rm", "-q", page)
		r.write(away, strings.Replace(text, "status: blocked", "status: done\nresolved: issue-close", 1))
	}
	issue := func(state string, by fact.Actor, via string, labels ...string) *tree.Issue {
		i := &tree.Issue{Number: 7, State: state, Labels: labels, LabelLog: tree.Read[tree.LabelEvent](), States: tree.Read[tree.StateEvent]()}
		if state == "closed" {
			i.States.Add(tree.StateEvent{Closed: true, By: by, At: clock, Via: via})
		}
		return i
	}
	ada := fact.Actor{Login: "ada", UID: 20, Kind: "human"}
	bob := fact.Actor{Login: "bob", UID: 21, Kind: "human"}
	app := fact.Actor{Login: "worker[bot]", UID: 11, Kind: "app"}
	open, closed := issue("open", ada, ""), issue("closed", app, "change")
	was := issue("closed", app, "change")
	was.LabelLog.Add(tree.LabelEvent{Label: "risk:high", Removed: true, By: app, At: clock, Via: tree.ByHand})
	unlogged := issue("closed", app, "change")
	unlogged.LabelLog = tree.List[tree.LabelEvent]{}
	unsaid := issue("closed", app, "change")
	unsaid.States = tree.List[tree.StateEvent]{}
	remove := func(r repo, _ string) { r.git("rm", "-q", page) }
	for name, c := range map[string]struct {
		gate, repo string
		issue      *tree.Issue
		do         func(r repo, text string)
		refuse     string
		notice     string
		bare       bool // it has no records
	}{
		"its issue is closed":       {issue: closed, do: retire},
		"a label keeps it off":      {issue: issue("open", ada, "", "verify-gate"), do: retire},
		"its issue is open":         {issue: open, do: retire, refuse: "[gate-retired-open]"},
		"its issue was not read":    {do: retire, refuse: "was not read from the forge: no answer, so nobody can tell"},
		"another repository's":      {repo: "acme/other", do: retire, notice: "[gate-retired-open]"},
		"it had risk:high":          {issue: was, do: retire, refuse: "counts as risk:high: it was taken off by"},
		"its labels were not read":  {issue: unlogged, do: retire, refuse: "could-not-check"},
		"human, by hand":            {gate: "human", issue: issue("closed", ada, tree.ByHand), do: retire},
		"human, by an app":          {gate: "human", issue: issue("closed", app, tree.ByHand), do: retire, refuse: "who may not decide"},
		"human, by a stranger":      {gate: "human", issue: issue("closed", bob, tree.ByHand), do: retire, refuse: "who may not decide"},
		"human, by a merge":         {gate: "human", issue: issue("closed", ada, "change"), do: retire, refuse: "by a change or by an app"},
		"human, the forge is vague": {gate: "human", issue: issue("closed", ada, ""), do: retire, refuse: "could-not-check"},
		"human, a label":            {gate: "human", issue: issue("open", ada, "", "verify-gate"), do: retire, refuse: "a label does not end it"},
		"human, who was not read":   {gate: "human", issue: unsaid, do: retire, refuse: "who closed it was not read"},
		"human, another repository": {gate: "human", repo: "acme/other", do: retire, refuse: "[gate-retired-open]"},
		"another issue is closed":   {issue: closed, do: func(r repo, s string) { retire(r, strings.Replace(s, "issue: 7", "issue: 8", 1)) }, refuse: "gate-"},
		"deleted, issue closed":     {issue: closed, do: remove, bare: true},
		"deleted, issue open":       {issue: open, do: remove, bare: true, refuse: "[gate-retired-open]"},
		"deleted, issue not read":   {do: remove, bare: true, refuse: "[gate-forge-unread]"},
		"deleted, it had risk:high": {issue: was, do: remove, bare: true, refuse: "counts as risk:high: it was taken off by"},
		"deleted, a person decides": {gate: "human", issue: closed, do: remove, bare: true, refuse: "gate-"},
		"deleted, with its records": {issue: closed, do: remove, refuse: "gate-history-rewritten"},
		"to the archive, issue open": {issue: open, bare: true, do: func(r repo, s string) {
			remove(r, s)
			r.write("docs/archive/streams/alpha/issue-7.md", s)
		}, refuse: "[gate-retired-open]"},
		"with its records": {issue: closed, do: func(r repo, s string) {
			retire(r, s)
			r.git("rm", "-q", log, "docs/streams/.history.jsonl")
		}, refuse: "gate-history-rewritten"},
		"a brief calls itself one": {issue: closed, do: func(r repo, s string) {
			r.write(one, strings.Replace(s, "issue-7", "01", 1))
		}, refuse: "gate-identity-changed"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			jobRoster(t)
			if c.repo == "" {
				c.repo = "acme/app"
			}
			if c.gate == "" {
				c.gate = "model"
			}
			was := text("blocked", c.gate, c.repo)
			r.write(page, was)
			if !c.bare {
				r.write(log, event)
				r.write("docs/streams/.history.jsonl", `{"ts":"2029-12-02T00:00:00Z","brief":"alpha/issue-7","from":"","to":"blocked"}`+"\n") // the old log stays
			}
			r.git("add", "-A")
			r.git("commit", "-q", "--amend", "--no-edit") // the log came with the conversion
			c.do(r, was)
			r.commit(worker, "retire it")
			f := &tree.Forge{At: clock, Issues: map[int]*tree.Issue{8: {Number: 8, State: "closed"}}}
			if c.issue != nil {
				f.Issues[7] = c.issue
			} else {
				f.Missing = map[string]string{"issue issue 7": "no answer"}
			}
			code, _, errs := r.run("lint", "--base", "HEAD^", "--forge-snapshot", r.said(f))
			if (code == Yes) != (c.refuse == "") || !strings.Contains(errs, c.refuse) || !strings.Contains(errs, c.notice) {
				t.Errorf("exit %d\n%s", code, errs)
			}
			if c.refuse != "" || c.notice != "" || c.bare {
				return
			}
			// The issue is opened again, and the scan puts the file back.
			r.git("rm", "-q", away)
			r.write(page, text("todo", c.gate, c.repo))
			r.commit(worker, "open again")
			f.Issues[7] = open
			if code, _, errs := r.run("lint", "--base", "HEAD^", "--forge-snapshot", r.said(f)); code != Yes {
				t.Errorf("opened again: exit %d\n%s", code, errs)
			}
		})
	}
}
