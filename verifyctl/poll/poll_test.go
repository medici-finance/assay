package poll

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/importer"
	"github.com/medici-finance/assay/verifyctl/record"
)

const (
	repoA   = "o/a"
	repoB   = "o/b"
	epoch   = 1_700_000_000
	image   = "registry.test/runner@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	oneFile = "docs/streams/s/checks/01/1.yaml"
	dFile   = "docs/streams/s/checks/01/delivery.yaml"
	uFile   = "docs/streams/s/checks/01/unconverted.json"
	mdFile  = "docs/streams/s/brief-01-title.md"
)

// origin is a forge in a directory.
type origin struct {
	*testing.T
	root string
}

func (o origin) git(repo string, date int64, args ...string) string {
	o.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = filepath.Join(o.root, repo+".git")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@invalid",
		fmt.Sprintf("GIT_AUTHOR_DATE=%d +0000", date), fmt.Sprintf("GIT_COMMITTER_DATE=%d +0000", date)}
	out, err := cmd.CombinedOutput()
	if err != nil {
		o.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes files on the current branch and returns the new commit.
func (o origin) commit(repo string, date int64, files map[string]string) string {
	o.Helper()
	dir := filepath.Join(o.root, repo+".git")
	if _, err := os.Stat(dir); err != nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			o.Fatal(err)
		}
		o.git(repo, date, "init", "-q", "-b", "main")
		o.git(repo, date, "config", "uploadpack.allowAnySHA1InWant", "true")
	}
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
			o.Fatal(err)
		}
	}
	o.git(repo, date, "add", "-A")
	o.git(repo, date, "commit", "-q", "--allow-empty", "-m", "c")
	return o.git(repo, date, "rev-parse", "HEAD")
}

// checkYAML is the check for a row that runs x (y in row 2) and wants exit 0.
func checkYAML(repo, id string, edits ...string) string {
	_, row, _ := strings.Cut(id, "#")
	command := "x"
	if row == "2" {
		command = "y"
	}
	digests, err := importer.RowDigests(md(row + "|`" + command + "`|exit 0"))
	if err != nil {
		panic(err)
	}
	y := `apiVersion: assay.dev/check/v1
id: ` + id + `
lane: offline
image: runner
sources:
  - {repo: ` + repo + `, at: subject, path: /src/` + repo[2:] + `}
run: {argv: ['` + command + `'], timeout: 60s}
expect: {exit: 0}
discriminates: base
triggers: ["src/**"]
row-digest: ` + digests[row] + `
`
	for i := 0; i < len(edits); i += 2 {
		y = strings.Replace(y, edits[i], edits[i+1], 1)
	}
	return y
}

// md is a brief whose Verify table has these rows, each "number|command|expectation".
func md(rows ...string) string {
	return "---\nbrief: s/01\n---\n# T\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| " + strings.Join(rows, " |\n| ") + " |\n\n## Evidence\n"
}

// converted makes a check as import does.
func converted(row string, edits ...string) string {
	y := checkYAML(repoA, "s/01#"+row)
	_, digest, _ := strings.Cut(strings.TrimSpace(y), "row-digest: ")
	return checkYAML(repoA, "s/01#"+row, append([]string{"triggers:", "converted-from: '" + importer.Origin(mdFile, row, digest) + "'\ntriggers:"}, edits...)...)
}

func deliveryYAML(base, head string) string {
	return "apiVersion: " + importer.DeliveryAPIVersion + "\nbase: " + base + "\nhead: " + head + "\n"
}

// world is a forge, a cluster and a record store, with a poller that is made anew for
// every poll, as after a restart. Only the mirror directory lives on.
type world struct {
	origin
	c          client.Client
	mirror     string
	repos      []string
	now        time.Time
	records    []record.Statement
	recordsErr error
	// whileReading runs once, after the records were read.
	whileReading func()
	maxOpen      int
	repeat       time.Duration
	fail         func(op string, o client.Object) error // before an API call
	after        func(o client.Object) error            // after a creation took effect
	base, head   string
}

func newWorld(t *testing.T) *world {
	w := &world{origin: origin{t, t.TempDir()}, mirror: t.TempDir(), repos: []string{repoA}, now: time.Unix(1_800_000_000, 0), maxOpen: 100}
	s := runtime.NewScheme()
	_ = v1alpha1.AddToScheme(s)
	w.c = fake.NewClientBuilder().WithScheme(s).WithStatusSubresource(&v1alpha1.VerifyRun{}).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			if w.fail != nil {
				if err := w.fail("create", o); err != nil {
					return err
				}
			}
			o.SetCreationTimestamp(metav1.Time{Time: w.now})
			if err := c.Create(ctx, o, opts...); err != nil {
				return err
			}
			if w.after != nil {
				return w.after(o)
			}
			return nil
		},
		List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			if w.fail != nil {
				if err := w.fail("list", nil); err != nil {
					return err
				}
			}
			return c.List(ctx, l, opts...)
		},
	}).Build()
	return w
}

