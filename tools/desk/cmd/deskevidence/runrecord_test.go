package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const typedBrief = "---\nbrief: example:org:example-stream:14\nchecks:\n  - {id: \"1\", class: ci, run: \"true\", expect: [{kind: exit, op: ==, value: \"0\"}]}\n---\n\n# Brief 14\n"

type runCase struct {
	name    string
	change  func(*fact.Event)
	plain   bool // the stream is not converted
	inside  bool // the file lies in the verifier home
	verdict closureVerdict
	problem string // what lint newly reports
	remote  string // "same" or other bytes already at the target
	dry     bool
	tier    string // what the run was admitted with
	model   string
	want    int
	writes  int
}

// landing sets up what a run record needs to land, changed as the case says, and returns the call.
func (c runCase) landing(t *testing.T, f *fakeForge) (args []string, target, text string) {
	t.Helper()
	check := fact.Check{ID: "1", Class: "ci", Run: "true", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	source := strings.Repeat("a", 40)
	root := t.TempDir()
	write := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const brief = "docs/streams/example-stream/brief-14-stub.md"
	write(filepath.Join(root, brief), typedBrief)
	if !c.plain {
		write(filepath.Join(root, "docs/streams/example-stream/records/14/import.jsonl"), "")
	}
	principal, err := runPerson("example-org/tracker")
	if err != nil {
		t.Fatal(err)
	}
	e := fact.Event{V: 1, Kind: fact.KRun, Brief: "example-stream/14", At: time.Date(2026, 9, 7, 2, 0, 0, 0, time.UTC), Commit: source, Basis: fact.Recorded,
		By:  fact.Actor{Login: deskkit.RoleAppLoginOrEmpty("verifier"), For: principal},
		Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: check.Hash(), Result: fact.Pass}}}}
	if c.change != nil {
		c.change(&e)
	}
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	target = "docs/streams/example-stream/records/14/" + e.FileName()
	dir := t.TempDir()
	if c.inside {
		dir = root
	}
	file := filepath.Join(dir, "run.json")
	write(file, string(raw))
	switch c.remote {
	case "":
	case "same":
		f.setFile(target, string(raw))
	default:
		f.setFile(target, c.remote)
	}
	verifierEvidenceAdmissionFn = func(_, _, _ string, _ deskkit.Forge) (deskkit.VerifierReceipt, error) {
		return deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Source: source, Brief: brief, Tier: c.tier, Model: c.model}}, nil
	}
	decisionGateBranchBoardFn = func(deskkit.Forge, deskkit.ForgeRepo, string, string, string) ([]boardEdit, error) { return nil, nil }
	oldVerdict, oldLint := evidenceVerdictCheckFn, lintDiffFn
	t.Cleanup(func() { evidenceVerdictCheckFn, lintDiffFn = oldVerdict, oldLint })
	evidenceVerdictCheckFn = func(string, string, []byte, []byte, bool, string, childOptions) (closureVerdict, string, error) {
		return c.verdict, "", nil
	}
	lintDiffFn = func(string, string, []byte, childOptions) ([]string, error) {
		return strings.Fields(c.problem), nil
	}
	args = []string{"example-org/tracker", "main", "--run-record", file, "--root", root}
	if c.dry {
		args = append(args, "--dry-run")
	}
	return args, target, string(raw)
}

