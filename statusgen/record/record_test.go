package record

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const one = fact.ID("demo/01")

var noon = time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)

func brief(num string) string {
	return `---
schema: brief-v2
brief: c:self:demo:` + num + `
title: Title | ` + num + `
wave: 1
effort: S
gate: model
---
# Brief

## Verify

| # | Command | Expect | Class |
|---|---|---|---|
| 1 | ` + "`grep -c 'x \\| y' a.go`" + ` | exit 0 | check:ci |

## Evidence

Notes.

## After
`
}

func readmeText(rows ...string) string {
	return "---\nstream: demo\nstatus: active\nboard: generated\n---\n# Demo\n\n<!-- statusgen:briefs:begin -->\n" +
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed | Landed |\n|---|---|---|---|---|---|---|---|\n" +
		strings.Join(rows, "\n") + "\n<!-- statusgen:briefs:end -->\n\nProse stays.\n"
}

func row(num, status, verified, reviewed string) string {
	return "| " + num + " | [T](brief-" + num + "-a.md) | 1 | S | " + status + " | " + verified + " | " + reviewed + " | note |"
}

type repo struct {
	*testing.T
	dir string
}

// demo is a stream of two briefs; native ones have a records directory.
func demo(t *testing.T, native bool, rows ...string) repo {
	r := repo{t, t.TempDir()}
	if rows == nil {
		rows = []string{row("01", "in-progress", "—", "—"), row("02", "todo", "—", "—")}
	}
	r.write("docs/streams/demo/README.md", readmeText(rows...))
	r.write("docs/streams/demo/brief-01-a.md", brief("01"))
	r.write("docs/streams/demo/brief-02-a.md", brief("02"))
	if native {
		for _, n := range []string{"01", "02"} {
			r.write("docs/streams/demo/records/"+n+"/import.jsonl",
				`{"v":1,"kind":"state","brief":"demo/`+n+`","at":"2030-01-01T00:00:00Z","by":{},"basis":"imported","state":{"to":"in-progress"}}`+"\n")
		}
	}
	return r
}

func (r repo) write(p, text string) {
	r.Helper()
	p = filepath.Join(r.dir, p)
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
		r.Fatal(err)
	}
}

func (r repo) read(p string) string {
	r.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, p))
	if err != nil {
		r.Fatal(err)
	}
	return string(b)
}

func load(t testing.TB, dir string) *tree.Tree {
	x, err := tree.Load(context.Background(), tree.Options{Root: dir, Env: []string{}, Now: noon})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range x.Gaps {
		if g.Blocks {
			t.Fatalf("%s: %s", g.Path, g.Why)
		}
	}
	return x
}

func yes(*tree.Tree, []fact.Event) error { return nil }

func (r repo) writer() *Writer { return &Writer{Tree: load(r.T, r.dir), Judge: yes, Main: true} }

func (r repo) records() []string {
	out, _ := filepath.Glob(filepath.Join(r.dir, "docs/streams/demo/records/*/*.json"))
	return out
}

func (r repo) leftovers() []string {
	var out []string
	for _, d := range []string{"", "docs/streams", "docs/streams/demo", "docs/streams/demo/records/01"} {
		m, _ := filepath.Glob(filepath.Join(r.dir, d, scratch+"*"))
		out = append(out, m...)
	}
	return out
}

func state(id fact.ID, from, to fact.Status, at time.Time) fact.Event {
	return fact.Event{V: 1, Kind: fact.KState, Brief: id, At: at, By: fact.Actor{Login: "bot[bot]", UID: 3, Kind: "app"}, Basis: fact.Recorded,
		State: &fact.StateChange{From: from, To: to}}
}

func ranAt(at time.Time, who string) fact.Event {
	exit := 0
	return fact.Event{V: 1, Kind: fact.KRun, Brief: one, At: at, By: fact.Actor{Login: who, UID: 4, Kind: "app"}, Commit: "0123456789ab", Basis: fact.Recorded,
		Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Result: fact.Pass, Exit: &exit, Output: "sha256:0123456789abcdef", Sandbox: "netns"}}}}
}

func delivered(at time.Time) fact.Event {
	return fact.Event{V: 1, Kind: fact.KDelivery, Brief: one, At: at, By: fact.Actor{Login: "bot[bot]", UID: 3, Kind: "app"}, Basis: fact.Recorded,
		Delivery: &fact.Delivery{Repo: "o/n", PR: 7, Merge: "aaaabbbbcccc"}}
}