// delivered is a world with one delivered check.
func delivered(t *testing.T, edits ...string) *world {
	w := newWorld(t)
	w.base = w.commit(repoA, epoch, map[string]string{"src/a.go": "1", "README": "1"})
	w.head = w.commit(repoA, epoch+10, map[string]string{"src/a.go": "2"})
	w.commit(repoA, epoch+20, map[string]string{oneFile: checkYAML(repoA, "s/01#1", edits...), dFile: deliveryYAML(w.base, w.head), mdFile: md("1|`x`|exit 0", "2|`y`|exit 0")})
	return w
}

func (w *world) tip(repo string) string { return w.git(repo, epoch, "rev-parse", "main") }

func (w *world) poll() ([]*Report, error) {
	p := &Poller{Client: w.c, Namespace: "checks", Forge: &Forge{Dir: w.mirror, BaseURL: w.root}, Repos: w.repos, Images: map[string]string{"runner": image},
		Records: func() ([]record.Statement, error) {
			got := w.records
			if f := w.whileReading; f != nil {
				w.whileReading = nil
				f()
			}
			return got, w.recordsErr
		},
		MaxOpen: w.maxOpen, Sweep: 24 * time.Hour, Repeat: w.repeat, Pause: time.Hour, Now: func() time.Time { return w.now }}
	return p.Poll(context.Background())
}

// look polls and fails the test on any error.
func (w *world) look() []*Report {
	w.Helper()
	r, err := w.poll()
	if err != nil {
		w.Fatal(err)
	}
	return r
}

func (w *world) runs() []v1alpha1.VerifyRun {
	l := &v1alpha1.VerifyRunList{}
	fail := w.fail
	w.fail = nil
	if err := w.c.List(context.Background(), l); err != nil {
		w.Fatal(err)
	}
	w.fail = fail
	return l.Items
}