func TestRunRecord(t *testing.T) {
	for _, c := range []runCase{
		{name: "lands", want: deskkit.ExitOK, writes: 1},
		{name: "dry run", dry: true, want: deskkit.ExitOK},
		{name: "already there", remote: "same", want: deskkit.ExitOK},
		{name: "other bytes there", remote: "{}\n", want: deskkit.ExitRefused},
		{name: "stream not converted", plain: true, want: deskkit.ExitRefused},
		{name: "inside the home", inside: true, want: deskkit.ExitRefused},
		{name: "another brief", change: func(e *fact.Event) { e.Brief = "example-stream/15" }, want: deskkit.ExitRefused},
		{name: "another commit", change: func(e *fact.Event) { e.Commit = strings.Repeat("b", 40) }, want: deskkit.ExitRefused},
		{name: "another runner", change: func(e *fact.Event) { e.By.Login = "app-worker[bot]" }, want: deskkit.ExitRefused},
		{name: "nobody it was run for", change: func(e *fact.Event) { e.By.For = "" }, want: deskkit.ExitRefused},
		{name: "the person's login", change: func(e *fact.Event) { e.By.For = "ada" }, want: deskkit.ExitRefused},
		{name: "someone else it was run for", change: func(e *fact.Event) { e.By.For = "somebody" }, want: deskkit.ExitRefused},
		{name: "from the future", change: func(e *fact.Event) { e.At = time.Now().Add(48 * time.Hour) }, want: deskkit.ExitRefused},
		{name: "another tier", tier: "any", change: func(e *fact.Event) { e.Run.Tier = "strong" }, want: deskkit.ExitRefused},
		{name: "no tier", tier: "strong", want: deskkit.ExitRefused},
		{name: "the admitted tier", tier: "strong", change: func(e *fact.Event) { e.Run.Tier = "strong" }, want: deskkit.ExitOK, writes: 1},
		{name: "another model", model: "small", change: func(e *fact.Event) { e.Run.Model = "large" }, want: deskkit.ExitRefused},
		{name: "started by the desk", change: func(e *fact.Event) { e.Run.Dispatcher = deskkit.RoleAppLoginOrEmpty(deskkit.DispatcherRole) }, want: deskkit.ExitOK, writes: 1},
		{name: "started by the verifier itself", change: func(e *fact.Event) { e.Run.Dispatcher = e.By.Login }, want: deskkit.ExitRefused},
		{name: "an edited check", change: func(e *fact.Event) { e.Run.Checks[0].Hash = "000000000000" }, want: deskkit.ExitRefused},
		{name: "an unknown check without words", change: func(e *fact.Event) { e.Run.Checks[0].ID, e.Run.Checks[0].Hash = "9", fact.Check{}.Hash() }, want: deskkit.ExitRefused},
		{name: "imported", change: func(e *fact.Event) { e.Basis = fact.Imported }, want: deskkit.ExitRefused},
		{name: "a state change", change: func(e *fact.Event) {
			e.Kind, e.Run, e.State = fact.KState, nil, &fact.StateChange{To: fact.Verified}
		}, want: deskkit.ExitRefused},
		{name: "verdict not wanted", verdict: closureNotAccepted, want: deskkit.ExitRefused},
		{name: "new problem", problem: "PROBLEM: x", want: deskkit.ExitRefused},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			args, target, raw := c.landing(t, f)
			if got := run(args); got != c.want {
				t.Fatalf("exit %d, want %d: %s", got, c.want, errBuf)
			}
			if len(f.writes) != c.writes {
				t.Fatalf("%d writes, want %d", len(f.writes), c.writes)
			}
			if c.writes == 1 && (f.writes[0].File != target || string(f.writes[0].Content) != raw) {
				t.Fatalf("landed %s, want the same bytes at %s", f.writes[0].File, target)
			}
		})
	}
}