func approved(at time.Time) fact.Event {
	return fact.Event{V: 1, Kind: fact.KApproval, Brief: one, At: at, By: fact.Actor{Login: "bot[bot]", UID: 3, Kind: "app"}, Basis: fact.Recorded,
		Approval: &fact.Approval{Repo: "o/n", Issue: 9, Comment: 11, Scope: "delivery", Verdict: fact.Pass}}
}

func (r repo) append(events ...fact.Event) []File {
	r.Helper()
	files, err := r.writer().Append(events)
	if err != nil {
		r.Fatal(err)
	}
	return files
}

func TestAppendIsReadBack(t *testing.T) {
	r := demo(t, true)
	files := r.append(delivered(noon), state(one, fact.InProgress, fact.Implemented, noon))
	b := load(t, r.dir).ByID[one]
	if len(files) != 2 || len(b.Events) != 3 || b.State.Status != fact.Implemented || b.State.Delivery == nil {
		t.Fatalf("%d files, %d events, state %+v", len(files), len(b.Events), b.State)
	}
	if l := r.leftovers(); len(l) > 0 {
		t.Fatalf("left behind: %v", l)
	}
}

// One run gives a brief two states. Whatever the files are called, they are read back in that order,
// after what is there, even when the clock of the writer runs behind.
func TestTwoStatesOfOneRun(t *testing.T) {
	shown := 0
	for i := range 24 {
		r := demo(t, true)
		r.append(state(one, fact.InProgress, fact.Implemented, noon))
		run := ranAt(noon, "ver[bot]")
		at := noon.Add(time.Duration(1-i%2*2) * time.Minute)
		flip := []fact.Event{run, state(one, fact.Implemented, fact.Verified, at), state(one, fact.Verified, fact.Done, at)}
		for j := range flip {
			flip[j].By.UID = int64(100 + i)
		}
		if flip[1].FileName() > flip[2].FileName() {
			shown++
		}
		w := r.writer()
		w.Judge = func(next *tree.Tree, events []fact.Event) error {
			if next.ByID[one].State.Status != fact.Done || !events[2].At.After(events[1].At) {
				return fmt.Errorf("judged as %s", next.ByID[one].State.Status)
			}
			return nil
		}
		if _, err := w.Append(flip); err != nil {
			t.Fatal(err)
		}
		b := load(t, r.dir).ByID[one]
		if b.State.Status != fact.Done || b.State.LastRun == nil {
			t.Fatalf("%d: %s", i, b.State.Status)
		}
		for j := 1; j < len(b.Events); j++ {
			if !b.Events[j].At.After(b.Events[j-1].At) {
				t.Fatalf("%d: %s at %v does not come after %s", i, b.Events[j].Kind, b.Events[j].At, b.Events[j-1].Kind)
			}
		}
	}
	if shown == 0 {
		t.Error("the names are always in the right order, so this shows nothing")
	}
}

func TestReplayWritesNothing(t *testing.T) {
	r := demo(t, true)
	stale := r.writer()
	first := []fact.Event{delivered(noon), approved(noon), state(one, fact.InProgress, fact.Implemented, noon)}
	later := []fact.Event{delivered(noon.Add(time.Hour)), approved(noon.Add(time.Hour)), state(one, fact.InProgress, fact.Implemented, noon.Add(time.Hour))}
	r.append(first...)
	for name, events := range map[string][]fact.Event{"the same events": first, "the same facts later": later} {
		files, err := stale.Append(events) // decided before the first writer finished
		if err != nil || len(files) != 0 || len(r.records()) != 3 {
			t.Fatalf("%s: %d files, %v, on disk %d", name, len(files), err, len(r.records()))
		}
	}
}

func TestRefusals(t *testing.T) {
	bad := state(one, fact.InProgress, "finished", noon)
	imported := state(one, fact.InProgress, fact.Implemented, noon)
	imported.Basis = fact.Imported
	refuse := errors.New("no")
	good := state("demo/02", fact.InProgress, fact.Implemented, noon)
	for name, c := range map[string]struct {
		judge func(*tree.Tree, []fact.Event) error
		e     fact.Event
	}{
		"malformed":        {yes, bad},
		"not recorded":     {yes, imported},
		"unknown brief":    {yes, state("demo/09", "", fact.Done, noon)},
		"path in the id":   {yes, state("demo/../01", "", fact.Done, noon)},
		"the gate says no": {func(*tree.Tree, []fact.Event) error { return refuse }, state(one, fact.InProgress, fact.Implemented, noon)},
		"no gate":          {nil, state(one, fact.InProgress, fact.Implemented, noon)},
		"moved on":         {yes, state(one, fact.Implemented, fact.Verified, noon)},
		"clock is behind":  {yes, state(one, fact.InProgress, fact.Implemented, noon.AddDate(-1, 0, 0))},
	} {
		r := demo(t, true)
		w := r.writer()
		w.Judge = c.judge
		if files, err := w.Append([]fact.Event{good, c.e}); err == nil || len(files) != 0 || len(r.records()) != 0 {
			t.Errorf("%s: %v, %d files on disk", name, err, len(r.records()))
		}
	}
}

