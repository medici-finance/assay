package rules

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	provenWithin = 72 * time.Hour // how long delivered work may wait for its first check run
	day          = 24 * time.Hour
)

func anyBrief(b *tree.Brief) bool { return !b.Placeholder }

// tableAgreement: in a hand-kept stream the board is the README table, so a brief that is only
// in one of the two is either invisible or imaginary.
func tableAgreement(t *tree.Tree, report emit) {
	for _, s := range t.Streams {
		if !s.Native {
			rowsAgree(s, report)
		}
	}
}

func rowsAgree(s *tree.Stream, report emit) {
	files := slices.ContainsFunc(s.Briefs, func(b *tree.Brief) bool { return !b.Placeholder && b.Path != "" })
	for _, b := range s.Briefs {
		num, out := b.ID.Num(), onPath(streamFile(s), about(briefs(b), report))
		switch {
		case b.InTable && b.Legacy != nil && b.Legacy.Status != "" && !fact.Status(b.Legacy.Status).Valid():
			out(num, "row %s has status %q: want one of todo, in-progress, implemented, verified, done, blocked or withdrawn.", num, b.Legacy.Status)
		case b.Placeholder:
		case b.InTable && b.Path == "" && files:
			out(num, "row %s has no brief-%s file: add the file or remove the row.", num, num)
		case !b.InTable && typed(b):
			out(num, "%s has no row in the table: add one, or nobody will see the brief.", path.Base(b.Path))
		case b.InTable && typed(b) && b.Legacy != nil && b.Legacy.Wave != b.Wave:
			out(num, "row %s says wave %d but the brief says %d.", num, b.Legacy.Wave, b.Wave)
		}
	}
}

// recorded: closed work names what closed it. How good that is, package gate decides.
func recorded(_ *tree.Tree, b *tree.Brief, out say) {
	s := b.State
	if (s.Status == fact.Verified || s.Status == fact.Done) && s.LastRun == nil && s.Review == nil && len(s.Approvals) == 0 {
		out("state", "it is %s but no check run, review or approval is recorded: record one, or reopen it.", s.Status)
	}
}

func closed(b *tree.Brief) bool { s := b.State.Status; return s == fact.Done || s == fact.Withdrawn }

func archivedClosed(t *tree.Tree, report emit) {
	for _, s := range t.Archived {
		for _, b := range s.Briefs {
			if (b.InTable || b.Placeholder) && !closed(b) {
				onBrief(b, report)("state", "it is archived but %s: finish or withdraw it, or move it back.", b.State.Status)
			}
		}
	}
}

func archiveReady(_ *tree.Tree, s *tree.Stream, out say) {
	real := 0
	for _, b := range s.Briefs {
		if !closed(b) {
			return
		}
		if !b.Placeholder {
			real++
		}
	}
	if real > 0 {
		out("state", "%s closed: move the stream to docs/archive.", plural(real, "brief")+" and all")
	}
}

// issueHidden: the done directory takes an issue off the board, so only a finished one goes there.
func issueHidden(t *tree.Tree, report emit) {
	for _, b := range t.ByID {
		if b.Placeholder && path.Base(path.Dir(b.Path)) == "done" && !closed(b) {
			onBrief(b, report)("state", "it lies in done but is %s: move it back to the stream, or finish it.", b.State.Status)
		}
	}
}

func placeholderDone(_ *tree.Tree, b *tree.Brief, out say) {
	if closed(b) {
		out("state", "its issue is closed: move the file to the stream's done directory.")
	}
}

// unproven: delivered work nobody has checked for days is a claim, not a result.
func unproven(t *tree.Tree, b *tree.Brief, out say) {
	s := b.State
	if s.Status != fact.Implemented || len(b.Checks) == 0 || s.LastRun != nil {
		return
	}
	since := s.Since
	if s.Delivery != nil {
		since = s.Delivery
	}
	if since == nil || since.At.IsZero() || t.Now.Sub(since.At) < provenWithin {
		return
	}
	out("checks", "it has been implemented for %s and nobody has run its %s yet: run them.",
		plural(int(t.Now.Sub(since.At)/day), "day"), plural(len(b.Checks), "check"))
}

