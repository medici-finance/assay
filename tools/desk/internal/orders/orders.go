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
)

// Forge is what this package reads of a forge.
type Forge interface {
	ListCommitChanges(repo deskkit.ForgeRepo, sha string) ([]int, error)
	GetPullRequest(repo deskkit.ForgeRepo, number int) (*deskkit.PullRequest, error)
	GetIssueTyped(repo deskkit.ForgeRepo, number int, kind deskkit.TargetKind) (*deskkit.Issue, error)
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
	// that an order that has ended costs no more reads. "" keeps nothing.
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
	// Unread says why its end could not be checked. A hold and a limit stay; a job and an order of
	// work wait until it can.
	Unread string `json:"unread,omitempty"`
	// Foreign: the driver did not merge it.
	Foreign bool `json:"foreign,omitempty"`
}

// List is every order of the configured repositories.
type List struct {
	Roots  []deskkit.RootConfig `json:"roots"` // whose folders were asked for
	Orders []Order              `json:"orders"`
	Stops  []string             `json:"stops,omitempty"` // why no new work may start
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
	if os.Getenv(deskkit.RootsEnv) != "" { // the roots built into the tools need not all be here
		for _, r := range roots {
			if _, err := os.Stat(r.Path); err != nil {
				l.Stops = append(l.Stops, fmt.Sprintf("the orders of %s could not be read: %v", r.Repo, err))
			}
		}
	}
	return l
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

// Load reads the orders of every root. A root without the folder has none and costs no forge read.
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
		found, err := l.root(r)
		list.Orders = append(list.Orders, found...)
		if err != nil {
			list.Stops = append(list.Stops, fmt.Sprintf("the orders of %s could not be read: %v", r.Repo, err))
		}
	}
	return list
}

func (l *loader) root(r deskkit.RootConfig) ([]Order, error) {
	repo, err := gitcore.Open(r.Path)
	if err != nil {
		return nil, l.unlessNone(r.Path, err)
	}
	tip, err := repo.Resolve(mainRef)
	if err != nil {
		return nil, l.unlessNone(r.Path, err)
	}
	folder := func(rev string) (string, error) {
		entries, err := repo.TreeEntries(rev, false, true)
		if err != nil || !slices.ContainsFunc(entries, func(e gitcore.TreeEntry) bool { return e.Path == "docs" }) {
			return "", err
		}
		id, err := repo.TreeishID(rev, orders.Dir)
		if err != nil { // docs is there and reads, so only the folder in it can be missing
			return "", nil
		}
		return id, nil
	}
	at, err := folder(tip.String())
	if err != nil || at == "" && !l.Strict {
		return nil, err
	}
	if changed, err := l.current(repo, r.Repo, tip.String()); err != nil || at == "" && !changed {
		return nil, err
	} else if !changed {
		return nil, errors.New("the forge names no commit that changed " + orders.Dir)
	}
	var out []Order
	for rev, later := tip.String(), 0; ; {
		parents, err := repo.ParentHashes(rev)
		if err != nil {
			return out, err
		}
		before := ""
		if len(parents) > 0 {
			if before, err = folder(parents[0]); err != nil {
				return out, fmt.Errorf("its history ends too early: %w", err)
			}
		}
		if before != at {
			his, err := l.driverMerged(r.Repo, rev)
			if err != nil {
				return out, err
			}
			found, err := read(repo, rev)
			if err != nil {
				return out, err
			}
			for _, o := range found {
				if his || o.Kind == orders.Hold || o.Kind == orders.Limit {
					out = l.add(out, r.Repo, o, !his)
				}
			}
			if later++; his || before == "" {
				return out, nil
			}
			if later == maxLater {
				return out, fmt.Errorf("the driver merged none of the last %d changes of %s", maxLater, orders.Dir)
			}
			at = before
		} else if len(parents) == 0 {
			return out, errors.New("the forge names a change of " + orders.Dir + " that main does not show")
		}
		rev = parents[0]
	}
}

