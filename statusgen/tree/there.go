package tree

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Landing is a change that landed in another repository, as the clone beside this one tells it.
type Landing struct {
	Cite
	Hash, Subject string
	Pull          string // see Commit
	At            time.Time
	Authors       []fact.Actor
	Briefs        []fact.ID // briefs of this repository that it names itself
	Work          bool      // it holds more than board, briefs and records
	Files         []string  // what it changes, where that was read
}

// Name is how a person finds the change.
func (l *Landing) Name() string {
	if l.PR != 0 {
		return l.Repo + "#" + strconv.Itoa(l.PR)
	}
	return l.Repo + "@" + l.Hash[:min(len(l.Hash), 9)]
}

// elsewhere are the pull requests of other repositories that unfinished work here speaks of.
func (t *Tree) elsewhere() map[string][]int {
	want := slices.Clone(t.Cites)
	for _, side := range []*Tree{t, t.Base} {
		if side == nil {
			continue
		}
		for _, b := range side.ByID {
			if b.State.Status.Rank() >= fact.Done.Rank() {
				continue
			}
			for _, d := range b.Delivers {
				want = append(want, side.cites(d.In)...)
			}
			for _, e := range b.Events {
				if e.Delivery != nil {
					want = append(want, Cite{e.Delivery.Repo, e.Delivery.PR})
				}
			}
		}
	}
	byRepo := map[string][]int{}
	for _, c := range want {
		if c.Repo != "" && !strings.EqualFold(c.Repo, t.Repo) && c.PR > 0 && !slices.Contains(byRepo[c.Repo], c.PR) {
			byRepo[c.Repo] = append(byRepo[c.Repo], c.PR)
		}
	}
	return byRepo
}

// landedThere looks up the pull requests of other repositories that unfinished briefs and the change under
// judgement name. One that is not found stays absent, and a rule that needs it cannot check.
func (l *loader) landedThere(ctx context.Context) {
	t := l.t
	byRepo := t.elsewhere()
	for repo, prs := range byRepo {
		n := t.nearby(repo)
		if n.main == "" {
			continue
		}
		if n.log.Err != nil {
			l.gap("", fmt.Errorf("history of %s: %w", n.dir, n.log.Err), false)
			continue
		}
		if t.Mains == nil {
			t.Mains = map[string][]string{}
		}
		key := strings.ToLower(repo)
		named := func(c *Commit) bool { return slices.Contains(prs, c.PR) }
		change, wrote := n.changes(ctx, slices.DeleteFunc(slices.Clone(n.log.Commits), func(c *Commit) bool { return !named(c) })), n.wrote(ctx)
		for _, c := range n.log.Commits {
			t.Mains[key] = append(t.Mains[key], c.Hash)
			if named(c) {
				g := change(c)
				t.Config.names(g.Commits)
				if g.Err != nil {
					l.gap("", fmt.Errorf("#%d of %s: %w", c.PR, n.dir, g.Err), false)
				}
				if g.Err != nil || len(g.Commits) == 0 {
					continue
				}
				t.There = append(t.There, t.landing(g, Cite{repo, c.PR}, wrote(c)))
			}
		}
	}
	slices.SortFunc(t.There, func(a, b Landing) int { return strings.Compare(a.Hash, b.Hash) })
	if t.Base != nil {
		t.Base.There, t.Base.Mains = t.There, t.Mains
	}
}

// neighbour is the clone of another repository and what the changes on its main say of themselves.
// Which files they touch is left out: git takes far longer over that than over all the rest.
type neighbour struct {
	dir, main string // main is "" when there is no such clone, or it has none
	log       *Git
	at        Beside
}

// Beside is where a clone of another repository stood when a tree was read. The rest of what it says
// follows from its main: a commit does not change.
type Beside struct {
	Repo       string `json:"repo"`
	Registered bool   `json:"registered,omitempty"`
	Dir        string `json:"dir,omitempty"`
	Main       string `json:"main,omitempty"`
	Shallow    bool   `json:"shallow,omitempty"`
}

// Again is where the same clone stands now, for the tree at root under the roster c.
func (b Beside) Again(ctx context.Context, root string, c *Config) Beside {
	return besideOf(ctx, root, c, b.Repo, b.Registered)
}

func besideOf(ctx context.Context, root string, c *Config, repo string, registered bool) Beside {
	b := Beside{Repo: repo, Registered: registered, Dir: cloneOf(ctx, root, c, repo, registered)}
	b.Main = mainOf(ctx, b.Dir)
	b.Shallow = b.Dir != "" && isShallow(b.Dir)
	return b
}

