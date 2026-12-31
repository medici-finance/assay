// Package orders says which of the driver's standing orders are in force. An order is a file in
// docs/orders on the main branch of a configured repository (statusgen/orders has the format), and
// the driver gives it by merging it.
//
// Nobody else can widen what a desk may do. The orders are read from the newest state of the folder
// that the driver merged. In any later state only holds and limits count, on top of his: whoever
// takes one of his away, or adds a job, has changed nothing. What cannot be read never frees
// anything either: List.Stops then says why no new work starts.
package orders

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	mainRef = "refs/remotes/origin/main"
	// maxLater is how many changes of the folder may follow the last one that the driver merged.
	maxLater = 10
	// longHistory is how many commits without the folder are worth a line in Options.Seen.
	longHistory = 500
	// maxLine is how much of one text of an order, or of an error about it, is shown.
	maxLine = 1000
	// unsure is what Unread says of an order when the driver's last change was not found or could not be read whole.
	unsure = "whether the driver merged it"
)

// Forge is what this package reads of a forge.
type Forge interface {
	ListCommitChanges(repo deskkit.ForgeRepo, sha string) ([]int, error)
	GetPullRequest(repo deskkit.ForgeRepo, number int) (*deskkit.PullRequest, error)
	GetIssueTyped(repo deskkit.ForgeRepo, number int, kind deskkit.TargetKind) (*deskkit.Issue, error)
	RepoDefaultBranch(repo deskkit.ForgeRepo) (string, error)
	ListFileCommits(repo deskkit.ForgeRepo, ref, file string, limit int) ([]deskkit.RepoCommit, error)
}

// Options are what Load asks. It reads no roster and no environment itself.
type Options struct {
	Roots   []deskkit.RootConfig
	Forge   func(deskkit.ForgeRepo) (Forge, error)
	Driver  func(login string, id int64) bool
	Version string // of the installed desk tools
	Now     time.Time
	// Seen is a file that remembers which pull requests were merged and which issues were closed, so
	// that an order that has ended costs no more reads, and up to which commit a repository never had
	// the folder. "" keeps nothing.
	Seen string
	// Strict is for whoever merges or releases: it asks the forge even where the checkout has no folder,
	// so that neither the first order nor the loss of the whole folder is missed.
	Strict bool
}

// Order is an order with where it stands.
type Order struct {
	orders.Order
	Repo  string `json:"repo"`  // whose folder it lies in
	Ended bool   `json:"ended"` // it does nothing any more
	Waits string `json:"waits"` // what it still waits for, or what it waited for
	// Unread says what could not be checked: its end, or whether there are more orders. A hold and a limit stay;
	// a job and an order of work wait until it can.
	Unread string `json:"unread,omitempty"`
	// Foreign: the driver did not merge it, or Unread is unsure.
	Foreign bool `json:"foreign,omitempty"`
	// Waiting: a job or an order of work that somebody else added. It is not in force.
	Waiting bool `json:"waiting,omitempty"`
	// Gone: somebody else took it away or changed it. It is still in force.
	Gone bool `json:"gone,omitempty"`
}

// List is every order of the configured repositories.
type List struct {
	Roots  []deskkit.RootConfig `json:"roots"`            // whose folders were asked for
	Absent []string             `json:"absent,omitempty"` // those of them that are certainly not on this machine
	Orders []Order              `json:"orders"`
	Stops  []string             `json:"stops,omitempty"` // why no new work may start
	Notes  []string             `json:"notes,omitempty"` // what the driver should look at
}

