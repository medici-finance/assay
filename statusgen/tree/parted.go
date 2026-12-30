package tree

import (
	"container/heap"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
)

// parting tells at which one commit two others parted, and "" where that is not one, or where the history
// here does not hold it. Git has to be started anew for each such question.
func (g *Git) parting() func(one, other string) string {
	at := make(map[string]int, len(g.Commits))
	for i, c := range g.Commits {
		at[c.Hash] = i
	}
	up, whole := make([][]int, len(g.Commits)), true
	for i, c := range g.Commits {
		for _, h := range c.Parents {
			p, ok := at[h]
			whole = whole && ok
			up[i] = append(up[i], p)
		}
	}
	if !whole || g.Shallow || g.Err != nil {
		return func(string, string) string { return "" }
	}
	// Each commit stands higher than all before it, whatever the dates say.
	height := make([]int, len(up))
	for i := range up {
		for todo := []int{i}; len(todo) > 0; {
			c := todo[len(todo)-1]
			top, open := 0, false
			for _, p := range up[c] {
				if height[p] == 0 {
					todo, open = append(todo, p), true
				}
				top = max(top, height[p])
			}
			if !open {
				height[c], todo = top+1, todo[:len(todo)-1]
			}
		}
	}
	const here, there, below = 1, 2, 4
	return func(one, other string) string {
		a, ok := at[one]
		b, too := at[other]
		if !ok || !too {
			return ""
		}
		// From the top down, a commit is looked at after all that hold it. One that both sides hold is where
		// they parted, unless it lies below another such one.
		seen := map[int]int{}
		q := &byHeight{height: height}
		open := 0 // in the queue and not below
		mark := func(c, as int) {
			was, queued := seen[c]
			seen[c] = was | as
			if !queued {
				heap.Push(q, c)
			}
			if live := func(m int) bool { return m&below == 0 }; !queued && live(as) {
				open++
			} else if queued && live(was) && !live(was|as) {
				open--
			}
		}
		mark(a, here)
		mark(b, there)
		var parted []int
		for open > 0 {
			c := heap.Pop(q).(int)
			as := seen[c]
			if as&below == 0 {
				open--
				if as == here|there {
					parted = append(parted, c)
					as |= below
				}
			}
			for _, p := range up[c] {
				mark(p, as)
			}
		}
		if len(parted) != 1 {
			return ""
		}
		return g.Commits[parted[0]].Hash
	}
}

type byHeight struct {
	of     []int
	height []int
}

func (q *byHeight) Len() int           { return len(q.of) }
func (q *byHeight) Less(i, j int) bool { return q.height[q.of[i]] > q.height[q.of[j]] }
func (q *byHeight) Swap(i, j int)      { q.of[i], q.of[j] = q.of[j], q.of[i] }
func (q *byHeight) Push(x any)         { q.of = append(q.of, x.(int)) }
func (q *byHeight) Pop() any {
	last := q.of[len(q.of)-1]
	q.of = slices.Delete(q.of, len(q.of)-1, len(q.of))
	return last
}

// joint is what joining tells of a merge.
type joint struct {
	sides []string // see joining
	tree  string
	base  string // the one commit at which they parted, if it is known
}