// says is the run list in short: purpose, short commit, attempt.
func (w *world) says(runs ...string) {
	w.Helper()
	var got []string
	for _, r := range w.runs() {
		got = append(got, line(r.Spec.Purpose, r.Spec.Sources[0].Commit, r.Spec.Attempt))
	}
	slices.Sort(got)
	slices.Sort(runs)
	if !slices.Equal(got, runs) {
		w.Fatalf("runs are\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(runs, "\n  "))
	}
}

func line(p credit.Purpose, commit string, attempt int32) string {
	return fmt.Sprintf("%s %s %d", p, commit[:8], attempt)
}

// end concludes every open run: at the base with FAIL, on main with o. Like the
// controller it writes a record, and leaves INFRA and INPUT held.
func (w *world) end(o credit.Outcome) {
	w.Helper()
	for _, r := range w.runs() {
		if r.Status.Phase == "" {
			if r.Spec.Purpose.AtBase() {
				w.conclude(r, credit.Fail)
			} else {
				w.conclude(r, o)
			}
		}
	}
}

func (w *world) conclude(r v1alpha1.VerifyRun, o credit.Outcome) {
	w.Helper()
	r.Status.Phase, r.Status.Outcome = v1alpha1.PhaseDone, o
	switch o {
	case credit.Infra:
		r.Status.Phase = v1alpha1.PhaseHeld
		r.Status.Conditions = []metav1.Condition{{Type: v1alpha1.ConditionHeld, Status: metav1.ConditionTrue, LastTransitionTime: metav1.Time{Time: w.now}}}
	case credit.Input:
		r.Status.Phase, r.Status.NotBefore = v1alpha1.PhaseHeld, &metav1.Time{Time: w.now.Add(time.Minute)}
	}
	r.Status.RecordDigest = fmt.Sprintf("record %d", len(w.records))
	if err := w.c.Status().Update(context.Background(), &r); err != nil {
		w.Fatal(err)
	}
	s := r.Spec
	res := record.Result{CheckID: s.Check.ID, SpecDigest: s.SpecDigest, Image: s.Image, Purpose: s.Purpose, DeliveryBase: s.Delivery.Base, DeliveryHead: s.Delivery.Head,
		SubjectCommit: s.Sources[0].Commit, Outcome: o, Attempt: s.Attempt, Run: record.Object{Name: r.Name}, StartedAt: r.CreationTimestamp.UTC().Format(time.RFC3339)}
	var subjects []record.Subject
	for _, src := range s.Sources {
		subjects = append(subjects, record.Subject{Name: "git:" + src.Repo, Digest: map[string]string{"gitCommit": src.Commit}})
	}
	st := record.New(res, subjects)
	st.Digest = r.Status.RecordDigest
	w.records = append(w.records, st)
}

// state is about the check s/01#1 alone.
func (w *world) state(want credit.State) {
	w.Helper()
	for _, c := range w.look()[0].Checks {
		if c.Check == "s/01#1" && c.State != want {
			w.Fatalf("the check is %s (%s), want %s", c.State, c.Reason, want)
		} else if c.Check == "s/01#1" {
			return
		}
	}
	w.Fatal("the check is not reported")
}

func TestFindsWorkOnce(t *testing.T) {
	w := delivered(t)
	first := w.tip(repoA)
	both := []string{line(credit.Postmerge, first, 0), line(credit.PostmergeBase, w.base, 0)}
	w.look()
	w.says(both...)
	for _, r := range w.runs() {
		if r.Spec.Image != image || r.Spec.Delivery != (v1alpha1.Delivery{Base: w.base, Head: w.head}) || r.Status.Phase != "" {
			t.Errorf("run is not as declared: %+v", r.Spec)
		}
	}
	w.look()
	w.says(both...) // still open
	w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	w.look()
	w.says(both...) // main moved, but the check still has an unfinished run
	w.end(credit.Pass)
	w.git(repoA, epoch+30, "reset", "-q", "--hard", first)
	w.look()
	w.says(both...)
	w.state(credit.Verified)
}

func TestConvertedAndGuardChecks(t *testing.T) {
	w := delivered(t)
	w.commit(repoA, epoch+20, map[string]string{oneFile: converted("1")})
	w.look()
	w.says(line(credit.BackfillMain, w.tip(repoA), 0), line(credit.BackfillBase, w.base, 0))
	w.end(credit.Pass)
	w.state(credit.Verified)

	w = delivered(t, "discriminates: base", "discriminates: guard\nguardReason: kept")
	w.look()
	w.says(line(credit.Postmerge, w.tip(repoA), 0))
	w.end(credit.Pass)
	w.state(credit.Verified)

	w = delivered(t)
	w.commit(repoA, epoch+30, map[string]string{oneFile: converted("1"), dFile: "apiVersion: " + importer.DeliveryAPIVersion + "\nhead: " + w.head + "\n"})
	w.look()
	w.says(line(credit.BackfillMain, w.tip(repoA), 0))
	w.end(credit.Pass)
	w.state(credit.BaseMissing)
}

func TestUndeliveredIsNotRun(t *testing.T) {
	w := newWorld(t)
	w.commit(repoA, epoch, map[string]string{oneFile: checkYAML(repoA, "s/01#1")})
	if r := w.look()[0]; r.Undelivered != 1 || r.Wanted != 0 {
		t.Errorf("%+v", r)
	}
	w.says()
}

// A poller killed before or after any creation leaves nothing that the next one does not
// finish, and the set of runs is the same as without the crash.
func TestKilledAtAnyCreation(t *testing.T) {
	boom := errors.New("killed")
	for at := 1; at <= 4; at++ {
		for _, took := range []bool{false, true} {
			w := delivered(t)
			second := strings.ReplaceAll(oneFile, "1.yaml", "2.yaml")
			w.commit(repoA, epoch+30, map[string]string{second: checkYAML(repoA, "s/01#2")})
			n := 0
			trip := func(yes bool) error {
				if yes {
					if n++; n == at {
						return boom
					}
				}
				return nil
			}
			w.fail = func(op string, _ client.Object) error { return trip(op == "create" && !took) }
			w.after = func(client.Object) error { return trip(took) }
			if _, err := w.poll(); !errors.Is(err, boom) {
				t.Fatalf("poll %d: %v", at, err)
			}
			w.look()
			w.look()
			m, p, b := w.tip(repoA), credit.Postmerge, credit.PostmergeBase
			w.says(line(p, m, 0), line(p, m, 0), line(b, w.base, 0), line(b, w.base, 0))
		}
	}
}

// A second poller that lists the cluster before the first one's runs appear repeats
// creations that the API server refuses.
func TestLateViewCreatesNothingTwice(t *testing.T) {
	w := delivered(t)
	w.look()
	before := w.runs()
	stale := interceptor.NewClient(w.c.(client.WithWatch), interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error { return nil }})
	real := w.c
	w.c = stale
	w.look()
	w.c = real
	if after := w.runs(); len(after) != len(before) {
		t.Errorf("%d runs became %d", len(before), len(after))
	}
}