// failedThenChanged: a failure from before the last change to the work may no longer be true.
func failedThenChanged(t *tree.Tree, b *tree.Brief, out say) {
	run := b.State.LastRun
	if b.State.Status != fact.Implemented || run == nil || run.Run.Outcome() != fact.Fail || unasked(t, b) { // decision-unfiled says it
		return
	}
	if c, _ := changedAfter(t, b, run); c != nil {
		out("checks", "its last run failed on %s and %s changed the work after that: run the checks again.", run.At.Format(time.DateOnly), short(c.Hash))
	}
}

// changedAfter is the newest commit after the run that changed the brief's files, delivered it or
// changed code and names an issue of it. known: without one, the history shows that there is none.
func changedAfter(t *tree.Tree, b *tree.Brief, run *fact.Event) (newest *tree.Commit, known bool) {
	if t.Git == nil || run.At.IsZero() {
		return nil, false
	}
	changes := slices.DeleteFunc(slices.Clone(t.Git.Delivered[b.ID]), func(m *tree.Commit) bool {
		return !slices.Contains(m.Briefs, b.ID) && slices.ContainsFunc(t.Git.Commits, func(c *tree.Commit) bool {
			return cutAt(t.Git, c) && c != m && t.Git.Landing[c] == m // what it seems to bring in may have been on the branch before
		})
	})
	for _, f := range b.Files {
		if c := lastWork(t.Git, f); c != nil {
			changes = append(changes, c)
		}
	}
	named := b.Issues
	for _, ref := range named {
		n := cmp.Or(t.Issue(ref), t.Issue("#"+ref)) // a number alone is an issue here
		for _, c := range t.Git.Commits {
			if n > 0 && c.Code && !cutAt(t.Git, c) && fact.HasWord(c.Subject, "#"+strconv.Itoa(n)) {
				changes = append(changes, c)
			}
		}
	}
	after := run.At
	if run.DateOnly { // the run may have come after anything else that day
		after = after.AddDate(0, 0, 1)
	}
	for _, c := range changes {
		if c.At.After(after) && (newest == nil || c.At.After(newest.At)) {
			newest = c
		}
	}
	return newest, len(b.Files)+len(b.Issues)+len(changes) > 0 && t.Git.Err == nil && !t.Git.Shallow
}

// cutAt: a shallow clone begins at this commit, which then seems to have written every file there is.
func cutAt(g *tree.Git, c *tree.Commit) bool { return g.Shallow && len(c.Parents) == 0 }

// lastWork is the newest commit that changed the file, but for those at which a shallow clone begins
// and the one that converted the repository: that writes the same things another way, and does no work.
func lastWork(g *tree.Git, f string) *tree.Commit {
	c := g.Touched[f]
	none := func(c *tree.Commit) bool {
		return cutAt(g, c) || strings.HasPrefix(f, "docs/") && slices.ContainsFunc(c.Files, func(p string) bool { return strings.HasSuffix(p, "/import.jsonl") })
	}
	if c == nil || !none(c) {
		return c
	}
	for _, c := range g.Commits {
		if !none(c) && slices.Contains(c.Files, f) {
			return c
		}
	}
	return nil
}

func short(h string) string { return h[:min(len(h), 9)] }

// landed: main already carries the work but the board still offers it.
func landed(t *tree.Tree, report emit) {
	eachBrief(open, landedHere)(t, report)
	landedNextDoor(t, report)
}

func landedHere(t *tree.Tree, b *tree.Brief, out say) {
	if s := b.State.Status; s != fact.Todo && s != fact.InProgress || t.Git == nil {
		return
	}
	partial := slices.ContainsFunc(b.Delivers, func(d tree.Delivers) bool { return d.Covers == "partial" })
	if cs := t.Git.Delivered[b.ID]; len(cs) > 0 && !partial {
		out("state", "%s on main delivers it but it is still %s: record the delivery, or mark the delivery partial.", short(cs[0].Hash), b.State.Status)
	}
}