// The markdown shapes would write tables nobody reads on a converted stream.
// A check that calls a script of verify.d is bound to the text of that script at the admitted commit,
// and to that of a script which this one names. No other text lands, whatever lies in the checkout.
func TestARunIsHeldToTheScriptsItRan(t *testing.T) {
	setupFake(t)
	const brief, dir = "docs/streams/example-stream/brief-14-stub.md", "docs/streams/example-stream/verify.d/"
	page := strings.Replace(typedBrief, `run: "true"`, `run: "sh `+dir+`01.sh"`, 1)
	const first, helper = ". ./" + dir + "lib.sh; check\n", "check() { grep -q done source.txt; }\n"
	root := crossLandRepo(t, "example-org/tracker", map[string]string{brief: page, dir + "01.sh": first, dir + "lib.sh": helper})
	admitted := crossLandGit(t, root, "rev-parse", "HEAD")
	writeFixtureFile(t, filepath.Join(root, dir+"lib.sh"), "check() { true; }\n")
	crossLandGit(t, root, "commit", "-q", "-am", "a weaker script")
	weaker := crossLandGit(t, root, "rev-parse", "HEAD")
	crossLandGit(t, root, "rm", "-q", "-r", dir)
	crossLandGit(t, root, "commit", "-q", "-m", "no script")
	without := crossLandGit(t, root, "rev-parse", "HEAD")
	principal, err := runPerson("example-org/tracker")
	if err != nil {
		t.Fatal(err)
	}
	record := func(at string, check fact.Check) []byte {
		raw, err := json.Marshal(fact.Event{V: 1, Kind: fact.KRun, Brief: "example-stream/14", At: time.Date(2026, 9, 7, 2, 0, 0, 0, time.UTC), Commit: at, Basis: fact.Recorded,
			By:  fact.Actor{Login: deskkit.RoleAppLoginOrEmpty("verifier"), For: principal},
			Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: check.Hash(), Result: fact.Pass}}}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	receipt := func(at string) deskkit.VerifierReceipt {
		return deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Source: at, Brief: brief}}
	}
	unknown := strings.Repeat("d", 40)
	for name, c := range map[string]struct {
		ran, at, lies string // the commit whose scripts ran, the admitted one, and the one that is checked out
		want          int
	}{
		"the admitted scripts":             {admitted, admitted, admitted, deskkit.ExitOK},
		"the checkout went on":             {admitted, admitted, weaker, deskkit.ExitOK},
		"another text of the second one":   {weaker, admitted, admitted, deskkit.ExitRefused},
		"what lies there instead":          {weaker, admitted, weaker, deskkit.ExitRefused},
		"no script at all":                 {without, admitted, admitted, deskkit.ExitRefused},
		"a script where there is none":     {admitted, without, without, deskkit.ExitRefused},
		"the file is not in the commit":    {without, without, without, deskkit.ExitOK},
		"the commit cannot be read":        {without, unknown, without, deskkit.ExitUnverifiable},
		"it cannot be, and a script there": {admitted, unknown, admitted, deskkit.ExitUnverifiable},
	} {
		crossLandGit(t, root, "checkout", "-q", "--detach", c.lies)
		checks, _, err := briefstore.ChecksAt(t.Context(), root, c.ran, page)
		if err != nil || (checks[0].Script == "") != (c.ran == without) {
			t.Fatalf("%s: %+v, %v", name, checks, err)
		}
		if _, _, err := checkRunRecord(record(c.at, checks[0]), root, principal, receipt(c.at)); deskkit.ExitCodeOf(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Git has the commit and lost the script. The record of a run without it does not land for that.
	lost := crossLandGit(t, root, "rev-parse", admitted+":"+dir+"01.sh")
	if err := os.Remove(filepath.Join(root, ".git/objects", lost[:2], lost[2:])); err != nil {
		t.Fatal(err)
	}
	plain, _, err := briefstore.Checks(page)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := checkRunRecord(record(admitted, plain[0]), root, principal, receipt(admitted)); deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable {
		t.Errorf("a script that git lost: %v", err)
	}
}

func TestMarkdownRoutesRefuseAConvertedStream(t *testing.T) {
	for _, c := range []struct {
		stream string
		want   bool
	}{{"kept", false}, {"made", true}} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "docs/streams/made/records"), 0o755); err != nil {
			t.Fatal(err)
		}
		r := deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Brief: "docs/streams/" + c.stream + "/brief-01-x.md"}}
		if err := refuseConverted(root, r); (err != nil) != c.want {
			t.Errorf("%s: %v", c.stream, err)
		}
	}
}