// A run whose object is gone is known from its record.
func TestDeletedRunIsNotRepeated(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Pass)
	for _, r := range w.runs() {
		_ = w.c.Delete(context.Background(), &r)
	}
	w.look()
	w.says()
}

func TestKilledGitLeavesALock(t *testing.T) {
	w := delivered(t)
	w.look()
	dir := filepath.Join(w.mirror, repoA+".git")
	for _, l := range []string{"refs/verify/main.lock", "packed-refs.lock", "config.lock", "HEAD.lock"} {
		if err := os.WriteFile(filepath.Join(dir, l), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w.end(credit.Pass)
	w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	w.look()
	if n := len(w.runs()); n != 3 {
		t.Errorf("%d runs", n)
	}
	if err := os.RemoveAll(w.mirror); err != nil {
		t.Fatal(err)
	}
	w.look()
	if n := len(w.runs()); n != 3 {
		t.Errorf("%d runs after the mirror was lost", n)
	}
}

func TestCouldNotLookIsNeverNothingToDo(t *testing.T) {
	down := errors.New("down")
	hide := func(w *world, repo string) func() {
		d := filepath.Join(w.root, repo+".git")
		if err := os.Rename(d, d+".away"); err != nil {
			t.Fatal(err)
		}
		return func() { _ = os.Rename(d+".away", d) }
	}
	t.Run("repository", func(t *testing.T) {
		w := delivered(t)
		w.repos = []string{repoB, repoA}
		w.commit(repoB, epoch, map[string]string{"x": "1"})
		w.look()
		n := len(w.runs())
		w.end(credit.Pass)
		w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
		back := hide(w, repoA)
		r, err := w.poll()
		if err == nil || !strings.Contains(err.Error(), "could not look at o/a") || r[0].Error == "" || r[0].Main != "" || r[1].Error != "" {
			t.Fatalf("%v %+v %+v", err, r[0], r[1])
		}
		if len(w.runs()) != n {
			t.Error("an old mirror was used as today's main")
		}
		back()
		w.look()
		if len(w.runs()) != n+1 {
			t.Error("the work was not found once the repository was back")
		}
	})
	t.Run("one repository down, the other searched", func(t *testing.T) {
		w := delivered(t)
		w.repos = []string{"o/none", repoA}
		if _, err := w.poll(); err == nil {
			t.Error("no error")
		}
		if len(w.runs()) != 2 {
			t.Error("the reachable repository was not searched")
		}
	})
	t.Run("records", func(t *testing.T) {
		w := delivered(t)
		w.recordsErr = down
		if r, err := w.poll(); !errors.Is(err, down) || r != nil || len(w.runs()) != 0 {
			t.Errorf("%v %v", r, err)
		}
	})
	t.Run("cluster", func(t *testing.T) {
		w := delivered(t)
		w.fail = func(op string, _ client.Object) error {
			if op == "list" {
				return down
			}
			return nil
		}
		if r, err := w.poll(); !errors.Is(err, down) || r != nil || len(w.runs()) != 0 {
			t.Errorf("%v %v", r, err)
		}
	})
	t.Run("no main branch", func(t *testing.T) {
		w := delivered(t)
		w.git(repoA, epoch, "branch", "-m", "main", "trunk")
		if r, err := w.poll(); err == nil || r[0].Error == "" {
			t.Error("a repository without main was taken for one without work")
		}
	})
}

func TestForcePushedMain(t *testing.T) {
	for name, o := range map[string]credit.Outcome{"open": "", "passed": credit.Pass, "failed": credit.Fail, "commit gone": credit.Input} {
		t.Run(name, func(t *testing.T) {
			w := delivered(t)
			w.look()
			lost := w.tip(repoA)
			if o != "" {
				w.end(o)
			}
			w.git(repoA, epoch, "reset", "-q", "--hard", w.head)
			w.commit(repoA, epoch+40, map[string]string{oneFile: checkYAML(repoA, "s/01#1"), dFile: deliveryYAML(w.base, w.head), mdFile: md("1|`x`|exit 0"), "README": "rewritten"})
			w.look()
			w.look()
			w.says(line(credit.Postmerge, lost, 0), line(credit.Postmerge, w.tip(repoA), 0), line(credit.PostmergeBase, w.base, 0))
			if o == credit.Pass {
				w.state(credit.NotVerified) // that PASS is not on main any more
			}
			w.end(credit.Pass)
			w.state(credit.Verified)
		})
	}
}

// A forge replica that lags shows an older main. That is not a reason to run there.
func TestMainThatGoesBackIsWaitedFor(t *testing.T) {
	w := delivered(t)
	w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	w.look()
	w.end(credit.Fail)
	n := len(w.runs())
	w.git(repoA, epoch, "reset", "-q", "--hard", "HEAD~1")
	w.now = w.now.Add(48 * time.Hour)
	w.look()
	if len(w.runs()) != n {
		t.Error("ran at a main older than one already seen")
	}
}

func TestMissingBaseCommit(t *testing.T) {
	w := delivered(t)
	gone := strings.Repeat("d", 40)
	w.commit(repoA, epoch+30, map[string]string{dFile: deliveryYAML(gone, w.head)})
	want := "INPUT: the subject commit " + gone + " is not in the history of o/a's main"
	for range 2 {
		if r := w.look()[0]; r.Refused["s/01#1 postmerge-base"] != want || !strings.Contains(r.Briefs["s/01"].Reason, want) {
			t.Errorf("refused %v, the brief says %+v", r.Refused, r.Briefs["s/01"])
		}
		w.says(line(credit.Postmerge, w.tip(repoA), 0))
		w.end(credit.Pass)
		w.now = w.now.Add(30 * 24 * time.Hour)
	}
	w.state(credit.NotVerified)
}

// fork puts a commit into the repository that no branch or tag of it has. The forge serves
// it to whoever names it, as it does with the commits of a pull request from a fork.
func (w *world) fork(repo string, files map[string]string) string {
	w.Helper()
	w.git(repo, epoch, "checkout", "-q", "-b", "fork")
	commit := w.commit(repo, epoch+5, files)
	w.git(repo, epoch, "checkout", "-q", "main")
	w.git(repo, epoch, "branch", "-q", "-D", "fork")
	return commit
}

func TestDeliveryFromAForkIsRefused(t *testing.T) {
	t.Run("base", func(t *testing.T) {
		w := delivered(t)
		w.look()
		w.end(credit.Pass)
		w.state(credit.Verified)
		fork := w.fork(repoA, map[string]string{"src/a.go": "broken on purpose"})
		w.commit(repoA, epoch+30, map[string]string{dFile: deliveryYAML(fork, w.head)})
		r := w.look()[0]
		if why := r.Refused["s/01#1 postmerge-base"]; !strings.Contains(why, fork+" is not in the history of o/a's main") {
			t.Errorf("refused %v", r.Refused)
		}
		w.end(credit.Pass)
		w.state(credit.NotVerified)
		// Not even when a FAIL there is already on record.
		again := w.runs()[0]
		for _, o := range w.runs() {
			if o.Spec.Purpose.AtBase() {
				again = o
			}
		}
		again.Name, again.ResourceVersion, again.Status = "by-hand", "", v1alpha1.VerifyRunStatus{}
		again.Spec.Sources[0].Commit, again.Spec.Delivery.Base = fork, fork
		if err := w.c.Create(context.Background(), &again); err != nil {
			t.Fatal(err)
		}
		w.conclude(again, credit.Fail)
		w.state(credit.NotVerified)
	})
	t.Run("head", func(t *testing.T) {
		w := delivered(t)
		fork := w.fork(repoA, map[string]string{"src/a.go": "x"})
		w.commit(repoA, epoch+30, map[string]string{dFile: deliveryYAML(w.base, fork)})
		if r := w.look()[0]; !strings.Contains(r.Refused[dFile], fork+" is not in the history of o/a's main") {
			t.Errorf("refused %v", r.Refused)
		}
		w.says()
		w.state(credit.NotVerified)
	})
}

// Without the record of the FAIL the check would be verified again.
func TestLostRecordIsNoticed(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Pass)
	w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	w.look()
	w.end(credit.Fail)
	w.state(credit.Stale)
	all := w.records
	for _, left := range [][]record.Statement{all[:len(all)-1], nil} {
		w.records = left
		if r, err := w.poll(); err == nil || r != nil || !strings.Contains(err.Error(), "names record "+all[len(all)-1].Digest+", which is not in the store") {
			t.Errorf("with %d of %d records: %v %v", len(left), len(all), r, err)
		}
	}
	w.records = all
	w.look()
}

// A run that ends while the poller looks is no lost record.
func TestRunEndsWhileThePollerLooks(t *testing.T) {
	w := delivered(t)
	w.look()
	w.whileReading = func() { w.end(credit.Pass) }
	w.look()
}

func TestLimitAndPriority(t *testing.T) {
	w := newWorld(t)
	w.base = w.commit(repoA, epoch, map[string]string{"src/a.go": "1"})
	w.head = w.commit(repoA, epoch+10, map[string]string{"src/a.go": "2"})
	file := func(nn string) string { return "docs/streams/s/checks/" + nn + "/" }
	w.commit(repoA, epoch+20, map[string]string{
		file("01") + "1.yaml": converted("1"), file("01") + "delivery.yaml": deliveryYAML(w.base, w.head),
		file("02") + "1.yaml": checkYAML(repoA, "s/02#1"), file("02") + "delivery.yaml": deliveryYAML(w.base, w.head),
		mdFile: md("1|`x`|exit 0"), strings.ReplaceAll(mdFile, "01", "02"): md("1|`x`|exit 0")})
	order := func() (got []string) {
		for _, r := range w.runs() {
			got = append(got, r.Spec.Check.ID+" "+string(r.Spec.Purpose))
		}
		slices.Sort(got)
		return got
	}
	w.maxOpen = 1
	for _, want := range [][]string{
		{"s/02#1 postmerge"},
		{"s/02#1 postmerge", "s/02#1 postmerge-base"},
		{"s/01#1 backfill-main", "s/02#1 postmerge", "s/02#1 postmerge-base"},
		{"s/01#1 backfill-base", "s/01#1 backfill-main", "s/02#1 postmerge", "s/02#1 postmerge-base"},
	} {
		w.look()
		w.look() // no room until the run ends
		if got := order(); !slices.Equal(got, want) {
			t.Fatalf("runs are %v, want %v", got, want)
		}
		w.end(credit.Pass)
	}
	// Drift goes before the backfill that is still wanted, and a rerun that settles a
	// contradiction before other drift.
	a, b := want{item: item{check: v1alpha1.Check{ID: "a"}}, purpose: credit.Drift}, want{item: item{check: v1alpha1.Check{ID: "b"}}, purpose: credit.Drift, again: &v1alpha1.VerifyRunSpec{}}
	c, d := want{purpose: credit.BackfillMain}, want{purpose: credit.PostmergeBase}
	got := []want{c, a, b, d}
	slices.SortFunc(got, inOrder)
	if got[0].purpose != d.purpose || got[1].again == nil || got[2].item.check.ID != "a" || got[3].purpose != c.purpose {
		t.Errorf("order: %+v", got)
	}
}

// During an outage the backlog must wait, not turn INFRA one run after another.
func TestOutageDoesNotBurnTheBacklog(t *testing.T) {
	w := delivered(t)
	w.maxOpen = 1
	w.look()
	w.end(credit.Infra)
	w.look()
	if n := len(w.runs()); n != 1 {
		t.Fatalf("%d runs while the infrastructure is down", n)
	}
	w.now = w.now.Add(61 * time.Minute)
	w.look()
	w.says(line(credit.Postmerge, w.tip(repoA), 0), line(credit.PostmergeBase, w.base, 0))
	w.end(credit.Infra)
	// Nothing answered on main: it is tried again after a sweep, as another attempt.
	w.now = w.now.Add(25 * time.Hour)
	w.maxOpen = 5
	w.look()
	w.says(line(credit.Postmerge, w.tip(repoA), 0), line(credit.Postmerge, w.tip(repoA), 1), line(credit.PostmergeBase, w.base, 0))
}

func TestSpecOutcomeWaitsForANewSpec(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Spec)
	w.now = w.now.Add(72 * time.Hour)
	w.look()
	if n := len(w.runs()); n != 2 {
		t.Fatalf("%d runs of a refused spec", n)
	}
	w.commit(repoA, epoch+30, map[string]string{oneFile: checkYAML(repoA, "s/01#1", "60s", "61s")})
	w.look()
	if n := len(w.runs()); n != 4 {
		t.Errorf("%d runs after the spec was corrected", n)
	}
}

