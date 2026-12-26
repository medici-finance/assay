package legacy

import (
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// amendments reads the records of checks that were changed after delivery: the commit that
// changed them and the comment said to approve it. Neither is proof; both are for a gate to
// look up. The two are separate events with one commit.
func (d *doc) amendments(in Input, lines []string) {
	seen, rows := map[string]bool{}, ""
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			rows = ""
			continue
		}
		kind, rest, _ := strings.Cut(l, ":")
		if kind == "Acceptance-Changes" {
			rows = rest
		}
		if kind != "Acceptance-Transition" {
			continue
		}
		commit, link := field(rest, "amendment"), field(rest, "approval")
		m := commentRe.FindStringSubmatch(link)
		if !isHex(commit, 40, 64) || m == nil {
			d.problem("amendment-unreadable", "a changed check names no commit and approval: %.60q", rest)
			continue
		}
		base := fact.Event{V: 1, Brief: in.ID, Commit: strings.ToLower(commit), Basis: fact.Imported, Src: in.Path}
		for _, r := range strings.Split(rows, ",") {
			id, what, _ := strings.Cut(strings.TrimSpace(r), "=")
			if key := commit + " " + id; !seen[key] {
				seen[key] = true
				e := base
				e.Kind, e.Change = fact.KCheckChange, &fact.CheckChange{Check: id, Why: what}
				d.events = append(d.events, e)
			}
		}
		if key := commit + " " + link; !seen[key] {
			seen[key] = true
			issue, _ := strconv.Atoi(m[2])
			id, _ := strconv.ParseInt(m[3], 10, 64)
			e := base
			e.Kind, e.Approval = fact.KApproval, &fact.Approval{Repo: m[1], Issue: issue, Comment: id, Scope: "check-change"}
			d.events = append(d.events, e)
		}
	}
}