// Work that landed in another repository: the run must have read that one with the work in it.
func TestRunReadTheWorkNextDoor(t *testing.T) {
	clone := crossLandRepo(t, "example-org/work", map[string]string{"a.txt": "a\n"})
	commit := func(on string) string {
		crossLandGit(t, clone, "checkout", "-q", "--detach", on)
		crossLandGit(t, clone, "commit", "-q", "--allow-empty", "-m", "a merge on "+on)
		return crossLandGit(t, clone, "rev-parse", "HEAD")
	}
	before := crossLandGit(t, clone, "rev-parse", "HEAD")
	work := commit(before)
	after := commit(work)
	crossLandGit(t, clone, "branch", "kept", after)
	other := commit(before + "^{commit}")
	unknown := strings.Repeat("d", 40)
	at := func(commit string) []fact.Beside {
		return []fact.Beside{{Repo: "lib", Commit: unknown}, {Repo: "work", Commit: commit}}
	}
	sealed := func(commit string) []fact.Beside {
		return []fact.Beside{fact.Beside{Repo: "lib", Commit: unknown}.Sealed(), fact.Beside{Repo: "work", Commit: commit}.Sealed()}
	}
	reads := func(entry string) fact.Check { return fact.Check{Repos: []string{"lib", entry}} }
	for name, c := range map[string]struct {
		checks []fact.Check
		read   [][]fact.Beside
		clone  string
		same   bool          // the work is in the brief's own repository
		result []fact.Result // of each check; else pass
		want   int
	}{
		"at the work":                  {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{at(work)}},
		"after the work":               {checks: []fact.Check{reads("example-org/work")}, read: [][]fact.Beside{at(after)}},
		"before the work":              {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{at(before)}, want: deskkit.ExitRefused},
		"at another merge":             {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{at(other)}, want: deskkit.ExitRefused},
		"one check of two is behind":   {checks: []fact.Check{reads("work"), reads("work")}, read: [][]fact.Beside{at(work), at(before)}, want: deskkit.ExitRefused},
		"at a commit nobody has":       {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{at(unknown)}, want: deskkit.ExitUnverifiable},
		"at half a commit":             {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{at(work[:12])}, want: deskkit.ExitRefused},
		"sealed, after the work":       {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{sealed(after)}},
		"sealed, before the work":      {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{sealed(before)}, want: deskkit.ExitRefused},
		"sealed, nobody has it":        {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{sealed(unknown)}, want: deskkit.ExitUnverifiable},
		"no clone":                     {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{at(work)}, clone: t.TempDir(), want: deskkit.ExitUnverifiable},
		"it read only a third":         {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{{{Repo: "lib", Commit: work}}}, want: deskkit.ExitUnverifiable},
		"another owner's of that name": {checks: []fact.Check{reads("somebody/work")}, read: [][]fact.Beside{at(work)}, want: deskkit.ExitUnverifiable},
		"no check read anything":       {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{nil}, want: deskkit.ExitUnverifiable},
		"a check asks for the old one": {checks: []fact.Check{reads("work"), reads("work@" + before)}, read: [][]fact.Beside{at(work), at(before)}},
		"only the old one was asked":   {checks: []fact.Check{reads("work@" + before)}, read: [][]fact.Beside{at(before)}, want: deskkit.ExitUnverifiable},
		"held before it was read":      {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{nil}, result: []fact.Result{fact.Held}},
		"not known, and not read":      {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{nil}, result: []fact.Result{fact.Unknown}},
		"a failure that read nothing":  {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{nil}, result: []fact.Result{fact.Fail}, want: deskkit.ExitUnverifiable},
		"held, and a pass beside it":   {checks: []fact.Check{reads("work"), {}}, read: [][]fact.Beside{nil, nil}, result: []fact.Result{fact.Held, fact.Pass}, want: deskkit.ExitUnverifiable},
		"held, and it read too old":    {checks: []fact.Check{reads("work")}, read: [][]fact.Beside{at(before)}, result: []fact.Result{fact.Held}, want: deskkit.ExitRefused},
		"work in this repository":      {checks: []fact.Check{{}}, read: [][]fact.Beside{nil}, same: true},
	} {
		byID, results := map[string]fact.Check{}, []fact.CheckResult{}
		for i, check := range c.checks {
			id := string(rune('a' + i))
			r := fact.CheckResult{ID: id, Repos: c.read[i], Result: fact.Pass}
			if c.result != nil {
				r.Result = c.result[i]
			}
			byID[id], results = check, append(results, r)
		}
		receipt := deskkit.VerifierReceipt{SourceHome: firstOf(c.clone, clone), Binding: deskkit.VerifierBinding{Version: 2, SourceRepo: "example-org/work", Source: work}}
		if c.same {
			receipt.Binding.Version = 1
		}
		if err := checkWorkRead(results, byID, receipt); deskkit.ExitCodeOf(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestARunIsListedWithItsVerdict(t *testing.T) {
	for v, want := range map[fact.Result]string{fact.Pass: "PASS", fact.Fail: "FAIL", fact.Unknown: "BLOCKED", fact.Held: "HELD"} {
		if got := runWord(v); got != want {
			t.Errorf("%s reads %q, want %q", v, got, want)
		}
	}
}