func TestDriftOnMain(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Pass)
	want := []string{line(credit.Postmerge, w.tip(repoA), 0), line(credit.PostmergeBase, w.base, 0)}
	w.commit(repoA, epoch+30, map[string]string{"README": "2"})
	w.look()
	w.says(want...) // no trigger was touched
	w.commit(repoA, epoch+40, map[string]string{"src/deep/b.go": "1"})
	w.look()
	want = append(want, line(credit.Drift, w.tip(repoA), 0))
	w.says(want...)
	w.end(credit.Pass)
	w.now = w.now.Add(25 * time.Hour)
	w.look()
	w.says(want...) // the same inputs again would tell nothing
	proven := w.tip(repoA)
	w.commit(repoA, epoch+50, map[string]string{"README": "3"})
	w.now = w.now.Add(30 * 24 * time.Hour)
	says := func(aged bool) {
		t.Helper()
		w.state(credit.Verified)
		r := w.look()[0]
		why := r.Checks[0].Reason
		if strings.Contains(why, notRepeated) != aged || aged && !strings.Contains(why, "last passed at "+proven) {
			t.Errorf("repeat %s: the check says %q", w.repeat, why)
		}
	}
	says(true)
	w.says(want...) // proven, and no repeat was asked for
	w.repeat = 24 * time.Hour
	w.look()
	want = append(want, line(credit.Drift, w.tip(repoA), 0))
	w.says(want...)
	w.end(credit.Pass)
	says(false)
	w.says(want...)
}