// neighbours reads each of them once, whoever asks. seen are those that somebody asked for.
func (t *Tree) neighbours(ctx context.Context) (of func(repo string) *neighbour, seen func() []Beside) {
	var known sync.Map
	of = func(repo string) *neighbour {
		read, _ := known.LoadOrStore(strings.ToLower(repo), sync.OnceValue(func() *neighbour {
			n := &neighbour{at: besideOf(ctx, t.Root, t.Config, repo, t.Registered(repo))}
			if n.dir, n.main = n.at.Dir, n.at.Main; n.main != "" {
				n.log = scanLog(ctx, n.dir, nil, "--first-parent", n.main)
			}
			return n
		}))
		return read.(func() *neighbour)()
	}
	return of, func() (out []Beside) {
		known.Range(func(_, read any) bool {
			out = append(out, read.(func() *neighbour)().at)
			return true
		})
		slices.SortFunc(out, func(a, b Beside) int { return strings.Compare(a.Repo, b.Repo) })
		return out
	}
}

// Beheld are the clones of other repositories that this tree was judged with, those that are not there too.
func (t *Tree) Beheld() []Beside {
	if t.beheld == nil {
		return nil
	}
	return t.beheld()
}

// changes tells what each of these commits brought to main, with the files. Of those with one parent
// that is the commit itself, and git reads them all in one go.
func (n *neighbour) changes(ctx context.Context, of []*Commit) func(*Commit) *Git {
	args := append([]string{"--no-walk=unsorted"}, rawFiles...)
	single := slices.DeleteFunc(slices.Clone(of), func(c *Commit) bool { return len(c.Parents) != 1 })
	for _, c := range single {
		args = append(args, c.Hash)
	}
	read := &Git{}
	if len(single) > 0 {
		read = scanLog(ctx, n.dir, nil, args...)
	}
	return func(c *Commit) *Git {
		if got := read.ByHash[c.Hash]; got != nil && read.Err == nil {
			return &Git{Commits: []*Commit{got}}
		}
		rev := c.Hash
		if len(c.Parents) > 0 {
			rev = c.Parents[0] + ".." + rev
		}
		g := scanLog(ctx, n.dir, nil, append(slices.Clone(rawFiles), "--diff-merges=first-parent", rev)...)
		if g.Err == nil && len(g.Commits) > 0 && len(c.Parents) > 1 && g.Commits[0].Net == nil {
			g.Commits[0].Net = []string{} // it was read, and there is none
		}
		return g
	}
}

// wrote tells of a commit whether it is a merge that holds something of its own, or may do so.
func (n *neighbour) wrote(ctx context.Context) func(*Commit) bool {
	remade := (&Tree{Root: n.dir, Git: &Git{Shallow: n.log.Shallow}}).remake(ctx)
	return func(c *Commit) bool {
		if len(c.Parents) < 2 {
			return false
		}
		_, _, err := remade(c.Hash)
		return err != nil
	}
}

// Clone is the folder with the clone of another repository: where DESK_ROOTS puts it, or next to
// this one and under its name. It is "" when there is none, or when its origin does not say that it
// is that repository.
func (t *Tree) Clone(ctx context.Context, repo string) string {
	return cloneOf(ctx, t.Root, t.Config, repo, t.Registered(repo))
}

func cloneOf(ctx context.Context, root string, c *Config, repo string, registered bool) string {
	dir := cmp.Or(deskRoot(repo), filepath.Join(filepath.Dir(root), path.Base(repo)))
	if up, err := git(ctx, dir, "rev-parse", "--show-prefix"); err != nil || strings.TrimSpace(string(up)) != "" {
		return "" // git would search upwards and answer for a repository around it
	}
	origin, err := originAddress(ctx, dir)
	if err != nil && !absent(err) {
		return ""
	}
	if of := c.repoOf(origin); !strings.EqualFold(of, repo) && (of != "" || !registered) {
		return ""
	}
	return dir
}

// deskRoot reads the operator's own map, owner/name=folder,owner/name=folder.
func deskRoot(repo string) string {
	for entry := range strings.SplitSeq(os.Getenv("DESK_ROOTS"), ",") {
		if name, dir, _ := strings.Cut(entry, "="); strings.EqualFold(strings.TrimSpace(name), repo) {
			return strings.TrimSpace(dir)
		}
	}
	return ""
}

// Registered reports a repository that the register of this one lists by name.
func (t *Tree) Registered(repo string) bool {
	for _, a := range t.Reg.Aliases {
		if repo != "" && strings.EqualFold(a.Repo, repo) {
			return true
		}
	}
	return false
}