func TestJudgeSeesTheTreeAsItWouldBe(t *testing.T) {
	r := demo(t, true)
	w := r.writer()
	w.Judge = func(next *tree.Tree, events []fact.Event) error {
		b, was := next.ByID[one], next.Base.ByID[one]
		if len(events) != 1 || b.State.Status != fact.Implemented || was.State.Status != fact.InProgress || b.Stream == was.Stream || b.Stream.Briefs[0] != b ||
			next.ByID["demo/02"].State.Status != fact.InProgress || len(next.ByID["demo/02"].Events) != 1 {
			return fmt.Errorf("next %+v, base %+v", b.State, was.State)
		}
		return nil
	}
	if _, err := w.Append([]fact.Event{state(one, fact.InProgress, fact.Implemented, noon)}); err != nil {
		t.Fatal(err)
	}
}

func TestAnEventIsNeverOverwritten(t *testing.T) {
	r := demo(t, true)
	w := r.writer()
	files, err := w.Plan([]fact.Event{ranAt(noon, "ver[bot]")})
	if err != nil {
		t.Fatal(err)
	}
	r.write(files[0].Path, "somebody else's\n")
	if err := w.write(files); err == nil || r.read(files[0].Path) != "somebody else's\n" {
		t.Fatalf("%v", err)
	}
	if l := r.leftovers(); len(l) > 0 {
		t.Fatalf("left behind: %v", l)
	}
}

func TestALinkIsNotFollowed(t *testing.T) {
	out := t.TempDir()
	r := demo(t, true)
	at := filepath.Join(r.dir, "docs/streams/demo/records/01")
	if err := errors.Join(os.RemoveAll(at), os.Symlink(out, at)); err != nil {
		t.Skip(err)
	}
	w := &Writer{Tree: load(t, demo(t, true).dir), Judge: yes, Main: true}
	w.Tree.Root = r.dir
	if _, err := w.Append([]fact.Event{ranAt(noon, "ver[bot]")}); err == nil {
		t.Error("a record was written through a link out of the repository")
	}
	page := filepath.Join(r.dir, "STATUS.md")
	r.write("other.md", "mine")
	if err := os.Symlink("other.md", page); err != nil {
		t.Skip(err)
	}
	if _, err := w.Pages(map[string]string{"STATUS.md": "board"}); err == nil || r.read("other.md") != "mine" {
		t.Errorf("a page was written through a link: %v", err)
	}
}

func TestWritersAtOnce(t *testing.T) {
	for _, native := range []bool{true, false} {
		r := demo(t, native)
		var events []fact.Event
		if native {
			for i := range 8 {
				events = append(events, ranAt(noon, fmt.Sprintf("ver%d[bot]", i)))
			}
		} else { // one README has the state of both
			events = []fact.Event{state(one, fact.InProgress, fact.Implemented, noon), state("demo/02", fact.Todo, fact.Implemented, noon)}
		}
		var wg sync.WaitGroup
		errs := make([]error, len(events))
		for i, e := range events {
			w := r.writer()
			wg.Go(func() { _, errs[i] = w.Append([]fact.Event{e}) })
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			t.Fatal(err)
		}
		kept := strings.Count(r.read(board1), "| implemented |")
		if native {
			kept = len(load(t, r.dir).ByID[one].Events) - 1 // it was in progress
		}
		if kept != len(events) {
			t.Errorf("native %v: %d of %d events survived", native, kept, len(events))
		}
	}
}

