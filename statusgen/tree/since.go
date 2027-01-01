package tree

import (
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
	before := g.upTo(landing)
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
	var backs []*Commit // newest first
	for _, c := range after {
		back, err := undoes(cat, c, landing, made, paths, t.takesBack(c, landing))
		if err != nil {
			return out, err
		} else if back {
			backs = append(backs, c)
		}
	}
	for _, c := range backs {
		brought := slices.ContainsFunc(backs, func(o *Commit) bool { return o != c && g.Landing[o] == c })
		if !brought && !t.undone(cat, g, c, landing, after, made, paths, nil) { // the commit that did it, not the merge that brought it
			out.Undone = c.Hash
			return out, nil
		}
	}
	left, err := changes(cat, landing.Parents[0], g.Head, paths)
	for _, p := range paths {
		if made[p].stands(left, p) {
			return out, err
		}
	}
	out.Undone = "the present state"
	return out, err
}

// undoes: the commit takes the landing back. Either it puts every compared path back as it was, or a message
// says so. A message counts only where the commit leaves none of the work in a path that it did not touch: to
// take a part back leaves the delivery standing. A page that is left is no work where the delivery has code.
func undoes(cat *catFile, c, landing *Commit, made map[string]around, paths []string, says bool) (bool, error) {
	all := slices.Concat(c.Files, c.Net)
	if len(c.Parents) == 0 {
		return says, nil
	} else if !says && slices.ContainsFunc(paths, func(p string) bool { return !slices.Contains(all, p) }) {
		return false, nil
	}
	change, err := changes(cat, c.Parents[0], c.Hash, paths)
	if err != nil || !slices.ContainsFunc(paths, func(p string) bool { return change[p] != around{made[p].is, made[p].was} }) {
		return err == nil, err
	} else if !says {
		return false, nil
	}
	code := slices.ContainsFunc(paths, func(p string) bool { return !isDoc(p) })
	left, err := changes(cat, landing.Parents[0], c.Hash, paths)
	return err == nil && !slices.ContainsFunc(paths, func(p string) bool {
		_, touched := change[p]
		return !touched && !(code && isDoc(p)) && made[p].stands(left, p)
	}), err
}

// upTo is the history of a commit, and the commit itself.
func (g *Git) upTo(c *Commit) map[*Commit]bool {
	in, queue := map[*Commit]bool{c: true}, []*Commit{c}
	for len(queue) > 0 {
		c, queue = queue[0], queue[1:]
		for _, h := range c.Parents {
			if p := g.ByHash[h]; p != nil && !in[p] {
				in[p] = true
				queue = append(queue, p)
			}
		}
	}
	return in
}

// undone: a commit on top of this revert says that it takes it back, or the merge that brought it, and its own
// changes put back what the revert took of the work. That commit counts unless it was taken back in turn, which
// is asked as for the landing. The order of the history decides, not the clock, and what cannot be told never
// clears a revert. seen are the commits that this already asks about.
func (t *Tree) undone(cat *catFile, g *Git, c, landing *Commit, after []*Commit, made map[string]around, paths []string, seen []*Commit) bool {
	says := func(r, c *Commit) bool {
		by := g.Landing[c]
		return t.takesBack(r, c) || by != nil && t.takesBack(r, by)
	}
	seen = append(slices.Clone(seen), c)
	return slices.ContainsFunc(after, func(r *Commit) bool {
		if slices.Contains(seen, r) || !says(r, c) || !restores(cat, r, c, made, paths) {
			return false
		} else if in := g.Landing[r]; in != nil && in != r && in != g.Landing[c] && !restores(cat, in, c, made, paths) {
			return false // the merge that brought it kept the work out
		}
		before := g.upTo(r)
		return before[c] && !slices.ContainsFunc(after, func(o *Commit) bool {
			if before[o] || !says(o, r) {
				return false
			}
			back, err := undoes(cat, o, landing, made, paths, true)
			return (back || err != nil) && (slices.Contains(seen, o) || !t.undone(cat, g, o, landing, after, made, paths, append(seen, r)))
		})
	})
}

// restores: the changes of r put back all of the work that the revert c took out of each compared file.
func restores(cat *catFile, r, c *Commit, made map[string]around, paths []string) bool {
	if len(r.Parents) == 0 || len(c.Parents) == 0 {
		return false
	}
	took, err1 := changes(cat, c.Parents[0], c.Hash, paths)
	gave, err2 := changes(cat, r.Parents[0], r.Hash, paths)
	if err1 != nil || err2 != nil || len(took) == 0 {
		return false
	}
	for p, was := range took {
		got, ok := gave[p]
		if !ok || got != (around{was.is, was.was}) && !made[p].again(was, got) {
			return false
		}
	}
	return true
}

// again: of every line that the landing brought into a file, or took out of it, gave puts back as many as took
// undid. Where the landing only moved lines, their number says nothing.
func (made around) again(took, gave around) bool {
	work, back, now := made.lines(), took.lines(), gave.lines()
	for l, n := range work {
		if sum := back[l] + now[l]; n > 0 && sum < 0 || n < 0 && sum > 0 {
			return false
		}
	}
	return len(work) > 0
}

// lines counts how many more of each line there are after a change than before; those with no change are left out.
func (a around) lines() map[string]int {
	n := map[string]int{}
	for _, l := range strings.Split(a.is, "\n") {
		n[l]++
	}
	for _, l := range strings.Split(a.was, "\n") {
		n[l]--
	}
	maps.DeleteFunc(n, func(_ string, n int) bool { return n == 0 })
	return n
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

// stands: what a landing did to a file is there, all or some of it. left is what differs from before it.
func (made around) stands(left map[string]around, file string) bool {
	now, changed := left[file]
	return changed && (now.is == made.is || now.is != "" && made.holds(now.is)) // a file that went holds nothing, unless that was the change
}

// holds: something of what a landing did to a file is still so in the text of today.
func (made around) holds(today string) bool {
	was, is, now := strings.Split(made.was, "\n"), strings.Split(made.is, "\n"), strings.Split(today, "\n")
	return slices.ContainsFunc(is, func(l string) bool { return !slices.Contains(was, l) && slices.Contains(now, l) }) || // a line that it brought
		slices.ContainsFunc(was, func(l string) bool { return !slices.Contains(is, l) && !slices.Contains(now, l) }) // or took out
}