// Hides reports whether nothing here may name repo, since a reader of this repository may not know
// of it. What nobody stated is taken for the worse: this one is public, and that one is not.
func (t *Tree) Hides(repo string) bool {
	own := t.visibility(t.Repo)
	return own != "private" && own != "internal" && t.visibility(repo) != "public"
}

// keeps reports whether the answer may not tell how things stand in repo. Nobody else reads one that stays
// on this computer.
func (t *Tree) keeps(repo string) bool { return !t.Here && t.Hides(repo) }

func (t *Tree) visibility(repo string) string {
	if t.Config == nil {
		return ""
	}
	for slug, v := range t.Config.Repos {
		if strings.EqualFold(slug, repo) {
			return v
		}
	}
	return ""
}

func mainOf(ctx context.Context, dir string) string {
	if dir == "" {
		return ""
	}
	for _, ref := range []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"} {
		at, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err == nil {
			return strings.TrimSpace(string(at))
		} else if !absent(err) {
			return "" // the next one may be another branch than the main one
		}
	}
	return ""
}

// landing is one change on main there. Who pressed the button of a merge wrote none of it, unless the merge
// holds something of its own, or may do so. They come last then: whoever worked on the branch did in any case.
func (t *Tree) landing(g *Git, c Cite, wrote bool) Landing {
	m := g.Commits[0]
	x := Landing{Cite: c, Hash: m.Hash, Subject: m.Subject, Pull: m.Pull, At: m.At}
	did := Together(m, g.Commits, true)
	x.Files, _ = did.Files()
	x.Work = did.IsWork()
	for _, k := range MergesLast(g.Commits[1:]) {
		x.Authors = append(x.Authors, k.Author)
	}
	if wrote || len(g.Commits) == 1 {
		x.Authors = append(x.Authors, m.Author)
	}
	for _, k := range g.Commits {
		for _, v := range k.Trailers["brief"] {
			for r := range strings.SplitSeq(v, ",") {
				// Without a repository it is a brief of the other one.
				if ref, ok := ParseRef(strings.TrimSpace(r)); ok && ref.Repo != "" && ref.ID != "" && !t.Foreign(ref) && t.ownAlias(ref.Repo) {
					x.Briefs = append(x.Briefs, ref.ID)
				}
			}
		}
	}
	if id := t.branchOf(m.Subject); id != "" {
		x.Briefs = append(x.Briefs, id)
	}
	return x
}

// MergesLast are the commits of a landing in the order in which their authors are named, the ordinary ones
// first. Whether a merge wrote anything can look different to a reader who sees less of the history.
func MergesLast(cs []*Commit) []*Commit {
	merge := func(c *Commit) bool { return len(c.Parents) > 1 }
	return slices.Concat(slices.DeleteFunc(slices.Clone(cs), merge), slices.DeleteFunc(slices.Clone(cs), func(c *Commit) bool { return !merge(c) }))
}

// branchOf is the brief of this repository after which the merged branch is called.
func (t *Tree) branchOf(subject string) fact.ID {
	if _, from, ok := strings.Cut(subject, "/feat/"); ok {
		if p := strings.Split(from, "--"); len(p) == 3 && t.own(p[0]) {
			return fact.ID(p[1] + "/" + p[2])
		}
	}
	return ""
}

// NextDoor are the changes on main of the other registered repositories that say they are work on a brief
// which is not finished here, newest first, but for those the brief has on record or calls partial. unread
// says of whose main that is not known. A repository that this one may not name is only counted there.
func (t *Tree) NextDoor() (found map[fact.ID][]Landing, unread []string) {
	if t.nextDoor == nil {
		return nil, nil
	}
	return t.nextDoor()
}

// NextDoorBy replaces how NextDoor reads.
func (t *Tree) NextDoorBy(f func() (map[fact.ID][]Landing, []string)) { t.nextDoor = f }

