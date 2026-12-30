package tree

import (
	"cmp"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Since is what became of a delivery on the default branch after it landed.
type Since struct {
	Undone   string // the commit that took it back, or "the present state" where none of it is left; empty: it stands
	Revision int    // of the brief when it landed; 0 when the page was not there yet
}

// SinceLanding reads that. An error means that nobody can tell.
func (t *Tree) SinceLanding(b *Brief, landing *Commit) (Since, error) {
	if t.since == nil {
		return Since{}, errors.New("the history since the landing was not read")
	}
	return t.since(b, landing)
}

// SinceBy replaces how SinceLanding reads.
func (t *Tree) SinceBy(f func(*Brief, *Commit) (Since, error)) { t.since = f }

// around is the text of one file before and after a change; empty where the file was not there, and with a
// line break in front where it was, so that an empty file is something else.
type around struct{ was, is string }

// changes reads those of some files between two commits, without the files that are the same in both.
func changes(cat *catFile, from, to string, files []string) (map[string]around, error) {
	was, err1 := cat.at(from)(files)
	is, err2 := cat.at(to)(files)
	if err := errors.Join(err1, err2); err != nil {
		return nil, err
	}
	text := func(raw []byte) string {
		if raw == nil {
			return ""
		}
		return "\n" + string(raw)
	}
	out := map[string]around{}
	for i, f := range files {
		if c := (around{text(was[i]), text(is[i])}); c.was != c.is {
			out[f] = c
		}
	}
	return out, nil
}

// telling are the paths of a delivery that say whether it is still there: its work. A revert keeps the
// board's own pages, and a release takes the changelog fragments away. So those speak only where there is
// nothing else, the page of the brief after the other pages and the fragments last.
func telling(paths []string, page string) []string {
	var ranks [4][]string
	for _, p := range paths {
		name, fragment := strings.CutPrefix(p, "changelog/")
		switch {
		case fragment && !strings.Contains(name, "/") && strings.HasSuffix(name, ".md") && name != "README.md":
			ranks[3] = append(ranks[3], p)
		case p == page:
			ranks[2] = append(ranks[2], p)
		case strings.HasPrefix(p, streamsDir+"/"):
			ranks[1] = append(ranks[1], p)
		default:
			ranks[0] = append(ranks[0], p)
		}
	}
	for _, r := range ranks {
		if len(r) > 0 {
			return r
		}
	}
	return nil
}

var (
	revertedRe = regexp.MustCompile(`(?m)^This reverts commit ([0-9a-f]{7,64})\b`)
	revertsRe  = regexp.MustCompile(`(?m)^Reverts (?:([\w.-]+/[\w.-]+))?#(\d+)\b`)
)

// sinceLanding reads only when somebody asks.
func (t *Tree) sinceLanding() func(*Brief, *Commit) (Since, error) {
	type answer struct {
		Since
		err error
	}
	var known memo[string, answer]
	return func(b *Brief, landing *Commit) (Since, error) {
		g := t.Landed()
		if g == nil || g.Err != nil || g.Shallow || len(landing.Parents) == 0 {
			return Since{}, errors.New("the history does not reach back to before the landing")
		}
		a := known.get(landing.Hash+b.Path, func() (a answer) {
			meta, err1 := t.fieldsAt(b, landing.Hash)
			page, err2 := t.PageAt(b, landing)
			cat, err3 := t.cat()
			if a.err = errors.Join(err1, err2, err3); a.err != nil {
				return a
			}
			if a.Since, a.err = t.readSince(cat, g, landing, page); a.err == nil && page != "" {
				a.Revision = versionOf(meta)
			}
			return a
		})
		return a.Since, a.err
	}
}

func (t *Tree) readSince(cat *catFile, g *Git, landing *Commit, page string) (out Since, err error) {
	before, queue := map[*Commit]bool{landing: true}, []*Commit{landing}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, h := range c.Parents {
			if p := g.ByHash[h]; p != nil && !before[p] {
				before[p] = true
				queue = append(queue, p)
			}
		}
	}
	files, _ := t.Brings(landing).Files()
	var after []*Commit
	for _, c := range g.Commits {
		if !before[c] {
			after = append(after, c)
		}
	}
	slices.Sort(files)
	made, err := changes(cat, landing.Parents[0], landing.Hash, slices.Compact(files))
	if err != nil {
		return out, err
	}
	paths := telling(slices.Sorted(maps.Keys(made)), page)
	if len(paths) == 0 {
		return out, errors.New("the landing changes no file here")
	}
	slices.SortStableFunc(after, func(a, b *Commit) int { return cmp.Compare(len(a.Parents)/2, len(b.Parents)/2) }) // the commit that did it before the merge that brought it
	for _, c := range after {
		back, all := t.takesBack(c, landing), slices.Concat(c.Files, c.Net)
		if !back && len(c.Parents) > 0 && !slices.ContainsFunc(paths, func(p string) bool { return !slices.Contains(all, p) }) {
			change, err := changes(cat, c.Parents[0], c.Hash, paths)
			if err != nil {
				return out, err
			}
			back = !slices.ContainsFunc(paths, func(p string) bool { return change[p] != around{made[p].is, made[p].was} })
		}
		if back {
			out.Undone = c.Hash
			return out, nil
		}
	}
	left, err := changes(cat, landing.Parents[0], g.Head, paths)
	for _, p := range paths {
		now, changed := left[p]
		if changed && (now.is == made[p].is || now.is != "" && made[p].holds(now.is)) { // a file that went holds nothing, unless that was the change
			return out, err
		}
	}
	out.Undone = "the present state"
	return out, err
}

// takesBack: git's own message names the landing or its pull request.
func (t *Tree) takesBack(c, landing *Commit) bool {
	return slices.ContainsFunc(c.reverts, func(r reverted) bool {
		return r.hash != "" && strings.HasPrefix(landing.Hash, r.hash) ||
			r.pr != 0 && r.pr == landing.PR && (r.repo == "" || strings.EqualFold(r.repo, t.Repo))
	})
}

// reverted is what a commit says that it takes back: another one, or a pull request.
type reverted struct {
	hash, repo string
	pr         int
}

func (c *Commit) takes(message []byte) {
	for _, m := range revertedRe.FindAllSubmatch(message, -1) {
		c.reverts = append(c.reverts, reverted{hash: string(m[1])})
	}
	for _, m := range revertsRe.FindAllSubmatch(message, -1) {
		n, _ := strconv.Atoi(string(m[2]))
		c.reverts = append(c.reverts, reverted{repo: string(m[1]), pr: n})
	}
}

// holds: something of what a landing did to a file is still so in the text of today.
func (made around) holds(today string) bool {
	was, is, now := strings.Split(made.was, "\n"), strings.Split(made.is, "\n"), strings.Split(today, "\n")
	return slices.ContainsFunc(is, func(l string) bool { return !slices.Contains(was, l) && slices.Contains(now, l) }) || // a line that it brought
		slices.ContainsFunc(was, func(l string) bool { return !slices.Contains(is, l) && !slices.Contains(now, l) }) // or took out
}