func TestBranchesMergeWithoutConflict(t *testing.T) {
	r := demo(t, true)
	git := func(args ...string) string {
		c := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-qm", "start")
	for _, b := range []string{"a", "b"} {
		git("checkout", "-qb", b, "main")
		w := r.writer()
		if w.Main = OnMain(t.Context(), r.dir, func(string) string { return "" }); w.Main {
			t.Fatal("a branch was taken for main")
		}
		if _, err := w.Append([]fact.Event{ranAt(noon, b+"[bot]")}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Pages(map[string]string{"STATUS.md": "x"}); !errors.Is(err, ErrBranch) {
			t.Fatalf("a branch wrote a page: %v", err)
		}
		if files, _, err := w.Readmes(nil); !errors.Is(err, ErrBranch) || len(files) != 0 {
			t.Fatalf("a branch wrote a README: %v", err)
		}
		git("add", "-A")
		git("commit", "-qm", b)
	}
	git("checkout", "-q", "main")
	git("merge", "-q", "--no-edit", "a")
	git("merge", "-q", "--no-edit", "b")
	if n := len(load(t, r.dir).ByID[one].Events); n != 3 {
		t.Fatalf("%d events after the merge", n)
	}
	env := map[string]string{}
	on := func() bool { return OnMain(t.Context(), r.dir, func(k string) string { return env[k] }) }
	if !on() {
		t.Error("main is not taken for main")
	}
	git("checkout", "-q", "--detach")
	if on() {
		t.Error("a detached head is taken for main")
	}
	if env["GITHUB_REF"] = "refs/heads/main"; !on() {
		t.Error("a job of main is not taken for main")
	}
	if env["GITHUB_REF"] = "refs/pull/1/merge"; on() {
		t.Error("a pull request job is taken for main")
	}
}

// TestMain also plays the writers that get killed.
func TestMain(m *testing.M) {
	dir, how := os.Getenv("RECORD_KILL_DIR"), os.Getenv("RECORD_KILL")
	if dir == "" {
		os.Exit(m.Run())
	}
	t := &testing.T{}
	w := &Writer{Tree: load(t, dir), Judge: yes, Main: true}
	switch how {
	case "before-render":
		if _, err := w.Append([]fact.Event{state(one, fact.InProgress, fact.Implemented, noon)}); err != nil {
			panic(err)
		}
		fmt.Println("recorded")
		time.Sleep(time.Minute) // the render would come here
	case "any-time":
		fmt.Println("writing")
		for i := 0; ; i++ {
			if _, err := w.Append([]fact.Event{ranAt(noon.Add(time.Duration(i)*time.Second), fmt.Sprintf("v%d[bot]", os.Getpid()))}); err != nil {
				panic(err)
			}
			if _, err := w.Pages(map[string]string{"STATUS.md": strings.Repeat(fmt.Sprintln(i), 20000)}); err != nil {
				panic(err)
			}
		}
	}
}

// killed runs a writer in its own process and kills it once it has spoken and a while passed.
func killed(t *testing.T, dir, how string, after time.Duration) {
	t.Helper()
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "RECORD_KILL_DIR="+dir, "RECORD_KILL="+how)
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	if n, err := out.Read(make([]byte, 8)); n == 0 {
		t.Fatalf("the writer died by itself: %v", err)
	}
	time.Sleep(after)
	_ = c.Process.Kill()
	_ = c.Wait()
}

func TestKilledBetweenRecordAndRender(t *testing.T) {
	r := demo(t, true)
	before := r.read("docs/streams/demo/README.md")
	killed(t, r.dir, "before-render", 0)
	if r.read("docs/streams/demo/README.md") != before {
		t.Fatal("the README was rendered after all")
	}
	files, _, err := r.writer().Readmes(nil)
	if err != nil || len(files) != 1 || !strings.Contains(files[0].Text, "| implemented |") {
		t.Fatalf("the next run did not catch up: %v %v", files, err)
	}
	if files, _, err = r.writer().Readmes(nil); err != nil || len(files) != 0 {
		t.Fatalf("a second render still changes something: %v", err)
	}
	if n := len(r.append(state(one, fact.InProgress, fact.Implemented, noon.Add(time.Hour)))); n != 0 {
		t.Fatalf("the interrupted change was recorded %d more times", n)
	}
}

func TestKilledAtAnyTime(t *testing.T) {
	r := demo(t, true)
	for i := range 12 {
		killed(t, r.dir, "any-time", time.Duration(i*3)*time.Millisecond)
		load(t, r.dir) // a torn record would block the board
		if b, err := os.ReadFile(filepath.Join(r.dir, "STATUS.md")); err == nil {
			if first, _, _ := strings.Cut(string(b), "\n"); string(b) != strings.Repeat(first+"\n", 20000) {
				t.Fatal("the page is torn")
			}
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	r.write("docs/streams/demo/"+scratch+"x", "half")
	for _, p := range r.leftovers() {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	r.append(ranAt(noon.Add(24*time.Hour), "last[bot]"))
	if _, err := r.writer().Pages(map[string]string{"STATUS.md": "done\n"}); err != nil {
		t.Fatal(err)
	}
	if l := r.leftovers(); len(l) > 0 {
		t.Fatalf("not cleaned up: %v", l)
	}
}

// The cases are the shared ones of deskcore/hiderefs, which the desk tools pass too.
func TestRecordsNameNoHiddenRepository(t *testing.T) {
	raw, err := os.ReadFile("../../deskcore/hiderefs/testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var in struct {
		Register   string
		Visibility map[string]string
		Cases      map[string]string
	}
	if err := json.Unmarshal(raw, &in); err != nil || len(in.Cases) == 0 {
		t.Fatal(err)
	}
	t.Setenv("GITLAB_API_BASE", "https://code.example.net/api/v4") // as the cases have it
	for _, own := range []string{"public", "private", "unknown", ""} {
		for why, want := range in.Cases {
			if own == "private" {
				want = why
			}
			for _, native := range []bool{true, false} {
				r := demo(t, native)
				w := r.writer()
				w.Tree.Repo, w.Tree.Config.Repos = in.Register, maps.Clone(in.Visibility)
				if own != "" {
					w.Tree.Config.Repos[in.Register] = own
				}
				var judged string
				w.Judge = func(_ *tree.Tree, es []fact.Event) error { judged = es[0].State.Why; return nil }
				e := state("demo/01", "in-progress", "blocked", noon)
				e.State.Why = why
				if _, err := w.Append([]fact.Event{e}); err != nil {
					t.Fatal(err)
				}
				if !native {
					want = why
				}
				if judged != want {
					t.Errorf("native %v, register %q: %q was judged as %q, want %q", native, own, why, judged, want)
				}
				if native {
					if got := load(t, r.dir).ByID["demo/01"].Events; got[len(got)-1].State.Why != want {
						t.Errorf("register %q: %q is stored as %q, want %q", own, why, got[len(got)-1].State.Why, want)
					}
					if again, err := w.Append([]fact.Event{e}); err != nil || len(again) != 0 {
						t.Errorf("%q was recorded twice: %v, %v", why, again, err)
					}
				}
			}
		}
	}
}

// The keys are those that deskkit's hideRoster reads.
//
// regression: #10207
func TestReadableReadsEachRosterKey(t *testing.T) {
	const why = "waits for named/two to land"
	for key, value := range map[string]string{
		"":                    "",
		"ASSAY_ALLOWED_REPOS": "named/one",
		"ASSAY_SCAN_REPOS":    "named/one",
		"ASSAY_HOME_REPO":     "named/one",
		"ASSAY_RELEASE_REPO":  "named/one",
		"ASSAY_REPO_FORGES":   "named/one=github",
	} {
		w := demo(t, true).writer()
		w.Tree.Repo = "example-org/register"
		w.Tree.Config.Repos = map[string]string{"example-org/register": "public"}
		w.Tree.Config.Opts = map[string]string{key: value}
		if key == "ASSAY_ALLOWED_REPOS" { // which the reader of the roster has parsed into Repos
			w.Tree.Config.Repos[value] = "private"
		}
		want := "waits for withheld to land"
		if key == "" {
			want = why
		}
		e := state("demo/01", "in-progress", "blocked", noon)
		e.State.Why = why
		got, err := Readable(w.Tree, []fact.Event{e})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].State.Why != want {
			t.Errorf("%q: got %s, want %s", key, got[0].State.Why, want)
		}
	}
}

func TestDispatchedAs(t *testing.T) {
	for want, e := range map[string]fact.Event{
		"dispatched as oak-7 by desk-app[bot]": {Basis: fact.Recorded, Run: &fact.Run{Model: "oak-7", Dispatcher: "desk-app[bot]"}},
		"dispatched as oak-7":                  {Basis: fact.Recorded, Run: &fact.Run{Model: "oak-7"}},
		"elm-2":                                {Basis: fact.Imported, Run: &fact.Run{Model: "elm-2"}},
		"":                                     {Basis: fact.Recorded, Run: &fact.Run{Dispatcher: "desk-app[bot]"}},
	} {
		if got := dispatchedAs(e); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	// A person who started the runner is in the record and not in the table.
	if got := dispatchedAs(fact.Event{Basis: fact.Recorded, Run: &fact.Run{Model: "oak-7", Dispatcher: "ann"}}); got != "dispatched as oak-7" {
		t.Errorf("%q", got)
	}
}