// joining sees quickly of most merges that they wrote nothing, and gives their sides then. Nil means that all
// of it has to be looked at. It looks at each path of the merge and its sides and of where these parted: where
// only one side changed one, git takes what that side has, whichever version it is and whatever is set.
// Where both changed one, git makes the merge again, and tree is what has to come out. A folder that one side
// changed is read too: git may write one anew, and does so only in its own form.
func (t *Tree) joining() func(merge string) joint {
	parted := t.Git.parting()
	cat, bad := t.cat()
	var trees sync.Map // tree → its entries
	read := func(ids []string) ([][]treeEntry, error) {
		out, ask := make([][]treeEntry, len(ids)), []string(nil)
		for _, id := range ids {
			if _, ok := trees.Load(id); id != "" && !ok && !slices.Contains(ask, id) {
				ask = append(ask, id)
			}
		}
		got, err := cat.get(ask)
		if err != nil {
			return nil, err
		}
		for i, o := range got {
			in, err := treeEntries(o)
			if err != nil {
				return nil, err
			}
			trees.Store(ask[i], in)
		}
		for i, id := range ids {
			if in, ok := trees.Load(id); ok { // else there is no folder
				out[i] = in.([]treeEntry)
			}
		}
		return out, nil
	}
	return func(merge string) joint {
		c := t.Git.ByHash[merge]
		if bad != nil || c == nil || len(c.Parents) != 2 {
			return joint{}
		}
		base := parted(c.Parents[0], c.Parents[1])
		if base == "" {
			return joint{}
		}
		raw, err := cat.get([]string{base, c.Parents[0], c.Parents[1], merge})
		if err != nil {
			return joint{}
		}
		both, made := false, ""
		var level []string // the four trees of each place that is still to be seen: before, one side, the other, the merge
		for _, o := range raw {
			at, _, odd := header(string(o.data))
			if odd != nil || o.kind != "commit" {
				return joint{}
			}
			level, made = append(level, at), at
		}
		for len(level) > 0 {
			all, err := read(level)
			if err != nil {
				return joint{base: base}
			}
			level = nil
			for ; len(all) > 0; all = all[4:] {
				left := slices.Clone(all[:4])
				for {
					next, at := "", [4]treeEntry{}
					for _, in := range left {
						if len(in) > 0 && (next == "" || in[0].sorted() < next) {
							next = in[0].sorted()
						}
					}
					if next == "" {
						break
					}
					for i, in := range left {
						if len(in) > 0 && in[0].sorted() == next {
							at[i], left[i] = in[0], in[1:]
						}
					}
					was, one, other, is := at[0], at[1], at[2], at[3]
					switch {
					case was == one && one == other && other == is:
						continue
					case one == was && is == other, other == was && is == one:
						if is.isTree() {
							for _, e := range at {
								if !e.isTree() {
									e.id = ""
								}
								level = append(level, hex.EncodeToString([]byte(e.id)))
							}
						}
					case one == was || other == was:
						return joint{base: base}
					case one == other, was.isFile() && one.isFile() && other.isFile() && (is == treeEntry{} || is.isFile()):
						both = true
					case was.isTree() && one.isTree() && other.isTree() && is.isTree():
						for _, e := range at {
							level = append(level, hex.EncodeToString([]byte(e.id)))
						}
					default:
						return joint{base: base}
					}
				}
			}
		}
		if both {
			return joint{sides: c.Parents, base: base, tree: made}
		}
		return joint{sides: c.Parents}
	}
}

// treeEntry is what a tree has under one name; the id is not in hex.
type treeEntry struct{ mode, name, id string }

func (e treeEntry) isTree() bool { return e.mode == "40000" }
func (e treeEntry) isFile() bool { return e.mode == "100644" || e.mode == "100755" }

// sorted is what git sorts the entry by.
func (e treeEntry) sorted() string {
	if e.isTree() {
		return e.name + "/"
	}
	return e.name
}

// written: git writes such an entry. It reads others too, and what it makes of them is for itself to say.
func (e treeEntry) written() bool {
	if !slices.Contains([]string{"100644", "100755", "120000", "160000", "40000"}, e.mode) || strings.Contains(e.name, "/") ||
		strings.Trim(e.id, "\x00") == "" || slices.Contains(emptyTrees, hex.EncodeToString([]byte(e.id))) {
		return false
	}
	name := strings.ToLower(strings.Map(func(r rune) rune { // some file systems pass over other signs
		if r > 126 {
			return -1
		}
		return r
	}, e.name))
	rest, ok := strings.CutPrefix(name, ".git")
	return name != "" && name != "." && name != ".." && !strings.HasPrefix(name, "git~") && (!ok || rest != "" && !strings.ContainsAny(rest[:1], " .:\\"))
}

// emptyTrees are the ids of a folder with nothing in it, which git leaves out.
var emptyTrees = []string{"4b825dc642cb6eb9a060e54bf8d69288fbee4904", "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321"}

// treeEntries are those of a tree. It has to be one as git writes it.
func treeEntries(tree object) ([]treeEntry, error) {
	var out []treeEntry
	size := len(tree.hash) / 2
	for raw := string(tree.data); raw != ""; {
		mode, rest, ok := strings.Cut(raw, " ")
		name, rest, ok2 := strings.Cut(rest, "\x00")
		if tree.kind != "tree" || !ok || !ok2 || name == "" || len(rest) < size {
			return nil, errors.New("git cat-file: a tree does not read")
		}
		e := treeEntry{mode, name, rest[:size]}
		if len(out) > 0 && out[len(out)-1].sorted() >= e.sorted() {
			return nil, errors.New("git cat-file: a tree is not in order")
		} else if !e.written() {
			return nil, errors.New("git cat-file: a tree is not one that git writes")
		}
		for i := len(out) - 1; e.isTree() && i >= 0 && strings.HasPrefix(out[i].name, name); i-- { // between them stands only what begins so
			if out[i].name == name {
				return nil, errors.New("git cat-file: a tree has a file and a folder of one name")
			}
		}
		out, raw = append(out, e), rest[size:]
	}
	return out, nil
}