// ForSession reads the orders with what this machine and session are configured with.
func ForSession(tool string) *List {
	roots, err := deskkit.ConfiguredRoots()
	if err != nil {
		return &List{Stops: []string{err.Error()}}
	}
	o := Options{Roots: roots, Driver: deskkit.IsBlessAuthorityIDStrict, Version: deskkit.ReleaseTagOrDev(), Now: time.Now(),
		Forge: func(r deskkit.ForgeRepo) (Forge, error) {
			role, _, err := deskkit.SessionTokenRole(tool)
			if err != nil {
				return nil, err
			}
			return deskkit.ForgeFor(r, role)
		}}
	if dir, err := deskkit.StateDir(); err == nil {
		o.Seen = filepath.Join(dir, "orders-ended")
	}
	l := Load(o)
	if os.Getenv(deskkit.RootsEnv) != "" { // the roots built into the tools need not all be here, these must
		for _, repo := range l.Absent {
			l.Stops = append(l.Stops, fmt.Sprintf("the orders of %s could not be read: %s names a folder without a repository", repo, deskkit.RootsEnv))
		}
		l.Absent = nil
	}
	l.look(deskkit.IsAllowedRepo)
	return l
}

// look notes each item of a repository that the tools do not know, because a misspelt one holds nothing.
func (l *List) look(known func(repo string) bool) {
	for _, o := range l.Orders {
		for _, s := range o.Items {
			if x, _ := orders.ItemOf(s); !o.Ended && !known(x.Repo) {
				l.Notes = append(l.Notes, fmt.Sprintf("%s names %s, and %s is no repository of the roster. Is it spelled right?", o.where(), s, x.Repo))
			}
		}
	}
}

type loader struct {
	Options
	forges map[string]Forge
	seen   map[string]bool   // "merged owner/repo#N", from the file and from this run
	unmet  map[string]answer // the same for what has not come yet
}

type answer struct {
	done bool
	why  string // could not be read
}

// Load reads the orders of every root. A root that never had the folder has none and costs no forge read.
// To know that takes its whole history: a checkout with only a part of it counts as unread.
func Load(o Options) *List {
	l := &loader{Options: o, forges: map[string]Forge{}, seen: map[string]bool{}, unmet: map[string]answer{}}
	if o.Seen != "" {
		raw, _ := os.ReadFile(o.Seen) // without it every end is asked again
		for _, line := range strings.Split(string(raw), "\n") {
			l.seen[line] = true
		}
	}
	list := &List{Roots: o.Roots}
	for _, r := range o.Roots {
		if !o.Strict && absent(r.Path) {
			list.Absent = append(list.Absent, r.Repo)
			continue
		}
		found, err := l.root(r)
		list.Orders = append(list.Orders, found...)
		if err != nil {
			list.Stops = append(list.Stops, fmt.Sprintf("the orders of %s could not be read: %v", r.Repo, err))
		}
	}
	return list
}

// root reads the history of the folder from its newest state back to the newest one that the driver
// merged. A state without the folder is a state like any other, so that nobody but him lifts his orders
// by deleting it, for good or for a moment.
func (l *loader) root(r deskkit.RootConfig) ([]Order, error) {
	repo, err := gitcore.Open(r.Path)
	if err != nil {
		return nil, err
	}
	h, err := repo.Resolve(mainRef)
	if err != nil {
		if l.empty(repo, r.Repo) {
			return nil, nil
		}
		return nil, err
	}
	tip := h.String()
	changed := false
	if l.Strict {
		if changed, err = l.current(repo, r.Repo, tip); err != nil {
			return nil, err
		}
	}
	var out []Order
	var newest []orders.Order
	var unread error // the first of all states; it does not end the walk, because the driver's orders may lie behind it
	n, whole, sure := 0, false, true
	err = l.changes(repo, r.Repo, tip, func(rev string) (more bool, err error) {
		if n++; n == 1 && !l.Strict {
			if changed, err = l.current(repo, r.Repo, tip); err != nil {
				return false, err
			}
		}
		if !changed { // a merge that drops the folder leaves no trace in what the forge lists
			return false, errors.New("the forge names no commit that changed " + orders.Dir + ", but main had it")
		}
		his, err := l.driverMerged(r.Repo, rev)
		if err != nil {
			return false, err
		}
		state, all, bad := read(repo, rev)
		unread = cmp.Or(unread, bad)
		if n == 1 {
			newest, whole = state, all
		}
		if his {
			sure = all
		}
		for _, o := range state {
			if his || n == 1 || o.Kind == orders.Hold || o.Kind == orders.Limit {
				out = l.add(out, Order{Order: o, Repo: r.Repo, Foreign: !his, Gone: whole && !has(newest, o),
					Waiting: !his && o.Kind != orders.Hold && o.Kind != orders.Limit})
			}
		}
		if !his && n == maxLater {
			return false, fmt.Errorf("the driver merged none of the last %d changes of %s", maxLater, orders.Dir)
		}
		return !his, nil
	})
	sure = sure && err == nil
	err = cmp.Or(unread, err)
	for i := range out {
		if out[i].Waiting {
			out[i].Text = "" // nobody is to follow it
		}
		if out[i].Foreign {
			out[i].Why = "" // no text of somebody else goes to a desk
		}
		if err != nil && out[i].Unread == "" { // so a job or an order of work is shown, but not followed
			out[i].Unread = "not all orders could be read"
		}
		if out[i].Foreign && !sure {
			out[i].Unread, out[i].Waiting = unsure, false
		}
	}
	if n == 0 && err == nil && changed {
		err = errors.New("the forge names a change of " + orders.Dir + " that main does not show")
	}
	return out, err
}

