package tree

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// CheckEdit is a landed change of one check of a brief. Was or Now is nil when it was added or dropped.
type CheckEdit struct {
	Commit   string
	Was, Now *fact.Check
}

// CheckEdits lists how the checks of a brief changed on main since the brief is kept as a record,
// oldest first. Whoever runs them should know what they asked before.
func (t *Tree) CheckEdits(ctx context.Context, b *Brief) ([]CheckEdit, error) {
	g := t.Landed()
	if g == nil || g.Head == "" || g.Shallow {
		return nil, errors.New("the history was not read to its start")
	}
	out, err := git(ctx, t.Root, "log", "--first-parent", "-m", "--follow", "--name-only", "--relative", "--format=%x01%H", g.Head, "--", b.Path)
	if err != nil {
		return nil, err
	}
	type version struct {
		commit string
		checks []fact.Check
	}
	var all []version
	entries := strings.Split(string(out), "\x01")
	for _, e := range slices.Backward(entries[1:]) {
		hash, file, _ := strings.Cut(strings.TrimSpace(e), "\n")
		file, _, _ = strings.Cut(strings.TrimSpace(file), "\n")
		raw, err := git(ctx, t.Root, "show", hash+":./"+file)
		if err != nil {
			return nil, err
		}
		f, _, err := parseFront(raw)
		if len(all) == 0 && (err != nil || f.m["checks"] == nil) {
			continue // a page from before the conversion
		} else if err != nil {
			return nil, fmt.Errorf("the brief at %.9s: %w", hash, err)
		}
		now, err := fact.DecodeChecks(f.m["checks"])
		if err != nil {
			return nil, fmt.Errorf("the checks at %.9s: %w", hash, err)
		}
		all = append(all, version{hash, now})
	}
	if slices.ContainsFunc(all, func(v version) bool { return runsScript(v.checks) }) {
		// A script may change while the brief is not touched.
		later, err := git(ctx, t.Root, "rev-list", "--first-parent", "--reverse", all[0].commit+".."+g.Head, "--", ":(glob)**/verify.d/**")
		if err != nil {
			return nil, err
		}
		order, err := git(ctx, t.Root, "rev-list", "--first-parent", "--reverse", all[0].commit+".."+g.Head)
		if err != nil {
			return nil, err
		}
		own, scripts := all[1:], strings.Fields(string(later))
		all = all[:1:1]
		for _, h := range strings.Fields(string(order)) {
			switch {
			case len(own) > 0 && own[0].commit == h:
				all, own = append(all, own[0]), own[1:]
			case slices.Contains(scripts, h):
				all = append(all, version{h, all[len(all)-1].checks})
			}
		}
		for i, v := range all {
			if all[i].checks, err = t.ScriptedAt(ctx, v.commit, v.checks); err != nil {
				return nil, err
			}
		}
	}
	var edits []CheckEdit
	for i := 1; i < len(all); i++ {
		edits = append(edits, between(all[i].commit, all[i-1].checks, all[i].checks)...)
	}
	return edits, nil
}

func between(commit string, was, now []fact.Check) (out []CheckEdit) {
	find := func(l []fact.Check, id string) *fact.Check {
		if i := slices.IndexFunc(l, func(c fact.Check) bool { return c.ID == id }); i >= 0 {
			return &l[i]
		}
		return nil
	}
	same := func(a, b *fact.Check) bool {
		x, _ := json.Marshal(a.Question())
		y, _ := json.Marshal(b.Question())
		return string(x) == string(y) && a.Script == b.Script
	}
	for i := range now {
		if o := find(was, now[i].ID); o == nil || !same(o, &now[i]) {
			out = append(out, CheckEdit{commit, o, &now[i]})
		}
	}
	for i := range was {
		if find(now, was[i].ID) == nil {
			out = append(out, CheckEdit{commit, &was[i], nil})
		}
	}
	return out
}
