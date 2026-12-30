package convert

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"path"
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
	slugs map[string]string // of those the register does not list: a check names them in full
	here  map[string]bool
	holds map[string]map[string]bool // by name: its files and directories; none when there is no clone
	at    map[string]string
}

// besides takes extra as owner/name; everything else the register or the roster lists.
func besides(ctx context.Context, t *tree.Tree, extra []string) (neighbours, error) {
	n := neighbours{slugs: map[string]string{}, here: places(slices.Collect(maps.Keys(t.Paths))), holds: map[string]map[string]bool{}, at: map[string]string{}}
	full := map[string][]string{}
	add := func(slug string) {
		if name := path.Base(slug); slug != "" && name != "*" && !strings.EqualFold(name, path.Base(t.Repo)) {
			if !slices.Contains(n.names, name) {
				n.names = append(n.names, name)
			}
			full[name] = append(full[name], slug)
		}
	}
	for _, a := range t.Reg.Aliases {
		add(a.Repo)
	}
	for _, slug := range slices.Sorted(maps.Keys(t.Config.Repos)) {
		name := path.Base(slug)
		if !slices.Contains(n.names, name) && fact.RepoSlug(slug) != "" && !t.Hides(slug) {
			n.slugs[name] = slug
		} else if !t.Registered(slug) {
			delete(n.slugs, name) // two of one name, or one that may not be named
		}
		add(slug)
	}
	for _, slug := range extra {
		name := path.Base(slug)
		switch {
		case fact.RepoSlug(slug) == "" || !upRe.MatchString("../"+name) || strings.Contains(slug, "@"):
			return n, fmt.Errorf("%q is not owner/name of a repository", slug)
		case t.Registered(slug) || strings.EqualFold(n.slugs[name], slug):
			continue
		case slices.Contains(n.names, name):
			return n, fmt.Errorf("%s would stand in the same folder as %s, so a check could not tell them apart", slug, full[name][0])
		case t.Hides(slug):
			return n, fmt.Errorf("a brief here may not name every repository given as a neighbour: this one may be public, and that one is not known to be; state who may see both in %s of the roster", tree.ReposKey)
		}
		add(slug)
		n.slugs[name] = slug
	}
	slices.Sort(n.names)
	for _, name := range n.names {
		for _, slug := range full[name] {
			if dir := t.Clone(ctx, slug); dir != "" {
				if at, paths, err := runner.Files(ctx, dir); err == nil {
					n.holds[name], n.at[name] = places(paths), at
				}
			}
		}
	}
	return n, nil
}

// entry is how a check names the repository called name.
func (n neighbours) entry(name string) string { return cmp.Or(n.slugs[name], name) }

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

// postgres is the address of the one service that the briefs know under a common name.
const postgres = "ASSAY_TEST_POSTGRES_DSN"

// declare writes down what a check cannot do without. That asks nothing new, so an old answer to
// the check stays its answer.
func (n neighbours) declare(b *tree.Brief, rep *Report) {
	moved := map[string]string{}
	for i := range b.Checks {
		c := &b.Checks[i]
		if _, runs := c.Runs(); !runs {
			continue
		}
		uses, was := needs.Of(c.Run, n.names), c.Hash()
		for j, e := range c.Repos {
			if slug := n.slugs[e]; slug != "" {
				c.Repos = slices.Clone(c.Repos)
				c.Repos[j] = slug
			}
		}
		for _, m := range upRe.FindAllStringSubmatch(c.Run, -1) { // also where another language is quoted
			if slices.Contains(n.names, m[1]) {
				uses.Repos = append(uses.Repos, m[1])
			}
		}
		for _, r := range uses.Repos {
			if !slices.ContainsFunc(c.Repos, func(e string) bool { name, _, _ := fact.ParseRepo(e); return name == r }) {
				c.Repos = append(c.Repos, n.entry(r))
			}
		}
		if used := slices.Contains(uses.Vars, postgres); used && (c.Class == "host" || c.Class == "service") && slices.Contains([]string{"", "tree", "service:disposable-postgres"}, c.Env) {
			c.Env = "service:disposable-postgres:" + postgres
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
					c.Repos, c.In = []string{n.entry(name)}, name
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
		if e.Change != nil && moved[e.Change.New] != "" {
			ch := *e.Change
			ch.New = moved[ch.New]
			b.Events[i].Change = &ch
		}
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