// current says whether the folder was ever changed, and fails for a checkout that was not fetched since:
// it would miss an order.
func (l *loader) current(repo *gitcore.Repo, name, tip string) (changed bool, err error) {
	fr, f, err := l.forge(name)
	if err != nil {
		return false, err
	}
	last, err := f.ListFileCommits(fr, "main", orders.Dir, 1)
	if err != nil || len(last) == 0 {
		return false, err
	}
	if here, err := repo.IsAncestor(last[0].SHA, tip); err != nil || !here {
		return true, errors.New("they changed since the last fetch of this checkout; fetch it")
	}
	return true, nil
}

// unlessNone: a checkout without the branch has no list, unless the folder lies there.
func (l *loader) unlessNone(root string, err error) error {
	if l.Strict {
		return err
	}
	if _, none := os.Stat(filepath.Join(root, filepath.FromSlash(orders.Dir))); errors.Is(none, os.ErrNotExist) {
		return nil
	}
	return err
}

func read(repo *gitcore.Repo, rev string) (out []orders.Order, err error) {
	files, err := repo.Files(rev)
	if err != nil {
		return nil, err
	}
	for _, p := range files {
		if !strings.HasPrefix(p, orders.Dir+"/") || !orders.Is(p) {
			continue
		}
		raw, err := repo.FileAt(rev, p)
		if err != nil {
			return nil, err
		}
		o, err := orders.Parse(p, []byte(raw))
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

func (l *loader) add(out []Order, repo string, o orders.Order, foreign bool) []Order {
	n := Order{Order: o, Repo: repo, Foreign: foreign}
	if i := slices.IndexFunc(out, func(x Order) bool { return x.Repo == repo && reflect.DeepEqual(x.Order, o) }); i >= 0 {
		out[i].Foreign = out[i].Foreign && foreign
		return out
	}
	n.Ended, n.Waits, n.Unread = l.end(o.Until)
	return append(out, n)
}

// driverMerged asks the forge whether the driver merged the pull request that made this commit.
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
		if pr != nil && pr.Merged && pr.MergeCommitSHA == sha && pr.MergedBy != nil && l.Driver(pr.MergedBy.Login, pr.MergedBy.ID) {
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
		ask("the merge of "+x, l.once("merged "+x, x, merged))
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

func merged(f Forge, r deskkit.ForgeRepo, n int) (bool, error) {
	pr, err := f.GetPullRequest(r, n)
	if err != nil || pr == nil {
		return false, cannot(err)
	}
	return pr.Merged || pr.MergedAt != "", nil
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
	if len(l.Stops) > 0 {
		return deskkit.Unverifiable("no new work starts, because an order could hold it: "+strings.Join(l.Stops, "; ")+".", nil)
	}
	return nil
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
	return !o.Ended && (o.Unread == "" || o.Kind == orders.Hold || o.Kind == orders.Limit)
}

func (o Order) where() string { return o.Repo + ":" + path.Join(orders.Dir, o.Name+".yaml") }

func (o Order) reason() string {
	s := line(o.Why) + " It ends with " + o.Waits + "."
	if o.Unread != "" {
		s += " Could not check: " + line(o.Unread) + "."
	}
	if o.Foreign {
		s += " The driver did not merge it."
	}
	return s
}

func line(s string) string { return deskkit.StripControl(strings.Join(strings.Fields(s), " ")) }

// Text is what a desk has to know, and with no desk everything, what has ended as well. It is "" when
// there is nothing to say.
func (l *List) Text(desk string) string {
	var b strings.Builder
	for _, s := range l.Stops {
		fmt.Fprintf(&b, "ORDERS UNREAD: start nothing new. %s\n", line(s))
	}
	for _, o := range l.Orders {
		if !o.forDesk(desk) || o.Ended {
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
			fmt.Fprintf(&b, ": %s", strings.Join(o.Items, ", "))
		}
		fmt.Fprintf(&b, "\n  %s\n", o.reason())
		if o.now() && o.Text != "" {
			for _, s := range strings.Split(strings.TrimSpace(o.Text), "\n") {
				fmt.Fprintf(&b, "  | %s\n", strings.TrimRight(deskkit.StripControl(s), " "))
			}
		}
	}
	for _, o := range l.Orders {
		if desk == "" && o.Ended {
			fmt.Fprintf(&b, "ENDED %s: %s has come. The file can be deleted.\n", o.where(), o.Waits)
		}
	}
	return b.String()
}