func has(state []orders.Order, o orders.Order) bool {
	return slices.ContainsFunc(state, func(x orders.Order) bool { return reflect.DeepEqual(x, o) })
}

// changes calls visit for each change of the folder on the main line, newest first, for as long as it
// wants more. A long stretch that never had the folder is walked once and remembered.
func (l *loader) changes(repo *gitcore.Repo, name, tip string, visit func(rev string) (more bool, err error)) error {
	passed := map[string]gitcore.PathCommit{} // commits of side branches come in between
	next, none, length := tip, "", 0
	never := func(rev string) string { return strings.ToLower("none " + name + " " + rev) }
	var failed error
	visited, elsewhere := false, false
	err := repo.PathHistory(tip, orders.Dir, func(c gitcore.PathCommit) bool {
		c.Message = ""
		passed[c.Hash] = c
		for c, ok := passed[next]; ok; c, ok = passed[next] {
			if c.PathID == "" && l.seen[never(next)] { // a line about a commit that has the folder is false
				next = ""
				break
			}
			parent, before := "", ""
			if len(c.Parents) > 0 {
				parent, before = c.Parents[0], c.ParentPathIDs[0]
			}
			if c.PathID != before {
				none, length, visited = "", 0, true
				var more bool
				if more, failed = visit(next); !more || failed != nil {
					parent = ""
				}
			} else if c.PathID == "" {
				elsewhere = elsewhere || slices.ContainsFunc(c.ParentPathIDs, func(id string) bool { return id != "" })
				if length++; none == "" {
					none = next
				}
			}
			next = parent
		}
		return next != ""
	})
	if failed != nil {
		return failed
	}
	if err != nil {
		return fmt.Errorf("the whole history of main is needed (git fetch --unshallow): %w", err)
	}
	if next != "" { // a safeguard: PathHistory gives an error for a commit that is not there, so no test gets here
		return errors.New("the history of main has a gap")
	}
	if elsewhere && !visited { // which of the two lines was main before, the history does not say
		return errors.New("a merge left out " + orders.Dir + ", which the other side had, and main shows no change of it")
	}
	if length > longHistory {
		l.remember(never(none))
	}
	return nil
}

// current says whether the folder was ever changed, and fails for a checkout that was not fetched since:
// it would miss an order.
func (l *loader) current(repo *gitcore.Repo, name, tip string) (changed bool, err error) {
	fr, f, err := l.forge(name)
	if err != nil {
		return false, err
	}
	last, err := f.ListFileCommits(fr, "main", orders.Dir, 1)
	if deskkit.IsForgeEmptyRepo(err) {
		return false, errors.New("the forge says that the repository is empty, but this checkout has its main")
	}
	if err != nil || len(last) == 0 {
		return false, err
	}
	if here, err := repo.IsAncestor(last[0].SHA, tip); err != nil || !here {
		return true, errors.New("they changed since the last fetch of this checkout; fetch it")
	}
	return true, nil
}