// withPin is a delivered check that reads o/b at the commit in pin.txt, and another commit of o/b.
func withPin(t *testing.T, triggers string) (w *world, other string) {
	w = newWorld(t)
	b1 := w.commit("o/b", epoch-100, map[string]string{"x": "1"})
	other = w.commit("o/b", epoch-90, map[string]string{"x": "2"})
	w.base = w.commit(repoA, epoch, map[string]string{"src/a.go": "1", "pin.txt": "o/b " + b1 + "\n"})
	w.head = w.commit(repoA, epoch+10, map[string]string{"src/a.go": "2"})
	y := checkYAML(repoA, "s/01#1", `triggers: ["src/**"]`, triggers, "run: {argv", "  - {repo: o/b, at: 'pin:pin.txt', path: /src/b}\nrun: {argv")
	w.commit(repoA, epoch+20, map[string]string{oneFile: y, dFile: deliveryYAML(w.base, w.head), mdFile: md("1|`x`|exit 0", "2|`y`|exit 0")})
	return w, other
}

// A changed pin makes a proven check run again whether or not it names triggers. Imported ones
// name none.
func TestChangedPinRunsAgain(t *testing.T) {
	for name, trig := range map[string]string{"with": `triggers: ["src/**"]`, "without": "triggers: []"} {
		w, b2 := withPin(t, trig)
		w.look()
		w.end(credit.Pass)
		w.look()
		n := len(w.runs())
		w.commit(repoA, epoch+30, map[string]string{"README": "2"})
		w.now = w.now.Add(30 * 24 * time.Hour)
		if w.look(); len(w.runs()) != n {
			t.Errorf("%s triggers: nothing it reads changed and it runs", name)
		}
		w.commit(repoA, epoch+40, map[string]string{"pin.txt": "o/b " + b2 + "\n"})
		if w.look(); len(w.runs()) == n {
			t.Errorf("%s triggers: the pin changed and nothing runs", name)
		}
	}
}

