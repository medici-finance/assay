package orders

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

func TestMain(m *testing.M) { os.Exit(gitquiet.Run(m)) }

const (
	app    = "example-org/app"
	brief  = "example-org/app:alpha/01"
	driver = "driver"
)

// world is a repository, its forge, and who merged what there.
type world struct {
	t       *testing.T
	root    string
	merges  map[string]*deskkit.PullRequest // by commit
	prs     map[int]*deskkit.PullRequest
	issues  map[int]*deskkit.Issue
	down    error // what every read answers
	reads   []string
	tip     string // what the forge calls the last change of the folder, "" = the real one
	silent  bool   // the forge knows of no change of the folder
	options Options
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, root: t.TempDir(), merges: map[string]*deskkit.PullRequest{}, prs: map[int]*deskkit.PullRequest{}, issues: map[int]*deskkit.Issue{}}
	w.git("init", "-q", "-b", "main")
	w.write("README.md", "x")
	w.merge("somebody")
	w.options = Options{Roots: []deskkit.RootConfig{{Repo: app, Path: w.root}}, Version: "v1.0.5",
		Now: time.Date(2027, 1, 5, 23, 0, 0, 0, time.UTC), Seen: filepath.Join(t.TempDir(), "ended"),
		Driver: func(login string, id int64) bool { return login == driver && id == 1 },
		Forge:  func(deskkit.ForgeRepo) (Forge, error) { return w, nil }}
	return w
}

