package convert

import (
	"context"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// neighbours are the repositories this one knows, as they stand next to it.
type neighbours struct {
	names []string
	here  map[string]bool
	holds map[string]map[string]bool // by name: its files and directories; none when there is no clone
	at    map[string]string
}

func besides(ctx context.Context, t *tree.Tree) neighbours {
	n := neighbours{here: places(slices.Collect(maps.Keys(t.Paths))), holds: map[string]map[string]bool{}, at: map[string]string{}}
	add := func(slug string) {
		if name := path.Base(slug); slug != "" && name != "*" && !strings.EqualFold(name, path.Base(t.Repo)) && !slices.Contains(n.names, name) {
			n.names = append(n.names, name)
		}
	}
	for slug := range t.Config.Repos {
		add(slug)
	}
	for _, a := range t.Reg.Aliases {
		add(a.Repo)
	}
	slices.Sort(n.names)
	for _, name := range n.names {
		if at, paths, err := runner.Files(ctx, filepath.Join(filepath.Dir(t.Root), name)); err == nil {
			n.holds[name], n.at[name] = places(paths), at
		}
	}
	return n
}

func places(files []string) map[string]bool {
	out := map[string]bool{}
	for _, f := range files {
		for ; f != "." && f != "/" && !out[f]; f = path.Dir(f) {
			out[f] = true
		}
	}
	return out
}

var upRe = regexp.MustCompile(`(?:^|[\s"'=(:,/])\.\./([A-Za-z][\w.-]*)`)

// declare writes down what a check cannot do without. That asks nothing new, so an old answer to
// the check stays its answer.
func (n neighbours) declare(b *tree.Brief, rep *Report) {
	moved := map[string]string{}
	for i := range b.Checks {
		c := &b.Checks[i]
		if c.Run == "" || c.Class == "human" || c.Class == "model" {
			continue
		}
		uses, was := needs.Of(c.Run, n.names), c.Hash()
		for _, r := range uses.Repos {
			if !slices.ContainsFunc(c.Repos, func(e string) bool { name, _, _ := fact.ParseRepo(e); return name == r }) {
				c.Repos = append(c.Repos, r)
			}
		}
		for _, x := range uses.Things {
			if !slices.Contains(c.Needs, x) {
				c.Needs = append(c.Needs, x)
			}
		}
		if some := func(in map[string]bool) bool {
			return slices.ContainsFunc(uses.Paths, func(p string) bool { return in[p] })
		}; len(c.Repos) == 0 && len(uses.Paths) > 0 && !some(n.here) {
			for _, name := range n.names {
				if some(n.holds[name]) {
					c.Repos, c.In = []string{name}, name
					break
				}
			}
		}
		if len(c.Repos) == 0 {
			for _, m := range upRe.FindAllStringSubmatch(c.Run, -1) {
				if !n.here[m[1]] {
					rep.Unknown[m[1]]++
				}
			}
		}
		if now := c.Hash(); now != was {
			moved[was] = now
			rep.Declared++
		}
	}
	if len(moved) == 0 {
		return
	}
	b.Events = slices.Clone(b.Events)
	for i, e := range b.Events {
		if e.Kind != fact.KRun || e.Run == nil {
			continue
		}
		run := *e.Run
		run.Checks = slices.Clone(run.Checks)
		for j := range run.Checks {
			if now := moved[run.Checks[j].Hash]; now != "" {
				run.Checks[j].Hash = now
			}
		}
		b.Events[i].Run = &run
	}
	b.State = fact.Reduce(b.Checks, b.Events)
}

// String says what the declarations rest on, so that a second conversion can be held against it.
func (n neighbours) String() string {
	var w strings.Builder
	for _, name := range n.names {
		if at := n.at[name]; at != "" {
			fmt.Fprintf(&w, "Read %s beside it, at %s.\n", name, at)
		} else {
			fmt.Fprintf(&w, "Could not look into %s: there is no clone of it beside this one, so no check was found to start there.\n", name)
		}
	}
	return w.String()
}
