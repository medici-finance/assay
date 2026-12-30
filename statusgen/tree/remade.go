package tree

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/statusgen/child"
)

// remakeLimit is how long one merge may take to make again. The usual one takes a few milliseconds.
const remakeLimit = 30 * time.Second

// Remade makes a merge again and gives its two parents when that comes to exactly the same files: then
// the merge itself wrote nothing. Any error says that nobody can tell, or that it did write something, and
// whoever asks treats both alike.
func (t *Tree) Remade(merge string) (parents []string, err error) {
	if t.remade == nil {
		return nil, errNotRead
	}
	sides, _, err := t.remade(merge)
	return sides, err
}

var errNotRead = errors.New("the repository was not read")

// Work is a commit as work of its author. Of a merge its files are those that it wrote itself, and it may be
// that nobody could read them. So its files are asked for here, and those of the Commit itself, which has
// none for a merge, are out of reach by their usual name.
type Work struct {
	*Commit
	files  []string
	code   bool
	unread bool
}

// Files are those that it changes. whole: that is all of them.
func (w Work) Files() (paths []string, whole bool) { return w.files, !w.unread }

// Touches tells whether it changes such a file. One whose files could not be read touches every path.
func (w Work) Touches(such func(path string) bool) bool {
	return w.unread || slices.ContainsFunc(w.files, such)
}

// Code tells whether it changes code.
func (w Work) Code() bool { return w.code || w.Touches(isCode) }

// IsWork tells whether it changes more than what the board says about briefs, or may do so.
func (w Work) IsWork() bool { return w.unread || w.HoldsWork() }

// HoldsWork tells whether that is seen of it.
func (w Work) HoldsWork() bool { return w.code || slices.ContainsFunc(w.files, IsWork) }

// AsWork is a commit with the files that the history has of it.
func (c *Commit) AsWork() Work { return Work{Commit: c, files: c.Files, code: c.Code} }

// Together is a landing as one work, with every file that it or a commit it brought in changed: that is what it
// did to the default branch, whoever of them wrote it. whole: with are all that it brought in. Whose work
// it was, Works tells of the single commits.
func Together(in *Commit, with []*Commit, whole bool) Work {
	w := in.AsWork()
	w.files = slices.Concat(in.Files, in.Net)
	for _, c := range with {
		if c != in {
			w.files, w.code = append(w.files, c.Files...), w.code || c.Code
		}
	}
	w.unread = !whole || len(in.Parents) > 1 && in.Net == nil
	return w
}

// Coming are the commits of the change against Base as work, newest first.
func (t *Tree) Coming() []Work {
	if t.Git == nil {
		return nil
	}
	landed := t.Landed().ByHash
	return t.Works(slices.DeleteFunc(slices.Clone(t.Git.Commits), func(c *Commit) bool { return landed[c.Hash] != nil }))
}

// Works are these commits as work of their authors. A merge that wrote nothing is left out. Any other one
// comes with the files that are its own: those that differ from what git makes of its sides, those on which
// the sides are in conflict, and when git makes nothing of them, or only by a guess, those that differ from
// any side.
func (t *Tree) Works(cs []*Commit) []Work {
	t.Share()
	out := make([]Work, len(cs))
	each(len(cs), func(i int) {
		c := cs[i]
		if len(c.Parents) < 2 {
			out[i] = c.AsWork()
			return
		}
		out[i] = t.works.get(c, func() Work {
			var own []string
			if t.remade != nil {
				sides, files, err := t.remade(c.Hash)
				if err == nil && len(sides) == 2 && t.Git.ByHash[sides[0]] != nil && t.Git.ByHash[sides[1]] != nil {
					return Work{}
				}
				own = files
			}
			return Work{Commit: c, files: own, unread: own == nil}
		})
	})
	return slices.DeleteFunc(out, func(w Work) bool { return w.Commit == nil })
}

// Remake asks Remade about several merges at the same time, which is quicker than one after the other. The
// answers are kept for whoever asks later.
func (t *Tree) Remake(merges []string) {
	each(len(merges), func(i int) { _, _ = t.Remade(merges[i]) })
}

// RemadeBy replaces how a merge is made again. Beside an error f gives the files that are the merge's own,
// or nil when they could not be read.
func (t *Tree) RemadeBy(f func(merge string) (sides, own []string, err error)) {
	t.remade = f // without one nothing was read
}