// landedNextDoor: a change may deliver a brief in another repository, where nobody can touch its state.
func landedNextDoor(t *tree.Tree, report emit) {
	found, unread := t.NextDoor()
	eachBrief(open, func(_ *tree.Tree, b *tree.Brief, out say) {
		if at := found[b.ID]; len(at) > 0 {
			out("next-door", "%s says it is work on it but it is still %s: read what that change covers, then record the delivery, or cite it as partial.", at[0].Name(), b.State.Status)
		}
	})(t, report)
	for _, why := range unread {
		report(tree.Finding{Path: "docs/streams/graph-repos.yaml", Key: why, Unknown: true,
			Msg: "whether work on a brief of this board landed there is not known: " + why + "."})
	}
}

// unasked: a person decides the brief, it names no issue that asks them, and the question is due,
// because nothing else stands before the work.
func unasked(t *tree.Tree, b *tree.Brief) bool {
	if b.Gate != "human" || b.DecisionIssue != 0 || isPlaceholder(b) || b.State.Status == fact.Blocked {
		return false
	}
	return b.State.Status.Rank() > 0 || !slices.ContainsFunc(b.Depends, func(d string) bool {
		to := resolve(t, d).brief
		return to == nil || to.State.Status.Rank() < fact.Verified.Rank()
	})
}

// decisionUnfiled names what comes next: once the checks passed it is the sign-off card, and a
// failure that later work may have mended comes before any question.
func decisionUnfiled(t *tree.Tree, b *tree.Brief, out say) {
	if !unasked(t, b) {
		return
	}
	failed := func(c fact.Check) bool { return b.State.Result[c.ID].Result == fact.Fail } // and the last run may leave it out
	if run := b.State.LastRun; run != nil && run.Run.Outcome() == fact.Pass && !slices.ContainsFunc(b.Checks, failed) {
		out("decision-issue", "a person decides this brief and its last run passed, but the sign-off card is missing: verify-gate-open files it once that run counts and nothing else is open.")
		return
	} else if run != nil && run.Run.Outcome() == fact.Fail {
		c, known := changedAfter(t, b, run)
		switch {
		case c != nil:
			out("decision-issue", "its last run failed on %s and %s changed the work after that, so the failure is stale: let somebody who did not do the work run the checks again.", run.At.Format(time.DateOnly), short(c.Hash))
			return
		case !known:
			out("decision-issue", "its last run failed, and whether the failure is stale is not known, because the date of the run or the history of the work could not be read: let somebody who did not do the work run the checks again.")
			return
		}
	}
	out("decision-issue", "a person decides this brief but it names no decision-issue: open the issue so that they are asked.")
}

func dependsWithdrawn(t *tree.Tree, b *tree.Brief, out say) {
	for _, d := range b.Depends {
		if to := resolve(t, d).brief; to != nil && to.State.Status == fact.Withdrawn {
			out(d, "it depends on %s, which was withdrawn: depend on the brief that took the work over, or drop the edge.", d)
		}
	}
}

// waveOrder: wave n+1 starts when wave n is done, so a dependency in the same wave stalls it.
func waveOrder(t *tree.Tree, b *tree.Brief, out say) {
	for _, d := range b.Depends {
		if to := resolve(t, d).brief; to != nil && to.Stream == b.Stream && open(to) && to.Wave >= b.Wave {
			out(d, "it is in wave %d and depends on %s in wave %d: move it to a later wave.", b.Wave, d, to.Wave)
		}
	}
}