func (t *Tree) readNextDoor(ctx context.Context) (found map[fact.ID][]Landing, unread []string) {
	found = map[fact.ID][]Landing{}
	want := map[fact.ID]*Brief{}
	for id, b := range t.ByID {
		if s := b.State.Status; (s == fact.Todo || s == fact.InProgress) && !b.Archived && !b.Placeholder {
			want[id] = b
		}
	}
	if len(want) == 0 {
		return found, nil
	}
	repos, hidden := t.beside()
	for _, repo := range repos {
		n := t.nearby(repo)
		switch {
		case n.dir == "":
			unread = append(unread, "there is no clone of "+repo+" beside this one")
			continue
		case isShallow(n.dir):
			unread = append(unread, "the clone of "+repo+" is shallow")
			continue
		case n.main == "":
			unread = append(unread, "the clone of "+repo+" has no main branch")
			continue
		}
		theirs, err := pagesOf(ctx, n.dir, n.main)
		if err = cmp.Or(n.log.Err, err); err != nil {
			unread = append(unread, "the history of "+repo+" cannot be read ("+err.Error()+")")
			continue
		}
		type claim struct {
			Landing
			ids []fact.ID
			err error
		}
		var claims []claim
		for _, c := range n.log.Commits {
			x := claim{Landing: Landing{Cite: Cite{repo, c.PR}, Hash: c.Hash, Subject: c.Subject, Pull: c.Pull, At: c.At}}
			for _, id := range t.saysOf(c, theirs) {
				if b := want[id]; b != nil && !t.settledThere(b, x.Landing) {
					x.ids = append(x.ids, id)
				}
			}
			if len(x.ids) > 0 {
				claims = append(claims, x)
			}
		}
		var of []*Commit
		for _, x := range claims {
			of = append(of, n.log.ByHash[x.Hash])
		}
		change := n.changes(ctx, of)
		each(len(claims), func(i int) {
			g := change(of[i])
			claims[i].err, claims[i].Work = g.Err, g.Err == nil && len(g.Commits) > 0 && Together(g.Commits[0], g.Commits, true).HoldsWork()
		})
		for _, x := range claims {
			if x.err != nil {
				unread = append(unread, x.Name()+" cannot be read ("+x.err.Error()+")")
				continue
			}
			for _, id := range x.ids {
				if x.Work {
					found[id] = append(found[id], x.Landing)
				}
			}
		}
	}
	if hidden > 0 {
		unread = append(unread, fmt.Sprintf("of %d registered repositories the roster does not say that they may be named here", hidden))
	}
	return found, unread
}

// beside are the other registered repositories, and the number of those that may not be named here.
func (t *Tree) beside() (repos []string, hidden int) {
	for _, a := range t.Reg.Aliases {
		switch {
		case a.Repo == "" || strings.EqualFold(a.Repo, t.Repo) || slices.Contains(repos, a.Repo):
		case t.Hides(a.Repo):
			hidden++
		default:
			repos = append(repos, a.Repo)
		}
	}
	slices.Sort(repos)
	return repos, hidden
}

// pagesOf are the briefs, by stream and number, that another repository has pages of.
func pagesOf(ctx context.Context, dir, rev string) (map[string]bool, error) {
	at, err := openCommit(ctx, dir, rev, &catFile{}) // no file of it is read
	if err != nil {
		return nil, err
	}
	pages := map[string]bool{}
	for f := range at.kinds {
		if strings.HasPrefix(f, streamsDir+"/") {
			pages[numbered(f)] = true
		}
	}
	return pages, nil
}

// saysOf are the briefs of this repository that a change next door says it is work on: in its title, its
// branch or its trailer. In a sentence of the message one may stand for any reason. One without a
// repository is theirs if they have such a page.
func (t *Tree) saysOf(c *Commit, theirs map[string]bool) (out []fact.ID) {
	words := strings.FieldsFunc(c.Subject+" "+c.Pull, func(r rune) bool {
		return !strings.ContainsRune("/:-_.@", r) && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, v := range c.Trailers["brief"] {
		words = append(words, strings.Split(v, ",")...)
	}
	add := func(id fact.ID) {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, w := range words {
		w = strings.Trim(strings.TrimSpace(w), ":-_.@")
		r, _ := ParseRef(w)
		if id, ok := t.Local(w); ok && (r.Repo != "" || !theirs[id.Stream()+"/"+strings.TrimLeft(id.Num(), "0")]) {
			add(id)
		}
	}
	add(t.branchOf(c.Subject))
	return out
}

// settledThere: the brief has the change on record, or says that it is a part of the work.
func (t *Tree) settledThere(b *Brief, c Landing) bool {
	same := func(o Cite) bool { return c.PR != 0 && o.PR == c.PR && strings.EqualFold(o.Repo, c.Repo) }
	return slices.ContainsFunc(b.Delivers, func(d Delivers) bool { return d.Covers == "partial" && slices.ContainsFunc(t.cites(d.In), same) }) ||
		slices.ContainsFunc(b.Events, func(e fact.Event) bool {
			return e.Delivery != nil && (same(Cite{e.Delivery.Repo, e.Delivery.PR}) || e.Delivery.Merge == c.Hash)
		})
}

// InPlaceOf: entry, of a check's repos, names with its owner a repository whose folder is this one's.
// Laid beside the work under test it would cover it, and the check would judge the wrong files.
func (t *Tree) InPlaceOf(entry string) bool {
	name, _, _ := fact.ParseRepo(entry)
	return fact.RepoSlug(entry) != "" && t.Repo != "" && strings.EqualFold(name, path.Base(t.Repo))
}