func (w *world) git(args ...string) string {
	w.t.Helper()
	c := exec.Command("git", append([]string{"-C", w.root, "-c", "user.name=t", "-c", "user.email=t@example.org"}, args...)...)
	out, err := c.CombinedOutput()
	if err != nil {
		w.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (w *world) write(p, text string) {
	w.t.Helper()
	p = filepath.Join(w.root, p)
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) order(name, text string) { w.t.Helper(); w.write("docs/orders/"+name+".yaml", text) }

// merge brings what is in the tree to main, as a pull request that somebody merged.
func (w *world) merge(by string) string {
	w.t.Helper()
	w.git("add", "-A")
	w.git("commit", "-q", "--allow-empty", "-m", "change")
	sha, n := w.git("rev-parse", "HEAD"), len(w.merges)+100
	w.git("update-ref", mainRef, sha)
	id := int64(2)
	if by == driver {
		id = 1
	}
	w.merges[sha] = &deskkit.PullRequest{Number: n, Merged: true, MergeCommitSHA: sha, MergedBy: &deskkit.Account{Login: by, ID: id}}
	w.prs[n] = w.merges[sha]
	return sha
}

func (w *world) load() *List { w.reads = nil; return Load(w.options) }

func (w *world) read(what string, args ...any) error {
	w.reads = append(w.reads, fmt.Sprintf(what, args...))
	return w.down
}

func (w *world) ListCommitChanges(_ deskkit.ForgeRepo, sha string) ([]int, error) {
	if err := w.read("commit"); err != nil {
		return nil, err
	}
	if pr := w.merges[sha]; pr != nil {
		return []int{pr.Number}, nil
	}
	return nil, nil
}

func (w *world) GetPullRequest(_ deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	if err := w.read("pr %d", n); err != nil {
		return nil, err
	}
	if pr := w.prs[n]; pr != nil {
		return pr, nil
	}
	return nil, errors.New("no such pull request")
}

func (w *world) GetIssueTyped(_ deskkit.ForgeRepo, n int, kind deskkit.TargetKind) (*deskkit.Issue, error) {
	if kind != deskkit.TargetIssue {
		w.t.Errorf("issue %d read as %q", n, kind)
	}
	if err := w.read("issue %d", n); err != nil {
		return nil, err
	}
	if i := w.issues[n]; i != nil {
		return i, nil
	}
	return nil, errors.New("no such issue")
}

func (w *world) ListFileCommits(_ deskkit.ForgeRepo, _, _ string, _ int) ([]deskkit.RepoCommit, error) {
	if err := w.read("last"); err != nil {
		return nil, err
	}
	sha := w.tip
	if sha == "" {
		sha = w.git("log", "-1", "--format=%H", "--first-parent", mainRef, "--", "docs/orders")
	}
	if sha == "" || w.silent {
		return nil, nil
	}
	return []deskkit.RepoCommit{{SHA: sha}}, nil
}

func hold(until string) string {
	return "kind: hold\nitems: [example-org/app:alpha/01]\nuntil: {" + until + "}\nwhy: It waits for the repair.\n"
}

func (w *world) want(l *List, desk, item string, code int) {
	w.t.Helper()
	err := l.Hold(desk, item)
	if got := deskkit.ExitCodeOf(err); got != code {
		w.t.Errorf("hold %s for %q: exit %d (%v), want %d", item, desk, got, err, code)
	}
}

const (
	free    = deskkit.ExitOK
	held    = deskkit.ExitRefused
	unknown = deskkit.ExitUnverifiable
)

func TestNoFolderCostsNothing(t *testing.T) {
	w := newWorld(t)
	w.down = errors.New("the forge is down")
	l := w.load()
	w.want(l, "worker-desk", brief, free)
	if len(w.reads) != 0 || l.Text("") != "" {
		t.Errorf("reads %v, text %q", w.reads, l.Text(""))
	}
	w.options.Roots[0].Path = t.TempDir() // a checkout that is none
	l = w.load()
	w.want(l, "worker-desk", brief, free)
	if fmt.Sprint(l.Absent) != "["+app+"]" {
		t.Errorf("absent: %v", l.Absent)
	}
}

// A long history without the folder is walked once, and an order that comes later is still found.
func TestLongHistoryIsWalkedOnce(t *testing.T) {
	w := newWorld(t)
	var stream strings.Builder
	for i := range longHistory + 5 {
		fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter t <t@example.org> %d +0000\ndata 1\nx\n", 1800000000+i)
		if i == 0 {
			fmt.Fprintf(&stream, "from %s\n", w.git("rev-parse", "HEAD"))
		}
		stream.WriteString("\n")
	}
	c := exec.Command("git", "-C", w.root, "fast-import", "--quiet")
	c.Stdin = strings.NewReader(stream.String())
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	w.merge("somebody")
	remembered := func() int {
		raw, _ := os.ReadFile(w.options.Seen)
		return strings.Count(string(raw), "none "+app)
	}
	for range 2 {
		if w.want(w.load(), "", brief, free); remembered() != 1 || len(w.reads) != 0 {
			t.Fatalf("%d lines, reads %v", remembered(), w.reads)
		}
	}
	w.order("wait", hold("day: 2027-02-01"))
	w.merge("somebody")
	w.want(w.load(), "", brief, held)
	w.git("rm", "-qr", "docs/orders")
	w.merge("somebody")
	w.want(w.load(), "", brief, held)
	if remembered() != 1 {
		t.Errorf("%d lines", remembered())
	}
}

// Nobody but the driver lifts his hold by deleting the folder, for good, for a moment, or for a file.
func TestTheFolderIsDeleted(t *testing.T) {
	for _, strict := range []bool{false, true} {
		w := newWorld(t)
		w.options.Strict = strict
		w.order("wait", hold("day: 2027-02-01"))
		w.merge(driver)
		w.git("rm", "-qr", "docs/orders")
		w.merge("somebody")
		l := w.load()
		w.want(l, "", brief, held)
		if !strings.Contains(l.Text(""), "Somebody else took it away") {
			t.Errorf("not shown:\n%s", l.Text(""))
		}
		w.write("docs/orders", "a file")
		w.merge("somebody")
		w.want(w.load(), "", brief, held)
		w.git("rm", "-q", "docs/orders")
		w.write("docs/orders/README.md", "x")
		w.merge("somebody")
		w.want(w.load(), "", brief, held)
		// a side branch that never had the folder comes in, with a later date
		w.git("checkout", "-q", "-b", "side", w.git("rev-list", "--max-parents=0", "HEAD"))
		w.write("other", "x")
		w.git("add", "-A")
		w.git("commit", "-q", "-m", "side")
		w.git("checkout", "-q", "main")
		w.git("merge", "-q", "--no-ff", "-m", "side", "side")
		w.merge("somebody")
		w.want(w.load(), "", brief, held)

		w.git("rm", "-qr", "docs/orders") // the driver's own deletion switches the orders off
		w.merge(driver)
		w.want(w.load(), "", brief, free)
		w.write("docs/orders/README.md", "x")
		w.merge("somebody")
		w.want(w.load(), "", brief, free)
	}
}

// A commit that is dated after its child is reached through a side branch first.
func TestDatesOutOfOrder(t *testing.T) {
	w := newWorld(t)
	at := func(hour string) { t.Setenv("GIT_COMMITTER_DATE", "2027-01-01T"+hour+":00:00Z") }
	at("10")
	w.order("wait", hold("day: 2027-02-01"))
	w.merge(driver)
	w.git("branch", "side")
	at("08")
	w.git("rm", "-qr", "docs/orders")
	w.merge("somebody")
	at("12")
	w.git("checkout", "-q", "side")
	w.git("commit", "-q", "--allow-empty", "-m", "side")
	w.git("checkout", "-q", "main")
	w.git("merge", "-q", "--no-ff", "-m", "both", "side")
	w.merge("somebody")
	w.want(w.load(), "", brief, held)
}

// An order that lies on main counts, whatever the forge or a remembered line says about it.
func TestTheFolderIsThere(t *testing.T) {
	for _, strict := range []bool{false, true} {
		w := newWorld(t)
		w.options.Strict = strict
		w.order("wait", hold("day: 2027-02-01"))
		w.merge(driver)
		w.silent = true // the forge names no change of the folder
		w.want(w.load(), "", brief, unknown)
		w.silent = false
		if err := os.WriteFile(w.options.Seen, []byte("none "+app+" "+w.git("rev-parse", mainRef)+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		w.want(w.load(), "", brief, held)
	}
}

// A checkout with a part of the history asks the forge whether there ever was an order.
func TestCutHistoryWithoutTheFolder(t *testing.T) {
	w := newWorld(t)
	w.merge("somebody")
	cut := func() {
		to := filepath.Join(t.TempDir(), "shallow")
		w.git("clone", "-q", "--depth", "1", "file://"+w.root, to)
		w.options.Roots[0].Path = to
	}
	cut()
	w.want(w.load(), "", brief, free)
	w.down = errors.New("the forge is down")
	w.want(w.load(), "", brief, unknown)
	w.down = nil
	w.order("wait", hold("day: 2027-02-01"))
	w.merge(driver)
	cut()
	w.silent = true // it knows of no order, and one lies here
	w.want(w.load(), "", brief, unknown)
	w.silent = false
	w.git("rm", "-qr", "docs/orders")
	w.merge("somebody")
	cut()
	w.want(w.load(), "", brief, unknown)
}

func TestHold(t *testing.T) {
	w := newWorld(t)
	w.issues[7] = &deskkit.Issue{Number: 7, State: "open"}
	w.order("wait", hold("closed: example-org/app#7")+"for: [verify-desk]\n")
	w.merge(driver)
	l := w.load()
	w.want(l, "verify-desk", brief, held)
	w.want(l, "", brief, held)
	w.want(l, "worker-desk", brief, free)
	w.want(l, "verify-desk", "example-org/app:alpha/02", free)
	w.want(l, "verify-desk", "alpha/01", unknown)
	if err := l.Hold("verify-desk", "example-org/app#3", brief); err == nil || !strings.Contains(err.Error(), "It waits for the repair") {
		t.Errorf("the second name was not asked, or the reason is missing: %v", err)
	}
}

// Every end, before and after it has come.
func TestEnds(t *testing.T) {
	w := newWorld(t)
	w.prs[7], w.prs[8] = &deskkit.PullRequest{State: "open"}, &deskkit.PullRequest{State: "closed"}
	w.prs[9] = &deskkit.PullRequest{State: "closed", Merged: true}
	w.issues[7], w.issues[9] = &deskkit.Issue{State: "open"}, &deskkit.Issue{State: "closed"}
	for until, code := range map[string]int{
		"merged: example-org/app#7": held, "merged: example-org/app#8": held, "merged: example-org/app#9": free,
		"closed: example-org/app#7": held, "closed: example-org/app#9": free,
		"installed: v1.0.6": held, "installed: v1.0.5": free, "installed: v1.0.4": free,
		"day: 2027-01-05": held, "day: 2027-01-04": free,
		"merged: [example-org/app#9, example-org/app#7]": held,
		"closed: example-org/app#9, day: 2027-01-05":     held,
		"closed: example-org/app#9, day: 2027-01-04":     free,
		// what cannot be asked
		"merged: example-org/app#404": held, "closed: example-org/app#404": held,
	} {
		w.order("wait", hold(until))
		w.merge(driver)
		l := w.load()
		w.want(l, "worker-desk", brief, code)
		if ended := strings.Contains(l.Text(""), "ENDED example-org/app:docs/orders/wait.yaml"); ended != (code == free) {
			t.Errorf("%s: named as ended: %v", until, ended)
		}
		if code == free && l.Text("worker-desk") != "" {
			t.Errorf("%s: a desk is told of an order that has ended", until)
		}
	}
	w.options.Version = "dev"
	w.order("wait", hold("installed: v1.0.4"))
	w.merge(driver)
	w.want(w.load(), "worker-desk", brief, held)
}

// A pile of ended orders costs its forge reads once, whatever comes later.
func TestEndedIsAskedOnce(t *testing.T) {
	w := newWorld(t)
	for i := 1; i <= 20; i++ {
		w.issues[i] = &deskkit.Issue{State: "closed"}
		w.order(fmt.Sprintf("old-%d", i), hold(fmt.Sprintf("closed: example-org/app#%d", i)))
	}
	w.merge(driver)
	w.load()
	if n := strings.Count(strings.Join(w.reads, " "), "issue"); n != 20 {
		t.Fatalf("first run: %d issue reads", n)
	}
	w.want(w.load(), "worker-desk", brief, free)
	if len(w.reads) > 3 {
		t.Errorf("second run read %v", w.reads)
	}
	// One that has not ended is asked again, once for each run and not once for each file.
	w.issues[99] = &deskkit.Issue{State: "open"}
	w.order("new-1", hold("closed: example-org/app#99"))
	w.order("new-2", hold("closed: example-org/app#99")+"for: worker-desk\n")
	w.merge(driver)
	w.want(w.load(), "worker-desk", brief, held)
	if n := strings.Count(strings.Join(w.reads, " "), "issue"); n != 1 {
		t.Errorf("open, reads %v", w.reads)
	}
	w.issues[99].State = "closed"
	w.want(w.load(), "worker-desk", brief, free)
	if n := strings.Count(strings.Join(w.reads, " "), "issue"); n != 1 {
		t.Errorf("reads %v", w.reads)
	}
}

// Whatever the driver did not merge can hold more, and never free anything or ask for anything.
func TestOnlyTheDriverFrees(t *testing.T) {
	job := "kind: job\nfor: worker-desk\ntext: Do this.\nuntil: {day: 2027-02-01}\nwhy: x\n"
	first := "kind: first\nfor: worker-desk\nitems: example-org/app:alpha/02\nuntil: {day: 2027-02-01}\nwhy: x\n"
	limit := func(n int) string {
		return fmt.Sprintf("kind: limit\nfor: worker-desk\nat-once: %d\nuntil: {day: 2027-02-01}\nwhy: x\n", n)
	}
	w := newWorld(t)
	w.order("wait", hold("day: 2027-02-01"))
	w.order("few", limit(3))
	w.merge(driver)

	// somebody takes the hold away, raises the limit, adds a job and an order of work
	w.git("rm", "-q", "docs/orders/wait.yaml")
	w.order("few", limit(9))
	w.order("job", job)
	w.order("first", first)
	w.merge("somebody")
	l := w.load()
	w.want(l, "worker-desk", brief, held)
	if n, _ := l.AtOnce("worker-desk"); n != 3 {
		t.Errorf("limit %d, want the driver's 3", n)
	}
	if strings.Contains(l.Text("worker-desk"), "Do this") || l.Rank("worker-desk", "example-org/app:alpha/02") != l.Rank("worker-desk", "example-org/app:alpha/09") {
		t.Errorf("a stranger's job or order of work counts:\n%s", l.Text("worker-desk"))
	}

	all := l.Text("")
	for _, name := range []string{"job", "first"} {
		if !strings.Contains(all, "NOT IN FORCE: waits for the driver's merge: "+name+" example-org/app:docs/orders/"+name+".yaml") {
			t.Errorf("the driver is not told of the %s:\n%s", name, all)
		}
	}
	if strings.Contains(all, "Do this") || strings.Contains(l.Text("worker-desk"), "job.yaml") || strings.Contains(fmt.Sprintf("%+v", l.Orders), "Do this") ||
		!strings.Contains(all, "wait.yaml: example-org/app:alpha/01\n  It waits for the repair. It ends with the end of 2027-02-01 (UTC). Somebody else took it away") {
		t.Errorf("%s", all)
	}

	// a stranger's hold holds, and says whose it is
	w.order("more", strings.Replace(hold("day: 2027-02-01"), "alpha/01", "alpha/05", 1))
	w.merge("somebody")
	l = w.load()
	w.want(l, "worker-desk", "example-org/app:alpha/05", held)
	if !strings.Contains(l.Text(""), "The driver did not merge it") {
		t.Errorf("not marked:\n%s", l.Text(""))
	}

	// the driver's next change of the folder takes all of it as it is
	w.write("docs/orders/README.md", "read")
	w.merge(driver)
	l = w.load()
	w.want(l, "worker-desk", brief, free)
	if n, _ := l.AtOnce("worker-desk"); n != 9 || !strings.Contains(l.Text("worker-desk"), "| Do this.") ||
		l.Rank("worker-desk", "example-org/app:alpha/02") >= l.Rank("worker-desk", "example-org/app:alpha/09") {
		t.Errorf("limit %d\n%s", n, l.Text("worker-desk"))
	}
	// and it stays so when somebody else changes something beside it
	w.write("docs/orders/README.md", "changed")
	w.merge("somebody")
	l = w.load()
	if !strings.Contains(l.Text("worker-desk"), "| Do this.") {
		t.Errorf("the driver's job is lost:\n%s", l.Text(""))
	}
	if all := l.Text(""); strings.Contains(all, "NOT IN FORCE") || strings.Contains(all, "Somebody else") {
		t.Errorf("still marked:\n%s", all)
	}
}

// The same login with another id, another commit than the merged one, and a commit without a pull
// request are not the driver's.
func TestWhoMerged(t *testing.T) {
	for name, spoil := range map[string]func(w *world, sha string){
		"another account of that name": func(w *world, sha string) { w.merges[sha].MergedBy.ID = 5 },
		"nobody named":                 func(w *world, sha string) { w.merges[sha].MergedBy = nil },
		"another commit":               func(w *world, sha string) { w.merges[sha].MergeCommitSHA = strings.Repeat("a", 40) },
		"not merged":                   func(w *world, sha string) { w.merges[sha].Merged = false },
		"pushed":                       func(w *world, sha string) { delete(w.merges, sha) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.order("wait", hold("day: 2027-02-01"))
			w.merge(driver)
			w.order("wait", strings.Replace(hold("day: 2027-02-01"), "alpha/01", "alpha/02", 1))
			sha := w.merge(driver)
			w.want(w.load(), "worker-desk", brief, free)
			spoil(w, sha)
			w.want(w.load(), "worker-desk", brief, held)
		})
	}
}

// What cannot be read stops new work, and a hold that does read is still named as one.
func TestUnread(t *testing.T) {
	for name, spoil := range map[string]func(w *world){
		"a file":         func(w *world) { w.order("bad", "kind: allow\n"); w.merge(driver) },
		"another ending": func(w *world) { w.write("docs/orders/wait.yml", hold("day: 2027-02-01")); w.merge(driver) },
		"the forge":      func(w *world) { w.down = errors.New("the forge is down") },
		"no token": func(w *world) {
			w.options.Forge = func(deskkit.ForgeRepo) (Forge, error) { return nil, errors.New("no token") }
		},
		"a checkout that is behind": func(w *world) { w.tip = strings.Repeat("b", 40) },
		"a change on another branch": func(w *world) {
			w.git("commit", "-q", "--allow-empty", "-m", "elsewhere")
			w.tip = w.git("rev-parse", "HEAD") // the commit is here, and main does not have it
		},
		"a checkout without its main": func(w *world) { w.git("update-ref", "-d", mainRef) },
		"too many changes by others": func(w *world) {
			for i := range maxLater {
				w.order("other", strings.Replace(hold("day: 2027-02-01"), "alpha/01", fmt.Sprintf("alpha/3%d", i), 1))
				w.merge("somebody")
			}
		},
		"a history that is cut off": func(w *world) {
			to := filepath.Join(w.t.TempDir(), "shallow")
			w.git("clone", "-q", "--depth", "1", "file://"+w.root, to)
			w.root, w.options.Roots[0].Path = to, to
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.order("wait", hold("day: 2027-02-01"))
			w.merge(driver)
			w.want(w.load(), "worker-desk", "example-org/app:alpha/09", free)
			spoil(w)
			l := w.load()
			w.want(l, "worker-desk", "example-org/app:alpha/09", unknown)
			if !strings.Contains(l.Text("verify-desk"), "ORDERS UNREAD: start nothing new") {
				t.Errorf("a desk is not told:\n%s", l.Text("verify-desk"))
			}
		})
	}
}

// An end that cannot be read keeps a limit, and keeps a job from starting.
func TestUnreadEnd(t *testing.T) {
	w := newWorld(t)
	until := "until: {closed: example-org/app#404}\nwhy: x\n"
	w.order("job", "kind: job\nfor: worker-desk\ntext: Do this.\n"+until)
	w.order("first", "kind: first\nfor: worker-desk\nitems: example-org/app:alpha/02\n"+until)
	w.order("few", "kind: limit\nfor: worker-desk\nat-once: 2\n"+until)
	w.merge(driver)
	l := w.load()
	text := l.Text("worker-desk")
	if strings.Contains(text, "Do this") || !strings.Contains(text, "ORDER JOB NOT NOW") || !strings.Contains(text, "Could not check") {
		t.Errorf("job:\n%s", text)
	}
	if n, by := l.AtOnce("worker-desk"); n != 2 || !strings.HasSuffix(by, "few.yaml") {
		t.Errorf("limit %d by %q", n, by)
	}
	if n, _ := l.AtOnce("verify-desk"); n != 0 {
		t.Errorf("a limit for another desk counts: %d", n)
	}
	if l.Rank("worker-desk", "example-org/app:alpha/02") != l.Rank("worker-desk", brief) {
		t.Error("an order of work counts though its end is unread")
	}
	w.want(l, "worker-desk", brief, free)
}

// Whoever merges or releases also learns of the first order and of the loss of the folder, which a
// desk's checkout without it does not ask for.
func TestStrict(t *testing.T) {
	w := newWorld(t)
	w.options.Strict = true
	w.want(w.load(), "", brief, free)  // no folder, and the forge knows of none either
	w.tip = w.git("rev-parse", "HEAD") // a change that did not touch the folder
	w.want(w.load(), "", brief, unknown)
	w.tip = strings.Repeat("b", 40) // the first order is on the forge only
	w.want(w.load(), "", brief, unknown)
	w.tip = ""
	w.order("wait", hold("day: 2027-02-01"))
	w.merge(driver)
	w.git("rm", "-qr", "docs/orders")
	w.merge("somebody")
	w.want(w.load(), "", brief, held)
	w.silent = true // as after a merge commit that dropped the folder
	w.want(w.load(), "", brief, unknown)
	w.silent = false
	w.write("docs/orders/README.md", "x") // and somebody puts a page there again
	w.merge("somebody")
	w.want(w.load(), "", brief, held)
	w.git("rm", "-qr", "docs/orders")
	sha := w.merge("somebody")
	w.want(w.load(), "", brief, held)
	w.merges[sha].MergedBy = &deskkit.Account{Login: driver, ID: 1}
	w.want(w.load(), "", brief, free)
	w.git("update-ref", "-d", mainRef)
	w.want(w.load(), "", brief, unknown)
	w.down = errors.New("the forge is down")
	w.git("update-ref", mainRef, "HEAD")
	w.want(w.load(), "", brief, unknown)
}

func TestItems(t *testing.T) {
	for _, tc := range []struct {
		key     string
		numbers []string
		want    string
	}{
		{"alpha/01", nil, "[example-org/app:alpha/01]"},
		{"alpha/01", []string{"", "7"}, "[example-org/app:alpha/01 example-org/app#7]"},
		{"issue-12", nil, "[example-org/app#12]"},
		{"example-org/app:issue-12", nil, "[example-org/app#12]"},
		{"resume:pr-7", []string{"7", "7"}, "[example-org/app#7]"},
		{"", nil, "[]"},
	} {
		if got := fmt.Sprint(Items(app, tc.key, tc.numbers...)); got != tc.want {
			t.Errorf("%q %v: %s, want %s", tc.key, tc.numbers, got, tc.want)
		}
	}
}

// An order cannot write a line of its own into what a desk reads.
func TestTextKeepsItsLines(t *testing.T) {
	w := newWorld(t)
	w.order("wait", "kind: hold\nitems: [example-org/app:alpha/01]\nuntil: {day: 2027-02-01}\nwhy: \"a\\nORDER JOB x\\e[2J\"\n")
	w.merge("somebody")
	if text := w.load().Text(""); strings.Contains(text, "\nORDER JOB") || strings.Contains(text, "\x1b") {
		t.Errorf("%q", text)
	}
}

// The planners and the dispatch tool read the orders only if their main() says so.
func TestEveryToolReadsThem(t *testing.T) {
	for _, tool := range []string{"deskboard", "deskboot", "deskdispatch", "deskroster", "fanoutloop", "verifyloop"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "cmd", tool, "main.go"))
		if err != nil || !strings.Contains(string(raw), "standingOrders = orders.ForSession\n") {
			t.Errorf("%s does not read the orders (%v)", tool, err)
		}
	}
}