// A run after the PASS that gave no answer is named: age is not why the PASS is old.
func TestOwedRunIsNamed(t *testing.T) {
	w := delivered(t)
	w.commit(repoA, epoch+25, map[string]string{mdFile: md("1|`x`|exit 0")})
	w.look()
	w.end(credit.Infra) // before the PASS, so nothing is owed for it
	w.now = w.now.Add(25 * time.Hour)
	w.look()
	w.end(credit.Pass)
	owed := func(at string) {
		t.Helper()
		w.state(credit.Verified)
		r := w.look()[0]
		if got := strings.Contains(r.Checks[0].Reason, "owed since "+at); got != (at != "") || strings.Contains(r.Briefs["s/01"].Reason, "owed") != got {
			t.Errorf("owed since %q: the check says %q, the brief %q", at, r.Checks[0].Reason, r.Briefs["s/01"].Reason)
		}
	}
	owed("")
	touched := w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	w.look()
	w.end(credit.Spec)
	owed(touched)
	w.commit(repoA, epoch+40, map[string]string{"src/a.go": "4"})
	w.now = w.now.Add(25 * time.Hour)
	owed(touched)
}

// Leaving proven checks alone may not leave one alone that is not proven yet.
func TestUnprovenCheckIsTriedAgain(t *testing.T) {
	for _, o := range []credit.Outcome{credit.Fail, credit.Infra} {
		w := delivered(t)
		w.look()
		w.end(o)
		w.state(credit.NotVerified)
		w.commit(repoA, epoch+30, map[string]string{"README": "2"})
		w.now = w.now.Add(25 * time.Hour)
		n := len(w.runs())
		w.look()
		if len(w.runs()) == n {
			t.Errorf("%s: not tried again", o)
		}
		for range credit.StableRuns {
			w.end(credit.Pass)
			w.look()
		}
		w.state(credit.Verified)
	}
}