// empty says whether the forge says that a repository whose checkout has no main has no commit at all. It
// can hold no order then. A damaged main is not a missing one.
func (l *loader) empty(repo *gitcore.Repo, name string) bool {
	refs, err := repo.Refs()
	if _, has := refs[mainRef]; err != nil || has {
		return false
	}
	fr, f, err := l.forge(name)
	if err != nil {
		return false
	}
	_, err = f.ListFileCommits(fr, "main", orders.Dir, 1)
	return deskkit.IsForgeEmptyRepo(err)
}

// absent says whether there is certainly no repository at root: no such folder, or none in it. Whatever
// cannot be told is not absent, and then reading it fails.
func absent(root string) bool {
	missing := func(p string) bool {
		_, err := os.Lstat(p)
		return errors.Is(err, os.ErrNotExist)
	}
	if missing(root) {
		return true
	}
	entries, err := os.ReadDir(root)
	return err == nil && !slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		return strings.EqualFold(e.Name(), ".git") || e.Name() == "HEAD" // HEAD: a repository without a working tree
	})
}

// read gives the orders that it can read, and with them the first error. whole: only text that is no order is
// missing, so whatever else is not in out is not there.
func read(repo *gitcore.Repo, rev string) (out []orders.Order, whole bool, unread error) {
	files, unread := repo.Files(rev)
	whole = unread == nil
	for _, p := range gitcore.PartRead(files, unread) {
		if !strings.HasPrefix(p, orders.Dir+"/") || !orders.Is(p) {
			continue
		}
		raw, err := repo.FileAt(rev, p)
		if err != nil {
			whole, unread = false, cmp.Or(unread, err)
			continue
		}
		o, err := orders.Parse(p, []byte(raw))
		if err != nil { // what is wrong can quote the file, which anybody can have written, so a desk is not told
			if !orders.Named(p) {
				p = "a file in " + orders.Dir
			}
			unread = cmp.Or(unread, fmt.Errorf("%s is no order that reads; statusgen --lint says why", p))
			continue
		}
		out = append(out, o)
	}
	return out, whole, unread
}

func (l *loader) add(out []Order, n Order) []Order {
	if i := slices.IndexFunc(out, func(x Order) bool { return x.Repo == n.Repo && reflect.DeepEqual(x.Order, n.Order) }); i >= 0 {
		out[i].Foreign, out[i].Waiting = out[i].Foreign && n.Foreign, out[i].Waiting && n.Waiting
		return out
	}
	n.Ended, n.Waits, n.Unread = l.end(n.Until)
	return append(out, n)
}

// driverMerged asks the forge whether the driver merged the pull request that made this commit, into main.
// What he merged into another branch, somebody else can bring to main.
func (l *loader) driverMerged(repo, sha string) (bool, error) {
	fr, f, err := l.forge(repo)
	if err != nil {
		return false, err
	}
	numbers, err := f.ListCommitChanges(fr, sha)
	if err != nil {
		return false, err
	}
	for _, n := range numbers {
		pr, err := f.GetPullRequest(fr, n)
		if err != nil {
			return false, err
		}
		if pr != nil && pr.Merged && pr.MergeCommitSHA == sha && pr.BaseRef == path.Base(mainRef) && pr.MergedBy != nil && l.Driver(pr.MergedBy.Login, pr.MergedBy.ID) {
			return true, nil
		}
	}
	return false, nil
}

func (l *loader) forge(repo string) (deskkit.ForgeRepo, Forge, error) {
	owner, name, _ := strings.Cut(repo, "/")
	fr := deskkit.ForgeRepo{Owner: owner, Name: name}
	if f := l.forges[repo]; f != nil {
		return fr, f, nil
	}
	f, err := l.Forge(fr)
	if err == nil {
		l.forges[repo] = f
	}
	return fr, f, err
}