// remake answers for each merge once.
func (t *Tree) remake(ctx context.Context) func(merge string) (sides, own []string, err error) {
	type answer struct {
		sides, own []string
		err        error
	}
	var known memo[string, answer]
	objects := sync.OnceValues(func() (store, error) { return objectsIn(ctx, t.Root) })
	joining := sync.OnceValue(t.joining)
	return func(merge string) ([]string, []string, error) {
		got := known.get(merge, func() (a answer) {
			if t.Git == nil || t.Git.Shallow {
				a.err = errors.New("the history is cut off, so where the two sides parted is not known")
				return a
			}
			j := joining()(merge)
			if j.sides != nil && j.tree == "" {
				return answer{sides: j.sides}
			}
			a.err = child.Within(ctx, remakeLimit, "making a merge again", func(ctx context.Context) error {
				from, err := objects()
				if err != nil {
					return err
				}
				return apart(from, func(at string) (err error) {
					if j.sides != nil {
						if told, err := mergeTree(ctx, at, j.base, j.sides); err == nil && told[0] == j.tree {
							a.sides = j.sides
							return nil
						}
					}
					a.sides, a.own, err = remade(ctx, at, from.prefix, merge, j.base, j.scattered)
					return err
				})
			})
			return a
		})
		return got.sides, got.own, got.err
	}
}

// store is where a repository keeps its objects, and which of its folders the tree is.
type store struct{ objects, prefix string }

func objectsIn(ctx context.Context, root string) (s store, err error) {
	out, err := git(ctx, root, "rev-parse", "--show-prefix", "--git-path", "objects")
	if err != nil {
		return s, err
	}
	l := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
	if len(l) != 2 {
		return s, errors.New("git cannot be told of a path with a line break")
	}
	if s = (store{l[1], l[0]}); !filepath.IsAbs(s.objects) {
		s.objects = filepath.Join(root, s.objects)
	}
	if s.objects, err = filepath.Abs(s.objects); err == nil && strings.ContainsAny(s.objects, "\r\n") {
		err = errors.New("git cannot be told of a path with a line break")
	}
	return s, err
}