// splitFlags: work does not become safer by being cut in pieces.
func splitFlags(t *tree.Tree, report emit) {
	shards := map[string][]*tree.Brief{}
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			if p := shardOf(b); p != "" && typed(b) {
				shards[p] = append(shards[p], b)
			}
		}
	}
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			if !typed(b) {
				continue
			}
			out := onBrief(b, report)
			stem := shardOf(b)
			var from []*tree.Brief
			if p := t.ByID[fact.ID(stem)]; p != nil {
				from = append(from, p)
			} else {
				from = append(from, shards[stem]...)
			}
			if p := t.ByID[fact.ID(b.SplitFrom)]; p == b {
				out("split-from", "split-from names this brief itself.")
			} else if p != nil {
				from = append(from, p)
			} else if b.SplitFrom != "" {
				report(tree.Finding{Brief: b.ID, Path: b.Path, Key: "split-from", Unknown: true,
					Msg: "split-from names " + b.SplitFrom + ", which is gone, so its risk answers could not be compared."})
			}
			for _, p := range from {
				if lost := weaker(b, p); lost != "" {
					out(lost, "%s is weaker here than on %s, which it was split from: keep the stricter value.", lost, p.ID)
				}
			}
		}
	}
}

// shardOf is the brief a lettered number was cut from: x/07b comes from x/07.
func shardOf(b *tree.Brief) string {
	stem := strings.TrimRight(string(b.ID), "abcdefghijklmnopqrstuvwxyz")
	if stem == string(b.ID) || b.Placeholder {
		return ""
	}
	return stem
}

func weaker(b, than *tree.Brief) string {
	r, p := b.Risk, than.Risk
	switch {
	case than.Gate == "human" && b.Gate != "human":
		return "gate"
	case p.Regulatory && !r.Regulatory:
		return "risk.regulatory"
	case p.Customer && !r.Customer:
		return "risk.customer"
	case p.Irreversible && !r.Irreversible:
		return "risk.irreversible"
	case p.SensitiveData && !r.SensitiveData:
		return "risk.sensitive-data"
	}
	return ""
}

var stateRules = []tree.Rule{
	{ID: "table-agreement", Sev: tree.Problem, Doc: "A hand-kept table and its brief files list the same work.", Check: tableAgreement},
	{ID: "closed-without-record", Sev: tree.Problem, Doc: "Closed work says what closed it.", Check: eachBrief(anyBrief, recorded)},
	{ID: "archived-open", Sev: tree.Notice, Doc: "Unfinished work is not hidden in the archive.", Check: archivedClosed},
	{ID: "archived-open-new", Sev: tree.Problem, Doc: "No change hides unfinished work in the archive.", Check: added(archivedClosed), Change: true},
	{ID: "issue-hidden", Sev: tree.Problem, Doc: "No open issue is put away as done.", Check: issueHidden},
	{ID: "split-flags", Sev: tree.Problem, Doc: "A part of a brief keeps the risk of the whole.", Check: splitFlags},
	{ID: "archive-ready", Sev: tree.Notice, Doc: "A finished stream leaves the board.", Check: eachStream(archiveReady)},
	{ID: "placeholder-done", Sev: tree.Notice, Doc: "A closed issue leaves the board.", Check: eachBrief(isPlaceholder, placeholderDone)},
	{ID: "unproven", Sev: tree.Notice, Doc: "Delivered work gets its checks run.", Check: eachBrief(open, unproven)},
	{ID: "failed-then-changed", Sev: tree.Notice, Doc: "An old failure is asked again after new work.", Check: eachBrief(open, failedThenChanged)},
	{ID: "landed", Sev: tree.Notice, Doc: "Work already on main, here or next door, is not offered again.", Check: landed},
	{ID: "decision-unfiled", Sev: tree.Notice, Doc: "A person who must decide has been asked.", Check: eachBrief(open, decisionUnfiled)},
	{ID: "depends-withdrawn", Sev: tree.Notice, Doc: "Nothing waits for work that will not happen.", Check: eachBrief(open, dependsWithdrawn)},
	{ID: "wave-order", Sev: tree.Notice, Doc: "A brief starts after what it needs.", Check: eachBrief(open, waveOrder)},
}