// end asks for each thing that an order waits for whether it has come. All of them must have.
func (l *loader) end(u orders.Until) (ended bool, waits, unread string) {
	var open, all, whys []string
	ask := func(what string, a answer) {
		all = append(all, what)
		if !a.done {
			open = append(open, what)
		}
		if a.why != "" {
			whys = append(whys, what+": "+a.why)
		}
	}
	if u.Day != "" {
		ask("the end of "+u.Day+" (UTC)", l.dayOver(u.Day))
	}
	if u.Installed != "" {
		ask("desk tools "+u.Installed+" or later", l.installed(u.Installed))
	}
	for _, x := range u.Merged {
		ask("the merge of "+x+" into its main branch", l.once("landed "+x, x, landed))
	}
	for _, x := range u.Closed {
		ask("the end of issue "+x, l.once("closed "+x, x, closed))
	}
	if len(open) == 0 {
		return true, strings.Join(all, ", "), ""
	}
	return false, strings.Join(open, ", "), strings.Join(whys, "; ")
}

func (l *loader) dayOver(day string) answer {
	return answer{done: l.Now.UTC().Format(time.DateOnly) > day}
}

func (l *loader) installed(want string) answer {
	order, ok := deskkit.CompareReleaseTags(l.Version, want)
	if !ok {
		return answer{why: fmt.Sprintf("these tools are %q, which is no release", l.Version)}
	}
	return answer{done: order >= 0}
}

// landed: a merge into another branch than the default one ends nothing.
func landed(f Forge, r deskkit.ForgeRepo, n int) (bool, error) {
	pr, err := f.GetPullRequest(r, n)
	if err != nil || pr == nil {
		return false, cannot(err)
	}
	if !pr.Merged && pr.MergedAt == "" {
		return false, nil
	}
	err = deskkit.RequireDefaultBranchMerge(f, r, pr)
	if deskkit.IsRefused(err) {
		return false, nil
	}
	return err == nil, err
}

func closed(f Forge, r deskkit.ForgeRepo, n int) (bool, error) {
	i, err := f.GetIssueTyped(r, n, deskkit.TargetIssue)
	if err != nil || i == nil {
		return false, cannot(err)
	}
	return i.State == "closed", nil
}

func cannot(err error) error {
	if err == nil {
		err = errors.New("the forge gave no answer")
	}
	return err
}

// once asks the forge about each thing one time, and never again once it has come.
func (l *loader) once(key, ref string, ask func(Forge, deskkit.ForgeRepo, int) (bool, error)) answer {
	key = strings.ToLower(key)
	if l.seen[key] {
		return answer{done: true}
	}
	if a, ok := l.unmet[key]; ok {
		return a
	}
	item, _ := orders.ItemOf(ref)
	fr, f, err := l.forge(item.Repo)
	var a answer
	if err == nil {
		a.done, err = ask(f, fr, item.Number)
	}
	if err != nil {
		a = answer{why: err.Error()}
	}
	if a.done {
		l.seen[key] = true
		l.remember(key)
	}
	l.unmet[key] = a
	return a
}

func (l *loader) remember(key string) {
	if l.Seen == "" {
		return
	}
	f, err := os.OpenFile(l.Seen, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return // it is asked again next time
	}
	_, _ = f.WriteString("\n" + key + "\n")
	_ = f.Close()
}

func (o Order) forDesk(desk string) bool {
	return desk == "" || len(o.For) == 0 || slices.Contains(o.For, desk)
}

var issueKey = regexp.MustCompile(`(?:^|\W)issue-(\d+)$`)