func TestLaterFailIsRepeatedAndThenBelieved(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Pass)
	want := []string{line(credit.Postmerge, w.tip(repoA), 0), line(credit.PostmergeBase, w.base, 0)}
	w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	bad := w.tip(repoA)
	for i := range int32(5) {
		w.look()
		want = append(want, line(credit.Drift, bad, i))
		w.says(want...)
		w.end(credit.Fail)
		if i == 0 {
			w.state(credit.Stale) // from the first FAIL on, not only once it is confirmed
		}
	}
	w.look()
	w.says(want...) // five agree
	// The next day it still fails: nothing contradicts, so nothing is repeated.
	w.commit(repoA, epoch+40, map[string]string{"README": "2"})
	w.now = w.now.Add(25 * time.Hour)
	w.look()
	w.end(credit.Fail)
	w.look()
	want = append(want, line(credit.Drift, w.tip(repoA), 0))
	w.says(want...)
	w.state(credit.Stale)
	// A fix that touches a trigger is believed at once.
	w.commit(repoA, epoch+50, map[string]string{"src/a.go": "4"})
	w.look()
	w.end(credit.Pass)
	w.look()
	want = append(want, line(credit.Drift, w.tip(repoA), 0))
	w.says(want...)
	w.state(credit.Verified)
}

func TestContradictionEndsUnstable(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Pass)
	w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	w.look()
	w.end(credit.Fail)
	w.look()
	w.end(credit.Unstable) // what the controller makes of a PASS beside that FAIL
	n := len(w.runs())
	w.state(credit.Quarantined)
	// Neither time nor an unrelated change repeats it.
	w.commit(repoA, epoch+40, map[string]string{"README": "2"})
	w.now = w.now.Add(48 * time.Hour)
	w.look()
	if len(w.runs()) != n {
		t.Fatal("an unstable check was swept")
	}
	// A change it depends on gives it five runs to clear itself.
	w.commit(repoA, epoch+50, map[string]string{"src/a.go": "4"})
	for i := range 5 {
		w.look()
		if len(w.runs()) != n+i+1 {
			t.Fatalf("%d runs, want %d", len(w.runs()), n+i+1)
		}
		w.state(credit.Quarantined)
		w.end(credit.Pass)
	}
	w.state(credit.Verified)
	w.look()
	if len(w.runs()) != n+5 {
		t.Error("more than five runs")
	}
}

// A FAIL that goes away although nothing the check depends on changed is as suspicious
// as one that appears.
func TestPassWithoutAFixIsRepeated(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Fail)
	w.commit(repoA, epoch+30, map[string]string{"README": "2"})
	w.now = w.now.Add(25 * time.Hour)
	for range 7 {
		w.look()
		w.end(credit.Pass)
	}
	at := 0
	for _, r := range w.runs() {
		if r.Spec.Sources[0].Commit == w.tip(repoA) {
			at++
		}
	}
	if at != 5 {
		t.Errorf("%d runs at the commit where it suddenly passed, want 5", at)
	}
}

// Without triggers nobody can tell whether the PASS has a cause, so it is not doubted.
func TestPassWithoutTriggersIsBelieved(t *testing.T) {
	w, _ := withPin(t, "triggers: []")
	w.look()
	w.end(credit.Fail)
	w.commit(repoA, epoch+30, map[string]string{"README": "2"})
	w.now = w.now.Add(25 * time.Hour)
	n := len(w.runs())
	for range 3 {
		w.look()
		w.end(credit.Pass)
	}
	if got := len(w.runs()) - n; got != 1 {
		t.Errorf("%d runs after the FAIL, want 1", got)
	}
	w.state(credit.Verified)
}

// An infrastructure failure in the middle of the repeats does not end them.
func TestRepeatsSurviveInfra(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Pass)
	w.commit(repoA, epoch+30, map[string]string{"src/a.go": "3"})
	bad := w.tip(repoA)
	w.look()
	w.end(credit.Fail)
	w.look()
	w.end(credit.Infra)
	w.commit(repoA, epoch+40, map[string]string{"README": "2"})
	w.now = w.now.Add(25 * time.Hour)
	w.look()
	runs := w.runs()
	if !slices.ContainsFunc(runs, func(r v1alpha1.VerifyRun) bool { return r.Spec.Sources[0].Commit == bad && r.Spec.Attempt == 2 }) {
		t.Error("the FAIL was never repeated")
	}
}