// apart gives use an empty repository that finds the objects in a folder of another. What is set there, in
// its attributes or for this user does not reach it, it asks no forge for what is missing, and what git
// writes goes away with it.
func apart(from store, use func(at string) error) error {
	at, err := os.MkdirTemp("", "statusgen-merge-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(at) }()
	for _, dir := range []string{"objects/info", "refs"} {
		if err := os.MkdirAll(filepath.Join(at, dir), 0o700); err != nil {
			return err
		}
	}
	for name, text := range map[string]string{"HEAD": "ref: refs/heads/none\n", "objects/info/alternates": filepath.ToSlash(from.objects) + "\n"} {
		if err := os.WriteFile(filepath.Join(at, name), []byte(text), 0o600); err != nil {
			return err
		}
	}
	return use(at)
}

// plainGit is git in the folder that apart made, with nothing but these settings. Renames are not looked
// for: how they are found differs between versions, and what depends on them does not count.
func plainGit(ctx context.Context, at string, from io.Reader, args ...string) (string, error) {
	c := GitCmd(ctx, at, append([]string{"-c", "core.attributesFile=" + os.DevNull, "-c", "core.commitGraph=false", "-c", "merge.renames=false", "-c", "merge.directoryRenames=false"}, args...)...)
	c.Env = append(slices.DeleteFunc(c.Env, func(kv string) bool {
		return strings.HasPrefix(kv, "GIT_CONFIG") || strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "XDG_CONFIG_HOME=")
	}), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_ATTR_NOSYSTEM=1", "GIT_NO_LAZY_FETCH=1", "HOME="+at, "XDG_CONFIG_HOME="+at)
	c.Stdin, c.WaitDelay = from, time.Second
	out, err := c.Output()
	if err != nil {
		err = fmt.Errorf("git: %w", err)
	}
	return string(out), err
}

// diffTrees runs git diff-tree for each line of ask: a commit or a tree, and what to compare it with.
func diffTrees(ctx context.Context, at, ask string, args ...string) (string, error) {
	return plainGit(ctx, at, strings.NewReader(ask), append([]string{"diff-tree", "--stdin", "--always", "-r", "--raw", "--no-abbrev", "--no-renames", "--no-ext-diff", "--ignore-submodules=none"}, args...)...)
}

// header reads the raw text of a commit as git does: the tree in the first line, then the parents, and
// nothing that comes later is either. With an error the lines after them are not those that git writes.
func header(raw string) (tree string, parents []string, err error) {
	head, _, _ := strings.Cut(raw, "\n\n")
	lines := strings.Split(head, "\n")
	capital := false
	id := func(s string) string { // git reads one in capitals too, and never writes it
		small := strings.ToLower(s)
		capital = capital || small != s
		return small
	}
	tree, ok := strings.CutPrefix(lines[0], "tree ")
	if !ok {
		return "", nil, errors.New("the commit does not begin with its tree")
	}
	tree = id(tree)
	for lines = lines[1:]; len(lines) > 0; lines = lines[1:] {
		p, ok := strings.CutPrefix(lines[0], "parent ")
		if !ok {
			break
		}
		parents = append(parents, id(p))
	}
	for i, l := range lines {
		name, _, _ := strings.Cut(l, " ")
		if want := []string{"author", "committer"}; i < 2 && name != want[i] || i > 1 && slices.Contains([]string{"tree", "parent", "author", "committer"}, name) {
			return tree, parents, errors.New("the lines of the commit are not in the order in which git writes them")
		}
	}
	if len(lines) < 2 || capital || strings.Contains(raw, "\x00") {
		return tree, parents, errors.New("the commit is not one that git writes")
	}
	return tree, parents, nil
}

var (
	errWrote     = errors.New("the merge holds something that git does not make of its two sides")
	errScattered = errors.New("the two sides did not part at one commit")
)

// remade gives the sides of a merge that wrote nothing. For any other one it says why it is none, and which of
// the files below prefix are its own. Of where the sides parted, base and scattered are what is known already.
func remade(ctx context.Context, at, prefix, merge, base string, scattered bool) (sides, own []string, err error) {
	if !fullHash(merge) {
		return nil, nil, fmt.Errorf("%.80q is not a full commit id", merge)
	}
	raw, err := plainGit(ctx, at, nil, "cat-file", "commit", merge)
	if err != nil {
		return nil, nil, err
	}
	made, parents, odd := header(raw)
	if !fullHash(made) || len(parents) == 0 || slices.ContainsFunc(parents, func(p string) bool { return !fullHash(p) }) {
		return nil, nil, cmp.Or(odd, errors.New("it is not a merge"))
	}
	again, told := "", []string(nil)
	if len(parents) == 2 {
		if told, err = mergeTree(ctx, at, base, parents); fullHash(told[0]) {
			again = told[0]
		}
	} else {
		err = errors.New("it is not a merge of two sides")
	}
	if err == nil && again != made {
		err = errWrote
	} else if err == nil && scattered {
		again, err = "", errScattered
	} else if err == nil {
		if err = plain(ctx, at, merge, base, parents); err != nil {
			again = "" // git made it by more than what each side did to each path
		}
	}
	if err = cmp.Or(odd, err); err == nil {
		return parents, nil, nil
	}
	own, unread := ownFiles(ctx, at, prefix, merge, made, again, parents)
	if unread != nil {
		return nil, nil, err
	}
	for _, l := range told[min(1, len(told)):] { // on which the sides are in conflict: <mode> <blob> <stage> TAB <path>
		if _, f, ok := strings.Cut(l, "\t"); ok && strings.HasPrefix(f, prefix) {
			own = append(own, f[len(prefix):])
		}
	}
	slices.Sort(own)
	return nil, slices.Compact(own), err
}

// mergeTree makes a merge of two sides. It gives the tree and behind it, with an error, on what they are in conflict.
// Git finds the base itself where it is not known, and up to 2.39 it cannot be told.
func mergeTree(ctx context.Context, at, base string, sides []string) (told []string, err error) {
	for _, from := range slices.Compact([]string{base, ""}) {
		how := []string{"merge-tree", "--write-tree", "--no-messages", "-z"}
		if from != "" {
			how = append(how, "--merge-base="+from)
		}
		var out string
		out, err = plainGit(ctx, at, nil, append(how, sides...)...)
		if told = strings.Split(out, "\x00"); fullHash(told[0]) {
			break
		}
	}
	return told, err
}

// plain tells whether a merge that git makes again rests on nothing but what each side did to each path
// since they parted.
func plain(ctx context.Context, at, merge, base string, parents []string) error {
	if base == "" {
		bases, err := plainGit(ctx, at, nil, "merge-base", "--all", parents[0], parents[1])
		if err != nil {
			return err
		}
		if base = strings.TrimSpace(bases); !fullHash(base) {
			return errScattered
		}
	}
	told, err := diffTrees(ctx, at, parents[0]+" "+base+"\n"+parents[1]+" "+base+"\n"+merge+" "+base+"\n")
	if err != nil {
		return err
	}
	sides, err := changesOf(told, parents[0], parents[1], merge)
	if err == nil && !byPath(sides[0], sides[1], sides[2]) {
		err = errWrote
	}
	return err
}

// ownFiles are those in which made differs from what git makes of the sides, or without that, from any side.
func ownFiles(ctx context.Context, at, prefix, merge, made, again string, parents []string) ([]string, error) {
	ask, left := again+" "+made+"\n", 1
	if again == "" {
		ask, left = "", len(parents)
		for _, p := range parents {
			ask += merge + " " + p + "\n"
		}
	}
	told, err := diffTrees(ctx, at, ask, "--relative="+prefix, "-z")
	own := []string{}
	for told != "" {
		var l string
		if l, told, _ = strings.Cut(told, "\x00"); !strings.HasPrefix(l, ":") {
			left--
			if _, l, _ = strings.Cut(l, "\n"); l == "" { // git ends the line of two trees so, and that of a commit not
				continue
			}
		}
		l, told, _ = strings.Cut(told, "\x00") // behind each change its path
		own = append(own, l)
	}
	if err == nil && left != 0 {
		err = errors.New("git diff-tree did not tell of each side") // it passes over what it does not have
	}
	return own, err
}

func fullHash(h string) bool {
	return (len(h) == 40 || len(h) == 64) && strings.Trim(h, "0123456789abcdef") == ""
}

// filed is what one path was and is, as git's modes and ids say it.
type filed struct{ oldMode, mode, blob string }

// changesOf reads what git diff-tree told of these commits, in this order.
func changesOf(told string, of ...string) ([]map[string]filed, error) {
	var out []map[string]filed
	for l := range strings.Lines(told) {
		l = strings.TrimSuffix(l, "\n")
		change, name, ok := strings.Cut(l, "\t")
		if !strings.HasPrefix(l, ":") {
			if len(out) == len(of) || l != of[len(out)] {
				return nil, fmt.Errorf("git diff-tree: %.60q is not the commit that comes next", l)
			}
			out = append(out, map[string]filed{})
			continue
		}
		f := strings.Fields(change)
		if !ok || len(f) != 5 || len(out) == 0 {
			return nil, fmt.Errorf("git diff-tree: %.60q does not read", l)
		}
		out[len(out)-1][name] = filed{strings.TrimPrefix(f[0], ":"), f[1], f[3]}
	}
	if len(out) != len(of) {
		return nil, fmt.Errorf("git diff-tree: it told of %d commits and was asked for %d", len(out), len(of))
	}
	return out, nil
}

// byPath tells whether a merge is its two sides put together path by path. A file that both changed has to
// be there on both sides and before; that its text is right was seen before. So nothing in it rests on a
// guess of git that a file has moved.
func byPath(one, other, merge map[string]filed) bool {
	same := func(a, b filed) bool { return a.mode == b.mode && a.blob == b.blob }
	file := func(mode string) bool { return mode == "100644" || mode == "100755" }
	for p := range merge {
		_, ok := one[p]
		if _, too := other[p]; !ok && !too {
			return false
		}
	}
	for _, side := range []map[string]filed{one, other} {
		for p := range side {
			a, inOne := one[p]
			b, inOther := other[p]
			m, inMerge := merge[p]
			switch {
			case !inOther:
				if !inMerge || !same(m, a) {
					return false
				}
			case !inOne:
				if !inMerge || !same(m, b) {
					return false
				}
			case same(a, b):
				if !inMerge || !same(m, a) {
					return false
				}
			case !file(a.oldMode) || !file(a.mode) || !file(b.mode) || inMerge && !file(m.mode):
				return false
			}
		}
	}
	return true
}

// Lacks tells which of these commits are not in the repository, without asking a forge for them.
func (t *Tree) Lacks(ctx context.Context, commits []string) (out []string, err error) {
	commits = slices.DeleteFunc(slices.Clone(commits), func(h string) bool { return !fullHash(h) })
	if len(commits) == 0 {
		return nil, nil
	}
	from, err := objectsIn(ctx, t.Root)
	if err != nil {
		return nil, err
	}
	err = apart(from, func(at string) error {
		told, err := plainGit(ctx, at, strings.NewReader(strings.Join(commits, "\n")+"\n"), "cat-file", "--batch-check")
		for l := range strings.Lines(told) {
			if h, ok := strings.CutSuffix(strings.TrimSpace(l), " missing"); ok {
				out = append(out, h)
			}
		}
		return err
	})
	return out, err
}