// Items spells the work of a tool as an order would: the brief stream/NN or key issue-N, and the
// numbers of a pull request or an issue. What no order could name is left out.
func Items(repo, key string, numbers ...string) (out []string) {
	if m := issueKey.FindStringSubmatch(key); m != nil {
		numbers = append(numbers, m[1])
	}
	for _, s := range append([]string{repo + ":" + key}, numbers...) {
		if s != repo+":"+key {
			s = repo + "#" + s
		}
		if _, ok := orders.ItemOf(s); ok && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// Hold says whether desk may start on work that has these names, spelt as in an order. nil: nothing
// holds it. Exit 5: an order does. Exit 6: that could not be checked. With no desk, a hold for any
// desk counts.
func (l *List) Hold(desk string, items ...string) error {
	for _, item := range items {
		x, ok := orders.ItemOf(item)
		if !ok {
			return deskkit.Unverifiable(fmt.Sprintf("orders: %q is no item that a hold could name", item), nil)
		}
		for _, o := range l.Orders {
			if o.Kind == orders.Hold && !o.Ended && o.forDesk(desk) && o.place(x) >= 0 {
				return deskkit.Refused(fmt.Sprintf("%s is held by the order %s: %s", item, o.where(), o.reason()))
			}
		}
	}
	if len(items) == 0 && slices.ContainsFunc(l.Orders, func(o Order) bool {
		return o.Kind == orders.Hold && !o.Ended && o.forDesk(desk) && slices.ContainsFunc(o.Items, func(s string) bool {
			x, _ := orders.ItemOf(s)
			return !x.Release // a release always has its name
		})
	}) {
		return deskkit.Unverifiable("a hold is in force, and this work has no name that a hold could use; name its brief, issue or pull request", nil)
	}
	for _, item := range items {
		x, _ := orders.ItemOf(item)
		if err := l.read(x.Repo); err != nil {
			return err
		}
	}
	if len(l.Stops) > 0 {
		return deskkit.Unverifiable("no new work starts, because an order could hold it: "+strings.Join(l.Stops, "; ")+".", nil)
	}
	return nil
}

// Start is Hold for work of these repositories, also when the work has no name that an order could use.
func (l *List) Start(desk string, repos []string, items ...string) error {
	if err := l.Hold(desk, items...); err != nil {
		return err
	}
	for _, repo := range repos {
		if err := l.read(repo); err != nil {
			return err
		}
	}
	return nil
}

// read fails for a repository whose own orders are not read here.
func (l *List) read(repo string) error {
	same := func(other string) bool { return strings.EqualFold(other, repo) }
	if slices.ContainsFunc(l.Roots, func(r deskkit.RootConfig) bool { return same(r.Repo) }) && !slices.ContainsFunc(l.Absent, same) {
		return nil
	}
	return deskkit.Unverifiable(fmt.Sprintf("the orders of %q are not read here, because it is no configured root or is not on this machine", repo), nil)
}

// AtOnce is the lowest limit for a desk and the order that sets it; 0 when there is none.
func (l *List) AtOnce(desk string) (n int, by string) {
	for _, o := range l.Orders {
		if o.Kind == orders.Limit && !o.Ended && o.forDesk(desk) && (n == 0 || o.AtOnce < n) {
			n, by = o.AtOnce, o.where()
		}
	}
	return n, by
}

// Width is the width of a desk under its limits. by names the order that lowers it, and unread says why a
// limit could be missing.
func (l *List) Width(desk string, width int) (n int, by, unread string) {
	if len(l.Stops) > 0 {
		unread = "ORDERS UNREAD: start nothing new. " + line(strings.Join(l.Stops, "; "))
	}
	if most, order := l.AtOnce(desk); most > 0 && most < width {
		return most, "order:" + order, unread
	}
	return width, "", unread
}

// NotRead names each repository whose orders are not on this machine, a line for each.
func (l *List) NotRead() string {
	var b strings.Builder
	for _, repo := range l.Absent {
		fmt.Fprintf(&b, "ORDERS NOT READ %s: it is not on this machine. Start nothing of it here.\n", repo)
	}
	return b.String()
}

// Rank is the place of the work among what the driver wants first, from 0. Work that he did not name
// comes after all of it.
func (l *List) Rank(desk string, items ...string) int {
	n := 0
	for _, o := range l.Orders {
		if o.Kind != orders.First || !o.now() || !o.forDesk(desk) {
			continue
		}
		best := len(o.Items)
		for _, s := range items {
			if x, ok := orders.ItemOf(s); ok && o.place(x) >= 0 {
				best = min(best, o.place(x))
			}
		}
		if best < len(o.Items) {
			return n + best
		}
		n += len(o.Items)
	}
	return n
}

// place is where the order names x, or -1.
func (o Order) place(x orders.Item) int {
	return slices.IndexFunc(o.Items, func(s string) bool {
		i, ok := orders.ItemOf(s)
		return ok && i.Covers(x)
	})
}

// now: a job or an order of work is followed only while it is known that it has not ended.
func (o Order) now() bool {
	return !o.Ended && !o.Waiting && (o.Unread == "" || o.Kind == orders.Hold || o.Kind == orders.Limit)
}

func (o Order) where() string { return o.Repo + ":" + path.Join(orders.Dir, o.Name+".yaml") }

func (o Order) reason() string {
	s := strings.TrimSpace(line(o.Why) + " It ends with " + line(o.Waits) + ".")
	if o.Unread != "" {
		s += " Could not check: " + line(o.Unread) + "."
	}
	if o.Foreign && o.Unread != unsure {
		s += " The driver did not merge it."
	}
	if o.Gone {
		s += " Somebody else took it away or changed it; it stays until the driver merges a change of the folder."
	}
	return s
}

// line is s on one line, cut where it would fill a prompt.
func line(s string) string {
	s = deskkit.StripControl(strings.Join(strings.Fields(s), " "))
	if r := []rune(s); len(r) > maxLine {
		s = string(r[:maxLine]) + "..."
	}
	return s
}

// Text is what a desk has to know, and with no desk everything, what has ended as well. It is "" when
// there is nothing to say.
func (l *List) Text(desk string) string {
	var b strings.Builder
	for _, s := range l.Stops {
		fmt.Fprintf(&b, "ORDERS UNREAD: start nothing new. %s\n", line(s))
	}
	b.WriteString(l.NotRead())
	for _, o := range l.Orders {
		if !o.forDesk(desk) || o.Ended || o.Waiting {
			continue
		}
		word := strings.ToUpper(o.Kind)
		if !o.now() {
			word += " NOT NOW"
		}
		fmt.Fprintf(&b, "ORDER %s %s", word, o.where())
		if desk == "" && len(o.For) > 0 {
			fmt.Fprintf(&b, " for %s", strings.Join(o.For, ", "))
		}
		if o.AtOnce > 0 {
			fmt.Fprintf(&b, ": no more than %d at once", o.AtOnce)
		}
		if len(o.Items) > 0 {
			fmt.Fprintf(&b, ": %s", line(strings.Join(o.Items, ", ")))
		}
		fmt.Fprintf(&b, "\n  %s\n", o.reason())
		if o.now() && o.Text != "" {
			for _, s := range strings.Split(strings.TrimSpace(o.Text), "\n") {
				fmt.Fprintf(&b, "  | %s\n", strings.TrimRight(deskkit.StripControl(s), " "))
			}
		}
	}
	for _, o := range l.Orders {
		if desk == "" && o.Waiting && !o.Ended {
			fmt.Fprintf(&b, "NOT IN FORCE: waits for the driver's merge: %s %s for %s\n", o.Kind, o.where(), strings.Join(o.For, ", "))
		}
		if desk == "" && o.Ended && !o.Gone {
			fmt.Fprintf(&b, "ENDED %s: %s has come. The file can be deleted.\n", o.where(), o.Waits)
		}
	}
	if desk == "" {
		for _, n := range l.Notes {
			fmt.Fprintf(&b, "CHECK: %s\n", line(n))
		}
	}
	return b.String()
}
