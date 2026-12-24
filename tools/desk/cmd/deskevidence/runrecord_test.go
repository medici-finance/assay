package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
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
	principal, err := principalSubjectFn("example-org/tracker")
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
		{name: "someone else it was run for", change: func(e *fact.Event) { e.By.For = "somebody" }, want: deskkit.ExitRefused},
		{name: "from the future", change: func(e *fact.Event) { e.At = time.Now().Add(48 * time.Hour) }, want: deskkit.ExitRefused},
		{name: "another tier", tier: "any", change: func(e *fact.Event) { e.Run.Tier = "strong" }, want: deskkit.ExitRefused},
		{name: "no tier", tier: "strong", want: deskkit.ExitRefused},
		{name: "the admitted tier", tier: "strong", change: func(e *fact.Event) { e.Run.Tier = "strong" }, want: deskkit.ExitOK, writes: 1},
		{name: "another model", model: "small", change: func(e *fact.Event) { e.Run.Model = "large" }, want: deskkit.ExitRefused},
		{name: "an edited check", change: func(e *fact.Event) { e.Run.Checks[0].Hash = "000000000000" }, want: deskkit.ExitRefused},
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
